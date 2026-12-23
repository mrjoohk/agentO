package plan

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func readExample(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/plan_v2_example.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseExample(t *testing.T) {
	p, err := Parse(readExample(t))
	if err != nil {
		t.Fatalf("draft 15.3 example must parse: %v", err)
	}
	if len(p.Tasks) != 2 || p.Tasks[1].DependsOn[0].Kind != DepContract || !p.Tasks[1].TestFirst {
		t.Fatalf("unexpected parse result: %+v", p.Tasks)
	}
	if p.Integration.Queue != "serial" || p.ApplyMode() != ApplyAuto {
		t.Fatalf("integration/apply not parsed: %+v %+v", p.Integration, p.Apply)
	}
	// Round trip keeps the meaning.
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := Parse(b)
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	d1, _ := Digest(p)
	d2, _ := Digest(p2)
	if d1 != d2 {
		t.Fatalf("digest changed on round trip: %s vs %s", d1, d2)
	}
}

func TestParseRejectsUnknownField(t *testing.T) {
	b := strings.Replace(string(readExample(t)), `"goal": "백엔드 구현",`, `"goal": "백엔드 구현", "owner": "x",`, 1)
	_, err := Parse([]byte(b))
	var pe *ParseError
	if !errors.As(err, &pe) || pe.Field != "owner" || !errors.Is(err, ErrSchema) {
		t.Fatalf("want unknown field owner, got %v", err)
	}
}

func TestParseRejectsTrailingData(t *testing.T) {
	if _, err := Parse(append(readExample(t), []byte(" {}")...)); !errors.Is(err, ErrSchema) {
		t.Fatalf("want ErrSchema for trailing data, got %v", err)
	}
}

func TestParseRejectsVersion(t *testing.T) {
	b := strings.Replace(string(readExample(t)), "managed-run/v2-proposal", "managed-run/v1-proposal", 1)
	_, err := Parse([]byte(b))
	var pe *ParseError
	if !errors.As(err, &pe) || pe.Field != "schema_version" {
		t.Fatalf("want schema_version error, got %v", err)
	}
}

// basePlan is a small valid plan used by the lint tests.
func basePlan() *Plan {
	return &Plan{
		SchemaVersion: SchemaVersion,
		ProjectID:     "proj",
		Request:       Request{PackageID: "rp-1", Revision: 1},
		Policy:        Policy{OwnerPolicyVersion: "op-1"},
		Base:          Base{TargetRef: "refs/heads/main", ExpectedTargetSHA: "abc"},
		Providers:     Providers{AllowedBindings: []string{"cli-a", "cli-b"}},
		Tasks: []Task{
			{ID: "T01", RequirementIDs: []string{"REQ-001"}, Goal: "a", WriteScope: []string{"src/a/**"},
				ValidationProfileID: "native", CompletionCriteria: []Criterion{{ID: "T01-C1", Text: "x", Verify: Verify{Kind: VerifyAuto, Check: "unit"}}}},
			{ID: "T02", RequirementIDs: []string{"REQ-002"}, Goal: "b", WriteScope: []string{"src/b/**"},
				ValidationProfileID: "native", CompletionCriteria: []Criterion{{ID: "T02-C1", Text: "y", Verify: Verify{Kind: VerifyAuto, Check: "unit"}}}},
		},
	}
}

func reqs(ids ...string) Requirements { return Requirements{PackageID: "rp-1", Revision: 1, IDs: ids} }

func TestLintBaseClean(t *testing.T) {
	r := Lint(basePlan(), reqs("REQ-001", "REQ-002"), LintOptions{})
	if !r.Approvable() || len(r.Warnings) != 0 {
		t.Fatalf("base plan should be clean: %+v", r)
	}
	if r.CritiqueRequired {
		t.Fatal("two medium tasks do not need critique")
	}
}

func TestLintExampleClean(t *testing.T) {
	p, err := Parse(readExample(t))
	if err != nil {
		t.Fatal(err)
	}
	r := Lint(p, reqs("REQ-001", "REQ-002"), LintOptions{})
	if !r.Approvable() {
		t.Fatalf("example should have no errors: %+v", r.Errors)
	}
	if !r.Has(CodeManual) || r.Has(CodeTestFirst) || !r.CritiqueRequired {
		t.Fatalf("unexpected advisories: %+v critique=%v", r.Warnings, r.CritiqueRequired)
	}
	if got := r.Coverage["REQ-001"]; len(got) != 2 {
		t.Fatalf("coverage REQ-001: %v", got)
	}
}

func TestLintCycle(t *testing.T) {
	p := basePlan()
	p.Tasks[0].DependsOn = []Dependency{{Task: "T02", Kind: DepCode}}
	p.Tasks[1].DependsOn = []Dependency{{Task: "T01", Kind: DepCode}}
	r := Lint(p, reqs("REQ-001", "REQ-002"), LintOptions{})
	if !r.Has(CodeDepCycle) || r.Approvable() {
		t.Fatalf("want cycle error: %+v", r.Errors)
	}
	if !strings.Contains(r.Errors[0].Msg, "T01 -> T02 -> T01") && !strings.Contains(r.Errors[0].Msg, "T02 -> T01 -> T02") {
		t.Fatalf("cycle path missing: %q", r.Errors[0].Msg)
	}
	p = basePlan()
	p.Tasks[0].DependsOn = []Dependency{{Task: "T01", Kind: DepOrder}}
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeDepCycle) {
		t.Fatal("self dependency is a cycle")
	}
}

func TestLintDependencyKinds(t *testing.T) {
	p := basePlan()
	p.Tasks[1].DependsOn = []Dependency{{Task: "T01", Kind: DepContract}}
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeDepKind) {
		t.Fatal("contract without artifact")
	}
	p = basePlan()
	p.Artifacts = []Artifact{{ID: "A1", Kind: "interface", Producer: "T02", Paths: []string{"src/b/api/**"}}}
	p.Tasks[1].Produces = []string{"A1"}
	p.Tasks[1].DependsOn = []Dependency{{Task: "T01", Kind: DepContract, Artifact: "A1"}}
	r := Lint(p, reqs(), LintOptions{})
	if !r.Has(CodeDepKind) {
		t.Fatalf("artifact producer mismatch must be E-DEP-KIND: %+v", r.Errors)
	}
	p = basePlan()
	p.Tasks[1].DependsOn = []Dependency{{Task: "T09", Kind: DepCode}}
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeDepMissing) {
		t.Fatal("unknown task")
	}
	p = basePlan()
	p.Tasks[1].DependsOn = []Dependency{{Task: "T01", Kind: "soft"}}
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeDepKind) {
		t.Fatal("unknown kind")
	}
	p = basePlan()
	p.Artifacts = []Artifact{{ID: "A1", Kind: "interface", Producer: "T01", Paths: []string{"src/a/api/**"}}}
	p.Tasks[0].Produces = []string{"A1"}
	p.Tasks[1].DependsOn = []Dependency{{Task: "T01", Kind: DepContract, Artifact: "A1"}}
	if r := Lint(p, reqs(), LintOptions{}); !r.Approvable() {
		t.Fatalf("valid contract edge: %+v", r.Errors)
	}
}

func TestLintPaths(t *testing.T) {
	for _, bad := range []string{"../x", "/abs", `a\b`, ""} {
		p := basePlan()
		p.Tasks[0].WriteScope = []string{bad}
		if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodePath) {
			t.Errorf("%q: want E-PATH", bad)
		}
	}
}

func TestLintCriteria(t *testing.T) {
	p := basePlan()
	p.Tasks[0].CompletionCriteria = nil
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeCriteriaMissing) {
		t.Fatal("missing criteria")
	}
	p = basePlan()
	p.Tasks[0].CompletionCriteria[0].Verify = Verify{}
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeVerifyMissing) {
		t.Fatal("missing verify")
	}
	p = basePlan()
	p.Tasks[0].CompletionCriteria[0].Verify = Verify{Kind: VerifyAuto}
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeVerifyMissing) {
		t.Fatal("auto without check")
	}
	p = basePlan()
	p.Tasks[0].ValidationProfileID = ""
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeValidationMissing) {
		t.Fatal("missing validation profile")
	}
}

func TestLintLimits(t *testing.T) {
	p := basePlan()
	p.Limits.MaxTasks = 1
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeLimit) {
		t.Fatal("too many tasks")
	}
	p = basePlan()
	p.Tasks[0].Limits.RepairRounds = -1
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeLimit) {
		t.Fatal("negative repair rounds")
	}
	if got := (Limits{}).WithDefaults(); got.MaxParallelWorkers != 2 || got.RunAgentMinutes != 240 || got.WaitExpiryHours != 72 {
		t.Fatalf("defaults: %+v", got)
	}
}

func TestLintCoverage(t *testing.T) {
	p := basePlan()
	r := Lint(p, reqs("REQ-001", "REQ-002", "REQ-003"), LintOptions{})
	if !r.Has(CodeReqUncovered) || r.Approvable() {
		t.Fatalf("REQ-003 uncovered: %+v", r.Errors)
	}
	p.Tasks[0].RequirementIDs = append(p.Tasks[0].RequirementIDs, "REQ-404")
	r = Lint(p, reqs("REQ-001", "REQ-002"), LintOptions{})
	if !r.Has(CodeReqUnknown) {
		t.Fatalf("REQ-404 unknown: %+v", r.Errors)
	}
	if r2 := Lint(basePlan(), Requirements{}, LintOptions{}); r2.CoverageChecked {
		t.Fatal("coverage cannot be checked without requirement ids")
	}
}

func TestLintRedundant(t *testing.T) {
	p := basePlan()
	p.Tasks[1].RequirementIDs = []string{"REQ-001"}
	p.Tasks[1].WriteScope = []string{"src/a/x/**"}
	r := Lint(p, reqs("REQ-001"), LintOptions{})
	if !r.Has(CodeRedundant) {
		t.Fatalf("want W-REDUNDANT: %+v", r.Warnings)
	}
}

func TestLintScopeOverlap(t *testing.T) {
	p := basePlan()
	p.Tasks[0].WriteScope = []string{"src/backend/**"}
	p.Tasks[1].WriteScope = []string{"src/**/*.go"}
	r := Lint(p, reqs(), LintOptions{})
	if !r.Has(CodeScopeOverlap) || len(r.Overlaps) != 1 || !r.Approvable() {
		t.Fatalf("want overlap warning only: %+v", r)
	}
	// Dependent tasks are not parallel, so no overlap warning.
	p.Tasks[1].DependsOn = []Dependency{{Task: "T01", Kind: DepCode}}
	if r := Lint(p, reqs(), LintOptions{}); r.Has(CodeScopeOverlap) {
		t.Fatal("dependent tasks are not parallel")
	}
	p = basePlan()
	p.Tasks[0].WriteScope = []string{"**"}
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeScopeBroad) {
		t.Fatal("broad scope")
	}
}

func TestLintResourceUndeclared(t *testing.T) {
	p := basePlan()
	p.Resources = map[string]Resource{"lockfile": {Paths: []string{"package-lock.json"}}}
	p.Tasks[0].WriteScope = append(p.Tasks[0].WriteScope, "package-lock.json")
	p.Tasks[1].WriteScope = append(p.Tasks[1].WriteScope, "*.json")
	r := Lint(p, reqs(), LintOptions{})
	if !r.Has(CodeResourceUndeclared) {
		t.Fatalf("want E-RESOURCE-UNDECLARED: %+v", r.Errors)
	}
	p.Tasks[0].ExclusiveResources = []string{"lockfile"}
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeResourceUndeclared) {
		t.Fatal("only one side declared is still an error")
	}
	p.Tasks[0].ExclusiveResources = []string{"nope"}
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeResourceUnknown) {
		t.Fatal("unknown resource")
	}
}

func TestLintResourceDeclaredBoth(t *testing.T) {
	p := basePlan()
	p.Resources = map[string]Resource{"lockfile": {Paths: []string{"package-lock.json"}}}
	p.Tasks[0].WriteScope = append(p.Tasks[0].WriteScope, "package-lock.json")
	p.Tasks[1].WriteScope = append(p.Tasks[1].WriteScope, "package-lock.json")
	p.Tasks[0].ExclusiveResources = []string{"lockfile"}
	p.Tasks[1].ExclusiveResources = []string{"lockfile"}
	r := Lint(p, reqs(), LintOptions{})
	if r.Has(CodeResourceUndeclared) || !r.Approvable() {
		t.Fatalf("declared on both sides is fine: %+v", r.Errors)
	}
}

func TestLintIgnoreCase(t *testing.T) {
	p := basePlan()
	p.Tasks[0].WriteScope = []string{"Src/A/**"}
	p.Tasks[1].WriteScope = []string{"src/a/x.go"}
	if r := Lint(p, reqs(), LintOptions{}); r.Has(CodeScopeOverlap) {
		t.Fatal("case-sensitive repository: no overlap")
	}
	if r := Lint(p, reqs(), LintOptions{IgnoreCase: true}); !r.Has(CodeScopeOverlap) {
		t.Fatal("case-insensitive repository: overlap")
	}
}

func TestLintPolicy(t *testing.T) {
	p := basePlan()
	p.Providers.AllowPaidAPIFallback = true
	p.Publication.AllowPush = true
	p.Tasks[0].Role.AllowedBindings = []string{"cli-paid"}
	p.Tasks[1].Review.Policy = ReviewNone
	r := Lint(p, reqs(), LintOptions{})
	for _, c := range []string{CodePaidAPI, CodePublish, CodeProvider, CodeReviewPolicy} {
		if !r.Has(c) {
			t.Errorf("want %s in %+v", c, r.Errors)
		}
	}
	p = basePlan()
	p.Providers.AllowedBindings = nil
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeProvider) {
		t.Fatal("empty allow list")
	}
}

// F35: a task whose review must come from another provider needs a worker
// known to be of another company than the reviewer.
func TestLintReviewerFromAnotherProvider(t *testing.T) {
	for _, tc := range []struct {
		name             string
		review           Review
		worker, reviewer string
		bad              bool
	}{
		{"same company as policy", Review{Policy: ReviewDifferentProvider}, "anthropic", "anthropic", true},
		{"same company as flag", Review{ProviderMustDiffer: true}, "anthropic", "anthropic", true},
		{"another company", Review{ProviderMustDiffer: true}, "openai", "anthropic", false},
		{"unknown worker", Review{ProviderMustDiffer: true}, "", "anthropic", true},
		{"unknown reviewer", Review{Policy: ReviewDifferentProvider}, "openai", "", true},
		{"not asked for", Review{}, "anthropic", "anthropic", false},
	} {
		p := basePlan()
		p.Tasks[0].Review = tc.review
		b := p.Binding(&p.Tasks[0])
		opt := LintOptions{Reviewers: []string{"the-reviewer"}, Vendor: func(x string) string { return map[string]string{b: tc.worker, "the-reviewer": tc.reviewer}[x] }}
		if r := Lint(p, reqs(), opt); r.Has(CodeReviewPolicy) != tc.bad {
			t.Errorf("%s: %+v", tc.name, r.Errors)
		}
		// Without a host there is no reviewer to compare with.
		if r := Lint(p, reqs(), LintOptions{}); r.Has(CodeReviewPolicy) {
			t.Errorf("%s without a reviewer: %+v", tc.name, r.Errors)
		}
	}
}

// With several reviewers one that fits is enough, and the refusal names all.
func TestLintReviewerFitsOneOfTheReviewers(t *testing.T) {
	vendor := func(b string) string {
		return map[string]string{"a": "anthropic", "ra": "anthropic", "ro": "openai"}[b]
	}
	for _, tc := range []struct {
		reviewers []string
		bad       bool
	}{{[]string{"ra", "ro"}, false}, {[]string{"ra", "unknown"}, true}} {
		p := basePlan()
		p.Providers.AllowedBindings = append([]string{"a"}, p.Providers.AllowedBindings...)
		p.Tasks[0].Review = Review{ProviderMustDiffer: true}
		p.Tasks[0].Role.AllowedBindings = []string{"a"}
		r := Lint(p, reqs(), LintOptions{Reviewers: tc.reviewers, Vendor: vendor})
		if r.Has(CodeReviewPolicy) != tc.bad {
			t.Errorf("%v: %+v", tc.reviewers, r.Errors)
		}
		if tc.bad && !strings.Contains(fmt.Sprint(r.Errors), `reviewer "ra" (anthropic), "unknown" (unknown provider)`) {
			t.Errorf("the refusal does not name the reviewers: %+v", r.Errors)
		}
	}
}

// A reviewer has to differ from every worker whose work it reviews.
func TestReviewable(t *testing.T) {
	for _, tc := range []struct {
		workers, reviewers []string
		want               bool
	}{
		{[]string{"openai"}, []string{"openai", "anthropic"}, true},
		{[]string{"openai", "anthropic"}, []string{"openai", "anthropic"}, false},
		{[]string{"openai", "anthropic"}, []string{"openai", "anthropic", "google"}, true},
		{[]string{"openai", ""}, []string{"google"}, false}, {[]string{"openai"}, []string{""}, false},
		{nil, []string{"google"}, false}, {[]string{"openai"}, nil, false},
	} {
		if got := Reviewable(tc.workers, tc.reviewers); got != tc.want {
			t.Errorf("%v by %v: %v", tc.workers, tc.reviewers, got)
		}
	}
}

// When the host chooses among the workers at the start, one that fits is
// enough; else the first gets the work and has to fit itself.
func TestLintReviewerFitsOneOfTheWorkers(t *testing.T) {
	vendor := func(b string) string { return map[string]string{"a": "anthropic", "o": "openai", "r": "anthropic"}[b] }
	for _, tc := range []struct {
		workers []string
		any     bool
		bad     bool
	}{
		{[]string{"a", "o"}, false, true}, {[]string{"a", "o"}, true, false}, {[]string{"o", "a"}, false, false},
		{[]string{"a", "unknown"}, true, true}, {nil, true, false},
	} {
		p := basePlan()
		p.Providers.AllowedBindings = append([]string{"a", "o", "r"}, p.Providers.AllowedBindings...)
		p.Tasks[0].Review = Review{ProviderMustDiffer: true}
		p.Tasks[0].Role.AllowedBindings = tc.workers
		r := Lint(p, reqs(), LintOptions{Reviewers: []string{"r"}, Vendor: vendor, AnyWorker: tc.any})
		if r.Has(CodeReviewPolicy) != tc.bad {
			t.Errorf("%v, any %v: %+v", tc.workers, tc.any, r.Errors)
		}
		if tc.any && tc.bad && !strings.Contains(fmt.Sprint(r.Errors), `worker "a" (anthropic), "unknown" (unknown provider)`) {
			t.Errorf("the refusal does not name the workers: %+v", r.Errors)
		}
	}
}

// The owner's rules on workers: every binding a task names is asked about
// with the task's risk, the plan-wide one when it names none.
func TestLintOwnerRulesOnWorkers(t *testing.T) {
	asked := map[string]bool{}
	opt := LintOptions{Workers: &WorkerRules{Refuse: func(b, risk string) string {
		asked[b+"/"+risk] = true
		if b == "weak" && risk == RiskHigh {
			return "it takes tasks up to medium risk"
		}
		return ""
	}}}
	p := basePlan()
	p.Providers.AllowedBindings = append([]string{"plan-wide"}, append(p.Providers.AllowedBindings, "weak")...)
	p.Tasks[0].Risk, p.Tasks[0].Role.AllowedBindings = RiskHigh, []string{"weak"}
	p.Tasks[1].Risk, p.Tasks[1].Role.AllowedBindings = "", nil
	r := Lint(p, reqs(), opt)
	n := 0
	for _, is := range r.Errors {
		if is.Code == CodeProvider {
			n++
			if is.Where != "task "+p.Tasks[0].ID || !strings.Contains(is.Msg, "up to medium risk") {
				t.Errorf("issue %+v", is)
			}
		}
	}
	if n != 1 || !asked["weak/high"] || !asked["plan-wide/medium"] {
		t.Fatalf("%d refusals, asked %v, errors %+v", n, asked, r.Errors)
	}
	// A task kept from the plan in force is not asked about again.
	opt.Settled = map[string]bool{p.Tasks[0].ID: true}
	if r := Lint(p, reqs(), opt); r.Has(CodeProvider) {
		t.Fatalf("settled task refused: %+v", r.Errors)
	}
	opt.Settled = nil
	p.Tasks[0].Risk = RiskLow
	if r := Lint(p, reqs(), opt); r.Has(CodeProvider) {
		t.Fatalf("allowed task refused: %+v", r.Errors)
	}
	// Where tasks must name their workers the plan-wide list is no default.
	opt.Workers.MustName = true
	if r := Lint(p, reqs(), opt); len(r.Errors) != 1 || r.Errors[0].Where != "task "+p.Tasks[1].ID || !strings.Contains(r.Errors[0].Msg, "names no worker") {
		t.Fatalf("a task without a worker: %+v", r.Errors)
	}
}

// How a task's workers compare and why they were chosen (B23 S2): only the
// known words, a digest that is what it was without them, and a reason whose
// wording does not make the task another one.
func TestTaskWorkersFitAndReason(t *testing.T) {
	p := basePlan()
	plain, _ := Digest(p)
	if raw, _ := json.Marshal(p.Tasks[0].Role); strings.Contains(string(raw), "fit") || strings.Contains(string(raw), "reason") {
		t.Fatalf("role %s", raw)
	}
	work, _ := TaskDigest(p, &p.Tasks[0])
	p.Tasks[0].Role.Reason = "it changes a parser"
	if d, _ := Digest(p); d == plain {
		t.Fatal("the reason is not in what the owner approves")
	}
	if d, _ := TaskDigest(p, &p.Tasks[0]); d != work {
		t.Fatal("a reason made another task")
	}
	p.Tasks[0].Role.Fit = FitAny
	if d, _ := TaskDigest(p, &p.Tasks[0]); d == work {
		t.Fatal("the fit is part of the task")
	}
	if r := Lint(p, reqs(), LintOptions{}); r.Has(CodeProvider) {
		t.Fatalf("fit any: %+v", r.Errors)
	}
	p.Tasks[0].Role.Fit = "best"
	if r := Lint(p, reqs(), LintOptions{}); !r.Has(CodeProvider) {
		t.Fatal("an unknown fit passed")
	}
}

func TestLintAdvisories(t *testing.T) {
	p := basePlan()
	p.Tasks[0].Risk = RiskHigh
	p.Tasks[1].CompletionCriteria = append(p.Tasks[1].CompletionCriteria, Criterion{ID: "T02-C2", Text: "look", Verify: Verify{Kind: VerifyManual}})
	r := Lint(p, reqs(), LintOptions{})
	if !r.Has(CodeTestFirst) || !r.Has(CodeManual) || !r.CritiqueRequired || !r.Approvable() {
		t.Fatalf("advisories: %+v", r)
	}
	if len(r.RiskSummary.High) != 1 || len(r.RiskSummary.Manual) != 1 {
		t.Fatalf("risk summary: %+v", r.RiskSummary)
	}
	p.Tasks = append(p.Tasks, Task{ID: "T03", Goal: "c", CompletionCriteria: []Criterion{{ID: "T03-C1", Verify: Verify{Kind: VerifyManual}}}})
	p.Tasks[0].Risk = ""
	if r := Lint(p, reqs(), LintOptions{}); !r.CritiqueRequired {
		t.Fatal("three tasks need critique")
	}
}

func TestDigestIgnoresFormatting(t *testing.T) {
	a, err := Parse(readExample(t))
	if err != nil {
		t.Fatal(err)
	}
	// Reformat: compact, and drop an empty array that omitempty also drops.
	var generic map[string]any
	if err := json.Unmarshal(readExample(t), &generic); err != nil {
		t.Fatal(err)
	}
	tasks := generic["tasks"].([]any)
	delete(tasks[0].(map[string]any), "exclusive_resources")
	compact, _ := json.Marshal(generic)
	b, err := Parse(compact)
	if err != nil {
		t.Fatal(err)
	}
	da, _ := Digest(a)
	db, _ := Digest(b)
	if da != db {
		t.Fatalf("formatting changed digest: %s vs %s", da, db)
	}
}

func TestDigestChangesWithMeaning(t *testing.T) {
	a := basePlan()
	b := basePlan()
	b.Tasks[1].WriteScope = []string{"src/c/**"}
	da, _ := Digest(a)
	db, _ := Digest(b)
	if da == db {
		t.Fatal("meaning change must change digest")
	}
}

func TestGraphCriticalPath(t *testing.T) {
	p := basePlan()
	p.Tasks = append(p.Tasks, Task{ID: "T03", DependsOn: []Dependency{{Task: "T02", Kind: DepCode}}})
	p.Tasks[1].DependsOn = []Dependency{{Task: "T01", Kind: DepCode}}
	g := NewGraph(p)
	if g.CriticalPath("T01") != 3 || g.CriticalPath("T03") != 1 {
		t.Fatalf("critical path: %d %d", g.CriticalPath("T01"), g.CriticalPath("T03"))
	}
	if !g.Reachable("T01", "T03") || g.Parallelizable("T01", "T03") {
		t.Fatal("reachability")
	}
}

func TestValidID(t *testing.T) {
	for _, id := range []string{"T01", "a", "task-1.v2", "A_contract"} {
		if !ValidID(id) {
			t.Errorf("%q should be valid", id)
		}
	}
	for _, id := range []string{"", "-T", ".T", "T 1", "T..1", "T.", "T.lock", "T/1", "T:1", "T~1", "T^1", "작업", strings.Repeat("x", 65)} {
		if ValidID(id) {
			t.Errorf("%q should be invalid", id)
		}
	}
}

func TestLintRejectsUnsafeIDs(t *testing.T) {
	p := basePlan()
	p.Tasks[0].ID = "T 01"
	rep := Lint(p, Requirements{}, LintOptions{})
	if rep.Approvable() || !rep.Has(CodeSchema) {
		t.Fatalf("unsafe id must be an error: %+v", rep.Errors)
	}
}
