// Package hostcap measures the host's memory so that managed work starts
// only when the machine can take it (B17, CL-65..CL-69). It reads the
// physical memory available now and the commit headroom (commit limit minus
// commit charge): Windows stops responding when either runs out.
package hostcap

import (
	"context"
	"sync"
	"time"
)

// Probe states.
const (
	ProbeOK      = "ok"
	ProbeUnknown = "unknown"
)

// Snapshot is one measurement, in MiB.
type Snapshot struct {
	AvailableMB   int64     `json:"available_mb"`
	TotalMB       int64     `json:"total_mb"`
	CommitLimitMB int64     `json:"commit_limit_mb"`
	CommitFreeMB  int64     `json:"commit_free_mb"`
	MeasuredAt    time.Time `json:"measured_at"`
	// Probe is ProbeOK or ProbeUnknown; Error says why a probe failed.
	Probe string `json:"probe"`
	Error string `json:"error,omitempty"`
}

// Known reports whether the snapshot has values.
func (s Snapshot) Known() bool { return s.Probe == ProbeOK }

// Probe measures the host.
type Probe interface {
	Measure(ctx context.Context) Snapshot
}

// System is the probe of the running OS (GlobalMemoryStatusEx on Windows,
// /proc/meminfo on Linux; other systems are unknown).
type System struct {
	// Now is the clock (default time.Now).
	Now func() time.Time
}

// Measure implements Probe.
func (p System) Measure(context.Context) Snapshot {
	now := time.Now
	if p.Now != nil {
		now = p.Now
	}
	s, err := measure()
	s.MeasuredAt = now()
	if err != nil {
		return Snapshot{Probe: ProbeUnknown, Error: err.Error(), MeasuredAt: s.MeasuredAt}
	}
	s.Probe = ProbeOK
	return s
}

// Fixed is a probe that returns the same snapshot (tests, or a host whose
// memory is not to be checked). A zero Probe field is ProbeOK. Set changes
// the snapshot while other goroutines measure.
type Fixed struct {
	mu sync.Mutex
	S  Snapshot
}

// Set replaces the snapshot.
func (f *Fixed) Set(s Snapshot) {
	f.mu.Lock()
	f.S = s
	f.mu.Unlock()
}

// Measure implements Probe.
func (f *Fixed) Measure(context.Context) Snapshot {
	f.mu.Lock()
	s := f.S
	f.mu.Unlock()
	if s.Probe == "" {
		s.Probe = ProbeOK
	}
	if s.MeasuredAt.IsZero() {
		s.MeasuredAt = time.Now()
	}
	return s
}

const mib = 1 << 20
