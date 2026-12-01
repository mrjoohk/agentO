package semeval

import (
	"math"
	"net/url"
	"strings"
)

// Provider limits of /v1/systemone and of the model (design 10.4, 10.8).
// Policy limits in LocalConfig may be lower, never higher.
const (
	providerMaxQuestions    = 64
	providerMaxRequestBytes = 64 << 10
	providerMaxOptions      = 26
	providerMaxLevels       = 10
	modelPromptTokens       = 8192
)

// Translation says who puts Korean text into English before a request
// (design 10.11). Source nil means nobody: a request with Korean in it is
// not sent.
type Translation struct {
	Source                   *string `json:"source"`
	LocalModelTag            *string `json:"local_model_tag"`
	ApprovedLocalModelDigest *string `json:"approved_local_model_digest"`
	OnFailure                string  `json:"on_failure"`
}

// Translation sources.
const (
	TranslationPlanBilingual = "plan_bilingual"
	TranslationLocalModel    = "local_model"
)

// LocalConfig is semantic_evaluator.local_decision of the policy (design
// 17.1). A null is an intended "not set" and is never replaced by a guess:
// the backend does not run while a required value is null.
type LocalConfig struct {
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider"`
	BaseURL  string `json:"base_url"`
	ModelTag string `json:"model_tag"`

	// ApprovedModelDigest and ApprovedServerVersion are the values the owner
	// read from this PC's /api/tags and /api/version and approved.
	ApprovedModelDigest   *string `json:"approved_model_digest"`
	ApprovedServerVersion *string `json:"approved_server_version"`
	// CloudDisabledConfirmed is the owner's statement that the server runs
	// with cloud models off. A localhost endpoint alone does not mean local
	// inference.
	CloudDisabledConfirmed bool `json:"cloud_disabled_confirmed"`
	AllowModelPull         bool `json:"allow_model_pull"`
	PaidRemoteFallback     bool `json:"paid_remote_fallback"`

	AllowedQuestionTypes   []QuestionType `json:"allowed_question_types"`
	MaxQuestionsPerRequest int            `json:"max_questions_per_request"`
	MaxStateUTF8Bytes      int            `json:"max_state_utf8_bytes"`
	MaxRequestUTF8Bytes    int            `json:"max_request_utf8_bytes"`
	PreferredPromptTokens  int            `json:"preferred_prompt_tokens"`
	ModelPromptTokenLimit  int            `json:"model_prompt_token_limit"`
	AllowSilentTruncation  bool           `json:"allow_silent_truncation"`

	// FirstCallTimeoutSeconds bounds a call that has to load the model,
	// LoadedCallTimeoutSeconds a call to a loaded model, and
	// LogicalRequestDeadlineSeconds the whole request with its retry.
	FirstCallTimeoutSeconds          *int `json:"first_call_timeout_seconds"`
	LoadedCallTimeoutSeconds         *int `json:"loaded_call_timeout_seconds"`
	LogicalRequestDeadlineSeconds    *int `json:"logical_request_deadline_seconds"`
	MaxHTTPAttemptsPerLogicalRequest int  `json:"max_http_attempts_per_logical_request"`
	BackoffInitialMs                 int  `json:"backoff_initial_ms"`
	ConcurrentRequests               int  `json:"concurrent_requests"`

	ConfidenceDefinitionIDs map[string]string `json:"confidence_definition_ids"`
	ProbabilitySumTolerance float64           `json:"probability_sum_tolerance"`
	DerivedValueTolerance   float64           `json:"derived_value_tolerance"`

	Translation Translation `json:"translation"`
}

// DefaultLocalConfig returns the policy defaults of design 17.1 (1.1.2). The
// digest and the server version are those installed on the development PC
// on 2026-11-29; another PC needs its own. Enabled and
// CloudDisabledConfirmed are false: both are the owner's to turn on.
func DefaultLocalConfig() LocalConfig {
	str := func(s string) *string { return &s }
	num := func(n int) *int { return &n }
	return LocalConfig{
		Provider:                         ProviderOllama,
		BaseURL:                          "http://127.0.0.1:11434",
		ModelTag:                         "nimble:9b-q4_K_M",
		ApprovedModelDigest:              str("d99f22c363cea449151cc473887de081b98ca98e8a29b1a8710e09da916f2c79"),
		ApprovedServerVersion:            str("0.40.19"),
		AllowedQuestionTypes:             []QuestionType{TypeChoice, TypeNoul},
		MaxQuestionsPerRequest:           4,
		MaxStateUTF8Bytes:                4096,
		MaxRequestUTF8Bytes:              65536,
		PreferredPromptTokens:            2048,
		ModelPromptTokenLimit:            modelPromptTokens,
		FirstCallTimeoutSeconds:          num(180),
		LoadedCallTimeoutSeconds:         num(10),
		LogicalRequestDeadlineSeconds:    num(200),
		MaxHTTPAttemptsPerLogicalRequest: 2,
		BackoffInitialMs:                 500,
		ConcurrentRequests:               1,
		ConfidenceDefinitionIDs:          map[string]string{"choice": DefPMaxMargin, "score": DefArgmaxDistance},
		ProbabilitySumTolerance:          1e-6,
		DerivedValueTolerance:            1e-6,
		Translation:                      Translation{OnFailure: "skip"},
	}
}

// Check reports why an enabled local_decision backend may not run, from the
// configuration alone (design 17.1, 17.2). It makes no network call.
func (c LocalConfig) Check() *Problem {
	if c.Provider != ProviderOllama {
		return problem(ClassPolicyDenied, "PROVIDER", "provider %q is not %q", c.Provider, ProviderOllama)
	}
	if c.PaidRemoteFallback {
		return problem(ClassPolicyDenied, "PAID_REMOTE_FALLBACK", "paid_remote_fallback must be false")
	}
	if c.AllowModelPull {
		return problem(ClassPolicyDenied, "MODEL_PULL", "allow_model_pull must be false: the evaluator never downloads a model")
	}
	if c.AllowSilentTruncation {
		return problem(ClassPolicyDenied, "SILENT_TRUNCATION", "allow_silent_truncation must be false")
	}
	if _, p := loopbackBase(c.BaseURL); p != nil {
		return p
	}
	if strings.TrimSpace(c.ModelTag) == "" {
		return problem(ClassConfigIncomplete, "MODEL_TAG", "model_tag is empty")
	}
	if cloudTag(c.ModelTag) {
		return problem(ClassPolicyDenied, "CLOUD_TAG", "model tag %q names a cloud model", c.ModelTag)
	}
	if c.ApprovedModelDigest == nil || !hexDigest(normalizeDigest(*c.ApprovedModelDigest)) {
		return problem(ClassConfigIncomplete, "APPROVED_MODEL_DIGEST", "approved_model_digest is not set to a sha256 digest")
	}
	if c.ApprovedServerVersion == nil || strings.TrimSpace(*c.ApprovedServerVersion) == "" {
		return problem(ClassConfigIncomplete, "APPROVED_SERVER_VERSION", "approved_server_version is not set")
	}
	if !c.CloudDisabledConfirmed {
		return problem(ClassPolicyDenied, "CLOUD_NOT_CONFIRMED_OFF", "cloud_disabled_confirmed is false")
	}
	for name, v := range map[string]*int{"first_call_timeout_seconds": c.FirstCallTimeoutSeconds,
		"loaded_call_timeout_seconds": c.LoadedCallTimeoutSeconds, "logical_request_deadline_seconds": c.LogicalRequestDeadlineSeconds} {
		if v == nil || *v <= 0 {
			return problem(ClassConfigIncomplete, "TIME_LIMIT", "%s is not set", name)
		}
	}
	if len(c.AllowedQuestionTypes) == 0 {
		return problem(ClassConfigIncomplete, "QUESTION_TYPES", "allowed_question_types is empty")
	}
	for _, t := range c.AllowedQuestionTypes {
		if t != TypeChoice && t != TypeNoul && t != TypeScore {
			return problem(ClassConfigIncomplete, "QUESTION_TYPES", "unknown question type %q", t)
		}
	}
	switch {
	case c.MaxQuestionsPerRequest < 1 || c.MaxQuestionsPerRequest > providerMaxQuestions:
		return problem(ClassConfigIncomplete, "LIMIT", "max_questions_per_request must be 1 to %d", providerMaxQuestions)
	case c.MaxRequestUTF8Bytes < 1 || c.MaxRequestUTF8Bytes > providerMaxRequestBytes:
		return problem(ClassConfigIncomplete, "LIMIT", "max_request_utf8_bytes must be 1 to %d", providerMaxRequestBytes)
	case c.MaxStateUTF8Bytes < 1 || c.MaxStateUTF8Bytes > c.MaxRequestUTF8Bytes:
		return problem(ClassConfigIncomplete, "LIMIT", "max_state_utf8_bytes must be 1 to max_request_utf8_bytes")
	case c.ModelPromptTokenLimit < 1 || c.ModelPromptTokenLimit > modelPromptTokens:
		return problem(ClassConfigIncomplete, "LIMIT", "model_prompt_token_limit must be 1 to %d", modelPromptTokens)
	case c.PreferredPromptTokens < 1 || c.PreferredPromptTokens > c.ModelPromptTokenLimit:
		return problem(ClassConfigIncomplete, "LIMIT", "preferred_prompt_tokens must be 1 to model_prompt_token_limit")
	case c.MaxHTTPAttemptsPerLogicalRequest < 1 || c.MaxHTTPAttemptsPerLogicalRequest > 2:
		return problem(ClassConfigIncomplete, "LIMIT", "max_http_attempts_per_logical_request must be 1 or 2")
	case c.BackoffInitialMs < 0:
		return problem(ClassConfigIncomplete, "LIMIT", "backoff_initial_ms is negative")
	case c.ConcurrentRequests != 1:
		return problem(ClassConfigIncomplete, "LIMIT", "concurrent_requests must be 1")
	}
	for name, v := range map[string]float64{"probability_sum_tolerance": c.ProbabilitySumTolerance, "derived_value_tolerance": c.DerivedValueTolerance} {
		if math.IsNaN(v) || v <= 0 || v > 0.01 {
			return problem(ClassConfigIncomplete, "TOLERANCE", "%s must be above 0 and at most 0.01", name)
		}
	}
	if c.ConfidenceDefinitionIDs["choice"] != DefPMaxMargin || c.ConfidenceDefinitionIDs["score"] != DefArgmaxDistance {
		return problem(ClassConfigIncomplete, "CONFIDENCE_DEFINITION", "this profile checks choice=%s and score=%s only", DefPMaxMargin, DefArgmaxDistance)
	}
	if s := c.Translation.Source; s != nil {
		switch *s {
		case TranslationPlanBilingual:
		case TranslationLocalModel:
			return problem(ClassConfigIncomplete, "TRANSLATION", "translation source %q is not implemented", *s)
		default:
			return problem(ClassConfigIncomplete, "TRANSLATION", "unknown translation source %q", *s)
		}
	}
	return nil
}

func (c LocalConfig) allows(t QuestionType) bool {
	for _, a := range c.AllowedQuestionTypes {
		if a == t {
			return true
		}
	}
	return false
}

// loopbackBase accepts http://127.0.0.1, http://localhost and http://[::1]
// with an optional port and nothing else in the URL.
func loopbackBase(raw string) (*url.URL, *Problem) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, problem(ClassPolicyDenied, "BASE_URL", "base_url does not parse")
	}
	if u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, problem(ClassPolicyDenied, "BASE_URL", "base_url must be http://<loopback host>[:port] and nothing more")
	}
	switch u.Hostname() {
	case "127.0.0.1", "localhost", "::1":
	default:
		return nil, problem(ClassPolicyDenied, "NOT_LOOPBACK", "base_url host %q is not loopback", u.Hostname())
	}
	return u, nil
}

// cloudTag reports whether the tag part of a model name marks a cloud model
// (":cloud" or a "-cloud" suffix).
func cloudTag(model string) bool {
	i := strings.LastIndex(model, ":")
	if i < 0 {
		return false
	}
	t := strings.ToLower(model[i+1:])
	return t == "cloud" || strings.HasSuffix(t, "-cloud")
}

func normalizeDigest(d string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), "sha256:")
}

func hexDigest(d string) bool {
	if len(d) != 64 {
		return false
	}
	for i := 0; i < len(d); i++ {
		if c := d[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
