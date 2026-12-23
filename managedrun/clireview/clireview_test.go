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
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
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
		fmt.Println("Looked at the diff. Tool output: {\"verdict\": \"changes\", \"findings\": []} was quoted.")
		fmt.Println(`{"verdict": "approve", "per_req": {"REQ-1": "met"}, "findings": [{"id": "F1", "severity": "nit", "claim": "naming"}]}`)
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

func TestDefaultCommands(t *testing.T) {
	c := clireview.Claude("")
	joined := strings.Join(c.Argv, " ")
	for _, want := range []string{"claude -p", "--permission-mode default", "--allowedTools Read,Grep,Glob,Bash(git diff:*)", "--disallowedTools Edit,Write"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("claude argv %q lacks %q", joined, want)
		}
	}
	if strings.Contains(joined, "bypass") {
		t.Fatalf("claude argv bypasses permissions: %q", joined)
	}
	x := strings.Join(clireview.Codex("").Argv, " ")
	if !strings.Contains(x, "exec --sandbox read-only") || !strings.HasSuffix(x, " -") {
		t.Fatalf("codex argv %q", x)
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
}
