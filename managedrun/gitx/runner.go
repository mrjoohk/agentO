// Package gitx runs git for the managed run: the Runner port, version
// checks, ref compare-and-swap, candidate freezing through a temporary
// index, three-way integration without a work tree, patch-id, worktrees and
// ref integrity checks.
//
// All git execution goes through the Runner interface. ExecRunner is the
// os/exec implementation used standalone and in tests; inside AO the
// backend adapter implements Runner with internal/process (draft 17.1
// SEAM-09), because AO's lint forbids other exec call sites.
package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Cmd is one git invocation.
type Cmd struct {
	// Dir is the working directory (a work tree or the repository).
	Dir string
	// Args are the git arguments, without the "git" program name.
	Args []string
	// Env holds extra KEY=VALUE pairs; they override the base environment.
	Env []string
	// Stdin is fed to the process when non-nil.
	Stdin []byte
	// OK lists non-zero exit codes that are results, not errors.
	OK []int
}

// Result is the outcome of a Cmd.
type Result struct {
	Stdout []byte
	Stderr []byte
	Code   int
}

// Runner executes git commands.
type Runner interface {
	Run(ctx context.Context, c Cmd) (Result, error)
}

// ExitError is returned when git exits with a code not listed in Cmd.OK.
type ExitError struct {
	Args   []string
	Code   int
	Stderr string
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("git %s: exit %d: %s", strings.Join(e.Args, " "), e.Code, strings.TrimSpace(e.Stderr))
}

// DefaultEnv is added to every ExecRunner invocation: no credential or
// terminal prompts (a managed run is unattended) and stable C-locale output.
var DefaultEnv = []string{"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=Never", "LC_ALL=C"}

// SecretVars are blanked for every git command of the managed run: a filter
// configured by a worker in the shared repository configuration must not
// see provider keys or publishing tokens. Same list as
// envguard.DefaultBlank. An adapter Runner (AO internal/process) must blank
// them too.
var SecretVars = []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "OPENAI_API_KEY", "CODEX_API_KEY",
	"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_APPLICATION_CREDENTIALS", "AGY_ADC_AUTH", "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_GENAI_USE_ENTERPRISE",
	"GH_TOKEN", "GITHUB_TOKEN"}

// BlockedURLBase is the URL prefix pushes are rewritten to. Git has no
// transport for it, so the push fails before any network access.
const BlockedURLBase = "ao-push-blocked::"

// PushPrefixes are rewritten by url.<blocked>.pushInsteadOf. The empty
// prefix matches every URL; the others keep the block if a git version
// ignored an empty value.
var PushPrefixes = []string{"", "https://", "http://", "ssh://", "git://", "git@", "file://", "/"}

// SafeArgs come first on every ExecRunner command. A worker can write the
// configuration, hooks and attributes its work tree shares with the
// orchestrator, so the orchestrator's own git runs no hooks and no
// fsmonitor, and blocks pushes: git passes "-c" settings on to every
// program it starts (GIT_CONFIG_PARAMETERS), so a filter or merge driver a
// worker configured cannot push through git either. On Windows long paths
// are on: work trees live under the data folder and can pass MAX_PATH. An
// adapter Runner (AO internal/process) must pass the same arguments.
var SafeArgs = safeArgs(runtime.GOOS)

func safeArgs(goos string) []string {
	a := []string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + noHooksPath(goos)}
	if goos == "windows" {
		a = append(a, "-c", "core.longpaths=true")
	}
	for _, p := range PushPrefixes {
		a = append(a, "-c", "url."+BlockedURLBase+".pushInsteadOf="+p)
	}
	return a
}

// noHooksPath is a hooks directory that cannot exist. On POSIX that is the
// null device (nothing can be created below it). Windows' "NUL" would be a
// relative path; below the running executable nothing can be created
// either, and Windows keeps a running executable from being replaced.
func noHooksPath(goos string) string {
	if goos != "windows" {
		return "/dev/null"
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(exe, "no-hooks")
	}
	return os.DevNull
}

// ExecRunner runs the git binary with os/exec.
type ExecRunner struct {
	// Git is the program to run; empty means "git".
	Git string
	// BaseEnv replaces os.Environ() when non-nil.
	BaseEnv []string
}

// Run implements Runner.
func (r ExecRunner) Run(ctx context.Context, c Cmd) (Result, error) {
	prog := r.Git
	if prog == "" {
		prog = "git"
	}
	cmd := exec.CommandContext(ctx, prog, append(append([]string{}, SafeArgs...), c.Args...)...)
	cmd.Dir = c.Dir
	base := r.BaseEnv
	if base == nil {
		base = os.Environ()
	}
	env := append(append(append([]string{}, withoutRepoVars(base)...), DefaultEnv...), c.Env...)
	for _, k := range SecretVars {
		env = append(env, k+"=")
	}
	cmd.Env = env
	if c.Stdin != nil {
		cmd.Stdin = bytes.NewReader(c.Stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	res := Result{Stdout: out.Bytes(), Stderr: errb.Bytes()}
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		res.Code = ee.ExitCode()
	default:
		return res, fmt.Errorf("git %s: %w", strings.Join(c.Args, " "), err)
	}
	if res.Code != 0 && !containsInt(c.OK, res.Code) {
		return res, &ExitError{Args: c.Args, Code: res.Code, Stderr: errb.String()}
	}
	return res, nil
}

// repoVars point git at another repository, work tree or index; inherited
// from the daemon they would redirect every command (Cmd.Env may still set
// them, as FreezeCandidate does for GIT_INDEX_FILE).
var repoVars = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR", "GIT_NAMESPACE", "GIT_CEILING_DIRECTORIES"}

// WithoutRepoVars returns env without the variables that point git at a
// particular repository, work tree or index (GIT_DIR and the like). A
// managed run starts every process in the directory it means, so inherited
// values would only redirect it.
func WithoutRepoVars(env []string) []string { return withoutRepoVars(env) }

func withoutRepoVars(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		drop := false
		for _, v := range repoVars {
			drop = drop || strings.EqualFold(k, v)
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}

func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// Out runs git in dir and returns stdout with surrounding whitespace trimmed.
func Out(ctx context.Context, r Runner, dir string, args ...string) (string, error) {
	res, err := r.Run(ctx, Cmd{Dir: dir, Args: args})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// readOnly prefixes args with --no-optional-locks so that read commands do
// not refresh (write) the index of a worker's work tree.
func readOnly(args ...string) []string {
	return append([]string{"--no-optional-locks"}, args...)
}
