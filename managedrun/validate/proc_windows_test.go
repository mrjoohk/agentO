//go:build windows

package validate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// countTaskkill counts the taskkill processes the package starts until the
// test ends.
func countTaskkill(t *testing.T) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	SetCommandFactory(func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if name == "taskkill" {
			n.Add(1)
		}
		return exec.CommandContext(ctx, name, args...)
	})
	t.Cleanup(func() { SetCommandFactory(nil) })
	return &n
}

// sleeper is a process that stays for ten minutes unless it is ended: the
// test binary's helper (see TestHelperProcess).
func sleeper(ctx context.Context) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperProcess$", "--", "sleep", "600")
	cmd.Env = append(os.Environ(), "GO_WANT_HELPER_PROCESS=1")
	return cmd
}

// waitEnded fails the test when cmd is still running after 30 s.
func waitEnded(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the process was not ended")
	}
}

// A cancel that comes after the check's start and before the check has its
// job waits for the job and ends the check through it. It does not start
// taskkill: on a loaded machine that is as slow to start as the check was,
// and the check runs on in the meantime (CL-124, CL-125).
func TestCancelBeforeTheJobWaitsForIt(t *testing.T) {
	taskkills := countTaskkill(t)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	cmd := sleeper(ctx)
	prepareCheck(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	cancelled := make(chan error, 1)
	go func() { cancelled <- cmd.Cancel() }()
	select {
	case err := <-cancelled:
		_ = cmd.Process.Kill()
		t.Fatalf("the cancel did not wait for the job (%v, taskkill started %d times)", err, taskkills.Load())
	case <-time.After(500 * time.Millisecond):
	}
	afterStart(cmd)
	select {
	case err := <-cancelled:
		if err != nil {
			t.Fatalf("cancel: %v", err)
		}
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the cancel did not go on once the check had its job")
	}
	waitEnded(t, cmd)
	killTree(cmd)
	if n := taskkills.Load(); n != 0 {
		t.Fatalf("taskkill was started %d times; the job ends the check", n)
	}
	if _, ok := jobs.Load(cmd); ok {
		t.Fatal("the job of the ended check is still held")
	}
}

// A process that gets no job (PrepareTree alone, as the review CLI is set
// up) is ended with taskkill, and its cancel waits for nothing.
func TestCancelWithoutAJobUsesTaskkill(t *testing.T) {
	taskkills := countTaskkill(t)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	cmd := sleeper(ctx)
	PrepareTree(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	cancelled := make(chan error, 1)
	go func() { cancelled <- cmd.Cancel() }()
	select {
	case err := <-cancelled:
		if err != nil {
			t.Fatalf("cancel: %v", err)
		}
	case <-time.After(60 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the cancel of a process without a job did not return")
	}
	waitEnded(t, cmd)
	KillTree(cmd)
	if n := taskkills.Load(); n != 1 {
		t.Fatalf("taskkill was started %d times, want 1", n)
	}
}

// A check whose process could not be created never reaches afterStart;
// killTree settles it, so nothing of it is kept.
func TestCheckThatDidNotStartIsSettled(t *testing.T) {
	cmd := exec.Command(filepath.Join(t.TempDir(), "no-such-program.exe"))
	prepareCheck(cmd)
	settled, ok := pending.Load(cmd)
	if !ok {
		t.Fatal("the check is not marked as being started")
	}
	if err := cmd.Start(); err == nil {
		_ = cmd.Process.Kill()
		t.Fatal("a program that does not exist was started")
	}
	killTree(cmd)
	if _, ok := pending.Load(cmd); ok {
		t.Fatal("the check that did not start is still marked as being started")
	}
	select {
	case <-settled.(chan struct{}):
	default:
		t.Fatal("a cancel of the check that did not start would wait for ever")
	}
}
