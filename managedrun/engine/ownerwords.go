package engine

import (
	"slices"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
)

// What the owner says while the run works. A word on a held task is for
// whoever does that task from then on and for whoever reviews it, not only for
// the session it is sent to (B12 F81, F84), and what it settles is settled for
// the tasks built on that one: otherwise a later worker finds the same thing,
// and stops to ask it again (B12 F83).

// Bounds of what one instruction tells of the owner's words on other tasks.
// What was said about the task itself is never cut.
const (
	maxDecided     = 10
	maxDecidedText = 1500
)

// ownerWordsOn lists what the owner said about the task, oldest first.
func ownerWordsOn(st *runState, task string) []fact.OwnerWord {
	var out []fact.OwnerWord
	question := ""
	for _, f := range st.facts {
		if f.TaskID != task {
			continue
		}
		w := fact.OwnerWord{Task: task, Seq: f.Seq}
		switch f.Type {
		case fact.RouteDecided:
			if pl, _ := fact.Decode[fact.RouteDecidedPayload](f); pl.Action == fact.ActClarify {
				question = ""
				if cause, ok := st.factBySeq(f.Cause); ok && cause.Type == fact.CompletionReported {
					rep, _ := fact.Decode[fact.CompletionReportedPayload](cause)
					question = rep.Summary
				}
			}
			continue
		case fact.TaskReopened:
			if f.Principal == "" {
				continue
			}
			for i := range out {
				out[i].Older = true
			}
			pl, _ := fact.Decode[fact.TaskReopenedPayload](f)
			w.How, w.Text = fact.SaidOnReopen, strings.TrimSpace(pl.Reason)
		case fact.HoldResolved:
			pl, _ := fact.Decode[fact.HoldResolvedPayload](f)
			w.How, w.Text = fact.SaidOnHold, strings.TrimSpace(pl.Note)
			switch of := commandOf(st, f); {
			case of == fact.RequestRevised:
				w.How, w.Question, w.Text = fact.SaidOnQuestion, question, strings.TrimSpace(strings.TrimPrefix(pl.Note, clarificationPrefix))
			case f.Principal == "" || of != "":
				// The engine's own note: a limit that has passed, a budget
				// granted, paths opened.
				continue
			}
		case fact.DecisionAnswered:
			pl, _ := fact.Decode[fact.DecisionAnsweredPayload](f)
			w.How, w.Question, w.Text = fact.SaidOnDecision, pl.Decision, strings.TrimSpace(pl.Answer)
			// Another answer to the same thing stands for the one before it.
			out = slices.DeleteFunc(out, func(o fact.OwnerWord) bool { return o.How == w.How && o.Question == w.Question })
		default:
			continue
		}
		if w.Text != "" {
			out = append(out, w)
		}
	}
	return out
}

// commandOf is the kind of fact the command that resolved a hold was for: a
// grant, a widened scope or an answer, whose note the engine writes; "" when
// the hold was what it was about.
func commandOf(st *runState, f fact.Fact) fact.Type {
	if f.Command == "" {
		return ""
	}
	for _, o := range st.facts {
		if o.Command == f.Command {
			switch o.Type {
			case fact.BudgetGranted, fact.ScopeExtensionApproved, fact.RequestRevised:
				return o.Type
			}
		}
	}
	return ""
}

// notesOn are the owner's words on the task's holds and on what its worker left
// to decide, oldest first. Its reopen reasons and the answers to its questions
// have places of their own (reopensOf, clarificationsOf).
func notesOn(st *runState, task string) []fact.OwnerWord {
	return slices.DeleteFunc(ownerWordsOn(st, task), func(w fact.OwnerWord) bool {
		return w.How != fact.SaidOnHold && w.How != fact.SaidOnDecision
	})
}

// decidedOn are what the task's worker left to decide and the owner decided
// while the run went on, since the task was last opened again.
func decidedOn(st *runState, task string) []fact.OwnerWord {
	return slices.DeleteFunc(ownerWordsOn(st, task), func(w fact.OwnerWord) bool { return w.How != fact.SaidOnDecision || w.Older })
}

// decidedBefore are the owner's words after the fact since on the tasks this
// one is built on, oldest first, each on one line; over is how many older ones
// there were.
func decidedBefore(st *runState, pt *plan.Task, since int64) (out []fact.OwnerWord, over int) {
	for id := range builtOn(st.plan, pt.ID) {
		for _, w := range ownerWordsOn(st, id) {
			if w.Seq > since {
				w.Question, w.Text = fact.CutLine(w.Question, maxDecidedText), fact.CutLine(w.Text, maxDecidedText)
				out = append(out, w)
			}
		}
	}
	slices.SortFunc(out, func(a, b fact.OwnerWord) int { return int(a.Seq - b.Seq) })
	if len(out) > maxDecided {
		over = len(out) - maxDecided
		out = out[over:]
	}
	return out, over
}

// builtOn are the tasks that task id depends on, directly or through others.
func builtOn(p *plan.Plan, id string) map[string]bool {
	on := map[string]bool{}
	for next := []string{id}; len(next) > 0; next = next[1:] {
		t, ok := p.Task(next[0])
		if !ok {
			continue
		}
		for _, d := range t.DependsOn {
			if d.Task != id && !on[d.Task] {
				on[d.Task] = true
				next = append(next, d.Task)
			}
		}
	}
	return on
}

// instructedAt is the fact of the attempt's last instruction, 0 before one.
func instructedAt(st *runState, attempt string) int64 {
	f, _ := st.last(fact.RepairSent, func(f fact.Fact) bool { return f.AttemptID == attempt })
	if s, _ := st.last(fact.AttemptStarted, func(f fact.Fact) bool { return f.AttemptID == attempt }); s.Seq > f.Seq {
		return s.Seq
	}
	return f.Seq
}
