// Package plan holds the managed-run plan schema v2, its strict parser, the
// plan checks (lint) and the plan digest.
//
// The schema is the one in design draft v0.2 section 15.3. Field names and
// meanings must stay in step with that section; plan/testdata holds the
// draft's example and a test parses it with unknown fields disallowed.
package plan

import (
	"github.com/aoagents/agent-orchestrator/managedrun/digest"
)

// SchemaVersion is the only schema_version this package accepts.
const SchemaVersion = "managed-run/v2-proposal"

// Dependency kinds (draft section 7.2).
const (
	DepContract = "contract"
	DepCode     = "code"
	DepOrder    = "order"
)

// Review policies (draft section 15.3).
const (
	ReviewIndependentSession = "independent_session"
	ReviewDifferentProvider  = "different_provider"
	ReviewNone               = "none"
)

// Risk levels.
const (
	RiskLow    = "low"
	RiskMedium = "medium"
	RiskHigh   = "high"
)

// Verify kinds for completion criteria.
const (
	VerifyAuto   = "auto"
	VerifyManual = "manual"
)

// Apply modes (draft section 8.5, D17).
const (
	ApplyAuto = "auto"
	ApplyA1   = "A1"
	ApplyA2   = "A2"
	ApplyA3   = "A3"
)

// Workspace classes for validation.
const (
	WorkspaceClean  = "clean"
	WorkspacePooled = "pooled"
)

// Plan is a managed-run plan, schema v2.
type Plan struct {
	SchemaVersion string              `json:"schema_version"`
	ProjectID     string              `json:"project_id"`
	HostID        string              `json:"host_id,omitempty"`
	Request       Request             `json:"request"`
	Policy        Policy              `json:"policy"`
	Base          Base                `json:"base"`
	Publication   Publication         `json:"publication"`
	Providers     Providers           `json:"providers"`
	Limits        Limits              `json:"limits"`
	Validation    Validation          `json:"validation"`
	Integration   Integration         `json:"integration"`
	Apply         Apply               `json:"apply"`
	Resources     map[string]Resource `json:"resources,omitempty"`
	Artifacts     []Artifact          `json:"artifacts,omitempty"`
	Tasks         []Task              `json:"tasks"`
	// OwnerDecisions are what the planning agent settled in the tasks instead
	// of asking: a side taken between two things asked for that cannot both be
	// kept, something the request leaves open that shows in the result. The
	// owner accepts them with the plan, so they are a part of it, but nothing
	// acts on them (B12 F85).
	OwnerDecisions []string `json:"owner_decisions,omitempty"`
}

// Request ties the plan to a request package revision.
type Request struct {
	PackageID string `json:"package_id"`
	Revision  int    `json:"revision"`
}

// Policy pins the owner policy and guidance snapshot the plan was made under.
type Policy struct {
	OwnerPolicyVersion string `json:"owner_policy_version"`
	GuidanceSnapshotID string `json:"guidance_snapshot_id,omitempty"`
}

// Base is the target the run starts from.
type Base struct {
	TargetRef            string `json:"target_ref"`
	ExpectedTargetSHA    string `json:"expected_target_sha"`
	BaselineValidationID string `json:"baseline_validation_id,omitempty"`
}

// Publication flags. Both must be false in P0.
type Publication struct {
	AllowPush   bool `json:"allow_push,omitempty"`
	AllowDeploy bool `json:"allow_deploy,omitempty"`
}

// Providers lists the CLI bindings the plan may use.
type Providers struct {
	AllowedBindings         []string       `json:"allowed_bindings,omitempty"`
	AllowPaidAPIFallback    bool           `json:"allow_paid_api_fallback,omitempty"`
	MaxConcurrentPerAccount map[string]int `json:"max_concurrent_per_account,omitempty"`
}

// Limits are run-level caps. Zero means "use the default" (draft 11.3).
type Limits struct {
	MaxParallelWorkers   int `json:"max_parallel_workers,omitempty"`
	MaxTasks             int `json:"max_tasks,omitempty"`
	RunAgentMinutes      int `json:"run_agent_minutes,omitempty"`
	RunValidationMinutes int `json:"run_validation_minutes,omitempty"`
	MaxIntegrationRounds int `json:"max_integration_rounds,omitempty"`
	MaxPlanningRounds    int `json:"max_planning_rounds,omitempty"`
	WaitExpiryHours      int `json:"wait_expiry_hours,omitempty"`
}

// Default run limits (draft section 11.3 initial values).
const (
	DefaultMaxParallelWorkers   = 2
	DefaultMaxTasks             = 12
	DefaultRunAgentMinutes      = 240
	DefaultRunValidationMinutes = 240
	DefaultMaxIntegrationRounds = 3
	DefaultMaxPlanningRounds    = 3
	DefaultWaitExpiryHours      = 72
)

// WithDefaults fills zero limits with the defaults.
func (l Limits) WithDefaults() Limits {
	def := func(v *int, d int) {
		if *v == 0 {
			*v = d
		}
	}
	def(&l.MaxParallelWorkers, DefaultMaxParallelWorkers)
	def(&l.MaxTasks, DefaultMaxTasks)
	def(&l.RunAgentMinutes, DefaultRunAgentMinutes)
	def(&l.RunValidationMinutes, DefaultRunValidationMinutes)
	def(&l.MaxIntegrationRounds, DefaultMaxIntegrationRounds)
	def(&l.MaxPlanningRounds, DefaultMaxPlanningRounds)
	def(&l.WaitExpiryHours, DefaultWaitExpiryHours)
	return l
}

// Validation holds run-wide validation policy.
type Validation struct {
	// FlakyRequiredCheck is "blocked" (D15). Empty means "blocked".
	FlakyRequiredCheck string   `json:"flaky_required_check,omitempty"`
	QuarantinedTests   []string `json:"quarantined_tests,omitempty"`
}

// Integration holds integration queue settings.
type Integration struct {
	Queue                  string `json:"queue,omitempty"`
	CommitShape            string `json:"commit_shape,omitempty"`
	DownstreamStartDefault string `json:"downstream_start_default,omitempty"`
	IntegrationProfileID   string `json:"integration_profile_id,omitempty"`
	FinalProfileID         string `json:"final_profile_id,omitempty"`
	FinalWorkspaceClass    string `json:"final_workspace_class,omitempty"`
}

// Apply selects the final apply mode.
type Apply struct {
	Mode string `json:"mode,omitempty"`
}

// Resource is a named exclusive resource (draft 7.2).
type Resource struct {
	Paths []string `json:"paths"`
}

// Artifact is a contract artifact produced by a task.
type Artifact struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Producer string   `json:"producer"`
	Paths    []string `json:"paths"`
	Checks   []string `json:"checks,omitempty"`
	Freeze   string   `json:"freeze,omitempty"`
}

// Task is one plan node.
type Task struct {
	ID                    string       `json:"id"`
	RequirementIDs        []string     `json:"requirement_ids,omitempty"`
	Goal                  string       `json:"goal"`
	CompletionCriteria    []Criterion  `json:"completion_criteria,omitempty"`
	DependsOn             []Dependency `json:"depends_on,omitempty"`
	Produces              []string     `json:"produces,omitempty"`
	WriteScope            []string     `json:"write_scope,omitempty"`
	ExclusiveResources    []string     `json:"exclusive_resources,omitempty"`
	ProtectedPathsAllowed []string     `json:"protected_paths_allowed,omitempty"`
	Role                  Role         `json:"role"`
	ValidationProfileID   string       `json:"validation_profile_id,omitempty"`
	Review                Review       `json:"review"`
	Risk                  string       `json:"risk,omitempty"`
	TestFirst             bool         `json:"test_first,omitempty"`
	Limits                TaskLimits   `json:"limits"`
}

// Criterion is a completion criterion with its verification method.
type Criterion struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Verify Verify `json:"verify"`
}

// Verify says how a criterion is checked.
type Verify struct {
	Kind  string   `json:"kind,omitempty"`
	Check string   `json:"check,omitempty"`
	Tests []string `json:"tests,omitempty"`
}

// Dependency is a typed edge to an upstream task.
type Dependency struct {
	Task     string `json:"task"`
	Kind     string `json:"kind"`
	Artifact string `json:"artifact,omitempty"`
}

// Role selects the worker role and CLI bindings.
type Role struct {
	Worker string `json:"worker,omitempty"`
	// AllowedBindings are the workers that may do the task, best first.
	AllowedBindings []string `json:"allowed_bindings,omitempty"`
	// Fit says how they compare: FitAny when each is good enough, FitOrdered
	// (or empty) when the order matters.
	Fit string `json:"fit,omitempty"`
	// Reason is one sentence on why these workers. It is for the owner who
	// approves the plan: another wording is not another task (TaskDigest).
	Reason string `json:"reason,omitempty"`
}

// Values of Role.Fit.
const (
	FitAny     = "any"
	FitOrdered = "ordered"
)

// Review is the task review policy.
type Review struct {
	Policy             string `json:"policy,omitempty"`
	ProviderMustDiffer bool   `json:"provider_must_differ,omitempty"`
}

// TaskLimits are per-task caps. Zero means "use the default".
type TaskLimits struct {
	RepairRounds int `json:"repair_rounds,omitempty"`
	Reopen       int `json:"reopen,omitempty"`
	AgentMinutes int `json:"agent_minutes,omitempty"`
}

// Default task limits (draft section 11.3 initial values).
const (
	DefaultRepairRounds = 2
	DefaultReopen       = 1
	DefaultAgentMinutes = 60
)

// WithDefaults fills zero task limits with the defaults.
func (l TaskLimits) WithDefaults() TaskLimits {
	if l.RepairRounds == 0 {
		l.RepairRounds = DefaultRepairRounds
	}
	if l.Reopen == 0 {
		l.Reopen = DefaultReopen
	}
	if l.AgentMinutes == 0 {
		l.AgentMinutes = DefaultAgentMinutes
	}
	return l
}

// ReviewPolicy returns the effective review policy (default
// independent_session).
func (t *Task) ReviewPolicy() string {
	if t.Review.Policy == "" {
		return ReviewIndependentSession
	}
	return t.Review.Policy
}

// NeedsDifferentProvider reports whether the task's review must come from
// another model provider than the one that did the work. The plan can say it
// as the review policy or as provider_must_differ.
func (t *Task) NeedsDifferentProvider() bool {
	return t.Review.ProviderMustDiffer || t.Review.Policy == ReviewDifferentProvider
}

// DifferentProvider reports whether two model providers ("openai",
// "anthropic") are known to be different companies. An unknown one ("") is
// never different: independence is claimed only when it is known.
func DifferentProvider(a, b string) bool { return a != "" && b != "" && a != b }

// Reviewable reports whether one of the reviewers is known to be of another
// company than every one of the workers; both are given by their companies.
func Reviewable(workers, reviewers []string) bool {
	for _, r := range reviewers {
		fits := len(workers) > 0
		for _, w := range workers {
			fits = fits && DifferentProvider(w, r)
		}
		if fits {
			return true
		}
	}
	return false
}

// Binding returns the CLI binding the task runs on: the first binding of its
// role, else the first plan-wide binding.
func (p *Plan) Binding(t *Task) string {
	if len(t.Role.AllowedBindings) > 0 {
		return t.Role.AllowedBindings[0]
	}
	if len(p.Providers.AllowedBindings) > 0 {
		return p.Providers.AllowedBindings[0]
	}
	return ""
}

// Workers are the bindings that may do a task, best first.
func (p *Plan) Workers(t *Task) []string {
	if len(t.Role.AllowedBindings) > 0 {
		return t.Role.AllowedBindings
	}
	return p.Providers.AllowedBindings
}

// Task returns the task with the given ID.
func (p *Plan) Task(id string) (*Task, bool) {
	for i := range p.Tasks {
		if p.Tasks[i].ID == id {
			return &p.Tasks[i], true
		}
	}
	return nil, false
}

// TaskIndex returns the position of the task in plan order, or -1.
func (p *Plan) TaskIndex(id string) int {
	for i := range p.Tasks {
		if p.Tasks[i].ID == id {
			return i
		}
	}
	return -1
}

// Artifact returns the artifact with the given ID.
func (p *Plan) Artifact(id string) (*Artifact, bool) {
	for i := range p.Artifacts {
		if p.Artifacts[i].ID == id {
			return &p.Artifacts[i], true
		}
	}
	return nil, false
}

// ApplyMode returns the effective apply mode (default auto).
func (p *Plan) ApplyMode() string {
	if p.Apply.Mode == "" {
		return ApplyAuto
	}
	return p.Apply.Mode
}

// Digest returns the plan digest: the JCS digest of the parsed plan
// re-serialized with omitempty, so formatting and "empty versus absent"
// differences do not change it.
func Digest(p *Plan) (digest.Digest, error) {
	return digest.Of(p)
}
