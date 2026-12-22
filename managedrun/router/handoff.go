package router

import (
	"fmt"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// Binding is a CLI binding that could take over a task.
type Binding struct {
	Name  string `json:"name"`
	Ready bool   `json:"ready"`
	// Paid marks a binding that bills an API; it is never a handoff target
	// (D09: no automatic switch to a paid API).
	Paid bool `json:"paid"`
	// Vendor is the company of the binding's model, "" when it is not known.
	Vendor string `json:"vendor,omitempty"`
}

// HandoffInput is what the handoff decision looks at (draft 11.3).
type HandoffInput struct {
	Class             Class         `json:"class"`
	Current           string        `json:"current"`
	ResetAt           *time.Time    `json:"reset_at,omitempty"`
	Now               time.Time     `json:"now"`
	WaitLimit         time.Duration `json:"wait_limit"`
	RotationRemaining int64         `json:"rotation_remaining"`
	HandoffRemaining  int64         `json:"handoff_remaining"`
	Alternatives      []Binding     `json:"alternatives"`
	// Reviewer is the binding that reviews this task and ReviewerVendor the
	// company of its model; with RequireDifferentReviewer the worker must not
	// move to a binding that is not known to be of another company.
	Reviewer                 string `json:"reviewer"`
	ReviewerVendor           string `json:"reviewer_vendor,omitempty"`
	RequireDifferentReviewer bool   `json:"require_different_reviewer"`
}

// HandoffDecision is wait, handoff, rotate or hold, with reasons.
type HandoffDecision struct {
	Action  string   `json:"action"`
	Target  string   `json:"target,omitempty"`
	Reasons []string `json:"reasons"`
}

// DecideHandoff decides what to do when a provider limit is hit.
func DecideHandoff(in HandoffInput) HandoffDecision {
	d := HandoffDecision{Reasons: []string{}}
	switch in.Class {
	case FContext:
		if in.RotationRemaining > 0 {
			d.Action = fact.ActRotate
			d.Reasons = append(d.Reasons, "context limit: continue in a new session of the same provider")
			return d
		}
		d.Action = fact.ActHold
		d.Reasons = append(d.Reasons, "context limit and no rotation budget left")
		return d
	case FAuth:
		d.Action = fact.ActHold
		d.Reasons = append(d.Reasons, "provider needs re-authentication")
		return d
	case FQuota:
	default:
		d.Action = fact.ActHold
		d.Reasons = append(d.Reasons, "not a provider limit")
		return d
	}
	if in.ResetAt != nil && in.ResetAt.Sub(in.Now) <= in.WaitLimit {
		d.Action = fact.ActWaitQuota
		d.Reasons = append(d.Reasons, fmt.Sprintf("limit resets in %s, within the wait limit %s", in.ResetAt.Sub(in.Now).Round(time.Minute), in.WaitLimit))
		return d
	}
	if in.HandoffRemaining > 0 {
		for _, b := range in.Alternatives {
			switch {
			case b.Name == in.Current || !b.Ready:
				continue
			case b.Paid:
				d.Reasons = append(d.Reasons, b.Name+" bills a paid API (excluded)")
				continue
			case in.RequireDifferentReviewer && !plan.DifferentProvider(b.Vendor, in.ReviewerVendor):
				d.Reasons = append(d.Reasons, b.Name+" is not known to be of another provider than the reviewer "+in.Reviewer+" (independence)")
				continue
			}
			d.Action, d.Target = fact.ActHandoff, b.Name
			d.Reasons = append(d.Reasons, "hand off to "+b.Name)
			return d
		}
	} else {
		d.Reasons = append(d.Reasons, "no handoff budget left")
	}
	if in.ResetAt != nil {
		d.Action = fact.ActWaitQuota
		d.Reasons = append(d.Reasons, "no eligible binding; wait for the reset")
		return d
	}
	d.Action = fact.ActHold
	d.Reasons = append(d.Reasons, "no eligible binding and no known reset time")
	return d
}
