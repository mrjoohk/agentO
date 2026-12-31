package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/effect"
	"github.com/aoagents/agent-orchestrator/managedrun/envguard"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gate"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/manifest"
	"github.com/aoagents/agent-orchestrator/managedrun/pathglob"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
	"github.com/aoagents/agent-orchestrator/managedrun/router"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

func treeOf(ctx context.Context, c *Controller, commit string) (string, error) {
	return gitx.TreeOf(ctx, c.d.Git, c.d.Repo, commit)
}

// advance performs the next transition of one task, if it has one.
func (c *Controller) advance(ctx context.Context, st *runState, task string) (bool, error) {
	pt, tv := st.task(task)
	if pt == nil || tv == nil {
		return false, nil
	}
	switch tv.State {
	case fact.StateReserved:
		return c.start(ctx, st, pt, tv)
	case fact.StateImplementing:
		switch {
		case tv.TurnOpen:
			return c.waitTurn(ctx, st, tv)
		case tv.RepairPending && tv.WaitCapacity:
			// A resume waits for a free worker slot (B12 F11).
			return false, nil
		case tv.RepairPending:
			if tv.Resuming {
				// A resume takes a host worker slot again (B17, CL-63).
				if d := c.admit(ctx, st, HostRequest{TaskID: tv.ID, Kind: WorkResume, Binding: tv.Binding, Run: runCount(st.proj, 0)}); !d.OK {
					return false, errHostWait
				}
			}
			return c.sendRepair(ctx, st, pt, tv)
		case tv.ReadyToFreeze:
			return c.freeze(ctx, st, pt, tv)
		}
	case fact.StateValidating:
		return c.validateCandidate(ctx, st, pt, tv)
	case fact.StateReviewing:
		if !tv.ReviewOK {
			return c.review(ctx, st, pt, tv)
		}
		return c.adopt(ctx, st, pt, tv)
	}
	return false, nil
}

// start creates the attempt work tree and starts the worker (IF-05).
func (c *Controller) start(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView) (bool, error) {
	spec := WorkspaceSpec{RunID: st.runID, TaskID: pt.ID, AttemptID: tv.Attempt, BaseSHA: tv.BaseSHA, Branch: tv.Branch, Binding: tv.Binding, Account: tv.Account}
	// A session adapter (AO) learns the path only when it creates the work
	// tree: Path is then "" before Create, and the path Create returns (or,
	// after a crash, a later Path lookup) is used.
	path := c.d.Workspaces.Path(spec)
	var created string
	rec, err := c.runEffect(ctx, effect.Record{Kind: effect.KindWorkspaceCreate, IdemKey: "ws:" + tv.Attempt, RunID: st.runID,
		TaskID: pt.ID, Repo: c.d.Repo, Target: path, New: tv.BaseSHA}, func() error {
		info, err := c.d.Workspaces.Create(ctx, spec)
		created = info.Path
		return err
	})
	if err == nil {
		switch {
		case created != "":
			path = created
		case path == "":
			path = c.d.Workspaces.Path(spec)
		}
		if path == "" {
			err = fmt.Errorf("work tree of attempt %s has no path", tv.Attempt)
		}
	}
	if err != nil {
		if stopping(ctx) {
			return false, ctx.Err()
		}
		if unk, uerr := c.effectUnknown(ctx, st, rec, err); unk || uerr != nil {
			return true, uerr
		}
		if errors.Is(err, ErrModelUnusable) {
			if released, rerr := c.unusableModel(ctx, st, tv, err.Error()); released || rerr != nil {
				return true, rerr
			}
		}
		_, herr := c.record(ctx, st.runID, fact.HoldRaised, pt.ID, tv.Attempt, "", fact.HoldRaisedPayload{
			Reason: "work tree could not be created", Detail: err.Error(), Class: string(router.FInfra)})
		return true, herr
	}
	// A start that happened before a crash, with its fact lost: the worker
	// runs with the environment of that start, whose baseline the effect
	// kept. Record it; the after-turn check compares with it.
	if done, ok, err := c.doneEffect(ctx, st.runID, "start:"+tv.Attempt); err != nil {
		return false, err
	} else if ok {
		_, err := c.record(ctx, st.runID, fact.AttemptStarted, pt.ID, tv.Attempt, "", startedWith(done, tv.Attempt, path))
		return true, err
	}
	env, pf, held, err := c.sessionEnv(ctx, st, pt.ID, tv.Attempt, path, c.d.WorkerEnv)
	if held || err != nil {
		return held, err
	}
	guard := guardRecord(pf)
	var seed *conflictSeed
	if resolvesConflict(st, tv) {
		if seed, err = c.seedConflict(ctx, tv, path, env); err != nil {
			_, herr := c.record(ctx, st.runID, fact.HoldRaised, pt.ID, tv.Attempt, "", fact.HoldRaisedPayload{
				Reason: "integration conflict could not be prepared", Detail: err.Error(), Class: string(router.FInfra)})
			return true, herr
		}
	}
	passed, over, err := c.passOn(ctx, st, pt, tv, writeScope(pt, tv))
	if err != nil {
		return false, err
	}
	instr := c.startInstruction(st, pt, tv, seed, passed, over)
	rec, err = c.runEffect(ctx, effect.Record{Kind: effect.KindWorkerStart, IdemKey: "start:" + tv.Attempt, RunID: st.runID,
		TaskID: pt.ID, Target: tv.Attempt, Meta: startMeta(guard, passed, over)}, func() error {
		return c.d.Worker.Send(ctx, WorkerRequest{RunID: st.runID, TaskID: pt.ID, AttemptID: tv.Attempt, Workspace: path,
			Binding: tv.Binding, Account: tv.Account, Env: env, Kind: SendStart, Round: 0, RequestID: "start:" + tv.Attempt, Instruction: instr})
	})
	if err != nil {
		if stopping(ctx) {
			return false, ctx.Err()
		}
		if unk, uerr := c.effectUnknown(ctx, st, rec, err); unk || uerr != nil {
			return true, uerr
		}
		if errors.Is(err, ErrModelUnusable) {
			if released, rerr := c.unusableModel(ctx, st, tv, err.Error()); released || rerr != nil {
				return true, rerr
			}
		}
		_, herr := c.record(ctx, st.runID, fact.HoldRaised, pt.ID, tv.Attempt, "", fact.HoldRaisedPayload{
			Reason: "worker could not be started", Detail: err.Error(), Class: string(router.FInfra)})
		return true, herr
	}
	// A start repeated after a crash did not send again: the worker has the
	// block and the instruction of the first send, whose record the effect
	// keeps.
	pl := startedWith(rec, tv.Attempt, path)
	if rec.Meta["push_guard"] == "" {
		pl.PushGuard = &guard
	}
	_, err = c.record(ctx, st.runID, fact.AttemptStarted, pt.ID, tv.Attempt, "", pl)
	return true, err
}

// startMeta is what the effect of a start keeps for its fact: the push guard
// of the session, and what the worker was told of other tasks' leftovers.
func startMeta(guard fact.PushGuard, passed []fact.PassedIssue, over int) map[string]string {
	m := map[string]string{"push_guard": string(mustJSON(guard))}
	if len(passed) > 0 {
		m["passed_on"], m["passed_over"] = string(mustJSON(passed)), strconv.Itoa(over)
	}
	return m
}

// startedWith is the fact of a start whose effect is recorded.
func startedWith(rec effect.Record, attempt, path string) fact.AttemptStartedPayload {
	var guard fact.PushGuard
	_ = json.Unmarshal([]byte(rec.Meta["push_guard"]), &guard)
	pl := fact.AttemptStartedPayload{AttemptID: attempt, Workspace: path, PushGuard: &guard}
	if json.Unmarshal([]byte(rec.Meta["passed_on"]), &pl.PassedOn) == nil {
		pl.PassedOver, _ = strconv.Atoi(rec.Meta["passed_over"])
	}
	return pl
}

// doneEffect finds the done effect with the idempotency key.
func (c *Controller) doneEffect(ctx context.Context, runID, key string) (effect.Record, bool, error) {
	recs, err := c.d.Effects.List(ctx, runID)
	if err != nil {
		return effect.Record{}, false, fmt.Errorf("%w: %w", errStore, err)
	}
	for _, r := range recs {
		if r.IdemKey == key && r.Status == effect.Done {
			return r, true, nil
		}
	}
	return effect.Record{}, false, nil
}

// sessionGuard is the baseline of the attempt's current session: recorded
// when the attempt started or when an instruction started a new session.
func sessionGuard(st *runState, attempt string) (fact.PushGuard, bool) {
	for i := len(st.facts) - 1; i >= 0; i-- {
		f := st.facts[i]
		if f.AttemptID != attempt {
			continue
		}
		var g *fact.PushGuard
		switch f.Type {
		case fact.AttemptStarted:
			pl, _ := fact.Decode[fact.AttemptStartedPayload](f)
			g = pl.PushGuard
		case fact.RepairSent:
			pl, _ := fact.Decode[fact.RepairSentPayload](f)
			g = pl.PushGuard
		default:
			continue
		}
		if g != nil {
			return *g, true
		}
		if f.Type == fact.AttemptStarted {
			return fact.PushGuard{}, false
		}
	}
	return fact.PushGuard{}, false
}

// startsSession are the send kinds after which the adapter runs a new
// session (with the request's environment).
var startsSession = map[string]bool{SendRotate: true, SendHandoff: true}

// waitTurn waits for the worker's turn and records the completion report.
func (c *Controller) waitTurn(ctx context.Context, st *runState, tv *fact.TaskView) (bool, error) {
	var out WorkerOutcome
	var err error
	if tp, ok := c.d.Worker.(TurnPoller); ok && tv.TurnRequest != "" {
		var done bool
		if out, done, err = tp.PollRequest(ctx, tv.Attempt, tv.TurnRequest); err != nil {
			return false, err
		}
		if !done {
			return c.limitTurn(ctx, st, tv)
		}
	} else if rw, ok := c.d.Worker.(RequestWorker); ok && tv.TurnRequest != "" {
		out, err = rw.WaitRequest(ctx, tv.Attempt, tv.TurnRequest)
	} else {
		out, err = c.d.Worker.Wait(ctx, tv.Attempt)
	}
	if err != nil {
		return false, err
	}
	return c.reportTurn(ctx, st, tv, out, c.stoppedTurn(tv, out))
}

// reportTurn records how the worker's turn ended. stopped says how the engine
// stopped it (fact.StoppedTurn, fact.StoppedAgent), empty when it ended by
// itself: a stopped turn used at least the time the engine saw it run.
func (c *Controller) reportTurn(ctx context.Context, st *runState, tv *fact.TaskView, out WorkerOutcome, stopped string) (bool, error) {
	if out.Signal == SignalModel {
		if released, err := c.refusedFirstTurn(ctx, st, tv, out); released || err != nil {
			return released, err
		}
		// Not an attempt the rule can send elsewhere: a turn without a report.
		out.Signal = ""
	}
	if stopped != "" {
		worked := c.turnClock(tv).worked
		out.DurationMS = max(out.DurationMS, worked.Milliseconds())
		out.Summary = strings.TrimSpace(fmt.Sprintf("AO stopped the turn after %d min: the task's agent time was used up. %s", int(worked.Minutes()), out.Summary))
	}
	status := out.Status
	if status == "" {
		status = fact.ReportNone
	}
	resetAt := out.ResetAt
	if resetAt != nil && !resetAt.After(c.now()) {
		// A reset time that is not in the future cannot be waited for; the
		// owner resumes the task instead.
		resetAt = nil
	}
	// One fact: the report and, for a quota signal, the account breaker.
	_, err := c.record(ctx, st.runID, fact.CompletionReported, tv.ID, tv.Attempt, "", fact.CompletionReportedPayload{
		AttemptID: tv.Attempt, Status: status, Summary: out.Summary, ScopeExtension: out.ScopeExtension,
		RulesDigest: out.RulesDigest, DurationMS: out.DurationMS, Signal: out.Signal, ResetAt: resetAt, Report: out.Report, Stopped: stopped,
		Interrupted: out.Interrupted && stopped == "" && status == fact.ReportNone})
	if err == nil {
		delete(c.turns, tv.Attempt)
	}
	return true, err
}

var sendKinds = map[string]string{
	fact.ActRepair:        SendRepair,
	fact.ActRequestReport: SendReportRequest,
	fact.ActRotate:        SendRotate,
	fact.ActHandoff:       SendHandoff,
}

// sendRepair sends the repair brief, unless the session waits for input
// (REQ-030): then it records RepairDeferred once and waits.
func (c *Controller) sendRepair(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView) (bool, error) {
	state, err := c.d.Worker.State(ctx, tv.Attempt)
	if err != nil {
		return false, err
	}
	if state == SessionBlocked {
		if tv.DeferredRepair {
			return false, nil
		}
		_, err := c.record(ctx, st.runID, fact.RepairDeferred, tv.ID, tv.Attempt, "", fact.RepairDeferredPayload{
			AttemptID: tv.Attempt, Reason: "session is waiting for input"})
		return true, err
	}
	if st.led.Remaining(tv.ID, budget.AgentMinutes) <= 0 {
		return c.taskBudgetHold(ctx, st, tv, budget.AgentMinutes)
	}
	kind := sendKinds[tv.RepairAction]
	if kind == "" {
		kind = SendRepair
	}
	passed, over, err := c.passOnWidened(ctx, st, pt, tv)
	if err != nil {
		return false, err
	}
	brief := c.repairBrief(st, pt, tv, passed, over)
	req := WorkerRequest{RunID: st.runID, TaskID: tv.ID, AttemptID: tv.Attempt, Workspace: tv.Workspace,
		Binding: tv.Binding, Account: tv.Account, Kind: kind, Round: repairRounds(tv), RequestID: fmt.Sprintf("%s:%d", tv.Attempt, tv.LastSeq),
		Instruction: brief.Text}
	pl := fact.RepairSentPayload{AttemptID: tv.Attempt, BriefDigest: brief.Digest, Round: repairRounds(tv), RequestID: req.RequestID}
	if !brief.Short {
		pl.PassedOn, pl.PassedOver, pl.OpenTold = passed, over, len(tv.OpenIssues) > 0
	}
	if startsSession[kind] {
		rotated := false
		if rot, ok := c.d.Worker.(SessionRotator); ok {
			// The new session has its own work tree; the checks below and
			// everything after this turn use it.
			info, err := rot.Rotate(ctx, req)
			if err != nil {
				return false, err
			}
			if info.Path == "" {
				return false, fmt.Errorf("engine: rotation of %s returned no work tree", tv.Attempt)
			}
			req.Workspace, pl.Workspace, rotated = info.Path, info.Path, true
		}
		// A new session gets a new environment, checked like a start,
		// and a new baseline for the after-turn check.
		env, pf, held, err := c.sessionEnv(ctx, st, tv.ID, tv.Attempt, req.Workspace, c.d.WorkerEnv)
		if err != nil && rotated && ctx.Err() == nil && !errors.Is(err, errStore) {
			// The old work tree is gone and the new one is not recorded
			// yet: hold as a push guard hold, whose retry rotates again
			// (from the new session), never a repair in the old path.
			_, rerr := c.record(ctx, st.runID, fact.HoldRaised, tv.ID, tv.Attempt, "", fact.HoldRaisedPayload{
				Reason: holdGuardRotated, Detail: err.Error(), Class: string(router.FInfra)})
			return true, rerr
		}
		if held || err != nil {
			return held, err
		}
		g := guardRecord(pf)
		req.Env, pl.PushGuard = env, &g
	}
	// The request ID names the fact that asked for this instruction, so a
	// send repeated after a crash carries the same ID and the session
	// adapter can drop the duplicate.
	if err := c.d.Worker.Send(ctx, req); err != nil {
		return false, err
	}
	_, err = c.record(ctx, st.runID, fact.RepairSent, tv.ID, tv.Attempt, "", pl)
	return true, err
}

func repairRounds(tv *fact.TaskView) int {
	n := 0
	for _, r := range tv.Routes {
		if r.Action == fact.ActRepair {
			n++
		}
	}
	return n
}

// gatePolicy is the owner policy plus the contract artifacts of other
// tasks, which a task must not change.
func (c *Controller) gatePolicy(p *plan.Plan, task string) gate.Policy {
	pol := c.gate
	pol.Protected = append([]string{}, pol.Protected...)
	for _, a := range p.Artifacts {
		if a.Producer != task {
			pol.Protected = append(pol.Protected, a.Paths...)
		}
	}
	return pol
}

// writeScope is the plan's write scope plus the extensions the owner
// approved for the task (D11).
func writeScope(pt *plan.Task, tv *fact.TaskView) []string {
	return append(append([]string{}, pt.WriteScope...), tv.ApprovedScope...)
}

func toGate(cs []gitx.Change) []gate.Change {
	out := make([]gate.Change, 0, len(cs))
	for _, c := range cs {
		out = append(out, gate.Change{Path: c.Path, Status: c.Status, IsSymlink: c.IsSymlink, IsDir: c.IsDir, Size: c.Size, Old: c.Old, New: c.New})
	}
	return out
}

// freeze records the candidate of the attempt's work tree and what the gate
// says of it (IF-06).
func (c *Controller) freeze(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView) (bool, error) {
	fr, gres, held, err := c.capture(ctx, st, pt, tv)
	if held || err != nil {
		return held, err
	}
	n := tv.FreezeN + 1
	pl := fact.CandidateFrozenPayload{AttemptID: tv.Attempt, N: n, Base: tv.BaseSHA, Outcome: gres.Outcome, Gate: mustJSON(gres)}
	for _, ch := range fr.Changes {
		pl.Changed = append(pl.Changed, ch.Path)
	}
	if !fr.Blocked {
		ref := snapshotRef(st.runID, pt.ID, tv.Attempt, n)
		rec, err := c.runEffect(ctx, effect.Record{Kind: effect.KindRefUpdate, IdemKey: "ref:" + ref, RunID: st.runID, TaskID: pt.ID,
			Repo: c.d.Repo, Target: ref, New: fr.Commit}, func() error {
			return gitx.UpdateRef(ctx, c.d.Git, c.d.Repo, ref, fr.Commit, "")
		})
		if err != nil {
			if unk, uerr := c.effectUnknown(ctx, st, rec, err); unk || uerr != nil {
				return true, uerr
			}
			return false, err
		}
		if rec.New != "" && rec.New != fr.Commit {
			// The ref was written by an earlier freeze of this candidate
			// whose fact was lost. Keep that commit when the content is the
			// same; otherwise the work tree changed after the turn closed.
			tree, err := treeOf(ctx, c, rec.New)
			if err != nil {
				return false, err
			}
			if tree != fr.Tree {
				_, err := c.record(ctx, st.runID, fact.HoldRaised, pt.ID, tv.Attempt, "", fact.HoldRaisedPayload{
					Reason: "snapshot ref holds different content", Detail: ref + " = " + rec.New, Class: string(router.FIntegrity)})
				return true, err
			}
			fr.Commit = rec.New
		}
		pl.Commit, pl.Tree, pl.Ref = fr.Commit, fr.Tree, ref
	}
	_, err = c.record(ctx, st.runID, fact.CandidateFrozen, pt.ID, tv.Attempt, "", pl)
	return true, err
}

// changedSinceFreeze reports whether the attempt's work tree is not the last
// frozen candidate any more. held is true when the task was held instead, as
// freeze would hold it.
func (c *Controller) changedSinceFreeze(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView) (changed, held bool, err error) {
	fr, _, held, err := c.capture(ctx, st, pt, tv)
	return fr.Blocked || fr.Tree != tv.SnapshotTree, held, err
}

// capture makes the commit of the attempt's next candidate and runs the gate
// on it, without recording either: the same work tree after the same report
// makes the same commit. First it checks the git configuration the work tree
// shares with the repository against the session's baseline: a remote, rewrite
// rule, filter or driver the worker added could push past the block or run in
// the orchestrator's own git (the freeze's diff and hashing run clean
// filters). Any added line holds the task (held) before any git command
// touches the work tree.
func (c *Controller) capture(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView) (fr gitx.FreezeResult, gres gate.Result, held bool, err error) {
	fail := func(held bool, err error) (gitx.FreezeResult, gate.Result, bool, error) {
		return gitx.FreezeResult{}, gate.Result{}, held, err
	}
	cur, err := envguard.RunPreflight(ctx, c.d.Git, tv.Workspace)
	if err != nil {
		return fail(false, err)
	}
	g, ok := sessionGuard(st, tv.Attempt)
	if !ok {
		_, err := c.record(ctx, st.runID, fact.HoldRaised, pt.ID, tv.Attempt, "", fact.HoldRaisedPayload{
			Reason: holdGuardMissing, Class: string(router.FIntegrity)})
		return fail(true, err)
	}
	if held, err := c.checkAdded(ctx, st, pt.ID, tv.Attempt, tv.Workspace, g, cur, holdGuardChanged); held || err != nil {
		return fail(held, err)
	}
	// Unchanged (or only removed): the worker's environment was built from
	// this configuration, so this is the block it has.
	env := guardedEnv(c.d.WorkerEnv, cur)
	if held, err := c.checkPushBlock(ctx, st, pt.ID, tv.Attempt, tv.Workspace, env, holdGuardIneffective); held || err != nil {
		return fail(held, err)
	}
	n := tv.FreezeN + 1
	tmp, err := c.dir("tmp")
	if err != nil {
		return fail(false, err)
	}
	pol := c.gatePolicy(st.plan, pt.ID)
	scope := gate.Scope{WriteScope: writeScope(pt, tv), ProtectedAllowed: pt.ProtectedPathsAllowed, Fold: c.d.IgnoreCase,
		ConflictMarkers: resolvesConflict(st, tv)}
	msg := fmt.Sprintf("candidate %s #%d\n\nAO-Run: %s\nAO-Task: %s\nAO-Attempt: %s\n", pt.ID, n, st.runID, pt.ID, tv.Attempt)
	// The commit time is the time of the report that closed the turn, so
	// freezing the same work tree again (after a crash) makes the same
	// commit.
	when := c.now()
	if f, ok := st.last(fact.CompletionReported, func(f fact.Fact) bool { return f.AttemptID == tv.Attempt }); ok {
		when = f.At
	}
	fr, err = gitx.FreezeCandidate(ctx, c.d.Git, gitx.FreezeInput{
		Workspace: tv.Workspace, Base: tv.BaseSHA, Message: msg, TempDir: tmp, Env: env,
		Author: gitx.Ident{Name: "AO managed run", Email: "managed-run@ao.local", When: when},
		Evaluate: func(cs []gitx.Change) gitx.Decision {
			gres = gate.Evaluate(toGate(cs), pol, scope)
			return gitx.Decision{Include: gres.Included, Blocked: gres.Outcome == gate.OutcomeBlockedSecret}
		},
	})
	return fr, gres, false, err
}

func (c *Controller) baselineResult(st *runState, profileID string) *validate.Result {
	f, ok := st.last(fact.BaselineCompleted, func(f fact.Fact) bool {
		pl, _ := fact.Decode[fact.ValidationPayload](f)
		return pl.ProfileID == profileID && pl.Commit == st.base()
	})
	if !ok {
		return nil
	}
	return decodeResult(f)
}

func decodeResult(f fact.Fact) *validate.Result {
	pl, err := fact.Decode[fact.ValidationPayload](f)
	if err != nil {
		return nil
	}
	var r validate.Result
	if json.Unmarshal(pl.Result, &r) != nil {
		return nil
	}
	return &r
}

// priorPasses are earlier passing results that can be reused.
func priorPasses(st *runState) []validate.Result {
	var out []validate.Result
	for _, f := range st.facts {
		switch f.Type {
		case fact.ValidationCompleted, fact.IntegrationValidated:
			if r := decodeResult(f); r != nil && r.Outcome == validate.Pass && r.ReusedFrom == "" {
				out = append(out, *r)
			}
		}
	}
	return out
}

// validateCandidate validates the frozen candidate against the baseline.
func (c *Controller) validateCandidate(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView) (bool, error) {
	profile, ok := c.d.Profiles[pt.ValidationProfileID]
	if !ok {
		_, err := c.record(ctx, st.runID, fact.HoldRaised, pt.ID, tv.Attempt, "", fact.HoldRaisedPayload{Reason: "validation profile missing: " + pt.ValidationProfileID})
		return true, err
	}
	if st.led.RunRemaining(budget.ValidationMinutes) <= 0 {
		return c.runBudgetHold(ctx, st, budget.ValidationMinutes)
	}
	id, attempt, snapshot := pt.ID, tv.Attempt, tv.Snapshot
	res, err := c.check(ctx, st, pt.ID, pt.ValidationProfileID, "candidate/"+id+"/"+attempt+"/"+snapshot,
		func(s *runState) bool {
			t := s.proj.Task(id)
			return t != nil && t.State == fact.StateValidating && t.Attempt == attempt && t.Snapshot == snapshot
		},
		func() validate.Request {
			return validate.Request{ID: c.d.NewID("val"), Kind: validate.KindCandidate, RunID: st.runID,
				Commit: tv.Snapshot, Tree: tv.SnapshotTree, Profile: profile, WorkspaceClass: validate.ClassPooled,
				Baseline: c.baselineResult(st, pt.ValidationProfileID), Quarantine: st.plan.Validation.QuarantinedTests,
				Prior: priorPasses(st)}
		})
	if err != nil {
		return false, err
	}
	_, err = c.record(ctx, st.runID, fact.ValidationCompleted, pt.ID, tv.Attempt, "", validationPayload(res, pt.ValidationProfileID, 0, false))
	return true, err
}

// review runs an independent review in its own snapshot work tree (IF-08).
// With Deps.AsyncReviews the reviewer runs in the background
// (reviewInBackground); otherwise inside this call.
func (c *Controller) review(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView) (bool, error) {
	if c.d.AsyncReviews {
		return c.reviewInBackground(ctx, st, pt, tv)
	}
	prep, held, err := c.prepareReview(ctx, st, pt, tv)
	if prep == nil {
		return held, err
	}
	defer c.removeReviewTree(prep.ws)
	res, rerr := c.d.Reviewer.Review(ctx, prep.req)
	if rerr != nil && stopping(ctx) {
		// The stop cut the reviewer off: that is not a review of any kind.
		return false, ctx.Err()
	}
	return c.finishReview(ctx, st, pt, tv, prep, res, rerr)
}

// reviewInBackground is review with the reviewer outside the step
// (Deps.AsyncReviews). The call that starts the review, and every call for
// the same task, attempt and snapshot until it has ended, returns
// errChecksRunning; the first call after its end checks and records what the
// reviewer returned. A run has one review running at a time: the review of
// another task waits for it, other work of the run goes on. A review that is
// stopped (the run is cancelled, the task left its review, the host stops)
// is no review of any kind: nothing is recorded and it starts again when it
// is asked for.
func (c *Controller) reviewInBackground(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView) (bool, error) {
	id, attempt, snapshot := pt.ID, tv.Attempt, tv.Snapshot
	slot := "review/" + id + "/" + attempt + "/" + snapshot
	busy := false
	for _, r := range c.checks.list(st.runID) {
		if r.rev == nil {
			continue
		}
		switch {
		case !r.ended():
			busy = true
		case r.slot == slot:
			if r.ctx.Err() == nil {
				// The work tree goes once the result is checked and recorded.
				defer c.forget(st.runID, r)
				return c.finishReview(ctx, st, pt, tv, r.rev.prep, r.rev.res, r.rev.err)
			}
			// Stopped before its end: no verdict, it starts again below.
			c.forget(st.runID, r)
		}
	}
	if busy {
		return false, errChecksRunning
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	prep, held, err := c.prepareReview(ctx, st, pt, tv)
	if prep == nil {
		return held, err
	}
	cctx, cancel := context.WithCancel(ctx)
	rr := &reviewRun{prep: prep}
	r := &checkRun{slot: slot, ctx: cctx, cancel: cancel, done: make(chan struct{}), rev: rr,
		kind: ActivityReview, task: id, started: c.now(),
		wanted: func(s *runState) bool {
			t := s.proj.Task(id)
			return t != nil && t.State == fact.StateReviewing && !t.ReviewOK && t.Attempt == attempt && t.Snapshot == snapshot
		},
		dispose: func() { c.removeReviewTree(prep.ws) }}
	c.checks.add(st.runID, r)
	run := st.runID
	if c.d.ChecksStarted != nil {
		c.d.ChecksStarted(run)
	}
	go func() {
		rr.res, rr.err = c.d.Reviewer.Review(cctx, prep.req)
		if cctx.Err() != nil {
			// Stopped: no review of any kind, and no step may come to forget
			// it (the run is over, or the host stops).
			c.forget(run, r)
		}
		close(r.done)
		if c.d.ChecksDone != nil {
			c.d.ChecksDone(run)
		}
	}()
	return false, errChecksRunning
}

// reviewRun is a review in the background: what its start prepared and what
// the reviewer returned.
type reviewRun struct {
	prep *reviewPrep
	res  review.Result
	err  error
}

// reviewPrep is what a review needs from its start to its record: its ID and
// snapshot work tree, the mode and prior dispositions its brief was made
// with, the git configuration its session started from and the request.
type reviewPrep struct {
	id    string
	ws    string
	mode  string
	prior []review.Disposition
	pf    envguard.Preflight
	req   ReviewRequest
	// parties are the reviewer and the attempt's workers.
	parties fact.ReviewParties
}

func (c *Controller) removeReviewTree(ws string) {
	_ = gitx.WorktreeRemove(context.Background(), c.d.Git, c.d.Repo, ws)
}

// prepareReview admits the review on the host, makes its snapshot work tree,
// its brief and its session environment. Without a prep (a host wait, a
// hold, an error) no work tree is left.
func (c *Controller) prepareReview(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView) (*reviewPrep, bool, error) {
	parties := c.pickReviewer(st, pt, tv)
	if pt.NeedsDifferentProvider() && !parties.Independent() {
		held, err := c.holdReviewer(ctx, st, tv, parties)
		return nil, held, err
	}
	if d := c.admit(ctx, st, HostRequest{TaskID: pt.ID, Kind: WorkReview, Binding: parties.Reviewer.Binding, Run: runCount(st.proj, 0)}); !d.OK {
		return nil, false, errHostWait
	}
	id := c.d.NewID("rev")
	root, err := c.dir("review")
	if err != nil {
		return nil, false, err
	}
	ws := filepath.Join(root, id)
	if err := gitx.WorktreeAdd(ctx, c.d.Git, c.d.Repo, ws, tv.Snapshot, ""); err != nil {
		return nil, false, err
	}
	mode := review.ModeFull
	prior := []review.Disposition{}
	// A review that could not be used is not a prior review: the next one
	// starts where that one did.
	if f, ok := st.last(fact.ReviewCompleted, func(f fact.Fact) bool {
		pl, _ := fact.Decode[fact.ReviewCompletedPayload](f)
		return f.TaskID == pt.ID && pl.Valid
	}); ok {
		mode = review.ModeDelta
		pl, _ := fact.Decode[fact.ReviewCompletedPayload](f)
		var tri review.Triaged
		if json.Unmarshal(pl.Triaged, &tri) == nil {
			prior = tri.Dispositions
		}
		if disputed, ok := disputedSince(st, tv, f.Seq, prior); ok && pl.AttemptID == tv.Attempt {
			prior = disputed
			if pl.Snapshot == tv.Snapshot {
				// Nothing but the dispute is new: the same candidate is reviewed
				// once more, on the disputed findings only (REQ-026).
				mode = review.ModeDispute
			}
		}
	}
	brief := c.reviewBrief(st, pt, tv, mode, prior)
	// The reviewer is an agent session too: the worker's overlay, checked
	// before, and the git configuration compared after.
	env, pf, held, err := c.sessionEnv(ctx, st, pt.ID, tv.Attempt, ws, c.d.WorkerEnv)
	if held || err != nil {
		c.removeReviewTree(ws)
		return nil, held, err
	}
	return &reviewPrep{id: id, ws: ws, mode: mode, prior: prior, pf: pf, parties: parties,
		req: ReviewRequest{RunID: st.runID, TaskID: pt.ID, AttemptID: tv.Attempt, Workspace: ws,
			Binding: parties.Reviewer.Binding, Brief: brief, Env: env, Git: c.d.Git}}, false, nil
}

// finishReview checks what the reviewer returned in the review's work tree
// (the git configuration, the snapshot's integrity) and records the review.
func (c *Controller) finishReview(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView, prep *reviewPrep, res review.Result, rerr error) (bool, error) {
	id, ws, mode, prior := prep.id, prep.ws, prep.mode, prep.prior
	after, err := envguard.RunPreflight(ctx, c.d.Git, ws)
	if err != nil {
		return false, err
	}
	// A change voids the review, and the worker's session needs a new
	// environment before it runs again (retry rotates it).
	if held, err := c.checkAdded(ctx, st, pt.ID, tv.Attempt, ws, guardRecord(prep.pf), after, holdGuardReview); held || err != nil {
		return held, err
	}
	pl := fact.ReviewCompletedPayload{AttemptID: tv.Attempt, Snapshot: tv.Snapshot, ReviewID: id, Mode: mode, Valid: rerr == nil, Parties: &prep.parties}
	if rerr != nil {
		pl.Verdict = "error: " + rerr.Error()
	} else {
		pl.AskedAgain = res.AskedAgain
		var tri review.Triaged
		if mode == review.ModeDispute {
			// Upheld findings stay as UNRESOLVED disagreements (shown in the
			// final package, not repaired again); the others are dropped.
			tri = review.SettleDisputes(prior, res)
		} else {
			// What the worker disputed when it settled the rest is judged with
			// the new candidate (B12 F76).
			judged, rest := review.JudgeDisputed(prior, res)
			if tri, err = review.Triage(ctx, c.d.Git, c.d.Repo, tv.Snapshot, rest, c.ownPaths(st, pt, tv)); err != nil {
				return false, err
			}
			tri.Dispositions = append(judged, tri.Dispositions...)
			review.CarrySettled(append(settledDisputes(st, pt.ID), judged...), &tri)
			if err = review.KeepUnresolved(ctx, c.d.Git, c.d.Repo, tv.Snapshot, prior, &tri); err != nil {
				return false, err
			}
		}
		if ierr := review.CheckIntegrity(ctx, c.d.Git, ws, tv.Snapshot); ierr != nil {
			pl.Valid = false
			pl.Verdict = ierr.Error()
		} else {
			pl.Verdict = res.Verdict
		}
		pl.Blocking, pl.Triaged = tri.Blocking, mustJSON(tri)
	}
	_, err = c.record(ctx, st.runID, fact.ReviewCompleted, pt.ID, tv.Attempt, "", pl)
	return true, err
}

// ownPaths tells which paths are the task's own: those it may change, and
// those its candidate changed.
func (c *Controller) ownPaths(st *runState, pt *plan.Task, tv *fact.TaskView) func(string) bool {
	scope := writeScope(pt, tv)
	changed := changedBy(st, pt.ID, tv.Snapshot)
	return func(p string) bool {
		return pathglob.MatchAny(scope, p, c.d.IgnoreCase) || hasPath(changed, p, c.d.IgnoreCase)
	}
}

// hasPath reports whether p is one of the paths (not patterns: a file's name
// may hold characters that mean something in one).
func hasPath(paths []string, p string, fold bool) bool {
	return slices.ContainsFunc(paths, func(q string) bool { return q == p || fold && strings.EqualFold(q, p) })
}

// changedBy is what the task's candidate snapshot changed.
func changedBy(st *runState, taskID, snapshot string) []string {
	f, ok := st.last(fact.CandidateFrozen, func(f fact.Fact) bool {
		pl, _ := fact.Decode[fact.CandidateFrozenPayload](f)
		return f.TaskID == taskID && pl.Commit == snapshot
	})
	if !ok {
		return nil
	}
	pl, _ := fact.Decode[fact.CandidateFrozenPayload](f)
	return pl.Changed
}

// stopping says the caller is going away (the daemon stops, the request was
// cancelled). What an effect returns then says nothing about the task: git
// and the session start were cut off. No hold is recorded; the effect record
// stays, and the next Step, in the next life of the daemon, finds out what
// was done and goes on from there.
func stopping(ctx context.Context) bool { return ctx.Err() != nil }

// settledDisputes lists the findings of the task that a dispute re-review
// judged (UNRESOLVED or RESOLVED), in ledger order.
func settledDisputes(st *runState, taskID string) []review.Disposition {
	var out []review.Disposition
	for _, f := range st.facts {
		if f.Type != fact.ReviewCompleted || f.TaskID != taskID {
			continue
		}
		pl, _ := fact.Decode[fact.ReviewCompletedPayload](f)
		var tri review.Triaged
		if !pl.Valid || json.Unmarshal(pl.Triaged, &tri) != nil {
			continue
		}
		for _, d := range tri.Dispositions {
			if d.State == review.StateUnresolved || d.State == review.StateResolved {
				out = append(out, d)
			}
		}
	}
	return out
}

// adopt records the adoption decision for a validated and reviewed
// candidate (IF-09).
func (c *Controller) adopt(ctx context.Context, st *runState, pt *plan.Task, tv *fact.TaskView) (bool, error) {
	var reasons []string
	adoptOK := true
	rules := c.rulesDigest(st)
	if rules != "" {
		rep, ok := st.last(fact.CompletionReported, func(f fact.Fact) bool { return f.AttemptID == tv.Attempt })
		pl, _ := fact.Decode[fact.CompletionReportedPayload](rep)
		if !ok || pl.RulesDigest != rules {
			adoptOK = false
			reasons = append(reasons, "worker did not echo the guidance digest (rules not confirmed)")
		}
	}
	patch, err := gitx.PatchID(ctx, c.d.Git, c.d.Repo, tv.SnapshotBase, tv.Snapshot)
	if err != nil {
		return false, err
	}
	contracts := map[string]digest.Digest{}
	for _, a := range st.plan.Artifacts {
		if a.Producer != pt.ID {
			continue
		}
		d, err := manifest.ContractDigest(ctx, c.d.Git, c.d.Repo, tv.Snapshot, a.Paths, c.d.IgnoreCase)
		if err != nil {
			return false, err
		}
		contracts[a.ID] = d
	}
	if adoptOK {
		reasons = append(reasons, "gate pass", "validation pass", "review pass")
	}
	inputs := digest.MustOf(map[string]any{"snapshot": tv.Snapshot, "tree": tv.SnapshotTree, "validation": tv.ValidationID,
		"review": tv.ReviewID, "plan": string(st.proj.Run.PlanDigest), "rules": rules, "rule_version": RuleVersion})
	_, err = c.record(ctx, st.runID, fact.AdoptionDecided, pt.ID, tv.Attempt, "", fact.AdoptionDecidedPayload{
		AttemptID: tv.Attempt, Snapshot: tv.Snapshot, SnapshotBase: tv.SnapshotBase, Tree: tv.SnapshotTree, PatchID: patch,
		Adopt: adoptOK, RuleVersion: RuleVersion, InputsDigest: inputs, Reasons: reasons, ContractDigests: contracts})
	return true, err
}

// DefaultQuotaWaitLimit is how long a task waits for an announced
// subscription reset rather than move to another binding.
const DefaultQuotaWaitLimit = 30 * time.Minute

// handoff decides whether a task that hit its subscription limit moves to
// another CLI binding (draft 11.3). The candidates are the task's other
// allowed bindings, in plan order, or, when the rule assigns the work, its
// workers in the rule's order, each on each of its accounts (choice, B23);
// one whose own account is limited, one
// that bills an API, and one not known to be of another provider than the
// reviewer (when the review must come from another one) are not taken. One handoff per task by default
// (budget). The decision and its reasons go into the route fact.
func (c *Controller) handoff(st *runState, pt *plan.Task, tv *fact.TaskView) (router.HandoffDecision, *fact.DispatchChoice) {
	var alts []router.Binding
	var choice *fact.DispatchChoice
	before := c.workersOf(st, tv.Attempt)
	if a := c.assignment(); a.assigns() {
		choice = c.choose(a, st.plan, st.proj.Run, pt, busyLimits(st.proj), before...)
		for _, o := range choice.Options {
			alts = append(alts, router.Binding{Name: o.Binding, Account: o.Account, QuotaKey: o.Key, Ready: o.Excluded == "", Why: o.Excluded,
				Paid: c.d.PaidBindings[o.Binding], Vendor: c.vendor(o.Binding)})
		}
	} else {
		for _, b := range st.plan.Workers(pt) {
			if b == tv.Binding {
				continue
			}
			ready := st.proj.Run.Breakers[b] != fact.BreakerLimited && (c.d.BindingReady == nil || c.d.BindingReady(b))
			alts = append(alts, router.Binding{Name: b, Ready: ready, Paid: c.d.PaidBindings[b], Vendor: c.vendor(b)})
		}
	}
	in := router.HandoffInput{Class: router.FQuota, Current: tv.Binding, CurrentAccount: tv.Account, Now: c.now(), WaitLimit: c.d.QuotaWaitLimit,
		HandoffRemaining: st.led.Remaining(tv.ID, budget.Handoff), Alternatives: alts,
		Reviewer: strings.Join(c.d.ReviewerOrder, ", "), ReviewerVendors: c.reviewerVendors(), WorkerVendors: vendorsOf(before),
		RequireDifferentReviewer: pt.NeedsDifferentProvider()}
	if at, ok := st.proj.Run.BreakerResetAt[tv.LimitKey()]; ok {
		in.ResetAt = &at
	}
	return router.DecideHandoff(in), choice
}

// route asks the failure router what to do with a task in routing.
func (c *Controller) route(ctx context.Context, st *runState, task string) (bool, error) {
	pt, tv := st.task(task)
	cause, ok := st.factBySeq(tv.RoutingCause)
	if !ok {
		return false, fmt.Errorf("engine: routing cause %d of %s not found", tv.RoutingCause, task)
	}
	sig := c.signal(st, pt, tv, cause)
	if sig.Kind == router.KindDispute {
		changed, held, err := c.changedSinceFreeze(ctx, st, pt, tv)
		switch {
		case held || err != nil && (ctx.Err() != nil || errors.Is(err, errStore)):
			return held, err
		case err != nil:
			return c.hold(ctx, st, task, "the work of a disputing worker could not be read", err)
		}
		sig.Changed = changed
	}
	cls := router.Classify(sig)
	dec := router.Decide(sig, cls, st.led, tv.Routes)
	pl := fact.RouteDecidedPayload{}
	if dec.Action == fact.ActWaitQuota {
		// The task would wait for its subscription: hand it to another
		// allowed binding instead when the wait is long or unknown.
		if h, choice := c.handoff(st, pt, tv); h.Action == fact.ActHandoff {
			dec.Action, dec.Bucket = fact.ActHandoff, budget.Handoff
			dec.Reason = "subscription limit reached on " + tv.Binding + ": " + strings.Join(h.Reasons, "; ")
			pl.Target, pl.TargetAccount, pl.TargetQuotaKey, pl.Choice = h.Target, h.TargetAccount, h.TargetQuotaKey, choice
		}
	}
	pl.AttemptID, pl.Class, pl.Action, pl.Bucket = tv.Attempt, string(dec.Class), dec.Action, dec.Bucket
	pl.Signature, pl.Escalate, pl.Reason, pl.Producer = dec.Signature, dec.Escalate, dec.Reason, dec.Producer
	pl.Refreeze = dec.Refreeze
	f, err := fact.New(st.runID, fact.RouteDecided, pl)
	if err != nil {
		return false, err
	}
	f.TaskID, f.AttemptID, f.Cause = task, tv.Attempt, cause.Seq
	if _, err := c.appendFact(ctx, f); err != nil {
		return true, err
	}
	// The quota breaker opened with the completion report. A producer is
	// reopened only while it is integrated; one already in rework brings the
	// consumer back when it is integrated again (afterProducerChange).
	if p := st.proj.Task(dec.Producer); dec.Action == fact.ActReopenProducer && p != nil && p.State == fact.StateIntegrated {
		_, err = c.record(ctx, st.runID, fact.TaskReopened, dec.Producer, "", "", fact.TaskReopenedPayload{
			Reason: contractReopenReason(st, task, cause), Class: string(dec.Class), Bucket: budget.Reopen})
	}
	return true, err
}
