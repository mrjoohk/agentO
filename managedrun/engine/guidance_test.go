package engine_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/finalpkg"
	"github.com/aoagents/agent-orchestrator/managedrun/guidance"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// guidanceDocs keeps a project's guidance documents in a directory that is
// neither the repository nor below the work trees, and resolves them the
// way a host does: read the files now, build the snapshot.
type guidanceDocs struct {
	dir   string
	names []string
	reads int
}

func newGuidanceDocs(t *testing.T, docs ...string) *guidanceDocs {
	t.Helper()
	g := &guidanceDocs{dir: t.TempDir()}
	for i := 0; i+1 < len(docs); i += 2 {
		g.names = append(g.names, docs[i])
		g.write(t, docs[i], docs[i+1])
	}
	return g
}

func (g *guidanceDocs) write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(g.dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (g *guidanceDocs) resolve(context.Context) (guidance.Snapshot, bool, error) {
	g.reads++
	var docs []guidance.Doc
	for _, n := range g.names {
		b, err := os.ReadFile(filepath.Join(g.dir, n))
		if err != nil {
			return guidance.Snapshot{}, false, errors.New(n + " cannot be read")
		}
		docs = append(docs, guidance.Doc{ID: n, Content: b})
	}
	return guidance.Build(docs, 0), len(docs) > 0, nil
}

var echoedDigest = regexp.MustCompile(`"rules_digest":"(sha256:[0-9a-f]{64})"`)

// echoing is a worker that does what the instruction says: it copies the
// digest of the report format into its report. seen collects the
// instructions it was given.
func echoing(files map[string]string, seen *[]engine.WorkerRequest) script {
	return func(_ int, req engine.WorkerRequest) engine.WorkerOutcome {
		*seen = append(*seen, req)
		writes(files)(req)
		out := engine.WorkerOutcome{Status: fact.ReportDone, Summary: "done", DurationMS: 60_000}
		if m := echoedDigest.FindStringSubmatch(req.Instruction); m != nil {
			out.RulesDigest = m[1]
		}
		return out
	}
}

func guidedWorld(t *testing.T, g *guidanceDocs) *world {
	t.Helper()
	w := newWorld(t, 0, nil)
	w.guidance = g.resolve
	w.c = w.controller(w.repo.Runner)
	return w
}

// AT07: a run pins the guidance documents as they are when it is created.
// Its worker's tree is not below the documents, and the worker still gets
// their text and echoes exactly the digest of the snapshot: the hash of
// each document as read, in order.
func TestE2EGuidancePinnedForAWorktreeOutsideTheRoot(t *testing.T) {
	global, project := "# Common rules\r\nNever push.\r\n", "# Project rules\nSums go in src/.\n"
	g := newGuidanceDocs(t, "GLOBAL_RULES.md", global, "PROJECT_RULES.md", project)
	w := guidedWorld(t, g)
	var seen []engine.WorkerRequest
	w.worker.scripts["T01"] = echoing(map[string]string{"src/t01.txt": "2+2=4\n"}, &seen)
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))

	fs, _ := w.facts.List(ctx, run, 0)
	if fs[0].Type != fact.RunCreated || fs[1].Type != fact.GuidancePinned || fs[2].Type != fact.PlanProposed {
		t.Fatalf("creation facts: %s %s %s", fs[0].Type, fs[1].Type, fs[2].Type)
	}
	pin := payload[fact.GuidancePinnedPayload](t, fs[1])
	want := guidance.Build([]guidance.Doc{{ID: "GLOBAL_RULES.md", Content: []byte(global)}, {ID: "PROJECT_RULES.md", Content: []byte(project)}}, 0)
	if pin.Digest != want.Digest || !pin.Digest.Valid() || pin.Text != want.Text || len(pin.Sources) != 2 ||
		pin.Sources[0].Digest != digest.OfBytes([]byte(global)) || pin.Sources[1].ID != "PROJECT_RULES.md" || pin.Sources[1].Digest != digest.OfBytes([]byte(project)) {
		t.Fatalf("pinned %+v", pin)
	}

	pr := w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Guidance == nil || pr.Run.Guidance.Digest != pin.Digest ||
		pr.Run.Guidance.Seq != fs[1].Seq || pr.Run.Guidance.Drift != nil || len(pr.Run.Guidance.Sources) != 2 {
		t.Fatalf("run %s guidance %+v", pr.Run.Phase, pr.Run.Guidance)
	}
	// The final package names the snapshot the work was done under: the
	// owner approves the result together with the rules it was made by.
	if pkg := packageOf(t, w, run); pkg.GuidanceDigest != pin.Digest || !finalpkg.Verify(pkg) ||
		!strings.Contains(finalpkg.Render(pkg), "지침 스냅숏 "+pin.Digest.Short()) {
		t.Fatalf("package guidance %q, pinned %s", pkg.GuidanceDigest, pin.Digest)
	}
	if len(seen) != 1 {
		t.Fatalf("worker turns: %d", len(seen))
	}
	// The work tree is not below the documents and does not hold them.
	if rel, err := filepath.Rel(g.dir, seen[0].Workspace); err == nil && !strings.HasPrefix(rel, "..") {
		t.Fatalf("the work tree %s is below the guidance root %s", seen[0].Workspace, g.dir)
	}
	if _, err := os.Stat(filepath.Join(seen[0].Workspace, "GLOBAL_RULES.md")); err == nil {
		t.Fatal("the guidance document was copied into the work tree")
	}
	ins := seen[0].Instruction
	if !strings.Contains(ins, "## 프로젝트 지침") || !strings.Contains(ins, "### GLOBAL_RULES.md\n# Common rules\nNever push.\n") ||
		!strings.Contains(ins, "### PROJECT_RULES.md\n# Project rules\nSums go in src/.\n") || !strings.Contains(ins, `"rules_digest":"`+string(pin.Digest)+`"`) {
		t.Fatalf("instruction without the pinned guidance:\n%s", ins)
	}
	// The reviewer judges the change with the documents the worker was told
	// to follow: the same snapshot, text and digest. Its work tree does not
	// hold them either.
	if len(w.reviewer.calls) != 1 {
		t.Fatalf("reviews: %d", len(w.reviewer.calls))
	}
	rv := w.reviewer.calls[0]
	if rb := review.RenderBrief(rv.Brief); rv.Brief.Guidance != pin.Text || rv.Brief.GuidanceDigest != pin.Digest ||
		!strings.Contains(rb, "## Project guidance") || !strings.Contains(rb, "(digest `"+string(pin.Digest)+"`)") ||
		!strings.Contains(rb, "### GLOBAL_RULES.md\n# Common rules\nNever push.\n") ||
		!strings.Contains(rb, "### PROJECT_RULES.md\n# Project rules\nSums go in src/.\n") {
		t.Fatalf("review brief without the pinned guidance:\n%s", rb)
	}
	if _, err := os.Stat(filepath.Join(rv.Workspace, "GLOBAL_RULES.md")); err == nil {
		t.Fatal("the guidance document was copied into the review work tree")
	}
	// The digest of the run, not the fixed one of the host, decided the adoption.
	ad := w.factsOf(run, fact.AdoptionDecided)
	rep := w.factsOf(run, fact.CompletionReported)
	if len(ad) != 1 || !payload[fact.AdoptionDecidedPayload](t, ad[0]).Adopt || payload[fact.CompletionReportedPayload](t, rep[0]).RulesDigest != string(pin.Digest) {
		t.Fatalf("adoption %+v", ad)
	}
}

// A worker that echoes another digest than the run's snapshot (here the
// host's fixed one) has not confirmed the guidance: no adoption.
func TestE2EGuidanceDigestOfAnotherSnapshotIsNotAccepted(t *testing.T) {
	w := guidedWorld(t, newGuidanceDocs(t, "PROJECT_RULES.md", "Sums go in src/.\n"))
	w.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"})) // echoes rulesDigest
	run := w.start(w.plan(task("T01", "add", "src/t01.txt")))
	pr := w.settle(run)
	ad := w.factsOf(run, fact.AdoptionDecided)
	if len(ad) != 1 || payload[fact.AdoptionDecidedPayload](t, ad[0]).Adopt || pr.Task("T01").State != fact.StateHeld {
		t.Fatalf("adoption must be refused: %+v", pr.Task("T01"))
	}
}

// AT08, AT56 (guidance): a document changed while the run is open. The run
// records a notice naming the document and goes on with its snapshot: the
// worker gets the pinned text and digest, nothing is held or stale. When
// the documents are what was pinned again the notice is gone; a document
// that cannot be read is a notice with the reason. The next run pins what
// is there then.
func TestE2EGuidanceChangeIsANoticeAndTheRunKeepsItsSnapshot(t *testing.T) {
	g := newGuidanceDocs(t, "GLOBAL_RULES.md", "Never push.\n", "PROJECT_RULES.md", "Sums go in src/.\n")
	w := guidedWorld(t, g)
	var seen []engine.WorkerRequest
	w.worker.scripts["T01"] = echoing(map[string]string{"src/t01.txt": "2+2=4\n"}, &seen)
	p := w.plan(task("T01", "add", "src/t01.txt"))
	run, pr := w.create(p)
	pinnedDigest := pr.Run.Guidance.Digest

	// Changed before the plan is approved: the owner sees it while deciding.
	g.write(t, "PROJECT_RULES.md", "Sums go in lib/.\n")
	pr = w.settle(run)
	drifts := w.factsOf(run, fact.GuidanceDrifted)
	if len(drifts) != 1 || pr.Run.Phase != fact.PhaseAwaitingPlanApproval || pr.Run.Guidance.Drift == nil ||
		!reflect.DeepEqual(pr.Run.Guidance.Drift.Changed, []string{"PROJECT_RULES.md"}) || pr.Run.Guidance.Drift.Current == pinnedDigest ||
		pr.Run.Guidance.Digest != pinnedDigest || len(pr.Run.BlockedReasons) != 0 {
		t.Fatalf("drift before approval: %+v, blocked %v, %d facts", pr.Run.Guidance, pr.Run.BlockedReasons, len(drifts))
	}
	if d := payload[fact.GuidanceDriftedPayload](t, drifts[0]); d.Pinned != pinnedDigest || d.Current != pr.Run.Guidance.Drift.Current || d.Reason != "" {
		t.Fatalf("drift fact %+v", d)
	}
	// Seen once, recorded once.
	w.settle(run)
	if n := len(w.factsOf(run, fact.GuidanceDrifted)); n != 1 {
		t.Fatalf("the same change was recorded %d times", n)
	}

	if _, err := w.c.ApprovePlan(ctx, "owner", engine.ApprovePlanCmd{ID: "approve", RunID: run, PlanDigest: pr.Run.PlanDigest,
		RequestRevision: pr.Run.RequestRevision, OwnerPolicyVersion: pr.Run.OwnerPolicyVersion}); err != nil {
		t.Fatal(err)
	}
	pr = w.settle(run)
	if pr.Run.Phase != fact.PhaseAwaitingApplyApproval || pr.Run.Guidance.Drift == nil || len(seen) != 1 {
		t.Fatalf("the run did not go on with its snapshot: %s %+v, %d turns", pr.Run.Phase, pr.Run.Guidance, len(seen))
	}
	if ins := seen[0].Instruction; !strings.Contains(ins, "Sums go in src/.") || strings.Contains(ins, "Sums go in lib/.") ||
		!strings.Contains(ins, `"rules_digest":"`+string(pinnedDigest)+`"`) {
		t.Fatalf("the worker did not get the pinned guidance:\n%s", ins)
	}
	if ad := w.factsOf(run, fact.AdoptionDecided); len(ad) != 1 || !payload[fact.AdoptionDecidedPayload](t, ad[0]).Adopt {
		t.Fatalf("adoption %+v", ad)
	}
	if n := len(w.factsOf(run, fact.StaleMarked)) + len(w.factsOf(run, fact.HoldRaised)); n != 0 {
		t.Fatalf("a guidance change made %d stale or hold facts", n)
	}

	// Back to what was pinned: the notice is gone.
	g.write(t, "PROJECT_RULES.md", "Sums go in src/.\n")
	if pr = w.settle(run); pr.Run.Guidance.Drift != nil || len(w.factsOf(run, fact.GuidanceDrifted)) != 2 {
		t.Fatalf("drift after the documents are back: %+v", pr.Run.Guidance.Drift)
	}
	// A document that cannot be read.
	if err := os.Remove(filepath.Join(g.dir, "GLOBAL_RULES.md")); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); pr.Run.Guidance.Drift == nil || pr.Run.Guidance.Drift.Current != "" || !strings.Contains(pr.Run.Guidance.Drift.Reason, "GLOBAL_RULES.md cannot be read") {
		t.Fatalf("unreadable document: %+v", pr.Run.Guidance.Drift)
	}
	w.settle(run)
	if n := len(w.factsOf(run, fact.GuidanceDrifted)); n != 3 {
		t.Fatalf("drift facts: %d", n)
	}

	// A finished run is not watched any more; the next run pins what is there.
	g.write(t, "GLOBAL_RULES.md", "Never push. Never deploy.\n")
	if err := w.approveApply(run, ""); err != nil {
		t.Fatal(err)
	}
	if pr = w.settle(run); !pr.Run.Applied {
		t.Fatalf("apply: %+v", pr.Run)
	}
	reads := g.reads
	w.settle(run)
	if g.reads != reads {
		t.Fatal("an applied run still reads the guidance documents")
	}
	p2 := w.plan(task("T01", "add more", "src/t02.txt"))
	p2.Base.ExpectedTargetSHA = w.repo.Head()
	_, pr2 := w.create(p2)
	if pr2.Run.Guidance == nil || pr2.Run.Guidance.Digest == pinnedDigest || pr2.Run.Guidance.Drift != nil {
		t.Fatalf("the next run's guidance: %+v", pr2.Run.Guidance)
	}
}

// A run whose guidance documents cannot be read is not created: nothing is
// recorded, and the error names the document.
func TestCreateRunNeedsReadableGuidance(t *testing.T) {
	g := newGuidanceDocs(t, "PROJECT_RULES.md", "x\n")
	w := guidedWorld(t, g)
	if err := os.Remove(filepath.Join(g.dir, "PROJECT_RULES.md")); err != nil {
		t.Fatal(err)
	}
	p := w.plan(task("T01", "add", "src/t01.txt"))
	raw := mustMarshal(t, p)
	_, _, err := w.c.CreateRun(ctx, "owner", engine.CreateRunInput{RunID: "run-g", ProjectID: "proj", Plan: raw, Requirements: reqIDs(p)})
	if !errors.Is(err, engine.ErrInvalidCommand) || !strings.Contains(err.Error(), "PROJECT_RULES.md cannot be read") {
		t.Fatalf("create: %v", err)
	}
	if fs, _ := w.facts.List(ctx, "run-g", 0); len(fs) != 0 {
		t.Fatalf("a refused create recorded %d facts", len(fs))
	}
	// A project without guidance documents pins nothing and uses the host's fixed digest.
	w2 := newWorld(t, 0, nil)
	w2.worker.scripts["T01"] = done(writes(map[string]string{"src/t01.txt": "2+2=4\n"}))
	run := w2.start(w2.plan(task("T01", "add", "src/t01.txt")))
	if pr := w2.settle(run); pr.Run.Guidance != nil || pr.Run.Phase != fact.PhaseAwaitingApplyApproval || len(w2.factsOf(run, fact.GuidancePinned)) != 0 {
		t.Fatalf("a run without guidance: %+v %s", pr.Run.Guidance, pr.Run.Phase)
	}
}
