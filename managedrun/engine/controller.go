// Package engine is the managed run controller: it takes commands
// (create, approve, grant, reopen, cancel, apply), and Step moves a run
// forward one fact-producing transition at a time through the vertical
// slice of draft v0.2 section 18.3:
//
//	plan -> approval -> baseline -> reserve -> work tree + worker
//	-> completion report -> freeze + gate -> validation -> review
//	-> adoption -> serial integration + integration validation
//	-> final validation -> final package -> apply approval -> apply
//
// The controller owns no state of its own. Everything it decides comes from
// the fact ledger (fact.Derive, budget.Compute), side effects go through
// effect records, and every outside system is a port: git (gitx.Runner),
// work trees (Workspace), worker sessions (Worker) and reviewers
// (Reviewer). In AO these ports are adapters over the session manager
// (draft 17.1 SEAM-01..12).
package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gate"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/guidance"
	"github.com/aoagents/agent-orchestrator/managedrun/manifest"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// Sentinel errors.
var (
	// ErrStalePrecondition means a command's expected values no longer match.
	ErrStalePrecondition = errors.New("engine: stale precondition")
	// ErrPlanNotApprovable means the plan has lint errors.
	ErrPlanNotApprovable = errors.New("engine: plan is not approvable")
	// ErrInvalidState means the command does not fit the derived state.
	ErrInvalidState = errors.New("engine: command not allowed in this state")
	// ErrBudget means the needed budget is exhausted.
	ErrBudget = errors.New("engine: budget exhausted")
	// ErrInvalidCommand means the command is malformed.
	ErrInvalidCommand = errors.New("engine: invalid command")
	// ErrReceiptConflict means a command ID was reused with another payload.
	ErrReceiptConflict = errors.New("engine: command id reused with a different payload")
	// ErrTargetBusy means another active run uses the same target (D22).
	ErrTargetBusy = errors.New("engine: another active run uses this target")
	// ErrBadBase means the plan base is not a commit or the target moved.
	ErrBadBase = errors.New("engine: plan base does not match the repository")
	// ErrUnknownRun means the run has no facts.
	ErrUnknownRun = errors.New("engine: unknown run")
)

// RuleVersion is the adoption rule version recorded in AdoptionDecided.
const RuleVersion = "adopt/v1"

// Deps are the controller's dependencies.
type Deps struct {
	Facts    fact.Store
	Effects  effect.Store
	Receipts ReceiptStore
	Git      gitx.Runner
	// Repo is the user's repository.
	Repo string
	// DataDir holds work trees, validation work trees, logs and temp files.
	DataDir    string
	Workspaces Workspace
	Worker     Worker
	Reviewer   Reviewer
	// Profiles are the owner's validation profiles by ID.
	Profiles map[string]validate.Profile
	// Gate is the owner's gate policy (zero value: gate.DefaultPolicy()).
	Gate *gate.Policy
	// RulesDigest is a fixed guidance digest workers must echo. A run with
	// a pinned guidance snapshot (Guidance) uses the snapshot's digest
	// instead.
	RulesDigest string
	// Guidance reads the project's guidance documents now and builds their
	// snapshot (draft 9.2). ok is false when the project has none. A new run
	// pins what it returns: its workers get that text and echo that digest,
	// wherever their work trees are. While the run is open the engine asks
	// again on each Step and records a notice when the documents changed;
	// the caller bounds how often the files are really read.
	Guidance func(ctx context.Context) (snap guidance.Snapshot, ok bool, err error)
	// Policy is the owner policy the host enforces: the version the owner
	// names in the settings and a digest of the settings themselves (draft
	// 9.1). A plan is approved under it; a run that is open when the host
	// comes up with another policy is held until the owner decides (AT56).
	// A zero Digest turns this off.
	Policy PolicyRef
	// Unmanaged lists what happened in the project since a time that no
	// managed run did: sessions a person or another automation drives
	// (draft 8.6). The engine itself sees commits on the target ref. Both
	// are recorded on the open run as a warning and shown in its final
	// package; such changes are never adopted. Nil: only the target ref.
	Unmanaged func(ctx context.Context, since time.Time) ([]UnmanagedActivity, error)
	// UnmanagedEvery is how often an open run looks for unmanaged activity
	// (a git call and the host's list). Zero: on every Step. While a run
	// integrates, before its final package is built, it looks on every Step
	// whatever this says, so the package shows what was there.
	UnmanagedEvery time.Duration
	// ReviewerBinding is the CLI binding used for reviews.
	ReviewerBinding string
	// ReviewerOrder are, instead of ReviewerBinding, several of them in the
	// owner's order (B23 S6). When a review starts the host's rule picks one:
	// of another company than every worker of the attempt when it can, and
	// among those by what is left of their subscriptions when it assigns the
	// work by that (Assignment), else by the order. Neither the plan nor the
	// planning agent names it.
	ReviewerOrder []string
	// ReviewerReady says whether a reviewer's CLI is installed and signed in;
	// it is asked when there are several. Nil: every one counts as ready.
	ReviewerReady func(binding string) bool
	// ReviewerModel is the model and the reasoning effort a reviewer's command
	// is told to run with, for the record of its reviews (CL-184). Nil:
	// nothing is recorded of them.
	ReviewerModel func(binding string) fact.ModelUse
	// Vendor is the company of a binding's model, for workers and reviewers
	// ("openai", "anthropic"; "" when it is not known; nil: none is). A review
	// counts as from a different
	// provider only when both are known and differ; binding names are the
	// owner's and say nothing about it (F35). A task that needs such a review
	// is not planned, handed off or reviewed without it.
	Vendor func(binding string) string
	// WorkerRules returns, for one plan check, the owner's rules on the
	// workers tasks name. It is asked once per check, so its answers are of
	// one moment. Nil: every binding the plan allows may take every task.
	WorkerRules func() *plan.WorkerRules
	// Assignment compares the workers a task may go to by what is left of
	// their subscriptions (B23). It is asked once per round of reservations,
	// per handoff and per plan check, inside the Step or the command: it
	// answers from what the host last read. With AssignQuotaPace its rule
	// decides which worker, on which account, gets a task and a handoff. Nil,
	// or a nil answer: a task goes to its first worker, a handoff to the next
	// one, and nothing is compared.
	Assignment func() *Assignment
	// PaidBindings are CLI bindings that bill an API. A task is never handed
	// off to one (D09: no automatic switch to a paid API).
	PaidBindings map[string]bool
	// QuotaWaitLimit is how long a task waits for an announced subscription
	// reset before it is handed off to another allowed binding (default
	// DefaultQuotaWaitLimit). A limit without a known reset is not waited for
	// when another binding can take the task.
	QuotaWaitLimit time.Duration
	// BindingReady says whether a CLI binding can take a task now (its CLI is
	// installed and signed in). A handoff never targets a binding that is
	// not ready. Nil: every binding counts as ready.
	BindingReady func(binding string) bool
	// WorkerEnv is the base environment for workers (nil: os.Environ()).
	// The managed overlay (envguard) is always applied on top.
	WorkerEnv []string
	// ValidationEnv is the base environment for checks (nil: os.Environ()).
	// Checks run code the workers wrote, so the same overlay applies:
	// provider keys and tokens are blank and pushes are blocked. A
	// validation profile that needs a variable sets it in Profile.Env.
	ValidationEnv []string
	// IgnoreCase compares paths case-insensitively (core.ignorecase).
	IgnoreCase bool
	// Host admits worker starts and resumes, validations and reviews
	// against host-wide limits (B17). nil admits everything.
	Host HostGate
	// AsyncChecks runs validations in the background instead of inside the
	// step that needs them: a step that waits for one ends without progress
	// and a later step takes the result. Commands, other runs and other
	// tasks do not wait for checks then. A host that sets it steps the run
	// again on its own schedule (and at ChecksDone); a caller that wants the
	// end state uses RunUntilSettled.
	AsyncChecks bool
	// RunValidations is how many validations of one run run at once in the
	// background (AsyncChecks): 0 and 1 mean one at a time, a negative value
	// no limit. Each has its own pooled work tree of the run, and the Host
	// gate admits each one. Validations inside the step run one at a time.
	RunValidations int
	// AsyncReviews does the same for the independent review: the reviewer
	// (Reviewer.Review) runs in the background, a run has one review running
	// at a time, and a later step checks and records what it returned. The
	// review's work tree, brief and environment are made by the step that
	// starts it. ChecksRunning, WaitChecks, Drain and RunUntilSettled cover
	// background reviews too.
	AsyncReviews bool
	// ChecksDone is called, when set, after a background validation or
	// review of the run ended, from its own goroutine: the host steps the
	// run soon.
	ChecksDone func(runID string)
	// ChecksStarted is called, when set, when a background validation or
	// review of the run started (it is then listed by Activities), from the
	// step that started it, with the controller's lock held: it must not
	// block or call the controller. A host uses it to tell watchers that the
	// run's activities changed.
	ChecksStarted func(runID string)
	// WaitsChanged is called, when set, when the run's capacity waits (as
	// HostWaits lists them) changed: a wait started or ended, or its reason
	// changed. Its detail and the time it was seen alone do not count. It is
	// called from the step that saw the change, with the controller's lock
	// held: it must not block or call the controller. A host uses it to tell
	// watchers that the run's waits changed (a wait is no fact).
	WaitsChanged func(runID string)
	// Planner is the planning agent of DraftPlan (B18; optional), run on
	// PlannerBinding.
	Planner        Planner
	PlannerBinding string
	Clock          func() time.Time
	NewID          func(prefix string) string
}

// Controller runs managed runs.
type Controller struct {
	d  Deps
	mu sync.Mutex
	// unmanagedAt is when each run last looked for unmanaged activity.
	unmanagedAt map[string]time.Time
	recon       effect.Reconciler
	gate        gate.Policy
	waits       waitBook
	// checks are the validations and reviews that run in the background
	// (AsyncChecks, AsyncReviews).
	checks checkBook
	// turns are the clocks of the open turns, by attempt (limitTurn).
	turns map[string]*turnClock
}

// New validates the dependencies and fills defaults.
func New(d Deps) (*Controller, error) {
	switch {
	case d.Facts == nil, d.Git == nil, d.Repo == "", d.Worker == nil, d.Reviewer == nil:
		return nil, fmt.Errorf("%w: Facts, Git, Repo, Worker and Reviewer are required", ErrInvalidCommand)
	}
	if d.Clock == nil {
		d.Clock = time.Now
	}
	if d.NewID == nil {
		d.NewID = randomID
	}
	if d.Effects == nil {
		d.Effects = effect.NewMemStore(d.Clock)
	}
	if d.Receipts == nil {
		d.Receipts = NewMemReceipts()
	}
	if d.DataDir == "" {
		dir, err := os.MkdirTemp("", "managedrun-")
		if err != nil {
			return nil, err
		}
		d.DataDir = dir
	}
	if d.QuotaWaitLimit <= 0 {
		d.QuotaWaitLimit = DefaultQuotaWaitLimit
	}
	if d.Workspaces == nil {
		d.Workspaces = GitWorkspaces{Git: d.Git, Repo: d.Repo, Root: filepath.Join(d.DataDir, "worktrees")}
	}
	if len(d.ReviewerOrder) == 0 {
		d.ReviewerOrder = []string{d.ReviewerBinding}
	}
	c := &Controller{d: d}
	if d.Gate != nil {
		c.gate = *d.Gate
	} else {
		c.gate = gate.DefaultPolicy()
	}
	c.recon = effect.Reconciler{Store: d.Effects, Probers: map[effect.Kind]effect.Prober{
		effect.KindRefUpdate: effect.RefProber{Git: d.Git},
		effect.KindApply:     effect.RefProber{Git: d.Git},
		effect.KindWorkspaceCreate: effect.ProberFunc(func(ctx context.Context, rec effect.Record) (effect.Status, string, error) {
			if rec.Target == "" {
				// A session adapter learns the path only on creation: ask it
				// whether the attempt's work tree exists by now.
				rec.Target = d.Workspaces.Path(WorkspaceSpec{RunID: rec.RunID, TaskID: rec.TaskID,
					AttemptID: strings.TrimPrefix(rec.IdemKey, "ws:"), BaseSHA: rec.New})
			}
			return effect.WorkspaceProber{Git: d.Git}.Probe(ctx, rec)
		}),
		effect.KindWorkerStart: effect.ProberFunc(func(ctx context.Context, rec effect.Record) (effect.Status, string, error) {
			if rw, ok := d.Worker.(RequestWorker); ok {
				delivered, err := rw.Delivered(ctx, rec.Target, rec.IdemKey)
				switch {
				case err != nil:
					return effect.Unknown, "", err
				case delivered:
					return effect.Done, "start instruction delivered", nil
				}
				return effect.NotDone, "start instruction not delivered", nil
			}
			st, err := d.Worker.State(ctx, rec.Target)
			if err != nil {
				return effect.Unknown, "", err
			}
			if st == SessionGone {
				return effect.NotDone, "no session", nil
			}
			return effect.Done, "session " + string(st), nil
		}),
	}}
	return c, nil
}

func randomID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

func (c *Controller) now() time.Time { return c.d.Clock().UTC() }

// runState is everything derived for one run.
type runState struct {
	runID    string
	facts    []fact.Fact
	plan     *plan.Plan
	proj     fact.Projection
	led      budget.Ledger
	manifest manifest.Manifest
	// next is a plan version proposed for the approved run (a migration
	// not in force yet), nil otherwise.
	next *plan.Plan
	// integrationFirst is set in a step whose integration validation the
	// host gate refused: the run's tasks go on, but ask the host for
	// nothing in that step that would take what the validation waits for
	// (integrationWaitsFor, admit).
	integrationFirst    bool
	integrationWaitsFor string
	// runRefusal is the resource of the latest refusal of a run-level
	// request in this step (HostDecision.Resource). The state is loaded for
	// each step, and a refused baseline ends its step: at the integration
	// validation it is that validation's.
	runRefusal string
}

// base is the commit the run's items are on: the plan base, or the commit
// the target moved to once the run was rebuilt there (draft 8.5).
func (s *runState) base() string { return s.manifest.Base }

func (s *runState) task(id string) (*plan.Task, *fact.TaskView) {
	pt, _ := s.plan.Task(id)
	return pt, s.proj.Task(id)
}

func (s *runState) factBySeq(seq int64) (fact.Fact, bool) {
	for _, f := range s.facts {
		if f.Seq == seq {
			return f, true
		}
	}
	return fact.Fact{}, false
}

// last returns the newest fact of type t matching pred.
func (s *runState) last(t fact.Type, pred func(fact.Fact) bool) (fact.Fact, bool) {
	for i := len(s.facts) - 1; i >= 0; i-- {
		f := s.facts[i]
		if f.Type == t && (pred == nil || pred(f)) {
			return f, true
		}
	}
	return fact.Fact{}, false
}

func (c *Controller) load(ctx context.Context, runID string) (*runState, error) {
	fs, err := c.d.Facts.List(ctx, runID, 0)
	if err != nil {
		return nil, err
	}
	if len(fs) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrUnknownRun, runID)
	}
	st := &runState{runID: runID, facts: fs}
	// The plan in force: the latest proposal until the plan is approved, then
	// the approved version or the one the last migration moved to (draft 7.5).
	inForce, next, hasNext := plansOf(fs)
	if inForce.Seq != 0 {
		p, _, err := planOf(inForce)
		if err != nil {
			return nil, err
		}
		st.plan = p
	}
	var nextDigest digest.Digest
	if hasNext {
		p, pl, err := planOf(next)
		if err != nil {
			return nil, err
		}
		st.next, nextDigest = p, pl.PlanDigest
	}
	st.proj = fact.Derive(fs, st.plan)
	if m := st.proj.Run.Migration; m != nil && m.Guidance != "" && st.next == nil {
		// A guidance re-pin starts the work over under the plan in force.
		st.next = st.plan
	}
	st.led = budget.Compute(fs, st.plan)
	st.manifest = manifest.Manifest{RunID: runID}
	if st.plan != nil {
		st.manifest.Base = st.plan.Base.ExpectedTargetSHA
	}
	for i := len(fs) - 1; i >= 0; i-- {
		f := fs[i]
		if f.Type != fact.IntegrationItemApplied && f.Type != fact.ManifestRebuilt {
			continue
		}
		pl, err := fact.Decode[fact.IntegrationPayload](f)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(pl.Manifest, &st.manifest); err != nil {
			return nil, fmt.Errorf("engine: stored manifest: %w", err)
		}
		break
	}
	if m := st.proj.Run.Migration; m != nil && m.State == fact.MigrationStateProposed && st.next != nil && m.PlanDigest == nextDigest {
		// The preview an approval has to name is the one of the run as it is
		// now: what is stale and what leaves the manifest moves with the run.
		if pv, err := migrationPreview(st, st.next, nextDigest); err == nil {
			m.Preview = &pv
			m.PreviewDigest = digest.MustOf(pv)
		} else {
			m.Preview, m.PreviewDigest = nil, ""
		}
	}
	return st, nil
}

// Projection returns the derived state of a run.
func (c *Controller) Projection(ctx context.Context, runID string) (fact.Projection, error) {
	st, err := c.load(ctx, runID)
	if err != nil {
		return fact.Projection{}, err
	}
	return st.proj, nil
}

// PlanningRoundsLeft returns how many more plans the run may be proposed:
// its planning rounds (limits.max_planning_rounds and what was granted)
// less every proposal so far, a withdrawal not counted (CL-103). A plan or
// plan version proposed when none is left is refused, so a caller asks
// this before it runs the planning agent for one (B12 F31).
func (c *Controller) PlanningRoundsLeft(ctx context.Context, runID string) (int64, error) {
	st, err := c.load(ctx, runID)
	if err != nil {
		return 0, err
	}
	return st.led.RunRemaining(budget.Planning), nil
}

// errStore marks a failure of the fact or effect store. Step returns such
// errors as they are; any other failure of a transition becomes a hold, so
// that a permanent problem shows up instead of being retried silently.
var errStore = errors.New("engine: store")

// appendFact appends f and marks store failures.
func (c *Controller) appendFact(ctx context.Context, f fact.Fact) (fact.Fact, error) {
	out, err := c.d.Facts.Append(ctx, f)
	if err != nil {
		return out, fmt.Errorf("%w: %w", errStore, err)
	}
	return out, nil
}

// record appends a fact recorded by its owner module.
func (c *Controller) record(ctx context.Context, run string, t fact.Type, task, attempt, principal string, payload any) (fact.Fact, error) {
	f, err := fact.New(run, t, payload)
	if err != nil {
		return fact.Fact{}, err
	}
	f.TaskID, f.AttemptID, f.Principal = task, attempt, principal
	return c.appendFact(ctx, f)
}

// recordCmd records a fact of an owner command once: if the command already
// recorded a fact of this type for this task (a retry after a partial
// failure), that fact is returned instead of a second one.
func (c *Controller) recordCmd(ctx context.Context, st *runState, cmdID string, t fact.Type, task, principal string, payload any) (fact.Fact, error) {
	for _, f := range st.facts {
		if f.Command == cmdID && f.Type == t && f.TaskID == task {
			return f, nil
		}
	}
	f, err := fact.New(st.runID, t, payload)
	if err != nil {
		return fact.Fact{}, err
	}
	f.TaskID, f.Principal, f.Command = task, principal, cmdID
	out, err := c.appendFact(ctx, f)
	if err == nil {
		st.facts = append(st.facts, out)
	}
	return out, err
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic("engine: marshal: " + err.Error())
	}
	return b
}

// Ref names (draft 8.2).
func runRefPrefix(run string) string { return "refs/ao/runs/" + run + "/" }
func integrationRef(run string) string {
	return runRefPrefix(run) + "integration"
}
func snapshotRef(run, task, attempt string, n int) string {
	return fmt.Sprintf("%ssnapshots/%s/%s/%d", runRefPrefix(run), task, attempt, n)
}
func appliedRef(run string) string { return runRefPrefix(run) + "applied" }

// expectedRefs computes what refs/ao/runs/<run>/ must contain from facts.
func (st *runState) expectedRefs() map[string]string {
	exp := map[string]string{}
	for _, f := range st.facts {
		switch f.Type {
		case fact.CandidateFrozen:
			pl, _ := fact.Decode[fact.CandidateFrozenPayload](f)
			if pl.Ref != "" && pl.Commit != "" {
				exp[pl.Ref] = pl.Commit
			}
		case fact.ApplyCompleted:
			pl, _ := fact.Decode[fact.ApplyResultPayload](f)
			exp[appliedRef(st.runID)] = pl.New
		}
	}
	if st.manifest.Version > 0 {
		exp[integrationRef(st.runID)] = st.manifest.CurrentTip()
	}
	return exp
}

// checkRefs raises a run hold when the run's refs differ from the facts.
// A ref that sits exactly where the newest done ref effect put it is not
// tampered with: that transition finished but its fact was not recorded
// (a crash between the effect and the fact); the step that owns it records
// the fact when it runs again with the same idempotency key.
func (c *Controller) checkRefs(ctx context.Context, st *runState) (bool, error) {
	all, err := gitx.CheckRefs(ctx, c.d.Git, c.d.Repo, runRefPrefix(st.runID), st.expectedRefs())
	if err != nil {
		return false, err
	}
	var ms []gitx.Mismatch
	if len(all) > 0 {
		recs, err := c.d.Effects.List(ctx, st.runID)
		if err != nil {
			return false, err
		}
		inflight := effect.LatestDone(recs, effect.KindRefUpdate)
		for _, m := range all {
			if e, ok := inflight[m.Ref]; ok && m.Actual != "" && e.New == m.Actual {
				continue
			}
			ms = append(ms, m)
		}
	}
	if len(ms) == 0 {
		return true, nil
	}
	_, err = c.record(ctx, st.runID, fact.HoldRaised, "", "", "", fact.HoldRaisedPayload{
		Reason: "ref_tampered", Class: "F-INTEGRITY", Detail: string(mustJSON(ms))})
	return false, err
}

// runEffect performs fn under the effect protocol. A done effect with the
// same key is not repeated. Failures of the effect store are marked.
func (c *Controller) runEffect(ctx context.Context, rec effect.Record, fn func() error) (effect.Record, error) {
	var fnErr error
	out, err := c.recon.Run(ctx, rec, func() error { fnErr = fn(); return fnErr })
	if err != nil && fnErr == nil && !errors.Is(err, effect.ErrExists) {
		return out, fmt.Errorf("%w: %w", errStore, err)
	}
	return out, err
}

// rulesDigest is the guidance digest the run's workers echo: the pinned
// snapshot's, or the fixed one of the dependencies.
func (c *Controller) rulesDigest(st *runState) string {
	if g := st.proj.Run.Guidance; g != nil {
		return string(g.Digest)
	}
	return c.d.RulesDigest
}

// resolveGuidance reads the guidance a new run pins. ok is false when the
// project has none.
func (c *Controller) resolveGuidance(ctx context.Context) (guidance.Snapshot, bool, error) {
	if c.d.Guidance == nil {
		return guidance.Snapshot{}, false, nil
	}
	snap, ok, err := c.d.Guidance(ctx)
	if err != nil {
		return guidance.Snapshot{}, false, fmt.Errorf("%w: guidance documents: %v", ErrInvalidCommand, err)
	}
	if !ok || snap.Digest == "" {
		return guidance.Snapshot{}, false, nil
	}
	return snap, true, nil
}

func pinned(snap guidance.Snapshot) fact.GuidancePinnedPayload {
	return fact.GuidancePinnedPayload{Digest: snap.Digest, Sources: snap.Sources, Text: snap.Text, Truncated: snap.Truncated}
}

// guidanceText is the pinned guidance text of the run ("" without one).
func (st *runState) guidanceText() string {
	f, ok := st.last(fact.GuidancePinned, nil)
	if !ok {
		return ""
	}
	pl, _ := fact.Decode[fact.GuidancePinnedPayload](f)
	return pl.Text
}

// observeGuidance records a notice when the guidance documents stopped
// being what the run pinned, changed again, or are back (AT08, AT56). The
// run keeps its snapshot (D18): nothing is re-sent and nothing goes stale,
// unless the owner pins the documents again (RepinGuidance).
func (c *Controller) observeGuidance(ctx context.Context, st *runState) (bool, error) {
	g := st.proj.Run.Guidance
	if g == nil || c.d.Guidance == nil {
		return false, nil
	}
	switch st.proj.Run.Phase {
	case fact.PhaseApplied, fact.PhaseCancelled, fact.PhaseQueued:
		// A queued run pins the guidance again when its turn comes.
		return false, nil
	}
	pl := fact.GuidanceDriftedPayload{Pinned: g.Digest}
	snap, ok, err := c.d.Guidance(ctx)
	switch {
	case ctx.Err() != nil:
		return false, ctx.Err()
	case err != nil:
		pl.Reason = "the guidance documents cannot be read: " + err.Error()
	case !ok || snap.Digest == "":
		pl.Reason = "the project has no guidance documents any more"
	default:
		pl.Current = snap.Digest
		pl.Changed = guidance.Changed(g.Sources, snap.Sources)
	}
	last, lastReason := g.Digest, ""
	if g.Drift != nil {
		last, lastReason = g.Drift.Current, g.Drift.Reason
	}
	if pl.Current == last && pl.Reason == lastReason {
		return false, nil
	}
	_, err = c.record(ctx, st.runID, fact.GuidanceDrifted, "", "", "", pl)
	return err == nil, err
}

// UnmanagedActivity is something in the run's project that the run did not
// do, or that one of its workers did outside the run's boundary. Kind is one
// of the fact.Unmanaged* kinds; ID names it once (a session ID, a commit, a
// session's approval request).
type UnmanagedActivity struct {
	Kind   string
	ID     string
	Detail string
	// AttemptID is set for what a managed worker session did (the worker
	// kinds): the attempt the session works for. A run records only its own
	// attempts' and names the task in the note.
	AttemptID string
}

// observeUnmanaged records, once each, what the run did not do in its
// project while it was open: a target ref that moved off the run's base,
// and what the host reports (AT49, B12 F15). It is a warning: nothing is
// held, and the apply approval is still refused for a moved target.
func (c *Controller) observeUnmanaged(ctx context.Context, st *runState) (bool, error) {
	r := st.proj.Run
	if !r.PlanApproved || st.plan == nil {
		return false, nil
	}
	switch r.Phase {
	case fact.PhaseRunning, fact.PhaseIntegrating, fact.PhaseWaiting, fact.PhaseHeld, fact.PhaseAwaitingApplyApproval:
	default:
		return false, nil
	}
	if every := c.d.UnmanagedEvery; every > 0 && !(r.Phase == fact.PhaseIntegrating && r.FinalPackage == nil) {
		now := c.d.Clock()
		if last, ok := c.unmanagedAt[st.runID]; ok && now.Sub(last) < every {
			return false, nil
		}
		if c.unmanagedAt == nil {
			c.unmanagedAt = map[string]time.Time{}
		}
		c.unmanagedAt[st.runID] = now
	}
	seen := map[string]bool{}
	for _, n := range r.Unmanaged {
		seen[n.Kind+"/"+n.ID] = true
	}
	var found []UnmanagedActivity
	base := st.base()
	if cur, ok, err := gitx.ResolveRef(ctx, c.d.Git, c.d.Repo, st.plan.Base.TargetRef); err != nil {
		return false, err
	} else if ok && cur != base {
		found = append(found, UnmanagedActivity{Kind: fact.UnmanagedTargetCommit, ID: cur,
			Detail: fmt.Sprintf("%s moved from %s to %s while the run was open: commits that are not this run's", st.plan.Base.TargetRef, short(base), short(cur))})
	}
	if c.d.Unmanaged != nil {
		since := r0At(st)
		// What the host cannot tell now it may tell on a later Step.
		if more, err := c.d.Unmanaged(ctx, since); err == nil {
			for _, a := range more {
				if a.AttemptID != "" {
					task, mine := taskOfAttempt(st, a.AttemptID)
					if !mine {
						continue // another run's worker
					}
					a.Detail = task + " " + a.AttemptID + ": " + a.Detail
				}
				found = append(found, a)
			}
		} else if ctx.Err() != nil {
			return false, ctx.Err()
		}
	}
	for _, a := range found {
		if a.ID == "" || seen[a.Kind+"/"+a.ID] {
			continue
		}
		_, err := c.record(ctx, st.runID, fact.UnmanagedObserved, "", "", "", fact.UnmanagedObservedPayload{Kind: a.Kind, ID: a.ID, Detail: a.Detail})
		return err == nil, err
	}
	return false, nil
}

// taskOfAttempt is the task an attempt of this run works for; ok is false
// when the run has no such attempt.
func taskOfAttempt(st *runState, attempt string) (string, bool) {
	for _, f := range st.facts {
		if f.AttemptID == attempt && f.TaskID != "" {
			return f.TaskID, true
		}
	}
	return "", false
}

// r0At is when the run's plan was approved: the run is open from then.
func r0At(st *runState) time.Time {
	if f, ok := st.last(fact.PlanApproved, nil); ok {
		return f.At
	}
	return time.Time{}
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// PolicyRef names an owner policy.
type PolicyRef struct {
	Version string
	Digest  digest.Digest
}

func policyName(version string, d digest.Digest) string {
	if version != "" {
		return version + " (" + d.Short() + ")"
	}
	return d.Short()
}

// observePolicy holds an open run when the host enforces another owner
// policy than the one the run's plan was approved under (draft 9.1, AT56):
// what was validated and reviewed so far was judged under the old one. The
// owner decides: resolve the hold to go on under the new policy (the result
// is then validated and packaged again), or cancel the run. A settings
// change is seen when the daemon starts with it.
func (c *Controller) observePolicy(ctx context.Context, st *runState) (bool, error) {
	r := st.proj.Run
	cur := c.d.Policy
	if cur.Digest == "" || r.Policy == nil || !r.PlanApproved {
		return false, nil
	}
	switch r.Phase {
	case fact.PhaseApplied, fact.PhaseCancelled:
		return false, nil
	case fact.PhaseApplying:
		// An apply that has begun is finished: the target may have moved.
		// One that is only approved does not begin under another policy.
		begun, err := c.applyBegun(ctx, st)
		if err != nil || begun {
			return false, err
		}
	}
	seen := r.Policy.Digest
	if r.Policy.Changed != nil {
		seen = r.Policy.Changed.Digest
	}
	if cur.Digest == seen {
		return false, nil
	}
	if _, err := c.record(ctx, st.runID, fact.PolicyChanged, "", "", "", fact.PolicyChangedPayload{
		FromVersion: r.Policy.Version, From: r.Policy.Digest, ToVersion: cur.Version, To: cur.Digest}); err != nil {
		return false, err
	}
	if cur.Digest == r.Policy.Digest {
		// Back to the policy the run was approved under: nothing to decide
		// any more. A hold that is already there stays for the owner.
		return true, nil
	}
	if strings.HasPrefix(r.HoldReason, fact.HoldPolicyChanged) {
		return true, nil
	}
	_, err := c.record(ctx, st.runID, fact.HoldRaised, "", "", "", fact.HoldRaisedPayload{
		Reason: fact.HoldPolicyChanged + ": approved under " + policyName(r.Policy.Version, r.Policy.Digest) + ", the host now enforces " + policyName(cur.Version, cur.Digest),
		Detail: "what was validated and reviewed so far was judged under the old policy; resolve the hold to go on under the new one (the result is validated and packaged again), or cancel the run",
		Class:  "policy"})
	return true, err
}

// applyBegun says whether an apply effect of the run's current package
// exists, in whatever state.
func (c *Controller) applyBegun(ctx context.Context, st *runState) (bool, error) {
	if c.d.Effects == nil || st.proj.Run.FinalPackage == nil {
		return false, nil
	}
	recs, err := c.d.Effects.List(ctx, st.runID)
	if err != nil {
		return false, err
	}
	prefix := "apply:" + st.runID + ":" + string(st.proj.Run.FinalPackage.Digest) + ":"
	for _, rec := range recs {
		if rec.Kind == effect.KindApply && strings.HasPrefix(rec.IdemKey, prefix) {
			return true, nil
		}
	}
	return false, nil
}
