package engine_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
)

// requestWorker is a worker like an AO session: the session exists before
// the first instruction (State never says gone), an instruction can fail to
// arrive, and turns are found by the request ID that started them.
type requestWorker struct {
	*fakeWorker
	mu         sync.Mutex
	delivered  map[string]bool
	failStarts int  // start instructions still to refuse
	crashStart bool // die after the next start's intent, before delivery
	waited     []string
	plainWait  int
}

var _ engine.RequestWorker = (*requestWorker)(nil)

func newRequestWorker(fw *fakeWorker) *requestWorker {
	return &requestWorker{fakeWorker: fw, delivered: map[string]bool{}}
}

func (w *requestWorker) Send(ctx context.Context, req engine.WorkerRequest) error {
	w.mu.Lock()
	if req.Kind == engine.SendStart && w.crashStart {
		w.crashStart = false
		w.mu.Unlock()
		panic(errCrash) // the daemon dies after the intent, before delivery
	}
	if req.Kind == engine.SendStart && w.failStarts > 0 {
		w.failStarts--
		w.mu.Unlock()
		return errors.New("session refused the instruction")
	}
	w.delivered[req.RequestID] = true
	w.mu.Unlock()
	return w.fakeWorker.Send(ctx, req)
}

func (w *requestWorker) State(context.Context, string) (engine.SessionState, error) {
	return engine.SessionIdle, nil
}

func (w *requestWorker) Delivered(_ context.Context, _, requestID string) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.delivered[requestID], nil
}

func (w *requestWorker) WaitRequest(ctx context.Context, attempt, requestID string) (engine.WorkerOutcome, error) {
	w.mu.Lock()
	ok := w.delivered[requestID]
	w.waited = append(w.waited, requestID)
	w.mu.Unlock()
	if !ok {
		return engine.WorkerOutcome{}, fmt.Errorf("no turn for %s", requestID)
	}
	return w.fakeWorker.Wait(ctx, attempt)
}

func (w *requestWorker) Wait(ctx context.Context, attempt string) (engine.WorkerOutcome, error) {
	w.mu.Lock()
	w.plainWait++
	w.mu.Unlock()
	return w.fakeWorker.Wait(ctx, attempt)
}

// TestE2ERequestWorkerStartAndWait: with a worker whose session exists before
// the first instruction, an undelivered start is not taken as started: a
// refused start holds the task, a crash between the start's intent and its
// delivery sends the start again in the same attempt (no second session),
// and every wait names the exact instruction (start, then the repair).
func TestE2ERequestWorkerStartAndWait(t *testing.T) {
	w := newWorld(t, 0, nil)
	rw := newRequestWorker(w.worker)
	w.workerPort = rw
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		content := "2+2=5\n"
		if turn > 0 {
			content = "2+2=4\n"
		}
		return done(writes(map[string]string{"src/t01.txt": content}))(turn, req)
	}
	rw.failStarts = 1
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if tv.State != fact.StateHeld || !strings.Contains(tv.HoldReason, "could not be started") || len(w.factsOf(run, fact.AttemptStarted)) != 0 {
		t.Fatalf("refused start: %+v", tv)
	}
	recs, _ := w.effects.List(ctx, run)
	for _, r := range recs {
		if r.Kind == effect.KindWorkerStart && r.Status != effect.NotDone {
			t.Fatalf("refused start effect is %s", r.Status)
		}
	}
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "rs", RunID: run, TaskID: "T01", Decision: fact.DecisionRestart}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	attempt := pr.Task("T01").Attempt
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after restart: %s (%s) %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Task("T01"))
	}
	want := []string{"start:" + attempt}
	for _, s := range w.worker.sends("T01")[1:] {
		want = append(want, s.RequestID)
	}
	if len(want) != 2 || fmt.Sprint(rw.waited) != fmt.Sprint(want) || rw.plainWait != 0 {
		t.Fatalf("waited %v, want %v (plain waits %d)", rw.waited, want, rw.plainWait)
	}
	sent := w.factsOf(run, fact.RepairSent)
	if len(sent) != 1 || !strings.Contains(string(sent[0].Payload), `"request_id":"`+want[1]+`"`) {
		t.Fatalf("repair fact %+v", sent)
	}

	// A crash after the start's intent, before delivery: the restarted
	// controller sends the start again for the same attempt.
	w2 := newWorld(t, 0, nil)
	rw2 := newRequestWorker(w2.worker)
	w2.workerPort = rw2
	w2.c = w2.controller(w2.repo.Runner)
	w2.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	rw2.crashStart = true
	run2 := w2.start(w2.plan(task("T01", "add", "src/t01.txt")))
	if !crashOnce(func() { _, _ = w2.c.RunUntilQuiescent(ctx, run2, 400) }) {
		t.Fatal("no crash")
	}
	w2.c = w2.controller(w2.repo.Runner)
	pr2 := w2.settle(run2)
	if pr2.Run.Phase != fact.PhaseAwaitingApplyApproval || pr2.Task("T01").AttemptN != 1 {
		t.Fatalf("after crash: %s (%s) %+v", pr2.Run.Phase, pr2.Run.WaitReason, pr2.Task("T01"))
	}
	if s := w2.worker.sends("T01"); len(s) != 1 || s[0].RequestID != "start:"+pr2.Task("T01").Attempt {
		t.Fatalf("sends after crash: %+v", s)
	}
}
