package engine

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/budget"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gate"
	"github.com/aoagents/agent-orchestrator/managedrun/pathglob"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
	"github.com/aoagents/agent-orchestrator/managedrun/router"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// evidence is the failure material read back from a cause fact.
type evidence struct {
	tests     []router.TestFailure
	checks    []router.CheckFailure
	findings  []router.FindingRef
	scope     []string
	conflicts []string
	detail    string
	// stopped is how long a turn ran that the engine stopped; 0: it did not.
	stopped time.Duration
	// interrupted: the worker's turn was cut short in its session.
	interrupted bool
	result      *validate.Result
	gate        *gate.Result
}

func lastLines(s string, n int) []string {
	ls := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(ls) > n {
		ls = ls[len(ls)-n:]
	}
	return ls
}

func evidenceOf(cause fact.Fact) evidence {
	var ev evidence
	switch cause.Type {
	case fact.ValidationCompleted, fact.IntegrationValidated:
		r := decodeResult(cause)
		if r == nil {
			return ev
		}
		ev.result = r
		msgs := map[string]string{}
		for _, ch := range r.Checks {
			for _, t := range ch.Tests {
				if t.Message != "" {
					msgs[t.ID] = t.Message
				}
			}
			if ch.Required && ch.Status != validate.StatusPass {
				ev.checks = append(ev.checks, router.CheckFailure{ID: ch.ID, Status: ch.Status, LogTail: ch.LogTail})
			}
		}
		if r.Diff != nil {
			for _, id := range r.Diff.New {
				ev.tests = append(ev.tests, router.TestFailure{ID: id, Message: msgs[id]})
			}
			if r.Diff.CountDecreased {
				ev.detail = fmt.Sprintf("executed tests decreased: baseline %d, candidate %d", r.Diff.BaselineExecuted, r.Diff.CandidateExecuted)
			}
		}
		if r.Reason == validate.ReasonFlaky {
			var flaky []string
			for _, ch := range r.Checks {
				flaky = append(flaky, ch.FlakyTests...)
			}
			ev.detail = "flaky: " + strings.Join(flaky, ", ")
		}
	case fact.CandidateFrozen:
		pl, _ := fact.Decode[fact.CandidateFrozenPayload](cause)
		var g gate.Result
		if json.Unmarshal(pl.Gate, &g) == nil {
			ev.gate = &g
			ev.scope = g.ScopeViolations
			ev.conflicts = g.ConflictMarkerPaths()
			var parts []string
			for _, fl := range g.Integrity {
				if fl.Kind != gate.FlagProtectedAllowed {
					parts = append(parts, fmt.Sprintf("%s %s (%s)", fl.Kind, fl.Path, fl.Detail))
				}
			}
			for _, s := range g.Secrets {
				parts = append(parts, fmt.Sprintf("secret %s:%d (%s)", s.Path, s.Line, s.Rule))
			}
			ev.detail = strings.Join(parts, "; ")
		}
	case fact.ReviewCompleted:
		pl, _ := fact.Decode[fact.ReviewCompletedPayload](cause)
		var tri review.Triaged
		if json.Unmarshal(pl.Triaged, &tri) == nil {
			for _, f := range tri.Accepted() {
				ev.findings = append(ev.findings, router.FindingRef{ID: f.ID, Severity: f.Severity, Path: f.Path, Line: f.Line, Claim: f.Claim})
			}
		}
		if !pl.Valid {
			ev.detail = "review invalid: " + pl.Verdict
		}
	case fact.CompletionReported:
		pl, _ := fact.Decode[fact.CompletionReportedPayload](cause)
		ev.detail = pl.Summary
		if pl.Stopped != "" {
			ev.stopped = time.Duration(pl.DurationMS) * time.Millisecond
		}
		ev.interrupted = pl.Interrupted
	case fact.AdoptionDecided:
		pl, _ := fact.Decode[fact.AdoptionDecidedPayload](cause)
		ev.detail = strings.Join(pl.Reasons, "; ")
	}
	return ev
}

// contractConcern is one entry of contract_concerns in a worker's
// completion report (router.ReportFormat).
type contractConcern struct {
	Artifact string `json:"artifact"`
	Problem  string `json:"problem"`
	Evidence string `json:"evidence"`
}

func (cc contractConcern) text() string {
	return fmt.Sprintf("%s: %s (%s)", cc.Artifact, cc.Problem, cc.Evidence)
}

// contractDefect returns the first reported concern (by artifact ID) about
// an artifact the task consumes through a contract edge, with its producer.
// Concerns about other artifacts, or plain strings, stay open issues.
func contractDefect(p *plan.Plan, pt *plan.Task, raw json.RawMessage) (contractConcern, string, bool) {
	var rep struct {
		ContractConcerns []json.RawMessage `json:"contract_concerns"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &rep) != nil {
		return contractConcern{}, "", false
	}
	consumed := map[string]string{}
	for _, d := range pt.DependsOn {
		if d.Kind == plan.DepContract {
			if a, ok := p.Artifact(d.Artifact); ok {
				consumed[a.ID] = a.Producer
			}
		}
	}
	var found []contractConcern
	for _, item := range rep.ContractConcerns {
		var cc contractConcern
		if json.Unmarshal(item, &cc) == nil && consumed[cc.Artifact] != "" {
			found = append(found, cc)
		}
	}
	if len(found) == 0 {
		return contractConcern{}, "", false
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].Artifact < found[j].Artifact })
	return found[0], consumed[found[0].Artifact], true
}

// requestedScope is the part of a report's scope_extension that the task
// cannot write yet (plan scope plus approved extensions), sorted.
func (c *Controller) requestedScope(pt *plan.Task, tv *fact.TaskView, asked []string) []string {
	scope := writeScope(pt, tv)
	var out []string
	for _, p := range asked {
		if p != "" && !pathglob.MatchAny(scope, p, c.d.IgnoreCase) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// lastReviewOf is the last review of the task's current candidate.
func (st *runState) lastReviewOf(tv *fact.TaskView) (review.Triaged, bool) {
	f, ok := st.last(fact.ReviewCompleted, func(f fact.Fact) bool {
		pl, _ := fact.Decode[fact.ReviewCompletedPayload](f)
		return f.TaskID == tv.ID && f.AttemptID == tv.Attempt && pl.Snapshot == tv.Snapshot && pl.Valid
	})
	if !ok {
		return review.Triaged{}, false
	}
	pl, _ := fact.Decode[fact.ReviewCompletedPayload](f)
	var tri review.Triaged
	if json.Unmarshal(pl.Triaged, &tri) != nil {
		return review.Triaged{}, false
	}
	return tri, true
}

// disputesOf reads a worker's dispute from its report: contract_concerns
// whose artifact is the ID of an accepted blocker or major finding of the
// current candidate's last review (router.BuildRepairBrief tells the worker
// so). It returns that review's dispositions with the disputed findings
// marked DISPUTED and the worker's argument as their response (B12 F10).
func disputesOf(st *runState, tv *fact.TaskView, raw json.RawMessage) ([]review.Disposition, bool) {
	tri, ok := st.lastReviewOf(tv)
	if !ok {
		return nil, false
	}
	return markDisputed(tri.Dispositions, concernsOf(raw))
}

// disputedSince marks in the dispositions of the attempt's review at seq what
// its worker has disputed since: in the report that led to the review now
// asked for, or in one before it whose dispute no review has judged yet. It
// may be a report of finished work, which settles the other findings (B12
// F76). The last words on a finding count.
func disputedSince(st *runState, tv *fact.TaskView, seq int64, ds []review.Disposition) ([]review.Disposition, bool) {
	responses := map[string]string{}
	for _, f := range st.facts {
		if f.Seq > seq && f.Type == fact.CompletionReported && f.AttemptID == tv.Attempt {
			pl, _ := fact.Decode[fact.CompletionReportedPayload](f)
			maps.Copy(responses, concernsOf(pl.Report))
		}
	}
	return markDisputed(ds, responses)
}

// concernsOf are the contract_concerns of a report by the artifact, or the
// finding, they are about.
func concernsOf(raw json.RawMessage) map[string]string {
	var rep struct {
		ContractConcerns []json.RawMessage `json:"contract_concerns"`
	}
	responses := map[string]string{}
	if len(raw) == 0 || json.Unmarshal(raw, &rep) != nil {
		return responses
	}
	for _, item := range rep.ContractConcerns {
		var cc contractConcern
		if json.Unmarshal(item, &cc) != nil || cc.Artifact == "" {
			continue
		}
		r := cc.Problem
		if cc.Evidence != "" {
			r += " — 근거: " + cc.Evidence
		}
		if prev := responses[cc.Artifact]; prev != "" {
			r = prev + "\n" + r
		}
		responses[cc.Artifact] = r
	}
	return responses
}

// markDisputed marks the findings that hold the task and have a response as
// DISPUTED; ok is false when there is none.
func markDisputed(ds []review.Disposition, responses map[string]string) ([]review.Disposition, bool) {
	out := make([]review.Disposition, 0, len(ds))
	found := false
	for _, d := range ds {
		blocking := d.Finding.Severity == review.SevBlocker || d.Finding.Severity == review.SevMajor
		if r, ok := responses[d.Finding.ID]; ok && blocking && d.State == review.StateAccepted {
			if review.Dispute(&d, r) == nil {
				found = true
			}
		}
		out = append(out, d)
	}
	return out, found
}

// clarificationsOf lists the task's answered questions, oldest first: the
// summary of a needs_input report routed to clarify, and the answer of the
// answer_clarification that resumed it (a HoldResolved note "clarification:
// ..." after a RequestRevised).
func clarificationsOf(st *runState, task string) []router.Clarification {
	var out []router.Clarification
	question, revision := "", 0
	asked := false
	for _, f := range st.facts {
		switch {
		case f.Type == fact.RequestRevised:
			pl, _ := fact.Decode[fact.RequestRevisedPayload](f)
			revision = pl.Revision
		case f.TaskID != task:
		case f.Type == fact.RouteDecided:
			pl, _ := fact.Decode[fact.RouteDecidedPayload](f)
			if pl.Action == fact.ActClarify {
				question, asked = "", true
				if cause, ok := st.factBySeq(f.Cause); ok && cause.Type == fact.CompletionReported {
					cp, _ := fact.Decode[fact.CompletionReportedPayload](cause)
					question = cp.Summary
				}
			}
		case f.Type == fact.HoldResolved && asked:
			pl, _ := fact.Decode[fact.HoldResolvedPayload](f)
			if answer, ok := strings.CutPrefix(pl.Note, clarificationPrefix); ok {
				out = append(out, router.Clarification{Question: question, Answer: answer, RequestRevision: revision})
			}
			asked = false
		}
	}
	return out
}

// reopensOf lists why the task was opened again, oldest first: the owner's
// reopen_task and the contract defects its consumers reported. The engine's
// own reopens (stale evidence, a producer integrated again) ask for nothing
// new and are left out.
func reopensOf(st *runState, task string) []router.Reopen {
	var out []router.Reopen
	for _, f := range st.facts {
		if f.Type != fact.TaskReopened || f.TaskID != task {
			continue
		}
		pl, _ := fact.Decode[fact.TaskReopenedPayload](f)
		if reason := strings.TrimSpace(pl.Reason); pl.Bucket == budget.Reopen && reason != "" {
			out = append(out, router.Reopen{Owner: f.Principal != "", Reason: reason})
		}
	}
	return out
}

// maxAsked bounds what the reviewer reads of a worker's request for paths.
const maxAsked = 1500

// extensionsOf lists what the owner added to the task's write scope, oldest
// first, with the words of the report that asked for it.
func extensionsOf(st *runState, task string) []review.Extension {
	var out []review.Extension
	asked := ""
	for _, f := range st.facts {
		if f.TaskID != task {
			continue
		}
		switch f.Type {
		case fact.CompletionReported:
			if pl, _ := fact.Decode[fact.CompletionReportedPayload](f); len(pl.ScopeExtension) > 0 {
				asked = fact.CutLine(pl.Summary, maxAsked)
			}
		case fact.ScopeExtensionApproved:
			pl, _ := fact.Decode[fact.ScopeExtensionApprovedPayload](f)
			out = append(out, review.Extension{Paths: pl.Paths, Asked: asked})
			asked = ""
		}
	}
	return out
}

// contractReopenReason says why the producer of a contract artifact is opened
// again: the defect as the consumer reported it in cause, so that the
// producer's worker knows what to change.
func contractReopenReason(st *runState, consumer string, cause fact.Fact) string {
	reason := "contract defect reported by " + consumer
	pt, _ := st.task(consumer)
	if pl, err := fact.Decode[fact.CompletionReportedPayload](cause); err == nil && pt != nil && cause.Type == fact.CompletionReported {
		if cc, _, ok := contractDefect(st.plan, pt, pl.Report); ok {
			reason += ": " + cc.text()
		}
	}
	return reason
}

// signal turns a cause fact into a router signal.
func (c *Controller) signal(st *runState, pt *plan.Task, tv *fact.TaskView, cause fact.Fact) router.Signal {
	ev := evidenceOf(cause)
	s := router.Signal{TaskID: pt.ID, Detail: ev.detail}
	switch cause.Type {
	case fact.CompletionReported:
		pl, _ := fact.Decode[fact.CompletionReportedPayload](cause)
		cc, producer, isContract := contractDefect(st.plan, pt, pl.Report)
		asked := c.requestedScope(pt, tv, pl.ScopeExtension)
		var disputed []review.Disposition
		isDispute := false
		if pl.Status != fact.ReportDone {
			disputed, isDispute = disputesOf(st, tv, pl.Report)
		}
		switch {
		case pl.Stopped != "":
			s.Kind = router.KindStall
		case pl.Signal != "":
			s.Kind, s.Provider = router.KindProvider, pl.Signal
		case isContract && pl.Status != fact.ReportDone:
			// A consumer that stopped on a contract defect (AT42).
			s.Kind, s.Producer = router.KindContract, producer
			s.Detail = cc.text()
		case pl.Status != fact.ReportDone && len(asked) > 0:
			// The worker stopped before changing paths outside its scope
			// and asked for them (B12 F8): a scope extension request.
			s.Kind, s.ReportStatus = router.KindReport, pl.Status
			s.ScopeExtensionRequested, s.ScopeViolations = true, asked
		case isDispute:
			// The worker rejects review findings with evidence (REQ-026).
			s.Kind = router.KindDispute
			var ids []string
			for _, d := range disputed {
				if d.State == review.StateDisputed {
					ids = append(ids, d.Finding.ID)
					s.Findings = append(s.Findings, router.FindingRef{ID: d.Finding.ID, Severity: d.Finding.Severity,
						Path: d.Finding.Path, Line: d.Finding.Line, Claim: d.Finding.Claim})
				}
			}
			s.Detail = "disputed: " + strings.Join(ids, ", ")
		default:
			s.Kind, s.ReportStatus, s.Interrupted = router.KindReport, pl.Status, pl.Interrupted
		}
	case fact.CandidateFrozen:
		pl, _ := fact.Decode[fact.CandidateFrozenPayload](cause)
		s.Kind, s.GateOutcome, s.ScopeViolations = router.KindGate, pl.Outcome, ev.scope
		if pl.Outcome == fact.GateFailConflict {
			s.ConflictPaths = ev.conflicts
		}
		if pl.Outcome == fact.GateFailScope && len(tv.ScopeExtension) > 0 {
			all := true
			for _, v := range ev.scope {
				if !pathglob.MatchAny(tv.ScopeExtension, v, c.d.IgnoreCase) {
					all = false
				}
			}
			s.ScopeExtensionRequested = all
		}
	case fact.ValidationCompleted:
		s.Kind = router.KindValidation
		if ev.result != nil {
			s.ValidationOutcome, s.ValidationReason = ev.result.Outcome, ev.result.Reason
			s.FailedChecks = ev.result.FailedChecks()
		}
		for _, t := range ev.tests {
			s.NewFailures = append(s.NewFailures, t.ID)
			if t.Message != "" {
				s.Messages = append(s.Messages, t.ID+": "+t.Message)
			}
		}
		if len(ev.tests) == 0 {
			for _, ch := range ev.checks {
				s.Messages = append(s.Messages, lastLines(ch.LogTail, 3)...)
			}
		}
	case fact.ReviewCompleted:
		pl, _ := fact.Decode[fact.ReviewCompletedPayload](cause)
		if !pl.Valid {
			s.Kind, s.Detail = router.KindReviewInvalid, pl.Verdict
			for _, f := range st.facts {
				if f.Type != fact.ReviewCompleted || f.TaskID != cause.TaskID || f.AttemptID != cause.AttemptID {
					continue
				}
				if other, _ := fact.Decode[fact.ReviewCompletedPayload](f); !other.Valid && other.Snapshot == pl.Snapshot {
					s.VoidReviews++
				}
			}
		} else {
			s.Kind, s.Findings = router.KindReview, ev.findings
		}
	default:
		s.Kind = router.KindUnknown
	}
	return s
}

func criteriaText(pt *plan.Task) []string {
	var out []string
	for _, c := range pt.CompletionCriteria {
		how := "자동 검사 " + c.Verify.Check
		if c.Verify.Kind == plan.VerifyManual {
			how = "수동 확인"
		}
		out = append(out, fmt.Sprintf("%s: %s (%s)", c.ID, c.Text, how))
	}
	return out
}

// lastRouteFact returns the RouteDecided fact of the task's last route.
func (st *runState) lastRouteFact(tv *fact.TaskView) (fact.Fact, bool) {
	if len(tv.Routes) == 0 {
		return fact.Fact{}, false
	}
	return st.factBySeq(tv.Routes[len(tv.Routes)-1].Seq)
}

// repairBrief builds the brief for the pending repair-type action. passed is
// what the last instruction could not tell yet of other tasks' leftovers
// (passOnWidened).
func (c *Controller) repairBrief(st *runState, pt *plan.Task, tv *fact.TaskView, passed []fact.PassedIssue, over int) router.Brief {
	in := router.BriefInput{RunID: st.runID, TaskID: pt.ID, AttemptID: tv.Attempt, Round: repairRounds(tv), Action: tv.RepairAction,
		Goal: pt.Goal, Criteria: criteriaText(pt), WriteScope: writeScope(pt, tv), Remaining: st.led.TaskRemaining(pt.ID), RulesDigest: c.rulesDigest(st),
		Clarifications: clarificationsOf(st, pt.ID), Reopens: reopensOf(st, pt.ID), Notes: notesOn(st, pt.ID), PassedOn: passed, PassedOver: over}
	told := instructedAt(st, tv.Attempt)
	if startsSession[sendKinds[tv.RepairAction]] {
		// The session that was told is not there any more.
		in.PassedOn, in.PassedOver, told = append(slices.Clone(tv.PassedOn), passed...), tv.PassedOver+over, 0
	}
	in.Decided, in.DecidedOver = decidedBefore(st, pt, told)
	if now, was := checkTimes(st, pt, tv); was > 0 || told == 0 {
		in.Checks, in.ChecksWere = now, was
	}
	for _, is := range tv.OpenIssues {
		switch {
		case is.Answer != "":
			// Among the owner's words (notesOn).
		case is.Decide:
			in.OwnerDecisions = append(in.OwnerDecisions, is.Text)
		default:
			in.OpenIssues = append(in.OpenIssues, is.Text)
		}
	}
	if rf, ok := st.lastRouteFact(tv); ok {
		pl, _ := fact.Decode[fact.RouteDecidedPayload](rf)
		in.Class, in.Reason = router.Class(pl.Class), pl.Reason
		if cause, ok := st.factBySeq(rf.Cause); ok {
			ev := evidenceOf(cause)
			in.NewFailures, in.FailedChecks, in.Findings, in.ConflictPaths, in.Interrupted = ev.tests, ev.checks, ev.findings, ev.conflicts, ev.interrupted
			if ev.stopped > 0 {
				in.Reason = fmt.Sprintf("승인된 작업 시간을 다 써서 AO가 이전 turn을 중단했다(%d분). 작업 트리에 남은 변경을 확인하고 이어서 끝낸다", int(ev.stopped.Minutes()))
			}
			// Out-of-scope paths the owner approved since are no longer
			// violations to revert.
			scope := writeScope(pt, tv)
			for _, p := range ev.scope {
				if !pathglob.MatchAny(scope, p, c.d.IgnoreCase) {
					in.ScopeViolations = append(in.ScopeViolations, p)
				}
			}
		}
		if hf, ok := st.last(fact.HoldResolved, func(f fact.Fact) bool { return f.TaskID == pt.ID && f.Seq > rf.Seq }); ok {
			// The owner's own words have a section; what the engine notes for
			// a grant, an answer or a limit that has passed does not.
			hp, _ := fact.Decode[fact.HoldResolvedPayload](hf)
			if hp.Note != "" && !slices.ContainsFunc(in.Notes, func(w fact.OwnerWord) bool { return w.Seq == hf.Seq }) {
				in.Reason += " / 사용자 메모: " + hp.Note
			}
		}
	}
	return router.BuildRepairBrief(in)
}

// startInstruction is the first instruction of an attempt. passed is what
// other tasks left in the files it may change (passOn).
func (c *Controller) startInstruction(st *runState, pt *plan.Task, tv *fact.TaskView, seed *conflictSeed, passed []fact.PassedIssue, over int) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	w("# 작업 지시 (AO managed run)\n\n")
	w("- Run: %s · Task: %s · Attempt: %s (%d번째 시도)\n", st.runID, pt.ID, tv.Attempt, tv.AttemptN)
	w("- 기준 commit: %s\n", tv.BaseSHA)
	if len(pt.RequirementIDs) > 0 {
		w("- 요구사항: %s\n", strings.Join(pt.RequirementIDs, ", "))
	}
	w("\n## 목표\n%s\n\n", pt.Goal)
	w("%s", router.WriteReopens(reopensOf(st, pt.ID)))
	w("%s", router.WriteNotes(notesOn(st, pt.ID)))
	w("%s", router.WriteClarifications(clarificationsOf(st, pt.ID)))
	w("%s", router.WriteDecided(decidedBefore(st, pt, 0)))
	w("## 완료 조건\n")
	for _, cr := range criteriaText(pt) {
		w("- %s\n", cr)
	}
	w("\n## 변경 허용 범위\n")
	for _, s := range pt.WriteScope {
		w("- `%s`\n", s)
	}
	for _, s := range tv.ApprovedScope {
		w("- `%s` (승인된 범위 확장)\n", s)
	}
	if text := router.WritePassedOn(passed, over); text != "" {
		w("\n%s", strings.TrimSuffix(text, "\n"))
	}
	var deps []string
	for _, d := range pt.DependsOn {
		if d.Kind == plan.DepContract {
			if a, ok := st.plan.Artifact(d.Artifact); ok {
				deps = append(deps, fmt.Sprintf("%s (%s, 경로 %s) — 바꾸지 말고 사용", a.ID, a.Kind, strings.Join(a.Paths, ", ")))
			}
		}
	}
	if len(deps) > 0 {
		w("\n## 사용할 계약 산출물\n")
		for _, d := range deps {
			w("- %s\n", d)
		}
	}
	now, _ := checkTimes(st, pt, tv)
	w("\n%s", router.WriteCheckTime(now, 0))
	w("## 규칙\n")
	w("- 로컬 작업만 한다. git push, PR 생성, 배포를 하지 마라.\n")
	w("- AO 제어 명령(ao report, ao send, ao spawn 등)을 쓰지 마라. 보고는 이 턴의 마지막 메시지로만 한다.\n")
	w("- 변경 허용 범위 밖 파일, 검증 스크립트·시험 등록·CI 설정 같은 보호 경로, 시험의 skip 표식을 바꾸지 마라.\n")
	w("- 완료 판정은 관리 실행이 실제 검증과 독립 리뷰로 한다. 스스로 통과를 선언하지 마라.\n")
	w("- %s\n- %s\n", router.NoDesktopRule, router.CommandRule)
	if text := st.guidanceText(); text != "" {
		w("\n## 프로젝트 지침\n이 Run에 고정된 지침 문서다(digest `%s`). 위 규칙과 변경 허용 범위 안에서 따른다.\n\n%s", c.rulesDigest(st), text)
	}
	if rf, ok := st.lastRouteFact(tv); ok {
		pl, _ := fact.Decode[fact.RouteDecidedPayload](rf)
		w("\n## 이전 시도에서 생긴 문제\n- 분류: %s — %s\n", pl.Class, pl.Reason)
		if cause, ok := st.factBySeq(rf.Cause); ok {
			ev := evidenceOf(cause)
			if said := fact.StoppedSaying(cause); said != "" {
				w("- 이전 작업자가 멈추며 한 말: %s\n", said)
			}
			for _, t := range ev.tests {
				w("- 실패 시험 `%s` %s\n", t.ID, t.Message)
			}
			for _, f := range ev.findings {
				w("- 리뷰 지적 [%s] %s:%d %s\n", f.Severity, f.Path, f.Line, f.Claim)
			}
		}
	}
	if seed != nil {
		w("%s", conflictInstruction(seed, tv.BaseSHA))
	}
	w("\n## 보고 형식\n%s\n", router.ReportFormat(c.rulesDigest(st)))
	return b.String()
}

// reviewBrief builds the deterministic reviewer input (draft 10.3).
func (c *Controller) reviewBrief(st *runState, pt *plan.Task, tv *fact.TaskView, mode string, prior []review.Disposition) review.Brief {
	b := review.Brief{Mode: mode, RunID: st.runID, TaskID: pt.ID, Goal: pt.Goal, Criteria: criteriaText(pt),
		Requirements: append([]string{}, pt.RequirementIDs...), Base: tv.SnapshotBase, Commit: tv.Snapshot,
		Changed: []string{}, WriteScope: writeScope(pt, tv), IntegrityFlags: []string{}, Prior: prior}
	if g, text := st.proj.Run.Guidance, st.guidanceText(); g != nil && text != "" {
		// What the worker of this attempt was given: a re-pin ends the attempts
		// made under the earlier text, so none of them is reviewed under the new one.
		b.Guidance, b.GuidanceDigest = text, g.Digest
	}
	for _, r := range reopensOf(st, pt.ID) {
		by := "contract_defect"
		if r.Owner {
			by = "owner"
		}
		b.Reopens = append(b.Reopens, review.Reopen{By: by, Reason: r.Reason})
	}
	for _, cl := range clarificationsOf(st, pt.ID) {
		b.Clarifications = append(b.Clarifications, review.Clarification{Question: cl.Question, Answer: cl.Answer, RequestRevision: cl.RequestRevision})
	}
	for _, n := range notesOn(st, pt.ID) {
		b.OwnerNotes = append(b.OwnerNotes, review.OwnerNote{On: n.Question, Text: n.Text, BeforeReopen: n.Older})
	}
	decided, _ := decidedBefore(st, pt, 0)
	for _, d := range decided {
		b.Decided = append(b.Decided, d.String())
	}
	b.Extended = extensionsOf(st, pt.ID)
	for _, is := range tv.PassedOn {
		b.Reported = append(b.Reported, is.String())
	}
	if f, ok := st.last(fact.CandidateFrozen, func(f fact.Fact) bool { return f.AttemptID == tv.Attempt }); ok {
		pl, _ := fact.Decode[fact.CandidateFrozenPayload](f)
		b.Changed = append(b.Changed, pl.Changed...)
		var g gate.Result
		if json.Unmarshal(pl.Gate, &g) == nil {
			for _, fl := range g.Integrity {
				b.IntegrityFlags = append(b.IntegrityFlags, fl.Kind+" "+fl.Path)
			}
		}
	}
	if f, ok := st.last(fact.ValidationCompleted, func(f fact.Fact) bool { return f.AttemptID == tv.Attempt }); ok {
		if r := decodeResult(f); r != nil {
			pre := []string{}
			if r.Diff != nil {
				pre = r.Diff.Preexisting
			}
			b.ValidationSummary = fmt.Sprintf("%s; executed tests %d; preexisting failures %v", r.Outcome, r.TestCount, pre)
		}
	}
	sort.Strings(b.Changed)
	return b
}
