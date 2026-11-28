package engine_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
)

// lossyReceipts loses the next Put: the fact of the command is in the
// ledger, its receipt is not (the daemon stopped in between, or the store
// failed).
type lossyReceipts struct {
	engine.ReceiptStore
	mu   sync.Mutex
	lose int
	puts int
}

var errReceiptLost = errors.New("receipt store unavailable")

func (l *lossyReceipts) Put(ctx context.Context, r engine.Receipt) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.lose > 0 {
		l.lose--
		return errReceiptLost
	}
	l.puts++
	return l.ReceiptStore.Put(ctx, r)
}

// A command whose fact was recorded and whose receipt was lost is the same
// command when the client sends it again: it succeeded, with that fact. It
// is not refused for the state it made itself ("plan already approved"),
// nothing is recorded twice, and from then on it replays from its receipt.
func TestCommandWithALostReceiptSucceedsWhenSentAgain(t *testing.T) {
	w := newWorld(t, 0, nil)
	lossy := &lossyReceipts{ReceiptStore: w.receipts}
	w.receiptStore = lossy
	w.c = w.controller(w.repo.Runner)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run, pr := w.create(w.plan(task("T01", "add", "src/t01.txt")))
	cmd := approveCmd("approve-once", run, pr.Run)

	lossy.lose = 1
	if _, err := w.c.ApprovePlan(ctx, "owner", cmd); !errors.Is(err, errReceiptLost) {
		t.Fatalf("first attempt: %v", err)
	}
	approved := w.factsOf(run, fact.PlanApproved)
	if len(approved) != 1 {
		t.Fatalf("the fact of the first attempt: %d", len(approved))
	}
	// Sent again with the same ID.
	f, err := w.c.ApprovePlan(ctx, "owner", cmd)
	if err != nil || f.Seq != approved[0].Seq || f.Type != fact.PlanApproved {
		t.Fatalf("second attempt: %v, fact %+v", err, f)
	}
	if n := len(w.factsOf(run, fact.PlanApproved)); n != 1 || lossy.puts != 1 {
		t.Fatalf("after the second attempt: %d approvals, %d receipts", n, lossy.puts)
	}
	// A third time: from the receipt.
	if f3, err := w.c.ApprovePlan(ctx, "owner", cmd); err != nil || f3.Seq != f.Seq || lossy.puts != 1 {
		t.Fatalf("third attempt: %v %+v, receipts %d", err, f3, lossy.puts)
	}
	// Another command that finds the plan approved is still refused: it did not approve it.
	other := approveCmd("approve-other", run, pr.Run)
	if _, err := w.c.ApprovePlan(ctx, "owner", other); !errors.Is(err, engine.ErrInvalidState) {
		t.Fatalf("another command: %v", err)
	}

	// The same for the apply approval and the cancel of another run.
	pr = w.settle(run)
	apply := engine.ApproveApplyCmd{ID: "apply-once", RunID: run, PackageDigest: pr.Run.FinalPackage.Digest, ExpectedTargetSHA: pr.Run.FinalPackage.ExpectedTargetSHA}
	lossy.lose = 1
	if _, err := w.c.ApproveApply(ctx, "owner", apply); !errors.Is(err, errReceiptLost) {
		t.Fatalf("apply approval, first attempt: %v", err)
	}
	if pr = w.settle(run); !pr.Run.Applied {
		t.Fatalf("the approval that was recorded did not apply: %s", pr.Run.Phase)
	}
	// The run is applied by now; the command is still the one that approved it.
	if f, err := w.c.ApproveApply(ctx, "owner", apply); err != nil || f.Type != fact.ApplyApproved || len(w.factsOf(run, fact.ApplyApproved)) != 1 {
		t.Fatalf("apply approval sent again: %v %+v", err, f)
	}
}

// A command that was refused and recorded nothing stays refused, lost
// receipt or not: there is no fact of it to stand on.
func TestRefusedCommandWithALostReceiptStaysRefused(t *testing.T) {
	w := newWorld(t, 0, nil)
	lossy := &lossyReceipts{ReceiptStore: w.receipts}
	w.receiptStore = lossy
	w.c = w.controller(w.repo.Runner)
	run, pr := w.create(w.plan(task("T01", "add", "src/t01.txt")))
	stale := approveCmd("approve-stale", run, pr.Run)
	stale.RequestRevision = 7
	lossy.lose = 1
	if _, err := w.c.ApprovePlan(ctx, "owner", stale); !errors.Is(err, errReceiptLost) {
		t.Fatalf("first attempt: %v", err)
	}
	if _, err := w.c.ApprovePlan(ctx, "owner", stale); !errors.Is(err, engine.ErrStalePrecondition) || len(w.factsOf(run, fact.PlanApproved)) != 0 {
		t.Fatalf("second attempt: %v", err)
	}
}
