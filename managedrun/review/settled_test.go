package review_test

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// A finding that a dispute re-review already judged keeps that judgement
// when a later review raises it again under another ID.
func TestCarrySettled(t *testing.T) {
	f := func(id, sev, path, quote string) review.Finding {
		return review.Finding{ID: id, Severity: sev, Path: path, Line: 1, Quote: quote, Claim: "claim of " + id}
	}
	settled := []review.Disposition{
		{Finding: f("F1", review.SevBlocker, "src/a.txt", "2+2=4"), State: review.StateUnresolved, WorkerResponse: "the goal asks for 2+2"},
		{Finding: f("F2", review.SevMajor, "src/b.txt", "x  :=  1"), State: review.StateResolved},
		{Finding: f("F3", review.SevMajor, "src/c.txt", "y := 2"), State: review.StateAccepted},    // repaired, never disputed
		{Finding: f("F4", review.SevMajor, "", ""), State: review.StateUnresolved},                 // nothing to match on
		{Finding: f("F5", review.SevMajor, "src/a.txt", "2+2=4"), State: review.StateResolved},     // a later judgement of the same text
		{Finding: f("F6", review.SevMinor, "src/d.txt", "z"), State: review.StateRejectedMisquote}, // not a dispute outcome
	}
	tri := review.Triaged{Verdict: review.VerdictChanges, Blocking: true, Dispositions: []review.Disposition{
		{Finding: f("N1", review.SevBlocker, "src/a.txt", "2+2=4"), State: review.StateAccepted}, // settled, latest: RESOLVED (F5)
		{Finding: f("N2", review.SevMajor, "src/b.txt", "x := 1"), State: review.StateAccepted},  // settled; spacing does not matter
		{Finding: f("N3", review.SevMajor, "src/c.txt", "y := 2"), State: review.StateAccepted},  // was only accepted: still a finding
		{Finding: f("N4", review.SevMajor, "src/e.txt", "2+2=4"), State: review.StateAccepted},   // the same text in another file
		{Finding: f("N5", review.SevMajor, "", ""), State: review.StateUnverifiable},             // not accepted: left alone
		{Finding: f("N6", review.SevMinor, "src/d.txt", "z"), State: review.StateAccepted},       // a misquote before is not a settlement
	}}
	review.CarrySettled(settled, &tri)
	want := []string{review.StateResolved, review.StateResolved, review.StateAccepted, review.StateAccepted, review.StateUnverifiable, review.StateAccepted}
	for i, d := range tri.Dispositions {
		if d.State != want[i] {
			t.Fatalf("%s: state %s, want %s", d.Finding.ID, d.State, want[i])
		}
	}
	if d := tri.Dispositions[0]; d.Reason != "settled in an earlier dispute as F5" || d.Finding.ID != "N1" {
		t.Fatalf("carried disposition %+v", d)
	}
	// N3 and N4 are accepted majors: the review still blocks.
	if !tri.Blocking {
		t.Fatal("accepted findings no longer block")
	}

	// Only settled findings left: nothing blocks, and the unresolved one
	// stays unresolved with the worker's answer.
	only := review.Triaged{Blocking: true, Dispositions: []review.Disposition{
		{Finding: f("N7", review.SevBlocker, "src/a.txt", "2+2=4"), State: review.StateAccepted},
	}}
	review.CarrySettled(settled[:1], &only)
	if only.Blocking || only.Dispositions[0].State != review.StateUnresolved || only.Dispositions[0].WorkerResponse != "the goal asks for 2+2" {
		t.Fatalf("carried unresolved dispute: %+v", only)
	}
	// Nothing settled: untouched.
	plain := review.Triaged{Blocking: true, Dispositions: []review.Disposition{{Finding: f("N8", review.SevBlocker, "src/a.txt", "2+2=4"), State: review.StateAccepted}}}
	review.CarrySettled(nil, &plain)
	if !plain.Blocking || plain.Dispositions[0].State != review.StateAccepted {
		t.Fatalf("without settlements: %+v", plain)
	}
}
