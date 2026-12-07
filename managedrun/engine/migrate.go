package engine

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/manifest"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// Plan migration (draft 7.5 C05, IF-14, AT45). A new plan version for an
// approved run is proposed with propose_plan and approved with approve_plan
// naming the preview it was shown (migration_digest). Once approved the run
// starts nothing new; the open turns of the affected tasks end (the safe
// point), their items leave the manifest, and PlanMigrated puts the new
// version in force: carried tasks keep everything, changed and stale tasks
// start again with their old attempt fenced, removed tasks are gone, new
// tasks start when their dependencies allow.

// planOf parses the plan of a PlanProposed fact.
func planOf(f fact.Fact) (*plan.Plan, fact.PlanProposedPayload, error) {
	pl, err := fact.Decode[fact.PlanProposedPayload](f)
	if err != nil {
		return nil, pl, err
	}
	p, err := plan.Parse(pl.Plan)
	if err != nil {
		return nil, pl, fmt.Errorf("engine: stored plan: %w", err)
	}
	return p, pl, nil
}

// plansOf finds the plan in force and a plan version proposed for the
// approved run after it. Before the first approval the plan in force is the
// latest proposal; after it, the approved plan or the one the last
// migration moved to.
func plansOf(fs []fact.Fact) (inForce, next fact.Fact, hasNext bool) {
	var approved digest.Digest
	var since int64
	for _, f := range fs {
		switch f.Type {
		case fact.PlanApproved:
			if approved == "" {
				pl, _ := fact.Decode[fact.PlanApprovedPayload](f)
				approved, since = pl.PlanDigest, f.Seq
			}
		case fact.PlanMigrated:
			pl, _ := fact.Decode[fact.PlanMigratedPayload](f)
			approved, since = pl.To, f.Seq
		}
	}
	var latest fact.Fact
	found := false
	for i := len(fs) - 1; i >= 0; i-- {
		f := fs[i]
		if f.Type != fact.PlanProposed {
			continue
		}
		if !found {
			latest, found = f, true
		}
		if approved == "" {
			return f, fact.Fact{}, false
		}
		pl, _ := fact.Decode[fact.PlanProposedPayload](f)
		if pl.PlanDigest == approved && (inForce.Seq == 0) {
			inForce = f
		}
	}
	if approved == "" || inForce.Seq == 0 {
		return latest, fact.Fact{}, false
	}
	if latest.Seq > since && latest.Seq != inForce.Seq {
		return inForce, latest, true
	}
	return inForce, fact.Fact{}, false
}

func containsID(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// hasWork reports whether a task has work that a change of an upstream
// task makes stale: a current attempt, an adoption or an integrated item.
func hasWork(tv *fact.TaskView) bool {
	return tv != nil && (tv.Attempt != "" || tv.Adopted != nil || tv.IntegratedVersion > 0)
}

// migrationPreview is what moving the run from its plan in force to next
// does now.
func migrationPreview(st *runState, next *plan.Plan, to digest.Digest) (fact.MigrationPreview, error) {
	d, err := plan.DiffPlans(st.plan, next)
	if err != nil {
		return fact.MigrationPreview{}, err
	}
	pv := fact.MigrationPreview{From: st.proj.Run.PlanDigest, To: to, Carried: []string{}, Changed: d.Changed, Removed: d.Removed,
		New: d.New, Stale: []string{}, Stop: []string{}, ManifestRemove: []string{}}
	seed := map[string]bool{}
	for _, id := range d.Changed {
		seed[id] = true
	}
	reach := plan.Affects(next, seed)
	for _, id := range d.Carried {
		if reach[id] && hasWork(st.proj.Task(id)) {
			pv.Stale = append(pv.Stale, id)
		} else {
			pv.Carried = append(pv.Carried, id)
		}
	}
	affected := map[string]bool{}
	for _, id := range pv.Affected() {
		affected[id] = true
	}
	// Paused: what this version can change, from the two plans only, so the
	// set does not move while the version waits (CL-103).
	paused := map[string]bool{}
	for _, id := range append(append([]string{}, d.Changed...), d.Removed...) {
		paused[id] = true
	}
	for _, id := range d.Carried {
		if reach[id] {
			paused[id] = true
		}
	}
	for _, t := range st.plan.Tasks {
		if paused[t.ID] {
			pv.Paused = append(pv.Paused, t.ID)
		}
	}
	for _, t := range next.Tasks {
		if paused[t.ID] && !containsID(pv.Paused, t.ID) {
			pv.Paused = append(pv.Paused, t.ID)
		}
	}
	for _, tv := range st.proj.Tasks {
		// An attempt whose result is adopted ends by leaving the manifest
		// (manifest_remove); only work not adopted yet is stopped (F20).
		if affected[tv.ID] && tv.Attempt != "" && (tv.Adopted == nil || tv.Adopted.Attempt != tv.Attempt) {
			pv.Stop = append(pv.Stop, tv.ID+"/"+tv.Attempt)
		}
	}
	for _, it := range st.manifest.Items {
		if affected[it.TaskID] {
			pv.ManifestRemove = append(pv.ManifestRemove, it.TaskID)
		}
	}
	return pv, nil
}

// proposeMigration records a new plan version for an approved run with its
// preview (the receipt body of ProposePlan for an approved run). The plan
// in force proposed again withdraws a proposed version (CL-103).
func (c *Controller) proposeMigration(ctx context.Context, st *runState, principal string, cmd ProposePlanCmd, rep *plan.Report) (fact.Fact, error) {
	r := st.proj.Run
	switch {
	case r.ApplyApproved != nil:
		return fact.Fact{}, fmt.Errorf("%w: the apply is approved; the plan cannot change any more", ErrInvalidState)
	case r.Migration != nil && r.Migration.State == fact.MigrationStateApproved:
		return fact.Fact{}, fmt.Errorf("%w: an approved plan migration is still in progress", ErrInvalidState)
	}
	p, report, pd, err := c.checkPlan(ctx, cmd.Plan, cmd.Requirements, r.RequestRevision, &st.plan.Base)
	*rep = report
	switch {
	case errors.Is(err, plan.ErrSchema), errors.Is(err, ErrBadBase), errors.Is(err, gitx.ErrGitTooOld):
		return fact.Fact{}, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	case err != nil:
		return fact.Fact{}, err
	case pd == r.PlanDigest && r.Migration == nil:
		return fact.Fact{}, fmt.Errorf("%w: the plan is the version in force and no other version is proposed", ErrInvalidCommand)
	case pd == r.PlanDigest:
		pl := proposal(p, pd, report)
		pl.Withdraw = true
		return c.recordCmd(ctx, st, cmd.ID, fact.PlanProposed, "", principal, pl)
	case st.led.RunRemaining(budget.Planning) <= 0:
		return fact.Fact{}, fmt.Errorf("%w: planning rounds", ErrBudget)
	}
	pv, err := migrationPreview(st, p, pd)
	if errors.Is(err, plan.ErrMigrationScope) {
		return fact.Fact{}, fmt.Errorf("%w: %w", ErrInvalidCommand, err)
	} else if err != nil {
		return fact.Fact{}, err
	}
	pl := proposal(p, pd, report)
	pl.Migration = &pv
	return c.recordCmd(ctx, st, cmd.ID, fact.PlanProposed, "", principal, pl)
}

// approveMigration records MigrationApproved when the command names the
// proposed version and the preview the run would follow now (the receipt
// body of ApprovePlan for an approved run).
func (c *Controller) approveMigration(ctx context.Context, st *runState, principal string, cmd ApprovePlanCmd) (fact.Fact, error) {
	r := st.proj.Run
	m := r.Migration
	switch {
	case m == nil:
		return fact.Fact{}, fmt.Errorf("%w: plan already approved and no new version is proposed", ErrInvalidState)
	case m.State == fact.MigrationStateApproved:
		return fact.Fact{}, fmt.Errorf("%w: the plan migration is already approved", ErrInvalidState)
	case r.ApplyApproved != nil:
		return fact.Fact{}, fmt.Errorf("%w: the apply is approved", ErrInvalidState)
	case !m.Approvable:
		return fact.Fact{}, ErrPlanNotApprovable
	case m.Preview == nil:
		return fact.Fact{}, fmt.Errorf("%w: the migration preview cannot be computed", ErrInvalidState)
	case cmd.PlanDigest != m.PlanDigest:
		return fact.Fact{}, fmt.Errorf("%w: plan digest %s, proposed %s", ErrStalePrecondition, cmd.PlanDigest.Short(), m.PlanDigest.Short())
	case cmd.RequestRevision != r.RequestRevision || m.RequestRevision != r.RequestRevision:
		return fact.Fact{}, fmt.Errorf("%w: request revision %d, current %d, plan made for %d", ErrStalePrecondition, cmd.RequestRevision, r.RequestRevision, m.RequestRevision)
	case cmd.OwnerPolicyVersion != r.OwnerPolicyVersion:
		return fact.Fact{}, fmt.Errorf("%w: owner policy %s, current %s", ErrStalePrecondition, cmd.OwnerPolicyVersion, r.OwnerPolicyVersion)
	case cmd.MigrationDigest != m.PreviewDigest:
		return fact.Fact{}, fmt.Errorf("%w: migration preview %s, current %s (the run moved since it was shown)", ErrStalePrecondition,
			cmd.MigrationDigest.Short(), m.PreviewDigest.Short())
	}
	return c.recordCmd(ctx, st, cmd.ID, fact.MigrationApproved, "", principal, fact.MigrationApprovedPayload{
		PlanDigest: m.PlanDigest, PreviewDigest: m.PreviewDigest, Preview: *m.Preview})
}

// migrate is the Step of a run whose plan migration is approved. Nothing new
// starts. First the open turns of the affected tasks end: a turn's report
// is recorded, and nothing more of the attempt happens (no freeze, no
// adoption). A session that waits for input or is gone does no more work
// either. Then the affected items leave the manifest (an item that conflicts
// without them leaves too, with the tasks built on it) and PlanMigrated puts
// the new version in force. Each part looks at the facts first, so a restart
// in between finishes the migration.
func (c *Controller) migrate(ctx context.Context, st *runState) (bool, error) {
	m := st.proj.Run.Migration
	if m.Preview == nil || st.next == nil {
		return false, fmt.Errorf("engine: approved plan migration without its plan")
	}
	pv := *m.Preview
	affected := map[string]bool{}
	for _, id := range pv.Affected() {
		affected[id] = true
	}
	busy := false
	for _, id := range pv.Affected() {
		tv := st.proj.Task(id)
		if tv == nil || !tv.TurnOpen || tv.Attempt == "" {
			continue
		}
		progressed, err := c.waitTurn(ctx, st, tv)
		if progressed || errors.Is(err, errStore) || ctx.Err() != nil {
			return progressed, err
		}
		s, serr := c.d.Worker.State(ctx, tv.Attempt)
		if serr != nil {
			if err != nil {
				return false, err
			}
			return false, serr
		}
		if s == SessionBlocked || s == SessionGone {
			continue // no more work comes from this turn
		}
		if err != nil {
			return false, err
		}
		busy = true // the turn runs (whatever the session says otherwise)
	}
	if busy {
		return false, nil
	}
	var rebuilt *fact.IntegrationPayload
	for _, f := range st.facts {
		if f.Seq > m.ApprovedSeq && f.Type == fact.ManifestRebuilt {
			if pl, err := fact.Decode[fact.IntegrationPayload](f); err == nil && pl.Migration == m.PlanDigest {
				rebuilt = &pl
			}
		}
	}
	if rebuilt == nil && len(pv.ManifestRemove) > 0 {
		why := "plan migration to " + m.PlanDigest.Short()
		if m.Guidance != "" {
			why = "guidance pinned again as " + m.Guidance.Short()
		}
		return c.migrateManifest(ctx, st, m.PlanDigest, why, affected)
	}
	var conflict []string
	if rebuilt != nil {
		for _, id := range rebuilt.Removed {
			if !affected[id] {
				conflict = append(conflict, id)
			}
		}
	}
	reset := map[string]bool{}
	for _, id := range append(append(append([]string{}, pv.Changed...), pv.Stale...), conflict...) {
		if _, ok := st.next.Task(id); ok {
			reset[id] = true
		}
	}
	ids := make([]string, 0, len(reset))
	for id := range reset {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	_, err := c.record(ctx, st.runID, fact.PlanMigrated, "", "", "", fact.PlanMigratedPayload{From: pv.From, To: m.PlanDigest,
		PlanSeq: m.PlanSeq, Reset: ids, Removed: pv.Removed, New: pv.New, Conflict: conflict, Guidance: m.Guidance})
	return true, err
}

// RepinGuidanceCmd pins the project's guidance documents again for an open
// run (draft 9.2, AT08). GuidanceDigest names the documents the owner was
// shown (the drift's current digest) and ImpactDigest what the re-pin does
// to the run (the drift's impact): the command is refused when either moved.
type RepinGuidanceCmd struct {
	ID             string        `json:"-"`
	RunID          string        `json:"run_id"`
	GuidanceDigest digest.Digest `json:"guidance_digest"`
	ImpactDigest   digest.Digest `json:"impact_digest"`
}

// RepinGuidance records the new snapshot of the guidance documents for the
// run. A run does not mix guidance versions (D18): every task with work under
// the old snapshot starts again under the new one, by the steps of an
// approved plan migration to the plan in force (migrate). Tasks that have
// not started only get the new text; a run whose plan is not approved has no
// work and just takes the snapshot. Budgets are not reset: what the dropped
// attempts used stays used.
func (c *Controller) RepinGuidance(ctx context.Context, principal string, cmd RepinGuidanceCmd) (fact.Fact, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.withReceipt(ctx, principal, "repin_guidance", cmd.ID, cmd, func() (fact.Fact, error) {
		st, err := c.load(ctx, cmd.RunID)
		if err != nil {
			return fact.Fact{}, err
		}
		r := st.proj.Run
		g := r.Guidance
		if g == nil {
			return fact.Fact{}, fmt.Errorf("%w: the run has no pinned guidance", ErrInvalidState)
		}
		switch r.Phase {
		case fact.PhaseApplied, fact.PhaseCancelled, fact.PhaseQueued, fact.PhaseApplying, fact.PhaseRecovering:
			return fact.Fact{}, fmt.Errorf("%w: the run is %s", ErrInvalidState, r.Phase)
		}
		switch {
		case r.ApplyApproved != nil:
			return fact.Fact{}, fmt.Errorf("%w: the apply is approved", ErrInvalidState)
		case r.Migration != nil && r.Migration.State == fact.MigrationStateApproved:
			return fact.Fact{}, fmt.Errorf("%w: the run is starting work over for an approved change", ErrInvalidState)
		case r.Migration != nil:
			return fact.Fact{}, fmt.Errorf("%w: a plan version is proposed; approve or withdraw it first", ErrInvalidState)
		}
		snap, ok, err := c.resolveGuidance(ctx)
		switch {
		case err != nil:
			return fact.Fact{}, err
		case !ok:
			return fact.Fact{}, fmt.Errorf("%w: the project has no guidance documents any more", ErrInvalidState)
		case snap.Digest == g.Digest:
			return fact.Fact{}, fmt.Errorf("%w: the documents are what the run pinned", ErrInvalidState)
		case cmd.GuidanceDigest != snap.Digest:
			return fact.Fact{}, fmt.Errorf("%w: guidance %s, the documents are %s now", ErrStalePrecondition, cmd.GuidanceDigest.Short(), snap.Digest.Short())
		}
		impact := fact.RepinImpact(st.proj)
		id := digest.MustOf(impact)
		if cmd.ImpactDigest != id {
			return fact.Fact{}, fmt.Errorf("%w: impact %s, current %s (the run moved since it was shown)", ErrStalePrecondition, cmd.ImpactDigest.Short(), id.Short())
		}
		pl := pinned(snap)
		pl.Repin = &fact.GuidanceRepin{From: g.Digest, Impact: impact, ImpactDigest: id}
		return c.recordCmd(ctx, st, cmd.ID, fact.GuidancePinned, "", principal, pl)
	})
}

// migrateManifest takes the items of the affected tasks out of the manifest
// as a new version. An item that no longer applies without them is taken
// out as well, with the carried tasks whose work was built on it.
func (c *Controller) migrateManifest(ctx context.Context, st *runState, to digest.Digest, why string, affected map[string]bool) (bool, error) {
	if ok, err := c.checkRefs(ctx, st); !ok || err != nil {
		return true, err
	}
	old := st.manifest
	drop := map[string]bool{}
	for id := range affected {
		drop[id] = true
	}
	var next manifest.Manifest
	for {
		var keep []manifest.Item
		for _, it := range old.Items {
			if !drop[it.TaskID] {
				keep = append(keep, it)
			}
		}
		var err error
		next, err = c.integrator().Rebuild(ctx, old, old.Base, keep)
		var ce *manifest.ConflictError
		if errors.As(err, &ce) && !drop[ce.TaskID] {
			for id := range plan.Affects(st.next, map[string]bool{ce.TaskID: true}) {
				if id == ce.TaskID || hasWork(st.proj.Task(id)) {
					drop[id] = true
				}
			}
			continue
		}
		if err != nil {
			return false, err
		}
		break
	}
	if next.Tree == "" {
		tree, err := treeOf(ctx, c, next.CurrentTip())
		if err != nil {
			return false, err
		}
		next.Tree = tree
	}
	rec, err := c.moveIntegrationRef(ctx, st, old, next)
	if err != nil {
		if unk, uerr := c.effectUnknown(ctx, st, rec, err); unk || uerr != nil {
			return true, uerr
		}
		return false, err
	}
	var removed []string
	for _, it := range old.Items {
		if drop[it.TaskID] {
			removed = append(removed, it.TaskID)
		}
	}
	pl := integrationPayload(next, "", "", fmt.Sprintf("%s: items of %s taken out", why, strings.Join(removed, ", ")), removed, nil)
	pl.Migration = to
	_, err = c.record(ctx, st.runID, fact.ManifestRebuilt, "", "", "", pl)
	return true, err
}
