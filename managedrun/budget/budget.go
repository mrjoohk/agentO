// Package budget computes what a run and its tasks have consumed, straight
// from the fact ledger.
//
// There are no counters to reset: repair rounds, reviews, reopens, retries
// and active minutes are recomputed from facts every time, so a daemon
// restart, a session swap or a provider handoff cannot give a task a fresh
// budget (draft 11.3, REQ-031). Raising a cap is a BudgetGranted fact, which
// does not change the plan digest (REQ-032).
package budget

import (
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// Buckets.
const (
	Repair            = "repair"
	Review            = "review"
	Reopen            = "reopen"
	InfraRetry        = "infra_retry"
	Integration       = "integration"
	Planning          = "planning"
	Rotation          = "rotation"
	Handoff           = "handoff"
	Analysis          = "analysis"
	AgentMinutes      = "agent_minutes"
	ValidationMinutes = "validation_minutes"
)

// Default task caps that the plan does not set (draft 11.3).
const (
	// DefaultReviewRounds caps re-reviews (disputes) per task. Ordinary
	// reviews follow candidates and are bounded by the repair rounds.
	DefaultReviewRounds = 3
	DefaultInfraRetry   = 2
	DefaultRotation     = 2
	DefaultHandoff      = 1
	DefaultAnalysis     = 1
)

const msPerMinute = 60_000

// HoldReason is the reason of a hold on an exhausted bucket; a BudgetGranted
// for that bucket releases it.
func HoldReason(bucket string) string { return "budget_exhausted:" + bucket }

func isRunBucket(b string) bool {
	return b == Integration || b == Planning || b == ValidationMinutes
}

func isMinutes(b string) bool { return b == AgentMinutes || b == ValidationMinutes }

// Ledger is the computed consumption and caps. Minute buckets are kept in
// milliseconds internally and reported in whole minutes.
type Ledger struct {
	used    map[string]map[string]int64
	caps    map[string]map[string]int64
	runUsed map[string]int64
	runCaps map[string]int64
}

// Compute replays the facts of one run against the plan's caps.
func Compute(facts []fact.Fact, p *plan.Plan) Ledger {
	l := Ledger{
		used:    map[string]map[string]int64{},
		caps:    map[string]map[string]int64{},
		runUsed: map[string]int64{},
		runCaps: map[string]int64{},
	}
	if p != nil {
		lim := p.Limits.WithDefaults()
		l.runCaps[AgentMinutes] = int64(lim.RunAgentMinutes) * msPerMinute
		l.runCaps[ValidationMinutes] = int64(lim.RunValidationMinutes) * msPerMinute
		l.runCaps[Integration] = int64(lim.MaxIntegrationRounds)
		l.runCaps[Planning] = int64(lim.MaxPlanningRounds)
		for _, t := range p.Tasks {
			tl := t.Limits.WithDefaults()
			l.caps[t.ID] = map[string]int64{
				Repair:       int64(tl.RepairRounds),
				Reopen:       int64(tl.Reopen),
				Review:       DefaultReviewRounds,
				InfraRetry:   DefaultInfraRetry,
				Rotation:     DefaultRotation,
				Handoff:      DefaultHandoff,
				Analysis:     DefaultAnalysis,
				AgentMinutes: int64(tl.AgentMinutes) * msPerMinute,
			}
		}
	}
	for _, f := range facts {
		switch f.Type {
		case fact.RouteDecided:
			pl, _ := fact.Decode[fact.RouteDecidedPayload](f)
			l.charge(f.TaskID, pl.Bucket, 1)
		case fact.TaskReopened:
			pl, _ := fact.Decode[fact.TaskReopenedPayload](f)
			l.charge(f.TaskID, pl.Bucket, 1)
		case fact.PlanProposed:
			// Every proposal of the run is one planning round (the first
			// included), capped by limits.max_planning_rounds. Withdrawing a
			// proposed version is not (CL-103).
			if pl, _ := fact.Decode[fact.PlanProposedPayload](f); !pl.Withdraw {
				l.runUsed[Planning]++
			}
		case fact.CompletionReported:
			pl, _ := fact.Decode[fact.CompletionReportedPayload](f)
			l.addTask(f.TaskID, AgentMinutes, pl.DurationMS)
			l.runUsed[AgentMinutes] += pl.DurationMS
		case fact.ValidationCompleted, fact.IntegrationValidated, fact.BaselineCompleted:
			pl, _ := fact.Decode[fact.ValidationPayload](f)
			l.runUsed[ValidationMinutes] += pl.DurationMS
		case fact.BudgetGranted:
			pl, _ := fact.Decode[fact.BudgetGrantedPayload](f)
			delta := int64(pl.Delta)
			if isMinutes(pl.Bucket) {
				delta *= msPerMinute
			}
			if f.TaskID == "" || isRunBucket(pl.Bucket) {
				l.runCaps[pl.Bucket] += delta
			} else {
				if l.caps[f.TaskID] == nil {
					l.caps[f.TaskID] = map[string]int64{}
				}
				l.caps[f.TaskID][pl.Bucket] += delta
			}
		}
	}
	return l
}

func (l *Ledger) charge(task, bucket string, n int64) {
	if bucket == "" {
		return
	}
	if isRunBucket(bucket) || task == "" {
		l.runUsed[bucket] += n
		return
	}
	l.addTask(task, bucket, n)
}

func (l *Ledger) addTask(task, bucket string, n int64) {
	if task == "" {
		return
	}
	if l.used[task] == nil {
		l.used[task] = map[string]int64{}
	}
	l.used[task][bucket] += n
}

func toUnits(bucket string, v int64) int64 {
	if isMinutes(bucket) {
		return v / msPerMinute
	}
	return v
}

// Used returns what the task consumed (minutes for minute buckets).
func (l Ledger) Used(task, bucket string) int64 { return toUnits(bucket, l.used[task][bucket]) }

// Cap returns the task cap including grants.
func (l Ledger) Cap(task, bucket string) int64 { return toUnits(bucket, l.caps[task][bucket]) }

// Remaining returns cap minus used for the task (never negative).
func (l Ledger) Remaining(task, bucket string) int64 {
	r := l.caps[task][bucket] - l.used[task][bucket]
	if r < 0 {
		r = 0
	}
	return toUnits(bucket, r)
}

// RunUsed returns run-level consumption.
func (l Ledger) RunUsed(bucket string) int64 { return toUnits(bucket, l.runUsed[bucket]) }

// RunCap returns the run-level cap including grants.
func (l Ledger) RunCap(bucket string) int64 { return toUnits(bucket, l.runCaps[bucket]) }

// RunRemaining returns the run-level remainder (never negative).
func (l Ledger) RunRemaining(bucket string) int64 {
	r := l.runCaps[bucket] - l.runUsed[bucket]
	if r < 0 {
		r = 0
	}
	return toUnits(bucket, r)
}

// TaskRemaining returns the remainder of every task bucket, for briefs and
// screens.
func (l Ledger) TaskRemaining(task string) map[string]int64 {
	out := map[string]int64{}
	for b := range l.caps[task] {
		out[b] = l.Remaining(task, b)
	}
	return out
}
