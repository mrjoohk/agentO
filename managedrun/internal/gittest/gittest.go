// Package gittest creates throwaway git repositories for tests. Each
// repository runs git with an isolated configuration: no global or system
// config file, a fixed identity and no prompts.
package gittest

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

// Repo is a test repository.
type Repo struct {
	T      testing.TB
	Dir    string
	Runner gitx.Runner
}

// Runner returns an ExecRunner isolated from the user's git configuration.
func Runner(t testing.TB) gitx.Runner {
	t.Helper()
	return gitx.ExecRunner{BaseEnv: isolatedEnv(t)}
}

// PlainRunner runs git like a worker's own commands do: the same isolated
// configuration, but without the orchestrator's safe arguments (no
// gitx.SafeArgs, no blanked secrets). Tests use it to see what the
// worker environment alone blocks.
func PlainRunner(t testing.TB) gitx.Runner {
	t.Helper()
	return plainRunner{env: isolatedEnv(t)}
}

type plainRunner struct{ env []string }

func (p plainRunner) Run(ctx context.Context, c gitx.Cmd) (gitx.Result, error) {
	cmd := exec.CommandContext(ctx, "git", c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = append(append([]string{}, p.env...), c.Env...)
	if c.Stdin != nil {
		cmd.Stdin = bytes.NewReader(c.Stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	res := gitx.Result{Stdout: out.Bytes(), Stderr: errb.Bytes()}
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		res.Code = ee.ExitCode()
	default:
		return res, err
	}
	if res.Code != 0 && !slices.Contains(c.OK, res.Code) {
		return res, &gitx.ExitError{Args: c.Args, Code: res.Code, Stderr: errb.String()}
	}
	return res, nil
}

func isolatedEnv(t testing.TB) []string {
	t.Helper()
	home := t.TempDir()
	empty := filepath.Join(home, "empty.gitconfig")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// Drop inherited GIT_* variables (GIT_DIR, GIT_CONFIG_COUNT rewrite rules
	// of the host, ...) so tests are hermetic.
	var env []string
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_") {
			env = append(env, e)
		}
	}
	env = append(env,
		"HOME="+home,
		"USERPROFILE="+home,
		"XDG_CONFIG_HOME="+home,
		"GIT_CONFIG_GLOBAL="+empty,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	return env
}

// New creates a repository with one commit on branch main containing
// README.md, and returns it.
func New(t testing.TB) *Repo {
	t.Helper()
	r := &Repo{T: t, Dir: filepath.Join(t.TempDir(), "repo"), Runner: Runner(t)}
	if err := os.MkdirAll(r.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r.Git("init", "-q", "-b", "main")
	r.Git("config", "core.autocrlf", "false")
	r.Write("README.md", "# test\n")
	r.Git("add", "-A")
	r.Git("commit", "-q", "-m", "initial")
	return r
}

// Git runs git in the repository and returns trimmed stdout. It fails the
// test on error.
func (r *Repo) Git(args ...string) string {
	r.T.Helper()
	return r.GitIn(r.Dir, args...)
}

// GitIn runs git in dir.
func (r *Repo) GitIn(dir string, args ...string) string {
	r.T.Helper()
	res, err := r.Runner.Run(context.Background(), gitx.Cmd{Dir: dir, Args: args})
	if err != nil {
		r.T.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(res.Stdout))
}

// Write writes a file relative to the repository root.
func (r *Repo) Write(rel, content string) {
	r.T.Helper()
	WriteFile(r.T, r.Dir, rel, content)
}

// Read returns a work tree file's content ("" when missing).
func (r *Repo) Read(rel string) string {
	b, _ := os.ReadFile(filepath.Join(r.Dir, filepath.FromSlash(rel)))
	return string(b)
}

// WriteFile writes a file relative to dir, creating parent directories.
func WriteFile(t testing.TB, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Commit stages everything and commits; it returns the new HEAD.
func (r *Repo) Commit(msg string) string {
	r.T.Helper()
	r.Git("add", "-A")
	r.Git("commit", "-q", "-m", msg)
	return r.Git("rev-parse", "HEAD")
}

// Head returns the current HEAD commit.
func (r *Repo) Head() string {
	r.T.Helper()
	return r.Git("rev-parse", "HEAD")
}
