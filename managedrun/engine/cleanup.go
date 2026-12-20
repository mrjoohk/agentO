package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/envguard"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gate"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// What cleanup does with work that no snapshot holds (draft 13.3).
const (
	// DirtyKeep leaves such a work tree alone (the default).
	DirtyKeep = "keep"
	// DirtyPreserve commits it to a ref of the run first, then removes the
	// work tree.
	DirtyPreserve = "preserve"
)

// CleanupCmd removes the attempt work trees of a finished run (B19, draft
// 13.3), the branches of the attempts whose work tree is gone and the run's
// validation work tree. DryRun only reports what would happen.
type CleanupCmd struct {
	ID     string `json:"-"`
	RunID  string `json:"run_id"`
	DryRun bool   `json:"dry_run,omitempty"`
	// Dirty is DirtyKeep (default) or DirtyPreserve. It decides about a work
	// tree with changes no snapshot holds and about a branch with commits no
	// ref of the run holds.
	Dirty string `json:"dirty,omitempty"`
}

// CleanupReport is what a cleanup did, or would do.
type CleanupReport struct {
	DryRun bool               `json:"dry_run"`
	Items  []fact.CleanupItem `json:"items"`
	// Validation are the run's validation work trees that were on disk.
	Validation []fact.CleanupTree `json:"validation,omitempty"`
}

// Cleanup removes the work trees of a finished run that hold nothing
// beyond the run's snapshots. A work tree with other changes is kept, or
// with Dirty "preserve" committed to refs/ao/runs/<run>/preserved/<attempt>
// and then removed; paths the gate excludes (secrets, large files, build
// output) are not preserved and keep the work tree.
//
// The branch of an attempt goes once its work tree is gone, when it holds
// no commit of its own: it sits on the attempt's base, a ref of the run
// holds its commits, or its tree is the attempt's last snapshot. A branch
// with other commits is kept, or with Dirty "preserve" kept as
// refs/ao/runs/<run>/branches/<attempt> and then removed. The run's pooled
// validation work tree (a checkout and what the checks built) is removed.
// The session of a removed work tree ends with it; a kept work tree's
// session stays, with its agent process stopped (B12 F27).
//
// Nothing else is touched: the target, the run's refs and the validation
// logs stay. A dry run records nothing.
func (c *Controller) Cleanup(ctx context.Context, principal string, cmd CleanupCmd) (fact.Fact, CleanupReport, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch cmd.Dirty {
	case "":
		cmd.Dirty = DirtyKeep
	case DirtyKeep, DirtyPreserve:
	default:
		return fact.Fact{}, CleanupReport{}, fmt.Errorf("%w: dirty %q", ErrInvalidCommand, cmd.Dirty)
	}
	if cmd.DryRun {
		st, err := c.cleanupState(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, CleanupReport{}, err
		}
		items, err := c.cleanupItems(ctx, st, cmd)
		if err != nil {
			return fact.Fact{}, CleanupReport{DryRun: true, Items: items}, err
		}
		return fact.Fact{}, CleanupReport{DryRun: true, Items: items, Validation: c.cleanupValidation(ctx, st, cmd)}, nil
	}
	var rep CleanupReport
	f, err := c.withReceipt(ctx, principal, "cleanup_run", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.cleanupState(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		// A validation of the finished run that is still being stopped holds
		// the validation work tree: it has ended before that is removed.
		c.stopChecks(ctx, cmd.RunID, true)
		items, err := c.cleanupItems(ctx, st, cmd)
		if err != nil {
			return fact.Fact{}, err
		}
		rep.Items, rep.Validation = items, c.cleanupValidation(ctx, st, cmd)
		return c.recordCmd(ctx, st, cmd.ID, fact.WorkspacesCleaned, "", principal,
			fact.WorkspacesCleanedPayload{Dirty: cmd.Dirty, Items: items, Validation: rep.Validation})
	})
	if err == nil && rep.Items == nil {
		// A repeated command: the report is the recorded one.
		if pl, derr := fact.Decode[fact.WorkspacesCleanedPayload](f); derr == nil {
			rep.Items, rep.Validation = pl.Items, pl.Validation
		}
	}
	return f, rep, err
}

// cleanupState loads a run that is finished and has no effect in doubt.
func (c *Controller) cleanupState(ctx context.Context, runID string) (*runState, error) {
	st, err := c.load(ctx, runID)
	if err != nil {
		return nil, err
	}
	switch st.proj.Run.Phase {
	case fact.PhaseApplied, fact.PhaseCancelled:
		return st, nil
	}
	return nil, fmt.Errorf("%w: run is %s; only an applied or cancelled run is cleaned up", ErrInvalidState, st.proj.Run.Phase)
}

type attemptTree struct {
	task, attempt, path, base, branch string
	// tree is the tree of the attempt's last snapshot, "" when it has none.
	tree string
}

// attemptTrees lists the run's attempts with their current work tree, in
// start order.
func attemptTrees(st *runState) []attemptTree {
	var out []attemptTree
	idx := map[string]int{}
	for _, f := range st.facts {
		switch f.Type {
		case fact.DispatchReserved:
			if pl, err := fact.Decode[fact.DispatchReservedPayload](f); err == nil {
				if _, ok := idx[pl.AttemptID]; !ok {
					idx[pl.AttemptID] = len(out)
					out = append(out, attemptTree{task: f.TaskID, attempt: pl.AttemptID, base: pl.BaseSHA, branch: pl.Branch})
				}
			}
		case fact.AttemptStarted:
			if pl, err := fact.Decode[fact.AttemptStartedPayload](f); err == nil {
				if i, ok := idx[pl.AttemptID]; ok {
					out[i].path = pl.Workspace
				}
			}
		case fact.RepairSent:
			if pl, err := fact.Decode[fact.RepairSentPayload](f); err == nil && pl.Workspace != "" {
				if i, ok := idx[f.AttemptID]; ok {
					out[i].path = pl.Workspace
				}
			}
		case fact.CandidateFrozen:
			if pl, err := fact.Decode[fact.CandidateFrozenPayload](f); err == nil && pl.Tree != "" {
				if i, ok := idx[pl.AttemptID]; ok {
					out[i].tree = pl.Tree
				}
			}
		}
	}
	return out
}

func preservedRef(run, attempt string) string { return runRefPrefix(run) + "preserved/" + attempt }

// keptBranchRef is where a removed attempt branch's own commits stay when
// the owner asked to preserve them.
func keptBranchRef(run, attempt string) string { return runRefPrefix(run) + "branches/" + attempt }

// definitionAt is the plan version an attempt was reserved under and the
// task's definition in it. After a plan migration (AT45) a removed task is
// only in an earlier version, and a changed task's earlier attempts ran
// under its earlier definition. The plan in force is the answer otherwise.
func definitionAt(st *runState, at attemptTree) (*plan.Plan, *plan.Task, bool) {
	if len(st.proj.Run.Migrations) > 0 {
		for i, f := range st.facts {
			if f.Type != fact.DispatchReserved {
				continue
			}
			if pl, err := fact.Decode[fact.DispatchReservedPayload](f); err != nil || pl.AttemptID != at.attempt {
				continue
			}
			if inForce, _, _ := plansOf(st.facts[:i]); inForce.Seq != 0 {
				if p, pp, err := planOf(inForce); err == nil && pp.PlanDigest != st.proj.Run.PlanDigest {
					if pt, ok := p.Task(at.task); ok {
						return p, pt, true
					}
				}
			}
			break
		}
	}
	pt, ok := st.plan.Task(at.task)
	return st.plan, pt, ok
}

func (c *Controller) cleanupItems(ctx context.Context, st *runState, cmd CleanupCmd) ([]fact.CleanupItem, error) {
	items := []fact.CleanupItem{}
	for _, at := range attemptTrees(st) {
		it := fact.CleanupItem{TaskID: at.task, AttemptID: at.attempt, Path: at.path}
		if at.path == "" {
			// Reserved, never started: no work tree the run knows of. A start
			// that was cut off can still have left the branch.
			it.Action = fact.CleanupGone
		} else if err := c.cleanupOne(ctx, st, cmd, at, &it); err != nil {
			return items, err
		}
		if it.Action == fact.CleanupKept {
			c.stopKeptAgent(ctx, cmd, at, &it)
		}
		if it.Action != fact.CleanupKept {
			// The branch of a kept work tree is checked out there: it stays.
			if err := c.cleanupBranch(ctx, st, cmd, at, &it); err != nil {
				return items, err
			}
		}
		if at.path == "" && (it.BranchAction == "" || it.BranchAction == fact.CleanupGone) {
			continue // nothing of this attempt was ever there
		}
		items = append(items, it)
	}
	return items, nil
}

// stopKeptAgent stops the agent of a kept work tree's session (B12 F27): the
// run is finished, so nothing of it should keep running, while the work tree
// and the session stay for the owner. Removing a work tree ends its session;
// keeping one used to leave its agent process alive until the daemon
// stopped. A session that is still working is left alone (a cancelled run
// can leave a turn running, and cutting it off would lose what it writes),
// as is a worker that keeps no agent between turns.
func (c *Controller) stopKeptAgent(ctx context.Context, cmd CleanupCmd, at attemptTree, it *fact.CleanupItem) {
	stopper, ok := c.d.Worker.(AgentStopper)
	if !ok {
		return
	}
	switch state, err := c.d.Worker.State(ctx, at.attempt); {
	case err != nil:
		it.Agent, it.AgentReason = fact.CleanupKept, "the worker session cannot be read: "+err.Error()
		return
	case state == SessionGone:
		return // no agent is running
	case state == SessionBusy:
		it.Agent, it.AgentReason = fact.CleanupKept, "the worker session is still working"
		return
	}
	if cmd.DryRun {
		it.Agent = fact.CleanupWouldStop
		return
	}
	stopped, err := stopper.StopAgent(ctx, at.attempt)
	switch {
	case err != nil:
		it.Agent, it.AgentReason = fact.CleanupKept, "stopping it failed: "+err.Error()
	case stopped:
		it.Agent = fact.CleanupStopped
	}
}

// cleanupBranch decides and, unless it is a dry run, acts on the branch of
// an attempt whose work tree is gone or goes with this cleanup.
func (c *Controller) cleanupBranch(ctx context.Context, st *runState, cmd CleanupCmd, at attemptTree, it *fact.CleanupItem) error {
	if at.branch == "" {
		return nil
	}
	ref := "refs/heads/" + at.branch
	tip, ok, err := gitx.ResolveRef(ctx, c.d.Git, c.d.Repo, ref)
	if err != nil {
		return err
	}
	it.Branch = at.branch
	if !ok {
		it.BranchAction = fact.CleanupGone
		return nil
	}
	keep := func(reason string) error {
		it.BranchAction, it.BranchReason = fact.CleanupKept, reason
		return nil
	}
	// update-ref would delete a branch under a work tree that has it checked
	// out. The attempt's own work tree is gone by now (in a dry run: would
	// be); an entry whose directory is missing is not a checkout.
	wts, err := gitx.WorktreeList(ctx, c.d.Git, c.d.Repo)
	if err != nil {
		return keep("the work trees cannot be listed: " + err.Error())
	}
	for _, wt := range wts {
		if wt.Branch != ref || (cmd.DryRun && at.path != "" && samePath(wt.Path, at.path)) {
			continue
		}
		if _, err := os.Stat(wt.Path); err == nil {
			return keep("checked out in " + filepath.FromSlash(wt.Path))
		}
	}
	held, err := c.branchHeld(ctx, st, at, tip)
	if err != nil {
		return keep("the branch cannot be read: " + err.Error())
	}
	if !held {
		if cmd.Dirty != DirtyPreserve {
			return keep("commits that no ref of the run holds")
		}
		it.BranchRef, it.BranchCommit = keptBranchRef(st.runID, at.attempt), tip
	}
	if cmd.DryRun {
		it.BranchAction = fact.CleanupWouldRemove
		return nil
	}
	if it.BranchRef != "" {
		cur, ok, err := gitx.ResolveRef(ctx, c.d.Git, c.d.Repo, it.BranchRef)
		if err != nil {
			return err
		}
		if !ok {
			cur = ""
		}
		if cur != tip {
			if err := gitx.UpdateRef(ctx, c.d.Git, c.d.Repo, it.BranchRef, tip, cur); err != nil {
				return err
			}
		}
	}
	// Only if it still points where it was looked at.
	if err := gitx.DeleteRef(ctx, c.d.Git, c.d.Repo, ref, tip); err != nil {
		return keep("removing it failed: " + err.Error())
	}
	it.BranchAction = fact.CleanupRemoved
	return nil
}

// branchHeld reports whether an attempt branch holds nothing of its own:
// it sits on the attempt's base, its tree is the attempt's last snapshot (a
// worker that committed: the snapshot took the same content), or every
// commit above the base is reachable from a ref of the run.
func (c *Controller) branchHeld(ctx context.Context, st *runState, at attemptTree, tip string) (bool, error) {
	if tip == at.base {
		return true, nil
	}
	if at.tree != "" {
		if tree, err := gitx.TreeOf(ctx, c.d.Git, c.d.Repo, tip); err == nil && tree == at.tree {
			return true, nil
		}
	}
	refs, err := gitx.ForEachRef(ctx, c.d.Git, c.d.Repo, runRefPrefix(st.runID))
	if err != nil {
		return false, err
	}
	args := []string{"rev-list", "--count", tip, "--not"}
	if at.base != "" {
		args = append(args, at.base)
	}
	oids := make([]string, 0, len(refs))
	for _, oid := range refs {
		oids = append(oids, oid)
	}
	sort.Strings(oids)
	out, err := gitx.Out(ctx, c.d.Git, c.d.Repo, append(args, oids...)...)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "0", nil
}

// cleanupValidation removes the run's pooled validation work trees that are
// on disk (one for each validation that ran at the same time as others,
// Deps.RunValidations) and what validations of the run that did not end left
// behind (the host died while they ran). No attempt works there and no
// validation of a finished run runs; what they hold is a checkout and what
// the checks built.
func (c *Controller) cleanupValidation(ctx context.Context, st *runState, cmd CleanupCmd) []fact.CleanupTree {
	v := c.validator()
	var out []fact.CleanupTree
	for _, dir := range v.Pools(st.runID) {
		tr := fact.CleanupTree{Path: dir, Action: fact.CleanupWouldRemove}
		if !cmd.DryRun {
			if err := v.RemovePool(ctx, dir); err != nil {
				tr.Action, tr.Reason = fact.CleanupKept, "removing it failed: "+err.Error()
			} else if onDisk(dir) {
				tr.Action, tr.Reason = fact.CleanupKept, "the directory is still there"
			} else {
				tr.Action = fact.CleanupRemoved
			}
		}
		out = append(out, tr)
	}
	for _, l := range v.Leftovers(st.runID) {
		tr := fact.CleanupTree{Path: l.Path(), Action: fact.CleanupWouldRemove}
		if !cmd.DryRun {
			if err := v.RemoveLeftover(ctx, l); err != nil {
				tr.Action, tr.Reason = fact.CleanupKept, "removing it failed: "+err.Error()
			} else {
				tr.Action = fact.CleanupRemoved
			}
		}
		out = append(out, tr)
	}
	return out
}

func onDisk(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// samePath compares two paths of this machine (Windows: without case).
func samePath(x, y string) bool {
	x, y = filepath.Clean(x), filepath.Clean(y)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(x, y)
	}
	return x == y
}

// cleanupOne decides and, unless it is a dry run, acts on one work tree.
func (c *Controller) cleanupOne(ctx context.Context, st *runState, cmd CleanupCmd, at attemptTree, it *fact.CleanupItem) error {
	keep := func(reason string) error {
		it.Action, it.Reason = fact.CleanupKept, reason
		return nil
	}
	if _, err := os.Stat(at.path); errors.Is(err, os.ErrNotExist) {
		it.Action = fact.CleanupGone
		return nil
	}
	p, pt, ok := definitionAt(st, at)
	if !ok {
		return keep("the task is not in the plan")
	}
	tv := st.proj.Task(at.task)
	if tv == nil || p != st.plan {
		// A task a plan migration removed or changed (AT45): its attempt ran
		// under the version it was reserved in, with that version's scope.
		tv = &fact.TaskView{ID: at.task}
	}
	// A cancelled run can leave a turn running: what it still writes would be
	// lost between the look at the work tree and its removal.
	if state, err := c.d.Worker.State(ctx, at.attempt); err != nil {
		return keep("the worker session cannot be read: " + err.Error())
	} else if state == SessionBusy {
		return keep("the worker session is still working")
	}
	pf, err := envguard.RunPreflight(ctx, c.d.Git, at.path)
	if err != nil {
		return keep("the work tree cannot be read: " + err.Error())
	}
	tmp, err := c.dir("tmp")
	if err != nil {
		return err
	}
	// The same gate as a candidate freeze: what it excludes (secrets, large
	// files, build output) is never committed, here either.
	pol := c.gatePolicy(p, pt.ID)
	scope := gate.Scope{WriteScope: writeScope(pt, tv), ProtectedAllowed: pt.ProtectedPathsAllowed, Fold: c.d.IgnoreCase}
	var gres gate.Result
	fr, err := gitx.FreezeCandidate(ctx, c.d.Git, gitx.FreezeInput{
		Workspace: at.path, Base: at.base, TempDir: tmp, Env: guardedEnv(c.d.WorkerEnv, pf),
		Message: fmt.Sprintf("preserved work tree of %s\n\nAO-Run: %s\nAO-Task: %s\nAO-Attempt: %s\n", at.attempt, st.runID, at.task, at.attempt),
		Author:  gitx.Ident{Name: "AO managed run", Email: "managed-run@ao.local", When: c.now()},
		Evaluate: func(cs []gitx.Change) gitx.Decision {
			gres = gate.Evaluate(toGate(cs), pol, scope)
			return gitx.Decision{Include: gres.Included, Blocked: gres.Outcome == gate.OutcomeBlockedSecret}
		},
	})
	if err != nil {
		if errors.Is(err, gitx.ErrNotAWorktree) {
			return keep("not a git work tree")
		}
		return keep("the work tree cannot be read: " + err.Error())
	}
	for _, x := range gres.Excluded {
		it.Excluded = append(it.Excluded, x.Path)
	}
	sort.Strings(it.Excluded)
	saved := len(fr.Changes) == 0 || (at.tree != "" && fr.Tree == at.tree)
	switch {
	case fr.Blocked:
		return keep("a file matches a secret pattern; it is not committed")
	case saved && len(it.Excluded) == 0:
	case saved:
		// Only files the gate leaves out are left: they are not evidence
		// (build output, local settings) and go with the work tree.
	case cmd.Dirty != DirtyPreserve:
		return keep("changes that no snapshot of the run holds")
	default:
		it.PreservedRef, it.PreservedCommit = preservedRef(st.runID, at.attempt), fr.Commit
	}
	if cmd.DryRun {
		it.Action = fact.CleanupWouldRemove
		return nil
	}
	if it.PreservedRef != "" {
		cur, ok, err := gitx.ResolveRef(ctx, c.d.Git, c.d.Repo, it.PreservedRef)
		if err != nil {
			return err
		}
		if !ok {
			cur = ""
		}
		if cur != fr.Commit {
			if err := gitx.UpdateRef(ctx, c.d.Git, c.d.Repo, it.PreservedRef, fr.Commit, cur); err != nil {
				return err
			}
		}
	}
	if err := c.d.Workspaces.Remove(ctx, WorkspaceInfo{Path: at.path, AttemptID: at.attempt}); err != nil {
		return keep("removing it failed: " + err.Error())
	}
	it.Action = fact.CleanupRemoved
	return nil
}
