// Package router classifies failures, decides the route and budget bucket
// for each (draft 10.5, F28) and writes the deterministic repair brief sent
// to the worker (REQ-027 to REQ-030, REQ-045).
//
// Everything here is a pure function of its inputs: the same failure,
// ledger and history always give the same decision, signature and brief.
package router

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
)

// Class is a failure class.
type Class string

// Failure classes (draft 10.5).
const (
	FRegression  Class = "F-REGRESSION"
	FPreexisting Class = "F-PREEXISTING"
	FFlaky       Class = "F-FLAKY"
	FInfra       Class = "F-INFRA"
	FScope       Class = "F-SCOPE"
	FIntegrity   Class = "F-INTEGRITY"
	FReview      Class = "F-REVIEW"
	FDispute     Class = "F-DISPUTE"
	FContract    Class = "F-CONTRACT"
	FSpec        Class = "F-SPEC"
	FMerge       Class = "F-MERGE"
	FInteg       Class = "F-INTEG"
	FQuota       Class = "F-QUOTA"
	FContext     Class = "F-CONTEXT"
	FAuth        Class = "F-AUTH"
	FStall       Class = "F-STALL"
	// FBlocked: the worker stopped before it was done, for a reason that is
	// none of the others: what it says is for the owner to read (B12 F82).
	FBlocked Class = "F-BLOCKED"
	FUnknown Class = "F-UNKNOWN"
	// FReviewVoid: a review that could not be used (the reviewer failed, or
	// changed its snapshot work tree). It says nothing about the candidate.
	FReviewVoid Class = "F-REVIEW-VOID"
)

// Signal kinds.
const (
	KindGate                  = "gate"
	KindValidation            = "validation"
	KindIntegrationValidation = "integration_validation"
	KindReview                = "review"
	KindReviewInvalid         = "review_invalid"
	KindDispute               = "dispute"
	KindMerge                 = "merge"
	KindProvider              = "provider"
	KindReport                = "report"
	KindStall                 = "stall"
	KindSpec                  = "spec"
	KindContract              = "contract"
	KindUnknown               = "unknown"
)

// FindingRef is the part of a review finding the router uses.
type FindingRef struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Path     string `json:"path,omitempty"`
	Line     int    `json:"line,omitempty"`
	Claim    string `json:"claim"`
}

// Signal is a failure as the router sees it.
type Signal struct {
	Kind   string `json:"kind"`
	TaskID string `json:"task_id"`
	// Gate
	GateOutcome             string   `json:"gate_outcome,omitempty"`
	ScopeViolations         []string `json:"scope_violations,omitempty"`
	ScopeExtensionRequested bool     `json:"scope_extension_requested,omitempty"`
	// Validation (outcome and reason use the validate package words)
	ValidationOutcome string   `json:"validation_outcome,omitempty"`
	ValidationReason  string   `json:"validation_reason,omitempty"`
	FailedChecks      []string `json:"failed_checks,omitempty"`
	NewFailures       []string `json:"new_failures,omitempty"`
	Messages          []string `json:"messages,omitempty"`
	// Review
	Findings []FindingRef `json:"findings,omitempty"`
	// VoidReviews counts the reviews of this candidate that could not be
	// used, this one included.
	VoidReviews int `json:"void_reviews,omitempty"`
	// Merge
	ConflictPaths []string `json:"conflict_paths,omitempty"`
	// Provider: quota | context | auth
	Provider string `json:"provider,omitempty"`
	// Changed is true for a dispute when the worker's work tree is not the
	// reviewed candidate any more: it settled other findings along with it.
	Changed bool `json:"changed,omitempty"`
	// Report status when the worker ended without "done"
	ReportStatus string `json:"report_status,omitempty"`
	// Interrupted: its turn was cut short in its session, before any report.
	Interrupted bool `json:"interrupted,omitempty"`
	// Contract: the producer task to reopen
	Producer string `json:"producer,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// Classify maps a signal to its failure class.
func Classify(s Signal) Class {
	switch s.Kind {
	case KindGate:
		switch s.GateOutcome {
		case "blocked_secret", "fail_integrity":
			return FIntegrity
		case "fail_scope":
			return FScope
		case "fail_conflict":
			// A conflict resolution that left conflict markers (CL-104).
			return FMerge
		}
	case KindValidation:
		switch s.ValidationReason {
		case "integrity":
			return FIntegrity
		case "infra":
			return FInfra
		case "flaky":
			return FFlaky
		case "baseline_failed_no_tests":
			return FPreexisting
		case "regression", "required_failed":
			return FRegression
		}
	case KindIntegrationValidation:
		if s.ValidationReason == "infra" {
			return FInfra
		}
		return FInteg
	case KindMerge:
		return FMerge
	case KindReview:
		return FReview
	case KindReviewInvalid:
		return FReviewVoid
	case KindDispute:
		return FDispute
	case KindContract:
		return FContract
	case KindSpec:
		return FSpec
	case KindProvider:
		switch s.Provider {
		case "quota":
			return FQuota
		case "context":
			return FContext
		case "auth":
			return FAuth
		}
	case KindReport:
		if s.ScopeExtensionRequested {
			// The worker stopped before touching paths outside its scope and
			// asked for them, as the report format tells it to (B12 F8).
			return FScope
		}
		switch s.ReportStatus {
		case fact.ReportNeedsInput:
			return FSpec
		case fact.ReportNone:
			return FStall
		case fact.ReportBlocked:
			return FBlocked
		}
		return FUnknown
	case KindStall:
		return FStall
	}
	return FUnknown
}

// Decision is the router's verdict.
type Decision struct {
	Class     Class         `json:"class"`
	Action    string        `json:"action"`
	Bucket    string        `json:"bucket,omitempty"`
	Signature digest.Digest `json:"signature"`
	Escalate  bool          `json:"escalate"`
	Reason    string        `json:"reason"`
	Producer  string        `json:"producer,omitempty"`
	// Refreeze is for a re-review whose candidate is to be frozen anew
	// (fact.RouteDecidedPayload).
	Refreeze bool `json:"refreeze,omitempty"`
}

// Decide applies the routing table. history is the task's earlier routes
// (oldest first).
func Decide(s Signal, c Class, led budget.Ledger, history []fact.Route) Decision {
	sig := Signature(s, c)
	d := Decision{Class: c, Signature: sig}
	hold := func(reason string) Decision {
		d.Action, d.Bucket, d.Escalate, d.Reason = fact.ActHold, "", true, reason
		return d
	}
	sameAsLast := len(history) > 0 && history[len(history)-1].Class == string(c) && history[len(history)-1].Signature == sig
	repair := func(what string) Decision {
		if sameAsLast {
			return hold("same failure signature twice in a row")
		}
		if led.Remaining(s.TaskID, budget.Repair) <= 0 {
			return hold("repair budget exhausted")
		}
		d.Action, d.Bucket, d.Reason = fact.ActRepair, budget.Repair, what
		return d
	}
	switch c {
	case FRegression:
		return repair(regressionReason(s))
	case FReview:
		return repair(fmt.Sprintf("%d blocking review finding(s)", countBlocking(s.Findings)))
	case FScope:
		if s.ScopeExtensionRequested {
			d.Action, d.Escalate, d.Reason = fact.ActRequestScopeExtension, true, "worker asked to extend the write scope: "+strings.Join(s.ScopeViolations, ", ")
			return d
		}
		return repair("changes outside the write scope: " + strings.Join(s.ScopeViolations, ", "))
	case FInfra:
		if led.Remaining(s.TaskID, budget.InfraRetry) <= 0 {
			return hold("infrastructure retries exhausted")
		}
		d.Action, d.Bucket, d.Reason = fact.ActRetryValidation, budget.InfraRetry, "validation could not run: "+strings.Join(s.FailedChecks, ", ")
		return d
	case FFlaky:
		return hold("a required check is flaky (D15): " + strings.Join(s.FailedChecks, ", "))
	case FPreexisting:
		return hold("the baseline also fails and there are no per-test results to compare")
	case FIntegrity:
		if s.Detail != "" {
			return hold("integrity: " + s.Detail)
		}
		return hold("integrity gate")
	case FAuth:
		return hold("provider needs re-authentication")
	case FReviewVoid:
		// The same candidate is reviewed once more: a reviewer that failed
		// once is not a reason to stop the task. Twice is.
		switch {
		case s.VoidReviews > 1:
			return hold("the review of this candidate could not be used twice: " + s.Detail)
		case led.Remaining(s.TaskID, budget.Review) <= 0:
			return hold("review budget exhausted after a review that could not be used: " + s.Detail)
		}
		d.Action, d.Bucket, d.Reason = fact.ActReReview, budget.Review, "the review could not be used; the same candidate is reviewed once more: "+s.Detail
		return d
	case FDispute:
		if led.Remaining(s.TaskID, budget.Review) <= 0 {
			return hold("review budget exhausted for the dispute")
		}
		d.Action, d.Bucket, d.Reason = fact.ActReReview, budget.Review, "worker disputes a finding"
		if s.Changed {
			d.Refreeze = true
			d.Reason += " and changed files: the new candidate is validated and reviewed together with the dispute"
		}
		return d
	case FContract:
		if led.Remaining(s.Producer, budget.Reopen) <= 0 {
			return hold("producer " + s.Producer + " has no reopen budget left")
		}
		d.Action, d.Producer, d.Reason = fact.ActReopenProducer, s.Producer, "contract defect reported against "+s.Producer
		return d
	case FBlocked:
		return hold("the worker stopped before it was done and leaves it to the owner")
	case FSpec:
		d.Action, d.Escalate, d.Reason = fact.ActClarify, true, "requirement is ambiguous or conflicting"
		return d
	case FMerge:
		if s.Kind == KindGate {
			// The resolving attempt left conflict markers: it fixes them in
			// the same work tree.
			return repair("conflict markers left in " + strings.Join(s.ConflictPaths, ", "))
		}
		if led.RunRemaining(budget.Integration) <= 0 {
			return hold("integration conflict budget exhausted")
		}
		d.Action, d.Bucket, d.Reason = fact.ActResolveConflict, budget.Integration, "integration conflict in "+strings.Join(s.ConflictPaths, ", ")
		return d
	case FInteg:
		if led.Remaining(s.TaskID, budget.Repair) <= 0 {
			return hold("repair budget exhausted after integration failure")
		}
		d.Action, d.Bucket, d.Reason = fact.ActReopen, budget.Repair, "integration validation failed after this item: "+strings.Join(s.NewFailures, ", ")
		return d
	case FQuota:
		// Waiting costs no budget, so a limit that keeps coming back right
		// after each resume goes to the owner on the third time in a row.
		n := 0
		for i := len(history) - 1; i >= 0 && history[i].Class == string(FQuota); i-- {
			n++
		}
		if n >= 2 {
			return hold("subscription limit reached three times in a row")
		}
		d.Action, d.Reason = fact.ActWaitQuota, "subscription limit reached"
		return d
	case FContext:
		if led.Remaining(s.TaskID, budget.Rotation) <= 0 {
			return hold("session rotation budget exhausted")
		}
		d.Action, d.Bucket, d.Reason = fact.ActRotate, budget.Rotation, "context limit reached"
		return d
	case FStall:
		if s.Kind == KindStall {
			// The engine stopped the turn: the task's agent time is used up.
			return hold(budget.HoldReason(budget.AgentMinutes))
		}
		for _, h := range history {
			if h.Action == fact.ActRequestReport {
				return hold("worker stopped without a completion report twice")
			}
		}
		d.Action, d.Reason = fact.ActRequestReport, "worker stopped without a completion report"
		if s.Interrupted {
			d.Reason = "the worker's turn was cut short in its session"
		}
		return d
	}
	return hold("unclassified failure")
}

func regressionReason(s Signal) string {
	if len(s.NewFailures) > 0 {
		return fmt.Sprintf("%d new failing test(s)", len(s.NewFailures))
	}
	return "required check failed: " + strings.Join(s.FailedChecks, ", ")
}

func countBlocking(fs []FindingRef) int {
	n := 0
	for _, f := range fs {
		if f.Severity == "blocker" || f.Severity == "major" {
			n++
		}
	}
	return n
}

var (
	reTime  = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:?\d{2})?`)
	rePath  = regexp.MustCompile(`(?:[A-Za-z]:\\|/)(?:[^\s:"']+[\\/])+`)
	reHex0x = regexp.MustCompile(`\b0[xX][0-9a-fA-F]+\b`)
	reHex   = regexp.MustCompile(`\b[0-9a-f]{7,}\b`)
	reDigit = regexp.MustCompile(`\d+`)
)

// NormalizeMessage removes what changes between otherwise identical
// failures: times, absolute directory prefixes, hex IDs and numbers.
func NormalizeMessage(m string) string {
	m = reTime.ReplaceAllString(m, "<time>")
	m = rePath.ReplaceAllString(m, "<path>/")
	m = reHex0x.ReplaceAllString(m, "#")
	m = reHex.ReplaceAllString(m, "#")
	m = reDigit.ReplaceAllString(m, "#")
	return strings.Join(strings.Fields(m), " ")
}

func sorted(xs []string) []string {
	out := append([]string{}, xs...)
	sort.Strings(out)
	return out
}

// Signature is the failure signature: the digest of the class and the
// normalized failure facts. Two rounds with the same signature failed the
// same way.
func Signature(s Signal, c Class) digest.Digest {
	var msgs, finds []string
	for _, m := range s.Messages {
		msgs = append(msgs, NormalizeMessage(m))
	}
	for _, f := range s.Findings {
		finds = append(finds, f.Path+"|"+NormalizeMessage(f.Claim))
	}
	return digest.MustOf(map[string]any{
		"class":     string(c),
		"kind":      s.Kind,
		"checks":    sorted(s.FailedChecks),
		"tests":     sorted(s.NewFailures),
		"messages":  sorted(msgs),
		"findings":  sorted(finds),
		"scope":     sorted(s.ScopeViolations),
		"conflicts": sorted(s.ConflictPaths),
		"provider":  s.Provider,
		"gate":      s.GateOutcome,
	})
}
