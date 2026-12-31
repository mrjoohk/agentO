package engine_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
	"github.com/aoagents/agent-orchestrator/managedrun/router"
)

func kinds(reqs []engine.WorkerRequest) string {
	var ks []string
	for _, r := range reqs {
		ks = append(ks, r.Kind)
	}
	return strings.Join(ks, ",")
}

// TestE2EStallRequestsReportOnce: a worker that goes idle without a
// completion report gets one report request, then the task is held; no
// repair round is charged (AT73).
func TestE2EStallRequestsReportOnce(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(int, engine.WorkerRequest) engine.WorkerOutcome {
		return engine.WorkerOutcome{Status: fact.ReportNone, DurationMS: 1000}
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if tv.State != fact.StateHeld || !strings.Contains(tv.HoldReason, "without a completion report twice") {
		t.Fatalf("T01: %+v", tv)
	}
	if got := kinds(w.worker.sends("T01")); got != "start,report_request" {
		t.Fatalf("sends: %s", got)
	}
	for _, r := range routes(w, run, "T01") {
		if r.Class != "F-STALL" || r.Bucket != "" {
			t.Fatalf("route: %+v", r)
		}
	}
}

// A turn the owner cut short in the worker's session (a command that hung) is
// no finished work: the worker is told to finish it, not to change nothing
// more, and the run goes on without a hold. Cut short again, the task is held
// for the owner (B12 F87). A turn that ended with a report says nothing of it.
func TestE2EInterruptedTurnIsFinished(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			return engine.WorkerOutcome{Status: fact.ReportNone, Interrupted: true, DurationMS: 1000}
		}
		out := done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
		out.Interrupted = true
		return out
	}
	w.worker.scripts["T02"] = func(int, engine.WorkerRequest) engine.WorkerOutcome {
		return engine.WorkerOutcome{Status: fact.ReportNone, Interrupted: true, DurationMS: 1000}
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt"), task("T02", "add too", "src/t02.txt")))
	pr := w.settle(run)
	sends := w.worker.sends("T01")
	if tv := pr.Task("T01"); tv.State != fact.StateIntegrated || kinds(sends) != "start,report_request" {
		t.Fatalf("T01: %+v, sends %s", tv, kinds(sends))
	}
	for _, want := range []string{"남은 일을 마저 끝낸 뒤 보고해라", router.CommandRule, "## 보고 형식"} {
		if !strings.Contains(sends[1].Instruction, want) {
			t.Fatalf("no %q in %s", want, sends[1].Instruction)
		}
	}
	if strings.Contains(sends[1].Instruction, "코드는 더 바꾸지 말고") || !strings.Contains(sends[0].Instruction, router.CommandRule) {
		t.Fatalf("instructions %s\n%s", sends[0].Instruction, sends[1].Instruction)
	}
	if r := routes(w, run, "T01"); len(r) != 1 || r[0].Reason != "the worker's turn was cut short in its session" || r[0].Bucket != "" {
		t.Fatalf("routes %+v", r)
	}
	var cut []bool
	for _, f := range w.factsOf(run, fact.CompletionReported) {
		if f.TaskID == "T01" {
			cut = append(cut, payload[fact.CompletionReportedPayload](t, f).Interrupted)
		}
	}
	if !slices.Equal(cut, []bool{true, false}) {
		t.Fatalf("turns of T01 cut short: %v", cut)
	}
	if tv := pr.Task("T02"); tv.State != fact.StateHeld || !strings.Contains(tv.HoldReason, "without a completion report twice") {
		t.Fatalf("T02: %+v", tv)
	}
}

// TestE2EQuotaWaitsAndResumes: a subscription limit opens the account
// breaker; no new task starts on that account until the announced reset,
// then the waiting task resumes in its own attempt (AT52, D09: no paid API).
func TestE2EQuotaWaitsAndResumes(t *testing.T) {
	w := newWorld(t, 0, nil)
	var resetAt time.Time
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			resetAt = w.clock().Add(10 * time.Minute)
			return engine.WorkerOutcome{Status: fact.ReportBlocked, Signal: "quota", ResetAt: &resetAt, DurationMS: 1000}
		}
		return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
	}
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "3+3=6\n"}))
	w.worker.scripts["T03"] = done(writes(map[string]string{"src/t03.txt": "4+4=8\n"}))
	run := w.start(w.plan(task("T01", "one", "src/t01.txt"), task("T02", "two", "src/t02.txt"), task("T03", "three", "src/t03.txt")))
	pr := w.settle(run)
	if tv := pr.Task("T01"); tv.State != fact.StateHeld || tv.HoldReason != fact.ActWaitQuota {
		t.Fatalf("T01: %+v", tv)
	}
	if tv := pr.Task("T03"); tv.State != fact.StateBlocked || tv.WaitReason != "quota:worker-cli" {
		t.Fatalf("T03 must not start on a limited account: %+v", tv)
	}
	if pr.Task("T02").State != fact.StateIntegrated || pr.Run.Breakers["worker-cli"] != fact.BreakerLimited {
		t.Fatalf("T02 %s, breaker %v", pr.Task("T02").State, pr.Run.Breakers)
	}
	// The breaker opened with the completion report itself: one fact, no
	// window between the report and the breaker.
	if n := len(w.factsOf(run, fact.ProviderLimited)); n != 0 {
		t.Fatalf("separate breaker facts: %d", n)
	}
	for _, r := range routes(w, run, "T01") {
		if r.Bucket != "" {
			t.Fatalf("waiting for a quota is not a repair: %+v", r)
		}
	}
	// Time passes beyond the announced reset.
	for !w.clock().After(resetAt) {
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("after reset: %s %s %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	sends := w.worker.sends("T01")
	if len(sends) != 2 || sends[1].AttemptID != sends[0].AttemptID || !strings.Contains(sends[1].Instruction, "구독 한도가 풀렸다") {
		t.Fatalf("T01 resumes in its attempt: %+v", sends)
	}
	if pl := payload[fact.ProviderLimitedPayload](t, w.factsOf(run, fact.ProviderLimited)[0]); pl.State != fact.BreakerNormal {
		t.Fatalf("reset: %+v", pl)
	}
	if sends[0].RequestID == "" || sends[0].RequestID == sends[1].RequestID {
		t.Fatalf("request ids: %q %q", sends[0].RequestID, sends[1].RequestID)
	}
}

// TestE2EOwnerResumesQuotaWait: without a reset time the owner decides;
// retrying the task closes the breaker (REQ-045).
func TestE2EOwnerResumesQuotaWait(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			return engine.WorkerOutcome{Status: fact.ReportBlocked, Signal: "quota", DurationMS: 1000}
		}
		return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	if pr.Task("T01").HoldReason != fact.ActWaitQuota {
		t.Fatalf("T01: %+v", pr.Task("T01"))
	}
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "r", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Breakers["worker-cli"] != fact.BreakerNormal {
		t.Fatalf("resume: %s %v", pr.Run.Phase, pr.Run.Breakers)
	}
}

// TestE2EContextRotates: a context limit rotates the session within the
// attempt and charges the rotation budget, not repair (AT53).
func TestE2EContextRotates(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			writes(map[string]string{"src/t01.txt": "2+2=4\n"})(req)
			return engine.WorkerOutcome{Status: fact.ReportBlocked, Signal: "context", DurationMS: 1000}
		}
		return done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))(turn, req)
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	rs := routes(w, run, "T01")
	if len(rs) != 1 || rs[0].Class != "F-CONTEXT" || rs[0].Action != fact.ActRotate || rs[0].Bucket != budget.Rotation {
		t.Fatalf("routes: %+v", rs)
	}
	if got := kinds(w.worker.sends("T01")); got != "start,rotate" {
		t.Fatalf("sends: %s", got)
	}
	// The new session has not read what the one before was told of the time a
	// validation takes (B12 F88).
	if got := w.worker.sends("T01")[1].Instruction; !strings.Contains(got, checkTimeTitle) {
		t.Errorf("the new session is told:\n%s", got)
	}
}

// TestE2EReviewerTamperInvalidates: a reviewer that edits its snapshot work
// tree makes its own review invalid; nothing is adopted on it (AT59). The
// same candidate is reviewed once more; a second review that cannot be used
// stops the task for the owner.
func TestE2EReviewerTamperInvalidates(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.reviewer.fn = func(n int, req engine.ReviewRequest) review.Result {
		_ = os.WriteFile(filepath.Join(req.Workspace, "src", "t01.txt"), []byte("2+2=5\n"), 0o644)
		return review.Result{Verdict: review.VerdictApprove}
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	rc := w.factsOf(run, fact.ReviewCompleted)
	if len(rc) != 2 || payload[fact.ReviewCompletedPayload](t, rc[0]).Valid || payload[fact.ReviewCompletedPayload](t, rc[1]).Valid {
		t.Fatalf("both reviews must be invalid: %+v", rc)
	}
	if tv := pr.Task("T01"); tv.State != fact.StateHeld || !strings.Contains(tv.HoldReason, "could not be used twice") || len(w.factsOf(run, fact.AdoptionDecided)) != 0 {
		t.Fatalf("T01: %+v", tv)
	}
	rs := routes(w, run, "T01")
	if len(rs) != 2 || rs[0].Class != "F-REVIEW-VOID" || rs[0].Action != fact.ActReReview || rs[1].Class != "F-REVIEW-VOID" || rs[1].Action != fact.ActHold {
		t.Fatalf("routes: %+v", rs)
	}
	// The worker is not asked to repair anything: the candidate was not judged.
	if len(w.worker.sent) != 1 {
		t.Fatalf("worker turns: %d", len(w.worker.sent))
	}
}

// A review that could not be used once is not the end of the task: the same
// candidate gets one more review, from the start (a void review is not a
// prior review), and is adopted on that one.
func TestE2EVoidReviewIsRepeatedOnce(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	w.reviewer.fn = func(n int, req engine.ReviewRequest) review.Result {
		if n == 0 {
			_ = os.WriteFile(filepath.Join(req.Workspace, "src", "t01.txt"), []byte("2+2=5\n"), 0o644)
		}
		return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}
	}
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	rc := w.factsOf(run, fact.ReviewCompleted)
	if len(rc) != 2 {
		t.Fatalf("reviews: %d", len(rc))
	}
	first, second := payload[fact.ReviewCompletedPayload](t, rc[0]), payload[fact.ReviewCompletedPayload](t, rc[1])
	if first.Valid || !second.Valid || second.Mode != review.ModeFull || second.Snapshot != first.Snapshot || second.ReviewID == first.ReviewID {
		t.Fatalf("reviews %+v / %+v", first, second)
	}
	rs := routes(w, run, "T01")
	if len(rs) != 1 || rs[0].Class != "F-REVIEW-VOID" || rs[0].Action != fact.ActReReview {
		t.Fatalf("routes: %+v", rs)
	}
	ad := w.factsOf(run, fact.AdoptionDecided)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(ad) != 1 || !payload[fact.AdoptionDecidedPayload](t, ad[0]).Adopt || len(w.worker.sent) != 1 {
		t.Fatalf("run %s %s, adoption %+v, worker turns %d", pr.Run.Phase, pr.Run.WaitReason, ad, len(w.worker.sent))
	}
	// The second review's work tree was a fresh one of the same snapshot.
	if len(w.reviewer.calls) != 2 || w.reviewer.calls[0].Workspace == w.reviewer.calls[1].Workspace {
		t.Fatalf("review work trees: %+v", w.reviewer.calls)
	}
}

func contractPlan(w *world) *plan.Plan {
	t1 := task("T01", "define the add contract", "api/**")
	t1.Produces = []string{"A1"}
	t2 := task("T02", "use the add contract", "src/t02.txt")
	t2.DependsOn = []plan.Dependency{{Task: "T01", Kind: plan.DepContract, Artifact: "A1"}}
	p := w.plan(t1, t2)
	p.Artifacts = []plan.Artifact{{ID: "A1", Kind: "api", Producer: "T01", Paths: []string{"api/**"}}}
	return p
}

// TestE2EContractDefectReopensProducer: a consumer stops on a contract
// defect with evidence; the producer is reopened in the same plan version
// (charged to the producer's reopen budget) and the consumer continues
// after the producer is re-integrated (AT42, REQ-037).
func TestE2EContractDefectReopensProducer(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		spec := "add(a, b)\n"
		if turn > 0 {
			spec = "add(a, b, c)\n"
		}
		return done(writes(map[string]string{"api/spec.txt": spec}))(turn, req)
	}
	w.worker.scripts["T02"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		if turn == 0 {
			report, _ := json.Marshal(map[string]any{"status": "blocked", "contract_concerns": []map[string]string{
				{"artifact": "A1", "problem": "add takes two operands, the requirement needs three", "evidence": "REQ-02"}}})
			return engine.WorkerOutcome{Status: fact.ReportBlocked, Summary: "contract defect", RulesDigest: rulesDigest, Report: report, DurationMS: 1000}
		}
		return done(writes(map[string]string{"src/t02.txt": "1+2+3=6\n"}))(turn, req)
	}
	run := w.start(contractPlan(w))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	rs := routes(w, run, "T02")
	if len(rs) != 1 || rs[0].Class != "F-CONTRACT" || rs[0].Action != fact.ActReopenProducer {
		t.Fatalf("T02 routes: %+v", rs)
	}
	var reopened []string
	for _, f := range w.factsOf(run, fact.TaskReopened) {
		pl := payload[fact.TaskReopenedPayload](t, f)
		reopened = append(reopened, f.TaskID+":"+pl.Bucket)
	}
	if strings.Join(reopened, ",") != "T01:reopen,T02:" {
		t.Fatalf("reopened: %v", reopened)
	}
	if pr.Run.PlanDigest != payload[fact.PlanApprovedPayload](t, w.factsOf(run, fact.PlanApproved)[0]).PlanDigest {
		t.Fatal("the plan version must not change")
	}
	tip := pr.Run.Manifest.Tip
	if w.file(tip, "api/spec.txt") != "add(a, b, c)" || w.file(tip, "src/t02.txt") != "1+2+3=6" {
		t.Fatal("tip must hold the fixed contract and the consumer")
	}
	if len(w.worker.sends("T01")) != 2 || len(w.worker.sends("T02")) != 2 {
		t.Fatalf("sends T01 %d T02 %d", len(w.worker.sends("T01")), len(w.worker.sends("T02")))
	}
}

// TestE2EReopenWithoutContractChange: a producer re-adopted with the same
// contract digest leaves its contract consumers alone (AT43 first half).
func TestE2EReopenWithoutContractChange(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		files := map[string]string{"api/spec.txt": "add(a, b)\n"}
		if turn > 0 {
			files["api/README.txt"] = "notes only\n"
		}
		return done(writes(files))(turn, req)
	}
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "1+2=3\n"}))
	p := contractPlan(w)
	p.Artifacts[0].Paths = []string{"api/spec.txt"}
	run := w.start(p)
	pr := w.settle(run)
	if _, err := w.c.ReopenTask(ctx, "owner", engine.ReopenTaskCmd{ID: "re", RunID: run, TaskID: "T01", Reason: "add notes"}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.StaleMarked)) != 0 || len(w.worker.sends("T02")) != 1 {
		t.Fatalf("consumer must stay: phase %s, stale %d, T02 sends %d", pr.Run.Phase, len(w.factsOf(run, fact.StaleMarked)), len(w.worker.sends("T02")))
	}
	if w.file(pr.Run.Manifest.Tip, "api/README.txt") != "notes only" {
		t.Fatal("the producer's new change is integrated")
	}
}

// TestE2EScopeExtensionApproved: the worker asks for one more path; the
// owner approves it without changing the plan digest, the task continues in
// its attempt, and the final package lists the extension (D11, AT40).
func TestE2EScopeExtensionApproved(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		writes(map[string]string{"src/t01.txt": "2+2=4\n", "docs/t01.md": "how 2+2 works\n"})(req)
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", RulesDigest: rulesDigest, DurationMS: 1000,
			ScopeExtension: []string{"docs/t01.md"}}
	}
	run := w.start(w.plan(task("T01", "add with a note", "src/t01.txt")))
	pr := w.settle(run)
	tv := pr.Task("T01")
	if tv.State != fact.StateHeld || tv.HoldReason != fact.ActRequestScopeExtension {
		t.Fatalf("T01: %+v", tv)
	}
	digestBefore := pr.Run.PlanDigest
	if _, err := w.c.ApproveScopeExtension(ctx, "owner", engine.ApproveScopeExtensionCmd{ID: "x", RunID: run, TaskID: "T01",
		Paths: []string{"docs/t01.md"}, PlanDigest: zeroDigest}); !errors.Is(err, engine.ErrStalePrecondition) {
		t.Fatalf("stale digest: %v", err)
	}
	if _, err := w.c.ApproveScopeExtension(ctx, "owner", engine.ApproveScopeExtensionCmd{ID: "y", RunID: run, TaskID: "T01",
		Paths: []string{"/abs/path"}, PlanDigest: digestBefore}); !errors.Is(err, engine.ErrInvalidCommand) {
		t.Fatalf("bad pattern: %v", err)
	}
	if _, err := w.c.ApproveScopeExtension(ctx, "owner", engine.ApproveScopeExtensionCmd{ID: "z", RunID: run, TaskID: "T01",
		Paths: []string{"docs/t01.md"}, PlanDigest: digestBefore, ExpectedSeq: tv.LastSeq}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.PlanDigest != digestBefore {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	sends := w.worker.sends("T01")
	if len(sends) != 2 || sends[1].AttemptID != sends[0].AttemptID || !strings.Contains(sends[1].Instruction, "범위 확장이 승인되었다") {
		t.Fatalf("T01 continues in its attempt: %d sends", len(sends))
	}
	if w.file(pr.Run.Manifest.Tip, "docs/t01.md") != "how 2+2 works" {
		t.Fatal("the extended path is integrated")
	}
	var pkg struct {
		Risk struct {
			ScopeExtensions []string `json:"scope_extensions"`
		} `json:"risk"`
	}
	_ = json.Unmarshal(payload[fact.FinalPackageBuiltPayload](t, w.factsOf(run, fact.FinalPackageBuilt)[0]).Package, &pkg)
	if strings.Join(pkg.Risk.ScopeExtensions, ",") != "T01: docs/t01.md" {
		t.Fatalf("package scope extensions: %v", pkg.Risk.ScopeExtensions)
	}
}
