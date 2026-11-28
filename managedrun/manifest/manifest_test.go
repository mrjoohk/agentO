package manifest_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
	"github.com/aoagents/agent-orchestrator/managedrun/manifest"
)

var ctx = context.Background()

type world struct {
	r    *gittest.Repo
	g    manifest.Integrator
	base string
}

func newWorld(t *testing.T) world {
	r := gittest.New(t)
	r.Write("shared.txt", "a\nb\nc\n")
	r.Write("api/contract.go", "package api\n")
	base := r.Commit("base")
	return world{r: r, g: manifest.Integrator{Git: r.Runner, Repo: r.Dir}, base: base}
}

var t0 = time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)

// candidate makes a commit on top of from that writes files, like a frozen
// candidate whose parent is the attempt base.
func (w world) candidate(t *testing.T, task, from string, files map[string]string, n int) manifest.Item {
	t.Helper()
	w.r.Git("checkout", "-q", "--detach", from)
	for p, c := range files {
		w.r.Write(p, c)
	}
	c := w.r.Commit(task)
	w.r.Git("checkout", "-q", "main")
	return manifest.Item{TaskID: task, AttemptID: task + "-a1", Snapshot: c, SnapshotBase: from, Goal: "goal of " + task,
		Reqs: []string{"REQ-002", "REQ-001"}, AdoptedAt: t0.Add(time.Duration(n) * time.Minute)}
}

func content(t *testing.T, w world, commit, path string) string {
	t.Helper()
	return w.r.Git("show", commit+":"+path)
}

func TestAppendTwoIndependent(t *testing.T) {
	w := newWorld(t)
	m := manifest.Manifest{RunID: "r1", Base: w.base}
	a := w.candidate(t, "T01", w.base, map[string]string{"a.txt": "A\n"}, 1)
	b := w.candidate(t, "T02", w.base, map[string]string{"b.txt": "B\n"}, 2)
	m1, err := w.g.Append(ctx, m, a)
	if err != nil {
		t.Fatal(err)
	}
	m2, err := w.g.Append(ctx, m1, b)
	if err != nil {
		t.Fatal(err)
	}
	if m2.Version != 2 || len(m2.Items) != 2 || content(t, w, m2.Tip, "a.txt") != "A" || content(t, w, m2.Tip, "b.txt") != "B" {
		t.Fatalf("manifest: %+v", m2)
	}
	if parent := w.r.Git("rev-parse", m2.Tip+"^"); parent != m1.Tip {
		t.Fatal("items are stacked one commit each")
	}
	if grand := w.r.Git("rev-parse", m2.Tip+"^^"); grand != w.base {
		t.Fatal("first item sits on the base")
	}
	if m2.Tree != w.r.Git("rev-parse", m2.Tip+"^{tree}") {
		t.Fatal("tree mismatch")
	}
	if _, err := w.g.Append(ctx, m2, a); err == nil {
		t.Fatal("same task twice must use Replace")
	}
}

func TestAppendConflict(t *testing.T) {
	w := newWorld(t)
	m := manifest.Manifest{RunID: "r1", Base: w.base}
	a := w.candidate(t, "T01", w.base, map[string]string{"shared.txt": "A\nb\nc\n"}, 1)
	b := w.candidate(t, "T02", w.base, map[string]string{"shared.txt": "Z\nb\nc\n"}, 2)
	m1, _ := w.g.Append(ctx, m, a)
	m2, err := w.g.Append(ctx, m1, b)
	var ce *manifest.ConflictError
	if !errors.As(err, &ce) || ce.TaskID != "T02" || !errors.Is(err, gitx.ErrConflict) {
		t.Fatalf("want conflict for T02: %v", err)
	}
	if m2.Version != m1.Version || m2.Tip != m1.Tip {
		t.Fatal("manifest must not change on conflict")
	}
}

func TestRemoveRebuilds(t *testing.T) {
	w := newWorld(t)
	m := manifest.Manifest{RunID: "r1", Base: w.base}
	a := w.candidate(t, "T01", w.base, map[string]string{"a.txt": "A\n"}, 1)
	b := w.candidate(t, "T02", w.base, map[string]string{"b.txt": "B\n"}, 2)
	m1, _ := w.g.Append(ctx, m, a)
	m2, _ := w.g.Append(ctx, m1, b)
	m3, err := w.g.Remove(ctx, m2, "T01")
	if err != nil {
		t.Fatal(err)
	}
	if m3.Version != 3 || len(m3.Items) != 1 || m3.Items[0].TaskID != "T02" {
		t.Fatalf("remove: %+v", m3)
	}
	if out, _ := w.r.Runner.Run(ctx, gitx.Cmd{Dir: w.r.Dir, Args: []string{"cat-file", "-e", m3.Tip + ":a.txt"}}); out.Code == 0 {
		// cat-file -e exits 128 with an error, so reaching here with code 0 means the file exists
		t.Fatal("removed item's file still present")
	}
	m4, err := w.g.Remove(ctx, m3, "T02")
	if err != nil || m4.Tip != "" || m4.CurrentTip() != w.base || m4.Tree != w.r.Git("rev-parse", w.base+"^{tree}") {
		t.Fatalf("empty manifest: %+v %v", m4, err)
	}
}

func TestReplaceRebuilds(t *testing.T) {
	w := newWorld(t)
	m := manifest.Manifest{RunID: "r1", Base: w.base}
	a := w.candidate(t, "T01", w.base, map[string]string{"a.txt": "A1\n"}, 1)
	b := w.candidate(t, "T02", w.base, map[string]string{"b.txt": "B\n"}, 2)
	m1, _ := w.g.Append(ctx, m, a)
	m2, _ := w.g.Append(ctx, m1, b)
	a2 := w.candidate(t, "T01", m2.Tip, map[string]string{"a.txt": "A2\n"}, 3)
	a2.AttemptID = "T01-a2"
	m3, err := w.g.Replace(ctx, m2, a2)
	if err != nil {
		t.Fatal(err)
	}
	if content(t, w, m3.Tip, "a.txt") != "A2" || m3.Items[0].TaskID != "T01" || content(t, w, m3.Tip, "b.txt") != "B" {
		t.Fatalf("replace: %+v", m3)
	}
}

func TestRebuildReproducible(t *testing.T) {
	w := newWorld(t)
	m := manifest.Manifest{RunID: "r1", Base: w.base}
	a := w.candidate(t, "T01", w.base, map[string]string{"a.txt": "A\n"}, 1)
	b := w.candidate(t, "T02", w.base, map[string]string{"b.txt": "B\n"}, 2)
	m1, _ := w.g.Append(ctx, m, a)
	m2, _ := w.g.Append(ctx, m1, b)
	again, err := w.g.Rebuild(ctx, m2, w.base, m2.Items)
	if err != nil {
		t.Fatal(err)
	}
	if again.Tip != m2.Tip || again.Items[0].Commit != m2.Items[0].Commit {
		t.Fatalf("rebuild of the same items is not reproducible: %s vs %s", again.Tip, m2.Tip)
	}
}

func TestTrailers(t *testing.T) {
	w := newWorld(t)
	a := w.candidate(t, "T01", w.base, map[string]string{"a.txt": "A\n"}, 1)
	m1, _ := w.g.Append(ctx, manifest.Manifest{RunID: "r1", Base: w.base}, a)
	msg := w.r.Git("log", "-1", "--format=%B", m1.Tip)
	res, err := w.r.Runner.Run(ctx, gitx.Cmd{Dir: w.r.Dir, Args: []string{"interpret-trailers", "--parse"}, Stdin: []byte(msg)})
	if err != nil {
		t.Fatal(err)
	}
	got := string(res.Stdout)
	for _, want := range []string{"AO-Run: r1", "AO-Task: T01", "AO-Attempt: T01-a1", "AO-Snapshot: " + a.Snapshot, "AO-Req: REQ-001, REQ-002"} {
		if !strings.Contains(got, want) {
			t.Errorf("trailers lack %q:\n%s", want, got)
		}
	}
	want := fmt.Sprintf("AO managed run <managed-run@ao.local> %d", t0.Add(time.Minute).Unix())
	if author := w.r.Git("log", "-1", "--format=%an <%ae> %at", m1.Tip); author != want {
		t.Fatalf("author: %s", author)
	}
}

func TestContractDigest(t *testing.T) {
	w := newWorld(t)
	same := w.candidate(t, "T01", w.base, map[string]string{"impl/x.go": "package impl\n"}, 1)
	changed := w.candidate(t, "T01", w.base, map[string]string{"api/contract.go": "package api\n\nfunc New() {}\n"}, 2)
	d0, err := manifest.ContractDigest(ctx, w.r.Runner, w.r.Dir, w.base, []string{"api/**"}, false)
	if err != nil {
		t.Fatal(err)
	}
	d1, _ := manifest.ContractDigest(ctx, w.r.Runner, w.r.Dir, same.Snapshot, []string{"api/**"}, false)
	d2, _ := manifest.ContractDigest(ctx, w.r.Runner, w.r.Dir, changed.Snapshot, []string{"api/**"}, false)
	if d0 != d1 || d0 == d2 {
		t.Fatalf("contract digests: %s %s %s", d0, d1, d2)
	}
}
