package main

import (
	"bytes"
	"fmt"
	"go/build"
	"go/format"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	again     = 5  // runs of a failed Go test in each tree
	moreRuns  = 95 // more at the release when the first ones pass there
	fileRuns  = 3  // runs of a failed screen test file in each tree
	maxNames  = 100
	goTimeout = "90m"
)

// --- Go

func (a *app) goPart(full bool) {
	here, base := filepath.Join(a.here, "backend"), filepath.Join(a.base, "backend")
	a.step(a.command(here, nil, "go", "build", "./..."), "backend go build")
	a.step(a.command(here, []string{"GOWORK=off"}, "go", "build", "./..."), "backend go build without go.work, as the Docker build")
	touched, err := a.touchedPackages()
	if err != nil {
		a.fail("the packages the patches touch: %v", err)
		return
	}
	a.step(a.command(here, nil, "go", append([]string{"vet"}, touched...)...), fmt.Sprintf("go vet of the %d touched packages", len(touched)))
	pkgs, label := touched, fmt.Sprintf("the %d touched backend packages", len(touched))
	if full {
		pkgs, label = []string{"./..."}, "every backend package"
	}
	runs := a.goSuite("backend", label, here, base, nil, pkgs)
	if runs != nil {
		a.goAdded(runs)
	}
}

// touchedPackages lists the backend packages with a file in the patches.
func (a *app) touchedPackages() ([]string, error) {
	names, err := a.git(a.here, nil, "diff", "--name-only", releaseSHA, "HEAD", "--", "backend")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, name := range strings.Fields(names) {
		dir := name[:strings.LastIndex(name, "/")]
		if seen[dir] {
			continue
		}
		seen[dir] = true
		if gofiles, _ := filepath.Glob(filepath.Join(a.here, filepath.FromSlash(dir), "*.go")); len(gofiles) > 0 && dir != "backend" {
			out = append(out, "."+strings.TrimPrefix(dir, "backend"))
		}
	}
	return out, nil
}

// goTest runs `go test -json` and reads what it said. That tests failed is
// not an error here.
func (a *app) goTest(tag, dir string, env []string, args ...string) (map[string]*pkgRun, error) {
	path := filepath.Join(a.out, tag+".json")
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	full := append([]string{"test", "-json"}, args...)
	a.note("$ go %s   (%s, output in %s)", strings.Join(full, " "), dir, path)
	var stderr bytes.Buffer
	cmd := exec.Command("go", full...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, environ(env...), f, &stderr
	stop := a.alive(tag)
	runErr := cmd.Run()
	stop()
	if stderr.Len() > 0 {
		a.note("%s", strings.TrimSpace(stderr.String()))
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	runs, err := parseGoTest(f)
	if err == nil && len(runs) == 0 && runErr != nil {
		err = fmt.Errorf("go test said nothing: %w", runErr)
	}
	return runs, err
}

// goSuite runs packages in dir and decides about every test that failed. base
// is the same module at the release, or "" when the release has none.
func (a *app) goSuite(tag, label, dir, base string, env []string, pkgs []string) map[string]*pkgRun {
	a.say("running %s", label)
	start := time.Now()
	runs, err := a.goTest(tag, dir, env, append([]string{"-count=1", "-timeout", goTimeout}, pkgs...)...)
	if err != nil {
		a.fail("%s: %v", label, err)
		return nil
	}
	var names []string
	tests := 0
	for name := range runs {
		names = append(names, name)
	}
	sort.Strings(names)
	bad := 0
	for i, name := range names {
		p := runs[name]
		if p.End != passed && p.End != skipped {
			bad += a.goPackage(fmt.Sprintf("%s-%d", tag, i), dir, base, env, name, p)
		}
		for t := range p.Tests {
			if top(t) == t {
				tests++
			}
		}
	}
	if tests == 0 {
		a.fail("%s: no test ran", label)
		return nil
	}
	took := time.Since(start).Round(time.Second)
	if bad == 0 {
		a.ok("%s: %d tests in %d packages, %s", label, tests, len(names), took)
	} else {
		a.say("%s: %d tests in %d packages, %d failures of ours, %s", label, tests, len(names), bad, took)
	}
	return runs
}

// goPackage deals with one package that did not pass. It returns how many
// failures count against the patches and adds what it ran to p.
func (a *app) goPackage(tag, dir, base string, env []string, pkg string, p *pkgRun) int {
	short := pkg[strings.LastIndex(pkg, "/")+1:]
	atBase := func(tag string, args ...string) map[string]*pkgRun {
		if base == "" {
			return nil
		}
		runs, err := a.goTest(tag, base, env, args...)
		if err != nil {
			a.note("at the release: %v", err)
		}
		return runs
	}
	// A dead test binary leaves tests that never ran: run those without the
	// ones that took it down.
	missing, err := a.goMissing(dir, env, pkg, p)
	for round := 1; err == nil && len(missing) > 0 && round <= 8; round++ {
		skip := tops(leaves(p.Tests))
		if len(skip) == 0 {
			break
		}
		a.say("  %s: its test binary died; running the %d tests it did not reach", short, len(missing))
		more, runErr := a.goTest(fmt.Sprintf("%s-rest%d", tag, round), dir, env, "-count=1", "-timeout", goTimeout, "-skip", pattern(skip), pkg)
		if runErr != nil || more[pkg] == nil {
			break
		}
		before := len(missing)
		for t, r := range more[pkg].Tests {
			if _, ran := p.Tests[t]; !ran {
				p.Tests[t], p.Output[t] = r, more[pkg].Output[t]
			}
		}
		if missing, err = a.goMissing(dir, env, pkg, p); len(missing) >= before {
			break
		}
	}
	bad := 0
	names := leaves(p.Tests)
	if err != nil || len(missing) > 0 || len(names) == 0 {
		// Not one test to blame: it was not built, not allowed to start
		// (antivirus), or ended by itself.
		what := "did not build or start"
		if len(missing) > 0 {
			what = fmt.Sprintf("left %d tests unrun", len(missing))
		} else if len(p.Tests) > 0 {
			what = "failed without a failed test"
		}
		b := atBase(tag+"-base-package", "-count=1", "-timeout", goTimeout, pkg)[pkg]
		if b != nil && b.End == failed && len(leaves(b.Tests)) == 0 {
			a.known++
			a.say("  %s %s; so does the release", short, what)
		} else {
			bad++
			a.fail("%s %s", short, what)
		}
		a.tail(p.Output[""])
		for _, t := range missing {
			a.note("    not run: %s", t)
		}
	}
	for len(names) > 0 {
		n := min(len(names), maxNames)
		bad += a.goAgain(tag, dir, atBase, env, pkg, p, names[:n])
		names = names[n:]
	}
	return bad
}

// goMissing lists the tests of a package that did not run.
func (a *app) goMissing(dir string, env []string, pkg string, p *pkgRun) ([]string, error) {
	if p.Build {
		return nil, nil
	}
	cmd := exec.Command("go", "test", "-list", ".", pkg)
	cmd.Dir, cmd.Env = dir, environ(env...)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, line := range strings.Fields(string(out)) {
		if strings.HasPrefix(line, "Test") || strings.HasPrefix(line, "Example") || strings.HasPrefix(line, "Fuzz") {
			if _, ran := p.Tests[line]; !ran {
				missing = append(missing, line)
			}
		}
	}
	return missing, nil
}

// goAgain runs failed tests again in both trees and judges each.
func (a *app) goAgain(tag, dir string, atBase func(string, ...string) map[string]*pkgRun, env []string, pkg string, p *pkgRun, names []string) int {
	short := pkg[strings.LastIndex(pkg, "/")+1:]
	a.say("  %s: %d failed; running them again in both trees", short, len(names))
	args := []string{fmt.Sprintf("-count=%d", again), "-timeout", goTimeout, "-run", pattern(tops(names)), pkg}
	hereRuns, err := a.goTest(tag+"-here", dir, env, args...)
	if err != nil {
		a.note("again: %v", err)
	}
	h := hereRuns[pkg]
	b := atBase(tag+"-base", args...)[pkg]
	if h != nil {
		// A case that fails only now is judged too.
		names = union(names, leaves(h.Tests))
	}
	bad := 0
	for _, name := range names {
		here, base := count(h, name), count(b, name)
		if judge(here, base) == ours && base.Runs > 0 {
			more := atBase(tag+"-base-more", fmt.Sprintf("-count=%d", moreRuns), "-timeout", goTimeout, "-run", pattern([]string{top(name)}), pkg)[pkg]
			m := count(more, name)
			base.Runs, base.Failed = base.Runs+m.Runs, base.Failed+m.Failed
		}
		v := judge(here, base)
		a.verdict(v, short+" "+name, here, base)
		if v.bad() {
			bad++
			if h != nil && len(h.Output[name]) > 0 {
				a.tail(h.Output[name])
			} else {
				a.tail(p.Output[name])
			}
		}
	}
	return bad
}

func count(p *pkgRun, name string) tally {
	if p == nil {
		return tally{}
	}
	c := p.Counts[name]
	if t := top(name); t != name && c.Runs == 0 {
		// The case was not reached. Its test ran, and if that passed the case
		// no longer exists under this name: nothing failed.
		if parent := p.Counts[t]; parent.Failed == 0 {
			return parent
		}
	}
	return c
}

func union(x, y []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range append(append([]string{}, x...), y...) {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func (a *app) verdict(v verdict, name string, here, base tally) {
	counts := fmt.Sprintf("again here %d of %d failed", here.Failed, here.Runs)
	if base.Runs > 0 {
		counts += fmt.Sprintf(", at %s %d of %d", release, base.Failed, base.Runs)
	} else {
		counts += ", did not run at " + release
	}
	switch v {
	case preexisting:
		a.known++
	case unsteady:
		a.unsteady++
	default:
		a.fail("%s: %s (%s)", name, v, counts)
		return
	}
	a.say("  [%s] %s (%s)", v, name, counts)
}

func (a *app) tail(lines []string) {
	for _, l := range lines {
		a.note("    | %s", l)
	}
}

var testFunc = regexp.MustCompile(`^\+func (Test[A-Z0-9_]\w*)\(`)

// addedTests reads a -U0 diff: the Go tests it adds, by file.
func addedTests(diff string) map[string][]string {
	out := map[string][]string{}
	file := ""
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+++ ") {
			file = strings.TrimPrefix(strings.TrimSpace(line[4:]), "b/")
		} else if m := testFunc.FindStringSubmatch(line); m != nil && m[1] != "TestMain" {
			out[file] = append(out[file], m[1])
		}
	}
	return out
}

// goAdded checks that the tests the patches add did run. Failed ones were
// judged before.
func (a *app) goAdded(runs map[string]*pkgRun) {
	diff, err := a.git(a.here, nil, "diff", "-U0", "--no-ext-diff", "--no-color", "--src-prefix=a/", "--dst-prefix=b/", releaseSHA, "HEAD", "--", "backend/*_test.go")
	if err != nil {
		a.fail("the tests the patches add: %v", err)
		return
	}
	module, err := modulePath(filepath.Join(a.here, "backend", "go.mod"))
	if err != nil {
		a.fail("the tests the patches add: %v", err)
		return
	}
	ran, absent := 0, 0
	var skips, elsewhere []string
	for file, tests := range addedTests(diff) {
		slash := strings.LastIndex(file, "/")
		if match, err := build.Default.MatchFile(filepath.Join(a.here, filepath.FromSlash(file[:slash])), file[slash+1:]); err == nil && !match {
			elsewhere = append(elsewhere, file)
			continue
		}
		p := runs[module+strings.TrimPrefix(file[:slash], "backend")]
		for _, t := range tests {
			r := result("")
			if p != nil {
				r = p.Tests[t]
			}
			switch r {
			case "":
				absent++
				a.note("    did not run: %s in %s", t, file)
			case skipped:
				skips = append(skips, t)
			default:
				ran++
			}
		}
	}
	sort.Strings(skips)
	if absent > 0 || ran == 0 {
		a.fail("%d of the backend tests the patches add did not run, %d did", absent, ran)
	} else {
		a.ok("all %d backend tests the patches add ran, %d more skip themselves here %v, %d files are for another system %v", ran, len(skips), skips, len(elsewhere), elsewhere)
	}
}

func modulePath(gomod string) (string, error) {
	data, err := os.ReadFile(gomod)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "module" {
			return f[1], nil
		}
	}
	return "", fmt.Errorf("no module line in %s", gomod)
}

// --- engine

func (a *app) enginePart() {
	dir := filepath.Join(a.here, "managedrun")
	unformatted, err := unformattedFiles(dir)
	if err == nil && len(unformatted) > 0 {
		err = fmt.Errorf("%v", unformatted)
	}
	a.step(err, "engine gofmt")
	a.step(a.command(dir, nil, "go", "vet", "./..."), "engine go vet")
	a.goSuite("engine", "the engine module", dir, "", nil, []string{"./..."})
	a.goSuite("engine-async", "the engine with validations and reviews in the background, as the daemon", dir, "", []string{"MANAGEDRUN_ASYNC_CHECKS=1"}, []string{"./engine"})
	a.goSuite("engine-three", "the engine in the background with three validations at once in a run", dir, "",
		[]string{"MANAGEDRUN_ASYNC_CHECKS=1", "MANAGEDRUN_RUN_VALIDATIONS=3"}, []string{"./engine"})
}

// unformattedFiles is gofmt -l that does not mind a CRLF checkout.
func unformattedFiles(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		want, err := format.Source(data)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if !bytes.Equal(data, want) {
			out = append(out, path)
		}
		return nil
	})
	return out, err
}

// --- desktop app

func (a *app) screenPart() {
	front := filepath.Join(a.here, "frontend")
	if !a.step(a.install(a.here), "frontend packages installed") {
		return
	}
	a.step(a.command(front, nil, npm(), "run", "typecheck"), "frontend type check")
	a.step(a.generated(), "openapi.yaml and schema.ts are what the code generates")

	a.say("running every frontend test")
	start := time.Now()
	run, err := a.vitest("screen", a.here)
	if err == nil && run.Total == 0 {
		err = fmt.Errorf("no test ran")
	}
	if err != nil {
		a.fail("frontend tests: %v", err)
		return
	}
	var files []string
	for name, tests := range run.Files {
		if len(leaves(tests)) > 0 {
			files = append(files, name)
		}
	}
	sort.Strings(files)
	bad := 0
	if len(files) > 0 {
		bad = a.screenAgain(run, files)
	}
	took := time.Since(start).Round(time.Second)
	if bad == 0 {
		a.ok("frontend: %d tests in %d files, %s", run.Total, len(run.Files), took)
	} else {
		a.say("frontend: %d tests in %d files, %d failures of ours, %s", run.Total, len(run.Files), bad, took)
	}
	a.screenAdded(run)
}

// generated makes the API documents again and compares them with the patches'.
func (a *app) generated() error {
	if err := a.command(filepath.Join(a.here, "backend"), nil, "go", "generate", "./internal/httpd/apispec/..."); err != nil {
		return err
	}
	if err := a.command(filepath.Join(a.here, "frontend"), nil, npm(), "run", "api:ts"); err != nil {
		return err
	}
	files := []string{"backend/internal/httpd/apispec/openapi.yaml", "frontend/src/api/schema.ts"}
	for _, name := range files {
		want, err := a.git(a.here, nil, "show", "HEAD:"+name)
		if err != nil {
			return err
		}
		path := filepath.Join(a.here, filepath.FromSlash(name))
		got, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n"))) != want {
			return fmt.Errorf("%s differs", name)
		}
		// The tests compare bytes: leave the file as it was.
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// vitest runs test files (all without names) of a tree's frontend.
func (a *app) vitest(tag, tree string, files ...string) (screenRun, error) {
	front, path := filepath.Join(tree, "frontend"), filepath.Join(a.out, tag+".json")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return screenRun{}, err
	}
	args := []string{"node_modules/vitest/vitest.mjs", "run", "--config", "vite.renderer.config.ts", "--reporter=json", "--outputFile=" + path}
	runErr := a.command(front, nil, "node", append(args, files...)...)
	data, err := os.ReadFile(path)
	if err != nil {
		return screenRun{}, fmt.Errorf("vitest left no result (%v)", runErr)
	}
	run, err := parseVitest(data, front)
	if err != nil {
		return run, err
	}
	if runErr != nil {
		for _, tests := range run.Files {
			if len(leaves(tests)) > 0 {
				return run, nil
			}
		}
		return run, fmt.Errorf("every test passed, but vitest ended with %v: an error outside a test, see the log", runErr)
	}
	return run, nil
}

func (a *app) screenAgain(first screenRun, files []string) int {
	a.say("  %d test files failed; running them again in both trees", len(files))
	if err := a.linkBase(); err != nil {
		a.fail("packages for the release tree: %v", err)
		return 1
	}
	var old []string
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(a.base, "frontend", filepath.FromSlash(f))); err == nil {
			old = append(old, f)
		}
	}
	here, base, why := map[string]tally{}, map[string]tally{}, map[string][]string{}
	maps.Copy(why, first.Why)
	runAll := func(tag, tree string, names []string, into map[string]tally) {
		for i := 1; i <= fileRuns && len(names) > 0; i++ {
			run, err := a.vitest(fmt.Sprintf("%s-%d", tag, i), tree, names...)
			if err != nil {
				a.note("%s: %v", tag, err)
			}
			tallyFiles(run, into)
			if tree == a.here {
				maps.Copy(why, run.Why)
			}
		}
	}
	runAll("screen-here", a.here, files, here)
	runAll("screen-base", a.base, old, base)
	names := map[string]bool{}
	for _, f := range files {
		for _, t := range leaves(first.Files[f]) {
			names[screenKey(f, t)] = true
		}
	}
	for key, c := range here {
		if c.Failed > 0 {
			names[key] = true
		}
	}
	keys := make([]string, 0, len(names))
	more := false
	for key := range names {
		keys = append(keys, key)
		more = more || (judge(here[key], base[key]) == ours && base[key].Runs > 0)
	}
	if more {
		runAll("screen-base-more", a.base, old, base)
	}
	sort.Strings(keys)
	bad := 0
	for _, key := range keys {
		file, test, _ := strings.Cut(key, "\x00")
		h, b := here[key], base[key]
		v := judge(h, b)
		a.verdict(v, file+": "+test, h, b)
		if v.bad() {
			bad++
			a.tail(why[key])
		}
	}
	return bad
}

func tallyFiles(run screenRun, into map[string]tally) {
	for file, tests := range run.Files {
		// Every run of a file says whether the file itself loaded.
		if _, bad := tests[wholeFile]; !bad {
			c := into[screenKey(file, wholeFile)]
			c.Runs++
			into[screenKey(file, wholeFile)] = c
		}
		for test, r := range tests {
			if r == skipped {
				continue
			}
			c := into[screenKey(file, test)]
			c.Runs++
			if r == failed {
				c.Failed++
			}
			into[screenKey(file, test)] = c
		}
	}
}

// screenAdded checks that the test files the patches add did run.
func (a *app) screenAdded(run screenRun) {
	names, err := a.git(a.here, nil, "diff", "--name-only", "--diff-filter=A", releaseSHA, "HEAD", "--", "frontend/*.test.ts", "frontend/*.test.tsx")
	if err != nil {
		a.fail("the test files the patches add: %v", err)
		return
	}
	added, absent := strings.Fields(names), []string{}
	for _, name := range added {
		if len(run.Files[strings.TrimPrefix(name, "frontend/")]) == 0 {
			absent = append(absent, name)
		}
	}
	if len(absent) > 0 || len(added) == 0 {
		a.fail("of the %d test files the patches add these did not run: %v", len(added), absent)
	} else {
		a.ok("all %d frontend test files the patches add ran", len(added))
	}
}
