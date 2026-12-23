package engine_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/envguard"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/finalpkg"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// TestE2ESingleTaskToApply is the first vertical slice of draft 18.3:
// plan -> approval -> worker -> real validation -> independent review ->
// integration -> final validation -> final approval -> local apply.
func TestE2ESingleTaskToApply(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	p := w.plan(task("T01", "add the 2+2 case", "src/t01.txt"))
	run := w.start(p)

	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval {
		t.Fatalf("phase %s (%s); tasks %+v", pr.Run.Phase, pr.Run.WaitReason, pr.Tasks)
	}
	if got := pr.Task("T01").State; got != fact.StateIntegrated {
		t.Fatalf("T01 %s", got)
	}
	// The worker ran with the managed environment.
	sends := w.worker.sends("T01")
	if len(sends) != 1 || sends[0].Kind != "start" || !strings.Contains(sends[0].Instruction, "git push") {
		t.Fatalf("worker sends: %+v", sends)
	}
	if vs := envguard.Verify(sends[0].Env); len(vs) != 0 {
		t.Fatalf("worker environment: %+v", vs)
	}
	// The reviewer got its own snapshot work tree.
	if len(w.reviewer.calls) != 1 || w.reviewer.calls[0].Workspace == sends[0].Workspace {
		t.Fatalf("review: %+v", w.reviewer.calls)
	}
	// Final package: digest verifies, risk summary is explicit.
	var pkg finalpkg.Package
	if err := json.Unmarshal(w.factsOf(run, fact.FinalPackageBuilt)[0].Payload, &struct {
		Package *finalpkg.Package `json:"package"`
	}{&pkg}); err != nil {
		t.Fatal(err)
	}
	if !finalpkg.Verify(pkg) || pkg.Tip != pr.Run.Manifest.Tip || len(pkg.Items) != 1 {
		t.Fatalf("package: %+v", pkg)
	}
	if strings.Count(finalpkg.Render(pkg), "없음") < 8 {
		t.Fatalf("render:\n%s", finalpkg.Render(pkg))
	}
	// A project without guidance documents: the package names no snapshot,
	// and does not carry the field at all (its digest is what it always was).
	if raw := string(w.factsOf(run, fact.FinalPackageBuilt)[0].Payload); pkg.GuidanceDigest != "" || strings.Contains(raw, "guidance_digest") ||
		!strings.Contains(finalpkg.Render(pkg), "지침 스냅숏 없음") {
		t.Fatalf("package of a run without guidance: %s", raw)
	}
	// Nor does the reviewer's brief.
	if w.reviewer.calls[0].Git == nil {
		t.Fatal("the reviewer's adapter has no git to read the change with")
	}
	if b := w.reviewer.calls[0].Brief; b.Guidance != "" || b.GuidanceDigest != "" || strings.Contains(review.RenderBrief(b), "guidance") {
		t.Fatalf("review brief of a run without guidance:\n%s", review.RenderBrief(b))
	}
	// The integration tree equals the candidate tree, so its validation is
	// reused; the final validation runs again in a clean work tree (AT46).
	var iv []fact.ValidationPayload
	for _, f := range w.factsOf(run, fact.IntegrationValidated) {
		var pl fact.ValidationPayload
		_ = json.Unmarshal(f.Payload, &pl)
		iv = append(iv, pl)
	}
	if len(iv) != 2 || iv[0].Final || iv[0].ReusedFrom == "" || !iv[1].Final || iv[1].ReusedFrom != "" {
		t.Fatalf("integration validations: %+v", iv)
	}
	// Nothing touched main before approval.
	if w.repo.Head() != w.base {
		t.Fatal("main moved before apply approval")
	}
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseApplied {
		t.Fatalf("phase %s %s", pr.Run.Phase, pr.Run.WaitReason)
	}
	head := w.repo.Head()
	if head != pr.Run.Manifest.Tip || w.file("HEAD", "src/t01.txt") != "2+2=4" {
		t.Fatalf("main %s, tip %s", head, pr.Run.Manifest.Tip)
	}
	msg := w.repo.Git("log", "-1", "--format=%B", "HEAD")
	for _, want := range []string{"AO-Run: " + run, "AO-Task: T01", "AO-Req: REQ-01"} {
		if !strings.Contains(msg, want) {
			t.Errorf("commit message lacks %q:\n%s", want, msg)
		}
	}
	// Evidence refs survive work tree removal and gc (AT55).
	refs := w.repo.Git("for-each-ref", "--format=%(refname)", "refs/ao/runs/"+run+"/")
	if !strings.Contains(refs, "/snapshots/T01/") || !strings.Contains(refs, "/integration") || !strings.Contains(refs, "/applied") {
		t.Fatalf("refs: %s", refs)
	}
	w.repo.Git("worktree", "prune")
	w.repo.Git("gc", "-q", "--prune=now")
	snap := w.factsOf(run, fact.CandidateFrozen)[0]
	var cf fact.CandidateFrozenPayload
	_ = json.Unmarshal(snap.Payload, &cf)
	if w.repo.Git("cat-file", "-t", cf.Commit) != "commit" {
		t.Fatal("snapshot commit lost after gc")
	}
}

func TestE2ENoApprovalNoDispatch(t *testing.T) {
	w := newWorld(t, 0, nil)
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	p := w.plan(task("T01", "add", "src/t01.txt"))
	raw, _ := json.Marshal(p)
	run, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	if err != nil {
		t.Fatal(err)
	}
	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingPlanApproval || len(w.worker.sent) != 0 || len(w.factsOf(run, fact.DispatchReserved)) != 0 {
		t.Fatalf("dispatch without approval: %+v", pr.Run)
	}
	if _, err := os.Stat(filepath.Join(w.dataDir, "worktrees")); !os.IsNotExist(err) {
		t.Fatal("work trees were created without approval")
	}
}
