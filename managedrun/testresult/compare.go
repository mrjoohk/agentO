package testresult

import "sort"

// Diff compares candidate results with the baseline.
type Diff struct {
	// New failures: failing in the candidate, passing or absent in the
	// baseline. These are regressions.
	New []string `json:"new"`
	// Preexisting failures: failing in both.
	Preexisting []string `json:"preexisting"`
	// Fixed: failing in the baseline, passing in the candidate.
	Fixed []string `json:"fixed"`
	// Removed: present in the baseline, absent in the candidate.
	Removed           []string `json:"removed"`
	BaselineExecuted  int      `json:"baseline_executed"`
	CandidateExecuted int      `json:"candidate_executed"`
	// CountDecreased is true when fewer tests ran than in the baseline.
	CountDecreased bool `json:"count_decreased"`
}

// Executed counts passed and failed (not skipped) cases.
func Executed(cs []Case) int {
	n := 0
	for _, c := range cs {
		if c.Status != Skipped {
			n++
		}
	}
	return n
}

// Compare computes the baseline difference.
func Compare(baseline, candidate []Case) Diff {
	b := map[string]string{}
	for _, c := range baseline {
		b[c.ID] = c.Status
	}
	d := Diff{New: []string{}, Preexisting: []string{}, Fixed: []string{}, Removed: []string{}}
	seen := map[string]bool{}
	for _, c := range candidate {
		seen[c.ID] = true
		bs, inBase := b[c.ID]
		switch {
		case c.Status == Failed && inBase && bs == Failed:
			d.Preexisting = append(d.Preexisting, c.ID)
		case c.Status == Failed:
			d.New = append(d.New, c.ID)
		case c.Status == Passed && inBase && bs == Failed:
			d.Fixed = append(d.Fixed, c.ID)
		}
	}
	for _, c := range baseline {
		if !seen[c.ID] {
			d.Removed = append(d.Removed, c.ID)
		}
	}
	for _, s := range [][]string{d.New, d.Preexisting, d.Fixed, d.Removed} {
		sort.Strings(s)
	}
	d.BaselineExecuted, d.CandidateExecuted = Executed(baseline), Executed(candidate)
	d.CountDecreased = d.CandidateExecuted < d.BaselineExecuted
	return d
}

// Flaky returns the tests that failed in the first run and passed in the
// rerun of the same snapshot.
func Flaky(first, rerun []Case) []string {
	again := map[string]string{}
	for _, c := range rerun {
		again[c.ID] = c.Status
	}
	out := []string{}
	for _, c := range first {
		if c.Status == Failed && again[c.ID] == Passed {
			out = append(out, c.ID)
		}
	}
	sort.Strings(out)
	return out
}

// Failing returns the IDs of failed cases.
func Failing(cs []Case) []string {
	out := []string{}
	for _, c := range cs {
		if c.Status == Failed {
			out = append(out, c.ID)
		}
	}
	sort.Strings(out)
	return out
}
