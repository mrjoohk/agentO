package budget

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

func mk(t *testing.T, typ fact.Type, task string, pl any) fact.Fact {
	t.Helper()
	f, err := fact.New("r1", typ, pl)
	if err != nil {
		t.Fatal(err)
	}
	f.TaskID = task
	return f
}

func testPlan() *plan.Plan {
	return &plan.Plan{Tasks: []plan.Task{
		{ID: "T01", Limits: plan.TaskLimits{RepairRounds: 3}},
		{ID: "T02"},
	}}
}

func TestDefaults(t *testing.T) {
	l := Compute(nil, testPlan())
	if l.Cap("T01", Repair) != 3 || l.Cap("T02", Repair) != 2 || l.Cap("T02", Reopen) != 1 || l.Cap("T02", Review) != 3 {
		t.Fatalf("task caps: %v %v", l.TaskRemaining("T01"), l.TaskRemaining("T02"))
	}
	if l.Cap("T02", AgentMinutes) != 60 || l.RunCap(AgentMinutes) != 240 || l.RunCap(ValidationMinutes) != 240 || l.RunCap(Integration) != 3 {
		t.Fatal("minute and run caps")
	}
}

func TestComputeFromFacts(t *testing.T) {
	fs := []fact.Fact{
		mk(t, fact.RouteDecided, "T01", fact.RouteDecidedPayload{Bucket: Repair}),
		mk(t, fact.RouteDecided, "T01", fact.RouteDecidedPayload{Bucket: InfraRetry}),
		mk(t, fact.RouteDecided, "T01", fact.RouteDecidedPayload{Action: fact.ActHold}),
		mk(t, fact.RouteDecided, "", fact.RouteDecidedPayload{Bucket: Integration}),
		mk(t, fact.ReviewCompleted, "T01", fact.ReviewCompletedPayload{}),         // ordinary reviews are not charged
		mk(t, fact.RouteDecided, "T01", fact.RouteDecidedPayload{Bucket: Review}), // a re-review is
		mk(t, fact.TaskReopened, "T02", fact.TaskReopenedPayload{Bucket: Reopen}),
		mk(t, fact.CompletionReported, "T01", fact.CompletionReportedPayload{DurationMS: 90_000}),
		mk(t, fact.ValidationCompleted, "T01", fact.ValidationPayload{DurationMS: 120_000}),
	}
	l := Compute(fs, testPlan())
	checks := []struct {
		got, want int64
		name      string
	}{
		{l.Used("T01", Repair), 1, "repair"},
		{l.Remaining("T01", Repair), 2, "repair remaining"},
		{l.Used("T01", InfraRetry), 1, "infra"},
		{l.Used("T01", Review), 1, "review"},
		{l.Remaining("T02", Reopen), 0, "reopen"},
		{l.RunUsed(Integration), 1, "integration"},
		{l.Used("T01", AgentMinutes), 1, "agent minutes (floor)"},
		{l.RunUsed(ValidationMinutes), 2, "validation minutes"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: got %d want %d", c.name, c.got, c.want)
		}
	}
}

func TestComputeSurvivesRestart(t *testing.T) {
	fs := []fact.Fact{
		mk(t, fact.RouteDecided, "T02", fact.RouteDecidedPayload{Bucket: Repair}),
		mk(t, fact.RouteDecided, "T02", fact.RouteDecidedPayload{Bucket: Repair}),
	}
	// A "restarted" controller recomputes from the same ledger.
	for i := 0; i < 2; i++ {
		if r := Compute(fs, testPlan()).Remaining("T02", Repair); r != 0 {
			t.Fatalf("pass %d: remaining %d", i, r)
		}
	}
}

func TestGrantRaisesCap(t *testing.T) {
	fs := []fact.Fact{
		mk(t, fact.RouteDecided, "T02", fact.RouteDecidedPayload{Bucket: Repair}),
		mk(t, fact.RouteDecided, "T02", fact.RouteDecidedPayload{Bucket: Repair}),
		mk(t, fact.BudgetGranted, "T02", fact.BudgetGrantedPayload{Bucket: Repair, Delta: 1}),
		mk(t, fact.BudgetGranted, "", fact.BudgetGrantedPayload{Bucket: AgentMinutes, Delta: 30}),
	}
	l := Compute(fs, testPlan())
	if l.Remaining("T02", Repair) != 1 || l.RunCap(AgentMinutes) != 270 {
		t.Fatalf("grant: repair %d, run agent cap %d", l.Remaining("T02", Repair), l.RunCap(AgentMinutes))
	}
}

func TestPlanningRounds(t *testing.T) {
	p := testPlan()
	fs := []fact.Fact{mk(t, fact.PlanProposed, "", fact.PlanProposedPayload{}), mk(t, fact.PlanProposed, "", fact.PlanProposedPayload{})}
	l := Compute(fs, p)
	if l.RunUsed(Planning) != 2 || l.RunRemaining(Planning) != 1 {
		t.Fatalf("planning: used %d remaining %d", l.RunUsed(Planning), l.RunRemaining(Planning))
	}
	fs = append(fs, mk(t, fact.PlanProposed, "", fact.PlanProposedPayload{}), mk(t, fact.BudgetGranted, "", fact.BudgetGrantedPayload{Bucket: Planning, Delta: 1}))
	if l = Compute(fs, p); l.RunRemaining(Planning) != 1 {
		t.Fatalf("grant: remaining %d", l.RunRemaining(Planning))
	}
}
