package engine_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// Failure paths found by the B12 real-worker run (rd/b12_runbook.md 8, F8 to
// F11).

func packageRisk(t *testing.T, w *world, run string) map[string][]string {
	t.Helper()
	fs := w.factsOf(run, fact.FinalPackageBuilt)
	if len(fs) == 0 {
		t.Fatal("no final package")
	}
	var pkg struct {
		Risk map[string]json.RawMessage `json:"risk"`
	}
	if err := json.Unmarshal(payload[fact.FinalPackageBuiltPayload](t, fs[len(fs)-1]).Package, &pkg); err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for k, v := range pkg.Risk {
		var xs []string
		if json.Unmarshal(v, &xs) == nil {
			out[k] = xs
		}
	}
	return out
}

// TestE2EScopeExtensionRequestedByReport: the worker stops before touching a
// path outside its scope and asks for it, as the report format says (no
// out-of-scope change for the gate to see). That is a scope extension
// request; approving it resumes the attempt, whose brief does not ask to
// revert the approved path (F8, AT40).
func TestE2EScopeExtensionRequestedByReport(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			writes(map[string]string{"src/t01.txt": "2+2=4\n"})(req)
			// src/t01.txt is already in scope and is not requested again.
			return engine.WorkerOutcome{Status: fact.ReportBlocked, Summary: "docs/t01.md is outside my scope", RulesDigest: rulesDigest,
				DurationMS: 1000, ScopeExtension: []string{"src/t01.txt", "docs/t01.md"}}
		}
		return done(writes(map[string]string{"docs/t01.md": "how 2+2 works\n"}))(turn, req)
	}
	run := w.start(w.plan(task("T01", "add with a note", "src/t01.txt")))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if tv.State != fact.StateHeld || tv.HoldReason != fact.ActRequestScopeExtension {
		t.Fatalf("T01 must wait for the scope decision: %+v", tv)
	}
	rs := routes(w, run, "T01")
	if len(rs) != 1 || rs[0].Class != "F-SCOPE" || !strings.HasSuffix(rs[0].Reason, ": docs/t01.md") {
		t.Fatalf("routes: %+v", rs)
	}
	if _, err := w.c.ApproveScopeExtension(ctx, "owner", engine.ApproveScopeExtensionCmd{ID: "x", RunID: run, TaskID: "T01",
		Paths: []string{"docs/t01.md"}, PlanDigest: pr.Run.PlanDigest, ExpectedSeq: tv.LastSeq}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	sends := w.worker.sends("T01")
	if len(sends) != 2 || sends[1].AttemptID != sends[0].AttemptID {
		t.Fatalf("T01 continues in its attempt: %d sends", len(sends))
	}
	brief := sends[1].Instruction
	if !strings.Contains(brief, "범위 확장이 승인되었다") || !strings.Contains(brief, "- `docs/t01.md`") || strings.Contains(brief, "범위 위반") {
		t.Fatalf("resume brief:\n%s", brief)
	}
	if w.file(pr.Run.Manifest.Tip, "docs/t01.md") != "how 2+2 works" {
		t.Fatal("the approved path is integrated")
	}
	if got := packageRisk(t, w, run)["scope_extensions"]; strings.Join(got, ",") != "T01: docs/t01.md" {
		t.Fatalf("package scope extensions: %v", got)
	}
}

// TestE2EGateScopeApprovedBriefDoesNotRevert: when the gate caught the
// out-of-scope change and the owner approved it, the resume brief does not
// list the approved path as a violation to revert.
func TestE2EGateScopeApprovedBriefDoesNotRevert(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		writes(map[string]string{"src/t01.txt": "2+2=4\n", "docs/t01.md": "how 2+2 works\n"})(req)
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", RulesDigest: rulesDigest, DurationMS: 1000,
			ScopeExtension: []string{"docs/t01.md"}}
	}
	run := w.start(w.plan(task("T01", "add with a note", "src/t01.txt")))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if _, err := w.c.ApproveScopeExtension(ctx, "owner", engine.ApproveScopeExtensionCmd{ID: "x", RunID: run, TaskID: "T01",
		Paths: []string{"docs/t01.md"}, PlanDigest: pr.Run.PlanDigest, ExpectedSeq: tv.LastSeq}); err != nil {
		t.Fatal(err)
	}
	w.settle(run)
	if brief := w.worker.sends("T01")[1].Instruction; strings.Contains(brief, "범위 위반") {
		t.Fatalf("approved path listed as a violation:\n%s", brief)
	}
}

// TestE2EReviewerSeesClarification: the requester's answer reaches the
// reviewer and every later worker instruction, so following the answer is not
// flagged as guessing (F9).
func TestE2EReviewerSeesClarification(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			return engine.WorkerOutcome{Status: fact.ReportNeedsInput, Summary: "2+2 or 3+3?", RulesDigest: rulesDigest, DurationMS: 1000}
		}
		return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
	}
	w.reviewer.fn = func(n int, req engine.ReviewRequest) review.Result {
		cs := req.Brief.Clarifications
		if len(cs) == 1 && cs[0].Question == "2+2 or 3+3?" && cs[0].Answer == "2+2" && cs[0].RequestRevision == 2 &&
			strings.Contains(review.RenderBrief(req.Brief), "part of the requirement") {
			return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}
		}
		return review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{{ID: "F1", Severity: review.SevBlocker,
			Path: "src/t01.txt", Line: 1, Quote: "2+2=4", Claim: "chose 2+2 without asking"}}}
	}
	run := w.start(w.plan(task("T01", "add 2+2 or 3+3; ask which first", "src/t01.txt")))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if tv.State != fact.StateWaitingInput {
		t.Fatalf("T01 %s", tv.State)
	}
	if _, err := w.c.AnswerClarification(ctx, "owner", engine.AnswerClarificationCmd{ID: "a1", RunID: run, TaskID: "T01",
		ExpectedSeq: tv.LastSeq, Answer: "2+2"}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s; routes %+v", pr.Run.Phase, pr.Run.WaitReason, routes(w, run, "T01"))
	}
	if len(w.reviewer.calls) != 1 {
		t.Fatalf("one review approves: %d", len(w.reviewer.calls))
	}
	if brief := w.worker.sends("T01")[1].Instruction; !strings.Contains(brief, "## 요구자 확인 사항") || !strings.Contains(brief, "답(요구 revision 2): 2+2") {
		t.Fatalf("resume brief:\n%s", brief)
	}
}

// TestE2EDisputeReReview: the worker rejects a blocking finding with
// evidence instead of changing files. The dispute goes to one re-review of
// that finding; upheld, it stays as an unresolved dispute in the final
// package and is not repaired again; dropped, it disappears (F10, AT60).
func TestE2EDisputeReReview(t *testing.T) {
	for _, upheld := range []bool{true, false} {
		name := "dropped"
		if upheld {
			name = "upheld"
		}
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, 0, nil)
			w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
				if turn == 0 {
					return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
				}
				rep := `{"status":"blocked","summary":"F1 is wrong","contract_concerns":[{"artifact":"F1","problem":"the goal asks for 2+2","evidence":"plan goal"}]}`
				return engine.WorkerOutcome{Status: fact.ReportBlocked, Summary: "F1 is wrong", RulesDigest: rulesDigest, DurationMS: 1000,
					Report: json.RawMessage(rep)}
			}
			f1 := review.Finding{ID: "F1", Severity: review.SevBlocker, Path: "src/t01.txt", Line: 1, Quote: "2+2=4", Claim: "should be 3+3"}
			w.reviewer.fn = func(n int, req engine.ReviewRequest) review.Result {
				if n == 0 || upheld {
					return review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{f1}}
				}
				return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}
			}
			run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
			pr := w.settle(run)
			if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
				t.Fatalf("phase %s %s; routes %+v", pr.Run.Phase, pr.Run.WaitReason, routes(w, run, "T01"))
			}
			rs := routes(w, run, "T01")
			if len(rs) != 2 || rs[0].Class != "F-REVIEW" || rs[1].Class != "F-DISPUTE" || rs[1].Action != fact.ActReReview {
				t.Fatalf("routes: %+v", rs)
			}
			if !strings.Contains(w.worker.sends("T01")[1].Instruction, "contract_concerns에 지적마다") {
				t.Fatal("the repair brief says how to dispute")
			}
			if n := len(w.worker.sends("T01")); n != 2 {
				t.Fatalf("no repair after the dispute: %d sends", n)
			}
			if len(w.reviewer.calls) != 2 {
				t.Fatalf("reviews: %d", len(w.reviewer.calls))
			}
			re := w.reviewer.calls[1].Brief
			if re.Mode != review.ModeDispute || len(re.Prior) != 1 || re.Prior[0].State != review.StateDisputed ||
				!strings.Contains(re.Prior[0].WorkerResponse, "the goal asks for 2+2") {
				t.Fatalf("re-review brief: %+v", re)
			}
			got := packageRisk(t, w, run)["unresolved_disputes"]
			want := ""
			if upheld {
				want = "T01: F1: should be 3+3"
			}
			if strings.Join(got, ",") != want {
				t.Fatalf("unresolved disputes: %v", got)
			}
		})
	}
}

// TestE2EResumeWaitsForWorkerSlot: a task that asked a question gives up its
// slot, and another task takes it; the answer resumes the asking task only
// when a slot is free, so no more than max_parallel_workers tasks work at
// once (F11).
func TestE2EResumeWaitsForWorkerSlot(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			return engine.WorkerOutcome{Status: fact.ReportNeedsInput, Summary: "which sum?", RulesDigest: rulesDigest, DurationMS: 1000}
		}
		return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
	}
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "1+2=3\n"}))
	w.worker.scripts["T03"] = done(writes(map[string]string{"src/t03.txt": "3+3=6\n"}))
	p := w.plan(task("T01", "add", "src/t01.txt"), task("T02", "add", "src/t02.txt"), task("T03", "add", "src/t03.txt"))
	p.Limits = plan.Limits{MaxParallelWorkers: 2}
	run := w.start(p)
	workers := func(pr fact.Projection) int {
		n := 0
		for _, tv := range pr.Tasks {
			switch tv.State {
			case fact.StateReserved, fact.StateImplementing, fact.StateValidating, fact.StateReviewing, fact.StateRouting:
				if !tv.WaitCapacity {
					n++
				}
			}
		}
		return n
	}
	var pr fact.Projection
	// Step until T01 waits for its answer and T03 has its slot.
	for i := 0; ; i++ {
		if _, err := w.c.Step(ctx, run); err != nil {
			t.Fatal(err)
		}
		pr, _ = w.c.Projection(ctx, run)
		if pr.Task("T01").State == fact.StateWaitingInput && pr.Task("T03").State != fact.StateReady && pr.Task("T02").State != fact.StateIntegrated {
			break
		}
		if i > 100 {
			t.Fatalf("never reached: %+v", pr.Tasks)
		}
	}
	if _, err := w.c.AnswerClarification(ctx, "owner", engine.AnswerClarificationCmd{ID: "a1", RunID: run, TaskID: "T01",
		ExpectedSeq: pr.Task("T01").LastSeq, Answer: "2+2"}); err != nil {
		t.Fatal(err)
	}
	pr, _ = w.c.Projection(ctx, run)
	if tv := pr.Task("T01"); !tv.WaitCapacity || tv.WaitReason != "worker_capacity" {
		t.Fatalf("T01 waits for a slot: %+v", tv)
	}
	sendsBefore := len(w.worker.sends("T01"))
	for i := 0; i < 400; i++ {
		progressed, err := w.c.Step(ctx, run)
		if err != nil {
			t.Fatal(err)
		}
		pr, _ = w.c.Projection(ctx, run)
		if n := workers(pr); n > 2 {
			t.Fatalf("%d tasks work at once: %+v", n, pr.Tasks)
		}
		if len(w.worker.sends("T01")) > sendsBefore && sendsBefore >= 0 {
			// T01 was resumed: by then another task had left its slot.
			sendsBefore = -1
			busy := 0
			for _, id := range []string{"T02", "T03"} {
				switch pr.Task(id).State {
				case fact.StateIntegrated, fact.StateAdopted:
				default:
					busy++
				}
			}
			if busy > 1 {
				t.Fatalf("T01 resumed while T02 and T03 both worked: %+v", pr.Tasks)
			}
		}
		if !progressed {
			break
		}
	}
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
}
