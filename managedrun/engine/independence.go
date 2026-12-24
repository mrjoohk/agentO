package engine

import (
	"context"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/router"
)

// vendor is the company of a binding's model, "" when it is not known.
func (c *Controller) vendor(binding string) string {
	if c.d.Vendor == nil {
		return ""
	}
	return c.d.Vendor(binding)
}

func (c *Controller) party(binding string) fact.Party {
	return fact.Party{Binding: binding, Vendor: c.vendor(binding)}
}

// reviewer is a reviewer that is asked now, with what it is told to run with.
func (c *Controller) reviewer(binding string) fact.Party {
	p := c.party(binding)
	if c.d.ReviewerModel != nil {
		p.ModelUse = c.d.ReviewerModel(binding)
	}
	return p
}

func vendorsOf(ps []fact.Party) []string {
	out := make([]string, 0, len(ps)+1)
	for _, p := range ps {
		out = append(out, p.Vendor)
	}
	return out
}

// workersOf are the bindings that worked on the attempt: the one it was
// reserved for and those it was handed off to. A candidate of a handed-off
// attempt holds the work of all of them.
func (c *Controller) workersOf(st *runState, attempt string) []fact.Party {
	out := []fact.Party{}
	seen := map[string]bool{"": true}
	add := func(b string) {
		if !seen[b] {
			seen[b] = true
			out = append(out, c.party(b))
		}
	}
	for _, f := range st.facts {
		if f.AttemptID != attempt {
			continue
		}
		switch f.Type {
		case fact.DispatchReserved:
			pl, _ := fact.Decode[fact.DispatchReservedPayload](f)
			add(pl.Binding)
		case fact.RouteDecided:
			if pl, _ := fact.Decode[fact.RouteDecidedPayload](f); pl.Action == fact.ActHandoff {
				add(pl.Target)
			}
		}
	}
	return out
}

// holdReviewer holds a validated candidate whose review must come from
// another provider while the host has no such reviewer (it names those it
// has). The plan check and
// the handoff keep a new plan from getting here; a plan approved before the
// check knew the providers, or under other settings, still can. The owner
// changes the reviewer and retries (the review is asked for again, not the
// worker), or restarts or abandons the task.
func (c *Controller) holdReviewer(ctx context.Context, st *runState, tv *fact.TaskView, p fact.ReviewParties) (bool, error) {
	p.Reviewer.ModelUse = fact.ModelUse{} // it does not review
	detail := p.String()
	for _, r := range c.d.ReviewerOrder {
		if r != p.Reviewer.Binding {
			detail += ", reviewer " + c.party(r).String()
		}
	}
	_, err := c.record(ctx, st.runID, fact.HoldRaised, tv.ID, tv.Attempt, "", fact.HoldRaisedPayload{
		Reason: fact.HoldReviewer + ": the review must come from another provider", Detail: detail, Class: string(router.FInfra)})
	return true, err
}
