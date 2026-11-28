package gitx

import (
	"context"
	"strings"
)

// WorktreeAdd creates a work tree at dir checked out at commit. With a
// branch name it creates that branch at commit (it must not exist);
// without, the work tree is detached.
func WorktreeAdd(ctx context.Context, r Runner, repo, dir, commit, branch string) error {
	args := []string{"worktree", "add"}
	if branch != "" {
		args = append(args, "-b", branch)
	} else {
		args = append(args, "--detach")
	}
	args = append(args, dir, commit)
	_, err := r.Run(ctx, Cmd{Dir: repo, Args: args})
	return err
}

// WorktreeRemove removes one work tree (even if dirty) with its
// administrative files. It does not prune other work trees: a user's work
// tree on a drive that is briefly missing must stay registered.
func WorktreeRemove(ctx context.Context, r Runner, repo, dir string) error {
	_, err := r.Run(ctx, Cmd{Dir: repo, Args: []string{"worktree", "remove", "--force", "--force", dir}})
	return err
}

// Worktree is one entry of "worktree list --porcelain".
type Worktree struct {
	Path     string
	Head     string
	Branch   string // full ref, e.g. refs/heads/main; empty when detached
	Bare     bool
	Detached bool
}

// WorktreeList lists the work trees of the repository.
func WorktreeList(ctx context.Context, r Runner, repo string) ([]Worktree, error) {
	res, err := r.Run(ctx, Cmd{Dir: repo, Args: []string{"worktree", "list", "--porcelain", "-z"}})
	if err != nil {
		return nil, err
	}
	var out []Worktree
	var cur *Worktree
	for _, f := range strings.Split(string(res.Stdout), "\x00") {
		switch {
		case f == "":
			if cur != nil {
				out = append(out, *cur)
				cur = nil
			}
		case strings.HasPrefix(f, "worktree "):
			if cur != nil {
				out = append(out, *cur)
			}
			cur = &Worktree{Path: strings.TrimPrefix(f, "worktree ")}
		case cur == nil:
		case strings.HasPrefix(f, "HEAD "):
			cur.Head = strings.TrimPrefix(f, "HEAD ")
		case strings.HasPrefix(f, "branch "):
			cur.Branch = strings.TrimPrefix(f, "branch ")
		case f == "bare":
			cur.Bare = true
		case f == "detached":
			cur.Detached = true
		}
	}
	if cur != nil {
		out = append(out, *cur)
	}
	return out, nil
}

// StatusEntry is one "status --porcelain=v1 -z" entry.
type StatusEntry struct {
	XY   string
	Path string
	Orig string // rename/copy source
}

// Status lists changed, staged and untracked paths of a work tree (ignored
// files are not listed). It does not refresh the index.
func Status(ctx context.Context, r Runner, dir string) ([]StatusEntry, error) {
	res, err := r.Run(ctx, Cmd{Dir: dir, Args: readOnly("status", "--porcelain=v1", "-z", "--untracked-files=all")})
	if err != nil {
		return nil, err
	}
	fields := strings.Split(string(res.Stdout), "\x00")
	var out []StatusEntry
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		e := StatusEntry{XY: f[:2], Path: f[3:]}
		// A rename or copy (in the index or, after "git add -N", in the
		// work tree) is followed by its source path.
		if e.XY[0] == 'R' || e.XY[0] == 'C' || e.XY[1] == 'R' || e.XY[1] == 'C' {
			if i+1 < len(fields) {
				e.Orig = fields[i+1]
				i++
			}
		}
		out = append(out, e)
	}
	return out, nil
}
