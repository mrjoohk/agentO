// Package planner turns a request package into a plan proposal (B18): the
// request and its checks, the deterministic brief for the planning agent,
// the parser of the agent's answer and the assembly of a schema v2 plan
// from the part the agent writes and the values the owner fixes (CL-72).
// It runs nothing; engine.DraftPlan drives it.
package planner

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/quota"
	"github.com/aoagents/agent-orchestrator/managedrun/testresult"
)

// ErrRequest is the sentinel for an invalid request package.
var ErrRequest = errors.New("planner: invalid request")

// ErrDefaults is the sentinel for owner settings a plan cannot be made
// from.
var ErrDefaults = errors.New("planner: invalid plan defaults")

// Requirement is one requirement of a request package.
type Requirement struct {
	ID         string   `json:"id"`
	Text       string   `json:"text"`
	Acceptance []string `json:"acceptance,omitempty"`
	Risk       string   `json:"risk,omitempty"`
}

// Clarification is a question the planning agent asked and the owner's
// answer; it is part of the request from the revision it was answered in.
type Clarification struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// Request is a request package (draft 1.2 step 1).
type Request struct {
	PackageID      string          `json:"package_id"`
	Revision       int             `json:"revision,omitempty"`
	Title          string          `json:"title,omitempty"`
	Requirements   []Requirement   `json:"requirements"`
	Notes          string          `json:"notes,omitempty"`
	Clarifications []Clarification `json:"clarifications,omitempty"`
}

// Normalize checks the request and returns it with revision 1 when unset
// and surrounding space trimmed.
func (r Request) Normalize() (Request, error) {
	bad := func(format string, a ...any) (Request, error) {
		return Request{}, fmt.Errorf("%w: %s", ErrRequest, fmt.Sprintf(format, a...))
	}
	if !plan.ValidID(r.PackageID) {
		return bad("package_id %q is not a valid id", r.PackageID)
	}
	if r.Revision < 0 {
		return bad("revision %d", r.Revision)
	}
	if r.Revision == 0 {
		r.Revision = 1
	}
	if len(r.Requirements) == 0 {
		return bad("no requirements")
	}
	r.Title, r.Notes = strings.TrimSpace(r.Title), strings.TrimSpace(r.Notes)
	seen := map[string]bool{}
	reqs := make([]Requirement, len(r.Requirements))
	for i, q := range r.Requirements {
		q.Text = strings.TrimSpace(q.Text)
		switch {
		case !plan.ValidID(q.ID):
			return bad("requirement id %q is not a valid id", q.ID)
		case seen[q.ID]:
			return bad("requirement %s is listed twice", q.ID)
		case q.Text == "":
			return bad("requirement %s has no text", q.ID)
		}
		switch q.Risk {
		case "", plan.RiskLow, plan.RiskMedium, plan.RiskHigh:
		default:
			return bad("requirement %s: risk %q", q.ID, q.Risk)
		}
		seen[q.ID] = true
		reqs[i] = q
	}
	r.Requirements = reqs
	return r, nil
}

// IDs lists the requirement IDs in request order.
func (r Request) IDs() []string {
	out := make([]string, len(r.Requirements))
	for i, q := range r.Requirements {
		out[i] = q.ID
	}
	return out
}

// Coverage is the requirement side the plan checks need.
func (r Request) Coverage() plan.Requirements {
	return plan.Requirements{PackageID: r.PackageID, Revision: r.Revision, IDs: r.IDs()}
}

// ProfileInfo is a validation profile the agent may refer to.
type ProfileInfo struct {
	ID     string   `json:"id"`
	Checks []string `json:"checks"`
	// Taken is what one validation with it took the last time, zero when that is
	// not known (B12 F88).
	Taken testresult.Taken `json:"-"`
}

// WorkerInfo is a worker the agent may assign, as the brief shows it.
type WorkerInfo struct {
	// ID is the binding a task names.
	ID string
	// Vendor is the company of its model, "" when it is not known.
	Vendor string
	// MaxRisk is the highest task risk it may take ("" is high).
	MaxRisk string
	// Sandboxed is true when what it runs stays in the workspace sandbox.
	Sandboxed bool
	// NoCommands is true when its session cannot run commands at all, only
	// read and edit files (B12 F74).
	NoCommands bool
	// Note is the owner's line on what it is good for.
	Note string
	// Supply says in one word how much of its subscription was left when it
	// was last read (quota.Supply), "" when the host does not say.
	Supply string
}

// noCommands stands in the brief where another worker's sandbox does.
const noCommands = "cannot run commands"

// ReviewerInfo is one binding that may review: the host picks among them, not
// the agent.
type ReviewerInfo struct {
	ID string
	// Vendor is the company of its model, "" when it is not known.
	Vendor string
}

// MaxWorkersPerTask bounds how many workers the agent names for one task.
const MaxWorkersPerTask = 3

// Defaults are the values the owner fixes for every plan of a project and
// the facts the agent plans against.
type Defaults struct {
	ProjectID          string
	TargetRef          string
	BaseSHA            string
	OwnerPolicyVersion string
	// WorkerBindings are the bindings tasks may run on; WorkerBinding is
	// the one a task gets when it names none.
	WorkerBindings []string
	WorkerBinding  string
	// Reviewers may review the tasks, in the owner's order.
	Reviewers []ReviewerInfo
	// Workers, when set, are the workers the agent assigns to tasks itself
	// (B23), in the order it is shown them: every task then names its workers
	// and why. WorkerBinding is what it takes when nothing speaks for another.
	// Empty: tasks get WorkerBinding, as the owner set it.
	Workers []WorkerInfo
	// AnyWorker is true when the host picks among a task's workers at its
	// start, by what is left of their subscriptions.
	AnyWorker bool
	// SupplyReadAt is when the Supply of the workers was read.
	SupplyReadAt *time.Time
	// Profiles are the registered validation profiles; ValidationProfile is
	// the one a task gets when it names none, IntegrationProfile and
	// FinalProfile check the integrated result.
	Profiles           []ProfileInfo
	ValidationProfile  string
	IntegrationProfile string
	FinalProfile       string
	Limits             plan.Limits
	IgnoreCase         bool
}

// Normalize checks the defaults and fills what follows from the rest.
func (d Defaults) Normalize() (Defaults, error) {
	bad := func(format string, a ...any) (Defaults, error) {
		return Defaults{}, fmt.Errorf("%w: %s", ErrDefaults, fmt.Sprintf(format, a...))
	}
	if d.ProjectID == "" || d.TargetRef == "" || d.BaseSHA == "" {
		return bad("project, target ref and base commit are required")
	}
	d.WorkerBindings = append([]string{}, d.WorkerBindings...)
	for _, w := range d.Workers {
		if !plan.ValidID(w.ID) {
			return bad("worker %q is not a valid id", w.ID)
		}
		if !has(d.WorkerBindings, w.ID) {
			d.WorkerBindings = append(d.WorkerBindings, w.ID)
		}
	}
	if len(d.Workers) > 0 && d.WorkerBinding == "" {
		d.WorkerBinding = d.Workers[0].ID
	}
	sort.Strings(d.WorkerBindings)
	if len(d.WorkerBindings) == 0 {
		return bad("no worker binding")
	}
	if d.WorkerBinding == "" {
		d.WorkerBinding = d.WorkerBindings[0]
	} else if !has(d.WorkerBindings, d.WorkerBinding) {
		return bad("default worker binding %q is not a worker binding", d.WorkerBinding)
	}
	d.Profiles = append([]ProfileInfo{}, d.Profiles...)
	sort.Slice(d.Profiles, func(i, j int) bool { return d.Profiles[i].ID < d.Profiles[j].ID })
	ids := map[string]bool{}
	for _, p := range d.Profiles {
		ids[p.ID] = true
	}
	if d.ValidationProfile == "" {
		if len(d.Profiles) != 1 {
			return bad("%d validation profiles and no default: set plan_defaults.validation_profile_id", len(d.Profiles))
		}
		d.ValidationProfile = d.Profiles[0].ID
	}
	if d.IntegrationProfile == "" {
		d.IntegrationProfile = d.ValidationProfile
	}
	if d.FinalProfile == "" {
		d.FinalProfile = d.IntegrationProfile
	}
	for _, id := range []string{d.ValidationProfile, d.IntegrationProfile, d.FinalProfile} {
		if !ids[id] {
			return bad("validation profile %q is not registered", id)
		}
	}
	if d.OwnerPolicyVersion == "" {
		d.OwnerPolicyVersion = "local-1"
	}
	return d, nil
}

// Prior is what an earlier attempt left: the proposal, why it was not
// accepted, and the owner's feedback on a plan shown to them.
type Prior struct {
	// Proposal is the agent's earlier plan part (or its raw answer when it
	// could not be read).
	Proposal string
	Issues   []plan.Issue
	Feedback string
}

// Progress is where a run that already works stands, for a new version of
// its plan (a plan migration, AT45): the commit that holds what the run has
// integrated so far, and each task of the plan in force with its state.
type Progress struct {
	// Tip is the commit the agent reads: the base with the run's integrated
	// results.
	Tip   string
	Tasks []TaskProgress
}

// TaskProgress is one task of the plan in force and where it stands.
type TaskProgress struct {
	ID string
	// State is "integrated", "accepted, not integrated yet", "in progress",
	// "held", "to be done again", "abandoned" or "not started".
	State string
}

// Brief is everything the planning agent is told.
type Brief struct {
	Request  Request
	Defaults Defaults
	// Files are the tracked files at the base commit (at Progress.Tip for a
	// run that already works), sorted.
	Files []string
	Prior *Prior
	// Progress is set for a new plan version of a run that already works.
	Progress *Progress
	// Guidance is the text of the project's guidance documents as the run's
	// workers get it, and GuidanceDigest the digest of that snapshot; empty
	// for a project without guidance documents.
	Guidance       string
	GuidanceDigest digest.Digest
}

// MaxFiles caps the file list of a brief.
const MaxFiles = 400

// Digest identifies the brief: the same inputs give the same digest.
func (b Brief) Digest() digest.Digest { return digest.OfBytes([]byte(RenderBrief(b))) }

// RenderBrief writes the brief. The text is deterministic.
func RenderBrief(b Brief) string {
	var w strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&w, format+"\n", a...) }
	d, r := b.Defaults, b.Request
	p("# Plan request")
	p("")
	p("You are the planning agent of a managed run. Read the repository in the current directory (read only: do not")
	p("change, create or delete anything, and do not run builds) and split the request below into tasks that coding")
	p("agents will carry out in separate work trees. The owner approves your plan before anything runs.")
	p("")
	p("## Request %s (revision %d)", r.PackageID, r.Revision)
	if r.Title != "" {
		p("Title: %s", r.Title)
	}
	p("")
	for _, q := range r.Requirements {
		risk := q.Risk
		if risk == "" {
			risk = "unstated"
		}
		p("- %s (risk %s): %s", q.ID, risk, oneLine(q.Text))
		for _, a := range q.Acceptance {
			p("  - acceptance: %s", oneLine(a))
		}
	}
	if r.Notes != "" {
		p("")
		p("Notes from the owner:")
		p("%s", r.Notes)
	}
	if len(r.Clarifications) > 0 {
		p("")
		p("Answered questions (part of the request):")
		for _, c := range r.Clarifications {
			p("- Q: %s", oneLine(c.Question))
			p("  A: %s", oneLine(c.Answer))
		}
	}
	p("")
	p("## Project")
	p("- target %s at commit %s", d.TargetRef, d.BaseSHA)
	if len(d.Workers) == 0 {
		p("- worker bindings (role.allowed_bindings): %s; default %s", strings.Join(d.WorkerBindings, ", "), d.WorkerBinding)
	} else {
		names := make([]string, len(d.Reviewers))
		for i, r := range d.Reviewers {
			names[i] = fmt.Sprintf("%s (%s)", r.ID, orUnknown(r.Vendor))
		}
		if len(names) == 1 {
			p("- reviewer: %s", names[0])
		} else {
			p("- reviewers: %s. The host picks one when a review starts, of another company than the task's worker when it can", strings.Join(names, ", "))
		}
	}
	for _, pr := range d.Profiles {
		if pr.Taken.Time <= 0 {
			p("- validation profile %s, checks: %s", pr.ID, strings.Join(pr.Checks, ", "))
			continue
		}
		p("- validation profile %s, checks: %s; running them once took %s the last time", pr.ID, strings.Join(pr.Checks, ", "), took(pr.Taken.Time))
		for _, s := range pr.Taken.Slow {
			in := ""
			if s.File != "" {
				in = " in " + fact.CutLine(s.File, 160)
			}
			p("  - slow test: %s%s, %s", fact.CutLine(s.ID, 160), in, took(s.Took()))
		}
	}
	p("- default validation profile: %s", d.ValidationProfile)
	lim := d.Limits.WithDefaults()
	p("- at most %d tasks, %d running side by side", lim.MaxTasks, lim.MaxParallelWorkers)
	if d.IgnoreCase {
		p("- paths are compared without case")
	}
	if len(d.Workers) > 0 {
		p("")
		p("## Workers")
		p("You decide which of these does each task. One line each: the worker id, the company of its model, the highest")
		p("task risk it may take, whether what it runs stays in a sandbox, and what the owner says it is good for.")
		if slices.ContainsFunc(d.Workers, func(w WorkerInfo) bool { return w.NoCommands }) {
			p("One that %s only reads and edits files: no test, no build, no program, so it can neither try its work", noCommands)
			p("out nor measure or look at anything. The validation profile checks its work only after it is done. Do not name it for")
			p("a task that has to run something to find out what to change, or whose goal or criteria ask for more to be run than the")
			p("validation profile runs.")
		}
		if d.AnyWorker {
			at := "never read yet"
			if d.SupplyReadAt != nil {
				at = "read at " + d.SupplyReadAt.UTC().Format("2006-01-02 15:04 UTC")
			}
			p("Last comes how much of its subscription is left (%s): plenty, normal, low or unknown. The host picks among the", at)
			p("workers a task names when the task starts, by what is left then: name every worker that is good enough for it.")
		}
		for _, w := range d.Workers {
			risk, box, note := w.MaxRisk, "no sandbox", oneLine(w.Note)
			if risk == "" {
				risk = plan.RiskHigh
			}
			switch {
			case w.NoCommands:
				box = noCommands
			case w.Sandboxed:
				box = "sandbox"
			}
			if note == "" {
				note = "(no note)"
			}
			line := fmt.Sprintf("- %s | %s | up to %s risk | %s | %s", w.ID, orUnknown(w.Vendor), risk, box, note)
			if d.AnyWorker {
				supply := w.Supply
				if supply == "" {
					supply = quota.SupplyUnknown
				}
				line += " | " + supply
			}
			p("%s", line)
		}
	}
	if b.Guidance != "" {
		p("")
		p("## Project guidance")
		p("The guidance documents of this project, as the workers of the run get them (digest `%s`). Plan tasks that can", b.GuidanceDigest)
		p("be done within them; if the request cannot be met without going against them, ask instead of planning around them.")
		p("")
		p("%s", strings.TrimRight(b.Guidance, "\n"))
	}
	if g := b.Progress; g != nil {
		p("")
		p("## The run already works")
		p("This request asks for a new version of the plan of a run that has started: the earlier proposal below is the")
		p("plan as it is now. The directory you read is at commit %s: the base with what the run has integrated so far.", g.Tip)
		p("Where each task of the plan stands:")
		for _, t := range g.Tasks {
			p("- %s: %s", t.ID, t.State)
		}
		p("Rules for the new version (the owner approves it with a preview of what it changes):")
		p("- A task you keep exactly as it is (every field) keeps its work. A task whose entry changes is done again from")
		p("  the run's current state, and a task you leave out is removed: its integrated result leaves the run.")
		p("- New tasks start from the integrated results. Give them new ids.")
		p("- Change only tasks, artifacts and limits. Keep \"resources\" as they are: name only resources the plan has.")
	}
	p("")
	if b.Progress != nil {
		p("## Files at commit %s", b.Progress.Tip)
	} else {
		p("## Files at the base commit")
	}
	files := b.Files
	if len(files) > MaxFiles {
		files = files[:MaxFiles]
	}
	for _, f := range files {
		p("- %s", f)
	}
	if n := len(b.Files) - len(files); n > 0 {
		p("- (%d more files not listed)", n)
	}
	if b.Prior != nil {
		p("")
		p("## Earlier proposal")
		if b.Prior.Proposal != "" {
			p("```json")
			p("%s", b.Prior.Proposal)
			p("```")
		}
		if len(b.Prior.Issues) > 0 {
			p("The plan check refused it. Fix every item:")
			for _, is := range b.Prior.Issues {
				p("- %s at %s: %s", is.Code, is.Where, oneLine(is.Msg))
			}
		}
		if b.Prior.Feedback != "" {
			p("The owner asks for these changes:")
			p("%s", b.Prior.Feedback)
		}
	}
	p("")
	p("## Rules")
	p("- A task has one result that can be checked. Do not split by file or function count; a small request is one task.")
	p("- Every requirement id is in the requirement_ids of at least one task.")
	p("- write_scope lists every path the task may change: repository-relative, '/' separators, globs ** and * allowed,")
	p("  no absolute paths and no '..'. Tasks that can run side by side must not have overlapping write_scope; make")
	p("  one depend on the other, or name a shared path in resources and list it in exclusive_resources of both.")
	p("- depends_on kinds: contract (needs an artifact the other task produces; name it in artifact), code (needs the")
	p("  other task's result integrated and checked), order (only after the other).")
	p("- Every completion criterion has verify: {\"kind\":\"auto\",\"check\":\"<check id of the task's validation profile>\"}")
	p("  or {\"kind\":\"manual\"}.")
	p("- A validation runs all checks of its profile again for every candidate, every repair and every merge, and workers run")
	p("  the tests while they work: a slow test costs its time dozens of times in a run, and in every later run. When a goal")
	p("  asks for a test with a large input, many repetitions or a wait, have it put into a test file of its own, which most")
	p("  test tools run side by side with the others, and let the task's write_scope allow that file: with one test file in")
	p("  the scope all slow tests end up in it, one after the other. Add no task to make the checks faster unless asked.")
	p("- Task ids are T01, T02, ...; criterion ids are <task>-C1, ...; ids use letters, digits, '.', '_' and '-'.")
	if len(d.Workers) == 0 {
		p("- Leave role.allowed_bindings and validation_profile_id out to get the defaults. Do not write any other plan")
		p("  field than the ones in the format below: the owner's settings fill the rest.")
	} else {
		reviewer := "the reviewer"
		if len(d.Reviewers) > 1 {
			reviewer = "one of the reviewers"
		}
		p("- Every task names its workers in role. allowed_bindings: one to %d worker ids of the list above that can do this", MaxWorkersPerTask)
		p("  task, best first; when more than one company's worker can, name more than one company. fit: \"any\" when each of")
		p("  them is good enough, \"ordered\" when the first is clearly better. reason: one sentence on why, from the task")
		p("  itself. How much is left of a subscription is not a reason: it changes before the task starts.")
		p("- Choose by the notes; a worker's name says nothing about what it can do. When no note speaks for another, take")
		p("  %s. Set a task's risk by the task, not by the worker you want: a worker takes no task", d.WorkerBinding)
		if d.AnyWorker {
			p("  above its risk. When a task's review.policy is \"different_provider\", at least one of its workers must be of")
			p("  another company than %s: only those get the task.", reviewer)
		} else {
			p("  above its risk. When a task's review.policy is \"different_provider\", its first worker must be of another")
			p("  company than %s.", reviewer)
		}
		p("- Leave validation_profile_id out to get the default. Do not write any other plan field than the ones in the")
		p("  format below: the owner's settings fill the rest.")
	}
	p("- If the request cannot be planned without an answer from the owner, ask instead of guessing.")
	p("- What you settle yourself instead goes into owner_decisions, as well as into the goal of its task: a side taken between")
	p("  two things that cannot both be kept (requirements, the documents they name, the tests and behaviour there are now), and")
	p("  what the request leaves open where another choice would show in the result. One sentence each, in the language of the")
	p("  request: what it is about, what you chose and in which task. The owner reads them before approving the plan; [] when")
	p("  there are none. How the work is split and who does it does not belong there.")
	p("")
	p("## Answer format")
	p("End your answer with one JSON object and nothing after it. Either the plan:")
	p("```json")
	p(`{"plan": {"tasks": [{"id": "T01", "requirement_ids": ["REQ-01"], "goal": "...",`)
	p(` "completion_criteria": [{"id": "T01-C1", "text": "...", "verify": {"kind": "auto", "check": "<check id>"}}],`)
	p(` "depends_on": [{"task": "T00", "kind": "code"}], "write_scope": ["src/**"], "risk": "low",`)
	if len(d.Workers) > 0 {
		p(` "role": {"allowed_bindings": ["<worker id>"], "fit": "any", "reason": "..."},`)
	}
	p(` "limits": {"repair_rounds": 2, "agent_minutes": 30}}],`)
	p(` "resources": {"<name>": {"paths": ["..."]}},`)
	p(` "artifacts": [{"id": "A1", "kind": "interface", "producer": "T01", "paths": ["..."]}],`)
	p(` "owner_decisions": ["..."]}}`)
	p("```")
	p("or your questions:")
	p("```json")
	p(`{"questions": ["..."]}`)
	p("```")
	return w.String()
}

// CheckWorkers lists what the agent still owes on the workers it assigned:
// things the owner's approval does not depend on, so they are not errors of
// the plan. Tasks in settled are kept from the plan in force and not asked
// about. Nothing is owed when the agent assigns no workers.
func CheckWorkers(p *plan.Plan, d Defaults, settled map[string]bool) []plan.Issue {
	out := []plan.Issue{}
	if len(d.Workers) == 0 {
		return out
	}
	for _, t := range p.Tasks {
		if settled[t.ID] {
			continue
		}
		owe := func(format string, a ...any) {
			out = append(out, plan.Issue{Code: plan.CodeProvider, Severity: "error", Where: "task " + t.ID, Msg: fmt.Sprintf(format, a...)})
		}
		seen := map[string]bool{}
		for _, b := range t.Role.AllowedBindings {
			if seen[b] {
				owe("worker %q is named twice", b)
			}
			seen[b] = true
		}
		if n := len(t.Role.AllowedBindings); n > MaxWorkersPerTask {
			owe("%d workers are named, at most %d", n, MaxWorkersPerTask)
		}
		if len(t.Role.AllowedBindings) > 1 && t.Role.Fit == "" {
			owe("role.fit is missing: %q when each worker is good enough, %q when the first is clearly better", plan.FitAny, plan.FitOrdered)
		}
		if strings.TrimSpace(t.Role.Reason) == "" {
			owe("role.reason is missing: one sentence on why these workers")
		}
	}
	return out
}

func took(d time.Duration) string { return fmt.Sprintf("%.1f s", d.Seconds()) }

func orUnknown(vendor string) string {
	if vendor == "" {
		return "company unknown"
	}
	return vendor
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// Proposal is the agent's answer: the plan part or questions.
type Proposal struct {
	Plan      json.RawMessage
	Questions []string
}

// maxScan bounds how much of the answer's end is searched.
const maxScan = 1 << 20

// ParseProposal finds the last JSON object in text that has a "plan" object
// or a non-empty "questions" list.
func ParseProposal(text string) (Proposal, bool) {
	if len(text) > maxScan {
		text = text[len(text)-maxScan:]
	}
	var last *Proposal
	for i := strings.IndexByte(text, '{'); i >= 0; {
		dec := json.NewDecoder(strings.NewReader(text[i:]))
		var raw json.RawMessage
		if dec.Decode(&raw) == nil {
			if pr, ok := asProposal(raw); ok {
				last = &pr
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
		return Proposal{}, false
	}
	return *last, true
}

func asProposal(raw json.RawMessage) (Proposal, bool) {
	var probe struct {
		Plan      json.RawMessage `json:"plan"`
		Questions []string        `json:"questions"`
	}
	if json.Unmarshal(raw, &probe) != nil {
		return Proposal{}, false
	}
	var qs []string
	for _, q := range probe.Questions {
		if q = strings.TrimSpace(q); q != "" {
			qs = append(qs, q)
		}
	}
	isPlan := len(probe.Plan) > 0 && probe.Plan[0] == '{'
	if !isPlan && len(qs) == 0 {
		return Proposal{}, false
	}
	pr := Proposal{Questions: qs}
	if isPlan {
		pr.Plan = probe.Plan
	}
	return pr, true
}

// part is what the agent writes of a plan (CL-72).
type part struct {
	Tasks     []plan.Task              `json:"tasks"`
	Resources map[string]plan.Resource `json:"resources,omitempty"`
	Artifacts []plan.Artifact          `json:"artifacts,omitempty"`
	// OwnerDecisions is as in plan.Plan.
	OwnerDecisions decisions `json:"owner_decisions,omitempty"`
}

// Assemble builds the schema v2 plan from the agent's part, the request and
// the owner's defaults. Fields outside the agent's part are an error (the
// agent may not set them); empty task defaults are filled.
func Assemble(agent json.RawMessage, r Request, d Defaults) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(agent))
	dec.DisallowUnknownFields()
	var pt part
	if err := dec.Decode(&pt); err != nil {
		msg := err.Error()
		if f, ok := strings.CutPrefix(msg, "json: unknown field "); ok {
			return nil, &plan.ParseError{Field: strings.Trim(f, `"`), Msg: "the planning agent may not set this field"}
		}
		return nil, &plan.ParseError{Msg: msg}
	}
	if len(pt.Tasks) == 0 {
		return nil, &plan.ParseError{Field: "tasks", Msg: "no tasks"}
	}
	for i := range pt.Tasks {
		t := &pt.Tasks[i]
		if len(t.Role.AllowedBindings) == 0 && len(d.Workers) == 0 {
			// With workers to assign a task left without one stays so: the
			// plan check says it, a silent default would not.
			t.Role.AllowedBindings = []string{d.WorkerBinding}
		}
		if t.Role.Worker == "" {
			t.Role.Worker = "implementer"
		}
		if t.ValidationProfileID == "" {
			t.ValidationProfileID = d.ValidationProfile
		}
		if t.Review.Policy == "" {
			t.Review.Policy = plan.ReviewIndependentSession
		}
	}
	bindings := append([]string{}, d.WorkerBindings...)
	for _, r := range d.Reviewers {
		if !has(bindings, r.ID) {
			bindings = append(bindings, r.ID)
		}
	}
	p := plan.Plan{
		SchemaVersion: plan.SchemaVersion,
		ProjectID:     d.ProjectID,
		Request:       plan.Request{PackageID: r.PackageID, Revision: r.Revision},
		Policy:        plan.Policy{OwnerPolicyVersion: d.OwnerPolicyVersion},
		Base:          plan.Base{TargetRef: d.TargetRef, ExpectedTargetSHA: d.BaseSHA},
		Providers:     plan.Providers{AllowedBindings: bindings},
		Limits:        d.Limits,
		Integration: plan.Integration{Queue: "serial", IntegrationProfileID: d.IntegrationProfile,
			FinalProfileID: d.FinalProfile, FinalWorkspaceClass: plan.WorkspaceClean},
		Apply:     plan.Apply{Mode: plan.ApplyAuto},
		Resources: pt.Resources,
		Artifacts: pt.Artifacts,
		Tasks:     pt.Tasks,

		OwnerDecisions: decisionsOf(pt.OwnerDecisions),
	}
	return json.Marshal(p)
}

// Bounds of what a plan tells the owner of what it settled.
const (
	maxDecisions    = 20
	maxDecisionText = 1000
)

// decisions reads what the agent wrote as owner_decisions: nothing acts on
// them, so one that is not a list of sentences is no reason to run the agent
// again. A sentence alone is a list of one, anything else its JSON.
type decisions []string

func (d *decisions) UnmarshalJSON(raw []byte) error {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		items = []json.RawMessage{raw}
	}
	*d = nil
	for _, it := range items {
		var s string
		if json.Unmarshal(it, &s) != nil {
			s = string(it)
		}
		*d = append(*d, s)
	}
	return nil
}

// decisionsOf are the agent's owner_decisions, one line each, without empty
// and repeated ones.
func decisionsOf(said []string) []string {
	var out []string
	for _, s := range said {
		s = oneLine(s)
		if r := []rune(s); len(r) > maxDecisionText {
			s = string(r[:maxDecisionText]) + "…"
		}
		if s != "" && !has(out, s) && len(out) < maxDecisions {
			out = append(out, s)
		}
	}
	return out
}

// Part returns the agent's part of a full plan, indented, for the brief of
// a later attempt (the agent sees what it may change, not the owner's
// values).
func Part(full []byte) (string, error) {
	p, err := plan.Parse(full)
	if err != nil {
		return "", err
	}
	out, err := json.MarshalIndent(part{Tasks: p.Tasks, Resources: p.Resources, Artifacts: p.Artifacts, OwnerDecisions: p.OwnerDecisions}, "", " ")
	return string(out), err
}

func has(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
