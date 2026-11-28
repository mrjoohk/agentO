// Package apply puts the approved final commit onto the local target
// branch with one of three modes and checks the result (draft 8.5, D17,
// REQ-040/041).
//
//	A1  the target branch is checked out in a work tree: fast-forward there
//	A2  the target is not checked out: update-ref with the expected old value
//	A3  only create a result branch; the owner merges
//
// Before acting it checks that the target is still at the approved base,
// that no changed path is dirty in the user's work tree and that no changed
// file is locked. After acting it verifies the target and the files. It
// never resets anything on failure; it reports the state instead.
package apply

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

// Modes.
const (
	ModeAuto = "auto"
	ModeA1   = "A1"
	ModeA2   = "A2"
	ModeA3   = "A3"
)

// Sentinel errors.
var (
	// ErrStalePrecondition means the target moved since approval.
	ErrStalePrecondition = errors.New("apply: target is not at the approved base")
	// ErrPrecheck means a pre-check failed; nothing was changed.
	ErrPrecheck = errors.New("apply: pre-check failed")
	// ErrMode means the requested mode does not fit the repository state.
	ErrMode = errors.New("apply: mode does not fit")
	// ErrPostcheck means the result could not be verified; nothing was reset.
	ErrPostcheck = errors.New("apply: post-check failed")
)

// Request asks to apply New onto TargetRef.
type Request struct {
	Repo         string
	TargetRef    string
	ExpectedOld  string
	New          string
	Mode         string
	ResultBranch string
	// LockProbe returns an error when a file cannot be opened exclusively.
	// Nil uses DefaultLockProbe.
	LockProbe func(path string) error
}

// State is a snapshot of the target before or after.
type State struct {
	Target string   `json:"target"`
	Head   string   `json:"head,omitempty"`
	Dirty  []string `json:"dirty"`
}

// Result describes what happened.
type Result struct {
	Mode       string   `json:"mode"`
	Worktree   string   `json:"worktree,omitempty"`
	Changed    []string `json:"changed"`
	Pre        State    `json:"pre"`
	Post       State    `json:"post"`
	Verified   bool     `json:"verified"`
	Suggestion string   `json:"suggestion,omitempty"`
}

// Applier applies final commits.
type Applier struct {
	Git gitx.Runner
}

// Resolve returns the effective mode and the work tree of the target (if
// any) without changing anything.
func (a Applier) Resolve(ctx context.Context, req Request) (string, string, error) {
	wts, err := gitx.WorktreeList(ctx, a.Git, req.Repo)
	if err != nil {
		return "", "", err
	}
	checkedOut := ""
	for _, w := range wts {
		if w.Branch == req.TargetRef {
			checkedOut = w.Path
		}
	}
	mode := req.Mode
	if mode == "" || mode == ModeAuto {
		mode = ModeA2
		if checkedOut != "" {
			mode = ModeA1
		}
	}
	switch mode {
	case ModeA1:
		if checkedOut == "" {
			return mode, "", fmt.Errorf("%w: %s is not checked out anywhere; use A2", ErrMode, req.TargetRef)
		}
	case ModeA2:
		if checkedOut != "" {
			return mode, checkedOut, fmt.Errorf("%w: %s is checked out in %s; use A1 so the work tree follows", ErrMode, req.TargetRef, checkedOut)
		}
	case ModeA3:
		if req.ResultBranch == "" {
			return mode, checkedOut, fmt.Errorf("%w: A3 needs a result branch", ErrMode)
		}
	default:
		return mode, checkedOut, fmt.Errorf("%w: unknown mode %q", ErrMode, mode)
	}
	return mode, checkedOut, nil
}

// Apply runs the pre-checks, the mode's action and the post-checks.
func (a Applier) Apply(ctx context.Context, req Request) (Result, error) {
	res := Result{Changed: []string{}, Pre: State{Dirty: []string{}}, Post: State{Dirty: []string{}}}
	cur, ok, err := gitx.ResolveRef(ctx, a.Git, req.Repo, req.TargetRef)
	if err != nil {
		return res, err
	}
	res.Pre.Target = cur
	if !ok || cur != req.ExpectedOld {
		return res, fmt.Errorf("%w: %s is at %s, approved base %s", ErrStalePrecondition, req.TargetRef, cur, req.ExpectedOld)
	}
	mode, wt, err := a.Resolve(ctx, req)
	res.Mode, res.Worktree = mode, wt
	if err != nil {
		return res, err
	}
	changed, err := gitx.ChangedPaths(ctx, a.Git, req.Repo, req.ExpectedOld, req.New)
	if err != nil {
		return res, err
	}
	res.Changed = changed
	if mode == ModeA1 {
		if err := a.precheckA1(ctx, req, wt, &res); err != nil {
			res.Suggestion = ModeA3
			return res, err
		}
	}
	var act error
	switch mode {
	case ModeA1:
		// --no-overwrite-ignore: an ignored file of the user in the way
		// stops the merge instead of being replaced (the pre-check should
		// have caught it already).
		_, act = a.Git.Run(ctx, gitx.Cmd{Dir: wt, Args: []string{"merge", "--ff-only", "--no-overwrite-ignore", "-q", req.New}})
	case ModeA2:
		act = gitx.UpdateRef(ctx, a.Git, req.Repo, req.TargetRef, req.New, req.ExpectedOld)
	case ModeA3:
		act = gitx.UpdateRef(ctx, a.Git, req.Repo, req.ResultBranch, req.New, "")
	}
	verr := a.postcheck(ctx, req, mode, wt, &res, true)
	if act != nil {
		if verr == nil {
			// The action reported failure but the result is in place.
			return res, nil
		}
		return res, fmt.Errorf("apply %s: %w", mode, act)
	}
	return res, verr
}

func (a Applier) precheckA1(ctx context.Context, req Request, wt string, res *Result) error {
	head, err := gitx.Out(ctx, a.Git, wt, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	res.Pre.Head = head
	if head != req.ExpectedOld {
		return fmt.Errorf("%w: work tree HEAD %s is not the approved base", ErrPrecheck, head)
	}
	dirty, err := dirtyPaths(ctx, a.Git, wt)
	if err != nil {
		return err
	}
	res.Pre.Dirty = dirty
	changed := map[string]bool{}
	for _, p := range res.Changed {
		changed[p] = true
	}
	var overlap []string
	for _, p := range dirty {
		if changed[p] {
			overlap = append(overlap, p)
		}
	}
	if len(overlap) > 0 {
		return fmt.Errorf("%w: your uncommitted changes touch files the result changes: %s", ErrPrecheck, strings.Join(overlap, ", "))
	}
	// A file the result adds must not exist in the work tree already
	// (untracked or ignored, e.g. a local config the user keeps).
	added, err := addedPaths(ctx, a.Git, req.Repo, req.ExpectedOld, req.New)
	if err != nil {
		return err
	}
	var inTheWay []string
	for _, p := range added {
		if _, err := os.Lstat(filepath.Join(wt, filepath.FromSlash(p))); err == nil {
			inTheWay = append(inTheWay, p)
		}
	}
	if len(inTheWay) > 0 {
		return fmt.Errorf("%w: files the result adds already exist in your work tree (untracked or ignored): %s", ErrPrecheck, strings.Join(inTheWay, ", "))
	}
	probe := req.LockProbe
	if probe == nil {
		probe = DefaultLockProbe
	}
	var locked []string
	for _, p := range res.Changed {
		full := filepath.Join(wt, filepath.FromSlash(p))
		if err := probe(full); err != nil && !errors.Is(err, errNotExist) {
			locked = append(locked, p)
		}
	}
	if len(locked) > 0 {
		return fmt.Errorf("%w: files are locked (close them in your editor): %s", ErrPrecheck, strings.Join(locked, ", "))
	}
	return nil
}

// Recheck is the post-check of an apply that an earlier life of the daemon
// made: the action is known to be done, but the daemon stopped before it
// looked at the result. Recheck looks now and changes nothing. It compares
// what the approval named with what is there: the target (or the A3 result
// branch) at New, and for A1 the checked-out work tree at New with the
// changed files as approved. What was dirty before the apply is not known
// any more, so unrelated work tree changes are listed (Post.Dirty) and not
// judged. A difference is an ErrPostcheck with Verified false.
func (a Applier) Recheck(ctx context.Context, req Request, mode string) (Result, error) {
	res := Result{Mode: mode, Changed: []string{}, Pre: State{Target: req.ExpectedOld, Dirty: []string{}}, Post: State{Dirty: []string{}}}
	wt := ""
	if mode == ModeA1 {
		wts, err := gitx.WorktreeList(ctx, a.Git, req.Repo)
		if err != nil {
			return res, err
		}
		for _, w := range wts {
			if w.Branch == req.TargetRef {
				wt = w.Path
			}
		}
		if wt == "" {
			return res, fmt.Errorf("%w: %s is not checked out any more", ErrPostcheck, req.TargetRef)
		}
		res.Worktree = wt
		changed, err := gitx.ChangedPaths(ctx, a.Git, req.Repo, req.ExpectedOld, req.New)
		if err != nil {
			return res, err
		}
		res.Changed = changed
	}
	return res, a.postcheck(ctx, req, mode, wt, &res, false)
}

// postcheck verifies the result of mode. dirtyKnown is false when the work
// tree's state before the apply is not known (Recheck).
func (a Applier) postcheck(ctx context.Context, req Request, mode, wt string, res *Result, dirtyKnown bool) error {
	ref := req.TargetRef
	if mode == ModeA3 {
		ref = req.ResultBranch
	}
	got, _, err := gitx.ResolveRef(ctx, a.Git, req.Repo, ref)
	if err != nil {
		return err
	}
	res.Post.Target = got
	if got != req.New {
		return fmt.Errorf("%w: %s is at %s, want %s", ErrPostcheck, ref, got, req.New)
	}
	if mode == ModeA3 {
		if t, _, _ := gitx.ResolveRef(ctx, a.Git, req.Repo, req.TargetRef); t != req.ExpectedOld {
			return fmt.Errorf("%w: A3 must not move %s", ErrPostcheck, req.TargetRef)
		}
	}
	if mode == ModeA1 {
		head, err := gitx.Out(ctx, a.Git, wt, "rev-parse", "HEAD")
		if err != nil {
			return err
		}
		res.Post.Head = head
		if head != req.New {
			return fmt.Errorf("%w: the work tree of %s is at %s, want %s", ErrPostcheck, req.TargetRef, head, req.New)
		}
		if len(res.Changed) > 0 {
			// The whole work tree is compared and the changed paths are
			// picked in Go: paths are not passed as pathspecs (a name like
			// "pages/[id].tsx" is a glob, and long lists hit the Windows
			// command-line limit).
			r, err := a.Git.Run(ctx, gitx.Cmd{Dir: wt, Args: []string{"--no-optional-locks", "diff", "--name-only", "-z", "--no-renames", req.New}})
			if err != nil {
				return err
			}
			changed := map[string]bool{}
			for _, p := range res.Changed {
				changed[p] = true
			}
			var differ []string
			for _, p := range strings.Split(string(r.Stdout), "\x00") {
				if p != "" && changed[p] {
					differ = append(differ, p)
				}
			}
			if len(differ) > 0 {
				return fmt.Errorf("%w: work tree files differ from the approved result: %s", ErrPostcheck, strings.Join(differ, ", "))
			}
		}
		dirty, err := dirtyPaths(ctx, a.Git, wt)
		if err != nil {
			return err
		}
		res.Post.Dirty = dirty
		if dirtyKnown && strings.Join(dirty, "\x00") != strings.Join(res.Pre.Dirty, "\x00") {
			return fmt.Errorf("%w: unexpected work tree changes: before %v, after %v", ErrPostcheck, res.Pre.Dirty, dirty)
		}
	}
	res.Verified = true
	return nil
}

// addedPaths lists the paths new adds compared with old.
func addedPaths(ctx context.Context, r gitx.Runner, repo, old, new string) ([]string, error) {
	res, err := r.Run(ctx, gitx.Cmd{Dir: repo, Args: []string{"diff-tree", "-r", "-z", "--name-status", "--no-renames", "--diff-filter=A", old, new}})
	if err != nil {
		return nil, err
	}
	var out []string
	fields := strings.Split(string(res.Stdout), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		if fields[i] == "A" && fields[i+1] != "" {
			out = append(out, fields[i+1])
		}
	}
	return out, nil
}

func dirtyPaths(ctx context.Context, r gitx.Runner, wt string) ([]string, error) {
	st, err := gitx.Status(ctx, r, wt)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, e := range st {
		out = append(out, e.Path)
		if e.Orig != "" {
			out = append(out, e.Orig)
		}
	}
	sort.Strings(out)
	return out, nil
}
