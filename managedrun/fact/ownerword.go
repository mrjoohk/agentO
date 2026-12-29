package fact

import "strings"

// How the owner said something about a task while the run worked (OwnerWord).
const (
	// SaidOnHold came with the decision that let a held task go on.
	SaidOnHold = "hold"
	// SaidOnReopen is why the owner opened a finished task again.
	SaidOnReopen = "reopen"
	// SaidOnQuestion answers a question of the task's worker.
	SaidOnQuestion = "question"
	// SaidOnDecision answers what the task's worker left for the owner to
	// decide (OpenIssue.Decide), which holds nothing up.
	SaidOnDecision = "decision"
)

// OwnerWord is something the owner said about a task while the run worked. It
// is part of what is asked of that task, and settles the matter for the tasks
// built on it (B12 F81, F83, F84).
type OwnerWord struct {
	Task string `json:"task"`
	How  string `json:"how"`
	// Question is what the worker had asked (SaidOnQuestion) or left to decide
	// (SaidOnDecision).
	Question string `json:"question,omitempty"`
	Text     string `json:"text"`
	// Older is true for what was said before the owner opened the task again:
	// where the two differ, the reason for that holds.
	Older bool  `json:"older,omitempty"`
	Seq   int64 `json:"seq"`
}

// String is the word on one line, for the brief of a reviewer:
// "T03, when it was opened again: write the brackets".
func (w OwnerWord) String() string {
	s := w.Task
	switch w.How {
	case SaidOnReopen:
		s += ", when it was opened again"
	case SaidOnQuestion:
		s += ", asked \"" + strings.Join(strings.Fields(w.Question), " ") + "\""
	case SaidOnDecision:
		s += ", on what its worker left to decide, \"" + strings.Join(strings.Fields(w.Question), " ") + "\""
	default:
		s += ", when it was held"
	}
	if w.Older {
		s += " (before it was last opened again)"
	}
	return s + ": " + strings.Join(strings.Fields(w.Text), " ")
}
