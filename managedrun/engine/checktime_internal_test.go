package engine

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/gitx"
	"github.com/aoagents/agent-orchestrator/managedrun/manifest"
	"github.com/aoagents/agent-orchestrator/managedrun/plan"
	"github.com/aoagents/agent-orchestrator/managedrun/testresult"
	"github.com/aoagents/agent-orchestrator/managedrun/validate"
)

// What counts as slower: more than one and the same validation differs by
// from one time to the next (B12 F88).
func TestSlower(t *testing.T) {
	for _, c := range []struct {
		was, is float64
		want    bool
	}{{0.7, 11.1, true}, {13.1, 36.2, true}, {41.8, 55.3, true}, {36.7, 41.8, false}, {46.9, 54.0, false}, {0.4, 5.3, false},
		{1, 6, true}, {1, 5.99, false}, {50, 60, true}, {50, 59.9, false}, {55, 11, false}} {
		if got := slower(time.Duration(c.was*float64(time.Second)), time.Duration(c.is*float64(time.Second))); got != c.want {
			t.Errorf("%g s to %g s: %v", c.was, c.is, got)
		}
	}
}

func TestTakenBy(t *testing.T) {
	slow := func(id string, ms int64) []testresult.Slow { return []testresult.Slow{{ID: id, DurationMS: ms}} }
	r := &validate.Result{DurationMS: 99_000, Checks: []validate.CheckResult{{Status: validate.StatusPass, DurationMS: 3000, Slow: slow("a", 1000)},
		{Status: validate.StatusFail, DurationMS: 5000, Slow: slow("b", 4000)}}}
	got, ok := takenBy(r)
	if !ok || got.Time != 8*time.Second || len(got.Slow) != 2 || got.Slow[0].ID != "b" {
		t.Fatalf("%v %+v", ok, got)
	}
	for _, bad := range []string{validate.StatusTimeout, validate.StatusError} {
		r.Checks[1].Status = bad
		if got, ok := takenBy(r); ok || got.Time != 0 {
			t.Errorf("%s: %+v", bad, got)
		}
	}
	for _, none := range []*validate.Result{nil, {}, {Checks: []validate.CheckResult{{Status: validate.StatusPass}}}} {
		if got, ok := takenBy(none); ok {
			t.Errorf("%+v took %+v", none, got)
		}
	}
}

func TestLineTime(t *testing.T) {
	st := &runState{runID: "r"}
	add := func(typ fact.Type, profile, commit string, seconds int64, status string) int64 {
		f, err := fact.New("r", typ, validationPayload(validate.Result{Commit: commit, Checks: []validate.CheckResult{{Status: status, DurationMS: seconds * 1000}}}, profile, 1, false))
		if err != nil {
			t.Fatal(err)
		}
		f.Seq = int64(len(st.facts)) + 1
		st.facts = append(st.facts, f)
		return f.Seq
	}
	add(fact.BaselineCompleted, "p", "base", 1, validate.StatusPass)
	add(fact.BaselineCompleted, "q", "base", 2, validate.StatusPass)
	add(fact.IntegrationValidated, "p", "one", 3, validate.StatusPass)
	add(fact.ValidationCompleted, "p", "cand", 50, validate.StatusPass)
	started := add(fact.IntegrationValidated, "q", "one", 4, validate.StatusPass)
	add(fact.IntegrationValidated, "p", "two", 5, validate.StatusPass)
	add(fact.IntegrationValidated, "p", "three", 600, validate.StatusTimeout)
	for _, c := range []struct {
		profile, commit string
		until           int64
		want            time.Duration
	}{{"p", "base", 0, 1}, {"p", "one", 0, 3}, {"p", "one", started, 3}, {"p", "two", started, 5}, {"p", "cand", 0, 5}, {"p", "cand", started, 3},
		{"p", "three", 0, 5}, {"q", "two", 0, 4}, {"q", "base", 0, 2}, {"r", "base", 0, 0}, {"p", "x", 0, 5}} {
		got, ok := st.lineTime(c.profile, c.commit, c.until)
		if got.Time != c.want*time.Second || ok != (c.want > 0) {
			t.Errorf("%s at %s until %d: %s %v, want %d s", c.profile, c.commit, c.until, got.Time, ok, c.want)
		}
	}
}

// validated is a fact of a validation with one check of the given seconds.
func validated(t *testing.T, st *runState, typ fact.Type, attempt string, r validate.Result, seconds int64) {
	t.Helper()
	if len(r.Checks) == 0 {
		r.Checks = []validate.CheckResult{{}}
	}
	r.Checks[0].Status, r.Checks[0].DurationMS = validate.StatusPass, seconds*1000
	f, err := fact.New(st.runID, typ, validationPayload(r, "p", 1, false))
	if err != nil {
		t.Fatal(err)
	}
	f.Seq, f.AttemptID = int64(len(st.facts))+1, attempt
	st.facts = append(st.facts, f)
}

// A worker hears of its own candidate, not of the one another task made since.
func TestCheckTimesAreOfTheTasksOwnCandidate(t *testing.T) {
	st := &runState{runID: "r"}
	validated(t, st, fact.BaselineCompleted, "", validate.Result{Commit: "base", Outcome: validate.Pass}, 10)
	validated(t, st, fact.ValidationCompleted, "a1", validate.Result{Commit: "c1", Outcome: validate.Pass}, 11)
	validated(t, st, fact.ValidationCompleted, "a2", validate.Result{Commit: "c2", Outcome: validate.Pass}, 40)
	pt := &plan.Task{ValidationProfileID: "p"}
	for attempt, want := range map[string][2]time.Duration{"a1": {10, 0}, "a2": {40, 10}, "a3": {10, 0}} {
		now, was := checkTimes(st, pt, &fact.TaskView{Attempt: attempt, BaseSHA: "base"})
		if now.Time != want[0]*time.Second || was != want[1]*time.Second {
			t.Errorf("%s: takes %s, was %s, want %v s", attempt, now.Time, was, want)
		}
	}
}

// The owner is told which slow tests are new, which were faster before, and of
// none that the run left as it was.
func TestSlowerChecksNameWhatChanged(t *testing.T) {
	cases := func(ids ...string) (out []testresult.Case) {
		for _, id := range ids {
			out = append(out, testresult.Case{ID: id, Status: testresult.Passed})
		}
		return out
	}
	p := &plan.Plan{Tasks: []plan.Task{{ID: "T01", ValidationProfileID: "p"}}}
	st := &runState{runID: "r", plan: p, manifest: manifest.Manifest{Base: "base"}}
	validated(t, st, fact.BaselineCompleted, "", validate.Result{Commit: "base", Checks: []validate.CheckResult{{Tests: cases("same", "grown", "was fast"),
		Slow: []testresult.Slow{{ID: "same", DurationMS: 6000}, {ID: "grown", DurationMS: 2000}}}}}, 9)
	final := &validate.Result{Checks: []validate.CheckResult{{Status: validate.StatusPass, DurationMS: 30_000, Tests: cases("same", "grown", "was fast", "added"),
		Slow: []testresult.Slow{{ID: "added", File: "tests/new.js", DurationMS: 9000}, {ID: "same", DurationMS: 6900}, {ID: "grown", DurationMS: 5000}, {ID: "was fast", DurationMS: 4000}}}}}
	want := []string{"one validation takes 30.0 s, 9.0 s before the run", "slow test: added: 9.0 s (new), in tests/new.js",
		"slow test: grown: 5.0 s (2.0 s before the run)", "slow test: was fast: 4.0 s"}
	if got := (&Controller{}).slowerChecks(st, "p", final); !slices.Equal(got, want) {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

type runLedger map[string][]fact.Fact

func (l runLedger) Append(context.Context, fact.Fact) (fact.Fact, error) { panic("only read") }
func (l runLedger) List(_ context.Context, run string, _ int64) ([]fact.Fact, error) {
	return l[run], nil
}

// heldCommits is a repository whose work commit holds these commits.
type heldCommits []string

func (h heldCommits) Run(_ context.Context, c gitx.Cmd) (gitx.Result, error) {
	if c.Args[len(c.Args)-1] == "work" && slices.Contains(h, c.Args[len(c.Args)-2]) {
		return gitx.Result{}, nil
	}
	return gitx.Result{Code: 1}, nil
}

// The planning agent hears of the run whose plan is revised before any other,
// then of the newest one, and only of what its base holds and the owner's
// checks still are.
func TestMeasuredReadsTheRunsInOrder(t *testing.T) {
	prof := validate.Profile{ID: "p", Checks: []validate.Check{{ID: "unit", Argv: []string{"x"}}}}
	other := validate.Profile{ID: "p", Checks: []validate.Check{{ID: "unit", Argv: []string{"y"}}}}
	ledger := runLedger{}
	add := func(run, commit string, p validate.Profile, seconds int64) {
		st := &runState{runID: run, facts: ledger[run]}
		validated(t, st, fact.IntegrationValidated, "", validate.Result{Commit: commit, ProfileDigest: p.Digest()}, seconds)
		ledger[run] = st.facts
	}
	add("mine", "one", prof, 34)
	add("mine", "two", prof, 35)
	add("mine", "not held", prof, 36)
	add("mine", "two", other, 37)
	add("newest", "one", prof, 90)
	add("oldest", "one", prof, 91)
	add("elsewhere", "not held", prof, 92)
	c := &Controller{d: Deps{Facts: ledger, Git: heldCommits{"one", "two"}, Profiles: map[string]validate.Profile{"p": prof}}}
	for _, x := range []struct {
		run     string
		earlier []string
		want    time.Duration
	}{{"mine", []string{"newest", "oldest"}, 35}, {"mine", nil, 35}, {"", []string{"newest", "oldest"}, 90}, {"", []string{"gone", "elsewhere", "oldest", "newest"}, 91},
		{"elsewhere", []string{"newest"}, 90}, {"", []string{"elsewhere"}, 0}, {"", nil, 0}} {
		if got := c.measured(context.Background(), DraftInput{RunID: x.run, EarlierRuns: x.earlier}, "work"); got["p"].Time != x.want*time.Second {
			t.Errorf("run %q after %v: %s, want %d s", x.run, x.earlier, got["p"].Time, x.want)
		}
	}
}
