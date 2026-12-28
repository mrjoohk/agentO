package clireview_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/clireview"
	"github.com/aoagents/agent-orchestrator/managedrun/desktop"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
	"github.com/aoagents/agent-orchestrator/managedrun/planner"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// TestHelperProcess is the fake review CLI: the test binary run again with
// CLIREVIEW_HELPER set. It never runs as a test of its own.
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv("CLIREVIEW_HELPER")
	if mode == "" {
		return
	}
	in, _ := io.ReadAll(os.Stdin)
	wd, _ := os.Getwd()
	// "first,second" are the modes of the two runs of one conversation.
	args := os.Args[slices.Index(os.Args, "-test.run=^TestHelperProcess$")+1:]
	first, second, _ := strings.Cut(mode, ",")
	n := 1
	if mode = first; slices.Contains(args, "--carry") {
		n, mode = 2, second
	}
	if out := os.Getenv("CLIREVIEW_OUT"); out != "" {
		_ = os.WriteFile(filepath.Join(out, fmt.Sprintf("run-%d.txt", n)), []byte(strings.Join(args, " ")+"\n"+wd+"\n"+os.Getenv("SECRET_KEY")+"\n"+string(in)), 0o600)
	}
	switch mode {
	case "note":
		// What Claude Code's own reminder made of a review (B12 F79).
		fmt.Println(note)
	case "plan":
		fmt.Println(`{"questions": ["Which one?"]}`)
	case "slownote":
		time.Sleep(1500 * time.Millisecond)
		fmt.Println(note)
	case "ok":
		// Proof of what it got: the brief on stdin, the work tree, the env.
		_ = os.WriteFile(filepath.Join(os.Getenv("CLIREVIEW_OUT"), "seen.txt"),
			[]byte(fmt.Sprintf("%s\n%s\n%s", wd, os.Getenv("SECRET_KEY"), in)), 0o600)
		_ = os.WriteFile(filepath.Join(os.Getenv("CLIREVIEW_OUT"), "effort.txt"), []byte(os.Getenv("CLAUDE_CODE_EFFORT_LEVEL")), 0o600)
		fmt.Println("Looked at the diff. Tool output: {\"verdict\": \"changes\", \"findings\": []} was quoted.")
		fmt.Println(`{"verdict": "approve", "per_req": {"REQ-1": "met"}, "findings": [{"id": "F1", "severity": "nit", "claim": "naming"}]}`)
	case "empty":
		// What headless agy does when a command is declined (F65).
	case "noresult":
		fmt.Println("I could not finish.")
	case "fail":
		fmt.Fprintln(os.Stderr, "auth required")
		os.Exit(3)
	case "slow":
		time.Sleep(time.Minute)
	}
	os.Exit(0)
}

func helper(t *testing.T, mode string, timeout time.Duration) (clireview.Reviewer, string) {
	t.Helper()
	out := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return clireview.Reviewer{Commands: map[string]clireview.Command{
		"review-cli": {Argv: []string{exe, "-test.run=^TestHelperProcess$"}, Timeout: timeout},
	}}, out
}

func request(t *testing.T, mode, out string) engine.ReviewRequest {
	ws := t.TempDir()
	env := append(os.Environ(), "CLIREVIEW_HELPER="+mode, "CLIREVIEW_OUT="+out, "SECRET_KEY=")
	return engine.ReviewRequest{RunID: "run-1", TaskID: "T01", AttemptID: "T01-a1", Workspace: ws, Binding: "review-cli", Env: env,
		Brief: review.Brief{Mode: review.ModeFull, RunID: "run-1", TaskID: "T01", Goal: "add the 2+2 case", Requirements: []string{"REQ-1"},
			Base: "aaaa", Commit: "bbbb", Changed: []string{"src/t01.txt"}, Criteria: []string{}, IntegrityFlags: []string{}, Prior: []review.Disposition{}}}
}

func TestReviewRunsInSnapshotWithManagedEnv(t *testing.T) {
	t.Setenv("SECRET_KEY", "daemon-secret")
	r, out := helper(t, "ok", 0)
	req := request(t, "ok", out)
	res, err := r.Review(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != review.VerdictApprove || len(res.Findings) != 1 || res.Findings[0].ID != "F1" || res.PerReq["REQ-1"] != "met" {
		t.Fatalf("result %+v", res)
	}
	seen, err := os.ReadFile(filepath.Join(out, "seen.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitN(string(seen), "\n", 3)
	if a, b := filepath.Clean(lines[0]), filepath.Clean(req.Workspace); !strings.EqualFold(a, b) {
		t.Fatalf("ran in %q, want %q", a, b)
	}
	if lines[1] != "" {
		t.Fatalf("the daemon's variable reached the reviewer: %q", lines[1])
	}
	if lines[2] != review.RenderBrief(req.Brief)+clireview.SessionNote || !strings.Contains(lines[2], "add the 2+2 case") {
		t.Fatalf("stdin was not the rendered brief:\n%s", lines[2])
	}
}

func TestReviewErrors(t *testing.T) {
	for _, tc := range []struct {
		mode, want string
		timeout    time.Duration
	}{
		{"noresult", "without a result object", 0},
		{"fail", "auth required", 0},
		{"slow", "did not finish", 2 * time.Second},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			r, out := helper(t, tc.mode, tc.timeout)
			start := time.Now()
			_, err := r.Review(context.Background(), request(t, tc.mode, out))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %v, want %q", err, tc.want)
			}
			if time.Since(start) > 45*time.Second {
				t.Fatalf("took %s", time.Since(start))
			}
		})
	}
	r, out := helper(t, "ok", 0)
	req := request(t, "ok", out)
	req.Binding = "other"
	if _, err := r.Review(context.Background(), req); err == nil {
		t.Fatal("unknown binding accepted")
	}
}

// TestReviewWithoutCommands: a reviewer whose session cannot run git gets the
// change in its brief, read with the run's git, and is told to run nothing; an
// empty answer says what it most likely means (F65).
func TestReviewWithoutCommands(t *testing.T) {
	repo := gittest.New(t)
	repo.Write("calc.py", "def add(a, b):\n    return a + b\n")
	base := repo.Commit("base")
	repo.Write("calc.py", "def add(a, b):\n    return a - b\n")
	commit := repo.Commit("change")
	r, out := helper(t, "ok", 0)
	c := r.Commands["review-cli"]
	c.NoCommands = true
	r.Commands["review-cli"] = c
	req := request(t, "ok", out)
	req.Workspace, req.Brief.Base, req.Brief.Commit = repo.Dir, base, commit
	git := &countingGit{}
	for _, g := range []gitx.Runner{git, nil} {
		req.Git = g
		if _, err := r.Review(context.Background(), req); err != nil {
			t.Fatal(err)
		}
		seen, err := os.ReadFile(filepath.Join(out, "seen.txt"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{review.NoCommands, "-    return a + b\n+    return a - b\n", "add the 2+2 case"} {
			if !strings.Contains(string(seen), want) {
				t.Fatalf("the brief lacks %q:\n%s", want, seen)
			}
		}
		if err := os.Remove(filepath.Join(out, "seen.txt")); err != nil {
			t.Fatal(err)
		}
	}
	if git.n != 1 || req.Brief.Inline != nil {
		t.Fatalf("the run's git was used %d times; the request was changed: %v", git.n, req.Brief.Inline != nil)
	}
	req.Brief.Commit = strings.Repeat("0", 40)
	if _, err := r.Review(context.Background(), req); err == nil || !strings.Contains(err.Error(), "reading the change for review-cli") {
		t.Fatalf("a change that cannot be read: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "seen.txt")); err == nil {
		t.Fatal("the reviewer ran without the change")
	}
	req.Brief.Commit = commit
	req.Env = append(req.Env, "CLIREVIEW_HELPER=empty")
	if _, err := r.Review(context.Background(), req); err == nil || !strings.Contains(err.Error(), "ended without an answer (it ends its turn when it asks for a permission)") {
		t.Fatalf("empty answer: %v", err)
	}
	c.NoCommands = false
	r.Commands["review-cli"] = c
	if _, err := r.Review(context.Background(), req); err == nil || !strings.HasSuffix(err.Error(), "ended without an answer") {
		t.Fatalf("empty answer of another program: %v", err)
	}
}

const note = "I've found no blocker so far, and I'm now writing up three smaller findings."

var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// run is what the fake CLI was run with.
type run struct{ option, id, dir, secret, stdin string }

// carrying makes the fake CLI one whose conversation can be carried on, and
// runs reads what it was run with, one entry a run.
func carrying(t *testing.T, timeout time.Duration) (c clireview.Command, out string, runs func() []run) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	out = t.TempDir()
	return clireview.Command{Argv: []string{exe, "-test.run=^TestHelperProcess$", "--"}, Timeout: timeout, StartAs: "--start", CarryOn: "--carry"}, out, func() []run {
		t.Helper()
		var rs []run
		for n := 1; ; n++ {
			b, err := os.ReadFile(filepath.Join(out, fmt.Sprintf("run-%d.txt", n)))
			if os.IsNotExist(err) {
				return rs
			}
			if err != nil {
				t.Fatal(err)
			}
			f := strings.SplitN(string(b), "\n", 4)
			args := strings.Fields(f[0])
			if len(args) != 3 || args[0] != "--" {
				t.Fatalf("run %d got the arguments %q", n, f[0])
			}
			rs = append(rs, run{args[1], args[2], f[1], f[2], f[3]})
		}
	}
}

// B12 F79: a review that ends with a word about itself instead of its result
// is not lost: its conversation is carried on once and asked for the result.
func TestReviewAskedAgain(t *testing.T) {
	c, out, runs := carrying(t, 0)
	r := clireview.Reviewer{Commands: map[string]clireview.Command{"review-cli": c}}
	req := request(t, "note,ok", out)
	req.Env = append(req.Env, "SECRET_KEY=kept")
	res, err := r.Review(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != review.VerdictApprove || len(res.Findings) != 1 || res.AskedAgain != note {
		t.Fatalf("result %+v", res)
	}
	rs := runs()
	if len(rs) != 2 || rs[0].option != "--start" || rs[1].option != "--carry" || rs[0].id != rs[1].id || !uuid.MatchString(rs[0].id) {
		t.Fatalf("runs %+v", rs)
	}
	if rs[0].stdin != review.RenderBrief(req.Brief)+clireview.SessionNote || rs[1].stdin != clireview.AskAgain {
		t.Fatalf("told first %q, then %q", rs[0].stdin, rs[1].stdin)
	}
	for _, x := range rs {
		if !strings.EqualFold(evalDir(t, x.dir), evalDir(t, req.Workspace)) || x.secret != "kept" {
			t.Fatalf("ran in %q with %q", x.dir, x.secret)
		}
	}
	// Another review is another conversation.
	if _, err := r.Review(context.Background(), req); err != nil || runs()[0].id == rs[0].id {
		t.Fatalf("the second review: %v, conversation %s again", err, rs[0].id)
	}

	for _, tc := range []struct {
		name, mode string
		runs       int
		want       []string
	}{
		{"no result again", "note,noresult", 2, []string{"without a result object: " + note, "asked for it once more, it ended without one again: I could not finish."}},
		{"no answer at first", "empty,note", 2, []string{"without a result object: no answer; asked", "again: " + note}},
		{"no answer again", "note,empty", 2, []string{note, "it ended without one again: no answer"}},
		{"carrying on fails", "note,fail", 2, []string{note, "asked for it once more, it failed: ", "auth required"}},
		{"the first run fails", "fail,ok", 1, []string{"auth required"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, out, runs := carrying(t, 0)
			r := clireview.Reviewer{Commands: map[string]clireview.Command{"review-cli": c}}
			res, err := r.Review(context.Background(), request(t, tc.mode, out))
			if err == nil {
				t.Fatalf("result %+v", res)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
			if n := len(runs()); n != tc.runs {
				t.Errorf("%d runs, want %d", n, tc.runs)
			}
		})
	}
	t.Run("a result at once", func(t *testing.T) {
		c, out, runs := carrying(t, 0)
		r := clireview.Reviewer{Commands: map[string]clireview.Command{"review-cli": c}}
		res, err := r.Review(context.Background(), request(t, "ok,fail", out))
		if err != nil || res.AskedAgain != "" || len(runs()) != 1 {
			t.Fatalf("result %+v, %v, %d runs", res, err, len(runs()))
		}
	})
}

// Both runs share the time of one, and a stop during the second is a stop.
func TestAskedAgainWithinTheSameTime(t *testing.T) {
	c, out, runs := carrying(t, 4*time.Second)
	r := clireview.Reviewer{Commands: map[string]clireview.Command{"review-cli": c}}
	start := time.Now()
	_, err := r.Review(context.Background(), request(t, "slownote,slow", out))
	if took := time.Since(start); err == nil || !strings.Contains(err.Error(), "it failed: clireview: review-cli did not finish within") || took > 5500*time.Millisecond+6*time.Second || len(runs()) != 2 {
		t.Fatalf("after %s: %v", took, err)
	}
	if strings.Contains(err.Error(), "within 4s") {
		t.Fatalf("the second run got the whole time again: %v", err)
	}

	c, out, runs = carrying(t, 0)
	r = clireview.Reviewer{Commands: map[string]clireview.Command{"review-cli": c}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for len(runs()) < 2 && ctx.Err() == nil {
			time.Sleep(20 * time.Millisecond)
		}
		cancel()
	}()
	if _, err := r.Review(ctx, request(t, "note,slow", out)); !errors.Is(err, context.Canceled) {
		t.Fatalf("a stop during the second run: %v", err)
	}
}

// The planning agent is asked again the same way; what it said first stays in
// the answer, which is the evidence of the attempt.
func TestPlannerAskedAgain(t *testing.T) {
	for _, tc := range []struct {
		mode string
		runs int
		ok   bool
		want []string
	}{
		{"note,plan", 2, true, []string{note, "was asked for them once more"}},
		{"note,noresult", 2, false, []string{note, "I could not finish."}},
		{"note,fail", 2, false, []string{note, "it failed: ", "auth required"}},
		{"plan,fail", 1, true, nil},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			c, out, runs := carrying(t, 0)
			p := clireview.Planner{Commands: map[string]clireview.Command{"plan-cli": c}}
			env := append(os.Environ(), "CLIREVIEW_HELPER="+tc.mode, "CLIREVIEW_OUT="+out)
			text, err := p.Plan(context.Background(), engine.PlanRequest{ID: "d1", Workspace: t.TempDir(), Binding: "plan-cli", Brief: "the brief", Env: env})
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := planner.ParseProposal(text); ok != tc.ok {
				t.Errorf("a proposal %v, want %v:\n%s", ok, tc.ok, text)
			}
			for _, w := range tc.want {
				if !strings.Contains(text, w) {
					t.Errorf("the answer lacks %q:\n%s", w, text)
				}
			}
			rs := runs()
			if len(rs) != tc.runs || rs[0].stdin != "the brief"+clireview.SessionNote || tc.runs == 2 && (rs[1].stdin != clireview.AskAgain || rs[1].id != rs[0].id) {
				t.Errorf("runs %+v", rs)
			}
		})
	}
}

type countingGit struct {
	gitx.ExecRunner
	n int
}

func (g *countingGit) Run(ctx context.Context, c gitx.Cmd) (gitx.Result, error) {
	g.n++
	return g.ExecRunner.Run(ctx, c)
}

func TestDefaultCommands(t *testing.T) {
	if clireview.Claude("", "", "").NoCommands || clireview.Codex("", "", "").NoCommands {
		t.Fatal("a reviewer that can read with git is kept from it")
	}
	c := clireview.Claude("", "", "")
	if c.StartAs != "--session-id" || c.CarryOn != "--resume" {
		t.Fatalf("claude's conversation is started with %q and carried on with %q", c.StartAs, c.CarryOn)
	}
	for _, o := range []clireview.Command{clireview.Codex("", "", ""), clireview.Agy("", "m")} {
		if o.StartAs != "" || o.CarryOn != "" {
			t.Fatalf("%s is run with options it does not have: %q, %q", o.Argv[0], o.StartAs, o.CarryOn)
		}
	}
	joined := strings.Join(c.Argv, " ")
	for _, want := range []string{"claude -p", "--permission-mode default", "--allowedTools Read,Grep,Glob,Bash(git diff:*)", "--disallowedTools Edit,Write"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("claude argv %q lacks %q", joined, want)
		}
	}
	if strings.Contains(joined, "bypass") {
		t.Fatalf("claude argv bypasses permissions: %q", joined)
	}
	x := strings.Join(clireview.Codex("", "", "").Argv, " ")
	if !strings.Contains(x, " --sandbox read-only") || !strings.HasPrefix(x, "codex exec ") || !strings.HasSuffix(x, " -") {
		t.Fatalf("codex argv %q", x)
	}
}

// CL-184: a model and an effort go into the command, each on its own; without
// them the command is the one of before, and the user's settings decide.
func TestCommandsWithModelAndEffort(t *testing.T) {
	claude := " --allowedTools " + strings.Join(clireview.ReadTools, ",") + " --disallowedTools " + strings.Join(clireview.WriteTools, ",") +
		"," + strings.Join(desktop.ClaudeTools, ",")
	codex := " -c " + desktop.CodexOff() + " --sandbox read-only --skip-git-repo-check --color never -"
	for _, tc := range []struct {
		make          func(bin, model, effort string) clireview.Command
		model, effort string
		want          string
	}{
		{clireview.Claude, "", "", "claude -p --output-format text --permission-mode default" + claude},
		{clireview.Claude, "sonnet", "", "claude -p --output-format text --permission-mode default --model sonnet" + claude},
		{clireview.Claude, "", "high", "claude -p --output-format text --permission-mode default --effort high" + claude},
		{clireview.Claude, "sonnet", "high", "claude -p --output-format text --permission-mode default --model sonnet --effort high" + claude},
		{clireview.Codex, "", "", "codex exec" + codex},
		{clireview.Codex, "gpt-6.3-astra", "", "codex exec --model gpt-6.3-astra" + codex},
		{clireview.Codex, "", "medium", "codex exec -c model_reasoning_effort=medium" + codex},
		{clireview.Codex, "gpt-6.3-astra", "medium", "codex exec --model gpt-6.3-astra -c model_reasoning_effort=medium" + codex},
	} {
		if got := strings.Join(tc.make("", tc.model, tc.effort).Argv, " "); got != tc.want {
			t.Errorf("%q %q:\n got %s\nwant %s", tc.model, tc.effort, got, tc.want)
		}
	}
}

// The variable that wins over --effort is kept from Claude Code when an
// effort is set, and only then; the rest of the environment stays.
func TestDroppedVariables(t *testing.T) {
	if d := clireview.Claude("", "sonnet", "").DropEnv; len(d) != 0 {
		t.Fatalf("without an effort the user's variable is dropped: %q", d)
	}
	r, out := helper(t, "ok", 0)
	c := r.Commands["review-cli"]
	c.DropEnv = clireview.Claude("", "", "low").DropEnv
	r.Commands["review-cli"] = c
	req := request(t, "ok", out)
	req.Env = append(req.Env, "SECRET_KEY=kept", "claude_code_effort_level=max", "CLAUDE_CODE_EFFORT_LEVEL=max")
	before := len(req.Env)
	if _, err := r.Review(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	seen, err := os.ReadFile(filepath.Join(out, "seen.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.SplitN(string(seen), "\n", 3); lines[1] != "kept" {
		t.Fatalf("the environment is not the given one: %q", lines[1])
	}
	if e, err := os.ReadFile(filepath.Join(out, "effort.txt")); err != nil || string(e) != "" {
		t.Fatalf("the variable reached the program: %q, %v", e, err)
	}
	if len(req.Env) != before || req.Env[before-1] != "CLAUDE_CODE_EFFORT_LEVEL=max" {
		t.Fatal("the request's environment was changed")
	}
}

// TestPlannerRunsHeadless: the planner binding runs the same way as a
// reviewer (brief on standard input, the work tree, the given environment)
// and returns the answer as written; a failure is an error (B18).
func TestPlannerRunsHeadless(t *testing.T) {
	t.Setenv("SECRET_KEY", "daemon-secret")
	out := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := clireview.Planner{Commands: map[string]clireview.Command{"plan-cli": {Argv: []string{exe, "-test.run=^TestHelperProcess$"}}}}
	ws := t.TempDir()
	env := append(os.Environ(), "CLIREVIEW_HELPER=ok", "CLIREVIEW_OUT="+out, "SECRET_KEY=")
	answer, err := p.Plan(context.Background(), engine.PlanRequest{ID: "d1", Workspace: ws, Binding: "plan-cli", Brief: "# Plan request\nthe brief", Env: env})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(answer, `"verdict": "approve"`) {
		t.Fatalf("answer %q", answer)
	}
	seen, err := os.ReadFile(filepath.Join(out, "seen.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitN(string(seen), "\n", 3)
	if got, _ := filepath.EvalSymlinks(lines[0]); got != evalDir(t, ws) || lines[1] != "" || !strings.Contains(lines[2], "the brief") {
		t.Fatalf("planner saw %q", seen)
	}
	if strings.Contains(lines[2], review.NoCommands) {
		t.Fatalf("a planner that can run commands is told it cannot: %q", lines[2])
	}
	// One that cannot is told so before the brief (F65).
	c := p.Commands["plan-cli"]
	c.NoCommands = true
	p.Commands["plan-cli"] = c
	if _, err := p.Plan(context.Background(), engine.PlanRequest{ID: "d1", Workspace: ws, Binding: "plan-cli", Brief: "# Plan request\nthe brief", Env: env}); err != nil {
		t.Fatal(err)
	}
	if seen, err = os.ReadFile(filepath.Join(out, "seen.txt")); err != nil || !strings.HasSuffix(string(seen), "\n\n# Plan request\nthe brief"+clireview.SessionNote) || !strings.Contains(string(seen), review.NoCommands) {
		t.Fatalf("planner without commands saw %q, %v", seen, err)
	}
	env[len(env)-3] = "CLIREVIEW_HELPER=fail"
	if _, err := p.Plan(context.Background(), engine.PlanRequest{Workspace: ws, Binding: "plan-cli", Env: env}); err == nil || !strings.Contains(err.Error(), "auth required") {
		t.Fatalf("failure: %v", err)
	}
	if _, err := p.Plan(context.Background(), engine.PlanRequest{Workspace: ws, Binding: "other", Env: env}); err == nil {
		t.Fatal("unknown binding accepted")
	}
	if _, err := p.Plan(context.Background(), engine.PlanRequest{Binding: "plan-cli", Env: env}); err == nil {
		t.Fatal("no work tree accepted")
	}
}

func evalDir(t *testing.T, dir string) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Antigravity's -p takes the prompt as an argument only; the brief goes to
// standard input, so the flag must not be there, and the run must not write.
func TestAgyCommand(t *testing.T) {
	c := clireview.Agy("", "gemini-4-neon-high")
	if got := strings.Join(c.Argv, " "); got != "agy --model gemini-4-neon-high --mode plan --sandbox --no-server --output-format text" {
		t.Fatalf("command %q", got)
	}
	if !c.NoCommands {
		t.Fatal("headless agy ends its turn when it declines a command")
	}
}
