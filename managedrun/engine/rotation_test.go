package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
)

// rotatingWorker is a worker like an AO session: a new session cannot use
// the old one's work tree, so Rotate moves the attempt (with its uncommitted
// work) to a new work tree. A repeated request ID returns the same tree.
type rotatingWorker struct {
	*fakeWorker
	w        *world
	mu       sync.Mutex
	moved    map[string]string // request ID -> new work tree
	calls    []string
	badFirst bool // the first rotation returns a tree that is not there
}

var _ engine.SessionRotator = (*rotatingWorker)(nil)

func (r *rotatingWorker) Rotate(_ context.Context, req engine.WorkerRequest) (engine.WorkspaceInfo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, req.RequestID)
	if p, ok := r.moved[req.RequestID]; ok {
		return engine.WorkspaceInfo{Path: p}, nil
	}
	if r.badFirst {
		r.badFirst = false
		p := filepath.Join(filepath.Dir(req.Workspace), "missing-"+strings.ReplaceAll(req.RequestID, ":", "-"))
		r.moved[req.RequestID] = p
		return engine.WorkspaceInfo{Path: p}, nil
	}
	p := filepath.Join(filepath.Dir(req.Workspace), "rot-"+strings.ReplaceAll(req.RequestID, ":", "-"))
	r.w.repo.Git("worktree", "move", req.Workspace, p)
	r.moved[req.RequestID] = p
	return engine.WorkspaceInfo{Path: p}, nil
}

// A guard hold's retry rotates the session. With a worker that moves the
// attempt to a new work tree, the instruction, the new session's checks and
// everything after (freeze, candidate) use the new tree, which is on record.
func TestE2ERotationMovesWorkTree(t *testing.T) {
	w := newWorld(t, 0, nil)
	rw := &rotatingWorker{fakeWorker: w.worker, w: w, moved: map[string]string{}}
	w.workerPort = rw
	w.c = w.controller(w.repo.Runner)
	w.repo.Git("remote", "add", "origin", bareRepo(t, w, "origin"))
	elsewhere := bareRepo(t, w, "elsewhere")
	var paths []string
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		paths = append(paths, req.Workspace)
		if turn == 0 {
			// Uncommitted work, then a setting that holds the task.
			writes(map[string]string{"src/t01.txt": "2+2=4\n"})(req)
			w.repo.GitIn(req.Workspace, "config", "remote.origin.pushurl", elsewhere)
		} else if _, err := os.Stat(filepath.Join(req.Workspace, "src", "t01.txt")); err != nil {
			t.Errorf("uncommitted work not in the new tree: %v", err)
		}
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", RulesDigest: rulesDigest, DurationMS: 60_000}
	}
	run := w.start(w.plan(task("T01", "add the 2+2 case", "src/t01.txt")))
	if pr := w.settle(run); pr.Task("T01").State != fact.StateHeld {
		t.Fatalf("task %s", pr.Task("T01").State)
	}
	w.repo.Git("config", "--unset", "remote.origin.pushurl")
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "fixed", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	if len(rw.calls) != 1 {
		t.Fatalf("rotations: %v", rw.calls)
	}
	sends := w.worker.sends("T01")
	if len(sends) != 2 || sends[1].Kind != engine.SendRotate || sends[1].Workspace == sends[0].Workspace {
		t.Fatalf("sends: %+v", sends)
	}
	newPath := rw.moved[rw.calls[0]]
	rs, _ := fact.Decode[fact.RepairSentPayload](w.factsOf(run, fact.RepairSent)[0])
	if rs.Workspace != newPath || sends[1].Workspace != newPath || len(paths) != 2 || paths[1] != newPath {
		t.Fatalf("recorded %q, sent %q, worker saw %v, want %q", rs.Workspace, sends[1].Workspace, paths, newPath)
	}
	if got := pr.Task("T01").Workspace; got != newPath {
		t.Fatalf("task view work tree %q, want %q", got, newPath)
	}
	if n := len(w.factsOf(run, fact.CandidateFrozen)); n != 1 {
		t.Fatalf("candidates: %d", n)
	}
}

// A rotation whose new session cannot be checked (here: its work tree is not
// there) holds as a push guard hold: the old tree is gone and the new one is
// not on record, so the retry rotates again instead of repairing the old path.
func TestE2ERotationCheckFailureRotatesAgain(t *testing.T) {
	w := newWorld(t, 0, nil)
	rw := &rotatingWorker{fakeWorker: w.worker, w: w, moved: map[string]string{}, badFirst: true}
	w.workerPort = rw
	w.c = w.controller(w.repo.Runner)
	w.repo.Git("remote", "add", "origin", bareRepo(t, w, "origin"))
	elsewhere := bareRepo(t, w, "elsewhere")
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		writes(map[string]string{"src/t01.txt": "2+2=4\n"})(req)
		if turn == 0 {
			w.repo.GitIn(req.Workspace, "config", "remote.origin.pushurl", elsewhere)
		}
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", RulesDigest: rulesDigest, DurationMS: 60_000}
	}
	run := w.start(w.plan(task("T01", "add the 2+2 case", "src/t01.txt")))
	w.settle(run)
	w.repo.Git("config", "--unset", "remote.origin.pushurl")
	retry := func(id string) {
		t.Helper()
		if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: id, RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); err != nil {
			t.Fatal(err)
		}
	}
	retry("r1")
	pr := w.settle(run)
	hs := holdsOf(w, run, "T01")
	if pr.Task("T01").State != fact.StateHeld || len(hs) != 2 || !strings.HasPrefix(hs[1].Reason, fact.HoldPushGuard+": the rotated session could not be checked") {
		t.Fatalf("task %s, holds %+v", pr.Task("T01").State, hs)
	}
	if n := len(w.factsOf(run, fact.RepairSent)); n != 0 {
		t.Fatalf("instruction sent to an unchecked session: %d", n)
	}
	retry("r2")
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	if len(rw.calls) != 2 || rw.calls[0] == rw.calls[1] {
		t.Fatalf("rotations: %v", rw.calls)
	}
	rs, _ := fact.Decode[fact.RepairSentPayload](w.factsOf(run, fact.RepairSent)[0])
	if rs.Workspace != rw.moved[rw.calls[1]] {
		t.Fatalf("recorded %q", rs.Workspace)
	}
}
