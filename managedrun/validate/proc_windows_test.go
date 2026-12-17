//go:build windows

package validate

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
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

// createNoWindow is CREATE_NO_WINDOW, as AO's command factory sets it.
const createNoWindow = 0x08000000

// spawner is a check that starts a child as its first act and writes the
// child's PID to pidFile (see TestHelperProcess). It is made the way AO's
// command factory makes checks: no console window.
func spawner(pidFile string) *exec.Cmd {
	cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestHelperProcess$", "--", "sleep", "600", pidFile)
	cmd.Env = append(os.Environ(), "GO_WANT_HELPER_PROCESS=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd
}

// A check runs nothing before it is in its job: a child it starts at once
// is in the job too and ends with it (CL-140). Before, a child started in
// the instant between the start and the job was outside the job and
// outlived the check.
func TestAChildStartedAtOnceIsInTheJob(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	cmd := spawner(pidFile)
	prepareCheck(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill() }()
	// The time a loaded machine may take between the start and the job:
	// the check starts nothing in it.
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(pidFile); err == nil {
			endEscaped(pidFile)
			t.Fatal("the check started a child before it was in its job")
		}
	}
	if err := afterStart(cmd); err != nil {
		t.Fatal(err)
	}
	var pid int
	for end := time.Now().Add(60 * time.Second); pid == 0; time.Sleep(50 * time.Millisecond) {
		if b, err := os.ReadFile(pidFile); err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		}
		if pid == 0 && time.Now().After(end) {
			killTree(cmd)
			t.Fatal("the check did not run once it was in its job")
		}
	}
	// The handle keeps the child's PID its own until the test is through.
	child, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatalf("open the child: %v", err)
	}
	defer syscall.CloseHandle(child)
	if !endJob(cmd) {
		endEscaped(pidFile)
		t.Fatal("the check has no job")
	}
	waitEnded(t, cmd)
	if ev, _ := syscall.WaitForSingleObject(child, 30_000); ev != syscall.WAIT_OBJECT_0 {
		endEscaped(pidFile)
		t.Fatal("the child the check started at once outlived the check's job")
	}
}

// endEscaped ends the child a failing test's check started outside its job,
// so the test leaves no process behind. The child is still running then:
// its PID is its own.
func endEscaped(pidFile string) {
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		b, err := os.ReadFile(pidFile)
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			continue
		}
		if h, err := syscall.OpenProcess(processTerminate, false, uint32(pid)); err == nil {
			_ = syscall.TerminateProcess(h, 1)
			_ = syscall.CloseHandle(h)
		}
		return
	}
}

// A check that cannot be let run is ended, not left suspended until its
// timeout, and its job is let go.
func TestACheckThatCannotRunIsEnded(t *testing.T) {
	resume = func(int) error { return errors.New("refused") }
	t.Cleanup(func() { resume = resumeProcess })
	cmd := sleeper(context.Background())
	prepareCheck(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	err := afterStart(cmd)
	if err == nil || !strings.Contains(err.Error(), "refused") {
		_ = cmd.Process.Kill()
		t.Fatalf("afterStart = %v, want the resume error", err)
	}
	waitEnded(t, cmd)
	killTree(cmd)
	if _, ok := jobs.Load(cmd); ok {
		t.Fatal("the job of the ended check is still held")
	}
	if _, ok := pending.Load(cmd); ok {
		t.Fatal("the check is still marked as being started")
	}
}

// The runner reports such a check as an error with the reason, not as the
// failure of the check's own command.
func TestRunnerReportsACheckThatCannotRun(t *testing.T) {
	resume = func(int) error { return errors.New("refused") }
	t.Cleanup(func() { resume = resumeProcess })
	dir := t.TempDir()
	c := Check{ID: "c", Required: true, Argv: []string{os.Args[0], "-test.run=^TestHelperProcess$", "--", "sleep", "600"}}
	base := append(os.Environ(), "GO_WANT_HELPER_PROCESS=1")
	start := time.Now()
	cr := Runner{}.runCheck(context.Background(), dir, dir, dir, base, Profile{}, c, 0)
	if cr.Status != StatusError || cr.ExitCode != -1 {
		t.Fatalf("status %s exit %d, want error -1", cr.Status, cr.ExitCode)
	}
	if len(cr.Notes) == 0 || !strings.Contains(strings.Join(cr.Notes, "; "), "could not be let run") {
		t.Fatalf("notes %q do not say the check could not run", cr.Notes)
	}
	if d := time.Since(start); d > time.Minute {
		t.Fatalf("the check took %s; it was not ended", d)
	}
}

// The check gets its own copy of the factory's process attributes: the
// factory may give the same ones to other processes (taskkill), which must
// not start suspended. The factory's own flags are kept.
func TestPrepareCheckLeavesSharedAttributesAlone(t *testing.T) {
	shared := &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	cmd := exec.CommandContext(context.Background(), "unused")
	cmd.SysProcAttr = shared
	prepareCheck(cmd)
	defer settle(cmd)
	if shared.CreationFlags&createSuspended != 0 {
		t.Fatal("the factory's shared attributes now start every process suspended")
	}
	if a := cmd.SysProcAttr; a.CreationFlags != createNoWindow|createSuspended || !a.HideWindow {
		t.Fatalf("the check's attributes %+v lost the factory's flags or are not suspended", a)
	}
}

// The documented fallback, used where ntdll has no NtResumeProcess, lets a
// suspended check run too.
func TestTheThreadFallbackResumesTheCheck(t *testing.T) {
	resume = resumeThreadOf
	t.Cleanup(func() { resume = resumeProcess })
	cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestHelperProcess$", "--", "exit", "3")
	cmd.Env = append(os.Environ(), "GO_WANT_HELPER_PROCESS=1")
	prepareCheck(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := afterStart(cmd); err != nil {
		_ = cmd.Process.Kill()
		t.Fatal(err)
	}
	if _, ok := jobs.Load(cmd); !ok {
		t.Error("the check has no job")
	}
	waitEnded(t, cmd)
	killTree(cmd)
	if code := cmd.ProcessState.ExitCode(); code != 3 {
		t.Fatalf("exit code %d, want 3: the check did not run its own command", code)
	}
}
