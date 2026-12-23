package engine

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// errChecksRunning is returned by a step that waits for a validation or a
// review that runs in the background (Deps.AsyncChecks, Deps.AsyncReviews).
// Like a host wait it is no failure and no progress: the step is taken again
// later.
var errChecksRunning = errors.New("engine: a validation or review of the run is running")

// checkRun is one validation or review that runs, or ran, in the background.
type checkRun struct {
	// slot names what is validated (kind, profile, commit, manifest
	// version) or reviewed (task, attempt, snapshot): only a call for the
	// same slot gets the result.
	slot string
	// wanted says, for a later state of the run, whether that state still
	// asks for the result.
	wanted func(*runState) bool
	ctx    context.Context
	cancel context.CancelFunc
	// done is closed when the validation or review ended; res and err (or
	// rev) are set before.
	done chan struct{}
	res  validate.Result
	err  error
	// rev is set for a review: what its start prepared and what the
	// reviewer returned.
	rev *reviewRun
	// kind, task and started say what runs, for Activities: the validation
	// kind or ActivityReview, the task (none for a run-wide validation) and
	// when it started.
	kind    string
	task    string
	started time.Time
	// pool is the run's pooled work tree a validation has while it runs
	// (validate.Request.Pool), profile the validation profile; none for a
	// review.
	pool    int
	profile string
	// dispose removes what the entry has on disk (a review's work tree),
	// once, when the entry is forgotten.
	dispose  func()
	disposed sync.Once
}

// forget removes what the entry has on disk and then drops it from the book:
// WaitChecks and Drain, which wait for the entries in the book, return only
// once that is gone. A result that is forgotten is not taken by any step.
func (c *Controller) forget(run string, r *checkRun) {
	if r.dispose != nil {
		r.disposed.Do(r.dispose)
	}
	c.checks.drop(run, r)
}

func (r *checkRun) ended() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

// checkBook holds the background validations and reviews of every run. A run
// has at most Deps.RunValidations validations running, each in its own pooled
// work tree, and one review. Results that ended wait here for the step that
// asks for their slot.
type checkBook struct {
	mu   sync.Mutex
	runs map[string][]*checkRun
}

func (b *checkBook) list(run string) []*checkRun {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]*checkRun{}, b.runs[run]...)
}

func (b *checkBook) add(run string, r *checkRun) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.runs == nil {
		b.runs = map[string][]*checkRun{}
	}
	b.runs[run] = append(b.runs[run], r)
}

func (b *checkBook) drop(run string, r *checkRun) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rs := b.runs[run]
	for i, x := range rs {
		if x == r {
			rs = append(rs[:i:i], rs[i+1:]...)
			break
		}
	}
	if len(rs) == 0 {
		delete(b.runs, run)
		return
	}
	b.runs[run] = rs
}

// stopped returns the entries whose context has ended, with their runs.
func (b *checkBook) stopped() map[*checkRun]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[*checkRun]string{}
	for run, rs := range b.runs {
		for _, r := range rs {
			if r.ctx.Err() != nil {
				out[r] = run
			}
		}
	}
	return out
}

func (b *checkBook) all() []*checkRun {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []*checkRun
	for _, rs := range b.runs {
		out = append(out, rs...)
	}
	return out
}

// check runs a validation of the run and returns its result.
//
// Without Deps.AsyncChecks the validation runs inside the call, as part of
// the step. With it the validation runs in the background and the step goes
// on without it: the call that starts the validation, and every call for the
// same slot until it has ended, returns errChecksRunning; the first call
// after its end returns the result. So the controller's lock is free while
// checks run: commands, other runs of the project and other tasks of the run
// do not wait for them.
//
// A run has up to Deps.RunValidations validations running at a time (one by
// default); a call for another slot waits until one of them has ended. A slot
// never runs twice at once: a call for a slot that runs waits for it. Each
// running validation has its own pooled work tree of the run, the lowest
// numbered one that no running validation has. build makes the request. A
// request that an earlier pass of the run answers is answered at once, in
// both modes: it runs nothing, so it asks the host for no slot or memory and
// does not count as a running validation (F34). The background validation lives
// as long as the ctx of the step that started it: when the host stops, the
// checks are stopped, and what a stopped validation returned is no verdict
// (the validation runs again).
func (c *Controller) check(ctx context.Context, st *runState, task, pid, slot string, wanted func(*runState) bool, build func() validate.Request) (validate.Result, error) {
	if !c.d.AsyncChecks {
		req := build()
		if res, ok := c.reusePass(st, task, req); ok {
			return res, nil
		}
		release, err := c.admitValidation(ctx, st, task, pid)
		if err != nil {
			return validate.Result{}, err
		}
		res, err := c.runChecks(ctx, req)
		release()
		return res, err
	}
	running := 0
	pools := map[int]bool{}
	for _, r := range c.checks.list(st.runID) {
		if r.rev != nil {
			// A review has its own work tree: it does not hold validations.
			continue
		}
		switch {
		case !r.ended() && r.slot == slot:
			// This very validation runs (or is being stopped): wait for its end.
			return validate.Result{}, errChecksRunning
		case !r.ended():
			// Also one that is being stopped: its checks may still run in its
			// work tree.
			running++
			pools[r.pool] = true
		case r.slot == slot:
			c.forget(st.runID, r)
			if r.ctx.Err() == nil {
				return r.res, r.err
			}
			// Stopped before its end: no verdict, it starts again below.
		}
	}
	if err := ctx.Err(); err != nil {
		return validate.Result{}, err
	}
	req := build()
	if res, ok := c.reusePass(st, task, req); ok {
		return res, nil
	}
	if limit := c.d.RunValidations; limit >= 0 && running >= max(limit, 1) {
		return validate.Result{}, errChecksRunning
	}
	release, err := c.admitValidation(ctx, st, task, pid)
	if err != nil {
		return validate.Result{}, err
	}
	pool := 1
	for pools[pool] {
		pool++
	}
	req.Pool = pool
	cctx, cancel := context.WithCancel(ctx)
	r := &checkRun{slot: slot, wanted: wanted, ctx: cctx, cancel: cancel, done: make(chan struct{}),
		kind: req.Kind, task: task, started: c.now(), pool: pool, profile: pid}
	c.checks.add(st.runID, r)
	run := st.runID
	if c.d.ChecksStarted != nil {
		c.d.ChecksStarted(run)
	}
	go func() {
		r.res, r.err = c.runChecks(cctx, req)
		release()
		if cctx.Err() != nil {
			// Stopped: no verdict, and no step may come to forget it (the
			// run is over, or the host stops).
			c.forget(run, r)
		}
		close(r.done)
		// After done is closed: a caller that waits for the validation while
		// it holds a lock the host's hook needs is not blocked by the hook.
		if c.d.ChecksDone != nil {
			c.d.ChecksDone(run)
		}
	}()
	return validate.Result{}, errChecksRunning
}

// reusePass answers a validation from an earlier pass of the run. A wait the
// validation was shown with ends.
func (c *Controller) reusePass(st *runState, task string, req validate.Request) (validate.Result, bool) {
	res, ok := c.validator().Reuse(req)
	if ok {
		c.waitsChanged(st.runID, c.waits.clear(st.runID, task, WorkValidation))
	}
	return res, ok
}

// sweepChecks stops the background validations and reviews the run's state
// does not ask for any more (the run was cancelled, the candidate was
// replaced, the manifest moved on, the task left its review) and forgets
// those that ended. A step calls it first, so that one nobody will ask for
// does not keep the run's next one waiting until it has run out.
func (c *Controller) sweepChecks(st *runState) {
	over := false
	switch st.proj.Run.Phase {
	case fact.PhaseApplied, fact.PhaseCancelled:
		over = true
	}
	for _, r := range c.checks.list(st.runID) {
		if !over && r.wanted(st) && r.ctx.Err() == nil {
			continue
		}
		// Not asked for, or stopped before its end (no verdict either way).
		r.cancel()
		if r.ended() {
			c.forget(st.runID, r)
		}
	}
}

// stopChecks stops every background validation and review of the run. With
// wait it returns once they have ended (or ctx did).
func (c *Controller) stopChecks(ctx context.Context, runID string, wait bool) {
	for _, r := range c.checks.list(runID) {
		r.cancel()
		if !wait {
			continue
		}
		select {
		case <-r.done:
			c.forget(runID, r)
		case <-ctx.Done():
			return
		}
	}
}

// ChecksRunning reports whether a validation or review of the run is running
// in the background (Deps.AsyncChecks, Deps.AsyncReviews).
func (c *Controller) ChecksRunning(runID string) bool {
	for _, r := range c.checks.list(runID) {
		if !r.ended() {
			return true
		}
	}
	return false
}

// ActivityReview is the kind of an Activity that is a review. The other kinds
// are the validation kinds (validate.KindBaseline, KindCandidate,
// KindIntegration, KindFinal).
const ActivityReview = "review"

// Activity is a validation or review of the run that runs in the background
// now (Deps.AsyncChecks, Deps.AsyncReviews). Like a capacity wait it is an
// observation beside the derived state, not a fact (CL-68): it is kept in
// memory only. A task's state says "validating" or "reviewing" also while it
// waits for its turn or for capacity, or while its ended validation or review
// waits for the step that records it: such a task is not listed. Without the
// options a validation or review runs inside a step and is never listed.
type Activity struct {
	// Kind is the validation kind (baseline, candidate, integration, final)
	// or "review".
	Kind string `json:"kind"`
	// TaskID is the task validated or reviewed; empty for a validation of the
	// run (baseline, integration, final).
	TaskID string `json:"task_id,omitempty"`
	// Profile is the validation profile; empty for a review. The baselines of
	// two profiles may run at once (Deps.RunValidations).
	Profile string `json:"profile,omitempty"`
	// Reviewer is the binding that reviews; empty for a validation.
	Reviewer string    `json:"reviewer,omitempty"`
	Started  time.Time `json:"started"`
}

// Activities lists the validations and reviews of the run that run in the
// background now, oldest first. One that ended and waits for a step to take
// its result is not listed, nor one that is being stopped.
func (c *Controller) Activities(runID string) []Activity {
	var out []Activity
	for _, r := range c.checks.list(runID) {
		if r.ended() || r.ctx.Err() != nil {
			continue
		}
		a := Activity{Kind: r.kind, TaskID: r.task, Profile: r.profile, Started: r.started}
		if r.rev != nil {
			a.Reviewer = r.rev.prep.parties.Reviewer.Binding
		}
		out = append(out, a)
	}
	return out
}

// WaitChecks returns when no validation or review of the run is running in
// the background, or when ctx ends. The results are taken by the next steps.
func (c *Controller) WaitChecks(ctx context.Context, runID string) error {
	for _, r := range c.checks.list(runID) {
		select {
		case <-r.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// Drain returns when every background validation and review of every run has
// ended, or when ctx ends. A host that stops calls it after it cancelled the
// context of its steps, so that it does not exit while they are being
// stopped. An entry whose context has ended can give no verdict any more:
// Drain forgets it, with what it has on disk (a review's work tree), also
// when it had ended before the stop and no step took its result.
func (c *Controller) Drain(ctx context.Context) error {
	for _, r := range c.checks.all() {
		select {
		case <-r.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	for r, run := range c.checks.stopped() {
		c.forget(run, r)
	}
	return nil
}

// RunUntilSettled is RunUntilQuiescent for a caller that wants the end state
// and not to be called again: when the run stopped only to wait for a
// validation in the background, it waits for that validation and steps on.
// max bounds the steps of each round.
func (c *Controller) RunUntilSettled(ctx context.Context, runID string, max int) (fact.Projection, error) {
	// Results that had ended when a round was over and that the next round
	// did not take: nothing asks for them now (a paused task).
	left := map[*checkRun]bool{}
	for {
		pr, err := c.RunUntilQuiescent(ctx, runID, max)
		if err != nil {
			return pr, err
		}
		again := false
		for _, r := range c.checks.list(runID) {
			if !r.ended() || !left[r] {
				again = true
			}
			if r.ended() {
				left[r] = true
			}
		}
		if !again {
			return pr, nil
		}
		if err := c.WaitChecks(ctx, runID); err != nil {
			return pr, err
		}
	}
}
