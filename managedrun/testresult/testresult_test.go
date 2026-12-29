package testresult

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

const junitSuites = `<?xml version="1.0" encoding="UTF-8"?>
<testsuites>
  <testsuite name="pkg/a" tests="3">
    <testcase classname="pkg/a" name="TestOK" time="0.01"/>
    <testcase classname="pkg/a" name="TestBad" time="0.02">
      <failure message="expected 1, got 2">a_test.go:10: expected 1, got 2
more</failure>
    </testcase>
    <testcase classname="pkg/a" name="TestSkip"><skipped/></testcase>
  </testsuite>
  <testsuite name="outer">
    <testsuite name="inner">
      <testcase name="nested"><error message="boom"/></testcase>
    </testsuite>
  </testsuite>
</testsuites>`

func TestParseJUnitVariants(t *testing.T) {
	cs, err := ParseJUnit(strings.NewReader(junitSuites))
	if err != nil {
		t.Fatal(err)
	}
	want := []Case{
		{ID: "inner::nested", Status: Failed, Message: "boom"},
		{ID: "pkg/a::TestBad", Status: Failed, Message: "expected 1, got 2", Took: 20 * time.Millisecond},
		{ID: "pkg/a::TestOK", Status: Passed, Took: 10 * time.Millisecond},
		{ID: "pkg/a::TestSkip", Status: Skipped},
	}
	if !reflect.DeepEqual(cs, want) {
		t.Fatalf("got %+v", cs)
	}
	single := `<testsuite name="s"><testcase name="t1"/></testsuite>`
	cs, err = ParseJUnit(strings.NewReader(single))
	if err != nil || len(cs) != 1 || cs[0].ID != "s::t1" {
		t.Fatalf("single suite: %+v %v", cs, err)
	}
	if _, err := ParseJUnit(strings.NewReader("<html/>")); err == nil {
		t.Fatal("non-JUnit must fail")
	}
}

// Reports in the encodings Windows and older tools write.
func TestParseJUnitEncodings(t *testing.T) {
	// "M\xfcller \x80 5" is "Müller € 5" in windows-1252.
	doc := func(enc string) string {
		return "<?xml version=\"1.0\" encoding=\"" + enc + "\"?>" +
			"<testsuite name=\"s\"><testcase name=\"t\"><failure message=\"M\xfcller \x80 5\"/></testcase></testsuite>"
	}
	for _, enc := range []string{"windows-1252", "ISO-8859-1"} {
		cs, err := ParseJUnit(strings.NewReader(doc(enc)))
		if err != nil || len(cs) != 1 {
			t.Fatalf("%s: %+v %v", enc, cs, err)
		}
		want := "Müller € 5"
		if enc != "windows-1252" {
			want = "Müller \u0080 5"
		}
		if cs[0].Message != want {
			t.Fatalf("%s: message %q", enc, cs[0].Message)
		}
	}
	text := `<?xml version="1.0" encoding="UTF-16"?><testsuite name="s"><testcase name="tü"/></testsuite>`
	for _, le := range []bool{true, false} {
		var b []byte
		if le {
			b = []byte{0xFF, 0xFE}
		} else {
			b = []byte{0xFE, 0xFF}
		}
		for _, r := range text {
			if le {
				b = append(b, byte(r), byte(r>>8))
			} else {
				b = append(b, byte(r>>8), byte(r))
			}
		}
		cs, err := ParseJUnit(strings.NewReader(string(b)))
		if err != nil || len(cs) != 1 || cs[0].ID != "s::tü" {
			t.Fatalf("utf-16 le=%v: %+v %v", le, cs, err)
		}
	}
	// A byte order mark decides; a contradicting declaration does not
	// convert the text a second time.
	marked := "\xEF\xBB\xBF<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><testsuite name=\"s\"><testcase name=\"tü\"/></testsuite>"
	if cs, err := ParseJUnit(strings.NewReader(marked)); err != nil || len(cs) != 1 || cs[0].ID != "s::tü" {
		t.Fatalf("bom and declaration: %+v %v", cs, err)
	}
	bom := "\xEF\xBB\xBF" + `<testsuite name="s"><testcase name="t"/></testsuite>`
	if cs, err := ParseJUnit(strings.NewReader(bom)); err != nil || len(cs) != 1 {
		t.Fatalf("utf-8 bom: %+v %v", cs, err)
	}
	if _, err := ParseJUnit(strings.NewReader(doc("koi8-r"))); err == nil || !strings.Contains(err.Error(), "koi8-r") {
		t.Fatalf("unknown encoding: %v", err)
	}
}

func TestParseJUnitDuplicates(t *testing.T) {
	x := `<testsuite name="s">
<testcase classname="c" name="p[1]"/>
<testcase classname="c" name="p[1]"><failure message="x"/></testcase>
<testcase classname="c" name="q"><skipped/></testcase>
<testcase classname="c" name="q"/>
</testsuite>`
	cs, err := ParseJUnit(strings.NewReader(x))
	if err != nil {
		t.Fatal(err)
	}
	if cs[0].Status != Failed || cs[1].Status != Passed {
		t.Fatalf("merge: %+v", cs)
	}
}

func TestCompare(t *testing.T) {
	base := []Case{{ID: "a", Status: Failed}, {ID: "b", Status: Passed}, {ID: "c", Status: Failed}, {ID: "gone", Status: Passed}}
	cand := []Case{{ID: "a", Status: Failed}, {ID: "b", Status: Failed}, {ID: "c", Status: Passed}, {ID: "new", Status: Failed}}
	d := Compare(base, cand)
	if !reflect.DeepEqual(d.New, []string{"b", "new"}) || !reflect.DeepEqual(d.Preexisting, []string{"a"}) ||
		!reflect.DeepEqual(d.Fixed, []string{"c"}) || !reflect.DeepEqual(d.Removed, []string{"gone"}) {
		t.Fatalf("diff: %+v", d)
	}
	if d.CountDecreased {
		t.Fatal("4 vs 4 executed")
	}
}

func TestCompareCountDecrease(t *testing.T) {
	base := []Case{{ID: "a", Status: Passed}, {ID: "b", Status: Passed}}
	cand := []Case{{ID: "a", Status: Passed}, {ID: "b", Status: Skipped}}
	if d := Compare(base, cand); !d.CountDecreased || d.CandidateExecuted != 1 {
		t.Fatalf("count: %+v", d)
	}
}

func TestFlaky(t *testing.T) {
	first := []Case{{ID: "a", Status: Failed}, {ID: "b", Status: Failed}}
	rerun := []Case{{ID: "a", Status: Passed}, {ID: "b", Status: Failed}}
	if got := Flaky(first, rerun); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("flaky: %v", got)
	}
}
