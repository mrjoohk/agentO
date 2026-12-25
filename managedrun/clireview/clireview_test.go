package clireview_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/clireview"
	"github.com/aoagents/agent-orchestrator/managedrun/desktop"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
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
	switch mode {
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
	if lines[2] != review.RenderBrief(req.Brief) || !strings.Contains(lines[2], "add the 2+2 case") {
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
	if seen, err = os.ReadFile(filepath.Join(out, "seen.txt")); err != nil || !strings.HasSuffix(string(seen), "\n\n# Plan request\nthe brief") || !strings.Contains(string(seen), review.NoCommands) {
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
