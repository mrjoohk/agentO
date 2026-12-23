package engine_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// gate is a validation profile whose check runs as long as the test wants:
// it waits until the gate is open, and every check that started is counted.
type gate struct {
	t       *testing.T
	file    string
	log     string
	profile validate.Profile
}

func newGate(t *testing.T) *gate {
	t.Helper()
	dir := t.TempDir()
	g := &gate{t: t, file: filepath.Join(dir, "open"), log: filepath.Join(dir, "started.log"), profile: profile(0)}
	g.profile.Env = append(append([]string{}, g.profile.Env...), "CHECK_WAIT_FOR="+g.file, "CHECK_STARTED_LOG="+g.log)
	return g
}

func (g *gate) open() {
	g.t.Helper()
	if err := os.WriteFile(g.file, nil, 0o644); err != nil {
		g.t.Fatal(err)
	}
}

func (g *gate) shut() {
	g.t.Helper()
	if err := os.Remove(g.file); err != nil {
		g.t.Fatal(err)
	}
}

// started is the number of checks that started so far.
func (g *gate) started() int {
	b, _ := os.ReadFile(g.log)
	return strings.Count(string(b), "started")
}

// asyncWorld is a world whose validations run in the background.
func asyncWorld(t *testing.T, p validate.Profile) *world {
	t.Helper()
	w := newWorld(t, 0, nil)
	w.async = true
	w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"native": p})
	return w
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// within fails the test when fn has not returned in time: something waited
// for a check that the test keeps running.
func within(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { fn(); close(done) }()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		t.Fatalf("%s waited for the running check", what)
	}
}

// steps takes the run's steps until none makes progress, without waiting for
// a validation in the background.
func (w *world) steps(run string) fact.Projection {
	w.t.Helper()
	var pr fact.Projection
	within(w.t, "the step", func() {
		var err error
		if pr, err = w.c.RunUntilQuiescent(ctx, run, 400); err != nil {
			w.t.Errorf("run: %v (phase %s)", err, pr.Run.Phase)
		}
	})
	return pr
}

// With validations in the background a step does not wait for the checks:
// it ends, the controller answers a command while the checks run, and the
// result is taken by a later step. Nothing of the plan starts before the
// baseline is there, as with validations inside the step.
func TestAsyncChecksLeaveTheControllerFree(t *testing.T) {
	g := newGate(t)
	w := asyncWorld(t, g.profile)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "3+3=6\n"}))
	run, _ := w.create(w.plan(task("T01", "add", "src/t01.txt")))

	pr := w.steps(run)
	eventually(t, "the baseline check starts", func() bool { return g.started() == 1 })
	if !w.c.ChecksRunning(run) || len(w.factsOf(run, fact.BaselineCompleted)) != 0 {
		t.Fatalf("running %v, baselines %d", w.c.ChecksRunning(run), len(w.factsOf(run, fact.BaselineCompleted)))
	}
	// The running baseline is listed: a validation of the run, no task.
	if acts := w.c.Activities(run); len(acts) != 1 || acts[0].Kind != validate.KindBaseline || acts[0].TaskID != "" || acts[0].Started.IsZero() {
		t.Fatalf("activities while the baseline runs: %+v", acts)
	}
	// A command of the same run while its check runs.
	within(t, "the command", func() {
		if _, err := w.c.ApprovePlan(ctx, "owner", approveCmd("approve", run, pr.Run)); err != nil {
			t.Errorf("approve: %v", err)
		}
	})
	// Approved, but the baseline is not there yet: no task is started.
	pr = w.steps(run)
	if n, h := len(w.factsOf(run, fact.DispatchReserved)), len(w.factsOf(run, fact.HoldRaised)); n != 0 || h != 0 {
		t.Fatalf("before the baseline: %d reserved, %d holds (%s)", n, h, pr.Run.Phase)
	}

	g.open()
	pr = w.settle(run)
	base, reserved := w.factsOf(run, fact.BaselineCompleted), w.factsOf(run, fact.DispatchReserved)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(base) != 1 || len(reserved) != 1 || base[0].Seq > reserved[0].Seq {
		t.Fatalf("run %s %s, baselines %d, reserved %d", pr.Run.Phase, pr.Run.WaitReason, len(base), len(reserved))
	}
	if w.c.ChecksRunning(run) || len(w.c.Activities(run)) != 0 {
		t.Fatalf("after the run settled: running %v, activities %+v", w.c.ChecksRunning(run), w.c.Activities(run))
	}
}

// By default a run has one running validation at a time
// (Deps.RunValidations): the second task's candidate waits for the first's.
func TestAsyncChecksOneAtATimeInARun(t *testing.T) {
	g := newGate(t)
	host := &fakeGate{}
	w := newWorld(t, 0, nil)
	w.async, w.host, w.runValidations = true, host, 1
	w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"native": g.profile})
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "3+3=6\n"}))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "4+4=8\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt"), task("T02", "add", "src/t02.txt")))

	// The baseline runs with the gate open; the candidates find it shut.
	g.open()
	w.steps(run)
	if err := w.c.WaitChecks(ctx, run); err != nil {
		t.Fatal(err)
	}
	g.shut()
	var pr fact.Projection
	eventually(t, "both candidates wait for their validation", func() bool {
		pr = w.steps(run)
		t1, t2 := pr.Task("T01"), pr.Task("T02")
		return t1 != nil && t2 != nil && t1.State == fact.StateValidating && t2.State == fact.StateValidating && g.started() == 2
	})
	// More steps do not start the second candidate's checks.
	for i := 0; i < 5; i++ {
		w.steps(run)
		time.Sleep(50 * time.Millisecond)
	}
	host.mu.Lock()
	open := host.open
	host.mu.Unlock()
	if g.started() != 2 || open != 1 || len(host.of(engine.WorkValidation)) != 2 {
		t.Fatalf("checks started %d (baseline + one candidate), slots held %d, validations admitted %d",
			g.started(), open, len(host.of(engine.WorkValidation)))
	}
	// Both tasks are validating, but only the candidate that runs is listed:
	// the other waits for its turn.
	if acts := w.c.Activities(run); len(acts) != 1 || acts[0].Kind != validate.KindCandidate || (acts[0].TaskID != "T01" && acts[0].TaskID != "T02") {
		t.Fatalf("activities while one candidate runs: %+v", acts)
	}

	g.open()
	pr = w.settle(run)
	host.mu.Lock()
	open = host.open
	host.mu.Unlock()
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.ValidationCompleted)) != 2 || open != 0 {
		t.Fatalf("run %s %s, candidate validations %d, slots held %d", pr.Run.Phase, pr.Run.WaitReason,
			len(w.factsOf(run, fact.ValidationCompleted)), open)
	}
}

// The checks of a run that is cancelled are stopped at once: they do not
// run out, and their result is recorded nowhere.
func TestAsyncCheckOfACancelledRunIsStopped(t *testing.T) {
	g := newGate(t)
	w := asyncWorld(t, g.profile)
	run, _ := w.create(w.plan(task("T01", "add", "src/t01.txt")))
	w.steps(run)
	eventually(t, "the baseline check starts", func() bool { return g.started() == 1 })

	within(t, "the cancel", func() {
		if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "cancel", RunID: run, Reason: "not needed"}); err != nil {
			t.Errorf("cancel: %v", err)
		}
	})
	// A check that is being stopped is not listed, also before it has ended.
	if acts := w.c.Activities(run); len(acts) != 0 {
		t.Fatalf("activities after the cancel: %+v", acts)
	}
	// The gate stays shut: the check ends because it was stopped.
	wctx, stop := context.WithTimeout(ctx, 60*time.Second)
	defer stop()
	if err := w.c.WaitChecks(wctx, run); err != nil {
		t.Fatalf("the check of the cancelled run was not stopped: %v", err)
	}
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseCancelled || len(w.factsOf(run, fact.BaselineCompleted)) != 0 || w.c.ChecksRunning(run) || g.started() != 1 {
		t.Fatalf("run %s, baselines %d, running %v, checks started %d", pr.Run.Phase, len(w.factsOf(run, fact.BaselineCompleted)),
			w.c.ChecksRunning(run), g.started())
	}
	// What the stopped validation had on disk is gone with it.
	if es, _ := os.ReadDir(filepath.Join(w.dataDir, "validation", "ws")); len(es) != 0 {
		t.Fatalf("validation work trees left: %d", len(es))
	}
}

// A validation the run's state does not ask for any more is stopped by the
// next step, so the one that is asked for does not wait until the old
// checks have run out: here the plan is proposed again for another base
// while the baseline of the old base runs.
func TestAsyncCheckNobodyAsksForIsStopped(t *testing.T) {
	g := newGate(t)
	w := asyncWorld(t, g.profile)
	p := w.plan(task("T01", "add", "src/t01.txt"))
	run, _ := w.create(p)
	w.steps(run)
	eventually(t, "the baseline check of the old base starts", func() bool { return g.started() == 1 })

	w.repo.Write("src/owner.txt", "2+2=4\n")
	head := w.repo.Commit("owner commit")
	p.Base.ExpectedTargetSHA = head
	raw, _ := json.Marshal(p)
	if _, rep, err := w.c.ProposePlan(ctx, "owner", engine.ProposePlanCmd{ID: "again", RunID: run, Plan: raw, Requirements: reqIDs(p)}); err != nil || !rep.Approvable() {
		t.Fatalf("propose: %v %+v", err, rep.Errors)
	}
	// The gate stays shut: the old baseline can end only by being stopped.
	eventually(t, "the baseline check of the new base starts", func() bool {
		w.steps(run)
		return g.started() == 2
	})
	g.open()
	w.settle(run)
	base := w.factsOf(run, fact.BaselineCompleted)
	if len(base) != 1 || payload[fact.ValidationPayload](t, base[0]).Commit != head {
		t.Fatalf("baselines: %d (want the one of the new base)", len(base))
	}
}

// When the host stops (the context of its steps ends), the checks are
// stopped. A stopped validation is no verdict and no failure: nothing is
// recorded, and the validation runs again after the next start.
func TestAsyncCheckStoppedWithTheHostRunsAgain(t *testing.T) {
	g := newGate(t)
	w := asyncWorld(t, g.profile)
	run, _ := w.create(w.plan(task("T01", "add", "src/t01.txt")))
	hctx, stopHost := context.WithCancel(ctx)
	within(t, "the step", func() {
		if _, err := w.c.RunUntilQuiescent(hctx, run, 50); err != nil {
			t.Errorf("run: %v", err)
		}
	})
	eventually(t, "the baseline check starts", func() bool { return g.started() == 1 })

	stopHost()
	dctx, stop := context.WithTimeout(ctx, 60*time.Second)
	defer stop()
	if err := w.c.Drain(dctx); err != nil {
		t.Fatalf("the checks were not stopped with the host: %v", err)
	}
	if n := len(w.factsOf(run, fact.BaselineCompleted)) + len(w.factsOf(run, fact.HoldRaised)); n != 0 {
		t.Fatalf("a stopped validation left %d facts", n)
	}

	g.open()
	pr := w.settle(run)
	if len(w.factsOf(run, fact.BaselineCompleted)) != 1 || len(w.factsOf(run, fact.HoldRaised)) != 0 || g.started() != 2 {
		t.Fatalf("after the next start: %s, baselines %d, holds %d, checks started %d", pr.Run.Phase,
			len(w.factsOf(run, fact.BaselineCompleted)), len(w.factsOf(run, fact.HoldRaised)), g.started())
	}
}

// The same plan reaches the same end with validations in the background as
// with validations inside the step: the same facts (by kind) and the same
// final tree. The host is told about the start and the end of every
// background validation; at the start the validation is already listed. A
// validation answered by an earlier pass runs nothing: the host is not told
// of it (F34).
func TestAsyncChecksReachTheSameEnd(t *testing.T) {
	var started, unlisted, reused int
	end := func(async bool) (map[fact.Type]int, string, int) {
		w := newWorld(t, 0, nil)
		ended := make(chan string, 64)
		started, unlisted, reused = 0, 0, 0
		w.async, w.checksDone = async, func(run string) { ended <- run }
		w.checksStarted = func(run string) {
			// Called with the controller's lock held: Activities does not take it.
			started++
			if len(w.c.Activities(run)) == 0 {
				unlisted++
			}
		}
		w.c = w.controller(w.repo.Runner)
		w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "3+3=6\n"}))
		w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "4+4=8\n"}))
		run := w.start(w.plan(task("T01", "add", "src/t01.txt"), task("T02", "add", "src/t02.txt")))
		pr := w.settle(run)
		if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.FinalPackage == nil {
			t.Fatalf("async %v: run %s %s", async, pr.Run.Phase, pr.Run.WaitReason)
		}
		kinds := map[fact.Type]int{}
		fs, _ := w.facts.List(ctx, run, 0)
		for _, f := range fs {
			kinds[f.Type]++
			if f.Type == fact.IntegrationValidated || f.Type == fact.ValidationCompleted {
				if pl, err := fact.Decode[fact.ValidationPayload](f); err == nil && pl.ReusedFrom != "" {
					reused++
				}
			}
		}
		return kinds, pr.Run.FinalPackage.Tree, len(ended)
	}
	inline, tree, told := end(false)
	if asyncSuite {
		t.Skip("the whole package runs with validations in the background")
	}
	if told != 0 || started != 0 {
		t.Fatalf("validations inside the step told the host of %d starts and %d ends", started, told)
	}
	background, btree, told := end(true)
	if tree == "" || tree != btree {
		t.Fatalf("final tree %q inside the step, %q in the background", tree, btree)
	}
	for k, n := range inline {
		if background[k] != n {
			t.Errorf("%s: %d inside the step, %d in the background", k, n, background[k])
		}
	}
	if len(background) != len(inline) {
		t.Errorf("kinds of facts: %d inside the step, %d in the background", len(inline), len(background))
	}
	validations := background[fact.BaselineCompleted] + background[fact.ValidationCompleted] + background[fact.IntegrationValidated]
	if ran := validations - reused; reused == 0 || ran == 0 || told != ran || started != ran || unlisted != 0 {
		t.Fatalf("the host was told of %d starts (%d not listed) and %d ends for %d validations, %d reused", started, unlisted, told, validations, reused)
	}
}
