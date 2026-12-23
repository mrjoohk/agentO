package engine

import (
	"context"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/quota"
	"github.com/aoagents/agent-orchestrator/managedrun/sched"
)

// AssignShadow is the mode in which the plan's order assigns the work, as
// without the rule, and the rule's answer is recorded beside it (B23, AQ-11).
const AssignShadow = "shadow"

// Assignment is how the host compares the workers a task may go to, with
// what it last read of their subscriptions. It is made for one round: its
// answers are of one moment and ask nobody.
type Assignment struct {
	// Mode is AssignShadow.
	Mode     string
	Settings quota.Settings
	// Pairs are the accounts a worker binding can run on for a task of a
	// risk, in the host's order, each with why the host leaves it out and
	// what was last read. The run's own reasons (a limited subscription, the
	// reviewer, the plan's limits) are the engine's to add.
	Pairs func(binding, risk string) []quota.Pair
}

// assignment is the host's comparison now, nil when it makes none.
func (c *Controller) assignment() *Assignment {
	if c.d.Assignment == nil {
		return nil
	}
	return c.d.Assignment()
}

// workersOf are the bindings that may do a task, best first.
func workersOf(p *plan.Plan, pt *plan.Task) []string {
	if len(pt.Role.AllowedBindings) > 0 {
		return pt.Role.AllowedBindings
	}
	return p.Providers.AllowedBindings
}

// choose ranks the workers of a task. busy counts the tasks each binding
// works on.
func (c *Controller) choose(a *Assignment, p *plan.Plan, run fact.RunView, pt *plan.Task, busy map[string]int) *fact.DispatchChoice {
	if a == nil {
		return nil
	}
	risk := pt.Risk
	if risk == "" {
		risk = plan.RiskMedium
	}
	var pairs []quota.Pair
	for _, b := range workersOf(p, pt) {
		ps := a.Pairs(b, risk)
		if len(ps) == 0 {
			ps = []quota.Pair{{Binding: b}} // nothing is known of it
		}
		why := ""
		most := p.Providers.MaxConcurrentPerAccount[b]
		switch {
		case run.Breakers[b] == fact.BreakerLimited:
			why = quota.ExcludedQuota
		case pt.NeedsDifferentProvider() && !plan.DifferentProvider(c.vendor(b), c.vendor(c.d.ReviewerBinding)):
			why = quota.ExcludedReviewer
		case most > 0 && busy[b] >= most:
			why = quota.ExcludedCapacity
		}
		for _, q := range ps {
			if q.Excluded == "" && why != "" {
				q.Excluded = why
				if at, ok := run.BreakerResetAt[b]; ok && why == quota.ExcludedQuota {
					q.BackAt = &at
				}
			}
			pairs = append(pairs, q)
		}
	}
	return &fact.DispatchChoice{Mode: a.Mode, Ranking: quota.Rank(pairs, pt.Role.Fit, a.Settings, c.now())}
}

// busyBindings counts the tasks each binding works on.
func busyBindings(proj fact.Projection) map[string]int {
	busy := map[string]int{}
	for _, t := range proj.Tasks {
		if sched.Active(t.State) {
			busy[t.Binding]++
		}
	}
	return busy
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
	busy := busyBindings(st.proj)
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
