//go:build !windows

package apply_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/apply"
)

// A FIFO where the result writes a file is refused, without blocking.
func TestDefaultLockProbeFIFO(t *testing.T) {
	p := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Skip("mkfifo:", err)
	}
	done := make(chan error, 1)
	go func() { done <- apply.DefaultLockProbe(p) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a FIFO is not a file git can replace safely")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the probe blocked on a FIFO")
	}
	_ = os.Remove(p)
}
