package semeval

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/digest"
)

// Identity of the local_decision backend and of this reading of it.
const (
	BackendLocal   = "local_decision"
	ProviderOllama = "ollama_systemone"
	// ProfileVersion names what is checked of a response: the fields, the
	// tolerances and the two confidence definitions. It goes up when the
	// provider's definitions change; a response is never bent to fit.
	ProfileVersion = "ollama-systemone-nimble-v1"
	ParserVersion  = "ollama-systemone-parser-v1"
)

const (
	// maxResponseBytes caps what is read of any response.
	maxResponseBytes = 4 << 20
	// probeSeconds bounds one status call (/api/version, /api/tags, /api/ps).
	probeSeconds = 5
)

var errNotLoopback = errors.New("semeval: the address is not loopback")

// Local is the local_decision backend: it asks an Ollama server on this
// machine and nothing else. It does not start the server, pull a model or
// fall back to another model or provider; when the server or the approved
// model is not there, the evaluation says so and carries no answer.
type Local struct {
	cfg    LocalConfig
	client *http.Client
	slot   chan struct{}
	now    func() time.Time
	// second is the length of a configured second (tests shorten it).
	second time.Duration
}

// NewLocal returns the backend for cfg. The configuration is checked on
// every evaluation, so a backend that may not run can still be built.
func NewLocal(cfg LocalConfig) *Local {
	d := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		// The name in base_url is checked before; this checks where it led.
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			return fmt.Errorf("%w: %s", errNotLoopback, address)
		}
		return nil
	}}
	return &Local{
		cfg: cfg,
		client: &http.Client{
			// No proxy from the environment, and a redirect is an answer to
			// refuse, not a place to go.
			Transport:     &http.Transport{Proxy: nil, DialContext: d.DialContext, MaxIdleConns: 2, IdleConnTimeout: 30 * time.Second},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		slot:   make(chan struct{}, 1),
		now:    time.Now,
		second: time.Second,
	}
}

// Evaluate runs one logical request and returns its record. It does not
// return an error: why there is no answer is part of the record, and a
// failure to run is never turned into a semantic answer.
func (l *Local) Evaluate(ctx context.Context, req Request) Evaluation {
	lang := req.InputLanguagePath
	if lang == "" {
		lang = LanguageOriginal
	}
	ev := Evaluation{
		EvaluationID: req.EvaluationID, DecisionRevision: req.DecisionRevision, BindingDigest: req.BindingDigest,
		Backend: BackendLocal, Provider: ProviderOllama, ProviderProfileVersion: ProfileVersion, ParserVersion: ParserVersion,
		ModelTag: l.cfg.ModelTag, RequestedModel: l.cfg.ModelTag,
		QuestionCatalogVersion: req.QuestionCatalogVersion, DistributionSource: DistributionNative,
		InputLanguagePath: lang, TranslationRef: req.TranslationRef,
	}
	if !l.cfg.Enabled {
		ev.stop(StatusNotRun, AvailDisabled, nil)
		return ev
	}
	if p := l.cfg.Check(); p != nil {
		ev.stop(StatusNotRun, AvailDisabled, p)
		return ev
	}
	body, p := l.cfg.build(req)
	if p != nil {
		ev.stop(StatusNotRun, AvailAvailable, p)
		return ev
	}
	ev.RequestDigest = digest.OfBytes(body).String()

	// One request at a time: the model is one GPU's worth.
	select {
	case l.slot <- struct{}{}:
		defer func() { <-l.slot }()
	case <-ctx.Done():
		ev.stop(StatusNotRun, AvailAvailable, problem(ClassCancelled, "", "cancelled while waiting for the backend"))
		return ev
	}
	start := l.now()
	dctx, cancel := context.WithTimeout(ctx, l.seconds(*l.cfg.LogicalRequestDeadlineSeconds))
	defer cancel()
	l.run(ctx, dctx, &ev, req, body)
	ev.ElapsedMs = l.now().Sub(start).Milliseconds()
	return ev
}

func (l *Local) seconds(n int) time.Duration { return time.Duration(n) * l.second }

type modelEntry struct {
	Name          string `json:"name"`
	Model         string `json:"model"`
	Digest        string `json:"digest"`
	RemoteModel   string `json:"remote_model"`
	RemoteHost    string `json:"remote_host"`
	ContextLength int64  `json:"context_length"`
	SizeVRAM      int64  `json:"size_vram"`
}

type modelList struct {
	Models []modelEntry `json:"models"`
}

func (m modelList) find(tag string) *modelEntry {
	for i := range m.Models {
		if m.Models[i].Name == tag || m.Models[i].Model == tag {
			return &m.Models[i]
		}
	}
	return nil
}

// run qualifies the server (design 10.4), calls it, and checks the answer.
// parent is the caller's context, dctx the same with the request's deadline.
func (l *Local) run(parent, dctx context.Context, ev *Evaluation, req Request, body []byte) {
	approved := normalizeDigest(*l.cfg.ApprovedModelDigest)

	var ver struct {
		Version string `json:"version"`
	}
	if st, av, p := l.probe(parent, dctx, "/api/version", &ver); p != nil {
		ev.stop(st, av, p)
		return
	}
	ev.ServerVersion = ver.Version
	if ver.Version != *l.cfg.ApprovedServerVersion {
		ev.stop(StatusError, AvailDegraded, problem(ClassServerVersionMismatch, "", "server is %q, approved is %q", ver.Version, *l.cfg.ApprovedServerVersion))
		return
	}
	var tags modelList
	if st, av, p := l.probe(parent, dctx, "/api/tags", &tags); p != nil {
		ev.stop(st, av, p)
		return
	}
	installed := tags.find(l.cfg.ModelTag)
	switch {
	case installed == nil:
		ev.stop(StatusError, AvailDegraded, problem(ClassModelNotInstalled, "", "model %q is not installed; the evaluator does not pull it", l.cfg.ModelTag))
		return
	case installed.RemoteModel != "" || installed.RemoteHost != "":
		ev.stop(StatusNotRun, AvailDisabled, problem(ClassPolicyDenied, "REMOTE_MODEL", "model %q is served from a remote host", l.cfg.ModelTag))
		return
	case normalizeDigest(installed.Digest) != approved:
		ev.stop(StatusError, AvailDegraded, problem(ClassModelDigestMismatch, "INSTALLED", "installed digest %q is not the approved one", installed.Digest))
		return
	}

	var raw []byte
	for {
		// A loaded model answers in a fraction of a second; one that has to
		// be loaded first takes up to a minute. Which limit applies is read
		// from the server before each call.
		var ps modelList
		if st, av, p := l.probe(parent, dctx, "/api/ps", &ps); p != nil {
			ev.stop(st, av, p)
			return
		}
		loaded := ps.find(l.cfg.ModelTag)
		if loaded != nil && normalizeDigest(loaded.Digest) != approved {
			ev.stop(StatusError, AvailDegraded, problem(ClassModelDigestMismatch, "LOADED", "loaded digest %q is not the approved one", loaded.Digest))
			return
		}
		isLoaded := loaded != nil
		ev.ModelLoadedBeforeCall = &isLoaded
		limit := l.seconds(*l.cfg.FirstCallTimeoutSeconds)
		if isLoaded {
			limit = l.seconds(*l.cfg.LoadedCallTimeoutSeconds)
		}

		ev.HTTPAttempts++
		status, got, err := l.post(dctx, limit, body)
		retry := false
		switch {
		case err != nil && parent.Err() != nil:
			ev.stop(StatusError, AvailAvailable, problem(ClassCancelled, "", "cancelled"))
			return
		case err != nil && dctx.Err() != nil:
			ev.UsageUnknown = true
			ev.stop(StatusTimedOut, AvailDegraded, problem(ClassTimedOut, "DEADLINE", "no answer within the request deadline"))
			return
		case errors.Is(err, context.DeadlineExceeded):
			ev.UsageUnknown = true
			if retry = ev.HTTPAttempts < l.cfg.MaxHTTPAttemptsPerLogicalRequest; !retry {
				ev.stop(StatusTimedOut, AvailDegraded, problem(ClassTimedOut, "ATTEMPT", "no answer within %s", limit))
				return
			}
		case errors.Is(err, errNotLoopback):
			ev.stop(StatusNotRun, AvailDisabled, problem(ClassPolicyDenied, "NOT_LOOPBACK", "%v", err))
			return
		case err != nil:
			// Not running, refused, reset: the evaluator does not start the
			// server and does not try again.
			ev.stop(StatusError, AvailDegraded, problem(ClassBackendUnavailable, "", "%v", err))
			return
		case status >= 500:
			if retry = ev.HTTPAttempts < l.cfg.MaxHTTPAttemptsPerLogicalRequest; !retry {
				ev.stop(StatusError, AvailDegraded, problem(ClassBackendError, fmt.Sprint(status), "%s", providerMessage(got)))
				return
			}
			if !l.wait(dctx, time.Duration(l.cfg.BackoffInitialMs)*time.Millisecond) {
				ev.stop(StatusError, AvailDegraded, problem(ClassBackendError, fmt.Sprint(status), "%s (no time left to try again)", providerMessage(got)))
				return
			}
		case status != http.StatusOK:
			ev.stop(rejection(status, got))
			return
		}
		if !retry {
			raw = got
			break
		}
	}

	ev.RawResponse = raw
	ev.RawResponseDigest = digest.OfBytes(raw).String()

	// The response names the model that was asked for, whatever answered.
	// What answered is read from the server.
	var ps modelList
	if st, av, p := l.probe(parent, dctx, "/api/ps", &ps); p != nil {
		ev.stop(st, av, p)
		return
	}
	loaded := ps.find(l.cfg.ModelTag)
	if loaded == nil {
		ev.stop(StatusError, AvailDegraded, problem(ClassModelDigestMismatch, "NOT_LISTED", "the model is not listed as loaded after the call; what answered cannot be confirmed"))
		return
	}
	ev.ModelDigest, ev.LoadedContextLength, ev.LoadedSizeVRAM = normalizeDigest(loaded.Digest), loaded.ContextLength, loaded.SizeVRAM
	if ev.ModelDigest != approved {
		ev.stop(StatusError, AvailDegraded, problem(ClassModelDigestMismatch, "LOADED", "loaded digest %q is not the approved one", loaded.Digest))
		return
	}

	res, p := l.cfg.parse(req, raw)
	if p != nil {
		ev.stop(StatusError, AvailDegraded, p)
		return
	}
	ev.ReturnedModel = res.returnedModel
	tokens := res.inputTokens
	mean := float64(tokens) / float64(len(req.Questions))
	over := mean > float64(l.cfg.PreferredPromptTokens)
	ev.UsageInputTokens, ev.MeanPromptTokens, ev.OverPreferredPromptTokens = &tokens, &mean, &over
	if mean > float64(l.cfg.ModelPromptTokenLimit) {
		// The server takes prompts past the model's limit; such an answer is
		// outside what the model was made for.
		ev.stop(StatusError, AvailAvailable, problem(ClassInputTooLarge, "MEAN_PROMPT_TOKENS", "prompts average %.0f tokens, the model's limit is %d", mean, l.cfg.ModelPromptTokenLimit))
		return
	}
	ev.ExecutionStatus, ev.Availability, ev.Answers = StatusCompleted, AvailAvailable, res.answers
}

// rejection classifies a 3xx or 4xx answer. The status decides how it is
// handled (no answer, no second try); the message only chooses the label of
// a 400, and an unknown message gets the general one.
func rejection(status int, body []byte) (string, string, *Problem) {
	msg := providerMessage(body)
	code := fmt.Sprint(status)
	switch {
	case status == http.StatusNotFound:
		return StatusError, AvailDegraded, problem(ClassModelNotInstalled, code, "%s", msg)
	case status == http.StatusRequestEntityTooLarge:
		return StatusError, AvailAvailable, problem(ClassInputTooLarge, code, "%s", msg)
	case status == http.StatusBadRequest && strings.Contains(msg, "exceeds the available context size"):
		return StatusError, AvailAvailable, problem(ClassInputTooLarge, code, "%s", msg)
	case status >= 300 && status < 400:
		return StatusError, AvailDegraded, problem(ClassProviderRejected, code, "the server answered with a redirect; it is not followed")
	}
	return StatusError, AvailAvailable, problem(ClassProviderRejected, code, "%s", msg)
}

// providerMessage is the provider's error text, kept for the record only.
func providerMessage(body []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error != "" {
		return e.Error
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// post sends the request once, bounded by limit and by the deadline of ctx.
func (l *Local) post(ctx context.Context, limit time.Duration, body []byte) (int, []byte, error) {
	actx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	r, err := http.NewRequestWithContext(actx, http.MethodPost, strings.TrimRight(l.cfg.BaseURL, "/")+"/v1/systemone", bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	return l.do(actx, r)
}

func (l *Local) do(ctx context.Context, r *http.Request) (int, []byte, error) {
	resp, err := l.client.Do(r)
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, ctx.Err()
		}
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, ctx.Err()
		}
		return 0, nil, err
	}
	if len(b) > maxResponseBytes {
		return 0, nil, fmt.Errorf("semeval: response is larger than %d bytes", maxResponseBytes)
	}
	return resp.StatusCode, b, nil
}

// probe reads one status endpoint into v. A probe that fails ends the
// evaluation: the returned status, availability and problem say how.
func (l *Local) probe(parent, dctx context.Context, path string, v any) (string, string, *Problem) {
	actx, cancel := context.WithTimeout(dctx, l.seconds(probeSeconds))
	defer cancel()
	r, err := http.NewRequestWithContext(actx, http.MethodGet, strings.TrimRight(l.cfg.BaseURL, "/")+path, nil)
	if err != nil {
		return StatusError, AvailDegraded, problem(ClassBackendUnavailable, path, "%v", err)
	}
	status, body, err := l.do(actx, r)
	switch {
	case err != nil && parent.Err() != nil:
		return StatusError, AvailAvailable, problem(ClassCancelled, "", "cancelled")
	case err != nil && dctx.Err() != nil:
		return StatusTimedOut, AvailDegraded, problem(ClassTimedOut, "DEADLINE", "no answer from %s within the request deadline", path)
	case errors.Is(err, errNotLoopback):
		return StatusNotRun, AvailDisabled, problem(ClassPolicyDenied, "NOT_LOOPBACK", "%v", err)
	case err != nil:
		return StatusError, AvailDegraded, problem(ClassBackendUnavailable, path, "%v", err)
	case status != http.StatusOK:
		return StatusError, AvailDegraded, problem(ClassBackendError, path, "%s answered %d", path, status)
	}
	if err := json.Unmarshal(body, v); err != nil {
		return StatusError, AvailDegraded, problem(ClassContractError, path, "%s did not answer with the expected JSON: %v", path, err)
	}
	return "", "", nil
}

// wait sleeps for d unless the deadline comes first.
func (l *Local) wait(ctx context.Context, d time.Duration) bool {
	if dl, ok := ctx.Deadline(); ok && time.Until(dl) <= d {
		return false
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}
