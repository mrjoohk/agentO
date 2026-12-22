// Package envguard builds the environment of managed worker processes:
// provider API keys and publishing tokens are blanked, git never prompts,
// git's credential helpers are reset, automatic gc is off and git push is
// blocked through process-scoped git configuration (draft 8.4 and 11.2,
// REQ-016). It also reads the git configuration that a worker could change
// to get around the block or to make git run its programs (Preflight), so
// the engine can compare it before and after each turn.
//
// AO passes its whole daemon environment to agent processes (M0 finding
// 7), so the managed run puts these values into the spawn overlay. The
// push block is defence in depth, not a guarantee. Every configured remote
// URL gets an exact rewrite rule, so a user pushInsteadOf rule with a
// shorter prefix cannot win (A-08); CheckPushBlocked verifies the result
// for every remote before a session starts and again after each turn. What
// stays open: a URL typed on the command line that a user pushInsteadOf
// rule matches (Preflight warns), "git -c" or environment overrides inside
// the worker's own commands, plumbing such as send-pack that skips URL
// rewriting, SSH keys, and tokens kept outside git (gh's keyring), which
// blanking variables does not remove.
package envguard

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

// DefaultBlank are the variables that would let a CLI bill a paid API or
// publish with a token, or send it to a paid cloud account instead of the
// subscription it is signed in with. They are set to the empty string.
var DefaultBlank = []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "OPENAI_API_KEY", "CODEX_API_KEY",
	"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_APPLICATION_CREDENTIALS", "AGY_ADC_AUTH", "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_GENAI_USE_ENTERPRISE",
	"GH_TOKEN", "GITHUB_TOKEN"}

// BlockedURLBase is the URL prefix pushes are rewritten to (gitx).
const BlockedURLBase = gitx.BlockedURLBase

// PushPrefixes are rewritten by url.<blocked>.pushInsteadOf (gitx).
var PushPrefixes = gitx.PushPrefixes

// Options tune WorkerEnv.
type Options struct {
	// ExtraBlank adds variables to blank.
	ExtraBlank []string
	// PushURLs are explicit remote pushurl values; pushInsteadOf does not
	// apply to them, so they are blocked with insteadOf (which also blocks
	// fetching from URLs that start with them).
	PushURLs []string
	// RemoteURLs are the remote url values. Each gets a pushInsteadOf rule
	// for the whole URL: git uses the longest matching rule, so a user rule
	// for a prefix of it (pushing over SSH, say) cannot beat the block.
	RemoteURLs []string
	// A URL with user information goes into the environment only up to
	// its password ("https://user:"), so no token reaches a process that
	// could print its environment; a URL whose user information has no
	// password part (it may be a token) gets no exact rule (EnvPrefix).
	// Set adds or replaces variables (for example TEMP).
	Set map[string]string
}

type kv struct{ k, v string }

func parse(env []string) []kv {
	out := make([]kv, 0, len(env))
	for _, e := range env {
		k, v, ok := strings.Cut(e, "=")
		if !ok || k == "" {
			continue
		}
		out = append(out, kv{k, v})
	}
	return out
}

func get(env []kv, key string) (string, bool) {
	for i := len(env) - 1; i >= 0; i-- {
		if env[i].k == key {
			return env[i].v, true
		}
	}
	return "", false
}

// WorkerEnv returns base with the managed overlay applied. Variables that
// point git at a particular repository (GIT_DIR and the like) are dropped:
// a worker runs in its own work tree.
func WorkerEnv(base []string, opt Options) []string {
	env := parse(gitx.WithoutRepoVars(base))
	blank := map[string]bool{}
	for _, b := range append(append([]string{}, DefaultBlank...), opt.ExtraBlank...) {
		blank[strings.ToUpper(b)] = true
	}
	present := map[string]bool{}
	for i := range env {
		if blank[strings.ToUpper(env[i].k)] {
			env[i].v = ""
			present[strings.ToUpper(env[i].k)] = true
		}
	}
	var blanks []string
	for b := range blank {
		if !present[b] {
			blanks = append(blanks, b)
		}
	}
	sort.Strings(blanks)
	for _, b := range blanks {
		env = append(env, kv{b, ""})
	}
	// GIT_CONFIG_PARAMETERS ("git -c" of a parent git) is read after the
	// entries below and could add a credential helper back: cleared.
	set := map[string]string{"GIT_TERMINAL_PROMPT": "0", "GCM_INTERACTIVE": "Never", "GIT_CONFIG_PARAMETERS": ""}
	for k, v := range opt.Set {
		set[k] = v
	}
	// Existing git config entries are kept; ours are appended after them.
	n := 0
	if c, ok := get(env, "GIT_CONFIG_COUNT"); ok {
		if v, err := strconv.Atoi(c); err == nil && v > 0 {
			n = v
		}
	}
	// An empty credential.helper resets the helper list: pushes (and
	// fetches) over HTTPS find no stored credentials (draft 8.4). SSH keys
	// are not affected; the URL rewrite below covers SSH.
	entries := [][2]string{{"gc.auto", "0"}, {"credential.helper", ""}}
	if runtime.GOOS == "windows" {
		// The work tree lives under the data folder and can pass MAX_PATH.
		entries = append(entries, [2]string{"core.longpaths", "true"})
	}
	for _, p := range PushPrefixes {
		entries = append(entries, [2]string{"url." + BlockedURLBase + ".pushInsteadOf", p})
	}
	for _, u := range opt.RemoteURLs {
		if p, ok := EnvPrefix(u); ok {
			entries = append(entries, [2]string{"url." + BlockedURLBase + ".pushInsteadOf", p})
		}
	}
	for _, u := range opt.PushURLs {
		if p, ok := EnvPrefix(u); ok {
			entries = append(entries, [2]string{"url." + BlockedURLBase + ".insteadOf", p})
		}
	}
	for i, e := range entries {
		set[fmt.Sprintf("GIT_CONFIG_KEY_%d", n+i)] = e[0]
		set[fmt.Sprintf("GIT_CONFIG_VALUE_%d", n+i)] = e[1]
	}
	set["GIT_CONFIG_COUNT"] = strconv.Itoa(n + len(entries))
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		replaced := false
		for i := range env {
			if env[i].k == k {
				env[i].v, replaced = set[k], true
			}
		}
		if !replaced {
			env = append(env, kv{k, set[k]})
		}
	}
	out := make([]string, len(env))
	for i, e := range env {
		out[i] = e.k + "=" + e.v
	}
	return out
}

// Violation is one problem Verify found.
type Violation struct {
	Key     string `json:"key"`
	Problem string `json:"problem"`
}

// Verify checks a final worker environment: blanked keys are empty, git
// cannot prompt, credential helpers are reset, automatic gc is off and the
// push block is present.
func Verify(env []string) []Violation {
	kvs := parse(env)
	var out []Violation
	blank := map[string]bool{}
	for _, b := range DefaultBlank {
		blank[b] = true
	}
	for _, e := range kvs {
		if blank[strings.ToUpper(e.k)] && e.v != "" {
			out = append(out, Violation{Key: e.k, Problem: "must be empty for a managed worker"})
		}
	}
	if v, _ := get(kvs, "GIT_TERMINAL_PROMPT"); v != "0" {
		out = append(out, Violation{Key: "GIT_TERMINAL_PROMPT", Problem: "must be 0"})
	}
	if v, _ := get(kvs, "GIT_CONFIG_PARAMETERS"); v != "" {
		out = append(out, Violation{Key: "GIT_CONFIG_PARAMETERS", Problem: "must be empty: it is read after the guard's entries"})
	}
	cfg := gitConfig(kvs)
	hasPushBlock, gcOff, helpersReset := false, false, false
	for _, e := range cfg {
		key := strings.ToLower(e[0])
		if key == strings.ToLower("url."+BlockedURLBase+".pushInsteadOf") && e[1] == "" {
			hasPushBlock = true
		}
		if key == "gc.auto" && e[1] == "0" {
			gcOff = true
		}
		if key == "credential.helper" {
			// A helper added after the reset brings credentials back.
			helpersReset = e[1] == ""
		}
	}
	if !hasPushBlock {
		out = append(out, Violation{Key: "GIT_CONFIG_COUNT", Problem: "push block (pushInsteadOf with empty prefix) is missing"})
	}
	if !gcOff {
		out = append(out, Violation{Key: "GIT_CONFIG_COUNT", Problem: "gc.auto=0 is missing"})
	}
	if !helpersReset {
		out = append(out, Violation{Key: "GIT_CONFIG_COUNT", Problem: "credential.helper reset (empty value) is missing"})
	}
	return out
}

func gitConfig(kvs []kv) [][2]string {
	c, _ := get(kvs, "GIT_CONFIG_COUNT")
	n, err := strconv.Atoi(c)
	if err != nil || n <= 0 {
		return nil
	}
	var out [][2]string
	for i := 0; i < n; i++ {
		k, _ := get(kvs, fmt.Sprintf("GIT_CONFIG_KEY_%d", i))
		v, _ := get(kvs, fmt.Sprintf("GIT_CONFIG_VALUE_%d", i))
		out = append(out, [2]string{k, v})
	}
	return out
}

// EnvPrefix returns what of URL u may go into an environment: u itself,
// or, for a URL with user information, everything up to the password
// ("https://user:"), which still matches u and is longer than any rule a
// user would write without the password. ok is false when the user
// information has no password part: the user name may be a token.
func EnvPrefix(u string) (string, bool) {
	i := strings.Index(u, "://")
	if i < 0 {
		return u, true
	}
	rest := u[i+3:]
	end := len(rest)
	if j := strings.IndexByte(rest, '/'); j >= 0 {
		end = j
	}
	at := strings.LastIndexByte(rest[:end], '@')
	if at < 0 {
		return u, true
	}
	c := strings.IndexByte(rest[:at], ':')
	if c < 0 {
		return "", false
	}
	return u[:i+3+c+1], true
}

// WatchedKeys are the configuration keys a turn must not add to: where a
// push goes, and programs git runs on its own (filters, merge and diff
// drivers, credential helpers, includes that can bring any of these).
const WatchedKeys = `^(remote\..*\.(url|pushurl)|url\..*\.(insteadof|pushinsteadof)|filter\..*\.(clean|smudge|process)|` +
	`merge\..*\.driver|diff\..*\.(command|textconv)|diff\.external|core\.(attributesfile|hookspath|fsmonitor|sshcommand|gitproxy|askpass)|` +
	`credential\.(.*\.)?helper|gpg\.(.*\.)?program|include\.path|includeif\..*\.path)$`

// Entry is one watched configuration value and where it comes from
// (system, global, local or worktree; the command scope of the process
// that reads it is left out).
type Entry struct {
	Scope string `json:"scope"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Line is the entry as one line of Lines.
func (e Entry) Line() string { return e.Scope + " " + e.Key + " " + e.Value }

// RemoteURL reports whether the entry is a remote's url (not a pushurl).
func (e Entry) RemoteURL() bool {
	k := strings.ToLower(e.Key)
	return strings.HasPrefix(k, "remote.") && strings.HasSuffix(k, ".url")
}

// Preflight is the git configuration, as git sees it in one work tree,
// that decides where a push goes or makes git run programs.
type Preflight struct {
	// Entries are the watched values, raw: a URL can hold a token. Keep
	// them out of records and logs; use Lines through Redact there.
	Entries []Entry `json:"-"`
	// Files lists "file <path> <digest>" for the attributes file in the
	// git directory, the hooks (hooks/, without the samples git ships) and
	// the legacy remote files (remotes/, branches/), which git uses for
	// pushes but "git remote" does not list.
	Files []string `json:"-"`
	// Legacy are the remote names defined by legacy remote files.
	Legacy       []string `json:"-"`
	PushURLs     []string `json:"-"`
	RemoteURLs   []string `json:"-"`
	RewriteRules []string `json:"rewrite_rules"` // redacted
	Warnings     []string `json:"warnings"`      // redacted
}

// Options returns the WorkerEnv options that block the remotes found.
func (pf Preflight) Options() Options {
	return Options{PushURLs: pf.PushURLs, RemoteURLs: pf.RemoteURLs}
}

// Lines are the entries and files as text, sorted: the unit a turn is
// compared by. Raw: pass them through Redact before showing them.
func (pf Preflight) Lines() []string {
	out := make([]string, 0, len(pf.Entries)+len(pf.Files))
	for _, e := range pf.Entries {
		out = append(out, e.Line())
	}
	out = append(out, pf.Files...)
	sort.Strings(out)
	return out
}

// Digest identifies the configuration without revealing it.
func (pf Preflight) Digest() string {
	return string(digest.OfBytes([]byte(strings.Join(pf.Lines(), "\x00"))))
}

// userinfo matches the user information of a URL up to the last "@"
// before the path, so a password with a raw "@" is covered too.
var userinfo = regexp.MustCompile(`://[^/\s]*@`)

// Redact replaces the user information of every URL in s ("https://user:
// token@host/" becomes "https://***@host/").
func Redact(s string) string { return userinfo.ReplaceAllString(s, "://***@") }

// RunPreflight reads the watched configuration as git sees it in dir (with
// includes and worktree configuration), the attributes file and the legacy
// remote files. A user pushInsteadOf rule can beat the block for a URL
// typed on the command line, which is reported as a warning; insteadOf
// rules apply to fetching and do not.
func RunPreflight(ctx context.Context, r gitx.Runner, dir string) (Preflight, error) {
	pf := Preflight{Entries: []Entry{}, Files: []string{}, Legacy: []string{}, PushURLs: []string{}, RemoteURLs: []string{},
		RewriteRules: []string{}, Warnings: []string{}}
	res, err := r.Run(ctx, gitx.Cmd{Dir: dir, OK: []int{1}, Args: []string{"config", "--show-scope", "-z", "--get-regexp", WatchedKeys}})
	if err != nil {
		return pf, err
	}
	// -z with --show-scope: "scope NUL key LF value NUL" per entry.
	parts := strings.Split(string(res.Stdout), "\x00")
	push, remote := map[string]bool{}, map[string]bool{}
	for i := 0; i+1 < len(parts); i += 2 {
		scope := parts[i]
		key, value, _ := strings.Cut(parts[i+1], "\n")
		if scope == "command" || key == "" {
			continue
		}
		pf.Entries = append(pf.Entries, Entry{Scope: scope, Key: key, Value: value})
		k := strings.ToLower(key)
		switch {
		case strings.HasPrefix(k, "remote.") && strings.HasSuffix(k, ".pushurl"):
			push[value] = true
		case strings.HasPrefix(k, "remote.") && strings.HasSuffix(k, ".url"):
			remote[value] = true
		case strings.HasPrefix(k, "url."):
			rule := Redact(key + " " + value)
			pf.RewriteRules = append(pf.RewriteRules, rule)
			if strings.HasSuffix(k, ".pushinsteadof") {
				pf.Warnings = append(pf.Warnings, "user pushInsteadOf rule beats the push block for URLs typed on the command line: "+rule)
			}
		}
	}
	for v := range push {
		pf.PushURLs = append(pf.PushURLs, v)
	}
	for v := range remote {
		pf.RemoteURLs = append(pf.RemoteURLs, v)
	}
	sort.Strings(pf.PushURLs)
	sort.Strings(pf.RemoteURLs)
	if pf.Files, pf.Legacy, err = gitDirFiles(ctx, r, dir); err != nil {
		return pf, err
	}
	return pf, nil
}

// maxWatchedFile bounds one watched file read into memory.
const maxWatchedFile = 1 << 20

// gitDirFiles digests the attributes file of the git directory, the hooks
// and the legacy remote files, and lists the legacy remote names.
func gitDirFiles(ctx context.Context, r gitx.Runner, dir string) (files, legacy []string, err error) {
	// The hooks directory is the default one under the common git
	// directory: "--git-path hooks" would follow the orchestrator's own
	// core.hooksPath override.
	res, err := r.Run(ctx, gitx.Cmd{Dir: dir, Args: []string{"rev-parse", "--git-path", "info/attributes", "--git-path", "remotes",
		"--git-path", "branches", "--git-common-dir"}})
	if err != nil {
		return nil, nil, err
	}
	paths := strings.Split(strings.TrimRight(string(res.Stdout), "\r\n"), "\n")
	if len(paths) != 4 {
		return nil, nil, fmt.Errorf("envguard: rev-parse --git-path: %q", res.Stdout)
	}
	abs := func(p string) string {
		p = strings.TrimRight(p, "\r")
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		return p
	}
	files, legacy = []string{}, []string{}
	if d, ok := fileDigest(abs(paths[0])); ok {
		files = append(files, "file info/attributes "+d)
	}
	seen := map[string]bool{}
	for i, sub := range []string{"remotes", "branches"} {
		ents, err := os.ReadDir(abs(paths[i+1]))
		if err != nil {
			continue
		}
		for _, e := range ents {
			if d, ok := fileDigest(filepath.Join(abs(paths[i+1]), e.Name())); ok {
				files = append(files, "file "+sub+"/"+e.Name()+" "+d)
				if !seen[e.Name()] {
					seen[e.Name()] = true
					legacy = append(legacy, e.Name())
				}
			}
		}
	}
	// Hooks run in the user's own git later (the orchestrator's git runs
	// none): a hook added during a turn is a change.
	hooks := filepath.Join(abs(paths[3]), "hooks")
	if ents, err := os.ReadDir(hooks); err == nil {
		for _, e := range ents {
			if strings.HasSuffix(e.Name(), ".sample") {
				continue
			}
			if d, ok := fileDigest(filepath.Join(hooks, e.Name())); ok {
				files = append(files, "file hooks/"+e.Name()+" "+d)
			}
		}
	}
	sort.Strings(files)
	sort.Strings(legacy)
	return files, legacy, nil
}

// fileDigest digests a regular file (no symlink, FIFO or device; at most
// maxWatchedFile bytes). ok is false when there is no such file; anything
// else that is there is reported by its kind, so it still counts as a
// change.
func fileDigest(path string) (string, bool) {
	fi, err := os.Lstat(path)
	switch {
	case err != nil:
		return "", false
	case !fi.Mode().IsRegular():
		return "not-a-regular-file:" + fi.Mode().Type().String(), true
	}
	f, err := os.Open(path)
	if err != nil {
		return "unreadable", true
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxWatchedFile+1))
	if err != nil {
		return "unreadable", true
	}
	return string(digest.OfBytes(b)), true
}

// CheckPushBlocked asks git, with env, where each remote would push
// ("remote get-url --push --all" applies pushurl, insteadOf and
// pushInsteadOf) and returns "remote url" (redacted) for every URL that is
// not rewritten to BlockedURLBase. The remotes are those "git remote"
// lists, taken exactly as printed (a name can contain spaces or start with
// "-"), and the legacy remote files. Run it in the work tree the session
// uses, so per-worktree configuration counts, with the session's
// environment.
func CheckPushBlocked(ctx context.Context, r gitx.Runner, dir string, env []string) ([]string, error) {
	res, err := r.Run(ctx, gitx.Cmd{Dir: dir, Env: env, Args: []string{"remote"}})
	if err != nil {
		return nil, err
	}
	names := []string{}
	seen := map[string]bool{}
	add := func(n string) {
		if n != "" && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	for _, n := range strings.Split(string(res.Stdout), "\n") {
		add(strings.TrimSuffix(n, "\r"))
	}
	_, legacy, err := gitDirFiles(ctx, r, dir)
	if err != nil {
		return nil, err
	}
	for _, n := range legacy {
		add(n)
	}
	bad := []string{}
	for _, name := range names {
		out, err := r.Run(ctx, gitx.Cmd{Dir: dir, Env: env, Args: []string{"remote", "get-url", "--push", "--all", "--", name}})
		if err != nil {
			return nil, err
		}
		for _, u := range strings.Split(string(out.Stdout), "\n") {
			if u = strings.TrimSuffix(u, "\r"); u != "" && !strings.HasPrefix(u, BlockedURLBase) {
				bad = append(bad, name+" "+Redact(u))
			}
		}
	}
	return bad, nil
}
