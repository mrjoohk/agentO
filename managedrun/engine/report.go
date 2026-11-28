package engine

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
)

// maxReportScan bounds how much of a message is searched for a report.
const maxReportScan = 256 << 10

// ParseCompletionReport finds the completion report a worker leaves as its
// last message (router.ReportFormat): a JSON object with a status of done,
// blocked or needs_input. Text around it and code fences are tolerated; when
// the message holds several, the last one counts. Only objects at the top
// level of the text count: an object nested in other JSON (quoted tool
// output, say) is not a report. The object is kept as the
// raw report (contract concerns are read from it). ok is false when there is
// no report; the outcome then has status none, which makes the engine ask for
// one.
func ParseCompletionReport(text string) (out WorkerOutcome, ok bool) {
	out.Status = fact.ReportNone
	if len(text) > maxReportScan {
		text = text[len(text)-maxReportScan:]
	}
	var last json.RawMessage
	for i := strings.IndexByte(text, '{'); i >= 0; {
		dec := json.NewDecoder(strings.NewReader(text[i:]))
		var raw json.RawMessage
		if dec.Decode(&raw) == nil {
			// A whole object: a report or not, nothing inside it counts
			// (tool output quoted in the message can hold a "status").
			if isReport(raw) {
				last = raw
			}
			i += int(dec.InputOffset())
		} else {
			i++
		}
		next := strings.IndexByte(text[i:], '{')
		if next < 0 {
			break
		}
		i += next
	}
	if last == nil {
		return out, false
	}
	var rep struct {
		Status         string   `json:"status"`
		Summary        string   `json:"summary"`
		ScopeExtension []string `json:"scope_extension"`
		RulesDigest    string   `json:"rules_digest"`
	}
	_ = json.Unmarshal(last, &rep) // isReport decoded it already
	var compact bytes.Buffer
	if json.Compact(&compact, last) != nil {
		compact.Reset()
		compact.Write(last)
	}
	return WorkerOutcome{Status: rep.Status, Summary: rep.Summary, ScopeExtension: rep.ScopeExtension,
		RulesDigest: rep.RulesDigest, Report: json.RawMessage(compact.Bytes())}, true
}

func isReport(raw json.RawMessage) bool {
	var rep struct {
		Status *string `json:"status"`
	}
	if len(raw) == 0 || raw[0] != '{' || json.Unmarshal(raw, &rep) != nil || rep.Status == nil {
		return false
	}
	switch *rep.Status {
	case fact.ReportDone, fact.ReportBlocked, fact.ReportNeedsInput:
		return true
	}
	return false
}
