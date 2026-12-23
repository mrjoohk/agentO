package engine_test

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// integrationResults returns the recorded validations of the run's manifest
// versions, by version, without the final one.
func integrationResults(t *testing.T, w *world, run string) map[int]fact.ValidationPayload {
	t.Helper()
	out := map[int]fact.ValidationPayload{}
	for _, f := range w.factsOf(run, fact.IntegrationValidated) {
		pl, err := fact.Decode[fact.ValidationPayload](f)
		if err != nil {
			t.Fatal(err)
		}
		if !pl.Final {
			out[pl.Version] = pl
		}
	}
	return out
}

// An integration validation that an earlier pass of the run answers waits
// for no host capacity (F34): it runs nothing. The first item's integration
// has the candidate's tree, so it is validated while the host refuses every
// run-level validation; the second item's has a tree of its own, so it asks
// the host and waits. When a new plan version takes that item out again, the
// manifest without it is answered by the first pass, and the wait is no
// longer shown.
func TestAReusedValidationDoesNotWaitForTheHost(t *testing.T) {
	for _, background := range []bool{false, true} {
		name := "in the step"
		if background {
			name = "in the background"
		}
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, 0, nil)
			w.async = background
			// Only the baseline is admitted.
			g := &runLevelGate{free: 1}
			g.waitFor("host_memory", engine.ResourceMemory)
			w.host = g
			pw := newPollingWorker(w.worker, map[string]int{})
			w.workerPort = pw
			w.c = w.controller(w.repo.Runner)
			for _, id := range []string{"T01", "T02"} {
				w.worker.scripts[id] = done(writes(map[string]string{"src/" + id + ".txt": "3+3=6\n"}))
			}
			run := w.start(w.plan(task("T01", "add", "src/T01.txt"), task("T02", "add", "src/T02.txt")))

			var pr fact.Projection
			eventually(t, "the second item's integration waits for the host", func() bool {
				pr = w.steps(run)
				ws := w.c.HostWaits(run, pr)
				return pr.Run.Manifest.Version == 2 && len(ws) == 1 && ws[0].TaskID == "" && ws[0].Reason == "host_memory"
			})
			got := integrationResults(t, w, run)
			if len(got) != 1 || got[1].Outcome != validate.Pass || got[1].ReusedFrom == "" {
				t.Fatalf("integration validations while the host refuses them: %+v", got)
			}
			if id := got[1].ReusedFrom; id == got[1].ValidationID {
				t.Fatalf("the reused result has the ID of the run it came from: %s", id)
			}

			pw.pmu.Lock()
			pw.polls["T02"] = 1 << 30
			pw.pmu.Unlock()
			if _, rep, err := w.propose(run, "mig", w.plan(task("T01", "add", "src/T01.txt"), task("T02", "add again", "src/T02.txt"))); err != nil || !rep.Approvable() {
				t.Fatalf("propose: %v %+v", err, rep.Errors)
			}
			if err := w.approveMigration(run, "mig-ok"); err != nil {
				t.Fatal(err)
			}
			eventually(t, "the manifest without the second item is validated", func() bool {
				pr = w.steps(run)
				return pr.Run.Manifest.Version == 3 && pr.Run.Manifest.ValidatedVersion == 3
			})
			if got = integrationResults(t, w, run); got[3].ReusedFrom != got[1].ReusedFrom {
				t.Fatalf("integration validations after the new plan version: %+v", got)
			}
			if ws := w.c.HostWaits(run, pr); len(ws) != 0 {
				t.Fatalf("a wait of the manifest that left is still shown: %+v", ws)
			}

			g.shut("")
			pw.pmu.Lock()
			pw.polls["T02"] = 0
			for k := range pw.left {
				pw.left[k] = 0
			}
			pw.pmu.Unlock()
			pr = w.settle(run)
			got = integrationResults(t, w, run)
			if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(got) != 3 || got[4].Outcome != validate.Pass {
				t.Fatalf("run %s %s, integration validations %+v", pr.Run.Phase, pr.Run.WaitReason, got)
			}
		})
	}
}

// Nor does it wait for the run's own running validations (Deps.RunValidations):
// it takes no work tree. The first item is integrated and validated while the
// other task's checks run, and those stay the only ones.
func TestAReusedValidationDoesNotWaitForTheRunsOwn(t *testing.T) {
	chk := newGate(t)
	chk.open()
	w := newWorld(t, 0, nil)
	w.async, w.runValidations = true, 1
	// T01's review waits until T02's checks run; T02's worker works until
	// T01 is reviewed.
	g := &runLevelGate{}
	g.refuseTask("T01|"+string(engine.WorkReview), "host_memory")
	w.host = g
	pw := newPollingWorker(w.worker, map[string]int{"T02": 1 << 30})
	w.workerPort = pw
	w.c = w.controllerWith(w.repo.Runner, nil, map[string]validate.Profile{"native": chk.profile})
	for _, id := range []string{"T01", "T02"} {
		w.worker.scripts[id] = done(writes(map[string]string{"src/" + id + ".txt": "3+3=6\n"}))
	}
	run := w.start(w.plan(task("T01", "add", "src/T01.txt"), task("T02", "add", "src/T02.txt")))

	var pr fact.Projection
	eventually(t, "T01 waits for its review", func() bool {
		pr = w.steps(run)
		return pr.Task("T01") != nil && pr.Task("T01").State == fact.StateReviewing
	})
	before := chk.started()
	chk.shut()
	pw.pmu.Lock()
	pw.polls["T02"] = 0
	for k := range pw.left {
		pw.left[k] = 0
	}
	pw.pmu.Unlock()
	eventually(t, "T02's checks run", func() bool {
		pr = w.steps(run)
		return chk.started() == before+1
	})
	g.refuseTask("T01|"+string(engine.WorkReview), "")
	eventually(t, "T01's integration is validated while T02's checks run", func() bool {
		pr = w.steps(run)
		return pr.Run.Manifest.ValidatedVersion == 1
	})
	if got := integrationResults(t, w, run); got[1].ReusedFrom == "" || got[1].Outcome != validate.Pass {
		t.Fatalf("integration validations %+v", got)
	}
	if acts := w.c.Activities(run); len(acts) != 1 || acts[0].TaskID != "T02" || acts[0].Kind != validate.KindCandidate || chk.started() != before+1 {
		t.Fatalf("activities %+v, checks started %d (before %d)", acts, chk.started(), before)
	}

	chk.open()
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Manifest.ValidatedVersion != 2 {
		t.Fatalf("run %s %s, manifest %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Run.Manifest)
	}
}
