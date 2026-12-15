package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// heldReviewer is a reviewer that does not answer until the test lets it
// (open) or until its context ends; then it answers as the fake reviewer.
// It counts the reviews that started and those that were stopped.
type heldReviewer struct {
	fake    *fakeReviewer
	release chan struct{}
	once    sync.Once
	mu      sync.Mutex
	starts  int
	stops   int
}

func newHeldReviewer(fake *fakeReviewer) *heldReviewer {
	return &heldReviewer{fake: fake, release: make(chan struct{})}
}

func (h *heldReviewer) Review(ctx context.Context, req engine.ReviewRequest) (review.Result, error) {
	h.mu.Lock()
	h.starts++
	h.mu.Unlock()
	select {
	case <-h.release:
		return h.fake.Review(ctx, req)
	case <-ctx.Done():
		h.mu.Lock()
		h.stops++
		h.mu.Unlock()
		return review.Result{}, ctx.Err()
	}
}

func (h *heldReviewer) open() { h.once.Do(func() { close(h.release) }) }

func (h *heldReviewer) started() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.starts
}

func (h *heldReviewer) stopped() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stops
}

// reviewWorld is a world whose reviews run in the background, with a
// reviewer that answers when the test lets it.
func reviewWorld(t *testing.T) (*world, *heldReviewer) {
	t.Helper()
	w := newWorld(t, 0, nil)
	h := newHeldReviewer(w.reviewer)
	w.asyncReviews, w.reviewerPort = true, h
	w.c = w.controller(w.repo.Runner)
	return w, h
}

// reviewTrees is the number of review work trees on disk.
func (w *world) reviewTrees() int {
	es, _ := os.ReadDir(filepath.Join(w.dataDir, "review"))
	return len(es)
}

// With reviews in the background a step does not wait for the reviewer: it
// ends, the controller takes other steps while the review runs, and a later
// step checks and records what the reviewer returned. The review's work tree
// lives as long as the review.
func TestAsyncReviewLeavesTheControllerFree(t *testing.T) {
	w, h := reviewWorld(t)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "3+3=6\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))

	var pr fact.Projection
	eventually(t, "the review starts", func() bool {
		pr = w.steps(run)
		return h.started() == 1
	})
	if tv := pr.Task("T01"); tv == nil || tv.State != fact.StateReviewing || !w.c.ChecksRunning(run) {
		t.Fatalf("task %+v, running %v", tv, w.c.ChecksRunning(run))
	}
	if acts := w.c.Activities(run); len(acts) != 1 || acts[0].Kind != engine.ActivityReview || acts[0].TaskID != "T01" || acts[0].Started.IsZero() {
		t.Fatalf("activities while the review runs: %+v", acts)
	}
	// More steps while the reviewer works: none waits, none records.
	for i := 0; i < 3; i++ {
		w.steps(run)
	}
	if n, trees := len(w.factsOf(run, fact.ReviewCompleted)), w.reviewTrees(); n != 0 || trees != 1 {
		t.Fatalf("while the review runs: %d reviews recorded, %d review work trees", n, trees)
	}

	h.open()
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.ReviewCompleted)) != 1 || h.started() != 1 {
		t.Fatalf("run %s %s, reviews recorded %d, reviews started %d", pr.Run.Phase, pr.Run.WaitReason,
			len(w.factsOf(run, fact.ReviewCompleted)), h.started())
	}
	if w.c.ChecksRunning(run) || w.reviewTrees() != 0 || len(w.c.Activities(run)) != 0 {
		t.Fatalf("after the run settled: running %v, review work trees %d, activities %+v", w.c.ChecksRunning(run), w.reviewTrees(), w.c.Activities(run))
	}
}

// A run has one review running at a time: while the first task's reviewer
// works, the second task moves on up to its own review, which starts only
// when the first one has ended.
func TestAsyncReviewsOneAtATimeInARun(t *testing.T) {
	w, h := reviewWorld(t)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "3+3=6\n"}))
	w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "4+4=8\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt"), task("T02", "add", "src/t02.txt")))

	eventually(t, "both tasks wait for their review", func() bool {
		pr := w.steps(run)
		t1, t2 := pr.Task("T01"), pr.Task("T02")
		return t1 != nil && t2 != nil && t1.State == fact.StateReviewing && t2.State == fact.StateReviewing
	})
	for i := 0; i < 5; i++ {
		w.steps(run)
		time.Sleep(20 * time.Millisecond)
	}
	if h.started() != 1 || w.reviewTrees() != 1 {
		t.Fatalf("reviews started %d, review work trees %d (want one review at a time)", h.started(), w.reviewTrees())
	}

	h.open()
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.ReviewCompleted)) != 2 || h.started() != 2 || w.reviewTrees() != 0 {
		t.Fatalf("run %s %s, reviews recorded %d, started %d, work trees %d", pr.Run.Phase, pr.Run.WaitReason,
			len(w.factsOf(run, fact.ReviewCompleted)), h.started(), w.reviewTrees())
	}
}

// The review of a run that is cancelled is stopped at once: the reviewer's
// context ends, nothing is recorded and its work tree is removed.
func TestAsyncReviewOfACancelledRunIsStopped(t *testing.T) {
	w, h := reviewWorld(t)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "3+3=6\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	eventually(t, "the review starts", func() bool {
		w.steps(run)
		return h.started() == 1
	})

	within(t, "the cancel", func() {
		if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "cancel", RunID: run, Reason: "not needed"}); err != nil {
			t.Errorf("cancel: %v", err)
		}
	})
	wctx, stop := context.WithTimeout(ctx, 60*time.Second)
	defer stop()
	if err := w.c.WaitChecks(wctx, run); err != nil {
		t.Fatalf("the review of the cancelled run was not stopped: %v", err)
	}
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseCancelled || len(w.factsOf(run, fact.ReviewCompleted)) != 0 || h.stopped() != 1 || w.c.ChecksRunning(run) {
		t.Fatalf("run %s, reviews recorded %d, reviews stopped %d, running %v", pr.Run.Phase,
			len(w.factsOf(run, fact.ReviewCompleted)), h.stopped(), w.c.ChecksRunning(run))
	}
	if w.reviewTrees() != 0 {
		t.Fatalf("review work trees left: %d", w.reviewTrees())
	}
}

// When the host stops (the context of its steps ends), the review is stopped
// with it. A stopped review is no review of any kind: nothing is recorded,
// its work tree goes, and the review runs again after the next start.
func TestAsyncReviewStoppedWithTheHostRunsAgain(t *testing.T) {
	w, h := reviewWorld(t)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "3+3=6\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	hctx, stopHost := context.WithCancel(ctx)
	eventually(t, "the review starts", func() bool {
		within(t, "the step", func() {
			if _, err := w.c.RunUntilQuiescent(hctx, run, 50); err != nil {
				t.Errorf("run: %v", err)
			}
		})
		return h.started() == 1
	})

	stopHost()
	dctx, stop := context.WithTimeout(ctx, 60*time.Second)
	defer stop()
	if err := w.c.Drain(dctx); err != nil {
		t.Fatalf("the review was not stopped with the host: %v", err)
	}
	if n := len(w.factsOf(run, fact.ReviewCompleted)) + len(w.factsOf(run, fact.HoldRaised)); n != 0 || h.stopped() != 1 || w.reviewTrees() != 0 {
		t.Fatalf("a stopped review left %d facts, reviews stopped %d, work trees %d", n, h.stopped(), w.reviewTrees())
	}

	h.open()
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.ReviewCompleted)) != 1 || h.started() != 2 {
		t.Fatalf("after the next start: %s %s, reviews recorded %d, started %d", pr.Run.Phase, pr.Run.WaitReason,
			len(w.factsOf(run, fact.ReviewCompleted)), h.started())
	}
}

// A review that had ended when the host stopped, and whose result no step
// took, can give no verdict any more: Drain forgets it with its work tree,
// and the next start reviews again.
func TestAsyncReviewEndedBeforeTheStopIsForgotten(t *testing.T) {
	w, h := reviewWorld(t)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "3+3=6\n"}))
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	hctx, stopHost := context.WithCancel(ctx)
	eventually(t, "the review starts", func() bool {
		within(t, "the step", func() {
			if _, err := w.c.RunUntilQuiescent(hctx, run, 50); err != nil {
				t.Errorf("run: %v", err)
			}
		})
		return h.started() == 1
	})
	h.open()
	if err := w.c.WaitChecks(ctx, run); err != nil {
		t.Fatal(err)
	}
	if w.reviewTrees() != 1 {
		t.Fatalf("review work trees before the stop: %d", w.reviewTrees())
	}

	stopHost()
	if err := w.c.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	if w.reviewTrees() != 0 || len(w.factsOf(run, fact.ReviewCompleted)) != 0 {
		t.Fatalf("after the stop: work trees %d, reviews recorded %d", w.reviewTrees(), len(w.factsOf(run, fact.ReviewCompleted)))
	}
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.ReviewCompleted)) != 1 || h.started() != 2 {
		t.Fatalf("after the next start: %s, reviews recorded %d, started %d", pr.Run.Phase,
			len(w.factsOf(run, fact.ReviewCompleted)), h.started())
	}
}

// The same plan reaches the same end with reviews in the background as with
// reviews inside the step: the same facts (by kind) and the same final tree.
// The host is told about the start and the end of every background review;
// at the start the review is already listed.
func TestAsyncReviewsReachTheSameEnd(t *testing.T) {
	var started, unlisted int
	end := func(async bool) (map[fact.Type]int, string, int) {
		w := newWorld(t, 0, nil)
		ended := make(chan string, 64)
		started, unlisted = 0, 0
		w.asyncReviews, w.checksDone = async, func(run string) { ended <- run }
		w.checksStarted = func(run string) {
			started++
			if len(w.c.Activities(run)) == 0 {
				unlisted++
			}
		}
		w.c = w.controller(w.repo.Runner)
		w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "3+3=6\n"}))
		w.worker.scripts["T02"] = done(writes(map[string]string{"src/t02.txt": "4+4=8\n"}))
		run := w.start(w.plan(task("T01", "add", "src/t01.txt"), task("T02", "add", "src/t02.txt")))
		pr := w.settle(run)
		if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.FinalPackage == nil {
			t.Fatalf("async %v: run %s %s", async, pr.Run.Phase, pr.Run.WaitReason)
		}
		kinds := map[fact.Type]int{}
		fs, _ := w.facts.List(ctx, run, 0)
		for _, f := range fs {
			kinds[f.Type]++
		}
		return kinds, pr.Run.FinalPackage.Tree, len(ended)
	}
	if asyncSuite {
		t.Skip("the whole package runs with reviews in the background")
	}
	inline, tree, told := end(false)
	if told != 0 || started != 0 {
		t.Fatalf("reviews inside the step told the host of %d starts and %d ends", started, told)
	}
	background, btree, told := end(true)
	if tree == "" || tree != btree {
		t.Fatalf("final tree %q inside the step, %q in the background", tree, btree)
	}
	for k, n := range inline {
		if background[k] != n {
			t.Errorf("%s: %d inside the step, %d in the background", k, n, background[k])
		}
	}
	if len(background) != len(inline) {
		t.Errorf("kinds of facts: %d inside the step, %d in the background", len(inline), len(background))
	}
	if reviews := background[fact.ReviewCompleted]; reviews == 0 || told != reviews || started != reviews || unlisted != 0 {
		t.Fatalf("the host was told of %d starts (%d not listed) and %d ends for %d reviews", started, unlisted, told, reviews)
	}
}
