package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/envguard"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/planner"
)

// ErrNoPlanner means the controller has no planning agent.
var ErrNoPlanner = errors.New("engine: no planning agent is configured")

// DefaultDraftAttempts is how often the planning agent is run for one
// draft when its proposals fail the plan check (CL-73).
const DefaultDraftAttempts = 3

// PlanRequest is one run of the planning agent.
type PlanRequest struct {
	// ID names the draft (evidence folder, logs).
	ID string
	// Workspace is a detached work tree at the base commit; the agent only
	// reads it.
	Workspace string
	Binding   string
	// Brief is the rendered brief (planner.RenderBrief).
	Brief string
	// Env is the managed environment, as for a reviewer. It can hold
	// credentials of the daemon; do not store or log it.
	Env []string
}

// Planner runs the planning agent once and returns its answer text (B18,
// CL-71).
type Planner interface {
	Plan(ctx context.Context, req PlanRequest) (string, error)
}

// DraftInput asks for a plan proposal.
type DraftInput struct {
	// ID names the draft; evidence goes to <data>/planning/<ID>.
	ID       string
	Request  planner.Request
	Defaults planner.Defaults
	// PriorPlan and Feedback make a revision of a plan the owner saw
	// (CL-75).
	PriorPlan []byte
	Feedback  string
	// RunID is the run whose plan is revised. The brief then carries the
	// guidance that run pinned; without it, the documents as they are now
	// (what a new run pins). When that run's plan is approved, the draft is a
	// new version of the plan in force (a plan migration, AT45): it keeps the
	// run's base and settings, the agent reads the run's integrated results,
	// and the brief says where each task stands.
	RunID string
	// EarlierRuns are runs of the same project, the newest first. The brief
	// says how long a validation took in them (B12 F88).
	EarlierRuns []string
	// MaxAttempts bounds the agent runs (default DefaultDraftAttempts).
	MaxAttempts int
}

// DraftOutcome is what a draft ended with. Exactly one of Questions and
// Plan is set unless the agent never produced a plan that parses (Failure
// then says why and the caller has nothing to show).
type DraftOutcome struct {
	// Plan is a schema v2 plan that parses; Report is its plan check. A
	// plan with errors was not fixed within the attempts (CL-73).
	Plan   []byte
	Report plan.Report
	// Request is the request as checked (revision filled).
	Request planner.Request
	// Questions are the agent's questions instead of a plan (CL-74).
	Questions   []string
	Attempts    int
	BriefDigest string
	Failure     string
}

// DraftPlan runs the planning agent until its proposal passes the plan
// check, it asks a question, or the attempts run out. It records no fact
// and does not take the controller's lock (CL-70): the caller turns the
// plan into a run (CreateRun) or a new proposal (ProposePlan).
func (c *Controller) DraftPlan(ctx context.Context, in DraftInput) (DraftOutcome, error) {
	if c.d.Planner == nil {
		return DraftOutcome{}, ErrNoPlanner
	}
	if !plan.ValidID(in.ID) {
		return DraftOutcome{}, fmt.Errorf("%w: draft id %q", ErrInvalidCommand, in.ID)
	}
	req, err := in.Request.Normalize()
	if err != nil {
		return DraftOutcome{}, fmt.Errorf("%w: %v", ErrInvalidCommand, err)
	}
	d := in.Defaults
	// A new version of a working run's plan (a plan migration).
	var inForce *plan.Plan
	readAt := ""
	var progress *planner.Progress
	if in.RunID != "" {
		st, err := c.load(ctx, in.RunID)
		if err != nil {
			return DraftOutcome{}, err
		}
		if st.proj.Run.PlanApproved && st.plan != nil {
			inForce = st.plan
			d.TargetRef, d.BaseSHA = inForce.Base.TargetRef, inForce.Base.ExpectedTargetSHA
			readAt = inForce.Base.ExpectedTargetSHA
			if st.manifest.Version > 0 {
				readAt = st.manifest.CurrentTip()
			}
			if len(d.Workers) > 0 {
				d.Workers = offeredTo(inForce, d.Workers)
				d.WorkerBindings, d.WorkerBinding = nil, ""
			}
			progress = &planner.Progress{Tip: readAt}
			for _, t := range inForce.Tasks {
				state := "not started"
				if tv := st.proj.Task(t.ID); tv != nil {
					state = progressState(tv)
				}
				progress.Tasks = append(progress.Tasks, planner.TaskProgress{ID: t.ID, State: state})
			}
		}
	}
	if d.BaseSHA == "" {
		sha, ok, err := gitx.ResolveRef(ctx, c.d.Git, c.d.Repo, d.TargetRef)
		if err != nil {
			return DraftOutcome{}, err
		}
		if !ok {
			return DraftOutcome{}, fmt.Errorf("%w: %s does not exist", ErrBadBase, d.TargetRef)
		}
		d.BaseSHA = sha
	}
	if len(d.Profiles) == 0 {
		for id, p := range c.d.Profiles {
			info := planner.ProfileInfo{ID: id, Checks: []string{}}
			for _, ch := range p.Checks {
				info.Checks = append(info.Checks, ch.ID)
			}
			d.Profiles = append(d.Profiles, info)
		}
	}
	d.Reviewers = nil
	for _, r := range c.namedReviewers() {
		d.Reviewers = append(d.Reviewers, planner.ReviewerInfo{ID: r, Vendor: c.vendor(r)})
	}
	d.IgnoreCase, d.AnyWorker = c.d.IgnoreCase, c.assignment().assigns()
	if d, err = d.Normalize(); err != nil {
		return DraftOutcome{}, fmt.Errorf("%w: %v", ErrInvalidCommand, err)
	}
	gText, gDigest, err := c.draftGuidance(ctx, in.RunID)
	if err != nil {
		return DraftOutcome{}, err
	}
	if readAt == "" {
		readAt = d.BaseSHA
	}
	taken := c.measured(ctx, in, readAt)
	for i, p := range d.Profiles {
		d.Profiles[i].Taken = taken[p.ID]
	}
	// LFS files that cannot come into a work tree are the repository's
	// problem, not the plan's: say so before the agent runs, whose attempts
	// could not fix it (AT77).
	lfs, err := gitx.LFSStatus(ctx, c.d.Git, c.d.Repo, readAt)
	if err != nil && !lfs.Used {
		return DraftOutcome{}, err
	}
	if why := lfsProblem(lfs, err); why != "" {
		return DraftOutcome{Request: req, Failure: "the base stores files with Git LFS, but " + why}, nil
	}
	tree, err := gitx.ListTree(ctx, c.d.Git, c.d.Repo, readAt)
	if err != nil {
		return DraftOutcome{}, err
	}
	files := make([]string, 0, len(tree))
	for _, e := range tree {
		files = append(files, e.Path)
	}
	sort.Strings(files)

	evidence, err := c.dir("planning", in.ID)
	if err != nil {
		return DraftOutcome{}, err
	}
	root, err := c.dir("plan")
	if err != nil {
		return DraftOutcome{}, err
	}
	ws := filepath.Join(root, c.d.NewID("plan"))
	if err := gitx.WorktreeAdd(ctx, c.d.Git, c.d.Repo, ws, readAt, ""); err != nil {
		return DraftOutcome{}, err
	}
	defer func() { _ = gitx.WorktreeRemove(context.Background(), c.d.Git, c.d.Repo, ws) }()
	pf, err := envguard.RunPreflight(ctx, c.d.Git, ws)
	if err != nil {
		return DraftOutcome{}, err
	}
	env := guardedEnv(c.d.WorkerEnv, pf)
	if vs := envguard.Verify(env); len(vs) > 0 {
		return DraftOutcome{}, fmt.Errorf("engine: planning environment fails verification: %+v", vs)
	}

	max := in.MaxAttempts
	if max <= 0 {
		max = DefaultDraftAttempts
	}
	out := DraftOutcome{Request: req}
	var prior *planner.Prior
	if len(in.PriorPlan) > 0 || in.Feedback != "" {
		prior = &planner.Prior{Feedback: in.Feedback}
		if len(in.PriorPlan) > 0 {
			if prior.Proposal, err = planner.Part(in.PriorPlan); err != nil {
				return DraftOutcome{}, err
			}
		}
	}
	for n := 1; n <= max; n++ {
		brief := planner.Brief{Request: req, Defaults: d, Files: files, Prior: prior, Guidance: gText, GuidanceDigest: gDigest, Progress: progress}
		text := planner.RenderBrief(brief)
		out.Attempts, out.BriefDigest = n, string(brief.Digest())
		_ = os.WriteFile(filepath.Join(evidence, fmt.Sprintf("attempt-%d.brief.md", n)), []byte(text), 0o600)
		answer, err := c.d.Planner.Plan(ctx, PlanRequest{ID: in.ID, Workspace: ws, Binding: c.d.PlannerBinding, Brief: text, Env: env})
		_ = os.WriteFile(filepath.Join(evidence, fmt.Sprintf("attempt-%d.out.txt", n)), []byte(answer), 0o600)
		if err != nil {
			return DraftOutcome{}, err
		}
		pr, ok := planner.ParseProposal(answer)
		if !ok {
			out.Failure = "the planning agent ended without a plan or questions"
			prior = &planner.Prior{Feedback: in.Feedback, Issues: []plan.Issue{{Code: plan.CodeSchema, Severity: "error", Where: "answer",
				Msg: "the answer did not end with a JSON object holding \"plan\" or \"questions\""}}}
			continue
		}
		if len(pr.Plan) == 0 {
			out.Questions, out.Failure = pr.Questions, ""
			return out, nil
		}
		issues, raw, rep := c.checkDraft(ctx, pr, req, d, inForce)
		if raw != nil {
			out.Plan, out.Report = raw, rep
		}
		if len(issues) == 0 {
			out.Failure = ""
			return out, nil
		}
		out.Failure = fmt.Sprintf("the plan check refused the proposal: %s at %s: %s", issues[0].Code, issues[0].Where, issues[0].Msg)
		prior = &planner.Prior{Proposal: string(pr.Plan), Issues: issues, Feedback: in.Feedback}
	}
	return out, nil
}

// draftGuidance is the guidance text a plan is drafted under: what the
// tasks' workers will be given. A revision of a run's plan gets the snapshot
// that run pinned; a new request gets the documents as they are now, which
// is what the run made from the plan pins. Documents that cannot be read
// fail the draft, as they would fail the run's creation.
func (c *Controller) draftGuidance(ctx context.Context, runID string) (string, digest.Digest, error) {
	if runID != "" {
		st, err := c.load(ctx, runID)
		if err != nil {
			return "", "", err
		}
		if g := st.proj.Run.Guidance; g != nil {
			return st.guidanceText(), g.Digest, nil
		}
		return "", "", nil
	}
	snap, ok, err := c.resolveGuidance(ctx)
	if err != nil || !ok {
		return "", "", err
	}
	return snap.Text, snap.Digest, nil
}

// checkDraft assembles the agent's part into a plan and checks it like
// CreateRun does. raw is nil when no plan could be built. A new version of
// the plan in force (inForce set) takes that plan's run settings, whatever
// the owner's settings say now, and is checked like ProposePlan checks a
// plan migration: the same base, and nothing but tasks, artifacts and limits
// changed.
func (c *Controller) checkDraft(ctx context.Context, pr planner.Proposal, req planner.Request, d planner.Defaults, inForce *plan.Plan) (issues []plan.Issue, raw []byte, rep plan.Report) {
	schema := func(err error) []plan.Issue {
		is := plan.Issue{Code: plan.CodeSchema, Severity: "error", Where: "plan", Msg: err.Error()}
		var pe *plan.ParseError
		if errors.As(err, &pe) {
			if pe.Field != "" {
				is.Where = pe.Field
			}
			is.Msg = pe.Msg
		}
		return []plan.Issue{is}
	}
	raw, err := planner.Assemble(pr.Plan, req, d)
	if err != nil {
		return schema(err), nil, plan.Report{}
	}
	if inForce != nil {
		next, err := plan.Parse(raw)
		if err != nil {
			return schema(err), nil, plan.Report{}
		}
		next.SchemaVersion, next.ProjectID, next.HostID = inForce.SchemaVersion, inForce.ProjectID, inForce.HostID
		next.Request.PackageID, next.Policy, next.Base = inForce.Request.PackageID, inForce.Policy, inForce.Base
		next.Publication, next.Providers, next.Validation = inForce.Publication, inForce.Providers, inForce.Validation
		next.Integration, next.Apply, next.Resources = inForce.Integration, inForce.Apply, inForce.Resources
		// The run's limits stay what was approved; the owner's defaults may
		// have changed since.
		next.Limits = inForce.Limits
		if raw, err = json.Marshal(next); err != nil {
			return schema(err), nil, plan.Report{}
		}
		if _, err := plan.DiffPlans(inForce, next); err != nil {
			return schema(err), raw, plan.Report{}
		}
	}
	p, rep, _, err := c.checkPlan(ctx, raw, req.Coverage(), req.Revision, inForce)
	if err != nil {
		return schema(err), nil, plan.Report{}
	}
	// What only the agent is asked for comes back to it, but does not keep the
	// owner from approving the plan: it is not in the report.
	return append(append([]plan.Issue{}, rep.Errors...), planner.CheckWorkers(p, d, settledTasks(inForce, p))...), raw, rep
}

// offeredTo limits the workers the agent may assign to those a new version of
// the plan in force can name: a plan migration keeps the run's list. A run
// whose list has none of them keeps the workers its tasks have.
func offeredTo(inForce *plan.Plan, workers []planner.WorkerInfo) []planner.WorkerInfo {
	out := []planner.WorkerInfo{}
	for _, w := range workers {
		if slices.Contains(inForce.Providers.AllowedBindings, w.ID) {
			out = append(out, w)
		}
	}
	if len(out) > 0 {
		return out
	}
	for i := range inForce.Tasks {
		b := inForce.Binding(&inForce.Tasks[i])
		if b != "" && !slices.ContainsFunc(out, func(w planner.WorkerInfo) bool { return w.ID == b }) {
			out = append(out, planner.WorkerInfo{ID: b})
		}
	}
	return out
}

// progressState says where a task of a working run stands, for the brief of
// a new plan version.
func progressState(tv *fact.TaskView) string {
	switch tv.State {
	case fact.StateIntegrated:
		return "integrated"
	case fact.StateAdopted:
		return "accepted, not integrated yet"
	case fact.StateReserved, fact.StateImplementing, fact.StateValidating, fact.StateReviewing, fact.StateRouting:
		return "in progress"
	case fact.StateHeld, fact.StateWaitingInput:
		return "held"
	case fact.StateStale:
		return "to be done again"
	case fact.StateCancelled:
		if tv.Abandoned {
			return "abandoned"
		}
	}
	return "not started"
}
