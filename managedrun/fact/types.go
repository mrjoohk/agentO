// Package fact is the append-only fact ledger of a managed run and the one
// function that derives state from it.
//
// Nothing in the managed run stores a "current state". Every transition is
// a fact, each fact type has exactly one recording module (Owner), and
// Derive replays the facts into a Projection that the dispatcher, UI, CLI
// and remote clients all read (draft v0.2 section 15.2).
package fact

import (
	"encoding/json"
	"fmt"
	"time"
)

// Type is a fact type.
type Type string

// Module is a recording module. Each fact type has exactly one.
type Module string

// Recording modules (review M01-M19, draft 4.1).
const (
	ModGateway     Module = "gateway"
	ModIntake      Module = "intake"
	ModPlanCheck   Module = "plancheck"
	ModApproval    Module = "approval"
	ModRun         Module = "run"
	ModSession     Module = "session"
	ModRecovery    Module = "recovery"
	ModCandidate   Module = "candidate"
	ModValidator   Module = "validator"
	ModReview      Module = "review"
	ModIntegration Module = "integration"
	ModApply       Module = "apply"
	ModLimits      Module = "limits"
)

// Fact types.
const (
	RunCreated             Type = "RunCreated"
	RequestRevised         Type = "RequestRevised"
	CancelRequested        Type = "CancelRequested"
	PlanProposed           Type = "PlanProposed"
	PlanApproved           Type = "PlanApproved"
	BudgetGranted          Type = "BudgetGranted"
	HoldResolved           Type = "HoldResolved"
	DecisionAnswered       Type = "DecisionAnswered"
	ApplyApproved          Type = "ApplyApproved"
	ScopeExtensionApproved Type = "ScopeExtensionApproved"
	DispatchReserved       Type = "DispatchReserved"
	AdoptionDecided        Type = "AdoptionDecided"
	RouteDecided           Type = "RouteDecided"
	TaskReopened           Type = "TaskReopened"
	StaleMarked            Type = "StaleMarked"
	HoldRaised             Type = "HoldRaised"
	RepairDeferred         Type = "RepairDeferred"
	FinalPackageBuilt      Type = "FinalPackageBuilt"
	AttemptStarted         Type = "AttemptStarted"
	CompletionReported     Type = "CompletionReported"
	RepairSent             Type = "RepairSent"
	ReservationReleased    Type = "ReservationReleased"
	EffectResolved         Type = "EffectResolved"
	CandidateFrozen        Type = "CandidateFrozen"
	BaselineCompleted      Type = "BaselineCompleted"
	ValidationCompleted    Type = "ValidationCompleted"
	IntegrationValidated   Type = "IntegrationValidated"
	ReviewCompleted        Type = "ReviewCompleted"
	IntegrationItemApplied Type = "IntegrationItemApplied"
	ManifestRebuilt        Type = "ManifestRebuilt"
	ApplyCompleted         Type = "ApplyCompleted"
	ApplyFailed            Type = "ApplyFailed"
	ProviderLimited        Type = "ProviderLimited"
	WorkspacesCleaned      Type = "WorkspacesCleaned"
	GuidancePinned         Type = "GuidancePinned"
	GuidanceDrifted        Type = "GuidanceDrifted"
	RunQueued              Type = "RunQueued"
	RunDequeued            Type = "RunDequeued"
	UnmanagedObserved      Type = "UnmanagedObserved"
	PolicyPinned           Type = "PolicyPinned"
	PolicyChanged          Type = "PolicyChanged"
	TargetRebaseFailed     Type = "TargetRebaseFailed"
	MigrationApproved      Type = "MigrationApproved"
	PlanMigrated           Type = "PlanMigrated"
)

var owners = map[Type]Module{
	RunCreated:             ModGateway,
	RequestRevised:         ModIntake,
	CancelRequested:        ModGateway,
	PlanProposed:           ModPlanCheck,
	PlanApproved:           ModApproval,
	BudgetGranted:          ModApproval,
	HoldResolved:           ModApproval,
	DecisionAnswered:       ModApproval,
	ApplyApproved:          ModApproval,
	ScopeExtensionApproved: ModApproval,
	DispatchReserved:       ModRun,
	AdoptionDecided:        ModRun,
	RouteDecided:           ModRun,
	TaskReopened:           ModRun,
	StaleMarked:            ModRun,
	HoldRaised:             ModRun,
	RepairDeferred:         ModRun,
	FinalPackageBuilt:      ModRun,
	AttemptStarted:         ModSession,
	CompletionReported:     ModSession,
	RepairSent:             ModSession,
	ReservationReleased:    ModRecovery,
	EffectResolved:         ModRecovery,
	CandidateFrozen:        ModCandidate,
	BaselineCompleted:      ModValidator,
	ValidationCompleted:    ModValidator,
	IntegrationValidated:   ModValidator,
	ReviewCompleted:        ModReview,
	IntegrationItemApplied: ModIntegration,
	ManifestRebuilt:        ModIntegration,
	ApplyCompleted:         ModApply,
	ApplyFailed:            ModApply,
	ProviderLimited:        ModLimits,
	WorkspacesCleaned:      ModRecovery,
	GuidancePinned:         ModGateway,
	GuidanceDrifted:        ModRun,
	RunQueued:              ModGateway,
	RunDequeued:            ModRun,
	UnmanagedObserved:      ModRun,
	PolicyPinned:           ModApproval,
	PolicyChanged:          ModRun,
	TargetRebaseFailed:     ModIntegration,
	MigrationApproved:      ModApproval,
	PlanMigrated:           ModRun,
}

// Owner returns the single module allowed to record facts of type t.
func Owner(t Type) (Module, bool) {
	m, ok := owners[t]
	return m, ok
}

// Types returns every known fact type.
func Types() []Type {
	out := make([]Type, 0, len(owners))
	for t := range owners {
		out = append(out, t)
	}
	return out
}

// Fact is one ledger entry.
type Fact struct {
	Seq       int64  `json:"seq"`
	RunID     string `json:"run_id"`
	Type      Type   `json:"type"`
	Module    Module `json:"module"`
	TaskID    string `json:"task_id,omitempty"`
	AttemptID string `json:"attempt_id,omitempty"`
	Principal string `json:"principal,omitempty"`
	// Command is the ID of the owner command that recorded the fact. A
	// command retried after a partial failure finds its own facts by it
	// and does not record them twice.
	Command string          `json:"command,omitempty"`
	Cause   int64           `json:"cause,omitempty"`
	At      time.Time       `json:"at"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// New builds a fact of type t recorded by its owner, with v as payload.
func New(runID string, t Type, v any) (Fact, error) {
	m, ok := Owner(t)
	if !ok {
		return Fact{}, fmt.Errorf("%w: %s", ErrUnknownType, t)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return Fact{}, fmt.Errorf("fact: payload of %s: %w", t, err)
	}
	return Fact{RunID: runID, Type: t, Module: m, Payload: raw}, nil
}

// Decode unmarshals the payload of f into a value of type T.
func Decode[T any](f Fact) (T, error) {
	var v T
	if len(f.Payload) == 0 {
		return v, nil
	}
	if err := json.Unmarshal(f.Payload, &v); err != nil {
		return v, fmt.Errorf("fact %d %s: %w", f.Seq, f.Type, err)
	}
	return v, nil
}
