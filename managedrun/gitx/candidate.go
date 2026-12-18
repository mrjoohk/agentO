package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// ErrNotAWorktree means the freeze workspace is not a git work tree.
var ErrNotAWorktree = errors.New("gitx: not a git work tree")

// Change statuses.
const (
	ChangeAdded     = "A"
	ChangeModified  = "M"
	ChangeDeleted   = "D"
	ChangeUntracked = "U"
)

// Change is one path that differs between the base commit and the work tree
// (committed, staged, unstaged or untracked).
type Change struct {
	Path      string `json:"path"`
	Status    string `json:"status"`
	IsSymlink bool   `json:"is_symlink,omitempty"`
	IsDir     bool   `json:"is_dir,omitempty"` // untracked nested repository or submodule
	Size      int64  `json:"size"`
	// Unread is true for a file larger than FreezeInput.ReadLimit: New is
	// nil and the gate cannot scan it.
	Unread bool `json:"unread,omitempty"`
	// Mode is the index mode the file gets in the candidate.
	Mode string `json:"mode,omitempty"`
	// Old is the base content (nil when absent in the base); New is the work
	// tree content (nil when deleted, a symlink, a directory or unread).
	Old []byte `json:"-"`
	New []byte `json:"-"`
}

// Decision is the gate verdict FreezeCandidate needs.
type Decision struct {
	// Include lists the paths that go into the candidate. Paths not listed
	// stay at their base version (or absent).
	Include []string
	// Blocked stops the freeze without creating a commit (secrets).
	Blocked bool
}

// DefaultReadLimit is how much of a work tree file is read for the gate.
const DefaultReadLimit = 8 << 20

// FreezeInput describes one freeze.
type FreezeInput struct {
	// Workspace is the root of the attempt's work tree.
	Workspace string
	// Base is the attempt's base commit; the candidate's only parent.
	Base string
	// Message is the full commit message (with trailers).
	Message string
	// Author is the fixed author and committer.
	Author Ident
	// TempDir holds the temporary index; it must exist.
	TempDir string
	// ReadLimit caps how many bytes of a work tree file are read for the gate
	// (default DefaultReadLimit). Larger files are Unread.
	ReadLimit int64
	// Env is added to every git command in the work tree. Those commands
	// read configuration the worker can write (filters, hooks of the
	// work tree), so the caller passes the worker's guarded environment.
	Env []string
	// Evaluate decides which changed paths go into the candidate.
	Evaluate func(changes []Change) Decision
}

// FreezeResult is the frozen candidate.
type FreezeResult struct {
	Commit   string   `json:"commit,omitempty"`
	Tree     string   `json:"tree,omitempty"`
	Changes  []Change `json:"changes"`
	Included []string `json:"included"`
	Blocked  bool     `json:"blocked"`
}

// wsGit runs git in a worker's work tree: the guarded environment, and no
// fsmonitor hook (a worker could configure one to run in our process).
func wsGit(ctx context.Context, r Runner, in FreezeInput, env []string, stdin []byte, args ...string) (Result, error) {
	return r.Run(ctx, Cmd{Dir: in.Workspace, Env: append(append([]string{}, in.Env...), env...), Stdin: stdin,
		Args: append([]string{"-c", "core.fsmonitor=false"}, args...)})
}

// FreezeCandidate captures the work tree of an attempt as one commit whose
// parent is the base, through a temporary index: the worker's own index,
// HEAD and branch are not touched. Only paths the gate includes are taken;
// excluded paths keep their base version. The index is built from exactly
// the bytes the gate scanned (hashed from memory), deletions are removed
// without looking at the work tree again, so nothing the gate did not see
// can reach the commit.
func FreezeCandidate(ctx context.Context, r Runner, in FreezeInput) (FreezeResult, error) {
	ws := in.Workspace
	out, err := wsGit(ctx, r, in, nil, nil, "rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(string(out.Stdout)) != "true" {
		return FreezeResult{}, fmt.Errorf("%w: %s: %v", ErrNotAWorktree, ws, err)
	}
	if in.ReadLimit <= 0 {
		in.ReadLimit = DefaultReadLimit
	}
	changes, err := collectChanges(ctx, r, in)
	if err != nil {
		return FreezeResult{}, err
	}
	dec := Decision{}
	if in.Evaluate != nil {
		dec = in.Evaluate(changes)
	} else {
		for _, c := range changes {
			dec.Include = append(dec.Include, c.Path)
		}
	}
	res := FreezeResult{Changes: changes, Included: append([]string{}, dec.Include...), Blocked: dec.Blocked}
	sort.Strings(res.Included)
	if dec.Blocked {
		return res, nil
	}
	idx, err := os.CreateTemp(in.TempDir, "freeze-*.index")
	if err != nil {
		return res, err
	}
	idxPath := idx.Name()
	_ = idx.Close()
	_ = os.Remove(idxPath) // git creates it; an empty file is not a valid index
	defer os.Remove(idxPath)
	absIdx, err := filepath.Abs(idxPath)
	if err != nil {
		return res, err
	}
	env := []string{"GIT_INDEX_FILE=" + absIdx}
	if _, err := wsGit(ctx, r, in, env, nil, "read-tree", in.Base); err != nil {
		return res, err
	}
	include := map[string]bool{}
	for _, p := range res.Included {
		include[p] = true
	}
	var removals, entries bytes.Buffer
	for _, c := range changes {
		if !include[c.Path] || c.IsDir || c.IsSymlink {
			continue
		}
		if c.Status == ChangeDeleted {
			removals.WriteString(c.Path)
			removals.WriteByte(0)
			continue
		}
		var blob Result
		if c.Unread {
			blob, err = wsGit(ctx, r, in, nil, nil, "hash-object", "-w", "--", c.Path)
		} else {
			blob, err = wsGit(ctx, r, in, nil, c.New, "hash-object", "-w", "--stdin", "--path="+c.Path)
		}
		if err != nil {
			return res, err
		}
		fmt.Fprintf(&entries, "%s %s\t%s\x00", c.Mode, strings.TrimSpace(string(blob.Stdout)), c.Path)
	}
	// Removals first, so that a file replacing a directory (or the other
	// way round) does not collide with the old entries.
	if removals.Len() > 0 {
		if _, err := wsGit(ctx, r, in, env, removals.Bytes(), "update-index", "--force-remove", "-z", "--stdin"); err != nil {
			return res, err
		}
	}
	if entries.Len() > 0 {
		if _, err := wsGit(ctx, r, in, env, entries.Bytes(), "update-index", "-z", "--index-info"); err != nil {
			return res, err
		}
	}
	tree, err := wsGit(ctx, r, in, env, nil, "write-tree")
	if err != nil {
		return res, err
	}
	res.Tree = strings.TrimSpace(string(tree.Stdout))
	res.Commit, err = CommitTree(ctx, r, ws, res.Tree, []string{in.Base}, in.Message, in.Author)
	return res, err
}

// indexMode is the mode a work tree file gets in the index. Where the file
// system has no executable bit (Windows, core.filemode=false) the base mode
// is kept; elsewhere the bit decides.
func indexMode(goos string, perm os.FileMode, baseMode string) string {
	if goos == "windows" {
		if baseMode == "100755" || baseMode == "100644" {
			return baseMode
		}
		return "100644"
	}
	if perm&0o111 != 0 {
		return "100755"
	}
	return "100644"
}

func collectChanges(ctx context.Context, r Runner, in FreezeInput) ([]Change, error) {
	ws, base := in.Workspace, in.Base
	diff, err := wsGit(ctx, r, in, nil, nil, readOnly("diff", "--name-status", "-z", "--no-renames", base, "--")...)
	if err != nil {
		return nil, err
	}
	others, err := wsGit(ctx, r, in, nil, nil, readOnly("ls-files", "--others", "--exclude-standard", "-z")...)
	if err != nil {
		return nil, err
	}
	untracked := map[string]bool{}
	for _, p := range strings.Split(string(others.Stdout), "\x00") {
		if p != "" {
			untracked[p] = true
		}
	}
	byPath := map[string]*Change{}
	var order []string
	fields := strings.Split(string(diff.Stdout), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		st, p := fields[i], fields[i+1]
		if st == "" || p == "" {
			continue
		}
		s := ChangeModified
		switch st[0] {
		case 'A':
			s = ChangeAdded
		case 'D':
			// Removed from the index but still in the work tree and not
			// ignored ("git rm --cached"): the work tree content counts.
			s = ChangeDeleted
			if untracked[p] {
				s = ChangeModified
			}
		}
		if _, dup := byPath[p]; !dup {
			byPath[p] = &Change{Path: p, Status: s}
			order = append(order, p)
		}
	}
	for p := range untracked {
		if _, dup := byPath[p]; !dup {
			byPath[p] = &Change{Path: p, Status: ChangeUntracked}
			order = append(order, p)
		}
	}
	// A work tree does not check out submodules, and git does not look
	// into their folders: what a worker wrote there is in no listing above.
	// A submodule folder that is not empty counts as a change of the
	// submodule, so the gate shows it as not carried instead of losing it
	// unseen (AT77).
	subs, err := Submodules(ctx, r, ws, base)
	if err != nil {
		return nil, err
	}
	for _, s := range subs {
		if _, dup := byPath[s]; dup {
			continue
		}
		if entries, err := os.ReadDir(filepath.Join(ws, filepath.FromSlash(s))); err == nil && len(entries) > 0 {
			byPath[s] = &Change{Path: s, Status: ChangeModified}
			order = append(order, s)
		}
	}
	sort.Strings(order)
	var baseNames []string
	for _, p := range order {
		c := byPath[p]
		if c.Status == ChangeModified || c.Status == ChangeDeleted {
			baseNames = append(baseNames, base+":"+p)
		}
	}
	olds, err := ReadBlobs(ctx, r, ws, baseNames)
	if err != nil {
		return nil, err
	}
	baseModes := map[string]string{}
	if runtime.GOOS == "windows" {
		entries, err := ListTree(ctx, r, ws, base)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			baseModes[e.Path] = e.Mode
		}
	}
	out := make([]Change, 0, len(order))
	for _, p := range order {
		c := byPath[p]
		c.Old = olds[base+":"+p]
		if strings.HasSuffix(p, "/") {
			c.IsDir = true
			out = append(out, *c)
			continue
		}
		if c.Status == ChangeDeleted {
			// Not read: what is (or is not) in the work tree under this
			// name does not go into the candidate.
			out = append(out, *c)
			continue
		}
		full := filepath.Join(ws, filepath.FromSlash(p))
		fi, err := os.Lstat(full)
		switch {
		case err != nil:
			c.Status = ChangeDeleted
		case fi.Mode()&os.ModeSymlink != 0:
			c.IsSymlink = true
		case fi.IsDir():
			c.IsDir = true
		default:
			c.Size = fi.Size()
			c.Mode = indexMode(runtime.GOOS, fi.Mode().Perm(), baseModes[p])
			if c.Size > in.ReadLimit {
				c.Unread = true
				break
			}
			b, err := readAll(full, in.ReadLimit)
			if err != nil {
				return nil, err
			}
			c.New = b
		}
		out = append(out, *c)
	}
	return out, nil
}

func readAll(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}
