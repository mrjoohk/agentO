package gitx_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/internal/gittest"
)

var ctx = context.Background()

type fakeRunner struct{ out string }

func (f fakeRunner) Run(_ context.Context, c gitx.Cmd) (gitx.Result, error) {
	return gitx.Result{Stdout: []byte(f.out)}, nil
}

func TestParseVersion(t *testing.T) {
	cases := map[string][3]int{
		"git version 2.43.0":                 {2, 43, 0},
		"git version 2.45.1.windows.1":       {2, 45, 1},
		"git version 2.39.3 (Apple Git-146)": {2, 39, 3},
		"2.40.0":                             {2, 40, 0},
		"git version 2.50.0-rc1":             {2, 50, 0},
	}
	for in, want := range cases {
		v, err := gitx.ParseVersion(in)
		if err != nil || [3]int{v.Major, v.Minor, v.Patch} != want {
			t.Errorf("%q: got %+v %v", in, v, err)
		}
	}
	if _, err := gitx.ParseVersion("nonsense"); err == nil {
		t.Error("nonsense must fail")
	}
}

func TestCheckVersion(t *testing.T) {
	if _, err := gitx.CheckVersion(ctx, fakeRunner{"git version 2.39.2"}, gitx.MinVersion); !errors.Is(err, gitx.ErrGitTooOld) {
		t.Fatalf("want ErrGitTooOld, got %v", err)
	}
	if _, err := gitx.CheckVersion(ctx, fakeRunner{"git version 2.45.1.windows.1"}, gitx.MinVersion); err != nil {
		t.Fatal(err)
	}
	if _, err := gitx.CheckVersion(ctx, gittest.Runner(t), gitx.MinVersion); err != nil {
		t.Fatalf("this test machine's git: %v", err)
	}
}

func TestExecRunnerExitError(t *testing.T) {
	r := gittest.New(t)
	_, err := r.Runner.Run(ctx, gitx.Cmd{Dir: r.Dir, Args: []string{"rev-parse", "--verify", "no-such-ref"}})
	var ee *gitx.ExitError
	if !errors.As(err, &ee) || ee.Code == 0 {
		t.Fatalf("want ExitError, got %v", err)
	}
	res, err := r.Runner.Run(ctx, gitx.Cmd{Dir: r.Dir, Args: []string{"rev-parse", "--verify", "--quiet", "no-such-ref"}, OK: []int{1}})
	if err != nil || res.Code != 1 {
		t.Fatalf("allowed exit code: %v %d", err, res.Code)
	}
}

// attempt makes a work tree on branch "attempt" at the current HEAD.
func attempt(t *testing.T, r *gittest.Repo) (string, string) {
	t.Helper()
	base := r.Head()
	ws := filepath.Join(t.TempDir(), "ws")
	if err := gitx.WorktreeAdd(ctx, r.Runner, r.Dir, ws, base, "attempt"); err != nil {
		t.Fatal(err)
	}
	return base, ws
}

func ident() gitx.Ident {
	return gitx.Ident{Name: "AO managed run", Email: "managed-run@ao.local", When: time.Date(2026, 10, 29, 0, 0, 0, 0, time.UTC)}
}

func files(t *testing.T, r *gittest.Repo, commit string) map[string]string {
	t.Helper()
	ents, err := gitx.ListTree(ctx, r.Runner, r.Dir, commit)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range ents {
		out[e.Path] = r.Git("cat-file", "-p", e.OID)
	}
	return out
}

func TestFreezeCommittedAndUncommitted(t *testing.T) {
	r := gittest.New(t)
	base, ws := attempt(t, r)
	gittest.WriteFile(t, ws, "src/a.go", "package a\n")
	r.GitIn(ws, "add", "-A")
	r.GitIn(ws, "commit", "-q", "-m", "worker commit")
	headBefore := r.GitIn(ws, "rev-parse", "HEAD")
	gittest.WriteFile(t, ws, "README.md", "# changed\n")
	gittest.WriteFile(t, ws, "src/b.go", "package b\n")
	statusBefore := r.GitIn(ws, "status", "--porcelain")

	res, err := gitx.FreezeCandidate(ctx, r.Runner, gitx.FreezeInput{
		Workspace: ws, Base: base, Message: "candidate\n\nAO-Task: T01\n", Author: ident(), TempDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	got := files(t, r, res.Commit)
	if got["src/a.go"] != "package a" || got["src/b.go"] != "package b" || got["README.md"] != "# changed" {
		t.Fatalf("candidate files: %v", got)
	}
	if parent := r.Git("rev-parse", res.Commit+"^"); parent != base {
		t.Fatalf("parent %s, want base %s", parent, base)
	}
	if r.GitIn(ws, "rev-parse", "HEAD") != headBefore || r.GitIn(ws, "status", "--porcelain") != statusBefore {
		t.Fatal("freeze touched the worker's HEAD or index")
	}
	if len(res.Changes) != 3 {
		t.Fatalf("changes: %+v", res.Changes)
	}
	// Same work tree, same inputs: same commit.
	res2, err := gitx.FreezeCandidate(ctx, r.Runner, gitx.FreezeInput{
		Workspace: ws, Base: base, Message: "candidate\n\nAO-Task: T01\n", Author: ident(), TempDir: t.TempDir(),
	})
	if err != nil || res2.Commit != res.Commit {
		t.Fatalf("not reproducible: %s vs %s (%v)", res.Commit, res2.Commit, err)
	}
}

func TestFreezeExcludesAndKeepsWorkerState(t *testing.T) {
	r := gittest.New(t)
	base, ws := attempt(t, r)
	gittest.WriteFile(t, ws, "README.md", "# changed\n")
	gittest.WriteFile(t, ws, ".claude/settings.local.json", "{}\n")
	gittest.WriteFile(t, ws, "keep.txt", "keep\n")
	res, err := gitx.FreezeCandidate(ctx, r.Runner, gitx.FreezeInput{
		Workspace: ws, Base: base, Message: "c\n", Author: ident(), TempDir: t.TempDir(),
		Evaluate: func(cs []gitx.Change) gitx.Decision {
			var d gitx.Decision
			for _, c := range cs {
				if !strings.HasPrefix(c.Path, ".claude/") {
					d.Include = append(d.Include, c.Path)
				}
			}
			return d
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := files(t, r, res.Commit)
	if _, ok := got[".claude/settings.local.json"]; ok {
		t.Fatal("excluded file is in the candidate")
	}
	if got["keep.txt"] != "keep" || got["README.md"] != "# changed" {
		t.Fatalf("included files: %v", got)
	}
}

func TestFreezeSecretBlocks(t *testing.T) {
	r := gittest.New(t)
	base, ws := attempt(t, r)
	gittest.WriteFile(t, ws, ".env", "TOKEN=x\n")
	res, err := gitx.FreezeCandidate(ctx, r.Runner, gitx.FreezeInput{
		Workspace: ws, Base: base, Message: "c\n", Author: ident(), TempDir: t.TempDir(),
		Evaluate: func([]gitx.Change) gitx.Decision { return gitx.Decision{Blocked: true} },
	})
	if err != nil || !res.Blocked || res.Commit != "" {
		t.Fatalf("blocked freeze: %+v %v", res, err)
	}
	if string(res.Changes[0].New) != "TOKEN=x\n" {
		t.Fatalf("gate needs the content: %+v", res.Changes)
	}
}

func TestFreezeDeletion(t *testing.T) {
	r := gittest.New(t)
	base, ws := attempt(t, r)
	if err := os.Remove(filepath.Join(ws, "README.md")); err != nil {
		t.Fatal(err)
	}
	res, err := gitx.FreezeCandidate(ctx, r.Runner, gitx.FreezeInput{Workspace: ws, Base: base, Message: "c\n", Author: ident(), TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files(t, r, res.Commit)["README.md"]; ok {
		t.Fatal("deleted file still in candidate")
	}
	if res.Changes[0].Status != gitx.ChangeDeleted || string(res.Changes[0].Old) != "# test\n" {
		t.Fatalf("deletion change: %+v", res.Changes[0])
	}
}

// The gate and the commit see the same bytes: a tracked file that the worker
// changed and then untracked with "git rm --cached" is scanned as a change,
// not skipped as a deletion and re-added from disk (review G1).
func TestFreezeRmCachedIsScanned(t *testing.T) {
	r := gittest.New(t)
	base, ws := attempt(t, r)
	gittest.WriteFile(t, ws, "README.md", "# test\nkey AKIAABCDEFGHIJKLMNOP\n")
	r.GitIn(ws, "rm", "-q", "--cached", "README.md")
	var seen gitx.Change
	res, err := gitx.FreezeCandidate(ctx, r.Runner, gitx.FreezeInput{Workspace: ws, Base: base, Message: "c\n", Author: ident(), TempDir: t.TempDir(),
		Evaluate: func(cs []gitx.Change) gitx.Decision {
			seen = cs[0]
			return gitx.Decision{Include: []string{cs[0].Path}}
		}})
	if err != nil {
		t.Fatal(err)
	}
	if seen.Status != gitx.ChangeModified || !strings.Contains(string(seen.New), "AKIA") {
		t.Fatalf("the gate must see the content: %+v", seen)
	}
	if got := files(t, r, res.Commit)["README.md"]; !strings.Contains(got, "AKIA") {
		t.Fatalf("candidate: %q", got)
	}
}

// Git for Windows defaults to core.autocrlf=true: the work tree has CRLF,
// the repository LF. The candidate stores LF (the conversion git add would
// apply to the scanned bytes), and a file whose line endings alone changed
// is not a change (review G1/G3).
func TestFreezeAutoCRLF(t *testing.T) {
	r := gittest.New(t)
	r.Write("src/a.txt", "one\ntwo\n")
	r.Write("src/b.txt", "keep\n")
	r.Commit("lf files")
	r.Git("config", "core.autocrlf", "true")
	base, ws := attempt(t, r)
	if raw, _ := os.ReadFile(filepath.Join(ws, "src", "a.txt")); string(raw) != "one\r\ntwo\r\n" {
		t.Fatalf("checkout: %q", raw)
	}
	gittest.WriteFile(t, ws, "src/a.txt", "one\r\ntwo\r\nthree\r\n")
	gittest.WriteFile(t, ws, "src/b.txt", "keep\n") // an editor that writes LF
	var seen []gitx.Change
	res, err := gitx.FreezeCandidate(ctx, r.Runner, gitx.FreezeInput{Workspace: ws, Base: base, Message: "c\n", Author: ident(), TempDir: t.TempDir(),
		Evaluate: func(cs []gitx.Change) gitx.Decision {
			seen = cs
			var inc []string
			for _, c := range cs {
				inc = append(inc, c.Path)
			}
			return gitx.Decision{Include: inc}
		}})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen[0].Path != "src/a.txt" || string(seen[0].New) != "one\r\ntwo\r\nthree\r\n" {
		t.Fatalf("changes: %+v", seen)
	}
	res2, _ := r.Runner.Run(ctx, gitx.Cmd{Dir: r.Dir, Args: []string{"cat-file", "blob", res.Commit + ":src/a.txt"}})
	if got := string(res2.Stdout); got != "one\ntwo\nthree\n" {
		t.Fatalf("stored %q, want LF", got)
	}
	if r.Git("rev-parse", res.Commit+":src/b.txt") != r.Git("rev-parse", base+":src/b.txt") {
		t.Fatal("line endings alone changed b.txt")
	}
}

// An untracked and ignored file is a deletion: nothing is read from disk.
func TestFreezeIgnoredRemoval(t *testing.T) {
	r := gittest.New(t)
	base, ws := attempt(t, r)
	gittest.WriteFile(t, ws, ".git-info-exclude-marker", "")
	r.GitIn(ws, "rm", "-q", "--cached", "README.md")
	excl := r.GitIn(ws, "rev-parse", "--git-path", "info/exclude")
	if !filepath.IsAbs(excl) {
		excl = filepath.Join(ws, excl)
	}
	_ = os.MkdirAll(filepath.Dir(excl), 0o755)
	if err := os.WriteFile(excl, []byte("README.md\n.git-info-exclude-marker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := gitx.FreezeCandidate(ctx, r.Runner, gitx.FreezeInput{Workspace: ws, Base: base, Message: "c\n", Author: ident(), TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files(t, r, res.Commit)["README.md"]; ok || res.Changes[0].Status != gitx.ChangeDeleted || res.Changes[0].New != nil {
		t.Fatalf("ignored removal: %+v", res.Changes)
	}
}

// A file replacing a directory and a directory replacing a file freeze
// (review G11).
func TestFreezeFileDirectorySwap(t *testing.T) {
	r := gittest.New(t)
	r.Write("tool/x.txt", "x\n")
	r.Write("docs", "a file\n")
	r.Commit("layout")
	base, ws := attempt(t, r)
	_ = os.RemoveAll(filepath.Join(ws, "tool"))
	gittest.WriteFile(t, ws, "tool", "now a file\n")
	_ = os.Remove(filepath.Join(ws, "docs"))
	gittest.WriteFile(t, ws, "docs/a.md", "now a directory\n")
	res, err := gitx.FreezeCandidate(ctx, r.Runner, gitx.FreezeInput{Workspace: ws, Base: base, Message: "c\n", Author: ident(), TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	got := files(t, r, res.Commit)
	if got["tool"] != "now a file" || got["docs/a.md"] != "now a directory" {
		t.Fatalf("swap: %v", got)
	}
	if _, ok := got["tool/x.txt"]; ok {
		t.Fatalf("old entries remain: %v", got)
	}
	for _, c := range res.Changes {
		if c.IsDir {
			t.Fatalf("no nested repository here: %+v", c)
		}
	}
}

// A work tree file named like the base commit does not confuse git (the
// revision is followed by "--").
func TestFreezeFileNamedLikeBase(t *testing.T) {
	r := gittest.New(t)
	base, ws := attempt(t, r)
	gittest.WriteFile(t, ws, base, "odd\n")
	res, err := gitx.FreezeCandidate(ctx, r.Runner, gitx.FreezeInput{Workspace: ws, Base: base, Message: "c\n", Author: ident(), TempDir: t.TempDir()})
	if err != nil || files(t, r, res.Commit)[base] != "odd" {
		t.Fatalf("file named like the base: %v", err)
	}
}

// Files larger than the read limit are marked Unread (the gate flags them)
// and still frozen from disk.
func TestFreezeUnreadLargeFile(t *testing.T) {
	r := gittest.New(t)
	base, ws := attempt(t, r)
	gittest.WriteFile(t, ws, "big.txt", strings.Repeat("x", 64))
	res, err := gitx.FreezeCandidate(ctx, r.Runner, gitx.FreezeInput{Workspace: ws, Base: base, Message: "c\n", Author: ident(),
		TempDir: t.TempDir(), ReadLimit: 16})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changes[0].Unread || res.Changes[0].New != nil || len(files(t, r, res.Commit)["big.txt"]) != 64 {
		t.Fatalf("unread: %+v", res.Changes[0])
	}
}

func TestIndexMode(t *testing.T) {
	cases := []struct {
		goos string
		perm os.FileMode
		base string
		want string
	}{
		{"linux", 0o755, "", "100755"},
		{"linux", 0o644, "100755", "100644"},
		{"windows", 0o666, "100755", "100755"},
		{"windows", 0o666, "", "100644"},
	}
	for _, c := range cases {
		if got := gitx.IndexMode(c.goos, c.perm, c.base); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

func branchCommit(t *testing.T, r *gittest.Repo, from, branch, path, content string) string {
	t.Helper()
	r.Git("checkout", "-q", "-b", branch, from)
	r.Write(path, content)
	c := r.Commit(branch)
	r.Git("checkout", "-q", "main")
	return c
}

func TestMergeOntoClean(t *testing.T) {
	r := gittest.New(t)
	r.Write("f.txt", "a\nb\nc\n")
	base := r.Commit("base")
	one := branchCommit(t, r, base, "one", "f.txt", "A\nb\nc\n")
	two := branchCommit(t, r, base, "two", "f.txt", "a\nb\nC\n")
	tree, err := gitx.MergeOnto(ctx, r.Runner, r.Dir, base, one, two)
	if err != nil {
		t.Fatal(err)
	}
	c, err := gitx.CommitTree(ctx, r.Runner, r.Dir, tree, []string{one}, "merged\n", ident())
	if err != nil {
		t.Fatal(err)
	}
	if got := files(t, r, c)["f.txt"]; got != "A\nb\nC" {
		t.Fatalf("merged content %q", got)
	}
}

func TestMergeOntoConflict(t *testing.T) {
	r := gittest.New(t)
	r.Write("f.txt", "a\nb\nc\n")
	base := r.Commit("base")
	one := branchCommit(t, r, base, "one", "f.txt", "A\nb\nc\n")
	two := branchCommit(t, r, base, "two", "f.txt", "Z\nb\nc\n")
	_, err := gitx.MergeOnto(ctx, r.Runner, r.Dir, base, one, two)
	var ce *gitx.ConflictError
	if !errors.As(err, &ce) || !errors.Is(err, gitx.ErrConflict) || len(ce.Paths) != 1 || ce.Paths[0] != "f.txt" {
		t.Fatalf("want conflict on f.txt, got %v", err)
	}
}

func TestUpdateRefCAS(t *testing.T) {
	r := gittest.New(t)
	c1 := r.Head()
	r.Write("x", "x\n")
	c2 := r.Commit("second")
	ref := "refs/ao/runs/r1/integration"
	if err := gitx.UpdateRef(ctx, r.Runner, r.Dir, ref, c1, ""); err != nil {
		t.Fatal(err)
	}
	if err := gitx.UpdateRef(ctx, r.Runner, r.Dir, ref, c2, ""); !errors.Is(err, gitx.ErrRefMismatch) {
		t.Fatalf("create-only on existing ref: %v", err)
	}
	if err := gitx.UpdateRef(ctx, r.Runner, r.Dir, ref, c2, c2); !errors.Is(err, gitx.ErrRefMismatch) {
		t.Fatalf("wrong old value: %v", err)
	}
	if err := gitx.UpdateRef(ctx, r.Runner, r.Dir, ref, c2, c1); err != nil {
		t.Fatal(err)
	}
	got, ok, err := gitx.ResolveRef(ctx, r.Runner, r.Dir, ref)
	if err != nil || !ok || got != c2 {
		t.Fatalf("resolve: %s %v %v", got, ok, err)
	}
	if _, ok, _ := gitx.ResolveRef(ctx, r.Runner, r.Dir, "refs/ao/none"); ok {
		t.Fatal("missing ref resolved")
	}
}

func TestPatchIDStable(t *testing.T) {
	r := gittest.New(t)
	r.Write("f.txt", "a\n")
	base1 := r.Commit("base1")
	r.Write("g.txt", "other\n")
	base2 := r.Commit("base2")
	c1 := branchCommit(t, r, base1, "p1", "h.txt", "same change\n")
	c2 := branchCommit(t, r, base2, "p2", "h.txt", "same change\n")
	p1, err := gitx.PatchID(ctx, r.Runner, r.Dir, base1, c1)
	if err != nil {
		t.Fatal(err)
	}
	p2, _ := gitx.PatchID(ctx, r.Runner, r.Dir, base2, c2)
	if p1 == "" || p1 != p2 {
		t.Fatalf("patch ids differ: %q %q", p1, p2)
	}
	if p, _ := gitx.PatchID(ctx, r.Runner, r.Dir, base1, base1); p != "" {
		t.Fatalf("empty diff patch id: %q", p)
	}
}

func TestCheckRefs(t *testing.T) {
	r := gittest.New(t)
	h := r.Head()
	r.Git("update-ref", "refs/ao/runs/r1/integration", h)
	r.Git("update-ref", "refs/ao/runs/r1/stray", h)
	ms, err := gitx.CheckRefs(ctx, r.Runner, r.Dir, "refs/ao/runs/r1/", map[string]string{
		"refs/ao/runs/r1/integration": h,
		"refs/ao/runs/r1/snapshots/x": h,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 2 || ms[0].Ref != "refs/ao/runs/r1/snapshots/x" || ms[0].Actual != "" || ms[1].Ref != "refs/ao/runs/r1/stray" || ms[1].Expected != "" {
		t.Fatalf("mismatches: %+v", ms)
	}
}

func TestWorktreeListAndStatus(t *testing.T) {
	r := gittest.New(t)
	_, ws := attempt(t, r)
	wts, err := gitx.WorktreeList(ctx, r.Runner, r.Dir)
	if err != nil || len(wts) != 2 || wts[0].Branch != "refs/heads/main" || wts[1].Branch != "refs/heads/attempt" {
		t.Fatalf("worktrees: %+v %v", wts, err)
	}
	gittest.WriteFile(t, ws, "new file.txt", "x\n")
	gittest.WriteFile(t, ws, "README.md", "changed\n")
	st, err := gitx.Status(ctx, r.Runner, ws)
	if err != nil || len(st) != 2 {
		t.Fatalf("status: %+v %v", st, err)
	}
	if err := gitx.WorktreeRemove(ctx, r.Runner, r.Dir, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ws); !os.IsNotExist(err) {
		t.Fatal("work tree still exists")
	}
}

func TestReadBlobs(t *testing.T) {
	r := gittest.New(t)
	h := r.Head()
	got, err := gitx.ReadBlobs(ctx, r.Runner, r.Dir, []string{h + ":README.md", h + ":missing.txt"})
	if err != nil || string(got[h+":README.md"]) != "# test\n" || len(got) != 1 {
		t.Fatalf("blobs: %v %v", got, err)
	}
}

// Names with spaces that do not exist, and names that cannot be asked for
// on one batch line, do not break the batch (review G9).
func TestReadBlobsOddNames(t *testing.T) {
	r := gittest.New(t)
	h := r.Head()
	names := []string{h + ":no such file.txt", h + ":bad\nname", h + ":README.md"}
	got, err := gitx.ReadBlobs(ctx, r.Runner, r.Dir, names)
	if err != nil || string(got[h+":README.md"]) != "# test\n" || len(got) != 1 {
		t.Fatalf("blobs: %v %v", got, err)
	}
}

// A work tree rename of a tracked file, with the new name marked
// intent-to-add, is " R new\0old" and keeps its source path (G10).
func TestStatusWorktreeRename(t *testing.T) {
	r := gittest.New(t)
	r.Write("src/original_name.go", "package a\n// enough content for rename detection\n// more\n// more\n")
	r.Commit("tracked")
	if err := os.Rename(filepath.Join(r.Dir, "src/original_name.go"), filepath.Join(r.Dir, "src/renamed.go")); err != nil {
		t.Fatal(err)
	}
	r.Git("add", "-N", "src/renamed.go")
	st, err := gitx.Status(ctx, r.Runner, r.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(st) != 1 || st[0].XY != " R" || st[0].Path != "src/renamed.go" || st[0].Orig != "src/original_name.go" {
		t.Fatalf("status: %+v", st)
	}
}

// Removing one work tree leaves other registered work trees alone, even
// one whose folder is briefly missing (G12).
func TestWorktreeRemoveKeepsOthers(t *testing.T) {
	r := gittest.New(t)
	_, ws := attempt(t, r)
	other := filepath.Join(t.TempDir(), "other")
	r.Git("worktree", "add", "-q", "--detach", other, "HEAD")
	moved := other + ".away"
	if err := os.Rename(other, moved); err != nil {
		t.Fatal(err)
	}
	if err := gitx.WorktreeRemove(ctx, r.Runner, r.Dir, ws); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved, other); err != nil {
		t.Fatal(err)
	}
	if out := r.GitIn(other, "rev-parse", "--is-inside-work-tree"); out != "true" {
		t.Fatalf("the other work tree lost its registration: %q", out)
	}
}

// GIT_DIR and friends inherited from the daemon do not redirect commands.
func TestExecRunnerDropsRepoVars(t *testing.T) {
	r := gittest.New(t)
	base := append(os.Environ(), "GIT_DIR="+filepath.Join(t.TempDir(), "elsewhere"))
	run := gitx.ExecRunner{BaseEnv: base}
	out, err := gitx.Out(ctx, run, r.Dir, "rev-parse", "--show-toplevel")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := filepath.EvalSymlinks(filepath.Clean(out))
	want, _ := filepath.EvalSymlinks(filepath.Clean(r.Dir))
	if !strings.EqualFold(got, want) {
		t.Fatalf("toplevel %q, want %q", got, want)
	}
}

// TestMergeTreeSeedsConflict: MergeTree returns the tree of a conflicting
// merge with the markers in it, and SeedWorktree puts that tree into a work
// tree on the other side, staged, HEAD unchanged (CL-104). Seeding again
// gives the same content.
func TestMergeTreeSeedsConflict(t *testing.T) {
	r := gittest.New(t)
	r.Write("f.txt", "a\nb\nc\n")
	r.Write("gone.txt", "x\n")
	base := r.Commit("base")
	one := branchCommit(t, r, base, "one", "f.txt", "A\nb\nc\n")
	r.Git("checkout", "-q", "-b", "two", base)
	r.Write("f.txt", "Z\nb\nc\n")
	r.Write("new.txt", "n\n")
	r.Git("rm", "-q", "gone.txt")
	two := r.Commit("two")
	tree, conflicts, err := gitx.MergeTree(ctx, r.Runner, r.Dir, base, one, two)
	if err != nil || len(conflicts) != 1 || conflicts[0] != "f.txt" || tree == "" {
		t.Fatalf("merge: %s %v %v", tree, conflicts, err)
	}
	ws := filepath.Join(t.TempDir(), "ws")
	if err := gitx.WorktreeAdd(ctx, r.Runner, r.Dir, ws, one, "resolve"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := gitx.SeedWorktree(ctx, r.Runner, ws, tree, nil); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(filepath.Join(ws, "f.txt"))
	if s := string(b); !strings.Contains(s, "<<<<<<<") || !strings.Contains(s, "A") || !strings.Contains(s, "Z") {
		t.Fatalf("seeded f.txt: %q", s)
	}
	if _, err := os.Stat(filepath.Join(ws, "gone.txt")); !os.IsNotExist(err) {
		t.Fatalf("gone.txt still there: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(ws, "new.txt")); string(b) != "n\n" {
		t.Fatalf("new.txt: %q", b)
	}
	head := strings.TrimSpace(gitIn(t, r, ws, "rev-parse", "HEAD"))
	staged := gitIn(t, r, ws, "diff", "--cached", "--name-status")
	if head != one || !strings.Contains(staged, "A\tnew.txt") || !strings.Contains(staged, "D\tgone.txt") {
		t.Fatalf("head %s, staged:\n%s", head, staged)
	}
	// A clean merge has no conflicts and the same tree MergeOnto gives.
	clean, conflicts, err := gitx.MergeTree(ctx, r.Runner, r.Dir, base, base, two)
	want, _ := gitx.MergeOnto(ctx, r.Runner, r.Dir, base, base, two)
	if err != nil || len(conflicts) != 0 || clean != want {
		t.Fatalf("clean merge: %s %v %v (want %s)", clean, conflicts, err, want)
	}
}

func gitIn(t *testing.T, r *gittest.Repo, dir string, args ...string) string {
	t.Helper()
	res, err := r.Runner.Run(ctx, gitx.Cmd{Dir: dir, Args: args})
	if err != nil {
		t.Fatal(err)
	}
	return string(res.Stdout)
}
