package fact

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Sentinel errors.
var (
	// ErrNotOwner means a module recorded a fact type it does not own.
	ErrNotOwner = errors.New("fact: module does not own this fact type")
	// ErrUnknownType means the fact type is not registered.
	ErrUnknownType = errors.New("fact: unknown fact type")
	// ErrInvalidFact means a required fact field is missing or malformed.
	ErrInvalidFact = errors.New("fact: invalid fact")
)

// Store is the append-only fact ledger. AO persists it in SQLite; MemStore
// is the in-process implementation used by tests and the standalone engine.
type Store interface {
	// Append validates ownership, assigns the next seq and the record time,
	// and stores the fact.
	Append(ctx context.Context, f Fact) (Fact, error)
	// List returns facts of runID (all runs when empty) with seq > after,
	// in seq order.
	List(ctx context.Context, runID string, after int64) ([]Fact, error)
}

// Validate checks the fields Append requires.
func Validate(f Fact) error {
	owner, ok := Owner(f.Type)
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownType, f.Type)
	}
	if f.Module != owner {
		return fmt.Errorf("%w: %s is recorded by %s, not %s", ErrNotOwner, f.Type, owner, f.Module)
	}
	if f.RunID == "" {
		return fmt.Errorf("%w: run id is empty", ErrInvalidFact)
	}
	if len(f.Payload) > 0 && !json.Valid(f.Payload) {
		return fmt.Errorf("%w: payload is not JSON", ErrInvalidFact)
	}
	return nil
}

// MemStore is an in-memory Store.
type MemStore struct {
	mu    sync.Mutex
	facts []Fact
	clock func() time.Time
}

// NewMemStore returns an empty store using clock for record times (UTC).
// A nil clock uses time.Now.
func NewMemStore(clock func() time.Time) *MemStore {
	if clock == nil {
		clock = time.Now
	}
	return &MemStore{clock: clock}
}

// Append implements Store.
func (s *MemStore) Append(_ context.Context, f Fact) (Fact, error) {
	if err := Validate(f); err != nil {
		return Fact{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f.Seq = int64(len(s.facts)) + 1
	f.At = s.clock().UTC()
	if len(f.Payload) == 0 {
		f.Payload = json.RawMessage("{}")
	} else {
		f.Payload = append(json.RawMessage(nil), f.Payload...)
	}
	s.facts = append(s.facts, f)
	return f, nil
}

// List implements Store.
func (s *MemStore) List(_ context.Context, runID string, after int64) ([]Fact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Fact
	for _, f := range s.facts {
		if f.Seq <= after || (runID != "" && f.RunID != runID) {
			continue
		}
		c := f
		c.Payload = append(json.RawMessage(nil), f.Payload...)
		out = append(out, c)
	}
	return out, nil
}
