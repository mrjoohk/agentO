package engine_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// The owner must give a reason to open a finished task again. The worker of
// the new attempt gets it with its first instruction and with every later one
// of the attempt, and the reviewer judges the change against it (B12 F39).
func TestE2EReopenReasonReachesWorkerAndReviewer(t *testing.T) {
	const why = "round half to even, not up"
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		return done(writes(map[string]string{"src/t01.txt": strings.Repeat("2+2=4\n", turn+1)}))(turn, req)
	}
	// The first review of the second attempt has a finding, so that the
	// attempt also gets a repair instruction.
	w.reviewer.fn = func(n int, _ engine.ReviewRequest) review.Result {
		if n == 1 {
			return review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{{ID: "F1", Severity: review.SevMajor,
				Path: "src/t01.txt", Line: 1, Quote: "2+2=4", Claim: "still rounds up"}}}
		}
		return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}
	}
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	w.settle(run)
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: "re", RunID: run, TaskID: "T01", Reason: why}); err != nil {
		t.Fatal(err)
	}
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	sends := w.worker.sends("T01")
	if len(sends) != 3 || sends[1].Kind != engine.SendStart || sends[2].Kind != engine.SendRepair {
		t.Fatalf("instructions: %d", len(sends))
	}
	if strings.Contains(sends[0].Instruction, "다시 연 이유") {
		t.Error("the first attempt was not opened again")
	}
	for i, s := range sends[1:] {
		if !strings.Contains(s.Instruction, "- 소유자: "+why+"\n") {
			t.Errorf("instruction %d (%s) does not say why:\n%s", i+1, s.Kind, s.Instruction)
		}
	}
	if len(w.reviewer.calls) != 3 {
		t.Fatalf("reviews: %d", len(w.reviewer.calls))
	}
	if n := len(w.reviewer.calls[0].Brief.Reopens); n != 0 {
		t.Errorf("the first review names %d reopen(s)", n)
	}
	for i, c := range w.reviewer.calls[1:] {
		if got := fmt.Sprint(c.Brief.Reopens); got != fmt.Sprint([]review.Reopen{{By: "owner", Reason: why}}) {
			t.Errorf("review %d: %v", i+1, got)
		}
	}
}

// A producer opened again for a contract defect is told the defect as the
// consumer reported it, also when the daemon died before the reopen was
// recorded. The consumer, opened again by the engine because the contract
// changed, is asked for nothing new.
func TestE2EContractDefectReachesProducer(t *testing.T) {
	for _, crash := range []bool{false, true} {
		t.Run(fmt.Sprintf("crash=%v", crash), func(t *testing.T) {
			w := newWorld(t, 0, nil)
			w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
				return done(writes(map[string]string{"api/spec.txt": strings.Repeat("add(a, b, c)\n", turn+1)}))(turn, req)
			}
			w.worker.scripts["T02"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
				if turn == 0 {
					report, _ := json.Marshal(map[string]any{"status": "blocked", "contract_concerns": []map[string]string{
						{"artifact": "A1", "problem": "add takes two operands", "evidence": "REQ-02 needs three"}}})
					return engine.WorkerOutcome{Status: fact.ReportBlocked, Summary: "contract defect", RulesDigest: rulesDigest, Report: report, DurationMS: 1000}
				}
				return done(writes(map[string]string{"src/t02.txt": "1+2+3=6\n"}))(turn, req)
			}
			if crash {
				w.c = w.controllerWith(w.repo.Runner, &crashFacts{MemStore: w.facts, when: func(f fact.Fact) bool {
					return f.Type == fact.TaskReopened
				}}, nil)
			}
			run := w.start(contractPlan(w))
			if crash {
				if !crashOnce(func() { w.settle(run) }) {
					t.Fatal("no crash")
				}
				w.c = w.controller(w.repo.Runner)
			}
			if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
				t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
			}
			producer, consumer := w.worker.sends("T01"), w.worker.sends("T02")
			if len(producer) != 2 || len(consumer) != 2 {
				t.Fatalf("sends T01 %d T02 %d", len(producer), len(consumer))
			}
			if want := "- 계약 결함 보고: contract defect reported by T02: A1: add takes two operands (REQ-02 needs three)\n"; !strings.Contains(producer[1].Instruction, want) {
				t.Errorf("the producer is not told the defect:\n%s", producer[1].Instruction)
			}
			if strings.Contains(consumer[1].Instruction, decidedTitle) {
				t.Errorf("the defect is told as the owner's word:\n%s", consumer[1].Instruction)
			}
			if strings.Contains(consumer[1].Instruction, "다시 연 이유") {
				t.Errorf("the consumer was opened again by the engine:\n%s", consumer[1].Instruction)
			}
		})
	}
}
