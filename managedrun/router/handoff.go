package router

import (
	"fmt"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// Binding is a CLI binding that could take over a task.
type Binding struct {
	Name string `json:"name"`
	// Account and QuotaKey are the account it would run on and the limit it
	// would use there, when the host chooses them; empty: its default ones.
	Account  string `json:"account,omitempty"`
	QuotaKey string `json:"quota_key,omitempty"`
	Ready    bool   `json:"ready"`
	// Why is why it is not ready, when the host says.
	Why string `json:"why,omitempty"`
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
	CurrentAccount    string        `json:"current_account,omitempty"`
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
	Action string `json:"action"`
	Target string `json:"target,omitempty"`
	// TargetAccount and TargetQuotaKey are the target's Account and QuotaKey.
	TargetAccount  string   `json:"target_account,omitempty"`
	TargetQuotaKey string   `json:"target_quota_key,omitempty"`
	Reasons        []string `json:"reasons"`
}

// DecideHandoff decides what to do when a provider limit is hit. The
// alternatives are tried in their order: the plan's, or the host's rule's.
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
			case b.Name == in.Current && b.Account == in.CurrentAccount:
				continue
			case !b.Ready:
				if b.Why != "" {
					d.Reasons = append(d.Reasons, b.Name+" is left out ("+b.Why+")")
				}
				continue
			case b.Paid:
				d.Reasons = append(d.Reasons, b.Name+" bills a paid API (excluded)")
				continue
			case in.RequireDifferentReviewer && !plan.DifferentProvider(b.Vendor, in.ReviewerVendor):
				d.Reasons = append(d.Reasons, b.Name+" is not known to be of another provider than the reviewer "+in.Reviewer+" (independence)")
				continue
			}
			d.Action, d.Target, d.TargetAccount, d.TargetQuotaKey = fact.ActHandoff, b.Name, b.Account, b.QuotaKey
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
