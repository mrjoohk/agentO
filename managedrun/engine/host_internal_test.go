package engine

import "testing"

// What a task's request may ask the host while the run's integration
// validation waits (CL-144): only work that leaves alone what the
// validation waits for. A validation slot is taken by validations alone, so
// resumes and reviews ask; memory, and a resource the gate did not name, any
// work may take, so nothing asks.
func TestWhatAsksWhileTheIntegrationWaits(t *testing.T) {
	for _, c := range []struct {
		resource string
		kind     WorkKind
		asks     bool
	}{
		{ResourceValidationSlots, WorkResume, true},
		{ResourceValidationSlots, WorkReview, true},
		{ResourceValidationSlots, WorkValidation, false},
		{ResourceMemory, WorkResume, false},
		{ResourceMemory, WorkReview, false},
		{ResourceMemory, WorkValidation, false},
		{"", WorkResume, false},
		{"", WorkReview, false},
		{"", WorkValidation, false},
	} {
		if got := takesNot(c.resource, c.kind); got != c.asks {
			t.Errorf("waiting for %q, %s asks = %v, want %v", c.resource, c.kind, got, c.asks)
		}
	}
	if d := integrationFirstDetail(ResourceValidationSlots); d != "the run's integration validation waits for a validation slot and goes first" {
		t.Errorf("detail %q", d)
	}
}
