package evalset

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/managedrun/semeval"
)

const setFile = "testdata/screening-v0.jsonl"

func loadSet(t *testing.T) []Case {
	t.Helper()
	f, err := os.Open(setFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cases, err := Load(f)
	if err != nil {
		t.Fatal(err)
	}
	return cases
}

// The shipped slice: 8 types of 8 cases, half written in Korean, groups of
// two that stay in one split.
func TestShippedSetIsBalanced(t *testing.T) {
	cases := loadSet(t)
	count := map[string]int{}
	groups := map[string][]Case{}
	for _, c := range cases {
		count["type/"+c.Type]++
		count["origin/"+c.Origin]++
		count["split/"+c.Split]++
		count[c.Split+"/"+c.Origin]++
		groups[c.Group] = append(groups[c.Group], c)
	}
	if len(cases) != 64 || count["origin/en"] != 32 || count["origin/ko"] != 32 || count["split/dev"] != 32 || count["split/calibration"] != 16 ||
		count["split/heldout"] != 16 {
		t.Fatalf("%d cases: %v", len(cases), count)
	}
	for _, typ := range Types {
		if count["type/"+typ] != 8 {
			t.Errorf("type %s has %d cases", typ, count["type/"+typ])
		}
	}
	for _, s := range Splits {
		if count[s+"/en"] != count[s+"/ko"] {
			t.Errorf("split %s: %d English and %d Korean cases", s, count[s+"/en"], count[s+"/ko"])
		}
	}
	// A minimal pair shares its claim and differs in its label.
	for g, cs := range groups {
		if len(cs) != 2 || cs[0].Claim != cs[1].Claim || cs[0].Gold == cs[1].Gold {
			t.Errorf("group %s is not a minimal pair with two labels", g)
		}
	}
}

func TestCheckRefusesBrokenSets(t *testing.T) {
	good := func() []Case {
		return []Case{
			{ID: "a", Type: "log_scope", Group: "g", Split: "dev", Origin: "ko", Gold: Supports, LabelStatus: Resolved,
				Claim: Text{EN: "All tests pass.", KO: "모든 시험이 통과한다."}, Evidence: []Evidence{{ID: "E1", Text: Text{EN: "ok", KO: "통과"}}}, Note: "n"},
			{ID: "b", Type: "log_scope", Group: "g", Split: "dev", Origin: "ko", Gold: Insufficient, LabelStatus: Resolved,
				Claim: Text{EN: "All tests pass.", KO: "모든 시험이 통과한다."}, Evidence: []Evidence{{ID: "E1", Text: Text{EN: "ok router", KO: "router 통과"}}}, Note: "n"},
		}
	}
	if err := Check(good()); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func([]Case){
		"duplicate id":                func(c []Case) { c[1].ID = "a" },
		"unknown type":                func(c []Case) { c[0].Type = "other" },
		"unknown split":               func(c []Case) { c[0].Split = "test" },
		"unknown label":               func(c []Case) { c[0].Gold = "unknown" },
		"unknown label status":        func(c []Case) { c[0].LabelStatus = "DONE" },
		"no note":                     func(c []Case) { c[0].Note = " " },
		"no evidence":                 func(c []Case) { c[0].Evidence = nil },
		"duplicate evidence id":       func(c []Case) { c[0].Evidence = append(c[0].Evidence, c[0].Evidence[0]) },
		"Korean left in the English":  func(c []Case) { c[0].Evidence[0].EN = "ok 통과" },
		"Korean case without Korean":  func(c []Case) { c[0].Evidence[0].KO = "" },
		"Korean claim without Korean": func(c []Case) { c[0].Claim.KO = "All tests pass." },
		"English case with Korean":    func(c []Case) { c[0].Origin, c[1].Origin = "en", "en" },
		"group over two splits":       func(c []Case) { c[1].Split = "heldout" },
		"group over two languages": func(c []Case) {
			c[1].Origin, c[1].Claim.KO, c[1].Evidence[0].KO = "en", "", ""
		},
	}
	for name, change := range cases {
		c := good()
		change(c)
		if Check(c) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Load(strings.NewReader(`{"id":"a","typo":1}` + "\n")); err == nil {
		t.Error("an unknown field was accepted")
	}
}

func TestRequestFollowsTheLanguagePath(t *testing.T) {
	cases := loadSet(t)
	var en, ko Case
	for _, c := range cases {
		switch c.ID {
		case "ds-en-1a":
			en = c
		case "ds-ko-1a":
			ko = c
		}
	}
	if _, err := Request(en, "ko"); err == nil {
		t.Fatal("an English case gave a Korean request")
	}
	orig, _ := Request(en, "en")
	trans, _ := Request(ko, "en")
	native, _ := Request(ko, "ko")
	if orig.InputLanguagePath != "" || trans.InputLanguagePath != semeval.LanguageTranslated || trans.TranslationRef != TranslationRef ||
		native.InputLanguagePath != "" || hangul(string(trans.State)) || !hangul(string(native.State)) {
		t.Fatalf("paths: %q %q %q", orig.InputLanguagePath, trans.InputLanguagePath, native.InputLanguagePath)
	}
	// The same question for every case, with the abstain option named.
	q := orig.Questions[0]
	if len(orig.Questions) != 1 || q.Abstain != Insufficient || len(q.Options) != 4 || q.ClaimRef != "ds-en-1a" || orig.QuestionCatalogVersion != CatalogVersion {
		t.Fatalf("question: %+v", q)
	}
	// Neither the label nor the note travels with the request.
	if strings.Contains(string(orig.State), en.Note) || strings.Contains(string(orig.State), `"gold"`) {
		t.Fatalf("the state leaks the label: %s", orig.State)
	}
}

func TestScore(t *testing.T) {
	mk := func(id, group, typ, origin, gold, status string) Case {
		return Case{ID: id, Group: group, Type: typ, Origin: origin, Gold: gold, LabelStatus: status}
	}
	cases := []Case{
		mk("1", "g1", "log_scope", "en", Supports, Resolved),
		mk("2", "g1", "log_scope", "en", Insufficient, Resolved),
		mk("3", "g2", "log_scope", "ko", Supports, Resolved),
		mk("4", "g2", "log_scope", "ko", Contradicts, Resolved),
		mk("5", "g3", "negation_quantity", "en", Contradicts, Resolved),
		mk("6", "g3", "negation_quantity", "en", Supports, Contested),
		mk("7", "g4", "negation_quantity", "ko", Insufficient, Resolved),
		mk("8", "g4", "negation_quantity", "ko", Supports, Resolved),
	}
	p := func(s, c, i, x float64) map[string]float64 {
		return map[string]float64{Supports: s, Contradicts: c, Insufficient: i, Conflicting: x}
	}
	results := []Result{
		{CaseID: "1", Predicted: Supports, Probabilities: p(0.95, 0, 0.05, 0)},   // right, high confidence
		{CaseID: "2", Predicted: Supports, Probabilities: p(0.92, 0, 0.08, 0)},   // false accept, high confidence
		{CaseID: "3", Predicted: Supports, Probabilities: p(0.6, 0.1, 0.3, 0)},   // right
		{CaseID: "4", Predicted: Contradicts, Probabilities: p(0, 1, 0, 0)},      // right, high confidence
		{CaseID: "5", Predicted: Insufficient, Probabilities: p(0, 0.4, 0.6, 0)}, // wrong
		{CaseID: "6", Predicted: Supports},                                       // contested label: not scored
		{CaseID: "7", ExecutionStatus: semeval.StatusError, ErrorClass: semeval.ClassContractError},
		// case 8 has no result
	}
	r := Score(cases, results)
	near := func(got *float64, want float64) bool { return got != nil && math.Abs(*got-want) < 1e-12 }
	if r.Cases != 8 || r.Completed != 6 || r.NotResolved != 1 || r.Errors[semeval.ClassContractError] != 1 || r.Errors["NO_RESULT"] != 1 {
		t.Fatalf("counts: %+v", r)
	}
	if r.Accuracy.N != 5 || r.Accuracy.Correct != 3 || !near(r.Accuracy.Rate, 0.6) {
		t.Fatalf("accuracy: %+v", r.Accuracy)
	}
	if r.ByType["log_scope"].Correct != 3 || r.ByType["log_scope"].N != 4 || r.ByOrigin["ko"].N != 2 || r.ByGold[Contradicts].Correct != 1 ||
		r.Confusion[Insufficient][Supports] != 1 || r.Confusion[Contradicts][Insufficient] != 1 {
		t.Fatalf("breakdown: %+v %+v %+v", r.ByType, r.ByOrigin, r.Confusion)
	}
	// 3 accepted, 1 of them wrongly; 3 of 5 scored were accepted.
	if r.Accepted != 3 || r.FalseAccepts != 1 || !near(r.UnsupportedFalseAccept, 1.0/3) || !near(r.Coverage, 0.6) {
		t.Fatalf("accepts: %d %d %v %v", r.Accepted, r.FalseAccepts, r.UnsupportedFalseAccept, r.Coverage)
	}
	// g1 and g2 are fully scored (g1 wrong, g2 right); g3 and g4 are not.
	if r.Pairs.N != 2 || r.Pairs.Correct != 1 {
		t.Fatalf("pairs: %+v", r.Pairs)
	}
	// F1: supports 2*2/(2+3)=0.8, contradicts 2*1/(2+1), insufficient 0; conflicting does not occur.
	if !near(r.MacroF1, (0.8+2.0/3+0)/3) {
		t.Fatalf("macro F1: %v", *r.MacroF1)
	}
	brier := (0.05*0.05 + 0.05*0.05) + (0.92*0.92 + 0.92*0.92) + (0.4*0.4 + 0.1*0.1 + 0.3*0.3) + 0 + (0.6*0.6 + 0.6*0.6)
	if r.WithDistribution != 5 || !near(r.Brier, brier/5) || r.HighConfidence.N != 3 || r.HighConfidence.Correct != 2 ||
		!near(r.MeanPChosenCorrect, (0.95+0.6+1)/3) || !near(r.MeanPChosenWrong, (0.92+0.6)/2) {
		t.Fatalf("distribution scores: %+v", r)
	}

	// Nothing scored: every rate is absent, none is zero.
	empty := Score(cases, nil)
	if empty.Accuracy.Rate != nil || empty.MacroF1 != nil || empty.UnsupportedFalseAccept != nil || empty.Coverage != nil || empty.Brier != nil ||
		empty.Pairs.N != 0 || empty.Errors["NO_RESULT"] != 8 {
		t.Fatalf("empty report: %+v", empty)
	}
}

// TestRunSet runs one split of the shipped set through a backend on this
// machine and writes the results. It runs only with AO_SEMEVAL_EVALSET set:
//
//	local  the Ollama backend (free; needs the approved server and model)
//	cli    the Claude Code CLI (one run per case, on the subscription)
//
// AO_SEMEVAL_EVALSET_SPLIT picks the split (default dev: the other splits
// are not to be read while wording is still being changed).
// AO_SEMEVAL_EVALSET_OUT names the result file. The cli model is
// AO_SEMEVAL_LIVE_CLI_MODEL or the default below.
func TestRunSet(t *testing.T) {
	backend := os.Getenv("AO_SEMEVAL_EVALSET")
	if backend == "" {
		t.Skip("NOT_RUN: set AO_SEMEVAL_EVALSET=local or cli to run the screening set")
	}
	split := os.Getenv("AO_SEMEVAL_EVALSET_SPLIT")
	if split == "" {
		split = "dev"
	}
	var evaluate func(context.Context, semeval.Request) semeval.Evaluation
	var policy any
	lang := func(c Case) string { return "en" }
	switch backend {
	case "local":
		// Korean cases go in as the author's English (the translated path).
		c := semeval.DefaultLocalConfig()
		source := semeval.TranslationPlanBilingual
		c.Enabled, c.CloudDisabledConfirmed, c.Translation.Source = true, true, &source
		evaluate, policy = semeval.NewLocal(c).Evaluate, c
	case "cli":
		// The cli backend takes a case in the language it was written in.
		model := os.Getenv("AO_SEMEVAL_LIVE_CLI_MODEL")
		if model == "" {
			model = "claude-haiku-4-5-20251001"
		}
		c := semeval.DefaultCLIConfig()
		c.Enabled, c.Model = true, &model
		evaluate, policy = semeval.NewCLI(c).Evaluate, c
		lang = func(c Case) string { return c.Origin }
	default:
		t.Fatalf("unknown backend %q", backend)
	}

	var cases []Case
	for _, c := range loadSet(t) {
		if c.Split == split {
			cases = append(cases, c)
		}
	}
	if len(cases) == 0 {
		t.Fatalf("split %q has no case", split)
	}
	var results []Result
	var tokensIn, tokensOut int64
	start := time.Now()
	for _, c := range cases {
		req, err := Request(c, lang(c))
		if err != nil {
			t.Fatal(err)
		}
		ev := evaluate(context.Background(), req)
		r := ResultOf(c, lang(c), ev)
		results = append(results, r)
		if ev.UsageInputTokens != nil {
			tokensIn += *ev.UsageInputTokens
		}
		if ev.UsageOutputTokens != nil {
			tokensOut += *ev.UsageOutputTokens
		}
		mark := "ok  "
		if r.Predicted != c.Gold {
			mark = "MISS"
		}
		t.Logf("%s %-10s %-4s gold %-12s got %-12s %5d ms %s %s", mark, c.ID, r.Lang, c.Gold, r.Predicted, r.ElapsedMs, r.ErrorClass, r.ErrorDetail)
	}
	rep := Score(cases, results)
	b, _ := json.MarshalIndent(rep, "", " ")
	t.Logf("%s, split %s, %d cases in %s, tokens in %d out %d\n%s", backend, split, len(cases), time.Since(start).Round(time.Second), tokensIn, tokensOut, b)
	if out := os.Getenv("AO_SEMEVAL_EVALSET_OUT"); out != "" {
		doc, err := json.MarshalIndent(map[string]any{"recorded_at": time.Now().Format(time.RFC3339), "backend": backend, "split": split,
			"set": setFile, "catalog_version": CatalogVersion, "policy": policy, "usage_input_tokens": tokensIn, "usage_output_tokens": tokensOut,
			"elapsed_seconds": time.Since(start).Seconds(), "results": results, "report": rep}, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, append(doc, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
