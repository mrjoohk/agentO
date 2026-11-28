package effect_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
)

var ctx = context.Background()

func TestBeginIdempotent(t *testing.T) {
	s := effect.NewMemStore(nil)
	rec := effect.Record{Kind: effect.KindRefUpdate, IdemKey: "k1", RunID: "r1"}
	a, err := s.Begin(ctx, rec)
	if err != nil || a.Status != effect.Intent {
		t.Fatal(err)
	}
	if _, err := s.Begin(ctx, rec); !errors.Is(err, effect.ErrExists) {
		t.Fatalf("intent exists: %v", err)
	}
	if _, err := s.Complete(ctx, a.ID, effect.NotDone, "x"); err != nil {
		t.Fatal(err)
	}
	b, err := s.Begin(ctx, rec)
	if err != nil || b.ID != a.ID || b.Status != effect.Intent {
		t.Fatalf("not_done may be retried: %+v %v", b, err)
	}
	s.Complete(ctx, a.ID, effect.Done, "")
	if c, err := s.Begin(ctx, rec); !errors.Is(err, effect.ErrExists) || c.Status != effect.Done {
		t.Fatalf("done is reported: %+v %v", c, err)
	}
}

func setup(t *testing.T) (*gittest.Repo, effect.Reconciler, string, string) {
	r := gittest.New(t)
	old := r.Head()
	r.Write("x", "x\n")
	nw := r.Commit("second")
	rec := effect.Reconciler{Store: effect.NewMemStore(nil), Probers: map[effect.Kind]effect.Prober{
		effect.KindRefUpdate:       effect.RefProber{Git: r.Runner},
		effect.KindWorkspaceCreate: effect.WorkspaceProber{Git: r.Runner},
	}}
	return r, rec, old, nw
}

func TestReconcileRefNotDone(t *testing.T) {
	r, rc, old, nw := setup(t)
	r.Git("update-ref", "refs/ao/runs/r1/integration", old)
	rc.Store.Begin(ctx, effect.Record{Kind: effect.KindRefUpdate, IdemKey: "k", RunID: "r1", Repo: r.Dir,
		Target: "refs/ao/runs/r1/integration", Old: old, New: nw})
	// crash before the update
	out, err := rc.Reconcile(ctx, "r1")
	if err != nil || len(out) != 1 || out[0].Status != effect.NotDone {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestReconcileRefDone(t *testing.T) {
	r, rc, old, nw := setup(t)
	rec, _ := rc.Store.Begin(ctx, effect.Record{Kind: effect.KindRefUpdate, IdemKey: "k", RunID: "r1", Repo: r.Dir,
		Target: "refs/ao/runs/r1/integration", Old: "", New: nw})
	r.Git("update-ref", "refs/ao/runs/r1/integration", nw) // done, crash before Complete
	out, _ := rc.Reconcile(ctx, "r1")
	if out[0].Status != effect.Done {
		t.Fatalf("%+v", out)
	}
	// A retry with the same key does not run the effect again.
	ran := false
	got, err := rc.Run(ctx, effect.Record{Kind: effect.KindRefUpdate, IdemKey: "k", RunID: "r1"}, func() error { ran = true; return nil })
	if err != nil || ran || got.ID != rec.ID {
		t.Fatalf("done effect re-ran: %v %v", ran, err)
	}
	_ = old
}

func TestReconcileRefUnknown(t *testing.T) {
	r, rc, old, nw := setup(t)
	r.Write("y", "y\n")
	other := r.Commit("other")
	r.Git("update-ref", "refs/ao/runs/r1/integration", other)
	rc.Store.Begin(ctx, effect.Record{Kind: effect.KindRefUpdate, IdemKey: "k", RunID: "r1", Repo: r.Dir,
		Target: "refs/ao/runs/r1/integration", Old: old, New: nw})
	out, _ := rc.Reconcile(ctx, "r1")
	if out[0].Status != effect.Unknown {
		t.Fatalf("%+v", out)
	}
}

func TestRunProbesOnFailure(t *testing.T) {
	r, rc, _, nw := setup(t)
	ref := "refs/ao/runs/r1/x"
	got, err := rc.Run(ctx, effect.Record{Kind: effect.KindRefUpdate, IdemKey: "k2", RunID: "r1", Repo: r.Dir, Target: ref, New: nw},
		func() error { return errors.New("connection lost") })
	if err == nil || got.Status != effect.NotDone {
		t.Fatalf("failed effect: %+v %v", got, err)
	}
	got, err = rc.Run(ctx, effect.Record{Kind: effect.KindRefUpdate, IdemKey: "k2", RunID: "r1", Repo: r.Dir, Target: ref, New: nw},
		func() error { return gitx.UpdateRef(ctx, r.Runner, r.Dir, ref, nw, "") })
	if err != nil || got.Status != effect.Done {
		t.Fatalf("retry: %+v %v", got, err)
	}
}

func TestWorkspaceProber(t *testing.T) {
	r, rc, _, nw := setup(t)
	dir := filepath.Join(t.TempDir(), "ws")
	rec, _ := rc.Store.Begin(ctx, effect.Record{Kind: effect.KindWorkspaceCreate, IdemKey: "w", RunID: "r1", Repo: r.Dir, Target: dir, New: nw})
	out, _ := rc.Reconcile(ctx, "r1")
	if out[0].Status != effect.NotDone {
		t.Fatalf("absent: %+v", out)
	}
	// A retry carries the full intent again; it replaces the old one.
	rc.Store.Begin(ctx, effect.Record{Kind: effect.KindWorkspaceCreate, IdemKey: "w", RunID: "r1", Repo: r.Dir, Target: dir, New: nw})
	if err := gitx.WorktreeAdd(ctx, r.Runner, r.Dir, dir, nw, ""); err != nil {
		t.Fatal(err)
	}
	out, _ = rc.Reconcile(ctx, "r1")
	if out[0].Status != effect.Done || out[0].ID != rec.ID {
		t.Fatalf("created: %+v", out)
	}
	// A session adapter that learns the path only on creation records no
	// target: the reconciler asks for the creation again (same key).
	rc.Store.Begin(ctx, effect.Record{Kind: effect.KindWorkspaceCreate, IdemKey: "w-session", RunID: "r1", Repo: r.Dir, New: nw})
	out, _ = rc.Reconcile(ctx, "r1")
	if len(out) != 1 || out[0].Status != effect.NotDone {
		t.Fatalf("no target: %+v", out)
	}
}

func TestListOrderAndLatestDone(t *testing.T) {
	ctx := context.Background()
	s := effect.NewMemStore(nil)
	a, _ := s.Begin(ctx, effect.Record{Kind: effect.KindRefUpdate, IdemKey: "a", RunID: "r", Target: "refs/x", New: "1"})
	b, _ := s.Begin(ctx, effect.Record{Kind: effect.KindRefUpdate, IdemKey: "b", RunID: "r", Target: "refs/x", New: "2"})
	_, _ = s.Begin(ctx, effect.Record{Kind: effect.KindRefUpdate, IdemKey: "c", RunID: "other", Target: "refs/x", New: "9"})
	s.Complete(ctx, a.ID, effect.NotDone, "")
	s.Complete(ctx, b.ID, effect.Done, "")
	if got := effect.LatestDone(mustList(t, s, "r"), effect.KindRefUpdate)["refs/x"].New; got != "2" {
		t.Fatalf("latest done %q", got)
	}
	// Retrying a not_done effect makes it the newest one for its target.
	if _, err := s.Begin(ctx, effect.Record{Kind: effect.KindRefUpdate, IdemKey: "a", RunID: "r", Target: "refs/x", New: "1"}); err != nil {
		t.Fatal(err)
	}
	s.Complete(ctx, a.ID, effect.Done, "")
	recs := mustList(t, s, "r")
	if len(recs) != 2 || recs[1].ID != a.ID {
		t.Fatalf("order: %+v", recs)
	}
	if got := effect.LatestDone(recs, effect.KindRefUpdate)["refs/x"].New; got != "1" {
		t.Fatalf("latest done after retry %q", got)
	}
	if len(effect.LatestDone(recs, effect.KindApply)) != 0 {
		t.Fatal("kind filter")
	}
}

func mustList(t *testing.T, s *effect.MemStore, run string) []effect.Record {
	t.Helper()
	recs, err := s.List(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

// An effect that a stop cut off is not judged by the one that is stopping:
// its record stays pending, without a verdict, and the next start, with a
// context that lives, probes it and decides.
func TestRunAndReconcileDecideNothingWhileStopping(t *testing.T) {
	r, rc, _, nw := setup(t)
	ref := "refs/ao/runs/r1/x"
	stopping, stop := context.WithCancel(ctx)
	rec := effect.Record{Kind: effect.KindRefUpdate, IdemKey: "k-stop", RunID: "r1", Repo: r.Dir, Target: ref, New: nw}
	got, err := rc.Run(stopping, rec, func() error {
		stop()
		return stopping.Err()
	})
	if !errors.Is(err, context.Canceled) || got.Status == effect.Unknown || got.Status == effect.NotDone || got.Status == effect.Done {
		t.Fatalf("a cut-off effect got a verdict: %+v %v", got, err)
	}
	pending, err := rc.Store.Pending(ctx, "r1")
	if err != nil || len(pending) != 1 || pending[0].IdemKey != "k-stop" {
		t.Fatalf("pending after the stop: %+v %v", pending, err)
	}
	// Reconciling with the stopped context decides nothing either.
	if out, err := rc.Reconcile(stopping, "r1"); !errors.Is(err, context.Canceled) || len(out) != 0 {
		t.Fatalf("reconcile while stopping: %+v %v", out, err)
	}
	if pending, _ := rc.Store.Pending(ctx, "r1"); len(pending) != 1 {
		t.Fatalf("pending after a reconcile that was stopped: %+v", pending)
	}
	// The next start: the ref was not written, so the effect is not done, and it can run.
	out, err := rc.Reconcile(ctx, "r1")
	if err != nil || len(out) != 1 || out[0].Status != effect.NotDone {
		t.Fatalf("reconcile at the next start: %+v %v", out, err)
	}
	got, err = rc.Run(ctx, rec, func() error { return gitx.UpdateRef(ctx, r.Runner, r.Dir, ref, nw, "") })
	if err != nil || got.Status != effect.Done {
		t.Fatalf("the effect after the restart: %+v %v", got, err)
	}
}
