// Package storetest is the contract every persistent implementation of the
// managed run stores must meet: the fact ledger (fact.Store), effect records
// (effect.Store) and command receipts (engine.ReceiptStore). The in-memory
// stores of this module run it, and so does the AO SQLite adapter (SEAM-08),
// so the engine sees the same behavior whichever store it is given.
package storetest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
)

// Clock is a settable clock for the stores under test.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

// NewClock starts at a fixed instant with nanoseconds, so that a store which
// loses precision or the UTC location fails the contract.
func NewClock() *Clock {
	return &Clock{now: time.Date(2026, 10, 30, 9, 15, 30, 123456789, time.FixedZone("KST", 9*3600))}
}

// Now returns the current instant.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock forward.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// FactOpener returns an empty fact store that records times from clock.
type FactOpener func(t *testing.T, clock func() time.Time) fact.Store

// EffectOpener returns an empty effect store that records times from clock.
type EffectOpener func(t *testing.T, clock func() time.Time) effect.Store

// ReceiptOpener returns an empty receipt store.
type ReceiptOpener func(t *testing.T) engine.ReceiptStore

var ctx = context.Background()

func mustFact(t *testing.T, run string, ty fact.Type, payload string) fact.Fact {
	t.Helper()
	f, err := fact.New(run, ty, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.Payload = json.RawMessage(payload)
	return f
}

// Facts runs the fact ledger contract.
func Facts(t *testing.T, open FactOpener) {
	t.Run("AppendAssignsSeqTimeAndKeepsFields", func(t *testing.T) {
		clock := NewClock()
		s := open(t, clock.Now)
		f := mustFact(t, "run-1", fact.PlanProposed, `{"b": 1,"a":[2, "x"]}`)
		f.TaskID, f.AttemptID, f.Principal, f.Command, f.Cause = "T01", "T01-a1", "owner", "cmd-1", 7
		got, err := s.Append(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		if got.Seq <= 0 {
			t.Fatalf("seq = %d, want > 0", got.Seq)
		}
		if !got.At.Equal(clock.Now()) || got.At.Location() != time.UTC {
			t.Fatalf("at = %v (%v), want %v in UTC", got.At, got.At.Location(), clock.Now())
		}
		list, err := s.List(ctx, "run-1", 0)
		if err != nil || len(list) != 1 {
			t.Fatalf("list = %v, %v", list, err)
		}
		l := list[0]
		if l.Seq != got.Seq || l.RunID != "run-1" || l.Type != fact.PlanProposed || l.Module != fact.ModPlanCheck ||
			l.TaskID != "T01" || l.AttemptID != "T01-a1" || l.Principal != "owner" || l.Command != "cmd-1" || l.Cause != 7 {
			t.Fatalf("listed fact = %+v", l)
		}
		if !l.At.Equal(clock.Now()) || l.At.Location() != time.UTC {
			t.Fatalf("listed at = %v (%v), want %v in UTC", l.At, l.At.Location(), clock.Now())
		}
		// The payload is kept byte for byte: digests are computed over it.
		if string(l.Payload) != `{"b": 1,"a":[2, "x"]}` || string(got.Payload) != string(l.Payload) {
			t.Fatalf("payload = %s / %s", got.Payload, l.Payload)
		}
	})

	t.Run("EmptyPayloadIsEmptyObject", func(t *testing.T) {
		s := open(t, NewClock().Now)
		f := mustFact(t, "run-1", fact.RunCreated, "")
		got, err := s.Append(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		list, _ := s.List(ctx, "", 0)
		if string(got.Payload) != "{}" || len(list) != 1 || string(list[0].Payload) != "{}" {
			t.Fatalf("payload = %q, listed %v", got.Payload, list)
		}
	})

	t.Run("RejectsInvalidAndStoresNothing", func(t *testing.T) {
		s := open(t, NewClock().Now)
		bad := []struct {
			name string
			f    fact.Fact
			want error
		}{
			{"unknown type", fact.Fact{RunID: "r", Type: "NoSuchFact", Module: fact.ModRun}, fact.ErrUnknownType},
			{"wrong owner", fact.Fact{RunID: "r", Type: fact.PlanApproved, Module: fact.ModRun}, fact.ErrNotOwner},
			{"no run", fact.Fact{Type: fact.RunCreated, Module: fact.ModGateway}, fact.ErrInvalidFact},
			{"payload not JSON", fact.Fact{RunID: "r", Type: fact.RunCreated, Module: fact.ModGateway, Payload: json.RawMessage("{")}, fact.ErrInvalidFact},
		}
		for _, b := range bad {
			if _, err := s.Append(ctx, b.f); !errors.Is(err, b.want) {
				t.Errorf("%s: err = %v, want %v", b.name, err, b.want)
			}
		}
		if list, err := s.List(ctx, "", 0); err != nil || len(list) != 0 {
			t.Fatalf("stored after rejected appends: %v, %v", list, err)
		}
	})

	t.Run("ListFiltersByRunAndSeq", func(t *testing.T) {
		clock := NewClock()
		s := open(t, clock.Now)
		var seqs []int64
		for i, run := range []string{"a", "b", "a", "a", "b"} {
			clock.Advance(time.Second)
			got, err := s.Append(ctx, mustFact(t, run, fact.RunCreated, fmt.Sprintf(`{"i":%d}`, i)))
			if err != nil {
				t.Fatal(err)
			}
			if len(seqs) > 0 && got.Seq <= seqs[len(seqs)-1] {
				t.Fatalf("seq %d after %d", got.Seq, seqs[len(seqs)-1])
			}
			seqs = append(seqs, got.Seq)
		}
		all, _ := s.List(ctx, "", 0)
		if len(all) != 5 {
			t.Fatalf("all = %d facts", len(all))
		}
		for i, f := range all {
			if f.Seq != seqs[i] || string(f.Payload) != fmt.Sprintf(`{"i":%d}`, i) {
				t.Fatalf("all[%d] = %+v", i, f)
			}
		}
		a, _ := s.List(ctx, "a", 0)
		if len(a) != 3 || a[0].Seq != seqs[0] || a[1].Seq != seqs[2] || a[2].Seq != seqs[3] {
			t.Fatalf("run a = %+v", a)
		}
		after, _ := s.List(ctx, "a", seqs[2])
		if len(after) != 1 || after[0].Seq != seqs[3] {
			t.Fatalf("run a after %d = %+v", seqs[2], after)
		}
		if none, err := s.List(ctx, "a", seqs[4]); err != nil || len(none) != 0 {
			t.Fatalf("after last = %v, %v", none, err)
		}
		if none, err := s.List(ctx, "c", 0); err != nil || len(none) != 0 {
			t.Fatalf("unknown run = %v, %v", none, err)
		}
	})

	t.Run("ListedPayloadIsACopy", func(t *testing.T) {
		s := open(t, NewClock().Now)
		if _, err := s.Append(ctx, mustFact(t, "r", fact.RunCreated, `{"k":"v"}`)); err != nil {
			t.Fatal(err)
		}
		first, _ := s.List(ctx, "r", 0)
		first[0].Payload[2] = 'X'
		again, _ := s.List(ctx, "r", 0)
		if string(again[0].Payload) != `{"k":"v"}` {
			t.Fatalf("payload changed through a listed copy: %s", again[0].Payload)
		}
	})

	t.Run("ConcurrentAppendsGetDistinctSeqs", func(t *testing.T) {
		s := open(t, NewClock().Now)
		const n = 40
		var wg sync.WaitGroup
		errs := make(chan error, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				if _, err := s.Append(ctx, mustFact(t, fmt.Sprintf("run-%d", i%3), fact.RunCreated, fmt.Sprintf(`{"i":%d}`, i))); err != nil {
					errs <- err
				}
			}(i)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
		all, _ := s.List(ctx, "", 0)
		if len(all) != n {
			t.Fatalf("stored %d of %d", len(all), n)
		}
		seen := map[string]bool{}
		for i, f := range all {
			if i > 0 && f.Seq <= all[i-1].Seq {
				t.Fatalf("list not in seq order at %d", i)
			}
			seen[string(f.Payload)] = true
		}
		if len(seen) != n {
			t.Fatalf("%d distinct payloads, want %d", len(seen), n)
		}
	})
}

func effectRec(key, run, task, target string) effect.Record {
	return effect.Record{Kind: effect.KindRefUpdate, IdemKey: key, RunID: run, TaskID: task, Repo: "/repo",
		Target: target, Old: "a", New: "b", Meta: map[string]string{"m": "1"}}
}

// Effects runs the effect record contract.
func Effects(t *testing.T, open EffectOpener) {
	t.Run("BeginRecordsIntent", func(t *testing.T) {
		clock := NewClock()
		s := open(t, clock.Now)
		if _, err := s.Begin(ctx, effect.Record{Kind: effect.KindApply}); err == nil {
			t.Fatal("begin without an idempotency key succeeded")
		}
		if _, err := s.Begin(ctx, effect.Record{IdemKey: "k"}); err == nil {
			t.Fatal("begin without a kind succeeded")
		}
		got, err := s.Begin(ctx, effectRec("k1", "run-1", "T01", "refs/heads/x"))
		if err != nil {
			t.Fatal(err)
		}
		if got.ID == "" || got.Status != effect.Intent || got.Detail != "" ||
			!got.CreatedAt.Equal(clock.Now()) || !got.UpdatedAt.Equal(clock.Now()) || got.CreatedAt.Location() != time.UTC {
			t.Fatalf("begun = %+v", got)
		}
		read, err := s.Get(ctx, got.ID)
		if err != nil {
			t.Fatal(err)
		}
		if read.Kind != effect.KindRefUpdate || read.IdemKey != "k1" || read.RunID != "run-1" || read.TaskID != "T01" ||
			read.Repo != "/repo" || read.Target != "refs/heads/x" || read.Old != "a" || read.New != "b" ||
			read.Meta["m"] != "1" || len(read.Meta) != 1 || read.Status != effect.Intent ||
			!read.CreatedAt.Equal(clock.Now()) || read.CreatedAt.Location() != time.UTC {
			t.Fatalf("read back = %+v", read)
		}
		explicit := effectRec("k2", "run-1", "", "t2")
		explicit.ID = "eff-explicit"
		if got, err := s.Begin(ctx, explicit); err != nil || got.ID != "eff-explicit" {
			t.Fatalf("explicit id = %+v, %v", got, err)
		}
		other, err := s.Begin(ctx, effectRec("k3", "run-1", "", "t3"))
		if err != nil || other.ID == got.ID || other.ID == "eff-explicit" {
			t.Fatalf("second generated id = %+v, %v", other, err)
		}
		// An explicit ID that another key holds is refused, not overwritten.
		clash := effectRec("k4", "run-1", "", "t4")
		clash.ID = "eff-explicit"
		if _, err := s.Begin(ctx, clash); err == nil {
			t.Fatal("explicit id of another key was accepted")
		}
		if held, err := s.Get(ctx, "eff-explicit"); err != nil || held.IdemKey != "k2" || held.Target != "t2" {
			t.Fatalf("explicit id after the clash = %+v, %v", held, err)
		}
		if _, err := s.Begin(ctx, effectRec("k4", "run-1", "", "t4")); err != nil {
			t.Fatalf("the refused key cannot begin later: %v", err)
		}
	})

	t.Run("GeneratedIDsSkipExplicitOnes", func(t *testing.T) {
		s := open(t, NewClock().Now)
		taken := effectRec("ka", "run-1", "", "ta")
		taken.ID = "eff-000002"
		if _, err := s.Begin(ctx, taken); err != nil {
			t.Fatal(err)
		}
		seen := map[string]string{"eff-000002": "ka"}
		for _, key := range []string{"kb", "kc", "kd"} {
			got, err := s.Begin(ctx, effectRec(key, "run-1", "", "t-"+key))
			if err != nil {
				t.Fatalf("%s: %v", key, err)
			}
			if prev, dup := seen[got.ID]; dup {
				t.Fatalf("%s got id %s already used by %s", key, got.ID, prev)
			}
			seen[got.ID] = key
		}
		for id, key := range seen {
			if r, err := s.Get(ctx, id); err != nil || r.IdemKey != key {
				t.Fatalf("%s = %+v, %v, want key %s", id, r, err, key)
			}
		}
	})

	t.Run("ConcurrentBeginSameKey", func(t *testing.T) {
		s := open(t, NewClock().Now)
		const n = 30
		type res struct {
			id  string
			err error
		}
		out := make(chan res, n)
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r, err := s.Begin(ctx, effectRec("same", "run-1", "", "t"))
				out <- res{r.ID, err}
			}()
		}
		wg.Wait()
		close(out)
		created, ids := 0, map[string]bool{}
		for r := range out {
			switch {
			case r.err == nil:
				created++
			case !errors.Is(r.err, effect.ErrExists):
				t.Fatalf("concurrent begin: %v", r.err)
			}
			ids[r.id] = true
		}
		if created != 1 || len(ids) != 1 {
			t.Fatalf("%d created, ids %v; want one record", created, ids)
		}
		if all, _ := s.List(ctx, ""); len(all) != 1 {
			t.Fatalf("%d records stored", len(all))
		}
	})

	t.Run("BeginExistingKey", func(t *testing.T) {
		clock := NewClock()
		s := open(t, clock.Now)
		first, _ := s.Begin(ctx, effectRec("k", "run-1", "T01", "t"))
		for _, st := range []effect.Status{effect.Intent, effect.Done, effect.Unknown} {
			if st != effect.Intent {
				if _, err := s.Complete(ctx, first.ID, st, "x"); err != nil {
					t.Fatal(err)
				}
			}
			again := effectRec("k", "run-1", "T09", "other")
			got, err := s.Begin(ctx, again)
			if !errors.Is(err, effect.ErrExists) || got.ID != first.ID || got.Status != st || got.Target != "t" {
				t.Fatalf("%s: begin again = %+v, %v", st, got, err)
			}
		}
	})

	t.Run("RetryAfterNotDone", func(t *testing.T) {
		clock := NewClock()
		s := open(t, clock.Now)
		a, _ := s.Begin(ctx, effectRec("ka", "run-1", "T01", "ta"))
		b, _ := s.Begin(ctx, effectRec("kb", "run-1", "T01", "tb"))
		created := clock.Now()
		clock.Advance(time.Minute)
		if _, err := s.Complete(ctx, a.ID, effect.NotDone, "refused"); err != nil {
			t.Fatal(err)
		}
		clock.Advance(time.Minute)
		retry := effectRec("ka", "run-1", "T02", "ta2")
		retry.Old, retry.New, retry.Meta, retry.Repo = "c", "d", nil, ""
		got, err := s.Begin(ctx, retry)
		if err != nil {
			t.Fatal(err)
		}
		if got.Kind != effect.KindRefUpdate || got.RunID != "run-1" || got.IdemKey != "ka" || got.UpdatedAt.Location() != time.UTC {
			t.Fatalf("retry changed identity or location: %+v", got)
		}
		if got.ID != a.ID || got.Status != effect.Intent || got.Detail != "" || got.TaskID != "T02" ||
			got.Target != "ta2" || got.Old != "c" || got.New != "d" || len(got.Meta) != 0 || got.Repo != "" ||
			!got.CreatedAt.Equal(created) || !got.UpdatedAt.Equal(clock.Now()) {
			t.Fatalf("retried = %+v", got)
		}
		read, _ := s.Get(ctx, a.ID)
		if read.Target != "ta2" || read.Status != effect.Intent || len(read.Meta) != 0 || !read.CreatedAt.Equal(created) ||
			read.Kind != effect.KindRefUpdate || read.RunID != "run-1" || read.IdemKey != "ka" {
			t.Fatalf("retried, read back = %+v", read)
		}
		// A retry is the newest attempt at its target: it moves to the end.
		list, _ := s.List(ctx, "run-1")
		if len(list) != 2 || list[0].ID != b.ID || list[1].ID != a.ID {
			t.Fatalf("list after retry = %v", ids(list))
		}
	})

	t.Run("CompleteAndGet", func(t *testing.T) {
		clock := NewClock()
		s := open(t, clock.Now)
		a, _ := s.Begin(ctx, effectRec("k", "run-1", "", "t"))
		clock.Advance(time.Second)
		got, err := s.Complete(ctx, a.ID, effect.Done, "moved")
		if err != nil || got.Status != effect.Done || got.Detail != "moved" || !got.UpdatedAt.Equal(clock.Now()) || !got.CreatedAt.Equal(a.CreatedAt) ||
			got.UpdatedAt.Location() != time.UTC || got.CreatedAt.Location() != time.UTC {
			t.Fatalf("complete = %+v, %v", got, err)
		}
		read, _ := s.Get(ctx, a.ID)
		if read.Status != effect.Done || read.Detail != "moved" || !read.UpdatedAt.Equal(clock.Now()) {
			t.Fatalf("read back = %+v", read)
		}
		if _, err := s.Complete(ctx, "eff-missing", effect.Done, ""); !errors.Is(err, effect.ErrNotFound) {
			t.Fatalf("complete missing: %v", err)
		}
		if _, err := s.Get(ctx, "eff-missing"); !errors.Is(err, effect.ErrNotFound) {
			t.Fatalf("get missing: %v", err)
		}
	})

	t.Run("PendingAndList", func(t *testing.T) {
		s := open(t, NewClock().Now)
		var recs []effect.Record
		// Explicit IDs whose order differs from the creation order, so that
		// ID order (Pending) and begin order (List) can be told apart.
		for i, run := range []string{"r1", "r2", "r1", "r1"} {
			rec := effectRec(fmt.Sprintf("k%d", i), run, "", fmt.Sprintf("t%d", i))
			rec.ID = []string{"eff-d", "eff-c", "eff-b", "eff-a"}[i]
			rec, err := s.Begin(ctx, rec)
			if err != nil {
				t.Fatal(err)
			}
			recs = append(recs, rec)
		}
		if _, err := s.Complete(ctx, recs[2].ID, effect.Done, ""); err != nil {
			t.Fatal(err)
		}
		p1, _ := s.Pending(ctx, "r1")
		if len(p1) != 2 || p1[0].ID != minID(recs[0].ID, recs[3].ID) || p1[1].ID != maxID(recs[0].ID, recs[3].ID) {
			t.Fatalf("pending r1 = %v", ids(p1))
		}
		all, _ := s.Pending(ctx, "")
		if len(all) != 3 {
			t.Fatalf("pending all = %v", ids(all))
		}
		for i := 1; i < len(all); i++ {
			if all[i-1].ID >= all[i].ID {
				t.Fatalf("pending not in ID order: %v", ids(all))
			}
		}
		l1, _ := s.List(ctx, "r1")
		if len(l1) != 3 || l1[0].ID != recs[0].ID || l1[1].ID != recs[2].ID || l1[2].ID != recs[3].ID {
			t.Fatalf("list r1 = %v", ids(l1))
		}
		la, _ := s.List(ctx, "")
		if len(la) != 4 || la[1].ID != recs[1].ID {
			t.Fatalf("list all = %v", ids(la))
		}
		for _, r := range append(append([]effect.Record{}, all...), la...) {
			if r.CreatedAt.Location() != time.UTC || r.UpdatedAt.Location() != time.UTC {
				t.Fatalf("%s times not in UTC: %v %v", r.ID, r.CreatedAt, r.UpdatedAt)
			}
		}
		done := effect.LatestDone(l1, effect.KindRefUpdate)
		if len(done) != 1 || done["t2"].ID != recs[2].ID {
			t.Fatalf("latest done = %v", done)
		}
		if none, err := s.Pending(ctx, "r3"); err != nil || len(none) != 0 {
			t.Fatalf("pending r3 = %v, %v", none, err)
		}
	})
}

func ids(recs []effect.Record) []string {
	out := make([]string, len(recs))
	for i, r := range recs {
		out[i] = r.ID
	}
	return out
}

func minID(a, b string) string {
	if a < b {
		return a
	}
	return b
}

func maxID(a, b string) string {
	if a > b {
		return a
	}
	return b
}

// Receipts runs the command receipt contract.
func Receipts(t *testing.T, open ReceiptOpener) {
	t.Run("GetMissing", func(t *testing.T) {
		s := open(t)
		if _, ok, err := s.Get(ctx, "cmd-x"); ok || err != nil {
			t.Fatalf("missing receipt: ok=%v err=%v", ok, err)
		}
	})

	t.Run("PutAndGet", func(t *testing.T) {
		s := open(t)
		d := digest.OfBytes([]byte("cmd-1 body"))
		r := engine.Receipt{ID: "cmd-1", Digest: d, Result: json.RawMessage(`{"run_id": "r1"}`)}
		if err := s.Put(ctx, r); err != nil {
			t.Fatal(err)
		}
		got, ok, err := s.Get(ctx, "cmd-1")
		if err != nil || !ok || got.ID != "cmd-1" || got.Digest != d || !bytes.Equal(got.Result, r.Result) || got.Code != "" || got.Msg != "" {
			t.Fatalf("get = %+v, %v, %v", got, ok, err)
		}
		failed := engine.Receipt{ID: "cmd-2", Digest: digest.OfBytes([]byte("cmd-2")), Code: "stale_precondition", Msg: "plan digest changed"}
		if err := s.Put(ctx, failed); err != nil {
			t.Fatal(err)
		}
		got, ok, _ = s.Get(ctx, "cmd-2")
		if !ok || len(got.Result) != 0 || got.Code != failed.Code || got.Msg != failed.Msg {
			t.Fatalf("failed receipt = %+v", got)
		}
	})

	t.Run("SameDigestReplacesDifferentDigestConflicts", func(t *testing.T) {
		s := open(t)
		d := digest.OfBytes([]byte("same"))
		if err := s.Put(ctx, engine.Receipt{ID: "cmd", Digest: d, Code: "error", Msg: "store failed"}); err != nil {
			t.Fatal(err)
		}
		if err := s.Put(ctx, engine.Receipt{ID: "cmd", Digest: d, Result: json.RawMessage(`{"ok":true}`)}); err != nil {
			t.Fatalf("same digest: %v", err)
		}
		got, _, _ := s.Get(ctx, "cmd")
		if string(got.Result) != `{"ok":true}` || got.Code != "" || got.Msg != "" {
			t.Fatalf("after replace = %+v", got)
		}
		err := s.Put(ctx, engine.Receipt{ID: "cmd", Digest: digest.OfBytes([]byte("other"))})
		if !errors.Is(err, engine.ErrReceiptConflict) {
			t.Fatalf("different digest: %v", err)
		}
		got, _, _ = s.Get(ctx, "cmd")
		if got.Digest != d || string(got.Result) != `{"ok":true}` {
			t.Fatalf("conflict changed the receipt: %+v", got)
		}
	})
}
