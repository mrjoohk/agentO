package engine_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/finalpkg"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// propose proposes p for run (a new plan version once the run is approved).
func (w *world) propose(run, id string, p *plan.Plan) (fact.Fact, plan.Report, error) {
	w.t.Helper()
	raw, _ := json.Marshal(p)
	return w.c.ProposePlan(ctx, "owner", engine.ProposePlanCmd{ID: id, RunID: run, Plan: raw, Requirements: reqIDs(p)})
}

// approveMigration approves the proposed plan version with the preview the
// projection shows now.
func (w *world) approveMigration(run, id string) error {
	w.t.Helper()
	pr, err := w.c.Projection(ctx, run)
	if err != nil {
		return err
	}
	m := pr.Run.Migration
	if m == nil {
		return fmt.Errorf("no migration proposed")
	}
	_, err = w.c.ApprovePlan(ctx, "owner", engine.ApprovePlanCmd{ID: id, RunID: run, PlanDigest: m.PlanDigest,
		RequestRevision: pr.Run.RequestRevision, OwnerPolicyVersion: pr.Run.OwnerPolicyVersion, MigrationDigest: m.PreviewDigest})
	return err
}

func sorted(xs []string) []string {
	out := append([]string{}, xs...)
	sort.Strings(out)
	return out
}

func same(a, b []string) bool {
	return strings.Join(sorted(a), ",") == strings.Join(sorted(b), ",")
}

// byTurn writes first on the task's first turn and then on every later one.
func byTurn(first, then map[string]string) script {
	return func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			writes(first)(req)
		} else {
			writes(then)(req)
		}
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", RulesDigest: rulesDigest, DurationMS: 60_000}
	}
}

func starts(w *world, task string) int {
	n := 0
	for _, r := range w.worker.sends(task) {
		if r.Kind == engine.SendStart {
			n++
		}
	}
	return n
}

func packageOf(t *testing.T, w *world, run string) finalpkg.Package {
	t.Helper()
	fs := w.factsOf(run, fact.FinalPackageBuilt)
	var pkg finalpkg.Package
	if err := json.Unmarshal(fs[len(fs)-1].Payload, &struct {
		Package *finalpkg.Package `json:"package"`
	}{&pkg}); err != nil {
		t.Fatal(err)
	}
	return pkg
}

// AT45: a new plan version approved while the run waits for the apply
// approval. The unchanged task keeps its attempt and result, the changed one
// starts again, the removed one's result leaves the manifest and the package,
// and the new one runs. The owner approves the new package.
func TestE2EPlanMigrationCarriesChangesRemovesAdds(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.worker.scripts["T02"] = byTurn(map[string]string{"src/t02.txt": "3+3=6\n"}, map[string]string{"src/t02.txt": "3+3=6\n4+4=8\n"})
	w.worker.scripts["T03"] = done(writes(map[string]string{"src/t03.txt": "5+5=10\n"}))
	w.worker.scripts["T04"] = done(writes(map[string]string{"src/t04.txt": "6+6=12\n"}))
	p1 := w.plan(task("T01", "add 2+2", "src/t01.txt"), task("T02", "add 3+3", "src/t02.txt"), task("T03", "add 5+5", "src/t03.txt"))
	run := w.start(p1)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	oldDigest, oldAttempt := pr.Run.PlanDigest, pr.Task("T01").Adopted.Attempt

	t04 := task("T04", "add 6+6", "src/t04.txt")
	t04.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepCode}}
	p2 := w.plan(task("T01", "add 2+2", "src/t01.txt"), task("T02", "add 3+3 and 4+4", "src/t02.txt"), t04)
	if _, rep, err := w.propose(run, "mig-1", p2); err != nil || !rep.Approvable() {
		t.Fatalf("propose: %v %+v", err, rep.Errors)
	}
	pr, _ = w.c.Projection(ctx, run)
	m := pr.Run.Migration
	if m == nil || m.State != fact.MigrationStateProposed || m.Preview == nil || m.PreviewDigest == "" {
		t.Fatalf("migration %+v", m)
	}
	pv := m.Preview
	if !same(pv.Carried, []string{"T01"}) || !same(pv.Changed, []string{"T02"}) || !same(pv.Removed, []string{"T03"}) ||
		!same(pv.New, []string{"T04"}) || len(pv.Stale) != 0 || !same(pv.ManifestRemove, []string{"T02", "T03"}) ||
		len(pv.Stop) != 0 || !same(pv.Paused, []string{"T02", "T03"}) {
		// Stop: the attempts of T02 and T03 are adopted; they end by leaving
		// the manifest, not by being stopped (F20).
		t.Fatalf("preview %+v", pv)
	}
	// Until it is approved the run is what it was: the old package can still
	// be approved, and so can the new version.
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.PlanDigest != oldDigest ||
		!contains(pr.Run.AllowedActions, fact.ActionApprovePlan) || !contains(pr.Run.AllowedActions, fact.ActionApproveApply) {
		t.Fatalf("run while proposed: phase %s, actions %v", pr.Run.Phase, pr.Run.AllowedActions)
	}

	if err := w.approveMigration(run, "mig-1-ok"); err != nil {
		t.Fatal(err)
	}
	pr, _ = w.c.Projection(ctx, run)
	if pr.Run.Phase == fact.PhaseAwaitingApplyApproval || contains(pr.Run.AllowedActions, fact.ActionApproveApply) {
		t.Fatalf("the old package stays approvable after the migration was approved: %s %v", pr.Run.Phase, pr.Run.AllowedActions)
	}
	if _, err := w.c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "apply-during-migration", RunID: run,
		PackageDigest: pr.Run.FinalPackage.Digest, ExpectedTargetSHA: pr.Run.FinalPackage.ExpectedTargetSHA}); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("approve apply during the migration: %v", err)
	}

	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after migration: phase %s (%s), tasks %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	if pr.Run.PlanDigest != m.PlanDigest || pr.Run.Migration != nil || len(pr.Run.Migrations) != 1 {
		t.Fatalf("plan in force %s, migration %+v, history %+v", pr.Run.PlanDigest.Short(), pr.Run.Migration, pr.Run.Migrations)
	}
	if pr.Task("T03") != nil || len(pr.Tasks) != 3 {
		t.Fatalf("tasks %+v", pr.Tasks)
	}
	// Carried: the same attempt, no new session.
	if got := pr.Task("T01"); got.State != fact.StateIntegrated || got.Adopted.Attempt != oldAttempt || starts(w, "T01") != 1 {
		t.Fatalf("T01 %+v, starts %d", got, starts(w, "T01"))
	}
	if starts(w, "T02") != 2 || starts(w, "T04") != 1 || starts(w, "T03") != 1 {
		t.Fatalf("starts T02 %d T03 %d T04 %d", starts(w, "T02"), starts(w, "T03"), starts(w, "T04"))
	}
	if !same(pr.Run.Manifest.Items, []string{"T01", "T02", "T04"}) {
		t.Fatalf("manifest %v", pr.Run.Manifest.Items)
	}
	pkg := packageOf(t, w, run)
	if pkg.PlanDigest != m.PlanDigest {
		t.Fatalf("package plan %s, want %s", pkg.PlanDigest.Short(), m.PlanDigest.Short())
	}
	for _, it := range pkg.Items {
		if it.TaskID == "T03" {
			t.Fatalf("removed task in the package: %+v", pkg.Items)
		}
	}
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	files := w.repo.Git("ls-tree", "-r", "--name-only", "HEAD")
	if strings.Contains(files, "src/t03.txt") || !strings.Contains(files, "src/t04.txt") || w.file("HEAD", "src/t02.txt") != "3+3=6\n4+4=8" {
		t.Fatalf("applied tree:\n%s\nt02: %q", files, w.file("HEAD", "src/t02.txt"))
	}
	// The work trees of the removed task and of the changed task's first
	// attempt are cleaned up with the definitions they ran under (B12 9th run,
	// F22: the removed task's work tree was kept as "not in the plan").
	_, cl, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "clean", RunID: run})
	if err != nil {
		t.Fatal(err)
	}
	if len(cl.Items) != 5 {
		t.Fatalf("cleanup items %+v", cl.Items)
	}
	for _, it := range cl.Items {
		if it.Action != fact.CleanupRemoved {
			t.Errorf("%s %s: %s (%s)", it.TaskID, it.AttemptID, it.Action, it.Reason)
		}
	}
}

// A carried task whose work was built on a changed task (a code dependency)
// is stale: its result leaves the manifest and it runs again on the new
// result. An independent task is carried.
func TestE2EPlanMigrationStaleDependents(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = byTurn(map[string]string{"src/t01.txt": "2+2=4\n"}, map[string]string{"src/t01.txt": "2+2=4\n2*2=4\n"})
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "3+3=6\n"}))
	w.worker.scripts["T03"] = done(writes(map[string]string{"src/t03.txt": "5+5=10\n"}))
	t02 := task("T02", "add 3+3", "src/t02.txt")
	t02.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepCode}}
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), t02, task("T03", "add 5+5", "src/t03.txt")))
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	if _, _, err := w.propose(run, "mig", w.plan(task("T01", "add 2+2 and 2*2", "src/t01.txt"), t02, task("T03", "add 5+5", "src/t03.txt"))); err != nil {
		t.Fatal(err)
	}
	pr, _ := w.c.Projection(ctx, run)
	if pv := pr.Run.Migration.Preview; !same(pv.Changed, []string{"T01"}) || !same(pv.Stale, []string{"T02"}) || !same(pv.Carried, []string{"T03"}) {
		t.Fatalf("preview %+v", pv)
	}
	if err := w.approveMigration(run, "mig-ok"); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	if starts(w, "T01") != 2 || starts(w, "T02") != 2 || starts(w, "T03") != 1 {
		t.Fatalf("starts %d %d %d", starts(w, "T01"), starts(w, "T02"), starts(w, "T03"))
	}
	if note := pr.Run.Migrations[0]; !same(note.Reset, []string{"T01", "T02"}) {
		t.Fatalf("migration %+v", note)
	}
	// T02 started again from a tip that has the new T01.
	sends := w.worker.sends("T02")
	last := sends[len(sends)-1]
	if got := w.file(pr.Task("T02").BaseSHA, "src/t01.txt"); got != "2+2=4\n2*2=4" {
		t.Fatalf("T02 restarted on %q (%s)", got, last.AttemptID)
	}
}

// An attempt of a changed task whose turn is open when the migration is
// approved finishes its turn (the safe point) and is never adopted; the run
// starts nothing else meanwhile. Then the task starts again.
func TestE2EPlanMigrationWaitsForOpenTurn(t *testing.T) {
	w := newWorld(t, 0, nil)
	pw := newPollingWorker(w.worker, map[string]int{"T01": 1000})
	w.workerPort = pw
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if !tv.TurnOpen {
		t.Fatalf("turn should be open: %+v", tv)
	}
	old := tv.Attempt
	w.worker.mu.Lock()
	w.worker.state[old] = engine.SessionBusy
	w.worker.mu.Unlock()
	if _, _, err := w.propose(run, "mig", w.plan(task("T01", "add 2+2, said differently", "src/t01.txt"))); err != nil {
		t.Fatal(err)
	}
	pr, _ = w.c.Projection(ctx, run)
	if pv := pr.Run.Migration.Preview; !same(pv.Stop, []string{"T01/" + old}) {
		t.Fatalf("preview %+v", pv)
	}
	if err := w.approveMigration(run, "mig-ok"); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if m := pr.Run.Migration; m == nil || m.State != fact.MigrationStateApproved || !same(m.Waiting, []string{"T01"}) ||
		!strings.Contains(pr.Run.WaitReason, "waiting for the open turns of T01") {
		t.Fatalf("migration %+v, wait %q", pr.Run.Migration, pr.Run.WaitReason)
	}
	// The turn ends with a done report.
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
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	if got := pr.Task("T01").Adopted.Attempt; got == old {
		t.Fatal("the old attempt was adopted")
	}
	reported := false
	for _, f := range w.factsOf(run, fact.CompletionReported) {
		reported = reported || f.AttemptID == old
	}
	if !reported {
		t.Fatal("the open turn's report was not recorded")
	}
	for _, typ := range []fact.Type{fact.CandidateFrozen, fact.AdoptionDecided} {
		for _, f := range w.factsOf(run, typ) {
			if f.AttemptID == old {
				t.Fatalf("%s of the old attempt", typ)
			}
		}
	}
}

func TestPlanMigrationCommands(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	p1 := w.plan(task("T01", "add 2+2", "src/t01.txt"))
	run := w.start(p1)
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	// Only tasks, artifacts and limits may change; the plan in force is no
	// new version.
	other := w.plan(task("T01", "add 2+2", "src/t01.txt"))
	other.Apply.Mode = plan.ApplyA3
	if _, _, err := w.propose(run, "bad-1", other); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("run settings changed: %v", err)
	}
	if _, _, err := w.propose(run, "bad-2", p1); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("same plan: %v", err)
	}
	// No version proposed: approving is refused as before.
	if err := w.approveMigration(run, "none"); err == nil {
		t.Fatal("approved a migration that was not proposed")
	}
	p2 := w.plan(task("T01", "add 2+2", "src/t01.txt"), task("T02", "add 3+3", "src/t02.txt"))
	if _, _, err := w.propose(run, "mig", p2); err != nil {
		t.Fatal(err)
	}
	pr, _ := w.c.Projection(ctx, run)
	m := pr.Run.Migration
	if _, err := w.c.ApprovePlan(ctx, "owner", engine.ApprovePlanCmd{ID: "wrong-preview", RunID: run, PlanDigest: m.PlanDigest,
		RequestRevision: pr.Run.RequestRevision, OwnerPolicyVersion: pr.Run.OwnerPolicyVersion, MigrationDigest: "sha256:0"}); !errors.Is(err, engine.ErrStalePrecondition) {
		t.Fatalf("wrong preview digest: %v", err)
	}
	// The planning rounds are the run's: the first plan, bad-1 and bad-2
	// were refused before recording, mig is the second; one is left.
	if n, err := w.c.PlanningRoundsLeft(ctx, run); err != nil || n != 1 {
		t.Fatalf("planning rounds left %d (%v) after the second proposal", n, err)
	}
	p3 := w.plan(task("T01", "add 2+2", "src/t01.txt"), task("T02", "add 3+3 again", "src/t02.txt"))
	if _, _, err := w.propose(run, "mig-2", p3); err != nil {
		t.Fatal(err)
	}
	if n, err := w.c.PlanningRoundsLeft(ctx, run); err != nil || n != 0 {
		t.Fatalf("planning rounds left %d (%v) after the third proposal", n, err)
	}
	if _, _, err := w.propose(run, "mig-3", p2); !errors.Is(err, engine.ErrBudget) {
		t.Fatalf("fourth planning round: %v", err)
	}
	// The later proposal replaced the earlier one.
	pr, _ = w.c.Projection(ctx, run)
	if pr.Run.Migration.PlanDigest == m.PlanDigest {
		t.Fatal("the newer proposal did not replace the older one")
	}
	// Approving the apply of the plan in force lets the proposal lapse.
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	pr, _ = w.c.Projection(ctx, run)
	if pr.Run.Migration != nil {
		t.Fatalf("migration after the apply approval: %+v", pr.Run.Migration)
	}
	if _, _, err := w.propose(run, "late", p2); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("propose after the apply approval: %v", err)
	}
}

// A daemon that stops between the manifest rebuild and PlanMigrated, or
// right after the rebuild moved the integration ref, finishes the migration
// when it starts again.
func TestE2EPlanMigrationCrashRecovers(t *testing.T) {
	for _, tc := range []struct {
		name  string
		facts func(f fact.Fact) bool
		git   func(args []string) bool
	}{
		{name: "before PlanMigrated", facts: func(f fact.Fact) bool { return f.Type == fact.PlanMigrated }},
		{name: "after the ref moved", facts: func(f fact.Fact) bool {
			if f.Type != fact.ManifestRebuilt {
				return false
			}
			var pl fact.IntegrationPayload
			_ = json.Unmarshal(f.Payload, &pl)
			return pl.Migration != ""
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, 0, nil)
			w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
			w.worker.scripts["T02"] = byTurn(map[string]string{"src/t02.txt": "3+3=6\n"}, map[string]string{"src/t02.txt": "3+3=6\n4+4=8\n"})
			run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), task("T02", "add 3+3", "src/t02.txt")))
			w.settle(run)
			if _, _, err := w.propose(run, "mig", w.plan(task("T01", "add 2+2", "src/t01.txt"), task("T02", "add 3+3 and 4+4", "src/t02.txt"))); err != nil {
				t.Fatal(err)
			}
			if err := w.approveMigration(run, "mig-ok"); err != nil {
				t.Fatal(err)
			}
			w.c = w.controllerWith(w.repo.Runner, &crashFacts{MemStore: w.facts, when: tc.facts}, nil)
			if !crashOnce(func() { _, _ = w.c.RunUntilSettled(ctx, run, 50) }) {
				t.Fatal("no crash")
			}
			w.c = w.controller(w.repo.Runner)
			pr := w.settle(run)
			if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(pr.Run.Migrations) != 1 {
				t.Fatalf("phase %s (%s), migrations %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Run.Migrations)
			}
			if n := len(w.factsOf(run, fact.PlanMigrated)); n != 1 {
				t.Fatalf("%d PlanMigrated facts", n)
			}
			if !same(pr.Run.Manifest.Items, []string{"T01", "T02"}) || starts(w, "T02") != 2 {
				t.Fatalf("manifest %v, T02 starts %d", pr.Run.Manifest.Items, starts(w, "T02"))
			}
		})
	}
}

// While a new version waits for approval, the tasks it can change do no new
// work and the others go on (CL-103, B12 9th run F19): the preview, and so
// the digest the approval names, stays as shown, and nothing is spent on
// work the version would drop.
func TestE2EPlanMigrationProposalHoldsAffectedWork(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "3+3=6\n"}))
	w.worker.scripts["T03"] = done(writes(map[string]string{"src/t03.txt": "5+5=10\n"}))
	t02 := task("T02", "add 3+3", "src/t02.txt")
	t02.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepCode}}
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt"), t02, task("T03", "add 5+5", "src/t03.txt")))
	if _, _, err := w.propose(run, "mig", w.plan(task("T01", "add 2+2, said otherwise", "src/t01.txt"), t02, task("T03", "add 5+5", "src/t03.txt"))); err != nil {
		t.Fatal(err)
	}
	pr, _ := w.c.Projection(ctx, run)
	shown := pr.Run.Migration.PreviewDigest
	if pv := pr.Run.Migration.Preview; !same(pv.Paused, []string{"T01", "T02"}) {
		t.Fatalf("preview %+v", pv)
	}
	pr = w.settle(run)
	if got := pr.Task("T03"); got.State != fact.StateIntegrated {
		t.Fatalf("T03 %s: the task the version does not touch should go on", got.State)
	}
	for _, id := range []string{"T01", "T02"} {
		if got := pr.Task(id); got.State != fact.StateBlocked || !contains(got.BlockedReasons, fact.WaitMigrationProposed) || starts(w, id) != 0 {
			t.Fatalf("%s %s %v, starts %d", id, got.State, got.BlockedReasons, starts(w, id))
		}
	}
	if !strings.Contains(pr.Run.WaitReason, "plan migration proposed: T01") {
		t.Fatalf("wait %q", pr.Run.WaitReason)
	}
	if pr.Run.Migration.PreviewDigest != shown {
		t.Fatal("the preview moved while the version waited")
	}
	if _, err := w.c.ApprovePlan(ctx, "owner", engine.ApprovePlanCmd{ID: "ok", RunID: run, PlanDigest: pr.Run.Migration.PlanDigest,
		RequestRevision: pr.Run.RequestRevision, OwnerPolicyVersion: pr.Run.OwnerPolicyVersion, MigrationDigest: shown}); err != nil {
		t.Fatalf("approval with the digest shown before the run moved on: %v", err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	// Nothing was done twice.
	for _, id := range []string{"T01", "T02", "T03"} {
		if starts(w, id) != 1 {
			t.Fatalf("%s started %d times", id, starts(w, id))
		}
	}
}

// The plan in force proposed again withdraws the proposed version: the held
// tasks go on, and the withdrawal is not a planning round (CL-103).
func TestPlanMigrationWithdraw(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "3+3=6\n"}))
	p1 := w.plan(task("T01", "add 2+2", "src/t01.txt"), task("T02", "add 3+3", "src/t02.txt"))
	p2 := w.plan(task("T01", "add 2+2, said otherwise", "src/t01.txt"), task("T02", "add 3+3", "src/t02.txt"))
	run := w.start(p1)
	if _, _, err := w.propose(run, "mig", p2); err != nil {
		t.Fatal(err)
	}
	if pr := w.settle(run); pr.Task("T01").State != fact.StateBlocked || pr.Task("T02").State != fact.StateIntegrated {
		t.Fatalf("T01 %s T02 %s", pr.Task("T01").State, pr.Task("T02").State)
	}
	f, _, err := w.propose(run, "withdraw", p1)
	if err != nil {
		t.Fatal(err)
	}
	var pl fact.PlanProposedPayload
	_ = json.Unmarshal(f.Payload, &pl)
	pr, _ := w.c.Projection(ctx, run)
	if !pl.Withdraw || pr.Run.Migration != nil {
		t.Fatalf("withdraw %v, migration %+v", pl.Withdraw, pr.Run.Migration)
	}
	// Rounds: the first plan and mig are two of three; the withdrawal is not
	// one, so one more version can be proposed, and then none.
	if _, _, err := w.propose(run, "mig-2", p2); err != nil {
		t.Fatalf("after a withdrawal: %v", err)
	}
	if _, _, err := w.propose(run, "mig-3", w.plan(task("T01", "add 2+2 a third way", "src/t01.txt"), task("T02", "add 3+3", "src/t02.txt"))); !errors.Is(err, engine.ErrBudget) {
		t.Fatalf("fourth round: %v", err)
	}
	if _, _, err := w.propose(run, "withdraw-2", p1); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || starts(w, "T01") != 1 {
		t.Fatalf("phase %s, T01 starts %d", pr.Run.Phase, starts(w, "T01"))
	}
}

// A held task's open turn still reports while a version is proposed, and
// nothing more of that attempt happens: no freeze, no adoption. The preview
// stays as shown.
func TestE2EPlanMigrationProposalLetsAnOpenTurnReport(t *testing.T) {
	w := newWorld(t, 0, nil)
	pw := newPollingWorker(w.worker, map[string]int{"T01": 1000})
	w.workerPort = pw
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	pr := w.settle(run)
	old := pr.Task("T01").Attempt
	if _, _, err := w.propose(run, "mig", w.plan(task("T01", "add 2+2, said otherwise", "src/t01.txt"))); err != nil {
		t.Fatal(err)
	}
	pr, _ = w.c.Projection(ctx, run)
	shown := pr.Run.Migration.PreviewDigest
	pw.pmu.Lock()
	pw.polls["T01"] = 0
	for k := range pw.left {
		pw.left[k] = 0
	}
	pw.pmu.Unlock()
	pr = w.settle(run)
	reported := false
	for _, f := range w.factsOf(run, fact.CompletionReported) {
		reported = reported || f.AttemptID == old
	}
	if !reported || len(w.factsOf(run, fact.CandidateFrozen)) != 0 || pr.Task("T01").WaitReason != fact.WaitMigrationProposed {
		t.Fatalf("reported %v, frozen %d, T01 %+v", reported, len(w.factsOf(run, fact.CandidateFrozen)), pr.Task("T01"))
	}
	if pr.Run.Migration.PreviewDigest != shown {
		t.Fatal("the preview moved")
	}
	if err := w.approveMigration(run, "ok"); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Task("T01").Adopted.Attempt == old {
		t.Fatalf("phase %s, adopted %+v", pr.Run.Phase, pr.Task("T01").Adopted)
	}
}
