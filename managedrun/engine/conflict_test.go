package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// resolver plays a worker whose first turn writes first, and whose later
// turns record the conflicted file they find and then write resolved (or,
// for the turns in leave, leave the work tree as it is).
type resolver struct {
	mu   sync.Mutex
	seen map[string][]string
}

func (r *resolver) script(first, resolved string, leave ...int) script {
	return func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		full := filepath.Join(req.Workspace, "src", "base.txt")
		if turn == 0 {
			_ = os.WriteFile(full, []byte(first), 0o644)
		} else {
			b, _ := os.ReadFile(full)
			r.mu.Lock()
			r.seen[req.TaskID] = append(r.seen[req.TaskID], string(b))
			r.mu.Unlock()
			skip := false
			for _, n := range leave {
				skip = skip || n == turn
			}
			if !skip {
				_ = os.WriteFile(full, []byte(resolved), 0o644)
			}
		}
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", RulesDigest: rulesDigest, DurationMS: 60_000}
	}
}

// conflictWorld runs two tasks that change the same line of src/base.txt
// in parallel: the one adopted second conflicts at integration.
func conflictWorld(t *testing.T, leave ...int) (*world, *resolver, string) {
	w := newWorld(t, 0, nil)
	r := &resolver{seen: map[string][]string{}}
	const resolved = "1+1=2\n2+2=4\n3+3=6\n"
	w.worker.scripts["T01"] = r.script("1+1=2\n2+2=4\n", resolved, leave...)
	w.worker.scripts["T02"] = r.script("1+1=2\n3+3=6\n", resolved, leave...)
	run := w.start(w.plan(task("T01", "add 2+2", "src/base.txt"), task("T02", "add 3+3", "src/base.txt")))
	return w, r, run
}

// resolveRoute is the run's resolve_conflict route.
func (w *world) resolveRoutes(run string) []fact.Fact {
	var out []fact.Fact
	for _, f := range w.factsOf(run, fact.RouteDecided) {
		if payload[fact.RouteDecidedPayload](w.t, f).Action == fact.ActResolveConflict {
			out = append(out, f)
		}
	}
	return out
}

// TestE2EIntegrationConflictResolved: the second change does not apply on
// the integration tip. Its task gets a new attempt on the tip whose work
// tree holds the change merged there with the conflict marked (CL-104); the
// worker resolves it, the candidate is validated and reviewed again and
// integrates, and the package holds both changes.
func TestE2EIntegrationConflictResolved(t *testing.T) {
	w, r, run := conflictWorld(t)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.FinalPackage == nil {
		t.Fatalf("phase %s, hold %q", pr.Run.Phase, pr.Run.HoldReason)
	}
	if got := w.file(pr.Run.FinalPackage.Tip, "src/base.txt"); got != "1+1=2\n2+2=4\n3+3=6" {
		t.Fatalf("package content %q", got)
	}
	routes := w.resolveRoutes(run)
	if len(routes) != 1 {
		t.Fatalf("%d resolve routes", len(routes))
	}
	rp := payload[fact.RouteDecidedPayload](t, routes[0])
	if rp.Class != "F-MERGE" || rp.Bucket != "integration" || rp.Escalate || !strings.Contains(rp.Reason, "src/base.txt") {
		t.Fatalf("route: %+v", rp)
	}
	if len(w.factsOf(run, fact.HoldRaised)) != 0 {
		t.Fatalf("holds: %v", w.factsOf(run, fact.HoldRaised))
	}
	task := routes[0].TaskID
	// The resolving attempt starts on the tip that holds the other change.
	var bases []string
	for _, f := range w.factsOf(run, fact.DispatchReserved) {
		if f.TaskID == task {
			bases = append(bases, payload[fact.DispatchReservedPayload](t, f).BaseSHA)
		}
	}
	first := w.factsOf(run, fact.IntegrationItemApplied)[0]
	tip1 := payload[fact.IntegrationPayload](t, first).Tip
	if len(bases) != 2 || bases[0] != w.base || bases[1] != tip1 || first.TaskID == task {
		t.Fatalf("attempt bases %v, first integrated %s at %s", bases, first.TaskID, tip1)
	}
	// Its work tree held the merge with the conflict marked.
	seen := r.seen[task]
	if len(seen) != 1 || !strings.Contains(seen[0], "<<<<<<<") || !strings.Contains(seen[0], ">>>>>>>") ||
		!strings.Contains(seen[0], "2+2=4") || !strings.Contains(seen[0], "3+3=6") {
		t.Fatalf("seeded work tree: %q", seen)
	}
	sends := w.worker.sends(task)
	if len(sends) != 2 {
		t.Fatalf("%d sends", len(sends))
	}
	in := sends[1].Instruction
	if !strings.Contains(in, "## 통합 충돌 해결") || !strings.Contains(in, "- `src/base.txt`") || !strings.Contains(in, sends[0].AttemptID) {
		t.Fatalf("resolving instruction:\n%s", in)
	}
	if strings.Contains(sends[0].Instruction, "통합 충돌 해결") {
		t.Fatal("the first attempt was told to resolve a conflict")
	}
	// The resolution was validated and reviewed as a candidate of the task.
	tv := pr.Task(task)
	if tv.State != fact.StateIntegrated || tv.Adopted.Attempt != sends[1].AttemptID || tv.Adopted.SnapshotBase != tip1 {
		t.Fatalf("task: %+v", tv)
	}
	reviewed := false
	for _, f := range w.factsOf(run, fact.ReviewCompleted) {
		reviewed = reviewed || f.AttemptID == sends[1].AttemptID
	}
	if !reviewed {
		t.Fatal("the resolution was not reviewed")
	}
	if err := w.approveApply(run, "A1"); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); !pr.Run.Applied {
		t.Fatalf("apply: %s", pr.Run.ApplyFailed)
	}
}

// TestE2EConflictMarkersLeftAreRepaired: the resolving worker reports done
// with the markers still in the file. The gate refuses the candidate
// (fail_conflict) and the router sends it back to the same attempt with the
// paths; the next turn resolves it.
func TestE2EConflictMarkersLeftAreRepaired(t *testing.T) {
	w, r, run := conflictWorld(t, 1)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s, hold %q", pr.Run.Phase, pr.Run.HoldReason)
	}
	task := w.resolveRoutes(run)[0].TaskID
	var refused []fact.Fact
	for _, f := range w.factsOf(run, fact.CandidateFrozen) {
		if payload[fact.CandidateFrozenPayload](t, f).Outcome == fact.GateFailConflict {
			refused = append(refused, f)
		}
	}
	if len(refused) != 1 || refused[0].TaskID != task {
		t.Fatalf("refused candidates: %v", refused)
	}
	var repair fact.RouteDecidedPayload
	for _, f := range w.factsOf(run, fact.RouteDecided) {
		if f.Cause == refused[0].Seq {
			repair = payload[fact.RouteDecidedPayload](t, f)
		}
	}
	if repair.Action != fact.ActRepair || repair.Class != "F-MERGE" || !strings.Contains(repair.Reason, "src/base.txt") {
		t.Fatalf("route of the refused candidate: %+v", repair)
	}
	sends := w.worker.sends(task)
	if len(sends) != 3 || sends[2].AttemptID != sends[1].AttemptID || !strings.Contains(sends[2].Instruction, "## 통합 충돌 경로") ||
		!strings.Contains(sends[2].Instruction, "`src/base.txt`") {
		t.Fatalf("repair send: %d sends", len(sends))
	}
	if seen := r.seen[task]; len(seen) != 2 || !strings.Contains(seen[1], "<<<<<<<") {
		t.Fatalf("the repair turn should find the markers it left: %q", seen)
	}
	if got := w.file(pr.Run.FinalPackage.Tip, "src/base.txt"); got != "1+1=2\n2+2=4\n3+3=6" {
		t.Fatalf("package content %q", got)
	}
}

// TestE2EConflictSeedCrashRecovers: the daemon dies right after it wrote
// the merged change into the resolving attempt's work tree, before the
// worker started. The next life writes it again (nobody has written there)
// and starts the worker once; the run finishes as without the crash.
func TestE2EConflictSeedCrashRecovers(t *testing.T) {
	w, r, run := conflictWorld(t)
	w.c = w.controller(&crashRunner{Runner: w.repo.Runner, when: func(args []string) bool {
		return strings.Contains(strings.Join(args, " "), "read-tree --reset -u")
	}})
	if !crashOnce(func() { w.settle(run) }) {
		t.Fatal("expected a crash")
	}
	routes := w.resolveRoutes(run)
	if len(routes) != 1 {
		t.Fatalf("crash before the route: %d routes", len(routes))
	}
	task := routes[0].TaskID
	if n := len(w.worker.sends(task)); n != 1 {
		t.Fatalf("the crash must come before the resolving start: %d sends", n)
	}
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s, hold %q", pr.Run.Phase, pr.Run.HoldReason)
	}
	if sends := w.worker.sends(task); len(sends) != 2 || !strings.Contains(sends[1].Instruction, "## 통합 충돌 해결") {
		t.Fatalf("%d sends after the restart", len(sends))
	}
	if seen := r.seen[task]; len(seen) != 1 || !strings.Contains(seen[0], "<<<<<<<") {
		t.Fatalf("seeded work tree: %q", seen)
	}
	if got := w.file(pr.Run.FinalPackage.Tip, "src/base.txt"); got != "1+1=2\n2+2=4\n3+3=6" {
		t.Fatalf("package content %q", got)
	}
}

// TestE2EReworkConflictHolds: a reworked T01 goes back to its place before
// T02, whose change touches the lines next to the rework. That conflict is
// not with the tip, so no resolving attempt is started: the task holds with
// the reason, and no integration budget is spent.
func TestE2EReworkConflictHolds(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		content := "1+1=2\n2+2=4\n"
		if turn > 0 {
			content = "1+1=2\n2+3=5\n4+4=8\n"
		}
		writes(map[string]string{"src/base.txt": content})(req)
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", RulesDigest: rulesDigest, DurationMS: 60_000}
	}
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/base.txt": "1+1=2\n2+2=4\n4+4=8\n"}))
	t02 := task("T02", "add 4+4", "src/base.txt")
	t02.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepCode}}
	run := w.start(w.plan(task("T01", "add 2+2", "src/base.txt"), t02))
	if pr := w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s", pr.Run.Phase)
	}
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: "rework", RunID: run, TaskID: "T01", Reason: "rework"}); err != nil {
		t.Fatal(err)
	}
	pr := w.settle(run)
	tv := pr.Task("T01")
	if tv.State != fact.StateHeld || !strings.Contains(tv.HoldReason, "the reworked T01 does not fit at its place") ||
		!strings.Contains(tv.HoldReason, "src/base.txt") {
		t.Fatalf("T01: %s %q", tv.State, tv.HoldReason)
	}
	if len(w.resolveRoutes(run)) != 0 || len(w.worker.sends("T01")) != 2 {
		t.Fatalf("resolve routes %d, T01 sends %d", len(w.resolveRoutes(run)), len(w.worker.sends("T01")))
	}
	for _, f := range w.factsOf(run, fact.RouteDecided) {
		if pl := payload[fact.RouteDecidedPayload](t, f); pl.Class == "F-MERGE" && (pl.Bucket != "" || !pl.Escalate) {
			t.Fatalf("hold route: %+v", pl)
		}
	}
}
