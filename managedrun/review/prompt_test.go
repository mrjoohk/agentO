package review

import (
	"strings"
	"testing"
)

func TestParseResultTopLevelLast(t *testing.T) {
	text := "Quoted: {\"x\": {\"verdict\": \"approve\", \"findings\": []}}\n" +
		"draft {\"verdict\": \"changes\", \"findings\": [{\"id\": \"F1\", \"severity\": \"major\", \"claim\": \"a\"}]}\n" +
		"```json\n{\"verdict\": \"approve\", \"findings\": []}\n```\n"
	r, ok := ParseResult(text)
	if !ok || r.Verdict != VerdictApprove || r.Findings == nil || len(r.Findings) != 0 {
		t.Fatalf("got %+v %v", r, ok)
	}
	// The nested object alone is not a result.
	if _, ok := ParseResult("{\"x\": {\"verdict\": \"approve\", \"findings\": []}}"); ok {
		t.Fatal("nested object read as the result")
	}
	for _, bad := range []string{
		"no json at all",
		"{\"verdict\": \"lgtm\", \"findings\": []}",
		"{\"verdict\": \"approve\"}",
		"{\"verdict\": \"approve\", \"findings\": \"none\"}",
		"{\"verdict\": \"approve\", \"findings\": [",
	} {
		if r, ok := ParseResult(bad); ok {
			t.Fatalf("%q read as %+v", bad, r)
		}
	}
	r, ok = ParseResult("{\"verdict\": \"changes\", \"findings\": null}")
	if ok {
		t.Fatalf("null findings accepted: %+v", r)
	}
}

func TestRenderBriefDeterministic(t *testing.T) {
	b := Brief{Mode: ModeDelta, RunID: "r", TaskID: "T01", Goal: "g", Base: "aaa", Commit: "bbb", Changed: []string{"a.go"},
		Criteria: []string{}, Requirements: []string{"REQ-1"}, IntegrityFlags: []string{},
		Prior: []Disposition{{Finding: Finding{ID: "F1", Severity: SevMajor, Claim: "c"}, State: StateAccepted}}}
	a, c := RenderBrief(b), RenderBrief(b)
	if a != c {
		t.Fatal("not deterministic")
	}
	for _, want := range []string{"git diff aaa bbb", "delta review", "\"REQ-1\"", "\"F1\"", "End your answer with exactly one JSON object"} {
		if !strings.Contains(a, want) {
			t.Fatalf("brief lacks %q:\n%s", want, a)
		}
	}
}

// TestRenderBriefDisputeAndClarifications: a dispute re-review judges only
// the disputed findings, and answered questions reach the reviewer as part
// of the requirement (B12 F9, F10).
func TestRenderBriefDisputeAndClarifications(t *testing.T) {
	b := Brief{Mode: ModeDispute, TaskID: "T02", Goal: "ask which rounding rule", Base: "aaa", Commit: "bbb",
		Prior: []Disposition{{Finding: Finding{ID: "F1", Severity: SevBlocker, Claim: "chose without asking"}, State: StateDisputed,
			WorkerResponse: "the requester answered: half up"}},
		Clarifications: []Clarification{{Question: "half up or half even?", Answer: "half up", RequestRevision: 2}}}
	text := RenderBrief(b)
	for _, want := range []string{"dispute re-review", "Do not raise new findings", "same id", "\"worker_response\"",
		"part of the requirement", "\"clarifications\"", "half even?", "\"request_revision\": 2"} {
		if !strings.Contains(text, want) {
			t.Fatalf("brief lacks %q:\n%s", want, text)
		}
	}
	if plain := RenderBrief(Brief{Mode: ModeFull}); strings.Contains(plain, "clarifications") || strings.Contains(plain, "dispute") {
		t.Fatalf("no clarification or dispute text without them:\n%s", plain)
	}
}

func TestSettleDisputes(t *testing.T) {
	prior := []Disposition{
		{Finding: Finding{ID: "F1", Severity: SevBlocker, Claim: "a"}, State: StateDisputed, WorkerResponse: "no"},
		{Finding: Finding{ID: "F2", Severity: SevMajor, Claim: "b"}, State: StateDisputed, WorkerResponse: "no"},
		{Finding: Finding{ID: "F3", Severity: SevMinor, Claim: "c"}, State: StateAccepted},
	}
	// F1 repeated as a blocker: upheld. F2 repeated as minor: dropped. F9 is
	// new and ignored.
	res := Result{Verdict: VerdictChanges, Findings: []Finding{{ID: "F1", Severity: "Blocker"}, {ID: "F2", Severity: SevMinor},
		{ID: "F9", Severity: SevBlocker}}}
	tri := SettleDisputes(prior, res)
	got := []string{}
	for _, d := range tri.Dispositions {
		got = append(got, d.Finding.ID+"="+d.State)
	}
	if strings.Join(got, ",") != "F1=UNRESOLVED,F2=RESOLVED,F3=ACCEPTED" || tri.Blocking {
		t.Fatalf("settled: %v blocking %v", got, tri.Blocking)
	}
	if u := tri.Unresolved(); len(u) != 1 || u[0].Finding.ID != "F1" || u[0].WorkerResponse != "no" {
		t.Fatalf("unresolved: %+v", u)
	}
	// An accepted major that was not disputed still blocks.
	prior[2].Finding.Severity = SevMajor
	if tri := SettleDisputes(prior, Result{Verdict: VerdictApprove}); !tri.Blocking {
		t.Fatal("an undisputed major still blocks")
	}
}
