package engine

import (
	"context"
	"errors"
	"sync"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// errChecksRunning is returned by a step that waits for a validation that
// runs in the background (Deps.AsyncChecks). Like a host wait it is no
// failure and no progress: the step is taken again later.
var errChecksRunning = errors.New("engine: a validation of the run is running")

// checkRun is one validation that runs, or ran, in the background.
type checkRun struct {
	// slot names what is validated (kind, profile, commit, manifest
	// version): only a call for the same slot gets the result.
	slot string
	// wanted says, for a later state of the run, whether that state still
	// asks for the result.
	wanted func(*runState) bool
	ctx    context.Context
	cancel context.CancelFunc
	// done is closed when the validation ended; res and err are set before.
	done chan struct{}
	res  validate.Result
	err  error
}

func (r *checkRun) ended() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

// checkBook holds the background validations of every run. A run has at most
// one that is running: the pooled validation work tree is the run's. Results
// that ended wait here for the step that asks for their slot.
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
// A run has one running validation at a time; a call for another slot waits
// for it. build makes the request and is called only when the validation
// starts. The background validation lives as long as the ctx of the step
// that started it: when the host stops, the checks are stopped, and what a
// stopped validation returned is no verdict (the validation runs again).
func (c *Controller) check(ctx context.Context, st *runState, task, pid, slot string, wanted func(*runState) bool, build func() validate.Request) (validate.Result, error) {
	if !c.d.AsyncChecks {
		release, err := c.admitValidation(ctx, st, task, pid)
		if err != nil {
			return validate.Result{}, err
		}
		res, err := c.runChecks(ctx, build())
		release()
		return res, err
	}
	busy := false
	for _, r := range c.checks.list(st.runID) {
		switch {
		case !r.ended():
			busy = true
		case r.slot == slot:
			c.checks.drop(st.runID, r)
			if r.ctx.Err() == nil {
				return r.res, r.err
			}
			// Stopped before its end: no verdict, it starts again below.
		}
	}
	if busy {
		return validate.Result{}, errChecksRunning
	}
	if err := ctx.Err(); err != nil {
		return validate.Result{}, err
	}
	release, err := c.admitValidation(ctx, st, task, pid)
	if err != nil {
		return validate.Result{}, err
	}
	req := build()
	cctx, cancel := context.WithCancel(ctx)
	r := &checkRun{slot: slot, wanted: wanted, ctx: cctx, cancel: cancel, done: make(chan struct{})}
	c.checks.add(st.runID, r)
	run := st.runID
	go func() {
		r.res, r.err = c.runChecks(cctx, req)
		release()
		if cctx.Err() != nil {
			// Stopped: no verdict, and no step may come to forget it (the
			// run is over, or the host stops).
			c.checks.drop(run, r)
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

// sweepChecks stops the background validations the run's state does not ask
// for any more (the run was cancelled, the candidate was replaced, the
// manifest moved on) and forgets those that ended. A step calls it first, so
// that a validation nobody will ask for does not keep the run's next one
// waiting until its checks have run out.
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
			c.checks.drop(st.runID, r)
		}
	}
}

// stopChecks stops every background validation of the run. With wait it
// returns once they have ended (or ctx did).
func (c *Controller) stopChecks(ctx context.Context, runID string, wait bool) {
	for _, r := range c.checks.list(runID) {
		r.cancel()
		if !wait {
			continue
		}
		select {
		case <-r.done:
			c.checks.drop(runID, r)
		case <-ctx.Done():
			return
		}
	}
}

// ChecksRunning reports whether a validation of the run is running in the
// background (Deps.AsyncChecks).
func (c *Controller) ChecksRunning(runID string) bool {
	for _, r := range c.checks.list(runID) {
		if !r.ended() {
			return true
		}
	}
	return false
}

// WaitChecks returns when no validation of the run is running in the
// background, or when ctx ends. The results are taken by the next steps.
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

// Drain returns when every background validation of every run has ended, or
// when ctx ends. A host that stops calls it after it cancelled the context
// of its steps, so that it does not exit while checks are being stopped.
func (c *Controller) Drain(ctx context.Context) error {
	for _, r := range c.checks.all() {
		select {
		case <-r.done:
		case <-ctx.Done():
			return ctx.Err()
		}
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
