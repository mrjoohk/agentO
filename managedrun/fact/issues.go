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
	// Earlier is true for one of an earlier report of the attempt that the
	// last report does not repeat: it may have been settled since, and the
	// worker did not say so.
	Earlier bool `json:"earlier,omitempty"`
}

// Bounds of what one report adds. A report with more says more elsewhere: the
// whole of it stays in the ledger.
const (
	maxOpenIssues    = 20
	maxOpenIssueText = 500
)

// ReportedIssues reads the open issues of a completion report: its
// open_issues, and, when the work is reported done, its contract_concerns.
// Those of a blocked report are a contract defect or a dispute, which the run
// decides on; a finished task's nobody would see.
func ReportedIssues(status string, report json.RawMessage) []string {
	var rep struct {
		Open     json.RawMessage `json:"open_issues"`
		Concerns json.RawMessage `json:"contract_concerns"`
	}
	if len(report) == 0 || json.Unmarshal(report, &rep) != nil {
		return nil
	}
	items := listed(rep.Open)
	if status == ReportDone {
		items = append(items, listed(rep.Concerns)...)
	}
	var out []string
	for _, raw := range items {
		if text := issueText(raw); text != "" && !slices.Contains(out, text) && len(out) < maxOpenIssues {
			out = append(out, text)
		}
	}
	return out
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
	text = strings.Join(strings.Fields(text), " ")
	switch text {
	case "null", "{}", "[]":
		return ""
	}
	if r := []rune(text); len(r) > maxOpenIssueText {
		text = string(r[:maxOpenIssueText]) + "…"
	}
	return text
}

// mergeIssues is the attempt's open issues after another report: what it says,
// then what earlier reports said and it does not repeat.
func mergeIssues(before []OpenIssue, now []string) []OpenIssue {
	var out []OpenIssue
	for _, text := range now {
		out = append(out, OpenIssue{Text: text})
	}
	for _, is := range before {
		if !slices.Contains(now, is.Text) {
			out = append(out, OpenIssue{Text: is.Text, Earlier: true})
		}
	}
	return out
}
