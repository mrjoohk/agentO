package apply_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/apply"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
)

var ctx = context.Background()

// final makes a commit on top of main without moving main.
func final(t *testing.T, r *gittest.Repo, files map[string]string) (old, nw string) {
	t.Helper()
	old = r.Head()
	r.Git("checkout", "-q", "--detach")
	for p, c := range files {
		r.Write(p, c)
	}
	nw = r.Commit("final")
	r.Git("checkout", "-q", "main")
	return old, nw
}

func TestApplyA1(t *testing.T) {
	r := gittest.New(t)
	r.Write("other.txt", "user\n")
	r.Commit("user file")
	old, nw := final(t, r, map[string]string{"src/a.go": "package a\n"})
	r.Write("other.txt", "user edit in progress\n") // unrelated dirty file
	res, err := apply.Applier{Git: r.Runner}.Apply(ctx, apply.Request{Repo: r.Dir, TargetRef: "refs/heads/main", ExpectedOld: old, New: nw, Mode: apply.ModeAuto})
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != apply.ModeA1 || !res.Verified || r.Head() != nw {
		t.Fatalf("A1: %+v", res)
	}
	if got := r.Git("show", ":other.txt"); got != "user" {
		t.Fatal("index of the user's file changed")
	}
	if !strings.Contains(r.Git("status", "--porcelain"), "other.txt") {
		t.Fatal("user's dirty file must stay dirty")
	}
}

func TestApplyA2(t *testing.T) {
	r := gittest.New(t)
	old, nw := final(t, r, map[string]string{"a.txt": "a\n"})
	r.Git("checkout", "-q", "--detach") // main checked out nowhere
	res, err := apply.Applier{Git: r.Runner}.Apply(ctx, apply.Request{Repo: r.Dir, TargetRef: "refs/heads/main", ExpectedOld: old, New: nw})
	if err != nil || res.Mode != apply.ModeA2 || !res.Verified {
		t.Fatalf("A2: %+v %v", res, err)
	}
	if r.Git("rev-parse", "main") != nw {
		t.Fatal("ref not updated")
	}
}

func TestApplyA3(t *testing.T) {
	r := gittest.New(t)
	old, nw := final(t, r, map[string]string{"a.txt": "a\n"})
	res, err := apply.Applier{Git: r.Runner}.Apply(ctx, apply.Request{Repo: r.Dir, TargetRef: "refs/heads/main", ExpectedOld: old, New: nw,
		Mode: apply.ModeA3, ResultBranch: "refs/heads/ao/result/r1"})
	if err != nil || !res.Verified || r.Git("rev-parse", "ao/result/r1") != nw || r.Head() != old {
		t.Fatalf("A3: %+v %v", res, err)
	}
}

func TestApplyStaleTarget(t *testing.T) {
	r := gittest.New(t)
	old, nw := final(t, r, map[string]string{"a.txt": "a\n"})
	r.Write("b.txt", "user commit\n")
	moved := r.Commit("user moved main")
	_, err := apply.Applier{Git: r.Runner}.Apply(ctx, apply.Request{Repo: r.Dir, TargetRef: "refs/heads/main", ExpectedOld: old, New: nw})
	if !errors.Is(err, apply.ErrStalePrecondition) || r.Head() != moved {
		t.Fatalf("stale: %v", err)
	}
}

func TestApplyDirtyOverlap(t *testing.T) {
	r := gittest.New(t)
	old, nw := final(t, r, map[string]string{"README.md": "# final\n"})
	r.Write("README.md", "# my unsaved work\n")
	res, err := apply.Applier{Git: r.Runner}.Apply(ctx, apply.Request{Repo: r.Dir, TargetRef: "refs/heads/main", ExpectedOld: old, New: nw})
	if !errors.Is(err, apply.ErrPrecheck) || res.Suggestion != apply.ModeA3 || r.Head() != old {
		t.Fatalf("dirty overlap: %+v %v", res, err)
	}
	if !strings.Contains(r.Git("diff"), "my unsaved work") {
		t.Fatal("user's change lost")
	}
}

func TestApplyLocked(t *testing.T) {
	r := gittest.New(t)
	old, nw := final(t, r, map[string]string{"README.md": "# final\n"})
	probe := func(path string) error {
		if strings.HasSuffix(path, "README.md") {
			return errors.New("sharing violation")
		}
		return nil
	}
	_, err := apply.Applier{Git: r.Runner}.Apply(ctx, apply.Request{Repo: r.Dir, TargetRef: "refs/heads/main", ExpectedOld: old, New: nw, LockProbe: probe})
	if !errors.Is(err, apply.ErrPrecheck) || !strings.Contains(err.Error(), "locked") || r.Head() != old {
		t.Fatalf("locked: %v", err)
	}
}

func TestApplyAutoRejectsA2WhenCheckedOut(t *testing.T) {
	r := gittest.New(t)
	old, nw := final(t, r, map[string]string{"a.txt": "a\n"})
	_, err := apply.Applier{Git: r.Runner}.Apply(ctx, apply.Request{Repo: r.Dir, TargetRef: "refs/heads/main", ExpectedOld: old, New: nw, Mode: apply.ModeA2})
	if !errors.Is(err, apply.ErrMode) || r.Head() != old {
		t.Fatalf("A2 on a checked-out branch: %v", err)
	}
}

// An ignored file of the user where the result adds a file stops A1 before
// anything moves; it is not overwritten (review G7).
func TestApplyIgnoredFileInTheWay(t *testing.T) {
	r := gittest.New(t)
	r.Write(".gitignore", "config/local.json\n")
	r.Commit("ignore local config")
	old := r.Head()
	r.Git("checkout", "-q", "--detach")
	r.Write("config/local.json", "{\"from\": \"result\"}\n")
	r.Git("add", "-f", "config/local.json")
	nw := r.Commit("final")
	r.Git("checkout", "-q", "main")
	r.Write("config/local.json", "{\"mine\": true}\n")
	_, err := apply.Applier{Git: r.Runner}.Apply(ctx, apply.Request{Repo: r.Dir, TargetRef: "refs/heads/main", ExpectedOld: old, New: nw})
	if !errors.Is(err, apply.ErrPrecheck) || r.Head() != old {
		t.Fatalf("ignored file in the way: %v", err)
	}
	if got := r.Read("config/local.json"); got != "{\"mine\": true}\n" {
		t.Fatalf("the user's file changed: %q", got)
	}
}

// Changed paths are not pathspecs: "pages/[id].tsx" does not match the
// user's dirty "pages/i.tsx" in the post-check (review G8).
func TestApplyGlobLikePaths(t *testing.T) {
	r := gittest.New(t)
	r.Write("pages/i.tsx", "user\n")
	r.Commit("user page")
	old, nw := final(t, r, map[string]string{"pages/[id].tsx": "export default 1\n"})
	r.Write("pages/i.tsx", "user edit in progress\n")
	res, err := apply.Applier{Git: r.Runner}.Apply(ctx, apply.Request{Repo: r.Dir, TargetRef: "refs/heads/main", ExpectedOld: old, New: nw})
	if err != nil || !res.Verified || r.Head() != nw {
		t.Fatalf("glob-like path: %+v %v", res, err)
	}
}
