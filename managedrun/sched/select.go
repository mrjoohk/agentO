// Package sched picks which ready tasks to reserve next and the exact base
// commit each new attempt starts from (draft 7.4 steps 6-7, REQ-010/011/035).
package sched

import (
	"fmt"
	"sort"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// Pick says which worker a task goes to when the host chooses among its
// workers: a binding, or why the task cannot start now (skip). It is asked
// for a task every other limit lets through, in the order tasks are taken,
// and a task it gives a binding is selected.
type Pick func(pt *plan.Task) (binding, skip string)

// Selection is a task to reserve now.
type Selection struct {
	TaskID  string `json:"task_id"`
	BaseSHA string `json:"base_sha"`
	Binding string `json:"binding"`
	Reason  string `json:"reason"`
}

// Skip explains why a ready task was not selected.
type Skip struct {
	TaskID string `json:"task_id"`
	Reason string `json:"reason"`
}

// Result is the outcome of Select.
type Result struct {
	Selected []Selection `json:"selected"`
	Skipped  []Skip      `json:"skipped"`
}

// Active reports whether a task in state s holds a worker slot. The host
// gate (B17) counts slots across runs with the same definition.
func Active(s fact.TaskState) bool {
	switch s {
	case fact.StateReserved, fact.StateImplementing, fact.StateValidating, fact.StateReviewing, fact.StateRouting:
		return true
	}
	return false
}

// Select orders ready tasks by remaining critical path, then high risk, then
// plan order, and takes as many as the worker and account limits allow. Two
// tasks that declare the same exclusive resource are never taken in the
// same round. Every selection starts from the current manifest tip (the
// plan base before anything is integrated).
//
// With pick nil a task goes to its first worker, and waits while that one's
// account is limited or at its cap; else pick decides both.
func Select(p *plan.Plan, proj fact.Projection, led budget.Ledger, pick Pick) Result {
	res := Result{Selected: []Selection{}, Skipped: []Skip{}}
	if p == nil {
		return res
	}
	lim := p.Limits.WithDefaults()
	running := 0
	perBinding := map[string]int{}
	for _, t := range proj.Tasks {
		if Active(t.State) {
			running++
			perBinding[t.Binding]++
		}
	}
	type cand struct {
		id   string
		cp   int
		high bool
		idx  int
	}
	g := plan.NewGraph(p)
	var cands []cand
	for _, t := range proj.Tasks {
		if t.State != fact.StateReady {
			continue
		}
		pt, ok := p.Task(t.ID)
		if !ok {
			continue
		}
		cands = append(cands, cand{id: t.ID, cp: g.CriticalPath(t.ID), high: pt.Risk == plan.RiskHigh, idx: p.TaskIndex(t.ID)})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if a.cp != b.cp {
			return a.cp > b.cp
		}
		if a.high != b.high {
			return a.high
		}
		return a.idx < b.idx
	})
	base := proj.Run.Manifest.Tip
	if base == "" {
		base = proj.Run.BaseSHA
	}
	if led.RunRemaining(budget.AgentMinutes) <= 0 {
		for _, c := range cands {
			res.Skipped = append(res.Skipped, Skip{TaskID: c.id, Reason: "run_agent_minutes_exhausted"})
		}
		return res
	}
	taken := map[string]string{}
	for _, c := range cands {
		pt, _ := p.Task(c.id)
		binding := p.Binding(pt)
		switch {
		case running >= lim.MaxParallelWorkers:
			res.Skipped = append(res.Skipped, Skip{TaskID: c.id, Reason: "worker_capacity"})
			continue
		case pick == nil && proj.Run.Breakers[binding] == fact.BreakerLimited:
			res.Skipped = append(res.Skipped, Skip{TaskID: c.id, Reason: "quota:" + binding})
			continue
		case pick == nil && p.Providers.MaxConcurrentPerAccount[binding] > 0 && perBinding[binding] >= p.Providers.MaxConcurrentPerAccount[binding]:
			res.Skipped = append(res.Skipped, Skip{TaskID: c.id, Reason: "account_capacity:" + binding})
			continue
		case led.Remaining(c.id, budget.AgentMinutes) <= 0:
			res.Skipped = append(res.Skipped, Skip{TaskID: c.id, Reason: "task_agent_minutes_exhausted"})
			continue
		}
		conflict := ""
		for _, r := range pt.ExclusiveResources {
			if other, ok := taken[r]; ok {
				conflict = fmt.Sprintf("resource:%s(%s)", r, other)
				break
			}
		}
		if conflict != "" {
			res.Skipped = append(res.Skipped, Skip{TaskID: c.id, Reason: conflict})
			continue
		}
		if pick != nil {
			var skip string
			if binding, skip = pick(pt); skip != "" {
				res.Skipped = append(res.Skipped, Skip{TaskID: c.id, Reason: skip})
				continue
			}
		}
		for _, r := range pt.ExclusiveResources {
			taken[r] = c.id
		}
		risk := pt.Risk
		if risk == "" {
			risk = plan.RiskMedium
		}
		res.Selected = append(res.Selected, Selection{
			TaskID:  c.id,
			BaseSHA: base,
			Binding: binding,
			Reason:  fmt.Sprintf("critical_path=%d risk=%s order=%d", c.cp, risk, c.idx+1),
		})
		running++
		perBinding[binding]++
	}
	return res
}
