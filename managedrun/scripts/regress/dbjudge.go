package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// momentary names what an answer says about the time it is asked, not about
// the record.
var momentary = map[string]bool{"memory": true, "hostWaits": true, "now": true, "requestId": true}

type diff struct {
	wrong []string // gone, or another value
	added []string // fields only the newer one has
}

func (d *diff) compare(at string, old, now any) {
	switch o := old.(type) {
	case map[string]any:
		n, ok := now.(map[string]any)
		if !ok {
			break
		}
		for _, k := range keys(o) {
			if momentary[k] {
				continue
			}
			nv, ok := n[k]
			if !ok {
				if !empty(o[k]) {
					d.wrong = append(d.wrong, fmt.Sprintf("%s.%s is gone, was %s", at, k, brief(o[k])))
				}
				continue
			}
			d.compare(at+"."+k, o[k], nv)
		}
		for _, k := range keys(n) {
			if _, ok := o[k]; !ok {
				d.added = append(d.added, at+"."+k)
			}
		}
		return
	case []any:
		n, ok := now.([]any)
		if !ok {
			break
		}
		if len(o) != len(n) {
			d.wrong = append(d.wrong, fmt.Sprintf("%s has %d entries, had %d", at, len(n), len(o)))
			return
		}
		for i := range o {
			d.compare(fmt.Sprintf("%s[%d]", at, i), o[i], n[i])
		}
		return
	}
	if !reflect.DeepEqual(old, now) && !(empty(old) && empty(now)) {
		d.wrong = append(d.wrong, fmt.Sprintf("%s is %s, was %s", at, brief(now), brief(old)))
	}
}

// empty: leaving a field out, null and an empty value say the same.
func empty(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case bool:
		return !v
	case json.Number:
		return v == "0"
	case []any:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	}
	return false
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func brief(v any) string {
	b, _ := json.Marshal(v)
	if r := []rune(string(b)); len(r) > 90 {
		return string(r[:90]) + "..."
	}
	return string(b)
}

func (a *app) differences(what string, wrong []string) {
	a.fail("%s: %d differences", what, len(wrong))
	a.lines(wrong)
}

func (a *app) lines(all []string) {
	for i, l := range all {
		if i < 8 {
			a.say("    %s", l)
		} else {
			a.note("    %s", l)
		}
	}
	if len(all) > 8 {
		a.say("    and %d more in the log", len(all)-8)
	}
}

// managed compares what two daemons said about the managed runs.
func (x *answers) managed(y *answers) diff {
	var d diff
	for _, route := range keys(x.said) {
		if strings.HasPrefix(route, "/managed-") {
			d.compare(route, x.said[route], y.said[route])
		}
	}
	return d
}

// ids are the ids of the list an answer holds.
func ids(v any, list string, names ...string) map[string]any {
	out := map[string]any{}
	m, _ := v.(map[string]any)
	entries, _ := m[list].([]any)
	for _, e := range entries {
		m, _ := e.(map[string]any)
		for _, name := range names {
			if id, ok := m[name].(string); ok && id != "" {
				out[id] = e
				break
			}
		}
	}
	return out
}

func (a *app) judgeAnswers(old, now *answers, runs []string) {
	listed := ids(now.said["/managed-runs"], "runs", "id", "runId")
	var missing []string
	for _, r := range runs {
		if listed[r] == nil {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		a.fail("managed runs in the database that the new daemon does not list: %s", strings.Join(first(missing, 5), ", "))
	} else {
		a.ok("the new daemon lists all %d managed runs of the database", len(runs))
	}
	for _, route := range keys(now.said) {
		if m, ok := now.said[route].(map[string]any); ok && m["http"] != nil {
			if old != nil {
				var d diff
				if d.compare(route, old.said[route], m); len(d.wrong) == 0 {
					a.look("%s: both daemons answer %s", route, brief(m))
					continue
				}
			}
			a.fail("%s: the new daemon answers %s", route, brief(m))
		}
	}
	if old == nil {
		return
	}
	d := old.managed(now)
	if len(d.wrong) > 0 {
		a.differences("the managed runs, old daemon against new", d.wrong)
	} else {
		a.ok("both daemons say the same about the managed runs: list, details, plans, evidence")
	}
	if len(d.added) > 0 {
		a.note("fields only the new daemon has:\n    %s", strings.Join(d.added, "\n    "))
	}
	for _, list := range []string{"projects", "sessions"} {
		had, has := ids(old.said["/"+list], list, "id"), ids(now.said["/"+list], list, "id")
		var lost []string
		var other diff
		for _, id := range keys(had) {
			if has[id] == nil {
				lost = append(lost, id)
				continue
			}
			other.compare(list+" "+id, had[id], has[id])
		}
		if len(lost) > 0 {
			a.fail("%s the new daemon does not list: %s", list, strings.Join(first(lost, 5), ", "))
		} else {
			a.ok("the new daemon lists all %d %s of the old one", len(had), list)
		}
		if len(other.wrong) > 0 {
			a.look("%s: %d values differ between the two versions", list, len(other.wrong))
			a.lines(other.wrong)
		}
	}
}

// comparison and tableDiff are what dbtool.go prints.
type tableDiff struct {
	Table                      string
	Ledger, Gone, NoKey        bool
	Before, After, Lost, Times int64
	Changed                    map[string]int64
}

type comparison struct {
	Integrity                   string
	BrokenBefore, BrokenAfter   int64
	VersionBefore, VersionAfter int64
	NewTables                   int
	Tables                      []tableDiff
}

func (a *app) judgeTables(c comparison) {
	if c.Integrity != "ok" {
		a.fail("SQLite says of the opened copy: %s", c.Integrity)
	} else {
		a.ok("the opened copy is a sound database, schema %d -> %d, %d new tables", c.VersionBefore, c.VersionAfter, c.NewTables)
	}
	if c.BrokenAfter > c.BrokenBefore {
		a.fail("%d rows point to a row that is not there, %d before", c.BrokenAfter, c.BrokenBefore)
	}
	kept := 0
	for _, t := range c.Tables {
		var what []string
		if t.Gone {
			what = append(what, fmt.Sprintf("the table is gone, it had %d rows", t.Before))
		}
		if t.Lost > 0 {
			what = append(what, fmt.Sprintf("%d of %d rows are gone", t.Lost, t.Before))
		}
		if t.NoKey && t.After < t.Before {
			what = append(what, fmt.Sprintf("%d rows, %d before", t.After, t.Before))
		}
		names := make([]string, 0, len(t.Changed))
		for k := range t.Changed {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			what = append(what, fmt.Sprintf("%s differs in %d rows", k, t.Changed[k]))
		}
		added := t.Ledger && t.After > t.Before
		if len(what) == 0 && !added {
			if t.Ledger {
				kept++
				a.say("  %s: all %d rows as they were", t.Table, t.Before)
			}
			continue
		}
		if added {
			what = append(what, fmt.Sprintf("%d rows were added; a daemon goes on with a run that is not finished", t.After-t.Before))
		}
		switch {
		case t.Ledger && (t.Gone || t.Lost > 0 || len(t.Changed) > 0), (t.Table == "projects" || t.Table == "sessions") && (t.Gone || t.Lost > 0):
			a.fail("%s: %s", t.Table, strings.Join(what, "; "))
		default:
			a.look("%s: %s", t.Table, strings.Join(what, "; "))
		}
	}
	if kept == 3 {
		a.ok("the ledger of the managed runs is as it was")
	}
}
