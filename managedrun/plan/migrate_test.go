package plan

import (
	"errors"
	"reflect"
	"testing"
)

func migPlan(tasks ...Task) *Plan {
	return &Plan{SchemaVersion: SchemaVersion, ProjectID: "p", Request: Request{PackageID: "rp", Revision: 1},
		Policy: Policy{OwnerPolicyVersion: "op-1"}, Base: Base{TargetRef: "refs/heads/main", ExpectedTargetSHA: "abc"},
		Integration: Integration{IntegrationProfileID: "native"}, Tasks: tasks}
}

func TestDiffPlans(t *testing.T) {
	old := migPlan(Task{ID: "A", Goal: "a"}, Task{ID: "B", Goal: "b"}, Task{ID: "C", Goal: "c"})
	next := migPlan(Task{ID: "A", Goal: "a", Limits: TaskLimits{RepairRounds: 5}}, Task{ID: "B", Goal: "b2"}, Task{ID: "D", Goal: "d"})
	next.Limits.MaxTasks = 20
	next.Request.Revision = 2
	d, err := DiffPlans(old, next)
	if err != nil {
		t.Fatal(err)
	}
	want := Diff{Carried: []string{"A"}, Changed: []string{"B"}, Removed: []string{"C"}, New: []string{"D"}}
	if !reflect.DeepEqual(d, want) {
		t.Fatalf("diff %+v, want %+v (task limits, run limits and the revision are not a change of the work)", d, want)
	}
}

// An artifact a task produces or consumes is part of what the task is.
func TestDiffPlansArtifactChangesItsTasks(t *testing.T) {
	mk := func(paths ...string) *Plan {
		p := migPlan(Task{ID: "A", Goal: "a", Produces: []string{"api"}},
			Task{ID: "B", Goal: "b", DependsOn: []Dependency{{Task: "A", Kind: DepContract, Artifact: "api"}}}, Task{ID: "C", Goal: "c"})
		p.Artifacts = []Artifact{{ID: "api", Kind: "schema", Producer: "A", Paths: paths}}
		return p
	}
	d, err := DiffPlans(mk("api/v1.json"), mk("api/v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Changed, []string{"A", "B"}) || !reflect.DeepEqual(d.Carried, []string{"C"}) {
		t.Fatalf("diff %+v", d)
	}
}

func TestDiffPlansRefusesRunSettings(t *testing.T) {
	old := migPlan(Task{ID: "A", Goal: "a"})
	for name, change := range map[string]func(p *Plan){
		"base":        func(p *Plan) { p.Base.ExpectedTargetSHA = "def" },
		"integration": func(p *Plan) { p.Integration.FinalProfileID = "other" },
		"apply":       func(p *Plan) { p.Apply.Mode = ApplyA3 },
		"providers":   func(p *Plan) { p.Providers.AllowedBindings = []string{"x"} },
		"policy":      func(p *Plan) { p.Policy.OwnerPolicyVersion = "op-2" },
	} {
		next := migPlan(Task{ID: "A", Goal: "a"})
		change(next)
		if _, err := DiffPlans(old, next); !errors.Is(err, ErrMigrationScope) {
			t.Errorf("%s: err %v, want ErrMigrationScope", name, err)
		}
	}
}

func TestAffectsFollowsCodeAndContractOnly(t *testing.T) {
	p := migPlan(Task{ID: "A"}, Task{ID: "B", DependsOn: []Dependency{{Task: "A", Kind: DepCode}}},
		Task{ID: "C", DependsOn: []Dependency{{Task: "B", Kind: DepContract, Artifact: "x"}}},
		Task{ID: "D", DependsOn: []Dependency{{Task: "A", Kind: DepOrder}}}, Task{ID: "E"})
	got := Affects(p, map[string]bool{"A": true})
	want := map[string]bool{"A": true, "B": true, "C": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("affects %v, want %v", got, want)
	}
}
