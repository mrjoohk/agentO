package semeval

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"strconv"
)

// wire forms of a /v1/systemone response. Pointers tell a missing field
// from a zero.
type wireResponse struct {
	Model   *string                    `json:"model"`
	Answers map[string]json.RawMessage `json:"answers"`
	Usage   *struct {
		InputTokens *int64 `json:"input_tokens"`
	} `json:"usage"`
}

type wireAnswer struct {
	Type          *string             `json:"type"`
	Choice        *string             `json:"choice"`
	Probabilities map[string]*float64 `json:"probabilities"`
	Confidence    *float64            `json:"confidence"`
	Noul          *float64            `json:"noul"`
	Score         *float64            `json:"score"`
	Legend        map[string]string   `json:"legend"`
}

// parsed is a checked response.
type parsed struct {
	answers       []Answer
	returnedModel *string
	inputTokens   int64
}

// parse checks a response against the request it answers (design 10.7,
// rules 1–3 and 9–12). One bad answer rejects the whole response; nothing is
// repaired, renormalized or filled in.
func (c LocalConfig) parse(req Request, raw []byte) (parsed, *Problem) {
	bad := func(detail, format string, a ...any) (parsed, *Problem) {
		return parsed{}, problem(ClassContractError, detail, format, a...)
	}
	var w wireResponse
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&w); err != nil {
		return bad("MALFORMED_RESPONSE", "response is not the expected JSON: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return bad("MALFORMED_RESPONSE", "response has data after the JSON value")
	}
	if w.Answers == nil {
		return bad("NO_ANSWERS", "response has no answers")
	}
	if w.Usage == nil || w.Usage.InputTokens == nil || *w.Usage.InputTokens <= 0 {
		return bad("USAGE_MISSING", "response has no usage.input_tokens")
	}
	if len(w.Answers) != len(req.Questions) {
		for id := range w.Answers {
			if !asked(req, id) {
				return bad("UNEXPECTED_ANSWER", "answer %q was not asked", id)
			}
		}
	}
	out := parsed{returnedModel: w.Model, inputTokens: *w.Usage.InputTokens}
	for _, q := range req.Questions {
		rawAnswer, ok := w.Answers[q.ID]
		if !ok {
			return bad("MISSING_ANSWER", "question %q has no answer", q.ID)
		}
		var a wireAnswer
		if err := json.Unmarshal(rawAnswer, &a); err != nil {
			return bad("MALFORMED_ANSWER", "answer %q: %v", q.ID, err)
		}
		if a.Type == nil || QuestionType(*a.Type) != q.Type {
			return bad("TYPE_MISMATCH", "answer %q is not a %s", q.ID, q.Type)
		}
		ans := Answer{QuestionID: q.ID, ClaimRef: q.ClaimRef, EvidenceRefs: q.EvidenceRefs, Type: q.Type, FixtureKind: req.FixtureKind}
		var p *Problem
		switch q.Type {
		case TypeChoice:
			p = c.checkChoice(q, a, &ans)
		case TypeNoul:
			p = checkNoul(q, a, &ans)
		case TypeScore:
			p = c.checkScore(q, a, &ans)
		}
		if p != nil {
			return parsed{}, p
		}
		out.answers = append(out.answers, ans)
	}
	return out, nil
}

func asked(req Request, id string) bool {
	for _, q := range req.Questions {
		if q.ID == id {
			return true
		}
	}
	return false
}

// distribution reads the probabilities of the given keys, in order. The key
// set must be exactly the one asked for: a missing key is not a zero.
func (c LocalConfig) distribution(id string, got map[string]*float64, keys []string) ([]float64, *Problem) {
	if got == nil {
		return nil, problem(ClassContractError, "INCOMPLETE_DISTRIBUTION", "answer %q has no probabilities", id)
	}
	p := make([]float64, len(keys))
	var sum float64
	for i, k := range keys {
		v, ok := got[k]
		if !ok || v == nil {
			return nil, problem(ClassContractError, "INCOMPLETE_DISTRIBUTION", "answer %q has no probability for %q", id, k)
		}
		if !unit(*v) {
			return nil, problem(ClassContractError, "PROBABILITY_RANGE", "answer %q: probability of %q is outside 0–1", id, k)
		}
		p[i] = *v
		sum += *v
	}
	if len(got) != len(keys) {
		return nil, problem(ClassContractError, "UNEXPECTED_OPTION", "answer %q has probabilities for options that were not asked", id)
	}
	if math.Abs(sum-1) > c.ProbabilitySumTolerance {
		return nil, problem(ClassContractError, "PROBABILITY_SUM", "answer %q: probabilities sum to %v", id, sum)
	}
	return p, nil
}

func (c LocalConfig) checkChoice(q Question, a wireAnswer, out *Answer) *Problem {
	keys := make([]string, len(q.Options))
	for i, o := range q.Options {
		keys[i] = o.Label
	}
	p, prob := c.distribution(q.ID, a.Probabilities, keys)
	if prob != nil {
		return prob
	}
	if a.Choice == nil {
		return problem(ClassContractError, "MISSING_FIELD", "answer %q has no choice", q.ID)
	}
	top := argmaxSet(p)
	chosen := -1
	for _, i := range top {
		if keys[i] == *a.Choice {
			chosen = i
		}
	}
	if chosen < 0 {
		return problem(ClassContractError, "CHOICE_NOT_ARGMAX", "answer %q: choice %q is not a most probable option", q.ID, *a.Choice)
	}
	if a.Confidence == nil || !unit(*a.Confidence) {
		return problem(ClassContractError, "MISSING_FIELD", "answer %q has no confidence in 0–1", q.ID)
	}
	if math.Abs(*a.Confidence-PMaxMargin(p)) > c.DerivedValueTolerance {
		return problem(ClassConfidenceDefinition, DefPMaxMargin, "answer %q: confidence %v is not %s of its distribution (%v)",
			q.ID, *a.Confidence, DefPMaxMargin, PMaxMargin(p))
	}
	out.ChoiceRaw = *a.Choice
	if len(top) > 1 {
		for _, i := range top {
			out.TiedOptions = append(out.TiedOptions, keys[i])
		}
	}
	out.ProbabilitiesRaw = toMap(keys, p)
	out.ConfidenceRaw, out.ConfidenceDefinitionID = a.Confidence, DefPMaxMargin
	return nil
}

// checkNoul takes the single probability of "true". The provider gives a
// Noul no confidence and none is made.
func checkNoul(q Question, a wireAnswer, out *Answer) *Problem {
	if a.Noul == nil {
		return problem(ClassContractError, "MISSING_FIELD", "answer %q has no noul", q.ID)
	}
	if !unit(*a.Noul) {
		return problem(ClassContractError, "PROBABILITY_RANGE", "answer %q: noul is outside 0–1", q.ID)
	}
	out.NoulRaw = a.Noul
	return nil
}

func (c LocalConfig) checkScore(q Question, a wireAnswer, out *Answer) *Problem {
	n := len(q.Levels)
	keys := make([]string, n)
	for i := range keys {
		keys[i] = strconv.Itoa(i)
	}
	p, prob := c.distribution(q.ID, a.Probabilities, keys)
	if prob != nil {
		return prob
	}
	if len(a.Legend) != n {
		return problem(ClassContractError, "LEGEND", "answer %q: legend has %d levels, asked %d", q.ID, len(a.Legend), n)
	}
	for i, k := range keys {
		if got, ok := a.Legend[k]; !ok || got != q.Levels[i] {
			return problem(ClassContractError, "LEGEND", "answer %q: legend level %s is not the one asked", q.ID, k)
		}
	}
	if a.Score == nil || math.IsNaN(*a.Score) || *a.Score < 0 || *a.Score > float64(n-1) {
		return problem(ClassContractError, "SCORE_RANGE", "answer %q has no score in 0–%d", q.ID, n-1)
	}
	var mean float64
	for i, v := range p {
		mean += float64(i) * v
	}
	if math.Abs(*a.Score-mean) > c.DerivedValueTolerance {
		return problem(ClassContractError, "SCORE_EXPECTATION", "answer %q: score %v is not the weighted level %v", q.ID, *a.Score, mean)
	}
	if a.Confidence == nil || !unit(*a.Confidence) {
		return problem(ClassContractError, "MISSING_FIELD", "answer %q has no confidence in 0–1", q.ID)
	}
	matches := false
	for _, k := range argmaxSet(p) {
		if math.Abs(*a.Confidence-ArgmaxDistance(p, k)) <= c.DerivedValueTolerance {
			matches = true
		}
	}
	if !matches {
		return problem(ClassConfidenceDefinition, DefArgmaxDistance, "answer %q: confidence %v is not %s of its distribution",
			q.ID, *a.Confidence, DefArgmaxDistance)
	}
	out.ScoreRaw = a.Score
	out.ProbabilitiesRaw = toMap(keys, p)
	out.ConfidenceRaw, out.ConfidenceDefinitionID = a.Confidence, DefArgmaxDistance
	return nil
}

func unit(v float64) bool { return !math.IsNaN(v) && v >= 0 && v <= 1 }

func toMap(keys []string, p []float64) map[string]float64 {
	m := make(map[string]float64, len(keys))
	for i, k := range keys {
		m[k] = p[i]
	}
	return m
}
