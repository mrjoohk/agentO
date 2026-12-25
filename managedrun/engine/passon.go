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
// review does the same (review.StateOutside). The owner reads both with the
// final package; the worker that may change the file is told when it starts,
// so that the run does not leave to the owner what it can still settle.

// maxPassedOn bounds what one worker is told; the owner sees the rest.
const maxPassedOn = 20

// passOn lists what the other tasks' reviews and workers said about files the
// task may change: the reviews' defects first, the graver before the lighter,
// then the workers' words in the order of the plan. A defect whose quoted
// text is gone from the attempt's base is settled and left out. A sentence of
// a worker that names no file of the task is the owner's only: nobody can
// tell whom it concerns. over is how many there were more than are listed.
func (c *Controller) passOn(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView) (out []fact.PassedIssue, over int, err error) {
	scope := writeScope(pt, tv)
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
		for _, d := range outsideOf(st, other.ID) {
			if d.Path != "" && mine(d.Path) {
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
		inBase := tasksIn(st, tv.BaseSHA)
		for _, w := range words {
			if !slices.ContainsFunc(files, func(p string) bool { return fact.NamesFile(w.Text, p) }) {
				continue
			}
			is := fact.PassedIssue{From: w.from, By: fact.ByWorker, Text: w.Text}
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
