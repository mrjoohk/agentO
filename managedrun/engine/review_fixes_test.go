package engine_test

// Regression tests for the defects found by the independent review of the
// engine (rd/uf_if_coverage_review.md 5). Each one failed before its fix.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// attributionWorld: T01 and T02 pass alone, fail together (CHECK_LIMIT 100);
// T02's second attempt is small enough.
func attributionWorld(t *testing.T) (*world, string) {
	w := newWorld(t, 100, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "40+40=80\n"}))
	w.worker.scripts["T02"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		c := "10+10=20\n"
		if turn > 0 {
			c = "5+5=10\n"
		}
		return done(writes(map[string]string{"src/t02.txt": c}))(turn, req)
	}
	return w, w.start(w.plan(task("T01", "big", "src/t01.txt"), task("T02", "small", "src/t02.txt")))
}

// Finding 1: a blocked integration validation holds the run; after the owner
// fixes the tool and retries, the same version is validated again.
func TestE2EIntegrationBlockedRetry(t *testing.T) {
	w := newWorld(t, 0, nil)
	marker := filepath.Join(t.TempDir(), "tool-installed")
	integ := profile(0)
	integ.ID = "integ"
	integ.Env = append(integ.Env, "CHECK_BROKEN_UNTIL="+marker)
	w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"integ": integ})
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	p := w.plan(task("T01", "add", "src/t01.txt"))
	p.Integration.IntegrationProfileID = "integ"
	_ = os.WriteFile(marker, nil, 0o644) // the baseline runs with the tool present
	run := w.start(p)
	for i := 0; i < 50 && len(w.factsOf(run, fact.BaselineCompleted)) < 2; i++ {
		w.c.Step(ctx, run)
	}
	_ = os.Remove(marker) // then the tool breaks
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseHeld || !strings.Contains(pr.Run.HoldReason, "integration validation blocked") {
		t.Fatalf("expected a run hold, got %s %q", pr.Run.Phase, pr.Run.HoldReason)
	}
	if !contains(pr.Run.AllowedActions, fact.ActionResolveHold) {
		t.Fatalf("allowed: %v", pr.Run.AllowedActions)
	}
	_ = os.WriteFile(marker, nil, 0o644)
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "rh", RunID: run, Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after retry: %s %q", pr.Run.Phase, pr.Run.WaitReason)
	}
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "rh2", RunID: run, Decision: fact.DecisionAbandon}); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("no hold to resolve: %v", err)
	}
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// Finding 2: after a Replace, a failure is attributed to the replaced task
// (not the last item) and the manifest rolls back to the version before,
// without a test-count "integrity" failure that removes everything.
func TestE2EReplaceFailureRollsBack(t *testing.T) {
	w := newWorld(t, 60, nil)
	t01 := "10+10=20\n"
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		return done(writes(map[string]string{"src/t01.txt": t01}))(turn, req)
	}
	w.worker.scripts["T02"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		c := "10+10=20\n"
		if turn > 0 {
			c = "15+15=30\n"
		}
		return done(writes(map[string]string{"src/t02.txt": c}))(turn, req)
	}
	run := w.start(w.plan(task("T01", "one", "src/t01.txt"), task("T02", "two", "src/t02.txt")))
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	// T01 is reopened with a bug and held; T02 is reopened and replaced.
	t01 = "16+16=33\n"
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: "r1", RunID: run, TaskID: "T01", Reason: "rework"}); err != nil {
		t.Fatal(err)
	}
	if pr := w.settle(run); pr.Task("T01").State != fact.StateHeld {
		t.Fatalf("T01 %s", pr.Task("T01").State)
	}
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: "r2", RunID: run, TaskID: "T02", Reason: "rework"}); err != nil {
		t.Fatal(err)
	}
	if pr := w.settle(run); pr.Task("T02").State != fact.StateIntegrated {
		t.Fatalf("T02 %s", pr.Task("T02").State)
	}
	// T01 is fixed and replaced at position 0; with T02' the total is 64 > 60.
	t01 = "16+16=32\n"
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "h1", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	pr := w.settle(run)
	var failed []fact.ValidationPayload
	for _, f := range w.factsOf(run, fact.IntegrationValidated) {
		if pl := payload[fact.ValidationPayload](t, f); pl.Outcome == validate.Fail {
			failed = append(failed, pl)
		}
	}
	if len(failed) == 0 {
		t.Fatal("expected an integration failure")
	}
	for _, pl := range failed {
		if pl.AttributedTo != "T01" || pl.Reason == validate.ReasonIntegrity {
			t.Fatalf("failure v%d attributed to %q (%s)", pl.Version, pl.AttributedTo, pl.Reason)
		}
	}
	for _, f := range w.factsOf(run, fact.ManifestRebuilt) {
		if pl := payload[fact.IntegrationPayload](t, f); strings.HasPrefix(pl.Reason, "rolled back") &&
			(len(pl.Removed) != 0 || strings.Join(pl.Items, ",") != "T01,T02") {
			t.Fatalf("rollback must keep T01's earlier item and T02': %+v", pl)
		}
	}
	if len(routes(w, run, "T02")) != 0 {
		t.Fatalf("T02 must not be charged: %+v", routes(w, run, "T02"))
	}
	if pr.Task("T02").State != fact.StateIntegrated || pr.Task("T01").State != fact.StateHeld {
		t.Fatalf("T01 %s T02 %s", pr.Task("T01").State, pr.Task("T02").State)
	}
	if tip := pr.Run.Manifest.Tip; w.file(tip, "src/t01.txt") != "10+10=20" || w.file(tip, "src/t02.txt") != "15+15=30" {
		t.Fatal("the rolled back tip holds T01's earlier result and T02'")
	}
}

// Finding 3a: a crash between the failed integration validation and its
// attribution is finished after the restart.
func TestE2ECrashBeforeAttribution(t *testing.T) {
	w, run := attributionWorld(t)
	cf := &crashFacts{MemStore: w.facts, when: func(f fact.Fact) bool {
		pl, _ := fact.Decode[fact.RouteDecidedPayload](f)
		return f.Type == fact.RouteDecided && pl.Class == "F-INTEG"
	}}
	w.c = w.controllerWith(w.repo.Runner, cf, nil)
	if !crashOnce(func() { w.settle(run) }) {
		t.Fatal("expected a crash")
	}
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(routes(w, run, "T02")) != 1 {
		t.Fatalf("after restart: %s %q, T02 routes %d", pr.Run.Phase, pr.Run.WaitReason, len(routes(w, run, "T02")))
	}
}

// Finding 3b: a crash after the rollback moved the integration ref and
// before the rebuild fact is finished with the same commits after the
// restart, without an unknown effect.
func TestE2ECrashAfterRollbackRefMove(t *testing.T) {
	w, run := attributionWorld(t)
	w.c = w.controller(&crashRunner{Runner: w.repo.Runner, when: nthUpdateRef("refs/ao/runs/"+run+"/integration", 3)})
	if !crashOnce(func() { w.settle(run) }) {
		t.Fatal("expected a crash")
	}
	if n := len(w.factsOf(run, fact.ManifestRebuilt)); n != 0 {
		t.Fatalf("the crash must precede the rebuild fact (%d)", n)
	}
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(pr.Run.UnknownEffects) != 0 {
		t.Fatalf("after restart: %s %q unknown %v", pr.Run.Phase, pr.Run.WaitReason, pr.Run.UnknownEffects)
	}
	if n := len(routes(w, run, "T02")); n != 1 {
		t.Fatalf("T02 routed %d times", n)
	}
}

// Finding 4: a crash after the snapshot ref was written: the candidate fact
// names the commit the ref holds, which survives gc.
func TestE2ECrashAfterSnapshotRef(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	w.c = w.controller(&crashRunner{Runner: w.repo.Runner, when: afterUpdateRef("/snapshots/")})
	if !crashOnce(func() { w.settle(run) }) {
		t.Fatal("expected a crash")
	}
	w.c = w.controller(w.repo.Runner)
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %q", pr.Run.Phase, pr.Run.WaitReason)
	}
	cf := payload[fact.CandidateFrozenPayload](t, w.factsOf(run, fact.CandidateFrozen)[0])
	if got := w.repo.Git("rev-parse", cf.Ref); got != cf.Commit {
		t.Fatalf("ref %s holds %s, fact says %s", cf.Ref, got, cf.Commit)
	}
	_ = os.RemoveAll(w.dataDir)
	w.repo.Git("worktree", "prune")
	w.repo.Git("gc", "-q", "--prune=now")
	if _, err := w.repo.Runner.Run(ctx, gitx.Cmd{Dir: w.repo.Dir, Args: []string{"cat-file", "-t", cf.Commit}}); err != nil {
		t.Fatalf("snapshot lost after gc: %v", err)
	}
}

// Finding 5: ResolveEffect records the verdict before it updates the effect
// store, so a failed append leaves the effect unknown and a retry works.
func TestE2EResolveEffectRetry(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	ref := "refs/ao/runs/" + run + "/integration"
	w.c = w.controller(&crashRunner{Runner: w.repo.Runner, when: afterUpdateRef(ref)})
	if !crashOnce(func() { w.settle(run) }) {
		t.Fatal("expected a crash")
	}
	w.repo.Git("update-ref", ref, w.base) // someone moved it meanwhile
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseRecovering || len(pr.Run.UnknownEffects) != 1 {
		t.Fatalf("expected recovering: %s %v", pr.Run.Phase, pr.Run.UnknownEffects)
	}
	id := pr.Run.UnknownEffects[0]
	ff := &failFacts{MemStore: w.facts, when: func(f fact.Fact) bool { return f.Type == fact.EffectResolved }}
	w.c = w.controllerWith(w.repo.Runner, ff, nil)
	cmd := engine.ResolveEffectCmd{ID: "re1", RunID: run, EffectID: id, Status: "not_done"}
	if _, err := w.c.ResolveEffect(ctx, "owner", cmd); err == nil {
		t.Fatal("the injected append failure must surface")
	}
	if rec, _ := w.effects.Get(ctx, id); rec.Status != effect.Unknown {
		t.Fatalf("store changed before the fact: %s", rec.Status)
	}
	if _, err := w.c.ResolveEffect(ctx, "owner", cmd); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if pr, _ = w.c.Projection(ctx, run); pr.Run.Phase == fact.PhaseRecovering {
		t.Fatal("the run must leave recovering")
	}
}

// Finding 6: a command retried after a partial failure records each fact
// once.
func TestE2EGrantBudgetRetryGrantsOnce(t *testing.T) {
	w := newWorld(t, 0, nil)
	rounds := []string{"2+2=5\n", "2+2=4\n3+3=7\n", "2+2=4\n3+3=6\n4+4=9\n", "2+2=4\n3+3=6\n4+4=8\n"}
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		return done(writes(map[string]string{"src/t01.txt": rounds[turn%len(rounds)]}))(turn, req)
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	if tv := pr.Task("T01"); tv.State != fact.StateHeld || tv.HoldReason != "repair budget exhausted" {
		t.Fatalf("T01: %+v", tv)
	}
	ff := &failFacts{MemStore: w.facts, when: func(f fact.Fact) bool { return f.Type == fact.HoldResolved }}
	w.c = w.controllerWith(w.repo.Runner, ff, nil)
	cmd := engine.GrantBudgetCmd{ID: "g1", RunID: run, TaskID: "T01", Bucket: budget.Repair, Delta: 1, PlanDigest: pr.Run.PlanDigest}
	if _, err := w.c.GrantBudget(ctx, "owner", cmd); err == nil {
		t.Fatal("the injected failure must surface")
	}
	if _, err := w.c.GrantBudget(ctx, "owner", cmd); err != nil {
		t.Fatal(err)
	}
	if n := len(w.factsOf(run, fact.BudgetGranted)); n != 1 {
		t.Fatalf("one command made %d grants", n)
	}
	if n := len(w.factsOf(run, fact.HoldResolved)); n != 1 {
		t.Fatalf("hold resolved %d times", n)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("the granted round finishes the task: %s %q", pr.Run.Phase, pr.Run.WaitReason)
	}
}

// Finding 6 (clarification): a stale answer records nothing.
func TestAnswerClarificationStaleRecordsNothing(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			return engine.WorkerOutcome{Status: fact.ReportNeedsInput, Summary: "which sum?", RulesDigest: rulesDigest, DurationMS: 1000}
		}
		return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if tv.State != fact.StateWaitingInput {
		t.Fatalf("T01 %s", tv.State)
	}
	if _, err := w.c.AnswerClarification(ctx, "owner", engine.AnswerClarificationCmd{ID: "a0", RunID: run, TaskID: "T01",
		ExpectedSeq: tv.LastSeq - 1, Answer: "2+2"}); !errors.Is(err, engine.ErrStalePrecondition) {
		t.Fatalf("stale answer: %v", err)
	}
	if n := len(w.factsOf(run, fact.RequestRevised)); n != 0 {
		t.Fatalf("a refused answer revised the request %d times", n)
	}
	if _, err := w.c.AnswerClarification(ctx, "owner", engine.AnswerClarificationCmd{ID: "a1", RunID: run, TaskID: "T01",
		ExpectedSeq: tv.LastSeq, Answer: "2+2"}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || !strings.Contains(w.worker.sends("T01")[1].Instruction, "clarification: 2+2") {
		t.Fatalf("after answer: %s", pr.Run.Phase)
	}
}

// Finding 7: an abandoned task no longer blocks the run; a task depending
// on it is abandoned too; the package says what is not delivered; the task
// can be reopened.
func TestE2EAbandonFinishesRun(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "2+2=5\n"}))
	w.worker.scripts["T03"] = done(writes(map[string]string{"src/t03.txt": "3+3=6\n"}))
	t3 := task("T03", "after two", "src/t03.txt")
	t3.DependsOn = []plan.Dependency{{Task: "T02", Kind: plan.DepOrder}}
	run := w.start(w.plan(task("T01", "ok", "src/t01.txt"), task("T02", "bad", "src/t02.txt"), t3))
	pr := w.settle(run)
	if pr.Task("T02").State != fact.StateHeld {
		t.Fatalf("T02 %s", pr.Task("T02").State)
	}
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "ab", RunID: run, TaskID: "T02", Decision: fact.DecisionAbandon}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after abandon: %s %q", pr.Run.Phase, pr.Run.WaitReason)
	}
	if tv := pr.Task("T03"); tv.State != fact.StateCancelled || tv.WaitReason != "dependency abandoned: T02" {
		t.Fatalf("T03: %+v", tv)
	}
	var pkg struct {
		Risk struct {
			Abandoned []string `json:"abandoned_tasks"`
		} `json:"risk"`
	}
	_ = jsonUnmarshal(payload[fact.FinalPackageBuiltPayload](t, w.factsOf(run, fact.FinalPackageBuilt)[0]).Package, &pkg)
	if got := strings.Join(pkg.Risk.Abandoned, " | "); !strings.Contains(got, "T02 (REQ-02)") || !strings.Contains(got, "T03 (REQ-03)") {
		t.Fatalf("package must list the abandoned tasks: %q", got)
	}
	if !contains(pr.Task("T02").AllowedActions, fact.ActionReopenTask) {
		t.Fatalf("an abandoned task can be reopened: %v", pr.Task("T02").AllowedActions)
	}
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "2+2=4\n"}))
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: "re", RunID: run, TaskID: "T02", Reason: "try again"}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Task("T03").State != fact.StateIntegrated {
		t.Fatalf("after reopen: %s, T03 %s", pr.Run.Phase, pr.Task("T03").State)
	}
}

// Finding 8: a quota signal whose reset time is already past does not loop.
func TestE2EQuotaPastResetDoesNotLoop(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		past := w.clock().Add(-time.Minute)
		return engine.WorkerOutcome{Status: fact.ReportBlocked, Signal: "quota", ResetAt: &past}
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr, err := w.c.RunUntilQuiescent(ctx, run, 300)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(w.worker.sends("T01")); n != 1 || pr.Task("T01").HoldReason != fact.ActWaitQuota {
		t.Fatalf("%d sends, T01 %+v", n, pr.Task("T01"))
	}
}

// Finding 9: a permanent error in a transition becomes a task hold with
// the error; restarting the attempt recovers.
func TestE2EStepErrorHoldsTask(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		out := done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
		if turn == 0 {
			_ = os.RemoveAll(req.Workspace) // someone deleted the work tree
		}
		return out
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if tv.State != fact.StateHeld || !strings.Contains(tv.HoldReason, "failed") || tv.HoldClass != "F-INFRA" {
		t.Fatalf("T01: %+v", tv)
	}
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "rs", RunID: run, TaskID: "T01", Decision: fact.DecisionRestart}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Task("T01").AttemptN != 2 {
		t.Fatalf("after restart: %s, attempt %d", pr.Run.Phase, pr.Task("T01").AttemptN)
	}
}

// Finding 10: reopen is not offered or accepted once the run is applying,
// applied or cancelled.
func TestReopenRefusedAfterApproveOrCancel(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	if !contains(pr.Task("T01").AllowedActions, fact.ActionReopenTask) {
		t.Fatalf("reopen offered before apply approval: %v", pr.Task("T01").AllowedActions)
	}
	if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "c", RunID: run}); err != nil {
		t.Fatal(err)
	}
	pr, _ = w.c.Projection(ctx, run)
	if contains(pr.Task("T01").AllowedActions, fact.ActionReopenTask) {
		t.Fatalf("reopen offered on a cancelled run: %v", pr.Task("T01").AllowedActions)
	}
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: "r", RunID: run, TaskID: "T01"}); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("reopen on a cancelled run: %v", err)
	}
}

// CreateRun with an explicit run ID completes a creation that stopped
// between its two facts, and repeats are idempotent.
func TestCreateRunIdempotent(t *testing.T) {
	w := newWorld(t, 0, nil)
	p := w.plan(task("T01", "add", "src/t01.txt"))
	raw := mustMarshal(t, p)
	ff := &failFacts{MemStore: w.facts, when: func(f fact.Fact) bool { return f.Type == fact.PlanProposed }}
	w.c = w.controllerWith(w.repo.Runner, ff, nil)
	in := engine.CreateRunInput{RunID: "run-x", ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)}
	if _, _, err := w.c.CreateRun(ctx, "owner", in); err == nil {
		t.Fatal("the injected failure must surface")
	}
	run, rep, err := w.c.CreateRun(ctx, "owner", in)
	if err != nil || run != "run-x" || !rep.Approvable() {
		t.Fatalf("resume: %v %s %+v", err, run, rep.Errors)
	}
	if _, rep2, err := w.c.CreateRun(ctx, "owner", in); err != nil || !rep2.Approvable() || len(w.factsOf(run, fact.PlanProposed)) != 1 {
		t.Fatalf("repeat: %v, %d plans", err, len(w.factsOf(run, fact.PlanProposed)))
	}
	other := *p
	other.Tasks = append([]plan.Task{}, p.Tasks...)
	other.Tasks[0].Goal = "something else"
	in.Plan = mustMarshal(t, &other)
	if _, _, err := w.c.CreateRun(ctx, "owner", in); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("another plan under the same id: %v", err)
	}
	in.RunID = "bad id"
	if _, _, err := w.c.CreateRun(ctx, "owner", in); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("unsafe run id: %v", err)
	}
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
