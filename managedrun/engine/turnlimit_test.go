package engine_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
)

// stuckWorker is a polling worker whose first turn of T01 never ends by
// itself (B12 F40).
type stuckWorker struct {
	*pollingWorker
	*rotatingWorker
	// obeys: an interrupt ends the turn. interruptErr is what it answers.
	obeys        bool
	interruptErr error
	interrupts   []string
	// blocked: the worker waits for the owner's answer.
	blocked atomic.Bool
	// jump moves the world's clock on; each step of these tests adds to it,
	// so that a minute passes in a few steps.
	jump atomic.Int64
}

// step takes one step of the run ten seconds later.
func (s *stuckWorker) step(t *testing.T, run string) {
	t.Helper()
	s.jump.Add(int64(10 * time.Second))
	if _, err := s.w.step(ctx, run); err != nil {
		t.Fatal(err)
	}
}

func (s *stuckWorker) Send(ctx context.Context, req engine.WorkerRequest) error {
	return s.pollingWorker.Send(ctx, req)
}
func (s *stuckWorker) Wait(ctx context.Context, attempt string) (engine.WorkerOutcome, error) {
	return s.pollingWorker.Wait(ctx, attempt)
}
func (s *stuckWorker) StopAgent(ctx context.Context, attempt string) (bool, error) {
	return s.pollingWorker.StopAgent(ctx, attempt)
}
func (s *stuckWorker) State(context.Context, string) (engine.SessionState, error) {
	if s.blocked.Load() {
		return engine.SessionBlocked, nil
	}
	return engine.SessionBusy, nil
}
func (s *stuckWorker) InterruptTurn(_ context.Context, attempt, request string) error {
	s.interrupts = append(s.interrupts, attempt+"|"+request)
	if s.obeys {
		s.free()
	}
	return s.interruptErr
}

// free lets the open turn and every later one end at the next look.
func (s *stuckWorker) free() {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	s.polls["T01"] = 0
	for k := range s.left {
		s.left[k] = 0
	}
}

// stuckWorld runs T01 with some minutes of agent time on a stuckWorker. first
// is what the stuck turn returns once it ends; the next turn does the work.
func stuckWorld(t *testing.T, minutes int, first engine.WorkerOutcome) (*world, *stuckWorker, string) {
	t.Helper()
	w := newWorld(t, 0, nil)
	s := &stuckWorker{pollingWorker: newPollingWorker(w.worker, map[string]int{"T01": 1 << 30}),
		rotatingWorker: &rotatingWorker{fakeWorker: w.worker, w: w, moved: map[string]string{}}}
	real := w.clock
	w.clock = func() time.Time { return real().Add(time.Duration(s.jump.Load())) }
	w.workerPort = s
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 && first.Status != fact.ReportDone {
			return first
		}
		return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
	}
	p := w.plan(task("T01", "add 2+2", "src/t01.txt"))
	p.Tasks[0].Limits.AgentMinutes = minutes
	return w, s, w.start(p)
}

// stepsUntilHeld steps the run until T01 is held, at most n times.
func stepsUntilHeld(t *testing.T, s *stuckWorker, run string, n int) *fact.TaskView {
	t.Helper()
	for i := 0; ; i++ {
		pr, err := s.w.c.Projection(ctx, run)
		if err != nil {
			t.Fatal(err)
		}
		if tv := pr.Task("T01"); tv.State == fact.StateHeld || i == n {
			return tv
		}
		s.step(t, run)
	}
}

func grantMinutes(t *testing.T, w *world, run string) {
	t.Helper()
	pr, _ := w.c.Projection(ctx, run)
	if _, err := w.c.GrantBudget(ctx, "owner", engine.GrantBudgetCmd{ID: "more", RunID: run, TaskID: "T01", PlanDigest: pr.Run.PlanDigest,
		Bucket: budget.AgentMinutes, Delta: 30}); err != nil {
		t.Fatal(err)
	}
}

// A turn that does not end is stopped at the task's agent time, and the task
// is held on that budget. A grant continues it in the same session, with an
// instruction that says what happened.
func TestE2EStuckTurnIsInterruptedAtItsTime(t *testing.T) {
	w, s, run := stuckWorld(t, 1, engine.WorkerOutcome{Status: fact.ReportNone, Interrupted: true})
	s.obeys = true
	tv := stepsUntilHeld(t, s, run, 40)
	if tv.State != fact.StateHeld || tv.HoldReason != "budget_exhausted:agent_minutes" || tv.HoldClass != "F-STALL" || tv.TurnOpen {
		t.Fatalf("T01: %+v", tv)
	}
	if len(s.interrupts) != 1 || s.interrupts[0] != tv.Attempt+"|start:"+tv.Attempt || len(w.worker.stops) != 0 {
		t.Fatalf("interrupts %v, agents stopped %v", s.interrupts, w.worker.stops)
	}
	rep := payload[fact.CompletionReportedPayload](t, w.factsOf(run, fact.CompletionReported)[0])
	if rep.Stopped != fact.StoppedTurn || rep.Interrupted || rep.Status != fact.ReportNone || rep.DurationMS < 60_000 || rep.DurationMS > 90_000 {
		t.Fatalf("report %+v", rep)
	}
	grantMinutes(t, w, run)
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	sends := w.worker.sends("T01")
	if len(sends) != 2 || sends[1].Kind != engine.SendRepair || !strings.Contains(sends[1].Instruction, "AO가 이전 turn을 중단했다(1분)") {
		t.Fatalf("%d instructions, the last: %+v", len(sends), sends[len(sends)-1])
	}
}

// An agent that does not stop its turn is stopped itself a minute later, or
// at once when it refuses; a grant then continues the attempt in a new
// session, which gets the work done so far.
func TestE2EStuckTurnStopsTheAgent(t *testing.T) {
	for name, refuse := range map[string]error{"ignored": nil, "refused": errors.New("no live chat controller")} {
		t.Run(name, func(t *testing.T) {
			w, s, run := stuckWorld(t, 1, engine.WorkerOutcome{})
			s.interruptErr = refuse
			tv := stepsUntilHeld(t, s, run, 40)
			if tv.HoldReason != "budget_exhausted:agent_minutes" || !tv.AgentStopped {
				t.Fatalf("T01: %+v", tv)
			}
			if len(s.interrupts) != 1 || len(w.worker.stops) != 1 {
				t.Fatalf("interrupts %v, agents stopped %v", s.interrupts, w.worker.stops)
			}
			rep := payload[fact.CompletionReportedPayload](t, w.factsOf(run, fact.CompletionReported)[0])
			if waited := rep.DurationMS >= 120_000; rep.Stopped != fact.StoppedAgent || waited != (refuse == nil) {
				t.Fatalf("report %+v", rep)
			}
			s.free()
			w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
			grantMinutes(t, w, run)
			pr := w.settle(run)
			if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Task("T01").AgentStopped {
				t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
			}
			sends := w.worker.sends("T01")
			if len(sends) != 2 || sends[1].Kind != engine.SendRotate || len(s.calls) == 0 {
				t.Fatalf("%d instructions, the last a %s, rotations %v", len(sends), sends[len(sends)-1].Kind, s.calls)
			}
		})
	}
}

// Time the worker waits for the owner's answer, and time nobody looked (the
// host slept, the daemon was off), is not the worker's.
func TestE2ETurnTimeIsTheWorkersOwn(t *testing.T) {
	_, s, run := stuckWorld(t, 3, engine.WorkerOutcome{})
	s.blocked.Store(true)
	if tv := stepsUntilHeld(t, s, run, 40); !tv.TurnOpen || len(s.interrupts) != 0 {
		t.Fatalf("a worker that waits for an answer was stopped: %+v", tv)
	}
	s.blocked.Store(false)
	s.jump.Add(int64(10 * time.Hour))
	if tv := stepsUntilHeld(t, s, run, 5); !tv.TurnOpen || len(s.interrupts) != 0 {
		t.Fatalf("a worker was stopped for the time the host slept: %+v", tv)
	}
	if stepsUntilHeld(t, s, run, 15); len(s.interrupts) != 1 {
		t.Fatalf("interrupts %d after the worker's own three minutes", len(s.interrupts))
	}
}

// A worker that reports in the minute after the interrupt has ended its turn
// itself: the report counts.
func TestE2EReportAfterTheInterruptCounts(t *testing.T) {
	w, s, run := stuckWorld(t, 1, engine.WorkerOutcome{Status: fact.ReportDone})
	s.obeys = true
	stepsUntilHeld(t, s, run, 20)
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	rep := payload[fact.CompletionReportedPayload](t, w.factsOf(run, fact.CompletionReported)[0])
	if len(s.interrupts) != 1 || rep.Stopped != "" || rep.Status != fact.ReportDone {
		t.Fatalf("interrupts %d, report %+v", len(s.interrupts), rep)
	}
}

// An agent that cannot be stopped is not waited for either: the task is held
// with the reason, and a retry gives the turn its time again.
func TestE2EStuckAgentThatCannotBeStopped(t *testing.T) {
	w, s, run := stuckWorld(t, 1, engine.WorkerOutcome{})
	w.worker.stopErr = errors.New("access denied")
	tv := stepsUntilHeld(t, s, run, 40)
	hs := holdsOf(w, run, "T01")
	if tv.State != fact.StateHeld || len(hs) != 1 || hs[0].Class != "F-STALL" || hs[0].Detail != "access denied" ||
		!strings.Contains(hs[0].Reason, "could not be stopped") {
		t.Fatalf("T01 %+v, holds %+v", tv, hs)
	}
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "again", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	s.step(t, run)
	if pr, _ := w.c.Projection(ctx, run); pr.Task("T01").State != fact.StateImplementing || len(s.interrupts) != 1 {
		t.Fatalf("after the retry: %+v, interrupts %d", pr.Task("T01"), len(s.interrupts))
	}
}
