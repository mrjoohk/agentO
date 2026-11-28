package finalpkg

import (
	"encoding/json"
	"strings"
	"testing"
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

func TestRenderShowsNone(t *testing.T) {
	p, _ := Build(Input{RunID: "r1", Tip: "t", Items: []ItemRef{{TaskID: "T01", Commit: "c"}}})
	txt := Render(p)
	if strings.Count(txt, ": 없음") != 12 {
		t.Fatalf("every empty risk item must read 없음:\n%s", txt)
	}
	b, _ := json.Marshal(p.Risk)
	if strings.Contains(string(b), "null") {
		t.Fatalf("empty lists must be [] not null: %s", b)
	}
}
