package engine_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
)

// fakeGate refuses the kinds in deny and counts the validation slots it
// handed out and got back.
type fakeGate struct {
	mu       sync.Mutex
	deny     map[engine.WorkKind]string
	detail   string // the refusals' detail, "test refusal" when empty
	requests []engine.HostRequest
	open     int // validation slots not released
}

func (g *fakeGate) Admit(_ context.Context, req engine.HostRequest) engine.HostDecision {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.requests = append(g.requests, req)
	if r, ok := g.deny[req.Kind]; ok {
		d := g.detail
		if d == "" {
			d = "test refusal"
		}
		return engine.HostDecision{Reason: r, Detail: d}
	}
	if req.Kind != engine.WorkValidation {
		return engine.HostDecision{OK: true}
	}
	g.open++
	return engine.HostDecision{OK: true, Release: func() {
		g.mu.Lock()
		g.open--
		g.mu.Unlock()
	}}
}

func (g *fakeGate) set(deny map[engine.WorkKind]string) {
	g.mu.Lock()
	g.deny = deny
	g.mu.Unlock()
}

func (g *fakeGate) of(kind engine.WorkKind) []engine.HostRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []engine.HostRequest
	for _, r := range g.requests {
		if r.Kind == kind {
			out = append(out, r)
		}
	}
	return out
}

func waitsOf(ws []engine.HostWait, kind engine.WorkKind) []engine.HostWait {
	var out []engine.HostWait
	for _, w := range ws {
		if w.Kind == kind {
			out = append(out, w)
		}
	}
	return out
}

// TestHostGateHoldsWorkUntilAdmitted: every kind of work waits while the
// host gate refuses it, without a hold or a fact, and goes on when it is
// admitted (B17, AT81 at engine level).
func TestHostGateHoldsWorkUntilAdmitted(t *testing.T) {
	w := newWorld(t, 0, nil)
	g := &fakeGate{}
	g.set(map[engine.WorkKind]string{engine.WorkValidation: "host_validations", engine.WorkStart: "host_workers", engine.WorkReview: "host_memory"})
	w.host = g
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "1+2=3\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt"), task("T02", "add", "src/t02.txt")))

	// The baseline validation waits: nothing else may start before it.
	pr := w.settle(run)
	if len(w.factsOf(run, fact.BaselineCompleted)) != 0 || len(w.factsOf(run, fact.DispatchReserved)) != 0 || len(w.factsOf(run, fact.HoldRaised)) != 0 {
		t.Fatalf("work ran or held while refused: phase %s", pr.Run.Phase)
	}
	ws := w.c.HostWaits(run, pr)
	if v := waitsOf(ws, engine.WorkValidation); len(v) != 1 || v[0].TaskID != "" || v[0].Reason != "host_validations" || v[0].Scope != engine.WaitScopeHost {
		t.Fatalf("baseline wait: %+v", ws)
	}

	// Validations admitted: the starts wait, the first refused and the
	// second behind it.
	g.set(map[engine.WorkKind]string{engine.WorkStart: "host_workers", engine.WorkReview: "host_memory"})
	pr = w.settle(run)
	if len(w.factsOf(run, fact.BaselineCompleted)) != 1 || len(w.factsOf(run, fact.DispatchReserved)) != 0 {
		t.Fatalf("baseline %d, reservations %d", len(w.factsOf(run, fact.BaselineCompleted)), len(w.factsOf(run, fact.DispatchReserved)))
	}
	ws = w.c.HostWaits(run, pr)
	starts := waitsOf(ws, engine.WorkStart)
	if len(starts) != 2 || starts[0].Reason != "host_workers" || starts[1].Reason != "host_workers" || pr.Task("T01").State != fact.StateReady {
		t.Fatalf("start waits: %+v", ws)
	}
	if v := waitsOf(ws, engine.WorkValidation); len(v) != 0 {
		t.Fatalf("admitted baseline still waits: %+v", v)
	}
	if n := len(g.of(engine.WorkStart)); n == 0 {
		t.Fatal("start never asked")
	}

	// Starts admitted, reviews refused: both tasks reach review and wait.
	g.set(map[engine.WorkKind]string{engine.WorkReview: "host_memory"})
	pr = w.settle(run)
	if len(w.reviewer.calls) != 0 {
		t.Fatalf("reviewed while refused: %d", len(w.reviewer.calls))
	}
	for _, id := range []string{"T01", "T02"} {
		if tv := pr.Task(id); tv.State != fact.StateReviewing {
			t.Fatalf("%s %s (hold %q, wait %q); holds: %s", id, tv.State, tv.HoldReason, tv.WaitReason, allHolds(w, run))
		}
	}
	ws = w.c.HostWaits(run, pr)
	if r := waitsOf(ws, engine.WorkReview); len(r) != 2 || r[0].Reason != "host_memory" {
		t.Fatalf("review waits: %+v", ws)
	}
	if s := waitsOf(ws, engine.WorkStart); len(s) != 0 {
		t.Fatalf("started tasks still wait to start: %+v", s)
	}
	// The second start of one round counts the first (RunCount).
	var counts []int
	for _, r := range g.of(engine.WorkStart) {
		counts = append(counts, r.Run.Active)
	}
	if last := counts[len(counts)-2:]; last[0] != 0 || last[1] != 1 {
		t.Fatalf("start counts %v", counts)
	}

	// Everything admitted: the run finishes and nothing waits.
	g.set(nil)
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if ws := w.c.HostWaits(run, pr); len(ws) != 0 {
		t.Fatalf("waits after the run: %+v", ws)
	}
	if g.open != 0 {
		t.Fatalf("%d validation slots not released", g.open)
	}
	if len(g.of(engine.WorkValidation)) < 4 {
		t.Fatalf("validations asked: %d", len(g.of(engine.WorkValidation)))
	}
}

// TestHostGateHoldsResume: an answered question resumes the task only when
// the host admits it (worker_resume, AT87 at engine level).
func TestHostGateHoldsResume(t *testing.T) {
	w := newWorld(t, 0, nil)
	g := &fakeGate{}
	w.host = g
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			return engine.WorkerOutcome{Status: fact.ReportNeedsInput, Summary: "which sum?", RulesDigest: rulesDigest, DurationMS: 1000}
		}
		return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	if pr.Task("T01").State != fact.StateWaitingInput {
		t.Fatalf("T01 %s", pr.Task("T01").State)
	}
	g.set(map[engine.WorkKind]string{engine.WorkResume: "host_workers"})
	if _, err := w.c.AnswerClarification(ctx, "owner", engine.AnswerClarificationCmd{ID: "a1", RunID: run, TaskID: "T01",
		ExpectedSeq: pr.Task("T01").LastSeq, Answer: "2+2"}); err != nil {
		t.Fatal(err)
	}
	sends := len(w.worker.sends("T01"))
	pr = w.settle(run)
	if len(w.worker.sends("T01")) != sends || len(w.factsOf(run, fact.HoldRaised)) != 0 {
		t.Fatalf("resumed or held while refused: sends %d", len(w.worker.sends("T01")))
	}
	rs := g.of(engine.WorkResume)
	if len(rs) == 0 || rs[0].Run.Active != 1 || rs[0].Run.ResumesPending != 1 {
		t.Fatalf("resume requests %+v", rs)
	}
	if r := waitsOf(w.c.HostWaits(run, pr), engine.WorkResume); len(r) != 1 || r[0].TaskID != "T01" {
		t.Fatalf("resume wait: %+v", w.c.HostWaits(run, pr))
	}
	g.set(nil)
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.worker.sends("T01")) != sends+1 {
		tv := pr.Task("T01")
		t.Fatalf("phase %s (%s), sends %d, T01 %s (hold %q, wait %q); holds: %s", pr.Run.Phase, pr.Run.WaitReason,
			len(w.worker.sends("T01")), tv.State, tv.HoldReason, tv.WaitReason, allHolds(w, run))
	}
}

// TestHostWaitsShowRunLimits: a ready task the scheduler passes over for
// its run's own limit is shown with scope "run" (CL-68).
func TestHostWaitsShowRunLimits(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.host = &fakeGate{}
	var told sync.Map
	w.waitsChanged = func(run string) { told.Store(run, true) }
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "1+2=3\n"}))
	p := w.plan(task("T01", "add", "src/t01.txt"), task("T02", "add", "src/t02.txt"))
	p.Limits.MaxParallelWorkers = 1
	run := w.start(p)
	var seen bool
	for i := 0; i < 200 && !seen; i++ {
		progressed, err := w.step(ctx, run)
		if err != nil {
			t.Fatal(err)
		}
		pr, _ := w.c.Projection(ctx, run)
		for _, hw := range w.c.HostWaits(run, pr) {
			if hw.Scope == engine.WaitScopeRun && hw.Reason == "worker_capacity" && hw.Kind == engine.WorkStart {
				seen = true
			}
		}
		if !progressed {
			break
		}
	}
	if !seen {
		t.Fatal("no run-scope worker_capacity wait was shown")
	}
	// The run's own limit is a wait as well: the host is told of it.
	if _, ok := told.Load(run); !ok {
		t.Fatal("the host was not told of the run-scope wait")
	}
}

// TestWaitsChangedTellsTheHost: the host hears of a run's capacity waits
// when one starts, ends or changes its reason, and not when the same
// refusal is only asked again or only its detail changed (B16, b60).
func TestWaitsChangedTellsTheHost(t *testing.T) {
	w := newWorld(t, 0, nil)
	g := &fakeGate{}
	g.set(map[engine.WorkKind]string{engine.WorkValidation: "host_validations"})
	w.host = g
	var mu sync.Mutex
	var calls []string
	w.waitsChanged = func(run string) {
		mu.Lock()
		calls = append(calls, run)
		mu.Unlock()
	}
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(calls)
	}
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))

	// The baseline's wait starts: told once.
	pr := w.settle(run)
	if v := waitsOf(w.c.HostWaits(run, pr), engine.WorkValidation); len(v) != 1 {
		t.Fatalf("baseline wait: %+v", w.c.HostWaits(run, pr))
	}
	if n := count(); n != 1 {
		t.Fatalf("%d calls for the wait's start, want 1", n)
	}

	// Asked again with the same reason, and with another detail: not told.
	asked := len(g.of(engine.WorkValidation))
	g.mu.Lock()
	g.detail = "another detail"
	g.mu.Unlock()
	for i := 0; i < 3; i++ {
		if _, err := w.step(ctx, run); err != nil {
			t.Fatal(err)
		}
	}
	if len(g.of(engine.WorkValidation)) == asked {
		t.Fatal("the validation was not asked again")
	}
	if n := count(); n != 1 {
		t.Fatalf("%d calls after asking again, want 1", n)
	}

	// Another reason: told.
	g.set(map[engine.WorkKind]string{engine.WorkValidation: "host_memory"})
	if _, err := w.step(ctx, run); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 2 {
		t.Fatalf("%d calls after the reason changed, want 2", n)
	}

	// The baseline admitted (its wait ends) and the start refused (a new
	// wait): both told, once each, however often the start is asked.
	g.set(map[engine.WorkKind]string{engine.WorkStart: "host_workers"})
	pr = w.settle(run)
	for i := 0; i < 3; i++ {
		if _, err := w.step(ctx, run); err != nil {
			t.Fatal(err)
		}
	}
	ws := w.c.HostWaits(run, pr)
	if s := waitsOf(ws, engine.WorkStart); len(s) != 1 || len(waitsOf(ws, engine.WorkValidation)) != 0 {
		t.Fatalf("waits: %+v", ws)
	}
	if n := count(); n != 4 {
		t.Fatalf("%d calls after the baseline and the refused start, want 4", n)
	}

	// Everything admitted: the start's wait ends; the work after it waits
	// for nothing and tells nothing.
	g.set(nil)
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if ws := w.c.HostWaits(run, pr); len(ws) != 0 {
		t.Fatalf("waits after the run: %+v", ws)
	}
	if n := count(); n != 5 {
		t.Fatalf("%d calls at the end, want 5", n)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, r := range calls {
		if r != run {
			t.Fatalf("told of run %q, want %q", r, run)
		}
	}
}

// TestHostWaitsShowTheBaselineBeforeApproval: the baseline of a plan that
// waits for its approval runs then (AT37), so its capacity wait is shown
// then too, and is gone when the baseline was admitted (b60).
func TestHostWaitsShowTheBaselineBeforeApproval(t *testing.T) {
	w := newWorld(t, 0, nil)
	g := &fakeGate{}
	g.set(map[engine.WorkKind]string{engine.WorkValidation: "host_memory"})
	w.host = g
	w.c = w.controller(w.repo.Runner)
	p := w.plan(task("T01", "add", "src/t01.txt"))
	raw, _ := json.Marshal(p)
	run, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	if err != nil || !rep.Approvable() {
		t.Fatalf("create: %v %+v", err, rep.Errors)
	}
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingPlanApproval || len(g.of(engine.WorkValidation)) == 0 {
		t.Fatalf("phase %s, validations asked %d", pr.Run.Phase, len(g.of(engine.WorkValidation)))
	}
	if ws := w.c.HostWaits(run, pr); len(ws) != 1 || ws[0].TaskID != "" || ws[0].Kind != engine.WorkValidation || ws[0].Reason != "host_memory" {
		t.Fatalf("waits before the approval: %+v", ws)
	}
	g.set(nil)
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingPlanApproval || pr.Run.BaselineOutcome == "" {
		t.Fatalf("phase %s, baseline %q", pr.Run.Phase, pr.Run.BaselineOutcome)
	}
	if ws := w.c.HostWaits(run, pr); len(ws) != 0 {
		t.Fatalf("waits after the baseline: %+v", ws)
	}
}

// allHolds lists the run's holds with their details, for failure messages.
func allHolds(w *world, run string) string {
	var out []string
	for _, f := range w.factsOf(run, fact.HoldRaised) {
		out = append(out, f.TaskID+": "+string(f.Payload))
	}
	return strings.Join(out, " | ")
}
