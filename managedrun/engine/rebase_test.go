package engine_test

import (
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
)

// stepUntil steps the run until it has a fact of type typ.
func (w *world) stepUntil(run string, typ fact.Type) fact.Projection {
	w.t.Helper()
	for i := 0; i < 20 && len(w.factsOf(run, typ)) == 0; i++ {
		if _, err := w.step(ctx, run); err != nil {
			w.t.Fatal(err)
		}
	}
	if len(w.factsOf(run, typ)) == 0 {
		w.t.Fatalf("no %s", typ)
	}
	pr, _ := w.c.Projection(ctx, run)
	return pr
}

// rebasedVersions counts the manifest versions rebuilt on a moved target.
func (w *world) rebasedVersions(run string) int {
	n := 0
	for _, f := range w.factsOf(run, fact.ManifestRebuilt) {
		if pl, _ := fact.Decode[fact.IntegrationPayload](f); pl.RebasedFrom != "" {
			n++
		}
	}
	return n
}

// TestE2EStaleApplyTarget: the owner committed to main after the package
// was built. The approved apply is refused and nothing moves (AT22); the
// run is then rebuilt on the moved main, validated there and offered as a
// new package, which applies on top of the owner's commit (draft 8.5).
func TestE2EStaleApplyTarget(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	old := w.settle(run).Run.FinalPackage
	w.repo.Write("NOTES.md", "mine\n")
	mine := w.repo.Commit("owner commit")
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	pr := w.stepUntil(run, fact.ApplyFailed)
	if pr.Run.Applied || pr.Run.ApplyFailed == "" || w.repo.Head() != mine {
		t.Fatalf("stale apply: %+v", pr.Run)
	}
	// The failure says where the target is and what comes next (B12 F18).
	h := pr.Run.ApplyHint
	if h == nil || h.Kind != fact.ApplyHintTargetMoved || h.Target != "refs/heads/main" || h.Base != w.base || h.At != mine ||
		!strings.Contains(h.Text, "the run is rebuilt on it") || !strings.Contains(h.Text, "put refs/heads/main back at "+w.base[:12]) {
		t.Fatalf("hint after the stale apply: %+v", h)
	}
	if pl := payload[fact.ApplyResultPayload](t, w.factsOf(run, fact.ApplyFailed)[0]); !pl.TargetMoved || pl.TargetAt != mine {
		t.Fatalf("failure fact: %+v", pl)
	}
	if !strings.HasPrefix(pr.Run.WaitReason, "apply_failed: ") {
		t.Fatalf("wait reason after the stale apply: %q", pr.Run.WaitReason)
	}

	// While the run rebuilt on main is validated again, the hint says the
	// new package is still to come (B12 F24).
	for i := 0; i < 20 && w.rebasedVersions(run) == 0; i++ {
		if _, err := w.step(ctx, run); err != nil {
			t.Fatal(err)
		}
	}
	pr, _ = w.c.Projection(ctx, run)
	if h := pr.Run.ApplyHint; pr.Run.Phase == fact.PhaseAwaitingApplyApproval || h == nil || h.Kind != fact.ApplyHintRebased ||
		!strings.Contains(h.Text, "is validated again; approve the new package when it is ready") {
		t.Fatalf("hint while the rebuilt run is validated: phase %s, hint %+v", pr.Run.Phase, h)
	}

	// The run is rebuilt on main as it is now and comes back for approval.
	pr = w.settle(run)
	pkg := pr.Run.FinalPackage
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Manifest.Base != mine || pkg.ExpectedTargetSHA != mine ||
		pkg.Digest == old.Digest || w.repo.Head() != mine {
		t.Fatalf("after the rebuild: phase %s, manifest base %s, package %+v", pr.Run.Phase, pr.Run.Manifest.Base, pkg)
	}
	if w.repo.Git("rev-parse", pkg.Tip+"^") != mine || w.file(pkg.Tip, "NOTES.md") != "mine" || w.file(pkg.Tip, "src/t01.txt") != "2+2=4" {
		t.Fatalf("rebuilt tip %s does not sit on the owner's commit", pkg.Tip)
	}
	// Once the new package is there, the hint says so (B12 F24).
	if h := pr.Run.ApplyHint; h == nil || h.Kind != fact.ApplyHintRebased || h.Base != w.base || h.At != mine ||
		!strings.Contains(h.Text, "validated again; the new package is ready: approve it, or cancel the run") {
		t.Fatalf("hint after the rebuild: %+v", h)
	}
	// The new package waits for its own approval: the failure was of the
	// package before (B12 F21).
	if pr.Run.WaitReason != "" || pr.Run.ApplyFailed != "" {
		t.Fatalf("after the rebuild: wait reason %q, apply failed %q", pr.Run.WaitReason, pr.Run.ApplyFailed)
	}
	if w.rebasedVersions(run) != 1 {
		t.Fatalf("rebuilt %d times", w.rebasedVersions(run))
	}
	// The new base got its own baseline, and the rebuilt result passed the
	// integration and the final validation there.
	onMine := false
	for _, f := range w.factsOf(run, fact.BaselineCompleted) {
		onMine = onMine || payload[fact.ValidationPayload](t, f).Commit == mine
	}
	if !onMine || pr.Run.Manifest.PassedVersion != pr.Run.Manifest.Version || pr.Run.Manifest.FinalVersion != pr.Run.Manifest.Version {
		t.Fatalf("validation on the new base: baseline %v, manifest %+v", onMine, pr.Run.Manifest)
	}
	if !strings.Contains(string(pkg.Package), "rebuilt on "+mine[:12]) {
		t.Fatalf("the package does not say it was rebuilt: %s", pkg.Package)
	}

	// The package built before the move is not approvable any more.
	if _, err := w.c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "old-package", RunID: run, PackageDigest: old.Digest,
		ExpectedTargetSHA: old.ExpectedTargetSHA}); !engine.IsStale(err) {
		t.Fatalf("approval of the old package: %v", err)
	}
	if err := w.approveApply(run, "A1"); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); !pr.Run.Applied || pr.Run.ApplyHint != nil || w.repo.Head() != pkg.Tip {
		t.Fatalf("apply of the rebuilt package: applied %v, hint %+v", pr.Run.Applied, pr.Run.ApplyHint)
	}
}

// TestE2ERebaseConflictKeepsThePackage: the owner changed the lines the run
// changed. The rebuild conflicts; the run stays on its base with its
// package and says so. Each refused approval tries once more; once main is
// put back, the package applies as it is.
func TestE2ERebaseConflictKeepsThePackage(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/base.txt": "1+1=2\n5+5=10\n"}))
	run := w.start(w.plan(task("T01", "extend base", "src/base.txt")))
	old := w.settle(run).Run.FinalPackage
	w.repo.Write("src/base.txt", "1+1=2\n3+3=6\n")
	mine := w.repo.Commit("owner edits the same place")
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	pr := w.settle(run)
	h := pr.Run.ApplyHint
	if pr.Run.Applied || w.repo.Head() != mine || pr.Run.Phase != fact.PhaseAwaitingApplyApproval ||
		pr.Run.Manifest.Base != w.base || pr.Run.FinalPackage.Digest != old.Digest {
		t.Fatalf("after the conflict: phase %s, base %s, package %s", pr.Run.Phase, pr.Run.Manifest.Base, pr.Run.FinalPackage.Digest)
	}
	if h == nil || h.Kind != fact.ApplyHintRebaseFailed || h.Stage != fact.RebaseStageRebuild || h.Base != w.base || h.At != mine ||
		len(h.Paths) != 1 || h.Paths[0] != "src/base.txt" || !strings.Contains(h.Text, "Put refs/heads/main back at "+w.base[:12]) {
		t.Fatalf("hint after the conflict: %+v", h)
	}
	if len(w.factsOf(run, fact.TargetRebaseFailed)) != 1 || len(w.factsOf(run, fact.ManifestRebuilt)) != 0 {
		t.Fatal("a conflicting rebuild must leave the manifest alone")
	}
	// Approving again is refused for the moved target and tries once more.
	if _, err := w.c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "again", RunID: run, PackageDigest: old.Digest,
		ExpectedTargetSHA: old.ExpectedTargetSHA}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Applied || len(w.factsOf(run, fact.TargetRebaseFailed)) != 2 {
		t.Fatalf("second try: applied %v, %d failures", pr.Run.Applied, len(w.factsOf(run, fact.TargetRebaseFailed)))
	}
	w.repo.Git("branch", "owner-edit", mine)
	w.repo.Git("reset", "-q", "--hard", w.base)
	if err := w.approveApply(run, "A1"); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); !pr.Run.Applied || pr.Run.ApplyHint != nil || w.repo.Head() != old.Tip {
		t.Fatalf("after main was put back: applied %v, hint %+v", pr.Run.Applied, pr.Run.ApplyHint)
	}
}

// TestE2ERebaseThatFailsValidationGoesBack: the rebuild on the owner's
// commit merges but fails a check that passes on either side alone (the
// global budget). The run goes back to its old base, whose validation is
// reused, and is offered there again with the reason.
func TestE2ERebaseThatFailsValidationGoesBack(t *testing.T) {
	w := newWorld(t, 10, nil) // base 2 + run 4 = 6; owner 5 more: 7 alone, 11 together
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	old := w.settle(run).Run.FinalPackage
	w.repo.Write("src/owner.txt", "2+3=5\n")
	mine := w.repo.Commit("owner commit")
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	pr := w.settle(run)
	if pr.Run.Applied || w.repo.Head() != mine || pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Manifest.Base != w.base ||
		pr.Run.FinalPackage.ExpectedTargetSHA != w.base || pr.Run.FinalPackage.Tip != old.Tip {
		t.Fatalf("after the failed rebuild: phase %s, hold %q, base %s, package %+v", pr.Run.Phase, pr.Run.HoldReason, pr.Run.Manifest.Base, pr.Run.FinalPackage)
	}
	h := pr.Run.ApplyHint
	if h == nil || h.Kind != fact.ApplyHintRebaseFailed || h.Stage != fact.RebaseStageIntegration || h.At != mine ||
		!strings.Contains(h.Reason, "fail") {
		t.Fatalf("hint after the failed rebuild: %+v", h)
	}
	rebuilt := w.factsOf(run, fact.ManifestRebuilt)
	if len(rebuilt) != 2 || w.rebasedVersions(run) != 1 {
		t.Fatalf("want the rebuild and the way back, got %d versions", len(rebuilt))
	}
	vs := w.factsOf(run, fact.IntegrationValidated)
	var back fact.ValidationPayload
	for _, f := range vs {
		if pl := payload[fact.ValidationPayload](t, f); !pl.Final && pl.Version == pr.Run.Manifest.Version {
			back = pl
		}
	}
	if back.Outcome != "pass" || back.ReusedFrom == "" {
		t.Fatalf("the old content's validation should be reused: %+v", back)
	}
	w.repo.Git("branch", "owner-notes", mine)
	w.repo.Git("reset", "-q", "--hard", w.base)
	if err := w.approveApply(run, "A1"); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); !pr.Run.Applied || w.repo.Head() != old.Tip {
		t.Fatalf("after main was put back: applied %v, head %s", pr.Run.Applied, w.repo.Head())
	}
}

// TestE2ERebaseCrashAfterRefMove: the daemon dies right after it moved the
// integration ref to the rebuilt tip. The next start records the same
// rebuild once, without a ref-tamper hold.
func TestE2ERebaseCrashAfterRefMove(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	w.settle(run)
	w.repo.Write("NOTES.md", "mine\n")
	mine := w.repo.Commit("owner commit")
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	w.c = w.controller(&crashRunner{Runner: w.repo.Runner, when: afterUpdateRef("/integration")})
	if !crashOnce(func() { w.settle(run) }) {
		t.Fatal("expected the crash after the integration ref moved")
	}
	if w.rebasedVersions(run) != 0 {
		t.Fatal("the crash came before the fact")
	}
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	if w.rebasedVersions(run) != 1 || pr.Run.HoldReason != "" || pr.Run.Phase != fact.PhaseAwaitingApplyApproval ||
		pr.Run.FinalPackage.ExpectedTargetSHA != mine {
		t.Fatalf("after the restart: %d rebuilds, phase %s, hold %q", w.rebasedVersions(run), pr.Run.Phase, pr.Run.HoldReason)
	}
}
