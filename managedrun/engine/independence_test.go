package engine_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// sameMaker gives worker-b the reviewer's company under another name, as
// "worker-claude" and "review-claude" are.
func sameMaker(w *world) {
	w.vendors = map[string]string{"worker-cli": "openai", "worker-b": "anthropic", "review-cli": "anthropic"}
	w.c = w.controller(w.repo.Runner)
}

func independenceOf(t *testing.T, w *world, run string) string {
	t.Helper()
	got := packageOf(t, w, run).Risk.ReviewIndependence
	if len(got) != 1 {
		t.Fatalf("review independence %v", got)
	}
	return got[0]
}

// F35: the final package calls a review independent of the provider only when
// the companies differ, and names both sides.
func TestE2EPackageNamesTheReviewersProvider(t *testing.T) {
	for name, tc := range map[string]struct {
		vendors map[string]string
		want    string
	}{
		"another company":  {map[string]string{"worker-cli": "openai", "review-cli": "anthropic"}, "T01: different_provider: worker worker-cli (openai), reviewer review-cli (anthropic)"},
		"the same company": {map[string]string{"worker-cli": "anthropic", "review-cli": "anthropic"}, "T01: independent_session: worker worker-cli (anthropic), reviewer review-cli (anthropic)"},
		"unknown":          {nil, "T01: independent_session: worker worker-cli (unknown provider), reviewer review-cli (unknown provider)"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, 0, nil)
			w.vendors = tc.vendors
			w.c = w.controller(w.repo.Runner)
			w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
			run := w.start(w.plan(task("T01", "one", "src/t01.txt")))
			if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
				t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
			}
			if got := independenceOf(t, w, run); got != tc.want {
				t.Fatalf("package says %q, want %q", got, tc.want)
			}
			// The package is about the review that was made: one rebuilt
			// under other settings (the target moved) says the same.
			w.vendors = map[string]string{"worker-cli": "x", "review-cli": "y"}
			w.c = w.controller(w.repo.Runner)
			w.repo.Write("NOTES.md", "mine\n")
			w.repo.Commit("the owner's own commit")
			if err := w.approveApply(run, "A1"); err != nil {
				t.Fatal(err)
			}
			if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || w.rebasedVersions(run) != 1 {
				t.Fatalf("not rebuilt: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
			}
			if got := independenceOf(t, w, run); got != tc.want {
				t.Fatalf("rebuilt package says %q, want %q", got, tc.want)
			}
		})
	}
}

// F35: a task whose review must come from another provider is not handed to a
// binding of the reviewer's company, whatever its name; without that demand it
// is, and the package says that one of its workers is the reviewer's company.
func TestE2EHandoffKeepsTheReviewIndependent(t *testing.T) {
	for _, must := range []bool{true, false} {
		w := newWorld(t, 0, nil)
		sameMaker(w)
		w.worker.scripts["T01"] = quotaThenDone(1, noReset)
		p := handoffPlan(w)
		p.Tasks[0].Review.ProviderMustDiffer = must
		run := w.start(p)
		pr := w.settle(run)
		tv := pr.Task("T01")
		if must {
			if tv.State != fact.StateHeld || tv.HoldReason != fact.ActWaitQuota || tv.Binding != "worker-cli" || len(w.worker.sends("T01")) != 1 {
				t.Fatalf("handed off to the reviewer's company: %+v", tv)
			}
			continue
		}
		if tv.Binding != "worker-b" || pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
			t.Fatalf("phase %s, task %+v", pr.Run.Phase, tv)
		}
		want := "T01: independent_session: worker worker-cli (openai), worker worker-b (anthropic), reviewer review-cli (anthropic)"
		if got := independenceOf(t, w, run); got != want {
			t.Fatalf("package says %q, want %q", got, want)
		}
	}
}

// F35: a plan that asks for another provider is refused when the host has
// none, by the policy as by the flag.
func TestE2EPlanNeedsAReviewerOfAnotherProvider(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.vendors = map[string]string{"worker-cli": "anthropic", "review-cli": "anthropic"}
	w.c = w.controller(w.repo.Runner)
	p := w.plan(task("T01", "one", "src/t01.txt"))
	p.Tasks[0].Review.Policy = plan.ReviewDifferentProvider
	raw, _ := json.Marshal(p)
	_, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	if err != nil || rep.Approvable() || !rep.Has(plan.CodeReviewPolicy) {
		t.Fatalf("err %v, report %+v", err, rep)
	}
}

// F35: a plan approved while the reviewer was of another provider reaches its
// review under settings where it is not. The candidate is held, no reviewer
// runs, and a retry under good settings asks for the review alone.
func TestE2EReviewWaitsForAReviewerOfAnotherProvider(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	p := w.plan(task("T01", "one", "src/t01.txt"))
	p.Tasks[0].Review.ProviderMustDiffer = true
	run := w.start(p)
	good := w.vendors
	w.vendors = map[string]string{"worker-cli": "anthropic", "review-cli": "anthropic"}
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	tv := pr.Task("T01")
	if tv.State != fact.StateHeld || !strings.HasPrefix(tv.HoldReason, fact.HoldReviewer) || len(w.reviewer.calls) != 0 {
		t.Fatalf("task %+v, %d reviews", tv, len(w.reviewer.calls))
	}
	hold := payload[fact.HoldRaisedPayload](t, w.factsOf(run, fact.HoldRaised)[0])
	if hold.Detail != "worker worker-cli (anthropic), reviewer review-cli (anthropic)" {
		t.Fatalf("hold %+v", hold)
	}
	// Retried under the same settings it is held again, without a new turn.
	retry := func(id string) {
		t.Helper()
		if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: id, RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); err != nil {
			t.Fatal(err)
		}
	}
	retry("h1")
	if tv := w.settle(run).Task("T01"); tv.State != fact.StateHeld || !strings.HasPrefix(tv.HoldReason, fact.HoldReviewer) {
		t.Fatalf("after a retry: %+v", tv)
	}
	w.vendors = good
	w.c = w.controller(w.repo.Runner)
	retry("h2")
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s): %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Task("T01"))
	}
	if n, r := len(w.worker.sends("T01")), len(w.reviewer.calls); n != 1 || r != 1 {
		t.Fatalf("%d worker turns and %d reviews, want one of each", n, r)
	}
}

// The owner's rules on workers reach the plan check of a new run (B23): asked
// once per check, and a refused binding makes the plan not approvable.
func TestE2EOwnerRulesOnWorkersReachThePlanCheck(t *testing.T) {
	w := newWorld(t, 0, nil)
	checks := 0
	w.rules = func() *plan.WorkerRules {
		checks++
		return &plan.WorkerRules{Refuse: func(binding, risk string) string {
			if binding == "worker-cli" && risk == plan.RiskHigh {
				return "excluded by the owner"
			}
			return ""
		}}
	}
	w.c = w.controller(w.repo.Runner)
	p := w.plan(task("T01", "one", "src/t01.txt"), task("T02", "two", "src/t02.txt"))
	p.Tasks[1].Risk = plan.RiskHigh
	raw, _ := json.Marshal(p)
	_, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	if err != nil || rep.Approvable() || !rep.Has(plan.CodeProvider) || checks != 1 {
		t.Fatalf("err %v, %d checks, report %+v", err, checks, rep)
	}
}
