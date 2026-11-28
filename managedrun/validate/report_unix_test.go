//go:build !windows

package validate

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A check (worker code) can leave a FIFO or a link to a device where the
// report should be. Reading must neither block nor read without bound.
func TestReadReportsOddFiles(t *testing.T) {
	ws := t.TempDir()
	_ = os.MkdirAll(filepath.Join(ws, "build"), 0o755)
	if err := syscall.Mkfifo(filepath.Join(ws, "build", "fifo.xml"), 0o644); err != nil {
		t.Skip("mkfifo:", err)
	}
	if err := os.Symlink("/dev/zero", filepath.Join(ws, "build", "zero.xml")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "build", "ok.xml"), []byte(`<testsuite name="s"><testcase name="t"/></testsuite>`), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var cases int
	var notes []string
	go func() {
		defer close(done)
		cs, _, n := readReports(ws, []string{"build/*.xml"})
		cases, notes = len(cs), n
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("reading the reports blocked")
	}
	if cases != 1 || len(notes) != 2 || !strings.Contains(strings.Join(notes, "\n"), "not a regular file") {
		t.Fatalf("cases %d, notes %q", cases, notes)
	}
}
