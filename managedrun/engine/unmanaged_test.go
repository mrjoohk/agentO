package engine_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
)

// The owner commits to the target branch while the run is open. The run
// records it once as unmanaged activity and goes on; the final package
// shows it, so the owner sees it before the apply approval (which a moved
// target refuses anyway). Nothing is held. (Draft 8.6, B12 F15.)
func TestE2ECommitOnTheTargetIsAWarningOnTheRun(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	w.repo.Write("NOTES.md", "mine\n")
	mine := w.repo.Commit("owner commit")

	pr := w.settle(run)
	notes := w.factsOf(run, fact.UnmanagedObserved)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(notes) != 1 || len(pr.Run.Unmanaged) != 1 || len(w.factsOf(run, fact.HoldRaised)) != 0 {
		t.Fatalf("run %s %s, %d notes, %d holds", pr.Run.Phase, pr.Run.WaitReason, len(notes), len(w.factsOf(run, fact.HoldRaised)))
	}
	n := payload[fact.UnmanagedObservedPayload](t, notes[0])
	if n.Kind != fact.UnmanagedTargetCommit || n.ID != mine || !strings.Contains(n.Detail, "refs/heads/main moved from "+w.base[:12]+" to "+mine[:12]) {
		t.Fatalf("note %+v", n)
	}
	if got := packageRisk(t, w, run)["unmanaged_activity"]; len(got) != 1 || got[0] != n.Detail {
		t.Fatalf("final package: %v", got)
	}
	// Seen again on every Step, recorded once.
	w.settle(run)
	if len(w.factsOf(run, fact.UnmanagedObserved)) != 1 {
		t.Fatal("the same commit was recorded again")
	}
	// A second commit is another note; the package that is already built does not change.
	w.repo.Write("NOTES.md", "mine too\n")
	again := w.repo.Commit("owner commit 2")
	pr = w.settle(run)
	if len(pr.Run.Unmanaged) != 2 || pr.Run.Unmanaged[1].ID != again || len(w.factsOf(run, fact.FinalPackageBuilt)) != 1 {
		t.Fatalf("after a second commit: %+v, %d packages", pr.Run.Unmanaged, len(w.factsOf(run, fact.FinalPackageBuilt)))
	}
	// The apply approval is refused for the moved target, as before.
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Applied || w.repo.Head() != again {
		t.Fatalf("a moved target was applied: %+v", pr.Run)
	}
}

// AT49: a session that no managed run drives works in the project while the
// run is open. The host reports it; the run records each such session once,
// from its plan approval on, and lists it in the final package. A run whose
// plan is not approved is not open and records nothing.
func TestE2EUnmanagedSessionIsAWarningOnTheRun(t *testing.T) {
	w := newWorld(t, 0, nil)
	var mu sync.Mutex
	var asked []time.Time
	report := []engine.UnmanagedActivity{}
	w.unmanaged = func(_ context.Context, since time.Time) ([]engine.UnmanagedActivity, error) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, since)
		return append([]engine.UnmanagedActivity{}, report...), nil
	}
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run, pr := w.create(w.plan(task("T01", "add", "src/t01.txt")))
	mu.Lock()
	report = append(report, engine.UnmanagedActivity{Kind: fact.UnmanagedSession, ID: "proj-7", Detail: "session proj-7 (codex) worked in this project while the run was open"})
	mu.Unlock()
	w.settle(run)
	if len(w.factsOf(run, fact.UnmanagedObserved)) != 0 || len(asked) != 0 {
		t.Fatalf("a run that is not approved watched the project: %d notes, asked %d times", len(w.factsOf(run, fact.UnmanagedObserved)), len(asked))
	}
	approved, err := w.c.ApprovePlan(ctx, "owner", approveCmd("approve", run, pr.Run))
	if err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(pr.Run.Unmanaged) != 1 || pr.Run.Unmanaged[0].Kind != fact.UnmanagedSession || pr.Run.Unmanaged[0].ID != "proj-7" {
		t.Fatalf("run %s, unmanaged %+v", pr.Run.Phase, pr.Run.Unmanaged)
	}
	// The host is asked about the time since the plan approval.
	if len(asked) == 0 || !asked[0].Equal(approved.At) {
		t.Fatalf("asked since %v, approved at %v", asked, approved.At)
	}
	if got := packageRisk(t, w, run)["unmanaged_activity"]; len(got) != 1 || !strings.Contains(got[0], "session proj-7") {
		t.Fatalf("final package: %v", got)
	}
	if len(w.factsOf(run, fact.HoldRaised)) != 0 || len(w.worker.sends("T01")) != 1 {
		t.Fatal("unmanaged activity held the run or reached the worker")
	}
	// Another session later: one more note, the first is not repeated.
	mu.Lock()
	report = append(report, engine.UnmanagedActivity{Kind: fact.UnmanagedSession, ID: "proj-8", Detail: "session proj-8 (claude-code) worked in this project while the run was open"})
	mu.Unlock()
	if pr = w.settle(run); len(pr.Run.Unmanaged) != 2 || pr.Run.Unmanaged[1].ID != "proj-8" || len(w.factsOf(run, fact.UnmanagedObserved)) != 2 {
		t.Fatalf("after a second session: %+v", pr.Run.Unmanaged)
	}
}

// B12 F15: what the run's own workers did outside the boundary the run sets
// for them. The host reports, by attempt, an approval a worker session asked
// for and a harness it cannot keep in the sandbox. The run records those of
// its own attempts with the task named, and the final package lists them;
// what belongs to another run's attempt is not this run's.
func TestE2EWorkerApprovalsAreListedOnTheRun(t *testing.T) {
	w := newWorld(t, 0, nil)
	var run string
	w.unmanaged = func(context.Context, time.Time) ([]engine.UnmanagedActivity, error) {
		out := []engine.UnmanagedActivity{{Kind: fact.UnmanagedWorkerApproval, ID: "other-1/req-9", AttemptID: "att-of-another-run",
			Detail: "the worker asked for approval: rm -rf / (answered accept)"}}
		for _, f := range w.factsOf(run, fact.AttemptStarted) {
			out = append(out,
				engine.UnmanagedActivity{Kind: fact.UnmanagedWorkerBoundary, ID: "proj-3", AttemptID: f.AttemptID,
					Detail: "worker session proj-3 ran on claude-code, which the host cannot keep inside the workspace sandbox"},
				engine.UnmanagedActivity{Kind: fact.UnmanagedWorkerApproval, ID: "proj-3/req-1", AttemptID: f.AttemptID,
					Detail: "the worker asked for approval: pip install requests (answered allow_once)"})
		}
		return out, nil
	}
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run = w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	started := w.factsOf(run, fact.AttemptStarted)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(started) != 1 || len(pr.Run.Unmanaged) != 2 || len(w.factsOf(run, fact.HoldRaised)) != 0 {
		t.Fatalf("run %s %s, %d attempts, unmanaged %+v", pr.Run.Phase, pr.Run.WaitReason, len(started), pr.Run.Unmanaged)
	}
	who := "T01 " + started[0].AttemptID + ": "
	byKind := map[string]fact.UnmanagedNote{}
	for _, n := range pr.Run.Unmanaged {
		byKind[n.Kind] = n
	}
	if n := byKind[fact.UnmanagedWorkerBoundary]; n.ID != "proj-3" || n.Detail != who+"worker session proj-3 ran on claude-code, which the host cannot keep inside the workspace sandbox" {
		t.Fatalf("boundary note %+v", n)
	}
	if n := byKind[fact.UnmanagedWorkerApproval]; n.ID != "proj-3/req-1" || n.Detail != who+"the worker asked for approval: pip install requests (answered allow_once)" {
		t.Fatalf("approval note %+v", n)
	}
	got := packageRisk(t, w, run)["unmanaged_activity"]
	if all := strings.Join(got, "; "); len(got) != 2 || !strings.Contains(all, "pip install requests") || strings.Contains(all, "rm -rf") {
		t.Fatalf("final package: %v", got)
	}
	// Reported again on every Step, recorded once.
	if pr = w.settle(run); len(pr.Run.Unmanaged) != 2 || len(w.factsOf(run, fact.UnmanagedObserved)) != 2 {
		t.Fatalf("recorded again: %+v", pr.Run.Unmanaged)
	}
}

// A run nobody disturbed has nothing to show.
func TestE2ENoUnmanagedActivityWithoutAny(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	if len(pr.Run.Unmanaged) != 0 || len(packageRisk(t, w, run)["unmanaged_activity"]) != 0 {
		t.Fatalf("unmanaged activity out of nothing: %+v", pr.Run.Unmanaged)
	}
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	// The run's own apply moves the target: that is not unmanaged activity.
	if pr = w.settle(run); !pr.Run.Applied || len(w.factsOf(run, fact.UnmanagedObserved)) != 0 {
		t.Fatalf("the run's own apply: applied %v, %d notes", pr.Run.Applied, len(w.factsOf(run, fact.UnmanagedObserved)))
	}
}

// With an interval the run does not look on every Step: a commit made right
// after a look is seen at the next one, not before.
func TestUnmanagedActivityIsLookedForAtTheInterval(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.unmanagedEvery = time.Hour
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	w.repo.Write("NOTES.md", "mine\n")
	w.repo.Commit("owner commit")
	if pr := w.settle(run); len(pr.Run.Unmanaged) != 0 {
		t.Fatalf("looked again inside the interval: %+v", pr.Run.Unmanaged)
	}
	// A new daemon looks at once.
	w.c = w.controller(w.repo.Runner)
	if pr := w.settle(run); len(pr.Run.Unmanaged) != 1 {
		t.Fatalf("a new controller did not look: %+v", pr.Run.Unmanaged)
	}
}
