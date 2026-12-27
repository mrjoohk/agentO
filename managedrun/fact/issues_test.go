package fact

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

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
		{"empty object", ReportDone, `{"open_issues":[{}]}`, nil},
		{"no report", ReportDone, ``, nil},
		{"not JSON", ReportDone, `oops`, nil},
	} {
		if got := ReportedIssues(tt.status, json.RawMessage(tt.report), map[string]bool{"F2": true}); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
	var many []string
	for i := 0; i < 30; i++ {
		many = append(many, strings.Repeat("가", 600)+string(rune('a'+i)), strings.Repeat("x", i+1))
	}
	raw, _ := json.Marshal(map[string]any{"open_issues": many})
	got := ReportedIssues(ReportDone, raw, nil)
	if len(got) != maxOpenIssues || len([]rune(got[0])) != maxOpenIssueText+1 {
		t.Fatalf("%d issues, the first of %d characters", len(got), len([]rune(got[0])))
	}
}

// A report says what is left open only when it has the list, were it empty.
func TestListsIssues(t *testing.T) {
	for report, want := range map[string]bool{`{"open_issues":[]}`: true, `{"open_issues":["a"]}`: true, `{"open_issues":"a"}`: true,
		`{"open_issues":null}`: false, `{"summary":"s"}`: false, `oops`: false, ``: false} {
		if got := listsIssues(json.RawMessage(report)); got != want {
			t.Errorf("%q: %v", report, got)
		}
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
	one := mergeIssues(nil, []string{"a", "b"})
	two := mergeIssues(one, []string{"b", "c"})
	if want := []OpenIssue{{Text: "b"}, {Text: "c"}, {Text: "a", Earlier: true}}; !reflect.DeepEqual(two, want) {
		t.Fatalf("%+v, want %+v", two, want)
	}
	// One that comes back is open again, not a thing of the past.
	if three := mergeIssues(two, []string{"a"}); !reflect.DeepEqual(three[0], OpenIssue{Text: "a"}) || len(three) != 3 {
		t.Fatalf("%+v", three)
	}
	if got := mergeIssues(nil, nil); got != nil {
		t.Fatalf("%+v", got)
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
