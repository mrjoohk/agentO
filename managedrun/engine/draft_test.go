package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/planner"
)

// fakePlanner answers with the scripted texts in order (the last one
// repeats) and keeps what it was asked.
type fakePlanner struct {
	mu       sync.Mutex
	answers  []string
	err      error
	requests []engine.PlanRequest
	// seen is what the work tree held when the agent ran.
	seen []string
}

func (p *fakePlanner) Plan(_ context.Context, req engine.PlanRequest) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests = append(p.requests, req)
	if b, err := os.ReadFile(filepath.Join(req.Workspace, "src", "base.txt")); err == nil {
		p.seen = append(p.seen, string(b))
	}
	if p.err != nil {
		return "partial output", p.err
	}
	i := len(p.requests) - 1
	if i >= len(p.answers) {
		i = len(p.answers) - 1
	}
	return p.answers[i], nil
}

const (
	goodPart = `{"plan": {"tasks": [{"id": "T01", "requirement_ids": ["REQ-01"], "goal": "add the 2+2 case", "write_scope": ["src/t01.txt"],
 "completion_criteria": [{"id": "T01-C1", "text": "arithmetic holds", "verify": {"kind": "auto", "check": "unit"}}]}]}}`
	uncoveredPart = `{"plan": {"tasks": [{"id": "T01", "goal": "add the 2+2 case", "write_scope": ["src/t01.txt"],
 "completion_criteria": [{"id": "T01-C1", "text": "arithmetic holds", "verify": {"kind": "auto", "check": "unit"}}]}]}}`
)

func draftWorld(t *testing.T, answers ...string) (*world, *fakePlanner) {
	w := newWorld(t, 0, nil)
	p := &fakePlanner{answers: answers}
	w.planner = p
	w.c = w.controller(w.repo.Runner)
	return w, p
}

func draftInput(id string) engine.DraftInput {
	return engine.DraftInput{ID: id,
		Request: planner.Request{PackageID: "rp", Requirements: []planner.Requirement{{ID: "REQ-01", Text: "the 2+2 case is checked"}}},
		Defaults: planner.Defaults{ProjectID: "proj", TargetRef: "refs/heads/main", WorkerBindings: []string{"worker-cli"},
			OwnerPolicyVersion: "op-1"}}
}

// TestDraftPlanMakesAnApprovableRun: a request becomes a plan the engine
// accepts, with the owner's values, made in a detached work tree at the
// base commit with the managed environment (AT88).
func TestDraftPlanMakesAnApprovableRun(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "daemon-key")
	w, p := draftWorld(t, "Here is the plan.\n"+goodPart)
	out, err := w.c.DraftPlan(ctx, draftInput("draft-1"))
	if err != nil {
		t.Fatal(err)
	}
	if out.Failure != "" || len(out.Questions) != 0 || out.Attempts != 1 || !out.Report.Approvable() || out.BriefDigest == "" {
		t.Fatalf("outcome %+v", out)
	}
	pl, err := plan.Parse(out.Plan)
	if err != nil {
		t.Fatal(err)
	}
	if pl.Base.ExpectedTargetSHA != w.base || pl.Policy.OwnerPolicyVersion != "op-1" || pl.Tasks[0].ValidationProfileID != "native" ||
		pl.Tasks[0].Role.AllowedBindings[0] != "worker-cli" || strings.Join(pl.Providers.AllowedBindings, ",") != "worker-cli,review-cli" {
		t.Fatalf("plan %s", out.Plan)
	}
	req := p.requests[0]
	if req.Binding != "plan-cli" || len(p.seen) != 1 || p.seen[0] != "1+1=2\n" {
		t.Fatalf("request binding %q, saw %q", req.Binding, p.seen)
	}
	if _, err := os.Stat(req.Workspace); !os.IsNotExist(err) {
		t.Fatalf("planning work tree left behind: %v", err)
	}
	var key string
	for _, kv := range req.Env {
		if strings.HasPrefix(kv, "ANTHROPIC_API_KEY=") {
			key = kv
		}
	}
	if key != "ANTHROPIC_API_KEY=" {
		t.Fatalf("planner environment has %q", key)
	}
	for _, want := range []string{"REQ-01 (risk unstated): the 2+2 case is checked", "- src/base.txt", "validation profile native, checks: unit"} {
		if !strings.Contains(req.Brief, want) {
			t.Errorf("brief lacks %q", want)
		}
	}
	for _, f := range []string{"attempt-1.brief.md", "attempt-1.out.txt"} {
		if _, err := os.Stat(filepath.Join(w.dataDir, "planning", "draft-1", f)); err != nil {
			t.Errorf("evidence %s: %v", f, err)
		}
	}
	// Drafting recorded nothing; the plan makes a run that waits for approval.
	run, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: out.Plan, Requirements: out.Request.Coverage()})
	if err != nil || !rep.Approvable() {
		t.Fatalf("create: %v %+v", err, rep.Errors)
	}
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingPlanApproval || len(w.worker.sent) != 0 {
		t.Fatalf("phase %s, worker sends %d", pr.Run.Phase, len(w.worker.sent))
	}
}

// TestDraftPlanRepairsARefusedProposal: a proposal the plan check refuses
// goes back to the agent with the issues, and the next one is used (AT89).
func TestDraftPlanRepairsARefusedProposal(t *testing.T) {
	w, p := draftWorld(t, uncoveredPart, goodPart)
	out, err := w.c.DraftPlan(ctx, draftInput("draft-2"))
	if err != nil {
		t.Fatal(err)
	}
	if out.Attempts != 2 || !out.Report.Approvable() || out.Failure != "" {
		t.Fatalf("outcome %+v", out)
	}
	second := p.requests[1].Brief
	if !strings.Contains(second, "## Earlier proposal") || !strings.Contains(second, plan.CodeReqUncovered) || !strings.Contains(second, `"T01"`) {
		t.Fatalf("second brief does not carry the refusal:\n%s", second)
	}
	if strings.Contains(p.requests[0].Brief, "## Earlier proposal") {
		t.Fatal("first brief has an earlier proposal")
	}
}

// TestDraftPlanStopsAtTheAttemptLimit: a proposal that still has errors
// after the last attempt is returned with them and cannot be approved; an
// answer that never parses leaves no plan (AT90).
func TestDraftPlanStopsAtTheAttemptLimit(t *testing.T) {
	w, p := draftWorld(t, uncoveredPart)
	in := draftInput("draft-3")
	in.MaxAttempts = 2
	out, err := w.c.DraftPlan(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Attempts != 2 || len(p.requests) != 2 || out.Report.Approvable() || !out.Report.Has(plan.CodeReqUncovered) || out.Failure == "" || out.Plan == nil {
		t.Fatalf("outcome %+v", out)
	}
	run, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: out.Plan, Requirements: out.Request.Coverage()})
	if err != nil || rep.Approvable() {
		t.Fatalf("create: %v", err)
	}
	pr, _ := w.c.Projection(ctx, run)
	if _, err := w.c.ApprovePlan(ctx, "owner", engine.ApprovePlanCmd{ID: "a1", RunID: run, PlanDigest: pr.Run.PlanDigest,
		RequestRevision: pr.Run.RequestRevision, OwnerPolicyVersion: pr.Run.OwnerPolicyVersion}); !errors.Is(err, engine.ErrPlanNotApprovable) {
		t.Fatalf("approving a refused plan: %v", err)
	}

	w2, p2 := draftWorld(t, "I could not decide.")
	out, err = w2.c.DraftPlan(ctx, draftInput("draft-3b"))
	if err != nil {
		t.Fatal(err)
	}
	if out.Plan != nil || out.Failure == "" || out.Attempts != engine.DefaultDraftAttempts || len(p2.requests) != engine.DefaultDraftAttempts {
		t.Fatalf("outcome %+v", out)
	}
	if !strings.Contains(p2.requests[1].Brief, `"plan" or "questions"`) {
		t.Fatal("the agent was not told what was missing")
	}
}

// TestDraftPlanKeepsOwnerValues: a field outside the agent's part is
// refused and reported back; the owner's values stand (AT91).
func TestDraftPlanKeepsOwnerValues(t *testing.T) {
	pushy := `{"plan": {"publication": {"allow_push": true}, "tasks": [{"id": "T01", "requirement_ids": ["REQ-01"], "goal": "x"}]}}`
	w, p := draftWorld(t, pushy, goodPart)
	out, err := w.c.DraftPlan(ctx, draftInput("draft-4"))
	if err != nil {
		t.Fatal(err)
	}
	if out.Attempts != 2 || !out.Report.Approvable() {
		t.Fatalf("outcome %+v", out)
	}
	if !strings.Contains(p.requests[1].Brief, "E-SCHEMA at publication: the planning agent may not set this field") {
		t.Fatalf("second brief:\n%s", p.requests[1].Brief)
	}
	pl, _ := plan.Parse(out.Plan)
	if pl.Publication.AllowPush {
		t.Fatal("push allowed")
	}
	// Foreign binding and unregistered profile are refused by the plan check.
	foreign := `{"plan": {"tasks": [{"id": "T01", "requirement_ids": ["REQ-01"], "goal": "x", "write_scope": ["src/t01.txt"],
 "role": {"allowed_bindings": ["paid-api"]}, "validation_profile_id": "nope",
 "completion_criteria": [{"id": "T01-C1", "text": "ok", "verify": {"kind": "auto", "check": "unit"}}]}]}}`
	w3, _ := draftWorld(t, foreign)
	in := draftInput("draft-4b")
	in.MaxAttempts = 1
	out, err = w3.c.DraftPlan(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Report.Approvable() || !out.Report.Has(plan.CodeValidationMissing) || !out.Report.Has(plan.CodeProvider) {
		t.Fatalf("report %+v", out.Report.Errors)
	}
}

// TestDraftPlanAsksAndReplans: the agent's questions end the draft; the
// answers are part of the next brief at a new revision (AT92). A plan the
// owner saw is revised with their feedback and proposed to the same run
// (AT93).
func TestDraftPlanAsksAndReplans(t *testing.T) {
	w, p := draftWorld(t, `{"questions": ["which case first?"]}`, goodPart)
	out, err := w.c.DraftPlan(ctx, draftInput("draft-5"))
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Questions) != 1 || out.Plan != nil || out.Attempts != 1 || out.Failure != "" {
		t.Fatalf("outcome %+v", out)
	}
	in := draftInput("draft-5")
	in.Request.Revision = 2
	in.Request.Clarifications = []planner.Clarification{{Question: out.Questions[0], Answer: "2+2"}}
	out, err = w.c.DraftPlan(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Report.Approvable() || out.Request.Revision != 2 {
		t.Fatalf("outcome %+v", out)
	}
	if b := p.requests[1].Brief; !strings.Contains(b, "(revision 2)") || !strings.Contains(b, "Q: which case first?") || !strings.Contains(b, "A: 2+2") {
		t.Fatalf("brief:\n%s", b)
	}
	run, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: out.Plan, Requirements: out.Request.Coverage()})
	if err != nil {
		t.Fatal(err)
	}

	// Feedback on the shown plan: a new proposal on the same run.
	re := in
	re.ID, re.PriorPlan, re.Feedback = "draft-5r", out.Plan, "name the file t01"
	out2, err := w.c.DraftPlan(ctx, re)
	if err != nil {
		t.Fatal(err)
	}
	if b := p.requests[2].Brief; !strings.Contains(b, "name the file t01") || !strings.Contains(b, `"write_scope"`) || strings.Contains(b, "owner_policy_version") {
		t.Fatalf("replan brief:\n%s", b)
	}
	if _, rep, err := w.c.ProposePlan(ctx, "owner", engine.ProposePlanCmd{ID: "p1", RunID: run, Plan: json.RawMessage(out2.Plan),
		Requirements: out2.Request.Coverage()}); err != nil || !rep.Approvable() {
		t.Fatalf("propose: %v %+v", err, rep.Errors)
	}
	if n := len(w.factsOf(run, fact.PlanProposed)); n != 2 {
		t.Fatalf("plan proposals %d", n)
	}
}

// TestDraftPlanFailures: a failing agent, a bad request and a controller
// without an agent are errors, and nothing is left behind (AT95).
func TestDraftPlanFailures(t *testing.T) {
	w, p := draftWorld(t, goodPart)
	p.err = errors.New("auth required")
	if _, err := w.c.DraftPlan(ctx, draftInput("draft-6")); err == nil || !strings.Contains(err.Error(), "auth required") {
		t.Fatalf("agent failure: %v", err)
	}
	if _, err := os.Stat(p.requests[0].Workspace); !os.IsNotExist(err) {
		t.Fatalf("work tree left behind: %v", err)
	}
	p.err = nil
	bad := draftInput("draft-6b")
	bad.Request.Requirements = nil
	if _, err := w.c.DraftPlan(ctx, bad); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("bad request: %v", err)
	}
	bad = draftInput("draft-6c")
	bad.Defaults.TargetRef = "refs/heads/none"
	if _, err := w.c.DraftPlan(ctx, bad); !errors.Is(err, engine.ErrBadBase) {
		t.Fatalf("bad target: %v", err)
	}
	bad = draftInput("../x")
	if _, err := w.c.DraftPlan(ctx, bad); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("bad id: %v", err)
	}
	plain := newWorld(t, 0, nil)
	if _, err := plain.c.DraftPlan(ctx, draftInput("draft-6d")); !errors.Is(err, engine.ErrNoPlanner) {
		t.Fatalf("no planner: %v", err)
	}
	fs, _ := w.facts.List(ctx, "draft-6", 0)
	if len(fs) != 0 {
		t.Fatalf("drafting recorded %d facts", len(fs))
	}
}

// twoTaskPart keeps goodPart's T01 as it is and adds T02; it also names a
// resource, which a new plan version cannot change.
const twoTaskPart = `{"plan": {"tasks": [{"id": "T01", "requirement_ids": ["REQ-01"], "goal": "add the 2+2 case", "write_scope": ["src/t01.txt"],
 "completion_criteria": [{"id": "T01-C1", "text": "arithmetic holds", "verify": {"kind": "auto", "check": "unit"}}]},
 {"id": "T02", "requirement_ids": ["REQ-01"], "goal": "add the 3+3 case", "write_scope": ["src/t02.txt"],
 "completion_criteria": [{"id": "T02-C1", "text": "arithmetic holds", "verify": {"kind": "auto", "check": "unit"}}]}],
 "resources": {"db": {"paths": ["db/**"]}}}}`

// A new version of a working run's plan (a plan migration, AT45) is drafted
// from where the run stands: the agent reads the run's integrated results,
// the brief says where each task is, and the version keeps the run's base
// and settings even when the target moved meanwhile. It goes to the run as
// a migration proposal that carries the task kept as it was (CL-136).
func TestDraftPlanForAWorkingRun(t *testing.T) {
	w, p := draftWorld(t, goodPart, twoTaskPart)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	first, err := w.c.DraftPlan(ctx, draftInput("draft-1"))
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
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Task("T01").State != fact.StateIntegrated {
		t.Fatalf("run %s, T01 %s", pr.Run.Phase, pr.Task("T01").State)
	}
	tip := pr.Run.Manifest.Tip
	// The owner moves the target meanwhile: the version keeps the run's base.
	w.repo.Write("NOTES.md", "mine\n")
	w.repo.Commit("owner commit")

	in := draftInput("draft-2")
	in.RunID, in.PriorPlan, in.Feedback = run, first.Plan, "also check the 3+3 case"
	out, err := w.c.DraftPlan(ctx, in)
	if err != nil || out.Failure != "" || !out.Report.Approvable() {
		t.Fatalf("version draft: %v %+v", err, out)
	}
	brief := p.requests[len(p.requests)-1].Brief
	for _, want := range []string{"## The run already works", "at commit " + tip, "- T01: integrated", "## Files at commit " + tip,
		"- src/t01.txt", "also check the 3+3 case", "Keep \"resources\" as they are"} {
		if !strings.Contains(brief, want) {
			t.Errorf("brief lacks %q", want)
		}
	}
	next, err := plan.Parse(out.Plan)
	if err != nil {
		t.Fatal(err)
	}
	inForce, _ := plan.Parse(first.Plan)
	if next.Base != inForce.Base || next.Base.ExpectedTargetSHA != w.base || len(next.Resources) != 0 || len(next.Tasks) != 2 {
		t.Fatalf("version base %+v (run's %+v), resources %v, %d tasks", next.Base, inForce.Base, next.Resources, len(next.Tasks))
	}
	if _, _, err := w.c.ProposePlan(ctx, "owner", engine.ProposePlanCmd{ID: "version", RunID: run, Plan: out.Plan, Requirements: out.Request.Coverage()}); err != nil {
		t.Fatal(err)
	}
	pr, _ = w.c.Projection(ctx, run)
	m := pr.Run.Migration
	if m == nil || m.State != fact.MigrationStateProposed || !m.Approvable || m.Preview == nil ||
		strings.Join(m.Preview.Carried, ",") != "T01" || strings.Join(m.Preview.New, ",") != "T02" || len(m.Preview.Changed) != 0 {
		t.Fatalf("migration %+v", m)
	}
}
