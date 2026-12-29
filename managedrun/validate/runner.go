package validate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/pathglob"
	"github.com/aoagents/agent-orchestrator/managedrun/testresult"
)

// ErrWorkspace means the validation work tree could not be prepared.
var ErrWorkspace = errors.New("validate: cannot prepare work tree")

// CheckResult is the result of one check.
type CheckResult struct {
	ID         string            `json:"id"`
	Required   bool              `json:"required"`
	Status     string            `json:"status"`
	ExitCode   int               `json:"exit_code"`
	DurationMS int64             `json:"duration_ms"`
	LogPath    string            `json:"log_path,omitempty"`
	HasTests   bool              `json:"has_tests"`
	Tests      []testresult.Case `json:"tests,omitempty"`
	// Slow are the slowest tests, when the reports give their times (B12 F88).
	Slow       []testresult.Slow `json:"slow,omitempty"`
	Reruns     []string          `json:"reruns,omitempty"` // statuses of re-runs
	Flaky      bool              `json:"flaky,omitempty"`
	FlakyTests []string          `json:"flaky_tests,omitempty"`
	LogTail    string            `json:"log_tail,omitempty"`
	// Notes are warnings about the run (unreadable reports, processes left
	// in the background).
	Notes []string `json:"notes,omitempty"`
}

// Result is one validation run.
type Result struct {
	ID             string           `json:"id"`
	Kind           string           `json:"kind"`
	Commit         string           `json:"commit"`
	Tree           string           `json:"tree"`
	Outcome        string           `json:"outcome"`
	Reason         string           `json:"reason,omitempty"`
	Checks         []CheckResult    `json:"checks"`
	Diff           *testresult.Diff `json:"diff,omitempty"`
	TestCount      int              `json:"test_count"`
	ProfileDigest  digest.Digest    `json:"profile_digest"`
	EnvFingerprint digest.Digest    `json:"env_fingerprint"`
	ReuseKey       digest.Digest    `json:"reuse_key"`
	ReusedFrom     string           `json:"reused_from,omitempty"`
	// Platform is where the checks ran (os/arch, or the runner's own name
	// for it). A reused result keeps the platform of the run it came from.
	Platform       string   `json:"platform,omitempty"`
	DurationMS     int64    `json:"duration_ms"`
	WorkspaceClass string   `json:"workspace_class"`
	Warnings       []string `json:"warnings"`
}

// Check returns the result of check id, or nil.
func (r *Result) Check(id string) *CheckResult {
	for i := range r.Checks {
		if r.Checks[i].ID == id {
			return &r.Checks[i]
		}
	}
	return nil
}

// FailedChecks lists required checks that did not pass.
func (r *Result) FailedChecks() []string {
	var out []string
	for _, c := range r.Checks {
		if c.Required && c.Status != StatusPass {
			out = append(out, c.ID)
		}
	}
	return out
}

// Request asks for one validation.
type Request struct {
	ID      string
	Kind    string
	RunID   string
	Commit  string
	Tree    string
	Profile Profile
	// WorkspaceClass is clean (fresh work tree) or pooled (reused, ignored
	// build outputs kept). Empty means clean.
	WorkspaceClass string
	// Pool is the run's pooled work tree a pooled validation uses: 0 and 1
	// are the run's first (PoolDir), n > 1 its n-th. Validations of a run
	// that run at the same time use different ones.
	Pool int
	// Baseline is the result to compare with (nil for the baseline itself).
	Baseline *Result
	// Quarantine lists flaky test IDs the owner accepts with a warning.
	Quarantine []string
	// Prior results whose pass can be reused.
	Prior []Result
	// Env is the base environment of the checks (nil: os.Environ()).
	Env []string
	// FingerprintExtra adds tool versions and similar to the fingerprint.
	FingerprintExtra map[string]string
}

// Runner runs validations.
type Runner struct {
	Git gitx.Runner
	// Repo is the repository the work trees are created from.
	Repo string
	// Root holds work trees, logs and temporary directories.
	Root string
	// Now returns the current time (default time.Now).
	Now func() time.Time
	// Platform names where this runner's checks run when that is not this
	// process's own OS and architecture (a runner that starts its checks in
	// WSL or on another machine). It is part of the environment
	// fingerprint: a result made on one platform is never reused for
	// another, so a pass in WSL does not show as a pass on Windows (AT10).
	Platform string
}

func (r Runner) platform() string {
	if r.Platform != "" {
		return r.Platform
	}
	return runtime.GOOS + "/" + runtime.GOARCH
}

func (r Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// identity is what a request's result depends on: the workspace class with
// its default, the profile, the environment and the reuse key made of them.
func (r Runner) identity(req Request) (class string, profile, env, key digest.Digest) {
	class = req.WorkspaceClass
	if class == "" {
		class = ClassClean
	}
	profile = req.Profile.Digest()
	extra := req.FingerprintExtra
	if r.Platform != "" {
		extra = map[string]string{"platform": r.Platform}
		for k, v := range req.FingerprintExtra {
			extra[k] = v
		}
	}
	env = Fingerprint(req.Profile, class, extra)
	return class, profile, env, ReuseKey(req.Tree, profile, env, class)
}

// Reuse returns the result of req when one of its prior passes is of the
// same tree, profile, environment and workspace class. It runs no check and
// takes no work tree, so a caller can ask it before the request waits for
// anything.
func (r Runner) Reuse(req Request) (Result, bool) {
	_, _, _, key := r.identity(req)
	for _, p := range req.Prior {
		if p.ReuseKey == key && p.Outcome == Pass {
			reused := p
			reused.ID, reused.Kind, reused.Commit, reused.ReusedFrom, reused.DurationMS = req.ID, req.Kind, req.Commit, p.ID, 0
			reused.Warnings = append(append([]string{}, p.Warnings...), "reused result of "+p.ID)
			return reused, true
		}
	}
	return Result{}, false
}

// Run executes the request, or returns the prior result it can reuse. Check
// failures are results, not errors; an error means the validation could not
// run at all.
func (r Runner) Run(ctx context.Context, req Request) (Result, error) {
	if reused, ok := r.Reuse(req); ok {
		return reused, nil
	}
	class, pd, fp, key := r.identity(req)
	res := Result{ID: req.ID, Kind: req.Kind, Commit: req.Commit, Tree: req.Tree, ProfileDigest: pd,
		EnvFingerprint: fp, ReuseKey: key, WorkspaceClass: class, Checks: []CheckResult{}, Warnings: []string{}, Platform: r.platform()}
	start := r.now()
	// From here to the end of the cleanup below, what this validation has on
	// disk is not a leftover.
	lk := r.liveKey(req.RunID, req.ID)
	live.Store(lk, struct{}{})
	defer live.Delete(lk)
	ws, cleanup, err := r.workspace(ctx, req, class)
	if err != nil {
		return res, err
	}
	defer cleanup()
	tmp := r.tmpDir(req.RunID, req.ID)
	if err := makeInRunDir(tmp); err != nil {
		return res, err
	}
	defer removeWithEmptyParent(tmp)
	logDir := filepath.Join(r.Root, "logs", req.ID)
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return res, err
	}
	base := req.Env
	if base == nil {
		base = os.Environ()
	}
	for _, c := range req.Profile.Checks {
		cr := r.runCheck(ctx, ws, logDir, tmp, base, req.Profile, c, 0)
		if cr.Status == StatusFail {
			first := cr.Tests
			flaky := map[string]bool{}
			for i := 1; i <= req.Profile.reruns(); i++ {
				again := r.runCheck(ctx, ws, logDir, tmp, base, req.Profile, c, i)
				cr.Reruns = append(cr.Reruns, again.Status)
				cr.Notes = append(cr.Notes, again.Notes...)
				if cr.HasTests && again.HasTests {
					// Every rerun is compared with the first run: a test that
					// failed there and passes in any rerun is flaky.
					for _, id := range testresult.Flaky(first, again.Tests) {
						flaky[id] = true
					}
					cr.Tests = again.Tests // the latest run is the regression view
				}
				if again.Status == StatusPass {
					cr.Flaky = true
					break
				}
			}
			for id := range flaky {
				cr.FlakyTests = append(cr.FlakyTests, id)
			}
			sort.Strings(cr.FlakyTests)
			if len(cr.FlakyTests) > 0 {
				cr.Flaky = true
			}
		}
		res.Checks = append(res.Checks, cr)
	}
	res.DurationMS = r.now().Sub(start).Milliseconds()
	if err := ctx.Err(); err != nil {
		// Stopped by the caller: no verdict.
		return res, err
	}
	judge(&res, req)
	return res, nil
}

func (r Runner) workspace(ctx context.Context, req Request, class string) (string, func(), error) {
	if class == ClassPooled {
		dir := r.poolDir(req.RunID, req.Pool)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
				return "", nil, err
			}
			if err := gitx.WorktreeAdd(ctx, r.Git, r.Repo, dir, req.Commit, ""); err != nil {
				return "", nil, fmt.Errorf("%w: %v", ErrWorkspace, err)
			}
		} else {
			if _, err := r.Git.Run(ctx, gitx.Cmd{Dir: dir, Args: []string{"checkout", "-q", "-f", "--detach", req.Commit}}); err != nil {
				return "", nil, fmt.Errorf("%w: %v", ErrWorkspace, err)
			}
			if _, err := r.Git.Run(ctx, gitx.Cmd{Dir: dir, Args: []string{"clean", "-q", "-ffd"}}); err != nil {
				return "", nil, fmt.Errorf("%w: %v", ErrWorkspace, err)
			}
		}
		return dir, func() {}, nil
	}
	dir := r.wsDir(req.RunID, req.ID)
	// The work tree's own directory is made first (git takes an empty one),
	// so that the run's directory holding it is never empty in between.
	if err := makeInRunDir(dir); err != nil {
		return "", nil, err
	}
	if err := gitx.WorktreeAdd(ctx, r.Git, r.Repo, dir, req.Commit, ""); err != nil {
		removeWithEmptyParent(dir)
		return "", nil, fmt.Errorf("%w: %v", ErrWorkspace, err)
	}
	return dir, func() {
		_ = gitx.WorktreeRemove(context.Background(), r.Git, r.Repo, dir)
		removeEmptyRunDir(filepath.Dir(dir)) // the run's directory, when this was its last
	}, nil
}

// A one-off work tree and the temporary directory of a validation are in a
// directory of their run, so that what a validation left behind can be told
// from the run it belongs to.
func (r Runner) wsDir(runID, id string) string {
	return filepath.Join(r.Root, "ws", poolName(runID), id)
}

func (r Runner) tmpDir(runID, id string) string {
	return filepath.Join(r.Root, "tmp", poolName(runID), id)
}

// runDirs orders the making of a validation's directory in its run's
// directory against the removal of the run's directory once it is empty.
// Validations of one run that run at the same time (several, or one ending
// while the next starts) share it: without the order, the run's directory
// could go between its making and the making of the directory in it.
var runDirs sync.Mutex

// makeInRunDir makes dir and the run's directory it is in.
func makeInRunDir(dir string) error {
	runDirs.Lock()
	defer runDirs.Unlock()
	return os.MkdirAll(dir, 0o755)
}

// removeEmptyRunDir removes a run's directory when nothing is in it.
func removeEmptyRunDir(dir string) {
	runDirs.Lock()
	defer runDirs.Unlock()
	_ = os.Remove(dir)
}

func removeWithEmptyParent(dir string) {
	_ = os.RemoveAll(dir)
	removeEmptyRunDir(filepath.Dir(dir))
}

// live holds the validations that are running in this process.
var live sync.Map // liveKey -> struct{}

func (r Runner) liveKey(runID, id string) string {
	return filepath.Join(filepath.Clean(r.Root), poolName(runID), id)
}

// Leftover is what a validation that did not end left on disk: the process
// that ran it died before the validation's own cleanup. It holds a checkout
// of a commit of the run and what the checks wrote, nothing else.
type Leftover struct {
	// ID is the validation's ID.
	ID string
	// Dir is its one-off work tree, "" when there is none on disk (a pooled
	// validation has none).
	Dir string
	// Temp is the temporary directory of its checks, "" when there is none.
	Temp string
}

// Path names the leftover: its work tree, else its temporary directory.
func (l Leftover) Path() string {
	if l.Dir != "" {
		return l.Dir
	}
	return l.Temp
}

// Leftovers lists what validations of the run left behind, by ID. A
// validation that is running in this process is not listed. One that
// another process is running would be: a data directory has one host.
func (r Runner) Leftovers(runID string) []Leftover {
	byID := map[string]*Leftover{}
	collect := func(parent string, set func(*Leftover, string)) {
		entries, err := os.ReadDir(parent)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if _, ok := live.Load(r.liveKey(runID, e.Name())); ok {
				continue
			}
			l := byID[e.Name()]
			if l == nil {
				l = &Leftover{ID: e.Name()}
				byID[e.Name()] = l
			}
			set(l, filepath.Join(parent, e.Name()))
		}
	}
	collect(filepath.Dir(r.wsDir(runID, "x")), func(l *Leftover, p string) { l.Dir = p })
	collect(filepath.Dir(r.tmpDir(runID, "x")), func(l *Leftover, p string) { l.Temp = p })
	out := make([]Leftover, 0, len(byID))
	for _, l := range byID {
		out = append(out, *l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// RemoveLeftover removes a leftover: the work tree with its administrative
// files, and the temporary directory. A directory that never became a work
// tree (the process died while git was creating it) is removed as a
// directory. The logs of the validation stay.
func (r Runner) RemoveLeftover(ctx context.Context, l Leftover) error {
	if l.Dir != "" {
		if err := gitx.WorktreeRemove(ctx, r.Git, r.Repo, l.Dir); err != nil {
			if rerr := os.RemoveAll(l.Dir); rerr != nil {
				return rerr
			}
		}
		if _, err := os.Stat(l.Dir); err == nil {
			return fmt.Errorf("the directory is still there")
		}
		removeEmptyRunDir(filepath.Dir(l.Dir))
	}
	if l.Temp != "" {
		if err := os.RemoveAll(l.Temp); err != nil {
			return err
		}
		removeEmptyRunDir(filepath.Dir(l.Temp))
	}
	return nil
}

// PoolDir is where the first pooled work tree of a run is. It exists once a
// pooled validation of the run ran, until RemovePool.
func (r Runner) PoolDir(runID string) string {
	return r.poolDir(runID, 1)
}

// poolDir is where the run's n-th pooled work tree is: the first is named by
// the run, the n-th (n > 1) by the run, "+" and n. A run ID has no "+"
// (plan.ValidID), so no run's work tree is named like another run's.
func (r Runner) poolDir(runID string, n int) string {
	name := poolName(runID)
	if n > 1 {
		name += poolSep + strconv.Itoa(n)
	}
	return filepath.Join(r.Root, "pool", name)
}

const poolSep = "+"

// Pools lists the pooled work trees of the run that are on disk, the first
// one first.
func (r Runner) Pools(runID string) []string {
	entries, err := os.ReadDir(filepath.Join(r.Root, "pool"))
	if err != nil {
		return nil
	}
	name := poolName(runID)
	byN := map[int]string{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		n := 1
		if e.Name() != name {
			rest, ok := strings.CutPrefix(e.Name(), name+poolSep)
			v, err := strconv.Atoi(rest)
			if !ok || err != nil || v < 2 || strconv.Itoa(v) != rest {
				continue
			}
			n = v
		}
		byN[n] = filepath.Join(r.Root, "pool", e.Name())
	}
	ns := make([]int, 0, len(byN))
	for n := range byN {
		ns = append(ns, n)
	}
	sort.Ints(ns)
	out := make([]string, 0, len(ns))
	for _, n := range ns {
		out = append(out, byN[n])
	}
	return out
}

// RemovePool removes a pooled work tree that Pools listed, with its
// administrative files. It holds a checkout of a commit of the run and what
// the checks built, nothing else. The logs of the run's validations stay.
func (r Runner) RemovePool(ctx context.Context, dir string) error {
	return gitx.WorktreeRemove(ctx, r.Git, r.Repo, dir)
}

func poolName(run string) string {
	if run == "" {
		return "default"
	}
	return run
}

func (r Runner) runCheck(ctx context.Context, ws, logDir, tmp string, base []string, p Profile, c Check, attempt int) CheckResult {
	cr := CheckResult{ID: c.ID, Required: c.Required}
	if len(c.Argv) == 0 {
		cr.Status, cr.ExitCode = StatusError, -1
		return cr
	}
	removeReports(ws, c.JUnit)
	name := c.ID
	if attempt > 0 {
		name = fmt.Sprintf("%s.rerun%d", c.ID, attempt)
	}
	cr.LogPath = filepath.Join(logDir, safeName(name)+".log")
	logf, err := os.Create(cr.LogPath)
	if err != nil {
		cr.Status, cr.ExitCode = StatusError, -1
		return cr
	}
	defer logf.Close()
	timeout := time.Duration(c.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := Command(cctx, c.Argv[0], c.Argv[1:]...)
	cmd.Dir = ws
	cmd.Env = append(append(append(append([]string{}, base...), p.Env...), c.Env...),
		"TEMP="+tmp, "TMP="+tmp, "TMPDIR="+tmp)
	var tail tailBuffer
	cmd.Stdout = multi(logf, &tail)
	cmd.Stderr = cmd.Stdout
	cmd.WaitDelay = 5 * time.Second
	prepareCheck(cmd)
	start := r.now()
	var startErr error
	if err = cmd.Start(); err == nil {
		// The check's own process tree (a job object on Windows).
		startErr = afterStart(cmd)
		err = cmd.Wait()
	}
	// Processes the check left in the background are ended too, so they
	// do not hold files of the work tree.
	killTree(cmd)
	cr.DurationMS = r.now().Sub(start).Milliseconds()
	cr.LogTail = tail.String()
	var ee *exec.ExitError
	switch {
	case ctx.Err() != nil:
		cr.Status, cr.ExitCode = StatusError, -1
	case startErr != nil:
		// The check never ran: what it reported is not its own.
		cr.Status, cr.ExitCode = StatusError, -1
		cr.Notes = append(cr.Notes, startErr.Error())
	case errors.Is(cctx.Err(), context.DeadlineExceeded):
		cr.Status, cr.ExitCode = StatusTimeout, -1
	case err == nil:
		cr.Status = StatusPass
	case errors.Is(err, exec.ErrWaitDelay):
		// Exit status 0, but a background process kept the output open.
		cr.Status = StatusPass
		cr.Notes = append(cr.Notes, "a background process kept the output open after the check exited; it was ended")
	case errors.As(err, &ee):
		cr.ExitCode = ee.ExitCode()
		cr.Status = StatusFail
		if cr.ExitCode == 127 || cr.ExitCode == 9009 { // command not found (sh, cmd.exe)
			cr.Status = StatusError
		}
	default:
		cr.Status, cr.ExitCode = StatusError, -1
	}
	cases, ok, notes := readReports(ws, c.JUnit)
	if ok {
		cr.HasTests, cr.Tests, cr.Slow = true, cases, testresult.Slowest(cases)
		for i, s := range cr.Slow {
			cr.Slow[i].File = inTree(ws, s.File)
		}
	}
	cr.Notes = append(cr.Notes, notes...)
	return cr
}

// inTree is a test's file as the repository names it, "" for a file outside
// the work tree ws. A tool may give the path with the links in it resolved.
func inTree(ws, file string) string {
	if file == "" {
		return ""
	}
	roots := []string{ws}
	if real, err := filepath.EvalSymlinks(ws); err == nil && real != ws {
		roots = append(roots, real)
	}
	for _, root := range roots {
		p := filepath.FromSlash(file)
		if filepath.IsAbs(p) {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				continue
			}
			p = rel
		}
		if filepath.IsLocal(p) {
			return filepath.ToSlash(filepath.Clean(p))
		}
	}
	return ""
}

func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r == ' ' {
			return '_'
		}
		return r
	}, s)
}

// reportFiles lists files under ws matching the JUnit patterns. Only the
// static prefix directory of each pattern is walked.
func reportFiles(ws string, patterns []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, pat := range patterns {
		if pathglob.Validate(pat) != nil {
			continue
		}
		if !pathglob.HasWildcard(pat) {
			p := filepath.Join(ws, filepath.FromSlash(pat))
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
			continue
		}
		segs := strings.Split(pat, "/")
		var prefix []string
		for _, s := range segs {
			if pathglob.HasWildcard(s) {
				break
			}
			prefix = append(prefix, s)
		}
		root := filepath.Join(append([]string{ws}, prefix...)...)
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel, rerr := filepath.Rel(ws, p)
			if rerr != nil {
				return nil
			}
			if pathglob.Match(pat, filepath.ToSlash(rel), false) && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
			return nil
		})
	}
	sort.Strings(out)
	return out
}

func removeReports(ws string, patterns []string) {
	for _, p := range reportFiles(ws, patterns) {
		_ = os.Remove(p)
	}
}

// maxReportBytes bounds one report file read into memory.
const maxReportBytes = 64 << 20

// readReport reads a report the check wrote. Only a regular file is read
// (a FIFO would block, a link could point at a device), opened without
// blocking where that applies, and at most maxReportBytes of it.
func readReport(path string) ([]byte, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file (%s)", fi.Mode().Type())
	}
	f, err := openNoBlock(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxReportBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxReportBytes {
		return nil, fmt.Errorf("over the %d byte limit", maxReportBytes)
	}
	return b, nil
}

func readReports(ws string, patterns []string) ([]testresult.Case, bool, []string) {
	files := reportFiles(ws, patterns)
	if len(files) == 0 {
		return nil, false, nil
	}
	var all []testresult.Case
	var notes []string
	for _, f := range files {
		rel, _ := filepath.Rel(ws, f)
		b, err := readReport(f)
		if err != nil {
			notes = append(notes, fmt.Sprintf("report %s not read: %v", filepath.ToSlash(rel), err))
			continue
		}
		cs, err := testresult.ParseJUnit(bytes.NewReader(b))
		if err != nil {
			notes = append(notes, fmt.Sprintf("report %s not parsed: %v", filepath.ToSlash(rel), err))
			continue
		}
		all = append(all, cs...)
	}
	if all == nil {
		return nil, false, notes
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	return all, true, notes
}

// judge sets Outcome, Reason, Diff, TestCount and Warnings.
// Precedence: infra, integrity, regression, flaky, baseline, required.
func judge(res *Result, req Request) {
	quarantined := map[string]bool{}
	for _, q := range req.Quarantine {
		quarantined[q] = true
	}
	var diff *testresult.Diff
	infra, flaky, baselineNoTests, requiredFailed := false, false, false, false
	for i := range res.Checks {
		c := &res.Checks[i]
		if c.HasTests {
			res.TestCount += testresult.Executed(c.Tests)
		}
		for _, n := range c.Notes {
			res.Warnings = append(res.Warnings, fmt.Sprintf("check %s: %s", c.ID, n))
		}
		if !c.Required {
			if c.Status != StatusPass {
				res.Warnings = append(res.Warnings, fmt.Sprintf("optional check %s: %s", c.ID, c.Status))
			}
			continue
		}
		switch c.Status {
		case StatusTimeout, StatusError:
			infra = true
			continue
		}
		var bc *CheckResult
		if req.Baseline != nil {
			bc = req.Baseline.Check(c.ID)
		}
		if c.HasTests && bc != nil && bc.HasTests {
			d := testresult.Compare(bc.Tests, c.Tests)
			if diff == nil {
				diff = &testresult.Diff{New: []string{}, Preexisting: []string{}, Fixed: []string{}, Removed: []string{}}
			}
			diff.New = append(diff.New, d.New...)
			diff.Preexisting = append(diff.Preexisting, d.Preexisting...)
			diff.Fixed = append(diff.Fixed, d.Fixed...)
			diff.Removed = append(diff.Removed, d.Removed...)
			diff.BaselineExecuted += d.BaselineExecuted
			diff.CandidateExecuted += d.CandidateExecuted
		} else if c.HasTests && c.Status == StatusFail {
			// No baseline to compare: every failure counts as new.
			if diff == nil {
				diff = &testresult.Diff{New: []string{}, Preexisting: []string{}, Fixed: []string{}, Removed: []string{}}
			}
			diff.New = append(diff.New, testresult.Failing(c.Tests)...)
		}
		if c.Flaky {
			all := len(c.FlakyTests) > 0
			for _, ft := range c.FlakyTests {
				if !quarantined[ft] {
					all = false
				}
			}
			if all {
				res.Warnings = append(res.Warnings, fmt.Sprintf("check %s: quarantined flaky tests %v", c.ID, c.FlakyTests))
			} else {
				flaky = true
			}
			continue
		}
		// A failing exit that no failing test explains (a coverage
		// threshold, a lint step after the tests, a crash after the
		// report) fails the check, unless the baseline fails the same way.
		if c.Status == StatusFail && (!c.HasTests || len(testresult.Failing(c.Tests)) == 0) {
			if bc != nil && bc.Status == StatusFail && (!bc.HasTests || len(testresult.Failing(bc.Tests)) == 0) {
				baselineNoTests = true
			} else {
				requiredFailed = true
			}
		}
	}
	if diff != nil {
		for _, s := range [][]string{diff.New, diff.Preexisting, diff.Fixed, diff.Removed} {
			sort.Strings(s)
		}
		diff.CountDecreased = req.Baseline != nil && diff.CandidateExecuted < diff.BaselineExecuted
		res.Diff = diff
	}
	switch {
	case infra:
		res.Outcome, res.Reason = Blocked, ReasonInfra
	case diff != nil && diff.CountDecreased:
		res.Outcome, res.Reason = Fail, ReasonIntegrity
	case diff != nil && len(diff.New) > 0:
		res.Outcome, res.Reason = Fail, ReasonRegression
	case flaky:
		res.Outcome, res.Reason = Blocked, ReasonFlaky
	case baselineNoTests:
		res.Outcome, res.Reason = Blocked, ReasonBaseline
	case requiredFailed:
		res.Outcome, res.Reason = Fail, ReasonRequiredFailed
	default:
		res.Outcome = Pass
	}
}
