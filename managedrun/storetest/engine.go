package storetest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// Stores are the three stores a controller persists to.
type Stores struct {
	Facts    fact.Store
	Effects  effect.Store
	Receipts engine.ReceiptStore
	// Reopen, when set, closes the stores and opens them again from where
	// they persist, as a restarted daemon does. Nil keeps the same stores.
	Reopen func(t *testing.T) Stores
}

// StoresOpener returns empty stores that record times from clock. Opening
// is done once per test; a restart reuses the same stores.
type StoresOpener func(t *testing.T, clock func() time.Time) Stores

const rulesDigest = "sha256:storetest-guidance"

// oneFileWorker writes one file in its work tree and reports done.
type oneFileWorker struct {
	mu      sync.Mutex
	pending map[string]engine.WorkerRequest
	started map[string]bool
}

func (w *oneFileWorker) Send(_ context.Context, req engine.WorkerRequest) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pending[req.AttemptID], w.started[req.AttemptID] = req, true
	return nil
}

func (w *oneFileWorker) Wait(_ context.Context, attempt string) (engine.WorkerOutcome, error) {
	w.mu.Lock()
	req, ok := w.pending[attempt]
	delete(w.pending, attempt)
	w.mu.Unlock()
	if !ok {
		return engine.WorkerOutcome{Status: fact.ReportNone}, nil
	}
	full := filepath.Join(req.Workspace, "src", "t01.txt")
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return engine.WorkerOutcome{}, err
	}
	if err := os.WriteFile(full, []byte("2+2=4\n"), 0o644); err != nil {
		return engine.WorkerOutcome{}, err
	}
	return engine.WorkerOutcome{Status: fact.ReportDone, Summary: "added src/t01.txt", RulesDigest: rulesDigest, DurationMS: 1000}, nil
}

func (w *oneFileWorker) State(_ context.Context, attempt string) (engine.SessionState, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.started[attempt] {
		return engine.SessionGone, nil
	}
	return engine.SessionIdle, nil
}

type approvingReviewer struct{}

func (approvingReviewer) Review(context.Context, engine.ReviewRequest) (review.Result, error) {
	return review.Result{Verdict: review.VerdictApprove, Findings: []review.Finding{}}, nil
}

// Engine runs one managed run from plan to applied change on the stores
// open returns, with restarts (stores reopened when Reopen is set, and a new
// controller) in the middle of the run and before the apply approval: the run
// carries on after the first, the projection read back after the second is
// the one before it, a replayed command returns its receipt without recording
// again, and no effect is left in intent. It uses git from PATH and a real
// repository.
func Engine(t *testing.T, open StoresOpener) {
	repo := gittest.New(t)
	repo.Write(".gitignore", "build/\n")
	repo.Write("src/base.txt", "1+1=2\n")
	base := repo.Commit("project base")

	var mu sync.Mutex
	tick := 0
	t0 := time.Date(2026, 10, 30, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		tick++
		return t0.Add(time.Duration(tick) * time.Second)
	}
	stores := open(t, clock)
	worker := &oneFileWorker{pending: map[string]engine.WorkerRequest{}, started: map[string]bool{}}
	ids := 0
	dataDir := t.TempDir()
	controller := func() *engine.Controller {
		t.Helper()
		c, err := engine.New(engine.Deps{
			Facts: stores.Facts, Effects: stores.Effects, Receipts: stores.Receipts, Git: repo.Runner,
			Repo: repo.Dir, DataDir: dataDir, Worker: worker, Reviewer: approvingReviewer{},
			Profiles: map[string]validate.Profile{"native": {ID: "native", Checks: []validate.Check{
				{ID: "unit", Required: true, TimeoutSec: 120, Argv: []string{"git", "--version"}},
			}}},
			RulesDigest: rulesDigest, ReviewerBinding: "review-cli", Clock: clock,
			NewID: func(prefix string) string { ids++; return fmt.Sprintf("%s-%03d", prefix, ids) },
		})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	p := plan.Plan{
		SchemaVersion: plan.SchemaVersion, ProjectID: "proj", Request: plan.Request{PackageID: "rp", Revision: 1},
		Policy:      plan.Policy{OwnerPolicyVersion: "op-1"},
		Base:        plan.Base{TargetRef: "refs/heads/main", ExpectedTargetSHA: base},
		Providers:   plan.Providers{AllowedBindings: []string{"worker-cli", "review-cli"}},
		Integration: plan.Integration{Queue: "serial", IntegrationProfileID: "native", FinalProfileID: "native", FinalWorkspaceClass: "clean"},
		Tasks: []plan.Task{{
			ID: "T01", Goal: "add the 2+2 case", RequirementIDs: []string{"REQ-01"}, WriteScope: []string{"src/t01.txt"},
			ValidationProfileID: "native",
			CompletionCriteria:  []plan.Criterion{{ID: "T01-C1", Text: "checks pass", Verify: plan.Verify{Kind: plan.VerifyAuto, Check: "unit"}}},
			Role:                plan.Role{AllowedBindings: []string{"worker-cli"}},
		}},
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	c := controller()
	run, rep, err := c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw,
		Requirements: plan.Requirements{PackageID: "rp", Revision: 1, IDs: []string{"REQ-01"}}})
	if err != nil || !rep.Approvable() {
		t.Fatalf("create run: %v %+v", err, rep.Errors)
	}
	pr, err := c.Projection(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	approve := engine.ApprovePlanCmd{ID: "approve-1", RunID: run, PlanDigest: pr.Run.PlanDigest,
		RequestRevision: pr.Run.RequestRevision, OwnerPolicyVersion: pr.Run.OwnerPolicyVersion}
	if _, err := c.ApprovePlan(ctx, "owner", approve); err != nil {
		t.Fatal(err)
	}
	restart := func() {
		t.Helper()
		if stores.Reopen != nil {
			stores = stores.Reopen(t)
		}
		c = controller()
	}
	// A few steps, then a restart in the middle of the run.
	if _, err := c.RunUntilQuiescent(ctx, run, 6); err != nil {
		t.Fatal(err)
	}
	restart()
	pr, err = c.RunUntilQuiescent(ctx, run, 400)
	if err != nil || pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Task("T01").State != fact.StateIntegrated {
		t.Fatalf("before restart: phase %s (%s), err %v, tasks %+v", pr.Run.Phase, pr.Run.WaitReason, err, pr.Tasks)
	}
	before, _ := json.Marshal(pr)

	// Restart: the reopened stores derive the same state.
	restart()
	pr, err = c.Projection(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(pr)
	if !bytes.Equal(before, after) {
		t.Fatalf("projection changed across a restart:\nbefore %s\nafter  %s", before, after)
	}
	// A replayed command returns its stored result and records nothing new.
	if _, err := c.ApprovePlan(ctx, "owner", approve); err != nil {
		t.Fatalf("replayed approval: %v", err)
	}
	facts, err := stores.Facts.List(ctx, run, 0)
	if err != nil {
		t.Fatal(err)
	}
	approvals := 0
	for _, f := range facts {
		if f.Type == fact.PlanApproved {
			approvals++
		}
	}
	if approvals != 1 {
		t.Fatalf("%d PlanApproved facts after a replay, want 1", approvals)
	}

	if pr.Run.FinalPackage == nil {
		t.Fatal("no final package")
	}
	if _, err := c.ApproveApply(ctx, "owner", engine.ApproveApplyCmd{ID: "apply-1", RunID: run,
		PackageDigest: pr.Run.FinalPackage.Digest, ExpectedTargetSHA: pr.Run.FinalPackage.ExpectedTargetSHA}); err != nil {
		t.Fatal(err)
	}
	pr, err = c.RunUntilQuiescent(ctx, run, 400)
	if err != nil || pr.Run.Phase != fact.PhaseApplied {
		t.Fatalf("apply: phase %s (%s), err %v", pr.Run.Phase, pr.Run.WaitReason, err)
	}
	if got := repo.Git("show", "refs/heads/main:src/t01.txt"); got != "2+2=4" {
		t.Fatalf("applied file = %q", got)
	}

	pending, err := stores.Effects.Pending(ctx, run)
	if err != nil || len(pending) != 0 {
		t.Fatalf("effects left in intent: %+v, %v", pending, err)
	}
	all, err := stores.Effects.List(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	done := map[effect.Kind]bool{}
	for _, r := range all {
		if r.Status == effect.Done {
			done[r.Kind] = true
		}
	}
	for _, k := range []effect.Kind{effect.KindWorkspaceCreate, effect.KindWorkerStart, effect.KindRefUpdate, effect.KindApply} {
		if !done[k] {
			t.Errorf("no done %s effect in %d records", k, len(all))
		}
	}
}
