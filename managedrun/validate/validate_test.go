package validate_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
	"github.com/aoagents/agent-orchestrator/managedrun/testresult"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

var ctx = context.Background()

// TestHelperProcess is not a real test: checks re-execute the test binary
// with GO_WANT_HELPER_PROCESS=1 to get a portable, scriptable command.
//
// Modes:
//
//	exit N                          exit with code N
//	sleep SECONDS PIDFILE           start a grandchild that sleeps, write its pid, sleep
//	junit FILE CASES [COUNTER]      write a JUnit report; CASES like "a:pass,b:fail";
//	                                with COUNTER, the second call writes CASES2 from env
//	junit-times FILE                write a JUnit report whose tests have times and files
//	flaky COUNTER                   fail on the first call, pass afterwards
//	count COUNTER                   append a line to COUNTER and exit 0
//	wait FILE                       exit 0 once FILE exists (1 after two minutes)
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	code := helper(args)
	os.Exit(code)
}

func helper(args []string) int {
	switch args[0] {
	case "exit":
		n, _ := strconv.Atoi(args[1])
		return n
	case "sleep":
		secs, _ := strconv.Atoi(args[1])
		if len(args) > 2 {
			// What is printed is the check's output: a test that finds no
			// pid file reads there how far the helper got.
			fmt.Println("helper: running")
			child := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$", "--", "sleep", args[1])
			child.Env = os.Environ()
			if err := child.Start(); err != nil {
				fmt.Println("helper: child not started:", err)
			} else if err := os.WriteFile(args[2], []byte(strconv.Itoa(child.Process.Pid)), 0o644); err != nil {
				fmt.Println("helper: pid file not written:", err)
			} else {
				fmt.Println("helper: child", child.Process.Pid)
			}
		}
		time.Sleep(time.Duration(secs) * time.Second)
		return 0
	case "wait":
		for i := 0; i < 1200; i++ {
			if _, err := os.Stat(args[1]); err == nil {
				return 0
			}
			time.Sleep(100 * time.Millisecond)
		}
		return 1
	case "junit":
		cases := args[2]
		if len(args) > 3 && bump(args[3]) > 1 {
			cases = os.Getenv("CASES2")
		}
		failed := writeJUnit(args[1], cases)
		if failed {
			return 1
		}
		return 0
	case "junit-times":
		wd, _ := os.Getwd()
		_ = os.MkdirAll(filepath.Dir(args[1]), 0o755)
		_ = os.WriteFile(args[1], []byte(fmt.Sprintf(`<testsuite name="ui">
<testcase name="far" time="4" file="%s"/><testcase name="here" time="3" file="%s"/><testcase name="plain" time="2" file="tests/b.test.js"/>
<testcase name="up" time="1.5" file="../x.js"/><testcase name="none" time="1.2"/><testcase name="fast" time="0.2" file="tests/b.test.js"/></testsuite>`,
			filepath.Join(filepath.Dir(wd), "elsewhere", "c.js"), filepath.Join(wd, "tests", "a.test.js"))), 0o644)
		return 0
	case "flaky":
		if bump(args[1]) == 1 {
			return 1
		}
		return 0
	case "count":
		bump(args[1])
		return 0
	case "junit-exit":
		// junit-exit FILE CASES CODE: write the report, then exit with CODE
		// whatever the tests said (a coverage gate after the tests).
		writeJUnit(args[1], args[2])
		n, _ := strconv.Atoi(args[3])
		return n
	case "junit-seq":
		// junit-seq FILE COUNTER CASES1 CASES2...: the n-th call writes
		// CASESn (the last one repeats); exits 1 when that report fails.
		n := bump(args[2])
		sets := args[3:]
		if n > len(sets) {
			n = len(sets)
		}
		if writeJUnit(args[1], sets[n-1]) {
			return 1
		}
		return 0
	case "background":
		// background PIDFILE: start a child that keeps stdout open, exit 0.
		child := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$", "--", "sleep", "30")
		child.Env = os.Environ()
		child.Stdout = os.Stdout
		if err := child.Start(); err == nil {
			_ = os.WriteFile(args[1], []byte(strconv.Itoa(child.Process.Pid)), 0o644)
		}
		return 0
	case "garbage-report":
		_ = os.MkdirAll(filepath.Dir(args[1]), 0o755)
		_ = os.WriteFile(args[1], []byte("<testsuite><testcase"), 0o644)
		return 0
	}
	return 2
}

func bump(counter string) int {
	b, _ := os.ReadFile(counter)
	n := strings.Count(string(b), "\n") + 1
	_ = os.WriteFile(counter, []byte(strings.Repeat("x\n", n)), 0o644)
	return n
}

func writeJUnit(path, cases string) bool {
	var sb strings.Builder
	sb.WriteString(`<testsuite name="s">`)
	failed := false
	for _, c := range strings.Split(cases, ",") {
		if c == "" {
			continue
		}
		name, st, _ := strings.Cut(c, ":")
		switch st {
		case "fail":
			failed = true
			fmt.Fprintf(&sb, `<testcase classname="c" name="%s"><failure message="boom %s at line 42"/></testcase>`, name, name)
		case "skip":
			fmt.Fprintf(&sb, `<testcase classname="c" name="%s"><skipped/></testcase>`, name)
		default:
			fmt.Fprintf(&sb, `<testcase classname="c" name="%s"/>`, name)
		}
	}
	sb.WriteString(`</testsuite>`)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte(sb.String()), 0o644)
	return failed
}

func helperArgv(args ...string) []string {
	return append([]string{os.Args[0], "-test.run=^TestHelperProcess$", "--"}, args...)
}

type fixture struct {
	repo   *gittest.Repo
	runner validate.Runner
	commit string
	tree   string
}

func newFixture(t *testing.T) fixture {
	r := gittest.New(t)
	r.Write(".gitignore", "build/\n")
	c := r.Commit("with ignore")
	return fixture{repo: r, commit: c, tree: r.Git("rev-parse", c+"^{tree}"),
		runner: validate.Runner{Git: r.Runner, Repo: r.Dir, Root: t.TempDir()}}
}

func (f fixture) run(t *testing.T, id string, p validate.Profile, mod func(*validate.Request)) validate.Result {
	t.Helper()
	p.Env = append(p.Env, "GO_WANT_HELPER_PROCESS=1")
	req := validate.Request{ID: id, Kind: validate.KindCandidate, RunID: "r1", Commit: f.commit, Tree: f.tree, Profile: p}
	if mod != nil {
		mod(&req)
	}
	res, err := f.runner.Run(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func check(id string, required bool, argv ...string) validate.Check {
	return validate.Check{ID: id, Required: required, Argv: argv, TimeoutSec: 60}
}

func TestRunPassFail(t *testing.T) {
	f := newFixture(t)
	res := f.run(t, "v1", validate.Profile{ID: "p", Checks: []validate.Check{
		check("build", true, helperArgv("exit", "0")...),
		check("lint", false, helperArgv("exit", "1")...),
	}}, nil)
	if res.Outcome != validate.Pass || len(res.Warnings) != 1 || res.Checks[1].Status != validate.StatusFail {
		t.Fatalf("optional failure is a warning: %+v", res)
	}
	if _, err := os.Stat(res.Checks[0].LogPath); err != nil {
		t.Fatalf("log missing: %v", err)
	}
	res = f.run(t, "v2", validate.Profile{ID: "p", Checks: []validate.Check{check("build", true, helperArgv("exit", "1")...)}}, nil)
	if res.Outcome != validate.Fail || res.Reason != validate.ReasonRequiredFailed || len(res.Checks[0].Reruns) != 1 {
		t.Fatalf("required failure: %+v", res)
	}
	// The work tree was in the directory of its run; both are gone, and so
	// is the temporary directory of the checks.
	for _, dir := range []string{filepath.Join("ws", "r1"), filepath.Join("tmp", "r1")} {
		if _, err := os.Stat(filepath.Join(f.runner.Root, dir)); !os.IsNotExist(err) {
			t.Fatalf("%s not removed after the validation (%v)", dir, err)
		}
	}
	res = f.run(t, "v3", validate.Profile{ID: "p", Checks: []validate.Check{check("tool", true, "definitely-not-a-command-xyz")}}, nil)
	if res.Outcome != validate.Blocked || res.Reason != validate.ReasonInfra {
		t.Fatalf("missing tool is infra: %+v", res)
	}
}

// TestRunTimeoutKillsProcess: a timed-out check loses its whole process
// tree (process group on POSIX, the check's job object on Windows).
//
// The check has to get as far as starting its child before the timeout ends
// it, and how long that takes is the machine's business. The timeout runs
// from before the check's process is created, and creating one process takes
// about 0.35 s on a quiet Windows machine (the helper needs two: 0.66 s),
// 0.8 s with every core busy, and now and then 10 s and more (measured:
// 15 s; one check with a timeout of 1 s ended after 27.6 s). A timeout that
// fired before the child existed says nothing about the tree, so the check
// is then run again with more time. Every run still has to end in a timeout.
// How soon after the timeout the check ended is judged in the run that had
// its child: there the check was running when the timeout came, so what is
// over the timeout is the time it took to end it.
func TestRunTimeoutKillsProcess(t *testing.T) {
	f := newFixture(t)
	for i, sec := range []int{1, 5, 25, 100} {
		pidFile := filepath.Join(t.TempDir(), "pid")
		// The sleep outlasts the longest timeout and the waits below: a
		// grandchild that is gone was ended, it did not finish.
		c := check("slow", true, helperArgv("sleep", "600", pidFile)...)
		c.TimeoutSec = sec
		began := time.Now()
		res := f.run(t, fmt.Sprintf("v%d", i+1), validate.Profile{ID: "p", Checks: []validate.Check{c}}, nil)
		if res.Outcome != validate.Blocked || res.Checks[0].Status != validate.StatusTimeout {
			t.Fatalf("timeout of %d s: %+v", sec, res)
		}
		// Shown with -v and when the test fails: where the time of a slow
		// machine went (the check, the validation around it, its work tree).
		t.Logf("timeout of %d s: the check ran %d ms, the validation %d ms, with its work tree %d ms; output %q",
			sec, res.Checks[0].DurationMS, res.DurationMS, time.Since(began).Milliseconds(), res.Checks[0].LogTail)
		// No file, or one the helper was ended in the middle of writing:
		// the child was not there yet.
		b, _ := os.ReadFile(pidFile)
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || pid <= 0 {
			t.Logf("the check had not started its child within %d s; again with more time", sec)
			continue
		}
		// The check's own time, not the run around it (a clean work tree
		// made with git).
		if took := time.Duration(res.Checks[0].DurationMS) * time.Millisecond; took > time.Duration(sec)*time.Second+15*time.Second {
			t.Fatalf("a timeout of %d s stopped the running check after %s", sec, took)
		}
		deadline := time.Now().Add(5 * time.Second)
		for alive(pid) && time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
		}
		if alive(pid) {
			t.Fatalf("grandchild %d survived the timeout", pid)
		}
		return
	}
	t.Fatal("the check never got as far as starting its child before the timeout")
}

func TestRunFlakyRequiredBlocked(t *testing.T) {
	f := newFixture(t)
	counter := filepath.Join(t.TempDir(), "n")
	res := f.run(t, "v1", validate.Profile{ID: "p", Checks: []validate.Check{check("unit", true, helperArgv("flaky", counter)...)}}, nil)
	if res.Outcome != validate.Blocked || res.Reason != validate.ReasonFlaky || !res.Checks[0].Flaky {
		t.Fatalf("flaky required check: %+v", res)
	}
}

func junitCheck(cases, counter string) validate.Check {
	args := []string{"junit", "build/report.xml", cases}
	if counter != "" {
		args = append(args, counter)
	}
	c := check("unit", true, helperArgv(args...)...)
	c.JUnit = []string{"build/*.xml"}
	return c
}

func TestRunFlakyQuarantined(t *testing.T) {
	f := newFixture(t)
	counter := filepath.Join(t.TempDir(), "n")
	p := validate.Profile{ID: "p", Checks: []validate.Check{junitCheck("a:pass,b:fail", counter)}, Env: []string{"CASES2=a:pass,b:pass"}}
	res := f.run(t, "v1", p, func(r *validate.Request) { r.Quarantine = []string{"c::b"} })
	if res.Outcome != validate.Pass || len(res.Checks[0].FlakyTests) != 1 || len(res.Warnings) != 1 {
		t.Fatalf("quarantined flaky: %+v", res)
	}
	os.Remove(counter)
	res = f.run(t, "v2", p, nil)
	if res.Outcome != validate.Blocked || res.Reason != validate.ReasonFlaky {
		t.Fatalf("not quarantined: %+v", res)
	}
}

// A result names the slow tests of a check and their files as the repository
// does (B12 F88); one it is reused from keeps them.
func TestRunNamesTheSlowTests(t *testing.T) {
	f := newFixture(t)
	c := check("unit", true, helperArgv("junit-times", "build/junit.xml")...)
	c.JUnit = []string{"build/junit.xml"}
	p := validate.Profile{ID: "p", Checks: []validate.Check{c}}
	res := f.run(t, "v1", p, nil)
	want := []testresult.Slow{{ID: "ui::far", DurationMS: 4000}, {ID: "ui::here", File: "tests/a.test.js", DurationMS: 3000},
		{ID: "ui::plain", File: "tests/b.test.js", DurationMS: 2000}, {ID: "ui::up", DurationMS: 1500}, {ID: "ui::none", DurationMS: 1200}}
	if res.Outcome != validate.Pass || res.TestCount != 6 || !reflect.DeepEqual(res.Checks[0].Slow, want) {
		t.Fatalf("got %s, %d tests, %+v", res.Outcome, res.TestCount, res.Checks[0].Slow)
	}
	again := f.run(t, "v2", p, func(r *validate.Request) { r.Prior = []validate.Result{res} })
	if again.ReusedFrom != "v1" || !reflect.DeepEqual(again.Checks[0].Slow, want) || again.Checks[0].DurationMS != res.Checks[0].DurationMS {
		t.Fatalf("reused: %+v", again)
	}
}

func TestRunBaselineDiff(t *testing.T) {
	f := newFixture(t)
	base := f.run(t, "b", validate.Profile{ID: "p", Checks: []validate.Check{junitCheck("a:pass,b:fail", "")}, Reruns: -1},
		func(r *validate.Request) { r.Kind = validate.KindBaseline })
	if !base.Checks[0].HasTests || base.TestCount != 2 {
		t.Fatalf("baseline: %+v", base)
	}
	res := f.run(t, "v1", validate.Profile{ID: "p", Checks: []validate.Check{junitCheck("a:fail,b:fail", "")}, Reruns: -1},
		func(r *validate.Request) { r.Baseline = &base })
	if res.Outcome != validate.Fail || res.Reason != validate.ReasonRegression ||
		strings.Join(res.Diff.New, ",") != "c::a" || strings.Join(res.Diff.Preexisting, ",") != "c::b" {
		t.Fatalf("regression: %+v %+v", res, res.Diff)
	}
	res = f.run(t, "v2", validate.Profile{ID: "p", Checks: []validate.Check{junitCheck("a:pass,b:fail", "")}, Reruns: -1},
		func(r *validate.Request) { r.Baseline = &base })
	if res.Outcome != validate.Pass || strings.Join(res.Diff.Preexisting, ",") != "c::b" {
		t.Fatalf("preexisting only passes: %+v %+v", res, res.Diff)
	}
}

func TestRunCountDecrease(t *testing.T) {
	f := newFixture(t)
	base := f.run(t, "b", validate.Profile{ID: "p", Checks: []validate.Check{junitCheck("a:pass,b:pass", "")}}, nil)
	res := f.run(t, "v1", validate.Profile{ID: "p", Checks: []validate.Check{junitCheck("a:pass,b:skip", "")}},
		func(r *validate.Request) { r.Baseline = &base })
	if res.Outcome != validate.Fail || res.Reason != validate.ReasonIntegrity || !res.Diff.CountDecreased {
		t.Fatalf("count decrease: %+v", res)
	}
}

func TestRunBaselineFailedNoTests(t *testing.T) {
	f := newFixture(t)
	p := validate.Profile{ID: "p", Checks: []validate.Check{check("build", true, helperArgv("exit", "1")...)}, Reruns: -1}
	base := f.run(t, "b", p, nil)
	res := f.run(t, "v1", p, func(r *validate.Request) { r.Baseline = &base })
	if res.Outcome != validate.Blocked || res.Reason != validate.ReasonBaseline {
		t.Fatalf("baseline failure without tests: %+v", res)
	}
}

func TestRunReuse(t *testing.T) {
	f := newFixture(t)
	counter := filepath.Join(t.TempDir(), "n")
	p := validate.Profile{ID: "p", Checks: []validate.Check{check("build", true, helperArgv("count", counter)...)}}
	first := f.run(t, "v1", p, nil)
	second := f.run(t, "v2", p, func(r *validate.Request) { r.Prior = []validate.Result{first}; r.Kind = validate.KindIntegration })
	if second.ReusedFrom != "v1" || second.ID != "v2" || second.Kind != validate.KindIntegration || second.Outcome != validate.Pass {
		t.Fatalf("reuse: %+v", second)
	}
	b, _ := os.ReadFile(counter)
	if strings.Count(string(b), "\n") != 1 {
		t.Fatal("reused validation executed the check")
	}
	third := f.run(t, "v3", p, func(r *validate.Request) { r.Prior = []validate.Result{first}; r.WorkspaceClass = validate.ClassPooled })
	if third.ReusedFrom != "" {
		t.Fatal("a different workspace class must not reuse")
	}
}

// Reuse alone answers from a prior pass, without a work tree or a check: only
// a pass, and only of the same tree.
func TestReuse(t *testing.T) {
	r := validate.Runner{Root: t.TempDir()}
	p := validate.Profile{ID: "p", Checks: []validate.Check{check("build", true, helperArgv("exit", "0")...)}}
	req := validate.Request{ID: "v2", Kind: validate.KindIntegration, RunID: "r1", Commit: "c2", Tree: "t1", Profile: p}
	key := validate.ReuseKey("t1", p.Digest(), validate.Fingerprint(p, validate.ClassClean, nil), validate.ClassClean)
	prior := func(outcome string, key digest.Digest) []validate.Result {
		return []validate.Result{{ID: "v1", Kind: validate.KindCandidate, Commit: "c1", Outcome: outcome, ReuseKey: key, DurationMS: 900}}
	}
	req.Prior = prior(validate.Pass, key)
	got, ok := r.Reuse(req)
	if !ok || got.ID != "v2" || got.ReusedFrom != "v1" || got.Kind != validate.KindIntegration || got.Commit != "c2" || got.DurationMS != 0 {
		t.Fatalf("reuse: %v %+v", ok, got)
	}
	for _, outcome := range []string{validate.Fail, validate.Blocked} {
		req.Prior = prior(outcome, key)
		if got, ok := r.Reuse(req); ok {
			t.Errorf("a prior %s was reused: %+v", outcome, got)
		}
	}
	req.Prior, req.Tree = prior(validate.Pass, key), "t2"
	if got, ok := r.Reuse(req); ok {
		t.Errorf("a pass of another tree was reused: %+v", got)
	}
	if es, _ := os.ReadDir(r.Root); len(es) != 0 {
		t.Errorf("reuse left %d entries on disk", len(es))
	}
}

func TestRunPooledWorkspace(t *testing.T) {
	f := newFixture(t)
	p := validate.Profile{ID: "p", Checks: []validate.Check{check("build", true, helperArgv("exit", "0")...)}}
	mod := func(r *validate.Request) { r.WorkspaceClass = validate.ClassPooled }
	f.run(t, "v1", p, mod)
	pool := filepath.Join(f.runner.Root, "pool", "r1")
	gittest.WriteFile(t, pool, "build/cache.bin", "keep")
	gittest.WriteFile(t, pool, "stray.txt", "remove")
	f.run(t, "v2", p, mod)
	if _, err := os.Stat(filepath.Join(pool, "build", "cache.bin")); err != nil {
		t.Fatal("pooled work tree must keep ignored build outputs")
	}
	if _, err := os.Stat(filepath.Join(pool, "stray.txt")); !os.IsNotExist(err) {
		t.Fatal("pooled work tree must remove untracked files")
	}
}

// A run has a pooled work tree for each validation it runs at the same time
// (Request.Pool): the first is named by the run, the n-th by the run, "+" and
// n. Pools lists the run's own, in order, and nothing of another run's.
func TestRunPooledWorkspaces(t *testing.T) {
	f := newFixture(t)
	p := validate.Profile{ID: "p", Checks: []validate.Check{check("build", true, helperArgv("exit", "0")...)}}
	f.run(t, "v1", p, func(r *validate.Request) { r.WorkspaceClass = validate.ClassPooled })
	f.run(t, "v2", p, func(r *validate.Request) { r.WorkspaceClass, r.Pool = validate.ClassPooled, 3 })
	root := filepath.Join(f.runner.Root, "pool")
	first, third := filepath.Join(root, "r1"), filepath.Join(root, "r1+3")
	if first != f.runner.PoolDir("r1") {
		t.Fatalf("first pool %s, PoolDir %s", first, f.runner.PoolDir("r1"))
	}
	// Other runs' work trees, and names that are no pool of r1.
	for _, name := range []string{"r1.2", "r1+1", "r1+02", "r1+x", "r10", "r1+2+2"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.runner.Pools("r1"); len(got) != 2 || got[0] != first || got[1] != third {
		t.Fatalf("pools of r1: %v", got)
	}
	if got := f.runner.Pools("r1.2"); len(got) != 1 || got[0] != filepath.Join(root, "r1.2") {
		t.Fatalf("pools of r1.2: %v", got)
	}
	if err := f.runner.RemovePool(context.Background(), third); err != nil {
		t.Fatal(err)
	}
	if got := f.runner.Pools("r1"); len(got) != 1 || got[0] != first {
		t.Fatalf("pools of r1 after a removal: %v", got)
	}
}

// Validations of one run that run at the same time share the run's directory
// of one-off work trees and that of temporary directories: one that ends and
// removes the run's emptied directory must not take it away from one that is
// making its own in it (CL-135: the engine's RunValidations made it happen).
func TestRunValidationsOfARunAtOnce(t *testing.T) {
	f := newFixture(t)
	p := validate.Profile{ID: "p", Env: []string{"GO_WANT_HELPER_PROCESS=1"}, Checks: []validate.Check{check("build", true, helperArgv("exit", "0")...)}}
	// One first, so that git's own directory of work trees is there.
	f.run(t, "v0", p, nil)
	const workers, each = 6, 8
	errs := make(chan error, workers*each)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < each; j++ {
				req := validate.Request{ID: fmt.Sprintf("v%d-%d", i, j), Kind: validate.KindBaseline, RunID: "r1", Commit: f.commit, Tree: f.tree, Profile: p}
				if res, err := f.runner.Run(ctx, req); err != nil {
					errs <- fmt.Errorf("%s: %w", req.ID, err)
				} else if res.Outcome != validate.Pass {
					errs <- fmt.Errorf("%s: %s %s", req.ID, res.Outcome, res.Reason)
				}
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	// What they had on disk went with the last one.
	for _, d := range []string{"ws", "tmp"} {
		if _, err := os.Stat(filepath.Join(f.runner.Root, d, "r1")); !os.IsNotExist(err) {
			t.Errorf("the run's %s directory is still there: %v", d, err)
		}
	}
}

// A required check that exits non-zero with an all-pass report fails: the
// exit code is not hidden by the report (review G4).
func TestRunExitCodeWithPassingReport(t *testing.T) {
	f := newFixture(t)
	c := check("unit", true, helperArgv("junit-exit", "build/r.xml", "a:pass,b:pass", "1")...)
	c.JUnit = []string{"build/r.xml"}
	res := f.run(t, "v1", validate.Profile{ID: "p", Checks: []validate.Check{c}}, nil)
	if res.Outcome != validate.Fail || res.Reason != validate.ReasonRequiredFailed {
		t.Fatalf("no baseline: %+v", res)
	}
	base := f.run(t, "b1", validate.Profile{ID: "p", Checks: []validate.Check{withJUnit(check("unit", true, helperArgv("junit", "build/r.xml", "a:pass,b:pass")...))}}, nil)
	res = f.run(t, "v2", validate.Profile{ID: "p", Checks: []validate.Check{c}}, func(r *validate.Request) { r.Baseline = &base })
	if res.Outcome != validate.Fail || res.Reason != validate.ReasonRequiredFailed {
		t.Fatalf("with a passing baseline: %+v", res)
	}
}

func withJUnit(c validate.Check) validate.Check {
	c.JUnit = []string{"build/r.xml"}
	return c
}

// A preexisting failure P and a flaky regression R: R fails in the first
// run only. The check is flaky (blocked), not a pass (review G4).
func TestRunFlakyNextToPreexisting(t *testing.T) {
	f := newFixture(t)
	counter := filepath.Join(t.TempDir(), "n")
	base := f.run(t, "b1", validate.Profile{ID: "p", Checks: []validate.Check{withJUnit(check("unit", true, helperArgv("junit", "build/r.xml", "p:fail,r:pass")...))}}, nil)
	c := withJUnit(check("unit", true, helperArgv("junit-seq", "build/r.xml", counter, "p:fail,r:fail", "p:fail,r:pass")...))
	res := f.run(t, "v1", validate.Profile{ID: "p", Checks: []validate.Check{c}}, func(r *validate.Request) { r.Baseline = &base })
	if res.Outcome != validate.Blocked || res.Reason != validate.ReasonFlaky || strings.Join(res.Checks[0].FlakyTests, ",") != "c::r" {
		t.Fatalf("flaky next to preexisting: %+v", res)
	}
}

// A check that exits 0 while a background child keeps its output open is a
// pass with a warning, and the child is ended (review G6): through the
// check's process group on POSIX, through its job object on Windows (AT19).
func TestRunBackgroundChild(t *testing.T) {
	f := newFixture(t)
	pidFile := filepath.Join(t.TempDir(), "pid")
	res := f.run(t, "v1", validate.Profile{ID: "p", Checks: []validate.Check{check("serve", true, helperArgv("background", pidFile)...)}}, nil)
	if res.Outcome != validate.Pass || len(res.Warnings) == 0 {
		t.Fatalf("background child: %+v", res)
	}
	b, _ := os.ReadFile(pidFile)
	pid, _ := strconv.Atoi(string(b))
	deadline := time.Now().Add(5 * time.Second)
	for alive(pid) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if alive(pid) {
		t.Fatalf("background child %d survived", pid)
	}
}

// A run stopped by the caller returns the context error, not a verdict.
func TestRunCancelledByCaller(t *testing.T) {
	f := newFixture(t)
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	p := validate.Profile{ID: "p", Env: []string{"GO_WANT_HELPER_PROCESS=1"}, Checks: []validate.Check{check("unit", true, helperArgv("exit", "0")...)}}
	_, err := f.runner.Run(cctx, validate.Request{ID: "v1", Kind: validate.KindCandidate, RunID: "r1", Commit: f.commit, Tree: f.tree, Profile: p})
	if err == nil {
		t.Fatal("a cancelled run must return an error")
	}
}

// A report that does not parse is reported as a warning.
func TestRunUnparsedReportWarns(t *testing.T) {
	f := newFixture(t)
	c := withJUnit(check("unit", true, helperArgv("garbage-report", "build/r.xml")...))
	res := f.run(t, "v1", validate.Profile{ID: "p", Checks: []validate.Check{c}}, nil)
	if len(res.Warnings) == 0 || !strings.Contains(strings.Join(res.Warnings, " "), "not parsed") {
		t.Fatalf("warnings: %v", res.Warnings)
	}
}

// AT10: a validation that passed on one platform says nothing about
// another. The result names where its checks ran, and a runner for another
// platform does not reuse it: the checks run again there. Each platform
// reuses only its own results.
func TestRunDoesNotReuseAcrossPlatforms(t *testing.T) {
	f := newFixture(t)
	counter := filepath.Join(t.TempDir(), "n")
	p := validate.Profile{ID: "p", Checks: []validate.Check{check("build", true, helperArgv("count", counter)...)}}
	runs := func() int {
		b, _ := os.ReadFile(counter)
		return strings.Count(string(b), "\n")
	}
	here := f.run(t, "v-here", p, nil)
	if here.Platform != runtime.GOOS+"/"+runtime.GOARCH || here.Outcome != validate.Pass || runs() != 1 {
		t.Fatalf("first run: %+v, %d executions", here, runs())
	}
	wsl := f
	wsl.runner.Platform = "linux/amd64 (wsl)"
	there := wsl.run(t, "v-wsl", p, func(r *validate.Request) { r.Prior = []validate.Result{here} })
	if there.ReusedFrom != "" || there.Platform != "linux/amd64 (wsl)" || runs() != 2 || there.ReuseKey == here.ReuseKey || there.EnvFingerprint == here.EnvFingerprint {
		t.Fatalf("a result of another platform was reused: %+v, %d executions", there, runs())
	}
	// Each side reuses its own result and keeps its platform.
	prior := func(r *validate.Request) { r.Prior = []validate.Result{there, here} }
	again := f.run(t, "v-here-2", p, prior)
	if again.ReusedFrom != "v-here" || again.Platform != here.Platform || runs() != 2 {
		t.Fatalf("reuse on this platform: %+v, %d executions", again, runs())
	}
	againThere := wsl.run(t, "v-wsl-2", p, prior)
	if againThere.ReusedFrom != "v-wsl" || againThere.Platform != "linux/amd64 (wsl)" || runs() != 2 {
		t.Fatalf("reuse on the other platform: %+v, %d executions", againThere, runs())
	}
}

// TestLeftoversOfAValidationThatDidNotEnd: when the process that ran a
// validation dies, the validation's own cleanup does not happen. What it had
// on disk is found by run and removed: its one-off work tree with the
// registration in the repository, a directory git had not made a work tree
// yet, and the temporary directory of the checks. Other runs are not
// touched.
func TestLeftoversOfAValidationThatDidNotEnd(t *testing.T) {
	f := newFixture(t)
	root := f.runner.Root
	mkdir := func(parts ...string) string {
		dir := filepath.Join(append([]string{root}, parts...)...)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		gittest.WriteFile(t, dir, "out.txt", "written by a check\n")
		return dir
	}
	// As Run makes them: a work tree of the commit, with what the checks built.
	dead := filepath.Join(root, "ws", "r1", "v-dead")
	f.repo.Git("worktree", "add", "-q", "--detach", dead, f.commit)
	gittest.WriteFile(t, dead, "build/out.o", "x")
	deadTmp := mkdir("tmp", "r1", "v-dead")
	half := mkdir("ws", "r1", "v-half")       // died while git was creating the work tree
	pooledTmp := mkdir("tmp", "r1", "v-pool") // a pooled validation has no work tree of its own
	other := filepath.Join(root, "ws", "r2", "v-other")
	f.repo.Git("worktree", "add", "-q", "--detach", other, f.commit)

	got := f.runner.Leftovers("r1")
	want := []validate.Leftover{{ID: "v-dead", Dir: dead, Temp: deadTmp}, {ID: "v-half", Dir: half}, {ID: "v-pool", Temp: pooledTmp}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("leftovers of r1:\n got %+v\nwant %+v", got, want)
	}
	if got[0].Path() != dead || got[2].Path() != pooledTmp {
		t.Fatalf("paths %q %q", got[0].Path(), got[2].Path())
	}
	for _, l := range got {
		if err := f.runner.RemoveLeftover(ctx, l); err != nil {
			t.Fatalf("removing %+v: %v", l, err)
		}
	}
	for _, dir := range []string{dead, deadTmp, half, pooledTmp, filepath.Join(root, "ws", "r1"), filepath.Join(root, "tmp", "r1")} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("%s is still there (%v)", dir, err)
		}
	}
	if len(f.runner.Leftovers("r1")) != 0 {
		t.Fatalf("leftovers after the removal: %+v", f.runner.Leftovers("r1"))
	}
	// The other run's is where it was, and it is the only work tree the
	// repository still knows besides its own.
	if l := f.runner.Leftovers("r2"); len(l) != 1 || l[0].Dir != other {
		t.Fatalf("leftovers of r2: %+v", l)
	}
	if _, err := os.Stat(filepath.Join(other, ".gitignore")); err != nil {
		t.Fatalf("the other run's work tree: %v", err)
	}
	if out := f.repo.Git("worktree", "list", "--porcelain"); strings.Count(out, "worktree ") != 2 {
		t.Fatalf("work trees the repository knows:\n%s", out)
	}
}

// TestRunningValidationIsNotALeftover: what a validation has on disk while
// it runs in this process is not a leftover; nothing takes its work tree
// away under its checks.
func TestRunningValidationIsNotALeftover(t *testing.T) {
	f := newFixture(t)
	release := filepath.Join(t.TempDir(), "release")
	p := validate.Profile{ID: "p", Env: []string{"GO_WANT_HELPER_PROCESS=1"},
		Checks: []validate.Check{check("held", true, helperArgv("wait", release)...)}}
	type outcome struct {
		res validate.Result
		err error
	}
	ended := make(chan outcome, 1)
	go func() {
		res, err := f.runner.Run(ctx, validate.Request{ID: "v1", Kind: validate.KindCandidate, RunID: "r1", Commit: f.commit, Tree: f.tree, Profile: p})
		ended <- outcome{res, err}
	}()
	// The check waits for the file, so the validation is running from the
	// moment its temporary directory is there until the file is written.
	tmp := filepath.Join(f.runner.Root, "tmp", "r1", "v1")
	for began := time.Now(); ; time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(tmp); err == nil {
			break
		}
		select {
		case o := <-ended:
			t.Fatalf("the validation ended before its check was released: %+v %v", o.res, o.err)
		default:
		}
		if time.Since(began) > 2*time.Minute {
			t.Fatal("the validation did not get as far as its checks")
		}
	}
	if l := f.runner.Leftovers("r1"); len(l) != 0 {
		t.Fatalf("a running validation is listed as a leftover: %+v", l)
	}
	if _, err := os.Stat(filepath.Join(f.runner.Root, "ws", "r1", "v1", ".gitignore")); err != nil {
		t.Fatalf("the running validation's work tree: %v", err)
	}
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	o := <-ended
	if o.err != nil || o.res.Outcome != validate.Pass {
		t.Fatalf("validation: %+v %v", o.res, o.err)
	}
	if l := f.runner.Leftovers("r1"); len(l) != 0 {
		t.Fatalf("leftovers after the validation ended: %+v", l)
	}
}
