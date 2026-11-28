package apply_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/apply"
)

func TestDefaultLockProbeFreeAndMissing(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "free.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := apply.DefaultLockProbe(p); err != nil {
		t.Fatalf("free file: %v", err)
	}
	if err := apply.DefaultLockProbe(filepath.Join(dir, "missing.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
	// A read-only file is not locked: git replaces it without writing to it.
	ro := filepath.Join(dir, "readonly.txt")
	if err := os.WriteFile(ro, []byte("x"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := apply.DefaultLockProbe(ro); err != nil {
		t.Fatalf("read-only file: %v", err)
	}
	// A link is replaced as a link: it is not followed.
	if err := os.Symlink(filepath.Join(dir, "missing-target"), filepath.Join(dir, "link")); err == nil {
		if err := apply.DefaultLockProbe(filepath.Join(dir, "link")); err != nil {
			t.Fatalf("symlink: %v", err)
		}
	}
}
