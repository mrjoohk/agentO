package engine_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	gatepkg "github.com/aoagents/agent-orchestrator/managedrun/gate"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// Repositories that managed work trees treat in their own way (draft 2.1,
// F06 and F18, AT77): long paths, Git LFS and submodules. Each either works
// through the whole flow, cleanup included, or the plan says why it cannot.

// cleanupLeavesTheNextRun: with first applied, a second run of the same
// repository waits for its apply. Cleaning up first removes first's work
// trees and leaves the second's, which then applies.
func cleanupLeavesTheNextRun(t *testing.T, w *world, first string, firstTrees []string, next plan.Task, files map[string]string) {
	t.Helper()
	w.base = w.repo.Head()
	w.worker.scripts[next.ID] = done(writes(files))
	second := w.start(w.plan(next))
	pr := w.settle(second)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("second run: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	kept := pr.Task(next.ID).Workspace
	if _, _, err := w.c.Cleanup(ctx, "owner", engine.CleanupCmd{ID: "clean-" + first, RunID: first}); err != nil {
		t.Fatal(err)
	}
	for _, tree := range firstTrees {
		if exists(tree) {
			t.Fatalf("cleanup left %s", tree)
		}
	}
	if !exists(kept) {
		t.Fatalf("cleaning up %s removed the next run's work tree %s", first, kept)
	}
	if err := w.approveApply(second, ""); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(second); pr.Run.Phase != fact.PhaseApplied {
		t.Fatalf("second run after the cleanup: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	for p, want := range files {
		if raw, err := os.ReadFile(filepath.Join(w.repo.Dir, filepath.FromSlash(p))); err != nil || string(raw) != want {
			t.Fatalf("user work tree %s = %q (%v), want %q", p, raw, err, want)
		}
	}
}

// TestE2ELongPathRepository: files deeper than MAX_PATH (on Windows the
// work tree path and the file path pass 260 characters) go through freeze,
// gate, validation, integration and apply, and the run's work trees are
// cleaned up without touching the next run's.
func TestE2ELongPathRepository(t *testing.T) {
	deep := strings.Repeat("d", 40)
	long := strings.Join([]string{deep + "1", deep + "2", deep + "3", deep + "4", deep + "5", "long-file-name.txt"}, "/")
	added := strings.Replace(long, "long-file-name", "added-long-name", 1)
	w := newWorld(t, 0, map[string]string{long: "old\n"})
	w.worker.scripts["T01"] = done(writes(map[string]string{long: "new\n", added: "added\n", "src/t01.txt": "2+2=4\n"}))
	run := w.start(w.plan(task("T01", "edit deep files", long, added, "src/t01.txt")))
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s); tasks %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	ws := pr.Task("T01").Workspace
	if full := filepath.Join(ws, filepath.FromSlash(added)); runtime.GOOS == "windows" && len(full) <= 260 {
		t.Fatalf("the path %s is not past MAX_PATH (%d)", full, len(full))
	}
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied {
		t.Fatalf("apply: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	if w.file("HEAD", long) != "new" || w.file("HEAD", added) != "added" {
		t.Fatal("the deep files did not reach the target")
	}
	if raw, err := os.ReadFile(filepath.Join(w.repo.Dir, filepath.FromSlash(added))); err != nil || string(raw) != "added\n" {
		t.Fatalf("user work tree: %q %v", raw, err)
	}
	cleanupLeavesTheNextRun(t, w, run, []string{ws}, task("T02", "edit again", long), map[string]string{long: "newer\n"})
}

// lfsWorld is a repository with Git LFS files, set up the way "git lfs
// install" and "git lfs track" do (the filter in the repository's own
// configuration: the tests' git has no global one).
func lfsWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t, 0, nil)
	if _, err := w.repo.Runner.Run(ctx, gitx.Cmd{Dir: w.repo.Dir, Args: []string{"lfs", "version"}}); err != nil {
		t.Skipf("git-lfs is not installed: %v", err)
	}
	for k, v := range map[string]string{"filter.lfs.process": "git-lfs filter-process", "filter.lfs.required": "true",
		"filter.lfs.clean": "git-lfs clean -- %f", "filter.lfs.smudge": "git-lfs smudge -- %f"} {
		w.repo.Git("config", k, v)
	}
	w.repo.Git("lfs", "track", "*.bin")
	w.repo.Write("assets/a.bin", "binary-a\n")
	w.repo.Write("assets/c.bin", "binary-c\n")
	w.repo.Git("add", "-A")
	w.repo.Git("commit", "-q", "-m", "lfs assets")
	w.base = w.repo.Head()
	return w
}

func isPointer(s string) bool {
	return strings.HasPrefix(s, "version https://git-lfs.github.com/spec/v1")
}

// TestE2ELFSRepository: with git-lfs, the filter and the objects here, work
// trees get the files' content, the candidate and the target store LFS
// pointers, the user's work tree gets the content, and cleanup leaves the
// LFS objects and the next run alone.
func TestE2ELFSRepository(t *testing.T) {
	w := lfsWorld(t)
	if !isPointer(w.file("HEAD", "assets/a.bin")) {
		t.Fatal("the base does not store a pointer")
	}
	w.worker.scripts["T01"] = done(func(req engine.WorkerRequest) {
		// The work tree has the content, not the pointer.
		if raw, err := os.ReadFile(filepath.Join(req.Workspace, "assets", "a.bin")); err != nil || string(raw) != "binary-a\n" {
			t.Errorf("worker sees %q %v", raw, err)
		}
		writes(map[string]string{"assets/a.bin": "binary-a2\n", "assets/b.bin": "binary-b\n", "src/t01.txt": "2+2=4\n"})(req)
	})
	p := w.plan(task("T01", "edit assets", "assets/a.bin", "assets/b.bin", "src/t01.txt"))
	run := w.start(p)
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s); tasks %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	ws := pr.Task("T01").Workspace
	for _, p := range []string{"assets/a.bin", "assets/b.bin"} {
		if !isPointer(w.file(pr.Task("T01").Snapshot, p)) {
			t.Fatalf("the candidate stores %s as a plain file", p)
		}
	}
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied {
		t.Fatalf("apply: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	if !isPointer(w.file("HEAD", "assets/a.bin")) || !isPointer(w.file("HEAD", "assets/b.bin")) {
		t.Fatal("the target stores LFS files as plain files")
	}
	if raw, err := os.ReadFile(filepath.Join(w.repo.Dir, "assets", "b.bin")); err != nil || string(raw) != "binary-b\n" {
		t.Fatalf("user work tree: %q %v", raw, err)
	}
	if st := w.repo.Git("status", "--porcelain"); st != "" {
		t.Fatalf("user work tree not clean after apply:\n%s", st)
	}
	cleanupLeavesTheNextRun(t, w, run, []string{ws}, task("T02", "edit again", "assets/c.bin"), map[string]string{"assets/c.bin": "binary-c2\n"})
	if !isPointer(w.file("HEAD", "assets/c.bin")) {
		t.Fatal("the second run stored an LFS file as a plain file")
	}
	// The objects of the target are still here.
	if l, err := gitx.LFSStatus(ctx, w.repo.Runner, w.repo.Dir, "HEAD"); err != nil || !l.Ready() || l.Files != 3 {
		t.Fatalf("LFS of the target after cleanup: %+v %v", l, err)
	}
}

// noLFSTool is git without git-lfs.
type noLFSTool struct{ gitx.Runner }

func (r noLFSTool) Run(ctx context.Context, c gitx.Cmd) (gitx.Result, error) {
	if slices.Contains(c.Args, "lfs") {
		return gitx.Result{Code: 1}, &gitx.ExitError{Args: c.Args, Code: 1, Stderr: "git: 'lfs' is not a git command"}
	}
	return r.Runner.Run(ctx, c)
}

// TestPlanSaysWhyLFSCannotComeIn: when this PC cannot check out the base's
// LFS files, the plan is not approvable and says why: no git-lfs, no lfs
// filter, or objects that are not here (a work tree must not download
// them).
func TestPlanSaysWhyLFSCannotComeIn(t *testing.T) {
	w := lfsWorld(t)
	check := func(c *engine.Controller, want string) {
		t.Helper()
		p := w.plan(task("T01", "edit", "assets/a.bin"))
		raw, _ := json.Marshal(p)
		run, rep, err := c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, i := range rep.Errors {
			found = found || (i.Code == plan.CodeLFS && strings.Contains(i.Msg, want))
		}
		if rep.Approvable() || !found {
			t.Fatalf("report %+v, want %s with %q", rep.Errors, plan.CodeLFS, want)
		}
		if _, err := c.Cancel(ctx, "owner", engine.CancelCmd{ID: "cancel-" + run, RunID: run}); err != nil {
			t.Fatal(err)
		}
		if pr, err := c.RunUntilSettled(ctx, run, 50); err != nil || pr.Run.Phase != fact.PhaseCancelled {
			t.Fatalf("cancel: %v %s", err, pr.Run.Phase)
		}
	}
	// Everything here: approvable.
	p := w.plan(task("T01", "edit", "assets/a.bin"))
	raw, _ := json.Marshal(p)
	run, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	if err != nil || !rep.Approvable() || rep.Has(plan.CodeLFS) {
		t.Fatalf("a ready LFS repository: %v %+v", err, rep.Errors)
	}
	if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "cancel-" + run, RunID: run}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.c.RunUntilSettled(ctx, run, 50); err != nil {
		t.Fatal(err)
	}
	check(w.controller(noLFSTool{w.repo.Runner}), "git-lfs is not installed")
	// An object of the base is not here.
	oid := strings.Fields(w.repo.Git("lfs", "ls-files", "--long", "HEAD"))[0]
	obj := filepath.Join(w.repo.Dir, ".git", "lfs", "objects", oid[0:2], oid[2:4], oid)
	keep, err := os.ReadFile(obj)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(obj); err != nil {
		t.Fatal(err)
	}
	check(w.c, "are not on this PC")
	if err := os.WriteFile(obj, keep, 0o644); err != nil {
		t.Fatal(err)
	}
	// No lfs filter for the repository.
	w.repo.Git("config", "--remove-section", "filter.lfs")
	check(w.c, "the lfs filter is not configured")
}

// TestDraftSaysWhyLFSCannotComeIn: the planning agent is not run for a base
// whose LFS files cannot come into a work tree; its attempts could not fix
// that. With the objects here it plans as usual.
func TestDraftSaysWhyLFSCannotComeIn(t *testing.T) {
	w := lfsWorld(t)
	p := &fakePlanner{answers: []string{"Here is the plan.\n" + goodPart}}
	w.planner = p
	w.c = w.controller(w.repo.Runner)
	w.repo.Git("config", "--remove-section", "filter.lfs")
	out, err := w.c.DraftPlan(ctx, draftInput("draft-lfs"))
	if err != nil || len(out.Plan) != 0 || out.Attempts != 0 || !strings.Contains(out.Failure, "the lfs filter is not configured") || len(p.requests) != 0 {
		t.Fatalf("draft without the lfs filter: %v %+v, agent runs %d", err, out, len(p.requests))
	}
	w.repo.Git("config", "filter.lfs.process", "git-lfs filter-process")
	out, err = w.c.DraftPlan(ctx, draftInput("draft-lfs-2"))
	if err != nil || len(out.Plan) == 0 || out.Failure != "" || len(p.requests) != 1 {
		t.Fatalf("draft with the lfs filter: %v %+v, agent runs %d", err, out, len(p.requests))
	}
}

// TestSubmoduleRepository: managed work trees do not check out submodules.
// Every plan of such a base warns so; a write scope in a submodule is an
// error. A run that writes into a submodule's folder anyway shows that
// folder as not carried, and the target's submodule stays as it was.
func TestSubmoduleRepository(t *testing.T) {
	sub := gittest.New(t)
	sub.Write("lib.txt", "lib\n")
	sub.Commit("lib")
	w := newWorld(t, 0, nil)
	w.repo.Git("-c", "protocol.file.allow=always", "submodule", "add", "-q", sub.Dir, "vendor/sub")
	w.repo.Git("commit", "-q", "-m", "add submodule")
	w.base = w.repo.Head()
	gitlink := w.repo.Git("rev-parse", "HEAD:vendor/sub")

	bad := w.plan(task("T01", "a", "vendor/sub"), task("T02", "b", "vendor/sub/new.txt"), task("T03", "c", "vendor/sub/**/*.c"),
		task("T04", "d", "vendor/**"), task("T05", "e", "src/t05.txt"))
	raw, _ := json.Marshal(bad)
	run, rep, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(bad)})
	if err != nil {
		t.Fatal(err)
	}
	var where []string
	for _, i := range rep.Errors {
		if i.Code == plan.CodeSubmoduleScope {
			where = append(where, i.Where)
		}
	}
	if rep.Approvable() || strings.Join(where, ",") != "task T01 write_scope,task T02 write_scope,task T03 write_scope" || !rep.Has(plan.CodeSubmodules) {
		t.Fatalf("report: errors %+v warnings %+v", rep.Errors, rep.Warnings)
	}
	if _, err := w.c.Cancel(ctx, "owner", engine.CancelCmd{ID: "cancel-bad", RunID: run}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.c.RunUntilSettled(ctx, run, 50); err != nil {
		t.Fatal(err)
	}

	// A scope around the submodule is allowed; what the worker writes in
	// the submodule's folder is shown as not carried.
	w.worker.scripts["T06"] = done(writes(map[string]string{"src/t06.txt": "2+2=4\n", "vendor/sub/new.txt": "inside\n"}))
	good := w.plan(task("T06", "add a case", "src/t06.txt", "vendor/**"))
	raw, _ = json.Marshal(good)
	run, rep, err = w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(good)})
	if err != nil || !rep.Approvable() || !rep.Has(plan.CodeSubmodules) {
		t.Fatalf("a scope around the submodule: %v %+v %+v", err, rep.Errors, rep.Warnings)
	}
	pr, _ := w.c.Projection(ctx, run)
	if _, err := w.c.ApprovePlan(ctx, "owner", engine.ApprovePlanCmd{ID: "approve-" + run, RunID: run, PlanDigest: pr.Run.PlanDigest,
		RequestRevision: pr.Run.RequestRevision, OwnerPolicyVersion: pr.Run.OwnerPolicyVersion}); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		fs, _ := w.facts.List(ctx, run, 0)
		for _, f := range fs {
			t.Logf("%s %s", f.Type, f.Payload)
		}
		t.Fatalf("phase %s (%s); tasks %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	frozen := w.factsOf(run, fact.CandidateFrozen)
	if len(frozen) != 1 {
		t.Fatalf("candidates %d", len(frozen))
	}
	cand, err := fact.Decode[fact.CandidateFrozenPayload](frozen[0])
	if err != nil {
		t.Fatal(err)
	}
	var g gatepkg.Result
	if err := json.Unmarshal(cand.Gate, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Excluded) != 1 || g.Excluded[0].Path != "vendor/sub" || g.Excluded[0].Reason != gatepkg.ReasonNestedRepo || slices.Contains(g.Included, "vendor/sub/new.txt") {
		t.Fatalf("gate %+v", g)
	}
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied {
		t.Fatalf("apply: phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	if got := w.repo.Git("rev-parse", "HEAD:vendor/sub"); got != gitlink || w.file("HEAD", "src/t06.txt") != "2+2=4" {
		t.Fatalf("target: submodule at %s (was %s)", got, gitlink)
	}
	if _, err := w.repo.Runner.Run(ctx, gitx.Cmd{Dir: w.repo.Dir, Args: []string{"cat-file", "-e", "HEAD:vendor/sub/new.txt"}}); err == nil {
		t.Fatal("a file inside the submodule reached the target")
	}
	if st := w.repo.Git("status", "--porcelain"); st != "" {
		t.Fatalf("user work tree not clean after apply:\n%s", st)
	}

	// A worker that checks the submodule out and moves it to a commit of
	// its own: the move is shown as not carried (it used to stop the
	// freeze), and the target's submodule stays.
	w.base = w.repo.Head()
	w.worker.scripts["T07"] = done(func(req engine.WorkerRequest) {
		w.repo.GitIn(req.Workspace, "-c", "protocol.file.allow=always", "submodule", "update", "-q", "--init")
		inside := filepath.Join(req.Workspace, "vendor", "sub")
		if err := os.WriteFile(filepath.Join(inside, "lib.txt"), []byte("changed\n"), 0o644); err != nil {
			t.Error(err)
		}
		w.repo.GitIn(inside, "commit", "-q", "-am", "worker's own commit")
		writes(map[string]string{"src/t07.txt": "3+4=7\n"})(req)
	})
	run = w.start(w.plan(task("T07", "add a case", "src/t07.txt", "vendor/**")))
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("moved submodule: phase %s (%s); tasks %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	cand, err = fact.Decode[fact.CandidateFrozenPayload](w.factsOf(run, fact.CandidateFrozen)[0])
	if err != nil {
		t.Fatal(err)
	}
	g = gatepkg.Result{}
	if err := json.Unmarshal(cand.Gate, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Excluded) != 1 || g.Excluded[0].Path != "vendor/sub" || g.Excluded[0].Reason != gatepkg.ReasonNestedRepo {
		t.Fatalf("moved submodule: gate %+v", g)
	}
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Phase != fact.PhaseApplied {
		t.Fatalf("moved submodule: apply phase %s (%s)", pr.Run.Phase, pr.Run.WaitReason)
	}
	if got := w.repo.Git("rev-parse", "HEAD:vendor/sub"); got != gitlink || w.file("HEAD", "src/t07.txt") != "3+4=7" {
		t.Fatalf("moved submodule: target's submodule at %s (was %s)", got, gitlink)
	}
}
