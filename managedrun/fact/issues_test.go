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
		{"nothing", ReportDone, `{"open_issues":[],"contract_concerns":[]}`, nil},
		{"empty object", ReportDone, `{"open_issues":[{}]}`, nil},
		{"no report", ReportDone, ``, nil},
		{"not JSON", ReportDone, `oops`, nil},
	} {
		if got := ReportedIssues(tt.status, json.RawMessage(tt.report)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
	var many []string
	for i := 0; i < 30; i++ {
		many = append(many, strings.Repeat("가", 600)+string(rune('a'+i)), strings.Repeat("x", i+1))
	}
	raw, _ := json.Marshal(map[string]any{"open_issues": many})
	got := ReportedIssues(ReportDone, raw)
	if len(got) != maxOpenIssues || len([]rune(got[0])) != maxOpenIssueText+1 {
		t.Fatalf("%d issues, the first of %d characters", len(got), len([]rune(got[0])))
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
