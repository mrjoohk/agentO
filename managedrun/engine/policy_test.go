package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
)

func policy(version, content string) engine.PolicyRef {
	return engine.PolicyRef{Version: version, Digest: digest.OfBytes([]byte(content))}
}

// policyWorld is a world whose host enforces an owner policy. restart makes
// a new controller over the same stores with another policy: a daemon that
// comes up after the owner changed the settings.
func policyWorld(t *testing.T, p engine.PolicyRef) *world {
	t.Helper()
	w := newWorld(t, 0, nil)
	w.policy = p
	w.c = w.controller(w.repo.Runner)
	return w
}

func (w *world) restartWith(p engine.PolicyRef) {
	w.policy = p
	w.c = w.controller(w.repo.Runner)
}

// AT56 (owner policy): a run is approved under the policy the host enforces
// then. When the host comes up with another policy while the run is open,
// the run is held: what it validated and reviewed was judged under the old
// one. The owner resolves the hold to go on under the new policy; the result
// is then validated and packaged again, and an approval of the old package
// does not carry over. A guidance change, by contrast, is only a notice.
func TestE2EOwnerPolicyChangeHoldsTheOpenRun(t *testing.T) {
	old, changed := policy("op-1", "checks: unit"), policy("op-1", "checks: unit, lint")
	w := policyWorld(t, old)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	pins := w.factsOf(run, fact.PolicyPinned)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(pins) != 1 || pr.Run.Policy == nil || pr.Run.Policy.Digest != old.Digest || pr.Run.Policy.Changed != nil {
		t.Fatalf("approved run: %s, policy %+v, %d pins", pr.Run.Phase, pr.Run.Policy, len(pins))
	}
	// Pinned with the approval, before it in the ledger.
	if ap := w.factsOf(run, fact.PlanApproved); len(ap) != 1 || pins[0].Seq > ap[0].Seq || pins[0].Command != ap[0].Command {
		t.Fatalf("pin %+v, approval %+v", pins[0], ap)
	}
	firstPkg := pr.Run.FinalPackage.Digest
	// The owner approves the apply, then the daemon restarts with changed settings before it ran.
	if err := w.approveApply(run, "A3"); err != nil {
		t.Fatal(err)
	}

	w.restartWith(changed)
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseHeld || !strings.HasPrefix(pr.Run.HoldReason, fact.HoldPolicyChanged) || pr.Run.Policy.Changed == nil ||
		pr.Run.Policy.Changed.Digest != changed.Digest || pr.Run.Policy.Digest != old.Digest || pr.Run.Applied {
		t.Fatalf("after the policy change: %s %q, policy %+v, applied %v", pr.Run.Phase, pr.Run.HoldReason, pr.Run.Policy, pr.Run.Applied)
	}
	if n := len(w.factsOf(run, fact.PolicyChanged)); n != 1 {
		t.Fatalf("policy change facts: %d", n)
	}
	w.settle(run)
	if n := len(w.factsOf(run, fact.PolicyChanged)) + len(w.factsOf(run, fact.HoldRaised)); n != 2 {
		t.Fatalf("the same change was recorded again: %d facts", n)
	}
	// A held run is not applied, whatever was approved before.
	if got := pr.Run.AllowedActions; len(got) != 2 || got[0] != fact.ActionResolveHold {
		t.Fatalf("actions of the held run: %v", got)
	}

	// The owner goes on under the new policy.
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "go-on", RunID: run, Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	finals := 0
	for _, f := range w.factsOf(run, fact.IntegrationValidated) {
		if payload[fact.ValidationPayload](t, f).Final {
			finals++
		}
	}
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Policy.Digest != changed.Digest || pr.Run.Policy.Changed != nil ||
		len(w.factsOf(run, fact.PolicyPinned)) != 2 || finals != 2 || len(w.factsOf(run, fact.FinalPackageBuilt)) != 2 {
		t.Fatalf("after the owner went on: %s %s, policy %+v, %d final validations, %d packages", pr.Run.Phase, pr.Run.WaitReason, pr.Run.Policy,
			finals, len(w.factsOf(run, fact.FinalPackageBuilt)))
	}
	// A new package, and the approval of the old one is gone.
	if pr.Run.FinalPackage.Digest == firstPkg || pr.Run.ApplyApproved != nil || pr.Run.Applied {
		t.Fatalf("package %s (first %s), apply approval %+v", pr.Run.FinalPackage.Digest, firstPkg, pr.Run.ApplyApproved)
	}
	if _, err := w.c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "old-pkg", RunID: run, PackageDigest: firstPkg,
		ExpectedTargetSHA: pr.Run.FinalPackage.ExpectedTargetSHA}); err == nil {
		t.Fatal("the old package was approved after the policy change")
	}
	if _, err := w.c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "new-pkg", RunID: run, PackageDigest: pr.Run.FinalPackage.Digest,
		ExpectedTargetSHA: pr.Run.FinalPackage.ExpectedTargetSHA}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); !pr.Run.Applied {
		t.Fatalf("apply under the new policy: %+v", pr.Run)
	}
	// An applied run is not watched any more.
	w.restartWith(policy("op-2", "something else"))
	if w.settle(run); len(w.factsOf(run, fact.PolicyChanged)) != 1 {
		t.Fatal("an applied run was held for a later policy change")
	}
}

// A policy that is back to what the run was approved under needs no
// decision about the policy; a host without a policy watches nothing; and a
// plan written for another policy version than the host enforces is not
// approved.
func TestOwnerPolicyEdges(t *testing.T) {
	old, changed := policy("op-1", "a"), policy("op-1", "b")
	w := policyWorld(t, old)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	w.settle(run)
	w.restartWith(changed)
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseHeld {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	// The owner puts the settings back and resolves the hold: the same
	// policy, so nothing is validated or packaged again.
	w.restartWith(old)
	pr := w.settle(run)
	if pr.Run.Policy.Changed != nil || pr.Run.Phase != fact.PhaseHeld {
		t.Fatalf("back to the old policy: %s, %+v", pr.Run.Phase, pr.Run.Policy)
	}
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "ok", RunID: run, Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.PolicyPinned)) != 1 || len(w.factsOf(run, fact.FinalPackageBuilt)) != 1 {
		t.Fatalf("after the settings were put back: %s, %d pins, %d packages", pr.Run.Phase, len(w.factsOf(run, fact.PolicyPinned)), len(w.factsOf(run, fact.FinalPackageBuilt)))
	}

	// A host that names no policy: no pin, no hold (the engine as it was).
	plain := newWorld(t, 0, nil)
	plain.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	r2 := plain.start(plain.plan(task("T01", "add", "src/t01.txt")))
	if pr := plain.settle(r2); pr.Run.Policy != nil || len(plain.factsOf(r2, fact.PolicyPinned)) != 0 || pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("a host without a policy: %+v %s", pr.Run.Policy, pr.Run.Phase)
	}
	// A run approved before the host named a policy is not held by one later.
	plain.restartWith(changed)
	if pr := plain.settle(r2); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(plain.factsOf(r2, fact.HoldRaised)) != 0 {
		t.Fatalf("a run without a pinned policy was held: %s", pr.Run.Phase)
	}

	// The plan names op-1; the host enforces op-2: not approved.
	w3 := policyWorld(t, policy("op-2", "a"))
	r3, pr3 := w3.create(w3.plan(task("T01", "add", "src/t01.txt")))
	if _, err := w3.c.ApprovePlan(ctx, "owner", approveCmd("approve", r3, pr3.Run)); !errors.Is(err, engine.ErrStalePrecondition) || !strings.Contains(err.Error(), "the host enforces op-2") {
		t.Fatalf("approving a plan for another policy version: %v", err)
	}
	if len(w3.factsOf(r3, fact.PlanApproved))+len(w3.factsOf(r3, fact.PolicyPinned)) != 0 {
		t.Fatal("a refused approval recorded facts")
	}
}
