package engine

import (
	"encoding/json"
	"testing"

	"github.com/aoagents/agent-orchestrator/managedrun/fact"
	"github.com/aoagents/agent-orchestrator/managedrun/review"
)

// While a task that was opened again is worked on, its adopted change is still
// the one in the integration: what counts is the review of that, not a later
// one of a candidate nobody took, nor one that could not be used.
func TestMinorOfTheAdoptedChange(t *testing.T) {
	st := &runState{}
	add := func(task, snapshot, claim string, valid bool) {
		tri, _ := json.Marshal(review.Triaged{Dispositions: []review.Disposition{
			{Finding: review.Finding{ID: "F1", Severity: review.SevMinor, Claim: claim}, State: review.StateAccepted},
			{Finding: review.Finding{ID: "F2", Severity: review.SevMajor, Claim: "disputed"}, State: review.StateUnresolved}}})
		f, err := fact.New("r1", fact.ReviewCompleted, fact.ReviewCompletedPayload{Snapshot: snapshot, Valid: valid, Triaged: tri})
		if err != nil {
			t.Fatal(err)
		}
		f.TaskID, f.Seq = task, int64(len(st.facts)+1)
		st.facts = append(st.facts, f)
	}
	add("T01", "c1", "of the first review", true)
	add("T01", "c1", "of the adopted change", true)
	add("T01", "c1", "of a void review", false)
	add("T01", "c2", "of a new candidate", true)
	add("T02", "c1", "of another task", true)
	tv := &fact.TaskView{ID: "T01"}
	if got := minorOf(st, tv); got != nil {
		t.Fatalf("nothing is adopted: %+v", got)
	}
	tv.Adopted = &fact.Adoption{Snapshot: "c1"}
	if got := minorOf(st, tv); len(got) != 1 || got[0].Claim != "of the adopted change" {
		t.Fatalf("%+v", got)
	}
}
