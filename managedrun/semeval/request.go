package semeval

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// build checks a request against the provider's rules and the policy limits
// and returns the exact bytes to send (design 10.4, 10.7, 10.8, 10.11). The
// server does not refuse everything its schema forbids (a one-option Choice
// comes back with probability 1), so the checks are made here, before
// anything is sent. Nothing is cut to fit: an input that is too large is
// refused whole.
func (c LocalConfig) build(req Request) ([]byte, *Problem) {
	state, texts, p := checkRequest(req, c.MaxQuestionsPerRequest, c.MaxStateUTF8Bytes, c.allows, c.Translation.Source != nil)
	if p != nil {
		return nil, p
	}
	// Korean goes to this model only as English, and nobody translates here:
	// text with Hangul left in it is not sent, whether it was never
	// translated or a translation left some behind.
	for _, s := range texts {
		if hasHangul(s) {
			return nil, problem(ClassLanguagePath, "HANGUL", "the request has Korean text; it is not sent to this backend untranslated")
		}
	}

	var b bytes.Buffer
	b.WriteString(`{"model":`)
	b.Write(jsonString(c.ModelTag))
	b.WriteString(`,"state":`)
	b.Write(state)
	b.WriteString(`,"questions":`)
	writeQuestions(&b, req.Questions)
	b.WriteByte('}')
	if b.Len() > c.MaxRequestUTF8Bytes {
		return nil, problem(ClassInputTooLarge, "REQUEST_BYTES", "request is %d bytes, at most %d", b.Len(), c.MaxRequestUTF8Bytes)
	}
	return b.Bytes(), nil
}

// checkRequest makes the checks every backend needs before anything is sent
// (design 10.7): the questions, the state and the language path. It returns
// the state in compact form and every text of the request (question texts,
// then the strings of the state).
func checkRequest(req Request, maxQuestions, maxStateBytes int, allowed func(QuestionType) bool, translates bool) ([]byte, []string, *Problem) {
	if n := len(req.Questions); n == 0 {
		return nil, nil, problem(ClassInvalidRequest, "NO_QUESTIONS", "the request has no question")
	} else if n > maxQuestions {
		return nil, nil, problem(ClassInputTooLarge, "QUESTION_COUNT", "%d questions, at most %d per request", n, maxQuestions)
	}
	seen := map[string]bool{}
	texts := []string{}
	for _, q := range req.Questions {
		if p := checkQuestion(q, allowed); p != nil {
			return nil, nil, p
		}
		if seen[q.ID] {
			return nil, nil, problem(ClassInvalidRequest, "DUPLICATE_QUESTION_ID", "question id %q appears twice", q.ID)
		}
		seen[q.ID] = true
		texts = append(texts, q.ID, q.Instructions, q.NoulTrue, q.NoulFalse)
		texts = append(texts, q.Levels...)
		for _, o := range q.Options {
			texts = append(texts, o.Label, o.Description)
		}
	}

	state, stateTexts, p := checkState(req.State)
	if p != nil {
		return nil, nil, p
	}
	if len(state) > maxStateBytes {
		return nil, nil, problem(ClassInputTooLarge, "STATE_BYTES", "state is %d bytes, at most %d", len(state), maxStateBytes)
	}

	switch req.InputLanguagePath {
	case "", LanguageOriginal:
	case LanguageTranslated:
		if !translates || req.TranslationRef == "" {
			return nil, nil, problem(ClassInvalidRequest, "TRANSLATION_REF", "a translated request needs a translation source and a translation ref")
		}
	default:
		return nil, nil, problem(ClassInvalidRequest, "LANGUAGE_PATH", "unknown input language path %q", req.InputLanguagePath)
	}
	return state, append(texts, stateTexts...), nil
}

// writeQuestions writes the questions object in the order given: the order
// is part of the request and of its digest.
func writeQuestions(b *bytes.Buffer, questions []Question) {
	b.WriteByte('{')
	for i, q := range questions {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(jsonString(q.ID))
		b.WriteString(`:{"type":`)
		b.Write(jsonString(string(q.Type)))
		b.WriteString(`,"instructions":`)
		b.Write(jsonString(q.Instructions))
		switch q.Type {
		case TypeChoice:
			b.WriteString(`,"criteria":{`)
			for j, o := range q.Options {
				if j > 0 {
					b.WriteByte(',')
				}
				b.Write(jsonString(o.Label))
				b.WriteByte(':')
				b.Write(jsonString(o.Description))
			}
			b.WriteByte('}')
		case TypeNoul:
			if q.NoulTrue != "" {
				b.WriteString(`,"criteria":{"true":`)
				b.Write(jsonString(q.NoulTrue))
				b.WriteString(`,"false":`)
				b.Write(jsonString(q.NoulFalse))
				b.WriteByte('}')
			}
		case TypeScore:
			b.WriteString(`,"criteria":[`)
			for j, l := range q.Levels {
				if j > 0 {
					b.WriteByte(',')
				}
				b.Write(jsonString(l))
			}
			b.WriteByte(']')
		}
		b.WriteByte('}')
	}
	b.WriteByte('}')
}

func checkQuestion(q Question, allowed func(QuestionType) bool) *Problem {
	bad := func(detail, format string, a ...any) *Problem {
		return problem(ClassInvalidRequest, detail, "question %q: "+format, append([]any{q.ID}, a...)...)
	}
	if strings.TrimSpace(q.ID) == "" || !utf8.ValidString(q.ID) {
		return problem(ClassInvalidRequest, "QUESTION_ID", "a question has no usable id")
	}
	if !allowed(q.Type) {
		return problem(ClassPolicyDenied, "QUESTION_TYPE_NOT_ALLOWED", "question %q: type %q is not in allowed_question_types", q.ID, q.Type)
	}
	if strings.TrimSpace(q.Instructions) == "" || !utf8.ValidString(q.Instructions) {
		return bad("INSTRUCTIONS", "instructions are empty or not valid UTF-8")
	}
	foreign := func(options, noul, levels bool) bool {
		return (options && (len(q.Options) > 0 || q.Abstain != "")) || (noul && (q.NoulTrue != "" || q.NoulFalse != "")) ||
			(levels && len(q.Levels) > 0)
	}
	switch q.Type {
	case TypeChoice:
		if foreign(false, true, true) {
			return bad("MIXED_TYPE_FIELDS", "a choice has noul or score fields")
		}
		if len(q.Options) < 2 || len(q.Options) > providerMaxOptions {
			return bad("OPTION_COUNT", "a choice needs 2 to %d options, has %d", providerMaxOptions, len(q.Options))
		}
		labels := map[string]bool{}
		for _, o := range q.Options {
			if strings.TrimSpace(o.Label) == "" || strings.TrimSpace(o.Description) == "" || !utf8.ValidString(o.Label+o.Description) {
				return bad("OPTION", "an option needs a label and a description")
			}
			if labels[o.Label] {
				return bad("DUPLICATE_OPTION", "option %q appears twice", o.Label)
			}
			labels[o.Label] = true
		}
		if !labels[q.Abstain] {
			return bad("NO_ABSTAIN_OPTION", "a choice names its \"cannot decide\" option; %q is not one of the options", q.Abstain)
		}
	case TypeNoul:
		if foreign(true, false, true) {
			return bad("MIXED_TYPE_FIELDS", "a noul has choice or score fields")
		}
		if (strings.TrimSpace(q.NoulTrue) == "") != (strings.TrimSpace(q.NoulFalse) == "") || !utf8.ValidString(q.NoulTrue+q.NoulFalse) {
			return bad("NOUL_CRITERIA", "noul criteria describe both true and false, or neither")
		}
	case TypeScore:
		if foreign(true, true, false) {
			return bad("MIXED_TYPE_FIELDS", "a score has choice or noul fields")
		}
		if len(q.Levels) < 2 || len(q.Levels) > providerMaxLevels {
			return bad("LEVEL_COUNT", "a score needs 2 to %d levels, has %d", providerMaxLevels, len(q.Levels))
		}
		for _, l := range q.Levels {
			if strings.TrimSpace(l) == "" || !utf8.ValidString(l) {
				return bad("LEVEL", "a level has no description")
			}
		}
	default:
		return bad("QUESTION_TYPE", "unknown type %q", q.Type)
	}
	return nil
}

// checkState returns the state in compact form and every string in it (keys
// and values, decoded, so an escaped character is seen as itself).
func checkState(raw json.RawMessage) ([]byte, []string, *Problem) {
	bad := func(format string, a ...any) ([]byte, []string, *Problem) {
		return nil, nil, problem(ClassInvalidRequest, "STATE", format, a...)
	}
	if !utf8.Valid(raw) {
		return bad("state is not valid UTF-8")
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return bad("state is not JSON: %v", err)
	}
	switch s := v.(type) {
	case string:
		if strings.TrimSpace(s) == "" {
			return bad("state must not be empty")
		}
	case map[string]any:
		if len(s) == 0 {
			return bad("state must not be empty")
		}
	case []any:
		if len(s) == 0 {
			return bad("state must not be empty")
		}
	default:
		return bad("state must be a JSON string, object or array")
	}
	var texts []string
	var walk func(any)
	walk = func(x any) {
		switch s := x.(type) {
		case string:
			texts = append(texts, s)
		case map[string]any:
			for k, e := range s {
				texts = append(texts, k)
				walk(e)
			}
		case []any:
			for _, e := range s {
				walk(e)
			}
		}
	}
	walk(v)
	var c bytes.Buffer
	if err := json.Compact(&c, raw); err != nil {
		return bad("state is not JSON: %v", err)
	}
	return c.Bytes(), texts, nil
}

func hasHangul(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Hangul, r) {
			return true
		}
	}
	return false
}

// jsonString encodes s as a JSON string without the HTML escaping of
// json.Marshal, so code and log text go out as written.
func jsonString(s string) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s)
	return bytes.TrimRight(b.Bytes(), "\n")
}
