package engine_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

const (
	notesTitle   = "## 소유자의 메모"
	decidedTitle = "## 소유자가 앞 태스크에서 정한 것"
	saidLine     = "- 이전 작업자가 멈추며 한 말: "
)

// stops is a worker turn that ends without the work being done.
func stops(status, summary string, decisions ...string) script {
	return func(int, engine.WorkerRequest) engine.WorkerOutcome {
		rep, _ := json.Marshal(map[string]any{"status": status, "summary": summary, "owner_decisions": decisions})
		return engine.WorkerOutcome{Status: status, Summary: summary, RulesDigest: rulesDigest, DurationMS: 1000, Report: rep}
	}
}

// decides is a worker turn that writes files and leaves something for the
// owner to decide.
func decides(files map[string]string, decisions ...string) script {
	return func(_ int, req engine.WorkerRequest) engine.WorkerOutcome {
		writes(files)(req)
		rep, _ := json.Marshal(map[string]any{"status": "done", "summary": "s", "owner_decisions": decisions})
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "s", RulesDigest: rulesDigest, DurationMS: 1000, Report: rep}
	}
}

func (w *world) resolve(run, task, id, decision, note string) {
	w.t.Helper()
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: id, RunID: run, TaskID: task, Decision: decision, Note: note}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) reopen(run, task, id, reason string) {
	w.t.Helper()
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: id, RunID: run, TaskID: task, Reason: reason}); err != nil {
		w.t.Fatal(err)
	}
}

// section is what an instruction says under a title, "" without it.
func section(text, title string) string {
	_, after, ok := strings.Cut(text, title+"\n")
	if !ok {
		return ""
	}
	body, _, _ := strings.Cut(after, "\n## ")
	return strings.TrimSpace(body)
}

// The owner's note on a hold is for the worker that goes on, with every
// instruction from then on, and for the reviewer (B12 F81). A worker that
// stopped is told apart from a failure nobody can name, and the owner sees
// what it said, as long as the task waits for the owner (B12 F82).
func TestE2ETheNoteOnAHoldReachesWorkerAndReviewer(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = turns(stops(fact.ReportBlocked, "the document says\nup, the tests say even", "up or even?"),
		done(writes(map[string]string{"src/t01.txt": "2+2=4\n"})), done(writes(map[string]string{"src/t01.txt": "2+2=4\nwhy\n"})))
	w.reviewer.fn = says([]review.Finding{{ID: "F1", Severity: review.SevMajor, Path: "src/t01.txt", Line: 1, Quote: "2+2=4", Claim: "say why"}}, nil)
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	tv := w.settle(run).Task("T01")
	if tv.State != fact.StateHeld || tv.HoldClass != "F-BLOCKED" || !strings.Contains(tv.HoldReason, "the worker stopped") ||
		tv.Said != "the document says up, the tests say even" || len(tv.OpenIssues) != 1 || !tv.OpenIssues[0].Decide {
		t.Fatalf("held: %+v", tv)
	}
	w.resolve(run, "T01", "h1", fact.DecisionRetry, "round to even,\nas the tests do")
	pr, _ := w.c.Projection(ctx, run)
	if tv = pr.Task("T01"); tv.Said != "" || tv.HoldReason != "" {
		t.Errorf("after the decision: %q %q", tv.HoldReason, tv.Said)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Task("T01").Said != "" {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	sends := w.worker.sends("T01")
	if len(sends) != 3 || section(sends[0].Instruction, notesTitle) != "" {
		t.Fatalf("%d instructions, the first:\n%s", len(sends), sends[0].Instruction)
	}
	for _, s := range sends[1:] {
		if got := section(s.Instruction, notesTitle); !strings.HasSuffix(got, "\n- round to even,\nas the tests do") || strings.Contains(s.Instruction, "사용자 메모:") {
			t.Errorf("round %d is told %q:\n%s", s.Round, got, s.Instruction)
		}
	}
	if len(w.reviewer.calls) != 2 {
		t.Fatalf("reviews: %d", len(w.reviewer.calls))
	}
	for i, c := range w.reviewer.calls {
		if n := c.Brief.OwnerNotes; len(n) != 1 || n[0] != (review.OwnerNote{Text: "round to even,\nas the tests do"}) || len(c.Brief.Decided) != 0 {
			t.Errorf("review %d is told %+v, %q", i, n, c.Brief.Decided)
		}
	}
}

// The note of a hold that starts the task anew reaches the new worker, which
// also learns why the one before it stopped (B12 F84). After the task is
// opened again the old note is marked: the reason for that comes first.
func TestE2ETheNoteOfARestartReachesTheNewWorker(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = turns(stops(fact.ReportBlocked, "the base is wrong"), done(writes(map[string]string{"src/t01.txt": "2+2=4\n"})),
		done(writes(map[string]string{"src/t01.txt": "2+2=4\n3+3=6\n"})))
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	w.settle(run)
	w.resolve(run, "T01", "h1", fact.DecisionRestart, "the base is right now")
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	sends := w.worker.sends("T01")
	if len(sends) != 2 || sends[1].Kind != engine.SendStart || sends[1].AttemptID == sends[0].AttemptID {
		t.Fatalf("sends: %+v", sends)
	}
	if got := sends[1].Instruction; !strings.HasSuffix(section(got, notesTitle), "\n- the base is right now") || !strings.Contains(got, saidLine+"the base is wrong\n") {
		t.Errorf("the new worker is told:\n%s", got)
	}
	w.reopen(run, "T01", "re", "one more sum")
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after the reopen: %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	last := w.worker.sends("T01")[2].Instruction
	if got := section(last, notesTitle); !strings.Contains(got, "\n- (다시 열기 전에 적음.") || !strings.HasSuffix(got, " the base is right now") {
		t.Errorf("after the reopen the note reads %q", got)
	}
	n := len(w.reviewer.calls)
	if a, b := w.reviewer.calls[0].Brief.OwnerNotes, w.reviewer.calls[n-1].Brief.OwnerNotes; len(a) != 1 || a[0].BeforeReopen || len(b) != 1 || !b[0].BeforeReopen {
		t.Errorf("the reviewers are told %+v, then %+v", a, b)
	}
}

// What the engine notes itself when a hold ends is no word of the owner's, and
// an answer has a place of its own.
func TestE2ETheEnginesOwnNotesAreNotTheOwners(t *testing.T) {
	w := newWorld(t, 0, map[string]string{"src/t02.txt": "x\n"})
	w.worker.scripts["T01"] = turns(func(int, engine.WorkerRequest) engine.WorkerOutcome {
		return engine.WorkerOutcome{Status: fact.ReportBlocked, Summary: "needs it", RulesDigest: rulesDigest, DurationMS: 1000, ScopeExtension: []string{"src/x.txt"}}
	}, stops(fact.ReportNeedsInput, "up or even?"), done(writes(map[string]string{"src/t01.txt": "2+2=5\n"})),
		done(writes(map[string]string{"src/t01.txt": "2+2=4\n3+3=7\n"})), done(writes(map[string]string{"src/t01.txt": "2+2=4\n"})))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "1+1=2\n"}))
	one := task("T01", "add 2+2", "src/t01.txt")
	one.Limits.RepairRounds = 1
	run := w.start(w.plan(one, after(task("T02", "add 1+1", "src/t02.txt"), "T01")))
	pr := w.settle(run)
	if tv := pr.Task("T01"); tv.HoldReason != fact.ActRequestScopeExtension || tv.Said != "needs it" {
		t.Fatalf("T01: %q, said %q", tv.HoldReason, tv.Said)
	}
	if _, err := w.c.ApproveScopeExtension(ctx, "owner", engine.ApproveScopeExtensionCmd{ID: "x", RunID: run, TaskID: "T01", Paths: []string{"src/x.txt"}, PlanDigest: pr.Run.PlanDigest}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if tv := pr.Task("T01"); tv.State != fact.StateWaitingInput || tv.Said != "up or even?" {
		t.Fatalf("T01: %s, said %q", tv.State, tv.Said)
	}
	if _, err := w.c.AnswerClarification(ctx, "owner", engine.AnswerClarificationCmd{ID: "a", RunID: run, TaskID: "T01", Answer: "even"}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if tv := pr.Task("T01"); tv.HoldReason != "repair budget exhausted" || tv.Said != "" {
		t.Fatalf("T01: %q, said %q", tv.HoldReason, tv.Said)
	}
	if _, err := w.c.GrantBudget(ctx, "owner", engine.GrantBudgetCmd{ID: "g", RunID: run, TaskID: "T01", Bucket: budget.Repair, Delta: 1, PlanDigest: pr.Run.PlanDigest}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.HoldResolved)) != 3 {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	for _, s := range w.worker.sends("T01") {
		if section(s.Instruction, notesTitle) != "" {
			t.Errorf("a note of the engine is told as the owner's:\n%s", s.Instruction)
		}
	}
	if got := w.worker.sends("T01")[1].Instruction; !strings.Contains(got, "사용자 메모: 범위 확장이 승인되었다") {
		t.Errorf("the instruction after the approval:\n%s", got)
	}
	// The answer is settled for the next task as well.
	if got := section(w.worker.sends("T02")[0].Instruction, decidedTitle); !strings.HasSuffix(got, "\n- T01 (질문에 답하며): 질문: up or even? / 답: even") {
		t.Errorf("T02 is told %q", got)
	}
	for _, c := range w.reviewer.calls {
		if len(c.Brief.OwnerNotes) != 0 || c.TaskID == "T02" && strings.Join(c.Brief.Decided, "|") != `T01, asked "up or even?": even` {
			t.Errorf("%s: the reviewer is told %+v, %q", c.TaskID, c.Brief.OwnerNotes, c.Brief.Decided)
		}
	}
}

// What a task left for the owner to decide, and what the owner said on it, is
// told to the tasks built on it, whatever it names, and to nobody else (B12
// F83).
func TestE2EWhatIsTheOwnersIsKnownToTheTasksBuiltOnIt(t *testing.T) {
	w := newWorld(t, 0, map[string]string{"src/t03.txt": "x\n", "src/t04.txt": "x\n"})
	w.worker.scripts["T01"] = turns(stops(fact.ReportBlocked, "two ways"), decides(map[string]string{"src/t01.txt": "2+2=4\n"}, "sums round up, keep that?"))
	w.worker.scripts["T02"] = reported(map[string]string{"src/t02.txt": "1+1=2\n"}, "nothing was looked at")
	w.worker.scripts["T03"] = turns(done(writes(map[string]string{"src/t03.txt": "3+3=7\n"})), done(writes(map[string]string{"src/t03.txt": "3+3=6\n"})))
	w.worker.scripts["T04"] = done(writes(map[string]string{"src/t04.txt": "4+4=8\n"}))
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), after(task("T02", "add 1+1", "src/t02.txt"), "T01"),
		after(task("T03", "add 3+3", "src/t03.txt"), "T02"), task("T04", "add 4+4", "src/t04.txt")))
	pr := w.settle(run)
	if pr.Task("T01").State != fact.StateHeld || pr.Task("T04").State != fact.StateIntegrated {
		t.Fatalf("T01 %s, T04 %s", pr.Task("T01").State, pr.Task("T04").State)
	}
	w.resolve(run, "T01", "h", fact.DecisionRetry, "take the\nfirst way")
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	const left = "T01's worker: sums round up, keep that? (for the owner to decide)"
	for _, id := range []string{"T02", "T03"} {
		got := w.worker.sends(id)[0].Instruction
		if l := lines(pr.Task(id).PassedOn); l != left || !strings.Contains(section(got, passedOnTitle), "그것 때문에 멈추지 말고") {
			t.Errorf("%s is told %q:\n%s", id, l, got)
		}
		if d := section(got, decidedTitle); !strings.HasSuffix(d, "\n- T01 (멈춘 것을 이어 가게 하며): take the first way") {
			t.Errorf("%s: decided %q", id, d)
		}
	}
	if len(pr.Task("T04").PassedOn) != 0 || section(w.worker.sends("T04")[0].Instruction, decidedTitle) != "" {
		t.Errorf("T04 is told %q:\n%s", lines(pr.Task("T04").PassedOn), w.worker.sends("T04")[0].Instruction)
	}
	// The session that was told is not told again.
	if s := w.worker.sends("T03"); len(s) != 2 || section(s[1].Instruction, decidedTitle) != "" {
		t.Errorf("T03's repair:\n%s", s[len(s)-1].Instruction)
	}
	for _, c := range w.reviewer.calls {
		want, reported := "", ""
		if c.TaskID == "T02" || c.TaskID == "T03" {
			want, reported = "T01, when it was held: take the first way", left
		}
		if got := strings.Join(c.Brief.Decided, "|"); got != want || strings.Join(c.Brief.Reported, "|") != reported {
			t.Errorf("%s: the reviewer is told %q, %q", c.TaskID, got, c.Brief.Reported)
		}
	}
}

// What the owner says on an earlier task while a later one is held reaches the
// session of the later one with its next instruction, once.
func TestE2EAWordOnAnEarlierTaskReachesTheOneThatWaits(t *testing.T) {
	w := newWorld(t, 0, map[string]string{"src/t02.txt": "x\n"})
	w.worker.scripts["T01"] = turns(done(writes(map[string]string{"src/t01.txt": "2+2=4\n"})), done(writes(map[string]string{"src/t01.txt": "2+2=4\n5+5=10\n"})))
	w.worker.scripts["T02"] = turns(stops(fact.ReportBlocked, "T01 is not whole"), done(writes(map[string]string{"src/t02.txt": "1+1=3\n"})), done(writes(map[string]string{"src/t02.txt": "1+1=2\n"})))
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), after(task("T02", "add 1+1", "src/t02.txt"), "T01")))
	w.settle(run)
	w.reopen(run, "T01", "re", "add 5+5 "+strings.Repeat("가", 2000))
	pr := w.settle(run)
	if tv := pr.Task("T02"); tv.State != fact.StateHeld || tv.Said != "T01 is not whole" {
		t.Fatalf("T02: %s, said %q", tv.State, tv.Said)
	}
	w.resolve(run, "T02", "h", fact.DecisionRetry, "")
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	s := w.worker.sends("T02")
	if len(s) != 3 || section(s[0].Instruction, decidedTitle) != "" || section(s[2].Instruction, decidedTitle) != "" ||
		section(s[1].Instruction, notesTitle) != "" {
		t.Fatalf("%d instructions: %q, %q", len(s), section(s[0].Instruction, decidedTitle), section(s[len(s)-1].Instruction, decidedTitle))
	}
	if got := section(s[1].Instruction, decidedTitle); !strings.Contains(got, "\n- T01 (끝난 것을 다시 열며): add 5+5 가") || !strings.HasSuffix(got, "가…") || strings.Count(got, "가") > 1500 {
		t.Errorf("T02 is told %q", got)
	}
}

// Only the last words are told when there are many, and those on a task that
// was given up are not: its work is not in the run.
func TestE2EManyWordsAreBounded(t *testing.T) {
	w := newWorld(t, 0, map[string]string{"src/t02.txt": "x\n"})
	var turnsOf []script
	for i := 0; i < 12; i++ {
		turnsOf = append(turnsOf, stops(fact.ReportBlocked, "again"))
	}
	w.worker.scripts["T01"] = turns(append(turnsOf, done(writes(map[string]string{"src/t01.txt": "2+2=4\n"})))...)
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "1+1=2\n"}))
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), after(task("T02", "add 1+1", "src/t02.txt"), "T01")))
	for i := 0; i < 12; i++ {
		if tv := w.settle(run).Task("T01"); tv.State != fact.StateHeld {
			t.Fatalf("round %d: T01 %s", i, tv.State)
		}
		w.resolve(run, "T01", "h"+string(rune('a'+i)), fact.DecisionRetry, "word "+string(rune('a'+i)))
	}
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	got := section(w.worker.sends("T02")[0].Instruction, decidedTitle)
	if strings.Count(got, "\n- T01 ") != 10 || !strings.Contains(got, "\n- (앞의 2개는 생략)\n") || strings.Contains(got, "word b") || !strings.HasSuffix(got, "word l") {
		t.Errorf("T02 is told %q", got)
	}
	if own := section(w.worker.sends("T01")[12].Instruction, notesTitle); strings.Count(own, "\n- word ") != 12 {
		t.Errorf("T01 is told %q", own)
	}
}

// Words on several tasks come in the order they were said, what is the
// owner's to decide before what is only left open, and a session that takes
// the work over is told again. A task that is built on neither hears nothing,
// also when it starts later.
func TestE2EWordsOnSeveralTasksKeepTheirOrder(t *testing.T) {
	w := newWorld(t, 0, map[string]string{"src/t03.txt": "x\n", "src/t04.txt": "x\n", "src/t05.txt": "x\n"})
	held := func(then script) script { return turns(stops(fact.ReportBlocked, "which?"), then) }
	w.worker.scripts["T01"] = held(reported(map[string]string{"src/t01.txt": "2+2=4\n"}, "src/t03.txt has no unit"))
	w.worker.scripts["T02"] = held(decides(map[string]string{"src/t02.txt": "1+1=2\n"}, "ones or tens?"))
	w.worker.scripts["T03"] = turns(func(int, engine.WorkerRequest) engine.WorkerOutcome {
		return engine.WorkerOutcome{Status: fact.ReportBlocked, Signal: "quota", DurationMS: 1000}
	}, done(writes(map[string]string{"src/t03.txt": "3+3=7\n"})), done(writes(map[string]string{"src/t03.txt": "3+3=6\n"})))
	w.worker.scripts["T04"] = held(done(writes(map[string]string{"src/t04.txt": "4+4=8\n"})))
	w.worker.scripts["T05"] = done(writes(map[string]string{"src/t05.txt": "5+5=10\n"}))
	three := after(task("T03", "add 3+3", "src/t03.txt"), "T01", "T02")
	five := after(task("T05", "add 5+5", "src/t05.txt"), "T04")
	three.Role.AllowedBindings, five.Role.AllowedBindings = []string{"worker-cli", "worker-b"}, []string{"worker-b"}
	p := w.plan(task("T01", "add 2+2", "src/t01.txt"), task("T02", "add 1+1", "src/t02.txt"), three, task("T04", "add 4+4", "src/t04.txt"), five)
	p.Providers.AllowedBindings = []string{"worker-cli", "worker-b", "review-cli"}
	run := w.start(p)
	w.settle(run)
	w.resolve(run, "T02", "h2", fact.DecisionRetry, "ones")
	w.resolve(run, "T01", "h1", fact.DecisionRetry, "twos")
	if pr := w.settle(run); pr.Task("T03").State != fact.StateIntegrated || pr.Task("T04").State != fact.StateHeld {
		t.Fatalf("T03 %s %s, T04 %s", pr.Task("T03").State, pr.Task("T03").HoldReason, pr.Task("T04").State)
	}
	w.resolve(run, "T04", "h4", fact.DecisionRetry, "fours")
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if got := lines(pr.Task("T03").PassedOn); got != "T02's worker: ones or tens? (for the owner to decide)|T01's worker: src/t03.txt has no unit" {
		t.Errorf("T03 is passed on %q", got)
	}
	s := w.worker.sends("T03")
	if len(s) != 3 || s[1].Kind != engine.SendHandoff || s[2].Kind != engine.SendRepair {
		t.Fatalf("turns %+v", s)
	}
	for i, told := range []bool{true, true, false} {
		if got := section(s[i].Instruction, decidedTitle); strings.HasSuffix(got, "하며): ones\n- T01 (멈춘 것을 이어 가게 하며): twos") != told || (got == "") == told {
			t.Errorf("turn %d is told %q", i, got)
		}
	}
	last := w.worker.sends("T05")[0].Instruction
	if got := section(last, decidedTitle); !strings.HasSuffix(got, "하며): fours") || strings.Contains(got, "ones") || strings.Contains(got, "twos") || section(last, passedOnTitle) != "" {
		t.Errorf("T05 is told:\n%s", last)
	}
}

func (w *world) decide(run, task, id, decision, answer string) error {
	_, err := w.c.AnswerDecision(ctx, "owner", engine.AnswerDecisionCmd{ID: id, RunID: run, TaskID: task, Decision: decision, Answer: answer})
	return err
}

// The owner decides what a finished task left to decide while the run goes on.
// The tasks built on it are told, and one that may change the file it is about;
// it asks nothing of the finished task, and the final package says what was
// decided (B12 F86).
func TestE2EADecisionIsMadeWhileTheRunGoesOn(t *testing.T) {
	const round, five, open = "sums round up, keep that?", "src/t05.txt says 5, is it 6?", "say why in src/t05.txt?"
	w := newWorld(t, 0, map[string]string{"src/t05.txt": "5\n"})
	w.worker.scripts["T01"] = decides(map[string]string{"src/t01.txt": "2+2=4\n"}, round, five, open)
	w.worker.scripts["T02"] = turns(stops(fact.ReportBlocked, "two ways"), done(writes(map[string]string{"src/t02.txt": "1+1=2\n"})))
	w.worker.scripts["T03"] = done(writes(map[string]string{"src/t03.txt": "3+3=6\n"}))
	w.worker.scripts["T04"] = turns(stops(fact.ReportBlocked, "two ways"), done(writes(map[string]string{"src/t04.txt": "4+4=8\n"})))
	w.worker.scripts["T05"] = done(writes(map[string]string{"src/t05.txt": "6\n"}))
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), after(task("T02", "add 1+1", "src/t02.txt"), "T01"),
		after(task("T03", "add 3+3", "src/t03.txt"), "T02"), task("T04", "add 4+4", "src/t04.txt"), after(task("T05", "set 5", "src/t05.txt"), "T04")))
	pr := w.settle(run)
	tv := *pr.Task("T01")
	said := w.factsOf(run, fact.CompletionReported)
	var first int64
	for _, f := range said {
		if f.TaskID == "T01" {
			first = f.Seq
		}
	}
	if tv.State != fact.StateIntegrated || tv.DecideSince != first || !slices.Contains(tv.AllowedActions, fact.ActionAnswerDecision) || !slices.Contains(tv.AllowedActions, fact.ActionReopenTask) {
		t.Fatalf("T01 left something to decide: %+v", tv)
	}
	if o := pr.Task("T02"); o.State != fact.StateHeld || slices.Contains(o.AllowedActions, fact.ActionAnswerDecision) {
		t.Fatalf("T02 left nothing: %+v", o)
	}

	for _, bad := range []struct {
		task, decision, answer string
		want                   error
	}{{"T01", "sums round up", "yes", engine.ErrStalePrecondition}, {"T02", round, "yes", engine.ErrStalePrecondition}, {"T01", round, " \n", engine.ErrInvalidCommand}, {"T09", round, "yes", engine.ErrInvalidCommand}} {
		if err := w.decide(run, bad.task, "bad-"+bad.task+bad.answer, bad.decision, bad.answer); !errors.Is(err, bad.want) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	for i, d := range [][2]string{{round, "no, to even"}, {five, "yes,\nsix"}, {round, "yes, keep it"}} {
		if err := w.decide(run, "T01", fmt.Sprint("d", i), d[0], d[1]); err != nil {
			t.Fatal(err)
		}
	}
	pr = w.settle(run)
	now := pr.Task("T01")
	if now.State != fact.StateIntegrated || now.LastSeq != tv.LastSeq || now.DecideSince != first || !slices.Contains(now.AllowedActions, fact.ActionAnswerDecision) ||
		now.OpenIssues[0].Answer != "yes, keep it" || now.OpenIssues[1].Answer != "yes,\nsix" || now.OpenIssues[2].Answer != "" {
		t.Fatalf("one is still open: %+v", now)
	}
	w.resolve(run, "T02", "h2", fact.DecisionRetry, "")
	w.resolve(run, "T04", "h4", fact.DecisionRetry, "")
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}

	const kept = "- T01 (정해 달라고 남긴 것에 답하며): 정할 것: " + round + " / 소유자가 정함: yes, keep it"
	if got := section(w.worker.sends("T02")[1].Instruction, decidedTitle); !strings.HasSuffix(got, kept) || !strings.Contains(got, five+" / 소유자가 정함: yes, six\n") || strings.Contains(got, "to even") {
		t.Errorf("T02, which goes on, is told %q", got)
	}
	three := w.worker.sends("T03")[0].Instruction
	if got := section(three, decidedTitle); !strings.HasSuffix(got, kept) || strings.Contains(got, "to even") {
		t.Errorf("T03 is told %q", got)
	}
	if got := lines(pr.Task("T03").PassedOn); got != "T01's worker: "+open+" (for the owner to decide)" {
		t.Errorf("T03 is told of what is still open: %q", got)
	}
	five5 := w.worker.sends("T05")[0].Instruction
	if got := section(five5, passedOnTitle); !strings.HasSuffix(got, "- T01 작업자: "+open+" (소유자가 정할 것)\n- T01 작업자: "+five+" (소유자가 정함: yes, six)") || !strings.Contains(got, "그 답으로 정해졌다") || section(five5, decidedTitle) != "" {
		t.Errorf("T05, which is not built on it but may change the file, is told %q", got)
	}
	for _, c := range w.reviewer.calls {
		decided, reported := strings.Join(c.Brief.Decided, "|"), strings.Join(c.Brief.Reported, "|")
		switch c.TaskID {
		case "T02", "T03":
			if !strings.HasSuffix(decided, `T01, on what its worker left to decide, "`+round+`": yes, keep it`) || strings.Contains(decided, "to even") {
				t.Errorf("%s: the reviewer is told %q", c.TaskID, decided)
			}
		case "T05":
			if reported != "T01's worker: "+open+" (for the owner to decide)|T01's worker: "+five+" (the owner decided: yes, six)" {
				t.Errorf("T05: the reviewer is told %q", reported)
			}
		}
	}

	risk := packageOf(t, w, run).Risk
	if got := strings.Join(risk.Decided, "|"); got != "T01: "+five+" → yes, six|T01: "+round+" → yes, keep it" {
		t.Errorf("decided on the way: %q", got)
	}
	if got := strings.Join(risk.OwnerDecisions, "|"); got != "T01: "+open+" (changed since: src/t05.txt by T05)" {
		t.Errorf("left to decide: %q", got)
	}
	if now = pr.Task("T01"); now.DecideSince != first || slices.Contains(now.AllowedActions, fact.ActionAnswerDecision) {
		t.Errorf("the package holds it now: %+v", now)
	}
	if err := w.decide(run, "T01", "late", open, "no"); !errors.Is(err, engine.ErrInvalidState) || !strings.Contains(err.Error(), "reopen T01") {
		t.Errorf("an answer the package does not hold: %v", err)
	}
	if err := w.approveApply(run, "A3"); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied || slices.Contains(pr.Task("T01").AllowedActions, fact.ActionAnswerDecision) {
		t.Fatalf("applied: %s, %+v", pr.Run.Phase, pr.Task("T01"))
	}
	if err := w.decide(run, "T01", "over", open, "no"); !errors.Is(err, engine.ErrInvalidState) || !strings.Contains(err.Error(), "run is applied") {
		t.Errorf("an answer to a run that is over: %v", err)
	}
}

// An answer to what a task at work left to decide goes with its next
// instruction and to its reviewer. It leaves a hold as it is, and a decision on
// the hold that was made before it is not a stale one (B12 F86).
func TestE2EADecisionReachesTheTaskAtWork(t *testing.T) {
	const which, names = "up or even?", "short names?"
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = turns(stops(fact.ReportBlocked, "the file is locked", which, names),
		decides(map[string]string{"src/t01.txt": "2+2=4\n"}, "names, short ones?"), decides(map[string]string{"src/t01.txt": "2+2=4\nwhy\n"}, []string{}...))
	w.reviewer.fn = says([]review.Finding{{ID: "F1", Severity: review.SevMajor, Path: "src/t01.txt", Line: 1, Quote: "2+2=4", Claim: "say why"}}, nil)
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	held := *w.settle(run).Task("T01")
	if held.State != fact.StateHeld || held.DecideSince == 0 {
		t.Fatalf("held: %+v", held)
	}
	if err := w.decide(run, "T01", "d", which, "even"); err != nil {
		t.Fatal(err)
	}
	if tv := w.settle(run).Task("T01"); tv.State != fact.StateHeld || tv.HoldReason != held.HoldReason || tv.LastSeq != held.LastSeq || tv.DecideSince != held.DecideSince {
		t.Fatalf("the answer resolves no hold: %+v", tv)
	}
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "h", RunID: run, TaskID: "T01", ExpectedSeq: held.LastSeq, Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	sends := w.worker.sends("T01")
	for i, s := range sends[1:] {
		if got := section(s.Instruction, notesTitle); !strings.HasSuffix(got, "- 정할 것: "+which+" / 소유자가 정함: even") {
			t.Errorf("instruction %d: the notes say %q", i+1, got)
		}
		if got := section(s.Instruction, "## 지금까지 owner_decisions에 적은 것"); strings.Contains(got, which) || !strings.Contains(got, "short") {
			t.Errorf("instruction %d: still to decide %q", i+1, got)
		}
	}
	for i, c := range w.reviewer.calls {
		if n := c.Brief.OwnerNotes; len(n) != 1 || n[0] != (review.OwnerNote{On: which, Text: "even"}) {
			t.Errorf("review %d is told %+v", i, n)
		}
	}
	tv := pr.Task("T01")
	if len(tv.OpenIssues) != 1 || tv.OpenIssues[0].Answer != "even" || tv.OpenIssues[0].Earlier || tv.DecideSince != 0 {
		t.Errorf("what was decided stays with the task, the rest is settled: %+v", tv)
	}
	if risk := packageOf(t, w, run).Risk; strings.Join(risk.Decided, "|") != "T01: "+which+" → even" || len(risk.OwnerDecisions) != 0 {
		t.Errorf("the package says %q, %q", risk.Decided, risk.OwnerDecisions)
	}

	// Opened again, the task is another matter: what was decided before is
	// older than the reason, and nothing is open until its worker says so.
	w.reopen(run, "T01", "r", "to even, with the reason")
	if tv := w.projection(run).Task("T01"); tv.DecideSince != 0 || slices.Contains(tv.AllowedActions, fact.ActionAnswerDecision) {
		t.Errorf("opened again: %+v", tv)
	}
	if err := w.decide(run, "T01", "gone", which, "up"); !errors.Is(err, engine.ErrStalePrecondition) {
		t.Errorf("an answer to an attempt that is over: %v", err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	again := w.worker.sends("T01")
	if got := section(again[len(sends)].Instruction, notesTitle); !strings.Contains(got, "(다시 열기 전에 적음.") || !strings.HasSuffix(got, "정할 것: "+which+" / 소유자가 정함: even") {
		t.Errorf("the notes after that say %q", got)
	}
	if risk := packageOf(t, w, run).Risk; len(risk.Decided) != 0 {
		t.Errorf("the package says %q", risk.Decided)
	}
}
