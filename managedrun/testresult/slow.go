package testresult

import (
	"cmp"
	"slices"
	"time"
)

// Slow is a test that takes long: what a validation keeps of the times in its
// reports (B12 F88).
type Slow struct {
	ID string `json:"id"`
	// File is relative to the repository, "" when the report does not name one.
	File       string `json:"file,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

// Took is how long the test ran.
func (s Slow) Took() time.Duration { return time.Duration(s.DurationMS) * time.Millisecond }

// Taken is what one validation takes: how long its checks ran, and the slowest
// of their tests, the slowest first.
type Taken struct {
	Time time.Duration
	Slow []Slow
}

// Bounds of what is kept of a validation's slow tests.
const (
	// SlowTest is what a test takes at least to be one of them.
	SlowTest = time.Second
	// MaxSlow is how many are kept.
	MaxSlow = 8
)

// Slowest lists the slow tests among cs, the slowest first.
func Slowest(cs []Case) []Slow {
	var out []Slow
	for _, c := range cs {
		if c.Took >= SlowTest {
			out = append(out, Slow{ID: c.ID, File: c.File, DurationMS: c.Took.Milliseconds()})
		}
	}
	return TopSlow(out)
}

// TopSlow orders slow tests, the slowest first, and keeps the first MaxSlow.
func TopSlow(ss []Slow) []Slow {
	slices.SortStableFunc(ss, func(a, b Slow) int { return cmp.Compare(b.DurationMS, a.DurationMS) })
	return ss[:min(len(ss), MaxSlow)]
}
