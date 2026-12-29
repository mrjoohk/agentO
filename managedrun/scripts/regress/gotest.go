package main

import (
	"bufio"
	"encoding/json"
	"io"
	"regexp"
	"sort"
	"strings"
)

// result is how one test ended.
type result string

const (
	passed  result = "pass"
	failed  result = "fail"
	skipped result = "skip"
	// unended is a test that started and never reported an end: the test
	// binary died in it (a panic in another goroutine, os.Exit, a timeout).
	unended result = "unended"
)

// pkgRun is what one `go test -json` run said about one package.
type pkgRun struct {
	Tests  map[string]result   // full names, subtests included: the worst end
	Counts map[string]tally    // how often each ended, and failed, with -count
	Output map[string][]string // last lines of what did not pass; "" is the package
	End    result              // the package's own result; "" when it never ended
	Build  bool                // the test binary was not built
}

const keepLines = 60

func (p *pkgRun) say(test, text string) {
	text = strings.TrimRight(text, "\r\n")
	if text == "" || strings.HasPrefix(text, "=== ") {
		return
	}
	lines := append(p.Output[test], text)
	if len(lines) > keepLines {
		lines = lines[len(lines)-keepLines:]
	}
	p.Output[test] = lines
}

// ended notes one end of a test. A test that failed in any of its runs stays
// failed.
func (p *pkgRun) ended(test string, r result) {
	c := p.Counts[test]
	c.Runs++
	if r == failed || r == unended {
		c.Failed++
	}
	p.Counts[test] = c
	if c.Failed == 0 || r == failed || r == unended {
		p.Tests[test] = r
	} else {
		p.Tests[test] = failed
	}
	if c.Failed == 0 {
		delete(p.Output, test)
	}
}

type testEvent struct {
	Action      string
	Package     string
	ImportPath  string
	Test        string
	Output      string
	FailedBuild string
}

// parseGoTest reads `go test -json` output. Lines that are not JSON (go
// itself writes some to the same stream) are passed over.
func parseGoTest(r io.Reader) (map[string]*pkgRun, error) {
	runs := map[string]*pkgRun{}
	compile := map[string][]string{} // what the compiler said, by package
	open := map[string]map[string]bool{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var ev testEvent
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		if ev.Action == "build-output" {
			name, _, _ := strings.Cut(ev.ImportPath, " ")
			compile[name] = append(compile[name], strings.TrimRight(ev.Output, "\r\n"))
		}
		if ev.Package == "" {
			continue
		}
		p := runs[ev.Package]
		if p == nil {
			p = &pkgRun{Tests: map[string]result{}, Counts: map[string]tally{}, Output: map[string][]string{}}
			runs[ev.Package] = p
			open[ev.Package] = map[string]bool{}
		}
		if ev.FailedBuild != "" || strings.Contains(ev.Output, "[build failed]") || strings.Contains(ev.Output, "[setup failed]") {
			p.Build = true
		}
		switch ev.Action {
		case "run":
			if ev.Test != "" {
				open[ev.Package][ev.Test] = true
			}
		case "pass", "fail", "skip":
			if ev.Test == "" {
				p.End = result(ev.Action)
			} else {
				delete(open[ev.Package], ev.Test)
				p.ended(ev.Test, result(ev.Action))
			}
		case "output":
			p.say(ev.Test, ev.Output)
		}
	}
	for name, tests := range open {
		for t := range tests {
			runs[name].ended(t, unended)
		}
	}
	for name, p := range runs {
		if p.Build {
			p.Output[""] = append(compile[name], p.Output[""]...)
		}
	}
	return runs, sc.Err()
}

// leaves are the names that did not pass and have no failed test under them:
// a parent fails because of its child, and only the child says which case.
func leaves(tests map[string]result) []string {
	var bad []string
	for name, r := range tests {
		if r == failed || r == unended {
			bad = append(bad, name)
		}
	}
	sort.Strings(bad)
	var out []string
	for _, name := range bad {
		parent := false
		for _, other := range bad {
			if strings.HasPrefix(other, name+"/") {
				parent = true
				break
			}
		}
		if !parent {
			out = append(out, name)
		}
	}
	return out
}

func top(name string) string {
	t, _, _ := strings.Cut(name, "/")
	return t
}

func tops(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		if t := top(n); !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

func pattern(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = regexp.QuoteMeta(n)
	}
	return "^(" + strings.Join(q, "|") + ")$"
}

// tally counts how one test ended over several runs in one tree.
type tally struct{ Runs, Failed int }

type verdict string

const (
	// preexisting: it fails at the release without the patches too.
	preexisting verdict = "fails at v0.16.2 too"
	// unsteady: it failed once here and then passed every run.
	unsteady verdict = "failed once, then passed every run"
	// ours: it fails here and never at the release.
	ours verdict = "FAILS ONLY HERE"
	// undecided: it could not be run again here.
	undecided verdict = "COULD NOT BE RUN AGAIN"
)

// judge compares a test that failed in the full run with its runs again in
// the patched tree (here) and in the untouched release (base). A test the
// release does not have has no runs there.
func judge(here, base tally) verdict {
	switch {
	case base.Failed > 0:
		return preexisting
	case here.Runs == 0:
		return undecided
	case here.Failed == 0:
		return unsteady
	default:
		return ours
	}
}

func (v verdict) bad() bool { return v == ours || v == undecided }
