package sched

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

func proj(states map[string]fact.TaskState, order ...string) fact.Projection {
	p := fact.Projection{Run: fact.RunView{BaseSHA: "base0", Breakers: map[string]string{}}}
	for _, id := range order {
		p.Tasks = append(p.Tasks, fact.TaskView{ID: id, State: states[id], Binding: "cli-a"})
	}
	return p
}

func threeReady() *plan.Plan {
	return &plan.Plan{
		Providers: plan.Providers{AllowedBindings: []string{"cli-a"}},
		Tasks: []plan.Task{
			{ID: "T01", Risk: plan.RiskLow},
			{ID: "T02", Risk: plan.RiskHigh},
			{ID: "T03", Risk: plan.RiskLow},
			{ID: "T04", DependsOn: []plan.Dependency{{Task: "T03", Kind: plan.DepCode}}},
		},
	}
}

func ids(r Result) []string {
	var out []string
	for _, s := range r.Selected {
		out = append(out, s.TaskID)
	}
	return out
}

func TestSelectPriority(t *testing.T) {
	p := threeReady()
	pr := proj(map[string]fact.TaskState{"T01": fact.StateReady, "T02": fact.StateReady, "T03": fact.StateReady, "T04": fact.StateBlocked}, "T01", "T02", "T03", "T04")
	r := Select(p, pr, budget.Compute(nil, p))
	got := ids(r)
	// T03 has critical path 2 (T03->T04), then T02 (high risk), then T01.
	if len(got) != 2 || got[0] != "T03" || got[1] != "T02" {
		t.Fatalf("selected %v, skipped %v", got, r.Skipped)
	}
	if len(r.Skipped) != 1 || r.Skipped[0].TaskID != "T01" || r.Skipped[0].Reason != "worker_capacity" {
		t.Fatalf("skipped: %+v", r.Skipped)
	}
	if r.Selected[0].Reason != "critical_path=2 risk=low order=3" {
		t.Fatalf("reason: %q", r.Selected[0].Reason)
	}
}

func TestSelectCapacity(t *testing.T) {
	p := threeReady()
	pr := proj(map[string]fact.TaskState{"T01": fact.StateImplementing, "T02": fact.StateValidating, "T03": fact.StateReady}, "T01", "T02", "T03", "T04")
	if r := Select(p, pr, budget.Compute(nil, p)); len(r.Selected) != 0 {
		t.Fatalf("no capacity left: %+v", r)
	}
}

func TestSelectAccountLimit(t *testing.T) {
	p := threeReady()
	p.Providers.MaxConcurrentPerAccount = map[string]int{"cli-a": 1}
	pr := proj(map[string]fact.TaskState{"T01": fact.StateReady, "T02": fact.StateReady}, "T01", "T02", "T03", "T04")
	r := Select(p, pr, budget.Compute(nil, p))
	if len(r.Selected) != 1 || r.Skipped[0].Reason != "account_capacity:cli-a" {
		t.Fatalf("account limit: %+v", r)
	}
	pr.Run.Breakers["cli-a"] = fact.BreakerLimited
	if r := Select(p, pr, budget.Compute(nil, p)); len(r.Selected) != 0 {
		t.Fatalf("breaker: %+v", r)
	}
}

func TestSelectResourceConflict(t *testing.T) {
	p := threeReady()
	p.Resources = map[string]plan.Resource{"lock": {Paths: []string{"lock.json"}}}
	p.Tasks[0].ExclusiveResources = []string{"lock"}
	p.Tasks[1].ExclusiveResources = []string{"lock"}
	pr := proj(map[string]fact.TaskState{"T01": fact.StateReady, "T02": fact.StateReady}, "T01", "T02", "T03", "T04")
	r := Select(p, pr, budget.Compute(nil, p))
	if len(r.Selected) != 1 || r.Selected[0].TaskID != "T02" || r.Skipped[0].Reason != "resource:lock(T02)" {
		t.Fatalf("resource conflict: %+v", r)
	}
}

func TestSelectBaseIsTip(t *testing.T) {
	p := threeReady()
	pr := proj(map[string]fact.TaskState{"T01": fact.StateReady}, "T01", "T02", "T03", "T04")
	if r := Select(p, pr, budget.Compute(nil, p)); r.Selected[0].BaseSHA != "base0" {
		t.Fatalf("base before integration: %+v", r.Selected)
	}
	pr.Run.Manifest.Tip = "tip7"
	if r := Select(p, pr, budget.Compute(nil, p)); r.Selected[0].BaseSHA != "tip7" {
		t.Fatalf("base after integration: %+v", r.Selected)
	}
}
