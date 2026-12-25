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

// What a worker leaves open and what a review finds in an earlier task's file
// reach the owner with the final package (B12 F69, F70). Neither holds the
// task, and neither is lost when a later report or review does not repeat it.
func TestE2EOpenIssuesAndOutsideFindingsReachTheOwner(t *testing.T) {
	w := newWorld(t, 0, nil)
	report := func(text string, issues ...string) script {
		return func(_ int, req engine.WorkerRequest) engine.WorkerOutcome {
			writes(map[string]string{"src/t02.txt": text})(req)
			rep, _ := json.Marshal(map[string]any{"status": "done", "summary": "s", "open_issues": issues})
			return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "s", RulesDigest: rulesDigest, DurationMS: 1000, Report: rep}
		}
	}
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
		}
		return done(writes(map[string]string{"src/t01.txt": "3+1=4\n"}))(turn, req)
	}
	w.worker.scripts["T02"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			return report("1+1=2\n", "the screen was not looked at", "src/t01.txt:1 rounds down")(turn, req)
		}
		return report("1+1=2\n5+5=10\n", "the screen was not looked at")(turn, req)
	}
	outside := review.Finding{ID: "F1", Severity: review.SevMajor, Path: "src/t01.txt", Line: 1, Quote: "2+2=4", Claim: "T01 rounds down", Outside: true}
	reviews := map[string]int{}
	w.reviewer.fn = func(_ int, req engine.ReviewRequest) review.Result {
		n := reviews[req.TaskID]
		reviews[req.TaskID]++
		if req.TaskID == "T02" && n == 0 {
			if strings.Join(req.Brief.WriteScope, ",") != "src/t02.txt" {
				t.Errorf("the brief's write scope: %v", req.Brief.WriteScope)
			}
			return review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{outside,
				{ID: "F2", Severity: review.SevMajor, Path: "src/t02.txt", Line: 1, Quote: "1+1=2", Claim: "5+5 is missing"}}}
		}
		return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}
	}
	t2 := task("T02", "add 1+1", "src/t02.txt")
	t2.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepOrder}}
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), t2))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	// The worker of T02 was sent its own finding only, and T01's nobody.
	if n, m := len(w.worker.sends("T01")), len(w.worker.sends("T02")); n != 1 || m != 2 {
		t.Fatalf("turns: T01 %d, T02 %d", n, m)
	}
	if again := w.worker.sends("T02")[1].Instruction; strings.Contains(again, "T01 rounds down") || !strings.Contains(again, "5+5 is missing") {
		t.Fatalf("the repair:\n%s", again)
	}
	if got := pr.Task("T02").OpenIssues; len(got) != 2 || got[0].Earlier || !got[1].Earlier {
		t.Fatalf("the task's open issues: %+v", got)
	}
	risk := packageRisk(t, w, run)
	if got := strings.Join(risk["open_issues"], "|"); got != "T02: said in an earlier report, not in the last one: src/t01.txt:1 rounds down|T02: the screen was not looked at" {
		t.Errorf("open issues: %q", got)
	}
	if got := strings.Join(risk["outside_findings"], "|"); got != "T02: src/t01.txt:1 (from T01) [major] T01 rounds down" {
		t.Errorf("outside findings: %q", got)
	}

	// The owner opens T01 again for it; the package made then says that the
	// quoted text is gone.
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: "re", RunID: run, TaskID: "T01", Reason: "do not round down"}); err != nil {
		t.Fatal(err)
	}
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after the reopen: %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if got := strings.Join(packageRisk(t, w, run)["outside_findings"], "|"); !strings.HasSuffix(got, "T01 rounds down (the quoted text is not there any more)") {
		t.Errorf("outside findings after the reopen: %q", got)
	}
}

// A worker is told to keep off the user's browser and desktop, at the start
// and with every repair, and where to write what it could not check (B12 F71).
func TestE2EWorkerIsToldToKeepOffTheDesktop(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.reviewer.fn = func(n int, _ engine.ReviewRequest) review.Result {
		if n > 0 {
			return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}
		}
		return review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{
			{ID: "F1", Severity: review.SevMajor, Path: "src/t01.txt", Line: 1, Quote: "2+2=4", Claim: "say why"}}}
	}
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	w.settle(run)
	sends := w.worker.sends("T01")
	if len(sends) < 2 {
		t.Fatalf("%d turns", len(sends))
	}
	for i, s := range sends {
		if !strings.Contains(s.Instruction, "사용자의 브라우저와 데스크톱을 열거나 조작하지 마라") || !strings.Contains(s.Instruction, "open_issues는 소유자가 최종 패키지에서 그대로 읽는다") {
			t.Errorf("turn %d is not told:\n%s", i, s.Instruction)
		}
	}
}
