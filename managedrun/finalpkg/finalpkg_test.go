package finalpkg

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
)

func input() Input {
	return Input{
		RunID: "r1", PlanDigest: "sha256:p", TargetRef: "refs/heads/main", ExpectedTargetSHA: "base0", Mode: "A1",
		Base: "base0", Tip: "tip1", Tree: "tree1", ManifestVersion: 2,
		Items: []ItemRef{{TaskID: "T01", Commit: "c1", Snapshot: "s1"}, {TaskID: "T02", Commit: "c2", Snapshot: "s2"}},
		Tasks: []TaskEvidence{
			{TaskID: "T02", ValidationID: "v2", ReviewID: "rv2", ReviewIndependence: "independent_session",
				UnresolvedDisputes: []string{"F1: naming"}, ManualCriteria: []string{"T02-C2"}, Flaky: []string{"c::x"}},
			{TaskID: "T01", ValidationID: "v1", ReviewID: "rv1", ReviewIndependence: "different_provider",
				ProtectedChanges: []string{"scripts/check.sh (allowed)"}, SkipMarkers: []string{"a_test.go: t.Skip"},
				Preexisting: []string{"c::old"}, ScopeExtensions: []string{"docs/a.md"}, ReusedValidations: []string{"v1 <- v0"}},
		},
		BaselineTests: 10, FinalTests: 12,
		Unmanaged: []string{"session s-9 started outside the run"},
		Abandoned: []string{"T09 (REQ-09): abandoned"},
	}
}

func TestBuildDeterministic(t *testing.T) {
	a, err := Build(input())
	if err != nil {
		t.Fatal(err)
	}
	in := input()
	in.Tasks[0], in.Tasks[1] = in.Tasks[1], in.Tasks[0]
	b, _ := Build(in)
	if a.Digest != b.Digest || !a.Digest.Valid() {
		t.Fatalf("digest depends on task order: %s %s", a.Digest, b.Digest)
	}
	if !Verify(a) {
		t.Fatal("verify")
	}
	a.Tip = "other"
	if Verify(a) {
		t.Fatal("tampered package verified")
	}
	r := b.Risk
	checks := map[string][]string{
		"protected": r.ProtectedPathChanges, "count": r.TestCountChanges, "skip": r.SkipMarkers, "dispute": r.UnresolvedDisputes,
		"flaky": r.Flaky, "pre": r.Preexisting, "manual": r.ManualCriteria, "scope": r.ScopeExtensions,
		"unmanaged": r.UnmanagedActivity, "reused": r.ReusedValidations, "abandoned": r.Abandoned,
	}
	for name, xs := range checks {
		if len(xs) != 1 {
			t.Errorf("%s: %v", name, xs)
		}
	}
	if len(r.ReviewIndependence) != 2 {
		t.Fatal("independence per task")
	}
}

// The guidance snapshot the work was done under is part of what the owner
// approves: another snapshot is another package. A run without guidance
// keeps the package it had before the field existed.
func TestGuidanceDigestIsPartOfThePackage(t *testing.T) {
	plain, _ := Build(input())
	in := input()
	in.GuidanceDigest = digest.Digest("sha256:" + strings.Repeat("ab", 32))
	a, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	in.GuidanceDigest = digest.Digest("sha256:" + strings.Repeat("cd", 32))
	b, _ := Build(in)
	if a.Digest == plain.Digest || a.Digest == b.Digest || !Verify(a) || !Verify(b) {
		t.Fatalf("digests: none %s, a %s, b %s", plain.Digest, a.Digest, b.Digest)
	}
	tampered := a
	tampered.GuidanceDigest = b.GuidanceDigest
	if Verify(tampered) {
		t.Fatal("a package with another guidance digest verified")
	}
	raw, _ := json.Marshal(a)
	rawPlain, _ := json.Marshal(plain)
	if !strings.Contains(string(raw), `"guidance_digest":"sha256:abab`) || strings.Contains(string(rawPlain), "guidance_digest") {
		t.Fatalf("with: %s\nwithout: %s", raw, rawPlain)
	}
	if txt := Render(a); !strings.Contains(txt, "지침 스냅숏 abababababab\n") {
		t.Fatalf("render:\n%s", txt)
	}
	if txt := Render(plain); !strings.Contains(txt, "지침 스냅숏 없음\n") {
		t.Fatalf("render:\n%s", txt)
	}
}

func TestRenderShowsNone(t *testing.T) {
	p, _ := Build(Input{RunID: "r1", Tip: "t", Items: []ItemRef{{TaskID: "T01", Commit: "c"}}})
	txt := Render(p)
	if strings.Count(txt, ": 없음") != 18 {
		t.Fatalf("every empty risk item must read 없음:\n%s", txt)
	}
	b, _ := json.Marshal(p.Risk)
	if strings.Contains(string(b), "null") {
		t.Fatalf("empty lists must be [] not null: %s", b)
	}
}

// What a worker left open, what a review found in another task's file and what
// it left in the task's own are part of what the owner approves (B12 F69, F70,
// F77). A package without any is the
// one it was before the fields existed, so an earlier one still verifies.
func TestOpenIssuesAndOutsideFindings(t *testing.T) {
	plain, _ := Build(input())
	raw, _ := json.Marshal(plain)
	if strings.Contains(string(raw), "open_issues") || strings.Contains(string(raw), "outside_findings") || strings.Contains(string(raw), "review_notes") || strings.Contains(string(raw), "owner_decisions") || strings.Contains(string(raw), "slower_checks") {
		t.Fatalf("empty lists are in the package: %s", raw)
	}
	in := input()
	in.Tasks[0].OpenIssues = []string{"the screen was not looked at"}
	in.Tasks[0].OutsideFindings = []string{"src/a.js:3 (from T01) [major] rounds down"}
	in.Tasks[0].ReviewNotes = []string{"src/b.js:7 [minor] slow for long input"}
	p, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if p.Digest == plain.Digest || !Verify(p) {
		t.Fatalf("digest %s, plain %s", p.Digest, plain.Digest)
	}
	tampered := p
	tampered.Risk.OpenIssues = nil
	if Verify(tampered) {
		t.Fatal("a package with its open issues taken out verified")
	}
	tampered = p
	tampered.Risk.ReviewNotes = nil
	if Verify(tampered) {
		t.Fatal("a package with its review notes taken out verified")
	}
	// What the owner has to decide comes first (B12 F80).
	in.Tasks[0].OwnerDecisions = []string{"a choice", "REQ-05 is not kept"}
	with, err := Build(in)
	if err != nil || with.Digest == p.Digest || !Verify(with) || strings.Join(with.Risk.OwnerDecisions, "|") != "T02: REQ-05 is not kept|T02: a choice" {
		t.Fatalf("digest %s, without a decision %s, %q, %v", with.Digest, p.Digest, with.Risk.OwnerDecisions, err)
	}
	tampered = with
	tampered.Risk.OwnerDecisions = nil
	if Verify(tampered) {
		t.Fatal("a package with its decisions taken out verified")
	}
	if txt := Render(with); !strings.Contains(txt, "위험 요약\n- 소유자가 정할 것(작업자가 적음, 적용하면 지금 상태 그대로 받아들임):\n  - T02: REQ-05 is not kept\n  - T02: a choice\n- 소유자가 도중에 정한 것: 없음\n- 작업자가 남긴 문제") {
		t.Errorf("the decisions are not first:\n%s", txt)
	}
	// What the owner decided on the way is told apart (B12 F86).
	in.Tasks[0].Decided = []string{"round up? → yes", "a? → no"}
	decided, err := Build(in)
	if err != nil || decided.Digest == with.Digest || !Verify(decided) || strings.Join(decided.Risk.Decided, "|") != "T02: a? → no|T02: round up? → yes" ||
		!strings.Contains(Render(decided), "- 소유자가 도중에 정한 것:\n  - T02: a? → no\n  - T02: round up? → yes\n") {
		t.Fatalf("digest %s, without the answer %s, %q, %v", decided.Digest, with.Digest, decided.Risk.Decided, err)
	}
	tampered = decided
	tampered.Risk.Decided = nil
	if Verify(tampered) {
		t.Fatal("a package with the owner's answer taken out verified")
	}
	txt := Render(p)
	for _, want := range []string{"소유자가 정할 것(작업자가 적음, 적용하면 지금 상태 그대로 받아들임): 없음", "T02: the screen was not looked at", "T02: src/a.js:3 (from T01) [major] rounds down",
		"승인한 리뷰의 가벼운 지적(고치지 않음):\n  - T02: src/b.js:7 [minor] slow for long input"} {
		if !strings.Contains(txt, want) {
			t.Errorf("render lacks %q:\n%s", want, txt)
		}
	}
}

// That the run made its validation slower is part of what the owner approves,
// in the order it was said (B12 F88).
func TestSlowerChecks(t *testing.T) {
	plain, _ := Build(input())
	in := input()
	in.SlowerChecks = []string{"one validation takes 36.7 s, 10.4 s before the run: T01 +26.3 s", "slow test: ui::big: 8.1 s (new), in tests/ui.test.js"}
	p, err := Build(in)
	if err != nil || p.Digest == plain.Digest || !Verify(p) || !slices.Equal(p.Risk.SlowerChecks, in.SlowerChecks) {
		t.Fatalf("%v, digest %s, plain %s, %q", err, p.Digest, plain.Digest, p.Risk.SlowerChecks)
	}
	if txt := Render(p); !strings.Contains(txt, "되풀이됨):\n  - one validation takes 36.7 s, 10.4 s before the run: T01 +26.3 s\n  - slow test: ui::big: 8.1 s (new), in tests/ui.test.js\n") {
		t.Fatalf("render:\n%s", txt)
	}
	p.Risk.SlowerChecks = nil
	if Verify(p) {
		t.Fatal("a package with it taken out verified")
	}
}
