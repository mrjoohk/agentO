package engine_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// queue creates a run that may wait in line for its target.
func (w *world) queue(p *plan.Plan) (string, fact.Projection) {
	w.t.Helper()
	raw, _ := json.Marshal(p)
	run, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p), Queue: true})
	if err != nil {
		w.t.Fatal(err)
	}
	pr, _ := w.c.Projection(ctx, run)
	return run, pr
}

func (w *world) projection(run string) fact.Projection {
	w.t.Helper()
	pr, err := w.c.Projection(ctx, run)
	if err != nil {
		w.t.Fatal(err)
	}
	return pr
}

// AT63, D22: a second and a third run of the same project and target wait
// in line. Nothing of a waiting run starts, and it cannot be approved. Their
// turns come in the order they were created. The run before moved the
// target, so the plan of the next one, made for the old commit, has to be
// proposed again before it can be approved.
func TestE2EQueuedRunsStartInOrder(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		return done(writes(map[string]string{"src/" + req.RunID + ".txt": "2+2=4\n"}))(turn, req)
	}
	planFor := func(base string) *plan.Plan {
		p := w.plan(task("T01", "add", "src/**"))
		p.Base.ExpectedTargetSHA = base
		return p
	}
	a := w.start(planFor(w.base))

	b, prB := w.queue(planFor(w.base))
	c, prC := w.queue(planFor(w.base))
	if prB.Run.Phase != fact.PhaseQueued || prB.Run.QueuedBehind != a || prC.Run.Phase != fact.PhaseQueued || prC.Run.QueuedBehind != b {
		t.Fatalf("queued: B %s behind %q, C %s behind %q", prB.Run.Phase, prB.Run.QueuedBehind, prC.Run.Phase, prC.Run.QueuedBehind)
	}
	if got := prB.Run.AllowedActions; len(got) != 1 || got[0] != fact.ActionCancelRun || !strings.Contains(strings.Join(prB.Run.BlockedReasons, ";"), "queued behind "+a) {
		t.Fatalf("a queued run's actions: %v, blocked %v", got, prB.Run.BlockedReasons)
	}
	// Without the queue flag a busy target is still refused, naming the run that has it.
	raw, _ := json.Marshal(planFor(w.base))
	var busy *engine.TargetBusyError
	if _, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(planFor(w.base))}); !errors.As(err, &busy) || busy.ActiveRun != a {
		t.Fatalf("a create without the queue flag: %v", err)
	}
	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("early", b, prB.Run)); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("approving a queued run: %v", err)
	}
	// A waiting run does nothing: no baseline, no reservation, no worker.
	w.settle(b)
	w.settle(c)
	if n := len(w.factsOf(b, fact.BaselineCompleted)) + len(w.factsOf(b, fact.DispatchReserved)) + len(w.factsOf(c, fact.BaselineCompleted)); n != 0 {
		t.Fatalf("a queued run started something: %d facts", n)
	}

	// A is applied: the target moves.
	if pr := w.settle(a); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("A: %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if err := w.approveApply(a, ""); err != nil {
		t.Fatal(err)
	}
	if pr := w.settle(a); !pr.Run.Applied {
		t.Fatalf("A not applied: %+v", pr.Run)
	}
	head := w.repo.Head()

	// C is stepped first and still waits: B was created before it.
	if pr := w.settle(c); pr.Run.Phase != fact.PhaseQueued || pr.Run.QueuedBehind != b {
		t.Fatalf("C jumped the line: %s behind %q", pr.Run.Phase, pr.Run.QueuedBehind)
	}
	// B's turn. Its plan was made for the commit before A's change.
	prB = w.settle(b)
	dq := w.factsOf(b, fact.RunDequeued)
	if len(dq) != 1 || prB.Run.QueuedBehind != "" || !prB.Run.PlanBaseStale || prB.Run.Phase != fact.PhaseDraft ||
		!strings.Contains(strings.Join(prB.Run.BlockedReasons, ";"), "the target moved while the run was queued") {
		t.Fatalf("B's turn: %s, stale %v, blocked %v, %d dequeue facts", prB.Run.Phase, prB.Run.PlanBaseStale, prB.Run.BlockedReasons, len(dq))
	}
	if d := payload[fact.RunDequeuedPayload](t, dq[0]); d.TargetSHA != head || !d.BaseStale {
		t.Fatalf("dequeue fact %+v, head %s", d, head)
	}
	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("stale", b, prB.Run)); err == nil {
		t.Fatal("a plan for the old base was approved")
	}
	if n := len(w.factsOf(b, fact.BaselineCompleted)); n != 0 {
		t.Fatalf("a baseline of the old base ran: %d", n)
	}
	// Proposed again for the target as it is: the run goes its normal way.
	again := planFor(head)
	raw, _ = json.Marshal(again)
	if _, rep, err := w.c.ProposePlan(ctx, "owner", engine.ProposePlanCmd{ID: "again", RunID: b, Plan: raw, Requirements: reqIDs(again)}); err != nil || !rep.Approvable() {
		t.Fatalf("propose: %v %+v", err, rep.Errors)
	}
	prB = w.settle(b)
	if prB.Run.Phase != fact.PhaseAwaitingPlanApproval || prB.Run.PlanBaseStale {
		t.Fatalf("B after the new plan: %s stale %v", prB.Run.Phase, prB.Run.PlanBaseStale)
	}
	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("ok", b, prB.Run)); err != nil {
		t.Fatal(err)
	}
	if pr := w.settle(b); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("B: %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	// C waits until B is finished, whatever B's state.
	if pr := w.settle(c); pr.Run.Phase != fact.PhaseQueued {
		t.Fatalf("C while B waits for its apply approval: %s", pr.Run.Phase)
	}
	if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "cancel-b", RunID: b}); err != nil {
		t.Fatal(err)
	}
	if pr := w.settle(c); pr.Run.Phase != fact.PhaseDraft || !pr.Run.PlanBaseStale || len(w.factsOf(c, fact.RunDequeued)) != 1 {
		t.Fatalf("C's turn: %s stale %v", pr.Run.Phase, pr.Run.PlanBaseStale)
	}
}

// A run whose turn comes with the target where its plan expects it starts
// as it is: the plan can be approved at once. A run in the middle of the
// line that is cancelled leaves the ones behind it waiting behind the next
// one ahead.
func TestE2EQueuedRunStartsWhenTheRunAheadIsCancelled(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	p := w.plan(task("T01", "add", "src/t01.txt"))
	a, _ := w.create(p)
	b, _ := w.queue(p)
	c, _ := w.queue(p)

	// B leaves the line: C now waits behind A.
	if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "cancel-b", RunID: b}); err != nil {
		t.Fatal(err)
	}
	if pr := w.settle(c); pr.Run.Phase != fact.PhaseQueued || pr.Run.QueuedBehind != a || len(w.factsOf(c, fact.RunQueued)) != 2 {
		t.Fatalf("C after B left: %s behind %q", pr.Run.Phase, pr.Run.QueuedBehind)
	}
	w.settle(c)
	if n := len(w.factsOf(c, fact.RunQueued)); n != 2 {
		t.Fatalf("the same place in line was recorded %d times", n)
	}
	// A is cancelled before it changed anything: C's plan still fits.
	if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "cancel-a", RunID: a}); err != nil {
		t.Fatal(err)
	}
	pr := w.settle(c)
	if pr.Run.Phase != fact.PhaseAwaitingPlanApproval || pr.Run.PlanBaseStale || pr.Run.QueuedBehind != "" || len(w.factsOf(c, fact.BaselineCompleted)) != 1 {
		t.Fatalf("C's turn: %s stale %v, baselines %d", pr.Run.Phase, pr.Run.PlanBaseStale, len(w.factsOf(c, fact.BaselineCompleted)))
	}
	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("ok", c, pr.Run)); err != nil {
		t.Fatal(err)
	}
	if pr := w.settle(c); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("C: %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	// A cancelled queued run is finished like any other.
	if pr := w.projection(b); pr.Run.Phase != fact.PhaseCancelled {
		t.Fatalf("B: %s", pr.Run.Phase)
	}
}

// A queued run starts when its turn comes, so that is when its guidance is
// pinned: a document that changed while it waited is its guidance, not a
// change notice.
func TestE2EQueuedRunPinsTheGuidanceWhenItsTurnComes(t *testing.T) {
	g := newGuidanceDocs(t, "PROJECT_RULES.md", "Sums go in src/.\n")
	w := guidedWorld(t, g)
	p := w.plan(task("T01", "add", "src/t01.txt"))
	a, _ := w.create(p)
	b, prB := w.queue(p)
	first := prB.Run.Guidance.Digest
	g.write(t, "PROJECT_RULES.md", "Sums go in src/, one per file.\n")
	if pr := w.settle(b); pr.Run.Guidance.Drift != nil || len(w.factsOf(b, fact.GuidanceDrifted)) != 0 {
		t.Fatalf("a queued run watches the documents: %+v", pr.Run.Guidance)
	}
	if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "cancel-a", RunID: a}); err != nil {
		t.Fatal(err)
	}
	pr := w.settle(b)
	if pr.Run.Phase != fact.PhaseAwaitingPlanApproval || pr.Run.Guidance.Digest == first || pr.Run.Guidance.Drift != nil || len(w.factsOf(b, fact.GuidancePinned)) != 2 {
		t.Fatalf("B's guidance at its turn: %s %+v", pr.Run.Phase, pr.Run.Guidance)
	}
}
