package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/pathglob"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// What one task leaves in the files of another (B12 F72). A worker may change
// only its own task's files, so it reports what it sees in others, and a
// review does the same (review.StateOutside). A review that lets a change
// through may still have something minor to say about it, which nobody has to
// act on then (B12 F77). The owner reads all of it with the final package; the
// worker that may change the file is told when it starts, or when the owner
// opens the file to it, so that the run does not leave to the owner what it
// can still settle.

// maxPassedOn bounds what one worker is told; the owner sees the rest.
const maxPassedOn = 20

// passOn lists what the other tasks' reviews and workers said about the files
// of scope, which the task may change: the reviews' defects first, the graver
// before the lighter and without the nits, then the workers' words in the
// order of the plan, what they left for the owner to decide before the rest.
// A defect whose quoted
// text is gone from the attempt's base is settled and left out. A sentence of
// a worker that names no file of the task is the owner's only: nobody can
// tell whom it concerns. But what a task this one is built on left for the
// owner to decide concerns it whatever it names: its worker would come upon
// the same thing, and stop to ask it again (B12 F83). over is how many there
// were more than are listed.
func (c *Controller) passOn(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView, scope []string) (out []fact.PassedIssue, over int, err error) {
	mine := func(path string) bool { return pathglob.MatchAny(scope, path, c.d.IgnoreCase) }
	type found struct {
		from string
		review.Finding
	}
	var defects []found
	var names, files []string
	type said struct {
		from string
		fact.OpenIssue
	}
	var words []said
	for _, other := range st.plan.Tasks {
		ov := st.proj.Task(other.ID)
		if other.ID == pt.ID || ov == nil {
			continue
		}
		left := outsideOf(st, other.ID)
		if ov.State != fact.StateCancelled {
			left = append(left, minorOf(st, ov)...)
		}
		for _, d := range left {
			if d.Path != "" && mine(d.Path) && review.Rank(d.Severity) > 0 {
				defects = append(defects, found{other.ID, d})
				names = append(names, tv.BaseSHA+":"+d.Path)
			}
		}
		if ov.State == fact.StateCancelled {
			// What it did is not in the run, so what it left open is not either.
			continue
		}
		for _, is := range ov.OpenIssues {
			words = append(words, said{other.ID, is})
		}
	}
	if len(defects) > 0 {
		blobs, err := gitx.ReadBlobs(ctx, c.d.Git, c.d.Repo, names)
		if err != nil {
			return nil, 0, err
		}
		slices.SortStableFunc(defects, func(a, b found) int { return cmp.Compare(review.Rank(b.Severity), review.Rank(a.Severity)) })
		for _, d := range defects {
			blob, there := blobs[tv.BaseSHA+":"+d.Path]
			if !there || d.Quote != "" && !review.Quoted(string(blob), d.Quote) {
				continue
			}
			out = append(out, fact.PassedIssue{From: d.from, By: fact.ByReview, Severity: d.Severity, Place: placeOf(d.Finding), Text: fact.OneLine(d.Claim)})
		}
	}
	if len(words) > 0 {
		tree, err := gitx.ListTree(ctx, c.d.Git, c.d.Repo, tv.BaseSHA)
		if err != nil {
			return nil, 0, err
		}
		for _, e := range tree {
			if mine(e.Path) {
				files = append(files, e.Path)
			}
		}
		slices.SortStableFunc(words, func(a, b said) int {
			switch {
			case a.Waits() == b.Waits():
				return 0
			case a.Waits():
				return -1
			}
			return 1
		})
		inBase, built := tasksIn(st, tv.BaseSHA), builtOn(st.plan, pt.ID)
		for _, w := range words {
			if w.Answer != "" && built[w.from] {
				// It is told as what the owner settled (decidedBefore).
				continue
			}
			if !(w.Decide && built[w.from]) && !slices.ContainsFunc(files, func(p string) bool { return fact.NamesFile(w.Text, p) }) {
				continue
			}
			is := fact.PassedIssue{From: w.from, By: fact.ByWorker, Text: w.Text, Decide: w.Decide, Answer: w.Answer}
			for _, ch := range w.Since {
				var by []string
				for _, t := range ch.Tasks {
					if inBase[t] {
						by = append(by, t)
					}
				}
				if len(by) > 0 {
					is.Since = append(is.Since, fact.FileChange{Path: ch.Path, Tasks: by})
				}
			}
			out = append(out, is)
		}
	}
	if len(out) > maxPassedOn {
		out, over = out[:maxPassedOn], len(out)-maxPassedOn
	}
	return out, over, nil
}

// passOnWidened is passOn for what the owner added to the write scope since
// the attempt's worker got its last instruction, without what it was told.
func (c *Controller) passOnWidened(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView) ([]fact.PassedIssue, int, error) {
	var added []string
	for _, f := range st.facts {
		switch {
		case f.TaskID != tv.ID:
		case f.Type == fact.AttemptStarted || f.Type == fact.RepairSent:
			added = nil
		case f.Type == fact.ScopeExtensionApproved:
			pl, _ := fact.Decode[fact.ScopeExtensionApprovedPayload](f)
			added = append(added, pl.Paths...)
		}
	}
	if len(added) == 0 {
		return nil, 0, nil
	}
	is, over, err := c.passOn(ctx, st, pt, tv, added)
	told := map[string]bool{}
	for _, i := range tv.PassedOn {
		told[i.String()] = true
	}
	return slices.DeleteFunc(is, func(i fact.PassedIssue) bool { return told[i.String()] }), over, err
}

// minorOf are the findings the review that let the task's adopted change
// through made of it all the same: minor ones and nits. An earlier review's
// are not among them: the worker was told of those with the repair, and the
// review after it says what is left.
func minorOf(st *runState, tv *fact.TaskView) []review.Finding {
	if tv.Adopted == nil {
		return nil
	}
	f, ok := st.last(fact.ReviewCompleted, func(f fact.Fact) bool {
		pl, _ := fact.Decode[fact.ReviewCompletedPayload](f)
		return f.TaskID == tv.ID && pl.Valid && pl.Snapshot == tv.Adopted.Snapshot
	})
	if !ok {
		return nil
	}
	pl, _ := fact.Decode[fact.ReviewCompletedPayload](f)
	var tri review.Triaged
	if json.Unmarshal(pl.Triaged, &tri) != nil {
		return nil
	}
	return tri.Accepted()
}

// tasksIn are the tasks whose items the commit of the integration holds.
func tasksIn(st *runState, commit string) map[string]bool {
	in := map[string]bool{}
	for _, it := range st.manifest.Items {
		in[it.TaskID] = true
		if it.Commit == commit {
			return in
		}
	}
	return nil
}

// outsideOf are the defects the task's reviews found in what the task may not
// change (review.StateOutside), each once. All its reviews count: a later one
// does not repeat them.
func outsideOf(st *runState, taskID string) []review.Finding {
	var found []review.Finding
	seen := map[string]bool{}
	for _, f := range st.facts {
		if f.Type != fact.ReviewCompleted || f.TaskID != taskID {
			continue
		}
		pl, _ := fact.Decode[fact.ReviewCompletedPayload](f)
		var tri review.Triaged
		if !pl.Valid || json.Unmarshal(pl.Triaged, &tri) != nil {
			continue
		}
		for _, d := range tri.Outside() {
			key := d.Path + "\x00" + strings.Join(strings.Fields(d.Quote), " ")
			if d.Quote == "" {
				key += "\x00" + d.Claim
			}
			if !seen[key] {
				seen[key] = true
				found = append(found, d)
			}
		}
	}
	return found
}

// placeOf is where a finding is: "<path>:<line>", or the path alone.
func placeOf(d review.Finding) string {
	if d.Path != "" && d.Line > 0 {
		return fmt.Sprintf("%s:%d", d.Path, d.Line)
	}
	return d.Path
}
