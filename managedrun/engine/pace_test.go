package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/quota"
)

// seat is a worker on one account in a test: the limit it uses there and the
// share of its week that is left (below 0: never read).
type seat struct {
	binding, account, key string
	left                  float64
}

// pace is a host whose rule assigns the work, over the seats as they are when
// it is asked.
func pace(w *world, seats *[]seat) func() *engine.Assignment {
	return func() *engine.Assignment {
		now := w.clock()
		reset := now.Add(24 * time.Hour)
		return &engine.Assignment{Mode: engine.AssignQuotaPace,
			Settings: quota.Settings{WeeklyReserve: .10, ShortReserve: .20, SwitchMargin: .20, StaleAfter: 15 * time.Minute},
			Pairs: func(b, _ string) []quota.Pair {
				var out []quota.Pair
				for _, s := range *seats {
					if s.binding != b {
						continue
					}
					p := quota.Pair{Binding: b, Account: s.account, Key: s.key}
					if s.left >= 0 {
						p.State = &quota.State{ReadAt: now, Windows: []quota.Window{{ID: "weekly", Minutes: 7 * 24 * 60, Remaining: s.left, ResetsAt: &reset}}}
					}
					out = append(out, p)
				}
				return out
			}}
	}
}

func paced(t *testing.T, seats *[]seat) *world {
	w := newWorld(t, 0, nil)
	w.assignment = pace(w, seats)
	w.c = w.controller(w.repo.Runner)
	return w
}

// anyPlan is n independent tasks that may each go to any of the workers.
func anyPlan(w *world, n int, workers ...string) *plan.Plan {
	var tasks []plan.Task
	for i := 1; i <= n; i++ {
		id := fmt.Sprintf("T%02d", i)
		tk := task(id, "sum", "src/"+strings.ToLower(id)+".txt")
		tk.Role = plan.Role{AllowedBindings: workers, Fit: plan.FitAny}
		tasks = append(tasks, tk)
		w.worker.scripts[id] = done(writes(map[string]string{"src/" + strings.ToLower(id) + ".txt": "2+2=4\n"}))
	}
	p := w.plan(tasks...)
	p.Providers.AllowedBindings = append(append([]string{}, workers...), "review-cli")
	return p
}

func reserved(t *testing.T, w *world, run string) []fact.DispatchReservedPayload {
	var out []fact.DispatchReservedPayload
	for _, f := range w.factsOf(run, fact.DispatchReserved) {
		out = append(out, payload[fact.DispatchReservedPayload](t, f))
	}
	return out
}

// startWait is the wait of a task that is ready and does not start.
func startWait(t *testing.T, w *world, run, id string) *engine.HostWait {
	pr, err := w.c.Projection(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	for _, hw := range w.c.HostWaits(run, pr) {
		if hw.TaskID == id && hw.Kind == engine.WorkStart {
			return &hw
		}
	}
	return nil
}

// T-AQ13, T-AQ15: the task goes where the rule sends it, on the account it
// names, the session is told that account in every turn, and the choice is
// read back after a restart, whatever the host reads by then.
func TestE2EPaceSendsTheTaskWhereTheRuleSays(t *testing.T) {
	seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .3}, {"worker-b", "acc-2", "two/acc-2", .5}, {"worker-b", "acc-3", "two/acc-3", .9}}
	w := paced(t, &seats)
	p := anyPlan(w, 1, "worker-cli", "worker-b")
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			return engine.WorkerOutcome{Status: fact.ReportNone, DurationMS: 1000}
		}
		return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
	}
	run := w.start(p)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s) %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	res := reserved(t, w, run)
	if len(res) != 1 || res[0].Binding != "worker-b" || res[0].Account != "acc-3" || res[0].QuotaKey != "two/acc-3" ||
		said(res[0].Choice) != "quota_pace any: worker-b=6.30 worker-b=3.50 worker-cli=2.10" {
		t.Fatalf("reserved %+v, %s", res, said(res[0].Choice))
	}
	sends := w.worker.sends("T01")
	if len(sends) != 2 {
		t.Fatalf("%d turns", len(sends))
	}
	for _, s := range sends {
		if s.Binding != "worker-b" || s.Account != "acc-3" {
			t.Fatalf("turn %s on %s, %s", s.Kind, s.Binding, s.Account)
		}
	}
	before := pr.Task("T01")
	seats = []seat{{"worker-cli", "acc-1", "one/acc-1", 1}}
	w.c = w.controller(w.repo.Runner)
	after, _ := w.c.Projection(ctx, run)
	if tv := after.Task("T01"); tv.Account != "acc-3" || tv.LimitKey() != "two/acc-3" || !reflect.DeepEqual(tv.Choice, before.Choice) {
		t.Fatalf("after a restart %+v", tv)
	}
}

// T-AQ12 for the facts: a shadow comparison names no account in the
// reservation, and its breaker stays the binding's.
func TestE2EShadowNamesNoAccount(t *testing.T) {
	seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .3}, {"worker-b", "acc-2", "two/acc-2", .9}}
	w := newWorld(t, 0, nil)
	a := pace(w, &seats)
	w.assignment = func() *engine.Assignment { as := a(); as.Mode = engine.AssignShadow; return as }
	w.c = w.controller(w.repo.Runner)
	p := anyPlan(w, 1, "worker-cli", "worker-b")
	w.worker.scripts["T01"] = quotaThenDone(2, noReset)
	run := w.start(p)
	pr := w.settle(run)
	if res := reserved(t, w, run); res[0].Binding != "worker-cli" || res[0].Account != "" || res[0].QuotaKey != "" {
		t.Fatalf("reserved %+v", res[0])
	}
	if s := w.worker.sends("T01"); s[0].Account != "" || s[1].Account != "" {
		t.Fatalf("sends %+v", s)
	}
	want := map[string]string{"worker-cli": fact.BreakerLimited, "worker-b": fact.BreakerLimited}
	if !reflect.DeepEqual(pr.Run.Breakers, want) {
		t.Fatalf("breakers %v", pr.Run.Breakers)
	}
}

// T-AQ14: a limit belongs to the subscription, not to the worker. Two models
// of one subscription stop together; a model of the same company with a limit
// of its own goes on.
func TestE2EPaceLimitIsTheSubscriptions(t *testing.T) {
	seats := []seat{{"worker-cli", "acc", "agy/acc/a", .9}, {"worker-b", "acc", "agy/acc/a", .9}, {"worker-c", "acc", "agy/acc/b", .3}}
	w := paced(t, &seats)
	w.vendors["worker-c"] = "maker-c"
	p := anyPlan(w, 2, "worker-cli", "worker-b", "worker-c")
	p.Limits.MaxParallelWorkers = 1
	reset := w.clock().Add(6 * time.Hour)
	inner := w.worker.scripts["T01"]
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			return engine.WorkerOutcome{Status: fact.ReportBlocked, Signal: "quota", ResetAt: &reset, DurationMS: 1000}
		}
		return inner(turn, req)
	}
	run := w.start(p)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s) %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	if !reflect.DeepEqual(pr.Run.Breakers, map[string]string{"agy/acc/a": fact.BreakerLimited}) || !pr.Run.BreakerResetAt["agy/acc/a"].Equal(reset) {
		t.Fatalf("breakers %v %v", pr.Run.Breakers, pr.Run.BreakerResetAt)
	}
	// The handoff goes past the other model of the limited subscription.
	rs := routes(w, run, "T01")
	if len(rs) != 1 || rs[0].Action != fact.ActHandoff || rs[0].Target != "worker-c" || rs[0].TargetAccount != "acc" || rs[0].TargetQuotaKey != "agy/acc/b" {
		t.Fatalf("routes %+v", rs)
	}
	tv := pr.Task("T01")
	if tv.Binding != "worker-c" || tv.LimitKey() != "agy/acc/b" || said(tv.Choice) != "quota_pace any: worker-c=2.10 worker-cli!quota worker-b!quota" {
		t.Fatalf("T01 %s, %s, %s", tv.Binding, tv.LimitKey(), said(tv.Choice))
	}
	if got := said(pr.Task("T02").Choice); got != "quota_pace any: worker-c=2.10 worker-cli!quota worker-b!quota" {
		t.Fatalf("T02 %s", got)
	}
}

// The hand-off goes to the best of the rule's order, which may be the same
// worker on another account; a session there is told so.
func TestE2EPaceHandsOffToAnotherAccount(t *testing.T) {
	seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .9}, {"worker-cli", "acc-2", "one/acc-2", .8}, {"worker-b", "acc-3", "two/acc-3", .3}}
	w := paced(t, &seats)
	p := anyPlan(w, 1, "worker-cli", "worker-b")
	w.worker.scripts["T01"] = quotaThenDone(1, noReset)
	run := w.start(p)
	pr := w.settle(run)
	rs := routes(w, run, "T01")
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(rs) != 1 || rs[0].Target != "worker-cli" || rs[0].TargetAccount != "acc-2" {
		t.Fatalf("phase %s, routes %+v", pr.Run.Phase, rs)
	}
	sends := w.worker.sends("T01")
	if len(sends) != 2 || sends[0].Account != "acc-1" || sends[1].Account != "acc-2" || sends[1].Kind != engine.SendHandoff {
		t.Fatalf("sends %+v", sends)
	}
}

// T-AQ16: when nothing may take the task it waits, without a hold and
// without an attempt, says why and until when, and starts by itself once the
// limit has started over.
func TestE2EPaceWaitsUntilTheReset(t *testing.T) {
	seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .01}}
	w := paced(t, &seats)
	p := anyPlan(w, 1, "worker-cli")
	run := w.start(p)
	pr := w.settle(run)
	tv := pr.Task("T01")
	hw := startWait(t, w, run, "T01")
	if tv.State != fact.StateReady || len(reserved(t, w, run)) != 0 || hw == nil {
		t.Fatalf("T01 %+v, wait %+v", tv, hw)
	}
	if hw.Reason != engine.WaitWorkers || hw.Scope != engine.WaitScopeRun || hw.Until == nil || hw.Until.Sub(w.clock()) < 23*time.Hour {
		t.Fatalf("wait %+v", hw)
	}
	if n := len(w.factsOf(run, fact.HoldRaised)); n != 0 {
		t.Fatalf("%d holds", n)
	}
	seats[0].left = .8
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after the reset %s %+v", pr.Run.Phase, pr.Tasks)
	}
}

// T-AQ15: with nothing read the plan's order decides; while the very first
// reading is under way a task waits for it, and no step does.
func TestE2EPaceWithoutAReading(t *testing.T) {
	seats := []seat{{"worker-cli", "acc-1", "one/acc-1", -1}, {"worker-b", "acc-2", "two/acc-2", -1}}
	reading := true
	w := newWorld(t, 0, nil)
	a := pace(w, &seats)
	w.assignment = func() *engine.Assignment { as := a(); as.Reading = reading; return as }
	w.c = w.controller(w.repo.Runner)
	run := w.start(anyPlan(w, 1, "worker-cli", "worker-b"))
	w.settle(run)
	if hw := startWait(t, w, run, "T01"); hw == nil || hw.Reason != engine.WaitUsage || hw.Until != nil || len(reserved(t, w, run)) != 0 {
		t.Fatalf("while reading: %+v", hw)
	}
	reading = false
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Task("T01").Binding != "worker-cli" || said(pr.Task("T01").Choice) != "quota_pace any: worker-cli worker-b" {
		t.Fatalf("phase %s, %s", pr.Run.Phase, said(pr.Task("T01").Choice))
	}
}

// The plan's limit on one account counts what works on the subscription,
// whatever model it uses, and the next task goes to another one.
func TestE2EPaceCountsPerSubscription(t *testing.T) {
	seats := []seat{{"worker-cli", "acc", "one/acc", .9}, {"worker-b", "acc-2", "two/acc-2", .3}}
	w := paced(t, &seats)
	p := anyPlan(w, 2, "worker-cli", "worker-b")
	p.Providers.MaxConcurrentPerAccount = map[string]int{"worker-cli": 1}
	pr := w.settle(w.start(p))
	if a, b := pr.Task("T01"), pr.Task("T02"); a.Binding != "worker-cli" || b.Binding != "worker-b" ||
		said(b.Choice) != "quota_pace any: worker-b=2.10 worker-cli!account_capacity" {
		t.Fatalf("T01 on %s, T02 on %s: %s", a.Binding, b.Binding, said(b.Choice))
	}
}

// refusing is a worker whose sessions cannot be started with some workers'
// models: at the work tree, at the first instruction, or as the answer of
// the first turn.
type refusingTrees struct {
	engine.GitWorkspaces
	refuse map[string]bool
	err    error
}

func (r refusingTrees) Create(ctx context.Context, spec engine.WorkspaceSpec) (engine.WorkspaceInfo, error) {
	if r.refuse[spec.Binding+"@"+spec.Account] {
		return engine.WorkspaceInfo{}, fmt.Errorf("spawn: %w: no such model", r.err)
	}
	return r.GitWorkspaces.Create(ctx, spec)
}

type refusingWorker struct {
	*fakeWorker
	refuse string
}

func (r refusingWorker) Send(ctx context.Context, req engine.WorkerRequest) error {
	if req.Binding == r.refuse {
		return fmt.Errorf("send: %w: no such model", engine.ErrModelUnusable)
	}
	return r.fakeWorker.Send(ctx, req)
}

// refuseFirstTurn lets the provider answer the binding's turns with its
// refusal of the model.
func refuseFirstTurn(w *world, binding string) {
	for id, sc := range w.worker.scripts {
		w.worker.scripts[id] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
			if req.Binding == binding {
				return engine.WorkerOutcome{Status: fact.ReportNone, Signal: engine.SignalModel, Summary: "no such model", DurationMS: 1000}
			}
			return sc(turn, req)
		}
	}
}

// stoppable is a worker whose agents can be stopped; it notes which were.
type stoppable struct {
	*fakeWorker
	stopped *[]string
}

func (s stoppable) StopAgent(_ context.Context, attempt string) (bool, error) {
	*s.stopped = append(*s.stopped, attempt)
	return true, nil
}

func trees(w *world, err error, refuse ...string) refusingTrees {
	m := map[string]bool{}
	for _, b := range refuse {
		m[b] = true
	}
	return refusingTrees{engine.GitWorkspaces{Git: w.repo.Runner, Repo: w.repo.Dir, Root: filepath.Join(w.dataDir, "worktrees")}, m, err}
}

// T-AQ25: a model that cannot be used is found out at the start. The task
// goes to its next worker without a repair, the run asks that worker for
// nothing more, and the record says what the provider answered.
func TestE2EPaceGoesOnPastAModelThatCannotStart(t *testing.T) {
	cases := map[string]func(w *world){
		"no session": func(w *world) { w.workspaces = trees(w, engine.ErrModelUnusable, "worker-cli@acc-1") },
		"no first instruction": func(w *world) {
			w.workerPort = refusingWorker{w.worker, "worker-cli"}
		},
		"refused in the first turn": func(w *world) { refuseFirstTurn(w, "worker-cli") },
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .9}, {"worker-b", "acc-2", "two/acc-2", .3}}
			w := paced(t, &seats)
			p := anyPlan(w, 2, "worker-cli", "worker-b")
			p.Limits.MaxParallelWorkers = 1
			set(w)
			var stopped []string
			if w.workerPort == nil {
				w.workerPort = stoppable{w.worker, &stopped}
			}
			w.c = w.controller(w.repo.Runner)
			run := w.start(p)
			pr := w.settle(run)
			if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
				t.Fatalf("phase %s (%s) %s", pr.Run.Phase, pr.Run.WaitReason, allHolds(w, run))
			}
			rel := w.factsOf(run, fact.ReservationReleased)
			if len(rel) != 1 {
				t.Fatalf("%d releases", len(rel))
			}
			// A session that is not used again keeps no agent running.
			if want := name == "refused in the first turn"; want != (len(stopped) == 1 && stopped[0] == rel[0].AttemptID) || !want && len(stopped) > 0 {
				t.Errorf("stopped %v, released %s", stopped, rel[0].AttemptID)
			}
			u := payload[fact.ReservationReleasedPayload](t, rel[0]).Unusable
			if u == nil || u.Binding != "worker-cli" || u.Account != "acc-1" || !strings.Contains(u.Detail, "no such model") {
				t.Fatalf("released %+v", u)
			}
			for _, id := range []string{"T01", "T02"} {
				tv := pr.Task(id)
				if tv.Binding != "worker-b" || said(tv.Choice) != "quota_pace any: worker-b=2.10 worker-cli!start_failed" {
					t.Errorf("%s on %s: %s", id, tv.Binding, said(tv.Choice))
				}
				if n := len(routes(w, run, id)); n != 0 {
					t.Errorf("%s: %d routes", id, n)
				}
			}
			if n := len(reserved(t, w, run)); n != 3 {
				t.Errorf("%d reservations", n)
			}
			// The state is the same from the facts alone.
			w.c = w.controller(w.repo.Runner)
			again, _ := w.c.Projection(ctx, run)
			if !again.Run.CannotUse("worker-cli", "acc-1") || again.Run.CannotUse("worker-cli", "acc-2") {
				t.Errorf("after a restart %+v", again.Run.Unusable)
			}
			// Nothing of the refused start is left behind.
			for i := 0; i < 5; i++ {
				if _, err := w.c.Step(ctx, run); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

// A first turn that did something is never dropped, a later turn is not a
// start, and a run the rule does not assign goes on as before.
func TestE2EAModelRefusalElsewhereIsAnOrdinaryTurn(t *testing.T) {
	refused := engine.WorkerOutcome{Status: fact.ReportNone, Signal: engine.SignalModel, Summary: "no such model", DurationMS: 1000}
	seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .9}, {"worker-b", "acc-2", "two/acc-2", .3}}
	cases := map[string]struct {
		fixed  bool
		script script
	}{
		"with work in the tree": {script: func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
			if turn == 0 {
				writes(map[string]string{"src/t01.txt": "2+2=4\n"})(req)
				return refused
			}
			return done(func(engine.WorkerRequest) {})(turn, req)
		}},
		"in a later turn": {script: func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
			if turn == 0 {
				return engine.WorkerOutcome{Status: fact.ReportNone, DurationMS: 1000}
			}
			return refused
		}},
		"without the rule": {fixed: true, script: func(int, engine.WorkerRequest) engine.WorkerOutcome { return refused }},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, 0, nil)
			if !tc.fixed {
				w.assignment = pace(w, &seats)
				w.c = w.controller(w.repo.Runner)
			}
			p := anyPlan(w, 1, "worker-cli", "worker-b")
			w.worker.scripts["T01"] = tc.script
			run := w.start(p)
			pr := w.settle(run)
			if n := len(w.factsOf(run, fact.ReservationReleased)); n != 0 || pr.Task("T01").Binding != "worker-cli" {
				t.Fatalf("%d releases, on %s", n, pr.Task("T01").Binding)
			}
			for _, f := range w.factsOf(run, fact.CompletionReported) {
				if s := payload[fact.CompletionReportedPayload](t, f).Signal; s != "" {
					t.Fatalf("signal %q", s)
				}
			}
			if len(routes(w, run, "T01")) == 0 && name != "with work in the tree" {
				t.Fatal("the turn was not judged as one without a report")
			}
		})
	}
	// A session that fails for another reason holds the task as before.
	w := paced(t, &seats)
	w.workspaces = trees(w, errors.New("disk full"), "worker-cli@acc-1")
	w.c = w.controller(w.repo.Runner)
	run := w.start(anyPlan(w, 1, "worker-cli", "worker-b"))
	if tv := w.settle(run).Task("T01"); tv.State != fact.StateHeld || !strings.Contains(tv.HoldReason, "work tree could not be created") {
		t.Fatalf("another failure: %+v", tv)
	}
}

// With every model refused the owner is told, with each reason; a retry
// tries them again. While one is only out for now, the task waits for it.
func TestE2EPaceTellsTheOwnerWhenNoModelIsLeft(t *testing.T) {
	seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .9}, {"worker-b", "acc-2", "two/acc-2", .3}}
	w := paced(t, &seats)
	w.workspaces = trees(w, engine.ErrModelUnusable, "worker-cli@acc-1", "worker-b@acc-2")
	w.c = w.controller(w.repo.Runner)
	run := w.start(anyPlan(w, 1, "worker-cli", "worker-b"))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if tv.State != fact.StateHeld || !strings.HasPrefix(tv.HoldReason, fact.HoldNoWorker) {
		t.Fatalf("T01 %+v, phase %s", tv, pr.Run.Phase)
	}
	h := payload[fact.HoldRaisedPayload](t, w.factsOf(run, fact.HoldRaised)[0])
	for _, want := range []string{"worker-cli: start_failed (", "worker-b: start_failed (", "no such model"} {
		if !strings.Contains(h.Detail, want) {
			t.Fatalf("detail %q lacks %q", h.Detail, want)
		}
	}
	w.workspaces = trees(w, engine.ErrModelUnusable, "worker-cli@acc-1")
	w.c = w.controller(w.repo.Runner)
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "again", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Task("T01").Binding != "worker-b" {
		t.Fatalf("after the retry %s, %+v", pr.Run.Phase, pr.Task("T01"))
	}

	low := []seat{{"worker-cli", "acc-1", "one/acc-1", .9}, {"worker-b", "acc-2", "two/acc-2", .01}}
	w = paced(t, &low)
	p := anyPlan(w, 1, "worker-cli", "worker-b")
	refuseFirstTurn(w, "worker-cli")
	run = w.start(p)
	pr = w.settle(run)
	if tv := pr.Task("T01"); tv.TurnOpen || tv.TurnRequest != "" || tv.Attempt != "" {
		t.Fatalf("the refused attempt is still there: %+v", tv)
	}
	if hw := startWait(t, w, run, "T01"); pr.Task("T01").State != fact.StateReady || hw == nil || hw.Reason != engine.WaitWorkers || hw.Until == nil {
		t.Fatalf("one worker is only low: %+v, %+v", pr.Task("T01"), hw)
	}
}

// T-AQ17 with the rule: a task whose review must come from another company
// needs one worker that fits, not the first one, and never goes to one that
// does not.
func TestE2EPaceKeepsTheReviewIndependent(t *testing.T) {
	seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .9}, {"worker-b", "acc-2", "two/acc-2", .3}}
	w := paced(t, &seats)
	w.vendors["worker-cli"] = w.vendors["review-cli"]
	p := anyPlan(w, 1, "worker-cli", "worker-b")
	p.Tasks[0].Review.ProviderMustDiffer = true
	pr := w.settle(w.start(p))
	if tv := pr.Task("T01"); tv.Binding != "worker-b" || said(tv.Choice) != "quota_pace any: worker-b=2.10 worker-cli!reviewer" {
		t.Fatalf("on %s: %s", tv.Binding, said(tv.Choice))
	}
	report := func(rule bool, workers ...string) plan.Report {
		w := newWorld(t, 0, nil)
		w.vendors["worker-cli"] = w.vendors["review-cli"]
		if rule {
			w.assignment = pace(w, &seats)
		}
		w.c = w.controller(w.repo.Runner)
		p := anyPlan(w, 1, workers...)
		p.Tasks[0].Review.ProviderMustDiffer = true
		raw, _ := json.Marshal(p)
		_, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	if rep := report(true, "worker-cli"); rep.Approvable() {
		t.Fatal("a plan with no worker of another company was accepted")
	}
	if rep := report(true, "worker-cli", "worker-b"); !rep.Approvable() {
		t.Fatalf("one worker fits: %+v", rep.Errors)
	}
	if rep := report(false, "worker-cli", "worker-b"); rep.Approvable() {
		t.Fatal("without the rule the first worker gets the work, and it is the reviewer's company")
	}
}

// The limit of a subscription the rule chose is closed by its own name: by
// itself after the reset, and by the owner's retry.
func TestE2EPaceLimitEnds(t *testing.T) {
	for _, owner := range []bool{false, true} {
		seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .9}}
		w := paced(t, &seats)
		p := anyPlan(w, 1, "worker-cli")
		var at time.Time
		w.worker.scripts["T01"] = quotaThenDone(1, func() *time.Time {
			if owner {
				return nil
			}
			at = w.clock().Add(10 * time.Minute)
			return &at
		})
		run := w.start(p)
		if tv := w.settle(run).Task("T01"); tv.HoldReason != fact.ActWaitQuota {
			t.Fatalf("T01 %+v", tv)
		}
		if owner {
			if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "r", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); err != nil {
				t.Fatal(err)
			}
		} else {
			for !w.clock().After(at) {
			}
		}
		pr := w.settle(run)
		if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Breakers["one/acc-1"] != fact.BreakerNormal || len(pr.Run.Breakers) != 1 {
			t.Fatalf("owner %v: %s %v", owner, pr.Run.Phase, pr.Run.Breakers)
		}
	}
}
