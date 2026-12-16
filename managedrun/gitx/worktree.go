package gitx

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Git reads the administrative directory of every work tree of a repository
// when it adds, removes or lists one, and dies on one that another git is
// still writing or removing ("failed to read .git/worktrees/<id>/commondir").
// So this process adds, removes and lists the work trees of one repository
// one at a time (worktreeLocks), and a command that died on the work tree of
// a git outside this process (the user's, or another program's) is tried
// again a few times.
var worktreeLocks sync.Map // repository key -> *sync.Mutex

// LockWorktrees takes the turn for changing the work trees of repo, for a
// caller that adds or removes them with git of its own (an agent session that
// makes its own work tree), and returns its release. It is not reentrant: no
// WorktreeAdd, WorktreeRemove or WorktreeList of the same repository before
// the release.
func LockWorktrees(repo string) func() {
	key := filepath.Clean(repo)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	m, _ := worktreeLocks.LoadOrStore(key, new(sync.Mutex))
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// worktreeTries bounds the tries of a work tree command that died on another
// git's work tree.
const worktreeTries = 5

// diedOnOtherWorktree says whether git died reading another work tree's
// administrative files.
func diedOnOtherWorktree(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ReplaceAll(err.Error(), "\\", "/")
	return strings.Contains(s, "failed to read") && strings.Contains(s, "worktrees/")
}

// runWorktreeCmd runs a work tree command of repo in its turn. again says
// whether a command that died on another git's work tree may run again
// (nil: always).
func runWorktreeCmd(ctx context.Context, r Runner, repo string, c Cmd, again func() bool) (Result, error) {
	defer LockWorktrees(repo)()
	for try := 1; ; try++ {
		res, err := r.Run(ctx, c)
		if try == worktreeTries || !diedOnOtherWorktree(err) || (again != nil && !again()) {
			return res, err
		}
		select {
		case <-ctx.Done():
			return res, err
		case <-time.After(time.Duration(try) * 50 * time.Millisecond):
		}
	}
}

// emptyOrMissing says whether dir has nothing in it.
func emptyOrMissing(dir string) bool {
	es, err := os.ReadDir(dir)
	return os.IsNotExist(err) || (err == nil && len(es) == 0)
}

// WorktreeAdd creates a work tree at dir checked out at commit. With a
// branch name it creates that branch at commit (it must not exist);
// without, the work tree is detached. dir may be an empty directory.
func WorktreeAdd(ctx context.Context, r Runner, repo, dir, commit, branch string) error {
	args := []string{"worktree", "add"}
	if branch != "" {
		args = append(args, "-b", branch)
	} else {
		args = append(args, "--detach")
	}
	args = append(args, dir, commit)
	// A git that died on another work tree died before it made anything: it
	// runs again while dir is still empty.
	_, err := runWorktreeCmd(ctx, r, repo, Cmd{Dir: repo, Args: args}, func() bool { return emptyOrMissing(dir) })
	return err
}

// WorktreeRemove removes one work tree (even if dirty) with its
// administrative files. It does not prune other work trees: a user's work
// tree on a drive that is briefly missing must stay registered.
func WorktreeRemove(ctx context.Context, r Runner, repo, dir string) error {
	_, err := runWorktreeCmd(ctx, r, repo, Cmd{Dir: repo, Args: []string{"worktree", "remove", "--force", "--force", dir}}, nil)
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
	res, err := runWorktreeCmd(ctx, r, repo, Cmd{Dir: repo, Args: []string{"worktree", "list", "--porcelain", "-z"}}, nil)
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
