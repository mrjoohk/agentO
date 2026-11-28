package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"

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
// 13.3). DryRun only reports what would happen.
type CleanupCmd struct {
	ID     string `json:"-"`
	RunID  string `json:"run_id"`
	DryRun bool   `json:"dry_run,omitempty"`
	// Dirty is DirtyKeep (default) or DirtyPreserve.
	Dirty string `json:"dirty,omitempty"`
}

// CleanupReport is what a cleanup did, or would do.
type CleanupReport struct {
	DryRun bool               `json:"dry_run"`
	Items  []fact.CleanupItem `json:"items"`
}

// Cleanup removes the work trees of a finished run that hold nothing
// beyond the run's snapshots. A work tree with other changes is kept, or
// with Dirty "preserve" committed to refs/ao/runs/<run>/preserved/<attempt>
// and then removed; paths the gate excludes (secrets, large files, build
// output) are not preserved and keep the work tree. Nothing outside the
// run's own work trees is touched. A dry run records nothing.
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
		return fact.Fact{}, CleanupReport{DryRun: true, Items: items}, err
	}
	var rep CleanupReport
	f, err := c.withReceipt(ctx, principal, "cleanup_run", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.cleanupState(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		items, err := c.cleanupItems(ctx, st, cmd)
		if err != nil {
			return fact.Fact{}, err
		}
		rep.Items = items
		return c.recordCmd(ctx, st, cmd.ID, fact.WorkspacesCleaned, "", principal, fact.WorkspacesCleanedPayload{Dirty: cmd.Dirty, Items: items})
	})
	if err == nil && rep.Items == nil {
		// A repeated command: the report is the recorded one.
		if pl, derr := fact.Decode[fact.WorkspacesCleanedPayload](f); derr == nil {
			rep.Items = pl.Items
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
	task, attempt, path, base string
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
					out = append(out, attemptTree{task: f.TaskID, attempt: pl.AttemptID, base: pl.BaseSHA})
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
		if at.path == "" {
			continue // reserved, never started: no work tree
		}
		it := fact.CleanupItem{TaskID: at.task, AttemptID: at.attempt, Path: at.path}
		if err := c.cleanupOne(ctx, st, cmd, at, &it); err != nil {
			return items, err
		}
		items = append(items, it)
	}
	return items, nil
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
