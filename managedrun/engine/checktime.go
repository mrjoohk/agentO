package engine

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/testresult"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// How long a validation takes (B12 F88). A run repeats it for every candidate,
// repair and merge, its workers run the same tests themselves, and every later
// run starts with it. So a few slow tests cost their time dozens of times, and
// nobody said so: in one project it grew from 11 to 55 seconds in two runs,
// nearly all of it six tests in one file, the only one the plan let the worker
// put them in. The planning agent, the workers and, with the final package, the
// owner are told now. Nothing is held or repaired for its time.

// takenBy is what a validation took: the time its checks ran, which a reused
// result keeps from the one it was taken from, and their slowest tests. ok is
// false when a check did not run to its end.
func takenBy(r *validate.Result) (t testresult.Taken, ok bool) {
	if r == nil {
		return t, false
	}
	for _, c := range r.Checks {
		if c.Status != validate.StatusPass && c.Status != validate.StatusFail {
			return testresult.Taken{}, false
		}
		t.Time += time.Duration(c.DurationMS) * time.Millisecond
		t.Slow = append(t.Slow, c.Slow...)
	}
	t.Slow = testresult.TopSlow(t.Slow)
	return t, t.Time > 0
}

// slower says whether a validation takes noticeably longer than before: the
// same one differs by some seconds, or by a seventh, from one time to the next.
func slower(was, is time.Duration) bool {
	return is-was >= 5*time.Second && 5*is >= 6*was
}

// lineTime is what a validation of the profile takes on the run's own line, its
// base and what it has integrated: at commit when it was validated there,
// otherwise the last time before the fact until (0: at any time).
func (st *runState) lineTime(profile, commit string, until int64) (testresult.Taken, bool) {
	var last testresult.Taken
	found := false
	for i := len(st.facts) - 1; i >= 0; i-- {
		f := st.facts[i]
		if f.Type != fact.BaselineCompleted && f.Type != fact.IntegrationValidated {
			continue
		}
		pl, err := fact.Decode[fact.ValidationPayload](f)
		if err != nil || pl.ProfileID != profile || pl.Commit != commit && (found || until != 0 && f.Seq > until) {
			continue
		}
		if t, ok := takenBy(decodeResult(f)); ok {
			if pl.Commit == commit {
				return t, true
			}
			last, found = t, true
		}
	}
	return last, found
}

// checkTimes is what the worker of an attempt is told of the time of its
// validation: what one takes where it started, or, when its last candidate
// made it slower, what that one took and, as was, what it took before. The time
// of a candidate that failed says little: tests that fail wait for their limits.
func checkTimes(st *runState, pt *plan.Task, tv *fact.TaskView) (now testresult.Taken, was time.Duration) {
	started, _ := st.last(fact.AttemptStarted, func(f fact.Fact) bool { return f.AttemptID == tv.Attempt })
	now, ok := st.lineTime(pt.ValidationProfileID, tv.BaseSHA, started.Seq)
	if !ok {
		return testresult.Taken{}, 0
	}
	f, ok := st.last(fact.ValidationCompleted, func(f fact.Fact) bool { return f.AttemptID == tv.Attempt })
	if !ok {
		return now, 0
	}
	r := decodeResult(f)
	if t, ok := takenBy(r); ok && r.Outcome == validate.Pass && slower(now.Time, t.Time) {
		return t, now.Time
	}
	return now, 0
}

// slowerChecks tells the owner that the run made the final validation slower:
// by how much, by which tasks, and what the slow tests are that it added or
// slowed down.
func (c *Controller) slowerChecks(st *runState, profile string, final *validate.Result) []string {
	base := c.baselineResult(st, profile)
	was, ok := takenBy(base)
	is, done := takenBy(final)
	if !ok || !done || !slower(was.Time, is.Time) {
		return nil
	}
	line := fmt.Sprintf("one validation takes %s, %s before the run", secs(is.Time), secs(was.Time))
	if by := c.slowedBy(st); by != "" {
		line += ": " + by
	}
	out := []string{line}
	known, before := map[string]bool{}, map[string]time.Duration{}
	for _, ch := range base.Checks {
		for _, t := range ch.Tests {
			known[t.ID] = true
		}
		for _, s := range ch.Slow {
			before[s.ID] = s.Took()
		}
	}
	for _, s := range is.Slow {
		if s.Took()-before[s.ID] < testresult.SlowTest {
			continue
		}
		text := fmt.Sprintf("slow test: %s: %s", fact.OneLine(s.ID), secs(s.Took()))
		switch {
		case before[s.ID] > 0:
			text += fmt.Sprintf(" (%s before the run)", secs(before[s.ID]))
		case !known[s.ID]:
			text += " (new)"
		}
		if s.File != "" {
			text += ", in " + fact.OneLine(s.File)
		}
		out = append(out, text)
	}
	return out
}

// slowedBy names the tasks whose merge made the integration validation slower
// by a second or more, the most first. Items that were made again below a
// replaced one are validated together, so they are named together.
func (c *Controller) slowedBy(st *runState) string {
	profile := integrationProfile(st.plan)
	last, ok := takenBy(c.baselineResult(st, profile))
	if !ok {
		return ""
	}
	type share struct {
		tasks []string
		by    time.Duration
	}
	var shares []share
	var tasks []string
	for _, it := range st.manifest.Items {
		tasks = append(tasks, it.TaskID)
		f, ok := st.last(fact.IntegrationValidated, func(f fact.Fact) bool {
			pl, _ := fact.Decode[fact.ValidationPayload](f)
			return !pl.Final && pl.ProfileID == profile && pl.Commit == it.Commit
		})
		if !ok {
			continue
		}
		t, ok := takenBy(decodeResult(f))
		if !ok {
			continue
		}
		if by := t.Time - last.Time; by >= time.Second {
			shares = append(shares, share{tasks, by})
		}
		last, tasks = t, nil
	}
	slices.SortStableFunc(shares, func(a, b share) int { return cmp.Compare(b.by, a.by) })
	var out []string
	for _, s := range shares[:min(len(shares), 3)] {
		who := strings.Join(s.tasks, ", ")
		if len(s.tasks) > 1 {
			who += " together"
		}
		out = append(out, who+" +"+secs(s.by))
	}
	return strings.Join(out, "; ")
}

func secs(d time.Duration) string { return fmt.Sprintf("%.1f s", d.Seconds()) }

// measured is what a validation of each profile took the last time, for the
// planning agent: in the run whose plan is revised, otherwise in the newest of
// the earlier runs that has a result of a commit that readAt contains, with the
// profile as it is now. What cannot be read is not told: no plan depends on it.
func (c *Controller) measured(ctx context.Context, in DraftInput, readAt string) map[string]testresult.Taken {
	out := map[string]testresult.Taken{}
	runs := in.EarlierRuns
	if in.RunID != "" {
		runs = append([]string{in.RunID}, runs...)
	}
	for _, run := range runs {
		if len(out) == len(c.d.Profiles) {
			break
		}
		fs, err := c.d.Facts.List(ctx, run, 0)
		if err != nil {
			continue
		}
		contains := map[string]bool{}
		for _, f := range slices.Backward(fs) {
			if f.Type != fact.BaselineCompleted && f.Type != fact.IntegrationValidated {
				continue
			}
			pl, err := fact.Decode[fact.ValidationPayload](f)
			p, known := c.d.Profiles[pl.ProfileID]
			if _, have := out[pl.ProfileID]; err != nil || !known || have {
				continue
			}
			if _, asked := contains[pl.Commit]; !asked {
				contains[pl.Commit] = gitx.Contains(ctx, c.d.Git, c.d.Repo, readAt, pl.Commit)
			}
			r := decodeResult(f)
			if t, ok := takenBy(r); ok && contains[pl.Commit] && r.ProfileDigest == p.Digest() {
				out[pl.ProfileID] = t
			}
		}
	}
	return out
}
