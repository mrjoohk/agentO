package engine_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

var zeroDigest = digest.Digest("sha256:" + strings.Repeat("0", 64))

// create records a run without approving it.
func (w *world) create(p *plan.Plan) (string, fact.Projection) {
	w.t.Helper()
	raw, _ := json.Marshal(p)
	run, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	if err != nil {
		w.t.Fatal(err)
	}
	pr, _ := w.c.Projection(ctx, run)
	return run, pr
}

func approveCmd(id, run string, r fact.RunView) engine.ApprovePlanCmd {
	return engine.ApprovePlanCmd{ID: id, RunID: run, PlanDigest: r.PlanDigest, RequestRevision: r.RequestRevision,
		OwnerPolicyVersion: r.OwnerPolicyVersion}
}

// TestApprovePlanStale: approval binds digest, request revision and owner
// policy version; any of them stale is refused (AT05, AT38, REQ-006).
func TestApprovePlanStale(t *testing.T) {
	w := newWorld(t, 0, nil)
	run, pr := w.create(w.plan(task("T01", "add", "src/t01.txt")))
	r := pr.Run

	bad := approveCmd("a-digest", run, r)
	bad.PlanDigest = zeroDigest
	if _, err := w.c.ApprovePlan(ctx, "owner", bad); !errors.Is(err, engine.ErrStalePrecondition) {
		t.Fatalf("digest: %v", err)
	}
	bad = approveCmd("a-policy", run, r)
	bad.OwnerPolicyVersion = "op-0"
	if _, err := w.c.ApprovePlan(ctx, "owner", bad); !errors.Is(err, engine.ErrStalePrecondition) {
		t.Fatalf("policy: %v", err)
	}
	// The request moves on: the plan made for revision 1 is no longer
	// approvable, even with the new revision number in the command.
	if _, err := w.c.ReviseRequest(ctx, "owner", engine.ReviseRequestCmd{ID: "rev2", RunID: run, Revision: 2, Reason: "scope grew"}); err != nil {
		t.Fatal(err)
	}
	pr, _ = w.c.Projection(ctx, run)
	if pr.Run.Phase != fact.PhaseDraft {
		t.Fatalf("a plan for an old request revision must fall back to draft, got %s", pr.Run.Phase)
	}
	for _, rev := range []int{1, 2} {
		cmd := approveCmd("a-rev"+string(rune('0'+rev)), run, pr.Run)
		cmd.RequestRevision = rev
		if _, err := w.c.ApprovePlan(ctx, "owner", cmd); !errors.Is(err, engine.ErrStalePrecondition) {
			t.Fatalf("revision %d: %v", rev, err)
		}
	}
	if len(w.factsOf(run, fact.PlanApproved)) != 0 {
		t.Fatal("no approval may be recorded")
	}
}

// TestApprovePlanReceipt: the same command ID returns the stored result,
// for successes and for failures (draft 15.4).
func TestApprovePlanReceipt(t *testing.T) {
	w := newWorld(t, 0, nil)
	run, pr := w.create(w.plan(task("T01", "add", "src/t01.txt")))

	stale := approveCmd("stale-1", run, pr.Run)
	stale.OwnerPolicyVersion = "op-0"
	_, err1 := w.c.ApprovePlan(ctx, "owner", stale)
	_, err2 := w.c.ApprovePlan(ctx, "owner", stale)
	if !errors.Is(err1, engine.ErrStalePrecondition) || !errors.Is(err2, engine.ErrStalePrecondition) || err1.Error() != err2.Error() {
		t.Fatalf("failed command replay: %v / %v", err1, err2)
	}

	cmd := approveCmd("ok-1", run, pr.Run)
	f1, err := w.c.ApprovePlan(ctx, "owner", cmd)
	if err != nil {
		t.Fatal(err)
	}
	f2, err := w.c.ApprovePlan(ctx, "owner", cmd)
	if err != nil || f2.Seq != f1.Seq {
		t.Fatalf("replay: %+v %v", f2, err)
	}
	if n := len(w.factsOf(run, fact.PlanApproved)); n != 1 || f1.Principal != "owner" {
		t.Fatalf("approvals %d principal %q", n, f1.Principal)
	}
	// A new command ID is a new command and meets the current state.
	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("ok-2", run, pr.Run)); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("second approval: %v", err)
	}
}

// TestApprovePlanReceiptConflict: reusing a command ID for a different
// payload or principal is refused.
func TestApprovePlanReceiptConflict(t *testing.T) {
	w := newWorld(t, 0, nil)
	run, pr := w.create(w.plan(task("T01", "add", "src/t01.txt")))
	cmd := approveCmd("same", run, pr.Run)
	if _, err := w.c.ApprovePlan(ctx, "owner", cmd); err != nil {
		t.Fatal(err)
	}
	other := cmd
	other.OwnerPolicyVersion = "op-2"
	if _, err := w.c.ApprovePlan(ctx, "owner", other); !errors.Is(err, engine.ErrReceiptConflict) {
		t.Fatalf("payload: %v", err)
	}
	if _, err := w.c.ApprovePlan(ctx, "someone-else", cmd); !errors.Is(err, engine.ErrReceiptConflict) {
		t.Fatalf("principal: %v", err)
	}
	if _, err := w.c.ApprovePlan(ctx, "owner", engine.ApprovePlanCmd{RunID: run}); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("missing id: %v", err)
	}
}

// TestUnapprovablePlan: a plan with lint errors is recorded but cannot be
// approved, and nothing is dispatched (AT04).
func TestUnapprovablePlan(t *testing.T) {
	w := newWorld(t, 0, nil)
	t1 := task("T01", "add", "src/t01.txt")
	t2 := task("T02", "also add", "src/t02.txt")
	t1.DependsOn = []plan.Dependency{{Task: "T02", Kind: plan.DepOrder}}
	t2.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepOrder}}
	p := w.plan(t1, t2)
	raw, _ := json.Marshal(p)
	run, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Approvable() || !rep.Has(plan.CodeDepCycle) {
		t.Fatalf("lint: %+v", rep.Errors)
	}
	pr, _ := w.c.Projection(ctx, run)
	if pr.Run.Phase != fact.PhaseDraft {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("a", run, pr.Run)); !errors.Is(err, engine.ErrPlanNotApprovable) {
		t.Fatalf("approve: %v", err)
	}
	if pr := w.settle(run); len(w.factsOf(run, fact.DispatchReserved)) != 0 || pr.Run.Phase != fact.PhaseDraft {
		t.Fatal("an unapprovable plan must not run")
	}
}

// TestApproveApplyIgnoresUnrelatedFacts: facts recorded after the package
// that do not change it do not invalidate the approval (REQ-039).
func TestApproveApplyIgnoresUnrelatedFacts(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	pkg := *pr.Run.FinalPackage
	if _, err := w.c.GrantBudget(ctx, "owner", engine.GrantBudgetCmd{ID: "g", RunID: run, Bucket: budget.Analysis, Delta: 1,
		PlanDigest: pr.Run.PlanDigest}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "ap", RunID: run, PackageDigest: pkg.Digest,
		ExpectedTargetSHA: pkg.ExpectedTargetSHA}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if _, err := w.c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "ap2", RunID: run, PackageDigest: pkg.Digest,
		ExpectedTargetSHA: pkg.ExpectedTargetSHA}); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("second apply approval: %v", err)
	}
}

// TestApproveApplyBeforePackage: no apply approval without a final package
// (AT21).
func TestApproveApplyBeforePackage(t *testing.T) {
	w := newWorld(t, 0, nil)
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	_, err := w.c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "early", RunID: run,
		PackageDigest: digest.Digest("sha256:" + strings.Repeat("1", 64)), ExpectedTargetSHA: w.base})
	if !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("early approval: %v", err)
	}
}

// TestCreateRunTargetBusy: one active run per (project, target ref)
// (D21, AT49).
func TestCreateRunTargetBusy(t *testing.T) {
	w := newWorld(t, 0, nil)
	p := w.plan(task("T01", "add", "src/t01.txt"))
	run, _ := w.create(p)
	raw, _ := json.Marshal(p)
	if _, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)}); !errors.Is(err, engine.ErrTargetBusy) {
		t.Fatalf("second run: %v", err)
	}
	// Another project on the same repository is a different target.
	if _, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "other", Plan: raw, Requirements: reqIDs(p)}); err != nil {
		t.Fatalf("other project: %v", err)
	}
	if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "c", RunID: run}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)}); err != nil {
		t.Fatalf("after cancel: %v", err)
	}
}

// TestCreateRunBadBase: the plan base must be a commit and the target must
// still be there (AT06).
func TestCreateRunBadBase(t *testing.T) {
	w := newWorld(t, 0, nil)
	p := w.plan(task("T01", "add", "src/t01.txt"))
	p.Base.ExpectedTargetSHA = strings.Repeat("ab", 20)
	raw, _ := json.Marshal(p)
	if _, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)}); !errors.Is(err, engine.ErrBadBase) {
		t.Fatalf("not a commit: %v", err)
	}
	w.repo.Write("NOTES.md", "x\n")
	w.repo.Commit("moved on")
	p.Base.ExpectedTargetSHA = w.base
	raw, _ = json.Marshal(p)
	if _, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)}); !errors.Is(err, engine.ErrBadBase) {
		t.Fatalf("target moved: %v", err)
	}
	all, _ := w.facts.List(ctx, "", 0)
	if len(all) != 0 {
		t.Fatalf("a refused run records nothing: %d facts", len(all))
	}
}

// TestGrantBudgetKeepsPlanDigest: a grant needs the current plan digest,
// a known bucket and a positive delta; it never changes the digest
// (AT76, REQ-032).
func TestGrantBudgetKeepsPlanDigest(t *testing.T) {
	w := newWorld(t, 0, nil)
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr, _ := w.c.Projection(ctx, run)
	d := pr.Run.PlanDigest
	cases := []struct {
		cmd  engine.GrantBudgetCmd
		want error
	}{
		{engine.GrantBudgetCmd{ID: "g1", RunID: run, Bucket: budget.Repair, Delta: 1, PlanDigest: zeroDigest}, engine.ErrStalePrecondition},
		{engine.GrantBudgetCmd{ID: "g2", RunID: run, Bucket: "tokens", Delta: 1, PlanDigest: d}, engine.ErrInvalidCommand},
		{engine.GrantBudgetCmd{ID: "g3", RunID: run, Bucket: budget.Repair, Delta: 0, PlanDigest: d}, engine.ErrInvalidCommand},
		{engine.GrantBudgetCmd{ID: "g4", RunID: run, TaskID: "T09", Bucket: budget.Repair, Delta: 1, PlanDigest: d}, engine.ErrInvalidCommand},
	}
	for _, c := range cases {
		if _, err := w.c.GrantBudget(ctx, "owner", c.cmd); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.cmd.ID, err, c.want)
		}
	}
	if _, err := w.c.GrantBudget(ctx, "owner", engine.GrantBudgetCmd{ID: "g5", RunID: run, TaskID: "T01", Bucket: budget.Repair, Delta: 2, PlanDigest: d}); err != nil {
		t.Fatal(err)
	}
	pr, _ = w.c.Projection(ctx, run)
	if pr.Run.PlanDigest != d || !pr.Run.PlanApproved {
		t.Fatal("a grant must not touch the approved plan")
	}
}

// TestResolveHoldPreconditions: hold decisions need a held task, a known
// decision and an up-to-date sequence number.
func TestResolveHoldPreconditions(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=5\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "h0", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("not held: %v", err)
	}
	pr := w.settle(run)
	tv := pr.Task("T01")
	if tv.State != fact.StateHeld {
		t.Fatalf("T01 %s", tv.State)
	}
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "h1", RunID: run, TaskID: "T01", Decision: "maybe"}); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("decision: %v", err)
	}
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "h2", RunID: run, TaskID: "T01", ExpectedSeq: tv.LastSeq - 1, Decision: fact.DecisionAbandon}); !errors.Is(err, engine.ErrStalePrecondition) {
		t.Fatalf("seq: %v", err)
	}
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "h3", RunID: run, TaskID: "T01", ExpectedSeq: tv.LastSeq, Decision: fact.DecisionAbandon}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Task("T01").State != fact.StateCancelled || len(w.worker.sends("T01")) != 2 {
		t.Fatalf("abandon: %+v", pr.Task("T01"))
	}
}

// TestProposePlanAfterRequestRevision: a request revision makes the old plan
// stale; the next planning round proposes a plan for the new revision, which
// can then be approved (REQ-006, AT71).
func TestProposePlanAfterRequestRevision(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	p := w.plan(task("T01", "add", "src/t01.txt"))
	run, _ := w.create(p)
	if _, err := w.c.ReviseRequest(ctx, "owner", engine.ReviseRequestCmd{ID: "rev2", RunID: run, Revision: 2, Reason: "more"}); err != nil {
		t.Fatal(err)
	}
	propose := func(id string, q *plan.Plan, rev int) (fact.Fact, plan.Report, error) {
		raw, _ := json.Marshal(q)
		reqs := reqIDs(q)
		reqs.Revision = rev
		return w.c.ProposePlan(ctx, "owner", engine.ProposePlanCmd{ID: id, RunID: run, Plan: raw, Requirements: reqs})
	}
	// Still a plan for revision 1: recorded, not approvable.
	if _, rep, err := propose("p1", p, 2); err != nil || rep.Approvable() {
		t.Fatalf("old-revision plan: %v %+v", err, rep.Errors)
	}
	p.Request.Revision = 2
	f, rep, err := propose("p2", p, 2)
	if err != nil || !rep.Approvable() {
		t.Fatalf("new plan: %v %+v", err, rep.Errors)
	}
	// The same command again returns the same fact and report.
	if f2, rep2, err := propose("p2", p, 2); err != nil || f2.Seq != f.Seq || !rep2.Approvable() {
		t.Fatalf("replay: %v %d %d", err, f2.Seq, f.Seq)
	}
	pr, _ := w.c.Projection(ctx, run)
	if pr.Run.Phase != fact.PhaseAwaitingPlanApproval || pr.Run.RequestRevision != 2 {
		t.Fatalf("phase %s rev %d", pr.Run.Phase, pr.Run.RequestRevision)
	}
	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("a", run, pr.Run)); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("run: %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	// After the approval a proposal is a plan migration (AT45). The plan in
	// force proposed again would withdraw a proposed version (CL-103); with
	// none proposed it is refused.
	if _, _, err := propose("p3", p, 2); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("after approval: %v", err)
	}
}

// TestProposePlanRevisesTheRequest: a plan for a newer request revision
// with a reason (the owner answered the planning agent's questions) moves
// the unapproved run to that revision in the same command and can be
// approved; without the reason it is stale, and an older plan does not move
// the run back. A plan version of an approved run keeps the run's revision
// (CL-137).
func TestProposePlanRevisesTheRequest(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	p := w.plan(task("T01", "add", "src/t01.txt"))
	run, _ := w.create(p) // round 1, revision 1
	propose := func(id string, q plan.Plan, reason string) (fact.Fact, plan.Report, error) {
		raw, _ := json.Marshal(&q)
		reqs := reqIDs(&q)
		reqs.Revision = q.Request.Revision
		return w.c.ProposePlan(ctx, "owner", engine.ProposePlanCmd{ID: id, RunID: run, Plan: raw, Requirements: reqs, RequestReason: reason})
	}
	revised := func() []fact.RequestRevisedPayload {
		var out []fact.RequestRevisedPayload
		for _, f := range w.factsOf(run, fact.RequestRevised) {
			pl, _ := fact.Decode[fact.RequestRevisedPayload](f)
			out = append(out, pl)
		}
		return out
	}
	next := *p
	next.Request.Revision = 2
	if _, rep, err := propose("p1", next, ""); err != nil || rep.Approvable() {
		t.Fatalf("a newer plan without a reason: %v %+v", err, rep.Errors)
	}
	if revs := revised(); len(revs) != 0 {
		t.Fatalf("revised without a reason: %+v", revs)
	}
	f, rep, err := propose("p2", next, "answers to the planning agent")
	if err != nil || !rep.Approvable() {
		t.Fatalf("a newer plan with a reason: %v %+v", err, rep.Errors)
	}
	if revs := revised(); len(revs) != 1 || revs[0].Revision != 2 || revs[0].Reason != "answers to the planning agent" {
		t.Fatalf("revisions %+v", revs)
	}
	if rf := w.factsOf(run, fact.RequestRevised)[0]; rf.Command != "p2" || rf.Seq >= f.Seq {
		t.Fatalf("revision fact %+v, plan fact seq %d", rf, f.Seq)
	}
	if f2, rep2, err := propose("p2", next, "answers to the planning agent"); err != nil || f2.Seq != f.Seq || !rep2.Approvable() || len(revised()) != 1 {
		t.Fatalf("replay: %v %d %d %d", err, f2.Seq, f.Seq, len(revised()))
	}
	pr, _ := w.c.Projection(ctx, run)
	if pr.Run.Phase != fact.PhaseAwaitingPlanApproval || pr.Run.RequestRevision != 2 || pr.Run.PlanRequestRevision != 2 {
		t.Fatalf("phase %s revision %d plan revision %d", pr.Run.Phase, pr.Run.RequestRevision, pr.Run.PlanRequestRevision)
	}
	if _, err := w.c.GrantBudget(ctx, "owner", engine.GrantBudgetCmd{ID: "g", RunID: run, Bucket: budget.Planning, Delta: 3, PlanDigest: pr.Run.PlanDigest}); err != nil {
		t.Fatal(err)
	}
	// An older plan with a reason does not move the run back: it is stale.
	if _, rep, err := propose("p3", *p, "answers"); err != nil || rep.Approvable() {
		t.Fatalf("an older plan: %v %+v", err, rep.Errors)
	}
	// The plan for the run's revision again: nothing more to revise.
	if _, rep, err := propose("p4", next, "answers"); err != nil || !rep.Approvable() || len(revised()) != 1 {
		t.Fatalf("the current revision: %v %+v %d", err, rep.Errors, len(revised()))
	}
	pr, _ = w.c.Projection(ctx, run)
	if pr.Run.RequestRevision != 2 {
		t.Fatalf("revision %d", pr.Run.RequestRevision)
	}
	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("a", run, pr.Run)); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("run: %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	later := next
	later.Request.Revision = 3
	if _, _, err := propose("p5", later, "answers"); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("a version of an approved run with a reason: %v", err)
	}
	if pr, _ = w.c.Projection(ctx, run); pr.Run.RequestRevision != 2 || len(revised()) != 1 {
		t.Fatalf("revision %d after a refused version", pr.Run.RequestRevision)
	}
}

// TestProposePlanLimits: planning rounds are capped and grantable; the
// target ref cannot change; a bad base is refused and remembered.
func TestProposePlanLimits(t *testing.T) {
	w := newWorld(t, 0, nil)
	p := w.plan(task("T01", "add", "src/t01.txt"))
	run, _ := w.create(p) // round 1
	raw, _ := json.Marshal(p)
	cmd := func(id string, data []byte) engine.ProposePlanCmd {
		return engine.ProposePlanCmd{ID: id, RunID: run, Plan: data, Requirements: reqIDs(p)}
	}
	// What is left is told before a round is spent (B12 F31).
	left := func(want int64) {
		t.Helper()
		if n, err := w.c.PlanningRoundsLeft(ctx, run); err != nil || n != want {
			t.Fatalf("planning rounds left %d (%v), want %d", n, err, want)
		}
	}
	left(2)
	for _, id := range []string{"r2", "r3"} {
		if _, _, err := w.c.ProposePlan(ctx, "owner", cmd(id, raw)); err != nil {
			t.Fatal(err)
		}
	}
	left(0)
	if _, _, err := w.c.ProposePlan(ctx, "owner", cmd("r4", raw)); !errors.Is(err, engine.ErrBudget) {
		t.Fatalf("fourth round: %v", err)
	}
	left(0)
	pr, _ := w.c.Projection(ctx, run)
	if _, err := w.c.GrantBudget(ctx, "owner", engine.GrantBudgetCmd{ID: "g", RunID: run, Bucket: budget.Planning, Delta: 1, PlanDigest: pr.Run.PlanDigest}); err != nil {
		t.Fatal(err)
	}
	left(1)
	if _, err := w.c.PlanningRoundsLeft(ctx, "run-none"); !errors.Is(err, engine.ErrUnknownRun) {
		t.Fatalf("unknown run: %v", err)
	}
	other := *p
	other.Base.TargetRef = "refs/heads/other"
	w.repo.Git("branch", "other", w.base)
	rawOther, _ := json.Marshal(&other)
	if _, _, err := w.c.ProposePlan(ctx, "owner", cmd("r5", rawOther)); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("target change: %v", err)
	}
	bad := *p
	bad.Base.ExpectedTargetSHA = strings.Repeat("cd", 20)
	rawBad, _ := json.Marshal(&bad)
	_, _, err1 := w.c.ProposePlan(ctx, "owner", cmd("r6", rawBad))
	_, _, err2 := w.c.ProposePlan(ctx, "owner", cmd("r6", rawBad))
	if !errors.Is(err1, engine.ErrBadBase) || !errors.Is(err2, engine.ErrInvalidCommand) {
		t.Fatalf("bad base: %v / %v", err1, err2)
	}
	if _, _, err := w.c.ProposePlan(ctx, "owner", cmd("r7", raw)); err != nil {
		t.Fatalf("granted round: %v", err)
	}
}

func TestTargetBusyNamesActiveRun(t *testing.T) {
	w := newWorld(t, 0, nil)
	p := w.plan(task("T01", "add", "src/t01.txt"))
	run, _ := w.create(p)
	raw, _ := json.Marshal(p)
	_, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	var busy *engine.TargetBusyError
	if !errors.As(err, &busy) || busy.ActiveRun != run || !errors.Is(err, engine.ErrTargetBusy) {
		t.Fatalf("busy: %v", err)
	}
}
