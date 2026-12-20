package engine_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

func appliedRun(t *testing.T) (*world, string, fact.Projection) {
	t.Helper()
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "1+2=3\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt"), task("T02", "add", "src/t02.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	// Not finished: nothing may be cleaned up, not even looked at.
	if _, _, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "early", RunID: run, DryRun: true}); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("cleanup of a running run: %v", err)
	}
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	return w, run, pr
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// branchOf is the full ref of the branch of a task's current attempt.
func branchOf(w *world, run, task string) string {
	w.t.Helper()
	pr, err := w.c.Projection(ctx, run)
	if err != nil {
		w.t.Fatal(err)
	}
	return "refs/heads/ao/mr/" + pr.Task(task).Attempt
}

func (w *world) hasRef(ref string) bool {
	w.t.Helper()
	_, ok, err := gitx.ResolveRef(ctx, w.repo.Runner, w.repo.Dir, ref)
	if err != nil {
		w.t.Fatal(err)
	}
	return ok
}

// TestCleanupRemovesSavedWorkTrees: after a run is applied its attempt work
// trees hold nothing the snapshots do not; a dry run lists them, a cleanup
// removes them and nothing else, and the evidence refs stay (AT20, draft
// 13.3).
func TestCleanupRemovesSavedWorkTrees(t *testing.T) {
	w, run, pr := appliedRun(t)
	ws1, ws2 := pr.Task("T01").Workspace, pr.Task("T02").Workspace
	if !exists(ws1) || !exists(ws2) {
		t.Fatalf("work trees %q %q", ws1, ws2)
	}
	head := w.repo.Head()
	// T02's worker committed its work on the attempt branch: the snapshot
	// took the same content, so the branch holds nothing of its own.
	w.repo.GitIn(ws2, "add", "-A")
	w.repo.GitIn(ws2, "commit", "-q", "-m", "worker commit")
	b1, b2 := branchOf(w, run, "T01"), branchOf(w, run, "T02")
	if !w.hasRef(b1) || !w.hasRef(b2) || w.repo.Git("rev-parse", b1) == w.repo.Git("rev-parse", b2) {
		t.Fatalf("attempt branches %s %s", b1, b2)
	}
	pool := filepath.Join(w.dataDir, "validation", "pool", run)
	if !exists(pool) {
		t.Fatalf("no validation work tree at %s", pool)
	}
	_, rep, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{RunID: run, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.DryRun || len(rep.Items) != 2 || rep.Items[0].Action != fact.CleanupWouldRemove || rep.Items[1].Action != fact.CleanupWouldRemove {
		t.Fatalf("dry run %+v", rep)
	}
	if rep.Items[0].BranchAction != fact.CleanupWouldRemove || rep.Items[1].BranchAction != fact.CleanupWouldRemove || "refs/heads/"+rep.Items[0].Branch != b1 ||
		len(rep.Validation) != 1 || rep.Validation[0].Action != fact.CleanupWouldRemove || rep.Validation[0].Path != pool {
		t.Fatalf("dry run of branches and the validation work tree %+v", rep)
	}
	if !exists(ws1) || !exists(pool) || !w.hasRef(b1) || len(w.factsOf(run, fact.WorkspacesCleaned)) != 0 {
		t.Fatal("a dry run changed something")
	}
	if _, _, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "c1", RunID: run, Dirty: "burn"}); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("bad dirty value: %v", err)
	}
	f, rep, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "c1", RunID: run})
	if err != nil {
		t.Fatal(err)
	}
	if f.Type != fact.WorkspacesCleaned || len(rep.Items) != 2 || rep.Items[0].Action != fact.CleanupRemoved || rep.Items[1].Action != fact.CleanupRemoved ||
		rep.Items[0].PreservedRef != "" {
		t.Fatalf("cleanup %+v", rep)
	}
	if exists(ws1) || exists(ws2) {
		t.Fatal("work trees are still there")
	}
	// The attempt branches and the validation work tree go with them; the
	// validation logs stay.
	if rep.Items[0].BranchAction != fact.CleanupRemoved || rep.Items[1].BranchAction != fact.CleanupRemoved || rep.Items[1].BranchRef != "" || w.hasRef(b1) || w.hasRef(b2) {
		t.Fatalf("attempt branches %+v", rep.Items)
	}
	if len(rep.Validation) != 1 || rep.Validation[0].Action != fact.CleanupRemoved || exists(pool) || !exists(filepath.Join(w.dataDir, "validation", "logs")) {
		t.Fatalf("validation work tree %+v", rep.Validation)
	}
	if out := w.repo.Git("worktree", "list", "--porcelain"); strings.Count(out, "worktree ") != 1 {
		t.Fatalf("work trees left registered:\n%s", out)
	}
	// The user's repository and the evidence are untouched.
	if w.repo.Head() != head || !exists(filepath.Join(w.repo.Dir, "src", "t01.txt")) {
		t.Fatal("cleanup touched the target")
	}
	for _, id := range []string{"T01", "T02"} {
		if !gitx.IsCommit(ctx, w.repo.Runner, w.repo.Dir, pr.Task(id).Snapshot) {
			t.Fatalf("snapshot of %s is gone", id)
		}
	}
	// The same command again is the same fact; a new one finds nothing.
	f2, rep2, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "c1", RunID: run})
	if err != nil || f2.Seq != f.Seq || len(rep2.Items) != 2 || rep2.Items[0].Action != fact.CleanupRemoved ||
		rep2.Items[0].BranchAction != fact.CleanupRemoved || len(rep2.Validation) != 1 {
		t.Fatalf("repeat: %v %+v", err, rep2)
	}
	_, rep3, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "c2", RunID: run})
	if err != nil || rep3.Items[0].Action != fact.CleanupGone || rep3.Items[1].Action != fact.CleanupGone ||
		rep3.Items[0].BranchAction != fact.CleanupGone || len(rep3.Validation) != 0 {
		t.Fatalf("second cleanup: %v %+v", err, rep3)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied || strings.Join(pr.Run.AllowedActions, ",") != fact.ActionCleanupRun {
		t.Fatalf("after cleanup: %+v", pr.Run)
	}
}

// TestCleanupKeepsOrPreservesUnsavedWork: a work tree with changes no
// snapshot holds is kept; with "preserve" its changes go to a ref of the run
// before it is removed. Ignored files (build output) go with the work tree.
func TestCleanupKeepsOrPreservesUnsavedWork(t *testing.T) {
	w, run, pr := appliedRun(t)
	ws1, ws2 := pr.Task("T01").Workspace, pr.Task("T02").Workspace
	// Work left after the last snapshot of T01, and build output in T02.
	if err := os.WriteFile(filepath.Join(ws1, "src", "t01.txt"), []byte("2+2=4\n3+3=6\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws2, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws2, "build", "out.bin"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A dry run says the kept work tree's agent would be stopped, and stops
	// nothing (B12 F27).
	_, dry, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{RunID: run, DryRun: true})
	if err != nil || dry.Items[0].Action != fact.CleanupKept || dry.Items[0].Agent != fact.CleanupWouldStop || dry.Items[1].Agent != "" || len(w.worker.stops) != 0 {
		t.Fatalf("dry keep: %v %+v, stops %v", err, dry, w.worker.stops)
	}
	_, rep, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "k1", RunID: run})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Items[0].Action != fact.CleanupKept || !strings.Contains(rep.Items[0].Reason, "no snapshot") || rep.Items[1].Action != fact.CleanupRemoved {
		t.Fatalf("keep: %+v", rep)
	}
	if !exists(ws1) || exists(ws2) {
		t.Fatal("the unsaved work tree was removed, or the saved one kept")
	}
	// The kept work tree's session stays, its agent stopped; the removed one's
	// session ended with its work tree, so its agent is not stopped apart.
	if rep.Items[0].Agent != fact.CleanupStopped || rep.Items[1].Agent != "" || len(w.worker.stops) != 1 || w.worker.stops[0] != rep.Items[0].AttemptID {
		t.Fatalf("agents: %+v, stops %v", rep.Items, w.worker.stops)
	}
	// Once stopped, a later cleanup has no agent to stop.
	if _, again, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "k1b", RunID: run}); err != nil || again.Items[0].Action != fact.CleanupKept || again.Items[0].Agent != "" || len(w.worker.stops) != 1 {
		t.Fatalf("again: %v %+v, stops %v", err, again, w.worker.stops)
	}
	_, dry, err = w.c.Cleanup(ctx, "owner", engine.CleanupCmd{RunID: run, DryRun: true, Dirty: engine.DirtyPreserve})
	if err != nil || dry.Items[0].Action != fact.CleanupWouldRemove || dry.Items[0].PreservedRef == "" || !exists(ws1) {
		t.Fatalf("dry preserve: %v %+v", err, dry)
	}
	if _, ok, _ := gitx.ResolveRef(ctx, w.repo.Runner, w.repo.Dir, dry.Items[0].PreservedRef); ok {
		t.Fatal("a dry run made the preserved ref")
	}
	_, rep, err = w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "k2", RunID: run, Dirty: engine.DirtyPreserve})
	if err != nil {
		t.Fatal(err)
	}
	it := rep.Items[0]
	if it.Action != fact.CleanupRemoved || it.PreservedRef != "refs/ao/runs/"+run+"/preserved/"+it.AttemptID || exists(ws1) {
		t.Fatalf("preserve: %+v", rep)
	}
	// file returns the content without its last line break.
	if got := w.file(it.PreservedRef, "src/t01.txt"); got != "2+2=4\n3+3=6" {
		t.Fatalf("preserved content %q", got)
	}
	if rep.Items[1].Action != fact.CleanupGone {
		t.Fatalf("second item %+v", rep.Items[1])
	}
}

// TestCleanupCancelledRun: a cancelled run's started work trees are cleaned
// up the same way; work the worker left without a snapshot is kept.
func TestCleanupCancelledRun(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	var ws string
	for i := 0; i < 50 && ws == ""; i++ {
		if _, err := w.step(ctx, run); err != nil {
			t.Fatal(err)
		}
		pr, _ := w.c.Projection(ctx, run)
		ws = pr.Task("T01").Workspace
	}
	if ws == "" {
		t.Fatal("no work tree")
	}
	if err := os.WriteFile(filepath.Join(ws, "src", "t01.txt"), []byte("half done\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "x1", RunID: run, Reason: "stop"}); err != nil {
		t.Fatal(err)
	}
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseCancelled {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	// A turn that still runs may write more: nothing is removed, preserve or not.
	attempt := w.settle(run).Task("T01").Attempt
	w.worker.state[attempt] = engine.SessionBusy
	_, rep, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "x1b", RunID: run, Dirty: engine.DirtyPreserve})
	if err != nil || len(rep.Items) != 1 || rep.Items[0].Action != fact.CleanupKept || !strings.Contains(rep.Items[0].Reason, "still working") || !exists(ws) {
		t.Fatalf("busy session: %v %+v", err, rep)
	}
	// Nor is its agent stopped: that would cut the turn off (B12 F27).
	if it := rep.Items[0]; it.Agent != fact.CleanupKept || !strings.Contains(it.AgentReason, "still working") || len(w.worker.stops) != 0 {
		t.Fatalf("busy agent: %+v, stops %v", it, w.worker.stops)
	}
	delete(w.worker.state, attempt)
	// A stop that fails leaves the agent, and says why.
	w.worker.stopErr = errors.New("no controller")
	_, rep, err = w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "x2a", RunID: run})
	if err != nil || rep.Items[0].Action != fact.CleanupKept || rep.Items[0].Agent != fact.CleanupKept || rep.Items[0].AgentReason != "stopping it failed: no controller" {
		t.Fatalf("failed stop: %v %+v", err, rep)
	}
	w.worker.stopErr = nil
	_, rep, err = w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "x2", RunID: run})
	if err != nil || len(rep.Items) != 1 || rep.Items[0].Action != fact.CleanupKept || !exists(ws) {
		t.Fatalf("cancelled run: %v %+v", err, rep)
	}
	if rep.Items[0].Agent != fact.CleanupStopped || len(w.worker.stops) != 1 || w.worker.stops[0] != attempt {
		t.Fatalf("kept agent: %+v, stops %v", rep.Items[0], w.worker.stops)
	}
	_, rep, err = w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "x3", RunID: run, Dirty: engine.DirtyPreserve})
	if err != nil || rep.Items[0].Action != fact.CleanupRemoved || exists(ws) || w.file(rep.Items[0].PreservedRef, "src/t01.txt") != "half done" {
		t.Fatalf("preserve: %v %+v", err, rep)
	}
}

// TestCleanupKeepsOrPreservesABranchOfItsOwn: an attempt branch goes only
// when its work tree is gone and it holds no commit of its own. A branch
// with commits that no ref of the run holds is kept, or with "preserve" kept
// as a ref of the run and then removed. A branch that is checked out
// somewhere stays.
func TestCleanupKeepsOrPreservesABranchOfItsOwn(t *testing.T) {
	w, run, pr := appliedRun(t)
	ws1 := pr.Task("T01").Workspace
	b1, b2 := branchOf(w, run, "T01"), branchOf(w, run, "T02")
	// The worker went on after its last snapshot and committed that.
	if err := os.WriteFile(filepath.Join(ws1, "src", "t01.txt"), []byte("2+2=4\n3+3=6\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.repo.GitIn(ws1, "add", "-A")
	w.repo.GitIn(ws1, "commit", "-q", "-m", "after the snapshot")
	tip := w.repo.Git("rev-parse", b1)
	_, rep, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "b1", RunID: run})
	if err != nil {
		t.Fatal(err)
	}
	// The work tree is kept, so its branch is not looked at; T02 goes whole.
	if rep.Items[0].Action != fact.CleanupKept || rep.Items[0].BranchAction != "" || !w.hasRef(b1) ||
		rep.Items[1].Action != fact.CleanupRemoved || rep.Items[1].BranchAction != fact.CleanupRemoved || w.hasRef(b2) {
		t.Fatalf("kept work tree: %+v", rep.Items)
	}
	// The work tree goes some other way: the branch alone is left.
	w.repo.Git("worktree", "remove", "--force", ws1)
	_, rep, err = w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "b2", RunID: run})
	if err != nil {
		t.Fatal(err)
	}
	it := rep.Items[0]
	if it.Action != fact.CleanupGone || it.BranchAction != fact.CleanupKept || !strings.Contains(it.BranchReason, "no ref of the run") || !w.hasRef(b1) {
		t.Fatalf("a branch of its own: %+v", it)
	}
	if rep.Items[1].BranchAction != fact.CleanupGone {
		t.Fatalf("second item %+v", rep.Items[1])
	}
	// Checked out in another work tree: it stays whatever the owner asks.
	other := filepath.Join(t.TempDir(), "other")
	w.repo.Git("worktree", "add", "-q", other, strings.TrimPrefix(b1, "refs/heads/"))
	_, rep, err = w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "b3", RunID: run, Dirty: engine.DirtyPreserve})
	if err != nil || rep.Items[0].BranchAction != fact.CleanupKept || !strings.Contains(rep.Items[0].BranchReason, "checked out in") || !w.hasRef(b1) {
		t.Fatalf("checked out branch: %v %+v", err, rep.Items[0])
	}
	w.repo.Git("worktree", "remove", "--force", other)
	_, dry, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{RunID: run, DryRun: true, Dirty: engine.DirtyPreserve})
	if err != nil || dry.Items[0].BranchAction != fact.CleanupWouldRemove || dry.Items[0].BranchRef == "" || !w.hasRef(b1) || w.hasRef(dry.Items[0].BranchRef) {
		t.Fatalf("dry preserve: %v %+v", err, dry.Items[0])
	}
	_, rep, err = w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "b4", RunID: run, Dirty: engine.DirtyPreserve})
	if err != nil {
		t.Fatal(err)
	}
	it = rep.Items[0]
	if it.BranchAction != fact.CleanupRemoved || it.BranchRef != "refs/ao/runs/"+run+"/branches/"+it.AttemptID || it.BranchCommit != tip || w.hasRef(b1) {
		t.Fatalf("preserve: %+v", it)
	}
	if got := w.repo.Git("rev-parse", it.BranchRef); got != tip {
		t.Fatalf("kept branch ref at %s, want %s", got, tip)
	}
	if got := w.file(it.BranchRef, "src/t01.txt"); got != "2+2=4\n3+3=6" {
		t.Fatalf("kept branch content %q", got)
	}
}
