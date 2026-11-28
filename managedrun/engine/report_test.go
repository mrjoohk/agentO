package engine_test

import (
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/router"
)

// TestParseCompletionReport: the report a real worker leaves as text is found
// with prose and code fences around it; the last one counts; anything that is
// not a report (no status, an unknown status, broken JSON, an object nested in
// other JSON such as quoted tool output) is not one.
func TestParseCompletionReport(t *testing.T) {
	report := `{"status":"done","summary":"added 2+2","self_checks":["go test"],"open_issues":[],"contract_concerns":[],"scope_extension":["docs/a.md"],"rules_digest":"sha256:r"}`
	cases := []struct {
		name, text   string
		ok           bool
		status, summ string
	}{
		{"bare", report, true, "done", "added 2+2"},
		{"prose and fence", "변경을 마쳤습니다.\n\n```json\n" + report + "\n```\n감사합니다.", true, "done", "added 2+2"},
		{"pretty printed", "{\n  \"status\": \"blocked\",\n  \"summary\": \"contract broken\",\n  \"contract_concerns\": [{\"artifact\": \"api\", \"problem\": \"x\", \"evidence\": \"y\"}]\n}", true, "blocked", "contract broken"},
		{"last wins", `{"status":"needs_input","summary":"first"} then {"status":"done","summary":"second"}`, true, "done", "second"},
		{"nested inside other JSON", `{"result": {"status":"needs_input","summary":"which file?"}}`, false, fact.ReportNone, ""},
		{"quoted tool output", `lint printed {"check":{"status":"done","summary":"lint"}} . I still need to fix tests.`, false, fact.ReportNone, ""},
		{"report after quoted output", `{"check":{"status":"blocked"}} then {"status":"done","summary":"fixed"}`, true, "done", "fixed"},
		{"no report", "작업을 끝냈습니다. 시험도 통과합니다.", false, fact.ReportNone, ""},
		{"object without status", `{"summary":"done"}`, false, fact.ReportNone, ""},
		{"unknown status", `{"status":"finished","summary":"x"}`, false, fact.ReportNone, ""},
		{"broken JSON", `{"status":"done","summary":"x"`, false, fact.ReportNone, ""},
		{"braces in prose", "map[string]int{} 를 썼고 {중괄호}도 있다", false, fact.ReportNone, ""},
	}
	for _, c := range cases {
		out, ok := engine.ParseCompletionReport(c.text)
		if ok != c.ok || out.Status != c.status || out.Summary != c.summ {
			t.Errorf("%s: ok=%v status=%q summary=%q", c.name, ok, out.Status, out.Summary)
		}
	}
	out, _ := engine.ParseCompletionReport("```\n" + report + "\n```")
	if out.RulesDigest != "sha256:r" || len(out.ScopeExtension) != 1 || out.ScopeExtension[0] != "docs/a.md" {
		t.Fatalf("fields: %+v", out)
	}
	if string(out.Report) != report {
		t.Fatalf("raw report = %s", out.Report)
	}
	// The format the engine asks for is itself a parseable report once the
	// placeholders are filled in.
	format := router.ReportFormat("sha256:r")
	line := format[strings.IndexByte(format, '{'):]
	line = line[:strings.IndexByte(line, '\n')]
	if _, ok := engine.ParseCompletionReport(strings.Replace(line, "done|blocked|needs_input", "done", 1)); !ok {
		t.Fatalf("the requested format does not parse: %s", line)
	}
	// Without a configured digest the field is not asked for at all (B12 F7:
	// an empty "rules_digest":"" made real workers write a rules summary),
	// and the format still parses.
	bare := router.ReportFormat("")
	if strings.Contains(bare, "rules_digest") {
		t.Fatalf("empty digest still asks for rules_digest:\n%s", bare)
	}
	line = bare[strings.IndexByte(bare, '{'):]
	line = line[:strings.IndexByte(line, '\n')]
	if out, ok := engine.ParseCompletionReport(strings.Replace(line, "done|blocked|needs_input", "done", 1)); !ok || out.RulesDigest != "" {
		t.Fatalf("the format without a digest does not parse: %s", line)
	}
	// With a digest the value is quoted as JSON and the worker is told to copy it.
	if !strings.Contains(format, `"rules_digest":"sha256:r"`) || !strings.Contains(format, "그대로 적어라") {
		t.Fatalf("digest format:\n%s", format)
	}
	// A huge message is searched only at its end, where the report is.
	if out, ok := engine.ParseCompletionReport(strings.Repeat("x", 400<<10) + report); !ok || out.Status != "done" {
		t.Fatal("report at the end of a long message not found")
	}
}
