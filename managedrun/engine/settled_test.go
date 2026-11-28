package engine_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// A dispute that a re-review upheld stays settled. When the task is worked
// on again and the reviewer raises the same finding under a new ID, it is
// not sent back to the worker: it stays an unresolved disagreement for the
// owner, and the new candidate is adopted.
func TestE2ESettledDisputeIsNotRepairedAgain(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		switch turn {
		case 0:
			return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
		case 1:
			rep := `{"status":"blocked","summary":"F1 is wrong","contract_concerns":[{"artifact":"F1","problem":"the goal asks for 2+2","evidence":"plan goal"}]}`
			return engine.WorkerOutcome{Status: fact.ReportBlocked, Summary: "F1 is wrong", RulesDigest: rulesDigest, DurationMS: 1000, Report: json.RawMessage(rep)}
		}
		return done(writes(map[string]string{"src/t01.txt": "2+2=4\n1+1=2\n"}))(turn, req)
	}
	finding := func(id string) review.Finding {
		return review.Finding{ID: id, Severity: review.SevBlocker, Path: "src/t01.txt", Line: 1, Quote: "2+2=4", Claim: "should be 3+3"}
	}
	w.reviewer.fn = func(n int, req engine.ReviewRequest) review.Result {
		if n < 2 {
			return review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{finding("F1")}}
		}
		// The review of the reopened task: the same finding, a new ID.
		return review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{finding("F9")}}
	}
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: "re", RunID: run, TaskID: "T01", Reason: "add the 1+1 case"}); err != nil {
		t.Fatal(err)
	}
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after the reopen: %s %s; routes %+v", pr.Run.Phase, pr.Run.WaitReason, routes(w, run, "T01"))
	}
	// Three reviews; the third raised F9 and did not block.
	rc := w.factsOf(run, fact.ReviewCompleted)
	if len(rc) != 3 || len(w.reviewer.calls) != 3 {
		t.Fatalf("reviews: %d facts, %d calls", len(rc), len(w.reviewer.calls))
	}
	last := payload[fact.ReviewCompletedPayload](t, rc[2])
	var tri review.Triaged
	if err := json.Unmarshal(last.Triaged, &tri); err != nil {
		t.Fatal(err)
	}
	if !last.Valid || last.Blocking || len(tri.Dispositions) != 1 || tri.Dispositions[0].Finding.ID != "F9" ||
		tri.Dispositions[0].State != review.StateUnresolved || tri.Dispositions[0].Reason != "settled in an earlier dispute as F1" {
		t.Fatalf("third review: %+v %+v", last, tri)
	}
	// The worker was asked three times: the work, the repair it disputed,
	// the reopened work. Not a fourth time for F9.
	if n := len(w.worker.sends("T01")); n != 3 {
		t.Fatalf("worker turns: %d", n)
	}
	for _, r := range routes(w, run, "T01")[2:] {
		if r.Class == "F-REVIEW" {
			t.Fatalf("the settled finding was routed to a repair again: %+v", routes(w, run, "T01"))
		}
	}
	// The owner still sees the disagreement in the final package.
	if got := strings.Join(packageRisk(t, w, run)["unresolved_disputes"], ","); !strings.Contains(got, "should be 3+3") {
		t.Fatalf("unresolved disputes: %q", got)
	}
}
