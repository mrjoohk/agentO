package fact

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/guidance"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/quota"
)

// Payloads of the fact types. Fields that Derive reads are typed; detailed
// evidence that other packages own (validation results, gate results,
// review triage, manifests, final packages) travels as raw JSON so this
// package does not depend on them.

// RunCreatedPayload starts a run.
type RunCreatedPayload struct {
	ProjectID       string `json:"project_id"`
	TargetRef       string `json:"target_ref"`
	RequestRevision int    `json:"request_revision"`
}

// GuidancePinnedPayload is the guidance snapshot a run is created with (draft
// 9.2, D18): the documents as they were read then, and the text the run's
// workers are given. The run keeps it until it ends, unless the owner pins
// the documents again (Repin).
type GuidancePinnedPayload struct {
	Digest    digest.Digest     `json:"digest"`
	Sources   []guidance.Source `json:"sources"`
	Text      string            `json:"text"`
	Truncated bool              `json:"truncated,omitempty"`
	// Repin is set when the owner pinned the documents again for a run that
	// had a snapshot (AT08).
	Repin *GuidanceRepin `json:"repin,omitempty"`
}

// GuidanceRepin is the owner's decision to pin the guidance documents again
// for a run (draft 9.2 "explicit re-pin and its impact"). A run does not mix
// guidance versions (D18): the work done under the old snapshot is dropped
// and done again under the new one. Impact is that work as the owner was
// shown it; the run follows it like an approved plan migration to the same
// plan (open turns end first, the results leave the manifest, the tasks
// start again).
type GuidanceRepin struct {
	From         digest.Digest    `json:"from"`
	Impact       MigrationPreview `json:"impact"`
	ImpactDigest digest.Digest    `json:"impact_digest"`
}

// GuidanceDriftedPayload records that the guidance documents no longer are
// what the run pinned, or are again. It is a notice: the run goes on with
// its snapshot.
type GuidanceDriftedPayload struct {
	Pinned digest.Digest `json:"pinned"`
	// Current is the digest of the documents now; empty when they cannot be
	// read (Reason says why).
	Current digest.Digest `json:"current,omitempty"`
	// Changed names the documents that differ from the pinned ones.
	Changed []string `json:"changed,omitempty"`
	Reason  string   `json:"reason,omitempty"`
}

// RunQueuedPayload records that the run waits for its target: another run
// of the same project and target ref is not finished (D22). Recorded when
// the run is created and again when the run it waits behind changes.
type RunQueuedPayload struct {
	Behind string `json:"behind"`
}

// RunDequeuedPayload records that the run's turn came: no earlier run of
// its target is left. TargetSHA is where the target is then; BaseStale is
// true when that is not the base the run's plan was made for (the run
// before it moved the target), so the plan has to be proposed again.
type RunDequeuedPayload struct {
	TargetSHA string `json:"target_sha"`
	BaseStale bool   `json:"base_stale,omitempty"`
}

// Kinds of unmanaged activity.
const (
	// UnmanagedTargetCommit: the target ref moved while the run was open,
	// by commits that are not the run's.
	UnmanagedTargetCommit = "target_commit"
	// UnmanagedSession: a session no managed run drives worked in the
	// project while the run was open.
	UnmanagedSession = "session"
	// UnmanagedWorkerApproval: one of the run's own worker sessions asked
	// for approval of something its harness does not let it do by itself
	// (a command outside the sandbox, a permission), and got an answer
	// (B12 F15). The run did the work; the approval was not the run's.
	UnmanagedWorkerApproval = "worker_approval"
	// UnmanagedWorkerBoundary: one of the run's own worker sessions ran on
	// a harness that the host cannot keep inside the workspace sandbox.
	UnmanagedWorkerBoundary = "worker_boundary"
	// UnmanagedWorkerDesktop: one of the run's own worker sessions reached for
	// the user's browser or desktop, whatever came of it (B12 F71).
	UnmanagedWorkerDesktop = "worker_desktop"
)

// UnmanagedObservedPayload records activity in the run's project that the
// run did not do (draft 8.6): a warning for the owner. The run does not use
// such changes, and nothing is held. The worker kinds are about the run's
// own workers: what they did outside the boundary the run sets for them.
type UnmanagedObservedPayload struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Detail string `json:"detail"`
}

// HoldPolicyChanged starts the reason of a run hold for a changed owner
// policy.
const HoldPolicyChanged = "owner policy changed"

// PolicyPinnedPayload is the owner policy a run works under (draft 9.1):
// the version the owner gave it and the digest of what the host enforces.
// Recorded with the plan approval, and again when the owner lets a run go on
// under a changed policy.
type PolicyPinnedPayload struct {
	Version string        `json:"version,omitempty"`
	Digest  digest.Digest `json:"digest"`
}

// PolicyChangedPayload records that the host enforces another owner policy
// than the one the run was approved under.
type PolicyChangedPayload struct {
	FromVersion string        `json:"from_version,omitempty"`
	From        digest.Digest `json:"from"`
	ToVersion   string        `json:"to_version,omitempty"`
	To          digest.Digest `json:"to"`
}

// RequestRevisedPayload records a new request package revision (a
// clarification answer or a change request).
type RequestRevisedPayload struct {
	Revision int    `json:"revision"`
	Reason   string `json:"reason,omitempty"`
}

// PlanProposedPayload carries a checked plan.
type PlanProposedPayload struct {
	Plan               json.RawMessage `json:"plan"`
	PlanDigest         digest.Digest   `json:"plan_digest"`
	RequestRevision    int             `json:"request_revision"`
	OwnerPolicyVersion string          `json:"owner_policy_version"`
	Approvable         bool            `json:"approvable"`
	Lint               json.RawMessage `json:"lint,omitempty"`
	// Migration is set when the plan is a new version for an approved run:
	// the preview as it was when the plan was proposed.
	Migration *MigrationPreview `json:"migration,omitempty"`
	// Withdraw is set when the plan in force was proposed again for an
	// approved run: the proposed version is withdrawn (CL-103). It is not a
	// planning round.
	Withdraw bool `json:"withdraw,omitempty"`
}

// PlanApprovedPayload is an owner's plan approval.
type PlanApprovedPayload struct {
	PlanDigest         digest.Digest `json:"plan_digest"`
	RequestRevision    int           `json:"request_revision"`
	OwnerPolicyVersion string        `json:"owner_policy_version"`
}

// CancelRequestedPayload is a cancel intent.
type CancelRequestedPayload struct {
	Reason string `json:"reason,omitempty"`
}

// ValidationPayload is shared by BaselineCompleted, ValidationCompleted and
// IntegrationValidated.
type ValidationPayload struct {
	ValidationID string          `json:"validation_id"`
	Kind         string          `json:"kind"`
	Commit       string          `json:"commit"`
	Tree         string          `json:"tree"`
	Outcome      string          `json:"outcome"`
	Reason       string          `json:"reason,omitempty"`
	ReuseKey     digest.Digest   `json:"reuse_key,omitempty"`
	ReusedFrom   string          `json:"reused_from,omitempty"`
	DurationMS   int64           `json:"duration_ms"`
	Version      int             `json:"manifest_version,omitempty"`
	NewFailures  []string        `json:"new_failures,omitempty"`
	AttributedTo string          `json:"attributed_to,omitempty"`
	Final        bool            `json:"final,omitempty"`
	ProfileID    string          `json:"profile_id,omitempty"`
	Result       json.RawMessage `json:"result,omitempty"`
}

// DispatchReservedPayload reserves a task for a new attempt.
type DispatchReservedPayload struct {
	AttemptID string `json:"attempt_id"`
	N         int    `json:"n"`
	BaseSHA   string `json:"base_sha"`
	Branch    string `json:"branch"`
	Binding   string `json:"binding"`
	Reason    string `json:"reason"`
	// Account is the host's ID of the account the attempt runs on and
	// QuotaKey the subscription limit it uses, when the rule chose them
	// (AssignQuotaPace). Empty: the binding alone was chosen, its account is
	// the host's default and its limit is known by the binding's name.
	Account  string `json:"account,omitempty"`
	QuotaKey string `json:"quota_key,omitempty"`
	// Choice is how the workers of the task compared when it was reserved
	// (B23), nil when the host did not compare them. It is read back, never
	// worked out again.
	Choice *DispatchChoice `json:"choice,omitempty"`
}

// How the workers of a task are assigned when the host compares them
// (DispatchChoice.Mode).
const (
	// AssignShadow: the plan's order assigns the work and the rule's answer
	// is recorded beside it (AQ-11).
	AssignShadow = "shadow"
	// AssignQuotaPace: the rule's answer is where the work goes.
	AssignQuotaPace = "quota_pace"
)

// DispatchChoice is the rule's answer on where a task should go, by what was
// left of the subscriptions.
type DispatchChoice struct {
	// Mode says what the answer was for: AssignShadow, a record only, or
	// AssignQuotaPace, the assignment.
	Mode string `json:"mode"`
	quota.Ranking
}

// ReservationReleasedPayload undoes a reservation whose effects failed.
type ReservationReleasedPayload struct {
	AttemptID string `json:"attempt_id"`
	Reason    string `json:"reason"`
	// Unusable is set when the attempt could not start because of its model:
	// the run gives no task to that worker on that account again until the
	// owner retries a task held for it (HoldNoWorker).
	Unusable *UnusableWorker `json:"unusable,omitempty"`
}

// UnusableWorker is a worker whose model an account cannot use.
type UnusableWorker struct {
	Binding string `json:"binding"`
	Account string `json:"account,omitempty"`
	// Detail is what the provider or the host said.
	Detail string `json:"detail,omitempty"`
}

// HoldNoWorker starts the reason of a hold of a task none of whose workers
// can take it, at least one because its model could not be used. A retry
// tries them again.
const HoldNoWorker = "no worker can take the task"

// AttemptStartedPayload confirms the workspace and worker session.
type AttemptStartedPayload struct {
	AttemptID  string `json:"attempt_id"`
	Workspace  string `json:"workspace"`
	SessionRef string `json:"session_ref,omitempty"`
	// PushGuard is the watched git configuration the session's environment
	// was built from. The check after each turn compares with it.
	PushGuard *PushGuard `json:"push_guard,omitempty"`
	// PassedOn is what the worker was told of what other tasks left in the
	// files it may change (B12 F72); PassedOver counts what there was more.
	PassedOn   []PassedIssue `json:"passed_on,omitempty"`
	PassedOver int           `json:"passed_over,omitempty"`
}

// PushGuard records the watched git configuration of one worker session
// (envguard.Preflight: where pushes go, programs git runs) without its
// credentials: a digest per line, to find lines added later, and the lines
// with the user information of URLs redacted, to show them.
type PushGuard struct {
	ConfigDigest string   `json:"config_digest"`
	Config       []string `json:"config"`
	LineDigests  []string `json:"line_digests"`
}

// HoldPushGuard starts the reason of every hold about the push guard. A
// retry of such a hold, when the attempt has a session, starts a new
// session (rotation): only a new session gets an environment built from
// the configuration as it is now.
const HoldPushGuard = "push guard"

// HoldReviewer starts the reason of a hold of a validated candidate that has
// no reviewer it may be reviewed by. A retry asks for the review again: the
// worker has nothing to do.
const HoldReviewer = "reviewer independence"

// Completion statuses reported by a worker.
const (
	ReportDone       = "done"
	ReportBlocked    = "blocked"
	ReportNeedsInput = "needs_input"
	ReportNone       = "none" // went idle without a report
)

// CompletionReportedPayload is what the session adapter saw at the end of a
// worker turn.
type CompletionReportedPayload struct {
	AttemptID      string   `json:"attempt_id"`
	Status         string   `json:"status"`
	Summary        string   `json:"summary,omitempty"`
	ScopeExtension []string `json:"scope_extension,omitempty"`
	RulesDigest    string   `json:"rules_digest,omitempty"`
	DurationMS     int64    `json:"duration_ms"`
	Signal         string   `json:"signal,omitempty"` // quota | context | auth
	// ResetAt is the provider's announced reset time for a quota signal.
	// The account breaker opens with this fact (no second fact to lose).
	ResetAt *time.Time      `json:"reset_at,omitempty"`
	Report  json.RawMessage `json:"report,omitempty"`
	// Stopped says that the engine ended the turn because the task's agent
	// time was used up, and how (StoppedTurn, StoppedAgent); empty: the turn
	// ended by itself.
	Stopped string `json:"stopped,omitempty"`
	// Interrupted says that the turn was cut short in the worker's session, not
	// by the engine, before it could report (B12 F87).
	Interrupted bool `json:"interrupted,omitempty"`
}

// How the engine ended a turn (CompletionReportedPayload.Stopped).
const (
	// StoppedTurn: the agent stopped the turn when asked; its session goes on.
	StoppedTurn = "turn"
	// StoppedAgent: the agent did not stop the turn and was itself stopped.
	// Its session takes no more instructions: a new one carries on.
	StoppedAgent = "agent"
)

// RepairSentPayload records a repair brief delivered to the worker.
type RepairSentPayload struct {
	AttemptID   string        `json:"attempt_id"`
	BriefDigest digest.Digest `json:"brief_digest"`
	Round       int           `json:"round"`
	// RequestID is the instruction's request ID (WorkerRequest.RequestID),
	// so the engine can wait for exactly its turn after a restart.
	RequestID string `json:"request_id,omitempty"`
	// PushGuard is set when the instruction started a new session
	// (rotation, handoff): the baseline of the next after-turn check.
	PushGuard *PushGuard `json:"push_guard,omitempty"`
	// Workspace is the work tree of the new session when the worker moved
	// the attempt to one (engine.SessionRotator: an AO session cannot share
	// its branch, so a rotation gets a new work tree). Empty: unchanged.
	Workspace string `json:"workspace,omitempty"`
	// PassedOn is what the instruction told of what other tasks left in the
	// files the owner added to the write scope since the last one (B12 F77);
	// PassedOver counts what there was more.
	PassedOn   []PassedIssue `json:"passed_on,omitempty"`
	PassedOver int           `json:"passed_over,omitempty"`
	// OpenTold is true when the instruction listed what the attempt's worker
	// had left open and said that the list of the next report stands for all
	// of it (B12 F78).
	OpenTold bool `json:"open_told,omitempty"`
}

// RepairDeferredPayload records a brief held back (session waiting for input).
type RepairDeferredPayload struct {
	AttemptID string `json:"attempt_id"`
	Reason    string `json:"reason"`
}

// Candidate gate outcomes.
const (
	GatePass          = "pass"
	GateFailScope     = "fail_scope"
	GateFailIntegrity = "fail_integrity"
	GateBlockedSecret = "blocked_secret"
	// GateFailConflict: a conflict resolution left conflict markers (CL-104).
	GateFailConflict = "fail_conflict"
)

// CandidateFrozenPayload records a frozen candidate and its gate result.
type CandidateFrozenPayload struct {
	AttemptID string          `json:"attempt_id"`
	N         int             `json:"n"`
	Commit    string          `json:"commit,omitempty"`
	Tree      string          `json:"tree,omitempty"`
	Base      string          `json:"base"`
	Ref       string          `json:"ref,omitempty"`
	Outcome   string          `json:"outcome"`
	Changed   []string        `json:"changed,omitempty"`
	Gate      json.RawMessage `json:"gate,omitempty"`
}

// ReviewCompletedPayload records a triaged review.
type ReviewCompletedPayload struct {
	AttemptID string          `json:"attempt_id"`
	Snapshot  string          `json:"snapshot"`
	ReviewID  string          `json:"review_id"`
	Mode      string          `json:"mode"`
	Valid     bool            `json:"valid"`
	Blocking  bool            `json:"blocking"`
	Verdict   string          `json:"verdict"`
	Triaged   json.RawMessage `json:"triaged,omitempty"`
	// Parties are the reviewer and the workers of the reviewed attempt when
	// the review started (left out by versions before CL-159).
	Parties *ReviewParties `json:"parties,omitempty"`
	// AskedAgain is what the reviewer said at its end when that was no result
	// and its session was asked for one once more (B12 F79).
	AskedAgain string `json:"asked_again,omitempty"`
}

// Party is a CLI binding with the company of its model ("" when the host
// does not know it).
type Party struct {
	Binding string `json:"binding"`
	Vendor  string `json:"vendor,omitempty"`
	ModelUse
}

// ModelUse is what a reviewer was told to run with (CL-184). It is empty for a
// worker, whose binding or session has it, for a reviewer the host knows
// nothing of (a configured command), and in facts of earlier versions.
type ModelUse struct {
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
	// CLIDefault: what is empty above was left to the CLI's own settings,
	// which are the user's and which the host does not know.
	CLIDefault bool `json:"cli_default,omitempty"`
}

// String is the model and the effort, "" when nothing is known of them.
func (u ModelUse) String() string {
	const own = "its CLI's own setting"
	switch {
	case u.CLIDefault && u.Model == "" && u.Effort == "":
		return "model and effort: " + own
	case u.CLIDefault && u.Model == "":
		return "model: " + own + ", effort " + u.Effort
	case u.CLIDefault && u.Effort == "":
		return u.Model + ", effort: " + own
	case u.Effort != "":
		return u.Model + ", effort " + u.Effort
	}
	return u.Model
}

// ReviewParties says who reviewed whose work. An attempt that was handed off
// has more than one worker.
type ReviewParties struct {
	Reviewer Party   `json:"reviewer"`
	Workers  []Party `json:"workers"`
	// Passed are, when the host chose among several reviewers (CL-180), those
	// that would have come before this one, and why they did not: the ones the
	// owner named earlier and, for a reviewer that is not independent, every
	// one that would have been.
	Passed []PassedReviewer `json:"passed,omitempty"`
	// Despite is why this reviewer would have been left out too, had there
	// been one that was not.
	Despite string `json:"despite,omitempty"`
}

// PassedReviewer is a reviewer that did not get a review. Why is one of the
// Passed constants or of quota's Excluded ones.
type PassedReviewer struct {
	Party
	Why string `json:"why"`
}

// Why a reviewer was passed over, besides quota's Excluded constants.
const (
	// PassedSameProvider: it is not known to be of another company than the
	// workers, and another reviewer is.
	PassedSameProvider = "same_provider"
	// PassedFailed: a review of this candidate by it could not be used.
	PassedFailed = "failed"
	// PassedLessLeft: more is left of the other one's subscription.
	PassedLessLeft = "less_left"
)

// Independent reports whether the reviewer's provider is known to differ
// from that of every worker. Binding names say nothing about it: they are
// the owner's, and one provider can have several (F35).
func (p ReviewParties) Independent() bool {
	for _, w := range p.Workers {
		if !plan.DifferentProvider(w.Vendor, p.Reviewer.Vendor) {
			return false
		}
	}
	return len(p.Workers) > 0
}

// String is the binding with its company and, for a reviewer, the model:
// "codex-main (openai)", "review-codex (openai, gpt-6.3-astra, effort medium)".
func (p Party) String() string {
	of := p.Vendor
	if of == "" {
		of = "unknown provider"
	}
	if m := p.ModelUse.String(); m != "" {
		of += ", " + m
	}
	return p.Binding + " (" + of + ")"
}

// String names the parties: "worker codex-main (openai), reviewer
// review-claude (anthropic)". When the review is not independent though a
// reviewer that would have been was there, it says why that one was not taken.
func (p ReviewParties) String() string {
	out := ""
	for _, w := range p.Workers {
		out += "worker " + w.String() + ", "
	}
	out += "reviewer " + p.Reviewer.String()
	if p.Independent() {
		return out
	}
	for _, x := range p.Passed {
		if (ReviewParties{Reviewer: x.Party, Workers: p.Workers}).Independent() {
			out += ", not " + x.String() + ": " + x.Why
		}
	}
	return out
}

// AdoptionDecidedPayload records the adoption rule outcome.
type AdoptionDecidedPayload struct {
	AttemptID       string                   `json:"attempt_id"`
	Snapshot        string                   `json:"snapshot"`
	SnapshotBase    string                   `json:"snapshot_base"`
	Tree            string                   `json:"tree"`
	PatchID         string                   `json:"patch_id,omitempty"`
	Adopt           bool                     `json:"adopt"`
	RuleVersion     string                   `json:"rule_version"`
	InputsDigest    digest.Digest            `json:"inputs_digest"`
	Reasons         []string                 `json:"reasons,omitempty"`
	ContractDigests map[string]digest.Digest `json:"contract_digests,omitempty"`
}

// RouteDecidedPayload records the failure router's decision.
type RouteDecidedPayload struct {
	AttemptID string        `json:"attempt_id,omitempty"`
	Class     string        `json:"class"`
	Action    string        `json:"action"`
	Bucket    string        `json:"bucket,omitempty"`
	Signature digest.Digest `json:"signature"`
	Escalate  bool          `json:"escalate,omitempty"`
	Reason    string        `json:"reason"`
	Producer  string        `json:"producer,omitempty"` // for reopen_producer
	// Refreeze is set for a re_review when the worker changed files along with
	// its dispute: the work is frozen as a new candidate, validated, and the
	// review of that judges the dispute with the change (B12 F76).
	Refreeze bool `json:"refreeze,omitempty"`
	// Target is the CLI binding a handoff moves the attempt to.
	Target string `json:"target,omitempty"`
	// TargetAccount, TargetQuotaKey and Choice are, for a handoff the rule
	// ranked, what Account, QuotaKey and Choice are in DispatchReserved.
	TargetAccount  string          `json:"target_account,omitempty"`
	TargetQuotaKey string          `json:"target_quota_key,omitempty"`
	Choice         *DispatchChoice `json:"choice,omitempty"`
}

// Route actions (draft 10.5).
const (
	ActRepair                = "repair"
	ActRetryValidation       = "retry_validation"
	ActHold                  = "hold"
	ActReReview              = "re_review"
	ActReopenProducer        = "reopen_producer"
	ActClarify               = "clarify"
	ActResolveConflict       = "resolve_conflict"
	ActReopen                = "reopen"
	ActWaitQuota             = "wait_quota"
	ActRotate                = "rotate"
	ActHandoff               = "handoff"
	ActRequestReport         = "request_report"
	ActRequestScopeExtension = "request_scope_extension"
)

// TaskReopenedPayload reopens a task in the same plan version.
type TaskReopenedPayload struct {
	Reason string `json:"reason"`
	Class  string `json:"class,omitempty"`
	Bucket string `json:"bucket,omitempty"`
}

// StaleMarkedPayload marks a task's evidence stale.
type StaleMarkedPayload struct {
	Reason string   `json:"reason"`
	Inputs []string `json:"inputs,omitempty"`
}

// HoldRaisedPayload stops a task (or the run when TaskID is empty).
type HoldRaisedPayload struct {
	Reason string `json:"reason"`
	Detail string `json:"detail,omitempty"`
	Class  string `json:"class,omitempty"`
}

// Hold decisions.
const (
	DecisionRetry   = "retry"
	DecisionAbandon = "abandon"
)

// HoldResolvedPayload is an owner decision on a hold.
type HoldResolvedPayload struct {
	Decision string `json:"decision"`
	Note     string `json:"note,omitempty"`
}

// DecisionAnsweredPayload is the owner's answer to what a worker left for the
// owner to decide, given while the run goes on (B12 F86). A later one to the
// same decision replaces it.
type DecisionAnsweredPayload struct {
	// Decision is what the worker wrote, as the task's view has it.
	Decision string `json:"decision"`
	Answer   string `json:"answer"`
}

// BudgetGrantedPayload raises a cap without changing the plan digest.
type BudgetGrantedPayload struct {
	PlanDigest digest.Digest `json:"plan_digest"`
	Bucket     string        `json:"bucket"`
	Delta      int           `json:"delta"`
}

// IntegrationPayload is shared by IntegrationItemApplied and ManifestRebuilt.
type IntegrationPayload struct {
	Version   int      `json:"version"`
	AttemptID string   `json:"attempt_id,omitempty"`
	Commit    string   `json:"commit,omitempty"`
	Tip       string   `json:"tip"`
	Tree      string   `json:"tree"`
	Items     []string `json:"items"`
	Removed   []string `json:"removed,omitempty"`
	Replaced  []string `json:"replaced,omitempty"`
	Reason    string   `json:"reason,omitempty"`
	// Base is the manifest's base commit. RebasedFrom is set on a version
	// that rebuilt every item on a new base after the target moved (draft
	// 8.5): the base the items were on before.
	Base        string `json:"base,omitempty"`
	RebasedFrom string `json:"rebased_from,omitempty"`
	// Migration is the plan digest of the migration this version was made
	// for: the items of changed, removed and stale tasks were taken out.
	Migration digest.Digest   `json:"migration,omitempty"`
	Manifest  json.RawMessage `json:"manifest,omitempty"`
}

// MigrationPreview is what approving a new plan version does to a running
// run (draft 7.5, IF-14 PlanMigrationPreview). The task lists come from the
// two plans; Stale, Stop and ManifestRemove from the run as it is.
type MigrationPreview struct {
	From digest.Digest `json:"from"`
	To   digest.Digest `json:"to"`
	// Carried keep their attempts, results and evidence.
	Carried []string `json:"carried"`
	// Changed start again under their new definition.
	Changed []string `json:"changed"`
	// Removed leave the run; their results leave the manifest.
	Removed []string `json:"removed"`
	// New are added and start when their dependencies allow.
	New []string `json:"new"`
	// Stale are carried tasks whose work was built on a changed task (code
	// or contract dependency): their results are dropped and they start
	// again.
	Stale []string `json:"stale"`
	// Stop are the attempts that end with the migration ("task/attempt"):
	// an open turn finishes first, then nothing of the attempt is adopted.
	Stop []string `json:"stop"`
	// ManifestRemove are the integrated items taken out of the manifest.
	ManifestRemove []string `json:"manifest_remove"`
	// Paused are the tasks this version can change: changed, removed, and
	// the tasks of both versions that reach a changed task through code or
	// contract dependencies. While the version waits for approval they do
	// no new work (an open turn still reports), so what is stale, stopped
	// and taken out of the manifest stays as shown (CL-103). The list comes
	// from the two plans only.
	Paused []string `json:"paused,omitempty"`
}

// Affected are the tasks whose current work the migration ends.
func (m MigrationPreview) Affected() []string {
	out := append(append(append([]string{}, m.Changed...), m.Removed...), m.Stale...)
	sort.Strings(out)
	return out
}

// MigrationApprovedPayload is the owner's approval of a plan migration and
// of the preview it was shown.
type MigrationApprovedPayload struct {
	PlanDigest    digest.Digest    `json:"plan_digest"`
	PreviewDigest digest.Digest    `json:"preview_digest"`
	Preview       MigrationPreview `json:"preview"`
}

// PlanMigratedPayload records that the new plan version is in force: the
// open turns of the affected tasks had ended and the manifest was rebuilt.
// Reset are the tasks that start again (changed, stale and any whose item
// conflicted when the manifest was rebuilt without the others).
type PlanMigratedPayload struct {
	From     digest.Digest `json:"from"`
	To       digest.Digest `json:"to"`
	PlanSeq  int64         `json:"plan_seq"`
	Reset    []string      `json:"reset"`
	Removed  []string      `json:"removed"`
	New      []string      `json:"new"`
	Conflict []string      `json:"conflict,omitempty"`
	// Guidance is the guidance digest pinned again when the run started its
	// work over for a guidance re-pin (From and To are then the same plan).
	Guidance digest.Digest `json:"guidance,omitempty"`
}

// Stages at which a rebuild on a moved target can fail.
const (
	RebaseStageRebuild     = "rebuild"
	RebaseStageIntegration = "integration_validation"
	RebaseStageFinal       = "final_validation"
)

// TargetRebaseFailedPayload records that the run could not be rebuilt on
// the commit its target moved to: the items conflict there, or the rebuilt
// result did not pass its validation. The manifest stays on (or goes back
// to) Base.
type TargetRebaseFailedPayload struct {
	Target string `json:"target"`
	Base   string `json:"base"`
	At     string `json:"at"`
	Stage  string `json:"stage"`
	// Version is the rebuilt manifest version (0 when nothing was rebuilt).
	Version    int      `json:"version,omitempty"`
	Reason     string   `json:"reason"`
	Paths      []string `json:"paths,omitempty"`
	Suggestion string   `json:"suggestion"`
}

// FinalPackageBuiltPayload records the approval target.
type FinalPackageBuiltPayload struct {
	Digest            digest.Digest   `json:"digest"`
	Tip               string          `json:"tip"`
	Tree              string          `json:"tree"`
	ExpectedTargetSHA string          `json:"expected_target_sha"`
	Package           json.RawMessage `json:"package,omitempty"`
}

// ScopeExtensionApprovedPayload is the owner's approval of extra write
// scope for one task. It does not change the plan digest (D11); the final
// package lists it.
type ScopeExtensionApprovedPayload struct {
	PlanDigest digest.Digest `json:"plan_digest"`
	Paths      []string      `json:"paths"`
}

// ApplyApprovedPayload is the owner's final apply approval.
type ApplyApprovedPayload struct {
	PackageDigest     digest.Digest `json:"package_digest"`
	ExpectedTargetSHA string        `json:"expected_target_sha"`
	Mode              string        `json:"mode"`
}

// ApplyResultPayload is shared by ApplyCompleted and ApplyFailed.
type ApplyResultPayload struct {
	Mode     string `json:"mode"`
	Target   string `json:"target"`
	Old      string `json:"old"`
	New      string `json:"new"`
	Verified bool   `json:"verified"`
	Reason   string `json:"reason,omitempty"`
	// Suggestion is the next step: a mode to approve instead (A3), or a
	// sentence for the owner.
	Suggestion string `json:"suggestion,omitempty"`
	// TargetMoved marks an apply refused because the target was not at the
	// approved base (Old); TargetAt is where it was (empty: no such ref).
	TargetMoved bool            `json:"target_moved,omitempty"`
	TargetAt    string          `json:"target_at,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"`
}

// Breaker states.
const (
	BreakerNormal  = "normal"
	BreakerLimited = "limited"
	BreakerUnknown = "unknown"
)

// ProviderLimitedPayload records an account circuit state.
type ProviderLimitedPayload struct {
	// Account is the limit's name (TaskView.LimitKey).
	Account string     `json:"account"`
	State   string     `json:"state"`
	ResetAt *time.Time `json:"reset_at,omitempty"`
	Cause   string     `json:"cause,omitempty"`
}

// EffectResolvedPayload records a reconciler verdict.
type EffectResolvedPayload struct {
	EffectID string `json:"effect_id"`
	Kind     string `json:"kind"`
	Status   string `json:"status"`
	Detail   string `json:"detail,omitempty"`
}

// Cleanup actions on one attempt work tree, attempt branch or validation
// work tree.
const (
	CleanupRemoved     = "removed"
	CleanupKept        = "kept"
	CleanupGone        = "gone"
	CleanupWouldRemove = "would_remove"
	// What a cleanup did with the agent of a kept work tree's session.
	CleanupStopped   = "stopped"
	CleanupWouldStop = "would_stop"
)

// CleanupItem is what a cleanup did with one attempt work tree.
type CleanupItem struct {
	TaskID    string `json:"task_id"`
	AttemptID string `json:"attempt_id"`
	Path      string `json:"path"`
	// Action is removed, kept (with Reason), gone (already missing) or, in
	// a dry run, would_remove.
	Action string `json:"action"`
	Reason string `json:"reason,omitempty"`
	// PreservedRef holds the work tree's changes that no snapshot had, as
	// PreservedCommit, when the owner asked to preserve them.
	PreservedRef    string `json:"preserved_ref,omitempty"`
	PreservedCommit string `json:"preserved_commit,omitempty"`
	// Excluded are files the gate leaves out of every commit (build
	// output, local settings); they go with the work tree.
	Excluded []string `json:"excluded,omitempty"`
	// Branch is the attempt's branch and BranchAction what the cleanup did
	// with it: removed, kept (with BranchReason), gone or, in a dry run,
	// would_remove. Both are empty when the cleanup did not look at the
	// branch: its work tree is kept, or the record is older than the
	// cleanup of branches.
	Branch       string `json:"branch,omitempty"`
	BranchAction string `json:"branch_action,omitempty"`
	BranchReason string `json:"branch_reason,omitempty"`
	// BranchRef holds the branch's commits that no ref of the run had, at
	// BranchCommit, when the owner asked to preserve them.
	BranchRef    string `json:"branch_ref,omitempty"`
	BranchCommit string `json:"branch_commit,omitempty"`
	// Agent is what the cleanup did with the agent process of a kept work
	// tree's worker session (B12 F27): stopped (the session, its
	// conversation and the work tree stay), kept (with AgentReason: the
	// session is still working, or stopping it failed) or, in a dry run,
	// would_stop. Empty when the work tree goes (its session ends with it),
	// when no agent was running, when the worker keeps no agent between
	// turns, or when the record is older than this.
	Agent       string `json:"agent,omitempty"`
	AgentReason string `json:"agent_reason,omitempty"`
}

// CleanupTree is what a cleanup did with a validation work tree of the run:
// removed, kept (with Reason) or, in a dry run, would_remove.
type CleanupTree struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Reason string `json:"reason,omitempty"`
}

// WorkspacesCleanedPayload records a cleanup of a finished run (B19).
type WorkspacesCleanedPayload struct {
	Dirty string        `json:"dirty"`
	Items []CleanupItem `json:"items"`
	// Validation are the run's validation work trees that were on disk.
	Validation []CleanupTree `json:"validation,omitempty"`
}
