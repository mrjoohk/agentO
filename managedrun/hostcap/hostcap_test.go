package hostcap

import (
	"context"
	"runtime"
	"testing"
	"time"
)

func TestParseMeminfo(t *testing.T) {
	s, err := parseMeminfo("MemTotal:       16384000 kB\nMemFree: 100 kB\nMemAvailable:    8192000 kB\nCommitLimit:    20480000 kB\nCommitted_AS:   10240000 kB\n")
	if err != nil {
		t.Fatal(err)
	}
	if s.TotalMB != 16000 || s.AvailableMB != 8000 || s.CommitLimitMB != 20000 || s.CommitFreeMB != 10000 {
		t.Fatalf("snapshot %+v", s)
	}
	if _, err := parseMeminfo("MemTotal: 1 kB\n"); err == nil {
		t.Fatal("missing fields accepted")
	}
	s, err = parseMeminfo("MemTotal: 2048 kB\nMemAvailable: 1024 kB\nCommitLimit: 1024 kB\nCommitted_AS: 4096 kB\n")
	if err != nil || s.CommitFreeMB != 0 {
		t.Fatalf("overcommitted host: %+v %v", s, err)
	}
}

// TestSystemProbe reads the real host on the systems that support it.
func TestSystemProbe(t *testing.T) {
	at := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	s := System{Now: func() time.Time { return at }}.Measure(context.Background())
	if !s.MeasuredAt.Equal(at) {
		t.Fatalf("measured at %v", s.MeasuredAt)
	}
	switch runtime.GOOS {
	case "windows", "linux":
		if !s.Known() {
			t.Fatalf("probe failed: %s", s.Error)
		}
		if s.TotalMB <= 0 || s.AvailableMB <= 0 || s.AvailableMB > s.TotalMB || s.CommitLimitMB < s.CommitFreeMB {
			t.Fatalf("implausible snapshot %+v", s)
		}
	default:
		if s.Known() {
			t.Fatalf("unsupported system measured %+v", s)
		}
	}
}

func TestFixed(t *testing.T) {
	f := &Fixed{S: Snapshot{AvailableMB: 10}}
	if s := f.Measure(context.Background()); !s.Known() || s.AvailableMB != 10 || s.MeasuredAt.IsZero() {
		t.Fatalf("fixed %+v", s)
	}
	f.S.Probe = ProbeUnknown
	if f.Measure(context.Background()).Known() {
		t.Fatal("unknown fixed probe is known")
	}
}
