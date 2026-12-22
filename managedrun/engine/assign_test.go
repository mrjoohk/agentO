package engine_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/planner"
)

// part is a plan part of the agent: tasks "T01", "T02", ... each with the
// role given (as JSON, "" for none), writing src/t0N.txt.
func part(roles ...string) string {
	var ts []string
	for i, role := range roles {
		n := string(rune('1' + i))
		t := `{"id": "T0` + n + `", "requirement_ids": ["REQ-01"], "goal": "case ` + n + `", "write_scope": ["src/t0` + n + `.txt"],
 "completion_criteria": [{"id": "T0` + n + `-C1", "text": "arithmetic holds", "verify": {"kind": "auto", "check": "unit"}}]`
		if role != "" {
			t += `, "role": ` + role
		}
		ts = append(ts, t+"}")
	}
	return `{"plan": {"tasks": [` + strings.Join(ts, ",") + `]}}`
}

// assignWorld is a draft world whose owner has rules on workers: worker-b is
// out while refused is set, and every task names its workers.
func assignWorld(t *testing.T, refused *bool, answers ...string) (*world, *fakePlanner) {
	w, p := draftWorld(t, answers...)
	w.rules = func() *plan.WorkerRules {
		return &plan.WorkerRules{MustName: true, Refuse: func(b, _ string) string {
			if b == "worker-b" && *refused {
				return "the owner excluded it"
			}
			return ""
		}}
	}
	w.c = w.controller(w.repo.Runner)
	return w, p
}

func assignInput(id string) engine.DraftInput {
	in := draftInput(id)
	in.Defaults.WorkerBindings = nil
	in.Defaults.Workers = []planner.WorkerInfo{{ID: "worker-cli", Vendor: "maker-a", Note: "anything"}, {ID: "worker-b", Vendor: "maker-b", Note: "texts"}}
	return in
}

// B23 S2: the agent names each task's workers and why. A task it forgot, a
// worker outside the list, one the owner's rules refuse and a missing reason
// each come back to it; the plan it then gives runs on the worker it named.
func TestDraftPlanHasTheAgentAssignWorkers(t *testing.T) {
	refused := true
	w, p := assignWorld(t, &refused,
		part(""), part(`{"allowed_bindings": ["worker-x"], "reason": "r"}`), part(`{"allowed_bindings": ["worker-b"], "reason": "r"}`),
		part(`{"allowed_bindings": ["worker-cli"]}`), part(`{"allowed_bindings": ["worker-cli"], "reason": "plain arithmetic"}`))
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	in := assignInput("draft-1")
	in.MaxAttempts = 5
	out, err := w.c.DraftPlan(ctx, in)
	if err != nil || out.Failure != "" || out.Attempts != 5 || !out.Report.Approvable() {
		t.Fatalf("draft %v %+v", err, out)
	}
	for i, want := range []string{"names no worker", `"worker-x" is not in providers.allowed_bindings`, "may not take this task: the owner excluded it", "role.reason is missing"} {
		if brief := p.requests[i+1].Brief; !strings.Contains(brief, "The plan check refused it") || !strings.Contains(brief, want) {
			t.Errorf("attempt %d was not told %q", i+2, want)
		}
	}
	if !strings.Contains(p.requests[0].Brief, "- reviewer: review-cli (maker-r)") || !strings.Contains(p.requests[0].Brief, "- worker-b | maker-b | up to high risk") {
		t.Errorf("first brief:\n%s", p.requests[0].Brief)
	}
	run, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: out.Plan, Requirements: out.Request.Coverage()})
	if err != nil || !rep.Approvable() {
		t.Fatalf("run: %v %+v", err, rep)
	}
	pr, _ := w.c.Projection(ctx, run)
	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("a", run, pr.Run)); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Task("T01").Binding != "worker-cli" {
		t.Fatalf("phase %s, task %+v", pr.Run.Phase, pr.Task("T01"))
	}
}

// An agent that never says why still gives the owner a plan to approve: the
// draft says what is missing. One that never names a worker does not.
func TestDraftPlanWithoutAReasonIsTheOwnersToApprove(t *testing.T) {
	refused := false
	w, _ := assignWorld(t, &refused, part(`{"allowed_bindings": ["worker-b"]}`))
	out, err := w.c.DraftPlan(ctx, assignInput("draft-1"))
	if err != nil || !out.Report.Approvable() || out.Plan == nil || !strings.Contains(out.Failure, "role.reason is missing") {
		t.Fatalf("draft %v %+v", err, out)
	}
	w, _ = assignWorld(t, &refused, part(""))
	if out, err = w.c.DraftPlan(ctx, assignInput("draft-1")); err != nil || out.Report.Approvable() || !out.Report.Has(plan.CodeProvider) {
		t.Fatalf("draft without workers %v %+v", err, out)
	}
}

// A new version of a working run's plan: the agent may assign only what the
// run was approved with, a task it keeps is not checked against rules that
// moved since, not even when it words the reason anew, and a new task is.
func TestDraftVersionKeepsAssignedTasksWhenTheRulesMoved(t *testing.T) {
	refused := false
	keep := `{"allowed_bindings": ["worker-b"], "reason": "a text"}`
	w, p := assignWorld(t, &refused, part(keep))
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	first, err := w.c.DraftPlan(ctx, assignInput("draft-1"))
	if err != nil || !first.Report.Approvable() {
		t.Fatalf("first draft: %v %+v", err, first)
	}
	run, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: first.Plan, Requirements: first.Request.Coverage()})
	if err != nil {
		t.Fatal(err)
	}
	pr, _ := w.c.Projection(ctx, run)
	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("approve", run, pr.Run)); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Task("T01").State != fact.StateIntegrated || pr.Task("T01").Binding != "worker-b" {
		t.Fatalf("T01 %+v", pr.Task("T01"))
	}

	refused = true
	p.answers = append(p.answers, part(`{"allowed_bindings": ["worker-b"], "reason": "still a text"}`, keep), part(`{"allowed_bindings": ["worker-b"], "reason": "still a text"}`, `{"allowed_bindings": ["worker-cli"], "reason": "r"}`))
	in := assignInput("draft-2")
	in.RunID, in.PriorPlan, in.Feedback = run, first.Plan, "one more case"
	in.Defaults.Workers = append(in.Defaults.Workers, planner.WorkerInfo{ID: "worker-new", Note: "registered since"})
	out, err := w.c.DraftPlan(ctx, in)
	if err != nil || out.Failure != "" || !out.Report.Approvable() || out.Attempts != 2 {
		t.Fatalf("version: %v %+v", err, out)
	}
	last := p.requests[len(p.requests)-1].Brief
	if strings.Contains(last, "worker-new") {
		t.Error("the agent was offered a worker the run was not approved with")
	}
	if !strings.Contains(last, "task T02") || strings.Contains(last, "at task T01") {
		t.Errorf("what came back to the agent:\n%s", last)
	}
	if _, rep, err := w.c.ProposePlan(ctx, "owner", engine.ProposePlanCmd{ID: "version", RunID: run, Plan: json.RawMessage(out.Plan), Requirements: out.Request.Coverage()}); err != nil || !rep.Approvable() {
		t.Fatalf("proposal: %v %+v", err, rep)
	}
	pr, _ = w.c.Projection(ctx, run)
	if m := pr.Run.Migration; m == nil || m.Preview == nil || strings.Join(m.Preview.Carried, ",") != "T01" || strings.Join(m.Preview.New, ",") != "T02" {
		t.Fatalf("migration %+v", m)
	}
}
