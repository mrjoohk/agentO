package engine_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/guidance"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

var ctx = context.Background()

const rulesDigest = "sha256:guidance-snapshot-for-tests"

// asyncSuite runs every test of the package with validations and reviews in
// the background (Deps.AsyncChecks, Deps.AsyncReviews), as the AO daemon
// does: the same scenarios must reach the same end.
var asyncSuite = os.Getenv("MANAGEDRUN_ASYNC_CHECKS") != ""

// suiteRunValidations is Deps.RunValidations for every test that does not set
// its own (MANAGEDRUN_RUN_VALIDATIONS, with MANAGEDRUN_ASYNC_CHECKS): several
// validations of a run at once must reach the same end too.
var suiteRunValidations, _ = strconv.Atoi(os.Getenv("MANAGEDRUN_RUN_VALIDATIONS"))

// TestHelperProcess is the real validation command of the end-to-end
// tests: it re-executes the test binary as a "test suite" that checks the
// arithmetic in src/*.txt of the snapshot work tree and writes a JUnit
// report. Each line "a+b=c" is a test; "global::budget" fails when the sum
// of all c exceeds $CHECK_LIMIT. A line that ends in " slow N" is a test that
// takes N seconds by the clock in $CHECK_CLOCK (slowClock).
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	if log := os.Getenv("CHECK_ENV_LOG"); log != "" {
		// What a check can see of the orchestrator's environment.
		if fh, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintf(fh, "OPENAI_API_KEY=%q GIT_CONFIG_COUNT=%q daemon=%q\n", os.Getenv("OPENAI_API_KEY"), os.Getenv("GIT_CONFIG_COUNT"),
				os.Getenv("AO_DATA_DIR")+os.Getenv("AO_RUN_FILE")+os.Getenv("AO_PORT"))
			fh.Close()
		}
	}
	if log := os.Getenv("CHECK_STARTED_LOG"); log != "" {
		// One line for every check that started.
		if fh, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintln(fh, "started")
			fh.Close()
		}
	}
	if gate := os.Getenv("CHECK_WAIT_FOR"); gate != "" {
		// A check that takes as long as the test wants: until the file is there.
		for {
			if _, err := os.Stat(gate); err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	if marker := os.Getenv("CHECK_BROKEN_UNTIL"); marker != "" {
		if _, err := os.Stat(marker); err != nil {
			fmt.Println("tool not installed") // the check cannot run: infra
			os.Exit(127)
		}
	}
	limit, _ := strconv.Atoi(os.Getenv("CHECK_LIMIT"))
	if limit == 0 {
		limit = 1 << 30
	}
	files, _ := filepath.Glob(filepath.Join("src", "*.txt"))
	sort.Strings(files)
	var sb strings.Builder
	sb.WriteString(`<testsuite name="arith">`)
	failed, total, slept := false, 0, 0
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		n := 0
		for sc.Scan() {
			n++
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var a, b, c int
			if _, err := fmt.Sscanf(line, "%d+%d=%d", &a, &b, &c); err != nil {
				continue
			}
			total += c
			id, took := filepath.ToSlash(f), ""
			if _, s, ok := strings.Cut(line, " slow "); ok {
				n, _ := strconv.Atoi(s)
				slept += n
				took = fmt.Sprintf(` time="%d" file="%s"`, n, id)
			}
			if a+b != c {
				failed = true
				fmt.Fprintf(&sb, `<testcase classname="%s" name="line%d"%s><failure message="%d+%d is %d, not %d"/></testcase>`, id, n, took, a, b, a+b, c)
			} else {
				fmt.Fprintf(&sb, `<testcase classname="%s" name="line%d"%s/>`, id, n, took)
			}
		}
		fh.Close()
	}
	if total > limit {
		failed = true
		fmt.Fprintf(&sb, `<testcase classname="global" name="budget"><failure message="total %d exceeds %d"/></testcase>`, total, limit)
	} else {
		sb.WriteString(`<testcase classname="global" name="budget"/>`)
	}
	sb.WriteString(`</testsuite>`)
	if clock := os.Getenv("CHECK_CLOCK"); clock != "" {
		b, _ := os.ReadFile(clock)
		at, _ := strconv.Atoi(string(b))
		_ = os.WriteFile(clock, []byte(strconv.Itoa(at+slept)), 0o644)
	}
	_ = os.MkdirAll("build", 0o755)
	_ = os.WriteFile(filepath.Join("build", "report.xml"), []byte(sb.String()), 0o644)
	fmt.Printf("checked %d files, total %d\n", len(files), total)
	if failed {
		os.Exit(1)
	}
	os.Exit(0)
}

func profile(limit int) validate.Profile {
	env := []string{"GO_WANT_HELPER_PROCESS=1"}
	if limit > 0 {
		env = append(env, "CHECK_LIMIT="+strconv.Itoa(limit))
	}
	return validate.Profile{ID: "native", Env: env, Checks: []validate.Check{{
		ID: "unit", Required: true, TimeoutSec: 120, JUnit: []string{"build/report.xml"},
		Argv: []string{os.Args[0], "-test.run=^TestHelperProcess$"},
	}}}
}

// script writes files into the work tree for one worker turn. turn counts
// the turns of the task across attempts.
type script func(turn int, req engine.WorkerRequest) engine.WorkerOutcome

func writes(files map[string]string) func(req engine.WorkerRequest) {
	return func(req engine.WorkerRequest) {
		for p, c := range files {
			full := filepath.Join(req.Workspace, filepath.FromSlash(p))
			_ = os.MkdirAll(filepath.Dir(full), 0o755)
			_ = os.WriteFile(full, []byte(c), 0o644)
		}
	}
}

func done(f func(engine.WorkerRequest)) script {
	return func(_ int, req engine.WorkerRequest) engine.WorkerOutcome {
		f(req)
		return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", RulesDigest: rulesDigest, DurationMS: 60_000}
	}
}

// fakeWorker plays scripted workers.
type fakeWorker struct {
	mu      sync.Mutex
	scripts map[string]script
	pending map[string]engine.WorkerRequest
	started map[string]bool
	turns   map[string]int
	state   map[string]engine.SessionState
	sent    []engine.WorkerRequest
	// stops are the attempts whose agent StopAgent stopped; stopErr, when
	// set, is StopAgent's error.
	stops   []string
	stopErr error
}

// StopAgent implements engine.AgentStopper like an AO session: the agent of
// a live session ends and the session reads as gone.
func (w *fakeWorker) StopAgent(_ context.Context, attempt string) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopErr != nil {
		return false, w.stopErr
	}
	if s, ok := w.state[attempt]; (ok && s == engine.SessionGone) || (!ok && !w.started[attempt]) {
		return false, nil
	}
	w.stops = append(w.stops, attempt)
	w.state[attempt] = engine.SessionGone
	return true, nil
}

func newFakeWorker() *fakeWorker {
	return &fakeWorker{scripts: map[string]script{}, pending: map[string]engine.WorkerRequest{},
		started: map[string]bool{}, turns: map[string]int{}, state: map[string]engine.SessionState{}}
}

func (w *fakeWorker) Send(_ context.Context, req engine.WorkerRequest) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sent = append(w.sent, req)
	w.pending[req.AttemptID] = req
	w.started[req.AttemptID] = true
	return nil
}

func (w *fakeWorker) Wait(_ context.Context, attempt string) (engine.WorkerOutcome, error) {
	w.mu.Lock()
	req, ok := w.pending[attempt]
	delete(w.pending, attempt)
	sc := w.scripts[req.TaskID]
	turn := w.turns[req.TaskID]
	w.turns[req.TaskID]++
	w.mu.Unlock()
	if !ok || sc == nil {
		return engine.WorkerOutcome{Status: fact.ReportNone}, nil
	}
	return sc(turn, req), nil
}

func (w *fakeWorker) State(_ context.Context, attempt string) (engine.SessionState, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if s, ok := w.state[attempt]; ok {
		return s, nil
	}
	if !w.started[attempt] {
		return engine.SessionGone, nil
	}
	return engine.SessionIdle, nil
}

func (w *fakeWorker) sends(task string) []engine.WorkerRequest {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []engine.WorkerRequest
	for _, r := range w.sent {
		if r.TaskID == task {
			out = append(out, r)
		}
	}
	return out
}

// fakeReviewer approves unless fn says otherwise.
type fakeReviewer struct {
	mu    sync.Mutex
	fn    func(n int, req engine.ReviewRequest) review.Result
	calls []engine.ReviewRequest
	// fail, when set, decides the error of call n before fn is asked.
	fail func(n int) error
}

func (r *fakeReviewer) Review(_ context.Context, req engine.ReviewRequest) (review.Result, error) {
	r.mu.Lock()
	n := len(r.calls)
	r.calls = append(r.calls, req)
	fn, fail := r.fn, r.fail
	r.mu.Unlock()
	if fail != nil {
		if err := fail(n); err != nil {
			return review.Result{}, err
		}
	}
	if fn != nil {
		return fn(n, req), nil
	}
	return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}, nil
}

// world is one test repository with a controller.
type world struct {
	t        *testing.T
	repo     *gittest.Repo
	base     string
	facts    *fact.MemStore
	effects  *effect.MemStore
	receipts *engine.MemReceipts
	worker   *fakeWorker
	reviewer *fakeReviewer
	c        *engine.Controller
	clock    func() time.Time
	ids      *int
	dataDir  string
	limit    int
	// workspaces replaces the default git work trees when set.
	workspaces engine.Workspace
	// workerPort replaces the fake worker as the controller's worker when set.
	workerPort engine.Worker
	// reviewerPort replaces the fake reviewer as the controller's reviewer when set.
	reviewerPort engine.Reviewer
	// host is the controller's host gate (B17) when set.
	host engine.HostGate
	// planner is the controller's planning agent (B18) when set.
	planner engine.Planner
	// paid are the bindings that bill an API (never a handoff target).
	paid map[string]bool
	// vendors are the companies of the bindings' models (newWorld: all three
	// differ).
	vendors map[string]string
	// rules are the owner's rules on workers (nil: none).
	rules func() *plan.WorkerRules
	// assignment compares the workers of a task (nil: not done).
	assignment func() *engine.Assignment
	// ready says whether a binding's CLI can take a task (nil: all can).
	ready func(binding string) bool
	// unmanaged reports the project's activity outside managed runs when set.
	unmanaged func(ctx context.Context, since time.Time) ([]engine.UnmanagedActivity, error)
	// unmanagedEvery is the controller's interval of looking for unmanaged activity.
	unmanagedEvery time.Duration
	// receiptStore replaces the receipt store when set.
	receiptStore engine.ReceiptStore
	// policy is the owner policy the controller enforces (zero: off).
	policy engine.PolicyRef
	// guidance resolves the project's guidance documents when set.
	guidance func(ctx context.Context) (guidance.Snapshot, bool, error)
	// async runs the controller's validations in the background.
	async bool
	// asyncReviews runs the controller's reviews in the background.
	asyncReviews bool
	// runValidations is the controller's Deps.RunValidations (0: the suite's).
	runValidations int
	// checksDone is the controller's hook for the end of a background
	// validation or review.
	checksDone func(runID string)
	// checksStarted is the controller's hook for the start of a background
	// validation or review.
	checksStarted func(runID string)
	// waitsChanged is the controller's hook for a change of a run's
	// capacity waits.
	waitsChanged func(runID string)
	// reviewers are several of them instead of review-cli; reviewerReady says
	// which can start.
	reviewers     []string
	reviewerReady func(binding string) bool
	// models is what each reviewer is told to run with.
	models map[string]fact.ModelUse
}

func newWorld(t *testing.T, limit int, files map[string]string) *world {
	t.Helper()
	// The suite's mode is read before the tests start, which Go's test cache
	// does not see: without these reads it answers one mode's run with the
	// result of the other's.
	for _, mode := range []string{"MANAGEDRUN_ASYNC_CHECKS", "MANAGEDRUN_RUN_VALIDATIONS"} {
		os.Getenv(mode)
	}
	r := gittest.New(t)
	r.Write(".gitignore", "build/\n")
	r.Write("src/base.txt", "1+1=2\n")
	for p, c := range files {
		r.Write(p, c)
	}
	base := r.Commit("project base")
	t0 := time.Date(2026, 10, 29, 9, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	tick := 0
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		tick++
		return t0.Add(time.Duration(tick) * time.Second)
	}
	n := 0
	w := &world{t: t, repo: r, base: base, facts: fact.NewMemStore(clock), effects: effect.NewMemStore(clock),
		receipts: engine.NewMemReceipts(), worker: newFakeWorker(), reviewer: &fakeReviewer{}, clock: clock, ids: &n,
		dataDir: t.TempDir(), limit: limit, vendors: map[string]string{"worker-cli": "maker-a", "worker-b": "maker-b", "review-cli": "maker-r"}}
	w.c = w.controller(r.Runner)
	return w
}

func (w *world) runValidationsOrSuite() int {
	if w.runValidations != 0 {
		return w.runValidations
	}
	return suiteRunValidations
}

// controller builds a controller over the world's stores; calling it again
// simulates a daemon restart.
func (w *world) controller(git gitx.Runner) *engine.Controller {
	w.t.Helper()
	return w.controllerWith(git, nil, nil)
}

// controllerWith is controller with a wrapped fact store and extra
// validation profiles.
func (w *world) controllerWith(git gitx.Runner, facts fact.Store, extra map[string]validate.Profile) *engine.Controller {
	w.t.Helper()
	profiles := map[string]validate.Profile{"native": profile(w.limit)}
	for k, v := range extra {
		profiles[k] = v
	}
	if facts == nil {
		facts = w.facts
	}
	var worker engine.Worker = w.worker
	if w.workerPort != nil {
		worker = w.workerPort
	}
	var reviewer engine.Reviewer = w.reviewer
	if w.reviewerPort != nil {
		reviewer = w.reviewerPort
	}
	var receipts engine.ReceiptStore = w.receipts
	if w.receiptStore != nil {
		receipts = w.receiptStore
	}
	var reviewerModel func(binding string) fact.ModelUse
	if w.models != nil {
		reviewerModel = func(b string) fact.ModelUse { return w.models[b] }
	}
	c, err := engine.New(engine.Deps{
		ReviewerModel: reviewerModel,
		Facts:         facts, Effects: w.effects, Receipts: receipts, Git: git, Repo: w.repo.Dir, DataDir: w.dataDir, Workspaces: w.workspaces,
		Worker: worker, Reviewer: reviewer, Profiles: profiles,
		RulesDigest: rulesDigest, ReviewerBinding: "review-cli", ReviewerOrder: w.reviewers, ReviewerReady: w.reviewerReady, Clock: w.clock, Host: w.host,
		AsyncChecks: w.async || asyncSuite, RunValidations: w.runValidationsOrSuite(), AsyncReviews: w.asyncReviews || asyncSuite, ChecksDone: w.checksDone, ChecksStarted: w.checksStarted, WaitsChanged: w.waitsChanged,
		Planner: w.planner, PlannerBinding: "plan-cli", PaidBindings: w.paid, BindingReady: w.ready, Vendor: func(b string) string { return w.vendors[b] }, WorkerRules: w.rules, Assignment: w.assignment, Guidance: w.guidance, Unmanaged: w.unmanaged, UnmanagedEvery: w.unmanagedEvery, Policy: w.policy,
		NewID: func(prefix string) string { *w.ids++; return fmt.Sprintf("%s-%03d", prefix, *w.ids) },
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return c
}

func task(id, goal string, scope ...string) plan.Task {
	return plan.Task{ID: id, Goal: goal, RequirementIDs: []string{"REQ-" + id[1:]}, WriteScope: scope, ValidationProfileID: "native",
		CompletionCriteria: []plan.Criterion{{ID: id + "-C1", Text: "arithmetic holds", Verify: plan.Verify{Kind: plan.VerifyAuto, Check: "unit"}}},
		Role:               plan.Role{AllowedBindings: []string{"worker-cli"}}}
}

func (w *world) plan(tasks ...plan.Task) *plan.Plan {
	return &plan.Plan{
		SchemaVersion: plan.SchemaVersion, ProjectID: "proj", Request: plan.Request{PackageID: "rp", Revision: 1},
		Policy:      plan.Policy{OwnerPolicyVersion: "op-1"},
		Base:        plan.Base{TargetRef: "refs/heads/main", ExpectedTargetSHA: w.base},
		Providers:   plan.Providers{AllowedBindings: []string{"worker-cli", "review-cli"}},
		Integration: plan.Integration{Queue: "serial", IntegrationProfileID: "native", FinalProfileID: "native", FinalWorkspaceClass: "clean"},
		Tasks:       tasks,
	}
}

func reqIDs(p *plan.Plan) plan.Requirements {
	r := plan.Requirements{PackageID: "rp", Revision: 1}
	for _, t := range p.Tasks {
		r.IDs = append(r.IDs, t.RequirementIDs...)
	}
	return r
}

// start creates and approves a run.
func (w *world) start(p *plan.Plan) string {
	w.t.Helper()
	raw, _ := json.Marshal(p)
	run, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	if err != nil {
		w.t.Fatal(err)
	}
	if !rep.Approvable() {
		w.t.Fatalf("plan not approvable: %+v", rep.Errors)
	}
	pr, _ := w.c.Projection(ctx, run)
	if _, err := w.c.ApprovePlan(ctx, "owner", engine.ApprovePlanCmd{ID: "approve-" + run, RunID: run, PlanDigest: pr.Run.PlanDigest,
		RequestRevision: pr.Run.RequestRevision, OwnerPolicyVersion: pr.Run.OwnerPolicyVersion}); err != nil {
		w.t.Fatal(err)
	}
	return run
}

func (w *world) settle(run string) fact.Projection {
	w.t.Helper()
	// With validations in the background this waits for them and steps on;
	// without, it is RunUntilQuiescent.
	pr, err := w.c.RunUntilSettled(ctx, run, 400)
	if err != nil {
		w.t.Fatalf("run: %v (phase %s)", err, pr.Run.Phase)
	}
	return pr
}

// step takes one step of the run the way a test that drives the steps
// itself expects it. With validations or reviews in the background, a step
// that only waits for one is taken again once it has ended; without, it is
// Controller.Step.
func (w *world) step(c context.Context, run string) (bool, error) {
	idle := false
	for {
		progressed, err := w.c.Step(c, run)
		if err != nil || progressed || !(w.async || w.asyncReviews || asyncSuite) {
			return progressed, err
		}
		if !w.c.ChecksRunning(run) {
			// The validation may have ended after the step looked: one more
			// step takes its result.
			if idle {
				return false, nil
			}
			idle = true
			continue
		}
		idle = false
		if err := w.c.WaitChecks(c, run); err != nil {
			return false, err
		}
	}
}

func (w *world) factsOf(run string, typ fact.Type) []fact.Fact {
	fs, _ := w.facts.List(ctx, run, 0)
	var out []fact.Fact
	for _, f := range fs {
		if f.Type == typ {
			out = append(out, f)
		}
	}
	return out
}

// standing says where each task of a run stands and why it is held, for the
// message of a test whose run did not get where it should.
func standing(pr fact.Projection) string {
	var b strings.Builder
	for _, tv := range pr.Tasks {
		fmt.Fprintf(&b, "; %s %s", tv.ID, tv.State)
		if tv.HoldReason != "" {
			fmt.Fprintf(&b, ", held: %s", tv.HoldReason)
		}
	}
	return b.String()
}

func (w *world) approveApply(run string, mode string) error {
	pr, _ := w.c.Projection(ctx, run)
	if pr.Run.FinalPackage == nil {
		return fmt.Errorf("no final package (phase %s)%s", pr.Run.Phase, standing(pr))
	}
	_, err := w.c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "apply-" + run + "-" + mode, RunID: run,
		PackageDigest: pr.Run.FinalPackage.Digest, ExpectedTargetSHA: pr.Run.FinalPackage.ExpectedTargetSHA, Mode: mode})
	return err
}

func (w *world) file(rev, path string) string {
	w.t.Helper()
	return w.repo.Git("show", rev+":"+path)
}
