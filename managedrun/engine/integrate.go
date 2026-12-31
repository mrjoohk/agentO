package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/apply"
	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/finalpkg"
	"github.com/aoagents/agent-orchestrator/managedrun/gate"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/manifest"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
	"github.com/aoagents/agent-orchestrator/managedrun/router"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

func (c *Controller) integrator() manifest.Integrator {
	return manifest.Integrator{Git: c.d.Git, Repo: c.d.Repo}
}

// moveIntegrationRef moves refs/ao/runs/<run>/integration from the old
// manifest tip to the new one under the effect protocol.
func (c *Controller) moveIntegrationRef(ctx context.Context, st *runState, old, next manifest.Manifest) (effect.Record, error) {
	ref := integrationRef(st.runID)
	prev := ""
	if old.Version > 0 {
		prev = old.CurrentTip()
	}
	return c.runEffect(ctx, effect.Record{Kind: effect.KindRefUpdate, RunID: st.runID, Repo: c.d.Repo, Target: ref,
		IdemKey: fmt.Sprintf("integration:%s:%d:%s", st.runID, next.Version, next.CurrentTip()),
		Old:     prev, New: next.CurrentTip()}, func() error {
		return gitx.UpdateRef(ctx, c.d.Git, c.d.Repo, ref, next.CurrentTip(), prev)
	})
}

func integrationPayload(m manifest.Manifest, attempt, commit, reason string, removed, replaced []string) fact.IntegrationPayload {
	return fact.IntegrationPayload{Version: m.Version, AttemptID: attempt, Commit: commit, Tip: m.CurrentTip(), Tree: m.Tree,
		Items: m.TaskIDs(), Removed: removed, Replaced: replaced, Reason: reason, Base: m.Base, Manifest: mustJSON(m)}
}

// integrate applies the next adopted item (serial queue, IF-11).
func (c *Controller) integrate(ctx context.Context, st *runState, task string) (bool, error) {
	if ok, err := c.checkRefs(ctx, st); !ok || err != nil {
		return true, err
	}
	pt, tv := st.task(task)
	ad := tv.Adopted
	it := manifest.Item{TaskID: task, AttemptID: ad.Attempt, Snapshot: ad.Snapshot, SnapshotBase: ad.SnapshotBase,
		PatchID: ad.PatchID, Goal: pt.Goal, Reqs: pt.RequirementIDs, AdoptedAt: ad.At}
	old := st.manifest
	replaced := old.Has(task)
	var oldItem manifest.Item
	var next manifest.Manifest
	var err error
	if replaced {
		for _, x := range old.Items {
			if x.TaskID == task {
				oldItem = x
			}
		}
		next, err = c.integrator().Replace(ctx, old, it)
	} else {
		next, err = c.integrator().Append(ctx, old, it)
	}
	var ce *manifest.ConflictError
	if errors.As(err, &ce) {
		// The task's change does not apply on the integration tip: a new
		// attempt of the task resolves it there (CL-104, draft 8.3). It
		// starts from the change merged onto the tip with the conflicts
		// marked, and goes through the gate, validation and review again.
		// Only a first integration (append) is resolved this way.
		sig := router.Signal{Kind: router.KindMerge, TaskID: task, ConflictPaths: ce.Paths}
		dec := router.Decide(sig, router.FMerge, st.led, tv.Routes)
		if dec.Action == fact.ActResolveConflict && replaced {
			// A reworked item goes back to its place in the manifest, so it
			// conflicts with the items after it, not with the tip a new
			// attempt would start on: the owner decides (abandon the rework,
			// or reopen the later items).
			dec.Action, dec.Bucket, dec.Escalate = fact.ActHold, "", true
			if ce.TaskID == task {
				dec.Reason = fmt.Sprintf("integration conflict: the reworked %s does not fit at its place in the integration, "+
					"the items after it changed the same lines in %s", task, strings.Join(ce.Paths, ", "))
			} else {
				dec.Reason = fmt.Sprintf("integration conflict: the reworked %s makes %s conflict in %s", task, ce.TaskID, strings.Join(ce.Paths, ", "))
			}
		}
		_, err := c.record(ctx, st.runID, fact.RouteDecided, task, ad.Attempt, "", fact.RouteDecidedPayload{AttemptID: ad.Attempt,
			Class: string(dec.Class), Action: dec.Action, Bucket: dec.Bucket, Signature: dec.Signature, Escalate: dec.Escalate, Reason: dec.Reason})
		return true, err
	}
	if err != nil {
		return false, err
	}
	// Consumers learn about a changed contract before the integration is
	// recorded: if the process stops in between, integrate runs again and
	// these marks are already there (they are not repeated).
	if err := c.afterProducerChange(ctx, st, task, replaced, oldItem, it); err != nil {
		return true, err
	}
	rec, err := c.moveIntegrationRef(ctx, st, old, next)
	if err != nil {
		if unk, uerr := c.effectUnknown(ctx, st, rec, err); unk || uerr != nil {
			return true, uerr
		}
		return false, err
	}
	var commit string
	for _, x := range next.Items {
		if x.TaskID == task {
			commit = x.Commit
		}
	}
	if replaced {
		_, err = c.record(ctx, st.runID, fact.ManifestRebuilt, task, ad.Attempt, "",
			integrationPayload(next, ad.Attempt, commit, "re-adopted after reopen", nil, []string{task}))
	} else {
		_, err = c.record(ctx, st.runID, fact.IntegrationItemApplied, task, ad.Attempt, "",
			integrationPayload(next, ad.Attempt, commit, "", nil, nil))
	}
	return true, err
}

// afterProducerChange marks contract consumers stale when a re-adopted
// producer changed its contract, and reopens consumers that waited for it
// (REQ-037). It runs before the producer's integration fact; consumers
// stay blocked until that fact because a dependency needs the producer
// integrated.
func (c *Controller) afterProducerChange(ctx context.Context, st *runState, task string, replaced bool, oldItem, newItem manifest.Item) error {
	changed := map[string]bool{}
	if replaced {
		for _, a := range st.plan.Artifacts {
			if a.Producer != task {
				continue
			}
			before, err := manifest.ContractDigest(ctx, c.d.Git, c.d.Repo, oldItem.Snapshot, a.Paths, c.d.IgnoreCase)
			if err != nil {
				return err
			}
			after, err := manifest.ContractDigest(ctx, c.d.Git, c.d.Repo, newItem.Snapshot, a.Paths, c.d.IgnoreCase)
			if err != nil {
				return err
			}
			if before != after {
				changed[a.ID] = true
			}
		}
	}
	for _, t := range st.plan.Tasks {
		tv := st.proj.Task(t.ID)
		if tv == nil || t.ID == task {
			continue
		}
		stale := ""
		for _, d := range t.DependsOn {
			if d.Kind == plan.DepContract && changed[d.Artifact] {
				stale = d.Artifact
			}
		}
		switch {
		case stale != "" && tv.State != fact.StatePending && tv.State != fact.StateBlocked && tv.State != fact.StateReady &&
			tv.State != fact.StateCancelled && tv.State != fact.StateStale:
			if _, err := c.record(ctx, st.runID, fact.StaleMarked, t.ID, "", "", fact.StaleMarkedPayload{
				Reason: "contract " + stale + " changed when " + task + " was re-adopted", Inputs: []string{stale}}); err != nil {
				return err
			}
		case tv.State == fact.StateHeld && tv.HoldReason == "waiting_producer:"+task:
			if _, err := c.record(ctx, st.runID, fact.TaskReopened, t.ID, "", "", fact.TaskReopenedPayload{
				Reason: "producer " + task + " was re-integrated"}); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateIntegration validates the current manifest version against the
// run baseline (REQ-034). The follow-up of a failure is settleIntegration,
// a separate step, so that a crash between the two facts is recovered.
func (c *Controller) validateIntegration(ctx context.Context, st *runState) (bool, error) {
	m := st.manifest
	pid := integrationProfile(st.plan)
	profile, ok := c.d.Profiles[pid]
	if !ok {
		_, err := c.record(ctx, st.runID, fact.HoldRaised, "", "", "", fact.HoldRaisedPayload{Reason: "validation profile missing: " + pid})
		return true, err
	}
	if st.led.RunRemaining(budget.ValidationMinutes) <= 0 {
		return c.runBudgetHold(ctx, st, budget.ValidationMinutes)
	}
	version, tip := m.Version, m.CurrentTip()
	res, err := c.check(ctx, st, "", pid, fmt.Sprintf("integration/%d/%s", version, tip),
		func(s *runState) bool {
			return s.manifest.Version == version && s.manifest.CurrentTip() == tip && s.proj.Run.Manifest.ValidatedVersion < version
		},
		func() validate.Request {
			return validate.Request{ID: c.d.NewID("val"), Kind: validate.KindIntegration, RunID: st.runID,
				Commit: tip, Tree: m.Tree, Profile: profile, WorkspaceClass: validate.ClassPooled, Baseline: c.baselineResult(st, pid),
				Quarantine: st.plan.Validation.QuarantinedTests, Prior: priorPasses(st)}
		})
	if err != nil {
		return false, err
	}
	pl := validationPayload(res, pid, m.Version, false)
	if res.Outcome == validate.Fail {
		pl.AttributedTo = changedTask(st, m.Version)
	}
	_, err = c.record(ctx, st.runID, fact.IntegrationValidated, "", "", "", pl)
	return true, err
}

// changedTask returns the task whose change produced manifest version v:
// the appended item, or the single replaced item. A version made by a
// rollback or removal has none.
func changedTask(st *runState, v int) string {
	for i := len(st.facts) - 1; i >= 0; i-- {
		f := st.facts[i]
		if f.Type != fact.IntegrationItemApplied && f.Type != fact.ManifestRebuilt {
			continue
		}
		pl, err := fact.Decode[fact.IntegrationPayload](f)
		if err != nil || pl.Version != v {
			continue
		}
		switch {
		case f.Type == fact.IntegrationItemApplied:
			return f.TaskID
		case len(pl.Replaced) == 1 && len(pl.Removed) == 0:
			return pl.Replaced[0]
		}
		return ""
	}
	return ""
}

// manifestAt returns the manifest of version v as recorded in the facts
// (version 0 is the empty manifest on the plan base).
func manifestAt(st *runState, v int) (manifest.Manifest, error) {
	if v == 0 {
		return manifest.Manifest{RunID: st.runID, Base: st.plan.Base.ExpectedTargetSHA}, nil
	}
	for i := len(st.facts) - 1; i >= 0; i-- {
		f := st.facts[i]
		if f.Type != fact.IntegrationItemApplied && f.Type != fact.ManifestRebuilt {
			continue
		}
		pl, err := fact.Decode[fact.IntegrationPayload](f)
		if err != nil || pl.Version != v {
			continue
		}
		var m manifest.Manifest
		if err := json.Unmarshal(pl.Manifest, &m); err != nil {
			return m, err
		}
		return m, nil
	}
	return manifest.Manifest{}, fmt.Errorf("engine: manifest version %d not recorded", v)
}

// settleIntegration handles a non-passing validation of the current
// manifest version. A failure caused by one item is routed to that task and
// the manifest rolls back to the version before the change (its content
// passed, so its validation is reused). A blocked validation, or a failure
// no single item caused, holds the run. Every part checks the facts first,
// so running it again after a crash finishes what is missing.
func (c *Controller) settleIntegration(ctx context.Context, st *runState) (bool, error) {
	m := st.manifest
	vf, ok := st.last(fact.IntegrationValidated, func(f fact.Fact) bool {
		pl, _ := fact.Decode[fact.ValidationPayload](f)
		return !pl.Final && pl.Version == m.Version
	})
	if !ok {
		return false, nil
	}
	vpl, err := fact.Decode[fact.ValidationPayload](vf)
	if err != nil {
		return false, err
	}
	if rebasedFrom(st, m.Version) != "" {
		// The items passed on the old base; on the new one they do not.
		return c.undoRebase(ctx, st, fact.RebaseStageIntegration, "integration validation "+vpl.Outcome+": "+vpl.Reason)
	}
	task := vpl.AttributedTo
	if vpl.Outcome != validate.Fail || task == "" || st.proj.Task(task) == nil {
		if _, held := st.last(fact.HoldRaised, func(f fact.Fact) bool { return f.TaskID == "" && f.Seq > vf.Seq }); held {
			return false, nil
		}
		_, err := c.record(ctx, st.runID, fact.HoldRaised, "", "", "", fact.HoldRaisedPayload{
			Reason: "integration validation " + vpl.Outcome + ": " + vpl.Reason, Class: string(router.FInfra)})
		return true, err
	}
	if _, routed := st.last(fact.RouteDecided, func(f fact.Fact) bool { return f.Cause == vf.Seq }); !routed {
		res := decodeResult(vf)
		sig := router.Signal{Kind: router.KindIntegrationValidation, TaskID: task, ValidationReason: vpl.Reason}
		if res != nil {
			sig.FailedChecks = res.FailedChecks()
		}
		for _, t := range evidenceOf(vf).tests {
			sig.NewFailures = append(sig.NewFailures, t.ID)
			if t.Message != "" {
				sig.Messages = append(sig.Messages, t.ID+": "+t.Message)
			}
		}
		dec := router.Decide(sig, router.Classify(sig), st.led, st.proj.Task(task).Routes)
		f, err := fact.New(st.runID, fact.RouteDecided, fact.RouteDecidedPayload{Class: string(dec.Class), Action: dec.Action,
			Bucket: dec.Bucket, Signature: dec.Signature, Escalate: dec.Escalate, Reason: dec.Reason})
		if err != nil {
			return false, err
		}
		f.TaskID, f.Cause = task, vf.Seq
		_, err = c.appendFact(ctx, f)
		return true, err
	}
	prev, err := manifestAt(st, m.Version-1)
	if err != nil {
		return false, err
	}
	next := prev
	next.Version = m.Version + 1
	next.Items = append([]manifest.Item{}, prev.Items...)
	if next.Tree == "" {
		if next.Tree, err = treeOf(ctx, c, next.CurrentTip()); err != nil {
			return false, err
		}
	}
	rec, err := c.moveIntegrationRef(ctx, st, m, next)
	if err != nil {
		if unk, uerr := c.effectUnknown(ctx, st, rec, err); unk || uerr != nil {
			return true, uerr
		}
		return false, err
	}
	var removed []string
	if !prev.Has(task) {
		removed = []string{task}
	}
	_, err = c.record(ctx, st.runID, fact.ManifestRebuilt, task, "", "", integrationPayload(next, "", "",
		fmt.Sprintf("rolled back to version %d: integration failure attributed to %s", prev.Version, task), removed, nil))
	return true, err
}

// allIntegrated reports whether every task of the run is integrated (a task
// the owner gave up does not count) and at least one is.
func allIntegrated(st *runState) bool {
	integrated := 0
	for _, tv := range st.proj.Tasks {
		switch {
		case tv.State == fact.StateIntegrated:
			integrated++
		case tv.State == fact.StateCancelled && tv.Abandoned:
		default:
			return false
		}
	}
	return integrated > 0
}

// finalize runs the final validation and builds the final package once
// every task is integrated and the manifest passed integration validation.
func (c *Controller) finalize(ctx context.Context, st *runState) (bool, error) {
	if !allIntegrated(st) {
		return false, nil
	}
	r := st.proj.Run
	m := st.manifest
	if r.Manifest.PassedVersion != m.Version || m.Version == 0 {
		return false, nil
	}
	pid := finalProfile(st.plan)
	if r.Manifest.FinalVersion != m.Version || r.Manifest.FinalOutcome != validate.Pass {
		if r.Manifest.FinalVersion == m.Version && rebasedFrom(st, m.Version) != "" {
			reason := r.Manifest.FinalOutcome
			if f, ok := st.last(fact.IntegrationValidated, func(f fact.Fact) bool {
				pl, _ := fact.Decode[fact.ValidationPayload](f)
				return pl.Final && pl.Version == m.Version
			}); ok {
				pl, _ := fact.Decode[fact.ValidationPayload](f)
				reason += ": " + pl.Reason
			}
			return c.undoRebase(ctx, st, fact.RebaseStageFinal, "final validation "+reason)
		}
		if st.led.RunRemaining(budget.ValidationMinutes) <= 0 {
			return c.runBudgetHold(ctx, st, budget.ValidationMinutes)
		}
		profile, ok := c.d.Profiles[pid]
		if !ok {
			_, err := c.record(ctx, st.runID, fact.HoldRaised, "", "", "", fact.HoldRaisedPayload{Reason: "validation profile missing: " + pid})
			return true, err
		}
		class := st.plan.Integration.FinalWorkspaceClass
		if class == "" {
			class = validate.ClassClean
		}
		version, tip := m.Version, m.CurrentTip()
		res, err := c.check(ctx, st, "", pid, fmt.Sprintf("final/%d/%s", version, tip),
			func(s *runState) bool {
				return s.manifest.Version == version && s.manifest.CurrentTip() == tip &&
					s.proj.Run.Manifest.FinalVersion != version && allIntegrated(s)
			},
			func() validate.Request {
				return validate.Request{ID: c.d.NewID("val"), Kind: validate.KindFinal, RunID: st.runID,
					Commit: tip, Tree: m.Tree, Profile: profile, WorkspaceClass: class, Baseline: c.baselineResult(st, pid),
					Quarantine: st.plan.Validation.QuarantinedTests}
			})
		if err != nil {
			return false, err
		}
		if _, err := c.record(ctx, st.runID, fact.IntegrationValidated, "", "", "", validationPayload(res, pid, m.Version, true)); err != nil {
			return true, err
		}
		if res.Outcome != validate.Pass {
			if rebasedFrom(st, m.Version) != "" {
				return true, nil // the next step goes back to the old base
			}
			_, err := c.record(ctx, st.runID, fact.HoldRaised, "", "", "", fact.HoldRaisedPayload{
				Reason: "final validation " + res.Outcome + ": " + res.Reason})
			return true, err
		}
		return true, nil
	}
	if r.FinalPackage != nil && r.FinalPackage.Tip == m.CurrentTip() {
		return false, nil
	}
	pkg, err := c.buildPackage(ctx, st, pid)
	if err != nil {
		return false, err
	}
	_, err = c.record(ctx, st.runID, fact.FinalPackageBuilt, "", "", "", fact.FinalPackageBuiltPayload{
		Digest: pkg.Digest, Tip: pkg.Tip, Tree: pkg.Tree, ExpectedTargetSHA: pkg.ExpectedTargetSHA, Package: mustJSON(pkg)})
	return true, err
}

func (c *Controller) buildPackage(ctx context.Context, st *runState, finalPID string) (finalpkg.Package, error) {
	m := st.manifest
	in := finalpkg.Input{RunID: st.runID, PlanDigest: st.proj.Run.PlanDigest, TargetRef: st.plan.Base.TargetRef,
		ExpectedTargetSHA: m.Base, Mode: st.plan.ApplyMode(), Base: m.Base, Tip: m.CurrentTip(),
		Tree: m.Tree, ManifestVersion: m.Version}
	if g := st.proj.Run.Guidance; g != nil {
		// The snapshot in force: a re-pin dropped whatever was made under an
		// earlier one before this package could be built.
		in.GuidanceDigest = g.Digest
	}
	for _, n := range st.proj.Run.Unmanaged {
		in.Unmanaged = append(in.Unmanaged, n.Detail)
	}
	if pb := st.plan.Base.ExpectedTargetSHA; m.Base != pb {
		in.Unmanaged = append(in.Unmanaged, fmt.Sprintf("rebuilt on %s: %s moved off the plan base %s, so the run's items were applied "+
			"again on top of %s and validated there; the task validations and reviews were made on the plan base",
			short(m.Base), st.plan.Base.TargetRef, short(pb), short(m.Base)))
	}
	for _, it := range m.Items {
		in.Items = append(in.Items, finalpkg.ItemRef{TaskID: it.TaskID, Commit: it.Commit, Snapshot: it.Snapshot, PatchID: it.PatchID})
	}
	for _, pt := range st.plan.Tasks {
		tv := st.proj.Task(pt.ID)
		if tv.State == fact.StateCancelled && tv.Abandoned {
			in.Abandoned = append(in.Abandoned, fmt.Sprintf("%s (%s): %s", pt.ID, strings.Join(pt.RequirementIDs, ", "), tv.WaitReason))
			continue
		}
		ev := finalpkg.TaskEvidence{TaskID: pt.ID}
		ad := tv.Adopted
		if ad == nil {
			continue
		}
		if f, ok := st.last(fact.ValidationCompleted, func(f fact.Fact) bool {
			pl, _ := fact.Decode[fact.ValidationPayload](f)
			return f.TaskID == pt.ID && pl.Commit == ad.Snapshot
		}); ok {
			if r := decodeResult(f); r != nil {
				ev.ValidationID = r.ID
				if r.Diff != nil {
					ev.Preexisting = append(ev.Preexisting, r.Diff.Preexisting...)
				}
				for _, w := range r.Warnings {
					if strings.Contains(w, "quarantined flaky") {
						ev.Flaky = append(ev.Flaky, w)
					}
				}
				if r.ReusedFrom != "" {
					ev.ReusedValidations = append(ev.ReusedValidations, r.ID+" <- "+r.ReusedFrom)
				}
			}
		}
		var parties *fact.ReviewParties
		if f, ok := st.last(fact.ReviewCompleted, func(f fact.Fact) bool {
			pl, _ := fact.Decode[fact.ReviewCompletedPayload](f)
			return f.TaskID == pt.ID && pl.Snapshot == ad.Snapshot
		}); ok {
			pl, _ := fact.Decode[fact.ReviewCompletedPayload](f)
			ev.ReviewID = pl.ReviewID
			parties = pl.Parties
			var tri review.Triaged
			if json.Unmarshal(pl.Triaged, &tri) == nil {
				for _, d := range tri.Unresolved() {
					ev.UnresolvedDisputes = append(ev.UnresolvedDisputes, d.Finding.ID+": "+d.Finding.Claim)
				}
			}
		}
		if f, ok := st.last(fact.CandidateFrozen, func(f fact.Fact) bool {
			pl, _ := fact.Decode[fact.CandidateFrozenPayload](f)
			return f.TaskID == pt.ID && pl.Commit == ad.Snapshot
		}); ok {
			pl, _ := fact.Decode[fact.CandidateFrozenPayload](f)
			var g gate.Result
			if json.Unmarshal(pl.Gate, &g) == nil {
				for _, fl := range g.Integrity {
					switch fl.Kind {
					case gate.FlagProtectedAllowed:
						ev.ProtectedChanges = append(ev.ProtectedChanges, fl.Path+" (allowed by the plan)")
					case gate.FlagSkipMarker:
						ev.SkipMarkers = append(ev.SkipMarkers, fl.Path+": "+fl.Detail)
					}
				}
			}
		}
		for _, is := range tv.OpenIssues {
			text := is.Text
			if is.Earlier {
				text = "said in an earlier report, not in the last one: " + text
			}
			if len(is.Since) > 0 {
				text += " (changed since: " + fact.ChangedSince(is.Since) + ")"
			}
			switch {
			case is.Answer != "":
				// Below, with the answer.
			case is.Decide:
				ev.OwnerDecisions = append(ev.OwnerDecisions, text)
			default:
				ev.OpenIssues = append(ev.OpenIssues, text)
			}
		}
		for _, w := range decidedOn(st, pt.ID) {
			ev.Decided = append(ev.Decided, w.Question+" → "+fact.OneLine(w.Text))
		}
		var err error
		if ev.OutsideFindings, err = c.findingLines(ctx, outsideOf(st, pt.ID), m.CurrentTip(), func(d review.Finding) string {
			return " (" + c.madeBy(st, d.Path) + ")"
		}); err != nil {
			return finalpkg.Package{}, err
		}
		if ev.ReviewNotes, err = c.findingLines(ctx, minorOf(st, tv), m.CurrentTip(), nil); err != nil {
			return finalpkg.Package{}, err
		}
		ev.ScopeExtensions = append(ev.ScopeExtensions, tv.ApprovedScope...)
		for _, cr := range pt.CompletionCriteria {
			if cr.Verify.Kind == plan.VerifyManual {
				ev.ManualCriteria = append(ev.ManualCriteria, cr.ID+": "+cr.Text)
			}
		}
		if parties == nil {
			// A review recorded without its parties (before CL-159), by the
			// one reviewer the host had then.
			parties = &fact.ReviewParties{Reviewer: c.party(c.d.ReviewerOrder[0]), Workers: c.workersOf(st, ad.Attempt)}
		}
		ev.ReviewIndependence = plan.ReviewIndependentSession
		if parties.Independent() {
			ev.ReviewIndependence = plan.ReviewDifferentProvider
		}
		ev.ReviewIndependence += ": " + parties.String()
		in.Tasks = append(in.Tasks, ev)
	}
	if f, ok := st.last(fact.IntegrationValidated, func(f fact.Fact) bool {
		pl, _ := fact.Decode[fact.ValidationPayload](f)
		return pl.Final && pl.Version == m.Version
	}); ok {
		if r := decodeResult(f); r != nil {
			in.FinalValidationID, in.FinalTests = r.ID, r.TestCount
			in.SlowerChecks = c.slowerChecks(st, finalPID, r)
		}
	}
	if b := c.baselineResult(st, finalPID); b != nil {
		in.BaselineTests = b.TestCount
	}
	return finalpkg.Build(in)
}

// findingLines are review findings for the owner, one line each: what the
// task's reviews found in what it may not change (outsideOf) or left in its
// own (minorOf). after says something of a finding's file behind its place. A
// line says whether the quoted text is gone from the commit to be applied: the
// task may have been opened again since, or another one have changed it.
func (c *Controller) findingLines(ctx context.Context, found []review.Finding, tip string, after func(review.Finding) string) ([]string, error) {
	if len(found) == 0 {
		return nil, nil
	}
	var names []string
	for _, d := range found {
		if d.Quote != "" {
			names = append(names, tip+":"+d.Path)
		}
	}
	blobs, err := gitx.ReadBlobs(ctx, c.d.Git, c.d.Repo, names)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range found {
		place := "no place given"
		if d.Path != "" {
			place = placeOf(d)
			if after != nil {
				place += after(d)
			}
		}
		line := fmt.Sprintf("%s [%s] %s", place, d.Severity, d.Claim)
		if d.Quote != "" && !review.Quoted(string(blobs[tip+":"+d.Path]), d.Quote) {
			line += " (the quoted text is not there any more)"
		}
		out = append(out, line)
	}
	return out, nil
}

// madeBy names the task whose integrated change touched the path last.
func (c *Controller) madeBy(st *runState, path string) string {
	by := "not changed by this run"
	for _, it := range st.manifest.Items {
		if hasPath(changedBy(st, it.TaskID, it.Snapshot), path, c.d.IgnoreCase) {
			by = "from " + it.TaskID
		}
	}
	return by
}

// apply puts the approved final package onto the target (REQ-040/041).
func (c *Controller) apply(ctx context.Context, st *runState) (bool, error) {
	if ok, err := c.checkRefs(ctx, st); !ok || err != nil {
		return true, err
	}
	r := st.proj.Run
	aa, pkg := r.ApplyApproved, r.FinalPackage
	req := apply.Request{Repo: c.d.Repo, TargetRef: st.plan.Base.TargetRef, ExpectedOld: aa.ExpectedTargetSHA, New: pkg.Tip,
		Mode: aa.Mode, ResultBranch: fact.ResultBranch(st.runID)}
	applier := apply.Applier{Git: c.d.Git}
	mode, _, merr := applier.Resolve(ctx, req)
	failWith := func(pl fact.ApplyResultPayload) (bool, error) {
		pl.Mode, pl.Target, pl.Old, pl.New = mode, req.TargetRef, req.ExpectedOld, req.New
		_, err := c.record(ctx, st.runID, fact.ApplyFailed, "", "", "", pl)
		return true, err
	}
	fail := func(reason, suggestion string) (bool, error) {
		return failWith(fact.ApplyResultPayload{Reason: reason, Suggestion: suggestion})
	}
	if merr != nil {
		return fail(merr.Error(), apply.ModeA3)
	}
	target, old := req.TargetRef, req.ExpectedOld
	if mode == apply.ModeA3 {
		target, old = req.ResultBranch, ""
	}
	var res apply.Result
	ran := false
	rec, err := c.runEffect(ctx, effect.Record{Kind: effect.KindApply, IdemKey: "apply:" + st.runID + ":" + string(pkg.Digest) + ":" + mode,
		RunID: st.runID, Repo: c.d.Repo, Target: target, Old: old, New: pkg.Tip}, func() error {
		ran = true
		var aerr error
		res, aerr = applier.Apply(ctx, req)
		if errors.Is(aerr, apply.ErrPrecheck) || errors.Is(aerr, apply.ErrStalePrecondition) || errors.Is(aerr, apply.ErrMode) {
			// Refused before any change: the same approval may be retried.
			return fmt.Errorf("%w: %w", effect.ErrNotDone, aerr)
		}
		return aerr
	})
	if err != nil {
		switch {
		case errors.Is(err, apply.ErrStalePrecondition):
			// The target moved (B12 F18): every mode starts from the approved
			// base, so the owner's choices are to put it back or to cancel.
			return failWith(fact.ApplyResultPayload{Reason: err.Error(), TargetMoved: true, TargetAt: res.Pre.Target,
				Suggestion: targetMovedHint(req.TargetRef, req.ExpectedOld, res.Pre.Target)})
		case errors.Is(err, apply.ErrPrecheck), errors.Is(err, apply.ErrMode):
			return fail(err.Error(), res.Suggestion)
		}
		if unk, uerr := c.effectUnknown(ctx, st, rec, err); unk || uerr != nil {
			return true, uerr
		}
		return fail(err.Error(), "inspect the target; nothing was reset")
	}
	if !ran {
		// The action ran in an earlier life of the daemon.
		res = c.recheckApply(ctx, applier, req, mode)
	}
	return true, c.recordApplied(ctx, st, mode, target, old, res)
}

// targetMovedHint is the next step after an apply refused for a moved target.
func targetMovedHint(target, base, at string) string {
	where := target + " is at " + short(at)
	if at == "" {
		where = target + " does not exist"
	}
	if at == "" {
		return where + ", not at the approved base " + short(base) + ". No apply mode takes this package while it is there " +
			"(A3 also starts from the approved base). Put " + target + " back at " + short(base) +
			" (keep other commits on another branch) and approve again, or cancel the run."
	}
	return where + ", not at the approved base " + short(base) + ", and nothing was applied (no apply mode takes this package " +
		"there, A3 included). If " + target + " stays there, the run is rebuilt on it and validated again, and the new package " +
		"comes back for approval. To apply this package as it is, put " + target + " back at " + short(base) +
		" (keep other commits on another branch) and approve again; or cancel the run."
}

// rebaseOnMovedTarget rebuilds the run on the commit its target is at after
// an apply was refused because the target had moved (draft 8.5: a changed
// target base is not applied; the candidate is rebuilt and validated
// again). The items are applied again in order on the new base; the result
// gets a baseline there, the integration and final validation, and a new
// package that needs its own approval. Each refused apply gets one try: a
// conflict, or a rebuilt result that does not pass, leaves the run on its
// old base with a hint (undoRebase). A target that was put back, or that no
// longer exists, is left alone.
func (c *Controller) rebaseOnMovedTarget(ctx context.Context, st *runState) (bool, error) {
	af, ok := st.last(fact.ApplyFailed, nil)
	if !ok {
		return false, nil
	}
	apl, err := fact.Decode[fact.ApplyResultPayload](af)
	if err != nil || !apl.TargetMoved || apl.TargetAt == "" {
		return false, err
	}
	for _, f := range st.facts {
		if f.Seq <= af.Seq {
			continue
		}
		if f.Type == fact.TargetRebaseFailed {
			return false, nil
		}
		if f.Type == fact.ManifestRebuilt {
			if pl, _ := fact.Decode[fact.IntegrationPayload](f); pl.RebasedFrom != "" {
				return false, nil
			}
		}
	}
	target := st.plan.Base.TargetRef
	cur, ok, err := gitx.ResolveRef(ctx, c.d.Git, c.d.Repo, target)
	if err != nil {
		return false, err
	}
	m := st.manifest
	if !ok || cur == m.Base {
		return false, nil
	}
	if ok, err := c.checkRefs(ctx, st); !ok || err != nil {
		return true, err
	}
	next, err := c.integrator().Rebase(ctx, m, cur)
	var ce *manifest.ConflictError
	if errors.As(err, &ce) {
		reason := ce.TaskID + " conflicts with " + target + " in " + strings.Join(ce.Paths, ", ")
		_, err := c.record(ctx, st.runID, fact.TargetRebaseFailed, "", "", "", fact.TargetRebaseFailedPayload{Target: target,
			Base: m.Base, At: cur, Stage: fact.RebaseStageRebuild, Reason: reason, Paths: ce.Paths,
			Suggestion: rebaseFailedHint(target, m.Base, cur, reason)})
		return true, err
	}
	if err != nil {
		return false, err
	}
	rec, err := c.moveIntegrationRef(ctx, st, m, next)
	if err != nil {
		if unk, uerr := c.effectUnknown(ctx, st, rec, err); unk || uerr != nil {
			return true, uerr
		}
		return false, err
	}
	pl := integrationPayload(next, "", "", fmt.Sprintf("rebuilt on %s: %s moved off %s", short(cur), target, short(m.Base)), nil, nil)
	pl.RebasedFrom = m.Base
	_, err = c.record(ctx, st.runID, fact.ManifestRebuilt, "", "", "", pl)
	return true, err
}

// rebasedFrom is the base manifest version v was rebuilt from when v is a
// rebuild on a moved target ("" otherwise).
func rebasedFrom(st *runState, v int) string {
	for i := len(st.facts) - 1; i >= 0; i-- {
		f := st.facts[i]
		if f.Type != fact.ManifestRebuilt {
			continue
		}
		if pl, err := fact.Decode[fact.IntegrationPayload](f); err == nil && pl.Version == v {
			return pl.RebasedFrom
		}
	}
	return ""
}

// undoRebase takes the run back to the version before a rebuild on a moved
// target whose validation did not pass: TargetRebaseFailed first, then the
// old items on the old base as a new version (they passed there, so the
// integration validation is reused). Each part checks the facts first, so
// a crash in between is finished on the next step.
func (c *Controller) undoRebase(ctx context.Context, st *runState, stage, reason string) (bool, error) {
	m := st.manifest
	from := rebasedFrom(st, m.Version)
	target := st.plan.Base.TargetRef
	if _, done := st.last(fact.TargetRebaseFailed, func(f fact.Fact) bool {
		pl, _ := fact.Decode[fact.TargetRebaseFailedPayload](f)
		return pl.Version == m.Version
	}); !done {
		_, err := c.record(ctx, st.runID, fact.TargetRebaseFailed, "", "", "", fact.TargetRebaseFailedPayload{Target: target,
			Base: from, At: m.Base, Stage: stage, Version: m.Version, Reason: reason,
			Suggestion: rebaseFailedHint(target, from, m.Base, reason)})
		return true, err
	}
	prev, err := manifestAt(st, m.Version-1)
	if err != nil {
		return false, err
	}
	next := prev
	next.Version = m.Version + 1
	next.Items = append([]manifest.Item{}, prev.Items...)
	if next.Tree == "" {
		if next.Tree, err = treeOf(ctx, c, next.CurrentTip()); err != nil {
			return false, err
		}
	}
	rec, err := c.moveIntegrationRef(ctx, st, m, next)
	if err != nil {
		if unk, uerr := c.effectUnknown(ctx, st, rec, err); unk || uerr != nil {
			return true, uerr
		}
		return false, err
	}
	_, err = c.record(ctx, st.runID, fact.ManifestRebuilt, "", "", "", integrationPayload(next, "", "",
		fmt.Sprintf("rolled back to version %d: the rebuild on %s failed its %s", prev.Version, short(m.Base), stage), nil, nil))
	return true, err
}

// rebaseFailedHint is the next step after a rebuild on a moved target failed.
func rebaseFailedHint(target, base, at, reason string) string {
	return "The run could not be rebuilt on " + short(at) + ", where " + target + " now is: " + reason + ". Nothing was applied " +
		"and the run stays on " + short(base) + ". Put " + target + " back at " + short(base) + " and approve the package; or, " +
		"once " + target + " holds a fix, approve again (the approval is refused for the moved target and the run is rebuilt " +
		"once more); or cancel the run."
}

// recheckApply looks at the result of an apply whose action an earlier life
// of the daemon made and did not get to verify (draft 13: after a restart
// the result is compared again). The apply is done either way and nothing is
// reset; what does not match is kept in the result for the owner.
func (c *Controller) recheckApply(ctx context.Context, applier apply.Applier, req apply.Request, mode string) apply.Result {
	res, err := applier.Recheck(ctx, req, mode)
	if err != nil {
		res.Verified = false
		res.Suggestion = "the apply was finished after a restart and could not be verified: " + err.Error()
	}
	return res
}

// recordApplied pins the applied tip under the run's refs and records
// ApplyCompleted.
func (c *Controller) recordApplied(ctx context.Context, st *runState, mode, target, old string, res apply.Result) error {
	tip := st.proj.Run.FinalPackage.Tip
	ref := appliedRef(st.runID)
	if _, err := c.runEffect(ctx, effect.Record{Kind: effect.KindRefUpdate, IdemKey: "ref:" + ref, RunID: st.runID, Repo: c.d.Repo,
		Target: ref, New: tip}, func() error {
		return gitx.UpdateRef(ctx, c.d.Git, c.d.Repo, ref, tip, "")
	}); err != nil {
		return err
	}
	_, err := c.record(ctx, st.runID, fact.ApplyCompleted, "", "", "", fact.ApplyResultPayload{Mode: mode, Target: target, Old: old,
		New: tip, Verified: res.Verified, Result: mustJSON(res)})
	return err
}

// finishDoneApply records ApplyCompleted for an apply effect of the current
// package that finished before a crash, whatever the run did since. A
// moved target cannot be undone by a later cancel or hold (REQ-012), and
// the mode is taken from the effect instead of being resolved again.
func (c *Controller) finishDoneApply(ctx context.Context, st *runState) (bool, error) {
	r := st.proj.Run
	if r.Applied || r.FinalPackage == nil {
		return false, nil
	}
	recs, err := c.d.Effects.List(ctx, st.runID)
	if err != nil {
		return false, err
	}
	prefix := "apply:" + st.runID + ":" + string(r.FinalPackage.Digest) + ":"
	for i := len(recs) - 1; i >= 0; i-- {
		rec := recs[i]
		if rec.Kind != effect.KindApply || rec.Status != effect.Done || !strings.HasPrefix(rec.IdemKey, prefix) {
			continue
		}
		mode := strings.TrimPrefix(rec.IdemKey, prefix)
		req := apply.Request{Repo: c.d.Repo, TargetRef: st.plan.Base.TargetRef, ExpectedOld: r.FinalPackage.ExpectedTargetSHA,
			New: r.FinalPackage.Tip, Mode: mode, ResultBranch: fact.ResultBranch(st.runID)}
		return true, c.recordApplied(ctx, st, mode, rec.Target, rec.Old, c.recheckApply(ctx, apply.Applier{Git: c.d.Git}, req, mode))
	}
	return false, nil
}
