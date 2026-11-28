package engine

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
)

// Receipt is the stored outcome of a command (draft 15.4 CommandReceipt).
type Receipt struct {
	ID     string          `json:"id"`
	Digest digest.Digest   `json:"digest"`
	Result json.RawMessage `json:"result,omitempty"`
	// Code is the sentinel error code when the command failed.
	Code string `json:"code,omitempty"`
	Msg  string `json:"msg,omitempty"`
}

// ReceiptStore keeps command receipts. AO persists them in SQLite.
type ReceiptStore interface {
	Get(ctx context.Context, id string) (Receipt, bool, error)
	// Put stores a receipt; a different digest under the same ID is
	// ErrReceiptConflict.
	Put(ctx context.Context, r Receipt) error
}

// MemReceipts is an in-memory ReceiptStore.
type MemReceipts struct {
	mu sync.Mutex
	m  map[string]Receipt
}

// NewMemReceipts returns an empty store.
func NewMemReceipts() *MemReceipts { return &MemReceipts{m: map[string]Receipt{}} }

// Get implements ReceiptStore.
func (s *MemReceipts) Get(_ context.Context, id string) (Receipt, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.m[id]
	return r, ok, nil
}

// Put implements ReceiptStore.
func (s *MemReceipts) Put(_ context.Context, r Receipt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.m[r.ID]; ok && cur.Digest != r.Digest {
		return ErrReceiptConflict
	}
	s.m[r.ID] = r
	return nil
}

// errorCodes maps stored codes back to sentinels so that a replayed failed
// command returns an error errors.Is can match.
var errorCodes = map[string]error{
	"stale_precondition": ErrStalePrecondition,
	"not_approvable":     ErrPlanNotApprovable,
	"invalid_state":      ErrInvalidState,
	"budget":             ErrBudget,
	"invalid_command":    ErrInvalidCommand,
}

func codeOf(err error) string {
	for code, s := range errorCodes {
		if errors.Is(err, s) {
			return code
		}
	}
	return "error"
}

// replayError rebuilds the error of a stored failed receipt.
type replayError struct {
	sentinel error
	msg      string
}

func (e *replayError) Error() string { return e.msg }
func (e *replayError) Unwrap() error { return e.sentinel }
