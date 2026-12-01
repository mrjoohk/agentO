// Package semeval is the semantic evaluator adapter of the evidence design
// (AO-DEV-001 v1.1, chapter 10): typed questions about a claim and its
// evidence are put to a backend, the answer is checked strictly and kept as
// a shadow evaluation. Nothing in this package decides a gate; a failed or
// skipped evaluation carries no semantic answer at all.
//
// The package holds the backend-neutral contract (Request, Evaluation) and
// two backends. CLI is the default one: a headless run of the Claude Code
// CLI under the subscription login, with tools off and a forced output
// schema; it gives labels and no probabilities. Local is the optional one:
// Ollama's POST /v1/systemone on loopback, which gives distributions.
package semeval

import (
	"encoding/json"
	"fmt"
)

// QuestionType is the kind of a typed question.
type QuestionType string

// Question types.
const (
	TypeChoice QuestionType = "choice"
	TypeNoul   QuestionType = "noul"
	TypeScore  QuestionType = "score"
)

// Option is one allowed answer of a Choice and what it means.
type Option struct {
	Label       string
	Description string
}

// Question is one atomic judgement. Only the fields of its Type may be set.
type Question struct {
	// ID is the key of the question in the request and of its answer.
	ID   string
	Type QuestionType
	// Instructions state the claim, where it is in the state, the scope of
	// the judgement and what must not be inferred. The ID carries no meaning
	// to the model.
	Instructions string

	// Options are the answers of a Choice, in the order sent (2 to 26).
	Options []Option
	// Abstain names the Choice option that means "cannot decide". Every
	// Choice needs one: the model spreads probability over the options even
	// when none fits.
	Abstain string

	// NoulTrue and NoulFalse describe the two outcomes of a Noul. Both or
	// neither.
	NoulTrue  string
	NoulFalse string

	// Levels is the rubric of a Score, lowest first (2 to 10).
	Levels []string

	// ClaimRef and EvidenceRefs are copied to the answer.
	ClaimRef     string
	EvidenceRefs []string
}

// Language paths of a request.
const (
	LanguageOriginal   = "original"
	LanguageTranslated = "translated"
)

// Request is one logical evaluation request.
type Request struct {
	// EvaluationID, DecisionRevision and BindingDigest are the caller's
	// identifiers; the adapter copies them to the record.
	EvaluationID     string
	DecisionRevision string
	BindingDigest    string
	// QuestionCatalogVersion names the catalog the questions come from.
	QuestionCatalogVersion string
	// State is the material the questions are about: a JSON string, object
	// or array, not empty. Everything the model may use must be in it.
	State json.RawMessage
	// Questions are answered from the same state and do not share answers.
	Questions []Question
	// InputLanguagePath is LanguageOriginal (default) or LanguageTranslated;
	// a translated request names its translation in TranslationRef.
	InputLanguagePath string
	TranslationRef    string
	// FixtureKind marks answers that come from test material ("synthetic").
	FixtureKind string
	// AuthorProvider is the provider that wrote the claim ("claude",
	// "codex"), when known. The record says whether the evaluator's is the
	// same; who picks a different one is the caller.
	AuthorProvider string
}

// Execution states of an evaluation.
const (
	StatusNotRun    = "NOT_RUN"
	StatusCompleted = "COMPLETED"
	StatusError     = "ERROR"
	StatusTimedOut  = "TIMED_OUT"
)

// Availability of the backend as this evaluation saw it.
const (
	AvailAvailable = "AVAILABLE"
	AvailDisabled  = "DISABLED"
	AvailDegraded  = "DEGRADED"
)

// Error classes. A class says why there is no usable answer; none of them is
// a semantic judgement such as "insufficient".
const (
	ClassPolicyDenied          = "POLICY_DENIED"
	ClassConfigIncomplete      = "CONFIG_INCOMPLETE"
	ClassInvalidRequest        = "INVALID_REQUEST"
	ClassInputTooLarge         = "INPUT_SCOPE_TOO_LARGE"
	ClassLanguagePath          = "LANGUAGE_PATH_UNAVAILABLE"
	ClassBackendUnavailable    = "BACKEND_UNAVAILABLE"
	ClassModelNotInstalled     = "MODEL_NOT_INSTALLED"
	ClassServerVersionMismatch = "SERVER_VERSION_MISMATCH"
	ClassModelDigestMismatch   = "MODEL_DIGEST_MISMATCH"
	ClassBackendError          = "BACKEND_ERROR"
	ClassProviderRejected      = "PROVIDER_REJECTED"
	ClassContractError         = "CONTRACT_ERROR"
	ClassConfidenceDefinition  = "CONFIDENCE_DEFINITION_MISMATCH"
	ClassTimedOut              = "TIMED_OUT"
	ClassCancelled             = "CANCELLED"

	// cli backend.
	ClassCLIVersionMismatch = "CLI_VERSION_MISMATCH"
	// ClassSubscription: the subscription limit is reached or the login is
	// gone. Nothing is retried and nothing moves to an API key.
	ClassSubscription = "SUBSCRIPTION_UNAVAILABLE"
	// ClassIsolation: the run did not report the isolation it was asked for
	// (tools, MCP servers, plugins, credential source).
	ClassIsolation     = "ISOLATION_NOT_CONFIRMED"
	ClassToolUse       = "TOOL_USE_DETECTED"
	ClassModelMismatch = "MODEL_MISMATCH"
	// ClassRefused: the run ended normally without a structured answer.
	ClassRefused = "REFUSED"
)

// Fixed values of every answer while nothing is calibrated.
const (
	CalibrationUncalibrated = "UNCALIBRATED"
	UsableShadow            = "SHADOW_ANALYSIS"
	DistributionNative      = "native"
	DistributionNone        = "none"
)

// Labels of a Noul answered by a backend that gives no probability.
const (
	NoulYes          = "yes"
	NoulNo           = "no"
	NoulUndetermined = "undetermined"
)

// Problem is why a request was not run or an answer was not accepted.
type Problem struct {
	Class   string
	Detail  string
	Message string
}

func (p *Problem) Error() string {
	if p.Detail == "" {
		return p.Class + ": " + p.Message
	}
	return p.Class + "/" + p.Detail + ": " + p.Message
}

func problem(class, detail, format string, a ...any) *Problem {
	return &Problem{Class: class, Detail: detail, Message: fmt.Sprintf(format, a...)}
}

// Answer is one checked answer in the internal form (design 10.6). Values
// are the provider's own: nothing is rounded, renormalized or filled in.
type Answer struct {
	QuestionID   string
	ClaimRef     string
	EvidenceRefs []string
	Type         QuestionType

	// Choice.
	ChoiceRaw string
	// TiedOptions lists the options that share the highest probability when
	// there is more than one.
	TiedOptions []string

	// ProbabilitiesRaw is the distribution of a Choice (by option) or a
	// Score (by level, "0" first). Nil for a Noul.
	ProbabilitiesRaw map[string]float64
	// ConfidenceRaw is the provider's confidence under
	// ConfidenceDefinitionID. Nil where the provider gives none (Noul).
	ConfidenceRaw          *float64
	ConfidenceDefinitionID string

	// NoulRaw is the probability of "true".
	NoulRaw *float64
	// NoulLabel is the label of a backend without probabilities (NoulYes,
	// NoulNo, NoulUndetermined). No label is cut from a probability.
	NoulLabel string
	// ScoreRaw is the probability-weighted level, zero-based.
	ScoreRaw *float64
	// ScoreLevel is the level a backend without probabilities picked,
	// zero-based.
	ScoreLevel *int

	FixtureKind string
}

// MarshalJSON writes the fields of the answer's type; a value the backend
// did not give is null, not absent and not zero.
func (a Answer) MarshalJSON() ([]byte, error) {
	type head struct {
		QuestionID   string       `json:"question_id"`
		ClaimRef     string       `json:"claim_ref,omitempty"`
		EvidenceRefs []string     `json:"evidence_refs,omitempty"`
		Type         QuestionType `json:"type"`
	}
	type tail struct {
		CalibrationStatus string   `json:"calibration_status"`
		CalibrationRef    *string  `json:"calibration_ref"`
		UsableFor         []string `json:"usable_for"`
		FixtureKind       string   `json:"fixture_kind,omitempty"`
	}
	h := head{a.QuestionID, a.ClaimRef, a.EvidenceRefs, a.Type}
	t := tail{CalibrationUncalibrated, nil, []string{UsableShadow}, a.FixtureKind}
	var def, noul *string
	if a.ConfidenceDefinitionID != "" {
		def = &a.ConfidenceDefinitionID
	}
	if a.NoulLabel != "" {
		noul = &a.NoulLabel
	}
	switch a.Type {
	case TypeChoice:
		return json.Marshal(struct {
			head
			ChoiceRaw              string             `json:"choice_raw"`
			TiedOptions            []string           `json:"tied_options,omitempty"`
			ProbabilitiesRaw       map[string]float64 `json:"probabilities_raw"`
			ConfidenceRaw          *float64           `json:"confidence_raw"`
			ConfidenceDefinitionID *string            `json:"confidence_definition_id"`
			tail
		}{h, a.ChoiceRaw, a.TiedOptions, a.ProbabilitiesRaw, a.ConfidenceRaw, def, t})
	case TypeNoul:
		return json.Marshal(struct {
			head
			NoulLabel              *string  `json:"noul_label"`
			NoulRaw                *float64 `json:"noul_raw"`
			ConfidenceRaw          *float64 `json:"confidence_raw"`
			ConfidenceDefinitionID *string  `json:"confidence_definition_id"`
			tail
		}{h, noul, a.NoulRaw, a.ConfidenceRaw, def, t})
	case TypeScore:
		return json.Marshal(struct {
			head
			ScoreRaw               *float64           `json:"score_raw"`
			ScoreLevel             *int               `json:"score_level"`
			ProbabilitiesRaw       map[string]float64 `json:"probabilities_raw"`
			ConfidenceRaw          *float64           `json:"confidence_raw"`
			ConfidenceDefinitionID *string            `json:"confidence_definition_id"`
			tail
		}{h, a.ScoreRaw, a.ScoreLevel, a.ProbabilitiesRaw, a.ConfidenceRaw, def, t})
	}
	return nil, fmt.Errorf("semeval: answer %q has unknown type %q", a.QuestionID, a.Type)
}

// Evaluation is the record of one logical request (design 10.6). It is a
// view for the caller to store; the adapter keeps no ledger of its own.
type Evaluation struct {
	EvaluationID     string `json:"evaluation_id"`
	DecisionRevision string `json:"decision_revision"`
	BindingDigest    string `json:"binding_digest"`

	Backend                string `json:"backend"`
	Provider               string `json:"provider"`
	ProviderProfileVersion string `json:"provider_profile_version"`
	ParserVersion          string `json:"parser_version"`

	// CLIVersion is what the CLI reported (cli backend). ToolsDisabled and
	// SubscriptionLogin are what the run itself reported at its start, not
	// what the flags asked for; nil when no run got that far.
	CLIVersion        string `json:"cli_version,omitempty"`
	ToolsDisabled     *bool  `json:"tools_disabled,omitempty"`
	SubscriptionLogin *bool  `json:"subscription_login,omitempty"`
	// ProcessAttempts counts the CLI runs made for the answer (the version
	// probe is not one).
	ProcessAttempts int `json:"process_attempts,omitempty"`

	// ServerVersion is what GET /api/version returned.
	ServerVersion string `json:"server_version,omitempty"`
	// ModelTag is the tag asked for; ModelDigest is the digest of the model
	// that was loaded when the answer came (GET /api/ps), not the name the
	// response echoes.
	ModelTag            string `json:"model_tag,omitempty"`
	ModelDigest         string `json:"model_digest,omitempty"`
	LoadedContextLength int64  `json:"loaded_context_length,omitempty"`
	LoadedSizeVRAM      int64  `json:"loaded_size_vram,omitempty"`

	RequestedModel string `json:"requested_model"`
	// ReturnedModel is the model name in the response. Ollama echoes the
	// request; it identifies nothing.
	ReturnedModel        *string `json:"returned_model"`
	SameProviderAsAuthor bool    `json:"same_provider_as_author"`

	QuestionCatalogVersion string `json:"question_catalog_version"`
	// RequestDigest is the digest of the exact bytes sent.
	RequestDigest string `json:"request_digest,omitempty"`
	// RawResponseDigest is the digest of RawResponse; the caller stores the
	// bytes and sets RawResponseArtifactRef.
	RawResponseDigest      string  `json:"raw_response_digest,omitempty"`
	RawResponseArtifactRef *string `json:"raw_response_artifact_ref"`
	RawResponse            []byte  `json:"-"`

	ExecutionStatus    string `json:"execution_status"`
	Availability       string `json:"availability"`
	DistributionSource string `json:"distribution_source"`

	// UsageInputTokens is the provider's count: the sum over the prompts of
	// all questions. MeanPromptTokens divides it by the number of questions.
	UsageInputTokens          *int64   `json:"usage_input_tokens"`
	UsageOutputTokens         *int64   `json:"usage_output_tokens,omitempty"`
	MeanPromptTokens          *float64 `json:"mean_prompt_tokens"`
	OverPreferredPromptTokens *bool    `json:"over_preferred_prompt_tokens"`
	// UsageUnknown is set when a call timed out: the provider may have done
	// the work.
	UsageUnknown bool `json:"usage_unknown,omitempty"`

	InputLanguagePath string `json:"input_language_path"`
	TranslationRef    string `json:"translation_ref,omitempty"`

	// HTTPAttempts counts the inference calls made (not the status probes).
	HTTPAttempts int `json:"http_attempts"`
	// ModelLoadedBeforeCall says which time limit the last call ran under.
	ModelLoadedBeforeCall *bool `json:"model_loaded_before_call"`
	ElapsedMs             int64 `json:"elapsed_ms"`

	// Answers is nil unless ExecutionStatus is COMPLETED: one rejected
	// answer leaves none.
	Answers []Answer `json:"answers"`

	ErrorClass   *string `json:"error_class"`
	ErrorDetail  string  `json:"error_detail,omitempty"`
	ErrorMessage string  `json:"error_message,omitempty"`
}

// Completed reports whether the evaluation has checked answers.
func (e Evaluation) Completed() bool { return e.ExecutionStatus == StatusCompleted }

// stop ends the evaluation without answers.
func (e *Evaluation) stop(status, availability string, p *Problem) {
	e.ExecutionStatus, e.Availability = status, availability
	e.Answers = nil
	if p != nil {
		c := p.Class
		e.ErrorClass, e.ErrorDetail, e.ErrorMessage = &c, p.Detail, p.Message
	}
}
