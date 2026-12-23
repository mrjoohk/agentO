package engine_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/quota"
)

// usage is a host's comparison in which every worker has one account with
// the share given left of its week, 24 hours before the reset.
func usage(w *world, left map[string]float64) func() *engine.Assignment {
	return func() *engine.Assignment {
		now := w.clock()
		reset := now.Add(24 * time.Hour)
		return &engine.Assignment{Mode: engine.AssignShadow,
			Settings: quota.Settings{WeeklyReserve: .10, ShortReserve: .20, SwitchMargin: .20, StaleAfter: 15 * time.Minute},
			Pairs: func(b, risk string) []quota.Pair {
				if risk == "" {
					w.t.Errorf("worker %s compared without a risk", b)
				}
				share, ok := left[b]
				if !ok {
					return nil
				}
				return []quota.Pair{{Binding: b, Account: "acc-" + b, Key: b + "/all", State: &quota.State{ReadAt: now,
					Windows: []quota.Window{{ID: "weekly", Minutes: 7 * 24 * 60, Remaining: share, ResetsAt: &reset}}}}}
			}}
	}
}

// said is a choice in short.
func said(c *fact.DispatchChoice) string {
	if c == nil {
		return "nothing"
	}
	var out []string
	for _, o := range c.Options {
		s := o.Binding
		if o.Excluded != "" {
			s += "!" + o.Excluded
		} else if o.Score != nil {
			s += fmt.Sprintf("=%.2f", *o.Score)
		}
		out = append(out, s)
	}
	return c.Mode + " " + c.Fit + ": " + strings.Join(out, " ")
}

// T-AQ12: with "shadow" the task goes where it goes without it, and where
// the rule would have sent it is in the reservation. The record is read back
// after a restart as it was, whatever the host reads by then.
func TestE2EShadowRecordsWhatUsageWouldHaveChosen(t *testing.T) {
	outcome := func(on bool) (*world, string, fact.Projection) {
		w := newWorld(t, 0, nil)
		if on {
			w.assignment = usage(w, map[string]float64{"worker-cli": .3, "worker-b": .9})
			w.c = w.controller(w.repo.Runner)
		}
		w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
		p := handoffPlan(w)
		p.Tasks[0].Role.Fit = plan.FitAny
		run := w.start(p)
		return w, run, w.settle(run)
	}
	plain, run0, off := outcome(false)
	w, run, on := outcome(true)
	if off.Run.Phase != fact.PhaseAwaitingApplyApproval || on.Run.Phase != off.Run.Phase {
		t.Fatalf("phases %s, %s", off.Run.Phase, on.Run.Phase)
	}
	res0, res := plain.factsOf(run0, fact.DispatchReserved), w.factsOf(run, fact.DispatchReserved)
	if len(res0) != 1 || len(res) != 1 {
		t.Fatalf("reservations %d, %d", len(res0), len(res))
	}
	if strings.Contains(string(res0[0].Payload), "choice") {
		t.Fatalf("without a comparison: %s", res0[0].Payload)
	}
	a, b := payload[fact.DispatchReservedPayload](t, res0[0]), payload[fact.DispatchReservedPayload](t, res[0])
	if a.Binding != "worker-cli" || b.Binding != a.Binding || w.worker.sends("T01")[0].Binding != "worker-cli" {
		t.Fatalf("assigned to %s, %s", a.Binding, b.Binding)
	}
	const want = "shadow any: worker-b=6.30 worker-cli=2.10"
	if got := said(b.Choice); got != want || !b.Choice.Picked || b.Choice.Options[0].Account != "acc-worker-b" {
		t.Fatalf("recorded %q", got)
	}
	if got := said(on.Task("T01").Choice); got != want || off.Task("T01").Choice != nil {
		t.Fatalf("task view %q", got)
	}
	w.assignment = usage(w, map[string]float64{"worker-cli": 1, "worker-b": .1})
	w.c = w.controller(w.repo.Runner)
	if again, _ := w.c.Projection(ctx, run); !reflect.DeepEqual(again.Task("T01").Choice, on.Task("T01").Choice) {
		t.Fatalf("after a restart %q", said(again.Task("T01").Choice))
	}
}

// The run's own reasons: a limited subscription with its reset, a reviewer
// that would be of the worker's company, and the plan's limit on one worker.
// A worker the host says nothing of stays, last. After a handoff the record
// no longer speaks of where the task is.
func TestE2EShadowKnowsTheRun(t *testing.T) {
	w := newWorld(t, 0, nil)
	reset := w.clock().Add(5 * time.Hour)
	w.vendors["worker-c"] = w.vendors["review-cli"]
	w.assignment = usage(w, map[string]float64{"worker-cli": .9, "worker-c": .9})
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = quotaThenDone(1, func() *time.Time { return &reset })
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "2+2=4\n"}))
	p := handoffPlan(w)
	second := task("T02", "two", "src/t02.txt")
	second.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepCode}}
	second.Role = plan.Role{AllowedBindings: []string{"worker-b", "worker-cli", "worker-c"}, Fit: plan.FitAny}
	second.Review.ProviderMustDiffer = true
	p.Tasks = append(p.Tasks, second)
	p.Providers.AllowedBindings = append(p.Providers.AllowedBindings, "worker-c")
	run := w.start(p)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s) %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	res := w.factsOf(run, fact.DispatchReserved)
	if got := said(payload[fact.DispatchReservedPayload](t, res[0]).Choice); got != "shadow ordered: worker-cli=6.30 worker-b" {
		t.Errorf("T01 recorded %q", got)
	}
	if tv := pr.Task("T01"); tv.Binding != "worker-b" || tv.Choice != nil {
		t.Errorf("T01 after its handoff: %s, %q", tv.Binding, said(tv.Choice))
	}
	if got := said(pr.Task("T02").Choice); got != "shadow any: worker-b worker-cli!quota worker-c!reviewer" {
		t.Errorf("T02 recorded %q", got)
	}
}

// The plan's limit on one worker counts the tasks it already has, those
// reserved in the same round too.
func TestE2EShadowCountsBusyWorkers(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.assignment = usage(w, map[string]float64{"worker-cli": .9, "worker-b": .5})
	w.c = w.controller(w.repo.Runner)
	p := handoffPlan(w)
	second := task("T02", "two", "src/t02.txt")
	second.Role = plan.Role{AllowedBindings: []string{"worker-b", "worker-cli"}, Fit: plan.FitAny}
	p.Tasks = append(p.Tasks, second)
	p.Providers.MaxConcurrentPerAccount = map[string]int{"worker-cli": 1}
	for _, id := range []string{"T01", "T02"} {
		w.worker.scripts[id] = done(writes(map[string]string{"src/t0" + id[2:] + ".txt": "2+2=4\n"}))
	}
	pr := w.settle(w.start(p))
	if a, b := said(pr.Task("T01").Choice), said(pr.Task("T02").Choice); a != "shadow ordered: worker-cli=6.30 worker-b=3.50" || b != "shadow any: worker-b=3.50 worker-cli!account_capacity" {
		t.Fatalf("recorded %q, %q", a, b)
	}
}

// Choices tells the owner where the tasks that wait would go now: before the
// approval all of them, then those that have not started. A run that ended,
// and a host that compares nothing, have none.
func TestE2EChoicesBeforeTheApproval(t *testing.T) {
	w := newWorld(t, 0, nil)
	left := map[string]float64{"worker-cli": .3, "worker-b": .9}
	w.assignment = usage(w, left)
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	p := handoffPlan(w)
	p.Tasks[0].Role.Fit = plan.FitAny
	raw, _ := json.Marshal(p)
	run, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	if err != nil {
		t.Fatal(err)
	}
	seen := func() string {
		cs, err := w.c.Choices(ctx, run)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range cs {
			out = append(out, c.TaskID+" "+said(&c.Choice))
		}
		return strings.Join(out, "; ")
	}
	if got := seen(); got != "T01 shadow any: worker-b=6.30 worker-cli=2.10" {
		t.Fatalf("before the approval %q", got)
	}
	left["worker-cli"] = 1
	if got := seen(); got != "T01 shadow any: worker-cli=7.00 worker-b=6.30" {
		t.Fatalf("after another reading %q", got)
	}
	if n := len(w.factsOf(run, fact.DispatchReserved)); n != 0 {
		t.Fatalf("looking reserved %d tasks", n)
	}
	w.assignment = func() *engine.Assignment { return nil }
	w.c = w.controller(w.repo.Runner)
	if got := seen(); got != "" {
		t.Fatalf("switched off %q", got)
	}
	w.assignment = usage(w, left)
	w.c = w.controller(w.repo.Runner)
	pr, _ := w.c.Projection(ctx, run)
	if _, err := w.c.ApprovePlan(ctx, "owner", engine.ApprovePlanCmd{ID: "approve", RunID: run, PlanDigest: pr.Run.PlanDigest,
		RequestRevision: pr.Run.RequestRevision, OwnerPolicyVersion: pr.Run.OwnerPolicyVersion}); err != nil {
		t.Fatal(err)
	}
	w.settle(run)
	if got := seen(); got != "" {
		t.Fatalf("nothing waits any more, but %q", got)
	}
}

// A draft compares nothing: its plan cannot be approved as it is, so no
// account is to be asked for it. The plan that waits for its approval does.
func TestE2EChoicesNotOfADraft(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.assignment = usage(w, map[string]float64{"worker-cli": .3})
	w.c = w.controller(w.repo.Runner)
	run, pr := w.create(w.plan(task("T01", "add", "src/t01.txt")))
	cs, err := w.c.Choices(ctx, run)
	if err != nil || len(cs) != 1 || !engine.HasUnstarted(pr) {
		t.Fatalf("a plan that can be approved: %+v, %v, unstarted %v", cs, err, engine.HasUnstarted(pr))
	}
	// The request moves on: the plan is of the old one.
	if _, err := w.c.ReviseRequest(ctx, "owner", engine.ReviseRequestCmd{ID: "rev2", RunID: run, Revision: 2, Reason: "scope grew"}); err != nil {
		t.Fatal(err)
	}
	pr, _ = w.c.Projection(ctx, run)
	cs, err = w.c.Choices(ctx, run)
	if err != nil || len(cs) != 0 || pr.Run.Phase != fact.PhaseDraft || engine.HasUnstarted(pr) {
		t.Fatalf("a draft: phase %s, %+v, %v, unstarted %v", pr.Run.Phase, cs, err, engine.HasUnstarted(pr))
	}
}

// While a new plan version waits for the owner, the tasks compared are the
// version's: that is what the owner is asked to approve.
func TestE2EChoicesOfAProposedVersion(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.assignment = usage(w, map[string]float64{"worker-cli": .9, "worker-b": .3})
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	p := handoffPlan(w)
	run := w.start(p)
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	added := task("T02", "two", "src/t02.txt")
	added.Role = plan.Role{AllowedBindings: []string{"worker-b", "worker-cli"}, Fit: plan.FitAny}
	p.Tasks = append(p.Tasks, added)
	raw, _ := json.Marshal(p)
	if _, rep, err := w.c.ProposePlan(ctx, "owner", engine.ProposePlanCmd{ID: "version", RunID: run, Plan: raw, Requirements: reqIDs(p)}); err != nil || !rep.Approvable() {
		t.Fatalf("version: %v %+v", err, rep.Errors)
	}
	cs, err := w.c.Choices(ctx, run)
	if err != nil || len(cs) != 1 || cs[0].TaskID != "T02" || said(&cs[0].Choice) != "shadow any: worker-cli=6.30 worker-b=2.10" {
		t.Fatalf("choices of the version %+v, %v", cs, err)
	}
}
