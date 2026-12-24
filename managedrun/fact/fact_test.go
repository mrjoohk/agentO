package fact

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

var ctx = context.Background()

func fixedClock() func() time.Time {
	t0 := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	n := 0
	return func() time.Time { n++; return t0.Add(time.Duration(n) * time.Second) }
}

type ledger struct {
	t   *testing.T
	s   *MemStore
	run string
}

func newLedger(t *testing.T) *ledger {
	return &ledger{t: t, s: NewMemStore(fixedClock()), run: "r1"}
}

func (l *ledger) add(typ Type, task, attempt string, payload any) Fact {
	l.t.Helper()
	f, err := New(l.run, typ, payload)
	if err != nil {
		l.t.Fatal(err)
	}
	f.TaskID, f.AttemptID = task, attempt
	got, err := l.s.Append(ctx, f)
	if err != nil {
		l.t.Fatal(err)
	}
	return got
}

func (l *ledger) derive(p *plan.Plan) Projection {
	l.t.Helper()
	fs, err := l.s.List(ctx, l.run, 0)
	if err != nil {
		l.t.Fatal(err)
	}
	return Derive(fs, p)
}

func onePlan() *plan.Plan {
	return &plan.Plan{
		SchemaVersion: plan.SchemaVersion,
		Base:          plan.Base{TargetRef: "refs/heads/main", ExpectedTargetSHA: "base0"},
		Providers:     plan.Providers{AllowedBindings: []string{"cli-a"}},
		Tasks:         []plan.Task{{ID: "T01", Goal: "g"}},
	}
}

func (l *ledger) start(p *plan.Plan) {
	l.add(RunCreated, "", "", RunCreatedPayload{ProjectID: "p", TargetRef: "refs/heads/main"})
	l.add(PlanProposed, "", "", PlanProposedPayload{PlanDigest: "sha256:plan", Approvable: true, RequestRevision: 1, OwnerPolicyVersion: "op1"})
	l.add(PlanApproved, "", "", PlanApprovedPayload{PlanDigest: "sha256:plan", RequestRevision: 1, OwnerPolicyVersion: "op1"})
	l.add(BaselineCompleted, "", "", ValidationPayload{ValidationID: "v0", Kind: "baseline", Commit: "base0", Outcome: "pass"})
}

func TestAppendOwnership(t *testing.T) {
	s := NewMemStore(nil)
	f, _ := New("r1", CandidateFrozen, CandidateFrozenPayload{})
	f.Module = ModValidator
	if _, err := s.Append(ctx, f); !errors.Is(err, ErrNotOwner) {
		t.Fatalf("want ErrNotOwner, got %v", err)
	}
	if _, err := s.Append(ctx, Fact{RunID: "r1", Type: "Nope", Module: ModRun}); !errors.Is(err, ErrUnknownType) {
		t.Fatalf("want ErrUnknownType, got %v", err)
	}
	f, _ = New("", RunCreated, RunCreatedPayload{})
	if _, err := s.Append(ctx, f); !errors.Is(err, ErrInvalidFact) {
		t.Fatalf("want ErrInvalidFact, got %v", err)
	}
	for _, typ := range Types() {
		if _, ok := Owner(typ); !ok {
			t.Fatalf("%s has no owner", typ)
		}
	}
}

func TestAppendSeqMonotonic(t *testing.T) {
	l := newLedger(t)
	a := l.add(RunCreated, "", "", RunCreatedPayload{})
	b := l.add(CancelRequested, "", "", CancelRequestedPayload{})
	if a.Seq != 1 || b.Seq != 2 || !b.At.After(a.At) || b.At.Location() != time.UTC {
		t.Fatalf("seq/time: %+v %+v", a, b)
	}
}

func TestListAfter(t *testing.T) {
	l := newLedger(t)
	l.add(RunCreated, "", "", RunCreatedPayload{})
	l.run = "r2"
	l.add(RunCreated, "", "", RunCreatedPayload{})
	l.run = "r1"
	l.add(CancelRequested, "", "", CancelRequestedPayload{})
	fs, _ := l.s.List(ctx, "r1", 1)
	if len(fs) != 1 || fs[0].Seq != 3 {
		t.Fatalf("after filter: %+v", fs)
	}
	all, _ := l.s.List(ctx, "", 0)
	if len(all) != 3 {
		t.Fatalf("all runs: %d", len(all))
	}
}

func TestDeriveHappyPath(t *testing.T) {
	p := onePlan()
	l := newLedger(t)
	l.add(RunCreated, "", "", RunCreatedPayload{ProjectID: "p", TargetRef: "refs/heads/main"})
	l.add(PlanProposed, "", "", PlanProposedPayload{PlanDigest: "sha256:plan", Approvable: true})
	pr := l.derive(p)
	if pr.Run.Phase != PhaseAwaitingPlanApproval || pr.Tasks[0].State != StatePending {
		t.Fatalf("before approval: %s %s", pr.Run.Phase, pr.Tasks[0].State)
	}
	l.add(PlanApproved, "", "", PlanApprovedPayload{PlanDigest: "sha256:plan"})
	if pr = l.derive(p); pr.Tasks[0].State != StateBlocked || pr.Tasks[0].WaitReason != "baseline" {
		t.Fatalf("waiting for baseline: %+v", pr.Tasks[0])
	}
	l.add(BaselineCompleted, "", "", ValidationPayload{ValidationID: "v0", Outcome: "pass"})
	if pr = l.derive(p); pr.Tasks[0].State != StateReady || pr.Run.Phase != PhaseRunning {
		t.Fatalf("ready: %+v %s", pr.Tasks[0], pr.Run.Phase)
	}
	steps := []struct {
		typ  Type
		pl   any
		want TaskState
	}{
		{DispatchReserved, DispatchReservedPayload{AttemptID: "a1", N: 1, BaseSHA: "base0"}, StateReserved},
		{AttemptStarted, AttemptStartedPayload{AttemptID: "a1", Workspace: "/ws"}, StateImplementing},
		{CompletionReported, CompletionReportedPayload{AttemptID: "a1", Status: ReportDone}, StateImplementing},
		{CandidateFrozen, CandidateFrozenPayload{AttemptID: "a1", N: 1, Commit: "c1", Tree: "t1", Base: "base0", Outcome: GatePass}, StateValidating},
		{ValidationCompleted, ValidationPayload{ValidationID: "v1", Commit: "c1", Outcome: "pass"}, StateReviewing},
		{ReviewCompleted, ReviewCompletedPayload{AttemptID: "a1", Snapshot: "c1", ReviewID: "rv1", Valid: true}, StateReviewing},
		{AdoptionDecided, AdoptionDecidedPayload{AttemptID: "a1", Snapshot: "c1", SnapshotBase: "base0", Tree: "t1", Adopt: true}, StateAdopted},
	}
	for _, s := range steps {
		l.add(s.typ, "T01", "a1", s.pl)
		pr = l.derive(p)
		if pr.Tasks[0].State != s.want {
			t.Fatalf("after %s: got %s want %s", s.typ, pr.Tasks[0].State, s.want)
		}
	}
	if !pr.Tasks[0].ReviewOK || pr.Tasks[0].Adopted == nil || pr.Tasks[0].Adopted.Snapshot != "c1" {
		t.Fatalf("adoption not recorded: %+v", pr.Tasks[0])
	}
	if pr.Run.Phase != PhaseIntegrating {
		t.Fatalf("adopted task means integrating, got %s", pr.Run.Phase)
	}
	l.add(IntegrationItemApplied, "T01", "a1", IntegrationPayload{Version: 1, Tip: "i1", Tree: "t1", Items: []string{"T01"}})
	pr = l.derive(p)
	if pr.Tasks[0].State != StateIntegrated || pr.Run.Manifest.Version != 1 || pr.Run.Phase != PhaseIntegrating {
		t.Fatalf("integrated: %+v %+v", pr.Tasks[0], pr.Run)
	}
	l.add(IntegrationValidated, "", "", ValidationPayload{Version: 1, Outcome: "pass"})
	l.add(IntegrationValidated, "", "", ValidationPayload{Version: 1, Outcome: "pass", Final: true})
	if pr.Run.ResultBranch != "" {
		t.Fatalf("a run without a final package names a result branch: %q", pr.Run.ResultBranch)
	}
	l.add(FinalPackageBuilt, "", "", FinalPackageBuiltPayload{Digest: "sha256:pkg", Tip: "i1", ExpectedTargetSHA: "base0"})
	pr = l.derive(p)
	if pr.Run.Phase != PhaseAwaitingApplyApproval || !hasString(pr.Run.AllowedActions, ActionApproveApply) {
		t.Fatalf("awaiting apply: %+v", pr.Run)
	}
	// The owner is shown where an A3 apply would go before approving it.
	if want := "refs/heads/ao/result/" + pr.Run.ID; pr.Run.ResultBranch != want {
		t.Fatalf("result branch %q, want %q", pr.Run.ResultBranch, want)
	}
	l.add(ApplyApproved, "", "", ApplyApprovedPayload{PackageDigest: "sha256:pkg", ExpectedTargetSHA: "base0", Mode: "A2"})
	if pr = l.derive(p); pr.Run.Phase != PhaseApplying {
		t.Fatalf("applying: %s", pr.Run.Phase)
	}
	l.add(ApplyCompleted, "", "", ApplyResultPayload{Mode: "A2", New: "i1", Verified: true})
	if pr = l.derive(p); pr.Run.Phase != PhaseApplied || strings.Join(pr.Run.AllowedActions, ",") != ActionCleanupRun {
		t.Fatalf("applied: %+v", pr.Run)
	}
}

func TestDeriveRoutingBetweenFacts(t *testing.T) {
	p := onePlan()
	l := newLedger(t)
	l.start(p)
	l.add(DispatchReserved, "T01", "a1", DispatchReservedPayload{N: 1})
	l.add(AttemptStarted, "T01", "a1", AttemptStartedPayload{Workspace: "/ws"})
	l.add(CompletionReported, "T01", "a1", CompletionReportedPayload{Status: ReportDone})
	l.add(CandidateFrozen, "T01", "a1", CandidateFrozenPayload{N: 1, Commit: "c1", Outcome: GatePass})
	vf := l.add(ValidationCompleted, "T01", "a1", ValidationPayload{Commit: "c1", Outcome: "fail"})
	pr := l.derive(p)
	tv := pr.Tasks[0]
	if tv.State != StateRouting || tv.RoutingCause != vf.Seq || tv.RoutingType != ValidationCompleted {
		t.Fatalf("routing: %+v", tv)
	}
	l.add(RouteDecided, "T01", "a1", RouteDecidedPayload{Class: "F-REGRESSION", Action: ActRepair, Bucket: "repair", Signature: "sha256:s"})
	tv = l.derive(p).Tasks[0]
	if tv.State != StateImplementing || !tv.RepairPending || tv.RoutingCause != 0 || len(tv.Routes) != 1 {
		t.Fatalf("after route: %+v", tv)
	}
	l.add(RepairDeferred, "T01", "a1", RepairDeferredPayload{Reason: "session_blocked"})
	if tv = l.derive(p).Tasks[0]; tv.WaitReason != "session_blocked" || !tv.RepairPending {
		t.Fatalf("deferred: %+v", tv)
	}
	l.add(RepairSent, "T01", "a1", RepairSentPayload{Round: 1})
	if tv = l.derive(p).Tasks[0]; tv.RepairPending || !tv.TurnOpen {
		t.Fatalf("sent: %+v", tv)
	}
}

// The task says who reviewed its candidate until there is another candidate or
// another attempt.
func TestDeriveReviewOfTheCandidate(t *testing.T) {
	p := onePlan()
	l := newLedger(t)
	l.start(p)
	l.add(DispatchReserved, "T01", "a1", DispatchReservedPayload{N: 1})
	l.add(AttemptStarted, "T01", "a1", AttemptStartedPayload{Workspace: "/ws"})
	freeze := func(attempt, commit string) {
		l.add(CompletionReported, "T01", attempt, CompletionReportedPayload{Status: ReportDone})
		l.add(CandidateFrozen, "T01", attempt, CandidateFrozenPayload{N: 1, Commit: commit, Outcome: GatePass})
	}
	review := func(attempt, commit, by string) {
		l.add(ReviewCompleted, "T01", attempt, ReviewCompletedPayload{Snapshot: commit, ReviewID: "rv", Valid: true, Blocking: true, Parties: &ReviewParties{Reviewer: Party{Binding: by}}})
	}
	want := func(when, by string) {
		t.Helper()
		got := ""
		if r := l.derive(p).Tasks[0].Review; r != nil {
			got = r.Reviewer.Binding
		}
		if got != by {
			t.Fatalf("%s: reviewed by %q, want %q", when, got, by)
		}
	}
	freeze("a1", "c1")
	want("not reviewed yet", "")
	review("a1", "c0", "review-x")
	want("a review of another candidate", "")
	review("a1", "c1", "review-a")
	want("reviewed", "review-a")
	l.add(RouteDecided, "T01", "a1", RouteDecidedPayload{Class: "F-REVIEW", Action: ActRepair, Bucket: "repair", Signature: "sha256:s"})
	l.add(RepairSent, "T01", "a1", RepairSentPayload{Round: 1})
	want("while it is repaired", "review-a")
	freeze("a1", "c2")
	want("the next candidate", "")
	review("a1", "c2", "review-b")
	want("reviewed again", "review-b")
	l.add(HoldRaised, "T01", "", HoldRaisedPayload{Reason: "x"})
	l.add(HoldResolved, "T01", "", HoldResolvedPayload{Decision: DecisionRestart})
	l.add(DispatchReserved, "T01", "a2", DispatchReservedPayload{N: 2})
	want("another attempt", "")
}

func TestDeriveFencing(t *testing.T) {
	p := onePlan()
	l := newLedger(t)
	l.start(p)
	l.add(DispatchReserved, "T01", "a1", DispatchReservedPayload{N: 1})
	l.add(AttemptStarted, "T01", "a1", AttemptStartedPayload{Workspace: "/ws"})
	l.add(HoldRaised, "T01", "", HoldRaisedPayload{Reason: "x"})
	l.add(HoldResolved, "T01", "", HoldResolvedPayload{Decision: DecisionRestart})
	l.add(DispatchReserved, "T01", "a2", DispatchReservedPayload{N: 2})
	// A late report of the old attempt must be ignored (AT18).
	l.add(CompletionReported, "T01", "a1", CompletionReportedPayload{Status: ReportDone})
	tv := l.derive(p).Tasks[0]
	if tv.State != StateReserved || tv.Attempt != "a2" || tv.ReadyToFreeze {
		t.Fatalf("stale report applied: %+v", tv)
	}
}

func depPlan() *plan.Plan {
	return &plan.Plan{
		SchemaVersion: plan.SchemaVersion,
		Base:          plan.Base{ExpectedTargetSHA: "base0"},
		Providers:     plan.Providers{AllowedBindings: []string{"cli-a"}},
		Artifacts:     []plan.Artifact{{ID: "A1", Producer: "T01", Paths: []string{"api/**"}}},
		Tasks: []plan.Task{
			{ID: "T01", Produces: []string{"A1"}},
			{ID: "T02", DependsOn: []plan.Dependency{{Task: "T01", Kind: plan.DepCode}}},
			{ID: "T03", DependsOn: []plan.Dependency{{Task: "T01", Kind: plan.DepContract, Artifact: "A1"}}},
			{ID: "T04", DependsOn: []plan.Dependency{{Task: "T01", Kind: plan.DepOrder}}},
		},
	}
}

func TestDeriveDependencyKinds(t *testing.T) {
	p := depPlan()
	l := newLedger(t)
	l.start(p)
	pr := l.derive(p)
	if pr.Task("T01").State != StateReady || pr.Task("T02").State != StateBlocked || pr.Task("T02").WaitReason != "dependency:T01" {
		t.Fatalf("initial: %+v", pr.Tasks)
	}
	l.add(IntegrationItemApplied, "T01", "", IntegrationPayload{Version: 1, Tip: "i1", Items: []string{"T01"}})
	pr = l.derive(p)
	if pr.Task("T02").State != StateBlocked || pr.Task("T03").State != StateReady || pr.Task("T04").State != StateReady {
		t.Fatalf("after integration: T02=%s T03=%s T04=%s", pr.Task("T02").State, pr.Task("T03").State, pr.Task("T04").State)
	}
	l.add(IntegrationValidated, "", "", ValidationPayload{Version: 1, Outcome: "fail"})
	if pr = l.derive(p); pr.Task("T02").State != StateBlocked {
		t.Fatal("failed integration validation must not release code dependents")
	}
	l.add(IntegrationValidated, "", "", ValidationPayload{Version: 1, Outcome: "pass"})
	if pr = l.derive(p); pr.Task("T02").State != StateReady {
		t.Fatalf("code dependent after pass: %+v", pr.Task("T02"))
	}
}

func TestDeriveExclusiveResource(t *testing.T) {
	p := &plan.Plan{
		Base:      plan.Base{ExpectedTargetSHA: "base0"},
		Resources: map[string]plan.Resource{"lock": {Paths: []string{"lock.json"}}},
		Tasks: []plan.Task{
			{ID: "T01", ExclusiveResources: []string{"lock"}},
			{ID: "T02", ExclusiveResources: []string{"lock"}},
		},
	}
	l := newLedger(t)
	l.start(p)
	pr := l.derive(p)
	if pr.Task("T01").State != StateReady || pr.Task("T02").State != StateReady {
		t.Fatal("both ready before anyone holds the resource")
	}
	l.add(DispatchReserved, "T01", "a1", DispatchReservedPayload{N: 1})
	pr = l.derive(p)
	if pr.Task("T02").State != StateBlocked || pr.Task("T02").WaitReason != "resource:lock(T01)" {
		t.Fatalf("T02: %+v", pr.Task("T02"))
	}
	l.add(IntegrationItemApplied, "T01", "", IntegrationPayload{Version: 1, Items: []string{"T01"}})
	if pr = l.derive(p); pr.Task("T02").State != StateReady {
		t.Fatalf("released after integration: %+v", pr.Task("T02"))
	}
}

func TestDeriveDeterministic(t *testing.T) {
	p := depPlan()
	l := newLedger(t)
	l.start(p)
	l.add(DispatchReserved, "T01", "a1", DispatchReservedPayload{N: 1})
	l.add(ProviderLimited, "", "", ProviderLimitedPayload{Account: "cli-b", State: BreakerLimited})
	a, _ := json.Marshal(l.derive(p))
	b, _ := json.Marshal(l.derive(p))
	if string(a) != string(b) {
		t.Fatal("derive is not deterministic")
	}
}

func TestDeriveCancel(t *testing.T) {
	p := depPlan()
	l := newLedger(t)
	l.start(p)
	l.add(CancelRequested, "", "", CancelRequestedPayload{})
	pr := l.derive(p)
	if pr.Run.Phase != PhaseCancelled || pr.Task("T01").State != StateCancelled || strings.Join(pr.Run.AllowedActions, ",") != ActionCleanupRun {
		t.Fatalf("cancel: %+v", pr.Run)
	}
}

func TestDerivePhases(t *testing.T) {
	p := onePlan()
	l := newLedger(t)
	l.add(RunCreated, "", "", RunCreatedPayload{})
	l.add(PlanProposed, "", "", PlanProposedPayload{PlanDigest: "sha256:x", Approvable: false})
	pr := l.derive(p)
	if pr.Run.Phase != PhaseDraft || !hasString(pr.Run.BlockedReasons, "approve_plan: plan has lint errors") {
		t.Fatalf("unapprovable plan: %+v", pr.Run)
	}
	l.add(PlanProposed, "", "", PlanProposedPayload{PlanDigest: "sha256:y", Approvable: true})
	l.add(PlanApproved, "", "", PlanApprovedPayload{PlanDigest: "sha256:x"})
	if pr = l.derive(p); pr.Run.PlanApproved || pr.Run.Phase != PhaseAwaitingPlanApproval {
		t.Fatalf("approval of an old digest must not count: %+v", pr.Run)
	}
	l.add(HoldRaised, "", "", HoldRaisedPayload{Reason: "ref_tampered"})
	if pr = l.derive(p); pr.Run.Phase != PhaseHeld || pr.Run.WaitReason != "ref_tampered" {
		t.Fatalf("run hold: %+v", pr.Run)
	}
	l.add(EffectResolved, "", "", EffectResolvedPayload{EffectID: "e1", Status: "unknown"})
	if pr = l.derive(p); pr.Run.Phase != PhaseRecovering {
		t.Fatalf("recovering: %+v", pr.Run)
	}
}

func TestDeriveAllowedActions(t *testing.T) {
	p := onePlan()
	l := newLedger(t)
	l.start(p)
	l.add(DispatchReserved, "T01", "a1", DispatchReservedPayload{N: 1})
	l.add(AttemptStarted, "T01", "a1", AttemptStartedPayload{Workspace: "/ws"})
	l.add(RouteDecided, "T01", "a1", RouteDecidedPayload{Class: "F-INTEGRITY", Action: ActHold, Reason: "protected path"})
	pr := l.derive(p)
	tv := pr.Task("T01")
	if tv.State != StateHeld || tv.WaitReason != "protected path" || !hasString(tv.AllowedActions, ActionResolveHold) || !hasString(tv.AllowedActions, ActionGrantBudget) {
		t.Fatalf("held: %+v", tv)
	}
	if pr.Run.Phase != PhaseWaiting || pr.Run.WaitReason != "T01: protected path" {
		t.Fatalf("run waiting: %+v", pr.Run)
	}
	l.add(HoldResolved, "T01", "", HoldResolvedPayload{Decision: DecisionRetry})
	if tv = l.derive(p).Task("T01"); tv.State != StateImplementing || !tv.RepairPending {
		t.Fatalf("retry continues the attempt: %+v", tv)
	}
	// A run-level hold and an unknown effect each name the command that
	// clears them.
	l.add(HoldRaised, "", "", HoldRaisedPayload{Reason: "ref_tampered"})
	if pr = l.derive(p); pr.Run.Phase != PhaseHeld || !hasString(pr.Run.AllowedActions, ActionResolveHold) || len(pr.Run.BlockedReasons) != 1 {
		t.Fatalf("run hold: %+v", pr.Run)
	}
	l.add(EffectResolved, "", "", EffectResolvedPayload{EffectID: "eff-1", Status: "unknown"})
	if pr = l.derive(p); pr.Run.Phase != PhaseRecovering || !hasString(pr.Run.AllowedActions, ActionResolveEffect) {
		t.Fatalf("recovering: %+v", pr.Run)
	}
}

func TestDeriveBreaker(t *testing.T) {
	p := onePlan()
	l := newLedger(t)
	l.start(p)
	l.add(ProviderLimited, "", "", ProviderLimitedPayload{Account: "cli-a", State: BreakerLimited})
	if tv := l.derive(p).Task("T01"); tv.State != StateBlocked || tv.WaitReason != "quota:cli-a" {
		t.Fatalf("breaker: %+v", tv)
	}
	l.add(ProviderLimited, "", "", ProviderLimitedPayload{Account: "cli-a", State: BreakerNormal})
	if tv := l.derive(p).Task("T01"); tv.State != StateReady {
		t.Fatalf("breaker cleared: %+v", tv)
	}
}

func TestDeriveRebuildRemovesItem(t *testing.T) {
	p := depPlan()
	l := newLedger(t)
	l.start(p)
	l.add(IntegrationItemApplied, "T01", "", IntegrationPayload{Version: 1, Items: []string{"T01"}})
	l.add(IntegrationItemApplied, "T03", "", IntegrationPayload{Version: 2, Items: []string{"T01", "T03"}})
	l.add(ManifestRebuilt, "", "", IntegrationPayload{Version: 3, Items: []string{"T01"}, Removed: []string{"T03"}})
	pr := l.derive(p)
	if pr.Task("T03").IntegratedVersion != 0 || pr.Task("T01").IntegratedVersion != 3 || pr.Run.Manifest.Version != 3 {
		t.Fatalf("rebuild: %+v %+v", pr.Task("T01"), pr.Task("T03"))
	}
}

func hasString(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func TestDeriveRequestRevisionStale(t *testing.T) {
	p := onePlan()
	l := newLedger(t)
	l.add(RunCreated, "", "", RunCreatedPayload{RequestRevision: 3})
	l.add(PlanProposed, "", "", PlanProposedPayload{PlanDigest: "sha256:x", Approvable: true, RequestRevision: 3})
	if pr := l.derive(p); pr.Run.Phase != PhaseAwaitingPlanApproval {
		t.Fatalf("current plan: %+v", pr.Run)
	}
	l.add(RequestRevised, "", "", RequestRevisedPayload{Revision: 4, Reason: "clarification answered"})
	pr := l.derive(p)
	if pr.Run.Phase != PhaseDraft || pr.Run.RequestRevision != 4 || !hasString(pr.Run.BlockedReasons, "approve_plan: plan is for request revision 3, current is 4") {
		t.Fatalf("stale plan: %+v", pr.Run)
	}
}

// TestDeriveResumeWaitsForSlot: a task that asked a question gave up its
// worker slot and the scheduler filled it; the answer resumes the task only
// when a slot is free again, and the waiting resume keeps the slot claim so
// no new task is reserved ahead of it (B12 F11).
func TestDeriveResumeWaitsForSlot(t *testing.T) {
	p := &plan.Plan{
		SchemaVersion: plan.SchemaVersion,
		Base:          plan.Base{ExpectedTargetSHA: "base0"},
		Limits:        plan.Limits{MaxParallelWorkers: 2},
		Tasks:         []plan.Task{{ID: "T01"}, {ID: "T02"}, {ID: "T03"}, {ID: "T04"}},
	}
	l := newLedger(t)
	l.start(p)
	for _, id := range []string{"T01", "T02"} {
		l.add(DispatchReserved, id, "a-"+id, DispatchReservedPayload{N: 1})
		l.add(AttemptStarted, id, "a-"+id, AttemptStartedPayload{Workspace: "/ws/" + id})
	}
	q := l.add(CompletionReported, "T01", "a-T01", CompletionReportedPayload{Status: ReportNeedsInput, Summary: "which rule?"})
	rf, _ := New(l.run, RouteDecided, RouteDecidedPayload{Class: "F-SPEC", Action: ActClarify})
	rf.TaskID, rf.AttemptID, rf.Cause = "T01", "a-T01", q.Seq
	if _, err := l.s.Append(ctx, rf); err != nil {
		t.Fatal(err)
	}
	// The question freed T01's slot: T03 takes it.
	l.add(DispatchReserved, "T03", "a-T03", DispatchReservedPayload{N: 1})
	l.add(AttemptStarted, "T03", "a-T03", AttemptStartedPayload{Workspace: "/ws/T03"})
	l.add(HoldResolved, "T01", "", HoldResolvedPayload{Decision: DecisionRetry, Note: "clarification: half up"})
	tv := l.derive(p).Task("T01")
	if tv.State != StateImplementing || !tv.RepairPending || !tv.Resuming || !tv.WaitCapacity || tv.WaitReason != "worker_capacity" {
		t.Fatalf("T01 must wait for a slot: %+v", tv)
	}
	if t04 := l.derive(p).Task("T04"); t04.State != StateReady {
		t.Fatalf("T04: %+v", t04)
	}
	// T02 stops on a hold: its slot goes to the waiting resume.
	l.add(HoldRaised, "T02", "a-T02", HoldRaisedPayload{Reason: "x"})
	if tv = l.derive(p).Task("T01"); tv.WaitCapacity || tv.WaitReason != "" {
		t.Fatalf("T01 resumes in the freed slot: %+v", tv)
	}
	l.add(RepairSent, "T01", "a-T01", RepairSentPayload{Round: 0, RequestID: "a-T01:9"})
	if tv = l.derive(p).Task("T01"); tv.Resuming || !tv.TurnOpen {
		t.Fatalf("sent: %+v", tv)
	}
}

// CL-184: what is said of a reviewer's model, and that facts and texts made
// before it was recorded stay as they are.
func TestPartyModel(t *testing.T) {
	for _, tc := range []struct {
		p          Party
		text, json string
	}{
		{Party{Binding: "r", Vendor: "openai"}, "r (openai)", `{"binding":"r","vendor":"openai"}`},
		{Party{Binding: "r"}, "r (unknown provider)", `{"binding":"r"}`},
		{Party{Binding: "r", Vendor: "google", ModelUse: ModelUse{Model: "gemini-4-neon-high"}}, "r (google, gemini-4-neon-high)", `{"binding":"r","vendor":"google","model":"gemini-4-neon-high"}`},
		{Party{Binding: "r", ModelUse: ModelUse{Model: "m", Effort: "low"}}, "r (unknown provider, m, effort low)", `{"binding":"r","model":"m","effort":"low"}`},
		{Party{Binding: "r", Vendor: "openai", ModelUse: ModelUse{Model: "m", CLIDefault: true}}, "r (openai, m, effort: its CLI's own setting)", `{"binding":"r","vendor":"openai","model":"m","cli_default":true}`},
		{Party{Binding: "r", Vendor: "openai", ModelUse: ModelUse{Effort: "low", CLIDefault: true}}, "r (openai, model: its CLI's own setting, effort low)", `{"binding":"r","vendor":"openai","effort":"low","cli_default":true}`},
		{Party{Binding: "r", Vendor: "openai", ModelUse: ModelUse{CLIDefault: true}}, "r (openai, model and effort: its CLI's own setting)", `{"binding":"r","vendor":"openai","cli_default":true}`},
	} {
		raw, err := json.Marshal(tc.p)
		if err != nil {
			t.Fatal(err)
		}
		if tc.p.String() != tc.text || string(raw) != tc.json {
			t.Errorf("%+v: %q %s", tc.p, tc.p.String(), raw)
		}
		var back Party
		if err := json.Unmarshal(raw, &back); err != nil || back != tc.p {
			t.Errorf("read back %+v, %v", back, err)
		}
	}
}
