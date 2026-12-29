package testresult

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The slow tests of a report, with where they are; tests of one name are one
// (B12 F88).
func TestSlowest(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<testsuites><testsuite name="s">` +
		`<testcase name="big" time="1,234.5" file="a.js"/><testcase name="fast" time="0.999"/><testcase name="just" time="1.000"/>` +
		`<testcase name="twice" time="2.5" file="b.js"/><testcase name="twice" time="4" file="c.js"><failure message="x"/></testcase><testcase name="twice" time="0.5" file="d.js"/>`)
	for i, bad := range []string{"", "-3", "NaN", "Inf", "1e300", "5 s"} {
		fmt.Fprintf(&sb, `<testcase name="bad%d" time="%s"/>`, i, bad)
	}
	sb.WriteString(`</testsuite></testsuites>`)
	cs, err := ParseJUnit(strings.NewReader(sb.String()))
	if err != nil {
		t.Fatal(err)
	}
	want := []Slow{{"s::big", "a.js", 1_234_500}, {"s::twice", "c.js", 7000}, {"s::just", "", 1000}}
	if got := Slowest(cs); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for _, c := range cs {
		if strings.HasPrefix(c.ID, "s::bad") && c.Took != 0 {
			t.Errorf("%s took %s", c.ID, c.Took)
		}
		if c.ID == "s::twice" && c.Status != Failed {
			t.Errorf("twice is %s", c.Status)
		}
	}
	// A result keeps the times of its slow tests only.
	if raw, _ := json.Marshal(cs[0]); string(raw) != `{"id":"s::bad0","status":"passed"}` {
		t.Errorf("a case is kept as %s", raw)
	}

	many := make([]Case, 20)
	for i := range many {
		many[i] = Case{ID: fmt.Sprint(i), Took: time.Duration(i) * time.Second}
	}
	if got := Slowest(many); len(got) != MaxSlow || got[0].ID != "19" || got[MaxSlow-1].ID != "12" {
		t.Errorf("of many: %+v", got)
	}
	if got := Slowest([]Case{{ID: "a", Took: time.Millisecond}}); len(got) != 0 {
		t.Errorf("of fast ones: %+v", got)
	}
}
