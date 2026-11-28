package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/apply"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

// afterMerge matches the fast-forward of an A1 apply.
func afterMerge(args []string) bool { return len(args) > 0 && args[0] == "merge" }

// crashInApplyA1 runs a one-task run up to the apply into the checked-out
// main branch and lets the daemon die right after the fast-forward, before
// the result was looked at and recorded.
func crashInApplyA1(t *testing.T) (*world, string, string) {
	t.Helper()
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	tip := pr.Run.Manifest.Tip
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	w.c = w.controller(&crashRunner{Runner: w.repo.Runner, when: afterMerge})
	if !crashOnce(func() { w.settle(run) }) {
		t.Fatal("expected a crash")
	}
	if w.repo.Head() != tip || len(w.factsOf(run, fact.ApplyCompleted)) != 0 {
		t.Fatal("the crash must happen after the work tree moved and before the fact")
	}
	return w, run, tip
}

func applyResult(t *testing.T, w *world, run string) (fact.ApplyResultPayload, apply.Result) {
	t.Helper()
	done := w.factsOf(run, fact.ApplyCompleted)
	if len(done) != 1 {
		t.Fatalf("%d apply completions", len(done))
	}
	pl := payload[fact.ApplyResultPayload](t, done[0])
	var res apply.Result
	if err := json.Unmarshal(pl.Result, &res); err != nil {
		t.Fatal(err)
	}
	return pl, res
}

// An apply into the checked-out branch (A1) that the daemon did not get to
// verify is verified after the restart from what is there: the branch and
// the work tree are at the approved commit and the changed file is as
// approved. A file of the owner that has nothing to do with the change is
// listed, not judged: what was dirty before the apply is not known any more.
func TestE2EApplyIsVerifiedAgainAfterARestart(t *testing.T) {
	w, run, tip := crashInApplyA1(t)
	if err := os.WriteFile(filepath.Join(w.repo.Dir, "notes.local"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	pl, res := applyResult(t, w, run)
	if pr.Run.Phase != fact.PhaseApplied || pl.Mode != "A1" || !pl.Verified || !res.Verified || res.Post.Head != tip || res.Post.Target != tip ||
		strings.Join(res.Changed, ",") != "src/t01.txt" || strings.Join(res.Post.Dirty, ",") != "notes.local" || res.Suggestion != "" {
		t.Fatalf("phase %s, payload %+v, result %+v", pr.Run.Phase, pl, res)
	}
	if w.repo.Head() != tip || w.repo.Read("src/t01.txt") != "2+2=4\n" {
		t.Fatal("the recheck changed the repository")
	}
}

// When the result is not what was approved (here the applied file was
// edited before the daemon came back), the apply is still recorded as done:
// the target has moved and nothing is reset. But it is not verified, and the
// result says what differs.
func TestE2EApplyThatDiffersAfterARestartIsNotVerified(t *testing.T) {
	w, run, tip := crashInApplyA1(t)
	if err := os.WriteFile(filepath.Join(w.repo.Dir, "src", "t01.txt"), []byte("2+2=5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	pl, res := applyResult(t, w, run)
	if pr.Run.Phase != fact.PhaseApplied || pl.Verified || res.Verified ||
		!strings.Contains(res.Suggestion, "could not be verified") || !strings.Contains(res.Suggestion, "src/t01.txt") {
		t.Fatalf("phase %s, payload %+v, result %+v", pr.Run.Phase, pl, res)
	}
	// Nothing was reset: the branch is at the tip and the owner's edit is there.
	if w.repo.Head() != tip || w.repo.Read("src/t01.txt") != "2+2=5\n" {
		t.Fatal("the recheck changed the repository")
	}
}

// failingMerge is a git runner whose first fast-forward fails before it did
// anything (a lock held by another program, a full disk).
type failingMerge struct {
	gitx.Runner
	mu     sync.Mutex
	failed bool
}

func (f *failingMerge) Run(ctx context.Context, cmd gitx.Cmd) (gitx.Result, error) {
	f.mu.Lock()
	first := !f.failed && afterMerge(cmd.Args)
	if first {
		f.failed = true
	}
	f.mu.Unlock()
	if first {
		return gitx.Result{}, errors.New("fatal: Unable to create '.git/index.lock': File exists")
	}
	return f.Runner.Run(ctx, cmd)
}

// A1 with a fault: the fast-forward into the checked-out branch fails. The
// post-check sees that nothing is there, so the apply is recorded as failed
// with git's reason, nothing moved, and the run waits for the owner again.
// The same package is applied by a new approval once the fault is gone.
func TestE2EApplyFaultLeavesTheTargetAndCanBeRetried(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	tip, pkg := pr.Run.Manifest.Tip, pr.Run.FinalPackage.Digest
	w.c = w.controller(&failingMerge{Runner: w.repo.Runner})
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	failed := w.factsOf(run, fact.ApplyFailed)
	if pr.Run.Applied || pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(failed) != 1 || !strings.Contains(pr.Run.ApplyFailed, "index.lock") ||
		len(w.factsOf(run, fact.ApplyCompleted)) != 0 {
		t.Fatalf("after the fault: %s, apply_failed %q, %d failures", pr.Run.Phase, pr.Run.ApplyFailed, len(failed))
	}
	if w.repo.Head() != w.base {
		t.Fatalf("the target moved: %s", w.repo.Head())
	}
	if _, err := os.Stat(filepath.Join(w.repo.Dir, "src", "t01.txt")); err == nil {
		t.Fatal("the work tree has the change of a failed apply")
	}
	// The package is the same one; a new approval applies it.
	if pr.Run.FinalPackage.Digest != pkg {
		t.Fatal("the package changed after a failed apply")
	}
	// The same command again is the same approval (it failed); the owner approves anew.
	if _, err := w.c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "apply-again", RunID: run, PackageDigest: pkg,
		ExpectedTargetSHA: pr.Run.FinalPackage.ExpectedTargetSHA}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	pl, res := applyResult(t, w, run)
	if !pr.Run.Applied || w.repo.Head() != tip || !pl.Verified || !res.Verified || w.repo.Read("src/t01.txt") != "2+2=4\n" {
		t.Fatalf("retry: applied %v, head %s, result %+v", pr.Run.Applied, w.repo.Head(), res)
	}
}

// A3 (the result goes to its own branch, the target is not touched): the
// daemon dies right after the result branch was written. After the restart
// the apply is recorded once and verified from what is there: the result
// branch at the approved commit, the target where it was.
func TestE2EApplyToAResultBranchIsVerifiedAfterARestart(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	tip := pr.Run.Manifest.Tip
	if err := w.approveApply(run, "A3"); err != nil {
		t.Fatal(err)
	}
	w.c = w.controller(&crashRunner{Runner: w.repo.Runner, when: afterUpdateRef("refs/heads/ao/result/")})
	if !crashOnce(func() { w.settle(run) }) {
		t.Fatal("expected a crash")
	}
	branch := "refs/heads/ao/result/" + run
	if w.repo.Git("rev-parse", branch) != tip || len(w.factsOf(run, fact.ApplyCompleted)) != 0 {
		t.Fatal("the crash must happen after the result branch was written and before the fact")
	}
	w.c = w.controller(w.repo.Runner)
	pr = w.settle(run)
	pl, res := applyResult(t, w, run)
	if pr.Run.Phase != fact.PhaseApplied || pl.Mode != "A3" || !pl.Verified || !res.Verified || res.Post.Target != tip {
		t.Fatalf("phase %s, payload %+v, result %+v", pr.Run.Phase, pl, res)
	}
	if w.repo.Head() != w.base || w.repo.Git("rev-parse", branch) != tip {
		t.Fatalf("A3 moved the target: head %s", w.repo.Head())
	}

	// The same crash, and someone moved the target before the daemon came
	// back: A3 promised not to touch it, so the result is not verified.
	w2 := newWorld(t, 0, nil)
	w2.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run2 := w2.start(w2.plan(task("T01", "add", "src/t01.txt")))
	w2.settle(run2)
	if err := w2.approveApply(run2, "A3"); err != nil {
		t.Fatal(err)
	}
	w2.c = w2.controller(&crashRunner{Runner: w2.repo.Runner, when: afterUpdateRef("refs/heads/ao/result/")})
	if !crashOnce(func() { w2.settle(run2) }) {
		t.Fatal("expected a crash")
	}
	w2.repo.Write("NOTES.md", "mine\n")
	w2.repo.Commit("owner commit")
	w2.c = w2.controller(w2.repo.Runner)
	pr2 := w2.settle(run2)
	pl2, res2 := applyResult(t, w2, run2)
	if pr2.Run.Phase != fact.PhaseApplied || pl2.Verified || !strings.Contains(res2.Suggestion, "A3 must not move") {
		t.Fatalf("phase %s, payload %+v, result %+v", pr2.Run.Phase, pl2, res2)
	}
}
