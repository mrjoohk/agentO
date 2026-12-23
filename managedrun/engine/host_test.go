package engine_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// fakeGate refuses the kinds in deny and counts the validation slots it
// handed out and got back.
type fakeGate struct {
	mu     sync.Mutex
	deny   map[engine.WorkKind]string
	detail string // the refusals' detail, "test refusal" when empty
	// resource, when set, is what every refusal waits for; else the
	// resource of the reason, as AO's gate says it.
	resource string
	requests []engine.HostRequest
	open     int // validation slots not released
}

// resourceOf is what a refusal of reason waits for.
func (g *fakeGate) resourceOf(reason string) string {
	if g.resource != "" {
		return g.resource
	}
	return map[string]string{"host_workers": engine.ResourceWorkerSlots, "host_validations": engine.ResourceValidationSlots,
		"host_memory": engine.ResourceMemory}[reason]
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
		return engine.HostDecision{Reason: r, Detail: d, Resource: g.resourceOf(r)}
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
	if v := waitsOf(ws, engine.WorkValidation); len(v) != 1 || v[0].TaskID != "" || v[0].Reason != "host_validations" || v[0].Scope != engine.WaitScopeHost ||
		v[0].Resource != engine.ResourceValidationSlots {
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
	// The second waits behind the first, for what the first waits for.
	if len(starts) != 2 || starts[0].Reason != "host_workers" || starts[1].Reason != "host_workers" || pr.Task("T01").State != fact.StateReady ||
		starts[0].Resource != engine.ResourceWorkerSlots || starts[1].Resource != engine.ResourceWorkerSlots {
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
	if r := waitsOf(ws, engine.WorkReview); len(r) != 2 || r[0].Reason != "host_memory" || r[0].Resource != engine.ResourceMemory {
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
				// A limit of the run's own waits for no host resource.
				if hw.Resource != "" {
					t.Fatalf("run-scope wait with a resource: %+v", hw)
				}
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

	// The same reason, waiting for another resource: told.
	g.mu.Lock()
	g.resource = engine.ResourceValidationSlots
	g.mu.Unlock()
	if _, err := w.step(ctx, run); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 3 {
		t.Fatalf("%d calls after the resource changed, want 3", n)
	}
	g.mu.Lock()
	g.resource = ""
	g.mu.Unlock()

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
	if n := count(); n != 5 {
		t.Fatalf("%d calls after the baseline and the refused start, want 5", n)
	}

	// The start waits for another resource, for the same reason: told.
	g.mu.Lock()
	g.resource = engine.ResourceMemory
	g.mu.Unlock()
	if _, err := w.step(ctx, run); err != nil {
		t.Fatal(err)
	}
	if s := waitsOf(w.c.HostWaits(run, pr), engine.WorkStart); len(s) != 1 || s[0].Resource != engine.ResourceMemory {
		t.Fatalf("start wait: %+v", s)
	}
	if n := count(); n != 6 {
		t.Fatalf("%d calls after the start's resource changed, want 6", n)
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
	if n := count(); n != 7 {
		t.Fatalf("%d calls at the end, want 7", n)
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

// runLevelGate refuses the run-level validations (baseline, integration,
// final) with reason while it is set, after admitting the first free ones,
// and admits everything else.
type runLevelGate struct {
	fakeGate
	rmu    sync.Mutex
	reason string
	// resource is what the refused run-level validations wait for.
	resource string
	free     int
	// tasks refuses the requests of a task other than its start, with the
	// task's reason; a key "task|kind" refuses only that kind.
	tasks map[string]string
}

func (g *runLevelGate) refuseTask(task, reason string) {
	g.rmu.Lock()
	if g.tasks == nil {
		g.tasks = map[string]string{}
	}
	if reason == "" {
		delete(g.tasks, task)
	} else {
		g.tasks[task] = reason
	}
	g.rmu.Unlock()
}

func (g *runLevelGate) shut(reason string) {
	g.rmu.Lock()
	g.reason = reason
	g.rmu.Unlock()
}

// waitFor refuses the run-level validations with reason, waiting for
// resource.
func (g *runLevelGate) waitFor(reason, resource string) {
	g.rmu.Lock()
	g.reason, g.resource = reason, resource
	g.rmu.Unlock()
}

func (g *runLevelGate) Admit(ctx context.Context, req engine.HostRequest) engine.HostDecision {
	runLevel := req.Kind == engine.WorkValidation && req.TaskID == ""
	g.rmu.Lock()
	r := g.reason
	if r != "" && runLevel && g.free > 0 {
		g.free--
		r = ""
	}
	tr := g.tasks[req.TaskID]
	if kr := g.tasks[req.TaskID+"|"+string(req.Kind)]; kr != "" {
		tr = kr
	}
	if tr != "" && req.Kind != engine.WorkStart {
		g.rmu.Unlock()
		g.mu.Lock()
		g.requests = append(g.requests, req)
		g.mu.Unlock()
		return engine.HostDecision{Reason: tr, Detail: "test refusal of the task"}
	}
	g.rmu.Unlock()
	if r != "" && runLevel {
		g.mu.Lock()
		g.requests = append(g.requests, req)
		g.mu.Unlock()
		return engine.HostDecision{Reason: r, Detail: "test refusal", Resource: g.resource}
	}
	return g.fakeGate.Admit(ctx, req)
}

func (g *runLevelGate) asked(task string, kind engine.WorkKind) int {
	n := 0
	for _, r := range g.of(kind) {
		if r.TaskID == task {
			n++
		}
	}
	return n
}

// While the run's integration validation waits for host capacity, the
// run's tasks go on (a reserved task starts, a turn reports, a candidate is
// frozen) but the run asks the host for nothing else: a task's validation,
// review or resume waits behind the integration (run scope,
// integration_first), so the run's own later work cannot take the capacity
// first. Once the integration is admitted no task is shown waiting behind it
// (in the background its validation runs while the task's waits for the
// run's own validation), the tasks ask the host again and the run ends as
// before.
func TestTasksGoOnWhileTheIntegrationWaitsForTheHost(t *testing.T) {
	for _, background := range []bool{false, true} {
		name := "in the step"
		if background {
			name = "in the background"
		}
		t.Run(name, func(t *testing.T) {
			// The integration and the final validation use their own profile,
			// whose checks the test can hold (a candidate's result is not
			// reused for them).
			chk := newGate(t)
			chk.open()
			wide := chk.profile
			wide.ID = "wide"
			w := newWorld(t, 0, nil)
			w.async = background
			// The baselines of both profiles are admitted; the run's later
			// run-level validations are refused.
			g := &runLevelGate{reason: "host_validations", free: 2}
			w.host = g
			pw := newPollingWorker(w.worker, map[string]int{"T02": 1 << 30})
			w.workerPort = pw
			w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"wide": wide})
			for _, id := range []string{"T01", "T02"} {
				w.worker.scripts[id] = done(writes(map[string]string{"src/" + id + ".txt": "3+3=6\n"}))
			}
			p := w.plan(task("T01", "add", "src/T01.txt"), task("T02", "add", "src/T02.txt"))
			p.Integration.IntegrationProfileID, p.Integration.FinalProfileID = "wide", "wide"
			run := w.start(p)

			var pr fact.Projection
			integrationWait := func(ws []engine.HostWait) *engine.HostWait {
				for _, x := range waitsOf(ws, engine.WorkValidation) {
					if x.TaskID == "" {
						return &x
					}
				}
				return nil
			}
			eventually(t, "T01's integration waits for the host", func() bool {
				pr = w.steps(run)
				return pr.Task("T01").State == fact.StateIntegrated && integrationWait(w.c.HostWaits(run, pr)) != nil
			})
			if x := integrationWait(w.c.HostWaits(run, pr)); x.Reason != "host_validations" || x.Scope != engine.WaitScopeHost {
				t.Fatalf("integration wait %+v", x)
			}
			eventually(t, "T02 starts while the integration waits", func() bool {
				pr = w.steps(run)
				return pr.Task("T02").State == fact.StateImplementing && pr.Task("T02").TurnOpen
			})

			// T02's turn ends: it reports and is frozen while the integration
			// waits, and its validation waits behind it without asking the
			// host.
			pw.pmu.Lock()
			pw.polls["T02"] = 0
			for k := range pw.left {
				pw.left[k] = 0
			}
			pw.pmu.Unlock()
			t02Wait := func(ws []engine.HostWait) []engine.HostWait {
				var out []engine.HostWait
				for _, x := range ws {
					if x.TaskID == "T02" {
						out = append(out, x)
					}
				}
				return out
			}
			eventually(t, "T02 waits behind the integration", func() bool {
				pr = w.steps(run)
				return pr.Task("T02").State == fact.StateValidating && len(t02Wait(w.c.HostWaits(run, pr))) > 0
			})
			reported := false
			for _, f := range w.factsOf(run, fact.CompletionReported) {
				reported = reported || f.TaskID == "T02"
			}
			if !reported {
				t.Fatal("T02's turn was not reported while the integration waited")
			}
			for i := 0; i < 5; i++ {
				pr = w.steps(run)
			}
			if ws := t02Wait(w.c.HostWaits(run, pr)); len(ws) != 1 || ws[0].Kind != engine.WorkValidation || ws[0].Scope != engine.WaitScopeRun ||
				ws[0].Reason != engine.ReasonIntegrationFirst {
				t.Fatalf("T02's waits %+v", ws)
			}
			if n := g.asked("T02", engine.WorkValidation); n != 0 {
				t.Fatalf("T02's validation asked the host %d times while the integration waited", n)
			}
			if pr.Run.Manifest.ValidatedVersion != 0 || len(w.factsOf(run, fact.ValidationCompleted)) != 1 || len(w.factsOf(run, fact.HoldRaised)) != 0 {
				t.Fatalf("manifest %+v, candidate validations %d, holds %d", pr.Run.Manifest, len(w.factsOf(run, fact.ValidationCompleted)), len(w.factsOf(run, fact.HoldRaised)))
			}
			if x := integrationWait(w.c.HostWaits(run, pr)); x == nil || x.Reason != "host_validations" {
				t.Fatalf("integration wait after T02 froze: %+v", w.c.HostWaits(run, pr))
			}

			// The integration is admitted.
			if background {
				// Its checks are held: it runs, and T02 waits for the run's
				// own validation (one at a time), not behind a wait for the
				// host.
				chk.shut()
				g.shut("")
				eventually(t, "the integration runs", func() bool {
					pr = w.steps(run)
					for _, a := range w.c.Activities(run) {
						if a.Kind == validate.KindIntegration {
							return true
						}
					}
					return false
				})
				for i := 0; i < 3; i++ {
					pr = w.steps(run)
				}
				for _, x := range w.c.HostWaits(run, pr) {
					if x.Reason == engine.ReasonIntegrationFirst {
						t.Fatalf("a wait behind the running integration is left: %+v", x)
					}
				}
				chk.open()
			} else {
				g.shut("")
			}
			pr = w.settle(run)
			if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Manifest.Version != 2 || pr.Run.Manifest.ValidatedVersion != 2 {
				t.Fatalf("run %s %s, manifest %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Run.Manifest)
			}
			if g.asked("T02", engine.WorkValidation) == 0 {
				t.Fatal("T02's validation never asked the host")
			}
			for _, x := range w.c.HostWaits(run, pr) {
				if x.Reason == engine.ReasonIntegrationFirst {
					t.Fatalf("a wait behind the integration is left: %+v", x)
				}
			}
		})
	}
}

// A task has one capacity wait at a time: the host's refusal of its
// validation gives way to the wait behind the run's integration, and that
// one to the host's refusal again once the integration is admitted.
func TestAWaitBehindTheIntegrationReplacesTheHostWait(t *testing.T) {
	// The integration has its own profile: a candidate's result would be
	// reused for it, and it would not wait (F34).
	chk := newGate(t)
	chk.open()
	wide := chk.profile
	wide.ID = "wide"
	w := newWorld(t, 0, nil)
	g := &runLevelGate{reason: "host_validations", free: 2}
	g.refuseTask("T02", "host_memory")
	w.host = g
	pw := newPollingWorker(w.worker, map[string]int{"T01": 1 << 30})
	w.workerPort = pw
	w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"wide": wide})
	for _, id := range []string{"T01", "T02"} {
		w.worker.scripts[id] = done(writes(map[string]string{"src/" + id + ".txt": "3+3=6\n"}))
	}
	p := w.plan(task("T01", "add", "src/T01.txt"), task("T02", "add", "src/T02.txt"))
	p.Integration.IntegrationProfileID, p.Integration.FinalProfileID = "wide", "wide"
	run := w.start(p)
	var pr fact.Projection
	t02 := func() []engine.HostWait {
		var out []engine.HostWait
		for _, x := range w.c.HostWaits(run, pr) {
			if x.TaskID == "T02" {
				out = append(out, x)
			}
		}
		return out
	}
	eventually(t, "the host refuses T02's validation", func() bool {
		pr = w.steps(run)
		ws := t02()
		return len(ws) == 1 && ws[0].Scope == engine.WaitScopeHost && ws[0].Reason == "host_memory"
	})

	// T01's turn ends and its integration waits for the host: T02 waits
	// behind it, and only so.
	pw.pmu.Lock()
	pw.polls["T01"] = 0
	for k := range pw.left {
		pw.left[k] = 0
	}
	pw.pmu.Unlock()
	eventually(t, "T02 waits behind the integration", func() bool {
		pr = w.steps(run)
		ws := t02()
		return pr.Task("T01").State == fact.StateIntegrated && len(ws) > 0 && ws[0].Reason == engine.ReasonIntegrationFirst
	})
	if ws := t02(); len(ws) != 1 || ws[0].Scope != engine.WaitScopeRun || ws[0].Kind != engine.WorkValidation {
		t.Fatalf("T02's waits behind the integration %+v", ws)
	}

	// The integration is admitted; the host still refuses T02.
	g.shut("")
	eventually(t, "the integration is validated", func() bool {
		pr = w.steps(run)
		return pr.Run.Manifest.ValidatedVersion == 1
	})
	pr = w.steps(run)
	if ws := t02(); len(ws) != 1 || ws[0].Scope != engine.WaitScopeHost || ws[0].Reason != "host_memory" {
		t.Fatalf("T02's waits after the integration %+v", ws)
	}

	g.refuseTask("T02", "")
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Manifest.ValidatedVersion != 2 || len(w.c.HostWaits(run, pr)) != 0 {
		t.Fatalf("run %s %s, manifest %+v, waits %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Run.Manifest, w.c.HostWaits(run, pr))
	}
}

// A review takes no validation slot (CL-144). While the run's integration
// validation waits for a validation slot alone (host_validations, or the
// order of other runs' validations), a task's review still asks the host,
// and the task is adopted; it is integrated once the validation has run.
// While the integration waits for memory, or for what the gate does not
// name, the review waits behind it as before (CL-139). The integration
// first waits for memory: a review that waited behind it then asks the host
// itself, and is shown with the host's answer only.
func TestReviewsGoOnWhileTheIntegrationWaitsForAValidationSlot(t *testing.T) {
	for _, tc := range []struct {
		name, reason, resource string
		goesOn                 bool
	}{
		{"validation slot", "host_validations", engine.ResourceValidationSlots, true},
		{"queue for a validation slot", "host_queue", engine.ResourceValidationSlots, true},
		{"memory", "host_memory", engine.ResourceMemory, false},
		{"not named", "host_queue", "", false},
	} {
		for _, background := range []bool{false, true} {
			name := tc.name + "/in the step"
			if background {
				name = tc.name + "/in the background"
			}
			t.Run(name, func(t *testing.T) {
				chk := newGate(t)
				chk.open()
				wide := chk.profile
				wide.ID = "wide"
				w := newWorld(t, 0, nil)
				w.async = background
				// The baselines of both profiles are admitted; the run's
				// later run-level validations are refused.
				g := &runLevelGate{reason: "host_memory", resource: engine.ResourceMemory, free: 2}
				// T02's review waits for the host (another reason) until T01's
				// integration waits.
				g.refuseTask("T02|"+string(engine.WorkReview), "host_memory")
				w.host = g
				// T01's turn is held until T02 has reached its review.
				pw := newPollingWorker(w.worker, map[string]int{"T01": 1 << 30})
				w.workerPort = pw
				w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"wide": wide})
				for _, id := range []string{"T01", "T02"} {
					w.worker.scripts[id] = done(writes(map[string]string{"src/" + id + ".txt": "3+3=6\n"}))
				}
				p := w.plan(task("T01", "add", "src/T01.txt"), task("T02", "add", "src/T02.txt"))
				p.Integration.IntegrationProfileID, p.Integration.FinalProfileID = "wide", "wide"
				run := w.start(p)

				var pr fact.Projection
				eventually(t, "T02 waits for the host for its review", func() bool {
					pr = w.steps(run)
					return pr.Task("T02").State == fact.StateReviewing && len(waitsOf(w.c.HostWaits(run, pr), engine.WorkReview)) > 0
				})
				pw.pmu.Lock()
				pw.polls["T01"] = 0
				for k := range pw.left {
					pw.left[k] = 0
				}
				pw.pmu.Unlock()
				reason := "host_memory"
				integrationWaits := func() bool {
					for _, x := range waitsOf(w.c.HostWaits(run, pr), engine.WorkValidation) {
						if x.TaskID == "" && x.Reason == reason {
							return true
						}
					}
					return false
				}
				t02Waits := func() []engine.HostWait {
					var out []engine.HostWait
					for _, x := range w.c.HostWaits(run, pr) {
						if x.TaskID == "T02" {
							out = append(out, x)
						}
					}
					return out
				}
				eventually(t, "T01's integration waits for memory, T02's review behind it", func() bool {
					pr = w.steps(run)
					ws := t02Waits()
					return pr.Task("T01").State == fact.StateIntegrated && integrationWaits() && len(ws) == 1 && ws[0].Reason == engine.ReasonIntegrationFirst
				})
				// Behind the integration, a wait waits for what the integration waits for.
				if ws := t02Waits(); ws[0].Resource != engine.ResourceMemory {
					t.Fatalf("T02's wait behind the integration: %+v", ws)
				}
				// Now the integration waits for the resource of the case.
				reason = tc.reason
				g.waitFor(tc.reason, tc.resource)
				for i := 0; i < 4; i++ {
					pr = w.steps(run)
				}
				if ws := t02Waits(); tc.goesOn && (len(ws) != 1 || ws[0].Scope != engine.WaitScopeHost || ws[0].Reason != "host_memory") {
					t.Fatalf("T02's review asks the host itself and shows its answer only; waits %+v", ws)
				}
				asked := g.asked("T02", engine.WorkReview)
				g.refuseTask("T02|"+string(engine.WorkReview), "")
				for i := 0; i < 6; i++ {
					pr = w.steps(run)
				}
				if !integrationWaits() || pr.Run.Manifest.ValidatedVersion != 0 || len(w.factsOf(run, fact.HoldRaised)) != 0 {
					t.Fatalf("the integration no longer waits: manifest %+v, waits %+v", pr.Run.Manifest, w.c.HostWaits(run, pr))
				}
				t02 := t02Waits()
				if tc.goesOn {
					if g.asked("T02", engine.WorkReview) == asked {
						t.Fatal("T02's review did not ask the host while the integration waited for a validation slot")
					}
					if st := pr.Task("T02").State; st != fact.StateAdopted || len(t02) != 0 {
						t.Fatalf("T02 is %s with waits %+v; want adopted, waiting for nothing", st, t02)
					}
				} else {
					if n := g.asked("T02", engine.WorkReview); n != asked {
						t.Fatalf("T02's review asked the host %d more times while the integration waited for %q", n-asked, tc.resource)
					}
					if st := pr.Task("T02").State; st != fact.StateReviewing || len(t02) != 1 || t02[0].Kind != engine.WorkReview ||
						t02[0].Scope != engine.WaitScopeRun || t02[0].Reason != engine.ReasonIntegrationFirst || t02[0].Resource != tc.resource {
						t.Fatalf("T02 is %s with waits %+v; want reviewing behind the integration", st, t02)
					}
				}

				g.shut("")
				pr = w.settle(run)
				if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Manifest.Version != 2 || pr.Run.Manifest.ValidatedVersion != 2 {
					t.Fatalf("run %s %s, manifest %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Run.Manifest)
				}
				if ws := w.c.HostWaits(run, pr); len(ws) != 0 {
					t.Fatalf("waits left: %+v", ws)
				}
			})
		}
	}
}

// A ready task starts only once the run's latest integration is validated.
// Until then it is shown waiting for that (run scope, integration_pending),
// not for what kept it when starts were last looked at: here the run's one
// worker, which is free again by then (B12 F57). The same holds while the
// integration's validation waits for the host; the wait then says for what.
func TestAReadyTaskIsShownWaitingForTheIntegration(t *testing.T) {
	for _, atHost := range []bool{false, true} {
		name := "the validation runs"
		if atHost {
			name = "the validation waits for the host"
		}
		t.Run(name, func(t *testing.T) {
			// The integration has its own profile: a candidate's result would
			// be reused for it, and nothing would wait (F34).
			chk := newGate(t)
			chk.open()
			wide := chk.profile
			wide.ID = "wide"
			w := newWorld(t, 0, nil)
			w.async = true
			told := 0
			var mu sync.Mutex
			w.waitsChanged = func(string) { mu.Lock(); told++; mu.Unlock() }
			g := &runLevelGate{resource: engine.ResourceMemory, free: 2}
			if atHost {
				g.reason = "host_memory" // after the two baselines
			}
			w.host = g
			pw := newPollingWorker(w.worker, map[string]int{"T01": 1 << 30})
			w.workerPort = pw
			w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"wide": wide})
			for _, id := range []string{"T01", "T02"} {
				w.worker.scripts[id] = done(writes(map[string]string{"src/" + id + ".txt": "3+3=6\n"}))
			}
			p := w.plan(task("T01", "add", "src/T01.txt"), task("T02", "add", "src/T02.txt"))
			p.Integration.IntegrationProfileID, p.Integration.FinalProfileID = "wide", "wide"
			p.Limits.MaxParallelWorkers = 1
			run := w.start(p)

			var pr fact.Projection
			t02 := func() []engine.HostWait {
				var out []engine.HostWait
				for _, x := range w.c.HostWaits(run, pr) {
					if x.TaskID == "T02" {
						out = append(out, x)
					}
				}
				return out
			}
			eventually(t, "T02 waits for the run's one worker", func() bool {
				pr = w.steps(run)
				ws := t02()
				return len(ws) == 1 && ws[0].Reason == "worker_capacity"
			})
			since := t02()[0].Since
			mu.Lock()
			before := told
			mu.Unlock()

			// T01's turn ends; its integration's checks are held, or not
			// admitted.
			if !atHost {
				chk.shut()
			}
			pw.pmu.Lock()
			pw.polls["T01"] = 0
			for k := range pw.left {
				pw.left[k] = 0
			}
			pw.pmu.Unlock()
			eventually(t, "T01 is integrated and not validated", func() bool {
				pr = w.steps(run)
				return pr.Task("T01").State == fact.StateIntegrated && pr.Run.Manifest.ValidatedVersion == 0
			})
			for i := 0; i < 3; i++ {
				pr = w.steps(run)
			}
			want := ""
			if atHost {
				want = engine.ResourceMemory
			}
			ws := t02()
			if pr.Task("T02").State != fact.StateReady || len(ws) != 1 || ws[0].Kind != engine.WorkStart || ws[0].Scope != engine.WaitScopeRun ||
				ws[0].Reason != engine.ReasonIntegrationPending || ws[0].Resource != want || !ws[0].Since.Equal(since) {
				t.Fatalf("T02 is %s and waits %+v (waiting since %s)", pr.Task("T02").State, ws, since)
			}
			mu.Lock()
			after := told
			mu.Unlock()
			if after == before {
				t.Fatal("the host was not told that the wait changed")
			}

			// The integration is validated: T02 starts and no wait is left.
			g.shut("")
			if !atHost {
				chk.open()
			}
			if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Manifest.ValidatedVersion != 2 || len(w.c.HostWaits(run, pr)) != 0 {
				t.Fatalf("run %s %s, manifest %+v, waits %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Run.Manifest, w.c.HostWaits(run, pr))
			}
		})
	}
}
