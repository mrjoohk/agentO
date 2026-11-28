package engine

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/sched"
)

// WorkKind is a kind of work the host gate admits (B17, CL-67).
type WorkKind string

// Work kinds.
const (
	WorkStart      WorkKind = "worker_start"
	WorkResume     WorkKind = "worker_resume"
	WorkValidation WorkKind = "validation"
	WorkReview     WorkKind = "review"
)

// RunCount is what a run holds of the host's worker slots: its active tasks
// (sched.Active) and, among them, the resumes whose instruction is not sent
// yet. The derivation counts a resume as active as soon as its hold is
// resolved; for the host it holds no slot until it is admitted.
type RunCount struct {
	Active         int `json:"active"`
	ResumesPending int `json:"resumes_pending"`
}

// HostRequest asks the host gate to start one piece of work.
type HostRequest struct {
	RunID     string
	ProjectID string
	TaskID    string // "" for run-level validations (baseline, integration, final)
	Kind      WorkKind
	// Binding is the worker binding (start, resume) or the reviewer binding.
	Binding string
	// ProfileID is the validation profile.
	ProfileID string
	// Run is the requesting run's count now.
	Run RunCount
}

// HostDecision is the gate's answer.
type HostDecision struct {
	OK     bool
	Reason string // host_workers, host_validations, host_memory, host_memory_unknown, host_queue
	Detail string
	// Release returns a validation slot; nil for the other kinds.
	Release func()
}

// HostGate admits work against host-wide limits (B17). The daemon's
// managed run service owns one for all projects; nil admits everything.
type HostGate interface {
	Admit(ctx context.Context, req HostRequest) HostDecision
}

// Wait scopes: "host" is a host gate refusal, "run" a ready task the
// scheduler passed over for a limit of its own run.
const (
	WaitScopeHost = "host"
	WaitScopeRun  = "run"
)

// HostWait is a task (or the run, TaskID "") that waits for capacity. It is
// an observation, not a fact (CL-68): the derived state does not change.
type HostWait struct {
	TaskID string    `json:"task_id,omitempty"`
	Kind   WorkKind  `json:"kind"`
	Scope  string    `json:"scope"`
	Reason string    `json:"reason"`
	Detail string    `json:"detail,omitempty"`
	Since  time.Time `json:"since"`
	Seen   time.Time `json:"seen"`
}

// errHostWait ends a transition that the host gate did not admit: no
// progress, no hold. The run is stepped again on its next cycle.
var errHostWait = errors.New("engine: waiting for host capacity")

// waitBook keeps the latest capacity waits of each run.
type waitBook struct {
	mu    sync.Mutex
	waits map[string]map[string]HostWait // run -> key -> wait
}

func waitKey(task string, kind WorkKind, scope string) string {
	return task + "|" + string(kind) + "|" + scope
}

func (b *waitBook) set(run string, w HostWait) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.waits == nil {
		b.waits = map[string]map[string]HostWait{}
	}
	m := b.waits[run]
	if m == nil {
		m = map[string]HostWait{}
		b.waits[run] = m
	}
	k := waitKey(w.TaskID, w.Kind, w.Scope)
	if old, ok := m[k]; ok {
		w.Since = old.Since
	} else {
		w.Since = w.Seen
	}
	m[k] = w
}

// clear removes the waits of task and kind (both scopes).
func (b *waitBook) clear(run, task string, kind WorkKind) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for k, w := range b.waits[run] {
		if w.TaskID == task && w.Kind == kind {
			delete(b.waits[run], k)
		}
	}
}

// replaceStarts sets the worker_start waits of run to ws, keeping the
// start time of waits that continue.
func (b *waitBook) replaceStarts(run string, ws []HostWait) {
	b.mu.Lock()
	old := map[string]HostWait{}
	for k, w := range b.waits[run] {
		if w.Kind == WorkStart {
			old[k] = w
			delete(b.waits[run], k)
		}
	}
	b.mu.Unlock()
	for _, w := range ws {
		if o, ok := old[waitKey(w.TaskID, w.Kind, w.Scope)]; ok {
			b.mu.Lock()
			if b.waits[run] == nil {
				b.waits[run] = map[string]HostWait{}
			}
			w.Since = o.Since
			b.waits[run][waitKey(w.TaskID, w.Kind, w.Scope)] = w
			b.mu.Unlock()
			continue
		}
		b.set(run, w)
	}
}

func (b *waitBook) list(run string) []HostWait {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]HostWait, 0, len(b.waits[run]))
	for _, w := range b.waits[run] {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TaskID != out[j].TaskID {
			return out[i].TaskID < out[j].TaskID
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Scope < out[j].Scope
	})
	return out
}

// HostWaits returns the capacity waits a run had at its latest steps. Only
// the waits that still match the task's derived state are returned: a wait
// of a task that has moved on (held, cancelled, started) is old. The
// projection is the caller's (it reads without the controller lock).
func (c *Controller) HostWaits(runID string, pr fact.Projection) []HostWait {
	var out []HostWait
	for _, w := range c.waits.list(runID) {
		if waitCurrent(w, pr) {
			out = append(out, w)
		}
	}
	return out
}

func waitCurrent(w HostWait, pr fact.Projection) bool {
	if w.TaskID == "" {
		switch pr.Run.Phase {
		case fact.PhaseApplied, fact.PhaseCancelled, fact.PhaseHeld, fact.PhaseRecovering, fact.PhaseDraft, fact.PhaseAwaitingPlanApproval:
			return false
		}
		return true
	}
	tv := pr.Task(w.TaskID)
	if tv == nil {
		return false
	}
	switch w.Kind {
	case WorkStart:
		return tv.State == fact.StateReady
	case WorkResume:
		return tv.State == fact.StateImplementing && tv.RepairPending && tv.Resuming
	case WorkValidation:
		return tv.State == fact.StateValidating
	case WorkReview:
		return tv.State == fact.StateReviewing && !tv.ReviewOK
	}
	return false
}

// CountRun counts what a run's projection holds of the host's worker slots.
func CountRun(pr fact.Projection) RunCount { return runCount(pr, 0) }

// runCount counts the run's slots; extra is starts admitted in this step
// that the projection does not show yet.
func runCount(pr fact.Projection, extra int) RunCount {
	n := RunCount{Active: extra}
	for _, t := range pr.Tasks {
		if sched.Active(t.State) {
			n.Active++
		}
		if t.State == fact.StateImplementing && t.RepairPending && t.Resuming {
			n.ResumesPending++
		}
	}
	return n
}

// admit asks the host gate; a refusal is remembered as the task's wait.
func (c *Controller) admit(ctx context.Context, st *runState, req HostRequest) HostDecision {
	if c.d.Host == nil {
		return HostDecision{OK: true}
	}
	req.RunID = st.runID
	req.ProjectID = st.proj.Run.ProjectID
	d := c.d.Host.Admit(ctx, req)
	if d.OK {
		c.waits.clear(st.runID, req.TaskID, req.Kind)
		return d
	}
	c.waits.set(st.runID, HostWait{TaskID: req.TaskID, Kind: req.Kind, Scope: WaitScopeHost, Reason: d.Reason, Detail: d.Detail, Seen: c.d.Clock()})
	return d
}

// admitValidation admits a validation of profile pid for task ("" for a
// run-level one). The caller must call the returned release.
func (c *Controller) admitValidation(ctx context.Context, st *runState, task, pid string) (func(), error) {
	d := c.admit(ctx, st, HostRequest{TaskID: task, Kind: WorkValidation, ProfileID: pid, Run: runCount(st.proj, 0)})
	if !d.OK {
		return nil, errHostWait
	}
	if d.Release == nil {
		return func() {}, nil
	}
	return d.Release, nil
}
