package review_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

var ctx = context.Background()

func snapshot(t *testing.T) (*gittest.Repo, string) {
	r := gittest.New(t)
	r.Write("src/calc.go", "package calc\n\nfunc Add(a, b int) int {\n\treturn a - b\n}\n")
	return r, r.Commit("calc")
}

func TestTriageMisquote(t *testing.T) {
	r, c := snapshot(t)
	tr, err := review.Triage(ctx, r.Runner, r.Dir, c, review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{
		{ID: "F1", Severity: "major", Path: "src/calc.go", Line: 4, Quote: "return a * b", Claim: "wrong operator"},
		{ID: "F2", Severity: "blocker", Path: "src/missing.go", Line: 1, Quote: "x", Claim: "?"},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Blocking || tr.Dispositions[0].State != review.StateRejectedMisquote || tr.Dispositions[1].State != review.StateRejectedMisquote {
		t.Fatalf("misquotes: %+v", tr)
	}
}

func TestTriageWhitespaceTolerant(t *testing.T) {
	r, c := snapshot(t)
	tr, err := review.Triage(ctx, r.Runner, r.Dir, c, review.Result{Findings: []review.Finding{
		// Off by one line and with different spacing: still the same quote.
		{ID: "F1", Severity: "Major", Path: "src/calc.go", Line: 5, Quote: "return   a - b", Claim: "Add subtracts"},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !tr.Blocking || tr.Dispositions[0].State != review.StateAccepted || tr.Dispositions[0].Finding.Severity != review.SevMajor {
		t.Fatalf("tolerant match: %+v", tr)
	}
	if len(tr.Accepted()) != 1 {
		t.Fatal("accepted list")
	}
}

func TestTriageUnverifiable(t *testing.T) {
	r, c := snapshot(t)
	tr, _ := review.Triage(ctx, r.Runner, r.Dir, c, review.Result{Findings: []review.Finding{
		{ID: "F1", Severity: "blocker", Claim: "design is wrong"},
		{ID: "F2", Severity: "nit", Claim: "naming"},
	}}, nil)
	if tr.Blocking || tr.Dispositions[0].State != review.StateUnverifiable || tr.Dispositions[1].State != review.StateAccepted {
		t.Fatalf("unverifiable: %+v", tr)
	}
}

func TestCheckIntegrity(t *testing.T) {
	r, c := snapshot(t)
	ws := filepath.Join(t.TempDir(), "review")
	if err := gitx.WorktreeAdd(ctx, r.Runner, r.Dir, ws, c, ""); err != nil {
		t.Fatal(err)
	}
	if err := review.CheckIntegrity(ctx, r.Runner, ws, c); err != nil {
		t.Fatalf("clean: %v", err)
	}
	gittest.WriteFile(t, ws, "src/calc.go", "package calc\n")
	if err := review.CheckIntegrity(ctx, r.Runner, ws, c); !errors.Is(err, review.ErrTampered) {
		t.Fatalf("modified: %v", err)
	}
	r.GitIn(ws, "checkout", "-q", "--", ".")
	r.GitIn(ws, "commit", "-q", "--allow-empty", "-m", "moved")
	if err := review.CheckIntegrity(ctx, r.Runner, ws, c); !errors.Is(err, review.ErrTampered) {
		t.Fatalf("HEAD moved: %v", err)
	}
}

func TestDisputeLifecycle(t *testing.T) {
	tr := review.Triaged{Dispositions: []review.Disposition{
		{Finding: review.Finding{ID: "F1", Severity: review.SevMajor}, State: review.StateAccepted},
		{Finding: review.Finding{ID: "F2", Severity: review.SevMajor}, State: review.StateAccepted},
	}}
	if err := review.Dispute(&tr.Dispositions[0], "the spec says subtraction"); err != nil {
		t.Fatal(err)
	}
	if err := review.Dispute(&tr.Dispositions[1], "no"); err != nil {
		t.Fatal(err)
	}
	review.Rereview(&tr.Dispositions[0], true)
	review.Rereview(&tr.Dispositions[1], false)
	tr.Recompute()
	if tr.Blocking || len(tr.Unresolved()) != 1 || tr.Dispositions[1].State != review.StateResolved {
		t.Fatalf("dispute: %+v", tr)
	}
	if err := review.Rereview(&tr.Dispositions[0], true); err == nil {
		t.Fatal("re-review happens once")
	}
}

// Reviewer paths in Windows form or with "./" are matched; odd paths do
// not break the triage (review G9).
func TestTriageReviewerPaths(t *testing.T) {
	r := gittest.New(t)
	r.Write("src/a b.go", "package a\nfunc A() {}\n")
	commit := r.Commit("snapshot")
	res := review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{
		{ID: "F1", Severity: review.SevMajor, Path: "src\\a b.go", Line: 2, Quote: "func A() {}", Claim: "windows path"},
		{ID: "F2", Severity: review.SevMajor, Path: "./src/a b.go", Line: 2, Quote: "func A() {}", Claim: "dot path"},
		{ID: "F3", Severity: review.SevMajor, Path: "no such file.go", Line: 1, Quote: "x", Claim: "missing with a space"},
		{ID: "F4", Severity: review.SevMajor, Path: "src/a.go\nother", Line: 1, Quote: "x", Claim: "line break"},
		{ID: "F5", Severity: review.SevMajor, Path: "C:/abs/a.go", Line: 1, Quote: "x", Claim: "absolute"},
	}}
	tri, err := review.Triage(ctx, r.Runner, r.Dir, commit, res, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{review.StateAccepted, review.StateAccepted, review.StateRejectedMisquote, review.StateRejectedMisquote, review.StateRejectedMisquote}
	for i, d := range tri.Dispositions {
		if d.State != want[i] {
			t.Errorf("%s: %s (%s)", d.Finding.ID, d.State, d.Reason)
		}
	}
}

// A defect in what the task may not change is noted for the owner and holds
// nothing back (B12 F70). The mark helps only there: on the task's own file it
// is ignored, or a reviewer could wave the task's defect through.
func TestTriageOutside(t *testing.T) {
	r := gittest.New(t)
	r.Write("src/calc.go", "package calc\n\nfunc Add(a, b int) int {\n\treturn a - b\n}\n")
	r.Write("src/own.go", "package calc\n\nvar X = 1\n")
	c := r.Commit("c")
	res := review.Result{Verdict: review.VerdictChanges, Findings: []review.Finding{
		{ID: "F1", Severity: "major", Path: "src/calc.go", Line: 4, Quote: "return a - b", Claim: "Add subtracts", Outside: true},
		{ID: "F2", Severity: "major", Path: "src/calc.go", Line: 4, Quote: "return a * b", Claim: "a misquote", Outside: true},
		{ID: "F3", Severity: "major", Claim: "no place given", Outside: true},
		{ID: "F4", Severity: "minor", Path: "src/calc.go", Line: 4, Quote: "return a - b", Claim: "not marked"},
	}}
	own := func(p string) bool { return p == "src/own.go" }
	tr, err := review.Triage(ctx, r.Runner, r.Dir, c, res, own)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{review.StateOutside, review.StateRejectedMisquote, review.StateOutside, review.StateAccepted}
	for i, d := range tr.Dispositions {
		if d.State != want[i] {
			t.Errorf("%s: %s (%s), want %s", d.Finding.ID, d.State, d.Reason, want[i])
		}
	}
	if tr.Blocking || len(tr.Outside()) != 2 || tr.Outside()[0].ID != "F1" {
		t.Fatalf("blocking %v, outside %+v", tr.Blocking, tr.Outside())
	}
	mine := review.Finding{ID: "F5", Severity: "major", Path: "src/own.go", Line: 3, Quote: "var X = 1", Claim: "wrong value", Outside: true}
	for name, o := range map[string]func(string) bool{"own file": own, "nobody says what is its own": nil} {
		tr, err := review.Triage(ctx, r.Runner, r.Dir, c, review.Result{Findings: []review.Finding{mine}}, o)
		if err != nil {
			t.Fatal(err)
		}
		if !tr.Blocking || tr.Dispositions[0].State != review.StateAccepted || tr.Dispositions[0].Finding.Outside {
			t.Errorf("%s: %+v", name, tr.Dispositions[0])
		}
	}
}
