package fact

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/guidance"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// TaskState is a derived task state (draft 15.2 state diagram).
type TaskState string

// Task states. "Frozen" of the draft diagram is folded into the
// CandidateFrozen fact: a passing gate goes straight to validating and a
// failing gate goes to routing.
const (
	StatePending      TaskState = "pending"
	StateBlocked      TaskState = "blocked"
	StateReady        TaskState = "ready"
	StateReserved     TaskState = "reserved"
	StateImplementing TaskState = "implementing"
	StateValidating   TaskState = "validating"
	StateReviewing    TaskState = "reviewing"
	StateRouting      TaskState = "routing"
	StateAdopted      TaskState = "adopted"
	StateIntegrated   TaskState = "integrated"
	StateStale        TaskState = "stale"
	StateHeld         TaskState = "held"
	StateWaitingInput TaskState = "waiting_input"
	StateCancelled    TaskState = "cancelled"
	stateWaiting      TaskState = "waiting" // internal: resolved to ready/blocked
)

// Run phases.
const (
	PhaseDraft = "draft"
	// PhaseQueued: the run waits for an earlier run of its target (D22).
	PhaseQueued                = "queued"
	PhaseAwaitingPlanApproval  = "awaiting_plan_approval"
	PhaseRunning               = "running"
	PhaseIntegrating           = "integrating"
	PhaseWaiting               = "waiting"
	PhaseHeld                  = "held"
	PhaseRecovering            = "recovering"
	PhaseAwaitingApplyApproval = "awaiting_apply_approval"
	PhaseApplying              = "applying"
	PhaseApplied               = "applied"
	PhaseCancelled             = "cancelled"
)

// Command names used in allowed_actions.
const (
	ActionApprovePlan         = "approve_plan"
	ActionApproveApply        = "approve_apply"
	ActionCancelRun           = "cancel_run"
	ActionCleanupRun          = "cleanup_run"
	ActionResolveHold         = "resolve_hold"
	ActionGrantBudget         = "grant_budget"
	ActionAnswerClarification = "answer_clarification"
	ActionReopenTask          = "reopen_task"
	ActionAnswerDecision      = "answer_decision"
	ActionResolveEffect       = "resolve_effect"
	ActionRepinGuidance       = "repin_guidance"
)

// Hold decisions beyond retry/abandon.
const (
	// DecisionRestart drops the current attempt and starts a new one from
	// the current integration tip.
	DecisionRestart = "restart"
)

// Route records one router decision in a task's history.
type Route struct {
	Seq       int64         `json:"seq"`
	Class     string        `json:"class"`
	Action    string        `json:"action"`
	Bucket    string        `json:"bucket,omitempty"`
	Signature digest.Digest `json:"signature"`
}

// Adoption is what the run controller adopted for a task.
type Adoption struct {
	Seq             int64                    `json:"seq"`
	At              time.Time                `json:"at"`
	Attempt         string                   `json:"attempt"`
	Snapshot        string                   `json:"snapshot"`
	SnapshotBase    string                   `json:"snapshot_base"`
	Tree            string                   `json:"tree"`
	PatchID         string                   `json:"patch_id,omitempty"`
	ContractDigests map[string]digest.Digest `json:"contract_digests,omitempty"`
}

// TaskView is the derived view of one task.
type TaskView struct {
	ID             string    `json:"id"`
	State          TaskState `json:"state"`
	WaitReason     string    `json:"wait_reason,omitempty"`
	AllowedActions []string  `json:"allowed_actions"`
	BlockedReasons []string  `json:"blocked_reasons"`

	Attempt   string `json:"attempt,omitempty"`
	AttemptN  int    `json:"attempt_n"`
	BaseSHA   string `json:"base_sha,omitempty"`
	Branch    string `json:"branch,omitempty"`
	Binding   string `json:"binding,omitempty"`
	Workspace string `json:"workspace,omitempty"`
	// Account and QuotaKey are where the rule sent the attempt
	// (DispatchReservedPayload); empty when the binding alone was chosen.
	Account  string `json:"account,omitempty"`
	QuotaKey string `json:"quota_key,omitempty"`
	// Choice is how the task's workers compared when Binding was reserved, or
	// when the task was handed off to it; nil when they were not compared.
	Choice *DispatchChoice `json:"choice,omitempty"`

	// TurnOpen is true while a worker turn is in flight (instruction sent,
	// no completion report yet).
	TurnOpen bool `json:"turn_open,omitempty"`
	// TurnRequest is the request ID of the instruction that opened the
	// current turn ("start:<attempt>" or the repair's "<attempt>:<seq>").
	TurnRequest string `json:"turn_request,omitempty"`
	// AgentStopped is true once the engine stopped the agent of the attempt's
	// session (StoppedAgent), until a new session carries on.
	AgentStopped bool `json:"agent_stopped,omitempty"`
	// ReadyToFreeze is true after a "done" report until the candidate is
	// frozen.
	ReadyToFreeze bool `json:"ready_to_freeze,omitempty"`
	// RepairPending is true after a repair-type route until the brief is
	// sent; DeferredRepair notes that sending was held back.
	RepairPending  bool   `json:"repair_pending,omitempty"`
	RepairAction   string `json:"repair_action,omitempty"`
	DeferredRepair bool   `json:"deferred_repair,omitempty"`
	// Resuming is true from a hold or clarification resolved with retry
	// until the instruction that continues the attempt is sent. A held or
	// waiting task holds no worker slot, so its resume takes one again:
	// WaitCapacity is set while all slots are taken (B12 F11).
	Resuming     bool `json:"resuming,omitempty"`
	WaitCapacity bool `json:"wait_capacity,omitempty"`

	LastReport string `json:"last_report,omitempty"`
	// Said is what the worker wrote when it stopped for the owner, while the
	// task is held or waits for that: its question, or why it could not go on
	// (StoppedSaying). The hold reason is the host's word, this is the worker's.
	Said           string   `json:"worker_said,omitempty"`
	ScopeExtension []string `json:"scope_extension,omitempty"`
	// OpenIssues are what the attempt's worker said it left open.
	OpenIssues []OpenIssue `json:"open_issues,omitempty"`
	// DecideSince is the fact since which something of them waits for the
	// owner's decision, 0 when nothing does. It stays while the worker writes
	// its list again, each time in other words: the owner is called once.
	DecideSince int64 `json:"decide_since,omitempty"`
	// PassedOn is what the attempt's worker was told of what other tasks left
	// in the files it may change, PassedOver how much more there was.
	PassedOn   []PassedIssue `json:"passed_on,omitempty"`
	PassedOver int           `json:"passed_over,omitempty"`
	// ApprovedScope is the write scope the owner added (D11).
	ApprovedScope []string `json:"approved_scope,omitempty"`

	FreezeN      int    `json:"freeze_n"`
	Snapshot     string `json:"snapshot,omitempty"`
	SnapshotTree string `json:"snapshot_tree,omitempty"`
	SnapshotBase string `json:"snapshot_base,omitempty"`
	ValidationID string `json:"validation_id,omitempty"`
	ReviewID     string `json:"review_id,omitempty"`
	ReviewOK     bool   `json:"review_ok,omitempty"`
	// Review says who made the review ReviewID, and of whose work.
	Review *ReviewParties `json:"review,omitempty"`

	// RoutingCause is the seq of the failure fact the router must decide on.
	RoutingCause int64 `json:"routing_cause,omitempty"`
	RoutingType  Type  `json:"routing_type,omitempty"`

	Routes []Route `json:"routes"`
	// Abandoned is set when the owner gave the task up (or a task it
	// depends on); it no longer blocks the final package.
	Abandoned         bool      `json:"abandoned,omitempty"`
	HoldReason        string    `json:"hold_reason,omitempty"`
	HoldClass         string    `json:"hold_class,omitempty"`
	Reopens           int       `json:"reopens"`
	Adopted           *Adoption `json:"adopted,omitempty"`
	IntegratedVersion int       `json:"integrated_version,omitempty"`
	LastSeq           int64     `json:"last_seq"`
}

// LimitKey names the subscription limit the attempt uses: the one the rule
// chose it by, else its binding. The run's breakers and its count of workers
// per account go by it.
func (t *TaskView) LimitKey() string {
	if t.QuotaKey != "" {
		return t.QuotaKey
	}
	return t.Binding
}

// ManifestView is the run's integration manifest as seen in the facts.
type ManifestView struct {
	Version int `json:"version"`
	// Base is the commit the items are on: the plan base, or the commit
	// the target moved to once the run was rebuilt there (draft 8.5).
	Base             string   `json:"base,omitempty"`
	Tip              string   `json:"tip,omitempty"`
	Tree             string   `json:"tree,omitempty"`
	Items            []string `json:"items"`
	ValidatedVersion int      `json:"validated_version"`
	LastOutcome      string   `json:"last_outcome,omitempty"`
	// LastAttributedTo is the task a failed integration validation of
	// ValidatedVersion was attributed to (empty: not attributable).
	LastAttributedTo string `json:"last_attributed_to,omitempty"`
	PassedVersion    int    `json:"passed_version"`
	FinalVersion     int    `json:"final_version"`
	FinalOutcome     string `json:"final_outcome,omitempty"`
}

// RunView is the derived view of a run.
type RunView struct {
	ID             string   `json:"id"`
	ProjectID      string   `json:"project_id,omitempty"`
	TargetRef      string   `json:"target_ref,omitempty"`
	Phase          string   `json:"phase"`
	WaitReason     string   `json:"wait_reason,omitempty"`
	AllowedActions []string `json:"allowed_actions"`
	BlockedReasons []string `json:"blocked_reasons"`
	// DecisionsClosed is true when it is too late to answer what a worker left
	// to decide: the final package holds it as it is, or the run is over.
	DecisionsClosed bool `json:"decisions_closed,omitempty"`

	Created    bool          `json:"created"`
	PlanDigest digest.Digest `json:"plan_digest,omitempty"`
	PlanSeq    int64         `json:"plan_seq,omitempty"`
	// PlanApprovable is the lint verdict of the latest plan.
	PlanApprovable bool `json:"plan_approvable"`
	PlanApproved   bool `json:"plan_approved"`
	// PlanRequestRevision is the request revision the plan was made for;
	// RequestRevision is the current one. A plan for an older revision is
	// stale and cannot be approved (AT71).
	PlanRequestRevision int    `json:"plan_request_revision,omitempty"`
	RequestRevision     int    `json:"request_revision,omitempty"`
	OwnerPolicyVersion  string `json:"owner_policy_version,omitempty"`
	BaseSHA             string `json:"base_sha,omitempty"`
	// QueuedBehind is the run this one waits behind while it is queued for
	// its target (D22); empty once its turn came.
	QueuedBehind string `json:"queued_behind,omitempty"`
	// PlanBaseStale is true when the run's turn came after the target had
	// moved: its plan is for an older commit and has to be proposed again.
	PlanBaseStale bool `json:"plan_base_stale,omitempty"`
	// Policy is the owner policy the run was approved under (and the change
	// the host has made to it since, while the owner has not decided).
	Policy *PolicyView `json:"policy,omitempty"`
	// Unmanaged lists activity in the project that the run did not do,
	// seen while the run was open (draft 8.6).
	Unmanaged []UnmanagedNote `json:"unmanaged,omitempty"`
	// Guidance is the guidance snapshot pinned when the run was created
	// (D18); nil for a project without guidance documents.
	Guidance *GuidanceView `json:"guidance,omitempty"`
	// Migration is a new plan version proposed for the approved run, or
	// approved and waiting for its safe point (draft 7.5); nil otherwise.
	Migration *MigrationView `json:"migration,omitempty"`
	// Migrations are the plan versions the run moved to, oldest first.
	Migrations []MigrationNote `json:"migrations,omitempty"`

	BaselineID      string `json:"baseline_id,omitempty"`
	BaselineOutcome string `json:"baseline_outcome,omitempty"`
	BaselineSeq     int64  `json:"baseline_seq,omitempty"`

	Manifest ManifestView `json:"manifest"`

	FinalPackage    *FinalPackageBuiltPayload `json:"final_package,omitempty"`
	FinalPackageSeq int64                     `json:"final_package_seq,omitempty"`
	ApplyApproved   *ApplyApprovedPayload     `json:"apply_approved,omitempty"`
	ApplyFailed     string                    `json:"apply_failed,omitempty"`
	// ApplyHint says what the owner can do after the last apply failed
	// (B12 F18); nil when there is nothing to add to the reason.
	ApplyHint *ApplyHint `json:"apply_hint,omitempty"`
	// ResultBranch is the branch an A3 apply makes at the package's tip,
	// leaving the target as it is; set while the run has a final package.
	ResultBranch string            `json:"result_branch,omitempty"`
	Applied      bool              `json:"applied"`
	Cancelled    bool              `json:"cancelled"`
	HoldReason   string            `json:"hold_reason,omitempty"`
	Breakers     map[string]string `json:"breakers"`
	// BreakerResetAt is the announced reset time of a limited account.
	BreakerResetAt map[string]time.Time `json:"breaker_reset_at"`
	// Unusable are the workers whose model could not be used in this run.
	Unusable       []UnusableWorker `json:"unusable,omitempty"`
	UnknownEffects []string         `json:"unknown_effects"`
	LastSeq        int64            `json:"last_seq"`
}

// States of a plan migration.
const (
	// MigrationStateProposed: the new plan waits for the owner. The run goes
	// on under the plan in force.
	MigrationStateProposed = "proposed"
	// MigrationStateApproved: the owner approved it. The run starts nothing
	// new until the open turns of the affected tasks have ended; then the
	// manifest is rebuilt and the new plan is in force (PlanMigrated).
	MigrationStateApproved = "approved"
)

// MigrationView is a plan migration that is not in force yet.
type MigrationView struct {
	State           string        `json:"state"`
	PlanDigest      digest.Digest `json:"plan_digest"`
	PlanSeq         int64         `json:"plan_seq"`
	Approvable      bool          `json:"approvable"`
	RequestRevision int           `json:"request_revision"`
	ApprovedSeq     int64         `json:"approved_seq,omitempty"`
	// Preview is what approving does: computed from the run as it is now
	// while proposed (the approval names PreviewDigest), the approved one
	// once approved.
	Preview       *MigrationPreview `json:"preview,omitempty"`
	PreviewDigest digest.Digest     `json:"preview_digest,omitempty"`
	// Waiting are the affected tasks whose open turn the approved migration
	// waits for.
	Waiting []string `json:"waiting,omitempty"`
	// Guidance is set when this is not a new plan version but the run
	// starting its work over for a guidance re-pin (AT08): the digest the
	// owner pinned. PlanDigest is then the plan in force.
	Guidance digest.Digest `json:"guidance,omitempty"`
}

// MigrationNote is one plan migration the run went through, or one guidance
// re-pin that made it start work over (Guidance set, From and To the same).
type MigrationNote struct {
	From     digest.Digest `json:"from"`
	To       digest.Digest `json:"to"`
	Seq      int64         `json:"seq"`
	Reset    []string      `json:"reset"`
	Removed  []string      `json:"removed"`
	New      []string      `json:"new"`
	Guidance digest.Digest `json:"guidance,omitempty"`
}

// PolicyView is the owner policy of a run.
type PolicyView struct {
	Version string        `json:"version,omitempty"`
	Digest  digest.Digest `json:"digest"`
	Seq     int64         `json:"seq"`
	// Changed is what the host enforces now, when that is not this policy.
	Changed *PolicyChange `json:"changed,omitempty"`
}

// PolicyChange is the policy a host changed to under an open run.
type PolicyChange struct {
	Version string        `json:"version,omitempty"`
	Digest  digest.Digest `json:"digest"`
	Seq     int64         `json:"seq"`
}

// Kinds of apply hint.
const (
	// ApplyHintTargetMoved: the target is no longer at the approved base.
	// No apply mode takes the package then (A3 too checks the base). The
	// run is rebuilt on the commit the target is at (ApplyHintRebased);
	// the owner may instead put the target back and approve the package as
	// it is, or cancel the run.
	ApplyHintTargetMoved = "target_moved"
	// ApplyHintRebased: the run was rebuilt on the commit the target moved
	// to (At, from Base) and is validated again; a new package follows.
	// Its Text says whether that package is ready (B12 F24).
	ApplyHintRebased = "rebased"
	// ApplyHintRebaseFailed: the rebuild on At conflicted or did not pass
	// (Reason); the run stays on Base.
	ApplyHintRebaseFailed = "rebase_failed"
	// ApplyHintOtherMode: the pre-check refused the mode; another mode
	// (Mode, so far A3) would not touch what was in the way.
	ApplyHintOtherMode = "other_mode"
)

// ApplyHint is the next step after a failed apply.
type ApplyHint struct {
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"`
	// Base is the approved base; At is where the target was found (empty
	// when the target ref did not exist).
	Base string `json:"base,omitempty"`
	At   string `json:"at,omitempty"`
	Mode string `json:"mode,omitempty"`
	// Stage, Reason and Paths say why a rebuild failed.
	Stage  string   `json:"stage,omitempty"`
	Reason string   `json:"reason,omitempty"`
	Paths  []string `json:"paths,omitempty"`
	// Text says the same in a sentence (for logs and command lines).
	Text string `json:"text"`
}

// UnmanagedNote is one piece of unmanaged activity.
type UnmanagedNote struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Detail string `json:"detail"`
	Seq    int64  `json:"seq"`
}

// GuidanceView is a run's pinned guidance: what its workers were given and
// have to echo. The text itself stays in the GuidancePinned fact.
type GuidanceView struct {
	Digest    digest.Digest     `json:"digest"`
	Sources   []guidance.Source `json:"sources"`
	Truncated bool              `json:"truncated,omitempty"`
	Seq       int64             `json:"seq"`
	// RepinnedFrom is the snapshot this one replaced when the owner pinned
	// the documents again (AT08); empty for the snapshot the run began with.
	RepinnedFrom digest.Digest `json:"repinned_from,omitempty"`
	// Drift is set while the documents differ from the snapshot. The run
	// keeps the snapshot; a change applies to the next run, or to this one
	// when the owner pins the documents again (repin_guidance).
	Drift *GuidanceDrift `json:"drift,omitempty"`
}

// GuidanceDrift is how the guidance documents differ from a run's snapshot.
type GuidanceDrift struct {
	Current digest.Digest `json:"current,omitempty"`
	Changed []string      `json:"changed,omitempty"`
	Reason  string        `json:"reason,omitempty"`
	Seq     int64         `json:"seq"`
	// Impact is what pinning the documents again does to the run as it is
	// now, and ImpactDigest names it in the command (set while
	// repin_guidance is allowed).
	Impact       *MigrationPreview `json:"impact,omitempty"`
	ImpactDigest digest.Digest     `json:"impact_digest,omitempty"`
}

// RepinImpact is what pinning the guidance again does to a run (AT08). The
// run does not mix guidance versions (D18), so every task that has work
// under the old snapshot (an attempt, an adoption, an integrated item) drops
// it and starts again: listed as Stale, with the attempts that end (Stop)
// and the items that leave the manifest. Tasks without work only get the new
// text when they start (Carried). The plan stays the same.
func RepinImpact(p Projection) MigrationPreview {
	r := p.Run
	pv := MigrationPreview{From: r.PlanDigest, To: r.PlanDigest, Carried: []string{}, Changed: []string{}, Removed: []string{},
		New: []string{}, Stale: []string{}, Stop: []string{}, ManifestRemove: []string{}}
	for _, t := range p.Tasks {
		if t.Attempt == "" && t.Adopted == nil && t.IntegratedVersion == 0 {
			pv.Carried = append(pv.Carried, t.ID)
			continue
		}
		pv.Stale = append(pv.Stale, t.ID)
		if t.Attempt != "" && (t.Adopted == nil || t.Adopted.Attempt != t.Attempt) {
			pv.Stop = append(pv.Stop, t.ID+"/"+t.Attempt)
		}
	}
	pv.ManifestRemove = append(pv.ManifestRemove, r.Manifest.Items...)
	return pv
}

// repinBlocked says why the guidance cannot be pinned again now ("" when it
// can). A run without a snapshot, or whose documents are what it pinned, has
// nothing to pin again and gets no reason either (ok false).
func repinBlocked(r *RunView) (reason string, ok bool) {
	g := r.Guidance
	if g == nil || g.Drift == nil {
		return "", false
	}
	switch r.Phase {
	case PhaseApplied, PhaseCancelled:
		return "", false
	case PhaseQueued:
		return "a queued run pins the documents as they are when its turn comes", false
	case PhaseApplying:
		return "the apply is approved", false
	case PhaseRecovering:
		return "effects need an owner verdict first", false
	}
	switch {
	case g.Drift.Current == "":
		return "the documents cannot be read: " + g.Drift.Reason, false
	case r.ApplyApproved != nil:
		return "the apply is approved", false
	case r.Migration != nil && r.Migration.State == MigrationStateApproved:
		return "the run is starting work over for an approved change", false
	case r.Migration != nil:
		return "a plan version is proposed; approve or withdraw it first", false
	}
	return "", true
}

// Projection is the derived state of one run.
type Projection struct {
	Run   RunView    `json:"run"`
	Tasks []TaskView `json:"tasks"`
}

// Task returns the view of task id, or nil.
func (p Projection) Task(id string) *TaskView {
	for i := range p.Tasks {
		if p.Tasks[i].ID == id {
			return &p.Tasks[i]
		}
	}
	return nil
}

// Derive replays the facts of one run into a Projection. pl is the plan of
// the latest PlanProposed fact (nil before a plan exists). The result is a
// pure function of the inputs.
func Derive(facts []Fact, pl *plan.Plan) Projection {
	d := deriver{pl: pl, tasks: map[string]*TaskView{}, began: map[string]int64{}, in: map[string]integrated{}, changed: map[string][]string{},
		openTold: map[string]bool{}, blocking: map[string]map[string]bool{}, said: map[int64]string{}}
	d.p.Run.Breakers = map[string]string{}
	d.p.Run.BreakerResetAt = map[string]time.Time{}
	d.p.Run.UnknownEffects = []string{}
	d.p.Run.Manifest.Items = []string{}
	if pl != nil {
		d.p.Run.BaseSHA = pl.Base.ExpectedTargetSHA
		d.p.Run.Manifest.Base = pl.Base.ExpectedTargetSHA
		for _, t := range pl.Tasks {
			tv := &TaskView{ID: t.ID, State: StatePending, Routes: []Route{}}
			d.tasks[t.ID] = tv
			d.order = append(d.order, t.ID)
		}
	}
	for _, f := range facts {
		if d.p.Run.ID == "" {
			d.p.Run.ID = f.RunID
		}
		if f.RunID != d.p.Run.ID {
			continue
		}
		d.apply(f)
		d.p.Run.LastSeq = f.Seq
	}
	d.resolve()
	d.phase()
	d.openDecisions()
	d.changedSince()
	if d.p.Run.FinalPackage != nil {
		d.p.Run.ResultBranch = ResultBranch(d.p.Run.ID)
	}
	for _, id := range d.order {
		d.p.Tasks = append(d.p.Tasks, *d.tasks[id])
	}
	if d.p.Tasks == nil {
		d.p.Tasks = []TaskView{}
	}
	// Pinning the guidance again (AT08): offered while the documents differ
	// from the snapshot, with what it does to the run as it is now.
	r := &d.p.Run
	if reason, ok := repinBlocked(r); ok {
		impact := RepinImpact(d.p)
		r.Guidance.Drift.Impact, r.Guidance.Drift.ImpactDigest = &impact, digest.MustOf(impact)
		r.AllowedActions = append(r.AllowedActions, ActionRepinGuidance)
	} else if reason != "" {
		r.BlockedReasons = append(r.BlockedReasons, ActionRepinGuidance+": "+reason)
	}
	return d.p
}

type deriver struct {
	pl    *plan.Plan
	p     Projection
	tasks map[string]*TaskView
	order []string
	// For changedSince: when each task's attempt was reserved (its base is the
	// tip of then), what is integrated of each task and since when, and what
	// each candidate changed.
	began   map[string]int64
	in      map[string]integrated
	changed map[string][]string
	// For the open issues of a task's attempt: whether its last instruction
	// asked for the whole list (RepairSentPayload.OpenTold), and which findings
	// of its last review its worker may dispute (blockingFindings).
	openTold map[string]bool
	// The final package holds the run as it is.
	packaged bool
	blocking map[string]map[string]bool
	// What the reports of workers that stopped said, by the report's fact.
	said map[int64]string
}

// integrated is the snapshot of a task the manifest holds.
type integrated struct {
	seq      int64
	snapshot string
}

// integrate notes that the manifest holds the task's adopted snapshot.
func (d *deriver) integrate(t *TaskView, seq int64) {
	if t.Adopted != nil {
		d.in[t.ID] = integrated{seq: seq, snapshot: t.Adopted.Snapshot}
	}
}

// ResultBranch is the branch an A3 apply of run runID makes.
func ResultBranch(runID string) string { return "refs/heads/ao/result/" + runID }

// decode is Decode that ignores malformed payloads (Store validated JSON).
// applyHint reads the next step out of a failed apply. A failure recorded
// before hints were kept gives none.
func applyHint(runID string, pl ApplyResultPayload) *ApplyHint {
	switch {
	case pl.TargetMoved:
		return &ApplyHint{Kind: ApplyHintTargetMoved, Target: pl.Target, Base: pl.Old, At: pl.TargetAt, Text: pl.Suggestion}
	case pl.Suggestion == "A3":
		return &ApplyHint{Kind: ApplyHintOtherMode, Target: pl.Target, Mode: pl.Suggestion,
			Text: "approve again as A3: only the result branch " + ResultBranch(runID) + " is made and " + pl.Target + " is not touched"}
	}
	return nil
}

// rebasedHintText says the run was rebuilt on the commit the target moved
// to, and what comes next: validation there, then the new package's
// approval once the package is ready (B12 F24).
func rebasedHintText(target, at string, ready bool) string {
	moved := target + " moved to " + shortSHA(at) + ": the run was rebuilt on it and "
	if ready {
		return moved + "validated again; the new package is ready: approve it, or cancel the run"
	}
	return moved + "is validated again; approve the new package when it is ready, or cancel the run"
}

func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func decode[T any](f Fact) T {
	v, _ := Decode[T](f)
	return v
}

func (d *deriver) task(f Fact) *TaskView {
	t := d.tasks[f.TaskID]
	// An answer to what a worker left to decide does not move the task: a
	// decision on its hold that was made meanwhile is not a stale one.
	if t != nil && f.Type != DecisionAnswered {
		t.LastSeq = f.Seq
	}
	return t
}

// decides notes since when something the task's worker left waits for the
// owner's decision.
func (t *TaskView) decides(seq int64) {
	switch {
	case !slices.ContainsFunc(t.OpenIssues, OpenIssue.Waits):
		t.DecideSince = 0
	case t.DecideSince == 0:
		t.DecideSince = seq
	}
}

// current reports whether attempt-scoped fact f belongs to the task's
// current attempt (generation fencing: late results of an old attempt are
// ignored).
func current(t *TaskView, attempt string) bool {
	return t != nil && attempt != "" && attempt == t.Attempt
}

func (d *deriver) apply(f Fact) {
	r := &d.p.Run
	switch f.Type {
	case RunCreated:
		pl := decode[RunCreatedPayload](f)
		r.Created, r.ProjectID, r.TargetRef, r.RequestRevision = true, pl.ProjectID, pl.TargetRef, pl.RequestRevision
	case PolicyPinned:
		pl := decode[PolicyPinnedPayload](f)
		was := r.Policy
		r.Policy = &PolicyView{Version: pl.Version, Digest: pl.Digest, Seq: f.Seq}
		if was != nil && was.Digest != pl.Digest {
			// The owner lets the run go on under another policy. What the
			// run would apply is judged again under it: the final validation
			// runs again, the package is built again, and an approval of the
			// old package does not carry over.
			r.Manifest.FinalVersion, r.Manifest.FinalOutcome = 0, ""
			r.FinalPackage, r.FinalPackageSeq, r.ApplyApproved = nil, 0, nil
		}
	case PolicyChanged:
		pl := decode[PolicyChangedPayload](f)
		if r.Policy != nil {
			r.Policy.Changed = nil
			if pl.To != r.Policy.Digest {
				r.Policy.Changed = &PolicyChange{Version: pl.ToVersion, Digest: pl.To, Seq: f.Seq}
			}
		}
	case UnmanagedObserved:
		pl := decode[UnmanagedObservedPayload](f)
		r.Unmanaged = append(r.Unmanaged, UnmanagedNote{Kind: pl.Kind, ID: pl.ID, Detail: pl.Detail, Seq: f.Seq})
	case RunQueued:
		r.QueuedBehind = decode[RunQueuedPayload](f).Behind
	case RunDequeued:
		r.QueuedBehind, r.PlanBaseStale = "", decode[RunDequeuedPayload](f).BaseStale
	case GuidancePinned:
		pl := decode[GuidancePinnedPayload](f)
		r.Guidance = &GuidanceView{Digest: pl.Digest, Sources: pl.Sources, Truncated: pl.Truncated, Seq: f.Seq}
		if rp := pl.Repin; rp != nil {
			r.Guidance.RepinnedFrom = rp.From
			if r.PlanApproved && r.Migration == nil && len(rp.Impact.Affected()) > 0 {
				// The work done under the old snapshot is dropped and done
				// again: the run follows the impact like an approved migration
				// to the plan in force (nothing new starts, open turns end, the
				// items leave the manifest, PlanMigrated starts the tasks over).
				impact := rp.Impact
				r.Migration = &MigrationView{State: MigrationStateApproved, PlanDigest: r.PlanDigest, PlanSeq: r.PlanSeq,
					Approvable: r.PlanApprovable, RequestRevision: r.PlanRequestRevision, ApprovedSeq: f.Seq,
					Preview: &impact, PreviewDigest: rp.ImpactDigest, Guidance: pl.Digest}
			}
		}
	case GuidanceDrifted:
		pl := decode[GuidanceDriftedPayload](f)
		if r.Guidance != nil {
			r.Guidance.Drift = nil
			if pl.Current != r.Guidance.Digest {
				r.Guidance.Drift = &GuidanceDrift{Current: pl.Current, Changed: pl.Changed, Reason: pl.Reason, Seq: f.Seq}
			}
		}
	case RequestRevised:
		pl := decode[RequestRevisedPayload](f)
		r.RequestRevision = pl.Revision
	case PlanProposed:
		pl := decode[PlanProposedPayload](f)
		if r.PlanApproved {
			if pl.Withdraw {
				// The plan in force proposed again: the proposal is withdrawn.
				if r.Migration != nil && r.Migration.State == MigrationStateProposed {
					r.Migration = nil
				}
				break
			}
			// A new version for a running run: a migration proposal. It
			// replaces a proposal that was not approved; the plan in force
			// stays until a migration is done.
			if r.Migration == nil || r.Migration.State == MigrationStateProposed {
				r.Migration = &MigrationView{State: MigrationStateProposed, PlanDigest: pl.PlanDigest, PlanSeq: f.Seq,
					Approvable: pl.Approvable, RequestRevision: pl.RequestRevision, Preview: pl.Migration}
			}
			break
		}
		r.PlanDigest, r.PlanSeq, r.PlanApprovable = pl.PlanDigest, f.Seq, pl.Approvable
		r.PlanRequestRevision, r.OwnerPolicyVersion = pl.RequestRevision, pl.OwnerPolicyVersion
		// A plan proposed after the run's turn came is for the target as it is.
		r.PlanBaseStale = false
		if r.RequestRevision == 0 {
			r.RequestRevision = pl.RequestRevision
		}
		r.PlanApproved = false
	case PlanApproved:
		pl := decode[PlanApprovedPayload](f)
		if pl.PlanDigest == r.PlanDigest {
			r.PlanApproved = true
			for _, t := range d.tasks {
				if t.State == StatePending {
					t.State = stateWaiting
				}
			}
		}
	case MigrationApproved:
		pl := decode[MigrationApprovedPayload](f)
		if m := r.Migration; m != nil && m.State == MigrationStateProposed && m.PlanDigest == pl.PlanDigest {
			prev := pl.Preview
			m.State, m.ApprovedSeq, m.Preview, m.PreviewDigest = MigrationStateApproved, f.Seq, &prev, pl.PreviewDigest
		}
	case PlanMigrated:
		pl := decode[PlanMigratedPayload](f)
		var changed map[string]bool
		if m := r.Migration; m != nil {
			r.PlanApprovable, r.PlanRequestRevision = m.Approvable, m.RequestRevision
			if m.Preview != nil {
				changed = map[string]bool{}
				for _, id := range m.Preview.Changed {
					changed[id] = true
				}
			}
		}
		r.PlanDigest, r.PlanSeq, r.Migration = pl.To, pl.PlanSeq, nil
		r.Migrations = append(r.Migrations, MigrationNote{From: pl.From, To: pl.To, Seq: f.Seq, Reset: pl.Reset, Removed: pl.Removed, New: pl.New,
			Guidance: pl.Guidance})
		for _, id := range pl.Reset {
			t := d.tasks[id]
			if t == nil {
				continue
			}
			// The task starts again: its attempt is fenced (anything it still
			// reports is ignored and nothing of it is adopted), its result
			// left the manifest. What it consumed stays in the budget.
			scope := t.ApprovedScope
			if changed[id] {
				scope = nil // granted for the old definition
			}
			*t = TaskView{ID: t.ID, State: stateWaiting, Routes: t.Routes, Reopens: t.Reopens, AttemptN: t.AttemptN,
				ApprovedScope: scope, LastSeq: f.Seq}
		}
		// The package names the plan it was built under: it is built again.
		r.FinalPackage, r.FinalPackageSeq = nil, 0
	case CancelRequested:
		r.Cancelled = true
	case BaselineCompleted:
		pl := decode[ValidationPayload](f)
		r.BaselineID, r.BaselineOutcome, r.BaselineSeq = pl.ValidationID, pl.Outcome, f.Seq
	case ProviderLimited:
		pl := decode[ProviderLimitedPayload](f)
		r.Breakers[pl.Account] = pl.State
		delete(r.BreakerResetAt, pl.Account)
		if pl.State == BreakerLimited && pl.ResetAt != nil {
			r.BreakerResetAt[pl.Account] = pl.ResetAt.UTC()
		}
	case EffectResolved:
		pl := decode[EffectResolvedPayload](f)
		r.UnknownEffects = removeString(r.UnknownEffects, pl.EffectID)
		if pl.Status == "unknown" {
			r.UnknownEffects = append(r.UnknownEffects, pl.EffectID)
		}
	case IntegrationItemApplied:
		pl := decode[IntegrationPayload](f)
		d.setManifest(pl)
		if t := d.task(f); t != nil {
			t.State, t.IntegratedVersion = StateIntegrated, pl.Version
			d.integrate(t, f.Seq)
		}
	case ManifestRebuilt:
		pl := decode[IntegrationPayload](f)
		d.setManifest(pl)
		if pl.RebasedFrom != "" {
			r.ApplyHint = &ApplyHint{Kind: ApplyHintRebased, Target: r.TargetRef, Base: pl.RebasedFrom, At: pl.Base,
				Text: rebasedHintText(r.TargetRef, pl.Base, false)}
		}
		for _, id := range pl.Items {
			if t := d.tasks[id]; t != nil {
				t.IntegratedVersion = pl.Version
			}
		}
		for _, id := range pl.Removed {
			if t := d.tasks[id]; t != nil {
				t.IntegratedVersion = 0
				delete(d.in, id)
				if t.State == StateIntegrated {
					t.State = stateWaiting
				}
			}
		}
		for _, id := range pl.Replaced {
			if t := d.tasks[id]; t != nil && t.State == StateAdopted {
				t.State = StateIntegrated
				d.integrate(t, f.Seq)
			}
		}
	case TargetRebaseFailed:
		pl := decode[TargetRebaseFailedPayload](f)
		r.ApplyHint = &ApplyHint{Kind: ApplyHintRebaseFailed, Target: pl.Target, Base: pl.Base, At: pl.At, Stage: pl.Stage,
			Reason: pl.Reason, Paths: pl.Paths, Text: pl.Suggestion}
	case IntegrationValidated:
		pl := decode[ValidationPayload](f)
		m := &r.Manifest
		if pl.Final {
			m.FinalVersion, m.FinalOutcome = pl.Version, pl.Outcome
			break
		}
		m.ValidatedVersion, m.LastOutcome, m.LastAttributedTo = pl.Version, pl.Outcome, pl.AttributedTo
		if pl.Outcome == "pass" && pl.Version > m.PassedVersion {
			m.PassedVersion = pl.Version
		}
	case FinalPackageBuilt:
		pl := decode[FinalPackageBuiltPayload](f)
		r.FinalPackage, r.FinalPackageSeq = &pl, f.Seq
		// A package built after a failed apply (the run was rebuilt on the
		// moved target) waits for its own approval: the failure was of the
		// package before (B12 F21). The hint keeps what happened.
		r.ApplyFailed = ""
	case ApplyApproved:
		pl := decode[ApplyApprovedPayload](f)
		r.ApplyApproved, r.ApplyFailed, r.ApplyHint = &pl, "", nil
		if r.Migration != nil && r.Migration.State == MigrationStateProposed {
			// What is applied is the package of the plan in force: a
			// migration that was not approved lapses.
			r.Migration = nil
		}
	case ApplyCompleted:
		r.Applied, r.ApplyHint = true, nil
	case ApplyFailed:
		pl := decode[ApplyResultPayload](f)
		r.ApplyFailed, r.ApplyApproved, r.ApplyHint = pl.Reason, nil, applyHint(r.ID, pl)
	case HoldRaised:
		pl := decode[HoldRaisedPayload](f)
		if f.TaskID == "" {
			r.HoldReason = pl.Reason
			break
		}
		if t := d.task(f); t != nil {
			t.State, t.HoldReason, t.HoldClass, t.Said, t.Resuming = StateHeld, pl.Reason, pl.Class, "", false
		}
	case HoldResolved:
		pl := decode[HoldResolvedPayload](f)
		if f.TaskID == "" {
			r.HoldReason = ""
			// Retrying a run held on its integration validation validates
			// the same manifest version again.
			if m := &r.Manifest; m.Version > 0 && m.ValidatedVersion == m.Version && m.LastOutcome != "pass" && m.LastAttributedTo == "" {
				m.ValidatedVersion = m.Version - 1
			}
			break
		}
		if t := d.task(f); t != nil && (t.State == StateHeld || t.State == StateWaitingInput) {
			heldOn := t.HoldReason
			t.HoldReason, t.HoldClass, t.Said = "", "", ""
			if strings.HasPrefix(heldOn, HoldNoWorker) && pl.Decision != DecisionAbandon {
				d.tryWorkersAgain(t.ID)
			}
			switch pl.Decision {
			case DecisionAbandon:
				t.Attempt, t.RepairPending, t.TurnOpen, t.DeferredRepair = "", false, false, false
				if t.IntegratedVersion > 0 && containsString(r.Manifest.Items, t.ID) {
					// Give up the rework; the integrated result stays.
					t.State = StateIntegrated
				} else {
					t.State, t.Abandoned = StateCancelled, true
				}
			case DecisionRestart:
				t.State, t.Attempt = stateWaiting, ""
			default: // retry: continue the attempt when there is one
				if strings.HasPrefix(heldOn, HoldReviewer) && t.Attempt != "" && t.Snapshot != "" {
					// The candidate is validated and waits only for its review.
					t.State = StateReviewing
				} else if t.Attempt != "" && t.Workspace != "" {
					t.State, t.RepairPending, t.RepairAction, t.Resuming = StateImplementing, true, ActRepair, true
					if strings.HasPrefix(heldOn, HoldPushGuard) || t.AgentStopped {
						// The running session's environment no longer
						// matches the git configuration, or its agent was
						// stopped: a new session.
						t.RepairAction = ActRotate
					}
				} else {
					t.State = stateWaiting
				}
			}
		}
	default:
		d.applyTask(f)
	}
}

func (d *deriver) setManifest(pl IntegrationPayload) {
	m := &d.p.Run.Manifest
	m.Version, m.Tip, m.Tree = pl.Version, pl.Tip, pl.Tree
	if pl.Base != "" {
		m.Base = pl.Base
	}
	m.Items = append([]string{}, pl.Items...)
}

func (d *deriver) applyTask(f Fact) {
	t := d.task(f)
	if t == nil {
		return
	}
	switch f.Type {
	case DispatchReserved:
		pl := decode[DispatchReservedPayload](f)
		*t = TaskView{ID: t.ID, State: StateReserved, Routes: t.Routes, Reopens: t.Reopens, ApprovedScope: t.ApprovedScope,
			Adopted: t.Adopted, IntegratedVersion: t.IntegratedVersion, LastSeq: f.Seq,
			Attempt: firstNonEmpty(f.AttemptID, pl.AttemptID), AttemptN: pl.N, BaseSHA: pl.BaseSHA, Branch: pl.Branch, Binding: pl.Binding,
			Account: pl.Account, QuotaKey: pl.QuotaKey, Choice: pl.Choice}
		d.began[t.ID] = f.Seq
		delete(d.openTold, t.ID)
		delete(d.blocking, t.ID)
	case ReservationReleased:
		pl := decode[ReservationReleasedPayload](f)
		if u := pl.Unusable; u != nil && !d.p.Run.CannotUse(u.Binding, u.Account) {
			d.p.Run.Unusable = append(d.p.Run.Unusable, *u)
		}
		if current(t, f.AttemptID) {
			// The attempt may have had a session and a first turn (Unusable).
			t.State, t.Attempt, t.TurnOpen, t.TurnRequest = stateWaiting, "", false, ""
		}
	case AttemptStarted:
		pl := decode[AttemptStartedPayload](f)
		if current(t, f.AttemptID) {
			t.State, t.Workspace, t.TurnOpen, t.TurnRequest = StateImplementing, pl.Workspace, true, "start:"+f.AttemptID
			t.PassedOn, t.PassedOver = pl.PassedOn, pl.PassedOver
		}
	case RepairSent:
		pl := decode[RepairSentPayload](f)
		if current(t, f.AttemptID) {
			t.State, t.TurnOpen, t.RepairPending, t.DeferredRepair, t.Resuming = StateImplementing, true, false, false, false
			t.TurnRequest, t.AgentStopped = pl.RequestID, false
			if pl.Workspace != "" {
				t.Workspace = pl.Workspace
			}
			t.PassedOn, t.PassedOver = append(t.PassedOn, pl.PassedOn...), t.PassedOver+pl.PassedOver
			d.openTold[t.ID] = pl.OpenTold
		}
	case RepairDeferred:
		if current(t, f.AttemptID) {
			t.DeferredRepair = true
		}
	case CompletionReported:
		d.said[f.Seq] = StoppedSaying(f)
		pl := decode[CompletionReportedPayload](f)
		if !current(t, f.AttemptID) {
			return
		}
		t.TurnOpen, t.LastReport, t.ScopeExtension = false, pl.Status, pl.ScopeExtension
		said := ReportedIssues(pl.Status, pl.Report, d.blocking[t.ID])
		before := t.OpenIssues
		if d.openTold[t.ID] {
			before = notReplaced(before, pl.Report)
		}
		t.OpenIssues = mergeIssues(before, said)
		t.decides(f.Seq)
		delete(d.openTold, t.ID)
		t.AgentStopped = pl.Stopped == StoppedAgent
		if limit := t.LimitKey(); pl.Signal == "quota" && limit != "" {
			d.p.Run.Breakers[limit] = BreakerLimited
			delete(d.p.Run.BreakerResetAt, limit)
			if pl.ResetAt != nil {
				d.p.Run.BreakerResetAt[limit] = pl.ResetAt.UTC()
			}
		}
		if pl.Status == ReportDone && pl.Signal == "" {
			t.State, t.ReadyToFreeze = StateImplementing, true
		} else {
			d.routing(t, f)
		}
	case CandidateFrozen:
		pl := decode[CandidateFrozenPayload](f)
		if !current(t, f.AttemptID) {
			return
		}
		d.changed[pl.Commit] = pl.Changed
		t.ReadyToFreeze, t.FreezeN = false, pl.N
		t.Snapshot, t.SnapshotTree, t.SnapshotBase = pl.Commit, pl.Tree, pl.Base
		t.ValidationID, t.ReviewID, t.ReviewOK, t.Review = "", "", false, nil
		if pl.Outcome == GatePass {
			t.State = StateValidating
		} else {
			d.routing(t, f)
		}
	case ValidationCompleted:
		pl := decode[ValidationPayload](f)
		if !current(t, f.AttemptID) || pl.Commit != t.Snapshot {
			return
		}
		t.ValidationID = pl.ValidationID
		if pl.Outcome == "pass" {
			t.State = StateReviewing
		} else {
			d.routing(t, f)
		}
	case ReviewCompleted:
		pl := decode[ReviewCompletedPayload](f)
		if !current(t, f.AttemptID) || pl.Snapshot != t.Snapshot {
			return
		}
		t.ReviewID, t.Review = pl.ReviewID, pl.Parties
		if pl.Valid {
			d.blocking[t.ID] = blockingFindings(pl.Triaged)
		}
		if pl.Valid && !pl.Blocking {
			t.State, t.ReviewOK = StateReviewing, true
		} else {
			t.ReviewOK = false
			d.routing(t, f)
		}
	case AdoptionDecided:
		pl := decode[AdoptionDecidedPayload](f)
		if !current(t, f.AttemptID) {
			return
		}
		if pl.Adopt {
			t.State = StateAdopted
			t.Adopted = &Adoption{Seq: f.Seq, At: f.At, Attempt: f.AttemptID, Snapshot: pl.Snapshot,
				SnapshotBase: pl.SnapshotBase, Tree: pl.Tree, PatchID: pl.PatchID, ContractDigests: pl.ContractDigests}
		} else {
			d.routing(t, f)
		}
	case RouteDecided:
		pl := decode[RouteDecidedPayload](f)
		t.Routes = append(t.Routes, Route{Seq: f.Seq, Class: pl.Class, Action: pl.Action, Bucket: pl.Bucket, Signature: pl.Signature})
		t.RoutingCause, t.RoutingType = 0, ""
		switch pl.Action {
		case ActRepair, ActRequestReport, ActRotate, ActHandoff:
			t.State, t.RepairPending, t.RepairAction = StateImplementing, true, pl.Action
			if pl.Action == ActHandoff && pl.Target != "" {
				// The attempt continues on another CLI binding (draft 11.3):
				// its next session, its account limit and its breaker are
				// that binding's from here on.
				t.Binding, t.Account, t.QuotaKey, t.Choice = pl.Target, pl.TargetAccount, pl.TargetQuotaKey, pl.Choice
			}
		case ActRetryValidation:
			t.State = StateValidating
		case ActReReview:
			t.State, t.ReviewOK = StateReviewing, false
			if pl.Refreeze {
				t.State, t.ReadyToFreeze = StateImplementing, true
			}
		case ActClarify:
			t.State, t.HoldReason = StateWaitingInput, "clarification"
		case ActReopen:
			t.State, t.Attempt = stateWaiting, ""
		case ActResolveConflict:
			// A new attempt on the current integration tip starts from the
			// adopted change merged there, conflicts marked (CL-104). The
			// adoption is kept: it is what the next attempt resolves.
			t.State, t.Attempt = stateWaiting, ""
		case ActReopenProducer:
			t.State, t.HoldReason, t.HoldClass = StateHeld, "waiting_producer:"+pl.Producer, pl.Class
		default: // hold, wait_quota, request_scope_extension
			t.State, t.HoldReason, t.HoldClass = StateHeld, holdReason(pl), pl.Class
		}
		if t.State == StateHeld || t.State == StateWaitingInput {
			t.Said = d.said[f.Cause]
		}
	case TaskReopened:
		pl := decode[TaskReopenedPayload](f)
		if pl.Bucket == "reopen" {
			t.Reopens++
		}
		t.State, t.Attempt, t.HoldReason, t.HoldClass, t.Said, t.Abandoned = stateWaiting, "", "", "", "", false
		t.RepairPending, t.DeferredRepair, t.TurnOpen, t.Resuming = false, false, false, false
	case DecisionAnswered:
		pl := decode[DecisionAnsweredPayload](f)
		for i := range t.OpenIssues {
			if is := &t.OpenIssues[i]; is.Decide && is.Text == pl.Decision {
				is.Answer, is.Earlier = pl.Answer, false
			}
		}
		t.decides(f.Seq)
	case StaleMarked:
		t.State = StateStale
	case ScopeExtensionApproved:
		pl := decode[ScopeExtensionApprovedPayload](f)
		for _, p := range pl.Paths {
			if !containsString(t.ApprovedScope, p) {
				t.ApprovedScope = append(t.ApprovedScope, p)
			}
		}
		sort.Strings(t.ApprovedScope)
	}
}

func holdReason(pl RouteDecidedPayload) string {
	if pl.Action == ActHold {
		return pl.Reason
	}
	return pl.Action
}

func (d *deriver) routing(t *TaskView, f Fact) {
	t.State, t.RoutingCause, t.RoutingType = StateRouting, f.Seq, f.Type
}

// holding reports whether the task holds its exclusive resources.
func holding(t *TaskView) bool {
	switch t.State {
	case StateReserved, StateImplementing, StateValidating, StateReviewing, StateRouting, StateAdopted:
		return true
	case StateHeld, StateWaitingInput:
		return t.Attempt != ""
	}
	return false
}

// WaitMigrationProposed is the wait reason of a task a proposed plan
// version can change: it does no new work until the version is approved or
// withdrawn (CL-103).
const WaitMigrationProposed = "plan_migration_proposed"

// PausedByMigration lists the tasks a proposed (not yet approved) plan
// version holds back (CL-103); nil when nothing is proposed.
func PausedByMigration(r RunView) map[string]bool {
	m := r.Migration
	if m == nil || m.State != MigrationStateProposed || m.Preview == nil || len(m.Preview.Paused) == 0 {
		return nil
	}
	out := map[string]bool{}
	for _, id := range m.Preview.Paused {
		out[id] = true
	}
	return out
}

func (d *deriver) resolve() {
	r := &d.p.Run
	paused := PausedByMigration(*r)
	// A task that waits on an abandoned task cannot be done either.
	for changed := true; changed; {
		changed = false
		for _, id := range d.order {
			t := d.tasks[id]
			if t.State != stateWaiting {
				continue
			}
			pt, _ := d.pl.Task(id)
			for _, dep := range pt.DependsOn {
				if up := d.tasks[dep.Task]; up != nil && up.Abandoned {
					t.State, t.Abandoned, t.WaitReason = StateCancelled, true, "dependency abandoned: "+dep.Task
					changed = true
					break
				}
			}
		}
	}
	for _, id := range d.order {
		t := d.tasks[id]
		if r.Cancelled && t.State != StateIntegrated {
			t.State = StateCancelled
			continue
		}
		if t.State != stateWaiting {
			continue
		}
		var reasons []string
		if r.BaselineID == "" {
			reasons = append(reasons, "baseline")
		}
		if r.HoldReason != "" {
			reasons = append(reasons, "run_held")
		}
		pt, _ := d.pl.Task(id)
		for _, dep := range pt.DependsOn {
			if !d.depSatisfied(dep) {
				reasons = append(reasons, "dependency:"+dep.Task)
			}
		}
		for _, res := range pt.ExclusiveResources {
			for _, oid := range d.order {
				o := d.tasks[oid]
				if oid == id || !holding(o) {
					continue
				}
				op, _ := d.pl.Task(oid)
				if containsString(op.ExclusiveResources, res) {
					reasons = append(reasons, fmt.Sprintf("resource:%s(%s)", res, oid))
				}
			}
		}
		if b := d.pl.Binding(pt); r.Breakers[b] == BreakerLimited {
			reasons = append(reasons, "quota:"+b)
		}
		if paused[id] {
			reasons = append(reasons, WaitMigrationProposed)
		}
		if len(reasons) == 0 {
			t.State = StateReady
		} else {
			t.State, t.WaitReason, t.BlockedReasons = StateBlocked, reasons[0], reasons
		}
	}
	d.resumeCapacity()
	for _, id := range d.order {
		t := d.tasks[id]
		switch t.State {
		case StatePending:
			t.WaitReason = "plan_not_approved"
		case StateHeld:
			t.WaitReason = t.HoldReason
		case StateWaitingInput:
			t.WaitReason = "clarification"
		case StateImplementing:
			switch {
			case paused[id] && !t.TurnOpen:
				t.WaitReason = WaitMigrationProposed
			case t.WaitCapacity:
				t.WaitReason = "worker_capacity"
			case t.DeferredRepair:
				t.WaitReason = "session_blocked"
			}
		case StateValidating, StateReviewing, StateRouting, StateAdopted, StateReserved:
			if paused[id] {
				t.WaitReason = WaitMigrationProposed
			}
		case StateCancelled:
			if t.Abandoned && t.WaitReason == "" {
				t.WaitReason = "abandoned"
			}
		}
		t.AllowedActions = taskActions(t.State)
		switch {
		case r.Cancelled || r.Applied || r.ApplyApproved != nil:
			// Reopening is refused once the run is applying or over.
			t.AllowedActions = removeString(t.AllowedActions, ActionReopenTask)
		case t.State == StateCancelled && t.Abandoned:
			t.AllowedActions = []string{ActionReopenTask}
		}
		if t.BlockedReasons == nil {
			t.BlockedReasons = []string{}
		}
	}
}

// workerActive are the states that take a worker slot (sched.Select counts
// the same states).
func workerActive(s TaskState) bool {
	switch s {
	case StateReserved, StateImplementing, StateValidating, StateReviewing, StateRouting:
		return true
	}
	return false
}

// resumeCapacity lets resuming tasks continue only within the run's worker
// limits (max_parallel_workers and the per-account cap). A held or waiting
// task gave up its slot, and the scheduler may have filled it meanwhile, so
// resuming every such task at once could run more turns than the limit (B12
// F11). Tasks that are not resuming count first; resuming tasks take the
// free slots in plan order and the rest wait (WaitCapacity). A waiting
// resume is still implementing, so the scheduler counts it and reserves no
// new task ahead of it.
func (d *deriver) resumeCapacity() {
	if d.pl == nil {
		return
	}
	lim := d.pl.Limits.WithDefaults()
	running, perLimit := 0, map[string]int{}
	resuming := func(t *TaskView) bool {
		return t.State == StateImplementing && t.RepairPending && t.Resuming
	}
	for _, id := range d.order {
		if t := d.tasks[id]; workerActive(t.State) && !resuming(t) {
			running++
			perLimit[t.LimitKey()]++
		}
	}
	for _, id := range d.order {
		t := d.tasks[id]
		if !resuming(t) {
			continue
		}
		accountCap := d.pl.Providers.MaxConcurrentPerAccount[t.Binding]
		if running >= lim.MaxParallelWorkers || (accountCap > 0 && perLimit[t.LimitKey()] >= accountCap) {
			t.WaitCapacity = true
			continue
		}
		running++
		perLimit[t.LimitKey()]++
	}
}

// CannotUse reports whether the run found that the worker's model cannot be
// used on the account.
func (r *RunView) CannotUse(binding, account string) bool {
	for _, u := range r.Unusable {
		if u.Binding == binding && u.Account == account {
			return true
		}
	}
	return false
}

// tryWorkersAgain forgets that the models of the task's workers could not be
// used: the owner retried the task held for it.
func (d *deriver) tryWorkersAgain(task string) {
	if d.pl == nil {
		return
	}
	pt, ok := d.pl.Task(task)
	if !ok {
		return
	}
	var left []UnusableWorker
	for _, u := range d.p.Run.Unusable {
		if !containsString(d.pl.Workers(pt), u.Binding) {
			left = append(left, u)
		}
	}
	d.p.Run.Unusable = left
}

func (d *deriver) depSatisfied(dep plan.Dependency) bool {
	up := d.tasks[dep.Task]
	// The upstream must be integrated now, not reworked after a reopen.
	if up == nil || up.IntegratedVersion == 0 || up.State != StateIntegrated {
		return false
	}
	m := d.p.Run.Manifest
	if !containsString(m.Items, dep.Task) {
		return false
	}
	switch dep.Kind {
	case plan.DepCode:
		return m.PassedVersion >= up.IntegratedVersion
	default: // contract, order: integrated is enough (D13)
		return true
	}
}

func taskActions(s TaskState) []string {
	switch s {
	case StateHeld:
		return []string{ActionResolveHold, ActionGrantBudget}
	case StateWaitingInput:
		return []string{ActionAnswerClarification}
	case StateAdopted, StateIntegrated:
		return []string{ActionReopenTask}
	}
	return []string{}
}

// openDecisions says which tasks have something the owner can decide, or decide
// anew, while the run goes on (B12 F86). What an attempt that is over left is not among it: the
// next one says what is open then. Neither is what the final package holds,
// whatever else the run waits for: approving that accepts it as it is.
func (d *deriver) openDecisions() {
	r := &d.p.Run
	r.DecisionsClosed = d.packaged || r.ApplyApproved != nil || r.Applied || r.Cancelled
	for _, id := range d.order {
		t := d.tasks[id]
		if t.Attempt == "" {
			t.DecideSince = 0
		}
		if !r.DecisionsClosed && t.Attempt != "" && slices.ContainsFunc(t.OpenIssues, func(i OpenIssue) bool { return i.Decide }) {
			t.AllowedActions = append(t.AllowedActions, ActionAnswerDecision)
		}
	}
}

func (d *deriver) phase() {
	r := &d.p.Run
	count := map[TaskState]int{}
	// The run can finish when every task is integrated or abandoned and at
	// least one is integrated.
	allDone, anyIntegrated := len(d.order) > 0, false
	for _, id := range d.order {
		t := d.tasks[id]
		count[t.State]++
		switch {
		case t.State == StateIntegrated:
			anyIntegrated = true
		case t.State == StateCancelled && t.Abandoned:
		default:
			allDone = false
		}
	}
	allIntegrated := allDone && anyIntegrated
	finalCurrent := r.FinalPackage != nil && r.FinalPackage.Tip == r.Manifest.Tip
	d.packaged = finalCurrent && allIntegrated
	migrating := r.Migration != nil && r.Migration.State == MigrationStateApproved
	if migrating {
		// The package of the plan in force is not applied once the owner
		// approved another version.
		finalCurrent = false
		r.Migration.Waiting = nil
		if r.Migration.Preview != nil {
			for _, id := range r.Migration.Preview.Affected() {
				if t := d.tasks[id]; t != nil && t.TurnOpen {
					r.Migration.Waiting = append(r.Migration.Waiting, id)
				}
			}
		}
	}
	switch {
	case !r.Created:
		r.Phase = PhaseDraft
	case r.Applied:
		r.Phase = PhaseApplied
	case r.Cancelled:
		r.Phase = PhaseCancelled
	case len(r.UnknownEffects) > 0:
		r.Phase, r.WaitReason = PhaseRecovering, "effect_unknown"
	case r.QueuedBehind != "":
		r.Phase, r.WaitReason = PhaseQueued, "queued behind "+r.QueuedBehind
	case r.HoldReason != "":
		r.Phase, r.WaitReason = PhaseHeld, r.HoldReason
	case !r.PlanApproved:
		if r.PlanDigest != "" && r.PlanApprovable && !r.PlanBaseStale && r.PlanRequestRevision == r.RequestRevision {
			r.Phase = PhaseAwaitingPlanApproval
		} else {
			r.Phase = PhaseDraft
		}
	case r.ApplyApproved != nil && finalCurrent:
		r.Phase = PhaseApplying
	case finalCurrent && allIntegrated:
		r.Phase = PhaseAwaitingApplyApproval
		if r.ApplyFailed != "" {
			r.WaitReason = "apply_failed: " + r.ApplyFailed
		}
	default:
		active := count[StateReady] + count[StateReserved] + count[StateImplementing] +
			count[StateValidating] + count[StateReviewing] + count[StateRouting]
		integrating := count[StateAdopted] > 0 || r.Manifest.Version > r.Manifest.ValidatedVersion || allIntegrated
		switch {
		case active > 0:
			r.Phase = PhaseRunning
		case integrating:
			r.Phase = PhaseIntegrating
		case allDone:
			r.Phase, r.WaitReason = PhaseWaiting, "all tasks abandoned"
		default:
			r.Phase = PhaseWaiting
			r.WaitReason = d.firstWait()
		}
		if migrating {
			r.WaitReason = "plan migration"
			if r.Migration.Guidance != "" {
				r.WaitReason = "guidance re-pin"
			}
			if w := r.Migration.Waiting; len(w) > 0 {
				r.WaitReason += ": waiting for the open turns of " + strings.Join(w, ", ")
			}
		} else if paused := PausedByMigration(*r); paused != nil {
			var held []string
			for _, id := range d.order {
				if t := d.tasks[id]; paused[id] && t.WaitReason == WaitMigrationProposed {
					held = append(held, id)
				}
			}
			if len(held) > 0 {
				r.WaitReason = "plan migration proposed: " + strings.Join(held, ", ") + " wait for approve_plan or a withdrawal"
			}
		}
	}
	r.AllowedActions, r.BlockedReasons = runActions(r, finalCurrent && allIntegrated)
	// A run rebuilt on a moved target says whether its new package is there
	// yet (B12 F24): the fact says it was rebuilt, the phase says whether the
	// new package waits for its approval.
	if h := r.ApplyHint; h != nil && h.Kind == ApplyHintRebased {
		c := *h
		c.Text = rebasedHintText(c.Target, c.At, r.Phase == PhaseAwaitingApplyApproval)
		r.ApplyHint = &c
	}
	if m := r.Migration; m != nil && m.State == MigrationStateProposed {
		switch r.Phase {
		case PhaseApplied, PhaseCancelled, PhaseApplying, PhaseRecovering:
		default:
			switch {
			case !m.Approvable:
				r.BlockedReasons = append(r.BlockedReasons, ActionApprovePlan+": the proposed plan version has lint errors")
			case m.RequestRevision != r.RequestRevision:
				r.BlockedReasons = append(r.BlockedReasons, fmt.Sprintf("%s: the proposed plan version is for request revision %d, current is %d",
					ActionApprovePlan, m.RequestRevision, r.RequestRevision))
			default:
				r.AllowedActions = append(r.AllowedActions, ActionApprovePlan)
			}
		}
	}
}

func (d *deriver) firstWait() string {
	for _, id := range d.order {
		t := d.tasks[id]
		switch t.State {
		case StateHeld, StateWaitingInput, StateBlocked, StateStale:
			if t.WaitReason != "" {
				return id + ": " + t.WaitReason
			}
			return id + ": " + string(t.State)
		}
	}
	return ""
}

func runActions(r *RunView, packageReady bool) ([]string, []string) {
	blocked := []string{}
	switch r.Phase {
	case PhaseApplied, PhaseCancelled:
		// A finished run only has its work trees left to clean up (B19).
		return []string{ActionCleanupRun}, blocked
	case PhaseQueued:
		return []string{ActionCancelRun}, append(blocked, ActionApprovePlan+": the run is queued behind "+r.QueuedBehind)
	case PhaseAwaitingPlanApproval:
		return []string{ActionApprovePlan, ActionCancelRun}, blocked
	case PhaseAwaitingApplyApproval:
		return []string{ActionApproveApply, ActionCancelRun}, blocked
	case PhaseRecovering:
		return []string{ActionResolveEffect, ActionCancelRun}, append(blocked, "effects need an owner verdict: "+strings.Join(r.UnknownEffects, ", "))
	case PhaseHeld:
		return []string{ActionResolveHold, ActionCancelRun}, append(blocked, "run held: "+r.HoldReason)
	}
	if !r.PlanApproved {
		switch {
		case r.PlanDigest == "":
			blocked = append(blocked, ActionApprovePlan+": no plan")
		case !r.PlanApprovable:
			blocked = append(blocked, ActionApprovePlan+": plan has lint errors")
		case r.PlanBaseStale:
			blocked = append(blocked, ActionApprovePlan+": the target moved while the run was queued; propose the plan for the new base")
		case r.PlanRequestRevision != r.RequestRevision:
			blocked = append(blocked, fmt.Sprintf("%s: plan is for request revision %d, current is %d", ActionApprovePlan, r.PlanRequestRevision, r.RequestRevision))
		}
	} else if !packageReady {
		blocked = append(blocked, ActionApproveApply+": final package not ready")
	}
	return []string{ActionCancelRun}, blocked
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func containsString(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func removeString(xs []string, x string) []string {
	out := xs[:0:0]
	for _, v := range xs {
		if v != x {
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}
