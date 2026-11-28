//go:build windows

package apply_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/apply"
)

// TestDefaultLockProbeSharingViolation: a file another handle holds open
// (an editor, an IDE indexer, a running build) fails the probe (AT61).
func TestDefaultLockProbeSharingViolation(t *testing.T) {
	p := filepath.Join(t.TempDir(), "held.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := apply.DefaultLockProbe(p); err == nil {
		t.Fatal("a held file must fail the probe")
	}
	f.Close()
	if err := apply.DefaultLockProbe(p); err != nil {
		t.Fatalf("released file: %v", err)
	}
}
