package storetest_test

import (
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/storetest"
)

// The in-memory stores meet the same contract as the AO SQLite adapter.
func TestMemStoresMeetContract(t *testing.T) {
	t.Run("Facts", func(t *testing.T) {
		storetest.Facts(t, func(_ *testing.T, clock func() time.Time) fact.Store { return fact.NewMemStore(clock) })
	})
	t.Run("Effects", func(t *testing.T) {
		storetest.Effects(t, func(_ *testing.T, clock func() time.Time) effect.Store { return effect.NewMemStore(clock) })
	})
	t.Run("Receipts", func(t *testing.T) {
		storetest.Receipts(t, func(*testing.T) engine.ReceiptStore { return engine.NewMemReceipts() })
	})
}

// A managed run goes from plan to applied change on the in-memory stores,
// across a controller restart; the AO SQLite stores run the same scenario.
func TestMemStoresRunEngine(t *testing.T) {
	storetest.Engine(t, func(_ *testing.T, clock func() time.Time) storetest.Stores {
		return storetest.Stores{Facts: fact.NewMemStore(clock), Effects: effect.NewMemStore(clock), Receipts: engine.NewMemReceipts()}
	})
}
