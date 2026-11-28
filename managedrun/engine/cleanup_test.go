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
	_, rep, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{RunID: run, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.DryRun || len(rep.Items) != 2 || rep.Items[0].Action != fact.CleanupWouldRemove || rep.Items[1].Action != fact.CleanupWouldRemove {
		t.Fatalf("dry run %+v", rep)
	}
	if !exists(ws1) || len(w.factsOf(run, fact.WorkspacesCleaned)) != 0 {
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
	if err != nil || f2.Seq != f.Seq || len(rep2.Items) != 2 || rep2.Items[0].Action != fact.CleanupRemoved {
		t.Fatalf("repeat: %v %+v", err, rep2)
	}
	_, rep3, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "c2", RunID: run})
	if err != nil || rep3.Items[0].Action != fact.CleanupGone || rep3.Items[1].Action != fact.CleanupGone {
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
	_, dry, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{RunID: run, DryRun: true, Dirty: engine.DirtyPreserve})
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
		if _, err := w.c.Step(ctx, run); err != nil {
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
	delete(w.worker.state, attempt)
	_, rep, err = w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "x2", RunID: run})
	if err != nil || len(rep.Items) != 1 || rep.Items[0].Action != fact.CleanupKept || !exists(ws) {
		t.Fatalf("cancelled run: %v %+v", err, rep)
	}
	_, rep, err = w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "x3", RunID: run, Dirty: engine.DirtyPreserve})
	if err != nil || rep.Items[0].Action != fact.CleanupRemoved || exists(ws) || w.file(rep.Items[0].PreservedRef, "src/t01.txt") != "half done" {
		t.Fatalf("preserve: %v %+v", err, rep)
	}
}
