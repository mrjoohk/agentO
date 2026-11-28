package engine_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/testresult"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// failedTests lists the failing test cases of a validation result.
func failedTests(t *testing.T, pl fact.ValidationPayload) []string {
	t.Helper()
	var res validate.Result
	if err := json.Unmarshal(pl.Result, &res); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range res.Checks {
		for _, tc := range c.Tests {
			if tc.Status == testresult.Failed {
				out = append(out, tc.ID)
			}
		}
	}
	return out
}

// AT37: the baseline of a plan that can be approved runs while the owner
// decides. A test that already fails at the base is in the ledger, with its
// name, before the plan approval; it is not run again after the approval,
// and it is not a failure of the task.
func TestE2EBaselineRunsBeforeThePlanApproval(t *testing.T) {
	w := newWorld(t, 0, map[string]string{"src/legacy.txt": "2+2=5\n"})
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "3+3=6\n"}))
	run, _ := w.create(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	base := w.factsOf(run, fact.BaselineCompleted)
	if pr.Run.Phase != fact.PhaseAwaitingPlanApproval || pr.Run.PlanApproved || len(base) != 1 || pr.Run.BaselineID == "" {
		t.Fatalf("before the approval: %s, %d baselines, %+v", pr.Run.Phase, len(base), pr.Run)
	}
	bl := payload[fact.ValidationPayload](t, base[0])
	if bl.Commit != w.base || bl.Kind != validate.KindBaseline || bl.ProfileID != "native" ||
		strings.Join(failedTests(t, bl), ",") != "src/legacy.txt::line1" {
		t.Fatalf("baseline %+v, failed %v", bl, failedTests(t, bl))
	}
	// Nothing of the plan started: no reservation, no worker, no work tree.
	if len(w.worker.sent) != 0 || len(w.factsOf(run, fact.DispatchReserved)) != 0 || len(w.factsOf(run, fact.HoldRaised)) != 0 {
		t.Fatalf("the plan started without approval: %+v", pr.Run)
	}
	// Settling again does not run it again.
	w.settle(run)
	if n := len(w.factsOf(run, fact.BaselineCompleted)); n != 1 {
		t.Fatalf("baselines before the approval: %d", n)
	}

	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("approve", run, pr.Run)); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.BaselineCompleted)) != 1 {
		t.Fatalf("after the approval: %s %s, %d baselines", pr.Run.Phase, pr.Run.WaitReason, len(w.factsOf(run, fact.BaselineCompleted)))
	}
	// The baseline is before the approval in the ledger, and the candidate
	// was judged against it.
	if ap := w.factsOf(run, fact.PlanApproved); len(ap) != 1 || base[0].Seq > ap[0].Seq {
		t.Fatalf("baseline seq %d, approval %+v", base[0].Seq, ap)
	}
	v := payload[fact.ValidationPayload](t, w.factsOf(run, fact.ValidationCompleted)[0])
	var res validate.Result
	_ = json.Unmarshal(v.Result, &res)
	if v.Outcome != "pass" || res.Diff == nil || strings.Join(res.Diff.Preexisting, ",") != "src/legacy.txt::line1" || len(routes(w, run, "T01")) != 0 {
		t.Fatalf("candidate validation: %+v %+v", v, res.Diff)
	}
}

// A plan proposed again for another base commit gets its own baseline: the
// one of the old base says nothing about the new one.
func TestE2EBaselineFollowsTheBaseOfTheProposedPlan(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "3+3=6\n"}))
	p := w.plan(task("T01", "add", "src/t01.txt"))
	run, _ := w.create(p)
	w.settle(run)

	// The owner commits a file with a failing line and proposes the plan
	// again for the new head.
	w.repo.Write("src/legacy.txt", "2+2=5\n")
	head := w.repo.Commit("owner commit")
	p.Base.ExpectedTargetSHA = head
	raw, _ := json.Marshal(p)
	if _, rep, err := w.c.ProposePlan(ctx, "owner", engine.ProposePlanCmd{ID: "again", RunID: run, Plan: raw, Requirements: reqIDs(p)}); err != nil || !rep.Approvable() {
		t.Fatalf("propose: %v %+v", err, rep.Errors)
	}
	pr := w.settle(run)
	base := w.factsOf(run, fact.BaselineCompleted)
	if len(base) != 2 {
		t.Fatalf("baselines: %d", len(base))
	}
	first, second := payload[fact.ValidationPayload](t, base[0]), payload[fact.ValidationPayload](t, base[1])
	if first.Commit != w.base || len(failedTests(t, first)) != 0 || second.Commit != head || strings.Join(failedTests(t, second), ",") != "src/legacy.txt::line1" {
		t.Fatalf("baselines %+v / %+v", first, second)
	}
	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("approve", run, pr.Run)); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	v := payload[fact.ValidationPayload](t, w.factsOf(run, fact.ValidationCompleted)[0])
	var res validate.Result
	_ = json.Unmarshal(v.Result, &res)
	// Judged against the baseline of the new base: the failing line is known.
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.BaselineCompleted)) != 2 || v.Outcome != "pass" ||
		res.Diff == nil || strings.Join(res.Diff.Preexisting, ",") != "src/legacy.txt::line1" {
		t.Fatalf("run %s %s, candidate %+v %+v", pr.Run.Phase, pr.Run.WaitReason, v, res.Diff)
	}
}

// A plan that cannot be approved gets no baseline: there is nothing for the
// owner to decide yet.
func TestE2ENoBaselineForAPlanThatCannotBeApproved(t *testing.T) {
	w := newWorld(t, 0, nil)
	t1, t2 := task("T01", "add", "src/t01.txt"), task("T02", "also add", "src/t02.txt")
	t1.DependsOn = []plan.Dependency{{Task: "T02", Kind: plan.DepOrder}}
	t2.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepOrder}} // lint error: a cycle
	p := w.plan(t1, t2)
	raw, _ := json.Marshal(p)
	run, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	if err != nil || rep.Approvable() {
		t.Fatalf("create: %v approvable=%v", err, rep.Approvable())
	}
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseDraft || len(w.factsOf(run, fact.BaselineCompleted)) != 0 {
		t.Fatalf("a draft ran a baseline: %s", pr.Run.Phase)
	}
}
