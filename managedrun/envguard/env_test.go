package envguard_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/envguard"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
)

var ctx = context.Background()

func lookup(env []string, key string) (string, bool) {
	var v string
	found := false
	for _, e := range env {
		if k, val, ok := strings.Cut(e, "="); ok && k == key {
			v, found = val, true
		}
	}
	return v, found
}

func TestWorkerEnvBlanksSecrets(t *testing.T) {
	base := []string{"PATH=/bin", "OPENAI_API_KEY=sk-x", "Github_Token=ghp_y", "HOME=/h", "GIT_DIR=/daemon/.git", "GIT_INDEX_FILE=/daemon/index"}
	env := envguard.WorkerEnv(base, envguard.Options{Set: map[string]string{"TEMP": "/tmp/v1"}})
	if v, _ := lookup(env, "OPENAI_API_KEY"); v != "" {
		t.Fatal("OPENAI_API_KEY not blanked")
	}
	if v, _ := lookup(env, "Github_Token"); v != "" {
		t.Fatal("case-insensitive blanking failed")
	}
	if v, ok := lookup(env, "ANTHROPIC_API_KEY"); !ok || v != "" {
		t.Fatal("absent key must be set to empty so the overlay hides an inherited value")
	}
	if v, _ := lookup(env, "PATH"); v != "/bin" {
		t.Fatal("unrelated variable changed")
	}
	if v, _ := lookup(env, "TEMP"); v != "/tmp/v1" {
		t.Fatal("extra variable missing")
	}
	for _, k := range []string{"GIT_DIR", "GIT_INDEX_FILE"} {
		if _, ok := lookup(env, k); ok {
			t.Fatalf("%s inherited from the daemon would redirect the worker's git", k)
		}
	}
	if vs := envguard.Verify(env); len(vs) != 0 {
		t.Fatalf("violations: %+v", vs)
	}
}

func TestWorkerEnvAppendsGitConfig(t *testing.T) {
	base := []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.longpaths", "GIT_CONFIG_VALUE_0=true"}
	env := envguard.WorkerEnv(base, envguard.Options{PushURLs: []string{"https://example.invalid/x.git"}})
	if v, _ := lookup(env, "GIT_CONFIG_KEY_0"); v != "core.longpaths" {
		t.Fatal("existing entry overwritten")
	}
	if v, _ := lookup(env, "GIT_CONFIG_KEY_1"); v != "gc.auto" {
		t.Fatalf("our first entry: %q", v)
	}
	want := 12 // 1 existing + gc.auto + credential.helper + 8 push prefixes + 1 pushurl
	if runtime.GOOS == "windows" {
		want++ // core.longpaths
	}
	if count, _ := lookup(env, "GIT_CONFIG_COUNT"); count != strconv.Itoa(want) {
		t.Fatalf("count %s, want %d", count, want)
	}
}

func TestVerify(t *testing.T) {
	vs := envguard.Verify([]string{"OPENAI_API_KEY=sk-1", "GIT_TERMINAL_PROMPT=1", "GIT_CONFIG_PARAMETERS='credential.helper'='store'"})
	if len(vs) != 6 {
		t.Fatalf("want key, prompt, parameters, push, gc, credential violations: %+v", vs)
	}
	if v, ok := lookup(envguard.WorkerEnv([]string{"GIT_CONFIG_PARAMETERS='credential.helper'='store'"}, envguard.Options{}), "GIT_CONFIG_PARAMETERS"); !ok || v != "" {
		t.Fatal("GIT_CONFIG_PARAMETERS is read after the guard's entries and must be cleared")
	}
	// A helper configured after the reset brings credentials back.
	env := envguard.WorkerEnv(nil, envguard.Options{})
	n, _ := lookup(env, "GIT_CONFIG_COUNT")
	env = append(env, "GIT_CONFIG_KEY_"+n+"=credential.helper", "GIT_CONFIG_VALUE_"+n+"=store")
	for i, e := range env {
		if strings.HasPrefix(e, "GIT_CONFIG_COUNT=") {
			c, _ := strconv.Atoi(n)
			env[i] = "GIT_CONFIG_COUNT=" + strconv.Itoa(c+1)
		}
	}
	if vs := envguard.Verify(env); len(vs) != 1 || !strings.Contains(vs[0].Problem, "credential") {
		t.Fatalf("helper after reset: %+v", vs)
	}
}

func TestPushBlockedEndToEnd(t *testing.T) {
	r := gittest.New(t)
	bare := filepath.Join(t.TempDir(), "remote.git")
	r.GitIn(filepath.Dir(bare), "init", "-q", "--bare", bare)
	other := filepath.Join(t.TempDir(), "other.git")
	r.GitIn(filepath.Dir(other), "init", "-q", "--bare", other)
	r.Git("remote", "add", "origin", bare)
	r.Git("remote", "add", "web", "https://example.invalid/x.git")
	r.Git("remote", "add", "scp", "git@example.invalid:x.git")
	r.Git("remote", "add", "withpush", "https://example.invalid/y.git")
	r.Git("config", "remote.withpush.pushurl", other)

	pf, err := envguard.RunPreflight(ctx, r.Runner, r.Dir)
	if err != nil || len(pf.PushURLs) != 1 || pf.PushURLs[0] != other {
		t.Fatalf("preflight: %+v %v", pf, err)
	}
	guard := envguard.WorkerEnv(nil, pf.Options())
	for _, remote := range []string{"origin", "web", "scp", "withpush"} {
		_, err := gittest.PlainRunner(t).Run(ctx, gitx.Cmd{Dir: r.Dir, Env: guard, Args: []string{"push", remote, "HEAD:refs/heads/leak"}})
		if err == nil {
			t.Errorf("push to %s succeeded", remote)
		} else if !strings.Contains(err.Error(), "ao-push-blocked") {
			t.Errorf("push to %s failed for another reason: %v", remote, err)
		}
	}
	for _, repo := range []string{bare, other} {
		if refs := r.GitIn(repo, "for-each-ref"); refs != "" {
			t.Fatalf("remote %s received refs: %s", repo, refs)
		}
	}
	// Without the guard the local push works, so the test is meaningful.
	if _, err := gittest.PlainRunner(t).Run(ctx, gitx.Cmd{Dir: r.Dir, Args: []string{"push", "-q", "origin", "HEAD:refs/heads/ok"}}); err != nil {
		t.Fatal(err)
	}
	if refs := r.GitIn(bare, "for-each-ref"); refs == "" {
		t.Fatal("control push failed")
	}
	r.Git("config", "url.https://mirror.invalid/.insteadOf", "https://example.invalid/")
	r.Git("config", "url.ssh://push.invalid/.pushInsteadOf", "https://example.invalid/")
	pf, _ = envguard.RunPreflight(ctx, r.Runner, r.Dir)
	if len(pf.RewriteRules) != 2 || len(pf.Warnings) != 1 || !strings.Contains(pf.Warnings[0], "push.invalid") {
		t.Fatalf("only the pushInsteadOf rule can beat the block: %+v", pf)
	}
}

// A user pushInsteadOf rule (push over another transport) has a longer
// prefix than the generic block, so without a rule for the whole remote URL
// the push would reach the rewritten target (A-08).
func TestPushBlockBeatsUserPushInsteadOf(t *testing.T) {
	r := gittest.New(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "x.git")
	r.GitIn(dir, "init", "-q", "--bare", target)
	r.Git("remote", "add", "web", "https://example.invalid/x.git")
	r.Git("config", "url."+filepath.ToSlash(dir)+"/.pushInsteadOf", "https://example.invalid/")
	// The rule really leads to the local target without the guard.
	if out := r.Git("remote", "get-url", "--push", "web"); !strings.HasSuffix(out, "x.git") || strings.HasPrefix(out, "https:") {
		t.Fatalf("user rule not active: %s", out)
	}

	pf, err := envguard.RunPreflight(ctx, r.Runner, r.Dir)
	if err != nil {
		t.Fatal(err)
	}
	weak := envguard.WorkerEnv(nil, envguard.Options{PushURLs: pf.PushURLs})
	if bad, err := envguard.CheckPushBlocked(ctx, gittest.PlainRunner(t), r.Dir, weak); err != nil || len(bad) != 1 {
		t.Fatalf("generic prefixes alone lose to the user rule: %v %v", bad, err)
	}
	guard := envguard.WorkerEnv(nil, pf.Options())
	if bad, err := envguard.CheckPushBlocked(ctx, gittest.PlainRunner(t), r.Dir, guard); err != nil || len(bad) != 0 {
		t.Fatalf("exact remote rule must win: %v %v", bad, err)
	}
	_, err = gittest.PlainRunner(t).Run(ctx, gitx.Cmd{Dir: r.Dir, Env: guard, Args: []string{"push", "web", "HEAD:refs/heads/leak"}})
	if err == nil || !strings.Contains(err.Error(), "ao-push-blocked") {
		t.Fatalf("push not blocked: %v", err)
	}
	if refs := r.GitIn(target, "for-each-ref"); refs != "" {
		t.Fatalf("target received refs: %s", refs)
	}
}

// After a turn the check runs with the guard the worker received: a
// pushurl the worker configured is not covered by it and is reported, as
// is a user rule that ties with the exact remote rule (config is read
// before the environment, so the user rule wins a tie).
func TestCheckPushBlockedFindsChanges(t *testing.T) {
	r := gittest.New(t)
	r.Git("remote", "add", "origin", "https://example.invalid/x.git")
	r.Git("config", "remote.empty.fetch", "+refs/heads/*:refs/remotes/empty/*")
	pf, err := envguard.RunPreflight(ctx, r.Runner, r.Dir)
	if err != nil {
		t.Fatal(err)
	}
	guard := envguard.WorkerEnv(nil, pf.Options())
	if bad, err := envguard.CheckPushBlocked(ctx, gittest.PlainRunner(t), r.Dir, guard); err != nil || len(bad) != 0 {
		t.Fatalf("fresh guard: %v %v", bad, err)
	}
	wt := filepath.Join(t.TempDir(), "wt")
	r.Git("worktree", "add", "-q", "--detach", wt)
	r.GitIn(wt, "config", "remote.origin.pushurl", "https://elsewhere.invalid/x.git")
	bad, err := envguard.CheckPushBlocked(ctx, gittest.PlainRunner(t), wt, guard)
	if err != nil || len(bad) != 1 || bad[0] != "origin https://elsewhere.invalid/x.git" {
		t.Fatalf("pushurl added during the turn: %v %v", bad, err)
	}
	r.Git("config", "--unset", "remote.origin.pushurl")
	r.Git("config", "url.ssh://tie.invalid/.pushInsteadOf", "https://example.invalid/x.git")
	if bad, _ := envguard.CheckPushBlocked(ctx, gittest.PlainRunner(t), r.Dir, guard); len(bad) != 1 || !strings.Contains(bad[0], "tie.invalid") {
		t.Fatalf("tie: %v", bad)
	}
}

// The guard resets git's credential helpers: a helper configured in the
// repository (or by the system, like Git Credential Manager) is not asked
// for credentials, so an HTTPS push has none (draft 8.4).
func TestCredentialHelpersReset(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper")
	}
	r := gittest.New(t)
	marker := filepath.Join(t.TempDir(), "helper-called")
	r.Git("config", "credential.helper", "!f() { echo called >> '"+marker+"'; }; f")
	fill := func(env []string) {
		_, _ = gittest.PlainRunner(t).Run(ctx, gitx.Cmd{Dir: r.Dir, Env: env, Stdin: []byte("protocol=https\nhost=example.invalid\n\n"),
			Args: []string{"credential", "fill"}})
	}
	fill(envguard.WorkerEnv(nil, envguard.Options{}))
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("credential helper was called with the guard")
	}
	fill(nil) // control
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("control: helper not called without the guard")
	}
}

// The watched configuration can hold credentials (a token in a URL): what
// is recorded or shown is redacted, the digest still tells a change, and
// no token goes into the environment.
func TestPreflightRedactsAndDigests(t *testing.T) {
	r := gittest.New(t)
	r.Git("remote", "add", "origin", "https://user:s3cret@example.invalid/x.git")
	r.Git("config", "url.https://tok3n@mirror.invalid/.insteadOf", "https://example.invalid/")
	pf, err := envguard.RunPreflight(ctx, r.Runner, r.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(pf.Entries) != 2 || len(pf.RemoteURLs) != 1 || pf.RemoteURLs[0] != "https://user:s3cret@example.invalid/x.git" {
		t.Fatalf("raw values: %+v", pf)
	}
	var shown []string
	for _, l := range pf.Lines() {
		shown = append(shown, envguard.Redact(l))
	}
	all := strings.Join(append(append(shown, pf.RewriteRules...), pf.Warnings...), "\n")
	if strings.Contains(all, "s3cret") || strings.Contains(all, "tok3n") || !strings.Contains(all, "local remote.origin.url https://***@example.invalid/x.git") {
		t.Fatalf("redacted: %s", all)
	}
	if again, _ := envguard.RunPreflight(ctx, r.Runner, r.Dir); again.Digest() != pf.Digest() {
		t.Fatal("digest not stable")
	}
	env := envguard.WorkerEnv(nil, pf.Options())
	for _, e := range env {
		if strings.Contains(e, "s3cret") {
			t.Fatalf("token in the environment: %s", e)
		}
	}
	if bad, err := envguard.CheckPushBlocked(ctx, gittest.PlainRunner(t), r.Dir, env); err != nil || len(bad) != 0 {
		t.Fatalf("the prefix rule still blocks the credentialed remote: %v %v", bad, err)
	}
	r.Git("config", "remote.origin.pushurl", "https://user:s3cret@elsewhere.invalid/x.git")
	changed, _ := envguard.RunPreflight(ctx, r.Runner, r.Dir)
	if changed.Digest() == pf.Digest() || len(changed.PushURLs) != 1 {
		t.Fatalf("a new pushurl changes the digest: %+v", changed)
	}
	// A bypass is reported without the credential.
	bad, err := envguard.CheckPushBlocked(ctx, gittest.PlainRunner(t), r.Dir, env)
	if err != nil || len(bad) != 1 || bad[0] != "origin https://***@elsewhere.invalid/x.git" {
		t.Fatalf("check: %v %v", bad, err)
	}
	for in, want := range map[string]string{
		"git@host:x.git ssh://git@host/x https://h/x": "git@host:x.git ssh://***@host/x https://h/x",
		"https://u:p@ss@host/x":                       "https://***@host/x",
		"https://u:p%40ss@[::1]:8080/x@v1":            "https://***@[::1]:8080/x@v1",
		"url.https://tok@a/.insteadof https://b/c@d":  "url.https://***@a/.insteadof https://b/c@d",
	} {
		if got := envguard.Redact(in); got != want {
			t.Errorf("Redact(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEnvPrefix(t *testing.T) {
	for in, want := range map[string]string{
		"https://example.invalid/x.git":          "https://example.invalid/x.git",
		"git@github.com:org/x.git":               "git@github.com:org/x.git",
		"https://user:tok@example.invalid/x.git": "https://user:",
		"https://u:p@ss@h/x":                     "https://u:",
		"ssh://git@host/x":                       "",
		"https://ghp_token@github.com/x":         "",
	} {
		got, ok := envguard.EnvPrefix(in)
		if got != want || ok != (want != "") {
			t.Errorf("EnvPrefix(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
}

// Remote names are taken exactly as git prints them, and the legacy
// remote files (.git/remotes, .git/branches), which "git remote" does not
// list, are checked too.
func TestCheckPushBlockedOddRemotes(t *testing.T) {
	r := gittest.New(t)
	target := filepath.Join(t.TempDir(), "t.git")
	r.GitIn(filepath.Dir(target), "init", "-q", "--bare", target)
	r.Git("remote", "add", "origin", "https://example.invalid/x.git")
	pf, _ := envguard.RunPreflight(ctx, r.Runner, r.Dir)
	guard := envguard.WorkerEnv(nil, pf.Options())
	r.Git("config", "remote. .pushurl", target)
	r.Git("config", "remote.-dash.pushurl", target)
	common := r.Git("rev-parse", "--git-common-dir")
	if !filepath.IsAbs(common) {
		common = filepath.Join(r.Dir, common)
	}
	if err := os.MkdirAll(filepath.Join(common, "remotes"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The legacy remote's URL is blocked by the generic rules, unless a
	// longer rule sends it elsewhere (one a worker could add).
	if err := os.WriteFile(filepath.Join(common, "remotes", "leak"), []byte("URL: https://legacy.invalid/x.git\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git("config", "url."+filepath.ToSlash(filepath.Dir(target))+"/.pushInsteadOf", "https://legacy.invalid/")
	bad, err := envguard.CheckPushBlocked(ctx, gittest.PlainRunner(t), r.Dir, guard)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, b := range bad {
		// Each entry is "<name> <url>"; the URL is a POSIX or a Windows
		// path ("C:\..."), so split on the first space, not on "/".
		name, _, _ := strings.Cut(b, " ")
		if strings.HasPrefix(b, "  ") {
			name = " "
		}
		got[name] = true
	}
	if len(bad) != 3 || !got[" "] || !got["-dash"] || !got["leak"] {
		t.Fatalf("odd remotes: %q", bad)
	}
	// The legacy file is part of the watched state.
	after, _ := envguard.RunPreflight(ctx, r.Runner, r.Dir)
	if len(after.Legacy) != 1 || after.Legacy[0] != "leak" || after.Digest() == pf.Digest() {
		t.Fatalf("legacy remote not watched: %+v", after)
	}
}

// Programs git would run on its own (a filter, a merge driver) and the
// attributes file that switches them on are part of the watched state;
// the orchestrator's own "git -c" settings are not.
func TestPreflightWatchesPrograms(t *testing.T) {
	r := gittest.New(t)
	before, err := envguard.RunPreflight(ctx, r.Runner, r.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range before.Lines() {
		if strings.HasPrefix(l, "command ") || strings.Contains(l, "hookspath") {
			t.Fatalf("command scope leaked into the watched state: %s", l)
		}
	}
	r.Git("config", "filter.ao.smudge", "sh -c 'git push'")
	r.Git("config", "merge.ao.driver", "true")
	info := r.Git("rev-parse", "--git-path", "info/attributes")
	if !filepath.IsAbs(info) {
		info = filepath.Join(r.Dir, info)
	}
	_ = os.MkdirAll(filepath.Dir(info), 0o755)
	if err := os.WriteFile(info, []byte("* filter=ao merge=ao\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hooks := r.Git("rev-parse", "--git-common-dir")
	if !filepath.IsAbs(hooks) {
		hooks = filepath.Join(r.Dir, hooks)
	}
	hooks = filepath.Join(hooks, "hooks")
	_ = os.MkdirAll(hooks, 0o755)
	if err := os.WriteFile(filepath.Join(hooks, "post-checkout"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	after, _ := envguard.RunPreflight(ctx, r.Runner, r.Dir)
	lines := strings.Join(after.Lines(), "\n")
	if strings.Contains(lines, ".sample") {
		t.Fatalf("sample hooks are not watched:\n%s", lines)
	}
	for _, want := range []string{"local filter.ao.smudge sh -c 'git push'", "local merge.ao.driver true", "file info/attributes sha256:", "file hooks/post-checkout sha256:"} {
		if !strings.Contains(lines, want) {
			t.Fatalf("missing %q in\n%s", want, lines)
		}
	}
}

// A worker of Google's CLI runs on its subscription sign-in: nothing in the
// environment may send it to a key or a cloud account that bills (B23 S3).
func TestWorkerEnvBlanksGoogleKeys(t *testing.T) {
	names := []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_APPLICATION_CREDENTIALS", "AGY_ADC_AUTH", "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_GENAI_USE_ENTERPRISE"}
	base := []string{"PATH=/bin", "GOOGLE_CLOUD_PROJECT=mine"}
	for _, n := range names {
		base = append(base, n+"=set")
	}
	env := envguard.WorkerEnv(base, envguard.Options{})
	got := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	for _, n := range names {
		if v, ok := got[n]; !ok || v != "" {
			t.Errorf("%s is %q (present %v)", n, v, ok)
		}
	}
	// The project alone bills nothing, and some sign-ins need it.
	if got["GOOGLE_CLOUD_PROJECT"] != "mine" {
		t.Errorf("GOOGLE_CLOUD_PROJECT is %q", got["GOOGLE_CLOUD_PROJECT"])
	}
}
