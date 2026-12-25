package engine_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// reported is a worker turn that writes files and leaves issues open.
func reported(files map[string]string, issues ...string) script {
	return func(_ int, req engine.WorkerRequest) engine.WorkerOutcome {
		writes(files)(req)
		rep, _ := json.Marshal(map[string]any{"status": "done", "summary": "s", "open_issues": issues})
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "s", RulesDigest: rulesDigest, DurationMS: 1000, Report: rep}
	}
}

func after(t plan.Task, tasks ...string) plan.Task {
	for _, id := range tasks {
		t.DependsOn = append(t.DependsOn, plan.Dependency{Task: id, Kind: plan.DepOrder})
	}
	return t
}

func lines(is []fact.PassedIssue) string {
	var out []string
	for _, i := range is {
		out = append(out, i.String())
	}
	return strings.Join(out, "|")
}

const passedOnTitle = "## 다른 태스크가 남긴 문제"

// What a task's worker and review say about a file reaches the worker and the
// reviewer of the task that may change the file, once it starts, and nobody
// else (B12 F72). What is settled in the meantime is marked, for the later
// worker and for the owner (B12 F73).
func TestE2EWhatATaskLeavesReachesTheTaskOfTheFile(t *testing.T) {
	w := newWorld(t, 0, map[string]string{"src/t02.txt": "1+1=3\n", "src/t03.txt": "one\n", "src/t02.txt.bak": "x\n"})
	w.worker.scripts["T01"] = reported(map[string]string{"src/t01.txt": "2+2=4\n"},
		"src/t02.txt:1 says three", "the screen was not looked at", "src/t03.txt has no figure", "src/t02.txt.bak is a leftover")
	w.worker.scripts["T02"] = reported(map[string]string{"src/t02.txt": "1+1=2\n"}, "src/t01.txt has one line only")
	w.worker.scripts["T03"] = reported(map[string]string{"src/t03.txt": "3+3=6\n"})
	told := map[string][]string{}
	w.reviewer.fn = func(_ int, req engine.ReviewRequest) review.Result {
		told[req.TaskID] = req.Brief.Reported
		if req.TaskID == "T01" {
			return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{
				{ID: "F1", Severity: review.SevMinor, Path: "src/t03.txt", Line: 1, Quote: "one", Claim: "a word", Outside: true},
				{ID: "F2", Severity: review.SevMajor, Path: "src/t02.txt", Line: 1, Quote: "1+1=3", Claim: "the sum\nis wrong", Outside: true}}}
		}
		return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}
	}
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), after(task("T02", "add 1+1", "src/t02.txt"), "T01"),
		after(task("T03", "add 3+3", "src/t02.txt", "src/t03.txt"), "T02")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}

	first := func(task string) string { return w.worker.sends(task)[0].Instruction }
	if strings.Contains(first("T01"), passedOnTitle) {
		t.Errorf("T01 is told of something:\n%s", first("T01"))
	}
	if got := first("T02"); !strings.Contains(got, passedOnTitle) || !strings.Contains(got, "\n- T01 리뷰 [major] src/t02.txt:1: the sum is wrong\n- T01 작업자: src/t02.txt:1 says three\n\n## 규칙") ||
		strings.Contains(got, "the screen was not looked at") || strings.Contains(got, "t03.txt") || strings.Contains(got, ".bak") {
		t.Errorf("T02 is told:\n%s", got)
	}
	// T02 has settled the sum: the review's words are gone with the text they
	// quote, the worker's are marked.
	if got, want := lines(pr.Task("T03").PassedOn), "T01's review [minor] src/t03.txt:1: a word|"+
		"T01's worker: src/t02.txt:1 says three (changed since: src/t02.txt by T02)|T01's worker: src/t03.txt has no figure"; got != want {
		t.Errorf("T03 is told %q, want %q", got, want)
	}
	if got := strings.Join(told["T03"], "|"); got != lines(pr.Task("T03").PassedOn) || len(told["T01"]) != 0 {
		t.Errorf("the reviewers are told: T01 %q, T03 %q", told["T01"], got)
	}

	// The owner reads the same marks. T02's words are about a file nobody
	// changed after it.
	if got, want := strings.Join(packageRisk(t, w, run)["open_issues"], "|"), "T01: src/t02.txt.bak is a leftover|"+
		"T01: src/t02.txt:1 says three (changed since: src/t02.txt by T02)|T01: src/t03.txt has no figure (changed since: src/t03.txt by T03)|"+
		"T01: the screen was not looked at|T02: src/t01.txt has one line only"; got != want {
		t.Errorf("open issues:\n%s\nwant\n%s", got, want)
	}

	// T01 opened again is told what T02 said of its file, and what it writes
	// now is after T02's words.
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: "re", RunID: run, TaskID: "T01", Reason: "write more"}); err != nil {
		t.Fatal(err)
	}
	w.worker.scripts["T01"] = reported(map[string]string{"src/t01.txt": "2+2=4\n4+4=8\n"})
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after the reopen: %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if got := lines(pr.Task("T01").PassedOn); got != "T02's worker: src/t01.txt has one line only" {
		t.Errorf("T01 opened again is told %q", got)
	}
}

// Tasks that do not wait for each other: what one says about the other's file
// reaches the other only if that has not started yet. The owner sees in both
// that the file was changed after the words were written.
func TestE2ESideBySideTasksAreMarkedForTheOwner(t *testing.T) {
	w := newWorld(t, 0, map[string]string{"src/t01.txt": "2+2=5\n", "src/t02.txt": "1+1=3\n"})
	w.worker.scripts["T01"] = reported(map[string]string{"src/t01.txt": "2+2=4\n"}, "src/t02.txt:1 says three", "src/t01.txt has one line")
	w.worker.scripts["T02"] = reported(map[string]string{"src/t02.txt": "1+1=2\n"}, "src/t01.txt:1 says five")
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), task("T02", "add 1+1", "src/t02.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	// Both have the same base, so nothing is marked for the worker.
	if pr.Task("T01").BaseSHA != pr.Task("T02").BaseSHA {
		t.Fatal("the tasks did not start side by side")
	}
	if one, two := lines(pr.Task("T01").PassedOn), lines(pr.Task("T02").PassedOn); one != "" || two != "T01's worker: src/t02.txt:1 says three" {
		t.Errorf("T01 is told %q, T02 %q", one, two)
	}
	marks := func(task string) (out []string) {
		for _, is := range pr.Task(task).OpenIssues {
			out = append(out, is.Text+"="+fact.ChangedSince(is.Since))
		}
		return out
	}
	// A task's own change is not one after its words.
	if got, want := strings.Join(append(marks("T01"), marks("T02")...), "|"),
		"src/t02.txt:1 says three=src/t02.txt by T02|src/t01.txt has one line=|src/t01.txt:1 says five=src/t01.txt by T01"; got != want {
		t.Errorf("left open:\n%s\nwant\n%s", got, want)
	}
}

// A worker is told of twenty at most, the gravest defects first and each once
// however many reviews repeat it, and of how many there were more.
func TestE2EPassedOnIsBounded(t *testing.T) {
	w := newWorld(t, 0, map[string]string{"src/t02.txt": "x\ny\n"})
	var many []string
	for i := 0; i < 20; i++ {
		many = append(many, fmt.Sprintf("src/t02.txt:%d is wrong", i+1))
	}
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		return reported(map[string]string{"src/t01.txt": strings.Repeat("2+2=4\n", turn+1)}, many...)(turn, req)
	}
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "1+1=2\n"}))
	reviews := 0
	w.reviewer.fn = func(_ int, req engine.ReviewRequest) review.Result {
		r := review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}
		if req.TaskID != "T01" {
			return r
		}
		r.Findings = append(r.Findings, review.Finding{ID: "F1", Severity: review.SevMinor, Path: "src/t02.txt", Line: 2, Quote: "y", Claim: "no word", Outside: true},
			review.Finding{ID: "F2", Severity: review.SevMajor, Path: "src/t02.txt", Line: 1, Quote: "x", Claim: "no sum", Outside: true})
		if reviews++; reviews == 1 {
			r.Verdict = review.VerdictChanges
			r.Findings = append(r.Findings, review.Finding{ID: "F3", Severity: review.SevMajor, Path: "src/t01.txt", Line: 1, Quote: "2+2=4", Claim: "once is not enough"})
		}
		return r
	}
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), after(task("T02", "add 1+1", "src/t02.txt"), "T01")))
	tv := w.settle(run).Task("T02")
	if reviews != 2 {
		t.Fatalf("%d reviews of T01", reviews)
	}
	if len(tv.PassedOn) != 20 || tv.PassedOver != 2 {
		t.Fatalf("told of %d, %d more", len(tv.PassedOn), tv.PassedOver)
	}
	if got := lines(tv.PassedOn[:3]); got != "T01's review [major] src/t02.txt:1: no sum|T01's review [minor] src/t02.txt:2: no word|T01's worker: src/t02.txt:1 is wrong" {
		t.Fatalf("the first: %q", got)
	}
	if got := w.worker.sends("T02")[0].Instruction; !strings.Contains(got, "- (2개는 생략. 소유자가 본다)\n") {
		t.Fatalf("not told of the rest:\n%s", got)
	}
}

// What the worker was told is known after a crash that lost the fact of the
// start, and a session that takes the work over is told again.
func TestE2EPassedOnOutlivesACrashAndAHandoff(t *testing.T) {
	w := newWorld(t, 0, map[string]string{"src/t02.txt": "1+1=3\n"})
	w.worker.scripts["T01"] = reported(map[string]string{"src/t01.txt": "2+2=4\n"}, "src/t02.txt:1 says three")
	w.worker.scripts["T02"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			return engine.WorkerOutcome{Status: fact.ReportBlocked, Signal: "quota", DurationMS: 1000}
		}
		return done(writes(map[string]string{"src/t02.txt": "1+1=2\n"}))(turn, req)
	}
	w.reviewer.fn = func(n int, req engine.ReviewRequest) review.Result {
		if req.TaskID == "T02" && n < 2 {
			return review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{
				{ID: "F1", Severity: review.SevMajor, Path: "src/t02.txt", Line: 1, Quote: "1+1=2", Claim: "say why"}}}
		}
		return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}
	}
	t2 := after(task("T02", "add 1+1", "src/t02.txt"), "T01")
	t2.Role.AllowedBindings = []string{"worker-cli", "worker-b"}
	p := w.plan(task("T01", "add 2+2", "src/t01.txt"), t2)
	p.Providers.AllowedBindings = []string{"worker-cli", "worker-b", "review-cli"}
	cf := &crashFacts{MemStore: w.facts, when: func(f fact.Fact) bool { return f.Type == fact.AttemptStarted && f.TaskID == "T02" }}
	w.c = w.controllerWith(w.repo.Runner, cf, nil)
	run := w.start(p)
	if !crashOnce(func() { _, _ = w.c.RunUntilSettled(ctx, run, 400) }) {
		t.Fatal("no crash")
	}
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if got := lines(pr.Task("T02").PassedOn); got != "T01's worker: src/t02.txt:1 says three" {
		t.Errorf("after the crash T02 was told %q", got)
	}
	sends := w.worker.sends("T02")
	if len(sends) != 3 || sends[1].Kind != engine.SendHandoff || sends[2].Kind != engine.SendRepair {
		t.Fatalf("turns %+v", sends)
	}
	for i, want := range []bool{true, true, false} {
		if got := strings.Contains(sends[i].Instruction, passedOnTitle+"\n"); got != want {
			t.Errorf("turn %d told: %v\n%s", i, got, sends[i].Instruction)
		}
	}
}
