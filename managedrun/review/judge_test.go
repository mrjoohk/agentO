package review_test

import (
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

func states(ds []review.Disposition) string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Finding.ID+" "+d.State)
	}
	return strings.Join(out, ", ")
}

func ids(fs []review.Finding) string {
	var out []string
	for _, f := range fs {
		out = append(out, f.ID)
	}
	return strings.Join(out, ", ")
}

// A review of a new candidate is the one re-review of what the worker disputed
// (B12 F76): what it repeats stands, the rest is settled. What it says of
// anything else, under whatever ID, stays a finding.
func TestJudgeDisputed(t *testing.T) {
	const quote = "limit := baseline * 2 // milliseconds"
	prior := []review.Disposition{
		{Finding: review.Finding{ID: "F1", Severity: review.SevMajor, Path: "src/a.go", Line: 3, Quote: quote, Claim: "looser than before"}, State: review.StateDisputed, WorkerResponse: "allowed"},
		{Finding: review.Finding{ID: "F2", Severity: review.SevMajor, Path: "src/b.go", Line: 1, Quote: "x := 1", Claim: "wrong"}, State: review.StateAccepted}}
	at := func(id, sev, path, quote, claim string) review.Finding {
		return review.Finding{ID: id, Severity: sev, Path: path, Line: 9, Quote: quote, Claim: claim}
	}
	for _, tt := range []struct {
		name          string
		found         []review.Finding
		judged, rests string
	}{
		{"left out", nil, "F1 RESOLVED", ""},
		{"the same", []review.Finding{at("F1", "major", "src/a.go", quote, "looser than before")}, "F1 UNRESOLVED", ""},
		{"in other words", []review.Finding{at("F1", "BLOCKER", `.\src\a.go`, "limit := baseline * 2", "still looser")}, "F1 UNRESOLVED", ""},
		{"under another ID", []review.Finding{at("F7", "major", "src/a.go", "limit  :=  baseline * 2 // milliseconds", "too loose")}, "F1 UNRESOLVED", ""},
		{"without a place", []review.Finding{{ID: "F1", Severity: "major", Claim: "still"}}, "F1 UNRESOLVED", ""},
		{"lighter", []review.Finding{at("F1", "minor", "src/a.go", quote, "could be tighter")}, "F1 RESOLVED", "F1"},
		{"the ID used again for another defect", []review.Finding{at("F1", "major", "src/a.go", "return nil // no error", "hides the error")}, "F1 RESOLVED", "F1"},
		{"the ID used again in another file", []review.Finding{at("F1", "major", "src/b.go", quote, "looser than before")}, "F1 RESOLVED", "F1"},
		{"a quote that is anywhere", []review.Finding{at("F3", "major", "src/a.go", "limit", "never read")}, "F1 RESOLVED", "F3"},
		{"both", []review.Finding{at("F3", "major", "src/b.go", "x := 1", "wrong still"), at("F1", "major", "src/a.go", quote, "looser than before")}, "F1 UNRESOLVED", "F3"},
	} {
		judged, rest := review.JudgeDisputed(prior, review.Result{Verdict: review.VerdictChanges, Findings: tt.found})
		if states(judged) != tt.judged || ids(rest.Findings) != tt.rests || rest.Findings == nil || rest.Verdict != review.VerdictChanges {
			t.Errorf("%s: judged %q, rest %q", tt.name, states(judged), ids(rest.Findings))
		}
		if judged[0].WorkerResponse != "allowed" || prior[0].State != review.StateDisputed {
			t.Errorf("%s: the response is lost or the input changed", tt.name)
		}
	}
	judged, rest := review.JudgeDisputed(prior[1:], review.Result{Findings: []review.Finding{at("F2", "major", "src/b.go", "x := 1", "wrong")}})
	if len(judged) != 0 || len(rest.Findings) != 1 {
		t.Fatalf("nothing was disputed: %v, %v", judged, rest)
	}
}

// A disagreement stays for the owner through later reviews, which do not
// repeat it, as long as what it quotes is there.
func TestKeepUnresolved(t *testing.T) {
	r, c := snapshot(t)
	of := func(id, state, path, quote string) review.Disposition {
		return review.Disposition{Finding: review.Finding{ID: id, Severity: review.SevMajor, Path: path, Line: 1, Quote: quote, Claim: id}, State: state}
	}
	prior := []review.Disposition{of("F1", review.StateUnresolved, "src/calc.go", "return a - b"), of("F2", review.StateUnresolved, "src/calc.go", "return a * b"),
		of("F3", review.StateUnresolved, "src/gone.go", "x"), of("F4", review.StateResolved, "src/calc.go", "return a - b"),
		of("F5", review.StateAccepted, "src/calc.go", "return a - b"), of("F6", review.StateUnresolved, "src/calc.go", "func Add(a, b int) int {")}
	tri := review.Triaged{Dispositions: []review.Disposition{of("N1", review.StateUnresolved, "src/calc.go", "func Add(a, b int) int {")}}
	if err := review.KeepUnresolved(ctx, r.Runner, r.Dir, c, prior, &tri); err != nil {
		t.Fatal(err)
	}
	if got := states(tri.Dispositions); got != "N1 UNRESOLVED, F1 UNRESOLVED" || tri.Blocking {
		t.Fatalf("kept: %s", got)
	}
}
