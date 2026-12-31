// Package review holds the managed run's review contract: the brief given
// to an independent reviewer, the reviewer's structured result, triage of
// findings against the snapshot, the post-review integrity check and the
// dispute states (draft 10.3, REQ-025/026).
//
// AO's own review engine needs a tracked PR and posts PR comments (M0
// finding 17), so a managed run reviews local and integration candidates
// itself; the reviewer CLI is reached through engine.Reviewer.
package review

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
)

// Severities.
const (
	SevBlocker = "blocker"
	SevMajor   = "major"
	SevMinor   = "minor"
	SevNit     = "nit"
)

// Review modes.
const (
	ModeFull        = "full"
	ModeDelta       = "delta"
	ModeIntegration = "integration"
	// ModeDispute is the single re-review of findings the worker disputed
	// (REQ-026): only the DISPUTED findings in prior are judged. It is for a
	// candidate that was reviewed already; when the worker also changed files,
	// the delta review of its new candidate judges them (JudgeDisputed).
	ModeDispute = "dispute"
)

// Verdicts.
const (
	VerdictApprove = "approve"
	VerdictChanges = "changes"
)

// Disposition states.
const (
	StateAccepted         = "ACCEPTED"
	StateRejectedMisquote = "REJECTED_MISQUOTE"
	StateUnverifiable     = "UNVERIFIABLE"
	StateDisputed         = "DISPUTED"
	StateUnresolved       = "UNRESOLVED"
	StateResolved         = "RESOLVED"
	// StateOutside is a defect in what another task made (B12 F70): it does
	// not hold this change and is not repaired in this task. It goes to the
	// owner with the final package.
	StateOutside = "OUTSIDE"
)

// LineTolerance is how far (in lines) a quote may be from the cited line.
const LineTolerance = 2

// ErrTampered means the reviewer changed its snapshot work tree.
var ErrTampered = errors.New("review: snapshot work tree changed during review")

// Finding is one reviewer finding.
type Finding struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	ReqID    string `json:"req_id,omitempty"`
	Path     string `json:"path,omitempty"`
	Line     int    `json:"line,omitempty"`
	Quote    string `json:"quote,omitempty"`
	Claim    string `json:"claim"`
	Evidence string `json:"evidence,omitempty"`
	// Outside is the reviewer's word that the defect is not this task's to
	// fix. Triage takes it only for a path the task may not change.
	Outside bool `json:"outside,omitempty"`
}

// Result is the reviewer's structured output.
type Result struct {
	Verdict  string            `json:"verdict"`
	PerReq   map[string]string `json:"per_req,omitempty"` // met | partial | unmet | unknown
	Findings []Finding         `json:"findings"`
	// AskedAgain is what the reviewer's session said at its end when that was
	// no result and it had to be asked for one once more; "" when it had not.
	// The adapter sets it, never the reviewer.
	AskedAgain string `json:"-"`
}

// Brief is the deterministic reviewer input.
type Brief struct {
	Mode         string   `json:"mode"`
	RunID        string   `json:"run_id"`
	TaskID       string   `json:"task_id"`
	Goal         string   `json:"goal"`
	Criteria     []string `json:"criteria"`
	Requirements []string `json:"requirements"`
	Base         string   `json:"base"`
	Commit       string   `json:"commit"`
	Changed      []string `json:"changed"`
	// WriteScope is what the task may change: a defect elsewhere is reported
	// as one outside it.
	WriteScope        []string      `json:"write_scope,omitempty"`
	ValidationSummary string        `json:"validation_summary"`
	IntegrityFlags    []string      `json:"integrity_flags"`
	Prior             []Disposition `json:"prior"`
	// Clarifications are the requester's answers to questions the worker
	// asked during the task. They are part of the requirement (B12 F9: a
	// reviewer that saw only the goal flagged following an answer).
	Clarifications []Clarification `json:"clarifications,omitempty"`
	// Reopens are why the finished task was opened again, oldest first: the
	// owner's words, or the contract defect a consumer reported. The worker
	// was told to resolve them, so the review checks that it did.
	Reopens []Reopen `json:"reopened_because,omitempty"`
	// OwnerNotes are the owner's words when the task was held (B12 F81) and on
	// what its worker left to decide (B12 F86), oldest first. The worker was told
	// to follow them, or was done before they came: a change that does not
	// follow one is sent back either way.
	OwnerNotes []OwnerNote `json:"owner_notes,omitempty"`
	// Decided are the owner's words on the tasks this one is built on, one
	// line each, oldest first (B12 F83). They are settled, and ask nothing of
	// this task.
	Decided []string `json:"decided_before,omitempty"`
	// Extended is what the owner added to the write scope while the task ran,
	// oldest first (B12 F75). The goal was written before that, so it may
	// still say that such files are not to be changed.
	Extended []Extension `json:"scope_extended,omitempty"`
	// Reported are what other tasks' workers and reviews said about files this
	// task may change, one line each, as its worker was told (B12 F72). They
	// are claims, not requirements.
	Reported []string `json:"reported_before,omitempty"`
	// Guidance is the text of the project's guidance documents as the task's
	// worker got it, and GuidanceDigest the digest of that snapshot; both are
	// empty for a run without guidance. The worker was told to follow the
	// documents, so a reviewer that does not see them cannot tell a change
	// that goes against them. The text is rendered as a section of its own,
	// not inside the JSON brief.
	GuidanceDigest digest.Digest `json:"guidance_digest,omitempty"`
	Guidance       string        `json:"-"`
	// Inline is the change itself, for a reviewer whose session cannot run
	// commands: the brief then holds the change and says to run none. Nil for
	// a reviewer that reads the change with git.
	Inline *Inline `json:"-"`
}

// Reopen is why the task was opened again.
type Reopen struct {
	// By is "owner" or "contract_defect".
	By     string `json:"by"`
	Reason string `json:"reason"`
}

// OwnerNote is what the owner said when the task was held, or on what its
// worker left for the owner to decide.
type OwnerNote struct {
	// On is what the worker had left to decide; empty for a word on a hold.
	On   string `json:"on,omitempty"`
	Text string `json:"text"`
	// BeforeReopen is true for one older than the last time the owner opened
	// the task again: the reason for that comes first.
	BeforeReopen bool `json:"before_reopen,omitempty"`
}

// Extension is one widening of the task's write scope.
type Extension struct {
	Paths []string `json:"paths"`
	// Asked is what the worker said when it asked for the paths; empty when
	// the owner added them unasked.
	Asked string `json:"worker_said,omitempty"`
}

// Clarification is one answered question of the task.
type Clarification struct {
	Question        string `json:"question"`
	Answer          string `json:"answer"`
	RequestRevision int    `json:"request_revision,omitempty"`
}

// Disposition is a finding with its triage state.
type Disposition struct {
	Finding        Finding `json:"finding"`
	State          string  `json:"state"`
	Reason         string  `json:"reason,omitempty"`
	WorkerResponse string  `json:"worker_response,omitempty"`
}

// Triaged is the triage outcome of one review.
type Triaged struct {
	Verdict      string        `json:"verdict"`
	Dispositions []Disposition `json:"dispositions"`
	// Blocking is true when an accepted blocker or major finding remains.
	Blocking bool `json:"blocking"`
}

// Accepted returns the accepted findings, blockers and majors first.
func (t Triaged) Accepted() []Finding {
	var out []Finding
	for _, d := range t.Dispositions {
		if d.State == StateAccepted {
			out = append(out, d.Finding)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return sevRank(out[i].Severity) > sevRank(out[j].Severity) })
	return out
}

// Unresolved returns findings whose dispute was not settled.
func (t Triaged) Unresolved() []Disposition {
	var out []Disposition
	for _, d := range t.Dispositions {
		if d.State == StateUnresolved {
			out = append(out, d)
		}
	}
	return out
}

// Outside returns the defects the review found in what the task may not
// change.
func (t Triaged) Outside() []Finding {
	var out []Finding
	for _, d := range t.Dispositions {
		if d.State == StateOutside {
			out = append(out, d.Finding)
		}
	}
	return out
}

// Rank orders severities: the graver, the higher.
func Rank(severity string) int { return sevRank(normSeverity(severity)) }

func sevRank(s string) int {
	switch s {
	case SevBlocker:
		return 3
	case SevMajor:
		return 2
	case SevMinor:
		return 1
	}
	return 0
}

func normSeverity(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case SevBlocker, SevMajor, SevMinor, SevNit:
		return s
	}
	return SevMinor
}

// Triage checks every finding against the snapshot commit. A finding that
// cites path, line and quote must match the file there (whitespace is
// normalized, the quote may be within LineTolerance lines); otherwise it is
// REJECTED_MISQUOTE. A blocker or major without a verifiable location is
// UNVERIFIABLE. Only accepted blockers and majors block adoption.
//
// own reports whether the task may change a path, or did. A finding the
// reviewer marked as outside the task is OUTSIDE when it is about a path that
// is not the task's own, or names none; the mark on one of the task's own is
// ignored, so it cannot let the task's defect through. A nil own ignores the
// mark altogether.
func Triage(ctx context.Context, r gitx.Runner, repo, commit string, res Result, own func(path string) bool) (Triaged, error) {
	var names []string
	for i := range res.Findings {
		res.Findings[i].Path = cleanPath(res.Findings[i].Path)
		if p := res.Findings[i].Path; p != "" && validPath(p) {
			names = append(names, commit+":"+p)
		}
	}
	blobs, err := gitx.ReadBlobs(ctx, r, repo, names)
	if err != nil {
		return Triaged{}, err
	}
	t := Triaged{Verdict: res.Verdict, Dispositions: []Disposition{}}
	for _, f := range res.Findings {
		f.Severity = normSeverity(f.Severity)
		d := Disposition{Finding: f}
		major := sevRank(f.Severity) >= 2
		outside := f.Outside && own != nil && (f.Path == "" || !own(f.Path))
		d.Finding.Outside = outside
		switch {
		case f.Path != "" && f.Line > 0 && strings.TrimSpace(f.Quote) != "":
			content, ok := blobs[commit+":"+f.Path]
			switch {
			case !validPath(f.Path):
				d.State, d.Reason = StateRejectedMisquote, "path is not a repository path"
			case !ok:
				d.State, d.Reason = StateRejectedMisquote, "file is not in the snapshot"
			case !quoteNear(string(content), f.Line, f.Quote):
				d.State, d.Reason = StateRejectedMisquote, fmt.Sprintf("quote not found near %s:%d", f.Path, f.Line)
			case outside:
				d.State = StateOutside
			default:
				d.State = StateAccepted
			}
		case outside:
			// Nobody acts on it before the owner has read it.
			d.State, d.Reason = StateOutside, "no path, line and quote to verify"
		case major:
			d.State, d.Reason = StateUnverifiable, "no path, line and quote to verify"
		default:
			d.State = StateAccepted
		}
		if d.State == StateAccepted && major {
			t.Blocking = true
		}
		t.Dispositions = append(t.Dispositions, d)
	}
	return t, nil
}

func normalize(s string) string { return strings.Join(strings.Fields(s), " ") }

// cleanPath turns a reviewer's path into a repository path: forward
// slashes (a Windows reviewer writes backslashes) and no leading "./".
func cleanPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	return p
}

// validPath rejects what cannot be a path inside the snapshot.
func validPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, ":") {
		return false
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return false
		}
	}
	return true
}

// Quoted reports whether the text is anywhere in the content, however it is
// spaced.
func Quoted(content, quote string) bool {
	return strings.Contains(normalize(content), normalize(quote))
}

// quoteNear reports whether the quote appears in the lines around line.
func quoteNear(content string, line int, quote string) bool {
	q := normalize(quote)
	if q == "" {
		return false
	}
	lines := strings.Split(content, "\n")
	qLines := len(strings.Split(strings.TrimSpace(quote), "\n"))
	from := line - 1 - LineTolerance
	to := line - 1 + qLines + LineTolerance
	if from < 0 {
		from = 0
	}
	if to > len(lines) {
		to = len(lines)
	}
	if from >= to {
		return false
	}
	return strings.Contains(normalize(strings.Join(lines[from:to], "\n")), q)
}

// CheckIntegrity verifies that the reviewer left its snapshot work tree as
// it was: HEAD is still the commit and nothing is modified or added
// (ignored files do not count).
func CheckIntegrity(ctx context.Context, r gitx.Runner, workspace, commit string) error {
	head, err := gitx.Out(ctx, r, workspace, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if head != commit {
		return fmt.Errorf("%w: HEAD moved to %s", ErrTampered, head)
	}
	st, err := gitx.Status(ctx, r, workspace)
	if err != nil {
		return err
	}
	if len(st) > 0 {
		var paths []string
		for _, e := range st {
			paths = append(paths, e.Path)
		}
		return fmt.Errorf("%w: %s", ErrTampered, strings.Join(paths, ", "))
	}
	return nil
}

// Dispute records a worker's evidence-backed rejection of an accepted
// finding. Only accepted findings can be disputed.
func Dispute(d *Disposition, response string) error {
	if d.State != StateAccepted {
		return fmt.Errorf("review: cannot dispute a %s finding", d.State)
	}
	d.State, d.WorkerResponse = StateDisputed, response
	return nil
}

// Rereview records the single re-review of a disputed finding by another
// review session: upheld leaves the disagreement (UNRESOLVED, shown in the
// final package, no more repair rounds for it); not upheld drops the
// finding (RESOLVED).
func Rereview(d *Disposition, upheld bool) error {
	if d.State != StateDisputed {
		return fmt.Errorf("review: cannot re-review a %s finding", d.State)
	}
	if upheld {
		d.State = StateUnresolved
	} else {
		d.State = StateResolved
	}
	return nil
}

// Upheld reports whether a dispute re-review kept finding id: the
// re-reviewer repeats a finding it upholds, with the same id, as a blocker
// or major. Anything else (left out, or downgraded) drops it.
func Upheld(res Result, id string) bool {
	for _, f := range res.Findings {
		if f.ID == id && sevRank(normSeverity(f.Severity)) >= 2 {
			return true
		}
	}
	return false
}

// SettleDisputes applies a dispute re-review to the prior dispositions: each
// DISPUTED finding becomes UNRESOLVED (upheld; shown in the final package and
// no longer repaired) or RESOLVED. Other dispositions are kept as they were,
// and findings the re-reviewer added are ignored: a re-review judges only the
// disputed findings.
func SettleDisputes(prior []Disposition, res Result) Triaged {
	t := Triaged{Verdict: res.Verdict, Dispositions: make([]Disposition, 0, len(prior))}
	for _, d := range prior {
		if d.State == StateDisputed {
			_ = Rereview(&d, Upheld(res, d.Finding.ID))
		}
		t.Dispositions = append(t.Dispositions, d)
	}
	t.Recompute()
	return t
}

// JudgeDisputed reads out of a review of a new candidate its judgement of the
// findings the worker had disputed before it (B12 F76). It counts as their one
// re-review: a finding the review repeats as a blocker or major stands and is
// UNRESOLVED, any other is RESOLVED. rest is the result without the repeated
// ones; what is lighter stays in it as a finding of its own.
func JudgeDisputed(prior []Disposition, res Result) (judged []Disposition, rest Result) {
	upheld := map[int]bool{}
	rest = res
	rest.Findings = []Finding{}
	for _, f := range res.Findings {
		at := slices.IndexFunc(prior, func(d Disposition) bool { return d.State == StateDisputed && repeats(f, d.Finding) })
		if at < 0 || sevRank(normSeverity(f.Severity)) < 2 {
			rest.Findings = append(rest.Findings, f)
			continue
		}
		upheld[at] = true
	}
	for i, d := range prior {
		if d.State == StateDisputed {
			_ = Rereview(&d, upheld[i])
			judged = append(judged, d)
		}
	}
	return judged, rest
}

// repeats reports whether a review's finding is an earlier one: it quotes the
// same text of the same file, or says the same under the same ID. The ID alone
// is not enough: a reviewer that numbers its findings from F1 again would hide
// a new defect behind a disputed one.
func repeats(f, earlier Finding) bool {
	path := cleanPath(f.Path)
	if path == "" {
		// Nothing to verify, so it could not hold the task as a finding of its own.
		return f.ID == earlier.ID
	}
	if path != earlier.Path {
		return false
	}
	return sameQuote(normalize(f.Quote), normalize(earlier.Quote)) || f.ID == earlier.ID && normalize(f.Claim) == normalize(earlier.Claim)
}

// sameQuote reports whether two quotes are of the same text: equal, or one a
// part of the other that is long enough to say something.
func sameQuote(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return a != "" && (a == b || len(a) >= minQuotePart && strings.Contains(b, a))
}

// minQuotePart is the shortest part of a quote that tells which text is meant.
const minQuotePart = 16

// KeepUnresolved adds to a review of a new candidate the disagreements earlier
// ones left: the reviewer is told not to repeat them, so its silence does not
// settle them. One whose quoted text is gone from the commit is not kept.
func KeepUnresolved(ctx context.Context, r gitx.Runner, repo, commit string, prior []Disposition, t *Triaged) error {
	var kept []Disposition
	var names []string
	for _, d := range prior {
		if d.State == StateUnresolved && !slices.ContainsFunc(t.Dispositions, func(o Disposition) bool { return repeats(o.Finding, d.Finding) }) {
			kept = append(kept, d)
			names = append(names, commit+":"+d.Finding.Path)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	blobs, err := gitx.ReadBlobs(ctx, r, repo, names)
	if err != nil {
		return err
	}
	for i, d := range kept {
		if blob, ok := blobs[names[i]]; ok && Quoted(string(blob), d.Finding.Quote) {
			t.Dispositions = append(t.Dispositions, d)
		}
	}
	return nil
}

// CarrySettled keeps a settled dispute settled. A finding of a later review
// that is the same as one a dispute re-review already judged (the same file
// and quoted text) takes that judgement again, UNRESOLVED or RESOLVED,
// instead of going back into the repair loop: the reviewer and the worker
// disagreed about it once, with a second reviewer's verdict, and a new ID
// does not make it a new finding. Findings without a quote are not matched.
func CarrySettled(settled []Disposition, t *Triaged) {
	type key struct{ path, quote string }
	was := map[key]Disposition{}
	for _, d := range settled {
		q := normalize(d.Finding.Quote)
		if q == "" || (d.State != StateUnresolved && d.State != StateResolved) {
			continue
		}
		was[key{d.Finding.Path, q}] = d // the latest judgement wins
	}
	if len(was) == 0 {
		return
	}
	for i, d := range t.Dispositions {
		if d.State != StateAccepted {
			continue
		}
		prior, ok := was[key{d.Finding.Path, normalize(d.Finding.Quote)}]
		if !ok {
			continue
		}
		t.Dispositions[i].State = prior.State
		t.Dispositions[i].Reason = "settled in an earlier dispute as " + prior.Finding.ID
		t.Dispositions[i].WorkerResponse = prior.WorkerResponse
	}
	t.Recompute()
}

// Recompute updates Blocking after dispositions changed.
func (t *Triaged) Recompute() {
	t.Blocking = false
	for _, d := range t.Dispositions {
		if d.State == StateAccepted && sevRank(d.Finding.Severity) >= 2 {
			t.Blocking = true
		}
	}
}
