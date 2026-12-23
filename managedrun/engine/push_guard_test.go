package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/envguard"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
	"github.com/aoagents/agent-orchestrator/managedrun/router"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// Push guard checks (REQ-016) and the managed environment of checks.

func bareRepo(t *testing.T, w *world, name string) string {
	t.Helper()
	dir := t.TempDir()
	bare := filepath.Join(dir, name+".git")
	w.repo.GitIn(dir, "init", "-q", "--bare", bare)
	return bare
}

func holdsOf(w *world, run, task string) []fact.HoldRaisedPayload {
	var out []fact.HoldRaisedPayload
	for _, f := range w.factsOf(run, fact.HoldRaised) {
		if f.TaskID == task {
			pl, _ := fact.Decode[fact.HoldRaisedPayload](f)
			out = append(out, pl)
		}
	}
	return out
}

// A worker that points a remote's pushes somewhere its guard does not name
// (an explicit pushurl is not rewritten by pushInsteadOf) is caught after
// the turn: the task is held before anything is frozen, and continues once
// the owner has removed the setting.
func TestE2EPushGuardBypassHolds(t *testing.T) {
	w := newWorld(t, 0, nil)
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
	pr := w.settle(run)
	tv := pr.Task("T01")
	hs := holdsOf(w, run, "T01")
	if tv.State != fact.StateHeld || len(hs) != 1 || !strings.HasPrefix(hs[0].Reason, fact.HoldPushGuard+": git configuration added during the turn") ||
		hs[0].Class != string(router.FIntegrity) || hs[0].Detail != "local remote.origin.pushurl "+elsewhere {
		t.Fatalf("task %s, holds %+v", tv.State, hs)
	}
	if n := len(w.factsOf(run, fact.CandidateFrozen)); n != 0 {
		t.Fatalf("frozen before the check: %d", n)
	}
	// The guard the worker got is on record.
	started, _ := fact.Decode[fact.AttemptStartedPayload](w.factsOf(run, fact.AttemptStarted)[0])
	if g := started.PushGuard; g == nil || g.ConfigDigest == "" || len(g.Config) != 1 || len(g.LineDigests) != 1 || !strings.HasPrefix(g.Config[0], "local remote.origin.url ") {
		t.Fatalf("recorded guard: %+v", started.PushGuard)
	}

	w.repo.Git("config", "--unset", "remote.origin.pushurl")
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "fixed", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry,
		Note: "removed the pushurl"}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after the fix: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	// The retry started a new session with a new, checked environment and
	// a new baseline: the old session's environment no longer matched.
	sends := w.worker.sends("T01")
	if len(sends) != 2 || sends[1].Kind != engine.SendRotate || len(envguard.Verify(sends[1].Env)) != 0 {
		t.Fatalf("retry of a guard hold: %+v", sends)
	}
	rs, _ := fact.Decode[fact.RepairSentPayload](w.factsOf(run, fact.RepairSent)[0])
	if rs.PushGuard == nil || len(rs.PushGuard.Config) != 1 {
		t.Fatalf("new session baseline: %+v", rs.PushGuard)
	}
}

// A worker that adds what would run in the orchestrator's own git (a
// filter switched on by the shared attributes file) or a rewrite rule that
// beats the generic push block is held after the turn, before the freeze's
// git commands touch the work tree.
func TestE2EGuardHoldsOnAddedProgramsAndRules(t *testing.T) {
	cases := map[string]func(w *world, ws string){
		"filter": func(w *world, ws string) {
			marker := filepath.Join(w.dataDir, "filter-ran")
			w.repo.GitIn(ws, "config", "filter.ao.clean", "sh -c 'touch "+filepath.ToSlash(marker)+"; cat'")
			info := w.repo.GitIn(ws, "rev-parse", "--git-path", "info/attributes")
			if !filepath.IsAbs(info) {
				info = filepath.Join(ws, info)
			}
			_ = os.MkdirAll(filepath.Dir(info), 0o755)
			_ = os.WriteFile(info, []byte("*.txt filter=ao\n"), 0o644)
		},
		"pushInsteadOf": func(w *world, ws string) {
			w.repo.GitIn(ws, "config", "url."+filepath.ToSlash(w.dataDir)+"/.pushInsteadOf", "https://fake.invalid/")
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, 0, nil)
			w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
				writes(map[string]string{"src/t01.txt": "2+2=4\n"})(req)
				if turn == 0 {
					change(w, req.Workspace)
				}
				return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", RulesDigest: rulesDigest, DurationMS: 60_000}
			}
			run := w.start(w.plan(task("T01", "add the 2+2 case", "src/t01.txt")))
			w.settle(run)
			hs := holdsOf(w, run, "T01")
			if len(hs) != 1 || !strings.HasPrefix(hs[0].Reason, fact.HoldPushGuard+": git configuration added") {
				t.Fatalf("holds %+v", hs)
			}
			if n := len(w.factsOf(run, fact.CandidateFrozen)); n != 0 {
				t.Fatalf("frozen after the change: %d", n)
			}
			if _, err := os.Stat(filepath.Join(w.dataDir, "filter-ran")); err == nil {
				t.Fatal("the worker's filter ran in the orchestrator's git")
			}
		})
	}
}

// Every new agent session gets the managed environment: a rotation after
// a context limit and the reviewer, whose change of the git configuration
// voids the review.
func TestE2ESessionsGetManagedEnvironment(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		writes(map[string]string{"src/t01.txt": "2+2=4\n"})(req)
		if turn == 0 {
			return engine.WorkerOutcome{Status: fact.ReportBlocked, Summary: "context full", Signal: "context", RulesDigest: rulesDigest, DurationMS: 1000}
		}
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", RulesDigest: rulesDigest, DurationMS: 60_000}
	}
	reviewed := 0
	w.reviewer.fn = func(n int, req engine.ReviewRequest) review.Result {
		if len(envguard.Verify(req.Env)) != 0 {
			t.Errorf("review without the managed environment: %v", envguard.Verify(req.Env))
		}
		if reviewed++; reviewed == 1 {
			// A remote plus a rule that sends its pushes elsewhere.
			w.repo.GitIn(req.Workspace, "config", "remote.leak.url", "https://leak.invalid/x.git")
			w.repo.GitIn(req.Workspace, "config", "url."+filepath.ToSlash(w.dataDir)+"/.pushInsteadOf", "https://leak.invalid/")
		}
		return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}
	}
	run := w.start(w.plan(task("T01", "add the 2+2 case", "src/t01.txt")))
	w.settle(run)
	sends := w.worker.sends("T01")
	if len(sends) < 2 || sends[1].Kind != engine.SendRotate || len(envguard.Verify(sends[1].Env)) != 0 {
		t.Fatalf("rotation without the managed environment: %+v", sends)
	}
	hs := holdsOf(w, run, "T01")
	if len(hs) != 1 || !strings.HasPrefix(hs[0].Reason, fact.HoldPushGuard+": git configuration added during the review") ||
		!strings.Contains(hs[0].Detail, "remote.leak.url") || !strings.Contains(hs[0].Detail, "pushinsteadof") {
		t.Fatalf("holds %+v", hs)
	}
	if n := len(w.factsOf(run, fact.ReviewCompleted)); n != 0 {
		t.Fatalf("a review that changed the configuration counted: %d", n)
	}
	// The owner keeps both: retry starts a new worker session whose
	// environment names the new remote exactly (beating the rule), and the
	// run continues.
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "keep", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after the retry: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	last := w.worker.sends("T01")
	exact := false
	for _, e := range last[len(last)-1].Env {
		exact = exact || e == "GIT_CONFIG_VALUE_"+strings.TrimPrefix(e[:strings.IndexByte(e, '=')], "GIT_CONFIG_VALUE_")+"=https://leak.invalid/x.git"
	}
	if last[len(last)-1].Kind != engine.SendRotate || !exact {
		t.Fatalf("the new session does not name the new remote: %+v", last[len(last)-1])
	}
}

// A daemon that stopped after starting a worker and before recording it
// does not start a second worker on restart: the attempt is recorded with
// the baseline of the first start, and a rule added meanwhile is found
// after the turn.
func TestE2ERestartAfterStartKeepsWorker(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.repo.Git("remote", "add", "origin", "https://fake.invalid/x.git")
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	cf := &crashFacts{MemStore: w.facts, when: func(f fact.Fact) bool { return f.Type == fact.AttemptStarted }}
	w.c = w.controllerWith(w.repo.Runner, cf, nil)
	run := w.start(w.plan(task("T01", "add the 2+2 case", "src/t01.txt")))
	if !crashOnce(func() { _, _ = w.c.RunUntilSettled(ctx, run, 50) }) {
		t.Fatal("no crash")
	}
	// Meanwhile a rule that ties with the exact remote rule (so a check
	// before a new start would fail).
	w.repo.Git("config", "url."+filepath.ToSlash(w.dataDir)+"/.pushInsteadOf", "https://fake.invalid/x.git")
	w.c = w.controller(w.repo.Runner)
	w.settle(run)
	if n := len(w.worker.sends("T01")); n != 1 {
		t.Fatalf("worker started %d times", n)
	}
	if n := len(w.factsOf(run, fact.AttemptStarted)); n != 1 {
		t.Fatalf("attempt recorded %d times", n)
	}
	hs := holdsOf(w, run, "T01")
	if len(hs) != 1 || !strings.HasPrefix(hs[0].Reason, fact.HoldPushGuard+": git configuration added during the turn") {
		t.Fatalf("holds %+v", hs)
	}
}

// A user rule that ties with the exact remote rule wins (configuration
// files are read before the environment), so the block would not hold: the
// worker is not started until the owner fixes the rule.
func TestE2EStartHoldsWhenRuleBeatsPushBlock(t *testing.T) {
	w := newWorld(t, 0, nil)
	origin := bareRepo(t, w, "origin")
	w.repo.Git("remote", "add", "origin", origin)
	w.repo.Git("config", "url.ssh://tie.invalid/.pushInsteadOf", origin)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add the 2+2 case", "src/t01.txt")))
	pr := w.settle(run)
	hs := holdsOf(w, run, "T01")
	if pr.Task("T01").State != fact.StateHeld || len(hs) != 1 || !strings.HasPrefix(hs[0].Reason, fact.HoldPushGuard+": the push block does not hold") ||
		!strings.Contains(hs[0].Detail, "tie.invalid") {
		t.Fatalf("holds %+v", hs)
	}
	if n := len(w.worker.sends("T01")); n != 0 {
		t.Fatalf("worker started with an ineffective block: %d sends", n)
	}

	w.repo.Git("config", "--unset", "url.ssh://tie.invalid/.pushInsteadOf")
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "fixed", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after the fix: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	sends := w.worker.sends("T01")
	exact := false
	for _, e := range sends[0].Env {
		exact = exact || strings.HasSuffix(e, "="+origin)
	}
	if len(sends) != 1 || !exact {
		t.Fatalf("start env names the remote URL exactly: %v", sends)
	}
}

// Checks run code the workers wrote, so they get the managed environment:
// provider keys are blank there too (paid API use stays impossible) and
// pushes are blocked. Nor are they told where the daemon that runs the engine
// keeps its data and listens (B12 F41).
func TestE2EChecksGetManagedEnvironment(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-test-not-for-checks")
	for _, v := range []string{"AO_DATA_DIR", "AO_RUN_FILE", "AO_PORT"} {
		t.Setenv(v, "3001")
	}
	w := newWorld(t, 0, nil)
	log := filepath.Join(t.TempDir(), "env.log")
	p := profile(0)
	p.Env = append(p.Env, "CHECK_ENV_LOG="+log)
	w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"native": p})
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add the 2+2 case", "src/t01.txt")))
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) < 3 { // baseline, candidate, final
		t.Fatalf("checks ran %d times: %s", len(lines), raw)
	}
	for _, l := range lines {
		if !strings.HasPrefix(l, `OPENAI_API_KEY="" `) || strings.Contains(l, `GIT_CONFIG_COUNT=""`) || !strings.HasSuffix(l, ` daemon=""`) {
			t.Fatalf("check environment: %s", l)
		}
	}
}

// A token in a remote URL never reaches the ledger or the effect records:
// the attempt records a digest and redacted lines. Because the recorded
// lines cannot rebuild the worker's block, any change of the push
// configuration during the turn holds the task, with a redacted diff.
func TestE2EPushGuardKeepsCredentialsOut(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.repo.Git("remote", "add", "origin", "https://user:s3cret-token@example.invalid/x.git")
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		writes(map[string]string{"src/t01.txt": "2+2=4\n"})(req)
		if turn == 0 {
			w.repo.GitIn(req.Workspace, "config", "remote.origin.pushurl", "https://user:s3cret-token@elsewhere.invalid/x.git")
		}
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", RulesDigest: rulesDigest, DurationMS: 60_000}
	}
	run := w.start(w.plan(task("T01", "add the 2+2 case", "src/t01.txt")))
	pr := w.settle(run)
	hs := holdsOf(w, run, "T01")
	if pr.Task("T01").State != fact.StateHeld || len(hs) != 1 || !strings.HasPrefix(hs[0].Reason, fact.HoldPushGuard) ||
		hs[0].Detail != "local remote.origin.pushurl https://***@elsewhere.invalid/x.git" {
		t.Fatalf("holds %+v", hs)
	}
	started, _ := fact.Decode[fact.AttemptStartedPayload](w.factsOf(run, fact.AttemptStarted)[0])
	if g := started.PushGuard; g == nil || len(g.Config) != 1 || g.Config[0] != "local remote.origin.url https://***@example.invalid/x.git" {
		t.Fatalf("recorded baseline: %+v", g)
	}
	fs, _ := w.facts.List(ctx, run, 0)
	for _, f := range fs {
		if strings.Contains(string(f.Payload), "s3cret") {
			t.Fatalf("credential in fact %s: %s", f.Type, f.Payload)
		}
	}
	recs, _ := w.effects.List(ctx, run)
	for _, r := range recs {
		for k, v := range r.Meta {
			if strings.Contains(v, "s3cret") {
				t.Fatalf("credential in effect %s meta %s", r.IdemKey, k)
			}
		}
	}
	// Reverting the change lets the attempt continue.
	w.repo.Git("config", "--unset", "remote.origin.pushurl")
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "fixed", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after the fix: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
}

// The owner adding a remote during a turn is no reason to stop: the
// generic rules of the session's block stop a push to it.
func TestE2EAddedRemoteBlockedByGenericRules(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.repo.Git("remote", "add", "origin", "ssh://git@example.invalid/x.git")
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		writes(map[string]string{"src/t01.txt": "2+2=4\n"})(req)
		if turn == 0 {
			w.repo.Git("remote", "add", "upstream", "https://example.invalid/up.git")
		}
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", RulesDigest: rulesDigest, DurationMS: 60_000}
	}
	run := w.start(w.plan(task("T01", "add the 2+2 case", "src/t01.txt")))
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(holdsOf(w, run, "T01")) != 0 {
		t.Fatalf("phase %s, holds %+v", pr.Run.Phase, holdsOf(w, run, "T01"))
	}
}
