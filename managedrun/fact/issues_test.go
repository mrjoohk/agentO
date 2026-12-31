package fact

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// said are open issues as a report says them; one that starts with "!" is for
// the owner to decide.
func said(texts ...string) (out []OpenIssue) {
	for _, s := range texts {
		text, decide := strings.CutPrefix(s, "!")
		out = append(out, OpenIssue{Text: text, Decide: decide})
	}
	return out
}

func TestReportedIssues(t *testing.T) {
	for _, tt := range []struct {
		name, status, report string
		want                 []string
	}{
		{"strings", ReportDone, `{"open_issues":["not looked at in a browser"," a\n b ","",null]}`, []string{"not looked at in a browser", "a b"}},
		{"the same twice", ReportDone, `{"open_issues":["x","x"]}`, []string{"x"}},
		{"not a list", ReportDone, `{"open_issues":"one thing"}`, []string{"one thing"}},
		{"objects", ReportDone, `{"open_issues":[{"artifact":"src/a.js:3","problem":"rounds down","evidence":"0.29*100"},{"note":"n"}]}`,
			[]string{"src/a.js:3: rounds down (0.29*100)", `{"note":"n"}`}},
		{"a concern of finished work", ReportDone, `{"open_issues":[],"contract_concerns":[{"artifact":"A1","problem":"odd"}]}`, []string{"A1: odd"}},
		{"a dispute is the run's to decide", ReportBlocked, `{"open_issues":["o"],"contract_concerns":[{"artifact":"F1","problem":"wrong"}]}`, []string{"o"}},
		{"a dispute along with finished work", ReportDone, `{"open_issues":["o"],"contract_concerns":[{"artifact":"F2","problem":"wrong"},{"artifact":"A1","problem":"odd"},"loose"]}`,
			[]string{"o", "A1: odd", "loose"}},
		{"nothing", ReportDone, `{"open_issues":[],"contract_concerns":[]}`, nil},
		{"for the owner to decide", ReportDone, `{"owner_decisions":["REQ-05 is not kept"," a\n b "],"open_issues":["o"],"contract_concerns":[{"artifact":"A1","problem":"odd"}]}`,
			[]string{"!REQ-05 is not kept", "!a b", "o", "A1: odd"}},
		{"a decision said twice", ReportDone, `{"open_issues":["x","y"],"owner_decisions":["x"]}`, []string{"!x", "y"}},
		{"one decision without a list", ReportBlocked, `{"owner_decisions":"which one"}`, []string{"!which one"}},
		{"no decision", ReportDone, `{"owner_decisions":[],"open_issues":["o"]}`, []string{"o"}},
		{"no list of decisions", ReportDone, `{"owner_decisions":null,"open_issues":["o"]}`, []string{"o"}},
		{"empty object", ReportDone, `{"open_issues":[{}]}`, nil},
		{"no report", ReportDone, ``, nil},
		{"not JSON", ReportDone, `oops`, nil},
	} {
		if got := ReportedIssues(tt.status, json.RawMessage(tt.report), map[string]bool{"F2": true}); !reflect.DeepEqual(got, said(tt.want...)) {
			t.Errorf("%s: %+v, want %+v", tt.name, got, said(tt.want...))
		}
	}
	var many []string
	for i := 0; i < 30; i++ {
		many = append(many, strings.Repeat("가", 600)+string(rune('a'+i)), strings.Repeat("x", i+1))
	}
	raw, _ := json.Marshal(map[string]any{"open_issues": many, "owner_decisions": []string{"the owner's"}})
	got := ReportedIssues(ReportDone, raw, nil)
	// What the owner has to decide is not what is left out of a long list.
	if len(got) != maxOpenIssues || got[0].Text != "the owner's" || !got[0].Decide || len([]rune(got[1].Text)) != maxOpenIssueText+1 || got[1].Decide {
		t.Fatalf("%d issues, the first %+v, the second of %d characters", len(got), got[0], len([]rune(got[1].Text)))
	}
}

// A report says what is left open only when it has the list, were it empty,
// and each of the two lists speaks for itself only.
func TestNotReplaced(t *testing.T) {
	for report, want := range map[string][]string{`{"open_issues":[]}`: {"!d"}, `{"open_issues":["a"]}`: {"!d"}, `{"open_issues":"a"}`: {"!d"},
		`{"open_issues":null}`: {"!d", "o"}, `{"summary":"s"}`: {"!d", "o"}, `oops`: {"!d", "o"}, ``: {"!d", "o"},
		`{"owner_decisions":[]}`: {"o"}, `{"owner_decisions":["x"],"open_issues":null}`: {"o"}, `{"owner_decisions":null,"open_issues":[]}`: {"!d"},
		`{"owner_decisions":[],"open_issues":[]}`: nil} {
		if got := notReplaced(said("!d", "o"), json.RawMessage(report)); !reflect.DeepEqual(got, said(want...)) {
			t.Errorf("%q: %+v, want %+v", report, got, said(want...))
		}
	}
}

// Since when something waits for the owner's decision stays the same while the
// worker says its list again, and starts anew once nothing was left (B12 F86).
func TestDeriveDecideSince(t *testing.T) {
	p, l := onePlan(), newLedger(t)
	report := func(text string) {
		l.add(RepairSent, "T01", "a1", RepairSentPayload{Round: 1, OpenTold: true})
		l.add(CompletionReported, "T01", "a1", CompletionReportedPayload{Status: ReportDone, Report: json.RawMessage(text)})
	}
	answer := func(decision, text string) {
		l.add(DecisionAnswered, "T01", "", DecisionAnsweredPayload{Decision: decision, Answer: text})
	}
	l.start(p)
	l.add(DispatchReserved, "T01", "a1", DispatchReservedPayload{N: 1})
	l.add(AttemptStarted, "T01", "a1", AttemptStartedPayload{Workspace: "/ws"})
	last := func() int64 { return l.derive(p).Run.LastSeq }
	want := func(when string, since int64) {
		t.Helper()
		tv := l.derive(p).Tasks[0]
		if tv.DecideSince != since || slices.Contains(tv.AllowedActions, ActionAnswerDecision) != slices.ContainsFunc(tv.OpenIssues, func(i OpenIssue) bool { return i.Decide }) {
			t.Fatalf("%s: since %d, want %d, may %v: %+v", when, tv.DecideSince, since, tv.AllowedActions, tv.OpenIssues)
		}
	}
	report(`{"open_issues":["o"],"owner_decisions":[]}`)
	want("nothing for the owner", 0)
	report(`{"open_issues":["o"],"owner_decisions":["a","b"]}`)
	first := last()
	want("two decisions", first)
	report(`{"open_issues":["o"],"owner_decisions":["a, in other words","b"]}`)
	want("said again", first)
	answer("a", "yes")
	want("one that is no longer said", first)
	answer("o", "yes")
	answer("b", "no")
	want("one answered", first)
	answer("a, in other words", "yes")
	want("both answered", 0)
	tv := l.derive(p).Tasks[0]
	if got := tv.OpenIssues; !reflect.DeepEqual(got, []OpenIssue{{Text: "a, in other words", Decide: true, Answer: "yes"}, {Text: "b", Decide: true, Answer: "no"}, {Text: "o"}}) {
		t.Fatalf("%+v", got)
	}
	report(`{"open_issues":[],"owner_decisions":["c"]}`)
	want("another one", last())
	if got := l.derive(p).Tasks[0].OpenIssues; !reflect.DeepEqual(got, []OpenIssue{{Text: "c", Decide: true}, {Text: "a, in other words", Decide: true, Answer: "yes"}, {Text: "b", Decide: true, Answer: "no"}}) {
		t.Fatalf("what was decided stays: %+v", got)
	}
	// One of an earlier report, not said again, is decided like the others.
	l.add(RepairSent, "T01", "a1", RepairSentPayload{Round: 1})
	l.add(CompletionReported, "T01", "a1", CompletionReportedPayload{Status: ReportDone, Report: json.RawMessage(`{"owner_decisions":[]}`)})
	since := l.derive(p).Tasks[0].DecideSince
	answer("c", "yes")
	if tv := l.derive(p).Tasks[0]; since == 0 || tv.DecideSince != 0 || tv.OpenIssues[0].Text != "c" || tv.OpenIssues[0].Earlier || tv.OpenIssues[0].Answer != "yes" {
		t.Fatalf("since %d, then %+v", since, tv.OpenIssues)
	}
	// The task is opened again: its next worker says what is open then.
	report(`{"owner_decisions":["d"]}`)
	want("before it is opened again", last())
	l.add(TaskReopened, "T01", "", TaskReopenedPayload{Reason: "once more"})
	if tv := l.derive(p).Tasks[0]; tv.DecideSince != 0 || slices.Contains(tv.AllowedActions, ActionAnswerDecision) {
		t.Fatalf("opened again: since %d, %v", tv.DecideSince, tv.AllowedActions)
	}
	l.add(CancelRequested, "", "", nil)
	if pr := l.derive(p); !pr.Run.DecisionsClosed || slices.Contains(pr.Tasks[0].AllowedActions, ActionAnswerDecision) {
		t.Fatalf("a run that is over takes no decision: %+v", pr.Tasks[0].AllowedActions)
	}
}

// The next report's list stands for all that was open only when the
// instruction said so (B12 F78); the reports of an earlier ledger, and of one
// whose instruction was too long to say it, are put together as they were.
func TestDeriveOpenIssuesAfterAnInstruction(t *testing.T) {
	report := func(text string) CompletionReportedPayload {
		return CompletionReportedPayload{Status: ReportDone, Report: json.RawMessage(text)}
	}
	for _, tt := range []struct {
		name, report string
		told         bool
		want         []OpenIssue
	}{
		{"told", `{"open_issues":["b is still open"]}`, true, []OpenIssue{{Text: "b is still open"}}},
		{"told, nothing left", `{"open_issues":[]}`, true, nil},
		{"told, no list", `{"summary":"s"}`, true, []OpenIssue{{Text: "a", Earlier: true}, {Text: "b", Earlier: true}}},
		{"told, one is the owner's now", `{"open_issues":[],"owner_decisions":["b"]}`, true, []OpenIssue{{Text: "b", Decide: true}}},
		{"not told, one is the owner's now", `{"open_issues":["a"],"owner_decisions":["b"]}`, false, []OpenIssue{{Text: "b", Decide: true}, {Text: "a"}}},
		{"not told", `{"open_issues":["b is still open"]}`, false, []OpenIssue{{Text: "b is still open"}, {Text: "a", Earlier: true}, {Text: "b", Earlier: true}}},
	} {
		p, l := onePlan(), newLedger(t)
		l.start(p)
		l.add(DispatchReserved, "T01", "a1", DispatchReservedPayload{N: 1})
		l.add(AttemptStarted, "T01", "a1", AttemptStartedPayload{Workspace: "/ws"})
		l.add(CompletionReported, "T01", "a1", report(`{"open_issues":["a","b"]}`))
		l.add(CandidateFrozen, "T01", "a1", CandidateFrozenPayload{N: 1, Commit: "c1", Outcome: GatePass})
		l.add(ValidationCompleted, "T01", "a1", ValidationPayload{Commit: "c1", Outcome: "fail"})
		l.add(RouteDecided, "T01", "a1", RouteDecidedPayload{Class: "F-REGRESSION", Action: ActRepair, Bucket: "repair", Signature: "sha256:s"})
		l.add(RepairSent, "T01", "a1", RepairSentPayload{Round: 1, OpenTold: tt.told})
		l.add(CompletionReported, "T01", "a1", report(tt.report))
		if got := l.derive(p).Tasks[0].OpenIssues; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestBlockingFindings(t *testing.T) {
	got := blockingFindings(json.RawMessage(`{"dispositions":[{"finding":{"id":"F1","severity":"major"},"state":"ACCEPTED"},
		{"finding":{"id":"F2","severity":"minor"},"state":"ACCEPTED"},{"finding":{"id":"F3","severity":"blocker"},"state":"UNRESOLVED"},
		{"finding":{"id":"F4","severity":"blocker"},"state":"ACCEPTED"}]}`))
	if want := map[string]bool{"F1": true, "F4": true}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if got := blockingFindings(nil); len(got) != 0 {
		t.Fatalf("no review: %v", got)
	}
}

func TestMergeIssues(t *testing.T) {
	one := mergeIssues(nil, said("a", "b"))
	two := mergeIssues(one, said("b", "c"))
	if want := []OpenIssue{{Text: "b"}, {Text: "c"}, {Text: "a", Earlier: true}}; !reflect.DeepEqual(two, want) {
		t.Fatalf("%+v, want %+v", two, want)
	}
	// One that comes back is open again, not a thing of the past.
	if three := mergeIssues(two, said("a")); !reflect.DeepEqual(three[0], OpenIssue{Text: "a"}) || len(three) != 3 {
		t.Fatalf("%+v", three)
	}
	if got := mergeIssues(nil, nil); got != nil {
		t.Fatalf("%+v", got)
	}
	// What is the owner's to decide stays it, said again or not.
	now := said("a", "c")
	if got, want := mergeIssues(said("!a", "!b", "c"), now), []OpenIssue{{Text: "a", Decide: true}, {Text: "c"}, {Text: "b", Decide: true, Earlier: true}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, want %+v", got, want)
	}
	// What the owner decided on stays so, and is not a thing of the past.
	before := said("!a", "!b")
	before[0].Answer, before[1].Answer = "yes", "no"
	if got, want := mergeIssues(before, now), []OpenIssue{{Text: "a", Decide: true, Answer: "yes"}, {Text: "c"}, {Text: "b", Decide: true, Answer: "no"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(now, said("a", "c")) {
		t.Fatalf("the report's list was changed: %+v", now)
	}
}

func TestNamesFile(t *testing.T) {
	for _, tt := range []struct {
		text, path string
		want       bool
	}{
		{"src/scientific.js:62의 power는 멈춘다", "src/scientific.js", true},
		{"README.md:63,154의 설명", "README.md", true},
		{"설명(README.md)은 옛것이다", "README.md", true},
		{"see README.md.", "README.md", true},
		{"README.md의 설명", "README.md", true},
		{"readme.md is old", "README.md", true},
		{`src\ui.js:14 keeps it`, "src/ui.js", true},
		{"./src/ui.js:14 keeps it", "src/ui.js", true},
		{"see ./src/ui.js:14", "src/ui.js", true},
		{"see ../src/ui.js:14", "src/ui.js", false},
		{"문서/설명서.md의 표", "문서/설명서.md", true},
		{"first lib/src/a.js, then src/a.js", "src/a.js", true},
		// Another file, whose path holds this one's.
		{"lib/src/a.js:3 is wrong", "src/a.js", false},
		{"src/a.json:3 is wrong", "src/a.js", false},
		{"src/a.js.map is stale", "src/a.js", false},
		{"src/a.js/b is odd", "src/a.js", false},
		{"my-src/a.js is wrong", "src/a.js", false},
		{"x./src/a.js", "src/a.js", false},
		{"docs/README.md is old", "README.md", false},
		// A word, not a file.
		{"the run was not looked at", "run", false},
		{"run:12 exits with 0", "run", true},
		{"`run` exits with 0", "run", true},
		{"note: run", "run", false},
		{"nothing", "", false},
	} {
		if got := NamesFile(tt.text, tt.path); got != tt.want {
			t.Errorf("%q names %q: %v", tt.text, tt.path, got)
		}
	}
}

// What a worker that stopped said is shown while the task waits for the owner
// over that report, and no longer (B12 F82).
func TestDeriveWhatAWorkerThatStoppedSaid(t *testing.T) {
	hold := RouteDecidedPayload{Class: "F-BLOCKED", Action: ActHold, Signature: "sha256:s", Reason: "stopped"}
	for _, tt := range []struct {
		name   string
		report CompletionReportedPayload
		route  RouteDecidedPayload
		want   string
	}{
		{"blocked", CompletionReportedPayload{Status: ReportBlocked, Summary: " two\n ways "}, hold, "two ways"},
		{"a question", CompletionReportedPayload{Status: ReportNeedsInput, Summary: "which?"}, RouteDecidedPayload{Class: "F-SPEC", Action: ActClarify, Signature: "sha256:s"}, "which?"},
		{"paths", CompletionReportedPayload{Status: ReportBlocked, Summary: "needs a.go"}, RouteDecidedPayload{Class: "F-SCOPE", Action: ActRequestScopeExtension, Signature: "sha256:s"}, "needs a.go"},
		{"long", CompletionReportedPayload{Status: ReportBlocked, Summary: strings.Repeat("가", 2000)}, hold, strings.Repeat("가", 1500) + "…"},
		{"no report", CompletionReportedPayload{Status: ReportNone, Summary: "went idle"}, hold, ""},
		{"goes on by itself", CompletionReportedPayload{Status: ReportBlocked, Summary: "F1 is wrong"}, RouteDecidedPayload{Class: "F-DISPUTE", Action: ActReReview, Signature: "sha256:s"}, ""},
	} {
		held := func(then ...func(*ledger)) string {
			p, l := onePlan(), newLedger(t)
			l.start(p)
			l.add(DispatchReserved, "T01", "a1", DispatchReservedPayload{N: 1})
			l.add(AttemptStarted, "T01", "a1", AttemptStartedPayload{Workspace: "/ws"})
			f, _ := New(l.run, RouteDecided, tt.route)
			f.TaskID, f.AttemptID, f.Cause = "T01", "a1", l.add(CompletionReported, "T01", "a1", tt.report).Seq
			if _, err := l.s.Append(ctx, f); err != nil {
				t.Fatal(err)
			}
			for _, do := range then {
				do(l)
			}
			return l.derive(p).Tasks[0].Said
		}
		if got := held(); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
		for name, do := range map[string]func(*ledger){
			"the hold resolved": func(l *ledger) { l.add(HoldResolved, "T01", "", HoldResolvedPayload{Decision: DecisionRetry}) },
			"another hold":      func(l *ledger) { l.add(HoldRaised, "T01", "", HoldRaisedPayload{Reason: "another"}) },
			"opened again":      func(l *ledger) { l.add(TaskReopened, "T01", "", TaskReopenedPayload{Reason: "r"}) },
		} {
			if got := held(do); got != "" {
				t.Errorf("%s, %s: %q", tt.name, name, got)
			}
		}
	}
}
