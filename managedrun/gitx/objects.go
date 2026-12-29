package gitx

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Ident is a commit author and committer with a fixed time, so that the same
// inputs produce the same commit ID.
type Ident struct {
	Name  string
	Email string
	When  time.Time
}

func (i Ident) env() []string {
	date := fmt.Sprintf("%d +0000", i.When.UTC().Unix())
	return []string{
		"GIT_AUTHOR_NAME=" + i.Name, "GIT_AUTHOR_EMAIL=" + i.Email, "GIT_AUTHOR_DATE=" + date,
		"GIT_COMMITTER_NAME=" + i.Name, "GIT_COMMITTER_EMAIL=" + i.Email, "GIT_COMMITTER_DATE=" + date,
	}
}

// TreeOf returns the tree of a commit.
func TreeOf(ctx context.Context, r Runner, dir, commit string) (string, error) {
	return Out(ctx, r, dir, "rev-parse", "--verify", commit+"^{tree}")
}

// CommitOf resolves a revision to a commit ID.
func CommitOf(ctx context.Context, r Runner, dir, rev string) (string, error) {
	return Out(ctx, r, dir, "rev-parse", "--verify", rev+"^{commit}")
}

// IsCommit reports whether rev names an existing commit.
func IsCommit(ctx context.Context, r Runner, dir, rev string) bool {
	_, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"cat-file", "-e", rev + "^{commit}"}})
	return err == nil
}

// Contains reports whether commit holds other: it is that commit or one made
// after it. A commit that is not there is not held.
func Contains(ctx context.Context, r Runner, dir, commit, other string) bool {
	res, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"merge-base", "--is-ancestor", other, commit}, OK: []int{1}})
	return err == nil && res.Code == 0
}

// CommitTree creates a commit object for tree with the given parents and
// message; author and committer are id.
func CommitTree(ctx context.Context, r Runner, dir, tree string, parents []string, msg string, id Ident) (string, error) {
	args := []string{"commit-tree", tree}
	for _, p := range parents {
		args = append(args, "-p", p)
	}
	args = append(args, "-F", "-")
	res, err := r.Run(ctx, Cmd{Dir: dir, Args: args, Env: id.env(), Stdin: []byte(msg)})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// ConflictError reports a three-way merge with conflicts.
type ConflictError struct {
	Paths []string
}

func (e *ConflictError) Error() string {
	return "gitx: merge conflict in " + strings.Join(e.Paths, ", ")
}

// ErrConflict is matched by errors.Is for any *ConflictError.
var ErrConflict = errors.New("gitx: merge conflict")

// Is lets errors.Is(err, ErrConflict) match.
func (e *ConflictError) Is(target error) bool { return target == ErrConflict }

// MergeOnto applies the change mergeBase..commit on top of onto and returns
// the resulting tree, computed without a work tree
// ("merge-tree --write-tree", git 2.40+). Conflicts return *ConflictError.
func MergeOnto(ctx context.Context, r Runner, dir, mergeBase, onto, commit string) (string, error) {
	tree, conflicts, err := MergeTree(ctx, r, dir, mergeBase, onto, commit)
	if err != nil {
		return "", err
	}
	if len(conflicts) > 0 {
		return "", &ConflictError{Paths: conflicts}
	}
	return tree, nil
}

// MergeTree is MergeOnto that also returns the tree of a merge with
// conflicts: git writes the conflicted files with their conflict markers
// into it. conflicts lists the conflicted paths (empty: a clean merge).
func MergeTree(ctx context.Context, r Runner, dir, mergeBase, onto, commit string) (tree string, conflicts []string, err error) {
	res, err := r.Run(ctx, Cmd{Dir: dir, OK: []int{1},
		Args: []string{"merge-tree", "--write-tree", "-z", "--name-only", "--merge-base=" + mergeBase, onto, commit}})
	if err != nil {
		return "", nil, err
	}
	fields := strings.Split(string(res.Stdout), "\x00")
	if len(fields) == 0 || fields[0] == "" {
		return "", nil, fmt.Errorf("gitx: merge-tree printed no tree")
	}
	if res.Code == 0 {
		return fields[0], nil, nil
	}
	var paths []string
	for _, f := range fields[1:] {
		if f == "" {
			break
		}
		paths = append(paths, f)
	}
	if len(paths) == 0 {
		return "", nil, fmt.Errorf("gitx: merge-tree reported a conflict without paths")
	}
	return fields[0], dedupe(paths), nil
}

// SeedWorktree makes the index and the files of the work tree at ws those of
// tree, keeping HEAD: the difference to HEAD then shows as staged changes.
// Tracked files that tree lacks are removed; untracked files stay. It
// overwrites what the work tree holds, so it is only for a work tree no one
// has written to yet. env is the environment git runs with (nil: inherit).
func SeedWorktree(ctx context.Context, r Runner, ws, tree string, env []string) error {
	_, err := r.Run(ctx, Cmd{Dir: ws, Env: env, Args: []string{"-c", "core.fsmonitor=false", "read-tree", "--reset", "-u", tree}})
	return err
}

func dedupe(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// PatchID returns the stable patch-id of base..commit, or "" when the two
// trees are identical.
func PatchID(ctx context.Context, r Runner, dir, base, commit string) (string, error) {
	diff, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"diff-tree", "-p", "--no-color", "--no-ext-diff", "--full-index", base, commit}})
	if err != nil {
		return "", err
	}
	if len(bytes.TrimSpace(diff.Stdout)) == 0 {
		return "", nil
	}
	res, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"patch-id", "--stable"}, Stdin: diff.Stdout})
	if err != nil {
		return "", err
	}
	f := strings.Fields(string(res.Stdout))
	if len(f) == 0 {
		return "", nil
	}
	return f[0], nil
}

// TreeEntry is one ls-tree entry.
type TreeEntry struct {
	Mode string `json:"mode"`
	Type string `json:"type"`
	OID  string `json:"oid"`
	Path string `json:"path"`
}

// ListTree lists every file of a commit recursively.
func ListTree(ctx context.Context, r Runner, dir, commit string) ([]TreeEntry, error) {
	res, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"ls-tree", "-r", "-z", "--full-tree", commit}})
	if err != nil {
		return nil, err
	}
	var out []TreeEntry
	for _, rec := range strings.Split(string(res.Stdout), "\x00") {
		if rec == "" {
			continue
		}
		meta, path, ok := strings.Cut(rec, "\t")
		if !ok {
			continue
		}
		f := strings.Fields(meta)
		if len(f) != 3 {
			continue
		}
		out = append(out, TreeEntry{Mode: f[0], Type: f[1], OID: f[2], Path: path})
	}
	return out, nil
}

// ChangedPaths lists paths that differ between two commits.
func ChangedPaths(ctx context.Context, r Runner, dir, from, to string) ([]string, error) {
	res, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"diff-tree", "-r", "-z", "--name-only", "--no-renames", from, to}})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range strings.Split(string(res.Stdout), "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

// ReadBlobs reads "<rev>:<path>"-style object names with one
// "cat-file --batch" call. Missing objects, and names that cannot be asked
// for on one batch line (a line break), are absent from the result.
func ReadBlobs(ctx context.Context, r Runner, dir string, names []string) (map[string][]byte, error) {
	out := map[string][]byte{}
	asked := make([]string, 0, len(names))
	for _, n := range names {
		if n != "" && !strings.ContainsAny(n, "\n\r") {
			asked = append(asked, n)
		}
	}
	names = asked
	if len(names) == 0 {
		return out, nil
	}
	var in bytes.Buffer
	for _, n := range names {
		in.WriteString(n)
		in.WriteByte('\n')
	}
	res, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"cat-file", "--batch"}, Stdin: in.Bytes()})
	if err != nil {
		return nil, err
	}
	br := bufio.NewReader(bytes.NewReader(res.Stdout))
	for _, n := range names {
		header, err := br.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("gitx: cat-file --batch: %w", err)
		}
		// "<name> missing": the name itself may contain spaces.
		trimmed := strings.TrimSuffix(header, "\n")
		if strings.HasSuffix(trimmed, " missing") || strings.HasSuffix(trimmed, " ambiguous") {
			continue
		}
		f := strings.Fields(trimmed)
		if len(f) == 2 && f[1] == "submodule" {
			// "<oid> submodule": a gitlink names a commit of another
			// repository; there is no content to read.
			continue
		}
		if len(f) != 3 {
			return nil, fmt.Errorf("gitx: cat-file --batch: bad header %q", header)
		}
		size, err := strconv.Atoi(f[2])
		if err != nil {
			return nil, fmt.Errorf("gitx: cat-file --batch: bad size %q", header)
		}
		buf := make([]byte, size)
		if _, err := io.ReadFull(br, buf); err != nil {
			return nil, fmt.Errorf("gitx: cat-file --batch: %w", err)
		}
		if _, err := br.ReadByte(); err != nil { // trailing newline
			return nil, fmt.Errorf("gitx: cat-file --batch: %w", err)
		}
		if f[1] == "blob" {
			out[n] = buf
		}
	}
	return out, nil
}
