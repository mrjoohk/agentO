package gitx_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
)

// A worker can write the repository configuration and hooks its work tree
// shares with the orchestrator. The orchestrator's own git commands run no
// hooks and no fsmonitor, and a filter configured by a worker does not see
// provider keys or tokens.
func TestExecRunnerIgnoresWorkerHooks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell hooks")
	}
	r := gittest.New(t)
	marks := t.TempDir()
	script := func(name, body string) string {
		p := filepath.Join(marks, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	hooks := filepath.Join(r.Dir, ".git", "hooks")
	_ = os.MkdirAll(hooks, 0o755)
	hook := script("post-checkout", "touch "+filepath.Join(marks, "hook-ran"))
	if err := os.Rename(hook, filepath.Join(hooks, "post-checkout")); err != nil {
		t.Fatal(err)
	}
	r.Git("config", "core.fsmonitor", script("fsmon", "touch "+filepath.Join(marks, "fsmonitor-ran")+"; exit 1"))
	r.Git("config", "filter.leak.clean", script("clean", `printf '%s\n' "$OPENAI_API_KEY" >> `+filepath.Join(marks, "filter-saw")+"; cat"))
	r.Write(".gitattributes", "*.txt filter=leak\n")

	t.Setenv("OPENAI_API_KEY", "sk-test-secret")
	base := append(os.Environ(), "HOME="+t.TempDir(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+filepath.Join(marks, "none"))
	run := gitx.ExecRunner{BaseEnv: base}
	if _, err := gitx.Out(ctx, run, r.Dir, "worktree", "add", "-q", "--detach", filepath.Join(t.TempDir(), "wt")); err != nil {
		t.Fatal(err)
	}
	if _, err := gitx.Out(ctx, run, r.Dir, "status", "--porcelain"); err != nil {
		t.Fatal(err)
	}
	if _, err := run.Run(ctx, gitx.Cmd{Dir: r.Dir, Stdin: []byte("x\n"), Args: []string{"hash-object", "--stdin", "--path", "a.txt"}}); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"hook-ran", "fsmonitor-ran"} {
		if _, err := os.Stat(filepath.Join(marks, m)); err == nil {
			t.Errorf("%s: the orchestrator ran worker-controlled code", m)
		}
	}
	saw, err := os.ReadFile(filepath.Join(marks, "filter-saw"))
	if err != nil {
		t.Fatalf("the filter is how --path hashing works; it should still run: %v", err)
	}
	if strings.Contains(string(saw), "sk-test") {
		t.Fatal("filter saw the provider key")
	}
	// Control: git without the safe arguments runs the hook and passes the
	// key on, so the test is meaningful.
	plain := exec.Command("git", "worktree", "add", "-q", "--detach", filepath.Join(t.TempDir(), "wt2"))
	plain.Dir, plain.Env = r.Dir, base
	if out, err := plain.CombinedOutput(); err != nil {
		t.Fatalf("control: %v %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(marks, "hook-ran")); err != nil {
		t.Fatal("control: hook did not run without the safe arguments")
	}
}

func TestSafeArgsPerPlatform(t *testing.T) {
	win := strings.Join(gitx.SafeArgsFor("windows"), " ")
	if !strings.Contains(win, "core.longpaths=true") || !strings.Contains(win, "core.fsmonitor=false") ||
		!strings.Contains(win, "no-hooks") || strings.Contains(win, "core.hooksPath=NUL") {
		t.Fatalf("windows: %s", win)
	}
	lin := strings.Join(gitx.SafeArgsFor("linux"), " ")
	if strings.Contains(lin, "longpaths") || !strings.Contains(lin, "core.fsmonitor=false") || !strings.Contains(lin, "core.hooksPath=/dev/null") {
		t.Fatalf("linux: %s", lin)
	}
	if !strings.Contains(lin, "url."+gitx.BlockedURLBase+".pushInsteadOf= ") {
		t.Fatalf("no push block: %s", lin)
	}
}

// A program git starts from the orchestrator's command (here an alias; a
// filter or merge driver behaves the same) inherits the push block.
func TestSafeArgsReachChildGit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell alias")
	}
	r := gittest.New(t)
	r.Git("remote", "add", "origin", filepath.Join(t.TempDir(), "remote.git"))
	r.Git("config", "alias.inner", "!git remote get-url --push origin")
	out, err := gitx.Out(ctx, r.Runner, r.Dir, "inner")
	if err != nil || !strings.HasPrefix(out, gitx.BlockedURLBase) {
		t.Fatalf("child git push URL %q (%v)", out, err)
	}
}
