package router

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/testresult"
)

// MaxBriefBytes is the repair brief size cap (draft 10.5).
const MaxBriefBytes = 16 << 10

// TestFailure is a failing test in a brief.
type TestFailure struct {
	ID      string `json:"id"`
	Message string `json:"message,omitempty"`
}

// CheckFailure is a failing check in a brief.
type CheckFailure struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	LogTail string `json:"log_tail,omitempty"`
}

// BriefInput is everything a brief is built from.
type BriefInput struct {
	RunID, TaskID, AttemptID string
	Round                    int
	Action                   string
	Class                    Class
	Reason                   string
	Goal                     string
	Criteria                 []string
	WriteScope               []string
	Extensions               []string
	NewFailures              []TestFailure
	FailedChecks             []CheckFailure
	Findings                 []FindingRef
	ScopeViolations          []string
	ConflictPaths            []string
	Remaining                map[string]int64
	RulesDigest              string
	// Clarifications are the requester's answers to the task's questions,
	// oldest first.
	Clarifications []Clarification
	// Reopens are why the task was opened again, oldest first.
	Reopens []Reopen
	// Notes are the owner's words on the task's holds and on what its worker
	// left to decide, oldest first, and
	// Decided those on the tasks it is built on that this session was not told
	// yet; DecidedOver counts what there was more.
	Notes       []fact.OwnerWord
	Decided     []fact.OwnerWord
	DecidedOver int
	// PassedOn is what other tasks left in the files the worker may change and
	// its session was not told yet: what the owner's widening of the scope
	// adds, or, for a new session, all that the attempt's worker was told.
	// PassedOver counts what there was more.
	PassedOn   []fact.PassedIssue
	PassedOver int
	// OwnerDecisions are what the attempt's worker has said so far that the
	// owner has to decide, and OpenIssues what else it has left open.
	OwnerDecisions []string
	OpenIssues     []string
	// Checks is what a validation of the task takes, for a new session and for
	// a worker whose last candidate made it slower: then ChecksWere is what it
	// took before.
	Checks     testresult.Taken
	ChecksWere time.Duration
	// Interrupted is for a report request: the turn was cut short in its
	// session, so the worker is to finish its work first (B12 F87).
	Interrupted bool
}

// WriteOpenIssues renders the sections of a worker instruction about what it
// has left open so far ("" when there is nothing). The lists of its next report
// stand for all of it, so that one problem does not reach the owner once for
// every report, each time in other words (B12 F78).
func WriteOpenIssues(decisions, open []string) string {
	var b strings.Builder
	for _, l := range []struct {
		field string
		is    []string
	}{{"owner_decisions", decisions}, {"open_issues", open}} {
		if len(l.is) == 0 {
			continue
		}
		fmt.Fprintf(&b, "## 지금까지 %[1]s에 적은 것\n이번 보고의 %[1]s가 이 목록을 통째로 대신한다. 아직 남은 것은 이번 보고에 다시 적고(같은 문제는 한 항목으로), 해결했거나 맞지 않게 된 것은 뺀다. "+
			"이번 보고에 없는 것은 소유자에게 보이지 않는다.\n", l.field)
		for _, i := range l.is {
			fmt.Fprintf(&b, "- %s\n", i)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// WriteCheckTime renders the section of a worker instruction about how long a
// validation takes ("" when it is not known), and, when the worker's last
// candidate made it slower than it was, that it did (B12 F88). A worker that is
// not told adds the slow tests to the file that is there, one after the other,
// and runs all of them after every change.
func WriteCheckTime(now testresult.Taken, was time.Duration) string {
	if now.Time <= 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## 검증 시간\n")
	if was > 0 {
		fmt.Fprintf(&b, "이 태스크의 지난 후보는 검증 한 번이 %s 걸렸다. 이 태스크를 시작한 곳에서는 %s였다.", took(now.Time), took(was))
	} else {
		fmt.Fprintf(&b, "보고하면 관리 실행이 이 저장소의 검증을 통째로 돌린다. 지금 한 번에 %s 걸린다.", took(now.Time))
	}
	b.WriteString(" 후보마다, 통합할 때마다, 뒤 태스크에서도 되풀이되는 시간이다.\n")
	if len(now.Slow) > 0 {
		b.WriteString("느린 시험:\n")
	}
	for _, s := range now.Slow {
		fmt.Fprintf(&b, "- %s `%s`", took(s.Took()), fact.CutLine(s.ID, 160))
		if s.File != "" {
			fmt.Fprintf(&b, " (%s)", fact.CutLine(s.File, 160))
		}
		b.WriteString("\n")
	}
	if was > 0 {
		b.WriteString("네가 더하거나 바꾼 것 때문이면 이번에 함께 줄여라. ")
	}
	b.WriteString("작업하는 동안에는 바꾼 곳에 걸리는 시험만 돌리고, 전체는 보고하기 직전에 돌려라. " +
		"네가 더하는 시험이 몇 초 넘게 걸리면 같은 것을 확인하는 더 작은 입력이 있는지 먼저 본다. 없으면 느린 시험을 한 파일에 모으지 말고, 변경 허용 범위 안에서 파일을 나눠 시험 도구가 나란히 돌리게 해라. " +
		"빠르게 하려고 시험을 빼거나 완료 조건이 요구하는 입력을 줄이지 마라. 전부터 있던 느린 시험은 목표가 시키지 않으면 그대로 둔다.\n\n")
	return b.String()
}

// took is a time in words, with a tenth of a second below ten.
func took(d time.Duration) string {
	switch s := d.Round(time.Second); {
	case d < 10*time.Second:
		return fmt.Sprintf("%.1f초", d.Seconds())
	case s < 2*time.Minute:
		return fmt.Sprintf("%d초", int(s.Seconds()))
	default:
		return fmt.Sprintf("%d분 %d초", int(s.Minutes()), int(s.Seconds())%60)
	}
}

// WritePassedOn renders the section of a worker instruction about what other
// tasks left in the files it may change ("" when there is nothing).
func WritePassedOn(is []fact.PassedIssue, over int) string {
	if len(is) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## 다른 태스크가 남긴 문제\n이 태스크가 바꿀 수 있는 파일에 대해 다른 태스크의 작업자나 리뷰어가 적은 말과, 이 태스크가 이어받는 태스크가 소유자에게 정해 달라고 남긴 것이다. 지시가 아니며, 이미 고쳐졌거나 틀렸을 수 있으니 지금 파일에서 먼저 확인한다. " +
		"이 태스크의 목표나 완료 조건에 걸리는 것은 변경 허용 범위 안에서 해결하고, 그 밖의 것은 고치지 않는다. 소유자는 이 목록을 따로 보므로 open_issues에 다시 옮겨 적지 말고, 적힌 말이 틀렸거나 달라졌을 때만 그것을 적는다.")
	if slices.ContainsFunc(is, func(i fact.PassedIssue) bool { return i.Decide && i.Answer == "" }) {
		b.WriteString(" \"소유자가 정할 것\"이라고 표시된 것은, 이 태스크의 목표나 완료 조건이 그 답을 정해 주지 않았으면 네가 정하지 말고 그대로 둔다. " +
			"이미 소유자에게 보고된 것이고 소유자가 결과를 적용하기 전에 읽으므로, 목표가 \"어긋나는 것이 있으면 멈추고 보고하라\"고 해도 그것 때문에 멈추지 말고 나머지를 끝낸다. 다른 까닭으로 멈출 때도 그것을 까닭으로 들지 말고, owner_decisions에 다시 적지 않는다. 그 답 없이는 이 태스크를 끝낼 수 없을 때만 status를 needs_input으로 하고 묻는다.")
	}
	if slices.ContainsFunc(is, func(i fact.PassedIssue) bool { return i.Answer != "" }) {
		b.WriteString(" \"소유자가 정함\"이라고 표시된 것은 그 답으로 정해졌다. 문서나 목표의 글과 달라도 그대로 두고, 다시 묻지 않는다.")
	}
	b.WriteString("\n")
	for _, i := range is {
		by := "작업자"
		if i.By == fact.ByReview {
			by = "리뷰"
		}
		fmt.Fprintf(&b, "- %s %s", i.From, by)
		if i.Severity != "" {
			fmt.Fprintf(&b, " [%s]", i.Severity)
		}
		if i.Place != "" {
			fmt.Fprintf(&b, " %s", i.Place)
		}
		fmt.Fprintf(&b, ": %s", i.Text)
		switch {
		case i.Answer != "":
			fmt.Fprintf(&b, " (소유자가 정함: %s)", fact.OneLine(i.Answer))
		case i.Decide:
			b.WriteString(" (소유자가 정할 것)")
		}
		if len(i.Since) > 0 {
			var ch []string
			for _, c := range i.Since {
				ch = append(ch, c.Path+" ← "+strings.Join(c.Tasks, ", "))
			}
			fmt.Fprintf(&b, " (그 뒤에 바뀜: %s)", strings.Join(ch, "; "))
		}
		b.WriteString("\n")
	}
	if over > 0 {
		fmt.Fprintf(&b, "- (%d개는 생략. 소유자가 본다)\n", over)
	}
	b.WriteString("\n")
	return b.String()
}

// Reopen is why a finished task was opened again: what the owner asked for
// (reopen_task), or the contract defect a consumer of its artifact reported.
type Reopen struct {
	// Owner is true for the owner's words, false for a contract defect.
	Owner  bool   `json:"owner"`
	Reason string `json:"reason"`
}

// WriteReopens renders the reopen section of a worker instruction ("" when
// the task was not opened again).
func WriteReopens(rs []Reopen) string {
	if len(rs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## 다시 연 이유\n끝났던 태스크를 아래 이유로 다시 열었다. 요구의 일부다. 변경 허용 범위 안에서 해결하고, 그럴 수 없으면 이유를 보고한다.\n")
	for _, r := range rs {
		who := "계약 결함 보고"
		if r.Owner {
			who = "소유자"
		}
		fmt.Fprintf(&b, "- %s: %s\n", who, r.Reason)
	}
	b.WriteString("\n")
	return b.String()
}

// WriteNotes renders the section of a worker instruction about what the owner
// said when the task was held, and on what its worker left to decide ("" when
// nothing was said).
func WriteNotes(ws []fact.OwnerWord) string {
	if len(ws) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## 소유자의 메모\n이 태스크가 멈췄을 때 이어 가게 하며, 또는 작업자가 정해 달라고 남긴 것에 답하며 소유자가 적은 말이다. 요구의 일부이고 리뷰어도 읽는다. 목표나 문서와 다르면 이 말을, 메모끼리 다르면 뒤의 것을 따른다. " +
		"변경 허용 범위 안에서 따르고, 그럴 수 없으면 이유를 보고한다. 여기서 정해진 것은 owner_decisions에 다시 적지 않는다.\n")
	for _, w := range ws {
		older := ""
		if w.Older {
			older = "(다시 열기 전에 적음. 다시 연 이유와 다르면 다시 연 이유를 따른다) "
		}
		if w.How == fact.SaidOnDecision {
			fmt.Fprintf(&b, "- %s정할 것: %s / 소유자가 정함: %s\n", older, w.Question, w.Text)
			continue
		}
		fmt.Fprintf(&b, "- %s%s\n", older, w.Text)
	}
	b.WriteString("\n")
	return b.String()
}

// WriteDecided renders the section of a worker instruction about what the
// owner said on the tasks this one is built on ("" when there is nothing).
func WriteDecided(ws []fact.OwnerWord, over int) string {
	if len(ws) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## 소유자가 앞 태스크에서 정한 것\n이 태스크가 이어받는 태스크에 소유자가 한 말이다. 이 태스크에 시키는 일이 아니라 이미 정해진 것을 알리는 말이니, 여기 적힌 일을 대신 하지 마라. " +
		"정해진 것은 문서나 목표의 글과 달라도 그대로 두고, 다시 묻거나 그것 때문에 멈추지 않으며, owner_decisions에도 적지 않는다.\n")
	if over > 0 {
		fmt.Fprintf(&b, "- (앞의 %d개는 생략)\n", over)
	}
	for _, w := range ws {
		older := ""
		if w.Older {
			older = ", 다시 열기 전"
		}
		switch w.How {
		case fact.SaidOnReopen:
			fmt.Fprintf(&b, "- %s (끝난 것을 다시 열며%s): %s\n", w.Task, older, w.Text)
		case fact.SaidOnQuestion:
			fmt.Fprintf(&b, "- %s (질문에 답하며%s): 질문: %s / 답: %s\n", w.Task, older, w.Question, w.Text)
		case fact.SaidOnDecision:
			fmt.Fprintf(&b, "- %s (정해 달라고 남긴 것에 답하며%s): 정할 것: %s / 소유자가 정함: %s\n", w.Task, older, w.Question, w.Text)
		default:
			fmt.Fprintf(&b, "- %s (멈춘 것을 이어 가게 하며%s): %s\n", w.Task, older, w.Text)
		}
	}
	b.WriteString("\n")
	return b.String()
}

// Clarification is one question a worker asked and the requester's answer
// (answer_clarification). It is part of the requirement from then on.
type Clarification struct {
	Question        string `json:"question"`
	Answer          string `json:"answer"`
	RequestRevision int    `json:"request_revision,omitempty"`
}

// WriteClarifications renders the clarifications section of a worker
// instruction ("" when there are none).
func WriteClarifications(cs []Clarification) string {
	if len(cs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## 요구자 확인 사항\n작업 중 받은 답이다. 요구의 일부이며, 목표가 정하지 않았거나 물어보라고 한 것은 이 답을 따른다.\n")
	for _, c := range cs {
		if c.RequestRevision > 0 {
			fmt.Fprintf(&b, "- 질문: %s\n  답(요구 revision %d): %s\n", c.Question, c.RequestRevision, c.Answer)
		} else {
			fmt.Fprintf(&b, "- 질문: %s\n  답: %s\n", c.Question, c.Answer)
		}
	}
	b.WriteString("\n")
	return b.String()
}

// Brief is the instruction text sent to the worker.
type Brief struct {
	Text      string        `json:"text"`
	Digest    digest.Digest `json:"digest"`
	Bytes     int           `json:"bytes"`
	Truncated bool          `json:"truncated"`
	// Short is true when the brief was too long to hold what other tasks left
	// and what the worker left open.
	Short bool `json:"short,omitempty"`
}

// ReportFormat is the completion report the worker must leave. With no rules
// digest configured the field is left out: an empty "rules_digest":"" in the
// template made real workers fill it with a summary of the rules (B12 F7).
func ReportFormat(rulesDigest string) string {
	digestField, digestRule := "", ""
	if rulesDigest != "" {
		b, _ := json.Marshal(rulesDigest)
		digestField = `,"rules_digest":` + string(b)
		digestRule = "\nrules_digest에는 위 값을 한 글자도 바꾸지 말고 그대로 적어라(요약이나 설명을 넣지 마라)."
	}
	return fmt.Sprintf(`작업을 마치면 아래 JSON 한 개로 완료 보고를 남겨라(코드 블록 없이 마지막 메시지로).
{"status":"done|blocked|needs_input","summary":"무엇을 바꿨는지","self_checks":[],"owner_decisions":[],"open_issues":[],"contract_concerns":[{"artifact":"산출물 ID","problem":"맞지 않는 점","evidence":"근거(파일:줄, 실패 메시지)"}],"scope_extension":[]%s}%s
범위 밖 경로가 꼭 필요하면 그 파일은 바꾸지 말고 status를 blocked로 하고 scope_extension에 경로를 적어라(소유자가 승인하면 이어서 하라는 지시가 온다). 요구가 모호하면 status를 needs_input으로 하고 질문을 summary에 적어라.
사용하는 계약 산출물에 결함이 있으면 산출물을 고치지 말고 status를 blocked로 하고 contract_concerns에 근거와 함께 적어라. 결함이 없으면 contract_concerns는 빈 배열이다.
owner_decisions는 소유자가 결과를 적용하기 전에 정해야 하는 것이고, 최종 패키지의 맨 앞에 나온다: 글자 그대로 지키지 못한 요구나 완료 조건, 서로 어긋나는 지시 가운데 네가 고른 쪽, 요구에 없는데 전과 달라진 동작. 지금 어떻게 되어 있고 무엇을 정해야 하는지를 한 항목에 한 문장씩 적고, 없으면 빈 배열로 둔다. 확인하지 못한 것과 참고할 말은 여기에 적지 마라. 여기에 적었다고 완료 조건을 지킨 것이 되지는 않는다.
open_issues는 소유자가 최종 패키지에서 그대로 읽는다. owner_decisions에 적은 것은 되풀이하지 마라. 확인하지 못한 것, 고치지 않고 남긴 문제, 바꿀 수 없는 다른 파일에서 본 결함(파일:줄과 함께)을 한 항목에 한 문장씩 적고, 없으면 빈 배열로 둔다. 그런 결함을 문서에 알려진 제한으로 적거나 시험에서 피해 가는 것으로 끝내지 마라.`, digestField, digestRule)
}

// NoDesktopRule keeps a worker off what is open on the user's screen (B12
// F71): a managed run works in its own work tree, and nobody sits there to
// say which window it may use.
const NoDesktopRule = "사용자의 브라우저와 데스크톱을 열거나 조작하지 마라(브라우저 스킬, Computer Use, Chrome 연결 포함). 화면은 저장소의 시험이나 창을 띄우지 않는 도구로 확인하고, 확인하지 못한 것은 open_issues에 적어라."

// CommandRule keeps a worker's command from using up its turn (B12 F87). The
// two that did waited for input and ran an endless loop, each under the ten
// minutes its CLI gives a command.
const CommandRule = "입력을 기다리는 명령(파일 없이 부른 `cat`, 답을 묻는 프로그램, 편집기)을 쓰지 마라. 직접 쓴 스크립트, 반복·성능 시험, 서버처럼 끝나지 않을 수 있는 명령에는 예상 시간의 몇 배쯤 되는 짧은 시간 한도를 걸고, 띄운 서버는 쓴 뒤 멈춰라. 한도에 걸린 명령은 그대로 다시 돌리지 말고 까닭부터 찾아라."

// BuildRepairBrief writes the brief. Sections and list order are fixed; if
// the text exceeds MaxBriefBytes, log tails shrink first, then messages,
// then minor findings and what other tasks left, and an omission note is added.
func BuildRepairBrief(in BriefInput) Brief {
	in = normalizeInput(in)
	levels := []func(*BriefInput){
		func(*BriefInput) {},
		func(b *BriefInput) { shrinkLogs(b, 20) },
		func(b *BriefInput) { shrinkLogs(b, 5) },
		func(b *BriefInput) { shrinkLogs(b, 0); clipMessages(b, 100) },
		func(b *BriefInput) { dropMinor(b) },
	}
	cur := in
	truncated, short := false, false
	var text string
	for i, lv := range levels {
		lv(&cur)
		truncated, short = i > 0, i == len(levels)-1
		text = renderBrief(cur, truncated)
		if len(text) <= MaxBriefBytes {
			break
		}
	}
	if len(text) > MaxBriefBytes {
		text, truncated = hardCut(text, MaxBriefBytes), true
	}
	return Brief{Text: text, Digest: digest.OfBytes([]byte(text)), Bytes: len(text), Truncated: truncated, Short: short}
}

func normalizeInput(in BriefInput) BriefInput {
	in.Criteria = append([]string{}, in.Criteria...)
	in.WriteScope = sorted(in.WriteScope)
	in.Extensions = sorted(in.Extensions)
	in.ScopeViolations = sorted(in.ScopeViolations)
	in.ConflictPaths = sorted(in.ConflictPaths)
	in.NewFailures = append([]TestFailure{}, in.NewFailures...)
	sort.Slice(in.NewFailures, func(i, j int) bool { return in.NewFailures[i].ID < in.NewFailures[j].ID })
	in.FailedChecks = append([]CheckFailure{}, in.FailedChecks...)
	sort.Slice(in.FailedChecks, func(i, j int) bool { return in.FailedChecks[i].ID < in.FailedChecks[j].ID })
	in.PassedOn = append([]fact.PassedIssue{}, in.PassedOn...)
	in.Decided = append([]fact.OwnerWord{}, in.Decided...)
	in.OwnerDecisions, in.OpenIssues = append([]string{}, in.OwnerDecisions...), append([]string{}, in.OpenIssues...)
	in.Findings = append([]FindingRef{}, in.Findings...)
	sort.SliceStable(in.Findings, func(i, j int) bool {
		a, b := in.Findings[i], in.Findings[j]
		if sevOrder(a.Severity) != sevOrder(b.Severity) {
			return sevOrder(a.Severity) > sevOrder(b.Severity)
		}
		return a.ID < b.ID
	})
	return in
}

func sevOrder(s string) int {
	switch s {
	case "blocker":
		return 3
	case "major":
		return 2
	case "minor":
		return 1
	}
	return 0
}

func shrinkLogs(b *BriefInput, lines int) {
	for i := range b.FailedChecks {
		ls := strings.Split(b.FailedChecks[i].LogTail, "\n")
		if len(ls) > lines {
			ls = ls[len(ls)-lines:]
		}
		b.FailedChecks[i].LogTail = strings.Join(ls, "\n")
		if lines == 0 {
			b.FailedChecks[i].LogTail = ""
		}
	}
}

func clipMessages(b *BriefInput, n int) {
	for i := range b.NewFailures {
		b.NewFailures[i].Message = clipString(b.NewFailures[i].Message, n)
	}
	for i := range b.Findings {
		b.Findings[i].Claim = clipString(b.Findings[i].Claim, n)
	}
	for i := range b.PassedOn {
		b.PassedOn[i].Text = clipString(b.PassedOn[i].Text, 2*n)
	}
	for i := range b.Decided {
		b.Decided[i].Question, b.Decided[i].Text = clipString(b.Decided[i].Question, 2*n), clipString(b.Decided[i].Text, 4*n)
	}
	for _, is := range [][]string{b.OwnerDecisions, b.OpenIssues} {
		for i := range is {
			is[i] = clipString(is[i], 2*n)
		}
	}
}

// dropMinor leaves out what the task can be finished without: the lighter
// findings, what others left and the owner said on their tasks, what the
// worker itself left open, and how long the validation takes.
func dropMinor(b *BriefInput) {
	b.PassedOn, b.Decided, b.OwnerDecisions, b.OpenIssues, b.Checks = nil, nil, nil, nil, testresult.Taken{}
	var keep []FindingRef
	for _, f := range b.Findings {
		if sevOrder(f.Severity) >= 2 {
			keep = append(keep, f)
		}
	}
	b.Findings = keep
}

func clipString(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

func hardCut(s string, n int) string {
	marker := "\n(일부 생략)\n"
	if len(s) <= n {
		return s
	}
	cut := n - len(marker)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + marker
}

func renderBrief(in BriefInput, truncated bool) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	if in.Action == fact.ActRequestReport {
		w("# 완료 보고 요청 (AO managed run)\n\n")
		w("- Run: %s · Task: %s · Attempt: %s\n\n", in.RunID, in.TaskID, in.AttemptID)
		if in.Interrupted {
			w("완료 보고 전에 이전 turn이 세션에서 멈춰졌다. 작업 트리에 남은 변경을 확인하고, 처음 지시의 목표·변경 허용 범위·규칙대로 남은 일을 마저 끝낸 뒤 보고해라. 그 사이 소유자가 이 세션에서 한 말이 있으면 그 범위 안에서 그 말을 따른다. "+
				"끝나지 않던 명령이 있었으면 그대로 다시 돌리지 마라.\n\n%s\n\n", CommandRule)
		} else {
			w("완료 보고 없이 작업이 끝났다. 코드는 더 바꾸지 말고 보고만 남겨라.\n\n")
		}
		w("%s", WriteOpenIssues(in.OwnerDecisions, in.OpenIssues))
		w("## 보고 형식\n%s\n", ReportFormat(in.RulesDigest))
		return b.String()
	}
	title := "수정 지시"
	switch in.Action {
	case fact.ActRotate:
		title = "세션 교체 후 이어서 작업"
	case fact.ActHandoff:
		title = "인계받은 작업 이어서 진행"
	}
	w("# %s (AO managed run)\n\n", title)
	w("- Run: %s · Task: %s · Attempt: %s · 라운드: %d\n", in.RunID, in.TaskID, in.AttemptID, in.Round)
	w("- 분류: %s — %s\n\n", in.Class, in.Reason)
	w("## 목표\n%s\n\n", in.Goal)
	w("%s", WriteReopens(in.Reopens))
	w("%s", WriteNotes(in.Notes))
	w("%s", WriteClarifications(in.Clarifications))
	w("%s", WriteDecided(in.Decided, in.DecidedOver))
	if len(in.Criteria) > 0 {
		w("## 완료 조건\n")
		for _, c := range in.Criteria {
			w("- %s\n", c)
		}
		w("\n")
	}
	w("## 변경 허용 범위\n")
	for _, s := range append(append([]string{}, in.WriteScope...), in.Extensions...) {
		w("- `%s`\n", s)
	}
	w("범위 밖 파일은 바꾸지 마라. 검증 스크립트·시험 등록·CI 설정 같은 보호 경로와 시험의 skip 표식도 바꾸지 마라.\n%s\n%s\n\n", NoDesktopRule, CommandRule)
	w("%s", WritePassedOn(in.PassedOn, in.PassedOver))
	w("%s", WriteCheckTime(in.Checks, in.ChecksWere))
	if len(in.NewFailures) > 0 {
		w("## 새로 실패한 시험 (기준선 대비)\n")
		for _, f := range in.NewFailures {
			if f.Message != "" {
				w("- `%s` — %s\n", f.ID, f.Message)
			} else {
				w("- `%s`\n", f.ID)
			}
		}
		w("\n")
	}
	if len(in.FailedChecks) > 0 {
		w("## 실패한 검사\n")
		for _, c := range in.FailedChecks {
			w("### %s (%s)\n", c.ID, c.Status)
			if c.LogTail != "" {
				w("~~~text\n%s\n~~~\n", c.LogTail)
			}
		}
		w("\n")
	}
	if len(in.Findings) > 0 {
		w("## 리뷰 지적 (검증된 것)\n")
		for _, f := range in.Findings {
			loc := f.Path
			if f.Line > 0 {
				loc = fmt.Sprintf("%s:%d", f.Path, f.Line)
			}
			w("- [%s] %s %s — %s\n", f.Severity, f.ID, loc, f.Claim)
		}
		w("맞는 지적은 고쳐라. 근거를 들어 지적이 틀렸다고 판단하면 그 지적 때문에 파일을 바꾸지는 말고, contract_concerns에 지적마다 {\"artifact\":\"지적 ID\",\"problem\":\"이의 내용\",\"evidence\":\"근거\"}를 적어라. 다른 지적을 고쳤으면 한 보고에 함께 내고 status를 done으로, 바꾼 파일 없이 이의만 있으면 blocked로 한다. 다른 리뷰 세션이 이의를 한 번 다시 판단한다.\n")
		w("\n")
	}
	if len(in.ScopeViolations) > 0 {
		w("## 범위 위반 (되돌릴 것)\n")
		for _, p := range in.ScopeViolations {
			w("- `%s`\n", p)
		}
		w("\n")
	}
	if len(in.ConflictPaths) > 0 {
		w("## 통합 충돌 경로\n")
		for _, p := range in.ConflictPaths {
			w("- `%s`\n", p)
		}
		w("\n")
	}
	if len(in.Remaining) > 0 {
		keys := make([]string, 0, len(in.Remaining))
		for k := range in.Remaining {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s %d", k, in.Remaining[k]))
		}
		w("## 남은 예산\n%s\n\n", strings.Join(parts, " · "))
	}
	w("%s", WriteOpenIssues(in.OwnerDecisions, in.OpenIssues))
	if truncated {
		w("(일부 생략)\n\n")
	}
	w("## 보고 형식\n%s\n", ReportFormat(in.RulesDigest))
	return b.String()
}
