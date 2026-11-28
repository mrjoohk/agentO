// Package effect records side effects outside the database (git ref
// updates, work tree creation, worker start, final apply) as intent-then-
// result, and reconciles intents left behind by a crash (draft 13.2,
// REQ-013).
//
// The protocol: Begin records the intent, the caller performs the effect,
// Complete records done or not_done. After a restart, Reconciler probes
// every effect still in "intent" and decides done, not_done or unknown. An
// unknown effect is never re-run automatically.
package effect

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Status of an effect.
type Status string

// Statuses.
const (
	Intent  Status = "intent"
	Done    Status = "done"
	NotDone Status = "not_done"
	Unknown Status = "unknown"
)

// Kind of an effect.
type Kind string

// Kinds.
const (
	KindRefUpdate       Kind = "ref_update"
	KindWorkspaceCreate Kind = "workspace_create"
	KindWorkerStart     Kind = "worker_start"
	KindApply           Kind = "apply"
)

// Record is one effect.
type Record struct {
	ID      string `json:"id"`
	Kind    Kind   `json:"kind"`
	IdemKey string `json:"idem_key"`
	RunID   string `json:"run_id"`
	TaskID  string `json:"task_id,omitempty"`
	// Repo is the repository (or work tree) the effect acts on.
	Repo string `json:"repo,omitempty"`
	// Target is what changes: a ref name, a work tree path, a session.
	Target string `json:"target"`
	// Old is the expected value before (empty: absent); New the value after.
	Old       string            `json:"old,omitempty"`
	New       string            `json:"new,omitempty"`
	Meta      map[string]string `json:"meta,omitempty"`
	Status    Status            `json:"status"`
	Detail    string            `json:"detail,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// Sentinel errors.
var (
	// ErrExists is returned by Begin when the idempotency key is already
	// done, in intent or unknown; the existing record is returned with it.
	ErrExists = errors.New("effect: effect with this idempotency key exists")
	// ErrNotFound means no effect has the ID.
	ErrNotFound = errors.New("effect: not found")
	// ErrNotDone is wrapped by an effect function that failed before it
	// changed anything (a refused precondition). Run then records not_done
	// without probing, so the same key can be retried later.
	ErrNotDone = errors.New("effect: failed before any change")
)

// Store keeps effect records. AO persists them in SQLite.
type Store interface {
	// Begin records an intent. If the key exists and is not_done, the record
	// is reset to intent (a retry). Otherwise the existing record is returned
	// with ErrExists.
	Begin(ctx context.Context, rec Record) (Record, error)
	// Complete sets the final status.
	Complete(ctx context.Context, id string, st Status, detail string) (Record, error)
	// Pending lists records in intent for a run (all runs when empty).
	Pending(ctx context.Context, runID string) ([]Record, error)
	// Get returns a record by ID.
	Get(ctx context.Context, id string) (Record, error)
	// List returns every record of a run in the order it was last begun.
	List(ctx context.Context, runID string) ([]Record, error)
}

// MemStore is an in-memory Store.
type MemStore struct {
	mu    sync.Mutex
	recs  map[string]*Record
	byKey map[string]string
	order []string
	seq   int
	clock func() time.Time
}

// NewMemStore returns an empty store; nil clock uses time.Now.
func NewMemStore(clock func() time.Time) *MemStore {
	if clock == nil {
		clock = time.Now
	}
	return &MemStore{recs: map[string]*Record{}, byKey: map[string]string{}, clock: clock}
}

// Begin implements Store.
func (s *MemStore) Begin(_ context.Context, rec Record) (Record, error) {
	if rec.IdemKey == "" || rec.Kind == "" {
		return Record{}, fmt.Errorf("effect: kind and idempotency key are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock().UTC()
	if id, ok := s.byKey[rec.IdemKey]; ok {
		cur := s.recs[id]
		if cur.Status == NotDone {
			// A retry: the new intent replaces what the old one expected.
			cur.TaskID, cur.Repo, cur.Target, cur.Old, cur.New, cur.Meta = rec.TaskID, rec.Repo, rec.Target, rec.Old, rec.New, rec.Meta
			cur.Status, cur.Detail, cur.UpdatedAt = Intent, "", now
			// A retry is the newest attempt at its target.
			for i, x := range s.order {
				if x == id {
					s.order = append(append(s.order[:i:i], s.order[i+1:]...), id)
					break
				}
			}
			return *cur, nil
		}
		return *cur, ErrExists
	}
	s.seq++
	if rec.ID == "" {
		// Skip a number an explicit ID already took.
		for rec.ID = fmt.Sprintf("eff-%06d", s.seq); s.recs[rec.ID] != nil; rec.ID = fmt.Sprintf("eff-%06d", s.seq) {
			s.seq++
		}
	} else if s.recs[rec.ID] != nil {
		s.seq--
		return Record{}, fmt.Errorf("effect: id %s is taken by another idempotency key", rec.ID)
	}
	rec.Status, rec.CreatedAt, rec.UpdatedAt = Intent, now, now
	c := rec
	s.recs[rec.ID] = &c
	s.byKey[rec.IdemKey] = rec.ID
	s.order = append(s.order, rec.ID)
	return rec, nil
}

// Complete implements Store.
func (s *MemStore) Complete(_ context.Context, id string, st Status, detail string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.recs[id]
	if !ok {
		return Record{}, ErrNotFound
	}
	cur.Status, cur.Detail, cur.UpdatedAt = st, detail, s.clock().UTC()
	return *cur, nil
}

// Pending implements Store.
func (s *MemStore) Pending(_ context.Context, runID string) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Record
	for _, r := range s.recs {
		if r.Status == Intent && (runID == "" || r.RunID == runID) {
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Get implements Store.
func (s *MemStore) Get(_ context.Context, id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.recs[id]
	if !ok {
		return Record{}, ErrNotFound
	}
	return *r, nil
}

// List implements Store.
func (s *MemStore) List(_ context.Context, runID string) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Record
	for _, id := range s.order {
		if r := s.recs[id]; runID == "" || r.RunID == runID {
			out = append(out, *r)
		}
	}
	return out, nil
}

// LatestDone returns, per target, the newest done effect of kind k in recs
// (List order). A done effect whose fact was not recorded yet (a crash
// between Complete and the fact) is the newest one for its target.
func LatestDone(recs []Record, k Kind) map[string]Record {
	out := map[string]Record{}
	for _, r := range recs {
		if r.Kind == k && r.Status == Done {
			out[r.Target] = r
		}
	}
	return out
}

// Prober decides whether an effect happened.
type Prober interface {
	Probe(ctx context.Context, rec Record) (Status, string, error)
}

// ProberFunc adapts a function to Prober.
type ProberFunc func(ctx context.Context, rec Record) (Status, string, error)

// Probe implements Prober.
func (f ProberFunc) Probe(ctx context.Context, rec Record) (Status, string, error) {
	return f(ctx, rec)
}

// Outcome is one reconciler verdict.
type Outcome struct {
	ID     string `json:"id"`
	Kind   Kind   `json:"kind"`
	TaskID string `json:"task_id,omitempty"`
	Status Status `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// Reconciler resolves effects left in intent.
type Reconciler struct {
	Store   Store
	Probers map[Kind]Prober
}

// Reconcile probes every pending effect of the run and records the verdict.
// A missing prober or a probe error yields unknown.
func (r Reconciler) Reconcile(ctx context.Context, runID string) ([]Outcome, error) {
	pending, err := r.Store.Pending(ctx, runID)
	if err != nil {
		return nil, err
	}
	var out []Outcome
	for _, rec := range pending {
		st, detail := r.probe(ctx, rec)
		if ctx.Err() != nil {
			// The caller is going away: a probe that was cut off is not a
			// verdict. The record stays pending for the next start.
			return out, ctx.Err()
		}
		if _, err := r.Store.Complete(ctx, rec.ID, st, detail); err != nil {
			return out, err
		}
		out = append(out, Outcome{ID: rec.ID, Kind: rec.Kind, TaskID: rec.TaskID, Status: st, Detail: detail})
	}
	return out, nil
}

// Probe decides one record without storing the verdict.
func (r Reconciler) probe(ctx context.Context, rec Record) (Status, string) {
	p := r.Probers[rec.Kind]
	if p == nil {
		return Unknown, "no prober for " + string(rec.Kind)
	}
	st, detail, err := p.Probe(ctx, rec)
	if err != nil {
		return Unknown, err.Error()
	}
	return st, detail
}

// Run executes one effect with the protocol: Begin, fn, Complete. When fn
// fails, the effect is probed to decide between not_done and unknown,
// unless the error wraps ErrNotDone. When
// the key is already done, fn is not called and the done record is
// returned. The returned status tells the caller what happened.
func (r Reconciler) Run(ctx context.Context, rec Record, fn func() error) (Record, error) {
	cur, err := r.Store.Begin(ctx, rec)
	if errors.Is(err, ErrExists) {
		if cur.Status == Done {
			return cur, nil
		}
		return cur, fmt.Errorf("effect %s is %s: %w", cur.IdemKey, cur.Status, err)
	}
	if err != nil {
		return cur, err
	}
	if ferr := fn(); ferr != nil {
		if errors.Is(ferr, ErrNotDone) {
			done, cerr := r.Store.Complete(ctx, cur.ID, NotDone, ferr.Error())
			if cerr != nil {
				return done, cerr
			}
			return done, ferr
		}
		if ctx.Err() != nil {
			// The caller is going away (the daemon stops) and cut fn off.
			// Nothing is decided now: the record stays started, and
			// Reconcile probes it at the next start, with a context that
			// lives.
			return cur, ferr
		}
		st, detail := r.probe(ctx, cur)
		if st == Done {
			detail = "reported failure but probe found it done: " + ferr.Error()
		} else {
			detail = ferr.Error() + "; probe: " + detail
		}
		done, cerr := r.Store.Complete(ctx, cur.ID, st, detail)
		if cerr != nil {
			return done, cerr
		}
		if st == Done {
			return done, nil
		}
		return done, ferr
	}
	return r.Store.Complete(ctx, cur.ID, Done, "")
}
