package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// WorkspaceSpec describes an attempt work tree.
type WorkspaceSpec struct {
	RunID     string
	TaskID    string
	AttemptID string
	BaseSHA   string
	Branch    string
	// Binding is the worker CLI binding of the attempt. A session adapter
	// that starts the agent together with the work tree (AO) needs it.
	Binding string
	// Account is the host's ID of the account it runs on, "" for the host's
	// default.
	Account string
}

// WorkspaceInfo is a created work tree.
type WorkspaceInfo struct {
	Path string
	// AttemptID is the attempt the work tree belongs to. Cleanup sets it for
	// Remove, so an adapter that keeps the work tree inside a session (AO)
	// finds the session to end.
	AttemptID string
}

// Workspace creates and removes attempt work trees. In AO this is the
// session manager's work tree creation (SEAM-01/05); GitWorkspaces is the
// standalone implementation.
type Workspace interface {
	// Path returns where the work tree of spec is or will be, without
	// creating it. An adapter that learns the path only on creation (an AO
	// session) returns "" until the work tree exists; the engine then uses
	// the path Create returns.
	Path(spec WorkspaceSpec) string
	Create(ctx context.Context, spec WorkspaceSpec) (WorkspaceInfo, error)
	Remove(ctx context.Context, info WorkspaceInfo) error
}

// GitWorkspaces creates work trees with "git worktree add -b".
type GitWorkspaces struct {
	Git  gitx.Runner
	Repo string
	Root string
}

// Path implements Workspace.
func (w GitWorkspaces) Path(spec WorkspaceSpec) string {
	return filepath.Join(w.Root, spec.RunID, spec.AttemptID)
}

// Create implements Workspace.
func (w GitWorkspaces) Create(ctx context.Context, spec WorkspaceSpec) (WorkspaceInfo, error) {
	dir := w.Path(spec)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return WorkspaceInfo{}, err
	}
	if err := gitx.WorktreeAdd(ctx, w.Git, w.Repo, dir, spec.BaseSHA, spec.Branch); err != nil {
		return WorkspaceInfo{}, err
	}
	return WorkspaceInfo{Path: dir}, nil
}

// Remove implements Workspace.
func (w GitWorkspaces) Remove(ctx context.Context, info WorkspaceInfo) error {
	return gitx.WorktreeRemove(ctx, w.Git, w.Repo, info.Path)
}

// Worker request kinds.
const (
	SendStart         = "start"
	SendRepair        = "repair"
	SendReportRequest = "report_request"
	SendRotate        = "rotate"
	SendHandoff       = "handoff"
)

// WorkerRequest is an instruction for an attempt's worker session.
type WorkerRequest struct {
	RunID     string
	TaskID    string
	AttemptID string
	Workspace string
	Binding   string
	// Account is as in WorkspaceSpec: a new session of the attempt runs there.
	Account string
	Env     []string
	Kind    string
	Round   int
	// RequestID is unique per instruction and stable when the same
	// instruction is sent again after a crash; the session adapter uses it
	// (AO clientRequestId) to drop duplicates.
	RequestID   string
	Instruction string
}

// WorkerOutcome is what the session adapter saw at the end of a turn.
type WorkerOutcome struct {
	Status         string // fact.Report*
	Summary        string
	ScopeExtension []string
	RulesDigest    string
	DurationMS     int64
	// Signal is a provider limit seen during the turn: quota, context, auth,
	// or SignalModel.
	Signal  string
	ResetAt *time.Time
	Report  json.RawMessage
	// Interrupted: the turn was cut short in its session (AO: the owner pressed
	// Stop there), so its work may be half done.
	Interrupted bool
}

// SessionState is a worker session state.
type SessionState string

// SignalModel is a WorkerOutcome.Signal: the provider does not let the
// account use the worker's model, so the turn did nothing.
const SignalModel = "model"

// ErrModelUnusable is wrapped by a Workspace or Worker whose session cannot
// be started with the worker's model (or its effort): the host or the
// provider refuses it. Not for a sign-in, network or usage-limit failure.
var ErrModelUnusable = errors.New("engine: the worker's model cannot be used")

// Session states.
const (
	SessionIdle    SessionState = "idle"
	SessionBusy    SessionState = "busy"
	SessionBlocked SessionState = "blocked" // waiting for user input
	SessionGone    SessionState = "gone"
)

// Worker drives worker sessions. In AO it is a Chat session of the
// session manager with the managed prompter (SEAM-01/03/12).
type Worker interface {
	// Send delivers an instruction (starting the session on the first
	// call) and returns once it is accepted.
	Send(ctx context.Context, req WorkerRequest) error
	// Wait blocks until the current turn of the attempt ends.
	Wait(ctx context.Context, attemptID string) (WorkerOutcome, error)
	// State reports the session state.
	State(ctx context.Context, attemptID string) (SessionState, error)
}

// RequestWorker is implemented by workers whose sessions exist before the
// first instruction or can carry turns that are not the engine's (AO
// sessions: Workspace.Create makes the session, and a person or another
// automation can type into it). The engine then probes an interrupted start
// by the delivery of its instruction, not by the session's existence, and
// waits for the turn of the exact instruction it sent.
type RequestWorker interface {
	// Delivered reports whether the instruction with this request ID
	// reached the attempt's session.
	Delivered(ctx context.Context, attemptID, requestID string) (bool, error)
	// WaitRequest blocks until the turn that instruction started ends.
	WaitRequest(ctx context.Context, attemptID, requestID string) (WorkerOutcome, error)
}

// TurnPoller is implemented by workers whose turns can be checked without
// waiting (AO sessions). The engine then does not hold Step (and its lock)
// while a turn runs: Step looks once, moves on to other tasks and returns,
// so commands and other tasks proceed and the caller steps again later.
// done is false while the turn runs; a session that ended first is an error.
type TurnPoller interface {
	PollRequest(ctx context.Context, attemptID, requestID string) (out WorkerOutcome, done bool, err error)
}

// SessionRotator is implemented by workers that cannot run a new session in
// the attempt's current work tree (AO: a branch is checked out by one session
// only). Before a rotation or handoff is sent, the engine asks for the new
// session and its work tree; the worker carries the uncommitted work over.
// A repeated call with the same RequestID returns the same work tree.
type SessionRotator interface {
	Rotate(ctx context.Context, req WorkerRequest) (WorkspaceInfo, error)
}

// AgentStopper is implemented by workers whose sessions keep an agent
// process between turns (AO: a Codex app-server or a Claude process per
// session). Removing a work tree ends its session; a cleanup that keeps an
// attempt's work tree stops only the session's agent, so no agent of a
// finished run is left running while the session, its conversation and the
// work tree stay for the owner (B12 F27). stopped is false when no agent was
// running.
type AgentStopper interface {
	StopAgent(ctx context.Context, attemptID string) (stopped bool, err error)
}

// ReviewRequest asks an independent reviewer to review a snapshot.
type ReviewRequest struct {
	RunID     string
	TaskID    string
	AttemptID string
	Workspace string
	Binding   string
	Brief     review.Brief
	// Env is the reviewer session's environment: the managed overlay, as
	// for workers (it reads code a worker wrote). Like WorkerRequest.Env it
	// can hold credentials of the daemon; do not store or log it.
	Env []string
	// Git is the run's git, for an adapter that has to read the change
	// itself because its reviewer's session cannot.
	Git gitx.Runner
}

// Reviewer runs an independent review session.
type Reviewer interface {
	Review(ctx context.Context, req ReviewRequest) (review.Result, error)
}
