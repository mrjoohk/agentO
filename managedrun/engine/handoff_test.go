package engine_test

import (
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// handoffPlan is one task that may run on worker-cli or worker-b.
func handoffPlan(w *world) *plan.Plan {
	tk := task("T01", "one", "src/t01.txt")
	tk.Role.AllowedBindings = []string{"worker-cli", "worker-b"}
	p := w.plan(tk)
	p.Providers.AllowedBindings = []string{"worker-cli", "worker-b", "review-cli"}
	return p
}

// quotaThenDone hits the subscription limit in the first n turns (with the
// reset time reset returns, nil for none) and then finishes the task.
func quotaThenDone(n int, reset func() *time.Time) script {
	return func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn < n {
			return engine.WorkerOutcome{Status: fact.ReportBlocked, Signal: "quota", ResetAt: reset(), DurationMS: 1000}
		}
		return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
	}
}

func noReset() *time.Time { return nil }

// AT15, AT16, AT52: a task that hits its subscription limit with no reset in
// sight moves to its other allowed binding and finishes there, in the same
// attempt. The route fact names the target and the reason, the handoff
// budget is spent, and the limited account stays closed for new work.
func TestE2EQuotaHandsOffToAnotherBinding(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = quotaThenDone(1, noReset)
	run := w.start(handoffPlan(w))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s): %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	rs := routes(w, run, "T01")
	if len(rs) != 1 || rs[0].Action != fact.ActHandoff || rs[0].Target != "worker-b" || rs[0].Bucket != budget.Handoff ||
		!strings.Contains(rs[0].Reason, "hand off to worker-b") || !strings.Contains(rs[0].Reason, "worker-cli") {
		t.Fatalf("routes %+v", rs)
	}
	tv := pr.Task("T01")
	if tv.Binding != "worker-b" || tv.AttemptN != 1 {
		t.Fatalf("task after the handoff: %+v", tv)
	}
	sends := w.worker.sends("T01")
	if len(sends) != 2 || sends[0].Binding != "worker-cli" || sends[0].Kind != engine.SendStart ||
		sends[1].Binding != "worker-b" || sends[1].Kind != engine.SendHandoff || sends[1].AttemptID != sends[0].AttemptID ||
		!strings.Contains(sends[1].Instruction, "인계받은 작업 이어서 진행") {
		t.Fatalf("sends %+v", sends)
	}
	if pr.Run.Breakers["worker-cli"] != fact.BreakerLimited || pr.Run.Breakers["worker-b"] == fact.BreakerLimited {
		t.Fatalf("breakers %v", pr.Run.Breakers)
	}
	// The derived state is the same after a restart (the binding is a fact).
	w.c = w.controller(w.repo.Runner)
	if again := w.settle(run); again.Task("T01").Binding != "worker-b" || again.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after restart: %+v", again.Task("T01"))
	}
}

// One handoff per task: a limit on the second binding too is waited for.
func TestE2EQuotaAfterHandoffWaits(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = quotaThenDone(2, noReset)
	run := w.start(handoffPlan(w))
	pr := w.settle(run)
	rs := routes(w, run, "T01")
	if len(rs) != 2 || rs[0].Action != fact.ActHandoff || rs[1].Action != fact.ActWaitQuota || rs[1].Target != "" {
		t.Fatalf("routes %+v", rs)
	}
	tv := pr.Task("T01")
	if tv.State != fact.StateHeld || tv.HoldReason != fact.ActWaitQuota || tv.Binding != "worker-b" {
		t.Fatalf("task %+v", tv)
	}
	if pr.Run.Breakers["worker-cli"] != fact.BreakerLimited || pr.Run.Breakers["worker-b"] != fact.BreakerLimited {
		t.Fatalf("breakers %v", pr.Run.Breakers)
	}
}

// A handoff is not taken when the reset is near, when the only other
// binding bills an API, or when it is the reviewer's and the review must
// come from another provider: the task waits as before.
func TestE2EQuotaWaitsWhenNoBindingMayTakeOver(t *testing.T) {
	cases := map[string]func(w *world, p *plan.Plan){
		"reset within the wait limit": func(w *world, _ *plan.Plan) {
			w.worker.scripts["T01"] = quotaThenDone(1, func() *time.Time { at := w.clock().Add(10 * time.Minute); return &at })
		},
		"paid binding": func(w *world, _ *plan.Plan) {
			w.paid = map[string]bool{"worker-b": true}
			w.c = w.controller(w.repo.Runner)
		},
		"binding whose CLI is not ready": func(w *world, _ *plan.Plan) {
			w.ready = func(binding string) bool { return binding != "worker-b" }
			w.c = w.controller(w.repo.Runner)
		},
		"reviewer's binding": func(_ *world, p *plan.Plan) {
			p.Tasks[0].Role.AllowedBindings = []string{"worker-cli", "review-cli"}
			p.Tasks[0].Review.ProviderMustDiffer = true
		},
		"single binding": func(_ *world, p *plan.Plan) {
			p.Tasks[0].Role.AllowedBindings = []string{"worker-cli"}
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, 0, nil)
			w.worker.scripts["T01"] = quotaThenDone(1, noReset)
			p := handoffPlan(w)
			setup(w, p)
			run := w.start(p)
			pr := w.settle(run)
			rs := routes(w, run, "T01")
			if len(rs) != 1 || rs[0].Action != fact.ActWaitQuota || rs[0].Bucket != "" || rs[0].Target != "" {
				t.Fatalf("routes %+v", rs)
			}
			if tv := pr.Task("T01"); tv.State != fact.StateHeld || tv.HoldReason != fact.ActWaitQuota || tv.Binding != "worker-cli" {
				t.Fatalf("task %+v", tv)
			}
			if sends := w.worker.sends("T01"); len(sends) != 1 {
				t.Fatalf("sends %+v", sends)
			}
		})
	}
}
