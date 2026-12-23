package engine

import (
	"context"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/quota"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
	"github.com/aoagents/agent-orchestrator/managedrun/router"
	"github.com/aoagents/agent-orchestrator/managedrun/sched"
)

// Modes of an Assignment.
const (
	AssignShadow    = fact.AssignShadow
	AssignQuotaPace = fact.AssignQuotaPace
)

// Reasons a task that is ready does not start when the rule assigns the work
// (WaitScopeRun).
const (
	// WaitWorkers: every worker of the task is left out for now; Until is
	// when the first of them can be back, if that is known.
	WaitWorkers = "workers_left_out"
	// WaitUsage: the subscriptions are being read for the first time.
	WaitUsage = "usage_reading"
)

// Assignment is how the host compares the workers a task may go to, with
// what it last read of their subscriptions. It is made for one round: its
// answers are of one moment and ask nobody.
type Assignment struct {
	// Mode is AssignShadow or AssignQuotaPace.
	Mode     string
	Settings quota.Settings
	// Reading is true while the host's first reading is still under way: with
	// AssignQuotaPace a task waits for it rather than go by the plan's order
	// alone. The host bounds how long that lasts.
	Reading bool
	// Pairs are the accounts a worker binding can run on for a task of a
	// risk, in the host's order, each with why the host leaves it out and
	// what was last read. The run's own reasons (a limited subscription, the
	// reviewer, the plan's limits) are the engine's to add.
	Pairs func(binding, risk string) []quota.Pair
	// Reviewer is the account a reviewer runs on, with what was last read of
	// it (nil: nothing is known of the reviewers). It is asked when the host
	// has several reviewers and the rule assigns the work.
	Reviewer func(binding string) quota.Pair
}

// assignment is the host's comparison now, nil when it makes none.
func (c *Controller) assignment() *Assignment {
	if c.d.Assignment == nil {
		return nil
	}
	return c.d.Assignment()
}

// assigns is true when the rule's answer is where the work goes.
func (a *Assignment) assigns() bool { return a != nil && a.Mode == AssignQuotaPace }

// choose ranks the workers of a task. busy counts the tasks that work on
// each limit (fact.TaskView.LimitKey); before are the workers whose work the
// task's next worker carries on (a handoff).
func (c *Controller) choose(a *Assignment, p *plan.Plan, run fact.RunView, pt *plan.Task, busy map[string]int, before ...fact.Party) *fact.DispatchChoice {
	if a == nil {
		return nil
	}
	risk := pt.Risk
	if risk == "" {
		risk = plan.RiskMedium
	}
	var pairs []quota.Pair
	for _, b := range p.Workers(pt) {
		ps := a.Pairs(b, risk)
		if len(ps) == 0 {
			ps = []quota.Pair{{Binding: b}} // nothing is known of it
		}
		most := p.Providers.MaxConcurrentPerAccount[b]
		noReviewer := pt.NeedsDifferentProvider() && !plan.Reviewable(append(vendorsOf(before), c.vendor(b)), c.reviewerVendors())
		for _, q := range ps {
			// A limit is known by its key, or, for an attempt that was given
			// no account, by the binding's name.
			working := busy[b]
			if q.Key != "" {
				working += busy[q.Key]
			}
			limit, limited := limitOf(run, q.Key, b)
			switch {
			case q.Excluded != "":
			case run.CannotUse(b, q.Account):
				q.Excluded = quota.ExcludedStartFailed
			case limited:
				q.Excluded = quota.ExcludedQuota
				if at, ok := run.BreakerResetAt[limit]; ok {
					q.BackAt = &at
				}
			case noReviewer:
				q.Excluded = quota.ExcludedReviewer
			case most > 0 && working >= most:
				q.Excluded = quota.ExcludedCapacity
			}
			pairs = append(pairs, q)
		}
	}
	return &fact.DispatchChoice{Mode: a.Mode, Ranking: quota.Rank(pairs, pt.Role.Fit, a.Settings, c.now())}
}

// limitOf is the name under which one of keys is limited in the run.
func limitOf(run fact.RunView, keys ...string) (string, bool) {
	for _, k := range keys {
		if k != "" && run.Breakers[k] == fact.BreakerLimited {
			return k, true
		}
	}
	return "", false
}

// busyLimits counts the tasks that work on each limit.
func busyLimits(proj fact.Projection) map[string]int {
	busy := map[string]int{}
	for i := range proj.Tasks {
		if t := &proj.Tasks[i]; sched.Active(t.State) {
			busy[t.LimitKey()]++
		}
	}
	return busy
}

// pick assigns the tasks of one round of reservations by the rule.
type pick struct {
	c       *Controller
	st      *runState
	a       *Assignment
	busy    map[string]int
	choices map[string]*fact.DispatchChoice
	// stuck are the tasks no worker can take until the owner does something.
	stuck []string
}

// task is the scheduler's sched.Pick.
func (k *pick) task(pt *plan.Task) (binding, skip string) {
	if k.a.Reading {
		return "", WaitUsage
	}
	ch := k.c.choose(k.a, k.st.plan, k.st.proj.Run, pt, k.busy)
	k.choices[pt.ID] = ch
	if !ch.Picked {
		if needsOwner(ch.Ranking) {
			k.stuck = append(k.stuck, pt.ID)
		}
		return "", WaitWorkers
	}
	o := ch.Options[0]
	key := o.Key
	if key == "" {
		key = o.Binding
	}
	k.busy[key]++
	return o.Binding, ""
}

// needsOwner is true for a task whose model failed to start somewhere while
// nothing that leaves its other workers out ends by itself: waiting does not
// help, and the owner has to know.
func needsOwner(r quota.Ranking) bool {
	failed := false
	for _, o := range r.Options {
		if quota.Passes(o.Excluded) {
			return false
		}
		failed = failed || o.Excluded == quota.ExcludedStartFailed
	}
	return failed
}

// leftOut lists the options and why each is left out, for a person. The
// accounts are not named: a remote caller reads the hold too, and
// RunView.Unusable has them.
func leftOut(r quota.Ranking, unusable []fact.UnusableWorker) string {
	var out []string
	for _, o := range r.Options {
		s := o.Binding + ": " + o.Excluded
		for _, u := range unusable {
			if o.Excluded == quota.ExcludedStartFailed && u.Binding == o.Binding && u.Account == o.Account && u.Detail != "" {
				s += " (" + u.Detail + ")"
			}
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}

// holdStuck holds the first task of a round that no worker can take
// (needsOwner). A task without an attempt that is held starts nothing; its
// retry tries the workers again.
func (c *Controller) holdStuck(ctx context.Context, st *runState, k *pick) (bool, error) {
	id := k.stuck[0]
	_, err := c.record(ctx, st.runID, fact.HoldRaised, id, "", "", fact.HoldRaisedPayload{
		Reason: fact.HoldNoWorker + ": a model could not be used", Detail: leftOut(k.choices[id].Ranking, st.proj.Run.Unusable), Class: string(router.FInfra)})
	return true, err
}

// unusableModel releases the reservation of an attempt that could not start
// because of its model, so the task goes to its next worker (B23): the
// attempt did nothing, and no repair is charged for it. ok is false when the
// rule did not assign the attempt: then the failure is handled as without it.
func (c *Controller) unusableModel(ctx context.Context, st *runState, tv *fact.TaskView, detail string) (ok bool, err error) {
	if tv.Choice == nil || tv.Choice.Mode != AssignQuotaPace {
		return false, nil
	}
	const most = 500
	if r := []rune(strings.TrimSpace(detail)); len(r) > most {
		detail = string(r[:most]) + "…"
	}
	_, err = c.record(ctx, st.runID, fact.ReservationReleased, tv.ID, tv.Attempt, "", fact.ReservationReleasedPayload{
		AttemptID: tv.Attempt, Reason: "the model of " + tv.Binding + " cannot be used",
		Unusable: &fact.UnusableWorker{Binding: tv.Binding, Account: tv.Account, Detail: strings.TrimSpace(detail)}})
	return true, err
}

// refusedFirstTurn handles a first turn that ended because the provider does
// not let the account use the model. It counts only when the work tree is as
// the attempt got it: work that was done is never dropped.
func (c *Controller) refusedFirstTurn(ctx context.Context, st *runState, tv *fact.TaskView, out WorkerOutcome) (bool, error) {
	if tv.TurnRequest != "start:"+tv.Attempt || review.CheckIntegrity(ctx, c.d.Git, tv.Workspace, tv.BaseSHA) != nil {
		return false, ctx.Err()
	}
	ok, err := c.unusableModel(ctx, st, tv, out.Summary)
	if !ok || err != nil {
		return ok, err
	}
	delete(c.turns, tv.Attempt)
	if as, can := c.d.Worker.(AgentStopper); can {
		// Its session is not used again. The cleanup of the run removes it;
		// until then no idle agent of it needs to run. Not stopping it
		// changes nothing for the task.
		_ = within(ctx, turnStopWait, func(ctx context.Context) error { _, err := as.StopAgent(ctx, tv.Attempt); return err })
	}
	return true, nil
}

// TaskChoice is where the rule would send a task that has not started.
type TaskChoice struct {
	TaskID string              `json:"task_id"`
	Choice fact.DispatchChoice `json:"choice"`
}

// Choices returns where the rule would send the run's tasks that wait to
// start, were they started now, in plan order: an observation, not a fact. It
// is what the owner sees before approving a plan: of a plan version proposed
// for the run, it is that version's. Empty when the host makes no comparison
// or nothing waits, and for a draft: its plan cannot be approved as it is.
func (c *Controller) Choices(ctx context.Context, runID string) ([]TaskChoice, error) {
	out := []TaskChoice{}
	a := c.assignment()
	if a == nil {
		return out, nil
	}
	st, err := c.load(ctx, runID)
	if err != nil {
		return nil, err
	}
	p := st.plan
	if st.next != nil {
		p = st.next
	}
	if p == nil || startsNothing(st.proj.Run.Phase) {
		return out, nil
	}
	busy := busyLimits(st.proj)
	for i := range p.Tasks {
		pt := &p.Tasks[i]
		if tv := st.proj.Task(pt.ID); tv != nil && !waitsToStart(tv) {
			continue
		}
		out = append(out, TaskChoice{TaskID: pt.ID, Choice: *c.choose(a, p, st.proj.Run, pt, busy)})
	}
	return out, nil
}

// startsNothing is true for a run that starts no task as it is: one that
// ended, and a draft, whose plan cannot be approved before it is corrected.
func startsNothing(phase string) bool {
	switch phase {
	case fact.PhaseApplied, fact.PhaseCancelled, fact.PhaseDraft:
		return true
	}
	return false
}

// waitsToStart is true for a task whose next step is a new attempt.
func waitsToStart(tv *fact.TaskView) bool {
	if tv.Abandoned {
		return false
	}
	switch tv.State {
	case fact.StatePending, fact.StateReady, fact.StateBlocked, fact.StateStale:
		return true
	}
	return false
}

// HasWorking is true when a worker of the run works, whose task may have to
// go to another one.
func HasWorking(pr fact.Projection) bool {
	for i := range pr.Tasks {
		if t := &pr.Tasks[i]; t.TurnOpen && sched.Active(t.State) {
			return true
		}
	}
	return false
}

// HasUnreviewed is true when a task of the run is on its way to a review.
func HasUnreviewed(pr fact.Projection) bool {
	for i := range pr.Tasks {
		if t := &pr.Tasks[i]; sched.Active(t.State) && !t.ReviewOK {
			return true
		}
	}
	return false
}

// HasUnstarted is true when the run has a task that waits to start: work the
// host may have to compare workers for soon.
func HasUnstarted(pr fact.Projection) bool {
	if startsNothing(pr.Run.Phase) {
		return false
	}
	for i := range pr.Tasks {
		if waitsToStart(&pr.Tasks[i]) {
			return true
		}
	}
	return false
}
