package engine_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

// A repository with Git for Windows' default core.autocrlf=true: work trees
// have CRLF, the repository LF. The whole flow (freeze, gate, validation,
// integration, A1 apply and its post-check) works, the result stores LF
// and the user's work tree ends up clean.
func TestE2EAutoCRLFRepository(t *testing.T) {
	w := newWorld(t, 0, map[string]string{"src/sums.txt": "3+3=6\n"})
	w.repo.Git("config", "core.autocrlf", "true")
	// The user's own work tree follows the setting too.
	w.repo.Git("rm", "-q", "--cached", "-r", ".")
	w.repo.Git("reset", "-q", "--hard")
	w.worker.scripts["T01"] = done(writes(map[string]string{
		"src/sums.txt": "3+3=6\r\n4+4=8\r\n",
		"src/t01.txt":  "2+2=4\r\n",
	}))
	run := w.start(w.plan(task("T01", "add cases", "src/sums.txt", "src/t01.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s); tasks %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied {
		t.Fatalf("apply: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	for p, want := range map[string]string{"src/sums.txt": "3+3=6\n4+4=8\n", "src/t01.txt": "2+2=4\n"} {
		res, err := w.repo.Runner.Run(ctx, gitx.Cmd{Dir: w.repo.Dir, Args: []string{"cat-file", "blob", "HEAD:" + p}})
		if err != nil || string(res.Stdout) != want {
			t.Fatalf("%s stored %q (%v), want LF", p, res.Stdout, err)
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(w.repo.Dir, "src", "t01.txt")); string(raw) != "2+2=4\r\n" {
		t.Fatalf("user work tree: %q", raw)
	}
	if st := w.repo.Git("status", "--porcelain"); st != "" {
		t.Fatalf("user work tree not clean after apply:\n%s", st)
	}
}

// lazyWorkspaces is a work tree adapter that, like an AO session, knows the
// path only once the work tree exists.
type lazyWorkspaces struct {
	engine.GitWorkspaces
	mu      sync.Mutex
	creates int
	// crash makes the next Create die after the work tree exists.
	crash bool
}

func (l *lazyWorkspaces) Path(spec engine.WorkspaceSpec) string {
	p := l.GitWorkspaces.Path(spec)
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

func (l *lazyWorkspaces) Create(ctx context.Context, spec engine.WorkspaceSpec) (engine.WorkspaceInfo, error) {
	l.mu.Lock()
	l.creates++
	l.mu.Unlock()
	if p := l.Path(spec); p != "" {
		return engine.WorkspaceInfo{Path: p}, nil // the same request again
	}
	info, err := l.GitWorkspaces.Create(ctx, spec)
	l.mu.Lock()
	crash := l.crash
	l.crash = false
	l.mu.Unlock()
	if crash && err == nil {
		panic(errCrash)
	}
	return info, err
}

// TestE2EWorkspacePathFromCreate: with an adapter that cannot tell the path
// before creating the work tree, the engine uses the path Create returns, and
// after a crash between the work tree and its record it finds the path again.
func TestE2EWorkspacePathFromCreate(t *testing.T) {
	w := newWorld(t, 0, nil)
	lazy := &lazyWorkspaces{GitWorkspaces: engine.GitWorkspaces{Git: w.repo.Runner, Repo: w.repo.Dir, Root: filepath.Join(w.dataDir, "worktrees")}}
	w.workspaces = lazy
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	started := w.factsOf(run, fact.AttemptStarted)
	var pl fact.AttemptStartedPayload
	if len(started) != 1 || json.Unmarshal(started[0].Payload, &pl) != nil || pl.Workspace == "" {
		t.Fatalf("attempt started: %+v", started)
	}
	if sends := w.worker.sends("T01"); len(sends) == 0 || sends[0].Workspace != pl.Workspace {
		t.Fatalf("worker got work tree %+v, recorded %s", sends, pl.Workspace)
	}
	if _, err := os.Stat(pl.Workspace); err != nil {
		t.Fatalf("recorded work tree: %v", err)
	}
	recs, _ := w.effects.List(ctx, run)
	for _, r := range recs {
		if r.Kind == effect.KindWorkspaceCreate && r.Target != "" {
			t.Fatalf("workspace effect target %q, want empty (path unknown before creation)", r.Target)
		}
	}

	// Crash right after the work tree was created and its effect completed,
	// before the start: the restarted controller finds the path by lookup.
	w2 := newWorld(t, 0, nil)
	lazy2 := &lazyWorkspaces{GitWorkspaces: engine.GitWorkspaces{Git: w2.repo.Runner, Repo: w2.repo.Dir, Root: filepath.Join(w2.dataDir, "worktrees")}}
	w2.workspaces = lazy2
	w2.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	cf := &crashFacts{MemStore: w2.facts, when: func(f fact.Fact) bool { return f.Type == fact.AttemptStarted }}
	w2.c = w2.controllerWith(w2.repo.Runner, cf, nil)
	run2 := w2.start(w2.plan(task("T01", "add", "src/t01.txt")))
	if !crashOnce(func() { _, _ = w2.c.RunUntilQuiescent(ctx, run2, 400) }) {
		t.Fatal("no crash")
	}
	w2.c = w2.controller(w2.repo.Runner)
	if pr := w2.settle(run2); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after restart: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	if n := len(w2.factsOf(run2, fact.AttemptStarted)); n != 1 {
		t.Fatalf("%d AttemptStarted facts", n)
	}

	// Crash inside Create, after the work tree exists but before its effect
	// completed: the effect's target is empty, so the reconciler asks the
	// adapter for the path, finds the work tree at base and keeps the
	// attempt (no second work tree).
	w3 := newWorld(t, 0, nil)
	lazy3 := &lazyWorkspaces{GitWorkspaces: engine.GitWorkspaces{Git: w3.repo.Runner, Repo: w3.repo.Dir, Root: filepath.Join(w3.dataDir, "worktrees")}, crash: true}
	w3.workspaces = lazy3
	w3.c = w3.controller(w3.repo.Runner)
	w3.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run3 := w3.start(w3.plan(task("T01", "add", "src/t01.txt")))
	if !crashOnce(func() { _, _ = w3.c.RunUntilQuiescent(ctx, run3, 400) }) {
		t.Fatal("no crash in Create")
	}
	w3.c = w3.controller(w3.repo.Runner)
	pr3 := w3.settle(run3)
	if pr3.Run.Phase != fact.PhaseAwaitingApplyApproval || pr3.Task("T01").AttemptN != 1 || len(w3.factsOf(run3, fact.ReservationReleased)) != 0 {
		t.Fatalf("after crash in Create: %s (%s) %+v", pr3.Run.Phase, pr3.Run.WaitReason, pr3.Task("T01"))
	}
}
