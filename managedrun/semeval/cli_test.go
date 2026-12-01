package semeval

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// The cli backend is tested with a mock process: the test binary itself,
// started by the adapter the way it starts the CLI. With SEMEVAL_FAKE_CLI
// set, the binary plays the CLI: it records how it was started and writes
// the output its script says.
func TestMain(m *testing.M) {
	if dir := os.Getenv("SEMEVAL_FAKE_CLI"); dir != "" {
		os.Exit(fakeCLIMain(dir))
	}
	os.Exit(m.Run())
}

const (
	testCLIVersion = "2.1.138"
	testModel      = "claude-test-4-5-20251001"
)

// fakeStep is what one run of the fake CLI does.
type fakeStep struct {
	Stdout  string `json:"stdout"`
	Stderr  string `json:"stderr"`
	Exit    int    `json:"exit"`
	SleepMs int    `json:"sleep_ms"`
	// Pad writes this many extra bytes to standard output.
	Pad int `json:"pad"`
}

// fakeCall is how the fake CLI was started.
type fakeCall struct {
	Kind    string            `json:"kind"`
	Argv    []string          `json:"argv"`
	Cwd     string            `json:"cwd"`
	Entries int               `json:"entries"`
	Env     map[string]string `json:"env"`
	Stdin   string            `json:"stdin"`
}

func fakeCLIMain(dir string) int {
	record := func(c fakeCall) {
		b, _ := json.Marshal(c)
		f, err := os.OpenFile(filepath.Join(dir, "calls.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			os.Exit(97)
		}
		f.Write(append(b, '\n'))
		f.Close()
	}
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "--version" {
		record(fakeCall{Kind: "version"})
		v, err := os.ReadFile(filepath.Join(dir, "version"))
		if err != nil {
			v = []byte(testCLIVersion + " (Claude Code)\n")
		}
		os.Stdout.Write(v)
		return 0
	}
	n := 0
	for _, c := range readCalls(dir) {
		if c.Kind == "run" {
			n++
		}
	}
	var steps []fakeStep
	b, _ := os.ReadFile(filepath.Join(dir, "steps.json"))
	if json.Unmarshal(b, &steps) != nil || len(steps) == 0 {
		return 98
	}
	st := steps[min(n, len(steps)-1)]
	stdin, _ := io.ReadAll(os.Stdin)
	cwd, _ := os.Getwd()
	entries, _ := os.ReadDir(cwd)
	env := map[string]string{}
	for _, k := range append([]string{"CLAUDE_CODE_DISABLE_CLAUDE_MDS"}, keyEnv...) {
		if v, ok := os.LookupEnv(k); ok {
			env[k] = v
		}
	}
	busy := filepath.Join(dir, "busy")
	if f, err := os.OpenFile(busy, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err != nil {
		os.WriteFile(filepath.Join(dir, "overlap"), nil, 0o600)
	} else {
		f.Close()
		defer os.Remove(busy)
	}
	record(fakeCall{Kind: "run", Argv: args, Cwd: cwd, Entries: len(entries), Env: env, Stdin: string(stdin)})
	time.Sleep(time.Duration(st.SleepMs) * time.Millisecond)
	os.Stdout.WriteString(st.Stdout)
	if st.Pad > 0 {
		os.Stdout.WriteString(strings.Repeat(" ", st.Pad))
	}
	os.Stderr.WriteString(st.Stderr)
	return st.Exit
}

func readCalls(dir string) []fakeCall {
	f, err := os.Open(filepath.Join(dir, "calls.jsonl"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var calls []fakeCall
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	for sc.Scan() {
		var c fakeCall
		if json.Unmarshal(sc.Bytes(), &c) == nil {
			calls = append(calls, c)
		}
	}
	return calls
}

// fakeCLI is one script and what was recorded of its runs.
type fakeCLI struct{ dir string }

func newFakeCLI(t *testing.T, steps ...fakeStep) *fakeCLI {
	t.Helper()
	f := &fakeCLI{dir: t.TempDir()}
	b, _ := json.Marshal(steps)
	if err := os.WriteFile(filepath.Join(f.dir, "steps.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

// runs are the inference runs; probes counts the --version runs.
func (f *fakeCLI) runs() []fakeCall {
	var out []fakeCall
	for _, c := range readCalls(f.dir) {
		if c.Kind == "run" {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeCLI) started() int { return len(readCalls(f.dir)) }

// cliConfig is the default policy turned on for the fake CLI.
func cliConfig() CLIConfig {
	c := DefaultCLIConfig()
	model := testModel
	c.Enabled, c.Model, c.Executable = true, &model, os.Args[0]
	c.AttemptTimeoutSeconds, c.LogicalRequestDeadlineSeconds = 40, 100
	return c
}

// testCLI shortens every configured second to 200 ms and starts the fake
// with key variables set, so that their removal can be seen.
func testCLI(c CLIConfig, f *fakeCLI) *CLI {
	l := NewCLI(c)
	l.second = 200 * time.Millisecond
	l.environ = func() []string {
		return append(os.Environ(), "SEMEVAL_FAKE_CLI="+f.dir, "ANTHROPIC_API_KEY=placeholder-not-a-key", "anthropic_auth_token=t",
			"OPENAI_API_KEY=placeholder", "CODEX_API_KEY=k", "ANTHROPIC_BASE_URL=http://192.0.2.10", "CLAUDE_CODE_USE_BEDROCK=1",
			"CLAUDE_CODE_DISABLE_CLAUDE_MDS=0")
	}
	return l
}

// fakeRun describes the JSON a CLI run writes. goodRun is the shape observed
// from Claude Code 2.1.138 (appendix E, L05).
type fakeRun struct {
	NoInit, NoResult bool
	Tools            []string
	MCP, Plugins     []string
	KeySource        string
	Version          string
	ToolCalls        []string
	Rate             string
	IsError          bool
	Subtype          string
	APIStatus        int
	Result           string
	StopReason       string
	Models           []string
	Denials          int
	WebSearch        int
	Structured       string
}

func goodRun(structured string) fakeRun {
	return fakeRun{Tools: []string{"StructuredOutput"}, MCP: []string{}, Plugins: []string{}, KeySource: "none", Version: testCLIVersion,
		ToolCalls: []string{"StructuredOutput"}, Rate: "allowed", Subtype: "success", StopReason: "end_turn", Models: []string{testModel},
		Structured: structured}
}

func (r fakeRun) step() fakeStep { return fakeStep{Stdout: r.out()} }

func (r fakeRun) out() string {
	var msgs []any
	named := func(names []string) []any {
		out := []any{}
		for _, n := range names {
			out = append(out, map[string]any{"name": n, "status": "connected"})
		}
		return out
	}
	if !r.NoInit {
		msgs = append(msgs, map[string]any{"type": "system", "subtype": "init", "cwd": "C:\\tmp", "tools": r.Tools, "mcp_servers": named(r.MCP),
			"model": testModel, "permissionMode": "default", "slash_commands": []string{}, "apiKeySource": r.KeySource,
			"claude_code_version": r.Version, "plugins": named(r.Plugins)})
	}
	content := []any{map[string]any{"type": "thinking", "thinking": "..."}, map[string]any{"type": "text", "text": "Looking at the state."}}
	for _, name := range r.ToolCalls {
		content = append(content, map[string]any{"type": "tool_use", "id": "toolu_1", "name": name, "input": map[string]any{}})
	}
	msgs = append(msgs,
		map[string]any{"type": "assistant", "message": map[string]any{"model": testModel, "role": "assistant", "content": content}},
		map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "content": "ok"}}}},
		map[string]any{"type": "rate_limit_event", "rate_limit_info": map[string]any{"status": r.Rate, "rateLimitType": "five_hour"}})
	if !r.NoResult {
		usage := map[string]any{}
		for _, m := range r.Models {
			usage[m] = map[string]any{"inputTokens": 4347, "outputTokens": 939}
		}
		denials := []any{}
		for i := 0; i < r.Denials; i++ {
			denials = append(denials, map[string]any{"tool_name": "Bash"})
		}
		res := map[string]any{"type": "result", "subtype": r.Subtype, "is_error": r.IsError, "api_error_status": nil, "duration_ms": 9602,
			"num_turns": 2, "result": r.Result, "stop_reason": r.StopReason,
			"usage": map[string]any{"input_tokens": 4000, "cache_creation_input_tokens": 300, "cache_read_input_tokens": 47, "output_tokens": 939,
				"server_tool_use": map[string]any{"web_search_requests": r.WebSearch, "web_fetch_requests": 0}},
			"modelUsage": usage, "permission_denials": denials}
		if r.APIStatus != 0 {
			res["api_error_status"] = r.APIStatus
		}
		if r.Structured != "" {
			res["structured_output"] = json.RawMessage(r.Structured)
		}
		msgs = append(msgs, res)
	}
	b, _ := json.Marshal(msgs)
	return string(b)
}

const threeAnswers = `{"answers":{"relation_01":{"choice":"insufficient"},"missing_premise_01":{"noul":"yes"},"fit":{"level":1}}}`

func threeQuestions() Request { return testRequest(relationQ, premiseQ, fitQ) }

func TestCLIAnswersAreAccepted(t *testing.T) {
	f := newFakeCLI(t, goodRun(threeAnswers).step())
	req := threeQuestions()
	// The cli backend takes the original language: Korean is not refused.
	req.State = json.RawMessage(`{"claim":"모든 단위 시험이 통과한다.","evidence":"ok engine; FAIL router <TestRouteFallback>"}`)
	req.AuthorProvider = "codex"
	ev := testCLI(cliConfig(), f).Evaluate(context.Background(), req)
	if !ev.Completed() || ev.Availability != AvailAvailable || ev.ErrorClass != nil {
		t.Fatalf("got %s + %s, %v %s: %s", ev.ExecutionStatus, ev.Availability, ev.ErrorClass, ev.ErrorDetail, ev.ErrorMessage)
	}
	if ev.Backend != BackendCLI || ev.Provider != ProviderClaude || ev.ProviderProfileVersion != CLIProfileVersion || ev.DistributionSource != DistributionNone ||
		ev.CLIVersion != testCLIVersion || ev.RequestedModel != testModel || ev.ReturnedModel == nil || *ev.ReturnedModel != testModel ||
		ev.ToolsDisabled == nil || !*ev.ToolsDisabled || ev.SubscriptionLogin == nil || !*ev.SubscriptionLogin || ev.SameProviderAsAuthor ||
		ev.ProcessAttempts != 1 || ev.UsageInputTokens == nil || *ev.UsageInputTokens != 4347 || *ev.UsageOutputTokens != 939 ||
		ev.RequestDigest == "" || ev.RawResponseDigest == "" || len(ev.RawResponse) == 0 || ev.UsageUnknown {
		t.Fatalf("record: %+v", ev)
	}
	if len(ev.Answers) != 3 || ev.Answers[0].ChoiceRaw != "insufficient" || ev.Answers[1].NoulLabel != NoulYes ||
		ev.Answers[2].ScoreLevel == nil || *ev.Answers[2].ScoreLevel != 1 || ev.Answers[0].ClaimRef != "claim-1@1" {
		t.Fatalf("answers: %+v", ev.Answers)
	}
	// A label is not turned into a probability, and nothing else is made up.
	for _, a := range ev.Answers {
		if a.ProbabilitiesRaw != nil || a.ConfidenceRaw != nil || a.NoulRaw != nil || a.ScoreRaw != nil || a.ConfidenceDefinitionID != "" {
			t.Fatalf("answer %s carries a number the backend did not give: %+v", a.QuestionID, a)
		}
	}
	b, _ := json.Marshal(ev)
	for _, want := range []string{`"choice_raw":"insufficient","probabilities_raw":null,"confidence_raw":null`, `"noul_label":"yes","noul_raw":null`,
		`"score_raw":null,"score_level":1,"probabilities_raw":null`, `"distribution_source":"none"`, `"cli_version":"2.1.138"`,
		`"tools_disabled":true`, `"subscription_login":true`, `"calibration_status":"UNCALIBRATED"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("record JSON lacks %s:\n%s", want, b)
		}
	}

	if f.started() != 2 {
		t.Fatalf("%d processes, want the version probe and one run", f.started())
	}
	call := f.runs()[0]
	arg := func(name string) string {
		for i, a := range call.Argv {
			if a == name && i+1 < len(call.Argv) {
				return call.Argv[i+1]
			}
		}
		t.Fatalf("argv has no %s: %q", name, call.Argv)
		return ""
	}
	has := func(name string) bool {
		for _, a := range call.Argv {
			if a == name {
				return true
			}
		}
		return false
	}
	if !has("-p") || !has("--verbose") || !has("--strict-mcp-config") || !has("--no-session-persistence") || !has("--disable-slash-commands") ||
		has("--bare") || arg("--output-format") != "json" || arg("--tools") != "" || arg("--setting-sources") != "" ||
		arg("--model") != testModel || arg("--system-prompt") != cliInstruction {
		t.Fatalf("argv: %q", call.Argv)
	}
	var schema struct {
		Properties struct {
			Answers struct {
				Properties map[string]struct {
					Properties map[string]struct {
						Type string `json:"type"`
						Enum []any  `json:"enum"`
					} `json:"properties"`
					Required             []string `json:"required"`
					AdditionalProperties *bool    `json:"additionalProperties"`
				} `json:"properties"`
				Required []string `json:"required"`
			} `json:"answers"`
		} `json:"properties"`
	}
	if err := json.Unmarshal([]byte(arg("--json-schema")), &schema); err != nil {
		t.Fatal(err)
	}
	qs := schema.Properties.Answers.Properties
	if len(qs) != 3 || len(schema.Properties.Answers.Required) != 3 || len(qs["relation_01"].Properties["choice"].Enum) != 3 ||
		len(qs["missing_premise_01"].Properties["noul"].Enum) != 3 || len(qs["fit"].Properties["level"].Enum) != 4 ||
		qs["fit"].Properties["level"].Type != "integer" || qs["fit"].AdditionalProperties == nil || *qs["fit"].AdditionalProperties {
		t.Fatalf("schema: %s", arg("--json-schema"))
	}
	// The request goes on standard input, whole and unchanged.
	var in struct {
		State     json.RawMessage            `json:"state"`
		Questions map[string]json.RawMessage `json:"questions"`
		Model     *string                    `json:"model"`
	}
	if err := json.Unmarshal([]byte(call.Stdin), &in); err != nil || len(in.Questions) != 3 || in.Model != nil || !strings.Contains(string(in.State), "모든 단위 시험이") {
		t.Fatalf("stdin: %v %s", err, call.Stdin)
	}
	// The run's environment: no variable that selects a paid path.
	if len(call.Env) != 1 || call.Env["CLAUDE_CODE_DISABLE_CLAUDE_MDS"] != "1" {
		t.Fatalf("environment of the run: %v", call.Env)
	}
	// An empty folder that is gone afterwards.
	here, _ := os.Getwd()
	if call.Entries != 0 || call.Cwd == here {
		t.Fatalf("the run was in %s with %d entries", call.Cwd, call.Entries)
	}
	if _, err := os.Stat(call.Cwd); !os.IsNotExist(err) {
		t.Fatalf("the work folder %s is still there: %v", call.Cwd, err)
	}
}

func TestCLIDisabledStartsNothing(t *testing.T) {
	f := newFakeCLI(t, goodRun(threeAnswers).step())
	c := cliConfig()
	c.Enabled = false
	ev := testCLI(c, f).Evaluate(context.Background(), threeQuestions())
	if ev.ExecutionStatus != StatusNotRun || ev.Availability != AvailDisabled || ev.ErrorClass != nil || ev.Answers != nil || f.started() != 0 {
		t.Fatalf("got %s + %s, %v, %d processes", ev.ExecutionStatus, ev.Availability, ev.ErrorClass, f.started())
	}
	// The default policy is off and names no model.
	if d := DefaultCLIConfig(); d.Enabled || d.Model != nil || !d.RequireToolsDisabled {
		t.Fatalf("default policy: %+v", d)
	}
}

func TestCLIPolicyRefusalsStartNothing(t *testing.T) {
	str := func(s string) *string { return &s }
	cases := []struct {
		name          string
		change        func(*CLIConfig)
		class, detail string
	}{
		{"no model", func(c *CLIConfig) { c.Model = nil }, ClassConfigIncomplete, "MODEL"},
		{"model shaped like an option", func(c *CLIConfig) { c.Model = str("--dangerously-skip-permissions") }, ClassConfigIncomplete, "MODEL"},
		{"model with a space", func(c *CLIConfig) { c.Model = str("haiku --bare") }, ClassConfigIncomplete, "MODEL"},
		{"no approved version", func(c *CLIConfig) { c.ApprovedCLIVersion = nil }, ClassConfigIncomplete, "CLI_VERSION"},
		{"codex cannot confirm tools off", func(c *CLIConfig) { c.Provider = ProviderCodex }, ClassPolicyDenied, "TOOLS_NOT_DISABLED"},
		{"codex not implemented", func(c *CLIConfig) { c.Provider, c.RequireToolsDisabled = ProviderCodex, false }, ClassConfigIncomplete, "PROVIDER_NOT_IMPLEMENTED"},
		{"unknown provider", func(c *CLIConfig) { c.Provider = "gemini" }, ClassConfigIncomplete, "PROVIDER"},
		{"no executable", func(c *CLIConfig) { c.Executable = " " }, ClassConfigIncomplete, "EXECUTABLE"},
		{"cmd wrapper", func(c *CLIConfig) { c.Executable = `C:\npm\claude.cmd` }, ClassPolicyDenied, "SHELL_WRAPPER"},
		{"no question limit", func(c *CLIConfig) { c.MaxQuestionsPerRequest = 0 }, ClassConfigIncomplete, "LIMIT"},
		{"request limit below state limit", func(c *CLIConfig) { c.MaxRequestUTF8Bytes = 100 }, ClassConfigIncomplete, "LIMIT"},
		{"no attempt limit", func(c *CLIConfig) { c.AttemptTimeoutSeconds = 0 }, ClassConfigIncomplete, "TIME_LIMIT"},
		{"deadline below one attempt", func(c *CLIConfig) { c.LogicalRequestDeadlineSeconds = 10 }, ClassConfigIncomplete, "TIME_LIMIT"},
		{"three attempts", func(c *CLIConfig) { c.MaxAttemptsPerLogicalRequest = 3 }, ClassConfigIncomplete, "ATTEMPTS"},
		{"two at a time", func(c *CLIConfig) { c.ConcurrentRequests = 2 }, ClassConfigIncomplete, "CONCURRENCY"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeCLI(t, goodRun(threeAnswers).step())
			c := cliConfig()
			tc.change(&c)
			ev := testCLI(c, f).Evaluate(context.Background(), threeQuestions())
			wantStop(t, ev, StatusNotRun, AvailDisabled, tc.class, tc.detail)
			if f.started() != 0 {
				t.Fatalf("%d processes were started", f.started())
			}
		})
	}
}

func TestCLIBadRequestsStartNothing(t *testing.T) {
	long := strings.Repeat("x", 600)
	wide := Question{ID: "wide", Type: TypeChoice, Instructions: "Pick.", Abstain: "a" + long}
	for _, l := range "abcdefghijklmnopqrstuvwxyz" {
		wide.Options = append(wide.Options, Option{string(l) + long, "d"})
	}
	cases := []struct {
		name          string
		change        func(*Request)
		class, detail string
	}{
		{"no question", func(r *Request) { r.Questions = nil }, ClassInvalidRequest, "NO_QUESTIONS"},
		{"nine questions", func(r *Request) {
			r.Questions = nil
			for i := 0; i < 9; i++ {
				q := premiseQ
				q.ID += itoa(i)
				r.Questions = append(r.Questions, q)
			}
		}, ClassInputTooLarge, "QUESTION_COUNT"},
		{"one option", func(r *Request) { r.Questions[0].Options = r.Questions[0].Options[2:] }, ClassInvalidRequest, "OPTION_COUNT"},
		{"no abstain option", func(r *Request) { r.Questions[0].Abstain = "" }, ClassInvalidRequest, "NO_ABSTAIN_OPTION"},
		{"duplicate id", func(r *Request) { r.Questions[1].ID = r.Questions[0].ID }, ClassInvalidRequest, "DUPLICATE_QUESTION_ID"},
		{"state too large", func(r *Request) { r.State = json.RawMessage(`"` + strings.Repeat("x", 24576) + `"`) }, ClassInputTooLarge, "STATE_BYTES"},
		{"empty state", func(r *Request) { r.State = json.RawMessage(`{}`) }, ClassInvalidRequest, "STATE"},
		{"unknown language path", func(r *Request) { r.InputLanguagePath = "auto" }, ClassInvalidRequest, "LANGUAGE_PATH"},
		{"translated without a ref", func(r *Request) { r.InputLanguagePath = LanguageTranslated }, ClassInvalidRequest, "TRANSLATION_REF"},
		{"schema too large", func(r *Request) { r.Questions = []Question{wide} }, ClassInputTooLarge, "SCHEMA_BYTES"},
		{"request too large", func(r *Request) {
			for i := range r.Questions {
				r.Questions[i].Instructions = strings.Repeat("y", 22000)
			}
		}, ClassInputTooLarge, "REQUEST_BYTES"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeCLI(t, goodRun(threeAnswers).step())
			req := threeQuestions()
			req.Questions = append([]Question{}, req.Questions...)
			tc.change(&req)
			ev := testCLI(cliConfig(), f).Evaluate(context.Background(), req)
			wantStop(t, ev, StatusNotRun, AvailAvailable, tc.class, tc.detail)
			if f.started() != 0 {
				t.Fatalf("%d processes were started", f.started())
			}
		})
	}
}

func TestCLIVersionGate(t *testing.T) {
	t.Run("another version", func(t *testing.T) {
		f := newFakeCLI(t, goodRun(threeAnswers).step())
		os.WriteFile(filepath.Join(f.dir, "version"), []byte("2.2.0 (Claude Code)\n"), 0o600)
		ev := testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions())
		wantStop(t, ev, StatusError, AvailDegraded, ClassCLIVersionMismatch, "")
		if ev.CLIVersion != "2.2.0" || len(f.runs()) != 0 || ev.ProcessAttempts != 0 {
			t.Fatalf("version %q, %d runs", ev.CLIVersion, len(f.runs()))
		}
	})
	t.Run("not installed", func(t *testing.T) {
		f := newFakeCLI(t, goodRun(threeAnswers).step())
		c := cliConfig()
		c.Executable = filepath.Join(f.dir, "no-such-cli.exe")
		ev := testCLI(c, f).Evaluate(context.Background(), threeQuestions())
		wantStop(t, ev, StatusError, AvailDegraded, ClassBackendUnavailable, "CLI_NOT_FOUND")
	})
}

// What a run reports about itself decides whether it was an evaluation: the
// answers below are all well-formed and none is used.
func TestCLIIsolationIsReadFromTheRun(t *testing.T) {
	cases := []struct {
		name          string
		change        func(*fakeRun)
		class, detail string
	}{
		{"an API key was used", func(r *fakeRun) { r.KeySource = "ANTHROPIC_API_KEY" }, ClassIsolation, "API_KEY_SOURCE"},
		{"a file tool was on", func(r *fakeRun) { r.Tools = []string{"StructuredOutput", "Read"} }, ClassIsolation, "TOOLS"},
		{"an MCP server came up", func(r *fakeRun) { r.MCP = []string{"drive"} }, ClassIsolation, "TOOLS"},
		{"a plugin was loaded", func(r *fakeRun) { r.Plugins = []string{"atlassian"} }, ClassIsolation, "TOOLS"},
		{"no init message", func(r *fakeRun) { r.NoInit = true }, ClassIsolation, "NO_INIT"},
		{"the run is another version", func(r *fakeRun) { r.Version = "2.1.139" }, ClassCLIVersionMismatch, "RUN"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := goodRun(threeAnswers)
			tc.change(&r)
			f := newFakeCLI(t, r.step())
			ev := testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions())
			wantStop(t, ev, StatusError, AvailDegraded, tc.class, tc.detail)
			if len(f.runs()) != 1 {
				t.Fatalf("%d runs, want 1: this is not retried", len(f.runs()))
			}
		})
	}
}

func TestCLIToolTracesQuarantine(t *testing.T) {
	cases := []struct {
		name   string
		change func(*fakeRun)
		detail string
	}{
		{"a refused tool call", func(r *fakeRun) { r.Denials = 1 }, "PERMISSION_DENIALS"},
		{"a web search", func(r *fakeRun) { r.WebSearch = 1 }, "SERVER_TOOL"},
		{"a tool call in the transcript", func(r *fakeRun) { r.ToolCalls = []string{"Bash", "StructuredOutput"} }, "TOOL_CALL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := goodRun(threeAnswers)
			tc.change(&r)
			f := newFakeCLI(t, r.step())
			ev := testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions())
			wantStop(t, ev, StatusError, AvailAvailable, ClassToolUse, tc.detail)
			if len(f.runs()) != 1 {
				t.Fatalf("%d runs, want 1", len(f.runs()))
			}
		})
	}
}

func TestCLIModelMustMatch(t *testing.T) {
	other := "claude-test-4-5-20260101"
	t.Run("another model answered", func(t *testing.T) {
		r := goodRun(threeAnswers)
		r.Models = []string{other}
		f := newFakeCLI(t, r.step())
		ev := testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions())
		wantStop(t, ev, StatusError, AvailAvailable, ClassModelMismatch, "RETURNED_OTHER")
		if ev.ReturnedModel == nil || *ev.ReturnedModel != other || len(f.runs()) != 1 {
			t.Fatalf("returned model %v, %d runs", ev.ReturnedModel, len(f.runs()))
		}
	})
	t.Run("an alias is allowed by policy", func(t *testing.T) {
		r := goodRun(threeAnswers)
		r.Models = []string{other}
		f := newFakeCLI(t, r.step())
		c := cliConfig()
		c.AllowAlias = true
		ev := testCLI(c, f).Evaluate(context.Background(), threeQuestions())
		if !ev.Completed() || *ev.ReturnedModel != other || ev.RequestedModel != testModel {
			t.Fatalf("got %s, asked %s, returned %v", ev.ExecutionStatus, ev.RequestedModel, ev.ReturnedModel)
		}
	})
	t.Run("two models", func(t *testing.T) {
		r := goodRun(threeAnswers)
		r.Models = []string{testModel, other}
		f := newFakeCLI(t, r.step())
		wantStop(t, testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions()), StatusError, AvailAvailable, ClassModelMismatch, "SEVERAL_MODELS")
	})
	t.Run("no model reported", func(t *testing.T) {
		r := goodRun(threeAnswers)
		r.Models = nil
		f := newFakeCLI(t, r.step())
		wantStop(t, testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions()), StatusError, AvailAvailable, ClassModelMismatch, "NOT_REPORTED")
	})
}

func TestCLIBrokenAnswersAreRejectedWhole(t *testing.T) {
	answers := func(relation, premise, fit string) fakeStep {
		return goodRun(`{"answers":{"relation_01":` + relation + `,"missing_premise_01":` + premise + `,"fit":` + fit + `}}`).step()
	}
	ok := [3]string{`{"choice":"insufficient"}`, `{"noul":"yes"}`, `{"level":1}`}
	noResult := goodRun(threeAnswers)
	noResult.NoResult = true
	cases := []struct {
		name   string
		step   fakeStep
		detail string
	}{
		{"label outside the options", answers(`{"choice":"probably"}`, ok[1], ok[2]), "LABEL_NOT_ALLOWED"},
		{"label of another case", answers(`{"choice":"Insufficient"}`, ok[1], ok[2]), "LABEL_NOT_ALLOWED"},
		{"noul outside the three", answers(ok[0], `{"noul":"maybe"}`, ok[2]), "LABEL_NOT_ALLOWED"},
		{"noul as a boolean", answers(ok[0], `{"noul":true}`, ok[2]), "MALFORMED_ANSWER"},
		{"level past the rubric", answers(ok[0], ok[1], `{"level":4}`), "LABEL_NOT_ALLOWED"},
		{"negative level", answers(ok[0], ok[1], `{"level":-1}`), "LABEL_NOT_ALLOWED"},
		{"level between two", answers(ok[0], ok[1], `{"level":1.5}`), "LABEL_NOT_ALLOWED"},
		{"choice answered as a noul", answers(`{"noul":"yes"}`, ok[1], ok[2]), "TYPE_MISMATCH"},
		{"two kinds in one answer", answers(`{"choice":"supports","level":0}`, ok[1], ok[2]), "TYPE_MISMATCH"},
		{"empty answer", answers(`{}`, ok[1], ok[2]), "TYPE_MISMATCH"},
		{"missing answer", goodRun(`{"answers":{"relation_01":` + ok[0] + `,"fit":` + ok[2] + `}}`).step(), "MISSING_ANSWER"},
		{"answer nobody asked for", goodRun(`{"answers":{"relation_01":` + ok[0] + `,"missing_premise_01":` + ok[1] + `,"fit":` + ok[2] + `,"extra":{"noul":"no"}}}`).step(), "UNEXPECTED_ANSWER"},
		{"no answers object", goodRun(`{"relation_01":` + ok[0] + `}`).step(), "NO_ANSWERS"},
		{"answers as a list", goodRun(`{"answers":[` + ok[0] + `]}`).step(), "MALFORMED_OUTPUT"},
		{"output is not the JSON list", fakeStep{Stdout: `insufficient, yes, 1`}, "MALFORMED_OUTPUT"},
		{"output cut short", fakeStep{Stdout: goodRun(threeAnswers).out()[:400]}, "MALFORMED_OUTPUT"},
		{"no result message", noResult.step(), "NO_RESULT"},
		{"too much output", fakeStep{Stdout: goodRun(threeAnswers).out(), Pad: maxResponseBytes}, "OUTPUT_TOO_LARGE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeCLI(t, tc.step, goodRun(threeAnswers).step())
			ev := testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions())
			wantStop(t, ev, StatusError, AvailDegraded, ClassContractError, tc.detail)
			// A wrong answer is not asked for again, and not repaired.
			if len(f.runs()) != 1 {
				t.Fatalf("%d runs, want 1", len(f.runs()))
			}
		})
	}
}

func TestCLIRefusal(t *testing.T) {
	none := goodRun("")
	none.ToolCalls = nil
	refused := none
	refused.StopReason = "refusal"
	t.Run("the stop reason says so", func(t *testing.T) {
		f := newFakeCLI(t, refused.step(), goodRun(threeAnswers).step())
		ev := testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions())
		wantStop(t, ev, StatusError, AvailAvailable, ClassRefused, "STOP_REASON")
		if len(f.runs()) != 1 {
			t.Fatalf("%d runs, want 1", len(f.runs()))
		}
	})
	t.Run("no structured output twice", func(t *testing.T) {
		f := newFakeCLI(t, none.step())
		ev := testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions())
		wantStop(t, ev, StatusError, AvailAvailable, ClassRefused, "NO_STRUCTURED_OUTPUT")
		if len(f.runs()) != 2 || ev.ProcessAttempts != 2 {
			t.Fatalf("%d runs, want 2", len(f.runs()))
		}
	})
	t.Run("no structured output, then an answer", func(t *testing.T) {
		f := newFakeCLI(t, none.step(), goodRun(threeAnswers).step())
		ev := testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions())
		if !ev.Completed() || ev.ProcessAttempts != 2 || len(ev.Answers) != 3 {
			t.Fatalf("got %s after %d attempts: %s", ev.ExecutionStatus, ev.ProcessAttempts, ev.ErrorMessage)
		}
	})
}

// The subscription's limit and a lost login end the evaluation at once. The
// second step of every script is a good answer that must not be reached.
func TestCLISubscriptionIsNotRetried(t *testing.T) {
	failed := func(change func(*fakeRun)) fakeStep {
		r := goodRun("")
		r.IsError, r.ToolCalls = true, nil
		change(&r)
		return fakeStep{Stdout: r.out(), Exit: 1}
	}
	cases := []struct {
		name   string
		step   fakeStep
		detail string
	}{
		{"limit in the result text", failed(func(r *fakeRun) { r.Result = "Claude AI usage limit reached|1796042400" }), "LIMIT"},
		{"limit in the rate event", failed(func(r *fakeRun) { r.Rate, r.Result = "rejected", "request failed" }), "LIMIT"},
		{"status 429", failed(func(r *fakeRun) { r.APIStatus, r.Result = 429, "API Error" }), "LIMIT"},
		{"status 401", failed(func(r *fakeRun) { r.APIStatus, r.Result = 401, "API Error" }), "LOGIN"},
		{"login text in the result", failed(func(r *fakeRun) { r.Result = "Invalid API key · Please run /login" }), "LOGIN"},
		{"login text on standard error", fakeStep{Stderr: "Not logged in. Please run /login\n", Exit: 1}, "LOGIN"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeCLI(t, tc.step, goodRun(threeAnswers).step())
			ev := testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions())
			wantStop(t, ev, StatusError, AvailDegraded, ClassSubscription, tc.detail)
			runs := f.runs()
			if len(runs) != 1 {
				t.Fatalf("%d runs, want 1", len(runs))
			}
			// Nothing moved to a key.
			if len(runs[0].Env) != 1 {
				t.Fatalf("environment of the run: %v", runs[0].Env)
			}
		})
	}
}

func TestCLIFailureIsRetriedOnce(t *testing.T) {
	crash := fakeStep{Stdout: "panic: something broke", Stderr: "fatal error\n", Exit: 3}
	gaveUp := goodRun("")
	gaveUp.IsError, gaveUp.Subtype, gaveUp.ToolCalls = true, "error_max_structured_output_retries", nil
	t.Run("a crash, then an answer", func(t *testing.T) {
		f := newFakeCLI(t, crash, goodRun(threeAnswers).step())
		ev := testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions())
		if !ev.Completed() || ev.ProcessAttempts != 2 || len(f.runs()) != 2 {
			t.Fatalf("got %s after %d attempts: %s", ev.ExecutionStatus, ev.ProcessAttempts, ev.ErrorMessage)
		}
	})
	t.Run("two crashes", func(t *testing.T) {
		f := newFakeCLI(t, crash)
		ev := testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions())
		wantStop(t, ev, StatusError, AvailDegraded, ClassBackendError, "RUN_FAILED")
		if len(f.runs()) != 2 {
			t.Fatalf("%d runs, want 2", len(f.runs()))
		}
	})
	t.Run("one attempt allowed", func(t *testing.T) {
		f := newFakeCLI(t, crash, goodRun(threeAnswers).step())
		c := cliConfig()
		c.MaxAttemptsPerLogicalRequest = 1
		ev := testCLI(c, f).Evaluate(context.Background(), threeQuestions())
		wantStop(t, ev, StatusError, AvailDegraded, ClassBackendError, "RUN_FAILED")
		if len(f.runs()) != 1 {
			t.Fatalf("%d runs, want 1", len(f.runs()))
		}
	})
	t.Run("the CLI gave up on the schema twice", func(t *testing.T) {
		f := newFakeCLI(t, gaveUp.step())
		ev := testCLI(cliConfig(), f).Evaluate(context.Background(), threeQuestions())
		wantStop(t, ev, StatusError, AvailAvailable, ClassContractError, "SCHEMA_RETRIES")
		if len(f.runs()) != 2 {
			t.Fatalf("%d runs, want 2", len(f.runs()))
		}
	})
}

func TestCLIAttemptTimesOut(t *testing.T) {
	f := newFakeCLI(t, fakeStep{SleepMs: 60000}, goodRun(threeAnswers).step())
	c := cliConfig()
	c.AttemptTimeoutSeconds = 5 // 1 s in the test
	start := time.Now()
	ev := testCLI(c, f).Evaluate(context.Background(), threeQuestions())
	wantStop(t, ev, StatusTimedOut, AvailDegraded, ClassTimedOut, "ATTEMPT")
	// The provider may have done the work; a run that ran out of time is not
	// started again.
	if !ev.UsageUnknown || len(f.runs()) != 1 || time.Since(start) > 20*time.Second {
		t.Fatalf("usage unknown %v, %d runs, %s", ev.UsageUnknown, len(f.runs()), time.Since(start))
	}
}

func TestCLIRequestDeadline(t *testing.T) {
	f := newFakeCLI(t, fakeStep{SleepMs: 60000})
	c := cliConfig()
	// 3 s in the test: room for the version probe on a busy machine. The
	// deadline started before the attempt, so it is the one that passes.
	c.AttemptTimeoutSeconds, c.LogicalRequestDeadlineSeconds = 15, 15
	ev := testCLI(c, f).Evaluate(context.Background(), threeQuestions())
	wantStop(t, ev, StatusTimedOut, AvailDegraded, ClassTimedOut, "DEADLINE")
	// Usage is unknown once a run was started; a deadline that passes
	// before one (during the version probe) used nothing.
	if ev.UsageUnknown != (ev.ProcessAttempts == 1) || len(f.runs()) != ev.ProcessAttempts {
		t.Fatalf("usage unknown %v after %d runs", ev.UsageUnknown, ev.ProcessAttempts)
	}
}

func TestCLICallerCancels(t *testing.T) {
	f := newFakeCLI(t, fakeStep{SleepMs: 60000})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for len(f.runs()) == 0 {
			time.Sleep(20 * time.Millisecond)
		}
		cancel()
	}()
	ev := testCLI(cliConfig(), f).Evaluate(ctx, threeQuestions())
	wantStop(t, ev, StatusError, AvailAvailable, ClassCancelled, "")
}

func TestCLIOneRunAtATime(t *testing.T) {
	slow := goodRun(threeAnswers).step()
	slow.SleepMs = 300
	f := newFakeCLI(t, slow)
	l := testCLI(cliConfig(), f)
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ev := l.Evaluate(context.Background(), threeQuestions()); !ev.Completed() {
				t.Errorf("got %s: %s", ev.ExecutionStatus, ev.ErrorMessage)
			}
		}()
	}
	wg.Wait()
	if _, err := os.Stat(filepath.Join(f.dir, "overlap")); err == nil {
		t.Fatal("two runs overlapped")
	}
	if len(f.runs()) != 3 {
		t.Fatalf("%d runs, want 3", len(f.runs()))
	}
}

func TestCLIRequestDigestAndAuthor(t *testing.T) {
	f := newFakeCLI(t, goodRun(threeAnswers).step())
	l := testCLI(cliConfig(), f)
	a := l.Evaluate(context.Background(), threeQuestions())
	b := l.Evaluate(context.Background(), threeQuestions())
	swapped := testRequest(premiseQ, relationQ, fitQ)
	swapped.AuthorProvider = ProviderClaude
	c := l.Evaluate(context.Background(), swapped)
	if !a.Completed() || !c.Completed() || a.RequestDigest != b.RequestDigest || a.RequestDigest == c.RequestDigest {
		t.Fatalf("digests %s %s %s", a.RequestDigest, b.RequestDigest, c.RequestDigest)
	}
	// Same provider as the author: run all the same, and say so.
	if a.SameProviderAsAuthor || !c.SameProviderAsAuthor {
		t.Fatalf("same provider as author: %v %v", a.SameProviderAsAuthor, c.SameProviderAsAuthor)
	}
	if c.Answers[0].QuestionID != "missing_premise_01" {
		t.Fatalf("answers do not follow the request's order: %+v", c.Answers)
	}
}
