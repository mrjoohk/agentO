package engine_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

func resolved(t *testing.T, w *world, run string) []fact.EffectResolvedPayload {
	t.Helper()
	var out []fact.EffectResolvedPayload
	for _, f := range w.factsOf(run, fact.EffectResolved) {
		out = append(out, payload[fact.EffectResolvedPayload](t, f))
	}
	return out
}

// TestE2ECrashDuringIntegrationReconciles: the daemon dies right after it
// moved the integration ref and before it recorded the fact. After the
// restart the reconciler finds the effect done and the integration is
// recorded once, with the same commit (AT54, REQ-013).
func TestE2ECrashDuringIntegrationReconciles(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	w.c = w.controller(&crashRunner{Runner: w.repo.Runner, when: afterUpdateRef("refs/ao/runs/" + run + "/integration")})
	if !crashOnce(func() { w.settle(run) }) {
		t.Fatal("expected a crash")
	}
	tip, ok, _ := gitx.ResolveRef(ctx, w.repo.Runner, w.repo.Dir, "refs/ao/runs/"+run+"/integration")
	if !ok || len(w.factsOf(run, fact.IntegrationItemApplied)) != 0 {
		t.Fatal("the crash must happen after the ref moved and before the fact")
	}
	w.c = w.controller(w.repo.Runner) // restart
	pr := w.settle(run)
	applied := w.factsOf(run, fact.IntegrationItemApplied)
	if len(applied) != 1 || payload[fact.IntegrationPayload](t, applied[0]).Tip != tip || pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after restart: %d applied, phase %s", len(applied), pr.Run.Phase)
	}
	if res := resolved(t, w, run); len(res) != 1 || res[0].Status != "done" || res[0].Kind != string(effect.KindRefUpdate) {
		t.Fatalf("reconciler verdict: %+v", res)
	}
}

// TestE2ECrashAfterWorkspaceCreate: the daemon dies after the attempt work
// tree was created; the reconciler finds it, the attempt continues in the
// same work tree and no second work tree appears (AT04, AT54).
func TestE2ECrashAfterWorkspaceCreate(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	w.c = w.controller(&crashRunner{Runner: w.repo.Runner, when: afterWorktreeAdd(filepath.Join(w.dataDir, "worktrees"))})
	if !crashOnce(func() { w.settle(run) }) {
		t.Fatal("expected a crash")
	}
	if len(w.factsOf(run, fact.AttemptStarted)) != 0 || len(w.worker.sent) != 0 {
		t.Fatal("the crash must happen before the worker started")
	}
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if res := resolved(t, w, run); len(res) != 1 || res[0].Status != "done" || res[0].Kind != string(effect.KindWorkspaceCreate) {
		t.Fatalf("reconciler verdict: %+v", res)
	}
	if n := len(w.factsOf(run, fact.AttemptStarted)); n != 1 || len(w.worker.sends("T01")) != 1 {
		t.Fatalf("one start expected: %d facts, %d sends", n, len(w.worker.sends("T01")))
	}
	attempt := w.factsOf(run, fact.DispatchReserved)[0].AttemptID
	n := 0
	for _, line := range strings.Split(w.repo.Git("worktree", "list", "--porcelain"), "\n") {
		if strings.HasPrefix(line, "worktree ") && strings.Contains(line, attempt) {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("work trees for %s: %d", attempt, n)
	}
}

// TestE2ECrashDuringApplyReconciles: the daemon dies right after the target
// branch moved (A2: target not checked out). After the restart the apply is
// recorded once, verified again from what is there, and not repeated (AT23,
// AT54).
func TestE2ECrashDuringApplyReconciles(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.repo.Git("branch", "release", w.base)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	p := w.plan(task("T01", "add", "src/t01.txt"))
	p.Base.TargetRef = "refs/heads/release"
	run := w.start(p)
	pr := w.settle(run)
	tip := pr.Run.Manifest.Tip
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	w.c = w.controller(&crashRunner{Runner: w.repo.Runner, when: afterUpdateRef("refs/heads/release")})
	if !crashOnce(func() { w.settle(run) }) {
		t.Fatal("expected a crash")
	}
	if w.repo.Git("rev-parse", "release") != tip || len(w.factsOf(run, fact.ApplyCompleted)) != 0 {
		t.Fatal("the crash must happen after the target moved and before the fact")
	}
	w.c = w.controller(w.repo.Runner)
	pr = w.settle(run)
	done := w.factsOf(run, fact.ApplyCompleted)
	if pr.Run.Phase != fact.PhaseApplied || len(done) != 1 {
		t.Fatalf("phase %s, %d completions", pr.Run.Phase, len(done))
	}
	res := payload[fact.ApplyResultPayload](t, done[0])
	// The restart looked at the result again: the target is where the
	// approval put it.
	if res.Mode != "A2" || !res.Verified || res.New != tip {
		t.Fatalf("apply result: %+v", res)
	}
	if v := resolved(t, w, run); len(v) != 1 || v[0].Status != "done" || v[0].Kind != string(effect.KindApply) {
		t.Fatalf("reconciler verdict: %+v", v)
	}
	if w.repo.Git("rev-parse", "release") != tip || w.repo.Head() != w.base {
		t.Fatal("only the target branch moves")
	}
}

// TestE2ECancelBeforeApply: an approved apply that has not run yet is
// dropped by a cancel; nothing half-applied remains (AT62).
func TestE2ECancelBeforeApply(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	w.settle(run)
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "c", RunID: run, Reason: "not now"}); err != nil {
		t.Fatal(err)
	}
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseCancelled || pr.Run.Applied || w.repo.Head() != w.base || len(w.factsOf(run, fact.ApplyCompleted)) != 0 {
		t.Fatalf("cancel before apply: %+v", pr.Run)
	}
	recs, _ := w.effects.List(ctx, run)
	for _, r := range recs {
		if r.Kind == effect.KindApply {
			t.Fatalf("an apply effect started: %+v", r)
		}
	}
}

// TestE2EStaleApplyIsRetryable: a refused apply (target moved) leaves its
// effect not_done instead of unknown, so the run does not need an effect
// verdict (REQ-013, REQ-041).
func TestE2EStaleApplyIsRetryable(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	w.settle(run)
	w.repo.Write("NOTES.md", "mine\n")
	moved := w.repo.Commit("owner commit")
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	// Up to the refusal: left alone, the run would be rebuilt on the moved
	// target (TestE2EStaleApplyTarget).
	pr := w.stepUntil(run, fact.ApplyFailed)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || !strings.Contains(pr.Run.ApplyFailed, "not at the approved base") {
		t.Fatalf("stale apply: %s %q", pr.Run.Phase, pr.Run.ApplyFailed)
	}
	recs, _ := w.effects.List(ctx, run)
	var apply []effect.Record
	for _, r := range recs {
		if r.Kind == effect.KindApply {
			apply = append(apply, r)
		}
	}
	if len(apply) != 1 || apply[0].Status != effect.NotDone || len(pr.Run.UnknownEffects) != 0 {
		t.Fatalf("apply effect: %+v", apply)
	}
	// The owner moves the target back; the same approval can run again.
	w.repo.Git("reset", "-q", "--hard", w.base)
	if err := w.approveApply(run, "A1"); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied || w.repo.Head() != pr.Run.Manifest.Tip {
		t.Fatalf("retry: %s %q (moved %s)", pr.Run.Phase, pr.Run.ApplyFailed, moved)
	}
}

// TestE2ECancelAfterApplyCrash: the target moved, the daemon died before
// recording it, and the owner cancelled meanwhile. The apply is recorded
// anyway and the run ends applied, not cancelled (REQ-012, AT62).
func TestE2ECancelAfterApplyCrash(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.repo.Git("branch", "release", w.base)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	p := w.plan(task("T01", "add", "src/t01.txt"))
	p.Base.TargetRef = "refs/heads/release"
	run := w.start(p)
	pr := w.settle(run)
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	w.c = w.controller(&crashRunner{Runner: w.repo.Runner, when: afterUpdateRef("refs/heads/release")})
	if !crashOnce(func() { w.settle(run) }) {
		t.Fatal("expected a crash")
	}
	w.c = w.controller(w.repo.Runner)
	if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "late", RunID: run}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseApplied || len(w.factsOf(run, fact.ApplyCompleted)) != 1 {
		t.Fatalf("phase %s, completions %d", pr.Run.Phase, len(w.factsOf(run, fact.ApplyCompleted)))
	}
	if w.repo.Git("rev-parse", "release") != pr.Run.Manifest.Tip || w.repo.Git("rev-parse", "refs/ao/runs/"+run+"/applied") != pr.Run.Manifest.Tip {
		t.Fatal("target and applied ref must hold the package tip")
	}
}
