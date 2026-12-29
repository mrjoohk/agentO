package fact

import (
	"encoding/json"
	"slices"
	"strings"
)

// What a worker says is left open (B12 F69). A completion report has a list
// of open issues: what the worker could not check, what is still wrong, what
// it saw in another task's work. The host does not act on them, so they are
// shown to the owner as they were written: with the task and in the final
// package.

// OpenIssue is one of them.
type OpenIssue struct {
	Text string `json:"text"`
	// Decide is true for what the worker says the owner has to decide before
	// the result is applied (owner_decisions of its report): a requirement not
	// kept as it is written, a choice between two that contradict each other,
	// something that behaves otherwise than before. It is the worker's word,
	// which the host does not guess from the sentence (B12 F80).
	Decide bool `json:"owner_decides,omitempty"`
	// Answer is what the owner decided on it while the run went on (B12 F86).
	Answer string `json:"owner_answer,omitempty"`
	// Earlier is true for one of an earlier report of the attempt that the
	// last report does not repeat: it may have been settled since, and the
	// worker did not say so. A worker that was asked for the whole list
	// (RepairSentPayload.OpenTold) says it by leaving the issue out, and there
	// is no such issue.
	Earlier bool `json:"earlier,omitempty"`
	// Since are the files the text names that tasks of the run changed after
	// the attempt began (B12 F73). It says that the owner may read about
	// something settled, not that it is: the host does not know what the
	// sentence is about.
	Since []FileChange `json:"changed_since,omitempty"`
}

// Waits is true for what the owner has yet to decide.
func (i OpenIssue) Waits() bool { return i.Decide && i.Answer == "" }

// FileChange is a file and the tasks that changed it, in the order their work
// was integrated.
type FileChange struct {
	Path  string   `json:"path"`
	Tasks []string `json:"tasks"`
}

// Who said what a PassedIssue holds.
const (
	ByWorker = "worker"
	ByReview = "review"
)

// PassedIssue is something another task's worker or review said about a file
// this task may change, as the worker of this attempt was told at its start
// (B12 F72).
type PassedIssue struct {
	// From is the task whose worker or review said it.
	From string `json:"from"`
	By   string `json:"by"`
	// Severity and Place ("<path>:<line>") are a review's.
	Severity string `json:"severity,omitempty"`
	Place    string `json:"place,omitempty"`
	Text     string `json:"text"`
	// Since is as in OpenIssue, for what the attempt's base holds.
	Since []FileChange `json:"changed_since,omitempty"`
	// Decide and Answer are as in OpenIssue.
	Decide bool   `json:"owner_decides,omitempty"`
	Answer string `json:"owner_answer,omitempty"`
}

// String is the issue on one line: "T01's review [major] src/a.go:12: rounds
// down", "T01's worker: a.go is slow (changed since: a.go by T02)".
func (p PassedIssue) String() string {
	s := p.From + "'s " + p.By
	if p.Severity != "" {
		s += " [" + p.Severity + "]"
	}
	if p.Place != "" {
		s += " " + p.Place
	}
	s += ": " + p.Text
	switch {
	case p.Answer != "":
		s += " (the owner decided: " + OneLine(p.Answer) + ")"
	case p.Decide:
		s += " (for the owner to decide)"
	}
	if len(p.Since) > 0 {
		s += " (changed since: " + ChangedSince(p.Since) + ")"
	}
	return s
}

// ChangedSince writes file changes as "a.go by T02, T03; b.go by T04".
func ChangedSince(cs []FileChange) string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Path+" by "+strings.Join(c.Tasks, ", "))
	}
	return strings.Join(out, "; ")
}

// Bounds of what one report adds. A report with more says more elsewhere: the
// whole of it stays in the ledger.
const (
	maxOpenIssues    = 20
	maxOpenIssueText = 500
)

// maxSaid bounds what a worker that stopped says to the owner.
const maxSaid = 1500

// StoppedSaying is what the worker wrote in a report that ended its work
// before it was done (blocked, needs_input), on one line; "" for any other
// fact. The report format asks for the question there, and a worker that
// cannot go on says why (B12 F82).
func StoppedSaying(f Fact) string {
	if f.Type != CompletionReported {
		return ""
	}
	pl, _ := Decode[CompletionReportedPayload](f)
	if pl.Status != ReportBlocked && pl.Status != ReportNeedsInput {
		return ""
	}
	return CutLine(pl.Summary, maxSaid)
}

// ReportedIssues reads the open issues of a completion report: its
// owner_decisions, its open_issues, and, when the work is reported done, its
// contract_concerns.
// Those of a blocked report are a contract defect or a dispute, which the run
// decides on; a finished task's nobody would see. Those about one of the
// review findings that hold the task (findings, by ID) are a dispute in either
// report, which the next review judges.
func ReportedIssues(status string, report json.RawMessage, findings map[string]bool) []OpenIssue {
	var rep struct {
		Decisions json.RawMessage `json:"owner_decisions"`
		Open      json.RawMessage `json:"open_issues"`
		Concerns  json.RawMessage `json:"contract_concerns"`
	}
	if len(report) == 0 || json.Unmarshal(report, &rep) != nil {
		return nil
	}
	decisions := listed(rep.Decisions)
	items := append(slices.Clone(decisions), listed(rep.Open)...)
	if status == ReportDone {
		for _, raw := range listed(rep.Concerns) {
			var about struct {
				Artifact string `json:"artifact"`
			}
			if json.Unmarshal(raw, &about) != nil || !findings[about.Artifact] {
				items = append(items, raw)
			}
		}
	}
	var out []OpenIssue
	for i, raw := range items {
		if text := issueText(raw); text != "" && !hasIssue(out, text) && len(out) < maxOpenIssues {
			out = append(out, OpenIssue{Text: text, Decide: i < len(decisions)})
		}
	}
	return out
}

func hasIssue(is []OpenIssue, text string) bool {
	return slices.ContainsFunc(is, func(i OpenIssue) bool { return i.Text == text })
}

// notReplaced are the open issues that stay when the report of a worker that
// was asked for the whole of both lists comes in: those of a list the report
// has, were it an empty one, are gone. A report without the list says nothing
// about what is still open. What the owner decided stays: the worker is told
// not to write it again.
func notReplaced(is []OpenIssue, report json.RawMessage) []OpenIssue {
	var rep struct {
		Decisions json.RawMessage `json:"owner_decisions"`
		Open      json.RawMessage `json:"open_issues"`
	}
	if json.Unmarshal(report, &rep) != nil {
		return is
	}
	has := func(list json.RawMessage) bool { return len(list) > 0 && string(list) != "null" }
	var out []OpenIssue
	for _, i := range is {
		if i.Answer != "" || i.Decide && !has(rep.Decisions) || !i.Decide && !has(rep.Open) {
			out = append(out, i)
		}
	}
	return out
}

// blockingFindings are the IDs of the findings of a review that hold the task
// (review.Triaged, which this package does not know): a worker's
// contract_concerns may dispute them.
func blockingFindings(triaged json.RawMessage) map[string]bool {
	var tri struct {
		Dispositions []struct {
			Finding struct {
				ID       string `json:"id"`
				Severity string `json:"severity"`
			} `json:"finding"`
			State string `json:"state"`
		} `json:"dispositions"`
	}
	if len(triaged) == 0 || json.Unmarshal(triaged, &tri) != nil {
		return nil
	}
	ids := map[string]bool{}
	for _, d := range tri.Dispositions {
		if s := d.Finding.Severity; d.State == "ACCEPTED" && (s == "blocker" || s == "major") {
			ids[d.Finding.ID] = true
		}
	}
	return ids
}

// listed is the entries of a JSON list; a worker that has one thing to say may
// write it without the list.
func listed(raw json.RawMessage) []json.RawMessage {
	var items []json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &items) == nil {
		return items
	}
	return []json.RawMessage{raw}
}

// issueText is one entry as one line: a string as it is, a concern in the
// words of the report format, anything else as its JSON.
func issueText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) != nil {
		var c struct {
			Artifact string `json:"artifact"`
			Problem  string `json:"problem"`
			Evidence string `json:"evidence"`
		}
		if json.Unmarshal(raw, &c) == nil && c.Problem != "" {
			text = c.Problem
			if c.Artifact != "" {
				text = c.Artifact + ": " + text
			}
			if c.Evidence != "" {
				text += " (" + c.Evidence + ")"
			}
		} else {
			text = string(raw)
		}
	}
	text = OneLine(text)
	switch text {
	case "null", "{}", "[]":
		return ""
	}
	return text
}

// OneLine is a text on one line, cut where an open issue is.
func OneLine(text string) string { return CutLine(text, maxOpenIssueText) }

// CutLine is a text on one line of at most limit characters and an ellipsis.
func CutLine(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > limit {
		text = string(r[:limit]) + "…"
	}
	return text
}

// NamesFile reports whether a sentence names the file at path, a path from
// the root of the repository: as it is written there, with either slash and in
// any case, and not as a part of another path ("src/a.js" is not named by
// "lib/src/a.js" or "src/a.json"). What follows may be a line number or a
// word that is not ASCII ("README.md의"). A name with neither a folder nor an
// extension ("run") is a word as often as a file, so it counts only with a
// line number or in backquotes.
func NamesFile(text, path string) bool {
	if path == "" {
		return false
	}
	text = strings.ToLower(strings.ReplaceAll(text, "\\", "/"))
	path = strings.ToLower(path)
	plain := !strings.ContainsAny(path, "./")
	for from := 0; ; {
		i := strings.Index(text[from:], path)
		if i < 0 {
			return false
		}
		start := from + i
		end := start + len(path)
		before, after := text[:start], text[end:]
		if s, ok := strings.CutSuffix(before, "./"); ok {
			before = s
		}
		if !endsInPath(before) && !goesOn(after) &&
			(!plain || strings.HasSuffix(before, "`") && strings.HasPrefix(after, "`") || len(after) > 1 && after[0] == ':' && isDigit(after[1])) {
			return true
		}
		from = start + 1
	}
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func inName(b byte) bool { return b >= 'a' && b <= 'z' || isDigit(b) || b == '_' || b == '-' }

// endsInPath: what follows the text would be the rest of a longer path.
func endsInPath(s string) bool {
	return s != "" && (inName(s[len(s)-1]) || s[len(s)-1] == '/' || s[len(s)-1] == '.')
}

// goesOn: the text goes on with the rest of a longer path.
func goesOn(s string) bool {
	if s == "" {
		return false
	}
	return inName(s[0]) || s[0] == '/' || s[0] == '.' && len(s) > 1 && inName(s[1])
}

// changedSince fills in what tasks changed after the open issues were
// written: of the files they name, those a task integrated since the
// attempt's base was taken has changed.
func (d *deriver) changedSince() {
	for _, id := range d.order {
		t := d.tasks[id]
		for i := range t.OpenIssues {
			t.OpenIssues[i].Since = nil
			for _, other := range d.p.Run.Manifest.Items {
				in, ok := d.in[other]
				if !ok || other == id || in.seq < d.began[id] {
					continue
				}
				for _, p := range d.changed[in.snapshot] {
					if NamesFile(t.OpenIssues[i].Text, p) {
						t.OpenIssues[i].Since = addChange(t.OpenIssues[i].Since, p, other)
					}
				}
			}
		}
	}
}

func addChange(cs []FileChange, path, task string) []FileChange {
	for i := range cs {
		if cs[i].Path == path {
			cs[i].Tasks = append(cs[i].Tasks, task)
			return cs
		}
	}
	return append(cs, FileChange{Path: path, Tasks: []string{task}})
}

// mergeIssues is the attempt's open issues after another report: what it says,
// then what earlier reports said and it does not repeat (before). What was
// for the owner to decide stays so when it is said again without that.
func mergeIssues(before, now []OpenIssue) []OpenIssue {
	out := slices.Clone(now)
	for _, is := range before {
		if i := slices.IndexFunc(out, func(o OpenIssue) bool { return o.Text == is.Text }); i >= 0 {
			out[i].Decide, out[i].Answer = out[i].Decide || is.Decide, is.Answer
		} else {
			out = append(out, OpenIssue{Text: is.Text, Decide: is.Decide, Answer: is.Answer, Earlier: is.Answer == ""})
		}
	}
	return out
}
