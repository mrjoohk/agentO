package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	for args, want := range map[string]options{
		"":            {goPart: true, screen: true, engine: true},
		"full":        {full: true, goPart: true, screen: true, engine: true},
		"engine":      {engine: true},
		"full screen": {full: true, goPart: true, screen: true},
		"GO":          {goPart: true},
		"clean":       {clean: true, goPart: true, screen: true, engine: true},
	} {
		got, err := parseArgs(strings.Fields(args))
		if err != nil || got != want {
			t.Errorf("%q: %+v, %v", args, got, err)
		}
	}
	for _, args := range []string{"fulll", "clean go", "-full"} {
		if _, err := parseArgs(strings.Fields(args)); err == nil {
			t.Errorf("%q was taken", args)
		}
	}
}

func TestJudge(t *testing.T) {
	for _, c := range []struct {
		here, base tally
		want       verdict
	}{
		{tally{5, 5}, tally{5, 5}, preexisting},
		{tally{5, 1}, tally{100, 1}, preexisting},
		{tally{5, 0}, tally{5, 2}, preexisting},
		{tally{5, 0}, tally{5, 0}, unsteady},
		{tally{5, 0}, tally{}, unsteady},
		{tally{5, 1}, tally{100, 0}, ours},
		{tally{5, 5}, tally{}, ours},
		{tally{}, tally{5, 0}, undecided},
		{tally{}, tally{}, undecided},
	} {
		if got := judge(c.here, c.base); got != c.want {
			t.Errorf("%+v %+v: %s, want %s", c.here, c.base, got, c.want)
		}
	}
}

func TestPatchOrder(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"p02_b.patch", "p10_d.patch", "p09_c.patch", "p01_a.patch", "p100_e.patch", "README.md", "b01_old.patch"} {
		write(t, filepath.Join(dir, n), "")
	}
	got, err := patchFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range got {
		names = append(names, filepath.Base(p))
	}
	if want := []string{"p01_a.patch", "p02_b.patch", "p09_c.patch", "p10_d.patch", "p100_e.patch"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("order %v", names)
	}
	write(t, filepath.Join(dir, "p9_again.patch"), "")
	if _, err := patchFiles(dir); err == nil {
		t.Fatal("two patches with one number were taken")
	}
}

func TestAddedTests(t *testing.T) {
	diff := "diff --git a/x/a_test.go b/x/a_test.go\n--- a/x/a_test.go\n+++ b/x/a_test.go\n@@\n+func TestNew(t *testing.T) {\n-func TestOld(t *testing.T) {\n func TestKept(t *testing.T) {\n+func TestMain(m *testing.M) {\n+func Testify() {\n--- /dev/null\n+++ b/y/b_test.go\n+func Test_two(t *testing.T) {\n"
	want := map[string][]string{"x/a_test.go": {"TestNew"}, "y/b_test.go": {"Test_two"}}
	if got := addedTests(diff); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestParseVitest(t *testing.T) {
	doc := `{"numTotalTests":5,"testResults":[
	{"name":"C:/Tmp/here/frontend/src/a.test.ts","status":"failed","assertionResults":[{"fullName":"x one","status":"passed"},{"fullName":"x two","status":"failed","failureMessages":["Error: two is not one\n    at a.test.ts:3"]},{"fullName":"x same","status":"failed"},{"fullName":"x same","status":"passed"},{"fullName":"x todo","status":"pending"}]},
	{"name":"c:/tmp/here/frontend/src/b.test.ts","status":"failed","assertionResults":[]}]}`
	run, err := parseVitest([]byte(doc), "C:/Tmp/here/frontend")
	if err != nil || run.Total != 5 {
		t.Fatal(run, err)
	}
	if got := leaves(run.Files["src/a.test.ts"]); !reflect.DeepEqual(got, []string{"x same", "x two"}) {
		t.Fatalf("a: %v", got)
	}
	if got := leaves(run.Files["src/b.test.ts"]); !reflect.DeepEqual(got, []string{wholeFile}) {
		t.Fatalf("b: %v", got)
	}
	if why := run.Why[screenKey("src/a.test.ts", "x two")]; len(why) != 2 || why[0] != "Error: two is not one" {
		t.Fatalf("why %q", why)
	}
	// Run again, b loads: it counts as a run of the file that passed.
	again, err := parseVitest([]byte(`{"numTotalTests":1,"testResults":[{"name":"C:/Tmp/here/frontend/src/b.test.ts","status":"passed","assertionResults":[{"fullName":"y","status":"passed"}]}]}`), "C:/Tmp/here/frontend")
	if err != nil {
		t.Fatal(err)
	}
	into := map[string]tally{}
	tallyFiles(again, into)
	tallyFiles(run, into)
	if got := into[screenKey("src/b.test.ts", wholeFile)]; got != (tally{2, 1}) {
		t.Fatalf("b loaded %+v", got)
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const head = "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nvar _ = os.Args\n\n"

// TestGoSuiteAgainstTheRelease runs real go tests in two small modules.
func TestGoSuiteAgainstTheRelease(t *testing.T) {
	for _, c := range []struct {
		name, here, base             string
		fails, known, unsteady, runs int
		log                          string
	}{
		{name: "passes", here: "func TestA(t *testing.T) {}\n", runs: 1},
		{name: "known", here: "func TestA(t *testing.T) { t.Fatal(1) }\n", base: "func TestA(t *testing.T) { t.Fatal(1) }\n", known: 1, runs: 1},
		{name: "ours", here: "func TestA(t *testing.T) { t.Fatal(\"broken-here\") }\n", base: "func TestA(t *testing.T) {}\n", fails: 1, runs: 1, log: "broken-here"},
		{name: "a new test", here: "func TestNew(t *testing.T) { t.Fatal(1) }\n", base: "func TestA(t *testing.T) {}\n", fails: 1, runs: 1},
		{
			name: "another case of a known test", known: 1, fails: 1, runs: 3,
			here: "func TestA(t *testing.T) { t.Run(\"old\", func(t *testing.T) { t.Fail() }); t.Run(\"new\", func(t *testing.T) { t.Fail() }) }\n",
			base: "func TestA(t *testing.T) { t.Run(\"old\", func(t *testing.T) { t.Fail() }); t.Run(\"new\", func(t *testing.T) {}) }\n",
		},
		{
			name: "failed once", unsteady: 1, runs: 1,
			here: "func TestA(t *testing.T) { if _, err := os.Stat(\"seen\"); err != nil { os.WriteFile(\"seen\", nil, 0o600); t.Fatal(1) } }\n",
			base: "func TestA(t *testing.T) {}\n",
		},
		{
			// TestB ends the test binary; TestC and TestD would go unseen.
			name: "a dead test binary", known: 1, fails: 1, runs: 4,
			here: "func TestA(t *testing.T) {}\nfunc TestB(t *testing.T) { os.Exit(3) }\nfunc TestC(t *testing.T) {}\nfunc TestD(t *testing.T) { t.Fail() }\n",
			base: "func TestA(t *testing.T) {}\nfunc TestB(t *testing.T) { os.Exit(3) }\nfunc TestC(t *testing.T) {}\nfunc TestD(t *testing.T) {}\n",
		},
		{
			name: "a panic", fails: 1, runs: 3,
			here: "func TestA(t *testing.T) {}\nfunc TestB(t *testing.T) { panic(1) }\nfunc TestC(t *testing.T) {}\n",
			base: "func TestA(t *testing.T) {}\nfunc TestB(t *testing.T) {}\nfunc TestC(t *testing.T) {}\n",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			var log bytes.Buffer
			root := t.TempDir()
			a := &app{out: filepath.Join(root, "out"), log: &log}
			for tree, body := range map[string]string{"here": c.here, "base": c.base} {
				write(t, filepath.Join(root, tree, "go.mod"), "module example.invalid/p\n\ngo 1.24\n")
				write(t, filepath.Join(root, tree, "p_test.go"), head+body)
			}
			if err := os.MkdirAll(a.out, 0o755); err != nil {
				t.Fatal(err)
			}
			runs := a.goSuite("t", c.name, filepath.Join(root, "here"), filepath.Join(root, "base"), nil, []string{"./..."})
			got := fmt.Sprint(a.fails, a.known, a.unsteady, len(runs["example.invalid/p"].Tests))
			if want := fmt.Sprint(c.fails, c.known, c.unsteady, c.runs); got != want || !strings.Contains(log.String(), c.log) {
				t.Fatalf("failed, known, unsteady, tests: %s, want %s\n%s", got, want, &log)
			}
		})
	}
}

func TestGoSuiteThatDoesNotBuildOrRun(t *testing.T) {
	for name, body := range map[string]string{"build": "func TestA(t *testing.T) { undefinedName() }\n", "empty": ""} {
		var log bytes.Buffer
		root := t.TempDir()
		a := &app{out: root, log: &log}
		write(t, filepath.Join(root, "here", "go.mod"), "module example.invalid/p\n\ngo 1.24\n")
		write(t, filepath.Join(root, "here", "p_test.go"), head+body)
		a.goSuite("t", name, filepath.Join(root, "here"), "", nil, []string{"./..."})
		if a.fails == 0 {
			t.Errorf("%s passed\n%s", name, &log)
		}
		if name == "build" && !strings.Contains(log.String(), "undefinedName") {
			t.Errorf("the compiler's words are not in the log\n%s", &log)
		}
	}
}

// Taking the release tree apart must not reach the patched tree's packages.
func TestLinksComeOffWithoutTheirTarget(t *testing.T) {
	root := filepath.Join(t.TempDir(), "with space")
	a := &app{here: filepath.Join(root, "here"), base: filepath.Join(root, "base")}
	kept := map[string]string{}
	for _, dir := range moduleDirs {
		target := filepath.Join(a.here, filepath.FromSlash(dir), "node_modules")
		link := filepath.Join(a.base, filepath.FromSlash(dir), "node_modules")
		write(t, filepath.Join(target, "x", "index.js"), "kept")
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := linkDir(target, link); err != nil {
			t.Fatal(err)
		}
		kept[filepath.Join(target, "x", "index.js")] = filepath.Join(link, "x", "index.js")
	}
	for file, through := range kept {
		if data, err := os.ReadFile(through); err != nil || string(data) != "kept" {
			t.Fatalf("%s is not reached through the link: %v", file, err)
		}
	}
	for range 2 { // the second time there is nothing left to take off
		if err := a.unlinkBase(); err != nil {
			t.Fatal(err)
		}
	}
	for file, through := range kept {
		if _, err := os.Stat(through); err == nil {
			t.Fatalf("the link to %s is still there", file)
		}
		if _, err := os.Stat(file); err != nil {
			t.Fatal(err)
		}
	}
	// Packages installed in the release tree itself are not links.
	own := filepath.Join(a.base, "frontend", "node_modules", "y.js")
	write(t, own, "")
	if err := a.unlinkBase(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(own); err != nil {
		t.Fatal(err)
	}
}

func TestNpmErrorsAreShown(t *testing.T) {
	got := npmErrors("npm warn deprecated glob@7.2.3\r\nnpm error code EALLOWGIT\r\nnpm error Fetching packages of type \"git\" have been disabled\r\n")
	if want := "\n    npm error code EALLOWGIT\n    npm error Fetching packages of type \"git\" have been disabled"; got != want {
		t.Fatalf("got %q", got)
	}
}

func TestOnlyOneRunPerFolder(t *testing.T) {
	root := t.TempDir()
	release, err := alone(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := alone(root); err == nil {
		t.Fatal("a second run on the same folder was let in")
	}
	release()
	again, err := alone(root)
	if err != nil {
		t.Fatalf("after the first ended: %v", err)
	}
	again()
}

func TestEngineStateCountsWhatIsNotCommitted(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := &app{log: io.Discard}
	write("managedrun/engine/a.go", "package engine\n")
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-q", "-m", "x"}} {
		if _, err := a.git(dir, nil, args...); err != nil {
			t.Fatal(err)
		}
	}
	write("managedrun/scripts/x.log", "not the engine")
	if got := engineState(dir); strings.Contains(got, "CHANGED") || !strings.HasPrefix(got, "commit ") {
		t.Fatalf("clean: %q", got)
	}
	write("managedrun/engine/a.go", "package engine // more\n")
	write("managedrun/fact/b.go", "package fact\n")
	if got := engineState(dir); !strings.Contains(got, "WITH 2 FILES") {
		t.Fatalf("changed: %q", got)
	}
}
