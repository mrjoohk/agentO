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

// Resources a refused request waits for (HostDecision.Resource).
const (
	ResourceWorkerSlots     = "worker_slots"
	ResourceValidationSlots = "validation_slots"
	ResourceMemory          = "memory"
)

// HostDecision is the gate's answer.
type HostDecision struct {
	OK     bool
	Reason string // host_workers, host_validations, host_memory, host_memory_unknown, host_queue
	Detail string
	// Resource is what a refused request waits for: worker slots,
	// validation slots or memory. A refusal for the order of earlier
	// requests (host_queue) names what those wait for. "" when the gate
	// does not say: the run then takes it for any capacity.
	Resource string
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
	TaskID string   `json:"task_id,omitempty"`
	Kind   WorkKind `json:"kind"`
	Scope  string   `json:"scope"`
	Reason string   `json:"reason"`
	Detail string   `json:"detail,omitempty"`
	// Resource is what the wait waits for (ResourceWorkerSlots,
	// ResourceValidationSlots, ResourceMemory), as the host gate said it; a
	// wait behind the run's integration validation waits for what that
	// validation waits for. Empty for a limit of the run's own and when the
	// gate does not say.
	Resource string `json:"resource,omitempty"`
	// Until is when what it waits for is back, if that is known: the reset of
	// a subscription limit (WaitWorkers).
	Until *time.Time `json:"until,omitempty"`
	Since time.Time  `json:"since"`
	Seen  time.Time  `json:"seen"`
}

// ReasonIntegrationFirst is the run-scope wait of a task's resume,
// validation or review while the run's integration validation waits for
// host capacity: the run asks the host for nothing that would take that
// capacity until the validation is admitted, so its own later work does not
// take it first. A validation slot is taken only by validations: while the
// integration waits for one alone, the tasks' resumes and reviews ask the
// host themselves (CL-144).
const ReasonIntegrationFirst = "integration_first"

// ReasonIntegrationPending is the run-scope wait of a ready task's start
// while the run's latest integration is not validated yet: nothing is
// reserved until its result is recorded (Step), whether the validation runs,
// waits for another validation of the run or waits for the host. In the last
// case Resource is what the validation waits for. It takes the place of the
// reason the task had when starts were last looked at (B12 F57).
const ReasonIntegrationPending = "integration_pending"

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

// runWaits is the waits of run, made when missing (b.mu held).
func (b *waitBook) runWaits(run string) map[string]HostWait {
	if b.waits == nil {
		b.waits = map[string]map[string]HostWait{}
	}
	m := b.waits[run]
	if m == nil {
		m = map[string]HostWait{}
		b.waits[run] = m
	}
	return m
}

// set records w. It reports whether the run's waits changed: w is a new
// wait, or the wait's reason or resource changed.
func (b *waitBook) set(run string, w HostWait) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	m := b.runWaits(run)
	k := waitKey(w.TaskID, w.Kind, w.Scope)
	old, ok := m[k]
	if ok {
		w.Since = old.Since
	} else {
		w.Since = w.Seen
	}
	m[k] = w
	return !ok || old.Reason != w.Reason || old.Resource != w.Resource
}

// setOnly records w as the only wait of its task and kind: a wait of the
// other scope (a host refusal from before) is removed. It reports whether
// the run's waits changed.
func (b *waitBook) setOnly(run string, w HostWait) bool {
	b.mu.Lock()
	m := b.runWaits(run)
	removed := false
	for k, o := range m {
		if o.TaskID == w.TaskID && o.Kind == w.Kind && o.Scope != w.Scope {
			delete(m, k)
			removed = true
		}
	}
	b.mu.Unlock()
	return b.set(run, w) || removed
}

// clearReason removes the run's waits of reason. It reports whether there
// was one.
func (b *waitBook) clearReason(run, reason string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	removed := false
	for k, w := range b.waits[run] {
		if w.Reason == reason {
			delete(b.waits[run], k)
			removed = true
		}
	}
	return removed
}

// clearTaskReason removes the wait of task and kind that has reason. It
// reports whether there was one.
func (b *waitBook) clearTaskReason(run, task string, kind WorkKind, reason string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	removed := false
	for k, w := range b.waits[run] {
		if w.TaskID == task && w.Kind == kind && w.Reason == reason {
			delete(b.waits[run], k)
			removed = true
		}
	}
	return removed
}

// clear removes the waits of task and kind (both scopes). It reports
// whether there was one.
func (b *waitBook) clear(run, task string, kind WorkKind) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	removed := false
	for k, w := range b.waits[run] {
		if w.TaskID == task && w.Kind == kind {
			delete(b.waits[run], k)
			removed = true
		}
	}
	return removed
}

// replaceStarts sets the worker_start waits of run to ws, keeping the
// start time of waits that continue. It reports whether the run's waits
// changed: a wait started or ended, or a reason or resource changed.
func (b *waitBook) replaceStarts(run string, ws []HostWait) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	m := b.runWaits(run)
	old := map[string]HostWait{}
	for k, w := range m {
		if w.Kind == WorkStart {
			old[k] = w
			delete(m, k)
		}
	}
	changed := false
	for _, w := range ws {
		k := waitKey(w.TaskID, w.Kind, w.Scope)
		if o, ok := old[k]; ok {
			w.Since = o.Since
			changed = changed || o.Reason != w.Reason || o.Resource != w.Resource || !sameTime(o.Until, w.Until)
			delete(old, k)
		} else if prev, ok := m[k]; ok {
			w.Since = prev.Since
		} else {
			w.Since = w.Seen
			changed = true
		}
		m[k] = w
	}
	return changed || len(old) > 0
}

// behindIntegration are the waits of the run's ready tasks while its latest
// integration is not validated; resource is what that validation waits for
// at the host, "" when the host does not keep it.
func (c *Controller) behindIntegration(st *runState, resource string) []HostWait {
	now := c.d.Clock()
	var ws []HostWait
	for _, tv := range st.proj.Tasks {
		if tv.State == fact.StateReady {
			ws = append(ws, HostWait{TaskID: tv.ID, Kind: WorkStart, Scope: WaitScopeRun, Reason: ReasonIntegrationPending, Resource: resource, Seen: now})
		}
	}
	return ws
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// waitsChanged tells the host that run's waits changed (Deps.WaitsChanged).
func (c *Controller) waitsChanged(run string, changed bool) {
	if changed && c.d.WaitsChanged != nil {
		c.d.WaitsChanged(run)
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
		// A run-level wait is a validation of the run: a baseline, which runs
		// while the plan waits for its approval too (AT37), or the
		// validation of an integration or of the final package.
		switch pr.Run.Phase {
		case fact.PhaseApplied, fact.PhaseCancelled, fact.PhaseHeld, fact.PhaseRecovering, fact.PhaseDraft:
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
// While the run's integration validation waits for the host (in this step),
// a task's request that would take what the validation waits for is not
// asked: it waits behind that validation. A refusal of a run-level request
// is kept for the step (runRefusal).
func (c *Controller) admit(ctx context.Context, st *runState, req HostRequest) HostDecision {
	if c.d.Host == nil {
		return HostDecision{OK: true}
	}
	req.RunID = st.runID
	req.ProjectID = st.proj.Run.ProjectID
	if st.integrationFirst && req.TaskID != "" {
		if !takesNot(st.integrationWaitsFor, req.Kind) {
			d := HostDecision{Reason: ReasonIntegrationFirst, Detail: integrationFirstDetail(st.integrationWaitsFor), Resource: st.integrationWaitsFor}
			c.waitsChanged(st.runID, c.waits.setOnly(st.runID, HostWait{TaskID: req.TaskID, Kind: req.Kind, Scope: WaitScopeRun, Reason: d.Reason, Detail: d.Detail,
				Resource: d.Resource, Seen: c.d.Clock()}))
			return d
		}
		// The request does not take what the validation waits for: it asks
		// the host itself and no longer waits behind the validation.
		c.waitsChanged(st.runID, c.waits.clearTaskReason(st.runID, req.TaskID, req.Kind, ReasonIntegrationFirst))
	}
	d := c.d.Host.Admit(ctx, req)
	if d.OK {
		c.waitsChanged(st.runID, c.waits.clear(st.runID, req.TaskID, req.Kind))
		return d
	}
	if req.TaskID == "" {
		st.runRefusal = d.Resource
	}
	c.waitsChanged(st.runID, c.waits.set(st.runID, HostWait{TaskID: req.TaskID, Kind: req.Kind, Scope: WaitScopeHost, Reason: d.Reason, Detail: d.Detail,
		Resource: d.Resource, Seen: c.d.Clock()}))
	return d
}

// takesNot reports whether work of kind leaves alone the resource the
// integration validation waits for: a validation slot is taken only by
// validations. Memory, and a resource the gate did not name, every kind of
// work may take.
func takesNot(resource string, kind WorkKind) bool {
	return resource == ResourceValidationSlots && kind != WorkValidation
}

// integrationFirstDetail says what the integration validation a task waits
// behind waits for.
func integrationFirstDetail(resource string) string {
	switch resource {
	case ResourceValidationSlots:
		return "the run's integration validation waits for a validation slot and goes first"
	case ResourceMemory:
		return "the run's integration validation waits for memory and goes first"
	}
	return "the run's integration validation waits for host capacity and goes first"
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
