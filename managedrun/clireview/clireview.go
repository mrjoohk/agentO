// Package clireview runs the managed run's independent review as one
// headless run of a coding CLI (CL-55): in the engine's snapshot work tree,
// with the managed environment, the brief on standard input and the result
// object at the end of standard output. The CLI's own permission settings
// keep it read-only (Claude: read-tool allowlist and write denylist; Codex:
// read-only sandbox; Antigravity: plan mode, and no commands, so its brief
// holds the change itself); the engine checks the snapshot and the git
// configuration after the review either way, so a write voids the review.
package clireview

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/desktop"
	"github.com/aoagents/agent-orchestrator/managedrun/engine"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/planner"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// DefaultTimeout bounds one review run.
const DefaultTimeout = 20 * time.Minute

// maxOutput caps the standard output kept from a review run; the result
// object is at its end, so the beginning is dropped first.
const maxOutput = 4 << 20

// Command is how one reviewer binding is run.
type Command struct {
	// Argv is the program and its arguments; the brief goes to standard
	// input.
	Argv []string
	// Timeout bounds the run (default DefaultTimeout).
	Timeout time.Duration
	// NoCommands says that the program's session cannot run commands, not
	// even to read: the change goes into a review's brief as text, and the
	// brief says to run none.
	NoCommands bool
	// DropEnv are variables the program does not get: they would win over
	// its arguments.
	DropEnv []string
	// StartAs is the option that starts the program's conversation under a
	// UUID of the caller's, CarryOn the one that carries that conversation on
	// in another run. With both, a run that ends without what it was asked
	// for is asked for it once more (ask).
	StartAs, CarryOn string
}

// SessionNote ends every brief: how a headless session ends. Claude Code
// itself reminds its agent, after a while without a word to the user, to say
// what it is doing; an agent that says it in a message of its own has ended
// the session with that (B12 F79).
const SessionNote = "\n## This session\n\n" +
	"Nobody reads along. The first message of yours that calls no tool ends the session, and only that message is sure to be read: " +
	"it has to be your whole answer, with the JSON object. So write no progress note in a message of its own. " +
	"If something in the session asks you to say what you are doing, say it together with your next tool call and go on.\n"

// AskAgain is what a conversation that ended without its JSON object is told
// when it is carried on.
const AskAgain = "Your last message called no tool, so it ended the session, and it holds no JSON object of the form the instructions ask for. " +
	"Go on from where you stopped: finish what you still have to look at, then give your whole answer, ending with that JSON object. " +
	"What you found so far belongs in it. All the rules from before still hold."

// ReadTools are the tools a Claude Code reviewer may use without asking.
var ReadTools = []string{"Read", "Grep", "Glob", "Bash(git diff:*)", "Bash(git log:*)", "Bash(git show:*)", "Bash(git status:*)"}

// WriteTools are denied to a Claude Code reviewer as defence in depth.
var WriteTools = []string{"Edit", "Write", "NotebookEdit", "Bash(git push:*)", "Bash(git commit:*)", "Bash(git checkout:*)",
	"Bash(git reset:*)", "Bash(git config:*)"}

// Claude is a headless Claude Code reviewer: print mode, the default
// permission mode (so the lists are enforced and anything else is refused
// without a prompt), read tools allowed, write tools denied, and so is what
// reaches the user's desktop: the user's own settings may allow it. An empty
// model or effort is left to the CLI's own settings.
//
// The CLI only warns about an effort it does not know and runs on its default
// one: the caller has to check it (ClaudeEfforts).
func Claude(bin, model, effort string) Command {
	if bin == "" {
		bin = "claude"
	}
	c := Command{Argv: []string{bin, "-p", "--output-format", "text", "--permission-mode", "default"}, StartAs: "--session-id", CarryOn: "--resume"}
	if model != "" {
		c.Argv = append(c.Argv, "--model", model)
	}
	if effort != "" {
		c.Argv = append(c.Argv, "--effort", effort)
		c.DropEnv = []string{"CLAUDE_CODE_EFFORT_LEVEL"}
	}
	c.Argv = append(c.Argv, "--allowedTools", strings.Join(ReadTools, ","), "--disallowedTools", strings.Join(append(slices.Clone(WriteTools), desktop.ClaudeTools...), ","))
	return c
}

// ClaudeEfforts are the efforts Claude Code's --effort takes (2.1.346).
var ClaudeEfforts = []string{"low", "medium", "high", "xhigh", "max"}

// Codex is a headless Codex reviewer in the read-only sandbox, reading the
// brief from standard input. An empty model or effort is left to the CLI's own
// settings. The effort has no flag of its own; it is not quoted because Codex
// reads a value that is no TOML as the plain text. The plugins that drive the
// user's desktop and browser are off: their tools do not run in the sandbox.
func Codex(bin, model, effort string) Command {
	if bin == "" {
		bin = "codex"
	}
	argv := []string{bin, "exec"}
	if model != "" {
		argv = append(argv, "--model", model)
	}
	if effort != "" {
		argv = append(argv, "-c", "model_reasoning_effort="+effort)
	}
	argv = append(argv, "-c", desktop.CodexOff())
	return Command{Argv: append(argv, "--sandbox", "read-only", "--skip-git-repo-check", "--color", "never", "-")}
}

// Agy is a headless Antigravity reviewer on one of its models, in plan mode
// (it reads and answers, and edits nothing) with its terminal sandbox. A
// prompt that comes on standard input runs it once and prints the answer:
// its -p takes the prompt as an argument only, and a brief can be longer than
// a command line may be on Windows. --no-server keeps the run its own, not a
// guest of a server another session started.
//
// It cannot run commands: headless agy asks nobody, declines, and ends the
// whole turn with an empty answer and exit code 0 (F65).
func Agy(bin, model string) Command {
	if bin == "" {
		bin = "agy"
	}
	return Command{Argv: []string{bin, "--model", model, "--mode", "plan", "--sandbox", "--no-server", "--output-format", "text"}, NoCommands: true}
}

// Reviewer implements engine.Reviewer.
type Reviewer struct {
	// Commands maps the engine's reviewer binding to its command.
	Commands map[string]Command
}

var _ engine.Reviewer = Reviewer{}

// Review implements engine.Reviewer. A run that fails, times out or ends
// without a result object, also when it was asked for it once more, is an
// error; the engine records it as an invalid review.
func (r Reviewer) Review(ctx context.Context, req engine.ReviewRequest) (review.Result, error) {
	c, ok := r.Commands[req.Binding]
	if !ok || len(c.Argv) == 0 {
		return review.Result{}, fmt.Errorf("clireview: no command for reviewer binding %q", req.Binding)
	}
	if req.Workspace == "" {
		return review.Result{}, errors.New("clireview: no snapshot work tree")
	}
	if c.NoCommands {
		git := req.Git
		if git == nil {
			git = gitx.ExecRunner{BaseEnv: req.Env}
		}
		in, err := review.InlineChange(ctx, git, req.Workspace, req.Brief.Base, req.Brief.Commit)
		if err != nil {
			return review.Result{}, fmt.Errorf("clireview: reading the change for %s: %w", req.Binding, err)
		}
		req.Brief.Inline = &in
	}
	a, err := ask(ctx, c, req.Binding, req.Workspace, req.Env, review.RenderBrief(req.Brief), func(text string) bool {
		_, ok := review.ParseResult(text)
		return ok
	})
	if err != nil {
		return review.Result{}, err
	}
	res, ok := review.ParseResult(a.text)
	switch {
	case ok:
		res.AskedAgain = a.ended(c)
		return res, nil
	case a.again:
		return review.Result{}, fmt.Errorf("clireview: %s ended without a result object: %s; asked for it once more, %s", req.Binding, a.ended(c), a.second(c))
	case strings.TrimSpace(a.text) == "":
		return review.Result{}, fmt.Errorf("clireview: %s ended without an answer%s", req.Binding, c.emptyHint())
	}
	return review.Result{}, fmt.Errorf("clireview: %s ended without a result object: %s", req.Binding, lastLines(a.text, 5))
}

// answer is what a headless command said.
type answer struct {
	// text is its answer: the second one when it was asked again.
	text string
	// again says that the conversation was carried on; first is then the
	// answer before, and err why carrying it on failed, if it did.
	again bool
	first string
	err   error
}

// maxEnded bounds what is kept of an answer that was none, in characters.
const maxEnded = 500

// ended is what the run said at its end when it had to be asked again, "" when
// it had not.
func (a answer) ended(c Command) string {
	if !a.again {
		return ""
	}
	return said(a.first, c)
}

// second says how the carried-on run ended without a result.
func (a answer) second(c Command) string {
	if a.err != nil {
		return "it failed: " + a.err.Error()
	}
	return "it ended without one again: " + said(a.text, c)
}

func said(text string, c Command) string {
	if s := fact.CutLine(lastLines(text, 5), maxEnded); s != "" {
		return s
	}
	return "no answer" + c.emptyHint()
}

// ask runs c on the brief. An answer that does not hold what was asked for
// (done) ends the run too early: its conversation, with all it has read and
// found, is carried on once, when the program can do that (B12 F79). Both runs
// share the time one has. An error is one of the first run, or the caller's
// stop.
func ask(ctx context.Context, c Command, binding, dir string, env []string, brief string, done func(string) bool) (answer, error) {
	limit := c.Timeout
	if limit <= 0 {
		limit = DefaultTimeout
	}
	start, id := time.Now(), ""
	first := c
	if c.StartAs != "" && c.CarryOn != "" {
		id = newUUID()
		first.Argv = append(slices.Clone(c.Argv), c.StartAs, id)
	}
	out, err := Exec(ctx, first, binding, dir, env, brief+SessionNote)
	if err != nil {
		return answer{text: out}, err
	}
	left := limit - time.Since(start)
	if id == "" || left <= 0 || done(out) {
		return answer{text: out}, nil
	}
	more := c
	more.Argv, more.Timeout = append(slices.Clone(c.Argv), c.CarryOn, id), left
	a := answer{again: true, first: out}
	a.text, a.err = Exec(ctx, more, binding, dir, env, AskAgain)
	if ctx.Err() != nil {
		return a, ctx.Err()
	}
	return a, nil
}

// newUUID is a random (version 4) UUID.
func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // it does not fail (crypto/rand)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Planner implements engine.Planner with the same headless commands
// (B18, CL-71): the brief on standard input, the answer on standard
// output, in a detached work tree at the base commit.
type Planner struct {
	// Commands maps the planner binding to its command.
	Commands map[string]Command
}

var _ engine.Planner = Planner{}

// Plan implements engine.Planner. The answer is returned as written; the
// engine reads the proposal from it. When the agent had to be asked for it
// once more, both answers are returned, the later one last.
func (p Planner) Plan(ctx context.Context, req engine.PlanRequest) (string, error) {
	c, ok := p.Commands[req.Binding]
	if !ok || len(c.Argv) == 0 {
		return "", fmt.Errorf("clireview: no command for planner binding %q", req.Binding)
	}
	if req.Workspace == "" {
		return "", errors.New("clireview: no work tree to plan in")
	}
	brief := req.Brief
	if c.NoCommands {
		brief = "# This session\n\n" + review.NoCommands + " Read the repository with your file tools.\n\n" + brief
	}
	a, err := ask(ctx, c, req.Binding, req.Workspace, req.Env, brief, func(text string) bool {
		_, ok := planner.ParseProposal(text)
		return ok
	})
	if !a.again {
		return a.text, err
	}
	text := a.first + "\n\n[The session ended here, without a plan or questions, and was asked for them once more.]\n\n" + a.text
	if a.err != nil {
		text += "\n\n[" + a.second(c) + "]\n"
	}
	return text, err
}

// emptyHint says what an empty answer most likely means.
func (c Command) emptyHint() string {
	if c.NoCommands {
		return " (it ends its turn when it asks for a permission)"
	}
	return ""
}

// Exec runs one headless command in dir with env (the engine's managed
// environment, never the daemon's own: the CLI reads code a worker or a
// stranger wrote) and stdin, and returns its standard output. A failure
// and a timeout are errors; the process tree is ended either way.
func Exec(ctx context.Context, c Command, binding, dir string, env []string, stdin string) (string, error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := validate.Command(cctx, c.Argv[0], c.Argv[1:]...)
	cmd.Dir = dir
	cmd.Env = without(env, c.DropEnv)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout headTail
	var stderr tail
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = 5 * time.Second
	validate.PrepareTree(cmd)
	err := cmd.Run()
	validate.KillTree(cmd)
	switch {
	case ctx.Err() != nil:
		return stdout.String(), ctx.Err()
	case errors.Is(cctx.Err(), context.DeadlineExceeded):
		return stdout.String(), fmt.Errorf("clireview: %s did not finish within %s", binding, timeout)
	case err != nil && !errors.Is(err, exec.ErrWaitDelay):
		return stdout.String(), fmt.Errorf("clireview: %s: %w: %s", binding, err, stderr.String())
	}
	return stdout.String(), nil
}

// without is a copy of env less the named variables, whatever their case.
func without(env, names []string) []string {
	return slices.DeleteFunc(append([]string{}, env...), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, k) })
	})
}

// headTail keeps the last maxOutput bytes written.
type headTail struct{ b []byte }

func (h *headTail) Write(p []byte) (int, error) {
	h.b = append(h.b, p...)
	if len(h.b) > maxOutput {
		h.b = append([]byte{}, h.b[len(h.b)-maxOutput:]...)
	}
	return len(p), nil
}

func (h *headTail) String() string { return string(h.b) }

// tail keeps the last 4 KiB written (error output for the message).
type tail struct{ b bytes.Buffer }

func (t *tail) Write(p []byte) (int, error) {
	t.b.Write(p)
	if t.b.Len() > 4096 {
		rest := append([]byte{}, t.b.Bytes()[t.b.Len()-4096:]...)
		t.b.Reset()
		t.b.Write(rest)
	}
	return len(p), nil
}

func (t *tail) String() string { return strings.TrimSpace(t.b.String()) }

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}
