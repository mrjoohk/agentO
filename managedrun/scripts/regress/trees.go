package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// environ is this process's environment without what would steer AO, the
// engine or git, plus extra.
func environ(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(strings.ToUpper(kv), "=")
		if name == "AO" || strings.HasPrefix(name, "AO_") || strings.HasPrefix(name, "MANAGEDRUN_") || strings.HasPrefix(name, "GIT_") ||
			name == "GOFLAGS" || name == "GOWORK" || name == "GOTOOLCHAIN" {
			continue
		}
		env = append(env, kv)
	}
	// AO's go.mod asks for a newer Go than the PC may have. A work tree of a
	// repository on another drive stops go's version stamping.
	env = append(env, "GOTOOLCHAIN=auto", "GOFLAGS=-buildvcs=false")
	return append(env, extra...)
}

// command runs a program with its output in the log and returns its error.
func (a *app) command(dir string, extra []string, name string, args ...string) error {
	a.note("$ %s %s", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, environ(extra...), a, a
	defer a.alive(name + " " + args[0])()
	return cmd.Run()
}

func npm() string {
	if runtime.GOOS == "windows" {
		return "npm.cmd"
	}
	return "npm"
}

// git runs git with the settings the LF patches need, whatever this PC's are.
func (a *app) git(dir string, stdin io.Reader, args ...string) (string, error) {
	all := append([]string{"-c", "safe.directory=*", "-c", "core.autocrlf=false", "-c", "core.safecrlf=false", "-c", "core.longpaths=true",
		"-c", "commit.gpgsign=false", "-c", "user.name=regress", "-c", "user.email=regress@example.invalid"}, args...)
	cmd := exec.Command("git", all...)
	cmd.Dir, cmd.Env, cmd.Stdin = dir, environ(), stdin
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), nil
}

func (a *app) prepare() error {
	if _, err := a.git(a.ao, nil, "cat-file", "-e", releaseSHA+"^{commit}"); err != nil {
		a.say("fetching AO %s", release)
		if _, err := a.git(a.ao, nil, "fetch", "-q", "--no-tags", "origin", "refs/tags/"+release+":refs/tags/"+release); err != nil {
			return err
		}
	}
	a.say("setting up the work trees")
	if err := a.unlinkBase(); err != nil {
		return err
	}
	for _, tree := range []string{a.here, a.base} {
		if err := a.checkout(tree); err != nil {
			return err
		}
	}
	patches, err := patchFiles(filepath.Join(a.agento, "upstream", patchesDir))
	if err != nil {
		return err
	}
	for _, p := range patches {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		// This repository may be checked out with CRLF; the patches are LF.
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		if _, err := a.git(a.here, bytes.NewReader(data), "apply", "--index", "-"); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
	}
	if _, err := a.git(a.here, nil, "commit", "-q", "--no-verify", "-m", "AgentO patches"); err != nil {
		return err
	}
	tree, err := a.git(a.here, nil, "rev-parse", "HEAD^{tree}")
	if err != nil {
		return err
	}
	engine := filepath.Join(a.here, "managedrun")
	if err := os.RemoveAll(engine); err != nil {
		return err
	}
	if err := copyEngine(filepath.Join(a.agento, "managedrun"), engine); err != nil {
		return err
	}
	a.ok("%d patches on %s, tree %.12s, and the engine beside them", len(patches), release, tree)
	a.say("  the engine under test: %s", engineState(a.agento))
	return nil
}

// checkout puts tree at the untouched release. It keeps what git ignores: the
// installed node_modules.
// engineState says which engine the run tests: it is copied from this folder
// as it is, with what is not committed. Git runs with this PC's own settings,
// or files checked out with CRLF would count as changed.
func engineState(agento string) string {
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = agento, environ()
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	at, err := git("rev-parse", "--short", "HEAD")
	if err != nil {
		return "of no known commit"
	}
	changed, err := git("status", "--porcelain", "--untracked-files=all", "--", "managedrun", ":(exclude)managedrun/scripts")
	if err != nil {
		return "commit " + at + ", changes unknown"
	}
	if changed == "" {
		return "commit " + at
	}
	return fmt.Sprintf("commit %s WITH %d FILES CHANGED OR NEW since", at, strings.Count(changed, "\n")+1)
}

func (a *app) checkout(tree string) error {
	top, err := a.git(tree, nil, "rev-parse", "--show-toplevel")
	if err != nil || !sameDir(strings.TrimSpace(top), tree) {
		if err := os.RemoveAll(tree); err != nil {
			return err
		}
		if _, err := a.git(a.ao, nil, "worktree", "prune"); err != nil {
			return err
		}
		_, err := a.git(a.ao, nil, "worktree", "add", "-q", "--force", "--detach", tree, releaseSHA)
		return err
	}
	if _, err := a.git(tree, nil, "checkout", "-q", "--force", "--detach", releaseSHA); err != nil {
		return err
	}
	_, err = a.git(tree, nil, "clean", "-fdq", "-e", "node_modules")
	return err
}

func sameDir(x, y string) bool {
	xi, err := os.Stat(filepath.FromSlash(x))
	if err != nil {
		return false
	}
	yi, err := os.Stat(y)
	return err == nil && os.SameFile(xi, yi)
}

var patchName = regexp.MustCompile(`^p([0-9]+)_.*\.patch$`)

func patchFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	type numbered struct {
		n    int
		path string
	}
	var found []numbered
	for _, e := range entries {
		if m := patchName.FindStringSubmatch(e.Name()); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil {
				return nil, err
			}
			found = append(found, numbered{n, filepath.Join(dir, e.Name())})
		}
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("no patches in %s", dir)
	}
	sort.Slice(found, func(i, j int) bool { return found[i].n < found[j].n })
	var out []string
	for i, f := range found {
		if i > 0 && f.n == found[i-1].n {
			return nil, fmt.Errorf("two patches have the number %d", f.n)
		}
		out = append(out, f.path)
	}
	return out, nil
}

func copyEngine(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if filepath.ToSlash(rel) == "scripts" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		if !d.Type().IsRegular() || strings.HasSuffix(rel, ".log") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), data, 0o644)
	})
}

// moduleDirs hold a node_modules of their own.
var moduleDirs = []string{"packages/product-ui", "frontend"}

func (a *app) install(tree string) error {
	for _, dir := range moduleDirs {
		at := filepath.Join(tree, filepath.FromSlash(dir))
		lock, err := os.ReadFile(filepath.Join(at, "package-lock.json"))
		if err != nil {
			return err
		}
		want := fmt.Sprintf("%x", sha256.Sum256(lock))
		stamp := filepath.Join(a.root, "npm-"+filepath.Base(tree)+"-"+strings.ReplaceAll(dir, "/", "-"))
		modules := filepath.Join(at, "node_modules")
		info, err := os.Lstat(modules)
		have, _ := os.ReadFile(stamp)
		if err == nil && info.IsDir() && string(have) == want {
			continue
		}
		a.say("npm ci in %s of %s", dir, filepath.Base(tree))
		if err := a.npmCI(at); err != nil {
			return fmt.Errorf("npm ci in %s: %w", dir, err)
		}
		if err := os.WriteFile(stamp, []byte(want), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// npmCI installs what the lockfile names. One package of AO's desktop app
// (@electron/node-gyp, pinned to a commit) comes from git, which npm 12
// refuses unless told otherwise; an older npm does not know the setting. The
// error carries what npm said.
func (a *app) npmCI(dir string) error {
	a.note("$ %s ci --no-audit --no-fund, npm_config_allow_git=all", npm())
	cmd := exec.Command(npm(), "ci", "--no-audit", "--no-fund")
	var out bytes.Buffer
	both := io.MultiWriter(a, &out)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, environ("npm_config_allow_git=all"), both, both
	defer a.alive(npm() + " ci")()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w%s", err, npmErrors(out.String()))
	}
	if strings.Contains(out.String(), "install scripts blocked") {
		a.say("  npm left out the install scripts of some packages (see the log); tests that need better-sqlite3 fail in both trees")
	}
	return nil
}

// npmErrors picks the lines in which npm says why it failed.
func npmErrors(out string) string {
	var said []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "npm error ") && len(said) < 8 {
			said = append(said, "\n    "+l)
		}
	}
	return strings.Join(said, "")
}

// linkBase gives the release tree the packages of the patched one, or its own
// when the patches change what is installed.
func (a *app) linkBase() error {
	names, err := a.git(a.here, nil, "diff", "--name-only", releaseSHA, "HEAD", "--", "packages", "frontend/package.json", "frontend/package-lock.json")
	if err != nil {
		return err
	}
	if strings.TrimSpace(names) != "" {
		return a.install(a.base)
	}
	for _, dir := range moduleDirs {
		target := filepath.Join(a.here, filepath.FromSlash(dir), "node_modules")
		link := filepath.Join(a.base, filepath.FromSlash(dir), "node_modules")
		if _, err := os.Lstat(link); err == nil {
			continue
		}
		if err := linkDir(target, link); err != nil {
			return err
		}
	}
	return nil
}

func linkDir(target, link string) error {
	if runtime.GOOS != "windows" {
		return os.Symlink(target, link)
	}
	// A junction: a symbolic link needs a right most users do not have.
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		return fmt.Errorf("mklink: %w: %s", err, out)
	}
	_, err := os.Stat(link)
	return err
}

// unlinkBase removes the links before git or RemoveAll walks the release
// tree, so that neither can reach the patched tree's packages through them.
func (a *app) unlinkBase() error {
	for _, dir := range moduleDirs {
		link := filepath.Join(a.base, filepath.FromSlash(dir), "node_modules")
		info, err := os.Lstat(link)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && info.IsDir()) {
			continue // absent, or installed there
		}
		if err != nil {
			return err
		}
		if err := os.Remove(link); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) clean() error {
	if err := a.unlinkBase(); err != nil {
		return err
	}
	if err := os.RemoveAll(a.root); err != nil {
		return err
	}
	_, err := a.git(a.ao, nil, "worktree", "prune")
	return err
}
