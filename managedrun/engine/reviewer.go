package engine

import (
	"slices"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/quota"
)

// namedReviewers are the reviewers the owner named, none when the host was
// made without one.
func (c *Controller) namedReviewers() []string {
	return slices.DeleteFunc(slices.Clone(c.d.ReviewerOrder), func(r string) bool { return r == "" })
}

func (c *Controller) reviewerVendors() []string {
	out := make([]string, 0, len(c.d.ReviewerOrder))
	for _, r := range c.d.ReviewerOrder {
		out = append(out, c.vendor(r))
	}
	return out
}

// pickReviewer says who reviews the attempt's candidate (B23 S6, CL-180). The
// host's rule picks, not the agent that planned the work (AQ-18):
//
//   - one of another company than every worker of the attempt comes first;
//   - one that cannot review now is passed over: its CLI is not ready, it
//     failed on this candidate, or its subscription has no room;
//   - among those left the usage rule decides, or the owner's order when the
//     host does not assign work by usage;
//   - when no independent one is left, one of the workers' company reviews in
//     a session of its own, unless the task asks for another company;
//   - when nobody is left the review is asked for all the same, of the one
//     whose hindrance is the least: a reviewer never makes a task wait.
//
// With one reviewer it is that one. The caller holds the task when it is not
// independent and has to be.
func (c *Controller) pickReviewer(st *runState, pt *plan.Task, tv *fact.TaskView) fact.ReviewParties {
	workers := c.workersOf(st, tv.Attempt)
	made := func(r string) fact.ReviewParties {
		return fact.ReviewParties{Reviewer: c.reviewer(r), Workers: workers}
	}
	order := c.d.ReviewerOrder
	if len(order) == 1 {
		return made(order[0])
	}
	a := c.assignment()
	var independent, same []quota.Pair
	for _, r := range order {
		q := c.reviewerPair(a, st, tv, r)
		if made(r).Independent() {
			independent = append(independent, q)
		} else {
			same = append(same, q)
		}
	}
	groups := [][]quota.Pair{independent, same}
	if pt.NeedsDifferentProvider() {
		groups = groups[:1]
		if len(independent) == 0 {
			return made(order[0])
		}
	}

	var set quota.Settings
	if a != nil {
		set = a.Settings
	}
	out := map[string]string{} // why a reviewer cannot review now
	picked := ""
	for _, g := range groups {
		r := quota.Rank(g, quota.FitAny, set, c.now())
		for _, o := range r.Options {
			out[o.Binding] = o.Excluded
		}
		if r.Picked && picked == "" {
			picked = r.Options[0].Binding
		}
	}
	p := made(picked)
	if picked == "" {
		p = made(leastHindered(groups, out))
		p.Despite = out[p.Reviewer.Binding]
	}
	at := slices.Index(order, p.Reviewer.Binding)
	for i, r := range order {
		other := made(r)
		if i == at || i > at && (p.Independent() || !other.Independent()) {
			continue
		}
		why := out[r]
		switch {
		case p.Independent() && !other.Independent():
			why = fact.PassedSameProvider
		case why == "":
			why = fact.PassedLessLeft
		}
		p.Passed = append(p.Passed, fact.PassedReviewer{Party: c.party(r), Why: why})
	}
	return p
}

// leastHindered is who reviews when nobody is free to: one whose subscription
// is only short of room before one that failed on this candidate, and either
// before one that cannot start. out has why each cannot.
func leastHindered(groups [][]quota.Pair, out map[string]string) string {
	for _, fits := range []func(why string) bool{quota.Passes, func(why string) bool { return why == fact.PassedFailed }, func(string) bool { return true }} {
		for _, g := range groups {
			for _, q := range g {
				if fits(out[q.Binding]) {
					return q.Binding
				}
			}
		}
	}
	return ""
}

// reviewerPair is a reviewer with why it cannot review the attempt's
// candidate now, and, when the rule assigns the work, what is left of its
// subscription.
func (c *Controller) reviewerPair(a *Assignment, st *runState, tv *fact.TaskView, r string) quota.Pair {
	q := quota.Pair{Binding: r}
	if a.assigns() && a.Reviewer != nil {
		q = a.Reviewer(r)
		q.Binding = r
		if limit, limited := limitOf(st.proj.Run, q.Key); limited && q.Excluded == "" {
			q.Excluded = quota.ExcludedQuota
			if at, ok := st.proj.Run.BreakerResetAt[limit]; ok {
				q.BackAt = &at
			}
		}
	}
	switch {
	case c.d.ReviewerReady != nil && !c.d.ReviewerReady(r):
		q.Excluded = quota.ExcludedNotReady
	case failedReview(st, tv, r):
		q.Excluded = fact.PassedFailed
	}
	return q
}

// failedReview is true when a review of the attempt's candidate by r could
// not be used.
func failedReview(st *runState, tv *fact.TaskView, r string) bool {
	_, ok := st.last(fact.ReviewCompleted, func(f fact.Fact) bool {
		if f.AttemptID != tv.Attempt {
			return false
		}
		pl, _ := fact.Decode[fact.ReviewCompletedPayload](f)
		return !pl.Valid && pl.Snapshot == tv.Snapshot && pl.Parties != nil && pl.Parties.Reviewer.Binding == r
	})
	return ok
}
