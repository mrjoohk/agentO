package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// repin pins the guidance again with what the projection shows now.
func (w *world) repin(run, id string) error {
	w.t.Helper()
	pr, err := w.c.Projection(ctx, run)
	if err != nil {
		return err
	}
	g := pr.Run.Guidance
	if g == nil || g.Drift == nil {
		return errors.New("no guidance drift")
	}
	_, err = w.c.RepinGuidance(ctx, "owner", engine.RepinGuidanceCmd{ID: id, RunID: run, GuidanceDigest: g.Drift.Current, ImpactDigest: g.Drift.ImpactDigest})
	return err
}

// AT08: the guidance changed while the run waits for the apply approval and
// the owner pins it again. The run shows what that does before the command
// (the work done under the old snapshot), then drops that work and does it
// again under the new snapshot: new attempts get the new text and echo the
// new digest, the old package and its items are gone, and a task that had
// not started only gets the new text. The plan and its approval stay.
func TestE2EGuidanceRepinStartsTheWorkOver(t *testing.T) {
	g := newGuidanceDocs(t, "PROJECT_RULES.md", "Sums go in src/.\n")
	w := guidedWorld(t, g)
	var seen1, seen2 []engine.WorkerRequest
	w.worker.scripts["T01"] = echoing(map[string]string{"src/t01.txt": "2+2=4\n"}, &seen1)
	w.worker.scripts["T02"] = echoing(map[string]string{"src/t02.txt": "3+3=6\n"}, &seen2)
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), task("T02", "add 3+3", "src/t02.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || contains(pr.Run.AllowedActions, fact.ActionRepinGuidance) {
		t.Fatalf("phase %s, actions %v", pr.Run.Phase, pr.Run.AllowedActions)
	}
	oldDigest, oldPlan, oldPackage := pr.Run.Guidance.Digest, pr.Run.PlanDigest, pr.Run.FinalPackage.Digest
	if pkg := packageOf(t, w, run); pkg.GuidanceDigest != oldDigest {
		t.Fatalf("the first package names guidance %q, pinned %s", pkg.GuidanceDigest, oldDigest)
	}
	oldAttempt := pr.Task("T01").Adopted.Attempt
	// Nothing changed: nothing to pin again.
	if _, err := w.c.RepinGuidance(ctx, "owner", engine.RepinGuidanceCmd{ID: "early", RunID: run, GuidanceDigest: oldDigest}); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("re-pin of unchanged documents: %v", err)
	}

	g.write(t, "PROJECT_RULES.md", "Sums go in src/. End every file with a newline.\n")
	pr = w.settle(run)
	d := pr.Run.Guidance.Drift
	if d == nil || d.Impact == nil || d.ImpactDigest == "" || !contains(pr.Run.AllowedActions, fact.ActionRepinGuidance) ||
		pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("drift %+v, actions %v, phase %s", d, pr.Run.AllowedActions, pr.Run.Phase)
	}
	if im := d.Impact; !same(im.Stale, []string{"T01", "T02"}) || len(im.Carried) != 0 || len(im.Stop) != 0 ||
		!same(im.ManifestRemove, []string{"T01", "T02"}) || im.From != oldPlan || im.To != oldPlan || len(im.Changed)+len(im.Removed)+len(im.New) != 0 {
		// Stop: both attempts are adopted; they end by leaving the manifest.
		t.Fatalf("impact %+v", im)
	}
	// The command names the documents and the impact it was shown.
	if _, err := w.c.RepinGuidance(ctx, "owner", engine.RepinGuidanceCmd{ID: "wrong-doc", RunID: run, GuidanceDigest: oldDigest, ImpactDigest: d.ImpactDigest}); !engine.IsStale(err) {
		t.Fatalf("re-pin naming other documents: %v", err)
	}
	if _, err := w.c.RepinGuidance(ctx, "owner", engine.RepinGuidanceCmd{ID: "wrong-impact", RunID: run, GuidanceDigest: d.Current, ImpactDigest: oldDigest}); !engine.IsStale(err) {
		t.Fatalf("re-pin naming another impact: %v", err)
	}
	if n := len(w.factsOf(run, fact.GuidancePinned)); n != 1 {
		t.Fatalf("refused commands pinned: %d facts", n)
	}

	if err := w.repin(run, "repin"); err != nil {
		t.Fatal(err)
	}
	pr, _ = w.c.Projection(ctx, run)
	m := pr.Run.Migration
	if pr.Run.Guidance.Digest != d.Current || pr.Run.Guidance.RepinnedFrom != oldDigest || pr.Run.Guidance.Drift != nil ||
		m == nil || m.State != fact.MigrationStateApproved || m.Guidance != d.Current || m.PlanDigest != oldPlan ||
		pr.Run.Phase == fact.PhaseAwaitingApplyApproval || contains(pr.Run.AllowedActions, fact.ActionApproveApply) {
		t.Fatalf("after the re-pin: guidance %+v, migration %+v, phase %s", pr.Run.Guidance, m, pr.Run.Phase)
	}
	// The old package is not applied any more, and nothing else is changed meanwhile.
	if _, err := w.c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "apply-old", RunID: run, PackageDigest: oldPackage,
		ExpectedTargetSHA: pr.Run.FinalPackage.ExpectedTargetSHA}); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("apply approval of the old package: %v", err)
	}
	if _, _, err := w.propose(run, "mig", w.plan(task("T01", "add 2+2 again", "src/t01.txt"), task("T02", "add 3+3", "src/t02.txt"))); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("plan version during the re-pin: %v", err)
	}
	// The same command again is the same fact.
	if err := w.repinSame(run, "repin", d); err != nil {
		t.Fatalf("the same re-pin again: %v", err)
	}
	if n := len(w.factsOf(run, fact.GuidancePinned)); n != 2 {
		t.Fatalf("%d pin facts", n)
	}

	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Migration != nil || pr.Run.PlanDigest != oldPlan || !pr.Run.PlanApproved {
		t.Fatalf("after the work was done again: phase %s (%s), migration %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Run.Migration)
	}
	if len(pr.Run.Migrations) != 1 || pr.Run.Migrations[0].Guidance != d.Current || !same(pr.Run.Migrations[0].Reset, []string{"T01", "T02"}) ||
		pr.Run.Migrations[0].From != oldPlan || pr.Run.Migrations[0].To != oldPlan {
		t.Fatalf("history %+v", pr.Run.Migrations)
	}
	if len(seen1) != 2 || len(seen2) != 2 || starts(w, "T01") != 2 || starts(w, "T02") != 2 {
		t.Fatalf("turns T01 %d T02 %d", len(seen1), len(seen2))
	}
	for _, req := range []engine.WorkerRequest{seen1[1], seen2[1]} {
		if !strings.Contains(req.Instruction, "End every file with a newline.") || !strings.Contains(req.Instruction, `"rules_digest":"`+string(d.Current)+`"`) ||
			strings.Contains(req.Instruction, string(oldDigest)) {
			t.Fatalf("the new attempt did not get the new guidance:\n%s", req.Instruction)
		}
	}
	// Each review read what the worker of that attempt was given: the two
	// before the re-pin the old documents, the two after it the new ones.
	if len(w.reviewer.calls) != 4 {
		t.Fatalf("reviews: %d", len(w.reviewer.calls))
	}
	for i, rv := range w.reviewer.calls {
		wantDigest, wantNew := oldDigest, false
		if i >= 2 {
			wantDigest, wantNew = d.Current, true
		}
		if rv.Brief.GuidanceDigest != wantDigest || !strings.Contains(rv.Brief.Guidance, "Sums go in src/.") ||
			strings.Contains(rv.Brief.Guidance, "End every file with a newline.") != wantNew {
			t.Fatalf("review %d read guidance %s (want %s):\n%s", i, rv.Brief.GuidanceDigest, wantDigest, rv.Brief.Guidance)
		}
	}
	if got := pr.Task("T01").Adopted; got == nil || got.Attempt == oldAttempt {
		t.Fatalf("T01 adopted %+v, old attempt %s", got, oldAttempt)
	}
	// Every adoption after the re-pin was judged with the new digest.
	for _, f := range w.factsOf(run, fact.CompletionReported) {
		pl := payload[fact.CompletionReportedPayload](t, f)
		want := string(d.Current)
		if f.Seq < pr.Run.Guidance.Seq {
			want = string(oldDigest)
		}
		if pl.RulesDigest != want {
			t.Fatalf("report at seq %d echoed %s", f.Seq, pl.RulesDigest)
		}
	}
	if pr.Run.FinalPackage == nil || pr.Run.FinalPackage.Digest == oldPackage || len(w.factsOf(run, fact.FinalPackageBuilt)) != 2 ||
		!same(pr.Run.Manifest.Items, []string{"T01", "T02"}) {
		t.Fatalf("package %+v, manifest %v", pr.Run.FinalPackage, pr.Run.Manifest.Items)
	}
	// The package built after the re-pin names the new snapshot, and no
	// package of the run names both.
	if pkg := packageOf(t, w, run); pkg.GuidanceDigest != d.Current || pkg.GuidanceDigest == oldDigest {
		t.Fatalf("the package after the re-pin names guidance %q, pinned %s", pkg.GuidanceDigest, d.Current)
	}
	if n := len(w.factsOf(run, fact.HoldRaised)); n != 0 {
		t.Fatalf("%d holds", n)
	}
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); !pr.Run.Applied || w.file("HEAD", "src/t01.txt") != "2+2=4" {
		t.Fatalf("apply: %+v", pr.Run)
	}
}

// repinSame sends a re-pin with a command ID that was used before, naming
// what that command named.
func (w *world) repinSame(run, id string, d *fact.GuidanceDrift) error {
	w.t.Helper()
	_, err := w.c.RepinGuidance(ctx, "owner", engine.RepinGuidanceCmd{ID: id, RunID: run, GuidanceDigest: d.Current, ImpactDigest: d.ImpactDigest})
	return err
}

// A re-pin while a worker's turn is open: the turn ends first (the safe
// point), its report is recorded and never adopted, and the task starts
// again with the new guidance. A task that has not started is carried: it
// was never given the old text.
func TestE2EGuidanceRepinWaitsForOpenTurn(t *testing.T) {
	g := newGuidanceDocs(t, "PROJECT_RULES.md", "Sums go in src/.\n")
	w := guidedWorld(t, g)
	pw := newPollingWorker(w.worker, map[string]int{"T01": 1000})
	w.workerPort = pw
	w.c = w.controller(w.repo.Runner)
	var seen1, seen2 []engine.WorkerRequest
	w.worker.scripts["T01"] = echoing(map[string]string{"src/t01.txt": "2+2=4\n"}, &seen1)
	w.worker.scripts["T02"] = echoing(map[string]string{"src/t02.txt": "3+3=6\n"}, &seen2)
	t02 := task("T02", "add 3+3", "src/t02.txt")
	t02.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepCode}}
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), t02))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if !tv.TurnOpen || pr.Task("T02").Attempt != "" {
		t.Fatalf("T01 %+v, T02 %+v", tv, pr.Task("T02"))
	}
	old, oldDigest := tv.Attempt, pr.Run.Guidance.Digest
	w.worker.mu.Lock()
	w.worker.state[old] = engine.SessionBusy
	w.worker.mu.Unlock()

	g.write(t, "PROJECT_RULES.md", "Sums go in lib/.\n")
	pr = w.settle(run)
	d := pr.Run.Guidance.Drift
	if d == nil || d.Impact == nil || !same(d.Impact.Stale, []string{"T01"}) || !same(d.Impact.Carried, []string{"T02"}) ||
		!same(d.Impact.Stop, []string{"T01/" + old}) || len(d.Impact.ManifestRemove) != 0 {
		t.Fatalf("impact %+v", d)
	}
	if err := w.repin(run, "repin"); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if m := pr.Run.Migration; m == nil || m.State != fact.MigrationStateApproved || !same(m.Waiting, []string{"T01"}) ||
		!strings.Contains(pr.Run.WaitReason, "guidance re-pin: waiting for the open turns of T01") || starts(w, "T01") != 1 {
		t.Fatalf("migration %+v, wait %q", pr.Run.Migration, pr.Run.WaitReason)
	}
	pw.pmu.Lock()
	pw.polls["T01"] = 0
	for k := range pw.left {
		pw.left[k] = 0
	}
	pw.pmu.Unlock()
	w.worker.mu.Lock()
	delete(w.worker.state, old)
	w.worker.mu.Unlock()
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Migration != nil {
		t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	if got := pr.Task("T01").Adopted.Attempt; got == old {
		t.Fatal("the attempt that worked under the old guidance was adopted")
	}
	for _, typ := range []fact.Type{fact.CandidateFrozen, fact.AdoptionDecided} {
		for _, f := range w.factsOf(run, typ) {
			if f.AttemptID == old {
				t.Fatalf("%s of the old attempt", typ)
			}
		}
	}
	reported := false
	for _, f := range w.factsOf(run, fact.CompletionReported) {
		reported = reported || f.AttemptID == old
	}
	if !reported {
		t.Fatal("the open turn's report was not recorded")
	}
	// T01 twice (old text, new text), T02 once and only with the new text.
	if len(seen1) != 2 || len(seen2) != 1 || !strings.Contains(seen1[0].Instruction, "Sums go in src/.") ||
		!strings.Contains(seen1[1].Instruction, "Sums go in lib/.") || !strings.Contains(seen2[0].Instruction, "Sums go in lib/.") ||
		strings.Contains(seen2[0].Instruction, string(oldDigest)) {
		t.Fatalf("turns T01 %d T02 %d", len(seen1), len(seen2))
	}
	if note := pr.Run.Migrations[0]; !same(note.Reset, []string{"T01"}) || note.Guidance != d.Current {
		t.Fatalf("history %+v", note)
	}
}

// Before the plan is approved there is no work: the re-pin only takes the
// new snapshot, the plan stays approvable, and the first worker gets the new
// text. Nothing is pinned again for a run that is over, or that has no
// guidance.
func TestGuidanceRepinBeforeApprovalAndRefusals(t *testing.T) {
	g := newGuidanceDocs(t, "PROJECT_RULES.md", "Sums go in src/.\n")
	w := guidedWorld(t, g)
	var seen []engine.WorkerRequest
	w.worker.scripts["T01"] = echoing(map[string]string{"src/t01.txt": "2+2=4\n"}, &seen)
	run, pr := w.create(w.plan(task("T01", "add", "src/t01.txt")))
	oldDigest := pr.Run.Guidance.Digest
	g.write(t, "PROJECT_RULES.md", "Sums go in lib/.\n")
	pr = w.settle(run)
	d := pr.Run.Guidance.Drift
	if d == nil || d.Impact == nil || len(d.Impact.Stale) != 0 || !same(d.Impact.Carried, []string{"T01"}) ||
		!contains(pr.Run.AllowedActions, fact.ActionRepinGuidance) || !contains(pr.Run.AllowedActions, fact.ActionApprovePlan) {
		t.Fatalf("drift %+v, actions %v", d, pr.Run.AllowedActions)
	}
	if err := w.repin(run, "repin"); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Guidance.Digest != d.Current || pr.Run.Guidance.RepinnedFrom != oldDigest || pr.Run.Migration != nil ||
		pr.Run.Phase != fact.PhaseAwaitingPlanApproval || len(pr.Run.Migrations) != 0 {
		t.Fatalf("guidance %+v, migration %+v, phase %s", pr.Run.Guidance, pr.Run.Migration, pr.Run.Phase)
	}
	if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("approve", run, pr.Run)); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(seen) != 1 || !strings.Contains(seen[0].Instruction, "Sums go in lib/.") ||
		!strings.Contains(seen[0].Instruction, `"rules_digest":"`+string(d.Current)+`"`) {
		t.Fatalf("phase %s, %d turns", pr.Run.Phase, len(seen))
	}

	// A document that cannot be read: the re-pin is not offered and is refused.
	g.write(t, "PROJECT_RULES.md", "Sums go in pkg/.\n")
	w.settle(run)
	g.names = append(g.names, "MISSING.md")
	pr = w.settle(run)
	if contains(pr.Run.AllowedActions, fact.ActionRepinGuidance) || !containsPrefix(pr.Run.BlockedReasons, fact.ActionRepinGuidance+": the documents cannot be read") {
		t.Fatalf("actions %v, blocked %v", pr.Run.AllowedActions, pr.Run.BlockedReasons)
	}
	if _, err := w.c.RepinGuidance(ctx, "owner", engine.RepinGuidanceCmd{ID: "unreadable", RunID: run, GuidanceDigest: d.Current}); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("re-pin of unreadable documents: %v", err)
	}
	g.names = g.names[:1]

	// Once the apply is approved the run does not change any more.
	pr = w.settle(run)
	if !contains(pr.Run.AllowedActions, fact.ActionRepinGuidance) {
		t.Fatalf("actions %v", pr.Run.AllowedActions)
	}
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	if err := w.repin(run, "late"); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("re-pin after the apply approval: %v", err)
	}
	if pr = w.settle(run); !pr.Run.Applied || contains(pr.Run.AllowedActions, fact.ActionRepinGuidance) {
		t.Fatalf("run %+v", pr.Run)
	}
	if _, err := w.c.RepinGuidance(ctx, "owner", engine.RepinGuidanceCmd{ID: "over", RunID: run, GuidanceDigest: d.Current}); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("re-pin of an applied run: %v", err)
	}

	// A run without guidance has nothing to pin.
	w2 := newWorld(t, 0, nil)
	run2, _ := w2.create(w2.plan(task("T01", "add", "src/t01.txt")))
	if _, err := w2.c.RepinGuidance(ctx, "owner", engine.RepinGuidanceCmd{ID: "none", RunID: run2}); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("re-pin without guidance: %v", err)
	}
}

func containsPrefix(xs []string, prefix string) bool {
	for _, x := range xs {
		if strings.HasPrefix(x, prefix) {
			return true
		}
	}
	return false
}

// The planning agent is told the guidance the run's workers will get: a new
// request gets the documents as they are now, a revision of a run's plan the
// snapshot that run pinned. Documents that cannot be read fail the draft,
// and a project without guidance has no such part in the brief.
func TestDraftPlanBriefCarriesTheGuidance(t *testing.T) {
	g := newGuidanceDocs(t, "PROJECT_RULES.md", "Sums go in src/.\n")
	w, p := draftWorld(t, "Here is the plan.\n"+goodPart)
	w.guidance = g.resolve
	w.c = w.controller(w.repo.Runner)
	out, err := w.c.DraftPlan(ctx, draftInput("draft-g1"))
	if err != nil || !out.Report.Approvable() {
		t.Fatalf("draft: %v %+v", err, out)
	}
	snap, _, _ := g.resolve(ctx)
	first := p.requests[0].Brief
	if !strings.Contains(first, "## Project guidance") || !strings.Contains(first, "(digest `"+string(snap.Digest)+"`)") ||
		!strings.Contains(first, "### PROJECT_RULES.md\nSums go in src/.\n\n## Files at the base commit") {
		t.Fatalf("brief without the guidance:\n%s", first)
	}
	// The run made from the plan pins that same snapshot.
	run, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{RunID: "run-g1", ProjectID: "proj", Plan: out.Plan, Requirements: out.Request.Coverage()})
	if err != nil {
		t.Fatal(err)
	}
	if pr := w.projection(run); pr.Run.Guidance == nil || pr.Run.Guidance.Digest != snap.Digest {
		t.Fatalf("run guidance %+v", pr.Run.Guidance)
	}
	// The documents change; a revision of that run's plan is drafted under
	// what the run pinned, a new request under the documents as they are.
	g.write(t, "PROJECT_RULES.md", "Sums go in lib/.\n")
	in := draftInput("draft-g2")
	in.RunID, in.PriorPlan, in.Feedback = run, out.Plan, "name the case in the goal"
	if _, err := w.c.DraftPlan(ctx, in); err != nil {
		t.Fatal(err)
	}
	if b := p.requests[len(p.requests)-1].Brief; !strings.Contains(b, "Sums go in src/.") || strings.Contains(b, "Sums go in lib/.") {
		t.Fatalf("revision brief:\n%s", b)
	}
	if _, err := w.c.DraftPlan(ctx, draftInput("draft-g3")); err != nil {
		t.Fatal(err)
	}
	if b := p.requests[len(p.requests)-1].Brief; !strings.Contains(b, "Sums go in lib/.") || strings.Contains(b, "Sums go in src/.") {
		t.Fatalf("new request brief:\n%s", b)
	}
	// Unreadable documents: no draft, and the agent is not run.
	asked := len(p.requests)
	g.names = append(g.names, "MISSING.md")
	if _, err := w.c.DraftPlan(ctx, draftInput("draft-g4")); !errors.Is(err, engine.ErrInvalidCommand) || !strings.Contains(err.Error(), "MISSING.md cannot be read") {
		t.Fatalf("draft with unreadable guidance: %v", err)
	}
	if len(p.requests) != asked {
		t.Fatal("the planning agent ran without the guidance")
	}
	// No guidance documents: the brief has no guidance part.
	w2, p2 := draftWorld(t, goodPart)
	if _, err := w2.c.DraftPlan(ctx, draftInput("draft-n")); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p2.requests[0].Brief, "Project guidance") {
		t.Fatalf("guidance part without documents:\n%s", p2.requests[0].Brief)
	}
}
