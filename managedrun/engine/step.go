package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/envguard"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/router"
	"github.com/aoagents/agent-orchestrator/managedrun/sched"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// Step moves the run forward by one transition group and reports whether
// it recorded any fact. The order is fixed (rd/if_decomposition.md 3):
// background check sweep, reconcile, finished apply, guidance, policy and
// unmanaged observation, queue turn or phase stop, open-turn guard,
// baseline, plan migration, quota resume, apply, rebuild on a moved target,
// integration validation and its follow-up, integration, routing, producer
// reopen follow-up, stale follow-up, reservation, task progress,
// finalization. Because every transition is recorded before the next
// starts, a restart continues from the facts alone. While the integration
// validation runs in the background or waits for the host, only the task
// progress goes on.
//
// A transition that fails for a reason other than the stores (a git error,
// a missing work tree, a port error) is recorded as a hold of the task or
// the run, so the failure is visible and waits for the owner instead of
// being retried silently on every Step.
func (c *Controller) Step(ctx context.Context, runID string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	st, err := c.load(ctx, runID)
	if err != nil {
		return false, err
	}
	c.sweepChecks(st)
	if progressed, err := c.reconcile(ctx, st); err != nil || progressed {
		return progressed, err
	}
	if progressed, err := c.finishDoneApply(ctx, st); err != nil || progressed {
		return progressed, err
	}
	if progressed, err := c.observeGuidance(ctx, st); err != nil || progressed {
		return progressed, err
	}
	if progressed, err := c.observePolicy(ctx, st); err != nil || progressed {
		return progressed, err
	}
	if progressed, err := c.observeUnmanaged(ctx, st); err != nil || progressed {
		return progressed, err
	}
	r := st.proj.Run
	switch r.Phase {
	case fact.PhaseQueued:
		return c.dequeue(ctx, st)
	case fact.PhaseApplied, fact.PhaseCancelled, fact.PhaseRecovering, fact.PhaseHeld, fact.PhaseDraft:
		return false, nil
	}
	run := func(what string, progressed bool, err error) (bool, error) {
		if errors.Is(err, errHostWait) || errors.Is(err, errChecksRunning) {
			return false, nil
		}
		if err == nil || ctx.Err() != nil || errors.Is(err, errStore) {
			return progressed, err
		}
		return c.hold(ctx, st, "", what+" failed", err)
	}
	if r.Phase == fact.PhaseAwaitingPlanApproval {
		// The baseline of a plan that can be approved runs while the owner
		// decides (draft 10.1, AT37): what already fails at the base is on
		// the plan screen. It is the owner's own check on the owner's own
		// commit; nothing of the plan starts without the approval.
		progressed, err := c.baselines(ctx, st)
		return run("baseline validation", progressed, err)
	}
	if progressed, err := c.guardOpenTurns(ctx, st); err != nil || progressed {
		return run("git configuration check of running turns", progressed, err)
	}
	if progressed, err := c.baselines(ctx, st); err != nil || progressed {
		return run("baseline validation", progressed, err)
	}
	if mg := r.Migration; mg != nil && mg.State == fact.MigrationStateApproved {
		// An approved plan migration: nothing else moves until it is in
		// force (draft 7.5).
		progressed, err := c.migrate(ctx, st)
		return run("plan migration", progressed, err)
	}
	// A proposed version holds back the tasks it can change (CL-103): they
	// are not reserved (derive), integrated, routed or advanced; an open
	// turn of theirs still reports.
	paused := fact.PausedByMigration(r)
	if progressed, err := c.resumeAfterQuota(ctx, st); err != nil || progressed {
		return run("quota resume", progressed, err)
	}
	if r.Phase == fact.PhaseApplying {
		progressed, err := c.apply(ctx, st)
		return run("apply", progressed, err)
	}
	if r.Phase == fact.PhaseAwaitingApplyApproval {
		if progressed, err := c.rebaseOnMovedTarget(ctx, st); err != nil || progressed {
			return run("rebuild on the moved target", progressed, err)
		}
	}
	m := r.Manifest
	if st.manifest.Version > m.ValidatedVersion {
		progressed, err := c.validateIntegration(ctx, st)
		if !errors.Is(err, errHostWait) {
			// The validation was admitted: no task waits behind it.
			c.waitsChanged(st.runID, c.waits.clearReason(st.runID, ReasonIntegrationFirst))
		}
		switch {
		case errors.Is(err, errChecksRunning):
			// The validation runs in the background (Deps.AsyncChecks): the
			// tasks that work go on meanwhile, up to their adoption.
		case errors.Is(err, errHostWait):
			// The host gate keeps the validation waiting: the tasks that
			// work go on too, but the run asks the host for nothing else
			// (a resume, a candidate validation, a review), so that the
			// validation is not passed by the run's own later work when
			// capacity frees (the gate keeps the order of other runs only).
			// What the validation waits for decides what "else" is: while it
			// waits for a validation slot alone, resumes and reviews, which
			// take none, still ask (CL-144).
			st.integrationFirst, st.integrationWaitsFor = true, st.runRefusal
		default:
			return run("integration validation", progressed, err)
		}
		// Nothing is integrated, routed, reopened, reserved or finalized
		// until the validation's result is recorded: a failure takes the
		// version's item out of the manifest again (settleIntegration), and
		// new work would start on a tip that holds it. The ready tasks wait for
		// that, whatever kept them the last time starts were looked at.
		c.waitsChanged(st.runID, c.waits.replaceStarts(st.runID, c.behindIntegration(st, st.integrationWaitsFor)))
		return c.advanceTasks(ctx, st, paused)
	}
	if m.Version > 0 && m.ValidatedVersion == st.manifest.Version && m.LastOutcome != validate.Pass {
		if progressed, err := c.settleIntegration(ctx, st); err != nil || progressed {
			return run("integration failure handling", progressed, err)
		}
	}
	if task := nextAdopted(st, paused); task != "" {
		progressed, err := c.integrate(ctx, st, task)
		return run("integration of "+task, progressed, err)
	}
	for _, tv := range st.proj.Tasks {
		if tv.State == fact.StateRouting && !paused[tv.ID] {
			return c.route(ctx, st, tv.ID)
		}
	}
	if progressed, err := c.reopenWaitedProducers(ctx, st); err != nil || progressed {
		return progressed, err
	}
	for _, tv := range st.proj.Tasks {
		if tv.State == fact.StateStale {
			_, err := c.record(ctx, st.runID, fact.TaskReopened, tv.ID, "", "", fact.TaskReopenedPayload{Reason: "evidence is stale"})
			return err == nil, err
		}
	}
	if progressed, err := c.reserve(ctx, st); err != nil || progressed {
		return progressed, err
	}
	if progressed, err := c.advanceTasks(ctx, st, paused); err != nil || progressed {
		return progressed, err
	}
	progressed, err := c.finalize(ctx, st)
	return run("final validation", progressed, err)
}

// advanceTasks takes the next transition of the first task that can make
// one: a start, a turn, a frozen candidate, its validation, its review or its
// adoption (advance). A task a proposed plan version holds back only reports
// its open turn.
func (c *Controller) advanceTasks(ctx context.Context, st *runState, paused map[string]bool) (bool, error) {
	for _, tv := range st.proj.Tasks {
		if paused[tv.ID] && !(tv.State == fact.StateImplementing && tv.TurnOpen) {
			continue
		}
		progressed, err := c.advance(ctx, st, tv.ID)
		if errors.Is(err, errHostWait) || errors.Is(err, errChecksRunning) {
			// The host gate keeps this task waiting, or its validation or
			// review runs in the background; others may move.
			continue
		}
		if err != nil && ctx.Err() == nil && !errors.Is(err, errStore) {
			return c.hold(ctx, st, tv.ID, string(tv.State)+" step failed", err)
		}
		if err != nil || progressed {
			return progressed, err
		}
	}
	return false, nil
}

// hold records a task hold (task != "") or a run hold for a failed
// transition, with the error as detail (F-INFRA).
func (c *Controller) hold(ctx context.Context, st *runState, task, reason string, cause error) (bool, error) {
	attempt := ""
	if tv := st.proj.Task(task); tv != nil {
		attempt = tv.Attempt
	}
	_, err := c.record(ctx, st.runID, fact.HoldRaised, task, attempt, "", fact.HoldRaisedPayload{
		Reason: reason, Detail: cause.Error(), Class: string(router.FInfra)})
	return true, err
}

// runBudgetHold holds the run on an exhausted run-level bucket; a
// BudgetGrant for that bucket releases it.
func (c *Controller) runBudgetHold(ctx context.Context, st *runState, bucket string) (bool, error) {
	_, err := c.record(ctx, st.runID, fact.HoldRaised, "", "", "", fact.HoldRaisedPayload{Reason: budgetHoldReason(bucket), Class: "budget"})
	return true, err
}

// taskBudgetHold holds a task on an exhausted task bucket.
func (c *Controller) taskBudgetHold(ctx context.Context, st *runState, tv *fact.TaskView, bucket string) (bool, error) {
	_, err := c.record(ctx, st.runID, fact.HoldRaised, tv.ID, tv.Attempt, "", fact.HoldRaisedPayload{Reason: budgetHoldReason(bucket), Class: "budget"})
	return true, err
}

func budgetHoldReason(bucket string) string { return budget.HoldReason(bucket) }

// reopenWaitedProducers finishes a contract-defect route whose producer
// reopen was not recorded (a crash between the two facts): a consumer held
// on "waiting_producer:P" whose route has no later TaskReopened of P.
func (c *Controller) reopenWaitedProducers(ctx context.Context, st *runState) (bool, error) {
	for _, tv := range st.proj.Tasks {
		producer, ok := strings.CutPrefix(tv.HoldReason, "waiting_producer:")
		if tv.State != fact.StateHeld || !ok || len(tv.Routes) == 0 {
			continue
		}
		routeSeq := tv.Routes[len(tv.Routes)-1].Seq
		if p := st.proj.Task(producer); p == nil || p.State != fact.StateIntegrated {
			continue
		}
		if _, done := st.last(fact.TaskReopened, func(f fact.Fact) bool { return f.TaskID == producer && f.Seq > routeSeq }); done {
			continue
		}
		var cause fact.Fact
		if rf, ok := st.factBySeq(routeSeq); ok {
			cause, _ = st.factBySeq(rf.Cause)
		}
		_, err := c.record(ctx, st.runID, fact.TaskReopened, producer, "", "", fact.TaskReopenedPayload{
			Reason: contractReopenReason(st, tv.ID, cause), Class: string(router.FContract), Bucket: budget.Reopen})
		return true, err
	}
	return false, nil
}

// resumeAfterQuota closes an account breaker once its announced reset time
// has passed, then resumes the tasks that waited for that account (F-QUOTA
// wait_quota, draft 11.3). Without a reset time the breaker stays open until
// the owner resolves a waiting task.
func (c *Controller) resumeAfterQuota(ctx context.Context, st *runState) (bool, error) {
	r := st.proj.Run
	accounts := make([]string, 0, len(r.BreakerResetAt))
	for acc := range r.BreakerResetAt {
		accounts = append(accounts, acc)
	}
	sort.Strings(accounts)
	for _, acc := range accounts {
		if r.Breakers[acc] == fact.BreakerLimited && !c.now().Before(r.BreakerResetAt[acc]) {
			_, err := c.record(ctx, st.runID, fact.ProviderLimited, "", "", "", fact.ProviderLimitedPayload{
				Account: acc, State: fact.BreakerNormal, Cause: "announced reset time passed"})
			return true, err
		}
	}
	for _, tv := range st.proj.Tasks {
		if tv.State == fact.StateHeld && tv.HoldReason == fact.ActWaitQuota && r.Breakers[tv.LimitKey()] != fact.BreakerLimited {
			_, err := c.record(ctx, st.runID, fact.HoldResolved, tv.ID, "", "", fact.HoldResolvedPayload{
				Decision: fact.DecisionRetry, Note: "구독 한도가 풀렸다. 하던 작업을 이어서 하라"})
			return true, err
		}
	}
	return false, nil
}

// RunUntilQuiescent calls Step until nothing more can happen without a
// person (an approval, a decision) or max steps were taken. A run waiting
// for a quota reset becomes active again when Step is called after the
// reset time; the caller (AO adapter) calls Step on its own schedule.
func (c *Controller) RunUntilQuiescent(ctx context.Context, runID string, max int) (fact.Projection, error) {
	for i := 0; i < max; i++ {
		progressed, err := c.Step(ctx, runID)
		if err != nil {
			pr, _ := c.Projection(ctx, runID)
			return pr, err
		}
		if !progressed {
			break
		}
	}
	return c.Projection(ctx, runID)
}

// reconcile resolves effects left in intent (after a crash) and records the
// verdicts. Work trees or sessions that were not created release their
// reservation.
func (c *Controller) reconcile(ctx context.Context, st *runState) (bool, error) {
	outs, err := c.recon.Reconcile(ctx, st.runID)
	if err != nil {
		return false, err
	}
	for _, o := range outs {
		if _, err := c.record(ctx, st.runID, fact.EffectResolved, o.TaskID, "", "", fact.EffectResolvedPayload{
			EffectID: o.ID, Kind: string(o.Kind), Status: string(o.Status), Detail: o.Detail}); err != nil {
			return true, err
		}
		if err := c.releaseIfNotDone(ctx, st, o.TaskID, o.Kind, o.Status); err != nil {
			return true, err
		}
	}
	return len(outs) > 0, nil
}

func (c *Controller) releaseIfNotDone(ctx context.Context, st *runState, task string, kind effect.Kind, status effect.Status) error {
	if status != effect.NotDone || task == "" || (kind != effect.KindWorkspaceCreate && kind != effect.KindWorkerStart) {
		return nil
	}
	if _, ok := c.d.Worker.(RequestWorker); ok && kind == effect.KindWorkerStart {
		// The attempt's session exists (the work tree is a session): the
		// same attempt sends its start again instead of leaving that
		// session behind for a new one.
		return nil
	}
	tv := st.proj.Task(task)
	if tv == nil || tv.State != fact.StateReserved {
		return nil
	}
	_, err := c.record(ctx, st.runID, fact.ReservationReleased, task, tv.Attempt, "", fact.ReservationReleasedPayload{
		AttemptID: tv.Attempt, Reason: string(kind) + " not done"})
	return err
}

// ResolveEffectCmd records an owner's verdict on an unknown effect.
type ResolveEffectCmd struct {
	ID       string `json:"-"`
	RunID    string `json:"run_id"`
	EffectID string `json:"effect_id"`
	Status   string `json:"status"` // done | not_done
}

// ResolveEffect settles an effect the reconciler could not decide, after
// the owner inspected it. The fact is recorded before the effect store is
// updated; if the store update failed earlier, the same verdict is accepted
// again so the run does not stay in recovering.
func (c *Controller) ResolveEffect(ctx context.Context, principal string, cmd ResolveEffectCmd) (fact.Fact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withReceipt(ctx, principal, "resolve_effect", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		status := effect.Status(cmd.Status)
		if status != effect.Done && status != effect.NotDone {
			return fact.Fact{}, fmt.Errorf("%w: status %q", ErrInvalidCommand, cmd.Status)
		}
		rec, err := c.d.Effects.Get(ctx, cmd.EffectID)
		if err != nil {
			return fact.Fact{}, err
		}
		pending := false
		for _, id := range st.proj.Run.UnknownEffects {
			pending = pending || id == rec.ID
		}
		verdict, hasVerdict := st.last(fact.EffectResolved, func(f fact.Fact) bool {
			pl, _ := fact.Decode[fact.EffectResolvedPayload](f)
			return pl.EffectID == rec.ID && pl.Status == string(status)
		})
		var f fact.Fact
		switch {
		case pending && (rec.Status == effect.Unknown || rec.Status == status):
			if f, err = c.recordCmd(ctx, st, cmd.ID, fact.EffectResolved, rec.TaskID, principal, fact.EffectResolvedPayload{
				EffectID: rec.ID, Kind: string(rec.Kind), Status: string(status), Detail: "owner decision"}); err != nil {
				return f, err
			}
		case !pending && rec.Status == effect.Unknown && hasVerdict:
			// The verdict is recorded but the store update failed: finish it.
			f = verdict
		default:
			return fact.Fact{}, fmt.Errorf("%w: effect %s is %s and not waiting for a verdict", ErrInvalidState, rec.ID, rec.Status)
		}
		if rec.Status == effect.Unknown {
			if _, err := c.d.Effects.Complete(ctx, rec.ID, status, "owner decision"); err != nil {
				return f, fmt.Errorf("%w: %w", errStore, err)
			}
		}
		return f, c.releaseIfNotDone(ctx, st, rec.TaskID, rec.Kind, status)
	})
}

// effectUnknown records an unknown effect so the run stops in recovering.
func (c *Controller) effectUnknown(ctx context.Context, st *runState, rec effect.Record, cause error) (bool, error) {
	if stopping(ctx) {
		// An effect the stop cut off has no verdict and is no failure: the
		// next start reconciles it (CL-90).
		return false, ctx.Err()
	}
	if rec.Status != effect.Unknown {
		return false, nil
	}
	_, err := c.record(ctx, st.runID, fact.EffectResolved, rec.TaskID, "", "", fact.EffectResolvedPayload{
		EffectID: rec.ID, Kind: string(rec.Kind), Status: string(effect.Unknown), Detail: cause.Error()})
	return true, err
}

func (c *Controller) dir(parts ...string) (string, error) {
	p := filepath.Join(append([]string{c.d.DataDir}, parts...)...)
	return p, os.MkdirAll(p, 0o755)
}

func (c *Controller) validator() validate.Runner {
	return validate.Runner{Git: c.d.Git, Repo: c.d.Repo, Root: filepath.Join(c.d.DataDir, "validation"), Now: c.d.Clock}
}

// neededProfiles lists the validation profiles a run uses, in a fixed order.
func neededProfiles(p *plan.Plan) []string {
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, t := range p.Tasks {
		add(t.ValidationProfileID)
	}
	add(integrationProfile(p))
	add(finalProfile(p))
	return out
}

func integrationProfile(p *plan.Plan) string {
	if p.Integration.IntegrationProfileID != "" {
		return p.Integration.IntegrationProfileID
	}
	for _, t := range p.Tasks {
		if t.ValidationProfileID != "" {
			return t.ValidationProfileID
		}
	}
	return ""
}

func finalProfile(p *plan.Plan) string {
	if p.Integration.FinalProfileID != "" {
		return p.Integration.FinalProfileID
	}
	return integrationProfile(p)
}

// baselines runs the baseline validation of every needed profile on the
// run's base (draft 10.2), one recorded per call: the plan base, and again
// the commit the target moved to when the run is rebuilt there. While the
// baseline of one profile runs in the background, that of the next may start
// (Deps.RunValidations).
func (c *Controller) baselines(ctx context.Context, st *runState) (bool, error) {
	// A baseline belongs to a profile and the base commit: a plan proposed
	// again for another base gets its own.
	done := map[string]bool{}
	for _, f := range st.facts {
		if f.Type == fact.BaselineCompleted {
			pl, _ := fact.Decode[fact.ValidationPayload](f)
			if pl.Commit == st.base() {
				done[pl.ProfileID] = true
			}
		}
	}
	var waiting error
	for _, pid := range neededProfiles(st.plan) {
		if done[pid] {
			continue
		}
		profile, ok := c.d.Profiles[pid]
		if !ok {
			_, err := c.record(ctx, st.runID, fact.HoldRaised, "", "", "", fact.HoldRaisedPayload{Reason: "validation profile missing: " + pid})
			return true, err
		}
		base := st.base()
		tree, err := treeOf(ctx, c, base)
		if err != nil {
			return false, err
		}
		res, err := c.check(ctx, st, "", pid, "baseline/"+pid+"/"+base,
			func(s *runState) bool { return s.base() == base },
			func() validate.Request {
				return validate.Request{ID: c.d.NewID("val"), Kind: validate.KindBaseline, RunID: st.runID,
					Commit: base, Tree: tree, Profile: profile, WorkspaceClass: validate.ClassClean}
			})
		if errors.Is(err, errChecksRunning) {
			// It runs in the background: the next profile's may start too.
			waiting = err
			continue
		}
		if err != nil {
			return false, err
		}
		_, err = c.record(ctx, st.runID, fact.BaselineCompleted, "", "", "", validationPayload(res, pid, 0, false))
		return true, err
	}
	return false, waiting
}

func validationPayload(res validate.Result, profileID string, version int, final bool) fact.ValidationPayload {
	pl := fact.ValidationPayload{ValidationID: res.ID, Kind: res.Kind, Commit: res.Commit, Tree: res.Tree, Outcome: res.Outcome,
		Reason: res.Reason, ReuseKey: res.ReuseKey, ReusedFrom: res.ReusedFrom, DurationMS: res.DurationMS, Version: version,
		Final: final, ProfileID: profileID, Result: mustJSON(res)}
	if res.Diff != nil {
		pl.NewFailures = res.Diff.New
	}
	return pl
}

// reserve records DispatchReserved for the tasks sched.Select picks.
//
// With a host gate each selection is admitted in Select's order; the first
// refusal stops this round, so a later task does not overtake it (B17).
// Ready tasks that wait, for the run's own limits or the host's, are kept as
// worker_start waits.
func (c *Controller) reserve(ctx context.Context, st *runState) (bool, error) {
	var assign *Assignment
	if hasReady(st.proj) {
		assign = c.assignment()
	}
	busy := busyLimits(st.proj)
	k := &pick{c: c, st: st, a: assign, busy: busy, choices: map[string]*fact.DispatchChoice{}}
	var ask sched.Pick
	if assign.assigns() {
		ask = k.task
	}
	sel := sched.Select(st.plan, st.proj, st.led, ask)
	if len(k.stuck) > 0 {
		return c.holdStuck(ctx, st, k)
	}
	now := c.d.Clock()
	var waits []HostWait
	for _, s := range sel.Skipped {
		w := HostWait{TaskID: s.TaskID, Kind: WorkStart, Scope: WaitScopeRun, Reason: s.Reason, Seen: now}
		if ch := k.choices[s.TaskID]; ch != nil && s.Reason == WaitWorkers {
			w.Until = ch.BackAt
		}
		waits = append(waits, w)
	}
	admitted := 0
	var refused *HostDecision
	for _, s := range sel.Selected {
		if refused != nil {
			waits = append(waits, HostWait{TaskID: s.TaskID, Kind: WorkStart, Scope: WaitScopeHost, Reason: refused.Reason,
				Detail: "behind an earlier task: " + refused.Detail, Resource: refused.Resource, Seen: now})
			continue
		}
		if c.d.Host != nil {
			d := c.d.Host.Admit(ctx, HostRequest{RunID: st.runID, ProjectID: st.proj.Run.ProjectID, TaskID: s.TaskID, Kind: WorkStart,
				Binding: s.Binding, Run: runCount(st.proj, admitted)})
			if !d.OK {
				refused = &d
				waits = append(waits, HostWait{TaskID: s.TaskID, Kind: WorkStart, Scope: WaitScopeHost, Reason: d.Reason, Detail: d.Detail, Resource: d.Resource, Seen: now})
				continue
			}
		}
		admitted++
		tv := st.proj.Task(s.TaskID)
		attempt := c.d.NewID("att")
		pl := fact.DispatchReservedPayload{AttemptID: attempt, N: tv.AttemptN + 1, BaseSHA: s.BaseSHA, Branch: "ao/mr/" + attempt,
			Binding: s.Binding, Reason: s.Reason}
		if ask != nil {
			pl.Choice = k.choices[s.TaskID]
			pl.Account, pl.QuotaKey = pl.Choice.Options[0].Account, pl.Choice.Options[0].Key
		} else {
			pt, _ := st.plan.Task(s.TaskID)
			pl.Choice = c.choose(assign, st.plan, st.proj.Run, pt, busy)
			busy[s.Binding]++
		}
		if _, err := c.record(ctx, st.runID, fact.DispatchReserved, s.TaskID, attempt, "", pl); err != nil {
			c.waitsChanged(st.runID, c.waits.replaceStarts(st.runID, waits))
			return true, err
		}
	}
	c.waitsChanged(st.runID, c.waits.replaceStarts(st.runID, waits))
	return admitted > 0, nil
}

// hasReady is true when a task of the run could be reserved now.
func hasReady(proj fact.Projection) bool {
	for i := range proj.Tasks {
		if proj.Tasks[i].State == fact.StateReady {
			return true
		}
	}
	return false
}

// nextAdopted returns the adopted task to integrate next: adoption order.
// Tasks a proposed plan version holds back wait (CL-103).
func nextAdopted(st *runState, paused map[string]bool) string {
	type cand struct {
		id  string
		seq int64
	}
	var cs []cand
	for _, tv := range st.proj.Tasks {
		if tv.State == fact.StateAdopted && tv.Adopted != nil && !paused[tv.ID] {
			cs = append(cs, cand{tv.ID, tv.Adopted.Seq})
		}
	}
	if len(cs) == 0 {
		return ""
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].seq < cs[j].seq })
	return cs[0].id
}

// guardedEnv is base (nil: os.Environ()) with the managed overlay that
// blocks pushes to the remotes in pf.
func guardedEnv(base []string, pf envguard.Preflight) []string {
	if base == nil {
		base = os.Environ()
	}
	return envguard.WorkerEnv(base, pf.Options())
}

// guardRecord is what a session records of the watched git configuration:
// no credentials, enough to find and show lines added later.
func guardRecord(pf envguard.Preflight) fact.PushGuard {
	lines := pf.Lines()
	g := fact.PushGuard{ConfigDigest: pf.Digest(), Config: make([]string, len(lines)), LineDigests: make([]string, len(lines))}
	for i, l := range lines {
		g.Config[i] = envguard.Redact(l)
		g.LineDigests[i] = string(digest.OfBytes([]byte(l)))
	}
	return g
}

// addedLines are the lines of cur that the record does not have, redacted.
// Only additions matter: a removed remote or rule cannot open a way to
// push, a new one can, and so can a new filter or driver git would run.
// onlyURLs is true when every added line is a remote's url: such a remote
// is pushed to through the generic rules of the session's block.
func addedLines(g fact.PushGuard, cur envguard.Preflight) (shown []string, onlyURLs bool) {
	had := map[string]bool{}
	for _, d := range g.LineDigests {
		had[d] = true
	}
	onlyURLs = true
	isNew := func(l string) bool { return !had[string(digest.OfBytes([]byte(l)))] }
	for _, e := range cur.Entries {
		if l := e.Line(); isNew(l) {
			shown = append(shown, envguard.Redact(l))
			onlyURLs = onlyURLs && e.RemoteURL()
		}
	}
	for _, l := range cur.Files {
		if isNew(l) {
			shown = append(shown, l)
			onlyURLs = false
		}
	}
	sort.Strings(shown)
	return shown, onlyURLs
}

// checkAdded holds the task when the git configuration gained lines since
// the session's baseline g. A new remote url alone (the owner added a
// remote, say) is accepted when the generic rules of the block stop a push
// to it: the session's own environment holds those rules and more.
func (c *Controller) checkAdded(ctx context.Context, st *runState, task, attempt, dir string, g fact.PushGuard, cur envguard.Preflight, reason string) (bool, error) {
	added, onlyURLs := addedLines(g, cur)
	if len(added) == 0 {
		return false, nil
	}
	if onlyURLs {
		generic := guardedEnv(c.d.WorkerEnv, envguard.Preflight{})
		bad, err := envguard.CheckPushBlocked(ctx, c.d.Git, dir, generic)
		if err != nil || len(bad) == 0 {
			return false, err
		}
	}
	_, err := c.record(ctx, st.runID, fact.HoldRaised, task, attempt, "", fact.HoldRaisedPayload{
		Reason: reason, Detail: strings.Join(added, "; "), Class: string(router.FIntegrity)})
	return true, err
}

// Reasons of push guard holds (fact.HoldPushGuard).
const (
	holdGuardIneffective = fact.HoldPushGuard + ": the push block does not hold for a new session"
	holdGuardChanged     = fact.HoldPushGuard + ": git configuration added during the turn"
	holdGuardReview      = fact.HoldPushGuard + ": git configuration added during the review"
	holdGuardMissing     = fact.HoldPushGuard + ": no baseline recorded for this session"
	holdGuardRotated     = fact.HoldPushGuard + ": the rotated session could not be checked"
	holdGuardOpenTurn    = fact.HoldPushGuard + ": git configuration added while a turn ran"
)

// guardOpenTurns compares, at the start of every Step, the watched git
// configuration of each running turn's work tree with its session baseline,
// when turns run while Step goes on (TurnPoller). The configuration is shared
// with the repository, and this Step may run git (freeze, validation
// checkouts, integration) that would execute a filter or driver a worker just
// added. Any added line holds the whole run before such a command: the owner
// removes it and retries the run (the turn's own after-turn check then sees
// the configuration as at its start). A turn that has already ended is left
// to its after-turn check, which holds only its task. A synchronous worker
// never has a turn running during Step.
func (c *Controller) guardOpenTurns(ctx context.Context, st *runState) (bool, error) {
	tp, ok := c.d.Worker.(TurnPoller)
	if !ok {
		return false, nil
	}
	for _, tv := range st.proj.Tasks {
		if !tv.TurnOpen || tv.Workspace == "" || tv.TurnRequest == "" {
			continue
		}
		// A turn that has ended is checked after it, like a synchronous
		// one: that holds only its task, whose retry gets a new session.
		if _, done, err := tp.PollRequest(ctx, tv.Attempt, tv.TurnRequest); err != nil || done {
			continue
		}
		g, ok := sessionGuard(st, tv.Attempt)
		if !ok {
			continue
		}
		cur, err := envguard.RunPreflight(ctx, c.d.Git, tv.Workspace)
		if err != nil {
			return false, err
		}
		added, onlyURLs := addedLines(g, cur)
		if len(added) == 0 {
			continue
		}
		if onlyURLs {
			generic := guardedEnv(c.d.WorkerEnv, envguard.Preflight{})
			bad, err := envguard.CheckPushBlocked(ctx, c.d.Git, tv.Workspace, generic)
			if err != nil {
				return false, err
			}
			if len(bad) == 0 {
				continue
			}
		}
		_, err = c.record(ctx, st.runID, fact.HoldRaised, "", "", "", fact.HoldRaisedPayload{
			Reason: holdGuardOpenTurn, Detail: tv.ID + ": " + strings.Join(added, "; "), Class: string(router.FIntegrity)})
		return true, err
	}
	return false, nil
}

// sessionEnv builds the environment of a new agent session (worker start,
// rotation, handoff, review) in dir from the git configuration as it is
// now, and checks it: it must pass envguard.Verify and block a push to
// every remote. held is true when a task hold was recorded instead.
func (c *Controller) sessionEnv(ctx context.Context, st *runState, task, attempt, dir string, base []string) (env []string, pf envguard.Preflight, held bool, err error) {
	if pf, err = envguard.RunPreflight(ctx, c.d.Git, dir); err != nil {
		return nil, pf, false, err
	}
	env = guardedEnv(base, pf)
	if vs := envguard.Verify(env); len(vs) > 0 {
		_, err := c.record(ctx, st.runID, fact.HoldRaised, task, attempt, "", fact.HoldRaisedPayload{
			Reason: holdGuardIneffective, Detail: fmt.Sprintf("environment fails verification: %+v", vs), Class: string(router.FInfra)})
		return nil, pf, true, err
	}
	if held, err := c.checkPushBlock(ctx, st, task, attempt, dir, env, holdGuardIneffective); held || err != nil {
		return nil, pf, held, err
	}
	return env, pf, false, nil
}

// daemonVars say where the daemon that runs the engine keeps its data and
// listens. The checks of a project have no use for them (B12 F41).
var daemonVars = []string{"AO_DATA_DIR", "AO_RUN_FILE", "AO_PORT"}

// runChecks runs a validation in the managed environment: checks run code
// the workers wrote (Deps.ValidationEnv).
func (c *Controller) runChecks(ctx context.Context, req validate.Request) (validate.Result, error) {
	pf, err := envguard.RunPreflight(ctx, c.d.Git, c.d.Repo)
	if err != nil {
		return validate.Result{}, err
	}
	base := c.d.ValidationEnv
	if base == nil {
		base = os.Environ()
	}
	opt := pf.Options()
	opt.ExtraBlank = append(opt.ExtraBlank, daemonVars...)
	req.Env = envguard.WorkerEnv(base, opt)
	if vs := envguard.Verify(req.Env); len(vs) > 0 {
		return validate.Result{}, fmt.Errorf("engine: validation environment fails verification: %+v", vs)
	}
	v := c.validator()
	// What an earlier validation of the run left behind when the host died
	// goes before the next one starts, so that a run that is restarted many
	// times does not pile up work trees. One that cannot be removed now is
	// left for the cleanup of the finished run, which reports it.
	for _, l := range v.Leftovers(req.RunID) {
		_ = v.RemoveLeftover(ctx, l)
	}
	return v.Run(ctx, req)
}

// checkPushBlock holds the task when env does not block a push to every
// remote (REQ-016): before a start, when a user rewrite rule beats the
// block; after a turn, when the worker changed the git configuration.
func (c *Controller) checkPushBlock(ctx context.Context, st *runState, task, attempt, dir string, env []string, reason string) (bool, error) {
	bad, err := envguard.CheckPushBlocked(ctx, c.d.Git, dir, env)
	if err != nil || len(bad) == 0 {
		return false, err
	}
	_, err = c.record(ctx, st.runID, fact.HoldRaised, task, attempt, "", fact.HoldRaisedPayload{
		Reason: reason, Detail: strings.Join(bad, "; "), Class: string(router.FIntegrity)})
	return true, err
}
