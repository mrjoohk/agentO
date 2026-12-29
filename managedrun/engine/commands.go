package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/pathglob"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// CreateRunInput creates a run from a plan.
type CreateRunInput struct {
	// RunID is optional; a new ID is generated when empty.
	RunID        string
	ProjectID    string
	Plan         []byte
	Requirements plan.Requirements
	// Queue creates the run even when another run of its target is not
	// finished: it then waits in line (D22, AT63) and its turn comes when
	// the runs created before it are applied or cancelled. Without Queue
	// such a create is refused with TargetBusyError.
	Queue bool
}

// TargetBusyError is returned when another active run uses the same
// (project, target_ref) (D22). The waiting line itself is kept by the
// caller (AO adapter); errors.Is(err, ErrTargetBusy) holds.
type TargetBusyError struct {
	ActiveRun string
}

func (e *TargetBusyError) Error() string {
	return fmt.Sprintf("%v: run %s is active on this target", ErrTargetBusy, e.ActiveRun)
}

// Is makes errors.Is(err, ErrTargetBusy) true.
func (e *TargetBusyError) Is(target error) bool { return target == ErrTargetBusy }

// settledTasks are the tasks of next that are the same work in the plan in
// force (nil: none).
func settledTasks(inForce, next *plan.Plan) map[string]bool {
	out := map[string]bool{}
	if inForce == nil {
		return out
	}
	for i := range next.Tasks {
		t := &next.Tasks[i]
		old, ok := inForce.Task(t.ID)
		if !ok {
			continue
		}
		a, aerr := plan.TaskDigest(inForce, old)
		b, berr := plan.TaskDigest(next, t)
		out[t.ID] = aerr == nil && berr == nil && a == b
	}
	return out
}

// checkPlan parses and lints a proposed plan against the repository and the
// request revision the run is at. A returned error means nothing may be
// recorded; lint problems are in the report. A new version for an approved
// run (inForce, the plan it works by) keeps the run's base, wherever the
// target is now: the run started there. Tasks it keeps as they are were
// checked against the owner's rules on workers when they were approved; the
// lists behind those rules may have moved since.
func (c *Controller) checkPlan(ctx context.Context, raw []byte, reqs plan.Requirements, runRevision int, inForce *plan.Plan) (*plan.Plan, plan.Report, digest.Digest, error) {
	p, err := plan.Parse(raw)
	if err != nil {
		return nil, plan.Report{}, "", err
	}
	if _, err := gitx.CheckVersion(ctx, c.d.Git, gitx.MinVersion); err != nil {
		return nil, plan.Report{}, "", err
	}
	if inForce != nil {
		if keep := inForce.Base; p.Base != keep {
			return nil, plan.Report{}, "", fmt.Errorf("%w: a new plan version keeps the run's base %s at %s", ErrBadBase, keep.TargetRef, short(keep.ExpectedTargetSHA))
		}
	} else {
		if !gitx.IsCommit(ctx, c.d.Git, c.d.Repo, p.Base.ExpectedTargetSHA) {
			return nil, plan.Report{}, "", fmt.Errorf("%w: %s is not a commit", ErrBadBase, p.Base.ExpectedTargetSHA)
		}
		cur, ok, err := gitx.ResolveRef(ctx, c.d.Git, c.d.Repo, p.Base.TargetRef)
		if err != nil {
			return nil, plan.Report{}, "", err
		}
		if !ok || cur != p.Base.ExpectedTargetSHA {
			return nil, plan.Report{}, "", fmt.Errorf("%w: %s is at %s, plan expects %s", ErrBadBase, p.Base.TargetRef, cur, p.Base.ExpectedTargetSHA)
		}
	}
	opt := plan.LintOptions{IgnoreCase: c.d.IgnoreCase, Reviewers: c.namedReviewers(), Vendor: c.d.Vendor, AnyWorker: c.assignment().assigns()}
	if c.d.WorkerRules != nil {
		opt.Workers, opt.Settled = c.d.WorkerRules(), settledTasks(inForce, p)
	}
	rep := plan.Lint(p, reqs, opt)
	if reqs.Revision != 0 && reqs.Revision != runRevision {
		rep.Errors = append(rep.Errors, plan.Issue{Code: plan.CodeSchema, Severity: "error", Where: "requirements.revision",
			Msg: fmt.Sprintf("requirements are for request revision %d, the request is at %d", reqs.Revision, runRevision)})
	}
	if p.Request.Revision != runRevision {
		rep.Errors = append(rep.Errors, plan.Issue{Code: plan.CodeSchema, Severity: "error", Where: "request.revision",
			Msg: fmt.Sprintf("plan was made for request revision %d, the request is at %d", p.Request.Revision, runRevision)})
	}
	for _, t := range p.Tasks {
		if t.ValidationProfileID != "" {
			if _, ok := c.d.Profiles[t.ValidationProfileID]; !ok {
				rep.Errors = append(rep.Errors, plan.Issue{Code: plan.CodeValidationMissing, Severity: "error", Where: "task " + t.ID,
					Msg: fmt.Sprintf("validation profile %q is not registered", t.ValidationProfileID)})
			}
		}
	}
	if err := c.checkRepo(ctx, p, &rep); err != nil {
		return nil, rep, "", err
	}
	pd, err := plan.Digest(p)
	if err != nil {
		return nil, rep, "", err
	}
	return p, rep, pd, nil
}

func proposal(p *plan.Plan, pd digest.Digest, rep plan.Report) fact.PlanProposedPayload {
	return fact.PlanProposedPayload{Plan: mustJSON(p), PlanDigest: pd, RequestRevision: p.Request.Revision,
		OwnerPolicyVersion: p.Policy.OwnerPolicyVersion, Approvable: rep.Approvable(), Lint: mustJSON(rep)}
}

// CreateRun checks the plan and records RunCreated and PlanProposed. The
// lint report is returned even when the plan is not approvable; an error
// means no run was created. With an explicit RunID the call is idempotent:
// repeating it returns the existing run, and a creation that stopped after
// RunCreated is completed.
func (c *Controller) CreateRun(ctx context.Context, principal string, in CreateRunInput) (string, plan.Report, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if in.RunID != "" && !plan.ValidID(in.RunID) {
		return "", plan.Report{}, fmt.Errorf("%w: run id %q", ErrInvalidCommand, in.RunID)
	}
	reqRev := in.Requirements.Revision
	if reqRev == 0 {
		probe, err := plan.Parse(in.Plan)
		if err != nil {
			return "", plan.Report{}, err
		}
		reqRev = probe.Request.Revision
	}
	p, rep, pd, err := c.checkPlan(ctx, in.Plan, in.Requirements, reqRev, nil)
	if err != nil {
		return "", rep, err
	}
	run := in.RunID
	if run != "" {
		fs, err := c.d.Facts.List(ctx, run, 0)
		if err != nil {
			return "", plan.Report{}, err
		}
		if len(fs) > 0 {
			return c.resumeCreate(ctx, principal, run, fs, in, p, pd, rep)
		}
	}
	ahead, err := c.unfinishedOn(ctx, in.ProjectID, p.Base.TargetRef, "")
	if err != nil {
		return "", plan.Report{}, err
	}
	if len(ahead) > 0 && !in.Queue {
		return "", plan.Report{}, &TargetBusyError{ActiveRun: ahead[0]}
	}
	// The guidance is read before anything is recorded: a run that cannot
	// read its guidance documents is not created.
	snap, hasGuidance, err := c.resolveGuidance(ctx)
	if err != nil {
		return "", plan.Report{}, err
	}
	if run == "" {
		run = c.d.NewID("run")
	}
	if _, err := c.record(ctx, run, fact.RunCreated, "", "", principal, fact.RunCreatedPayload{
		ProjectID: in.ProjectID, TargetRef: p.Base.TargetRef, RequestRevision: reqRev}); err != nil {
		return "", rep, err
	}
	if hasGuidance {
		if _, err := c.record(ctx, run, fact.GuidancePinned, "", "", principal, pinned(snap)); err != nil {
			return "", rep, err
		}
	}
	if len(ahead) > 0 {
		if _, err := c.record(ctx, run, fact.RunQueued, "", "", principal, fact.RunQueuedPayload{Behind: ahead[len(ahead)-1]}); err != nil {
			return "", rep, err
		}
	}
	_, err = c.record(ctx, run, fact.PlanProposed, "", "", principal, proposal(p, pd, rep))
	return run, rep, err
}

// resumeCreate handles CreateRun for a run ID that already has facts.
func (c *Controller) resumeCreate(ctx context.Context, principal, run string, fs []fact.Fact, in CreateRunInput, p *plan.Plan, pd digest.Digest, rep plan.Report) (string, plan.Report, error) {
	r := fact.Derive(fs, nil).Run
	if r.ProjectID != in.ProjectID || r.TargetRef != p.Base.TargetRef {
		return "", plan.Report{}, fmt.Errorf("%w: run %s exists for another target", ErrInvalidCommand, run)
	}
	for i := len(fs) - 1; i >= 0; i-- {
		if fs[i].Type != fact.PlanProposed {
			continue
		}
		pl, err := fact.Decode[fact.PlanProposedPayload](fs[i])
		if err != nil {
			return "", plan.Report{}, err
		}
		if pl.PlanDigest != pd {
			return "", plan.Report{}, fmt.Errorf("%w: run %s exists with another plan; use ProposePlan", ErrInvalidCommand, run)
		}
		var stored plan.Report
		if err := json.Unmarshal(pl.Lint, &stored); err != nil {
			return "", plan.Report{}, err
		}
		return run, stored, nil
	}
	// The create stopped between its facts: pin the guidance now if it did
	// not get that far.
	if r.Guidance == nil {
		snap, ok, err := c.resolveGuidance(ctx)
		if err != nil {
			return "", plan.Report{}, err
		}
		if ok {
			if _, err := c.record(ctx, run, fact.GuidancePinned, "", "", principal, pinned(snap)); err != nil {
				return "", rep, err
			}
		}
	}
	_, err := c.record(ctx, run, fact.PlanProposed, "", "", principal, proposal(p, pd, rep))
	return run, rep, err
}

// ProposePlanCmd proposes a new plan for a run that is not approved yet:
// the next planning round after lint errors or a request revision. For an
// approved run it proposes a new plan version (a plan migration, AT45).
type ProposePlanCmd struct {
	ID           string            `json:"-"`
	RunID        string            `json:"run_id"`
	Plan         json.RawMessage   `json:"plan"`
	Requirements plan.Requirements `json:"requirements"`
	// RequestReason says the plan is made for a newer revision of the
	// request than the unapproved run's: the owner answered the planning
	// agent's questions, and the answers are part of the request (CL-74).
	// The run moves to the plan's revision (RequestRevised, with this
	// reason) as it takes the plan, in the same command (CL-137). A plan
	// version of an approved run keeps the run's revision.
	RequestReason string `json:"request_reason,omitempty"`
}

// ProposePlan records a new PlanProposed for an unapproved run. Each
// proposal is one planning round (limits.max_planning_rounds). The plan
// must keep the run's target ref; the lint report is returned with the
// fact. With RequestReason a plan for a newer request revision first
// records RequestRevised, so the plan is not stale.
func (c *Controller) ProposePlan(ctx context.Context, principal string, cmd ProposePlanCmd) (fact.Fact, plan.Report, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var rep plan.Report
	ran := false
	f, err := c.withReceipt(ctx, principal, "propose_plan", cmd.ID, cmd, func() (fact.Fact, error) {
		ran = true
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		r := st.proj.Run
		switch {
		case r.Cancelled || r.Applied:
			return fact.Fact{}, fmt.Errorf("%w: run is %s", ErrInvalidState, r.Phase)
		case r.PlanApproved && cmd.RequestReason != "":
			return fact.Fact{}, fmt.Errorf("%w: a new plan version keeps the run's request revision %d", ErrInvalidCommand, r.RequestRevision)
		case r.PlanApproved:
			return c.proposeMigration(ctx, st, principal, cmd, &rep)
		case st.led.RunRemaining(budget.Planning) <= 0:
			return fact.Fact{}, fmt.Errorf("%w: planning rounds", ErrBudget)
		}
		// The revision the plan is checked against: the run's, or the
		// plan's newer one when the command revises the request with it.
		// (A retry after RequestRevised finds the run there already.)
		rev := r.RequestRevision
		if cmd.RequestReason != "" {
			if probe, err := plan.Parse(cmd.Plan); err == nil && probe.Request.Revision > rev {
				rev = probe.Request.Revision
			}
		}
		p, report, pd, err := c.checkPlan(ctx, cmd.Plan, cmd.Requirements, rev, nil)
		rep = report
		switch {
		case errors.Is(err, plan.ErrSchema), errors.Is(err, ErrBadBase), errors.Is(err, gitx.ErrGitTooOld):
			// Deterministic refusals are stored in the receipt.
			return fact.Fact{}, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
		case err != nil:
			return fact.Fact{}, err
		}
		if p.Base.TargetRef != r.TargetRef {
			return fact.Fact{}, fmt.Errorf("%w: plan targets %s, the run targets %s", ErrInvalidCommand, p.Base.TargetRef, r.TargetRef)
		}
		if rev > r.RequestRevision {
			if _, err := c.recordCmd(ctx, st, cmd.ID, fact.RequestRevised, "", principal,
				fact.RequestRevisedPayload{Revision: rev, Reason: cmd.RequestReason}); err != nil {
				return fact.Fact{}, err
			}
		}
		return c.recordCmd(ctx, st, cmd.ID, fact.PlanProposed, "", principal, proposal(p, pd, report))
	})
	if err == nil && !ran {
		// A replayed receipt: the report is in the recorded fact.
		if pl, derr := fact.Decode[fact.PlanProposedPayload](f); derr == nil {
			_ = json.Unmarshal(pl.Lint, &rep)
		}
	}
	return f, rep, err
}

// targetBusy returns an active run on the same (project, target_ref).
func (c *Controller) targetBusy(ctx context.Context, project, target string) (string, error) {
	runs, err := c.unfinishedOn(ctx, project, target, "")
	if err != nil || len(runs) == 0 {
		return "", err
	}
	return runs[0], nil
}

// TargetBusy returns the unfinished run that has (project, target), or ""
// when the target is free. A caller that is about to spend something on a
// new run (a planning agent's call) asks before it does.
func (c *Controller) TargetBusy(ctx context.Context, project, target string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.targetBusy(ctx, project, target)
}

// unfinishedOn lists the runs of (project, target) that are neither applied
// nor cancelled, in the order they were created. With before set, only the
// runs created before that run.
func (c *Controller) unfinishedOn(ctx context.Context, project, target, before string) ([]string, error) {
	all, err := c.d.Facts.List(ctx, "", 0)
	if err != nil {
		return nil, err
	}
	byRun := map[string][]fact.Fact{}
	var order []string
	for _, f := range all {
		if _, ok := byRun[f.RunID]; !ok {
			order = append(order, f.RunID)
		}
		byRun[f.RunID] = append(byRun[f.RunID], f)
	}
	var out []string
	for _, run := range order {
		if run == before {
			break
		}
		r := fact.Derive(byRun[run], nil).Run
		if r.ProjectID == project && r.TargetRef == target && !r.Applied && !r.Cancelled {
			out = append(out, run)
		}
	}
	return out, nil
}

// dequeue is the Step of a queued run: its turn comes when no run of its
// target that was created before it is left. Then the run is what a new run
// is: the guidance is pinned as it is now, and a plan made for a target
// that has moved since has to be proposed again. Until then the fact of
// what it waits behind follows the line.
func (c *Controller) dequeue(ctx context.Context, st *runState) (bool, error) {
	r := st.proj.Run
	ahead, err := c.unfinishedOn(ctx, r.ProjectID, r.TargetRef, st.runID)
	if err != nil {
		return false, err
	}
	if len(ahead) > 0 {
		if last := ahead[len(ahead)-1]; last != r.QueuedBehind {
			_, err := c.record(ctx, st.runID, fact.RunQueued, "", "", "", fact.RunQueuedPayload{Behind: last})
			return err == nil, err
		}
		return false, nil
	}
	cur, _, err := gitx.ResolveRef(ctx, c.d.Git, c.d.Repo, r.TargetRef)
	if err != nil {
		return false, err
	}
	if snap, ok, err := c.resolveGuidance(ctx); err != nil {
		return false, err
	} else if ok && (r.Guidance == nil || r.Guidance.Digest != snap.Digest) {
		if _, err := c.record(ctx, st.runID, fact.GuidancePinned, "", "", "", pinned(snap)); err != nil {
			return false, err
		}
	}
	stale := st.plan != nil && st.plan.Base.ExpectedTargetSHA != cur
	_, err = c.record(ctx, st.runID, fact.RunDequeued, "", "", "", fact.RunDequeuedPayload{TargetSHA: cur, BaseStale: stale})
	return err == nil, err
}

// withReceipt runs a command once per command ID (draft 15.4).
func (c *Controller) withReceipt(ctx context.Context, principal, kind, id string, payload any, fn func() (fact.Fact, error)) (fact.Fact, error) {
	if id == "" {
		return fact.Fact{}, fmt.Errorf("%w: command id is required", ErrInvalidCommand)
	}
	dg, err := digest.Of(map[string]any{"kind": kind, "principal": principal, "payload": payload})
	if err != nil {
		return fact.Fact{}, err
	}
	if r, ok, err := c.d.Receipts.Get(ctx, id); err != nil {
		return fact.Fact{}, err
	} else if ok {
		if r.Digest != dg {
			return fact.Fact{}, ErrReceiptConflict
		}
		if r.Code != "" {
			return fact.Fact{}, &replayError{sentinel: errorCodes[r.Code], msg: r.Msg}
		}
		var f fact.Fact
		if err := json.Unmarshal(r.Result, &f); err != nil {
			return fact.Fact{}, err
		}
		return f, nil
	}
	f, err := fn()
	if err != nil && codeOf(err) != "error" {
		// A refusal. If this command already recorded a fact, it took effect
		// in an earlier attempt whose receipt was lost (the daemon stopped
		// between the fact and the receipt), and what it is refused for now
		// is its own effect: the plan it approved is approved. The command
		// succeeded then, so it succeeds now, with that fact.
		if prior, ok := c.commandFact(ctx, payload, id); ok {
			f, err = prior, nil
		}
	}
	rec := Receipt{ID: id, Digest: dg}
	switch code := codeOf(err); {
	case err == nil:
		rec.Result = mustJSON(f)
	case code != "error":
		rec.Code, rec.Msg = code, err.Error()
	default:
		return f, err // transient: allow a retry with the same id
	}
	if perr := c.d.Receipts.Put(ctx, rec); perr != nil {
		return f, perr
	}
	return f, err
}

// commandFact returns the last fact the command id recorded on its run. The
// run is the run_id of the command's payload.
func (c *Controller) commandFact(ctx context.Context, payload any, id string) (fact.Fact, bool) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fact.Fact{}, false
	}
	var k struct {
		RunID string `json:"run_id"`
	}
	if json.Unmarshal(raw, &k) != nil || k.RunID == "" {
		return fact.Fact{}, false
	}
	fs, err := c.d.Facts.List(ctx, k.RunID, 0)
	if err != nil {
		return fact.Fact{}, false
	}
	for i := len(fs) - 1; i >= 0; i-- {
		if fs[i].Command == id {
			return fs[i], true
		}
	}
	return fact.Fact{}, false
}

// ApprovePlanCmd approves the current plan. For an approved run it approves
// the proposed plan version: MigrationDigest is then the digest of the
// migration preview the owner was shown (run.migration.preview_digest).
type ApprovePlanCmd struct {
	ID                 string        `json:"-"`
	RunID              string        `json:"run_id"`
	PlanDigest         digest.Digest `json:"plan_digest"`
	RequestRevision    int           `json:"request_revision"`
	OwnerPolicyVersion string        `json:"owner_policy_version"`
	MigrationDigest    digest.Digest `json:"migration_digest,omitempty"`
}

// ApprovePlan records PlanApproved when digest, request revision and owner
// policy version all match the current plan (REQ-006). The principal comes
// from the authenticated server context, never from the payload.
func (c *Controller) ApprovePlan(ctx context.Context, principal string, cmd ApprovePlanCmd) (fact.Fact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withReceipt(ctx, principal, "approve_plan", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		r := st.proj.Run
		switch {
		case r.Cancelled || r.Applied:
			return fact.Fact{}, fmt.Errorf("%w: run is %s", ErrInvalidState, r.Phase)
		case r.PlanApproved:
			return c.approveMigration(ctx, st, principal, cmd)
		case r.QueuedBehind != "":
			return fact.Fact{}, fmt.Errorf("%w: the run is queued behind %s", ErrInvalidState, r.QueuedBehind)
		case r.PlanBaseStale:
			return fact.Fact{}, fmt.Errorf("%w: the target moved while the run was queued; propose the plan for the new base", ErrStalePrecondition)
		case !r.PlanApprovable:
			return fact.Fact{}, ErrPlanNotApprovable
		case cmd.PlanDigest != r.PlanDigest:
			return fact.Fact{}, fmt.Errorf("%w: plan digest %s, current %s", ErrStalePrecondition, cmd.PlanDigest.Short(), r.PlanDigest.Short())
		case cmd.RequestRevision != r.RequestRevision || r.PlanRequestRevision != r.RequestRevision:
			return fact.Fact{}, fmt.Errorf("%w: request revision %d, current %d, plan made for %d", ErrStalePrecondition, cmd.RequestRevision, r.RequestRevision, r.PlanRequestRevision)
		case cmd.OwnerPolicyVersion != r.OwnerPolicyVersion:
			return fact.Fact{}, fmt.Errorf("%w: owner policy %s, current %s", ErrStalePrecondition, cmd.OwnerPolicyVersion, r.OwnerPolicyVersion)
		case c.d.Policy.Digest != "" && c.d.Policy.Version != "" && r.OwnerPolicyVersion != c.d.Policy.Version:
			// The plan was written for another version of the owner's policy
			// than the host enforces: it has to be proposed again for this one.
			return fact.Fact{}, fmt.Errorf("%w: the plan names owner policy %s, the host enforces %s; propose the plan again", ErrStalePrecondition, r.OwnerPolicyVersion, c.d.Policy.Version)
		}
		if c.d.Policy.Digest != "" {
			// The policy the plan is approved under, pinned before the
			// approval itself so that the approval is the command's fact.
			if _, err := c.recordCmd(ctx, st, cmd.ID, fact.PolicyPinned, "", principal, fact.PolicyPinnedPayload{
				Version: c.d.Policy.Version, Digest: c.d.Policy.Digest}); err != nil {
				return fact.Fact{}, err
			}
		}
		return c.recordCmd(ctx, st, cmd.ID, fact.PlanApproved, "", principal, fact.PlanApprovedPayload{
			PlanDigest: cmd.PlanDigest, RequestRevision: cmd.RequestRevision, OwnerPolicyVersion: cmd.OwnerPolicyVersion})
	})
}

// ReviseRequestCmd moves the request package to a new revision.
type ReviseRequestCmd struct {
	ID       string `json:"-"`
	RunID    string `json:"run_id"`
	Revision int    `json:"revision"`
	Reason   string `json:"reason"`
}

// ReviseRequest records RequestRevised. An unapproved plan for an older
// revision becomes stale.
func (c *Controller) ReviseRequest(ctx context.Context, principal string, cmd ReviseRequestCmd) (fact.Fact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withReceipt(ctx, principal, "revise_request", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		if cmd.Revision <= st.proj.Run.RequestRevision {
			return fact.Fact{}, fmt.Errorf("%w: revision %d is not newer than %d", ErrInvalidCommand, cmd.Revision, st.proj.Run.RequestRevision)
		}
		return c.recordCmd(ctx, st, cmd.ID, fact.RequestRevised, "", principal, fact.RequestRevisedPayload{Revision: cmd.Revision, Reason: cmd.Reason})
	})
}

// GrantBudgetCmd raises a cap (BudgetGrant).
type GrantBudgetCmd struct {
	ID         string        `json:"-"`
	RunID      string        `json:"run_id"`
	TaskID     string        `json:"task_id,omitempty"`
	Bucket     string        `json:"bucket"`
	Delta      int           `json:"delta"`
	PlanDigest digest.Digest `json:"plan_digest"`
}

var grantable = map[string]bool{
	budget.Repair: true, budget.Review: true, budget.Reopen: true, budget.InfraRetry: true, budget.Integration: true,
	budget.Planning: true, budget.Rotation: true, budget.Handoff: true, budget.Analysis: true,
	budget.AgentMinutes: true, budget.ValidationMinutes: true,
}

// budgetHold reports whether a hold reason is an exhausted budget.
func budgetHold(reason string) bool {
	return strings.Contains(reason, "exhausted") || strings.HasPrefix(reason, "budget_exhausted:") || strings.Contains(reason, "budget left")
}

// GrantBudget records BudgetGranted without changing the plan digest
// (REQ-032). A task (or the run) held on an exhausted budget is released
// with a retry decision. Facts carry the command ID, so a retry after a
// partial failure does not grant twice.
func (c *Controller) GrantBudget(ctx context.Context, principal string, cmd GrantBudgetCmd) (fact.Fact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withReceipt(ctx, principal, "grant_budget", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		if !grantable[cmd.Bucket] || cmd.Delta <= 0 {
			return fact.Fact{}, fmt.Errorf("%w: bucket %q delta %d", ErrInvalidCommand, cmd.Bucket, cmd.Delta)
		}
		if cmd.PlanDigest != st.proj.Run.PlanDigest {
			return fact.Fact{}, fmt.Errorf("%w: plan digest changed", ErrStalePrecondition)
		}
		var tv *fact.TaskView
		if cmd.TaskID != "" {
			if tv = st.proj.Task(cmd.TaskID); tv == nil {
				return fact.Fact{}, fmt.Errorf("%w: unknown task %s", ErrInvalidCommand, cmd.TaskID)
			}
		}
		f, err := c.recordCmd(ctx, st, cmd.ID, fact.BudgetGranted, cmd.TaskID, principal, fact.BudgetGrantedPayload{
			PlanDigest: cmd.PlanDigest, Bucket: cmd.Bucket, Delta: cmd.Delta})
		if err != nil {
			return f, err
		}
		// A task or run held on an exhausted budget continues.
		release := (tv != nil && tv.State == fact.StateHeld && budgetHold(tv.HoldReason)) ||
			(tv == nil && st.proj.Run.HoldReason == budgetHoldReason(cmd.Bucket))
		if release {
			if _, err := c.recordCmd(ctx, st, cmd.ID, fact.HoldResolved, cmd.TaskID, principal, fact.HoldResolvedPayload{
				Decision: fact.DecisionRetry, Note: fmt.Sprintf("budget granted: %s +%d", cmd.Bucket, cmd.Delta)}); err != nil {
				return f, err
			}
		}
		return f, nil
	})
}

// ApproveScopeExtensionCmd adds write scope to one task (D11).
type ApproveScopeExtensionCmd struct {
	ID          string        `json:"-"`
	RunID       string        `json:"run_id"`
	TaskID      string        `json:"task_id"`
	Paths       []string      `json:"paths"`
	PlanDigest  digest.Digest `json:"plan_digest"`
	ExpectedSeq int64         `json:"expected_seq,omitempty"`
}

// ApproveScopeExtension records ScopeExtensionApproved without changing the
// plan digest. A task held on its scope extension request continues in its
// attempt; the next candidate is gated against the extended scope.
func (c *Controller) ApproveScopeExtension(ctx context.Context, principal string, cmd ApproveScopeExtensionCmd) (fact.Fact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withReceipt(ctx, principal, "approve_scope_extension", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		tv := st.proj.Task(cmd.TaskID)
		switch {
		case tv == nil:
			return fact.Fact{}, fmt.Errorf("%w: unknown task %s", ErrInvalidCommand, cmd.TaskID)
		case len(cmd.Paths) == 0:
			return fact.Fact{}, fmt.Errorf("%w: no paths", ErrInvalidCommand)
		case cmd.PlanDigest != st.proj.Run.PlanDigest || !st.proj.Run.PlanApproved:
			return fact.Fact{}, fmt.Errorf("%w: plan digest changed or plan not approved", ErrStalePrecondition)
		case cmd.ExpectedSeq != 0 && cmd.ExpectedSeq != tv.LastSeq:
			return fact.Fact{}, fmt.Errorf("%w: task changed since seq %d", ErrStalePrecondition, cmd.ExpectedSeq)
		case tv.State == fact.StateIntegrated || tv.State == fact.StateCancelled || st.proj.Run.Cancelled || st.proj.Run.Applied:
			return fact.Fact{}, fmt.Errorf("%w: task %s is %s", ErrInvalidState, cmd.TaskID, tv.State)
		}
		for _, p := range cmd.Paths {
			if err := pathglob.Validate(p); err != nil {
				return fact.Fact{}, fmt.Errorf("%w: %v", ErrInvalidCommand, err)
			}
		}
		f, err := c.recordCmd(ctx, st, cmd.ID, fact.ScopeExtensionApproved, cmd.TaskID, principal, fact.ScopeExtensionApprovedPayload{
			PlanDigest: cmd.PlanDigest, Paths: cmd.Paths})
		if err != nil {
			return f, err
		}
		if tv.State == fact.StateHeld && tv.HoldReason == fact.ActRequestScopeExtension {
			if _, err := c.recordCmd(ctx, st, cmd.ID, fact.HoldResolved, cmd.TaskID, principal, fact.HoldResolvedPayload{
				Decision: fact.DecisionRetry, Note: "범위 확장이 승인되었다: " + strings.Join(cmd.Paths, ", ") + ". 이 경로를 포함해 작업을 마치고 완료 보고를 다시 하라"}); err != nil {
				return f, err
			}
		}
		return f, nil
	})
}

// ResolveHoldCmd decides on a held task (or the run when TaskID is empty).
type ResolveHoldCmd struct {
	ID          string `json:"-"`
	RunID       string `json:"run_id"`
	TaskID      string `json:"task_id,omitempty"`
	ExpectedSeq int64  `json:"expected_seq,omitempty"`
	Decision    string `json:"decision"` // retry | restart | abandon
	Note        string `json:"note,omitempty"`
}

// ResolveHold records HoldResolved.
func (c *Controller) ResolveHold(ctx context.Context, principal string, cmd ResolveHoldCmd) (fact.Fact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withReceipt(ctx, principal, "resolve_hold", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		if err := checkResolveHold(st, cmd); err != nil {
			return fact.Fact{}, err
		}
		return c.resolveHold(ctx, st, cmd.ID, principal, cmd)
	})
}

// checkResolveHold validates a hold decision against the current state.
func checkResolveHold(st *runState, cmd ResolveHoldCmd) error {
	switch cmd.Decision {
	case fact.DecisionRetry, fact.DecisionRestart, fact.DecisionAbandon:
	default:
		return fmt.Errorf("%w: decision %q", ErrInvalidCommand, cmd.Decision)
	}
	if cmd.TaskID == "" {
		switch {
		case st.proj.Run.HoldReason == "":
			return fmt.Errorf("%w: run is not held", ErrInvalidState)
		case cmd.Decision != fact.DecisionRetry:
			return fmt.Errorf("%w: a run hold is resolved with retry; use cancel_run to stop the run", ErrInvalidCommand)
		}
		return nil
	}
	tv := st.proj.Task(cmd.TaskID)
	switch {
	case tv == nil:
		return fmt.Errorf("%w: unknown task %s", ErrInvalidCommand, cmd.TaskID)
	case tv.State != fact.StateHeld && tv.State != fact.StateWaitingInput:
		return fmt.Errorf("%w: task %s is %s", ErrInvalidState, cmd.TaskID, tv.State)
	case cmd.ExpectedSeq != 0 && cmd.ExpectedSeq != tv.LastSeq:
		return fmt.Errorf("%w: task changed since seq %d", ErrStalePrecondition, cmd.ExpectedSeq)
	}
	return nil
}

// resolveHold records the decision (after checkResolveHold).
func (c *Controller) resolveHold(ctx context.Context, st *runState, cmdID, principal string, cmd ResolveHoldCmd) (fact.Fact, error) {
	if tv := st.proj.Task(cmd.TaskID); tv != nil && cmd.Decision == fact.DecisionRetry &&
		tv.HoldReason == fact.ActWaitQuota && st.proj.Run.Breakers[tv.LimitKey()] == fact.BreakerLimited {
		// Retrying a task that waited for a subscription limit means the
		// owner says the account is usable again: close its breaker.
		if _, err := c.recordCmd(ctx, st, cmdID, fact.ProviderLimited, "", principal, fact.ProviderLimitedPayload{
			Account: tv.LimitKey(), State: fact.BreakerNormal, Cause: "owner resumed " + cmd.TaskID}); err != nil {
			return fact.Fact{}, err
		}
	}
	if p := st.proj.Run.Policy; cmd.TaskID == "" && p != nil && c.d.Policy.Digest != "" && c.d.Policy.Digest != p.Digest &&
		strings.HasPrefix(st.proj.Run.HoldReason, fact.HoldPolicyChanged) {
		// The owner lets the run go on under the policy the host enforces now.
		if _, err := c.recordCmd(ctx, st, cmdID, fact.PolicyPinned, "", principal, fact.PolicyPinnedPayload{
			Version: c.d.Policy.Version, Digest: c.d.Policy.Digest}); err != nil {
			return fact.Fact{}, err
		}
	}
	return c.recordCmd(ctx, st, cmdID, fact.HoldResolved, cmd.TaskID, principal, fact.HoldResolvedPayload{Decision: cmd.Decision, Note: cmd.Note})
}

// clarificationPrefix starts the hold note of an answered question; the
// reviewer and later instructions read the answers back (clarificationsOf).
const clarificationPrefix = "clarification: "

// AnswerClarificationCmd answers a clarification question of a task.
type AnswerClarificationCmd struct {
	ID          string `json:"-"`
	RunID       string `json:"run_id"`
	TaskID      string `json:"task_id"`
	ExpectedSeq int64  `json:"expected_seq,omitempty"`
	Answer      string `json:"answer"`
}

// AnswerClarification raises the request revision and resumes the task
// with the answer in its next instruction (C09).
func (c *Controller) AnswerClarification(ctx context.Context, principal string, cmd AnswerClarificationCmd) (fact.Fact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withReceipt(ctx, principal, "answer_clarification", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		if tv := st.proj.Task(cmd.TaskID); tv == nil || tv.State != fact.StateWaitingInput {
			return fact.Fact{}, fmt.Errorf("%w: task %s is not waiting for input", ErrInvalidState, cmd.TaskID)
		}
		hold := ResolveHoldCmd{RunID: cmd.RunID, TaskID: cmd.TaskID, ExpectedSeq: cmd.ExpectedSeq,
			Decision: fact.DecisionRetry, Note: clarificationPrefix + cmd.Answer}
		if err := checkResolveHold(st, hold); err != nil {
			return fact.Fact{}, err
		}
		if _, err := c.recordCmd(ctx, st, cmd.ID, fact.RequestRevised, "", principal, fact.RequestRevisedPayload{
			Revision: st.proj.Run.RequestRevision + 1, Reason: "clarification for " + cmd.TaskID}); err != nil {
			return fact.Fact{}, err
		}
		return c.resolveHold(ctx, st, cmd.ID, principal, hold)
	})
}

// AnswerDecisionCmd decides something a task's worker left for the owner to
// decide. The run does not wait for it.
type AnswerDecisionCmd struct {
	ID     string `json:"-"`
	RunID  string `json:"run_id"`
	TaskID string `json:"task_id"`
	// Decision is the text of the open issue, as the task's view has it: a
	// worker that wrote its list again meanwhile may have changed it.
	Decision string `json:"decision"`
	Answer   string `json:"answer"`
}

// AnswerDecision records DecisionAnswered (B12 F86). The answer is for the
// worker of the task, as far as it still gets an instruction, for its reviewer,
// and for the tasks built on it. It opens nothing again: a finished task that is
// to be changed is reopened. Another answer to the same decision replaces it.
func (c *Controller) AnswerDecision(ctx context.Context, principal string, cmd AnswerDecisionCmd) (fact.Fact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withReceipt(ctx, principal, "answer_decision", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		tv, answer := st.proj.Task(cmd.TaskID), strings.TrimSpace(cmd.Answer)
		switch {
		case tv == nil:
			return fact.Fact{}, fmt.Errorf("%w: unknown task %s", ErrInvalidCommand, cmd.TaskID)
		case answer == "":
			return fact.Fact{}, fmt.Errorf("%w: the answer is empty", ErrInvalidCommand)
		}
		switch r := st.proj.Run; {
		case r.Cancelled || r.Applied || r.ApplyApproved != nil:
			return fact.Fact{}, fmt.Errorf("%w: run is %s", ErrInvalidState, r.Phase)
		case r.DecisionsClosed:
			return fact.Fact{}, fmt.Errorf("%w: the final package holds the decision as it is: approve it, or reopen %s", ErrInvalidState, cmd.TaskID)
		}
		if tv.Attempt == "" || !slices.ContainsFunc(tv.OpenIssues, func(i fact.OpenIssue) bool { return i.Decide && i.Text == cmd.Decision }) {
			return fact.Fact{}, fmt.Errorf("%w: %s has no such decision open: its worker may have written it again", ErrStalePrecondition, cmd.TaskID)
		}
		return c.recordCmd(ctx, st, cmd.ID, fact.DecisionAnswered, cmd.TaskID, principal, fact.DecisionAnsweredPayload{Decision: cmd.Decision, Answer: answer})
	})
}

// ReopenTaskCmd reopens an adopted task in the same plan version.
type ReopenTaskCmd struct {
	ID          string `json:"-"`
	RunID       string `json:"run_id"`
	TaskID      string `json:"task_id"`
	ExpectedSeq int64  `json:"expected_seq,omitempty"`
	Reason      string `json:"reason"`
}

// ReopenTask records TaskReopened (draft 7.5, C08). An adopted, integrated
// or abandoned task can be reopened until the apply is approved.
func (c *Controller) ReopenTask(ctx context.Context, principal string, cmd ReopenTaskCmd) (fact.Fact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withReceipt(ctx, principal, "reopen_task", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		tv := st.proj.Task(cmd.TaskID)
		switch {
		case tv == nil:
			return fact.Fact{}, fmt.Errorf("%w: unknown task %s", ErrInvalidCommand, cmd.TaskID)
		case st.proj.Run.Cancelled || st.proj.Run.ApplyApproved != nil || st.proj.Run.Applied:
			return fact.Fact{}, fmt.Errorf("%w: run is cancelled, applying or applied", ErrInvalidState)
		case tv.State != fact.StateAdopted && tv.State != fact.StateIntegrated && !(tv.State == fact.StateCancelled && tv.Abandoned):
			return fact.Fact{}, fmt.Errorf("%w: task %s is %s", ErrInvalidState, cmd.TaskID, tv.State)
		case cmd.ExpectedSeq != 0 && cmd.ExpectedSeq != tv.LastSeq:
			return fact.Fact{}, fmt.Errorf("%w: task changed since seq %d", ErrStalePrecondition, cmd.ExpectedSeq)
		case st.led.Remaining(cmd.TaskID, budget.Reopen) <= 0:
			return fact.Fact{}, fmt.Errorf("%w: reopen budget of %s", ErrBudget, cmd.TaskID)
		}
		return c.recordCmd(ctx, st, cmd.ID, fact.TaskReopened, cmd.TaskID, principal, fact.TaskReopenedPayload{Reason: cmd.Reason, Bucket: budget.Reopen})
	})
}

// CancelCmd cancels a run.
type CancelCmd struct {
	ID     string `json:"-"`
	RunID  string `json:"run_id"`
	Reason string `json:"reason,omitempty"`
}

// Cancel records CancelRequested. It is always accepted while the run is
// not applied; a critical effect already running finishes first (REQ-012).
func (c *Controller) Cancel(ctx context.Context, principal string, cmd CancelCmd) (fact.Fact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withReceipt(ctx, principal, "cancel_run", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		if st.proj.Run.Applied {
			return fact.Fact{}, fmt.Errorf("%w: run is applied", ErrInvalidState)
		}
		f, err := c.recordCmd(ctx, st, cmd.ID, fact.CancelRequested, "", principal, fact.CancelRequestedPayload{Reason: cmd.Reason})
		if err == nil {
			// Checks of a cancelled run are stopped now, not at its next step.
			c.stopChecks(ctx, cmd.RunID, false)
		}
		return f, err
	})
}

// ApproveApplyCmd approves applying the final package.
type ApproveApplyCmd struct {
	ID                string        `json:"-"`
	RunID             string        `json:"run_id"`
	PackageDigest     digest.Digest `json:"package_digest"`
	ExpectedTargetSHA string        `json:"expected_target_sha"`
	Mode              string        `json:"mode,omitempty"`
}

// ApproveApply records ApplyApproved when the package digest and expected
// target match the current final package; unrelated facts recorded after
// the package do not matter (REQ-039).
func (c *Controller) ApproveApply(ctx context.Context, principal string, cmd ApproveApplyCmd) (fact.Fact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withReceipt(ctx, principal, "approve_apply", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		r := st.proj.Run
		if r.Phase != fact.PhaseAwaitingApplyApproval || r.FinalPackage == nil {
			return fact.Fact{}, fmt.Errorf("%w: run is %s", ErrInvalidState, r.Phase)
		}
		if cmd.PackageDigest != r.FinalPackage.Digest || cmd.ExpectedTargetSHA != r.FinalPackage.ExpectedTargetSHA {
			return fact.Fact{}, fmt.Errorf("%w: final package or target changed", ErrStalePrecondition)
		}
		mode := cmd.Mode
		if mode == "" {
			mode = st.plan.ApplyMode()
		}
		switch mode {
		case plan.ApplyAuto, plan.ApplyA1, plan.ApplyA2, plan.ApplyA3:
		default:
			return fact.Fact{}, fmt.Errorf("%w: mode %q", ErrInvalidCommand, mode)
		}
		return c.recordCmd(ctx, st, cmd.ID, fact.ApplyApproved, "", principal, fact.ApplyApprovedPayload{
			PackageDigest: cmd.PackageDigest, ExpectedTargetSHA: cmd.ExpectedTargetSHA, Mode: mode})
	})
}

// IsStale reports whether err is a stale-precondition error.
func IsStale(err error) bool { return errors.Is(err, ErrStalePrecondition) }
