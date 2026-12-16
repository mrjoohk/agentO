package gitx_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

// orderRunner is a git that takes a while for each work tree command and
// counts how many run at once, by repository. Its first fails answers
// fail with err.
type orderRunner struct {
	mu      sync.Mutex
	running map[string]int
	most    map[string]int
	calls   int
	fails   int
	err     error
	took    time.Duration
}

func (o *orderRunner) Run(_ context.Context, c gitx.Cmd) (gitx.Result, error) {
	o.mu.Lock()
	o.calls++
	o.running[c.Dir]++
	if o.running[c.Dir] > o.most[c.Dir] {
		o.most[c.Dir] = o.running[c.Dir]
	}
	fail := o.calls <= o.fails
	o.mu.Unlock()
	time.Sleep(o.took)
	o.mu.Lock()
	o.running[c.Dir]--
	o.mu.Unlock()
	if fail {
		return gitx.Result{Code: 128}, o.err
	}
	return gitx.Result{}, nil
}

func newOrderRunner() *orderRunner {
	return &orderRunner{running: map[string]int{}, most: map[string]int{}, took: 20 * time.Millisecond}
}

var raced = errors.New("git worktree add --detach x y: exit 128: Preparing worktree (detached HEAD 1bf9b9d)\nfatal: failed to read .git/worktrees/v5-0/commondir: No such file or directory")

// Work tree adds, removes and lists of one repository run one at a time in
// this process; those of different repositories do not wait for each other
// (CL-135).
func TestWorktreeCommandsOfARepositoryRunOneAtATime(t *testing.T) {
	o := newOrderRunner()
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		for _, repo := range []string{"repoA", "repoB"} {
			wg.Add(1)
			go func(i int, repo string) {
				defer wg.Done()
				var err error
				switch i % 3 {
				case 0:
					err = gitx.WorktreeAdd(context.Background(), o, repo, filepath.Join(t.TempDir(), "wt"), "HEAD", "")
				case 1:
					err = gitx.WorktreeRemove(context.Background(), o, repo, "wt")
				default:
					_, err = gitx.WorktreeList(context.Background(), o, repo)
				}
				if err != nil {
					t.Error(err)
				}
			}(i, repo)
		}
	}
	wg.Wait()
	if o.most["repoA"] != 1 || o.most["repoB"] != 1 {
		t.Fatalf("most at once by repository: %v", o.most)
	}
	// A caller with its own git takes the same turn.
	release := gitx.LockWorktrees("repoA")
	done := make(chan struct{})
	go func() {
		_, _ = gitx.WorktreeList(context.Background(), o, "repoA")
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("a list ran while the work trees were locked")
	case <-time.After(100 * time.Millisecond):
	}
	release()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the list did not run after the release")
	}
}

// A command that died on another git's half-written work tree runs again; an
// add only while its directory is still empty. Other failures are not tried
// again, and the tries are bounded.
func TestWorktreeCommandDiedOnAnotherWorktreeRunsAgain(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "wt")
	o := newOrderRunner()
	o.fails, o.err = 2, raced
	if err := gitx.WorktreeAdd(ctx, o, "repo", dir, "HEAD", ""); err != nil || o.calls != 3 {
		t.Fatalf("add after two raced tries: %v, %d calls", err, o.calls)
	}
	o = newOrderRunner()
	o.fails, o.err = 1, raced
	if err := gitx.WorktreeRemove(ctx, o, "repo", dir); err != nil || o.calls != 2 {
		t.Fatalf("remove: %v, %d calls", err, o.calls)
	}
	o = newOrderRunner()
	o.fails, o.err = 1, raced
	if _, err := gitx.WorktreeList(ctx, o, "repo"); err != nil || o.calls != 2 {
		t.Fatalf("list: %v, %d calls", err, o.calls)
	}
	// Another failure is the caller's.
	o = newOrderRunner()
	o.fails, o.err = 1, errors.New("git worktree add: exit 128: fatal: invalid reference: HEAD")
	if err := gitx.WorktreeAdd(ctx, o, "repo", dir, "HEAD", ""); err == nil || o.calls != 1 {
		t.Fatalf("other failure: %v, %d calls", err, o.calls)
	}
	// An add whose directory got something is not run again.
	if err := os.MkdirAll(filepath.Join(dir, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	o = newOrderRunner()
	o.fails, o.err = 1, raced
	if err := gitx.WorktreeAdd(ctx, o, "repo", dir, "HEAD", ""); err == nil || o.calls != 1 {
		t.Fatalf("add into a directory with something in it: %v, %d calls", err, o.calls)
	}
	// Bounded.
	o = newOrderRunner()
	o.fails, o.err = 100, raced
	if _, err := gitx.WorktreeList(ctx, o, "repo"); err == nil || o.calls != 5 {
		t.Fatalf("always raced: %v, %d calls", err, o.calls)
	}
}
