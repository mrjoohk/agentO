package engine_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

// stoppingWorkspaces is the default work tree port, except that the first
// Create is cut off the way a stopping daemon cuts it off: the context ends
// and the call returns its error without having made anything.
type stoppingWorkspaces struct {
	engine.GitWorkspaces
	mu    sync.Mutex
	stop  context.CancelFunc
	calls int
}

func (s *stoppingWorkspaces) Create(ctx context.Context, spec engine.WorkspaceSpec) (engine.WorkspaceInfo, error) {
	s.mu.Lock()
	s.calls++
	first := s.calls == 1
	s.mu.Unlock()
	if first {
		s.stop()
		return engine.WorkspaceInfo{}, ctx.Err()
	}
	return s.GitWorkspaces.Create(ctx, spec)
}

// stoppingWorker cuts off the first Send the same way.
type stoppingWorker struct {
	*fakeWorker
	mu    sync.Mutex
	stop  context.CancelFunc
	calls int
}

func (s *stoppingWorker) Send(ctx context.Context, req engine.WorkerRequest) error {
	s.mu.Lock()
	s.calls++
	first := s.calls == 1
	s.mu.Unlock()
	if first {
		s.stop()
		return ctx.Err()
	}
	return s.fakeWorker.Send(ctx, req)
}

// stepUntilStopped steps the run with a context that the port ends, and
// returns when a Step reports the cancellation.
func stepUntilStopped(t *testing.T, w *world, stopCtx context.Context, run string) {
	t.Helper()
	for i := 0; i < 100; i++ {
		progressed, err := w.c.Step(stopCtx, run)
		// The Step that was cut off returns the cancellation, sometimes
		// wrapped as text by the layer that saw it.
		if err != nil && (errors.Is(err, context.Canceled) || stopCtx.Err() != nil) {
			return
		}
		if err != nil {
			t.Fatalf("step: %v", err)
		}
		if !progressed {
			break
		}
	}
	t.Fatal("the daemon was never stopped in the middle of the effect")
}

// A daemon that stops while a work tree is being made does not leave the
// task held: what the cut-off git returned says nothing about the task. The
// next life of the daemon makes the work tree and the run goes on by
// itself. (Found by the restart test of the host gate, 2026-11-19: the task
// was held with "work tree could not be created" and waited for the owner.)
func TestE2EStoppingWhileTheWorkTreeIsMadeIsNotAHold(t *testing.T) {
	w := newWorld(t, 0, nil)
	stopCtx, stop := context.WithCancel(ctx)
	defer stop()
	ws := &stoppingWorkspaces{GitWorkspaces: engine.GitWorkspaces{Git: w.repo.Runner, Repo: w.repo.Dir, Root: filepath.Join(w.dataDir, "worktrees")}, stop: stop}
	w.workspaces = ws
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))

	stepUntilStopped(t, w, stopCtx, run)
	pr, _ := w.c.Projection(ctx, run)
	if n := len(w.factsOf(run, fact.HoldRaised)); n != 0 || pr.Task("T01").State == fact.StateHeld {
		t.Fatalf("the stop left %d holds, task %s (%s)", n, pr.Task("T01").State, pr.Task("T01").HoldReason)
	}

	// The daemon starts again: a new controller over the same stores.
	w.c = w.controller(w.repo.Runner)
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.HoldRaised)) != 0 || ws.calls != 2 || len(w.worker.sends("T01")) != 1 {
		t.Fatalf("after the restart: %s %s, holds %d, creates %d, sends %d", pr.Run.Phase, pr.Run.WaitReason,
			len(w.factsOf(run, fact.HoldRaised)), ws.calls, len(w.worker.sends("T01")))
	}
}

// The same for a session start that the stop cut off.
func TestE2EStoppingWhileTheWorkerStartsIsNotAHold(t *testing.T) {
	w := newWorld(t, 0, nil)
	stopCtx, stop := context.WithCancel(ctx)
	defer stop()
	sw := &stoppingWorker{fakeWorker: w.worker, stop: stop}
	w.workerPort = sw
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))

	stepUntilStopped(t, w, stopCtx, run)
	pr, _ := w.c.Projection(ctx, run)
	if n := len(w.factsOf(run, fact.HoldRaised)); n != 0 || pr.Task("T01").State == fact.StateHeld {
		t.Fatalf("the stop left %d holds, task %s (%s)", n, pr.Task("T01").State, pr.Task("T01").HoldReason)
	}
	w.c = w.controller(w.repo.Runner)
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.HoldRaised)) != 0 || len(w.worker.sends("T01")) != 1 {
		t.Fatalf("after the restart: %s %s, holds %d, sends %d", pr.Run.Phase, pr.Run.WaitReason,
			len(w.factsOf(run, fact.HoldRaised)), len(w.worker.sends("T01")))
	}
}

// A reviewer that the stop cut off has not reviewed: no review is recorded,
// and the candidate gets its review, a first one, after the restart. A
// reviewer that fails while the daemon runs is a review that cannot be used
// (reviewed once more, CL-88).
func TestE2EStoppingWhileTheReviewerRunsIsNotAReview(t *testing.T) {
	w := newWorld(t, 0, nil)
	stopCtx, stop := context.WithCancel(ctx)
	defer stop()
	w.reviewer.fail = func(n int) error {
		if n == 0 {
			stop()
			return context.Canceled
		}
		return nil
	}
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	stepUntilStopped(t, w, stopCtx, run)
	if n := len(w.factsOf(run, fact.ReviewCompleted)) + len(w.factsOf(run, fact.HoldRaised)) + len(routes(w, run, "T01")); n != 0 {
		t.Fatalf("the stop left %d review, hold or route facts", n)
	}
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	rc := w.factsOf(run, fact.ReviewCompleted)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(rc) != 1 || !payload[fact.ReviewCompletedPayload](t, rc[0]).Valid ||
		len(routes(w, run, "T01")) != 0 || len(w.reviewer.calls) != 2 {
		t.Fatalf("after the restart: %s %s, %d reviews, routes %+v, reviewer calls %d", pr.Run.Phase, pr.Run.WaitReason, len(rc), routes(w, run, "T01"), len(w.reviewer.calls))
	}

	// While the daemon runs, a failing reviewer is a void review.
	w2 := newWorld(t, 0, nil)
	w2.reviewer.fail = func(n int) error {
		if n == 0 {
			return errors.New("reviewer timed out")
		}
		return nil
	}
	w2.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run2 := w2.start(w2.plan(task("T01", "add", "src/t01.txt")))
	pr2 := w2.settle(run2)
	rs := routes(w2, run2, "T01")
	if pr2.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w2.factsOf(run2, fact.ReviewCompleted)) != 2 || len(rs) != 1 || rs[0].Class != "F-REVIEW-VOID" {
		t.Fatalf("a failing reviewer: %s, routes %+v", pr2.Run.Phase, rs)
	}
}

// A work tree that cannot be made while the daemon is not stopping is still
// a hold for the owner.
func TestE2EWorkTreeFailureIsStillAHold(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.workspaces = failingWorkspaces{engine.GitWorkspaces{Git: w.repo.Runner, Repo: w.repo.Dir, Root: filepath.Join(w.dataDir, "worktrees")}}
	w.c = w.controller(w.repo.Runner)
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	if tv := pr.Task("T01"); tv.State != fact.StateHeld || tv.HoldReason != "work tree could not be created" {
		t.Fatalf("T01: %s %q", tv.State, tv.HoldReason)
	}
}

type failingWorkspaces struct{ engine.GitWorkspaces }

func (failingWorkspaces) Create(context.Context, engine.WorkspaceSpec) (engine.WorkspaceInfo, error) {
	return engine.WorkspaceInfo{}, errors.New("disk full")
}

// stoppingGit is a git runner that cuts off the first command matching when
// the way a stopping daemon does: the context ends and the command returns
// its error without having run.
type stoppingGit struct {
	gitx.Runner
	mu    sync.Mutex
	stop  context.CancelFunc
	when  func(args []string) bool
	fired bool
}

func (s *stoppingGit) Run(ctx context.Context, cmd gitx.Cmd) (gitx.Result, error) {
	s.mu.Lock()
	first := !s.fired && s.when(cmd.Args)
	if first {
		s.fired = true
	}
	s.mu.Unlock()
	if first {
		s.stop()
		return gitx.Result{}, ctx.Err()
	}
	return s.Runner.Run(ctx, cmd)
}

// A daemon that stops in the middle of a validation, of the integration of
// an adopted task or of the final validation leaves no hold and no failed
// validation behind: the next life of the daemon does the step and the run
// ends where it would have.
func TestE2EStoppingDuringValidationAndIntegrationIsNotAHold(t *testing.T) {
	has := func(args []string, words ...string) bool {
		line := strings.Join(args, " ")
		for _, w := range words {
			if !strings.Contains(line, w) {
				return false
			}
		}
		return true
	}
	for name, when := range map[string]func([]string) bool{
		// The work tree of a validation run is being made.
		"validation": func(a []string) bool { return has(a, "worktree", "add", "validation") },
		// The squash commit of the integration is being written.
		"integration commit": func(a []string) bool { return len(a) > 0 && a[0] == "commit-tree" },
		// A ref of the run is being written (the first one: the candidate's snapshot).
		"ref update": func(a []string) bool { return len(a) > 0 && a[0] == "update-ref" },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, 0, nil)
			stopCtx, stop := context.WithCancel(ctx)
			defer stop()
			sg := &stoppingGit{Runner: w.repo.Runner, stop: stop, when: when}
			w.c = w.controller(sg)
			w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
			run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
			stepUntilStopped(t, w, stopCtx, run)
			if !sg.fired {
				t.Fatal("the step that was to be cut off never ran")
			}
			pr, _ := w.c.Projection(ctx, run)
			for _, f := range w.factsOf(run, fact.HoldRaised) {
				t.Fatalf("the stop left a hold: %s", payload[fact.HoldRaisedPayload](t, f).Reason)
			}
			if n := len(routes(w, run, "T01")); n != 0 || pr.Run.Phase == fact.PhaseHeld || pr.Run.Phase == fact.PhaseRecovering || len(w.factsOf(run, fact.EffectResolved)) != 0 {
				t.Fatalf("the stop routed the task (%d routes), held the run or left an effect verdict (%s, %d verdicts)", n, pr.Run.Phase, len(w.factsOf(run, fact.EffectResolved)))
			}
			for _, typ := range []fact.Type{fact.BaselineCompleted, fact.ValidationCompleted, fact.IntegrationValidated} {
				for _, f := range w.factsOf(run, typ) {
					if v := payload[fact.ValidationPayload](t, f); v.Outcome != "pass" {
						t.Fatalf("the stop left a %s with outcome %s (%s)", typ, v.Outcome, v.Reason)
					}
				}
			}
			w.c = w.controller(w.repo.Runner)
			pr = w.settle(run)
			if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.HoldRaised)) != 0 || len(w.worker.sends("T01")) != 1 {
				t.Fatalf("after the restart: %s %s, holds %d, worker turns %d", pr.Run.Phase, pr.Run.WaitReason,
					len(w.factsOf(run, fact.HoldRaised)), len(w.worker.sends("T01")))
			}
		})
	}
}

// The same for an apply: a fast-forward that the stop cut off is neither a
// failed apply nor an effect the owner has to judge. The next life of the
// daemon looks at the target, applies if it was not done, and verifies.
func TestE2EStoppingDuringTheApplyIsNeitherAFailureNorAVerdict(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	tip := pr.Run.Manifest.Tip
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	stopCtx, stop := context.WithCancel(ctx)
	defer stop()
	sg := &stoppingGit{Runner: w.repo.Runner, stop: stop, when: func(a []string) bool { return len(a) > 0 && a[0] == "merge" }}
	w.c = w.controller(sg)
	stepUntilStopped(t, w, stopCtx, run)
	pr, _ = w.c.Projection(ctx, run)
	if n := len(w.factsOf(run, fact.ApplyFailed)) + len(w.factsOf(run, fact.EffectResolved)) + len(w.factsOf(run, fact.ApplyCompleted)); n != 0 || pr.Run.Phase == fact.PhaseRecovering || w.repo.Head() != w.base {
		t.Fatalf("the stop left %d apply or verdict facts, phase %s, head %s", n, pr.Run.Phase, w.repo.Head())
	}
	w.c = w.controller(w.repo.Runner)
	pr = w.settle(run)
	pl, res := applyResult(t, w, run)
	if !pr.Run.Applied || w.repo.Head() != tip || !pl.Verified || !res.Verified || len(w.factsOf(run, fact.ApplyFailed)) != 0 {
		t.Fatalf("after the restart: applied %v, head %s, result %+v", pr.Run.Applied, w.repo.Head(), res)
	}
}
