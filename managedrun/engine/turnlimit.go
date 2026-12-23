package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/router"
)

// A running turn is held to the agent time its task was approved for
// (limits.agent_minutes, F-STALL, B12 F40). Without this a worker that hangs,
// or never ends its turn, kept its task "implementing" for ever: the time was
// only counted once the turn had reported.
//
// The engine asks the agent to stop, then stops the agent itself, and records
// the turn as ended without a report. The task is then held on its exhausted
// agent time, like one that used it up in turns that ended: the owner grants
// more, starts the task again or gives it up.

// TurnInterrupter is implemented by workers that can stop a running turn and
// keep the session (AO: a Chat session's Stop).
type TurnInterrupter interface {
	// InterruptTurn asks the agent to stop the turn the instruction with this
	// request ID started. The turn's end is then seen with PollRequest. For a
	// turn that has ended there is nothing to stop, which is no error.
	InterruptTurn(ctx context.Context, attemptID, requestID string) error
}

const (
	// maxTurnGap bounds what one look adds to a turn's time. The run is
	// looked at every few seconds; a longer gap is time the host slept, the
	// daemon was off or the run was held, and is not held against the worker.
	maxTurnGap = time.Minute
	// turnStopGrace is how long an interrupted turn may take to end before
	// its agent is stopped.
	turnStopGrace = time.Minute
	// turnStopWait bounds a call that stops a turn or an agent: what does
	// not answer is being stopped, and must not hold the step too.
	turnStopWait = 15 * time.Second
)

// turnClock is the time the engine saw a turn run. It is kept in memory: a
// restarted daemon counts a turn that still runs from the start again.
type turnClock struct {
	request string
	last    time.Time
	worked  time.Duration
	// interrupted is set once the turn was asked to stop, at worked == asked.
	interrupted bool
	asked       time.Duration
}

// turnClock returns the clock of the attempt's open turn, started now when
// the turn was not seen before.
func (c *Controller) turnClock(tv *fact.TaskView) *turnClock {
	t := c.turns[tv.Attempt]
	if t == nil || t.request != tv.TurnRequest {
		t = &turnClock{request: tv.TurnRequest, last: c.now()}
		if c.turns == nil {
			c.turns = map[string]*turnClock{}
		}
		c.turns[tv.Attempt] = t
	}
	return t
}

// limitTurn adds to the time of a turn that still runs and stops it when the
// task's agent time is used up. Time the worker waits for the owner's answer
// does not count.
func (c *Controller) limitTurn(ctx context.Context, st *runState, tv *fact.TaskView) (bool, error) {
	t := c.turnClock(tv)
	now := c.now()
	gap := min(now.Sub(t.last), maxTurnGap)
	t.last = now
	if state, err := c.d.Worker.State(ctx, tv.Attempt); err != nil || state == SessionBlocked {
		// A state that could not be read says nothing: the next look counts.
		return false, ctx.Err()
	}
	if gap > 0 {
		t.worked += gap
	}
	if t.worked < time.Duration(st.led.Remaining(tv.ID, budget.AgentMinutes))*time.Minute {
		return false, nil
	}
	if !t.interrupted {
		t.interrupted, t.asked = true, t.worked
		if in, ok := c.d.Worker.(TurnInterrupter); ok {
			err := within(ctx, turnStopWait, func(ctx context.Context) error { return in.InterruptTurn(ctx, tv.Attempt, tv.TurnRequest) })
			if err == nil || ctx.Err() != nil {
				return false, ctx.Err()
			}
		}
		// It cannot be interrupted: its agent is stopped at once.
	} else if t.worked-t.asked < turnStopGrace {
		return false, nil
	}
	err := errors.New("this worker's agent cannot be stopped")
	if as, ok := c.d.Worker.(AgentStopper); ok {
		err = within(ctx, turnStopWait, func(ctx context.Context) error { _, err := as.StopAgent(ctx, tv.Attempt); return err })
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err != nil {
		// The turn may still run. A retry gives it its time again.
		delete(c.turns, tv.Attempt)
		_, rerr := c.record(ctx, st.runID, fact.HoldRaised, tv.ID, tv.Attempt, "", fact.HoldRaisedPayload{
			Reason: holdTurnRuns, Detail: err.Error(), Class: string(router.FStall)})
		return true, rerr
	}
	return c.reportTurn(ctx, st, tv, WorkerOutcome{}, fact.StoppedAgent)
}

// holdTurnRuns is the hold of a turn over its time that could not be stopped.
const holdTurnRuns = "the worker's turn is over its agent time and could not be stopped"

// stoppedTurn says how the engine stopped a turn that ended with out: a turn
// it interrupted that left no report. A worker that reported all the same, or
// hit a limit of its provider, ended by itself.
func (c *Controller) stoppedTurn(tv *fact.TaskView, out WorkerOutcome) string {
	t := c.turns[tv.Attempt]
	if t == nil || t.request != tv.TurnRequest || !t.interrupted || out.Signal != "" ||
		(out.Status != "" && out.Status != fact.ReportNone) {
		return ""
	}
	return fact.StoppedTurn
}

// within runs f and gives up on it after d, or when ctx ends: f may be stuck
// on the thing it stops.
func within(ctx context.Context, d time.Duration, f func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- f(ctx) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("no answer: %w", ctx.Err())
	}
}
