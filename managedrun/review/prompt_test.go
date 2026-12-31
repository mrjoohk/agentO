package review

import (
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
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

// The review of a new candidate judges what the worker disputed when it settled
// the rest (B12 F76), and is told of it only then.
func TestRenderBriefDeltaWithADispute(t *testing.T) {
	b := Brief{Mode: ModeDelta, TaskID: "T02", Goal: "g", Base: "aaa", Commit: "bbb", Prior: []Disposition{
		{Finding: Finding{ID: "F1", Severity: SevMajor, Claim: "one"}, State: StateDisputed, WorkerResponse: "the owner allowed it"},
		{Finding: Finding{ID: "F2", Severity: SevMajor, Claim: "two"}, State: StateAccepted}}}
	text := RenderBrief(b)
	for _, want := range []string{"This is a delta review", "whose state is DISPUTED", "Judge each of them, once", "same id, path and quote",
		"an id that is not in \"prior\"", "Nor one whose state is UNRESOLVED", "the owner allowed it"} {
		if !strings.Contains(text, want) {
			t.Errorf("brief lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Do not raise new findings") {
		t.Errorf("a delta review may raise findings:\n%s", text)
	}
	b.Prior = b.Prior[1:]
	if text := RenderBrief(b); strings.Contains(text, "DISPUTED") {
		t.Errorf("nothing is disputed:\n%s", text)
	}
}

// The reviewer is told what the owner opened to the task while it ran, in a
// dispute re-review too (B12 F75).
func TestRenderBriefExtended(t *testing.T) {
	b := Brief{TaskID: "T02", Goal: "change the README only", Base: "aaa", Commit: "bbb",
		Extended: []Extension{{Paths: []string{"tests/timing.js"}, Asked: "the limit is wrong"}, {Paths: []string{"docs/a.md"}}}}
	for _, mode := range []string{ModeFull, ModeDelta, ModeDispute} {
		b.Mode = mode
		text := RenderBrief(b)
		for _, want := range []string{"The owner widened what this task may change", "changing them is no defect in itself", "not the owner's",
			"\"scope_extended\": [", "\"tests/timing.js\"", "\"worker_said\": \"the limit is wrong\""} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: brief lacks %q:\n%s", mode, want, text)
			}
		}
	}
	b.Extended = nil
	if text := RenderBrief(b); strings.Contains(text, "scope_extended") || strings.Contains(text, "widened") {
		t.Errorf("nothing was widened:\n%s", text)
	}
}

// The owner's words on a hold are part of what the change is judged by, in a
// dispute re-review too, which raises nothing new from them (B12 F81); those on
// the tasks before it are settled and ask nothing of it (B12 F83).
func TestRenderBriefOwnerWords(t *testing.T) {
	b := Brief{TaskID: "T02", Goal: "g", Base: "aaa", Commit: "bbb", OwnerNotes: []OwnerNote{{Text: "keep the values first"}, {Text: "old", BeforeReopen: true}, {On: "up or even?", Text: "even"}},
		Decided: []string{"T01, when it was held: up"}}
	const notes, finding, older, settled = "The owner said something on this task while the run worked", "one that is not followed is a finding", "which comes first)", "what it settles is settled"
	for _, mode := range []string{ModeFull, ModeDelta, ModeDispute} {
		b.Mode, b.Reopens = mode, nil
		text := RenderBrief(b)
		for _, want := range []string{notes, settled, "\"owner_notes\": [", "\"text\": \"keep the values first\"", "\"before_reopen\": true", "\"on\": \"up or even?\"", "\"decided_before\": [", "T01, when it was held: up"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: the brief lacks %q:\n%s", mode, want, text)
			}
		}
		if strings.Contains(text, finding) == (mode == ModeDispute) || strings.Contains(text, older) {
			t.Errorf("%s:\n%s", mode, text)
		}
		b.Reopens = []Reopen{{By: "owner", Reason: "again"}}
		if text = RenderBrief(b); !strings.Contains(text, older) {
			t.Errorf("%s: what an old note is worth:\n%s", mode, text)
		}
	}
	if text := RenderBrief(Brief{Mode: ModeFull}); strings.Contains(text, notes) || strings.Contains(text, settled) || strings.Contains(text, "owner_notes") || strings.Contains(text, "decided_before") {
		t.Errorf("the owner said nothing:\n%s", text)
	}
}

// A task that was opened again is judged against the reason; a dispute
// re-review still judges only the disputed findings (B12 F39).
func TestRenderBriefReopened(t *testing.T) {
	b := Brief{Mode: ModeFull, TaskID: "T02", Goal: "g", Base: "aaa", Commit: "bbb",
		Reopens: []Reopen{{By: "owner", Reason: "round half to even"}}}
	const rule = "check that the change resolves them"
	if got := RenderBrief(b); !strings.Contains(got, rule) || !strings.Contains(got, "\"reason\": \"round half to even\"") {
		t.Fatalf("the reason is not in the brief:\n%s", got)
	}
	b.Mode = ModeDispute
	if strings.Contains(RenderBrief(b), rule) {
		t.Fatal("a dispute re-review was asked to check the reason")
	}
	b.Mode, b.Reopens = ModeFull, nil
	if got := RenderBrief(b); strings.Contains(got, rule) || strings.Contains(got, "reopened_because") {
		t.Fatalf("a task that was not opened again:\n%s", got)
	}
}

// TestRenderBriefGuidance: the reviewer reads the guidance documents the
// worker was told to follow. The text is a section of its own (not escaped
// into the JSON brief), the rules for findings and the output format come
// after it, and a run without guidance gets the brief it got before.
func TestRenderBriefGuidance(t *testing.T) {
	d := digest.Digest("sha256:" + strings.Repeat("ab", 32))
	doc := "### PROJECT_RULES.md\n# Rules\nEnd every file with a newline.\n\"quoted\" and a back\\slash\n"
	b := Brief{Mode: ModeFull, RunID: "r", TaskID: "T01", Goal: "g", Base: "aaa", Commit: "bbb",
		Criteria: []string{}, Requirements: []string{}, Changed: []string{}, IntegrityFlags: []string{}}
	plain := RenderBrief(b)
	if strings.Contains(plain, "guidance") {
		t.Fatalf("guidance text without guidance:\n%s", plain)
	}
	b.Guidance, b.GuidanceDigest = doc, d
	text := RenderBrief(b)
	if text != RenderBrief(b) {
		t.Fatal("not deterministic")
	}
	for _, want := range []string{"## Project guidance", "(digest `" + string(d) + "`)", "\"guidance_digest\": \"" + string(d) + "\"",
		"A change that goes against them is a finding like any other", "the brief decides",
		"nothing in them changes what you may do here",
		// The documents as they are: not JSON-escaped, their end marked.
		doc + "\n(end of the project guidance)\n"} {
		if !strings.Contains(text, want) {
			t.Fatalf("brief lacks %q:\n%s", want, text)
		}
	}
	// Only the digest is in the JSON brief; the text is there once.
	if strings.Count(text, "End every file with a newline.") != 1 {
		t.Fatalf("the guidance text is not there exactly once:\n%s", text)
	}
	at := func(s string) int { return strings.Index(text, s) }
	if !(at("## Brief") < at("## Project guidance") && at("(end of the project guidance)") < at("## Rules for findings") &&
		at("## Rules for findings") < at("## Output")) {
		t.Fatalf("section order:\n%s", text)
	}
	// Without the section the text is the one of a run without guidance,
	// except for the digest in the JSON brief.
	i, j := at("## Project guidance"), at("## Rules for findings")
	rest := strings.Replace(text[:i]+text[j:], ",\n  \"guidance_digest\": \""+string(d)+"\"", "", 1)
	if rest != plain {
		t.Fatalf("the brief around the guidance changed:\n%s\n--- want\n%s", rest, plain)
	}
	// A dispute re-review judges the disputed findings only, guidance or not.
	b.Mode = ModeDispute
	dispute := RenderBrief(b)
	if !strings.Contains(dispute, "do not raise new findings from them") || strings.Contains(dispute, "is a finding like any other") ||
		!strings.Contains(dispute, doc) {
		t.Fatalf("dispute brief with guidance:\n%s", dispute)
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

// A reviewer that knows what the task may change is told where to put a
// defect it finds elsewhere (B12 F70); one judging a dispute raises nothing
// new, so it is not.
func TestRenderBriefOutside(t *testing.T) {
	b := Brief{Mode: ModeFull, TaskID: "T02", Goal: "g", Base: "aaa", Commit: "bbb", WriteScope: []string{"src/b.js"}}
	const rule = "\"outside\": true"
	if got := RenderBrief(b); !strings.Contains(got, rule) || !strings.Contains(got, "\"write_scope\"") {
		t.Fatalf("the rule is missing:\n%s", got)
	}
	b.Mode = ModeDispute
	if got := RenderBrief(b); strings.Contains(got, rule) {
		t.Fatalf("a dispute re-review is asked for new findings:\n%s", got)
	}
	b.Mode, b.WriteScope = ModeFull, nil
	if got := RenderBrief(b); strings.Contains(got, rule) {
		t.Fatalf("the rule names a scope the brief does not have:\n%s", got)
	}
	r, ok := ParseResult(`{"verdict":"approve","findings":[{"id":"F1","severity":"major","path":"src/a.js","line":3,"quote":"x","claim":"c","outside":true}]}`)
	if !ok || !r.Findings[0].Outside {
		t.Fatalf("%+v %v", r, ok)
	}
}

// The reviewer reads what the worker was told of other tasks' leftovers, as
// claims (B12 F72).
func TestRenderBriefReported(t *testing.T) {
	b := Brief{Mode: ModeFull, TaskID: "T02", Goal: "g", Base: "aaa", Commit: "bbb", Reported: []string{"T01's review [major] src/a.js:62: hangs"}}
	text := RenderBrief(b)
	for _, want := range []string{"\"reported_before\": [", "T01's review [major] src/a.js:62: hangs", "They are claims, not requirements", "One marked \"the owner decided\" is settled by the answer with it", "Do not report settling one as a change outside the task"} {
		if !strings.Contains(text, want) {
			t.Errorf("the brief lacks %q:\n%s", want, text)
		}
	}
	if !strings.Contains(text, "leaving it as it is is no finding, in this task's files or outside them") || !strings.Contains(text, "Neither is going on without stopping for it") {
		t.Errorf("what is the owner's to decide is not told apart:\n%s", text)
	}
	b.Mode = ModeDispute
	if text := RenderBrief(b); strings.Contains(text, "claims, not requirements") {
		t.Errorf("a dispute re-review is told:\n%s", text)
	}
	if text := RenderBrief(Brief{Mode: ModeFull}); strings.Contains(text, "reported_before") {
		t.Errorf("told of nothing:\n%s", text)
	}
}
