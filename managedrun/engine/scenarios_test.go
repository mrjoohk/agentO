package engine_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/finalpkg"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

func payload[T any](t *testing.T, f fact.Fact) T {
	t.Helper()
	v, err := fact.Decode[T](f)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func routes(w *world, run, task string) []fact.RouteDecidedPayload {
	var out []fact.RouteDecidedPayload
	for _, f := range w.factsOf(run, fact.RouteDecided) {
		if f.TaskID == task {
			pl, _ := fact.Decode[fact.RouteDecidedPayload](f)
			out = append(out, pl)
		}
	}
	return out
}

// TestE2EParallelAndDependent: two independent tasks start from the same
// base; a code-dependent task starts only from the validated tip that
// contains its producer (AT03, REQ-010/035).
func TestE2EParallelAndDependent(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "3+3=6\n"}))
	w.worker.scripts["T03"] = done(writes(map[string]string{"src/t03.txt": "4+4=8\n"}))
	t3 := task("T03", "uses T01", "src/t03.txt")
	t3.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepCode}}
	run := w.start(w.plan(task("T01", "one", "src/t01.txt"), task("T02", "two", "src/t02.txt"), t3))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	res := map[string]fact.DispatchReservedPayload{}
	seq := map[string]int64{}
	for _, f := range w.factsOf(run, fact.DispatchReserved) {
		res[f.TaskID] = payload[fact.DispatchReservedPayload](t, f)
		seq[f.TaskID] = f.Seq
	}
	if res["T01"].BaseSHA != w.base || res["T02"].BaseSHA != w.base {
		t.Fatalf("independent tasks must share the base: %+v", res)
	}
	var t01Version int
	var passSeq int64
	for _, f := range w.factsOf(run, fact.IntegrationItemApplied) {
		if f.TaskID == "T01" {
			pl := payload[fact.IntegrationPayload](t, f)
			t01Version = pl.Version
			if res["T03"].BaseSHA == pl.Tip {
				// fine: T03 may also start from a later tip that contains T01
			}
		}
	}
	for _, f := range w.factsOf(run, fact.IntegrationValidated) {
		pl := payload[fact.ValidationPayload](t, f)
		if !pl.Final && pl.Version == t01Version && pl.Outcome == "pass" {
			passSeq = f.Seq
		}
	}
	if passSeq == 0 || seq["T03"] < passSeq {
		t.Fatalf("T03 reserved at seq %d before T01's integration passed validation at %d", seq["T03"], passSeq)
	}
	base3 := res["T03"].BaseSHA
	if w.repo.Git("merge-base", "--is-ancestor", base3, pr.Run.Manifest.Tip) != "" || w.file(base3, "src/t01.txt") != "2+2=4" {
		t.Fatal("T03's base must contain T01's result")
	}
	tip := pr.Run.Manifest.Tip
	for _, f := range []string{"src/t01.txt", "src/t02.txt", "src/t03.txt"} {
		if w.file(tip, f) == "" {
			t.Errorf("tip lacks %s", f)
		}
	}
	if n := strings.Count(w.repo.Git("log", "--format=%s", w.base+".."+tip), "\n") + 1; n != 3 {
		t.Fatalf("one squash commit per task, got %d", n)
	}
}

// TestE2ERepairThenAdopt: a regression is routed to the same task with a
// deterministic repair brief; the second round passes (AT14 for
// validation failures, REQ-027/029).
func TestE2ERepairThenAdopt(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		content := "2+2=5\n"
		if turn > 0 {
			content = "2+2=4\n"
		}
		return done(writes(map[string]string{"src/t01.txt": content}))(turn, req)
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	rs := routes(w, run, "T01")
	if len(rs) != 1 || rs[0].Class != "F-REGRESSION" || rs[0].Action != fact.ActRepair || rs[0].Bucket != budget.Repair {
		t.Fatalf("routes: %+v", rs)
	}
	sends := w.worker.sends("T01")
	if len(sends) != 2 || sends[1].Kind != engine.SendRepair {
		t.Fatalf("sends: %+v", sends)
	}
	brief := sends[1].Instruction
	for _, want := range []string{"F-REGRESSION", "src/t01.txt::line1", "2+2 is 4, not 5", "repair 1"} {
		if !strings.Contains(brief, want) {
			t.Errorf("repair brief lacks %q:\n%s", want, brief)
		}
	}
	sent := w.factsOf(run, fact.RepairSent)
	if len(sent) != 1 {
		t.Fatal("RepairSent missing")
	}
	if got := payload[fact.RepairSentPayload](t, sent[0]).BriefDigest; !got.Valid() {
		t.Fatal("brief digest")
	}
}

// TestE2ESameSignatureHolds: the same failure twice in a row holds the
// task; there is no third repair (AT68).
func TestE2ESameSignatureHolds(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=5\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if tv.State != fact.StateHeld || !strings.Contains(tv.HoldReason, "same failure signature") {
		t.Fatalf("T01: %+v", tv)
	}
	if n := len(w.worker.sends("T01")); n != 2 {
		t.Fatalf("worker got %d instructions, want start + one repair", n)
	}
	if pr.Run.Phase != fact.PhaseWaiting || !strings.Contains(pr.Run.WaitReason, "T01") {
		t.Fatalf("run: %+v", pr.Run)
	}
	// Granting budget does not help against an identical failure: the owner
	// decides; a retry gets one more round.
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "rh1", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry, Note: "try 2+2=4"}); err != nil {
		t.Fatal(err)
	}
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after retry: %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	last := w.worker.sends("T01")[2].Instruction
	if !strings.HasSuffix(section(last, notesTitle), "\n- try 2+2=4") {
		t.Fatalf("owner note missing from brief:\n%s", last)
	}
}

// TestE2EIntegrationAttribution: two tasks pass alone but fail together;
// the failure is attributed to the last integrated item, which is removed
// and reopened at the current tip and charged to its own budget (AT44).
func TestE2EIntegrationAttribution(t *testing.T) {
	w := newWorld(t, 100, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "40+40=80\n"}))
	w.worker.scripts["T02"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		c := "10+10=20\n"
		if turn > 0 {
			c = "5+5=10\n"
		}
		return done(writes(map[string]string{"src/t02.txt": c}))(turn, req)
	}
	run := w.start(w.plan(task("T01", "big", "src/t01.txt"), task("T02", "small", "src/t02.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	var failed *fact.ValidationPayload
	for _, f := range w.factsOf(run, fact.IntegrationValidated) {
		pl := payload[fact.ValidationPayload](t, f)
		if pl.Outcome == "fail" {
			failed = &pl
		}
	}
	if failed == nil || failed.AttributedTo != "T02" || !strings.Contains(strings.Join(failed.NewFailures, ","), "global::budget") {
		t.Fatalf("attribution: %+v", failed)
	}
	rebuilt := w.factsOf(run, fact.ManifestRebuilt)
	if len(rebuilt) != 1 || payload[fact.IntegrationPayload](t, rebuilt[0]).Removed[0] != "T02" {
		t.Fatalf("rebuild: %+v", rebuilt)
	}
	rs := routes(w, run, "T02")
	if len(rs) != 1 || rs[0].Class != "F-INTEG" || rs[0].Action != fact.ActReopen || rs[0].Bucket != budget.Repair {
		t.Fatalf("T02 routes: %+v", rs)
	}
	if len(routes(w, run, "T01")) != 0 {
		t.Fatal("T01 must not be charged")
	}
	res := w.factsOf(run, fact.DispatchReserved)
	last := payload[fact.DispatchReservedPayload](t, res[len(res)-1])
	if res[len(res)-1].TaskID != "T02" || last.N != 2 {
		t.Fatalf("T02 must get a second attempt: %+v", last)
	}
	if w.file(last.BaseSHA, "src/t01.txt") != "40+40=80" {
		t.Fatal("reopened T02 must start from the tip with T01")
	}
	if !strings.Contains(w.worker.sends("T02")[1].Instruction, "global::budget") {
		t.Fatalf("reopened attempt must see the integration failure:\n%s", w.worker.sends("T02")[1].Instruction)
	}
}

// TestE2ERestartKeepsBudget: a new controller over the same ledger sees the
// consumed repair round (AT15, REQ-031).
func TestE2ERestartKeepsBudget(t *testing.T) {
	w := newWorld(t, 0, nil)
	// Every round breaks a different line, so every failure signature is new
	// and only the repair cap stops the loop.
	rounds := []string{"2+2=5\n", "2+2=4\n3+3=7\n", "2+2=4\n3+3=6\n4+4=9\n", "2+2=4\n3+3=6\n4+4=8\n"}
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		return done(writes(map[string]string{"src/t01.txt": rounds[turn%len(rounds)]}))(turn, req)
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	// Run until the first repair was sent, then "restart".
	for i := 0; i < 50 && len(w.factsOf(run, fact.RepairSent)) == 0; i++ {
		if _, err := w.step(ctx, run); err != nil {
			t.Fatal(err)
		}
	}
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	tv := pr.Task("T01")
	// Every round fails differently, so the cap (2 repair rounds) decides.
	if tv.State != fact.StateHeld || tv.HoldReason != "repair budget exhausted" {
		t.Fatalf("T01: %+v", tv)
	}
	repairs := 0
	for _, r := range routes(w, run, "T01") {
		if r.Action == fact.ActRepair {
			repairs++
		}
	}
	if repairs != 2 {
		t.Fatalf("repair rounds %d, want 2 across the restart", repairs)
	}
	// BudgetGrant keeps the plan digest and releases the hold (AT76).
	before := pr.Run.PlanDigest
	if _, err := w.c.GrantBudget(ctx, "owner", engine.GrantBudgetCmd{ID: "g1", RunID: run, TaskID: "T01", Bucket: budget.Repair, Delta: 1, PlanDigest: before}); err != nil {
		t.Fatal(err)
	}
	pr, _ = w.c.Projection(ctx, run)
	if pr.Run.PlanDigest != before || !pr.Run.PlanApproved || pr.Task("T01").State != fact.StateImplementing {
		t.Fatalf("after grant: %+v %+v", pr.Run, pr.Task("T01"))
	}
}

// TestE2ECancel: no new reservations after a cancel (REQ-012, AT18).
func TestE2ECancel(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "3+3=6\n"}))
	t2 := task("T02", "after", "src/t02.txt")
	t2.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepCode}}
	run := w.start(w.plan(task("T01", "first", "src/t01.txt"), t2))
	for i := 0; i < 4; i++ {
		w.step(ctx, run)
	}
	if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "c1", RunID: run, Reason: "changed my mind"}); err != nil {
		t.Fatal(err)
	}
	before := len(w.factsOf(run, fact.DispatchReserved))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseCancelled || len(w.factsOf(run, fact.DispatchReserved)) != before || strings.Join(pr.Run.AllowedActions, ",") != fact.ActionCleanupRun {
		t.Fatalf("cancel: %+v", pr.Run)
	}
	if w.repo.Head() != w.base {
		t.Fatal("cancelled run touched main")
	}
}

// TestE2EDeferredRepairOnBlockedSession: a session waiting for input gets
// no repair brief until it is idle again (AT69, REQ-030).
func TestE2EDeferredRepairOnBlockedSession(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		c := "2+2=5\n"
		if turn > 0 {
			c = "2+2=4\n"
		}
		return done(writes(map[string]string{"src/t01.txt": c}))(turn, req)
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	for i := 0; i < 60 && len(w.factsOf(run, fact.RouteDecided)) == 0; i++ {
		w.step(ctx, run)
	}
	attempt := w.factsOf(run, fact.DispatchReserved)[0].AttemptID
	w.worker.state[attempt] = engine.SessionBlocked
	pr := w.settle(run)
	if len(w.worker.sends("T01")) != 1 || len(w.factsOf(run, fact.RepairDeferred)) != 1 || pr.Task("T01").WaitReason != "session_blocked" {
		t.Fatalf("deferred: sends %d, task %+v", len(w.worker.sends("T01")), pr.Task("T01"))
	}
	delete(w.worker.state, attempt)
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.worker.sends("T01")) != 2 {
		t.Fatalf("after idle: %s", pr.Run.Phase)
	}
}

// TestE2ERefTamperHolds: moving a run ref outside the managed run is
// detected at the next boundary (AT48, REQ-036).
func TestE2ERefTamperHolds(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "3+3=6\n"}))
	run := w.start(w.plan(task("T01", "one", "src/t01.txt"), task("T02", "two", "src/t02.txt")))
	for i := 0; i < 80 && len(w.factsOf(run, fact.IntegrationItemApplied)) == 0; i++ {
		w.step(ctx, run)
	}
	ref := "refs/ao/runs/" + run + "/integration"
	good := w.repo.Git("rev-parse", ref)
	w.repo.Git("update-ref", ref, w.base)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseHeld || pr.Run.WaitReason != "ref_tampered" {
		t.Fatalf("tamper: %+v", pr.Run)
	}
	// Resolving without repairing the ref holds again at the next check.
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "rh1", RunID: run, Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseHeld {
		t.Fatalf("unrepaired ref: %+v", pr.Run)
	}
	// The owner puts the ref back; the run continues.
	w.repo.Git("update-ref", ref, good)
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "rh2", RunID: run, Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after repair: %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
}

// TestE2EPreexistingFailureIsNotTaskFailure: a test failing on the base is
// reported, not repaired, and it reaches the final package as a risk
// (AT37, REQ-022, REQ-044).
func TestE2EPreexistingFailureIsNotTaskFailure(t *testing.T) {
	w := newWorld(t, 0, map[string]string{"src/legacy.txt": "2+2=5\n"})
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "3+3=6\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	if len(routes(w, run, "T01")) != 0 {
		t.Fatalf("a preexisting failure must not be routed: %+v", routes(w, run, "T01"))
	}
	v := payload[fact.ValidationPayload](t, w.factsOf(run, fact.ValidationCompleted)[0])
	var res validate.Result
	_ = json.Unmarshal(v.Result, &res)
	if v.Outcome != "pass" || res.Diff == nil || strings.Join(res.Diff.Preexisting, ",") != "src/legacy.txt::line1" {
		t.Fatalf("candidate validation: %+v", res.Diff)
	}
	var pkg finalpkg.Package
	if err := json.Unmarshal(payload[fact.FinalPackageBuiltPayload](t, w.factsOf(run, fact.FinalPackageBuilt)[0]).Package, &pkg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(pkg.Risk.Preexisting, ","), "src/legacy.txt::line1") {
		t.Fatalf("risk summary must list the preexisting failure: %+v", pkg.Risk)
	}
}

// TestE2EReviewFindingRepair: an accepted blocking finding is repaired;
// a misquoted finding is ignored (AT14, AT58).
func TestE2EReviewFindingRepair(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		c := "2+2=4\n9+0=9\n"
		if turn > 0 {
			c = "2+2=4\n"
		}
		return done(writes(map[string]string{"src/t01.txt": c}))(turn, req)
	}
	w.reviewer.fn = func(n int, req engine.ReviewRequest) review.Result {
		if n == 0 {
			return review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{
				{ID: "F1", Severity: "major", Path: "src/t01.txt", Line: 2, Quote: "9+0=9", Claim: "line 2 is out of scope of the goal"},
				{ID: "F2", Severity: "blocker", Path: "src/t01.txt", Line: 1, Quote: "7+7=14", Claim: "invented quote"},
			}}
		}
		return review.Result{Verdict: review.VerdictApprove}
	}
	run := w.start(w.plan(task("T01", "add only 2+2", "src/t01.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	rs := routes(w, run, "T01")
	if len(rs) != 1 || rs[0].Class != "F-REVIEW" {
		t.Fatalf("routes: %+v", rs)
	}
	brief := w.worker.sends("T01")[1].Instruction
	if !strings.Contains(brief, "F1") || strings.Contains(brief, "invented quote") {
		t.Fatalf("brief must carry F1 only:\n%s", brief)
	}
	if w.reviewer.calls[1].Brief.Mode != review.ModeDelta {
		t.Fatal("second review is a delta review")
	}
}

// TestE2EGateScopeAndSecret: out-of-scope changes are repaired; a secret
// blocks the candidate and holds the task (AT40, AT41).
func TestE2EGateScopeAndSecret(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		files := map[string]string{"src/t01.txt": "2+2=4\n"}
		if turn == 0 {
			files["docs/notes.md"] = "notes\n"
		}
		return done(func(r engine.WorkerRequest) {
			writes(files)(r)
			if turn > 0 {
				_ = removeFile(r.Workspace, "docs/notes.md")
			}
		})(turn, req)
	}
	key := "-----BEGIN " + "PRIVATE KEY-----"
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "3+3=6\n", "src/key.pem": key + "\n"}))
	run := w.start(w.plan(task("T01", "scoped", "src/t01.txt"), task("T02", "leaks", "src/t02.txt", "src/*.pem")))
	pr := w.settle(run)
	if rs := routes(w, run, "T01"); len(rs) == 0 || rs[0].Class != "F-SCOPE" || rs[0].Action != fact.ActRepair {
		t.Fatalf("T01 routes: %+v", rs)
	}
	if pr.Task("T01").State != fact.StateIntegrated {
		t.Fatalf("T01: %+v", pr.Task("T01"))
	}
	tv := pr.Task("T02")
	if tv.State != fact.StateHeld || tv.HoldClass != "F-INTEGRITY" || !strings.Contains(tv.HoldReason, "secret") {
		t.Fatalf("T02: %+v", tv)
	}
	frozen := w.factsOf(run, fact.CandidateFrozen)
	for _, f := range frozen {
		if f.TaskID == "T02" && payload[fact.CandidateFrozenPayload](t, f).Commit != "" {
			t.Fatal("a secret must not produce a candidate commit")
		}
	}
}

// TestE2ERulesDigestNotEchoed: a worker that does not echo the guidance
// digest is not adopted (AT57).
func TestE2ERulesDigestNotEchoed(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		writes(map[string]string{"src/t01.txt": "2+2=4\n"})(req)
		return engine.WorkerOutcome{Status: fact.ReportDone, DurationMS: 1000}
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	ad := w.factsOf(run, fact.AdoptionDecided)
	if len(ad) != 1 || payload[fact.AdoptionDecidedPayload](t, ad[0]).Adopt || pr.Task("T01").State != fact.StateHeld {
		t.Fatalf("adoption must be refused: %+v", pr.Task("T01"))
	}
}

// TestE2EApplyDirtyOverlapThenA3: dirty user files block A1; the owner
// picks A3 and gets a result branch (AT61 pre-check, D17).
func TestE2EApplyDirtyOverlapThenA3(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/base.txt": "1+1=2\n5+5=10\n"}))
	run := w.start(w.plan(task("T01", "extend base", "src/base.txt")))
	w.settle(run)
	w.repo.Write("src/base.txt", "1+1=2\n# my unsaved edit\n")
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	pr := w.settle(run)
	if pr.Run.Applied || !strings.Contains(pr.Run.ApplyFailed, "uncommitted changes") {
		t.Fatalf("A1 pre-check: %+v", pr.Run)
	}
	if h := pr.Run.ApplyHint; h == nil || h.Kind != fact.ApplyHintOtherMode || h.Mode != "A3" || !strings.Contains(h.Text, "refs/heads/ao/result/"+run) {
		t.Fatalf("hint after the pre-check: %+v", h)
	}
	branch := pr.Run.ResultBranch
	if branch != "refs/heads/ao/result/"+run {
		t.Fatalf("the run names the result branch %q", branch)
	}
	if err := w.approveApply(run, "A3"); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if !pr.Run.Applied || w.repo.Git("rev-parse", branch) != pr.Run.Manifest.Tip || w.repo.Head() != w.base {
		t.Fatalf("A3: %+v", pr.Run)
	}
	// The applied run still names the branch the apply made.
	if pr.Run.ResultBranch != branch || pr.Run.ApplyApproved == nil || pr.Run.ApplyApproved.Mode != "A3" {
		t.Fatalf("applied as A3: branch %q, approval %+v", pr.Run.ResultBranch, pr.Run.ApplyApproved)
	}
	if !strings.Contains(w.repo.Git("diff"), "my unsaved edit") {
		t.Fatal("the owner's edit must be untouched")
	}
}

// TestE2EReopenContract: the owner reopens a producer after integration;
// the producer changes its contract, so the consumer is marked stale,
// reopened and replaced in the manifest (AT43 second half, REQ-037).
func TestE2EReopenContract(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		spec := "add(a, b)\n"
		if turn > 0 {
			spec = "add(a, b, c)\n"
		}
		return done(writes(map[string]string{"api/spec.txt": spec}))(turn, req)
	}
	w.worker.scripts["T02"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		return done(writes(map[string]string{"src/t02.txt": []string{"3+3=6\n", "3+3+0=6\n"}[min(turn, 1)]}))(turn, req)
	}
	t1 := task("T01", "define the add contract", "api/**")
	t1.Produces = []string{"A1"}
	t2 := task("T02", "use the add contract", "src/t02.txt")
	t2.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepContract, Artifact: "A1"}}
	p := w.plan(t1, t2)
	p.Artifacts = []plan.Artifact{{ID: "A1", Kind: "api", Producer: "T01", Paths: []string{"api/**"}}}
	run := w.start(p)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	firstPkg := pr.Run.FinalPackage.Digest
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: "re1", RunID: run, TaskID: "T01",
		ExpectedSeq: pr.Task("T01").LastSeq, Reason: "add needs a third operand"}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after reopen: %s %s %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	stale := w.factsOf(run, fact.StaleMarked)
	if len(stale) != 1 || stale[0].TaskID != "T02" {
		t.Fatalf("stale: %+v", stale)
	}
	var replaced []string
	for _, f := range w.factsOf(run, fact.ManifestRebuilt) {
		replaced = append(replaced, payload[fact.IntegrationPayload](t, f).Replaced...)
	}
	if strings.Join(replaced, ",") != "T01,T02" {
		t.Fatalf("replaced: %v", replaced)
	}
	tip := pr.Run.Manifest.Tip
	if w.file(tip, "api/spec.txt") != "add(a, b, c)" || w.file(tip, "src/t02.txt") != "3+3+0=6" {
		t.Fatal("tip must hold the new contract and the reworked consumer")
	}
	if n := strings.Count(w.repo.Git("log", "--format=%s", w.base+".."+tip), "\n") + 1; n != 2 {
		t.Fatalf("a replaced item keeps one commit per task, got %d", n)
	}
	if pr.Run.FinalPackage.Digest == firstPkg {
		t.Fatal("a new final package is required")
	}
	// The consumer's second attempt starts from a tip with the new contract.
	res := w.factsOf(run, fact.DispatchReserved)
	last := res[len(res)-1]
	if last.TaskID != "T02" || w.file(payload[fact.DispatchReservedPayload](t, last).BaseSHA, "api/spec.txt") != "add(a, b, c)" {
		t.Fatalf("consumer rework base: %+v", last)
	}
	// The old package can no longer be approved.
	_, err := w.c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "old", RunID: run, PackageDigest: firstPkg,
		ExpectedTargetSHA: w.base})
	if !errors.Is(err, engine.ErrStalePrecondition) {
		t.Fatalf("stale package approval: %v", err)
	}
}
