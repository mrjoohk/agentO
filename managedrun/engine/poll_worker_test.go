package engine_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
)

// pollingWorker is a worker like an AO session in the daemon: a turn is
// checked without waiting. A turn reports "still running" for the first
// polls[task] looks, then ends with the task's script.
type pollingWorker struct {
	*requestWorker
	pmu   sync.Mutex
	polls map[string]int // task -> remaining "still running" answers per turn
	left  map[string]int // attempt|request -> remaining
	open  map[string]bool
	ended map[string]engine.WorkerOutcome // a turn's outcome, read again like AO's turn rows
	most  int                             // most turns open at once
}

var _ engine.TurnPoller = (*pollingWorker)(nil)

func newPollingWorker(fw *fakeWorker, polls map[string]int) *pollingWorker {
	return &pollingWorker{requestWorker: newRequestWorker(fw), polls: polls, left: map[string]int{}, open: map[string]bool{},
		ended: map[string]engine.WorkerOutcome{}}
}

func (p *pollingWorker) PollRequest(ctx context.Context, attempt, requestID string) (engine.WorkerOutcome, bool, error) {
	p.requestWorker.fakeWorker.mu.Lock()
	task := p.requestWorker.fakeWorker.pending[attempt].TaskID
	p.requestWorker.fakeWorker.mu.Unlock()
	key := attempt + "|" + requestID
	p.pmu.Lock()
	if out, ok := p.ended[key]; ok {
		p.pmu.Unlock()
		return out, true, nil
	}
	n, seen := p.left[key]
	if !seen {
		n = p.polls[task]
	}
	if n > 0 {
		p.left[key] = n - 1
		p.open[key] = true
		if len(p.open) > p.most {
			p.most = len(p.open)
		}
		p.pmu.Unlock()
		return engine.WorkerOutcome{}, false, nil
	}
	delete(p.open, key)
	p.left[key] = 0
	p.pmu.Unlock()
	out, err := p.requestWorker.WaitRequest(ctx, attempt, requestID)
	if err != nil {
		return out, false, err
	}
	p.pmu.Lock()
	p.ended[key] = out
	p.pmu.Unlock()
	return out, true, nil
}

// With a polling worker Step does not wait for a turn: a run with two
// independent tasks has both turns open at once, a step returns while they
// run, and the run still reaches the final approval.
func TestE2EPollingWorkerRunsTurnsSideBySide(t *testing.T) {
	w := newWorld(t, 0, nil)
	pw := newPollingWorker(w.worker, map[string]int{"T01": 3, "T02": 3})
	w.workerPort = pw
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "3+3=6\n"}))
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), task("T02", "add 3+3", "src/t02.txt")))
	// One step at a time: some step must see a turn open and return
	// without it having ended (the step did not wait).
	sawOpen := false
	for i := 0; i < 400; i++ {
		progressed, err := w.c.Step(ctx, run)
		if err != nil {
			t.Fatal(err)
		}
		pr, _ := w.c.Projection(ctx, run)
		if tv := pr.Task("T01"); tv != nil && tv.TurnOpen {
			sawOpen = true
		}
		if !progressed {
			pw.pmu.Lock()
			still := len(pw.open)
			pw.pmu.Unlock()
			if still == 0 && pr.Run.Phase == fact.PhaseAwaitingApplyApproval {
				break
			}
		}
	}
	pr, _ := w.c.Projection(ctx, run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	if !sawOpen || pw.most < 2 {
		t.Fatalf("turns did not run side by side: saw open %v, most open at once %d", sawOpen, pw.most)
	}
}

// While a turn runs, Step goes on with other work in the repository; a
// filter a worker adds to the shared git configuration meanwhile would run
// in that work. The next step compares the running turn's work tree with
// its session baseline first and holds the whole run; once the owner has
// removed the line and retried, the run goes on.
func TestE2EConfigAddedDuringOpenTurnHoldsRun(t *testing.T) {
	w := newWorld(t, 0, nil)
	pw := newPollingWorker(w.worker, map[string]int{"T01": 1000})
	w.workerPort = pw
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if !tv.TurnOpen || pr.Run.Phase == fact.PhaseHeld {
		t.Fatalf("turn should be running: %+v, phase %s", tv, pr.Run.Phase)
	}
	// The worker, mid-turn, switches on a filter for every file.
	w.repo.GitIn(tv.Workspace, "config", "filter.x.clean", "cat")
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseHeld {
		t.Fatalf("phase %s, want held", pr.Run.Phase)
	}
	hs := holdsOf(w, run, "")
	if len(hs) != 1 || hs[0].Reason != fact.HoldPushGuard+": git configuration added while a turn ran" ||
		!strings.Contains(hs[0].Detail, "T01: ") || !strings.Contains(hs[0].Detail, "filter.x.clean") {
		t.Fatalf("holds %+v", hs)
	}
	w.repo.Git("config", "--unset", "filter.x.clean")
	pw.pmu.Lock()
	pw.polls["T01"] = 0
	for k := range pw.left {
		pw.left[k] = 0
	}
	pw.pmu.Unlock()
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "fixed", RunID: run, Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after the fix: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
}
