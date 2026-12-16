package engine_test

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// poolsOf lists the names of the run's pooled validation work trees on disk.
func poolsOf(w *world) []string {
	es, _ := os.ReadDir(filepath.Join(w.dataDir, "validation", "pool"))
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

// With Deps.RunValidations a run validates several of its tasks at once,
// each in its own pooled work tree; a negative value sets no limit. The host
// gate admits each validation, and the run reaches the same end.
func TestAsyncChecksSeveralAtATimeInARun(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int
		want  int
	}{{"two", 2, 2}, {"no limit", -1, 3}} {
		t.Run(tc.name, func(t *testing.T) {
			g := newGate(t)
			host := &fakeGate{}
			w := newWorld(t, 0, nil)
			w.async, w.host, w.runValidations = true, host, tc.limit
			w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"native": g.profile})
			var tasks []plan.Task
			for _, id := range []string{"T01", "T02", "T03"} {
				file := "src/" + id + ".txt"
				w.worker.scripts[id] = done(writes(map[string]string{file: "3+3=6\n"}))
				tasks = append(tasks, task(id, "add", file))
			}
			p := w.plan(tasks...)
			p.Limits.MaxParallelWorkers = 3
			run := w.start(p)

			// The baseline runs with the gate open; the candidates find it shut.
			g.open()
			w.steps(run)
			if err := w.c.WaitChecks(ctx, run); err != nil {
				t.Fatal(err)
			}
			g.shut()
			eventually(t, "the candidates' checks start", func() bool {
				w.steps(run)
				return g.started() == 1+tc.want
			})
			// More steps start no more than the limit.
			for i := 0; i < 5; i++ {
				w.steps(run)
				time.Sleep(50 * time.Millisecond)
			}
			host.mu.Lock()
			open := host.open
			host.mu.Unlock()
			if g.started() != 1+tc.want || open != tc.want || len(host.of(engine.WorkValidation)) != 1+tc.want {
				t.Fatalf("checks started %d, slots held %d, validations admitted %d (want %d candidates)",
					g.started(), open, len(host.of(engine.WorkValidation)), tc.want)
			}
			acts := w.c.Activities(run)
			seen := map[string]bool{}
			for _, a := range acts {
				if a.Kind != validate.KindCandidate || seen[a.TaskID] {
					t.Fatalf("activities: %+v", acts)
				}
				seen[a.TaskID] = true
			}
			if len(acts) != tc.want {
				t.Fatalf("activities while %d candidates run: %+v", tc.want, acts)
			}
			// Each running candidate has its own pooled work tree.
			want := []string{run}
			for n := 2; n <= tc.want; n++ {
				want = append(want, run+"+"+string(rune('0'+n)))
			}
			if got := poolsOf(w); len(got) != len(want) || got[0] != want[0] || got[len(got)-1] != want[len(want)-1] {
				t.Fatalf("pooled work trees %v, want %v", got, want)
			}

			g.open()
			pr := w.settle(run)
			host.mu.Lock()
			open = host.open
			host.mu.Unlock()
			if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w.factsOf(run, fact.ValidationCompleted)) != 3 || open != 0 {
				t.Fatalf("run %s %s, candidate validations %d, slots held %d", pr.Run.Phase, pr.Run.WaitReason,
					len(w.factsOf(run, fact.ValidationCompleted)), open)
			}
			// A work tree is taken again once its validation ended: no more
			// trees than validations at once.
			if got := poolsOf(w); len(got) != tc.want {
				t.Fatalf("pooled work trees after the run: %v", got)
			}
			// The cleanup of the applied run removes them all.
			if err := w.approveApply(run, ""); err != nil {
				t.Fatal(err)
			}
			if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied {
				t.Fatalf("phase %s", pr.Run.Phase)
			}
			_, rep, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "clean", RunID: run})
			if err != nil {
				t.Fatal(err)
			}
			if len(rep.Validation) != tc.want || len(poolsOf(w)) != 0 {
				t.Fatalf("cleanup of the validation work trees: %+v, left %v", rep.Validation, poolsOf(w))
			}
			for i, tr := range rep.Validation {
				if tr.Action != fact.CleanupRemoved || filepath.Base(tr.Path) != want[i] {
					t.Fatalf("cleanup of the validation work trees: %+v", rep.Validation)
				}
			}
		})
	}
}

// The baselines of a plan's profiles start together when the run may run
// several validations at once; with one at a time the second waits.
func TestAsyncBaselinesOfTwoProfiles(t *testing.T) {
	for _, tc := range []struct {
		limit, want int
	}{{1, 1}, {2, 2}} {
		g := newGate(t)
		wide := g.profile
		wide.ID = "wide"
		w := newWorld(t, 0, nil)
		w.async, w.runValidations = true, tc.limit
		w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"native": g.profile, "wide": wide})
		p := w.plan(task("T01", "add", "src/t01.txt"))
		p.Integration.IntegrationProfileID, p.Integration.FinalProfileID = "wide", "wide"
		run, _ := w.create(p)
		eventually(t, "the baselines start", func() bool {
			w.steps(run)
			return g.started() == tc.want
		})
		for i := 0; i < 5; i++ {
			w.steps(run)
			time.Sleep(50 * time.Millisecond)
		}
		acts := w.c.Activities(run)
		if g.started() != tc.want || len(acts) != tc.want {
			t.Fatalf("limit %d: checks started %d, activities %+v", tc.limit, g.started(), acts)
		}
		// Each names its profile: the first one of the plan's starts first.
		if acts[0].Profile != "native" || (tc.want == 2 && acts[1].Profile != "wide") {
			t.Fatalf("limit %d: activities %+v", tc.limit, acts)
		}
		g.open()
		pr := w.settle(run)
		base := w.factsOf(run, fact.BaselineCompleted)
		if pr.Run.Phase != fact.PhaseAwaitingPlanApproval || len(base) != 2 || g.started() != 2 {
			t.Fatalf("limit %d: run %s, baselines %d, checks started %d", tc.limit, pr.Run.Phase, len(base), g.started())
		}
	}
}

// While the integration validation runs in the background, the tasks that
// work go on up to their adoption; nothing is integrated or reserved until
// its result is recorded (CL-135). T01 is integrated and validated behind a
// shut gate; T02's turn ends meanwhile and T02 is validated, reviewed and
// adopted; T03, ready for the worker slot T01 left, is not reserved on the
// tip whose validation runs.
func TestAsyncTasksGoOnWhileTheIntegrationIsValidated(t *testing.T) {
	g := newGate(t)
	wide := g.profile
	wide.ID = "wide"
	w := newWorld(t, 0, nil)
	w.async, w.runValidations = true, 2
	pw := newPollingWorker(w.worker, map[string]int{"T02": 1 << 30})
	w.workerPort = pw
	w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"wide": wide})
	for _, id := range []string{"T01", "T02", "T03"} {
		w.worker.scripts[id] = done(writes(map[string]string{"src/" + id + ".txt": "3+3=6\n"}))
	}
	p := w.plan(task("T01", "add", "src/T01.txt"), task("T02", "add", "src/T02.txt"), task("T03", "add", "src/T03.txt"))
	p.Integration.IntegrationProfileID, p.Integration.FinalProfileID = "wide", "wide"
	run := w.start(p)

	// The baselines pass with the gate open; then it shuts.
	g.open()
	eventually(t, "both baselines", func() bool {
		if _, err := w.c.Step(ctx, run); err != nil {
			t.Fatal(err)
		}
		return len(w.factsOf(run, fact.BaselineCompleted)) == 2
	})
	g.shut()
	running := func(kind string) bool {
		for _, a := range w.c.Activities(run) {
			if a.Kind == kind {
				return true
			}
		}
		return false
	}
	var pr fact.Projection
	eventually(t, "T01's integration is validated", func() bool {
		pr = w.steps(run)
		return pr.Task("T01").State == fact.StateIntegrated && running(validate.KindIntegration)
	})
	if s := pr.Task("T02").State; s != fact.StateImplementing {
		t.Fatalf("T02 %s while T01's integration is validated", s)
	}

	// T02's turn ends: it goes on to its adoption while the validation runs.
	pw.pmu.Lock()
	pw.polls["T02"] = 0
	for k := range pw.left {
		pw.left[k] = 0
	}
	pw.pmu.Unlock()
	eventually(t, "T02 is adopted while T01's integration is validated", func() bool {
		pr = w.steps(run)
		return pr.Task("T02").State == fact.StateAdopted
	})
	if !running(validate.KindIntegration) || pr.Run.Manifest.Version != 1 || pr.Run.Manifest.ValidatedVersion != 0 {
		t.Fatalf("manifest %+v, activities %+v", pr.Run.Manifest, w.c.Activities(run))
	}
	if len(w.factsOf(run, fact.ValidationCompleted)) != 2 || len(w.factsOf(run, fact.ReviewCompleted)) != 2 {
		t.Fatalf("candidate validations %d, reviews %d", len(w.factsOf(run, fact.ValidationCompleted)), len(w.factsOf(run, fact.ReviewCompleted)))
	}
	// Nothing new starts on the tip whose validation runs, more steps or not.
	for i := 0; i < 5; i++ {
		pr = w.steps(run)
	}
	for _, f := range w.factsOf(run, fact.DispatchReserved) {
		if f.TaskID == "T03" {
			t.Fatalf("T03 was reserved while T01's integration is validated (seq %d)", f.Seq)
		}
	}
	if s := pr.Task("T03").State; s != fact.StateReady || pr.Run.Manifest.Version != 1 {
		t.Fatalf("T03 %s, manifest version %d", s, pr.Run.Manifest.Version)
	}

	g.open()
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Manifest.Version != 3 || len(pr.Run.Manifest.Items) != 3 {
		t.Fatalf("run %s %s, manifest %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Run.Manifest)
	}
}
