package semeval

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const approvedDigest = "d99f22c363cea449151cc473887de081b98ca98e8a29b1a8710e09da916f2c79"

// Answers measured on Ollama 0.40.19 with nimble:9b-q4_K_M (L03,
// review_docs/measurements/ollama_nimble_q4_2026-11-29/result_q4.json).
const (
	measuredChoice = `{"type":"choice","choice":"contradicts","probabilities":{"supports":2.484976024172466e-05,"contradicts":0.9987853899558186,"insufficient":0.0011897602839397654},"confidence":0.9981780849337278}`
	measuredNoul   = `{"type":"noul","noul":0.9995289154414893}`
	measuredScore  = `{"type":"score","score":0.006645690911977228,"legend":{"0":"Contradicts the claim","1":"Unrelated or too weak","2":"Partly supports","3":"Fully supports"},"probabilities":{"0":0.9966962800065019,"1":0.00014590292396351852,"2":0.002973663220590367,"3":0.0001841538489443253},"confidence":0.9933543090880228}`
)

func response(tokens int, answers ...string) string {
	return `{"model":"nimble:9b-q4_K_M","answers":{` + strings.Join(answers, ",") + `},"usage":{"input_tokens":` + itoa(tokens) + `,"output_tokens":0}}`
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// fakeOllama answers the four endpoints the adapter uses.
type fakeOllama struct {
	mu      sync.Mutex
	version string
	tags    string
	// loaded says whether /api/ps lists the model before the first
	// inference call; after one it lists psAfter.
	loaded  bool
	psAfter string
	// infer answers POST /v1/systemone; n is the call number from 1.
	infer  func(w http.ResponseWriter, r *http.Request, n int)
	hits   map[string]int
	bodies []string
	header http.Header
}

const (
	psLoaded = `{"models":[{"name":"nimble:9b-q4_K_M","model":"nimble:9b-q4_K_M","size":6319285207,"digest":"` + approvedDigest + `","size_vram":6319285207,"context_length":8194,"runner":"llamacpp"}]}`
	psEmpty  = `{"models":[]}`
	tagsOK   = `{"models":[{"name":"nimble:9b-q4_K_M","model":"nimble:9b-q4_K_M","size":5629111625,"digest":"` + approvedDigest + `","capabilities":["decision"]}]}`
)

func newFake(t *testing.T, infer func(w http.ResponseWriter, r *http.Request, n int)) (*fakeOllama, *httptest.Server) {
	t.Helper()
	f := &fakeOllama{version: "0.40.19", tags: tagsOK, psAfter: psLoaded, infer: infer, hits: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.hits[r.URL.Path]++
		n := f.hits[r.URL.Path]
		inferred := f.hits["/v1/systemone"] > 0
		version, tags, loaded, psAfter := f.version, f.tags, f.loaded, f.psAfter
		f.mu.Unlock()
		switch r.URL.Path {
		case "/api/version":
			io.WriteString(w, `{"version":"`+version+`"}`)
		case "/api/tags":
			io.WriteString(w, tags)
		case "/api/ps":
			switch {
			case inferred:
				io.WriteString(w, psAfter)
			case loaded:
				io.WriteString(w, psLoaded)
			default:
				io.WriteString(w, psEmpty)
			}
		case "/v1/systemone":
			b, _ := io.ReadAll(r.Body)
			f.mu.Lock()
			f.bodies = append(f.bodies, string(b))
			f.header = r.Header.Clone()
			f.mu.Unlock()
			f.infer(w, r, n)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeOllama) calls(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits[path]
}

func (f *fakeOllama) total() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, v := range f.hits {
		n += v
	}
	return n
}

func reply(body string) func(http.ResponseWriter, *http.Request, int) {
	return func(w http.ResponseWriter, _ *http.Request, _ int) { io.WriteString(w, body) }
}

func fail(status int, msg string) func(http.ResponseWriter, *http.Request, int) {
	return func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{"error": msg})
	}
}

// testConfig is the default policy turned on for the fake server, with every
// configured second shortened to 100 ms by testLocal.
func testConfig(base string) LocalConfig {
	c := DefaultLocalConfig()
	c.Enabled, c.CloudDisabledConfirmed, c.BaseURL = true, true, base
	first, loaded, deadline := 20, 3, 30
	c.FirstCallTimeoutSeconds, c.LoadedCallTimeoutSeconds, c.LogicalRequestDeadlineSeconds = &first, &loaded, &deadline
	c.BackoffInitialMs = 10
	return c
}

func testLocal(c LocalConfig) *Local {
	l := NewLocal(c)
	l.second = 100 * time.Millisecond
	return l
}

var (
	relationQ = Question{ID: "relation_01", Type: TypeChoice, ClaimRef: "claim-1@1", EvidenceRefs: []string{"E-1"},
		Instructions: "Decide whether state.evidence supports state.claim. A document that says what should happen is not a test that it happens.",
		Options: []Option{{"supports", "Confirms the claim under the same conditions."}, {"contradicts", "Shows the claim is false."},
			{"insufficient", "Cannot decide from this evidence."}},
		Abstain: "insufficient"}
	premiseQ = Question{ID: "missing_premise_01", Type: TypeNoul, ClaimRef: "claim-1@1",
		Instructions: "Does the conclusion need a premise that the evidence does not establish?"}
	fitQ = Question{ID: "fit", Type: TypeScore, Instructions: "How well does the evidence support the claim?",
		Levels: []string{"Contradicts the claim", "Unrelated or too weak", "Partly supports", "Fully supports"}}
)

func testRequest(qs ...Question) Request {
	return Request{EvaluationID: "ev-1", DecisionRevision: "dec-1@3", BindingDigest: "sha256:b", QuestionCatalogVersion: "evidence-questions-v1",
		State:     json.RawMessage(`{"claim": "All unit tests pass.", "evidence": "ok engine; FAIL router <TestRouteFallback>"}`),
		Questions: qs, FixtureKind: "synthetic"}
}

func wantStop(t *testing.T, ev Evaluation, status, availability, class, detail string) {
	t.Helper()
	got := ""
	if ev.ErrorClass != nil {
		got = *ev.ErrorClass
	}
	if ev.ExecutionStatus != status || ev.Availability != availability || got != class || (detail != "" && ev.ErrorDetail != detail) {
		t.Fatalf("got %s + %s, %s/%s (%s); want %s + %s, %s/%s", ev.ExecutionStatus, ev.Availability, got, ev.ErrorDetail, ev.ErrorMessage,
			status, availability, class, detail)
	}
	if ev.Answers != nil {
		t.Fatalf("a %s evaluation carries answers: %+v", status, ev.Answers)
	}
}

// AT-15, ALT-04: the three answer types as the provider really returns them.
func TestMeasuredAnswersAreAccepted(t *testing.T) {
	f, srv := newFake(t, reply(response(1289, `"relation_01":`+measuredChoice, `"missing_premise_01":`+measuredNoul, `"fit":`+measuredScore)))
	c := testConfig(srv.URL)
	c.AllowedQuestionTypes = []QuestionType{TypeChoice, TypeNoul, TypeScore}
	ev := testLocal(c).Evaluate(context.Background(), testRequest(relationQ, premiseQ, fitQ))
	if !ev.Completed() || ev.Availability != AvailAvailable || ev.ErrorClass != nil {
		t.Fatalf("not completed: %s %s %v %s", ev.ExecutionStatus, ev.Availability, ev.ErrorClass, ev.ErrorMessage)
	}
	if len(ev.Answers) != 3 {
		t.Fatalf("answers: %+v", ev.Answers)
	}
	ch, noul, score := ev.Answers[0], ev.Answers[1], ev.Answers[2]
	if ch.ChoiceRaw != "contradicts" || ch.ProbabilitiesRaw["contradicts"] != 0.9987853899558186 || *ch.ConfidenceRaw != 0.9981780849337278 ||
		ch.ConfidenceDefinitionID != DefPMaxMargin || ch.ClaimRef != "claim-1@1" || len(ch.TiedOptions) != 0 {
		t.Fatalf("choice: %+v", ch)
	}
	// The provider gives a Noul one probability and no confidence; none is made.
	if *noul.NoulRaw != 0.9995289154414893 || noul.ConfidenceRaw != nil || noul.ConfidenceDefinitionID != "" || noul.ProbabilitiesRaw != nil {
		t.Fatalf("noul: %+v", noul)
	}
	if *score.ScoreRaw != 0.006645690911977228 || score.ConfidenceDefinitionID != DefArgmaxDistance || len(score.ProbabilitiesRaw) != 4 {
		t.Fatalf("score: %+v", score)
	}
	if ev.ServerVersion != "0.40.19" || ev.ModelDigest != approvedDigest || ev.LoadedContextLength != 8194 || ev.LoadedSizeVRAM != 6319285207 {
		t.Fatalf("server facts: %+v", ev)
	}
	if *ev.UsageInputTokens != 1289 || *ev.MeanPromptTokens != 1289.0/3 || *ev.OverPreferredPromptTokens || ev.HTTPAttempts != 1 || *ev.ModelLoadedBeforeCall {
		t.Fatalf("usage: tokens %d mean %v attempts %d", *ev.UsageInputTokens, *ev.MeanPromptTokens, ev.HTTPAttempts)
	}
	if string(ev.RawResponse) == "" || !strings.HasPrefix(ev.RawResponseDigest, "sha256:") || !strings.HasPrefix(ev.RequestDigest, "sha256:") {
		t.Fatal("raw response or digests missing")
	}

	// What was sent: the questions in the caller's order, each type's own
	// criteria shape, text unescaped, no credentials.
	want := `{"model":"nimble:9b-q4_K_M","state":{"claim":"All unit tests pass.","evidence":"ok engine; FAIL router <TestRouteFallback>"},"questions":{` +
		`"relation_01":{"type":"choice","instructions":"Decide whether state.evidence supports state.claim. A document that says what should happen is not a test that it happens.",` +
		`"criteria":{"supports":"Confirms the claim under the same conditions.","contradicts":"Shows the claim is false.","insufficient":"Cannot decide from this evidence."}},` +
		`"missing_premise_01":{"type":"noul","instructions":"Does the conclusion need a premise that the evidence does not establish?"},` +
		`"fit":{"type":"score","instructions":"How well does the evidence support the claim?","criteria":["Contradicts the claim","Unrelated or too weak","Partly supports","Fully supports"]}}}`
	if f.bodies[0] != want {
		t.Fatalf("sent\n%s\nwant\n%s", f.bodies[0], want)
	}
	if f.header.Get("Authorization") != "" || f.header.Get("Content-Type") != "application/json" {
		t.Fatalf("headers: %v", f.header)
	}

	// The record in the internal form: a value the backend did not give is
	// null, and every answer is uncalibrated shadow material.
	var rec struct {
		Answers []map[string]any `json:"answers"`
	}
	b, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	n := rec.Answers[1]
	if v, ok := n["noul_label"]; !ok || v != nil {
		t.Fatalf("noul_label must be present and null: %v", n)
	}
	if v, ok := n["confidence_raw"]; !ok || v != nil {
		t.Fatalf("a noul has no confidence: %v", n)
	}
	if n["calibration_status"] != "UNCALIBRATED" || n["usable_for"].([]any)[0] != "SHADOW_ANALYSIS" || n["fixture_kind"] != "synthetic" {
		t.Fatalf("answer record: %v", n)
	}
	if _, ok := rec.Answers[0]["probability_correct"]; ok {
		t.Fatal("the record has a probability of being correct")
	}
}

// AT-17: turned off is NOT_RUN + DISABLED and touches nothing.
func TestDisabledMakesNoCall(t *testing.T) {
	f, srv := newFake(t, reply(response(100)))
	c := testConfig(srv.URL)
	c.Enabled = false
	ev := testLocal(c).Evaluate(context.Background(), testRequest(relationQ))
	wantStop(t, ev, StatusNotRun, AvailDisabled, "", "")
	if f.total() != 0 {
		t.Fatalf("a disabled backend made %d calls", f.total())
	}
}

// AT-24, ALT-01: a configuration that may not run makes no call at all, not
// even a status probe.
func TestPolicyRefusalsMakeNoCall(t *testing.T) {
	f, srv := newFake(t, reply(response(100)))
	str := func(s string) *string { return &s }
	cases := []struct {
		name          string
		change        func(*LocalConfig)
		class, detail string
	}{
		{"address off this machine", func(c *LocalConfig) { c.BaseURL = "http://192.0.2.10:11434" }, ClassPolicyDenied, "NOT_LOOPBACK"},
		{"host name", func(c *LocalConfig) { c.BaseURL = "http://ollama.example.com" }, ClassPolicyDenied, "NOT_LOOPBACK"},
		{"https", func(c *LocalConfig) { c.BaseURL = "https://127.0.0.1:11434" }, ClassPolicyDenied, "BASE_URL"},
		{"credentials in url", func(c *LocalConfig) { c.BaseURL = "http://u:p@127.0.0.1:11434" }, ClassPolicyDenied, "BASE_URL"},
		{"cloud tag", func(c *LocalConfig) { c.ModelTag = "nimble:cloud" }, ClassPolicyDenied, "CLOUD_TAG"},
		{"cloud suffix", func(c *LocalConfig) { c.ModelTag = "clef:120b-cloud" }, ClassPolicyDenied, "CLOUD_TAG"},
		{"cloud not confirmed off", func(c *LocalConfig) { c.CloudDisabledConfirmed = false }, ClassPolicyDenied, "CLOUD_NOT_CONFIRMED_OFF"},
		{"paid fallback", func(c *LocalConfig) { c.PaidRemoteFallback = true }, ClassPolicyDenied, "PAID_REMOTE_FALLBACK"},
		{"model pull", func(c *LocalConfig) { c.AllowModelPull = true }, ClassPolicyDenied, "MODEL_PULL"},
		{"silent truncation", func(c *LocalConfig) { c.AllowSilentTruncation = true }, ClassPolicyDenied, "SILENT_TRUNCATION"},
		{"no approved digest", func(c *LocalConfig) { c.ApprovedModelDigest = nil }, ClassConfigIncomplete, "APPROVED_MODEL_DIGEST"},
		{"no approved version", func(c *LocalConfig) { c.ApprovedServerVersion = nil }, ClassConfigIncomplete, "APPROVED_SERVER_VERSION"},
		{"no time limit", func(c *LocalConfig) { c.LoadedCallTimeoutSeconds = nil }, ClassConfigIncomplete, "TIME_LIMIT"},
		{"limit above the provider's", func(c *LocalConfig) { c.MaxRequestUTF8Bytes = 70000 }, ClassConfigIncomplete, "LIMIT"},
		{"another confidence definition", func(c *LocalConfig) {
			c.ConfidenceDefinitionIDs = map[string]string{"choice": "entropy-v1", "score": DefArgmaxDistance}
		},
			ClassConfigIncomplete, "CONFIDENCE_DEFINITION"},
		{"translator not built", func(c *LocalConfig) { c.Translation.Source = str(TranslationLocalModel) }, ClassConfigIncomplete, "TRANSLATION"},
	}
	for _, tc := range cases {
		c := testConfig(srv.URL)
		tc.change(&c)
		ev := testLocal(c).Evaluate(context.Background(), testRequest(relationQ))
		t.Run(tc.name, func(t *testing.T) { wantStop(t, ev, StatusNotRun, AvailDisabled, tc.class, tc.detail) })
	}
	if f.total() != 0 {
		t.Fatalf("refused configurations made %d calls", f.total())
	}
	if p := DefaultLocalConfig().Check(); p == nil || p.Detail != "CLOUD_NOT_CONFIRMED_OFF" {
		t.Fatalf("the default policy must wait for the owner's cloud confirmation: %v", p)
	}
}

// AT-24, ALT-02, ALT-03: what the server says about itself is checked before
// any inference call.
func TestQualificationStopsBeforeInference(t *testing.T) {
	cases := []struct {
		name                        string
		change                      func(*fakeOllama)
		status, availability, class string
		detail                      string
	}{
		{"another server version", func(f *fakeOllama) { f.version = "0.41.0" }, StatusError, AvailDegraded, ClassServerVersionMismatch, ""},
		{"model not installed", func(f *fakeOllama) { f.tags = `{"models":[]}` }, StatusError, AvailDegraded, ClassModelNotInstalled, ""},
		{"another installed digest", func(f *fakeOllama) { f.tags = strings.Replace(tagsOK, approvedDigest, strings.Repeat("0", 64), 1) },
			StatusError, AvailDegraded, ClassModelDigestMismatch, "INSTALLED"},
		{"localhost relays a remote model", func(f *fakeOllama) {
			f.tags = strings.Replace(tagsOK, `"capabilities"`, `"remote_host":"https://ollama.example.com","remote_model":"nimble:9b","capabilities"`, 1)
		}, StatusNotRun, AvailDisabled, ClassPolicyDenied, "REMOTE_MODEL"},
		{"malformed tag list", func(f *fakeOllama) { f.tags = `<html>` }, StatusError, AvailDegraded, ClassContractError, "/api/tags"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, srv := newFake(t, reply(response(100, `"relation_01":`+measuredChoice)))
			tc.change(f)
			ev := testLocal(testConfig(srv.URL)).Evaluate(context.Background(), testRequest(relationQ))
			wantStop(t, ev, tc.status, tc.availability, tc.class, tc.detail)
			if f.calls("/v1/systemone") != 0 || ev.HTTPAttempts != 0 {
				t.Fatalf("%d inference calls", f.calls("/v1/systemone"))
			}
		})
	}
}

// Rule 13, ALT-03: the answer of a model that is not the approved one is
// thrown away. The name in the response proves nothing: it is the request's.
func TestAnswerOfAnotherLoadedModelIsDiscarded(t *testing.T) {
	for name, after := range map[string]string{
		"LOADED":     strings.Replace(psLoaded, approvedDigest, strings.Repeat("1", 64), 1),
		"NOT_LISTED": psEmpty,
	} {
		t.Run(name, func(t *testing.T) {
			f, srv := newFake(t, reply(response(100, `"relation_01":`+measuredChoice)))
			f.psAfter = after
			ev := testLocal(testConfig(srv.URL)).Evaluate(context.Background(), testRequest(relationQ))
			wantStop(t, ev, StatusError, AvailDegraded, ClassModelDigestMismatch, name)
			if len(ev.RawResponse) == 0 {
				t.Fatal("the raw response is kept for the record")
			}
		})
	}
}

// AT-35: the server does not refuse a one-option Choice (it answers with
// probability 1), so a bad question is refused before it is sent.
func TestBadRequestsAreNotSent(t *testing.T) {
	f, srv := newFake(t, reply(response(100)))
	with := func(q Question, change func(*Question)) Question {
		q.Options = append([]Option{}, q.Options...)
		change(&q)
		return q
	}
	big := `{"evidence":"` + strings.Repeat("=== RUN TestTask --- PASS ", 200) + `"}`
	cases := []struct {
		name          string
		req           Request
		class, detail string
	}{
		{"one option", testRequest(with(relationQ, func(q *Question) { q.Options = q.Options[2:] })), ClassInvalidRequest, "OPTION_COUNT"},
		{"same option twice", testRequest(with(relationQ, func(q *Question) { q.Options[1].Label = "supports" })), ClassInvalidRequest, "DUPLICATE_OPTION"},
		{"no way to abstain", testRequest(with(relationQ, func(q *Question) { q.Abstain = "" })), ClassInvalidRequest, "NO_ABSTAIN_OPTION"},
		{"noul with one side described", testRequest(with(premiseQ, func(q *Question) { q.NoulTrue = "A premise is missing." })), ClassInvalidRequest, "NOUL_CRITERIA"},
		{"noul with options", testRequest(with(premiseQ, func(q *Question) { q.Options = relationQ.Options })), ClassInvalidRequest, "MIXED_TYPE_FIELDS"},
		{"same id twice", testRequest(relationQ, relationQ), ClassInvalidRequest, "DUPLICATE_QUESTION_ID"},
		{"no instructions", testRequest(with(relationQ, func(q *Question) { q.Instructions = " " })), ClassInvalidRequest, "INSTRUCTIONS"},
		{"no question", testRequest(), ClassInvalidRequest, "NO_QUESTIONS"},
		{"empty state", func() Request { r := testRequest(relationQ); r.State = json.RawMessage(`{}`); return r }(), ClassInvalidRequest, "STATE"},
		{"state is a number", func() Request { r := testRequest(relationQ); r.State = json.RawMessage(`3`); return r }(), ClassInvalidRequest, "STATE"},
		{"score while scores are off", testRequest(fitQ), ClassPolicyDenied, "QUESTION_TYPE_NOT_ALLOWED"},
		{"five questions", testRequest(relationQ, with(relationQ, func(q *Question) { q.ID = "b" }), with(relationQ, func(q *Question) { q.ID = "c" }),
			with(relationQ, func(q *Question) { q.ID = "d" }), with(relationQ, func(q *Question) { q.ID = "e" })), ClassInputTooLarge, "QUESTION_COUNT"},
		{"state over the byte limit", func() Request { r := testRequest(relationQ); r.State = json.RawMessage(big); return r }(), ClassInputTooLarge, "STATE_BYTES"},
		// AT-34: nobody translates here, so Korean is not sent, whether it
		// is in the state, written as an escape, or in a question.
		{"korean state", func() Request {
			r := testRequest(relationQ)
			r.State = json.RawMessage(`{"claim":"모든 단위 시험이 통과한다."}`)
			return r
		}(), ClassLanguagePath, "HANGUL"},
		{"escaped korean state", func() Request {
			r := testRequest(relationQ)
			r.State = json.RawMessage(`{"claim":"모든 tests pass"}`)
			return r
		}(), ClassLanguagePath, "HANGUL"},
		{"korean instructions", testRequest(with(relationQ, func(q *Question) { q.Instructions = "근거가 주장을 뒷받침하는가?" })), ClassLanguagePath, "HANGUL"},
		{"translated without a translator", func() Request {
			r := testRequest(relationQ)
			r.InputLanguagePath = LanguageTranslated
			r.TranslationRef = "tr-1"
			return r
		}(),
			ClassInvalidRequest, "TRANSLATION_REF"},
	}
	for _, tc := range cases {
		ev := testLocal(testConfig(srv.URL)).Evaluate(context.Background(), tc.req)
		t.Run(tc.name, func(t *testing.T) { wantStop(t, ev, StatusNotRun, AvailAvailable, tc.class, tc.detail) })
	}
	if f.total() != 0 {
		t.Fatalf("refused requests made %d calls", f.total())
	}
}

// AT-16, AT-35, ALT-05, ALT-06: a response that breaks the contract leaves no
// answer, is not repaired and is not asked for again.
func TestBrokenResponsesAreRejectedWhole(t *testing.T) {
	good := `"missing_premise_01":` + measuredNoul
	choice := func(body string) string { return response(400, `"relation_01":`+body, good) }
	cases := []struct {
		name, body    string
		class, detail string
	}{
		{"answer missing", response(400, good), ClassContractError, "MISSING_ANSWER"},
		{"answer nobody asked for", response(400, `"relation_01":`+measuredChoice, good, `"extra":`+measuredNoul), ClassContractError, "UNEXPECTED_ANSWER"},
		{"another type", choice(measuredNoul), ClassContractError, "TYPE_MISMATCH"},
		{"option missing from the distribution", choice(`{"type":"choice","choice":"contradicts","probabilities":{"supports":0.001,"contradicts":0.999},"confidence":0.9985}`),
			ClassContractError, "INCOMPLETE_DISTRIBUTION"},
		{"null probability", choice(`{"type":"choice","choice":"contradicts","probabilities":{"supports":null,"contradicts":0.999,"insufficient":0.001},"confidence":0.9985}`),
			ClassContractError, "INCOMPLETE_DISTRIBUTION"},
		{"option that was not asked", choice(`{"type":"choice","choice":"contradicts","probabilities":{"supports":0.001,"contradicts":0.998,"insufficient":0.001,"conflicting":0},"confidence":0.997}`),
			ClassContractError, "UNEXPECTED_OPTION"},
		{"NaN", choice(`{"type":"choice","choice":"contradicts","probabilities":{"supports":NaN,"contradicts":0.999,"insufficient":0.001},"confidence":0.9985}`),
			ClassContractError, "MALFORMED_RESPONSE"},
		{"probability above one", choice(`{"type":"choice","choice":"contradicts","probabilities":{"supports":-0.2,"contradicts":1.2,"insufficient":0},"confidence":1}`),
			ClassContractError, "PROBABILITY_RANGE"},
		{"sum off", choice(`{"type":"choice","choice":"contradicts","probabilities":{"supports":0.1,"contradicts":0.8,"insufficient":0.05},"confidence":0.7}`),
			ClassContractError, "PROBABILITY_SUM"},
		{"choice is not the most probable", choice(`{"type":"choice","choice":"supports","probabilities":{"supports":0.1,"contradicts":0.8,"insufficient":0.1},"confidence":0.7}`),
			ClassContractError, "CHOICE_NOT_ARGMAX"},
		{"choice outside the options", choice(`{"type":"choice","choice":"maybe","probabilities":{"supports":0.1,"contradicts":0.8,"insufficient":0.1},"confidence":0.7}`),
			ClassContractError, "CHOICE_NOT_ARGMAX"},
		{"no confidence", choice(`{"type":"choice","choice":"contradicts","probabilities":{"supports":0.1,"contradicts":0.8,"insufficient":0.1}}`),
			ClassContractError, "MISSING_FIELD"},
		// The model page's example: (0.984, 0.011, 0.005) with the entropy
		// confidence 0.918. Under this profile the value would be 0.976, so
		// the definition has changed and the answer is set aside as it is.
		{"confidence of another definition", choice(`{"type":"choice","choice":"contradicts","probabilities":{"supports":0.011,"contradicts":0.984,"insufficient":0.005},"confidence":0.918}`),
			ClassConfidenceDefinition, DefPMaxMargin},
		{"confidence off by 1e-4", choice(`{"type":"choice","choice":"contradicts","probabilities":{"supports":0.1,"contradicts":0.8,"insufficient":0.1},"confidence":0.7001}`),
			ClassConfidenceDefinition, DefPMaxMargin},
		{"noul outside 0–1", response(400, `"relation_01":`+measuredChoice, `"missing_premise_01":{"type":"noul","noul":1.5}`), ClassContractError, "PROBABILITY_RANGE"},
		{"noul missing", response(400, `"relation_01":`+measuredChoice, `"missing_premise_01":{"type":"noul"}`), ClassContractError, "MISSING_FIELD"},
		{"no usage", `{"model":"nimble:9b-q4_K_M","answers":{"relation_01":` + measuredChoice + `,` + good + `}}`, ClassContractError, "USAGE_MISSING"},
		{"not JSON", `<html>busy</html>`, ClassContractError, "MALFORMED_RESPONSE"},
		{"two documents", response(400, `"relation_01":`+measuredChoice, good) + `{}`, ClassContractError, "MALFORMED_RESPONSE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, srv := newFake(t, reply(tc.body))
			ev := testLocal(testConfig(srv.URL)).Evaluate(context.Background(), testRequest(relationQ, premiseQ))
			wantStop(t, ev, StatusError, AvailDegraded, tc.class, tc.detail)
			if f.calls("/v1/systemone") != 1 {
				t.Fatalf("a broken response was asked for %d times", f.calls("/v1/systemone"))
			}
			if string(ev.RawResponse) != tc.body {
				t.Fatal("the raw response is not kept as received")
			}
		})
	}
}

func TestBrokenScoresAreRejected(t *testing.T) {
	cases := []struct{ name, body, class, detail string }{
		{"legend of another rubric", strings.Replace(measuredScore, "Partly supports", "Mostly supports", 1), ClassContractError, "LEGEND"},
		{"level missing", strings.Replace(measuredScore, `,"3":0.0001841538489443253`, "", 1), ClassContractError, "INCOMPLETE_DISTRIBUTION"},
		{"score is not the weighted level", strings.Replace(measuredScore, `"score":0.006645690911977228`, `"score":0.5`, 1), ClassContractError, "SCORE_EXPECTATION"},
		{"score outside the levels", strings.Replace(measuredScore, `"score":0.006645690911977228`, `"score":3.5`, 1), ClassContractError, "SCORE_RANGE"},
		// Any value other than the observed formula's is a changed definition.
		{"confidence of another definition", strings.Replace(measuredScore, `"confidence":0.9933543090880228`, `"confidence":0.9959`, 1), ClassConfidenceDefinition, DefArgmaxDistance},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, srv := newFake(t, reply(response(277, `"fit":`+tc.body)))
			c := testConfig(srv.URL)
			c.AllowedQuestionTypes = []QuestionType{TypeScore}
			wantStop(t, testLocal(c).Evaluate(context.Background(), testRequest(fitQ)), StatusError, AvailDegraded, tc.class, tc.detail)
		})
	}
}

// A tie is kept as a tie; the choice may be any of the tied options.
func TestTiedChoiceKeepsTheTie(t *testing.T) {
	_, srv := newFake(t, reply(response(300, `"relation_01":{"type":"choice","choice":"supports","probabilities":{"supports":0.5,"contradicts":0.5,"insufficient":0},"confidence":0.25}`)))
	ev := testLocal(testConfig(srv.URL)).Evaluate(context.Background(), testRequest(relationQ))
	if !ev.Completed() || strings.Join(ev.Answers[0].TiedOptions, ",") != "supports,contradicts" {
		t.Fatalf("%s %s: %+v", ev.ExecutionStatus, ev.ErrorMessage, ev.Answers)
	}
}

// AT-17, AT-35, ALT-07, ALT-09: what the provider refuses stays refused. The
// status codes and messages are the ones observed on 0.40.19.
func TestProviderRejections(t *testing.T) {
	cases := []struct {
		name                string
		status              int
		msg                 string
		availability, class string
	}{
		{"prompt longer than the context", 400, "request (8465 tokens) exceeds the available context size (8448 tokens), try increasing it", AvailAvailable, ClassInputTooLarge},
		{"text and schema over 64 KiB", 413, "text and schema must not exceed 64 KiB", AvailAvailable, ClassInputTooLarge},
		{"another 400", 400, "state must not be empty", AvailAvailable, ClassProviderRejected},
		{"model gone", 404, "model 'nimble:9b-q4_K_M' not found", AvailDegraded, ClassModelNotInstalled},
		{"cloud is off", 403, "ollama cloud is disabled: remote model is unavailable", AvailAvailable, ClassProviderRejected},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, srv := newFake(t, fail(tc.status, tc.msg))
			ev := testLocal(testConfig(srv.URL)).Evaluate(context.Background(), testRequest(relationQ))
			wantStop(t, ev, StatusError, tc.availability, tc.class, itoa(tc.status))
			if f.calls("/v1/systemone") != 1 || ev.ErrorMessage != tc.msg {
				t.Fatalf("calls %d, message %q", f.calls("/v1/systemone"), ev.ErrorMessage)
			}
		})
	}
}

// AT-35: the server accepts prompts past the model's 8,192 tokens (it refuses
// at 8,448). Such an answer is not used.
func TestPromptsPastTheModelLimitAreNotUsed(t *testing.T) {
	_, srv := newFake(t, reply(response(8400, `"relation_01":`+measuredChoice)))
	ev := testLocal(testConfig(srv.URL)).Evaluate(context.Background(), testRequest(relationQ))
	wantStop(t, ev, StatusError, AvailAvailable, ClassInputTooLarge, "MEAN_PROMPT_TOKENS")
	if *ev.MeanPromptTokens != 8400 || !*ev.OverPreferredPromptTokens {
		t.Fatalf("mean %v", *ev.MeanPromptTokens)
	}

	// Past the preferred length but inside the limit: used, and marked.
	_, srv = newFake(t, reply(response(4400, `"relation_01":`+measuredChoice, `"missing_premise_01":`+measuredNoul)))
	ev = testLocal(testConfig(srv.URL)).Evaluate(context.Background(), testRequest(relationQ, premiseQ))
	if !ev.Completed() || *ev.MeanPromptTokens != 2200 || !*ev.OverPreferredPromptTokens {
		t.Fatalf("%s mean %v over %v", ev.ExecutionStatus, *ev.MeanPromptTokens, *ev.OverPreferredPromptTokens)
	}
}

// AT-17: a server error is tried once more, and only once.
func TestServerErrorIsRetriedOnce(t *testing.T) {
	f, srv := newFake(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			fail(500, "out of memory")(w, r, n)
			return
		}
		io.WriteString(w, response(323, `"relation_01":`+measuredChoice))
	})
	ev := testLocal(testConfig(srv.URL)).Evaluate(context.Background(), testRequest(relationQ))
	if !ev.Completed() || ev.HTTPAttempts != 2 || f.calls("/v1/systemone") != 2 {
		t.Fatalf("%s after %d attempts: %s", ev.ExecutionStatus, ev.HTTPAttempts, ev.ErrorMessage)
	}

	f, srv = newFake(t, fail(503, "busy"))
	ev = testLocal(testConfig(srv.URL)).Evaluate(context.Background(), testRequest(relationQ))
	wantStop(t, ev, StatusError, AvailDegraded, ClassBackendError, "503")
	if f.calls("/v1/systemone") != 2 {
		t.Fatalf("%d calls", f.calls("/v1/systemone"))
	}

	// One attempt allowed: no second call.
	f, srv = newFake(t, fail(500, "out of memory"))
	c := testConfig(srv.URL)
	c.MaxHTTPAttemptsPerLogicalRequest = 1
	wantStop(t, testLocal(c).Evaluate(context.Background(), testRequest(relationQ)), StatusError, AvailDegraded, ClassBackendError, "500")
	if f.calls("/v1/systemone") != 1 {
		t.Fatalf("%d calls", f.calls("/v1/systemone"))
	}
}

// AT-17: a server that is not running is an error of the backend, not an
// "insufficient" answer, and nothing is started or tried again.
func TestServerNotRunning(t *testing.T) {
	_, srv := newFake(t, reply(response(100)))
	base := srv.URL
	srv.Close()
	ev := testLocal(testConfig(base)).Evaluate(context.Background(), testRequest(relationQ))
	wantStop(t, ev, StatusError, AvailDegraded, ClassBackendUnavailable, "/api/version")
	if ev.HTTPAttempts != 0 {
		t.Fatalf("%d inference attempts", ev.HTTPAttempts)
	}
}

func hang(w http.ResponseWriter, r *http.Request, _ int) {
	select {
	case <-r.Context().Done():
	case <-time.After(5 * time.Second):
	}
}

// AT-17: a loaded model that does not answer within its limit is a timeout.
// Usage is unknown: the provider may have done the work.
func TestLoadedModelTimesOut(t *testing.T) {
	f, srv := newFake(t, hang)
	f.loaded = true
	start := time.Now()
	ev := testLocal(testConfig(srv.URL)).Evaluate(context.Background(), testRequest(relationQ))
	wantStop(t, ev, StatusTimedOut, AvailDegraded, ClassTimedOut, "ATTEMPT")
	if !ev.UsageUnknown || ev.HTTPAttempts != 2 || !*ev.ModelLoadedBeforeCall {
		t.Fatalf("usage unknown %v, attempts %d", ev.UsageUnknown, ev.HTTPAttempts)
	}
	// Two attempts of 0.3 s, far below the 2 s a loading call may take.
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("took %s: the loaded-call limit was not applied", d)
	}
}

// The limit of a call depends on whether the model has to be loaded first: a
// slow answer that is fine for a loading call is too slow for a loaded one.
func TestLoadingCallGetsTheLongLimit(t *testing.T) {
	slow := func(w http.ResponseWriter, r *http.Request, _ int) {
		time.Sleep(600 * time.Millisecond)
		io.WriteString(w, response(323, `"relation_01":`+measuredChoice))
	}
	_, srv := newFake(t, slow)
	ev := testLocal(testConfig(srv.URL)).Evaluate(context.Background(), testRequest(relationQ))
	if !ev.Completed() || ev.HTTPAttempts != 1 || *ev.ModelLoadedBeforeCall {
		t.Fatalf("%s after %d attempts: %s", ev.ExecutionStatus, ev.HTTPAttempts, ev.ErrorMessage)
	}
}

// The whole request has its own deadline, whatever the attempts have left.
func TestRequestDeadline(t *testing.T) {
	_, srv := newFake(t, hang)
	c := testConfig(srv.URL)
	deadline := 5
	c.LogicalRequestDeadlineSeconds = &deadline
	ev := testLocal(c).Evaluate(context.Background(), testRequest(relationQ))
	wantStop(t, ev, StatusTimedOut, AvailDegraded, ClassTimedOut, "DEADLINE")
	if ev.HTTPAttempts != 1 || !ev.UsageUnknown {
		t.Fatalf("attempts %d", ev.HTTPAttempts)
	}
}

func TestCallerCancels(t *testing.T) {
	_, srv := newFake(t, hang)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	ev := testLocal(testConfig(srv.URL)).Evaluate(ctx, testRequest(relationQ))
	wantStop(t, ev, StatusError, AvailAvailable, ClassCancelled, "")
}

// AT-24: a redirect is not followed, so a local server cannot hand the
// request to another host.
func TestRedirectIsNotFollowed(t *testing.T) {
	elsewhere, other := newFake(t, reply(response(323, `"relation_01":`+measuredChoice)))
	f, srv := newFake(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		http.Redirect(w, r, other.URL+"/v1/systemone", http.StatusTemporaryRedirect)
	})
	ev := testLocal(testConfig(srv.URL)).Evaluate(context.Background(), testRequest(relationQ))
	wantStop(t, ev, StatusError, AvailDegraded, ClassProviderRejected, "307")
	if elsewhere.total() != 0 || f.calls("/v1/systemone") != 1 {
		t.Fatalf("the redirect target got %d calls", elsewhere.total())
	}
}

// One request at a time reaches the server.
func TestOneRequestAtATime(t *testing.T) {
	var mu sync.Mutex
	active, peak := 0, 0
	_, srv := newFake(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		mu.Lock()
		active++
		if active > peak {
			peak = active
		}
		mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		active--
		mu.Unlock()
		io.WriteString(w, response(323, `"relation_01":`+measuredChoice))
	})
	l := testLocal(testConfig(srv.URL))
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ev := l.Evaluate(context.Background(), testRequest(relationQ)); !ev.Completed() {
				t.Errorf("%s: %s", ev.ExecutionStatus, ev.ErrorMessage)
			}
		}()
	}
	wg.Wait()
	if peak != 1 {
		t.Fatalf("%d requests were at the server at once", peak)
	}
}

// The request digest is of the bytes sent: the same questions in another
// order, or the same options in another order, are another request.
func TestRequestDigestFollowsOrder(t *testing.T) {
	c := testConfig("http://127.0.0.1:11434")
	a, p := c.build(testRequest(relationQ, premiseQ))
	b, p2 := c.build(testRequest(premiseQ, relationQ))
	swapped := relationQ
	swapped.Options = []Option{relationQ.Options[1], relationQ.Options[0], relationQ.Options[2]}
	d, p3 := c.build(testRequest(swapped, premiseQ))
	if p != nil || p2 != nil || p3 != nil {
		t.Fatal(p, p2, p3)
	}
	if string(a) == string(b) || string(a) == string(d) {
		t.Fatal("order does not show in the request")
	}
	again, _ := c.build(testRequest(relationQ, premiseQ))
	if string(a) != string(again) {
		t.Fatal("the same request serializes differently")
	}
}
