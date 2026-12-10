package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
)

// deadValidation puts on disk what a validation of the run has there while
// it runs, as if the host had died in the middle of it: a one-off work tree
// of the repository's head with something a check built, and the temporary
// directory of its checks.
func deadValidation(w *world, run, id string) (tree, tmp string) {
	w.t.Helper()
	root := filepath.Join(w.dataDir, "validation")
	tree = filepath.Join(root, "ws", run, id)
	w.repo.Git("worktree", "add", "-q", "--detach", tree, w.repo.Head())
	gittest.WriteFile(w.t, tree, "build/out.o", "x")
	tmp = filepath.Join(root, "tmp", run, id)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		w.t.Fatal(err)
	}
	gittest.WriteFile(w.t, tmp, "scratch.txt", "x")
	return tree, tmp
}

// TestCleanupRemovesWhatADeadValidationLeft: the cleanup of a finished run
// also takes what validations of the run left behind when the host died
// while they ran, and says so. What another run left is not this run's.
func TestCleanupRemovesWhatADeadValidationLeft(t *testing.T) {
	w, run, _ := appliedRun(t)
	pool := filepath.Join(w.dataDir, "validation", "pool", run)
	tree, tmp := deadValidation(w, run, "val-dead")
	otherTree, otherTmp := deadValidation(w, "run-other", "val-other")

	_, rep, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{RunID: run, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Validation) != 2 || rep.Validation[0].Path != pool || rep.Validation[1].Path != tree ||
		rep.Validation[0].Action != fact.CleanupWouldRemove || rep.Validation[1].Action != fact.CleanupWouldRemove {
		t.Fatalf("dry run %+v", rep.Validation)
	}
	if !exists(tree) || !exists(tmp) || !exists(pool) {
		t.Fatal("a dry run removed something")
	}

	f, rep, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "c1", RunID: run})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Validation) != 2 || rep.Validation[1].Path != tree ||
		rep.Validation[0].Action != fact.CleanupRemoved || rep.Validation[1].Action != fact.CleanupRemoved {
		t.Fatalf("cleanup %+v", rep.Validation)
	}
	pl, err := fact.Decode[fact.WorkspacesCleanedPayload](f)
	if err != nil || len(pl.Validation) != 2 || pl.Validation[1].Path != tree {
		t.Fatalf("recorded: %v %+v", err, pl.Validation)
	}
	root := filepath.Join(w.dataDir, "validation")
	for _, dir := range []string{tree, tmp, pool, filepath.Join(root, "ws", run), filepath.Join(root, "tmp", run)} {
		if exists(dir) {
			t.Fatalf("%s is still there", dir)
		}
	}
	// The other run's leftover and the logs are where they were; the
	// repository knows its own work tree and the other run's.
	if !exists(filepath.Join(otherTree, "build", "out.o")) || !exists(otherTmp) || !exists(filepath.Join(root, "logs")) {
		t.Fatal("the cleanup took what is not this run's")
	}
	if out := w.repo.Git("worktree", "list", "--porcelain"); strings.Count(out, "worktree ") != 2 {
		t.Fatalf("work trees the repository knows:\n%s", out)
	}
	// Nothing is left to find.
	_, rep, err = w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "c2", RunID: run})
	if err != nil || len(rep.Validation) != 0 {
		t.Fatalf("second cleanup: %v %+v", err, rep.Validation)
	}
}

// TestNextValidationRemovesWhatADeadOneLeft: a run that goes on after the
// host died in a validation does not keep that validation's work tree until
// its end: it goes before the run's next validation starts.
func TestNextValidationRemovesWhatADeadOneLeft(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	tree, tmp := deadValidation(w, run, "val-dead")
	otherTree, _ := deadValidation(w, "run-other", "val-other")
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	if len(w.factsOf(run, fact.BaselineCompleted)) == 0 {
		t.Fatal("the run made no validation")
	}
	root := filepath.Join(w.dataDir, "validation")
	for _, dir := range []string{tree, tmp, filepath.Join(root, "ws", run), filepath.Join(root, "tmp", run)} {
		if exists(dir) {
			t.Fatalf("%s is still there after the run's validations", dir)
		}
	}
	if !exists(otherTree) {
		t.Fatal("a validation of this run took another run's leftover")
	}
}
