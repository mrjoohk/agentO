// Package finalpkg builds the final approval package: the exact integration
// tip the owner approves, the evidence behind it and a risk summary with a
// fixed set of items in a fixed order (draft 16, REQ-038). Its digest is
// the approval target of approve_apply.
package finalpkg

import (
	"fmt"
	"sort"
	"strings"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
)

// Schema identifies the package format.
const Schema = "managed-run/final-package/v1"

// ItemRef is one integrated item.
type ItemRef struct {
	TaskID   string `json:"task_id"`
	Commit   string `json:"commit"`
	Snapshot string `json:"snapshot"`
	PatchID  string `json:"patch_id,omitempty"`
}

// Evidence ties a task to its validation and review.
type Evidence struct {
	TaskID       string `json:"task_id"`
	ValidationID string `json:"validation_id"`
	ReviewID     string `json:"review_id"`
}

// TaskEvidence is the per-task input of the risk summary.
type TaskEvidence struct {
	TaskID       string
	ValidationID string
	ReviewID     string
	// ReviewIndependence is independent_session or different_provider, then
	// who worked and who reviewed.
	ReviewIndependence string
	ProtectedChanges   []string
	SkipMarkers        []string
	ScopeExtensions    []string
	UnresolvedDisputes []string
	Flaky              []string
	Preexisting        []string
	ManualCriteria     []string
	ReusedValidations  []string
	// OwnerDecisions are what the worker said the owner has to decide, and
	// OpenIssues what else it said it left open, in its order.
	OwnerDecisions []string
	OpenIssues     []string
	// Decided is what of it the owner decided while the run went on: "<what
	// the worker wrote> → <the owner's answer>".
	Decided []string
	// OutsideFindings are defects the task's reviews found in what another
	// task made: "<path>:<line> (<task>) [<severity>] <claim>".
	OutsideFindings []string
	// ReviewNotes are the findings the review that let the change through made
	// of it all the same: "<path>:<line> [<severity>] <claim>".
	ReviewNotes []string
}

// Input is everything the package is built from.
type Input struct {
	RunID      string
	PlanDigest digest.Digest
	// GuidanceDigest is the guidance snapshot the run's work was done under
	// (D18); empty for a project without guidance documents.
	GuidanceDigest    digest.Digest
	TargetRef         string
	ExpectedTargetSHA string
	Mode              string
	Base              string
	Tip               string
	Tree              string
	ManifestVersion   int
	Items             []ItemRef
	Tasks             []TaskEvidence
	FinalValidationID string
	BaselineTests     int
	FinalTests        int
	// SlowerChecks say by how much the run made the final validation slower,
	// then which slow tests it added or slowed down; empty when it did not.
	SlowerChecks []string
	Unmanaged    []string
	// Abandoned: "<task> (<requirement IDs>): <reason>".
	Abandoned []string
}

// Risk is the risk summary. Every list is present (empty means "none").
type Risk struct {
	ProtectedPathChanges []string `json:"protected_path_changes"`
	TestCountChanges     []string `json:"test_count_changes"`
	SkipMarkers          []string `json:"skip_markers"`
	UnresolvedDisputes   []string `json:"unresolved_disputes"`
	Flaky                []string `json:"flaky"`
	Preexisting          []string `json:"preexisting_failures"`
	ManualCriteria       []string `json:"manual_criteria"`
	ScopeExtensions      []string `json:"scope_extensions"`
	UnmanagedActivity    []string `json:"unmanaged_activity"`
	ReusedValidations    []string `json:"reused_validations"`
	ReviewIndependence   []string `json:"review_independence"`
	// Abandoned lists tasks the owner gave up (or that depended on one),
	// with their requirement IDs: what this package does not deliver.
	Abandoned []string `json:"abandoned_tasks"`
	// OwnerDecisions, Decided, OpenIssues, OutsideFindings, ReviewNotes and
	// SlowerChecks came later (B12 F80, F86, F69, F70, F77, F88). Without any they are left
	// out, so that a package without them, and every one built before, has the digest it had.
	OwnerDecisions  []string `json:"owner_decisions,omitempty"`
	Decided         []string `json:"decided,omitempty"`
	OpenIssues      []string `json:"open_issues,omitempty"`
	OutsideFindings []string `json:"outside_findings,omitempty"`
	ReviewNotes     []string `json:"review_notes,omitempty"`
	SlowerChecks    []string `json:"slower_checks,omitempty"`
}

// Package is the approval target.
type Package struct {
	Schema     string        `json:"schema"`
	RunID      string        `json:"run_id"`
	PlanDigest digest.Digest `json:"plan_digest"`
	// GuidanceDigest names the guidance snapshot every item of the package
	// was made under: a run does not mix guidance versions (D18), and a
	// re-pin starts the work over and builds the package again. It is left
	// out for a run without guidance, so such a package has the digest it
	// had before this field existed.
	GuidanceDigest    digest.Digest `json:"guidance_digest,omitempty"`
	TargetRef         string        `json:"target_ref"`
	ExpectedTargetSHA string        `json:"expected_target_sha"`
	Mode              string        `json:"mode"`
	Base              string        `json:"base"`
	Tip               string        `json:"tip"`
	Tree              string        `json:"tree"`
	ManifestVersion   int           `json:"manifest_version"`
	Items             []ItemRef     `json:"items"`
	Evidence          []Evidence    `json:"evidence"`
	FinalValidationID string        `json:"final_validation_id"`
	Risk              Risk          `json:"risk"`
	Digest            digest.Digest `json:"digest,omitempty"`
}

func prefixed(task string, xs []string) []string {
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		out = append(out, task+": "+x)
	}
	return out
}

func sortedOrEmpty(xs []string) []string {
	out := append([]string{}, xs...)
	sort.Strings(out)
	return out
}

// Build assembles the package and its digest. The digest covers every field
// except Digest itself.
func Build(in Input) (Package, error) {
	p := Package{Schema: Schema, RunID: in.RunID, PlanDigest: in.PlanDigest, GuidanceDigest: in.GuidanceDigest, TargetRef: in.TargetRef,
		ExpectedTargetSHA: in.ExpectedTargetSHA, Mode: in.Mode, Base: in.Base, Tip: in.Tip, Tree: in.Tree,
		ManifestVersion: in.ManifestVersion, Items: append([]ItemRef{}, in.Items...), Evidence: []Evidence{},
		FinalValidationID: in.FinalValidationID}
	var r Risk
	for _, t := range in.Tasks {
		p.Evidence = append(p.Evidence, Evidence{TaskID: t.TaskID, ValidationID: t.ValidationID, ReviewID: t.ReviewID})
		r.ProtectedPathChanges = append(r.ProtectedPathChanges, prefixed(t.TaskID, t.ProtectedChanges)...)
		r.SkipMarkers = append(r.SkipMarkers, prefixed(t.TaskID, t.SkipMarkers)...)
		r.UnresolvedDisputes = append(r.UnresolvedDisputes, prefixed(t.TaskID, t.UnresolvedDisputes)...)
		r.Flaky = append(r.Flaky, prefixed(t.TaskID, t.Flaky)...)
		r.Preexisting = append(r.Preexisting, prefixed(t.TaskID, t.Preexisting)...)
		r.ManualCriteria = append(r.ManualCriteria, prefixed(t.TaskID, t.ManualCriteria)...)
		r.ScopeExtensions = append(r.ScopeExtensions, prefixed(t.TaskID, t.ScopeExtensions)...)
		r.ReusedValidations = append(r.ReusedValidations, prefixed(t.TaskID, t.ReusedValidations)...)
		r.OwnerDecisions = append(r.OwnerDecisions, prefixed(t.TaskID, t.OwnerDecisions)...)
		r.Decided = append(r.Decided, prefixed(t.TaskID, t.Decided)...)
		r.OpenIssues = append(r.OpenIssues, prefixed(t.TaskID, t.OpenIssues)...)
		r.OutsideFindings = append(r.OutsideFindings, prefixed(t.TaskID, t.OutsideFindings)...)
		r.ReviewNotes = append(r.ReviewNotes, prefixed(t.TaskID, t.ReviewNotes)...)
		if t.ReviewIndependence != "" {
			r.ReviewIndependence = append(r.ReviewIndependence, t.TaskID+": "+t.ReviewIndependence)
		}
	}
	if in.FinalTests != in.BaselineTests {
		r.TestCountChanges = append(r.TestCountChanges, fmt.Sprintf("executed tests %d -> %d", in.BaselineTests, in.FinalTests))
	}
	r.SlowerChecks = append(r.SlowerChecks, in.SlowerChecks...)
	r.UnmanagedActivity = append(r.UnmanagedActivity, in.Unmanaged...)
	r.Abandoned = append(r.Abandoned, in.Abandoned...)
	r.ProtectedPathChanges = sortedOrEmpty(r.ProtectedPathChanges)
	r.TestCountChanges = sortedOrEmpty(r.TestCountChanges)
	r.SkipMarkers = sortedOrEmpty(r.SkipMarkers)
	r.UnresolvedDisputes = sortedOrEmpty(r.UnresolvedDisputes)
	r.Flaky = sortedOrEmpty(r.Flaky)
	r.Preexisting = sortedOrEmpty(r.Preexisting)
	r.ManualCriteria = sortedOrEmpty(r.ManualCriteria)
	r.ScopeExtensions = sortedOrEmpty(r.ScopeExtensions)
	r.UnmanagedActivity = sortedOrEmpty(r.UnmanagedActivity)
	r.ReusedValidations = sortedOrEmpty(r.ReusedValidations)
	r.ReviewIndependence = sortedOrEmpty(r.ReviewIndependence)
	r.Abandoned = sortedOrEmpty(r.Abandoned)
	sort.Strings(r.OwnerDecisions)
	sort.Strings(r.Decided)
	sort.Strings(r.OpenIssues)
	sort.Strings(r.OutsideFindings)
	sort.Strings(r.ReviewNotes)
	p.Risk = r
	sort.Slice(p.Evidence, func(i, j int) bool { return p.Evidence[i].TaskID < p.Evidence[j].TaskID })
	d, err := digest.Of(p)
	if err != nil {
		return p, err
	}
	p.Digest = d
	return p, nil
}

// Verify recomputes the digest and reports whether it matches.
func Verify(p Package) bool {
	want := p.Digest
	p.Digest = ""
	got, err := digest.Of(p)
	return err == nil && got == want
}

// Render writes the package as text for the approval screen and CLI. Empty
// risk items read "없음" so that "nothing to report" is explicit.
func Render(p Package) string {
	var b strings.Builder
	fmt.Fprintf(&b, "최종 승인 패키지 %s\n", p.Digest.Short())
	fmt.Fprintf(&b, "Run %s · 대상 %s · 예상 기준 %s · 적용 모드 %s\n", p.RunID, p.TargetRef, short(p.ExpectedTargetSHA), p.Mode)
	fmt.Fprintf(&b, "최종 commit %s (tree %s, 매니페스트 v%d)\n", short(p.Tip), short(p.Tree), p.ManifestVersion)
	if p.GuidanceDigest != "" {
		fmt.Fprintf(&b, "지침 스냅숏 %s\n\n", p.GuidanceDigest.Short())
	} else {
		b.WriteString("지침 스냅숏 없음\n\n")
	}
	b.WriteString("통합 항목\n")
	for _, it := range p.Items {
		fmt.Fprintf(&b, "- %s → %s\n", it.TaskID, short(it.Commit))
	}
	b.WriteString("\n위험 요약\n")
	sections := []struct {
		title string
		items []string
	}{
		{"소유자가 정할 것(작업자가 적음, 적용하면 지금 상태 그대로 받아들임)", p.Risk.OwnerDecisions},
		{"소유자가 도중에 정한 것", p.Risk.Decided},
		{"작업자가 남긴 문제(확인하지 못한 것 포함)", p.Risk.OpenIssues},
		{"다른 태스크의 결함(리뷰가 찾음)", p.Risk.OutsideFindings},
		{"승인한 리뷰의 가벼운 지적(고치지 않음)", p.Risk.ReviewNotes},
		{"느려진 검증(후보마다, 통합할 때마다, 다음 Run에서도 되풀이됨)", p.Risk.SlowerChecks},
		{"보호 경로 변경", p.Risk.ProtectedPathChanges},
		{"시험 수 변화", p.Risk.TestCountChanges},
		{"skip 표식", p.Risk.SkipMarkers},
		{"미해결 이의", p.Risk.UnresolvedDisputes},
		{"불안정 시험", p.Risk.Flaky},
		{"기존 실패(기준선)", p.Risk.Preexisting},
		{"수동 확인 항목", p.Risk.ManualCriteria},
		{"범위 확장", p.Risk.ScopeExtensions},
		{"비관리 활동", p.Risk.UnmanagedActivity},
		{"재사용한 검증", p.Risk.ReusedValidations},
		{"리뷰 독립성", p.Risk.ReviewIndependence},
		{"포기한 태스크(미전달 요구)", p.Risk.Abandoned},
	}
	for _, s := range sections {
		if len(s.items) == 0 {
			fmt.Fprintf(&b, "- %s: 없음\n", s.title)
			continue
		}
		fmt.Fprintf(&b, "- %s:\n", s.title)
		for _, it := range s.items {
			fmt.Fprintf(&b, "  - %s\n", it)
		}
	}
	return b.String()
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}
