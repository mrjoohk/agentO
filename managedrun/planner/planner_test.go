package planner_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/planner"
	"github.com/aoagents/agent-orchestrator/managedrun/testresult"
)

func request() planner.Request {
	return planner.Request{PackageID: "calc-sub", Title: "subtract", Notes: " like add ",
		Requirements: []planner.Requirement{{ID: "REQ-01", Text: "sub(a, b)\nreturns a - b", Acceptance: []string{"tests pass"}, Risk: "low"},
			{ID: "REQ-02", Text: "docs mention sub"}}}
}

func defaults() planner.Defaults {
	return planner.Defaults{ProjectID: "proj", TargetRef: "refs/heads/main", BaseSHA: "abc123",
		WorkerBindings: []string{"worker-b", "worker-a"}, Reviewers: []planner.ReviewerInfo{{ID: "review-cli"}},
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
	if strings.Contains(string(raw), "owner_decisions") {
		t.Fatalf("a plan that settled nothing says so: %s", raw)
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

// What the agent settled instead of asking is a part of the plan the owner
// approves (B12 F85), and nothing in it is a reason to run the agent again.
func TestAssembleKeepsWhatTheAgentSettled(t *testing.T) {
	r, _ := request().Normalize()
	d, _ := defaults().Normalize()
	many := make([]string, 25)
	for i := range many {
		many[i] = `"d` + strings.Repeat("i", i) + `"`
	}
	for name, tc := range map[string]struct{ said, want string }{
		"sentences":  {`["REQ-01 and the tests\n disagree: REQ-01 holds (T01)", "", " ", "x", "x"]`, "REQ-01 and the tests disagree: REQ-01 holds (T01)|x"},
		"none":       {`[]`, ""},
		"null":       {`null`, ""},
		"no list":    {`"only one"`, "only one"},
		"an object":  {`[{"what":"x"}, "y"]`, `{"what":"x"}|y`},
		"a long one": {`["` + strings.Repeat("가", 1200) + `"]`, strings.Repeat("가", 1000) + "…"},
		"too many":   {`[` + strings.Join(many, ",") + `]`, strings.ReplaceAll(strings.Join(many[:20], "|"), `"`, "")},
	} {
		raw, err := planner.Assemble(json.RawMessage(`{"tasks": [{"id": "T01", "goal": "x"}], "owner_decisions": `+tc.said+`}`), r, d)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		p, err := plan.Parse(raw)
		if err != nil || strings.Join(p.OwnerDecisions, "|") != tc.want {
			t.Errorf("%s: %q, %v", name, p.OwnerDecisions, err)
			continue
		}
		if part, err := planner.Part(raw); err != nil || strings.Contains(part, "owner_decisions") != (tc.want != "") {
			t.Errorf("%s: the agent reads of its plan %s, %v", name, part, err)
		}
	}
	text := planner.RenderBrief(planner.Brief{Request: r, Defaults: d})
	for _, want := range []string{"goes into owner_decisions, as well as into the goal of its task", "in the language of the\n", ` "owner_decisions": ["..."]}}`} {
		if !strings.Contains(text, want) {
			t.Errorf("the brief lacks %q:\n%s", want, text)
		}
	}
}

// assigning are defaults with workers the agent assigns itself (B23 S2).
func assigning() planner.Defaults {
	d := defaults()
	d.WorkerBindings, d.Reviewers = nil, []planner.ReviewerInfo{{ID: "review-cli", Vendor: "anthropic"}}
	d.Workers = []planner.WorkerInfo{{ID: "codex.gpt-6.3-astra.high", Vendor: "openai", Sandboxed: true, Note: "hard changes"},
		{ID: "claude-code.claude-opus-5-5.high", Vendor: "anthropic", MaxRisk: "medium", Note: "careful\nedits"}, {ID: "agy.other"}}
	return d
}

// The agent is told which worker cannot run commands, and what not to give it
// (B12 F74). Without such a worker the brief does not speak of it.
func TestBriefTellsWhoCannotRunCommands(t *testing.T) {
	r, _ := request().Normalize()
	d, err := assigning().Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if text := planner.RenderBrief(planner.Brief{Request: r, Defaults: d}); strings.Contains(text, "cannot run commands") {
		t.Fatalf("no worker is without commands:\n%s", text)
	}
	d.Workers[2].NoCommands, d.Workers[2].Sandboxed = true, true
	text := planner.RenderBrief(planner.Brief{Request: r, Defaults: d})
	for _, want := range []string{"- agy.other | company unknown | up to high risk | cannot run commands | (no note)\n",
		"- codex.gpt-6.3-astra.high | openai | up to high risk | sandbox | hard changes\n",
		"One that cannot run commands only reads and edits files: no test, no build, no program", "Do not name it for\na task that has to run something"} {
		if !strings.Contains(text, want) {
			t.Errorf("brief lacks %q:\n%s", want, text)
		}
	}
}

// With several reviewers the agent learns who they are, that the host picks,
// and that one of another company is enough; the plan allows them all.
func TestBriefNamesSeveralReviewers(t *testing.T) {
	r, _ := request().Normalize()
	d := assigning()
	d.Reviewers = append(d.Reviewers, planner.ReviewerInfo{ID: "review-agy", Vendor: "google"}, planner.ReviewerInfo{ID: "review-x"})
	d, err := d.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	for _, any := range []bool{true, false} {
		d.AnyWorker = any
		text := planner.RenderBrief(planner.Brief{Request: r, Defaults: d})
		for _, want := range []string{"- reviewers: review-cli (anthropic), review-agy (google), review-x (company unknown). The host picks one", "than one of the reviewers"} {
			if !strings.Contains(text, want) {
				t.Errorf("any %v: brief lacks %q", any, want)
			}
		}
		if strings.Contains(text, "- reviewer: ") || strings.Contains(text, "than the reviewer") {
			t.Errorf("any %v: the brief speaks of one reviewer", any)
		}
	}
	raw, err := planner.Assemble(json.RawMessage(`{"tasks": [{"id": "T01", "goal": "x", "role": {"allowed_bindings": ["agy.other"]}}]}`), r, d)
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Parse(raw)
	if err != nil || !strings.HasSuffix(strings.Join(p.Providers.AllowedBindings, " "), " review-cli review-agy review-x") {
		t.Fatalf("err %v, allowed %v", err, p.Providers.AllowedBindings)
	}
}

func TestBriefHasTheAgentAssignWorkers(t *testing.T) {
	r, _ := request().Normalize()
	d, err := assigning().Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if d.WorkerBinding != "codex.gpt-6.3-astra.high" || len(d.WorkerBindings) != 3 {
		t.Fatalf("defaults %+v", d)
	}
	text := planner.RenderBrief(planner.Brief{Request: r, Defaults: d})
	for _, want := range []string{"## Workers", "- codex.gpt-6.3-astra.high | openai | up to high risk | sandbox | hard changes\n",
		"- claude-code.claude-opus-5-5.high | anthropic | up to medium risk | no sandbox | careful edits\n",
		"- agy.other | company unknown | up to high risk | no sandbox | (no note)\n", "- reviewer: review-cli (anthropic)",
		"one to 3 worker ids", "take\n  codex.gpt-6.3-astra.high.", `"role": {"allowed_bindings": ["<worker id>"], "fit": "any", "reason": "..."}`} {
		if !strings.Contains(text, want) {
			t.Errorf("brief lacks %q", want)
		}
	}
	if strings.Contains(text, "Leave role.allowed_bindings") || strings.Contains(text, "worker bindings (role") {
		t.Error("the brief also says to leave the workers out")
	}
	// Without workers to assign nothing of it is in the brief.
	od, _ := defaults().Normalize()
	old := planner.RenderBrief(planner.Brief{Request: r, Defaults: od})
	for _, not := range []string{"## Workers", "role.fit", `"role"`, "- reviewer:"} {
		if strings.Contains(old, not) {
			t.Errorf("a brief without workers to assign has %q", not)
		}
	}
	d = assigning()
	d.Workers[0].ID = "a b"
	if _, err := d.Normalize(); !errors.Is(err, planner.ErrDefaults) {
		t.Fatalf("worker id: %v", err)
	}
}

func TestAssembleKeepsWhatTheAgentAssigned(t *testing.T) {
	r, _ := request().Normalize()
	d, _ := assigning().Normalize()
	raw, err := planner.Assemble(json.RawMessage(`{"tasks": [{"id": "T01", "role": {"allowed_bindings": ["agy.other"], "fit": "ordered", "reason": "why"}}, {"id": "T02"}]}`), r, d)
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if a := p.Tasks[0].Role; len(a.AllowedBindings) != 1 || a.AllowedBindings[0] != "agy.other" || a.Fit != plan.FitOrdered || a.Reason != "why" || a.Worker != "implementer" {
		t.Fatalf("role %+v", a)
	}
	if b := p.Tasks[1].Role.AllowedBindings; len(b) != 0 {
		t.Fatalf("a task without a worker got %v", b)
	}
	if got := strings.Join(p.Providers.AllowedBindings, ","); got != "agy.other,claude-code.claude-opus-5-5.high,codex.gpt-6.3-astra.high,review-cli" {
		t.Fatalf("list of the plan %s", got)
	}
	// The next brief shows the agent its own assignment.
	if part, _ := planner.Part(raw); !strings.Contains(part, `"reason": "why"`) || !strings.Contains(part, `"fit": "ordered"`) {
		t.Fatalf("part %s", part)
	}
}

func TestCheckWorkersSaysWhatTheAgentOwes(t *testing.T) {
	role := func(reason, fit string, workers ...string) plan.Role {
		return plan.Role{AllowedBindings: workers, Fit: fit, Reason: reason}
	}
	for name, tc := range map[string]struct {
		role plan.Role
		want []string
	}{
		"one worker with a reason": {role("why", "", "a"), nil},
		"two that both fit":        {role("why", plan.FitAny, "a", "b"), nil},
		"no reason":                {role("  ", "", "a"), []string{"role.reason is missing"}},
		"two without a fit":        {role("why", "", "a", "b"), []string{"role.fit is missing"}},
		"twice, and too many":      {role("why", plan.FitAny, "a", "a", "b", "c"), []string{"named twice", "4 workers are named"}},
	} {
		p := &plan.Plan{Tasks: []plan.Task{{ID: "T01", Role: tc.role}}}
		got := planner.CheckWorkers(p, assigning(), nil)
		if len(got) != len(tc.want) {
			t.Errorf("%s: %+v", name, got)
			continue
		}
		for i, w := range tc.want {
			if !strings.Contains(got[i].Msg, w) || got[i].Where != "task T01" {
				t.Errorf("%s: %+v", name, got[i])
			}
		}
		if len(planner.CheckWorkers(p, assigning(), map[string]bool{"T01": true})) != 0 || len(planner.CheckWorkers(p, defaults(), nil)) != 0 {
			t.Errorf("%s: asked about a settled task or without workers to assign", name)
		}
	}
}

// When the host picks among the workers at the start, the agent learns how
// much is left of each in a word, and that one fitting worker is enough for
// a review by another company. Otherwise it hears neither.
func TestBriefTellsTheSupply(t *testing.T) {
	r, _ := request().Normalize()
	brief := func(set func(*planner.Defaults)) string {
		d := assigning()
		set(&d)
		d, err := d.Normalize()
		if err != nil {
			t.Fatal(err)
		}
		return planner.RenderBrief(planner.Brief{Request: r, Defaults: d})
	}
	at := time.Date(2030, 1, 7, 12, 34, 0, 0, time.UTC)
	text := brief(func(d *planner.Defaults) {
		d.AnyWorker, d.SupplyReadAt = true, &at
		d.Workers[0].Supply, d.Workers[1].Supply = "plenty", "low"
	})
	for _, want := range []string{"| sandbox | hard changes | plenty\n", "| careful edits | low\n", "| (no note) | unknown\n",
		"(read at 2030-01-07 12:34 UTC)", "at least one of its workers must be of"} {
		if !strings.Contains(text, want) {
			t.Errorf("brief lacks %q", want)
		}
	}
	if strings.Contains(text, "its first worker must be of another") {
		t.Error("the brief still asks for the first worker")
	}
	if text := brief(func(d *planner.Defaults) { d.AnyWorker = true }); !strings.Contains(text, "(never read yet)") {
		t.Error("the brief does not say that nothing was read")
	}
	text = brief(func(d *planner.Defaults) { d.Workers[0].Supply = "plenty" })
	if strings.Contains(text, "plenty") || !strings.Contains(text, "its first worker must be of another") {
		t.Error("without the rule the brief speaks of what is left")
	}
}

// The planning agent is told how long a validation takes and which tests make
// it so, and to leave room for a slow test to be put apart (B12 F88).
func TestBriefTellsWhatAValidationTakes(t *testing.T) {
	r, _ := request().Normalize()
	d := defaults()
	d.Profiles = []planner.ProfileInfo{{ID: "native", Checks: []string{"unit", "lint"}}, {ID: "other", Checks: []string{"unit"}}}
	d.ValidationProfile = "native"
	d, err := d.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	plain := planner.RenderBrief(planner.Brief{Request: r, Defaults: d})
	if !strings.Contains(plain, "- validation profile native, checks: unit, lint\n") || strings.Contains(plain, "slow test:") ||
		!strings.Contains(plain, "a slow test costs its time dozens of times in a run") || !strings.Contains(plain, "let the task's write_scope allow that file") ||
		!strings.Contains(plain, "Add no task to make the checks faster unless asked.") {
		t.Fatalf("with no time known:\n%s", plain)
	}
	d.Profiles[0].Taken = testresult.Taken{Time: 36_720 * time.Millisecond, Slow: []testresult.Slow{
		{ID: "ui::two\nmillion " + strings.Repeat("x", 200), File: "tests/ui.test.js", DurationMS: 8140}, {ID: "core::pi", DurationMS: 1000}}}
	text := planner.RenderBrief(planner.Brief{Request: r, Defaults: d})
	if !strings.Contains(text, "- validation profile native, checks: unit, lint; running them once took 36.7 s the last time\n"+
		"  - slow test: ui::two million "+strings.Repeat("x", 144)+"… in tests/ui.test.js, 8.1 s\n  - slow test: core::pi, 1.0 s\n- validation profile other, checks: unit\n") {
		t.Fatalf("with its time:\n%s", text)
	}
}
