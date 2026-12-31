package engine_test

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// slowClock makes the world's clock one that only its checks move, by the
// seconds their tests say they take.
func (w *world) slowClock() validate.Profile {
	at := filepath.Join(w.t.TempDir(), "clock")
	t0 := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	w.clock = func() time.Time {
		b, _ := os.ReadFile(at)
		n, _ := strconv.Atoi(string(b))
		return t0.Add(time.Duration(n) * time.Second)
	}
	p := profile(w.limit)
	p.Env = append(p.Env, "CHECK_CLOCK="+at)
	w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"native": p})
	return p
}

const checkTimeTitle = "## 검증 시간"

// checkTimeOf is the section of an instruction about the validation's time.
func checkTimeOf(instruction string) string {
	_, text, ok := strings.Cut(instruction, checkTimeTitle+"\n")
	if !ok {
		return ""
	}
	text, _, _ = strings.Cut(text, "\n\n")
	return text
}

// A run whose tests get slower says so: each worker is told what a validation
// takes where it starts, the one that made it slower is told with its next
// repair, the owner with the final package, and the planning agent of the next
// request (B12 F88).
func TestE2EWhatAValidationTakesIsTold(t *testing.T) {
	w, p := draftWorld(t, goodPart)
	w.repo.Write("src/base.txt", "1+1=2 slow 2\n")
	w.base = w.repo.Commit("a test of two seconds")
	prof := w.slowClock()
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4 slow 30\n"}))
	w.worker.scripts["T02"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		return done(writes(map[string]string{"src/t02.txt": []string{"3+3=6 slow 12\n4+4=8\n", "3+3=6 slow 12\n5+5=10\n", "3+3=6 slow 3\n5+5=10\n"}[turn]}))(turn, req)
	}
	w.worker.scripts["T03"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		return done(writes(map[string]string{"src/t03.txt": "6+6=12\n" + strings.Repeat("\n", turn)}))(turn, req)
	}
	w.reviewer.fn = func(n int, req engine.ReviewRequest) review.Result {
		// The reviews go T01, T02 three times, T03 twice.
		if f, ok := map[int][2]string{1: {"4+4=8", "a sum too many"}, 2: {"5+5=10", "still slow"}, 4: {"6+6=12", "no blank line"}}[n]; ok {
			return review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{
				{ID: "F1", Severity: review.SevMajor, Path: "src/t" + req.TaskID[1:] + ".txt", Line: 1, Quote: f[0], Claim: f[1]}}}
		}
		return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}
	}
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), after(task("T02", "add 3+3", "src/t02.txt"), "T01"), after(task("T03", "add 6+6", "src/t03.txt"), "T02")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s%s", pr.Run.Phase, pr.Run.WaitReason, standing(pr))
	}

	told := func(task string, turn int) string { return checkTimeOf(w.worker.sends(task)[turn].Instruction) }
	const all = "보고하면 관리 실행이 이 저장소의 검증을 통째로 돌린다. 지금 한 번에 "
	if got := told("T01", 0); !strings.HasPrefix(got, all+"2.0초 걸린다.") || !strings.Contains(got, "느린 시험:\n- 2.0초 `src/base.txt::line1` (src/base.txt)\n작업하는") {
		t.Errorf("T01 is told %q", got)
	}
	if got := told("T02", 0); !strings.HasPrefix(got, all+"32초 걸린다.") ||
		!strings.Contains(got, "느린 시험:\n- 30초 `src/t01.txt::line1` (src/t01.txt)\n- 2.0초 `src/base.txt::line1` (src/base.txt)\n작업하는") {
		t.Errorf("T02 is told %q", got)
	}
	if n := len(w.worker.sends("T02")); n != 3 {
		t.Fatalf("T02 had %d turns", n)
	}
	for turn := 1; turn <= 2; turn++ {
		if got := told("T02", turn); !strings.HasPrefix(got, "이 태스크의 지난 후보는 검증 한 번이 44초 걸렸다. 이 태스크를 시작한 곳에서는 32초였다.") ||
			!strings.Contains(got, "\n- 12초 `src/t02.txt::line1` (src/t02.txt)\n") || !strings.Contains(got, "이번에 함께 줄여라") {
			t.Errorf("T02 in repair %d is told %q", turn, got)
		}
	}
	// T02 made it three seconds in its last round. T03 changes nothing of it.
	if got := told("T03", 0); !strings.HasPrefix(got, all+"35초 걸린다.") {
		t.Errorf("T03 is told %q", got)
	}
	if sends := w.worker.sends("T03"); len(sends) != 2 || strings.Contains(sends[1].Instruction, checkTimeTitle) {
		t.Errorf("T03 is told again in a repair (%d turns)", len(sends))
	}

	want := []string{"one validation takes 35.0 s, 2.0 s before the run: T01 +30.0 s; T02 +3.0 s",
		"slow test: src/t01.txt::line1: 30.0 s (new), in src/t01.txt", "slow test: src/t02.txt::line1: 3.0 s (new), in src/t02.txt"}
	if got := packageRisk(t, w, run)["slower_checks"]; !slices.Equal(got, want) {
		t.Errorf("the owner is told\n%q\nwant\n%q", got, want)
	}

	// The next request. The base holds the run's result only once it is
	// applied; until then its baseline is what the base takes.
	brief := func(id string, change func(*engine.DraftInput)) string {
		t.Helper()
		in := draftInput(id)
		in.EarlierRuns = []string{"run-gone", run}
		if change != nil {
			change(&in)
		}
		if _, err := w.c.DraftPlan(ctx, in); err != nil {
			t.Fatal(err)
		}
		return p.requests[len(p.requests)-1].Brief
	}
	const line = "- validation profile native, checks: unit"
	if got := brief("d1", nil); !strings.Contains(got, line+"; running them once took 2.0 s the last time\n  - slow test: src/base.txt::line1 in src/base.txt, 2.0 s\n") {
		t.Errorf("before the result is applied:\n%s", got)
	}
	if got := brief("d2", func(in *engine.DraftInput) { in.RunID = run }); !strings.Contains(got, "; running them once took 35.0 s") {
		t.Errorf("for a new version of the run's plan:\n%s", got)
	}
	if err := w.approveApply(run, "A1"); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if got := brief("d3", nil); !strings.Contains(got, line+"; running them once took 35.0 s the last time\n  - slow test: src/t01.txt::line1 in src/t01.txt, 30.0 s\n") {
		t.Errorf("after it is applied:\n%s", got)
	}
	if got := brief("d4", func(in *engine.DraftInput) { in.EarlierRuns = nil }); !strings.Contains(got, line+"\n") {
		t.Errorf("with no earlier run:\n%s", got)
	}
	// What the owner's checks took before they were changed says nothing now.
	prof.Checks[0].TimeoutSec++
	w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"native": prof})
	if got := brief("d5", nil); !strings.Contains(got, line+"\n") {
		t.Errorf("with a changed profile:\n%s", got)
	}
}

// A run that leaves the time of its validation about as it was does not speak
// of it to the owner.
func TestE2EAValidationAsLongAsBefore(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.repo.Write("src/base.txt", "1+1=2 slow 40\n")
	w.base = w.repo.Commit("a slow test")
	w.slowClock()
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4 slow 7\n"}))
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if got, ok := packageRisk(t, w, run)["slower_checks"]; ok {
		t.Errorf("the owner is told %q", got)
	}
}

// A candidate that fails is not told that it is slow: tests that fail wait for
// their limits. And what a rebuilt part of the run added is named as one, since
// only its last commit was validated.
func TestE2ESlowerInWhatWasMadeAgain(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.repo.Write("src/base.txt", "1+1=2 slow 2\n")
	w.base = w.repo.Commit("a test of two seconds")
	w.slowClock()
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		return done(writes(map[string]string{"src/t01.txt": []string{"2+2=5 slow 60\n", "2+2=4\n", "2+2=4 slow 4\n"}[turn]}))(turn, req)
	}
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "3+3=6 slow 5\n"}))
	w.worker.scripts["T03"] = done(writes(map[string]string{"src/t03.txt": "4+4=8 slow 6\n"}))
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), after(task("T02", "add 3+3", "src/t02.txt"), "T01"), after(task("T03", "add 4+4", "src/t03.txt"), "T02")))
	settled := func() {
		t.Helper()
		if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
			t.Fatalf("phase %s %s%s", pr.Run.Phase, pr.Run.WaitReason, standing(pr))
		}
	}
	settled()
	if sends := w.worker.sends("T01"); len(sends) != 2 || !strings.Contains(sends[1].Instruction, "src/t01.txt::line1") || strings.Contains(sends[1].Instruction, checkTimeTitle) {
		t.Errorf("the repair of a candidate that failed (%d turns):\n%s", len(sends), sends[len(sends)-1].Instruction)
	}
	owner := func() string { return packageRisk(t, w, run)["slower_checks"][0] }
	if got, want := owner(), "one validation takes 13.0 s, 2.0 s before the run: T03 +6.0 s; T02 +5.0 s"; got != want {
		t.Errorf("the owner is told %q, want %q", got, want)
	}
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: "re", RunID: run, TaskID: "T01", Reason: "a slower test"}); err != nil {
		t.Fatal(err)
	}
	settled()
	if got, want := owner(), "one validation takes 17.0 s, 2.0 s before the run: T01, T02, T03 together +15.0 s"; got != want {
		t.Errorf("after T01 was made again the owner is told %q, want %q", got, want)
	}
}
