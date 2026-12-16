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
	"sort"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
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
}

// Defaults are the values the owner fixes for every plan of a project and
// the facts the agent plans against.
type Defaults struct {
	ProjectID          string
	TargetRef          string
	BaseSHA            string
	OwnerPolicyVersion string
	// WorkerBindings are the bindings tasks may run on; WorkerBinding is
	// the one a task gets when it names none.
	WorkerBindings  []string
	WorkerBinding   string
	ReviewerBinding string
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
	p("- worker bindings (role.allowed_bindings): %s; default %s", strings.Join(d.WorkerBindings, ", "), d.WorkerBinding)
	for _, pr := range d.Profiles {
		p("- validation profile %s, checks: %s", pr.ID, strings.Join(pr.Checks, ", "))
	}
	p("- default validation profile: %s", d.ValidationProfile)
	lim := d.Limits.WithDefaults()
	p("- at most %d tasks, %d running side by side", lim.MaxTasks, lim.MaxParallelWorkers)
	if d.IgnoreCase {
		p("- paths are compared without case")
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
	p("- Task ids are T01, T02, ...; criterion ids are <task>-C1, ...; ids use letters, digits, '.', '_' and '-'.")
	p("- Leave role.allowed_bindings and validation_profile_id out to get the defaults. Do not write any other plan")
	p("  field than the ones in the format below: the owner's settings fill the rest.")
	p("- If the request cannot be planned without an answer from the owner, ask instead of guessing.")
	p("")
	p("## Answer format")
	p("End your answer with one JSON object and nothing after it. Either the plan:")
	p("```json")
	p(`{"plan": {"tasks": [{"id": "T01", "requirement_ids": ["REQ-01"], "goal": "...",`)
	p(` "completion_criteria": [{"id": "T01-C1", "text": "...", "verify": {"kind": "auto", "check": "<check id>"}}],`)
	p(` "depends_on": [{"task": "T00", "kind": "code"}], "write_scope": ["src/**"], "risk": "low",`)
	p(` "limits": {"repair_rounds": 2, "agent_minutes": 30}}],`)
	p(` "resources": {"<name>": {"paths": ["..."]}},`)
	p(` "artifacts": [{"id": "A1", "kind": "interface", "producer": "T01", "paths": ["..."]}]}}`)
	p("```")
	p("or your questions:")
	p("```json")
	p(`{"questions": ["..."]}`)
	p("```")
	return w.String()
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
		if len(t.Role.AllowedBindings) == 0 {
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
	if d.ReviewerBinding != "" && !has(bindings, d.ReviewerBinding) {
		bindings = append(bindings, d.ReviewerBinding)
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
	}
	return json.Marshal(p)
}

// Part returns the agent's part of a full plan, indented, for the brief of
// a later attempt (the agent sees what it may change, not the owner's
// values).
func Part(full []byte) (string, error) {
	p, err := plan.Parse(full)
	if err != nil {
		return "", err
	}
	out, err := json.MarshalIndent(part{Tasks: p.Tasks, Resources: p.Resources, Artifacts: p.Artifacts}, "", " ")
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
