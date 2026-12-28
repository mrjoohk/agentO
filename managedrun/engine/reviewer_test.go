package engine_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/quota"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// reviewed is a world with several reviewers. review-a is of worker-cli's
// company, review-b of worker-b's, review-c of neither.
func reviewed(t *testing.T, order ...string) *world {
	t.Helper()
	w := newWorld(t, 0, nil)
	w.vendors = map[string]string{"worker-cli": "openai", "worker-b": "anthropic", "review-a": "openai", "review-b": "anthropic", "review-c": "google"}
	w.reviewers = order
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.c = w.controller(w.repo.Runner)
	return w
}

// reviewsOf says of each review who made it and who was passed over:
// "review-b -review-a:same_provider ?quota" ("?" is Despite, "!" an unusable
// one).
func reviewsOf(t *testing.T, w *world, run string) []string {
	t.Helper()
	var out []string
	for i, f := range w.factsOf(run, fact.ReviewCompleted) {
		pl := payload[fact.ReviewCompletedPayload](t, f)
		s := pl.Parties.Reviewer.Binding
		if !pl.Valid {
			s = "!" + s
		}
		for _, p := range pl.Parties.Passed {
			s += " -" + p.Binding + ":" + p.Why
		}
		if pl.Parties.Despite != "" {
			s += " ?" + pl.Parties.Despite
		}
		if got := w.reviewer.calls[i].Binding; got != pl.Parties.Reviewer.Binding {
			t.Errorf("review %d ran on %s and is recorded as %s", i, got, pl.Parties.Reviewer.Binding)
		}
		out = append(out, s)
	}
	return out
}

func wantReviews(t *testing.T, w *world, run string, want ...string) {
	t.Helper()
	if got := reviewsOf(t, w, run); strings.Join(got, "; ") != strings.Join(want, "; ") {
		t.Fatalf("reviews %q, want %q", got, want)
	}
}

// report is the plan check's answer to p.
func (w *world) report(p *plan.Plan) plan.Report {
	w.t.Helper()
	raw, _ := json.Marshal(p)
	_, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	if err != nil {
		w.t.Fatal(err)
	}
	return rep
}

// T-AQ17: the reviewer follows the worker's company, whatever the order says,
// and the fact, the task and the final package name the one that reviewed.
func TestE2EReviewerFollowsTheWorkersCompany(t *testing.T) {
	for worker, want := range map[string]struct{ review, pkg string }{
		"worker-cli": {"review-b -review-a:same_provider", "T01: different_provider: worker worker-cli (openai), reviewer review-b (anthropic)"},
		"worker-b":   {"review-a", "T01: different_provider: worker worker-b (anthropic), reviewer review-a (openai)"},
	} {
		w := reviewed(t, "review-a", "review-b", "review-c")
		p := handoffPlan(w)
		p.Tasks[0].Role.AllowedBindings = []string{worker}
		run := w.start(p)
		pr := w.settle(run)
		if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
			t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
		}
		wantReviews(t, w, run, want.review)
		if got := independenceOf(t, w, run); got != want.pkg {
			t.Errorf("package says %q, want %q", got, want.pkg)
		}
		if r := pr.Task("T01").Review; r == nil || r.Reviewer.Binding != strings.Fields(want.review)[0] {
			t.Errorf("the task names %+v", r)
		}
	}
}

// CL-184: the fact, the task and the final package say what the reviewer was
// told to run with, and what was left to its CLI's own settings. It is said of
// the one that reviewed only, and nothing is said where the host knows nothing.
func TestE2EReviewerModelIsRecorded(t *testing.T) {
	own := fact.ModelUse{CLIDefault: true}
	for name, tc := range map[string]struct {
		use fact.ModelUse
		pkg string
	}{
		"model and effort": {fact.ModelUse{Model: "claude-sonnet-5-6", Effort: "medium"}, "review-b (anthropic, claude-sonnet-5-6, effort medium)"},
		"left to the CLI":  {own, "review-b (anthropic, model and effort: its CLI's own setting)"},
		"not known":        {fact.ModelUse{}, "review-b (anthropic)"},
	} {
		w := reviewed(t, "review-a", "review-b")
		w.models = map[string]fact.ModelUse{"review-a": own, "review-b": tc.use}
		w.c = w.controller(w.repo.Runner)
		run := w.start(handoffPlan(w))
		pr := w.settle(run)
		wantReviews(t, w, run, "review-b -review-a:same_provider")
		pl := payload[fact.ReviewCompletedPayload](t, w.factsOf(run, fact.ReviewCompleted)[0])
		if pl.Parties.Reviewer.ModelUse != tc.use || pr.Task("T01").Review.Reviewer.ModelUse != tc.use {
			t.Errorf("%s: recorded %+v, the task has %+v", name, pl.Parties.Reviewer, pr.Task("T01").Review.Reviewer)
		}
		if pl.Parties.Passed[0].ModelUse != (fact.ModelUse{}) || pl.Parties.Workers[0].ModelUse != (fact.ModelUse{}) {
			t.Errorf("%s: a model is said of somebody who did not review: %+v", name, pl.Parties)
		}
		if got := independenceOf(t, w, run); got != "T01: different_provider: worker worker-cli (openai), reviewer "+tc.pkg {
			t.Errorf("%s: package says %q", name, got)
		}
	}
}

// B12 F79: that a reviewer's session had to be asked for its result once more
// stays in the record of the review, with what it said instead.
func TestE2EReviewAskedAgainIsRecorded(t *testing.T) {
	const said = "I'm now writing up three smaller findings."
	for _, again := range []string{said, ""} {
		w := newWorld(t, 0, nil)
		w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
		w.reviewer.fn = func(int, engine.ReviewRequest) review.Result {
			return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}, AskedAgain: again}
		}
		run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
		if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
			t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
		}
		fs := w.factsOf(run, fact.ReviewCompleted)
		if len(fs) != 1 {
			t.Fatalf("%d reviews recorded", len(fs))
		}
		if pl := payload[fact.ReviewCompletedPayload](t, fs[0]); !pl.Valid || pl.AskedAgain != again || strings.Contains(string(fs[0].Payload), "asked_again") != (again != "") {
			t.Fatalf("asked again %q: %s", again, fs[0].Payload)
		}
	}
}

// Without a reviewer of another company the review is made by one of the
// worker's, in its own session, and the package says it is no more than that.
func TestE2EReviewerOfTheSameCompany(t *testing.T) {
	w := reviewed(t, "review-a", "review-x")
	p := handoffPlan(w)
	run := w.start(p)
	w.settle(run)
	wantReviews(t, w, run, "review-a")
	if got := independenceOf(t, w, run); got != "T01: independent_session: worker worker-cli (openai), reviewer review-a (openai)" {
		t.Errorf("package says %q", got)
	}
}

// A task that asks for another company needs one reviewer that fits: its plan
// is refused without, and held at its review when the settings changed.
func TestE2EReviewerOfAnotherCompanyIsMissing(t *testing.T) {
	asking := func(order ...string) (*world, *plan.Plan) {
		w := reviewed(t, order...)
		p := handoffPlan(w)
		p.Tasks[0].Review.ProviderMustDiffer = true
		return w, p
	}
	w, p := asking("review-a", "review-x")
	if rep := w.report(p); rep.Approvable() || !rep.Has(plan.CodeReviewPolicy) {
		t.Fatalf("report %+v", rep)
	}
	w, p = asking("review-a", "review-x", "review-c")
	run := w.start(p)
	// It reaches its review under other settings: it is held, the hold names
	// every reviewer, and nobody reviews.
	w.reviewers = []string{"review-a", "review-x"}
	w.models = map[string]fact.ModelUse{"review-a": {Model: "m"}, "review-x": {Model: "m"}}
	w.c = w.controller(w.repo.Runner)
	if tv := w.settle(run).Task("T01"); tv.State != fact.StateHeld || !strings.HasPrefix(tv.HoldReason, fact.HoldReviewer) || len(w.reviewer.calls) != 0 {
		t.Fatalf("task %+v", tv)
	}
	if h := payload[fact.HoldRaisedPayload](t, w.factsOf(run, fact.HoldRaised)[0]); h.Detail != "worker worker-cli (openai), reviewer review-a (openai), reviewer review-x (unknown provider)" {
		t.Fatalf("hold %+v", h)
	}
}

// A reviewer that failed on a candidate does not get it again while another
// one can: one of another company first, then one of the worker's.
func TestE2EReviewerThatFailedIsPassedOver(t *testing.T) {
	for _, tc := range []struct {
		order []string
		must  bool
		want  []string
		pkg   string
	}{
		{[]string{"review-b", "review-c", "review-a"}, false, []string{"!review-b", "review-c -review-b:failed"},
			"T01: different_provider: worker worker-cli (openai), reviewer review-c (google)"},
		{[]string{"review-a", "review-b"}, false, []string{"!review-b -review-a:same_provider", "review-a -review-b:failed"},
			"T01: independent_session: worker worker-cli (openai), reviewer review-a (openai), not review-b (anthropic): failed"},
		{[]string{"review-a", "review-b"}, true, []string{"!review-b -review-a:same_provider", "review-b -review-a:same_provider ?failed"},
			"T01: different_provider: worker worker-cli (openai), reviewer review-b (anthropic)"},
	} {
		w := reviewed(t, tc.order...)
		w.reviewer.fail = func(n int) error {
			if n == 0 {
				return errors.New("usage limit reached")
			}
			return nil
		}
		p := handoffPlan(w)
		p.Tasks[0].Review.ProviderMustDiffer = tc.must
		run := w.start(p)
		if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
			t.Fatalf("%v: phase %s (%s)", tc.order, pr.Run.Phase, pr.Run.WaitReason)
		}
		wantReviews(t, w, run, tc.want...)
		if got := independenceOf(t, w, run); got != tc.pkg {
			t.Errorf("package says %q, want %q", got, tc.pkg)
		}
	}
}

// A reviewer whose CLI cannot start is passed over; when none can, the review
// is asked for all the same.
func TestE2EReviewerWhoseCLIIsNotReady(t *testing.T) {
	for _, tc := range []struct{ down, want string }{
		{"review-b", "review-c -review-b:not_ready"},
		{"review-b review-c", "review-a -review-b:not_ready -review-c:not_ready"},
		{"review-a review-b review-c", "review-b ?not_ready"},
	} {
		w := reviewed(t, "review-b", "review-c", "review-a")
		w.reviewerReady = func(b string) bool { return !strings.Contains(tc.down, b) }
		w.c = w.controller(w.repo.Runner)
		run := w.start(handoffPlan(w))
		w.settle(run)
		wantReviews(t, w, run, tc.want)
	}
}

// reviewSeats is a host whose rule assigns the work and knows what is left of
// the reviewers' subscriptions too (left below 0: never read).
func reviewSeats(w *world, workers *[]seat, reviewers map[string]seat) func() *engine.Assignment {
	workersOnly := pace(w, workers)
	return func() *engine.Assignment {
		a := workersOnly()
		reset := w.clock().Add(24 * time.Hour)
		a.Reviewer = func(b string) quota.Pair {
			s := reviewers[b]
			p := quota.Pair{Binding: b, Account: s.account, Key: s.key}
			if s.key != "" && s.left >= 0 {
				p.State = &quota.State{ReadAt: w.clock(), Windows: []quota.Window{{ID: "weekly", Minutes: 7 * 24 * 60, Remaining: s.left, ResetsAt: &reset}}}
			}
			return p
		}
		return a
	}
}

// With the rule on, the reviewers of another company are compared by what is
// left, with the same margin for the owner's order as the workers. One with no
// room is passed over; the company comes before the usage; a reviewer that
// nobody knows anything of comes last of its group.
func TestE2EReviewerGoesByUsage(t *testing.T) {
	for name, tc := range map[string]struct {
		b, c, a float64
		must    bool
		want    string
	}{
		"much more left":          {.3, .9, .9, false, "review-c -review-b:less_left"},
		"close: the order":        {.80, .85, .9, false, "review-b"},
		"no room":                 {.01, .2, .9, false, "review-c -review-b:long_reserve"},
		"not read":                {-1, .2, .9, false, "review-c -review-b:less_left"},
		"only the company's own":  {.01, .01, .9, false, "review-a -review-b:long_reserve -review-c:long_reserve"},
		"nobody, another company": {.01, .01, .9, true, "review-b ?long_reserve"},
		"nobody at all":           {.01, .01, .01, false, "review-b ?long_reserve"},
	} {
		t.Run(name, func(t *testing.T) {
			w := reviewed(t, "review-b", "review-c", "review-a")
			seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .9}}
			w.assignment = reviewSeats(w, &seats, map[string]seat{"review-a": {left: tc.a, key: "one/x"}, "review-b": {left: tc.b, key: "two/x"}, "review-c": {left: tc.c, key: "three/x"}})
			w.c = w.controller(w.repo.Runner)
			p := anyPlan(w, 1, "worker-cli")
			p.Tasks[0].Review.ProviderMustDiffer = tc.must
			run := w.start(p)
			if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
				t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
			}
			wantReviews(t, w, run, tc.want)
		})
	}
}

// The usage decides only when it assigns the work: under "shadow" the owner's
// order does.
func TestE2EReviewerIgnoresUsageInShadow(t *testing.T) {
	w := reviewed(t, "review-b", "review-c")
	seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .9}}
	on := reviewSeats(w, &seats, map[string]seat{"review-b": {left: .1, key: "two/x"}, "review-c": {left: .9, key: "three/x"}})
	w.assignment = func() *engine.Assignment { a := on(); a.Mode = engine.AssignShadow; return a }
	w.c = w.controller(w.repo.Runner)
	run := w.start(anyPlan(w, 1, "worker-cli"))
	w.settle(run)
	wantReviews(t, w, run, "review-b")
}

// A subscription a worker of the run found used up is not asked for a review.
func TestE2EReviewerOnALimitedSubscription(t *testing.T) {
	w := reviewed(t, "review-b", "review-c")
	seats := []seat{{"worker-b", "acc-2", "two/acc-2", .9}, {"worker-cli", "acc-1", "one/acc-1", .5}}
	w.assignment = reviewSeats(w, &seats, map[string]seat{"review-b": {left: .9, key: "two/acc-2"}, "review-c": {left: .4, key: "three/x"}})
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = quotaThenDone(1, noReset)
	p := handoffPlan(w)
	p.Tasks[0].Role = plan.Role{AllowedBindings: []string{"worker-b", "worker-cli"}, Fit: plan.FitOrdered}
	run := w.start(p)
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Task("T01").Binding != "worker-cli" {
		t.Fatalf("phase %s, %+v", pr.Run.Phase, pr.Task("T01"))
	}
	wantReviews(t, w, run, "review-c -review-b:same_provider")

	// The same with a worker of its own company nowhere in the task.
	w = reviewed(t, "review-b", "review-c")
	w.vendors["worker-b"] = "maker-x"
	w.assignment = reviewSeats(w, &seats, map[string]seat{"review-b": {left: .9, key: "two/acc-2"}, "review-c": {left: .4, key: "three/x"}})
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = quotaThenDone(1, noReset)
	run = w.start(p2(w, p))
	w.settle(run)
	wantReviews(t, w, run, "review-c -review-b:quota")
}

func p2(w *world, p *plan.Plan) *plan.Plan {
	q := *p
	q.Base.ExpectedTargetSHA = w.base
	return &q
}

// A handed-off attempt holds the work of two companies. The task moves only
// where a reviewer of a third one is left when its review must come from
// another company, with the rule and without it.
func TestE2EHandoffLeavesAReviewer(t *testing.T) {
	for _, paced := range []bool{false, true} {
		for _, third := range []bool{false, true} {
			order := []string{"review-a", "review-b"}
			if third {
				order = append(order, "review-c")
			}
			w := reviewed(t, order...)
			if paced {
				seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .9}, {"worker-b", "acc-2", "two/acc-2", .9}}
				w.assignment = reviewSeats(w, &seats, nil)
				w.c = w.controller(w.repo.Runner)
			}
			w.worker.scripts["T01"] = quotaThenDone(1, noReset)
			p := handoffPlan(w)
			p.Tasks[0].Review.ProviderMustDiffer = true
			run := w.start(p)
			pr := w.settle(run)
			tv := pr.Task("T01")
			if !third {
				if tv.Binding != "worker-cli" || tv.State != fact.StateHeld || len(w.reviewer.calls) != 0 {
					t.Fatalf("paced %v: moved where nobody may review: %+v", paced, tv)
				}
				continue
			}
			if tv.Binding != "worker-b" || pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
				t.Fatalf("paced %v: phase %s, %+v", paced, pr.Run.Phase, tv)
			}
			wantReviews(t, w, run, "review-c -review-a:same_provider -review-b:same_provider")
		}
	}
}

// While a review runs the host can say who makes it.
func TestReviewActivityNamesTheReviewer(t *testing.T) {
	w := reviewed(t, "review-a", "review-b")
	h := newHeldReviewer(w.reviewer)
	w.asyncReviews, w.reviewerPort = true, h
	w.c = w.controller(w.repo.Runner)
	run := w.start(handoffPlan(w))
	eventually(t, "the review starts", func() bool {
		w.steps(run)
		return h.started() == 1
	})
	if acts := w.c.Activities(run); len(acts) != 1 || acts[0].Reviewer != "review-b" {
		t.Errorf("activities %+v", acts)
	}
	h.open()
	w.settle(run)
}

// The comparison a handoff records leaves out, with its reason, the worker
// whose company would leave nobody to review.
func TestE2EHandoffRecordsWhoNobodyCouldReview(t *testing.T) {
	w := reviewed(t, "review-a", "review-b")
	w.vendors["worker-d"] = "openai"
	seats := []seat{{"worker-cli", "acc-1", "one/acc-1", .9}, {"worker-b", "acc-2", "two/acc-2", .8}, {"worker-d", "acc-3", "one/acc-3", .3}}
	w.assignment = reviewSeats(w, &seats, nil)
	w.c = w.controller(w.repo.Runner)
	p := anyPlan(w, 1, "worker-cli", "worker-b", "worker-d")
	w.worker.scripts["T01"] = quotaThenDone(1, noReset)
	p.Tasks[0].Review.ProviderMustDiffer = true
	run := w.start(p)
	pr := w.settle(run)
	rs := routes(w, run, "T01")
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(rs) != 1 || rs[0].Target != "worker-d" || rs[0].Choice == nil {
		t.Fatalf("phase %s, routes %+v", pr.Run.Phase, rs)
	}
	why := map[string]string{}
	for _, o := range rs[0].Choice.Options {
		why[o.Binding] = o.Excluded
	}
	if rs[0].Choice.Options[0].Binding != "worker-d" || why["worker-d"] != "" || why["worker-b"] != quota.ExcludedReviewer {
		t.Fatalf("recorded %+v", rs[0].Choice.Options)
	}
	wantReviews(t, w, run, "review-b -review-a:same_provider")
}
