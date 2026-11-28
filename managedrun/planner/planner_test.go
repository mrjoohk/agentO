package planner_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/planner"
)

func request() planner.Request {
	return planner.Request{PackageID: "calc-sub", Title: "subtract", Notes: " like add ",
		Requirements: []planner.Requirement{{ID: "REQ-01", Text: "sub(a, b)\nreturns a - b", Acceptance: []string{"tests pass"}, Risk: "low"},
			{ID: "REQ-02", Text: "docs mention sub"}}}
}

func defaults() planner.Defaults {
	return planner.Defaults{ProjectID: "proj", TargetRef: "refs/heads/main", BaseSHA: "abc123",
		WorkerBindings: []string{"worker-b", "worker-a"}, ReviewerBinding: "review-cli",
		Profiles: []planner.ProfileInfo{{ID: "native", Checks: []string{"unit"}}}}
}

func TestRequestNormalize(t *testing.T) {
	r, err := request().Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if r.Revision != 1 || r.Notes != "like add" || strings.Join(r.IDs(), ",") != "REQ-01,REQ-02" {
		t.Fatalf("normalized %+v", r)
	}
	if c := r.Coverage(); c.PackageID != "calc-sub" || c.Revision != 1 || len(c.IDs) != 2 {
		t.Fatalf("coverage %+v", c)
	}
	bad := map[string]func(*planner.Request){
		"package id":   func(r *planner.Request) { r.PackageID = "a/b" },
		"no reqs":      func(r *planner.Request) { r.Requirements = nil },
		"dup":          func(r *planner.Request) { r.Requirements[1].ID = "REQ-01" },
		"empty text":   func(r *planner.Request) { r.Requirements[0].Text = "  " },
		"risk":         func(r *planner.Request) { r.Requirements[0].Risk = "extreme" },
		"req id":       func(r *planner.Request) { r.Requirements[0].ID = "REQ 1" },
		"neg revision": func(r *planner.Request) { r.Revision = -1 },
	}
	for name, change := range bad {
		r := request()
		change(&r)
		if _, err := r.Normalize(); !errors.Is(err, planner.ErrRequest) {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

func TestDefaultsNormalize(t *testing.T) {
	d, err := defaults().Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if d.WorkerBinding != "worker-a" || d.ValidationProfile != "native" || d.IntegrationProfile != "native" || d.FinalProfile != "native" ||
		d.OwnerPolicyVersion != "local-1" {
		t.Fatalf("defaults %+v", d)
	}
	two := defaults()
	two.Profiles = append(two.Profiles, planner.ProfileInfo{ID: "slow"})
	if _, err := two.Normalize(); !errors.Is(err, planner.ErrDefaults) {
		t.Fatalf("two profiles, no default: %v", err)
	}
	two.ValidationProfile = "slow"
	if d, err := two.Normalize(); err != nil || d.FinalProfile != "slow" {
		t.Fatalf("explicit default: %+v %v", d, err)
	}
	for name, change := range map[string]func(*planner.Defaults){
		"no binding":      func(d *planner.Defaults) { d.WorkerBindings = nil },
		"foreign binding": func(d *planner.Defaults) { d.WorkerBinding = "other" },
		"unknown profile": func(d *planner.Defaults) { d.FinalProfile = "nope" },
		"no base":         func(d *planner.Defaults) { d.BaseSHA = "" },
	} {
		d := defaults()
		change(&d)
		if _, err := d.Normalize(); !errors.Is(err, planner.ErrDefaults) {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

// TestBriefDeterministic: the same inputs give the same text and digest,
// and the brief carries the request, the project facts, the files and the
// earlier proposal (AT94).
func TestBriefDeterministic(t *testing.T) {
	r, _ := request().Normalize()
	r.Clarifications = []planner.Clarification{{Question: "which module?", Answer: "calc"}}
	d, _ := defaults().Normalize()
	b := planner.Brief{Request: r, Defaults: d, Files: []string{"calc/add.py", "tests/test_add.py"},
		Prior: &planner.Prior{Proposal: `{"tasks":[]}`, Feedback: "split the docs",
			Issues: []plan.Issue{{Code: "E-COVERAGE", Where: "REQ-02", Msg: "not assigned"}}}}
	text := planner.RenderBrief(b)
	if text != planner.RenderBrief(b) || b.Digest() != b.Digest() {
		t.Fatal("brief is not deterministic")
	}
	for _, want := range []string{"calc-sub (revision 1)", "REQ-01 (risk low): sub(a, b) returns a - b", "acceptance: tests pass",
		"REQ-02 (risk unstated)", "like add", "Q: which module?", "A: calc", "refs/heads/main at commit abc123",
		"worker-a, worker-b; default worker-a", "validation profile native, checks: unit", "- calc/add.py",
		"E-COVERAGE at REQ-02: not assigned", "split the docs", `{"questions": ["..."]}`} {
		if !strings.Contains(text, want) {
			t.Errorf("brief lacks %q", want)
		}
	}
	other := b
	other.Files = []string{"calc/add.py"}
	if other.Digest() == b.Digest() {
		t.Fatal("digest ignores the files")
	}
	many := b
	for i := 0; i < planner.MaxFiles+7; i++ {
		many.Files = append(many.Files, "x")
	}
	if !strings.Contains(planner.RenderBrief(many), "(9 more files not listed)") {
		t.Fatal("long file list is not cut")
	}
}

func TestParseProposal(t *testing.T) {
	text := "I looked around. An example: {\"plan\": {\"tasks\": []}} and then\n" +
		"```json\n{\"plan\": {\"tasks\": [{\"id\": \"T01\"}]}}\n```\n"
	pr, ok := planner.ParseProposal(text)
	if !ok || !strings.Contains(string(pr.Plan), "T01") || len(pr.Questions) != 0 {
		t.Fatalf("proposal %+v %v", pr, ok)
	}
	pr, ok = planner.ParseProposal(`thinking {"questions": ["  which file? ", ""]}`)
	if !ok || len(pr.Plan) != 0 || len(pr.Questions) != 1 || pr.Questions[0] != "which file?" {
		t.Fatalf("questions %+v %v", pr, ok)
	}
	for _, bad := range []string{"no json", `{"verdict": "approve"}`, `{"plan": "text"}`, `{"questions": []}`, `{"plan": {"tasks": [`} {
		if _, ok := planner.ParseProposal(bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

// TestAssemble: the owner's values fill the plan, task defaults are filled,
// and the agent cannot set a field outside its part (AT91).
func TestAssemble(t *testing.T) {
	r, _ := request().Normalize()
	d, _ := defaults().Normalize()
	agent := `{"tasks": [{"id": "T01", "requirement_ids": ["REQ-01", "REQ-02"], "goal": "add sub", "write_scope": ["calc/sub.py"],
	  "completion_criteria": [{"id": "T01-C1", "text": "tests pass", "verify": {"kind": "auto", "check": "unit"}}]}],
	  "resources": {"init": {"paths": ["calc/__init__.py"]}}}`
	raw, err := planner.Assemble(json.RawMessage(agent), r, d)
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	tk := p.Tasks[0]
	if p.ProjectID != "proj" || p.Request.PackageID != "calc-sub" || p.Request.Revision != 1 || p.Base.ExpectedTargetSHA != "abc123" ||
		p.Policy.OwnerPolicyVersion != "local-1" || p.Publication.AllowPush || p.Providers.AllowPaidAPIFallback ||
		strings.Join(p.Providers.AllowedBindings, ",") != "worker-a,worker-b,review-cli" ||
		p.Integration.FinalProfileID != "native" || p.ApplyMode() != plan.ApplyAuto ||
		tk.Role.AllowedBindings[0] != "worker-a" || tk.ValidationProfileID != "native" || tk.Review.Policy != plan.ReviewIndependentSession ||
		len(p.Resources["init"].Paths) != 1 {
		t.Fatalf("plan %s", raw)
	}
	if rep := plan.Lint(p, r.Coverage(), plan.LintOptions{}); !rep.Approvable() {
		t.Fatalf("assembled plan is not approvable: %+v", rep.Errors)
	}
	part, err := planner.Part(raw)
	if err != nil || !strings.Contains(part, `"tasks"`) || strings.Contains(part, "owner_policy_version") {
		t.Fatalf("part %q %v", part, err)
	}
	for name, body := range map[string]string{
		"owner field": `{"tasks": [{"id": "T01", "goal": "x"}], "publication": {"allow_push": true}}`,
		"paid api":    `{"tasks": [{"id": "T01", "goal": "x"}], "providers": {"allow_paid_api_fallback": true}}`,
		"no tasks":    `{"tasks": []}`,
		"bad task":    `{"tasks": [{"id": "T01", "goal": "x", "secret": 1}]}`,
	} {
		if _, err := planner.Assemble(json.RawMessage(body), r, d); !errors.Is(err, plan.ErrSchema) {
			t.Errorf("%s: err %v", name, err)
		}
	}
}
