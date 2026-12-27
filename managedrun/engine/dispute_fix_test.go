package engine_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// disputing is a worker turn that writes files and rejects findings.
func disputing(status string, files map[string]string, ids ...string) script {
	return func(_ int, req engine.WorkerRequest) engine.WorkerOutcome {
		writes(files)(req)
		cs := []map[string]string{}
		for _, id := range ids {
			cs = append(cs, map[string]string{"artifact": id, "problem": id + " is what the goal asks for", "evidence": "plan goal"})
		}
		rep, _ := json.Marshal(map[string]any{"status": status, "summary": "s", "open_issues": []string{"the screen was not looked at"}, "contract_concerns": cs})
		return engine.WorkerOutcome{Status: status, Summary: "s", RulesDigest: rulesDigest, DurationMS: 1000, Report: rep}
	}
}

// turns plays one script after the other; the last one stays.
func turns(ss ...script) script {
	return func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		return ss[min(turn, len(ss)-1)](turn, req)
	}
}

// says is a reviewer that answers with these findings, one list per review.
func says(lists ...[]review.Finding) func(int, engine.ReviewRequest) review.Result {
	return func(n int, _ engine.ReviewRequest) review.Result {
		r := review.Result{Verdict: review.VerdictApprove, Findings: append([]review.Finding{}, lists[min(n, len(lists)-1)]...)}
		if len(r.Findings) > 0 {
			r.Verdict = review.VerdictChanges
		}
		return r
	}
}

func reviewStates(t *testing.T, w *world, run string) string {
	t.Helper()
	var out []string
	for _, f := range w.factsOf(run, fact.ReviewCompleted) {
		pl := payload[fact.ReviewCompletedPayload](t, f)
		var tri review.Triaged
		_ = json.Unmarshal(pl.Triaged, &tri)
		var ds []string
		for _, d := range tri.Dispositions {
			ds = append(ds, d.Finding.ID+" "+d.State)
		}
		out = append(out, pl.Mode+": "+strings.Join(ds, ", "))
	}
	return strings.Join(out, " | ")
}

var (
	sumWrong  = review.Finding{ID: "F1", Severity: review.SevMajor, Path: "src/t01.txt", Line: 1, Quote: "2+2=4", Claim: "should be 3+3"}
	noteWrong = review.Finding{ID: "F2", Severity: review.SevMajor, Path: "src/t01.txt", Line: 2, Quote: "a wrong note", Claim: "the note is wrong"}
)

const (
	firstTry = "2+2=4\na wrong note\n"
	noteOK   = "2+2=4\na right note\n"
)

// A worker that settles one finding and disputes another gets both judged by
// one review of its new candidate, whether it calls the work done or blocked:
// no repair round goes to a finding that is settled already (B12 F76).
func TestE2EDisputeWithAFixTakesOneReview(t *testing.T) {
	for _, tt := range []struct {
		name, status string
		second       []review.Finding
		states       string
		unresolved   string
		routes       string
	}{
		{"blocked, dropped", fact.ReportBlocked, nil, "full: F1 ACCEPTED, F2 ACCEPTED | delta: F1 RESOLVED", "", "F-REVIEW repair, F-DISPUTE re_review"},
		{"blocked, upheld", fact.ReportBlocked, []review.Finding{sumWrong}, "full: F1 ACCEPTED, F2 ACCEPTED | delta: F1 UNRESOLVED", "T01: F1: should be 3+3", "F-REVIEW repair, F-DISPUTE re_review"},
		{"done, dropped", fact.ReportDone, nil, "full: F1 ACCEPTED, F2 ACCEPTED | delta: F1 RESOLVED", "", "F-REVIEW repair"},
		{"done, upheld", fact.ReportDone, []review.Finding{sumWrong}, "full: F1 ACCEPTED, F2 ACCEPTED | delta: F1 UNRESOLVED", "T01: F1: should be 3+3", "F-REVIEW repair"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, 0, nil)
			w.worker.scripts["T01"] = turns(done(writes(map[string]string{"src/t01.txt": firstTry})), disputing(tt.status, map[string]string{"src/t01.txt": noteOK}, "F1"))
			w.reviewer.fn = says([]review.Finding{sumWrong, noteWrong}, tt.second)
			one := task("T01", "add 2+2", "src/t01.txt")
			one.Limits = plan.TaskLimits{RepairRounds: 1}
			run := w.start(w.plan(one))
			pr := w.settle(run)
			if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
				t.Fatalf("phase %s %s; routes %+v", pr.Run.Phase, pr.Run.WaitReason, routes(w, run, "T01"))
			}
			var rs []string
			for _, r := range routes(w, run, "T01") {
				rs = append(rs, r.Class+" "+r.Action)
			}
			if got := strings.Join(rs, ", "); got != tt.routes {
				t.Errorf("routes %q, want %q", got, tt.routes)
			}
			if got := reviewStates(t, w, run); got != tt.states {
				t.Errorf("reviews %q, want %q", got, tt.states)
			}
			if n := len(w.worker.sends("T01")); n != 2 {
				t.Errorf("%d turns", n)
			}
			b := w.reviewer.calls[1].Brief
			if len(b.Prior) != 2 || b.Prior[0].State != review.StateDisputed || !strings.Contains(b.Prior[0].WorkerResponse, "F1 is what the goal asks for") || b.Prior[1].State != review.StateAccepted {
				t.Errorf("the second review is told: %+v", b.Prior)
			}
			if got := w.file(pr.Run.Manifest.Tip, "src/t01.txt"); got != strings.TrimSuffix(noteOK, "\n") {
				t.Errorf("integrated: %q", got)
			}
			risk := packageRisk(t, w, run)
			if got := strings.Join(risk["unresolved_disputes"], "|"); got != tt.unresolved {
				t.Errorf("unresolved disputes %q", got)
			}
			// The dispute is the review's to judge, not a thing left open.
			if got := strings.Join(risk["open_issues"], "|"); got != "T01: the screen was not looked at" {
				t.Errorf("open issues %q", got)
			}
		})
	}
}

// What the review of the new candidate says beside the dispute holds the task
// as ever: a finding that was not settled, and a new one, be it under the ID
// of the disputed one. The dispute is not judged again.
func TestE2EDisputeWithAFixDoesNotHideAFinding(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = turns(done(writes(map[string]string{"src/t01.txt": firstTry})),
		disputing(fact.ReportBlocked, map[string]string{"src/t01.txt": "2+2=4\na wrong note\nwho wrote this\n"}, "F1"),
		done(writes(map[string]string{"src/t01.txt": noteOK})))
	unsigned := review.Finding{ID: "F1", Severity: review.SevMajor, Path: "src/t01.txt", Line: 3, Quote: "who wrote this", Claim: "not signed"}
	w.reviewer.fn = says([]review.Finding{sumWrong, noteWrong}, []review.Finding{sumWrong, unsigned, noteWrong}, nil)
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s; routes %+v", pr.Run.Phase, pr.Run.WaitReason, routes(w, run, "T01"))
	}
	// The third review does not repeat the disagreement, as it is told; the
	// owner still reads it.
	if got, want := reviewStates(t, w, run), "full: F1 ACCEPTED, F2 ACCEPTED | delta: F1 UNRESOLVED, F1 ACCEPTED, F2 ACCEPTED | delta: F1 UNRESOLVED"; got != want {
		t.Errorf("reviews %q, want %q", got, want)
	}
	if got := strings.Join(packageRisk(t, w, run)["unresolved_disputes"], "|"); got != "T01: F1: should be 3+3" {
		t.Errorf("unresolved disputes %q", got)
	}
	last := w.worker.sends("T01")[2].Instruction
	if !strings.Contains(last, "not signed") || !strings.Contains(last, "the note is wrong") || strings.Contains(last, "should be 3+3") {
		t.Errorf("the repair:\n%s", last)
	}
}

// A dispute outlives what comes between it and the review: a candidate that
// fails its validation and the repair of that, and a crash of the daemon.
func TestE2EDisputeWithAFixOutlivesAFailedValidationAndACrash(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = turns(done(writes(map[string]string{"src/t01.txt": firstTry})),
		disputing(fact.ReportBlocked, map[string]string{"src/t01.txt": noteOK + "1+1=3\n"}, "F1"),
		done(writes(map[string]string{"src/t01.txt": noteOK + "1+1=2\n"})))
	w.reviewer.fn = says([]review.Finding{sumWrong, noteWrong}, nil)
	frozen := 0
	cf := &crashFacts{MemStore: w.facts, when: func(f fact.Fact) bool {
		if f.Type == fact.CandidateFrozen {
			frozen++
		}
		return frozen == 2 // after the route of the dispute
	}}
	w.c = w.controllerWith(w.repo.Runner, cf, nil)
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	if !crashOnce(func() { _, _ = w.c.RunUntilSettled(ctx, run, 400) }) {
		t.Fatal("no crash")
	}
	w.c = w.controller(w.repo.Runner)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s; routes %+v", pr.Run.Phase, pr.Run.WaitReason, routes(w, run, "T01"))
	}
	rs := routes(w, run, "T01")
	if len(rs) != 3 || rs[1].Class != "F-DISPUTE" || !rs[1].Refreeze || rs[2].Class != "F-REGRESSION" {
		t.Fatalf("routes %+v", rs)
	}
	if got := reviewStates(t, w, run); got != "full: F1 ACCEPTED, F2 ACCEPTED | delta: F1 RESOLVED" {
		t.Errorf("reviews %q", got)
	}
	if n := len(w.factsOf(run, fact.CandidateFrozen)); n != 3 {
		t.Errorf("%d candidates", n)
	}
}

// A dispute alone is judged on the candidate as it is. When that review could
// not be used, the next one is of the dispute too.
func TestE2EDisputeAloneIsJudgedAgainAfterAVoidReview(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = turns(done(writes(map[string]string{"src/t01.txt": "2+2=4\n"})), disputing(fact.ReportBlocked, nil, "F1"))
	w.reviewer.fn = says([]review.Finding{sumWrong}, nil)
	w.reviewer.fail = func(n int) error {
		if n == 1 {
			return errors.New("the reviewer went away")
		}
		return nil
	}
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s; routes %+v", pr.Run.Phase, pr.Run.WaitReason, routes(w, run, "T01"))
	}
	if got := reviewStates(t, w, run); got != "full: F1 ACCEPTED | dispute:  | dispute: F1 RESOLVED" {
		t.Errorf("reviews %q", got)
	}
	if rs := routes(w, run, "T01"); len(rs) != 3 || rs[1].Refreeze || rs[2].Refreeze {
		t.Errorf("routes %+v", rs)
	}
	if n := len(w.factsOf(run, fact.CandidateFrozen)); n != 1 {
		t.Errorf("%d candidates", n)
	}
}

// The work tree of a disputing worker is read with git, so the git
// configuration it shares with the repository is checked before that. Once the
// owner has settled it the task goes on, and the dispute is judged.
func TestE2EDisputeWithAChangedGitConfigurationIsHeld(t *testing.T) {
	w := newWorld(t, 0, nil)
	marker := filepath.Join(w.dataDir, "filter-ran")
	w.worker.scripts["T01"] = turns(done(writes(map[string]string{"src/t01.txt": firstTry})), func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		w.repo.GitIn(req.Workspace, "config", "filter.ao.clean", "sh -c 'touch "+filepath.ToSlash(marker)+"; cat'")
		return disputing(fact.ReportBlocked, map[string]string{"src/t01.txt": noteOK, ".gitattributes": "* filter=ao\n"}, "F1")(turn, req)
	}, func(turn int, req engine.WorkerRequest) engine.WorkerOutcome {
		_ = removeFile(req.Workspace, ".gitattributes")
		return done(writes(map[string]string{"src/t01.txt": noteOK}))(turn, req)
	})
	w.reviewer.fn = says([]review.Finding{sumWrong, noteWrong}, nil)
	run := w.start(w.plan(task("T01", "add 2+2", "src/t01.txt")))
	pr := w.settle(run)
	if tv := pr.Task("T01"); tv.State != fact.StateHeld || !strings.HasPrefix(tv.HoldReason, fact.HoldPushGuard) {
		t.Fatalf("T01 %s: %s", tv.State, tv.HoldReason)
	}
	if rs := routes(w, run, "T01"); len(rs) != 1 || len(w.reviewer.calls) != 1 {
		t.Fatalf("routes %+v, %d reviews", rs, len(w.reviewer.calls))
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the worker's filter ran in the orchestrator's git")
	}
	w.repo.Git("config", "--unset", "filter.ao.clean")
	if _, err := w.c.ResolveHold(ctx, "owner", engine.ResolveHoldCmd{ID: "fixed", RunID: run, TaskID: "T01", Decision: fact.DecisionRetry}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s %s; routes %+v; %s", pr.Run.Phase, pr.Run.WaitReason, routes(w, run, "T01"), standing(pr))
	}
	if got := reviewStates(t, w, run); got != "full: F1 ACCEPTED, F2 ACCEPTED | delta: F1 RESOLVED" {
		t.Errorf("reviews %q", got)
	}
}
