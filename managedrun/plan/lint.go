package plan

import (
	"fmt"
	"sort"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/pathglob"
)

// Lint codes (draft section 15.3).
const (
	CodeSchema                      = "E-SCHEMA"
	CodeIDDup                       = "E-ID-DUP"
	CodeDepMissing                  = "E-DEP-MISSING"
	CodeDepCycle                    = "E-DEP-CYCLE"
	CodeDepKind                     = "E-DEP-KIND"
	CodeReqUnknown                  = "E-REQ-UNKNOWN"
	CodeReqUncovered                = "E-REQ-UNCOVERED"
	CodeCriteriaMissing             = "E-CRITERIA-MISSING"
	CodeVerifyMissing               = "E-VERIFY-MISSING"
	CodeValidationMissing           = "E-VALIDATION-MISSING"
	CodePath                        = "E-PATH"
	CodeResourceUnknown             = "E-RESOURCE-UNKNOWN"
	CodeResourceUndeclared          = "E-RESOURCE-UNDECLARED"
	CodeProvider                    = "E-PROVIDER"
	CodePaidAPI                     = "E-PAID-API"
	CodePublish                     = "E-PUBLISH"
	CodeLimit                       = "E-LIMIT"
	CodeReviewPolicy                = "E-REVIEW-POLICY"
	CodeScopeOverlap                = "W-SCOPE-OVERLAP"
	CodeRedundant                   = "W-REDUNDANT"
	CodeScopeBroad                  = "W-SCOPE-BROAD"
	CodeTestFirst                   = "W-TESTFIRST"
	CodeManual                      = "W-MANUAL"
	severityError          Severity = "error"
	severityWarn           Severity = "warning"
)

// Codes of the engine's repository check of a plan's base (draft 2.1 and
// F06, AT77). Managed work trees do not check out submodules, and they get
// Git LFS files only through the lfs filter.
const (
	// CodeSubmoduleScope: a write scope at or inside a submodule; a change
	// there cannot be carried.
	CodeSubmoduleScope = "E-SUBMODULE"
	// CodeLFS: the base stores files with Git LFS and this PC cannot check
	// them out (no git-lfs, no lfs filter, or objects not here).
	CodeLFS = "E-LFS"
	// CodeSubmodules: the base has submodules; workers and validations see
	// their folders empty.
	CodeSubmodules = "W-SUBMODULE"
)

// Severity of a lint issue.
type Severity string

// Issue is one lint finding.
type Issue struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Where    string   `json:"where"`
	Msg      string   `json:"msg"`
}

// OverlapPair records two parallelizable tasks whose write scopes overlap.
type OverlapPair struct {
	A        string `json:"a"`
	B        string `json:"b"`
	PatternA string `json:"pattern_a"`
	PatternB string `json:"pattern_b"`
}

// RiskSummary is shown on the plan approval screen.
type RiskSummary struct {
	High      []string `json:"high"`
	Medium    []string `json:"medium"`
	Low       []string `json:"low"`
	Manual    []string `json:"manual_criteria"`
	TestFirst []string `json:"test_first"`
}

// Report is the result of Lint (PlanLintReport in the draft).
type Report struct {
	Errors           []Issue             `json:"errors"`
	Warnings         []Issue             `json:"warnings"`
	Coverage         map[string][]string `json:"coverage"`
	CoverageChecked  bool                `json:"coverage_checked"`
	Overlaps         []OverlapPair       `json:"overlaps"`
	RiskSummary      RiskSummary         `json:"risk_summary"`
	CritiqueRequired bool                `json:"critique_required"`
}

// Approvable reports whether the plan has no lint errors.
func (r Report) Approvable() bool { return len(r.Errors) == 0 }

// Has reports whether the report contains an issue with the code.
func (r Report) Has(code string) bool {
	for _, is := range append(append([]Issue(nil), r.Errors...), r.Warnings...) {
		if is.Code == code {
			return true
		}
	}
	return false
}

// Requirements is the requirement side of the request package the plan must
// cover (IF-01).
type Requirements struct {
	PackageID string   `json:"package_id"`
	Revision  int      `json:"revision"`
	IDs       []string `json:"ids"`
}

// LintOptions tune Lint.
type LintOptions struct {
	// IgnoreCase compares paths case-insensitively (core.ignorecase).
	IgnoreCase bool
	// Reviewers are the bindings the host reviews with and Vendor the model
	// provider of a binding ("" or nil: not known). A task whose review must
	// come from another provider needs one of them that is. Empty: the check
	// is left out (a plan looked at without a host).
	Reviewers []string
	Vendor    func(binding string) string
	// AnyWorker is true when the host chooses among a task's workers at its
	// start: one of them that a reviewer may review is then enough, and the
	// host leaves the others out. Otherwise the first gets the work.
	AnyWorker bool
	// Workers are the owner's rules on workers. Nil: every binding the plan
	// allows may take every task.
	Workers *WorkerRules
	// Settled are the tasks a new version of an approved plan keeps as they
	// are: the rules on workers are not asked about them again.
	Settled map[string]bool
}

// WorkerRules are the owner's rules on which workers tasks name.
type WorkerRules struct {
	// Refuse gives the reason a worker binding may not take a task of a risk
	// ("" counts as medium), "" when it may.
	Refuse func(binding, risk string) string
	// MustName is true when every task names its workers itself: the
	// plan-wide list is what tasks may choose from, not a default.
	MustName bool
}

func withVendor(binding, vendor string) string {
	if vendor == "" {
		vendor = "unknown provider"
	}
	return fmt.Sprintf("%q (%s)", binding, vendor)
}

type linter struct {
	p   *Plan
	r   Report
	opt LintOptions
}

func (l *linter) err(code, where, format string, a ...any) {
	l.r.Errors = append(l.r.Errors, Issue{Code: code, Severity: severityError, Where: where, Msg: fmt.Sprintf(format, a...)})
}

func (l *linter) warn(code, where, format string, a ...any) {
	l.r.Warnings = append(l.r.Warnings, Issue{Code: code, Severity: severityWarn, Where: where, Msg: fmt.Sprintf(format, a...)})
}

// Lint checks a parsed plan against the structural, coverage, scope,
// resource and policy rules of draft section 15.3. It never fails; problems
// are issues in the report.
func Lint(p *Plan, req Requirements, opt LintOptions) Report {
	l := &linter{p: p, opt: opt}
	l.r.Coverage = map[string][]string{}
	l.schema()
	l.ids()
	l.dependencies()
	l.criteria()
	l.paths()
	l.limits()
	l.coverage(req)
	l.scopes()
	l.policy()
	sortIssues(l.r.Errors)
	sortIssues(l.r.Warnings)
	if l.r.Errors == nil {
		l.r.Errors = []Issue{}
	}
	if l.r.Warnings == nil {
		l.r.Warnings = []Issue{}
	}
	if l.r.Overlaps == nil {
		l.r.Overlaps = []OverlapPair{}
	}
	return l.r
}

func sortIssues(is []Issue) {
	sort.SliceStable(is, func(i, j int) bool {
		if is[i].Code != is[j].Code {
			return is[i].Code < is[j].Code
		}
		if is[i].Where != is[j].Where {
			return is[i].Where < is[j].Where
		}
		return is[i].Msg < is[j].Msg
	})
}

func (l *linter) schema() {
	p := l.p
	req := func(v, where string) {
		if strings.TrimSpace(v) == "" {
			l.err(CodeSchema, where, "required field is missing")
		}
	}
	req(p.ProjectID, "project_id")
	req(p.Request.PackageID, "request.package_id")
	if p.Request.Revision <= 0 {
		l.err(CodeSchema, "request.revision", "must be a positive revision")
	}
	req(p.Policy.OwnerPolicyVersion, "policy.owner_policy_version")
	req(p.Base.TargetRef, "base.target_ref")
	req(p.Base.ExpectedTargetSHA, "base.expected_target_sha")
	if len(p.Tasks) == 0 {
		l.err(CodeSchema, "tasks", "a plan needs at least one task")
	}
	switch p.Validation.FlakyRequiredCheck {
	case "", "blocked":
	default:
		l.err(CodeSchema, "validation.flaky_required_check", "only %q is supported (D15), got %q", "blocked", p.Validation.FlakyRequiredCheck)
	}
	switch p.Integration.Queue {
	case "", "serial":
	default:
		l.err(CodeSchema, "integration.queue", "P0 supports only the serial queue (D21), got %q", p.Integration.Queue)
	}
	switch p.Integration.CommitShape {
	case "", "squash_per_task_with_trailers":
	default:
		l.err(CodeSchema, "integration.commit_shape", "only squash_per_task_with_trailers is supported (D12), got %q", p.Integration.CommitShape)
	}
	switch p.Integration.DownstreamStartDefault {
	case "", "after_integration_validation":
	default:
		l.err(CodeSchema, "integration.downstream_start_default", "only after_integration_validation is supported (D13), got %q", p.Integration.DownstreamStartDefault)
	}
	switch p.Integration.FinalWorkspaceClass {
	case "", WorkspaceClean, WorkspacePooled:
	default:
		l.err(CodeSchema, "integration.final_workspace_class", "must be clean or pooled, got %q", p.Integration.FinalWorkspaceClass)
	}
	switch p.Apply.Mode {
	case "", ApplyAuto, ApplyA1, ApplyA2, ApplyA3:
	default:
		l.err(CodeSchema, "apply.mode", "must be auto, A1, A2 or A3, got %q", p.Apply.Mode)
	}
	for i, t := range p.Tasks {
		where := fmt.Sprintf("tasks[%d]", i)
		if t.ID != "" {
			where = "task " + t.ID
		}
		req(t.ID, where+".id")
		req(t.Goal, where+".goal")
		switch t.Risk {
		case "", RiskLow, RiskMedium, RiskHigh:
		default:
			l.err(CodeSchema, where+".risk", "must be low, medium or high, got %q", t.Risk)
		}
	}
	for i, a := range p.Artifacts {
		where := fmt.Sprintf("artifacts[%d]", i)
		req(a.ID, where+".id")
		req(a.Kind, where+".kind")
		switch a.Freeze {
		case "", "on_adoption":
		default:
			l.err(CodeSchema, where+".freeze", "only on_adoption is supported, got %q", a.Freeze)
		}
	}
}

// ValidID reports whether id can name a task or an artifact. IDs end up in
// git ref names (refs/ao/runs/<run>/snapshots/<task>/...), branch names and
// file paths, so they are limited to ASCII letters, digits, '.', '_' and
// '-', start with a letter or digit, have at most 64 characters, and avoid
// the ref-name traps "..", a trailing '.' and a trailing ".lock".
func ValidID(id string) bool {
	if id == "" || len(id) > 64 || strings.Contains(id, "..") || strings.HasSuffix(id, ".") || strings.HasSuffix(id, ".lock") {
		return false
	}
	for i, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case (r == '.' || r == '_' || r == '-') && i > 0:
		default:
			return false
		}
	}
	return true
}

func (l *linter) ids() {
	for _, t := range l.p.Tasks {
		if t.ID != "" && !ValidID(t.ID) {
			l.err(CodeSchema, "task "+t.ID, "id must be 1-64 ASCII letters, digits, '.', '_' or '-' (it names git refs)")
		}
	}
	for _, a := range l.p.Artifacts {
		if a.ID != "" && !ValidID(a.ID) {
			l.err(CodeSchema, "artifact "+a.ID, "id must be 1-64 ASCII letters, digits, '.', '_' or '-'")
		}
	}
	seen := map[string]bool{}
	for _, t := range l.p.Tasks {
		if t.ID != "" && seen[t.ID] {
			l.err(CodeIDDup, "task "+t.ID, "duplicate task id")
		}
		seen[t.ID] = true
	}
	art := map[string]bool{}
	for _, a := range l.p.Artifacts {
		if a.ID != "" && art[a.ID] {
			l.err(CodeIDDup, "artifact "+a.ID, "duplicate artifact id")
		}
		art[a.ID] = true
	}
	crit := map[string]bool{}
	for _, t := range l.p.Tasks {
		for _, c := range t.CompletionCriteria {
			if c.ID != "" && crit[c.ID] {
				l.err(CodeIDDup, "criterion "+c.ID, "duplicate completion criterion id")
			}
			crit[c.ID] = true
		}
	}
}

func (l *linter) dependencies() {
	p := l.p
	tasks := map[string]*Task{}
	for i := range p.Tasks {
		tasks[p.Tasks[i].ID] = &p.Tasks[i]
	}
	for _, a := range p.Artifacts {
		prod, ok := tasks[a.Producer]
		if !ok {
			l.err(CodeDepMissing, "artifact "+a.ID, "producer %q is not a task", a.Producer)
			continue
		}
		if !contains(prod.Produces, a.ID) {
			l.err(CodeDepKind, "artifact "+a.ID, "producer %s does not list it in produces", a.Producer)
		}
	}
	for _, t := range p.Tasks {
		for _, aid := range t.Produces {
			a, ok := p.Artifact(aid)
			if !ok {
				l.err(CodeDepMissing, "task "+t.ID, "produces unknown artifact %q", aid)
				continue
			}
			if a.Producer != t.ID {
				l.err(CodeDepKind, "task "+t.ID, "artifact %s names producer %s", aid, a.Producer)
			}
		}
		for _, d := range t.DependsOn {
			where := fmt.Sprintf("task %s depends_on %s", t.ID, d.Task)
			if _, ok := tasks[d.Task]; !ok {
				l.err(CodeDepMissing, where, "unknown task %q", d.Task)
				continue
			}
			switch d.Kind {
			case DepContract:
				if d.Artifact == "" {
					l.err(CodeDepKind, where, "a contract edge needs an artifact")
					continue
				}
				a, ok := p.Artifact(d.Artifact)
				if !ok {
					l.err(CodeDepMissing, where, "unknown artifact %q", d.Artifact)
					continue
				}
				if a.Producer != d.Task {
					l.err(CodeDepKind, where, "artifact %s is produced by %s, not %s", a.ID, a.Producer, d.Task)
				}
			case DepCode, DepOrder:
				if d.Artifact != "" {
					l.err(CodeDepKind, where, "only contract edges carry an artifact")
				}
			default:
				l.err(CodeDepKind, where, "kind must be contract, code or order, got %q", d.Kind)
			}
		}
	}
	for _, cyc := range NewGraph(p).Cycles() {
		l.err(CodeDepCycle, "task "+cyc[0], "dependency cycle %s", strings.Join(cyc, " -> "))
	}
}

func (l *linter) criteria() {
	for _, t := range l.p.Tasks {
		where := "task " + t.ID
		if len(t.CompletionCriteria) == 0 {
			l.err(CodeCriteriaMissing, where, "no completion criteria")
		}
		for _, c := range t.CompletionCriteria {
			cw := where + " criterion " + c.ID
			switch c.Verify.Kind {
			case VerifyAuto:
				if c.Verify.Check == "" {
					l.err(CodeVerifyMissing, cw, "auto verification needs a check id")
				}
			case VerifyManual:
			case "":
				l.err(CodeVerifyMissing, cw, "criterion has no verify method")
			default:
				l.err(CodeVerifyMissing, cw, "verify.kind must be auto or manual, got %q", c.Verify.Kind)
			}
		}
		if len(t.WriteScope) > 0 && t.ValidationProfileID == "" {
			l.err(CodeValidationMissing, where, "a task that changes files needs a validation profile")
		}
	}
}

func (l *linter) paths() {
	check := func(where string, pats []string) {
		for _, pt := range pats {
			if err := pathglob.Validate(pt); err != nil {
				l.err(CodePath, where, "%v", err)
			}
		}
	}
	for _, t := range l.p.Tasks {
		check("task "+t.ID+" write_scope", t.WriteScope)
		check("task "+t.ID+" protected_paths_allowed", t.ProtectedPathsAllowed)
	}
	for _, name := range sortedKeys(l.p.Resources) {
		check("resource "+name, l.p.Resources[name].Paths)
		if len(l.p.Resources[name].Paths) == 0 {
			l.err(CodePath, "resource "+name, "resource has no paths")
		}
	}
	for _, a := range l.p.Artifacts {
		check("artifact "+a.ID, a.Paths)
		if len(a.Paths) == 0 {
			l.err(CodePath, "artifact "+a.ID, "artifact has no paths")
		}
	}
}

func (l *linter) limits() {
	lim := l.p.Limits
	neg := func(v int, where string) {
		if v < 0 {
			l.err(CodeLimit, where, "must not be negative (0 means the default)")
		}
	}
	neg(lim.MaxParallelWorkers, "limits.max_parallel_workers")
	neg(lim.MaxTasks, "limits.max_tasks")
	neg(lim.RunAgentMinutes, "limits.run_agent_minutes")
	neg(lim.RunValidationMinutes, "limits.run_validation_minutes")
	neg(lim.MaxIntegrationRounds, "limits.max_integration_rounds")
	neg(lim.MaxPlanningRounds, "limits.max_planning_rounds")
	neg(lim.WaitExpiryHours, "limits.wait_expiry_hours")
	if max := lim.WithDefaults().MaxTasks; len(l.p.Tasks) > max {
		l.err(CodeLimit, "tasks", "%d tasks exceed max_tasks %d; split the request into stages", len(l.p.Tasks), max)
	}
	for _, t := range l.p.Tasks {
		neg(t.Limits.RepairRounds, "task "+t.ID+" limits.repair_rounds")
		neg(t.Limits.Reopen, "task "+t.ID+" limits.reopen")
		neg(t.Limits.AgentMinutes, "task "+t.ID+" limits.agent_minutes")
	}
	for _, b := range sortedKeys(l.p.Providers.MaxConcurrentPerAccount) {
		if l.p.Providers.MaxConcurrentPerAccount[b] <= 0 {
			l.err(CodeLimit, "providers.max_concurrent_per_account."+b, "must be positive")
		}
	}
}

func (l *linter) coverage(req Requirements) {
	known := map[string]bool{}
	for _, id := range req.IDs {
		known[id] = true
	}
	l.r.CoverageChecked = len(req.IDs) > 0
	for _, t := range l.p.Tasks {
		for _, rid := range t.RequirementIDs {
			if l.r.CoverageChecked && !known[rid] {
				l.err(CodeReqUnknown, "task "+t.ID, "requirement %s is not in the request package", rid)
			}
			l.r.Coverage[rid] = appendUnique(l.r.Coverage[rid], t.ID)
		}
	}
	for _, rid := range req.IDs {
		if len(l.r.Coverage[rid]) == 0 {
			l.err(CodeReqUncovered, rid, "no task covers this requirement")
			l.r.Coverage[rid] = []string{}
		}
	}
	for k := range l.r.Coverage {
		sort.Strings(l.r.Coverage[k])
	}
	// Redundant: same requirement set and overlapping scopes.
	ts := l.p.Tasks
	for i := 0; i < len(ts); i++ {
		for j := i + 1; j < len(ts); j++ {
			if len(ts[i].RequirementIDs) == 0 || !sameSet(ts[i].RequirementIDs, ts[j].RequirementIDs) {
				continue
			}
			if _, _, ok := pathglob.OverlapAny(validPatterns(ts[i].WriteScope), validPatterns(ts[j].WriteScope), l.opt.IgnoreCase); ok {
				l.warn(CodeRedundant, "task "+ts[i].ID+", task "+ts[j].ID, "same requirements and overlapping write scopes")
			}
		}
	}
}

func (l *linter) scopes() {
	p := l.p
	g := NewGraph(p)
	fold := l.opt.IgnoreCase
	for _, t := range p.Tasks {
		for _, s := range t.WriteScope {
			if s == "**" || s == "**/*" {
				l.warn(CodeScopeBroad, "task "+t.ID, "write scope %q covers the whole repository", s)
			}
		}
		for _, r := range t.ExclusiveResources {
			if _, ok := p.Resources[r]; !ok {
				l.err(CodeResourceUnknown, "task "+t.ID, "resource %q is not defined", r)
			}
		}
	}
	for i := 0; i < len(p.Tasks); i++ {
		for j := i + 1; j < len(p.Tasks); j++ {
			a, b := &p.Tasks[i], &p.Tasks[j]
			if !g.Parallelizable(a.ID, b.ID) {
				continue
			}
			sa, sb := validPatterns(a.WriteScope), validPatterns(b.WriteScope)
			if pa, pb, ok := pathglob.OverlapAny(sa, sb, fold); ok {
				l.r.Overlaps = append(l.r.Overlaps, OverlapPair{A: a.ID, B: b.ID, PatternA: pa, PatternB: pb})
				l.warn(CodeScopeOverlap, "task "+a.ID+", task "+b.ID, "parallel tasks can both change paths matching %q and %q", pa, pb)
			}
			for _, name := range sortedKeys(p.Resources) {
				rp := validPatterns(p.Resources[name].Paths)
				_, _, ta := pathglob.OverlapAny(sa, rp, fold)
				_, _, tb := pathglob.OverlapAny(sb, rp, fold)
				if ta && tb && !(contains(a.ExclusiveResources, name) && contains(b.ExclusiveResources, name)) {
					l.err(CodeResourceUndeclared, "task "+a.ID+", task "+b.ID,
						"parallel tasks can both change resource %q; both must declare it in exclusive_resources", name)
				}
			}
		}
	}
}

func (l *linter) policy() {
	p := l.p
	if p.Providers.AllowPaidAPIFallback {
		l.err(CodePaidAPI, "providers.allow_paid_api_fallback", "automatic switch to a paid API is not allowed (D09)")
	}
	if p.Publication.AllowPush {
		l.err(CodePublish, "publication.allow_push", "push is out of scope in P0 (D10)")
	}
	if p.Publication.AllowDeploy {
		l.err(CodePublish, "publication.allow_deploy", "deploy is out of scope in P0 (D10)")
	}
	allowed := map[string]bool{}
	for _, b := range p.Providers.AllowedBindings {
		allowed[b] = true
	}
	if len(allowed) == 0 {
		l.err(CodeProvider, "providers.allowed_bindings", "no CLI binding is allowed")
	}
	for _, b := range sortedKeys(p.Providers.MaxConcurrentPerAccount) {
		if !allowed[b] {
			l.err(CodeProvider, "providers.max_concurrent_per_account."+b, "binding is not in allowed_bindings")
		}
	}
	rs := &l.r.RiskSummary
	rs.High, rs.Medium, rs.Low, rs.Manual, rs.TestFirst = []string{}, []string{}, []string{}, []string{}, []string{}
	for _, t := range p.Tasks {
		for _, b := range t.Role.AllowedBindings {
			if !allowed[b] {
				l.err(CodeProvider, "task "+t.ID, "binding %q is not in providers.allowed_bindings", b)
			}
		}
		switch t.Role.Fit {
		case "", FitAny, FitOrdered:
		default:
			l.err(CodeProvider, "task "+t.ID, "role.fit %q: %s or %s", t.Role.Fit, FitAny, FitOrdered)
		}
		if w := l.opt.Workers; w != nil && !l.opt.Settled[t.ID] {
			risk := t.Risk
			if risk == "" {
				risk = RiskMedium
			}
			bindings := t.Role.AllowedBindings
			switch {
			case len(bindings) > 0:
			case w.MustName:
				l.err(CodeProvider, "task "+t.ID, "the task names no worker (role.allowed_bindings)")
			default:
				t := t
				bindings = []string{p.Binding(&t)}
			}
			for _, b := range bindings {
				if why := w.Refuse(b, risk); b != "" && why != "" {
					l.err(CodeProvider, "task "+t.ID, "binding %q may not take this task: %s", b, why)
				}
			}
		}
		switch t.Review.Policy {
		case "", ReviewIndependentSession, ReviewDifferentProvider:
		case ReviewNone:
			if len(t.WriteScope) > 0 {
				l.err(CodeReviewPolicy, "task "+t.ID, "a task that changes files cannot skip review")
			}
		default:
			l.err(CodeReviewPolicy, "task "+t.ID, "unknown review policy %q", t.Review.Policy)
		}
		if len(l.opt.Reviewers) > 0 && t.NeedsDifferentProvider() {
			// A handoff checks its target itself.
			t := t
			vendor := l.opt.Vendor
			if vendor == nil {
				vendor = func(string) string { return "" }
			}
			workers := []string{p.Binding(&t)}
			if l.opt.AnyWorker {
				workers = p.Workers(&t)
			}
			reviewers := make([]string, len(l.opt.Reviewers))
			reviewerNames := make([]string, len(reviewers))
			for i, r := range l.opt.Reviewers {
				reviewers[i], reviewerNames[i] = vendor(r), withVendor(r, vendor(r))
			}
			fits := false
			names := make([]string, len(workers))
			for i, b := range workers {
				fits = fits || Reviewable([]string{vendor(b)}, reviewers)
				names[i] = withVendor(b, vendor(b))
			}
			if !fits {
				l.err(CodeReviewPolicy, "task "+t.ID, "the review must come from another provider, but worker %s and reviewer %s are not known to differ",
					strings.Join(names, ", "), strings.Join(reviewerNames, ", "))
			}
		}
		switch t.Risk {
		case RiskHigh:
			rs.High = append(rs.High, t.ID)
			if !t.TestFirst {
				l.warn(CodeTestFirst, "task "+t.ID, "high-risk task without test_first (D16)")
			}
		case RiskMedium, "":
			rs.Medium = append(rs.Medium, t.ID)
		case RiskLow:
			rs.Low = append(rs.Low, t.ID)
		}
		if t.TestFirst {
			rs.TestFirst = append(rs.TestFirst, t.ID)
		}
		for _, c := range t.CompletionCriteria {
			if c.Verify.Kind == VerifyManual {
				rs.Manual = append(rs.Manual, c.ID)
				l.warn(CodeManual, "task "+t.ID+" criterion "+c.ID, "manual check; it goes to the final approval checklist")
			}
		}
	}
	l.r.CritiqueRequired = len(p.Tasks) >= 3 || len(rs.High) > 0
}

func validPatterns(ps []string) []string {
	var out []string
	for _, p := range ps {
		if pathglob.Validate(p) == nil {
			out = append(out, p)
		}
	}
	return out
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func appendUnique(xs []string, x string) []string {
	if contains(xs, x) {
		return xs
	}
	return append(xs, x)
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]int{}
	for _, x := range a {
		m[x]++
	}
	for _, x := range b {
		m[x]--
	}
	for _, v := range m {
		if v != 0 {
			return false
		}
	}
	return true
}

func sortedKeys[V any](m map[string]V) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
