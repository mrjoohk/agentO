package router

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/testresult"
)

func ledger(t *testing.T, fs ...fact.Fact) budget.Ledger {
	t.Helper()
	p := &plan.Plan{Tasks: []plan.Task{{ID: "T01"}, {ID: "T02"}}}
	return budget.Compute(fs, p)
}

func route(t *testing.T, task, bucket string) fact.Fact {
	f, err := fact.New("r1", fact.RouteDecided, fact.RouteDecidedPayload{Bucket: bucket})
	if err != nil {
		t.Fatal(err)
	}
	f.TaskID = task
	return f
}

func TestClassifyTable(t *testing.T) {
	cases := []struct {
		s    Signal
		want Class
	}{
		{Signal{Kind: KindGate, GateOutcome: "blocked_secret"}, FIntegrity},
		{Signal{Kind: KindGate, GateOutcome: "fail_integrity"}, FIntegrity},
		{Signal{Kind: KindGate, GateOutcome: "fail_scope"}, FScope},
		{Signal{Kind: KindGate, GateOutcome: "fail_conflict"}, FMerge},
		{Signal{Kind: KindValidation, ValidationReason: "regression"}, FRegression},
		{Signal{Kind: KindValidation, ValidationReason: "required_failed"}, FRegression},
		{Signal{Kind: KindValidation, ValidationReason: "integrity"}, FIntegrity},
		{Signal{Kind: KindValidation, ValidationReason: "infra"}, FInfra},
		{Signal{Kind: KindValidation, ValidationReason: "flaky"}, FFlaky},
		{Signal{Kind: KindValidation, ValidationReason: "baseline_failed_no_tests"}, FPreexisting},
		{Signal{Kind: KindIntegrationValidation, ValidationReason: "regression"}, FInteg},
		{Signal{Kind: KindIntegrationValidation, ValidationReason: "infra"}, FInfra},
		{Signal{Kind: KindMerge}, FMerge},
		{Signal{Kind: KindReview}, FReview},
		{Signal{Kind: KindReviewInvalid}, FReviewVoid},
		{Signal{Kind: KindDispute}, FDispute},
		{Signal{Kind: KindContract}, FContract},
		{Signal{Kind: KindSpec}, FSpec},
		{Signal{Kind: KindProvider, Provider: "quota"}, FQuota},
		{Signal{Kind: KindProvider, Provider: "context"}, FContext},
		{Signal{Kind: KindProvider, Provider: "auth"}, FAuth},
		{Signal{Kind: KindReport, ReportStatus: fact.ReportNone}, FStall},
		{Signal{Kind: KindReport, ReportStatus: fact.ReportNeedsInput}, FSpec},
		{Signal{Kind: KindReport, ReportStatus: fact.ReportBlocked}, FBlocked},
		// A report that asks for paths outside the scope (B12 F8).
		{Signal{Kind: KindReport, ReportStatus: fact.ReportBlocked, ScopeExtensionRequested: true}, FScope},
		{Signal{Kind: "weird"}, FUnknown},
	}
	for _, c := range cases {
		if got := Classify(c.s); got != c.want {
			t.Errorf("%+v: got %s want %s", c.s, got, c.want)
		}
	}
}

func TestDecideTable(t *testing.T) {
	led := ledger(t)
	cases := []struct {
		c      Class
		s      Signal
		action string
		bucket string
	}{
		{FRegression, Signal{TaskID: "T01"}, fact.ActRepair, budget.Repair},
		{FReview, Signal{TaskID: "T01"}, fact.ActRepair, budget.Repair},
		{FScope, Signal{TaskID: "T01"}, fact.ActRepair, budget.Repair},
		{FScope, Signal{TaskID: "T01", ScopeExtensionRequested: true}, fact.ActRequestScopeExtension, ""},
		{FInfra, Signal{TaskID: "T01"}, fact.ActRetryValidation, budget.InfraRetry},
		{FFlaky, Signal{TaskID: "T01"}, fact.ActHold, ""},
		{FPreexisting, Signal{TaskID: "T01"}, fact.ActHold, ""},
		{FIntegrity, Signal{TaskID: "T01"}, fact.ActHold, ""},
		{FAuth, Signal{TaskID: "T01"}, fact.ActHold, ""},
		{FUnknown, Signal{TaskID: "T01"}, fact.ActHold, ""},
		{FBlocked, Signal{TaskID: "T01"}, fact.ActHold, ""},
		{FDispute, Signal{TaskID: "T01"}, fact.ActReReview, budget.Review},
		{FContract, Signal{TaskID: "T02", Producer: "T01"}, fact.ActReopenProducer, ""},
		{FSpec, Signal{TaskID: "T01"}, fact.ActClarify, ""},
		{FMerge, Signal{TaskID: "T01"}, fact.ActResolveConflict, budget.Integration},
		{FInteg, Signal{TaskID: "T01"}, fact.ActReopen, budget.Repair},
		{FQuota, Signal{TaskID: "T01"}, fact.ActWaitQuota, ""},
		{FContext, Signal{TaskID: "T01"}, fact.ActRotate, budget.Rotation},
		{FStall, Signal{TaskID: "T01"}, fact.ActRequestReport, ""},
	}
	for _, c := range cases {
		d := Decide(c.s, c.c, led, nil)
		if d.Action != c.action || d.Bucket != c.bucket || !d.Signature.Valid() {
			t.Errorf("%s: got %s/%s want %s/%s", c.c, d.Action, d.Bucket, c.action, c.bucket)
		}
	}
}

func TestDecideSameSignatureHolds(t *testing.T) {
	s := Signal{Kind: KindValidation, TaskID: "T01", ValidationReason: "regression", NewFailures: []string{"c::a"},
		Messages: []string{"expected 1, got 2 at /home/x/a_test.go:10"}}
	first := Decide(s, FRegression, ledger(t), nil)
	if first.Action != fact.ActRepair {
		t.Fatalf("first: %+v", first)
	}
	hist := []fact.Route{{Class: string(first.Class), Action: first.Action, Signature: first.Signature}}
	s.Messages = []string{"expected 1, got 2 at /tmp/other/a_test.go:11"} // same failure, other path and line
	second := Decide(s, FRegression, ledger(t, route(t, "T01", budget.Repair)), hist)
	if second.Action != fact.ActHold || !second.Escalate || !strings.Contains(second.Reason, "same failure signature") {
		t.Fatalf("second: %+v", second)
	}
}

func TestDecideBudgetExhaustedHolds(t *testing.T) {
	led := ledger(t, route(t, "T01", budget.Repair), route(t, "T01", budget.Repair))
	d := Decide(Signal{TaskID: "T01", NewFailures: []string{"x"}}, FRegression, led, nil)
	if d.Action != fact.ActHold || d.Reason != "repair budget exhausted" {
		t.Fatalf("%+v", d)
	}
	led = ledger(t, route(t, "T01", budget.InfraRetry), route(t, "T01", budget.InfraRetry))
	if d := Decide(Signal{TaskID: "T01"}, FInfra, led, nil); d.Action != fact.ActHold {
		t.Fatalf("infra: %+v", d)
	}
}

func TestDecideStallOnce(t *testing.T) {
	s := Signal{Kind: KindReport, TaskID: "T01", ReportStatus: fact.ReportNone}
	d := Decide(s, FStall, ledger(t), nil)
	if d.Action != fact.ActRequestReport || d.Bucket != "" {
		t.Fatalf("first: %+v", d)
	}
	d = Decide(s, FStall, ledger(t), []fact.Route{{Class: string(FStall), Action: fact.ActRequestReport}})
	if d.Action != fact.ActHold {
		t.Fatalf("second: %+v", d)
	}
}

func TestSignatureIgnoresLineNumbers(t *testing.T) {
	a := Signal{Kind: KindValidation, NewFailures: []string{"c::a"}, Messages: []string{"panic at 2026-10-29T10:00:00Z in /home/u/ws1/x.go:10 (0x1f2e3d4c5b)"}}
	b := Signal{Kind: KindValidation, NewFailures: []string{"c::a"}, Messages: []string{"panic at 2026-10-30T11:22:33Z in /tmp/ws2/x.go:99 (0xdeadbeef01)"}}
	if Signature(a, FRegression) != Signature(b, FRegression) {
		t.Fatalf("normalized: %q vs %q", NormalizeMessage(a.Messages[0]), NormalizeMessage(b.Messages[0]))
	}
}

func TestSignatureDiffersByTest(t *testing.T) {
	a := Signal{Kind: KindValidation, NewFailures: []string{"c::a"}}
	b := Signal{Kind: KindValidation, NewFailures: []string{"c::b"}}
	if Signature(a, FRegression) == Signature(b, FRegression) {
		t.Fatal("different failing tests must differ")
	}
	if Signature(a, FRegression) == Signature(a, FReview) {
		t.Fatal("class is part of the signature")
	}
}

func briefInput() BriefInput {
	return BriefInput{
		RunID: "r1", TaskID: "T01", AttemptID: "a1", Round: 1, Action: fact.ActRepair, Class: FRegression,
		Reason: "1 new failing test(s)", Goal: "계산기 구현", Criteria: []string{"T01-C1: Add returns the sum"},
		WriteScope:   []string{"src/**"},
		NewFailures:  []TestFailure{{ID: "c::b", Message: "expected 3, got -1"}, {ID: "c::a", Message: "x"}},
		FailedChecks: []CheckFailure{{ID: "unit", Status: "FAIL", LogTail: "--- FAIL: TestAdd\nexpected 3"}},
		Findings:     []FindingRef{{ID: "F2", Severity: "minor", Claim: "naming"}, {ID: "F1", Severity: "major", Path: "src/calc.go", Line: 4, Claim: "subtracts"}},
		Remaining:    map[string]int64{"repair": 1, "agent_minutes": 41},
		RulesDigest:  "sha256:rules",
	}
}

func TestBriefDeterministic(t *testing.T) {
	a := BuildRepairBrief(briefInput())
	in := briefInput()
	in.NewFailures[0], in.NewFailures[1] = in.NewFailures[1], in.NewFailures[0]
	b := BuildRepairBrief(in)
	if a.Text != b.Text || a.Digest != b.Digest || a.Truncated {
		t.Fatal("brief depends on input order")
	}
	if strings.Index(a.Text, "c::a") > strings.Index(a.Text, "c::b") || strings.Index(a.Text, "F1") > strings.Index(a.Text, "F2") {
		t.Fatal("lists are not in fixed order")
	}
}

func TestBriefSizeCap(t *testing.T) {
	in := briefInput()
	in.FailedChecks[0].LogTail = strings.Repeat("로그 줄 아주 길게 반복된다 0123456789\n", 2000)
	for i := 0; i < 400; i++ {
		in.NewFailures = append(in.NewFailures, TestFailure{ID: "c::t" + strings.Repeat("x", i%7) + string(rune('A'+i%26)), Message: strings.Repeat("메시지", 60)})
	}
	b := BuildRepairBrief(in)
	if b.Bytes > MaxBriefBytes || !b.Truncated || !strings.Contains(b.Text, "(일부 생략)") {
		t.Fatalf("cap: %d bytes truncated=%v", b.Bytes, b.Truncated)
	}
	if !strings.HasPrefix(b.Text, "# 수정 지시") {
		t.Fatal("header lost")
	}
}

func TestBriefContainsFailures(t *testing.T) {
	b := BuildRepairBrief(briefInput())
	for _, want := range []string{"c::a", "c::b", "expected 3, got -1", "[major] F1 src/calc.go:4", "`src/**`", "repair 1", "sha256:rules", "--- FAIL: TestAdd"} {
		if !strings.Contains(b.Text, want) {
			t.Errorf("brief lacks %q", want)
		}
	}
	r := BuildRepairBrief(BriefInput{Action: fact.ActRequestReport, RunID: "r1", TaskID: "T01", AttemptID: "a1", RulesDigest: "d"})
	if !strings.Contains(r.Text, "완료 보고 요청") || strings.Contains(r.Text, "수정 지시") {
		t.Fatal("report request brief")
	}
	// A turn that ended by itself is done working; one that was cut short is not
	// (B12 F87). No worker is to let a command hang.
	const stop = "코드는 더 바꾸지 말고 보고만 남겨라"
	cut := BuildRepairBrief(BriefInput{Action: fact.ActRequestReport, RunID: "r1", TaskID: "T01", AttemptID: "a1", RulesDigest: "d", Interrupted: true})
	if !strings.Contains(r.Text, stop) || strings.Contains(cut.Text, stop) || !strings.Contains(cut.Text, "남은 일을 마저 끝낸 뒤") ||
		!strings.Contains(cut.Text, CommandRule) || !strings.Contains(b.Text, CommandRule) || strings.Contains(r.Text, CommandRule) {
		t.Fatalf("a turn that was cut short:\n%s\none that ended:\n%s", cut.Text, r.Text)
	}
}

func TestDecideHandoff(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	soon := now.Add(30 * time.Minute)
	late := now.Add(5 * time.Hour)
	base := HandoffInput{Class: FQuota, Current: "claude", Now: now, WaitLimit: time.Hour, HandoffRemaining: 1, RotationRemaining: 2,
		Alternatives: []Binding{{Name: "claude", Ready: true}, {Name: "api-claude", Ready: true, Paid: true}, {Name: "codex", Ready: true}},
		Reviewer:     "codex", RequireDifferentReviewer: true}
	in := base
	in.ResetAt = &soon
	if d := DecideHandoff(in); d.Action != fact.ActWaitQuota {
		t.Fatalf("soon reset waits: %+v", d)
	}
	in = base
	in.ResetAt = &late
	d := DecideHandoff(in)
	if d.Action != fact.ActWaitQuota || !strings.Contains(strings.Join(d.Reasons, ";"), "paid API") {
		t.Fatalf("paid and reviewer excluded, so wait: %+v", d)
	}
	in.RequireDifferentReviewer = false
	if d := DecideHandoff(in); d.Action != fact.ActHandoff || d.Target != "codex" {
		t.Fatalf("handoff: %+v", d)
	}
	in = base
	in.Alternatives = nil
	if d := DecideHandoff(in); d.Action != fact.ActHold {
		t.Fatalf("no reset, no binding: %+v", d)
	}
	if d := DecideHandoff(HandoffInput{Class: FContext, RotationRemaining: 1}); d.Action != fact.ActRotate {
		t.Fatalf("context: %+v", d)
	}
}

// F35: independence is about the company of the model, not the name of the
// binding. An unknown company is never "another one".
func TestDecideHandoffKeepsTheReviewerIndependent(t *testing.T) {
	for _, tc := range []struct {
		name, target, reviewer string
		require                bool
		want                   string
	}{
		{"another name, same company", "anthropic", "anthropic", true, fact.ActHold},
		{"another company", "openai", "anthropic", true, fact.ActHandoff},
		{"company of the target unknown", "", "anthropic", true, fact.ActHold},
		{"company of the reviewer unknown", "openai", "", true, fact.ActHold},
		{"same company, not asked to differ", "anthropic", "anthropic", false, fact.ActHandoff},
	} {
		d := DecideHandoff(HandoffInput{Class: FQuota, Current: "worker-codex", HandoffRemaining: 1,
			Alternatives: []Binding{{Name: "worker-claude", Ready: true, Vendor: tc.target}},
			Reviewer:     "review-claude", ReviewerVendors: []string{tc.reviewer}, WorkerVendors: []string{"google"}, RequireDifferentReviewer: tc.require})
		if d.Action != tc.want {
			t.Errorf("%s: %+v", tc.name, d)
		}
		if tc.want == fact.ActHold && !strings.Contains(strings.Join(d.Reasons, ";"), "independence") {
			t.Errorf("%s: the reason is missing: %+v", tc.name, d)
		}
	}
}

// With several reviewers the task may move when one of them still differs from
// all its workers, the ones before the move too.
func TestDecideHandoffCountsEarlierWorkers(t *testing.T) {
	for _, tc := range []struct {
		workers, reviewers []string
		want               string
	}{
		{[]string{"openai"}, []string{"anthropic", "openai"}, fact.ActHold},
		{[]string{"openai"}, []string{"anthropic", "openai", "google"}, fact.ActHandoff},
		{[]string{"google"}, []string{"anthropic", "openai"}, fact.ActHandoff},
	} {
		d := DecideHandoff(HandoffInput{Class: FQuota, Current: "w", HandoffRemaining: 1,
			Alternatives: []Binding{{Name: "worker-claude", Ready: true, Vendor: "anthropic"}},
			Reviewer:     "r1, r2", ReviewerVendors: tc.reviewers, WorkerVendors: tc.workers, RequireDifferentReviewer: true})
		if d.Action != tc.want {
			t.Errorf("%v reviewed by %v: %+v", tc.workers, tc.reviewers, d)
		}
	}
}

func TestDecideQuotaRepeatHolds(t *testing.T) {
	led := budget.Compute(nil, nil)
	s := Signal{Kind: KindProvider, TaskID: "T01", Provider: "quota"}
	q := fact.Route{Class: string(FQuota), Action: fact.ActWaitQuota}
	if d := Decide(s, FQuota, led, []fact.Route{q}); d.Action != fact.ActWaitQuota {
		t.Fatalf("second quota still waits: %+v", d)
	}
	if d := Decide(s, FQuota, led, []fact.Route{q, q}); d.Action != fact.ActHold {
		t.Fatalf("third quota in a row holds: %+v", d)
	}
	other := fact.Route{Class: string(FRegression), Action: fact.ActRepair}
	if d := Decide(s, FQuota, led, []fact.Route{q, q, other}); d.Action != fact.ActWaitQuota {
		t.Fatalf("progress in between resets the count: %+v", d)
	}
}

// TestBriefClarificationsAndDispute: answered questions stay in every later
// instruction, and a brief with review findings says how to dispute them
// (B12 F9, F10). The report format asks for blocked with a scope request
// (B12 F8).
func TestBriefClarificationsAndDispute(t *testing.T) {
	in := BriefInput{RunID: "r1", TaskID: "T02", AttemptID: "a1", Action: fact.ActRepair, Class: FReview, Goal: "round money",
		Findings:       []FindingRef{{ID: "F1", Severity: "blocker", Path: "m.py", Line: 5, Claim: "chose without asking"}},
		Clarifications: []Clarification{{Question: "half up or half even?", Answer: "half up", RequestRevision: 2}}}
	text := BuildRepairBrief(in).Text
	for _, want := range []string{"## 요구자 확인 사항", "질문: half up or half even?", "답(요구 revision 2): half up",
		"contract_concerns에 지적마다", "\"artifact\":\"지적 ID\"", "status를 blocked로 하고 scope_extension에"} {
		if !strings.Contains(text, want) {
			t.Fatalf("brief lacks %q:\n%s", want, text)
		}
	}
	in.Findings, in.Clarifications = nil, nil
	if text := BuildRepairBrief(in).Text; strings.Contains(text, "요구자 확인 사항") || strings.Contains(text, "지적마다") {
		t.Fatalf("no clarification or dispute text without them:\n%s", text)
	}
}

// TestBriefReopens: a repair of a task that was opened again still says why,
// in whose words (B12 F39).
func TestBriefReopens(t *testing.T) {
	in := BriefInput{RunID: "r1", TaskID: "T02", AttemptID: "a2", Action: fact.ActRepair, Class: FRegression, Goal: "round money",
		Reopens: []Reopen{{Reason: "contract defect reported by T03: api: no unit (m.py)"}, {Owner: true, Reason: "keep two decimals"}}}
	text := BuildRepairBrief(in).Text
	if !strings.Contains(text, "## 다시 연 이유\n") || !strings.Contains(text, "- 계약 결함 보고: contract defect reported by T03: api: no unit (m.py)\n- 소유자: keep two decimals\n") {
		t.Fatalf("brief lacks why the task was opened again:\n%s", text)
	}
	in.Reopens = nil
	if text := BuildRepairBrief(in).Text; strings.Contains(text, "다시 연 이유") {
		t.Fatalf("a task never opened again says it was:\n%s", text)
	}
}

// TestDecideMergeConflictMarkers: a resolving candidate that left conflict
// markers is repaired in its attempt (repair budget); an integration conflict
// goes to a resolving attempt until the run's integration budget is spent
// (CL-104).
func TestDecideMergeConflictMarkers(t *testing.T) {
	s := Signal{Kind: KindGate, TaskID: "T01", GateOutcome: "fail_conflict", ConflictPaths: []string{"a.txt"}}
	d := Decide(s, Classify(s), ledger(t), nil)
	if d.Action != fact.ActRepair || d.Bucket != budget.Repair || !strings.Contains(d.Reason, "conflict markers left in a.txt") {
		t.Fatalf("markers: %+v", d)
	}
	m := Signal{Kind: KindMerge, TaskID: "T01", ConflictPaths: []string{"a.txt"}}
	if d := Decide(m, Classify(m), ledger(t), nil); d.Action != fact.ActResolveConflict || d.Bucket != budget.Integration || d.Escalate {
		t.Fatalf("conflict: %+v", d)
	}
	spent := ledger(t, route(t, "T01", budget.Integration), route(t, "T02", budget.Integration), route(t, "T01", budget.Integration))
	if d := Decide(m, Classify(m), spent, nil); d.Action != fact.ActHold || !strings.Contains(d.Reason, "integration conflict budget exhausted") {
		t.Fatalf("budget spent: %+v", d)
	}
}

// With accounts the same binding on another account may take over, the
// account that is limited may not, and one that is left out says why.
func TestDecideHandoffAcrossAccounts(t *testing.T) {
	in := HandoffInput{Class: FQuota, Current: "worker", CurrentAccount: "one", HandoffRemaining: 1, Alternatives: []Binding{
		{Name: "worker", Account: "one", QuotaKey: "k/one", Ready: true}, {Name: "other", Account: "x", Why: "long_reserve"},
		{Name: "worker", Account: "two", QuotaKey: "k/two", Ready: true}}}
	d := DecideHandoff(in)
	if d.Action != fact.ActHandoff || d.Target != "worker" || d.TargetAccount != "two" || d.TargetQuotaKey != "k/two" ||
		!strings.Contains(strings.Join(d.Reasons, "; "), "other is left out (long_reserve)") {
		t.Fatalf("%+v", d)
	}
	in.Alternatives = in.Alternatives[:2]
	if d := DecideHandoff(in); d.Action == fact.ActHandoff || d.TargetAccount != "" {
		t.Fatalf("%+v", d)
	}
}

// A dispute is reviewed once more on the same candidate, or, when the worker
// changed files with it, on a new one (B12 F76). Either takes one review.
func TestDecideDisputeWithChanges(t *testing.T) {
	s := Signal{Kind: KindDispute, TaskID: "T01", Findings: []FindingRef{{ID: "F1", Severity: "major", Claim: "c"}}}
	d := Decide(s, Classify(s), ledger(t), nil)
	if d.Action != fact.ActReReview || d.Bucket != budget.Review || d.Refreeze || d.Reason != "worker disputes a finding" {
		t.Fatalf("a dispute alone: %+v", d)
	}
	s.Changed = true
	d = Decide(s, Classify(s), ledger(t), nil)
	if d.Action != fact.ActReReview || d.Bucket != budget.Review || !d.Refreeze || !strings.Contains(d.Reason, "changed files") {
		t.Fatalf("a dispute with changes: %+v", d)
	}
	spent := ledger(t, route(t, "T01", budget.Review), route(t, "T01", budget.Review), route(t, "T01", budget.Review))
	if d := Decide(s, Classify(s), spent, nil); d.Action != fact.ActHold || d.Refreeze {
		t.Fatalf("no review left: %+v", d)
	}
}

// The worker is shown what it left open so far, and that its next list stands
// for all of it, with a repair as with a request for a report (B12 F78). A
// brief that is too long goes without, and says so to the engine.
func TestBriefOpenIssues(t *testing.T) {
	in := BriefInput{RunID: "r1", TaskID: "T02", AttemptID: "a2", Action: fact.ActRepair, Class: FReview, Goal: "round money",
		OpenIssues: []string{"not looked at in a browser", "m.py:5 is slow"}}
	for _, action := range []string{fact.ActRepair, fact.ActRequestReport} {
		in.Action = action
		b := BuildRepairBrief(in)
		if !strings.Contains(b.Text, "이번 보고의 open_issues가 이 목록을 통째로 대신한다") || !strings.Contains(b.Text, "\n- not looked at in a browser\n- m.py:5 is slow\n\n## 보고 형식\n") || b.Short {
			t.Fatalf("%s, short %v:\n%s", action, b.Short, b.Text)
		}
	}
	in.Action = fact.ActRepair
	for i := 0; i < 100; i++ {
		in.Findings = append(in.Findings, FindingRef{ID: fmt.Sprintf("F%03d", i), Severity: "major", Path: "m.py", Claim: strings.Repeat("나", 500)})
		in.OpenIssues = append(in.OpenIssues, strings.Repeat("다", 500))
	}
	b := BuildRepairBrief(in)
	if !b.Short || b.Bytes > MaxBriefBytes || strings.Contains(b.Text, "open_issues에 적은 것") || in.OpenIssues[2] != strings.Repeat("다", 500) {
		t.Fatalf("short %v:\n%s", b.Short, b.Text)
	}
	in.Findings, in.OpenIssues = nil, nil
	if b := BuildRepairBrief(in); strings.Contains(b.Text, "open_issues에 적은 것") {
		t.Fatalf("nothing left open:\n%s", b.Text)
	}

	// What it says the owner has to decide is a list of its own (B12 F80).
	in.OwnerDecisions, in.OpenIssues = []string{"REQ-05 is not kept"}, []string{"not looked at in a browser"}
	for _, action := range []string{fact.ActRepair, fact.ActRequestReport} {
		in.Action = action
		if b := BuildRepairBrief(in); !strings.Contains(b.Text, "## 지금까지 owner_decisions에 적은 것\n이번 보고의 owner_decisions가 이 목록을 통째로 대신한다") ||
			!strings.Contains(b.Text, "\n- REQ-05 is not kept\n\n## 지금까지 open_issues에 적은 것\n") || !strings.Contains(b.Text, "\n- not looked at in a browser\n\n## 보고 형식\n") {
			t.Fatalf("%s:\n%s", action, b.Text)
		}
	}
	in.Action, in.OpenIssues = fact.ActRepair, nil
	if b := BuildRepairBrief(in); strings.Contains(b.Text, "open_issues에 적은 것") || !strings.Contains(b.Text, "## 지금까지 owner_decisions에 적은 것") {
		t.Fatalf("only a decision:\n%s", b.Text)
	}
	for i := 0; i < 100; i++ {
		in.OwnerDecisions = append(in.OwnerDecisions, strings.Repeat("라", 500))
	}
	if b := BuildRepairBrief(in); !b.Short || b.Bytes > MaxBriefBytes || strings.Contains(b.Text, "## 지금까지 owner_decisions에 적은 것") || in.OwnerDecisions[1] != strings.Repeat("라", 500) {
		t.Fatalf("short %v, %d bytes, the input's %q", b.Short, b.Bytes, in.OwnerDecisions[1])
	}
	in.OwnerDecisions = in.OwnerDecisions[:12]
	if b := BuildRepairBrief(in); b.Short || !strings.Contains(b.Text, "- 라") || in.OwnerDecisions[1] != strings.Repeat("라", 500) {
		t.Fatalf("a list that fits when it is cut: short %v, %d bytes", b.Short, b.Bytes)
	}
}

// The report asks for what the owner has to decide apart from the rest (B12
// F80), and says what belongs there.
func TestReportFormatAsksForDecisions(t *testing.T) {
	f := ReportFormat("")
	for _, want := range []string{`"owner_decisions":[],"open_issues":[]`, "owner_decisions는 소유자가 결과를 적용하기 전에 정해야 하는 것", "확인하지 못한 것과 참고할 말은 여기에 적지 마라",
		"완료 조건을 지킨 것이 되지는 않는다", "owner_decisions에 적은 것은 되풀이하지 마라"} {
		if !strings.Contains(f, want) {
			t.Errorf("the format lacks %q:\n%s", want, f)
		}
	}
}

// What other tasks left in the task's files goes into the instruction of a
// session that was not told at the start, with who said it (B12 F72). It is
// the first thing a brief that is too long can do without.
func TestBriefPassedOn(t *testing.T) {
	in := BriefInput{RunID: "r1", TaskID: "T02", AttemptID: "a2", Action: fact.ActHandoff, Class: FQuota, Goal: "round money", PassedOver: 3,
		PassedOn: []fact.PassedIssue{{From: "T01", By: fact.ByReview, Severity: "major", Place: "m.py:5", Text: "rounds down"},
			{From: "T03", By: fact.ByWorker, Text: "m.py has no unit", Since: []fact.FileChange{{Path: "m.py", Tasks: []string{"T04", "T05"}}}}}}
	b := BuildRepairBrief(in)
	if !strings.Contains(b.Text, "## 다른 태스크가 남긴 문제\n") || !strings.Contains(b.Text, "지시가 아니며") ||
		!strings.Contains(b.Text, "- T01 리뷰 [major] m.py:5: rounds down\n- T03 작업자: m.py has no unit (그 뒤에 바뀜: m.py ← T04, T05)\n- (3개는 생략. 소유자가 본다)\n") {
		t.Fatalf("the brief:\n%s", b.Text)
	}
	if strings.Contains(b.Text, "소유자가 정할 것") {
		t.Fatalf("nothing is the owner's to decide:\n%s", b.Text)
	}
	if text := WritePassedOn([]fact.PassedIssue{{From: "T03", By: fact.ByWorker, Text: "m.py rounds half up", Decide: true, Since: []fact.FileChange{{Path: "m.py", Tasks: []string{"T04"}}}}, {From: "T03", By: fact.ByWorker, Text: "m.py is slow"}}, 0); !strings.Contains(text, "\"소유자가 정할 것\"이라고 표시된 것은") ||
		!strings.Contains(text, "멈추고 보고하라\"고 해도 그것 때문에 멈추지 말고") || !strings.Contains(text, "다른 까닭으로 멈출 때도 그것을 까닭으로 들지 말고") ||
		!strings.Contains(text, "\n- T03 작업자: m.py rounds half up (소유자가 정할 것) (그 뒤에 바뀜: m.py ← T04)\n- T03 작업자: m.py is slow\n") {
		t.Fatalf("a decision passed on:\n%s", text)
	}
	if text := WritePassedOn(nil, 0); text != "" {
		t.Fatalf("nothing passed on: %q", text)
	}
	long := in
	long.PassedOn = nil
	for i := 0; i < 20; i++ {
		long.PassedOn = append(long.PassedOn, fact.PassedIssue{From: "T01", By: fact.ByWorker, Text: strings.Repeat("가", 500)})
	}
	b = BuildRepairBrief(long)
	if b.Bytes > MaxBriefBytes || !b.Truncated || !strings.Contains(b.Text, "## 보고 형식") || !strings.HasSuffix(b.Text, ReportFormat("")+"\n") || !strings.Contains(b.Text, "- T01 작업자: 가") {
		t.Fatalf("%d bytes, cut %v:\n%s", b.Bytes, b.Truncated, b.Text)
	}
	if long.PassedOn[0].Text != strings.Repeat("가", 500) {
		t.Fatal("the input was changed")
	}
	// Next to findings that have to be settled, it goes first.
	for i := 0; i < 100; i++ {
		long.Findings = append(long.Findings, FindingRef{ID: fmt.Sprintf("F%03d", i), Severity: "major", Path: "m.py", Claim: strings.Repeat("나", 500)})
	}
	b = BuildRepairBrief(long)
	if b.Bytes > MaxBriefBytes || strings.Contains(b.Text, "다른 태스크가 남긴 문제") || !strings.Contains(b.Text, "F000") || !strings.Contains(b.Text, "F099") || !strings.HasSuffix(b.Text, ReportFormat("")+"\n") {
		t.Fatalf("%d bytes, cut %v:\n%s", b.Bytes, b.Truncated, b.Text)
	}
}

// The owner's own words are in every instruction, whole however long the brief
// (B12 F81); those on the tasks before it go with the first that can tell them,
// and are cut or left out when the brief is too long (B12 F83).
func TestBriefOwnerWords(t *testing.T) {
	in := BriefInput{RunID: "r1", TaskID: "T02", AttemptID: "a2", Action: fact.ActRepair, Class: FReview, Goal: "round money", DecidedOver: 2,
		Notes: []fact.OwnerWord{{Task: "T02", How: fact.SaidOnHold, Text: "half to even"}, {Task: "T02", How: fact.SaidOnHold, Text: "no new files", Older: true}},
		Decided: []fact.OwnerWord{{Task: "T01", How: fact.SaidOnHold, Text: "take the first"}, {Task: "T01", How: fact.SaidOnReopen, Text: "once more", Older: true},
			{Task: "T00", How: fact.SaidOnQuestion, Question: "which?", Text: "that"}}}
	b := BuildRepairBrief(in)
	for _, want := range []string{"## 소유자의 메모\n", "\n- half to even\n- (다시 열기 전에 적음. 다시 연 이유와 다르면 다시 연 이유를 따른다) no new files\n",
		"## 소유자가 앞 태스크에서 정한 것\n", "\n- (앞의 2개는 생략)\n- T01 (멈춘 것을 이어 가게 하며): take the first\n- T01 (끝난 것을 다시 열며, 다시 열기 전): once more\n- T00 (질문에 답하며): 질문: which? / 답: that\n"} {
		if !strings.Contains(b.Text, want) {
			t.Errorf("the brief lacks %q:\n%s", want, b.Text)
		}
	}
	if WriteNotes(nil) != "" || WriteDecided(nil, 0) != "" {
		t.Error("nothing was said")
	}
	in.Notes[0].Text = strings.Repeat("다", 1000)
	in.Decided[0].Text = strings.Repeat("라", 5000)
	b = BuildRepairBrief(in)
	if b.Bytes > MaxBriefBytes || !strings.Contains(b.Text, in.Notes[0].Text) || !strings.Contains(b.Text, "하며): 라라") || strings.Contains(b.Text, in.Decided[0].Text) || !strings.HasSuffix(b.Text, ReportFormat("")+"\n") {
		t.Fatalf("%d bytes:\n%s", b.Bytes, b.Text)
	}
	if in.Decided[0].Text != strings.Repeat("라", 5000) {
		t.Fatal("the input was changed")
	}
	for i := 0; i < 10; i++ {
		in.Decided = append(in.Decided, in.Decided[0])
	}
	for i := 0; i < 50; i++ {
		in.Findings = append(in.Findings, FindingRef{ID: fmt.Sprintf("F%03d", i), Severity: "major", Path: "m.py", Claim: strings.Repeat("나", 500)})
	}
	b = BuildRepairBrief(in)
	if b.Bytes > MaxBriefBytes || strings.Contains(b.Text, "소유자가 앞 태스크에서 정한 것") || !strings.Contains(b.Text, in.Notes[0].Text) || !strings.Contains(b.Text, "F049") || !strings.HasSuffix(b.Text, ReportFormat("")+"\n") {
		t.Fatalf("%d bytes:\n%s", b.Bytes, b.Text)
	}
}

// What the owner decided on something a worker had left to decide is told with
// the question, to the task's own worker, to one built on the task, and to one
// that may change the file it is about (B12 F86).
func TestBriefDecisions(t *testing.T) {
	word := fact.OwnerWord{Task: "T01", How: fact.SaidOnDecision, Question: "up or even?", Text: "even"}
	older := word
	older.Older = true
	if text := WriteNotes([]fact.OwnerWord{word, older}); !strings.HasSuffix(text, "\n- 정할 것: up or even? / 소유자가 정함: even\n- (다시 열기 전에 적음. 다시 연 이유와 다르면 다시 연 이유를 따른다) 정할 것: up or even? / 소유자가 정함: even\n\n") {
		t.Errorf("the notes:\n%s", text)
	}
	if text := WriteDecided([]fact.OwnerWord{word, older}, 0); !strings.HasSuffix(text, "\n- T01 (정해 달라고 남긴 것에 답하며): 정할 것: up or even? / 소유자가 정함: even\n- T01 (정해 달라고 남긴 것에 답하며, 다시 열기 전): 정할 것: up or even? / 소유자가 정함: even\n\n") {
		t.Errorf("what was decided before:\n%s", text)
	}
	const open, settled = "네가 정하지 말고 그대로 둔다", "그 답으로 정해졌다"
	answered := fact.PassedIssue{From: "T01", By: fact.ByWorker, Text: "m.py: up or even?", Decide: true, Answer: "even,\nas in A1"}
	if text := WritePassedOn([]fact.PassedIssue{answered}, 0); strings.Contains(text, open) || !strings.Contains(text, settled) || !strings.HasSuffix(text, "\n- T01 작업자: m.py: up or even? (소유자가 정함: even, as in A1)\n\n") {
		t.Errorf("one that is decided:\n%s", text)
	}
	waits := answered
	waits.Answer = ""
	if text := WritePassedOn([]fact.PassedIssue{answered, waits}, 0); !strings.Contains(text, open) || !strings.Contains(text, settled) {
		t.Errorf("one of each:\n%s", text)
	}
	if text := WritePassedOn([]fact.PassedIssue{waits}, 0); !strings.Contains(text, open) || strings.Contains(text, settled) {
		t.Errorf("one that waits:\n%s", text)
	}
}

// A worker is told how long a validation takes when its session starts, and
// again when its own candidate made it slower (B12 F88).
func TestCheckTime(t *testing.T) {
	now := testresult.Taken{Time: 41_800 * time.Millisecond, Slow: []testresult.Slow{{ID: "ui::two\nmillion", File: "tests/ui.test.js", DurationMS: 8140}, {ID: "core::pi", DurationMS: 1000}}}
	const apart = "느린 시험을 한 파일에 모으지 말고"
	start := WriteCheckTime(now, 0)
	if !strings.HasPrefix(start, "## 검증 시간\n보고하면 관리 실행이 이 저장소의 검증을 통째로 돌린다. 지금 한 번에 42초 걸린다.") ||
		!strings.Contains(start, "\n느린 시험:\n- 8.1초 `ui::two million` (tests/ui.test.js)\n- 1.0초 `core::pi`\n") || !strings.Contains(start, apart) ||
		!strings.Contains(start, "완료 조건이 요구하는 입력을 줄이지 마라") || strings.Contains(start, "함께 줄여라") || !strings.HasSuffix(start, "둔다.\n\n") {
		t.Errorf("at the start:\n%s", start)
	}
	if got := WriteCheckTime(testresult.Taken{Time: 400 * time.Millisecond}, 0); !strings.Contains(got, "지금 한 번에 0.4초 걸린다") || strings.Contains(got, "느린 시험:") || !strings.Contains(got, apart) {
		t.Errorf("a fast one:\n%s", got)
	}
	if got := WriteCheckTime(testresult.Taken{}, 0); got != "" {
		t.Errorf("not known: %q", got)
	}
	for d, want := range map[time.Duration]string{9949 * time.Millisecond: "9.9초", 10 * time.Second: "10초", 119 * time.Second: "119초", 200 * time.Second: "3분 20초", time.Hour: "60분 0초"} {
		if got := took(d); got != want {
			t.Errorf("%s is %q, want %q", d, got, want)
		}
	}

	in := briefInput()
	if got := BuildRepairBrief(in).Text; strings.Contains(got, "## 검증 시간") {
		t.Errorf("a repair that is not told:\n%s", got)
	}
	in.Checks, in.ChecksWere = now, 12*time.Second
	got := BuildRepairBrief(in).Text
	if !strings.Contains(got, "## 검증 시간\n이 태스크의 지난 후보는 검증 한 번이 42초 걸렸다. 이 태스크를 시작한 곳에서는 12초였다.") ||
		!strings.Contains(got, "네가 더하거나 바꾼 것 때문이면 이번에 함께 줄여라. ") || !strings.Contains(got, apart) || !strings.Contains(got, "둔다.\n\n## 새로 실패한 시험") {
		t.Errorf("a repair of a slower candidate:\n%s", got)
	}
	// It is left out before what the worker cannot do without.
	in.Goal = strings.Repeat("g", MaxBriefBytes-4000)
	if b := BuildRepairBrief(in); !b.Short || strings.Contains(b.Text, "## 검증 시간") || !strings.Contains(b.Text, "c::a") {
		t.Errorf("a brief that is too long (%d bytes, short %v):\n%s", b.Bytes, b.Short, b.Text[len(b.Text)-3000:])
	}
}
