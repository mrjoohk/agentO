package engine

import (
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/quota"
)

// When nobody is free to review, one that is only short of room is asked
// before one that failed on the candidate, and that one before one that cannot
// start; among equals the first group (another company) and the order decide.
func TestLeastHinderedReviewer(t *testing.T) {
	groups := [][]quota.Pair{{{Binding: "a"}, {Binding: "b"}}, {{Binding: "c"}}}
	for _, tc := range []struct{ a, b, c, want string }{
		{fact.PassedFailed, quota.ExcludedQuota, quota.ExcludedLongReserve, "b"},
		{fact.PassedFailed, quota.ExcludedNotReady, quota.ExcludedShortReserve, "c"},
		{quota.ExcludedNotReady, fact.PassedFailed, fact.PassedFailed, "b"},
		{quota.ExcludedNotReady, quota.ExcludedNotReady, fact.PassedFailed, "c"},
		{quota.ExcludedNotReady, quota.ExcludedNotReady, quota.ExcludedNotReady, "a"},
	} {
		if got := leastHindered(groups, map[string]string{"a": tc.a, "b": tc.b, "c": tc.c}); got != tc.want {
			t.Errorf("a %s, b %s, c %s: %q, want %q", tc.a, tc.b, tc.c, got, tc.want)
		}
	}
}

// A reviewer is passed over for a failure on the candidate that is reviewed
// now, not for one on an earlier candidate, another attempt or by another
// reviewer.
func TestFailedReviewIsOfTheCandidate(t *testing.T) {
	made := func(attempt, snapshot, by string, valid bool) fact.Fact {
		f, err := fact.New("run", fact.ReviewCompleted, fact.ReviewCompletedPayload{Snapshot: snapshot, Valid: valid, Parties: &fact.ReviewParties{Reviewer: fact.Party{Binding: by}}})
		if err != nil {
			t.Fatal(err)
		}
		f.TaskID, f.AttemptID = "T01", attempt
		return f
	}
	tv := &fact.TaskView{ID: "T01", Attempt: "att-2", Snapshot: "new"}
	for name, tc := range map[string]struct {
		f    fact.Fact
		want bool
	}{
		"this candidate": {made("att-2", "new", "r", false), true}, "an earlier candidate": {made("att-2", "old", "r", false), false},
		"another attempt": {made("att-1", "new", "r", false), false}, "another reviewer": {made("att-2", "new", "x", false), false}, "a usable review": {made("att-2", "new", "r", true), false},
	} {
		if got := failedReview(&runState{facts: []fact.Fact{tc.f}}, tv, "r"); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
