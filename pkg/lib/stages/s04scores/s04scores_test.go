package s04scores_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s04scores"
)

func scoreOf(out common.ScoresOutput, kind string) common.ComplexityScore {
	switch kind {
	case s04scores.KindTask:
		return out.Task
	case s04scores.KindTesting:
		return out.Testing
	default:
		return out.BlastRadius
	}
}

func TestS04_AC1_leafChangeHasSmallBlastRadiusAndEveryDefaultWeight(t *testing.T) {
	r := runStage(t, leafImpact(), s04scores.Options{}, nil)
	if r.scores.BlastRadius.Score > 15 {
		t.Fatalf("blastRadius = %d, want <= 15", r.scores.BlastRadius.Score)
	}
	for kind, want := range s04scores.DefaultWeights() {
		got := scoreOf(r.scores, kind)
		if len(got.Factors) != len(want) {
			t.Fatalf("%s has %d factors, want %d", kind, len(got.Factors), len(want))
		}
		for _, f := range got.Factors {
			w, ok := want[f.Name]
			if !ok {
				t.Fatalf("%s: unexpected factor %q", kind, f.Name)
			}
			if f.Weight != w {
				t.Errorf("%s.%s weight = %v, want default %v", kind, f.Name, f.Weight, w)
			}
			if f.Detail == "" {
				t.Errorf("%s.%s has no evidence", kind, f.Name)
			}
		}
	}
}

func TestS04_AC2_sharedSchemaBreakingChangeScoresHighAndWritesIntegerFields(t *testing.T) {
	r := runStage(t, heavyImpact(), s04scores.Options{}, nil)
	if got := r.scores.BlastRadius.Score; got < 70 {
		t.Errorf("blastRadius = %d, want >= 70", got)
	}
	if got := r.scores.Testing.Score; got < 50 {
		t.Errorf("testingComplexity = %d, want >= 50", got)
	}
	calls := r.tracker.CallsTo("SetFields")
	if len(calls) != 1 || calls[0].Args[0] != issueKey {
		t.Fatalf("SetFields calls = %+v, want one write to %s", calls, issueKey)
	}
	issue, err := r.tracker.GetIssue(context.Background(), issueKey)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		s04scores.FieldTaskComplexity:    r.scores.Task.Score,
		s04scores.FieldTestingComplexity: r.scores.Testing.Score,
		s04scores.FieldBlastRadius:       r.scores.BlastRadius.Score,
	}
	for field, v := range want {
		got, ok := issue.Fields[field].(int)
		if !ok || got != v {
			t.Errorf("field %q = %#v, want int %d", field, issue.Fields[field], v)
		}
	}
	raw, ok := r.bundle.File(r.h.Run.ID, s04scores.BundleName)
	if !ok {
		t.Fatalf("bundle has no %s", s04scores.BundleName)
	}
	var inBundle common.ScoresOutput
	if err := json.Unmarshal(raw, &inBundle); err != nil || inBundle.BlastRadius.Score != r.scores.BlastRadius.Score {
		t.Errorf("bundle scores = %+v (%v), want the stage output", inBundle, err)
	}
}

func TestS04_AC2_projectFieldIdsAreUsedForTheWrite(t *testing.T) {
	out := common.ScoresOutput{Task: common.ComplexityScore{Score: 11}, Testing: common.ComplexityScore{Score: 22}, BlastRadius: common.ComplexityScore{Score: 33}}
	got := s04scores.FieldValues(out, map[string]string{s04scores.FieldTaskComplexity: "customfield_10101"})
	want := map[string]any{"customfield_10101": 11, s04scores.FieldTestingComplexity: 22, s04scores.FieldBlastRadius: 33}
	if len(got) != len(want) {
		t.Fatalf("fields = %#v, want %#v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("fields[%q] = %#v, want %#v", k, got[k], v)
		}
	}
}

func TestS04_AC2_ticketlessRunWritesNoTrackerField(t *testing.T) {
	r := runStage(t, heavyImpact(), s04scores.Options{}, func(h *pipelinetest.Harness) {
		h.Store.AddTicket(h.Run.TicketRef, withoutKey(testTicket()))
	})
	if calls := r.tracker.CallsTo("SetFields"); len(calls) != 0 {
		t.Fatalf("SetFields calls = %+v, want none for a ticketless run", calls)
	}
	if r.scores.BlastRadius.Score < 70 {
		t.Errorf("blastRadius = %d, want the scores computed anyway", r.scores.BlastRadius.Score)
	}
}

func TestS04_AC3_rationaleNamingOneFactorIsRetriedThenTemplated(t *testing.T) {
	base := runStage(t, heavyImpact(), s04scores.Options{}, nil)
	one := "The change has a wide fan-in and that is all."

	r := runStage(t, heavyImpact(), s04scores.Options{}, func(h *pipelinetest.Harness) {
		models := h.Deps.Models.(*fakes.Models)
		for _, kind := range []string{s04scores.KindTask, s04scores.KindTesting, s04scores.KindBlastRadius} {
			sc := scoreOf(base.scores, kind)
			sc.Rationale = ""
			models.ReplyText(fakes.PromptHash(s04scores.RationaleRequest(pipelinetest.RunID, sc)), one)
		}
	})

	if calls := r.models.CallsTo("Complete"); len(calls) != 6 {
		t.Fatalf("Complete calls = %d, want 6 (one retry for each of 3 scores)", len(calls))
	}
	for _, kind := range []string{s04scores.KindTask, s04scores.KindTesting, s04scores.KindBlastRadius} {
		got, want := scoreOf(r.scores, kind), scoreOf(base.scores, kind)
		if got.Score != want.Score {
			t.Errorf("%s score = %d, want unchanged %d", kind, got.Score, want.Score)
		}
		if got.Rationale == one || !s04scores.ValidRationale(got.Rationale, got) {
			t.Errorf("%s rationale = %q, want the template", kind, got.Rationale)
		}
	}
}

func TestS04_AC3_templateListsTheTopThreeFactorsByContribution(t *testing.T) {
	out := s04scores.Compute(s04scores.Input{Impact: heavyImpact(), Callers: 45}, s04scores.DefaultWeights())
	text := s04scores.TemplateRationale(out.BlastRadius)
	want := []string{"fan-in", "shared modules", "integrations"}
	last := -1
	for _, w := range want {
		i := strings.Index(text, w)
		if i < 0 || i < last {
			t.Fatalf("template %q does not list %v in contribution order", text, want)
		}
		last = i
	}
	if strings.Contains(text, "schema changes") {
		t.Errorf("template %q lists a fourth factor", text)
	}
}

type scriptedModels struct {
	replies []string
	err     error
	calls   int
}

func (m *scriptedModels) Complete(context.Context, common.ModelRequest) (common.ModelResponse, error) {
	i := m.calls
	m.calls++
	if m.err != nil {
		return common.ModelResponse{}, m.err
	}
	return common.ModelResponse{Text: m.replies[min(i, len(m.replies)-1)], CostUsdMicros: 7}, nil
}

func (m *scriptedModels) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, errors.New("not used")
}

func TestS04_AC3_rationaleAcceptedAfterOneRetryAndErrorsUseTheTemplate(t *testing.T) {
	score := s04scores.Compute(s04scores.Input{Impact: heavyImpact(), Callers: 45}, s04scores.DefaultWeights()).BlastRadius
	good := "Fan-in, shared modules and schema changes drive this blast radius."

	m := &scriptedModels{replies: []string{"Only fan-in matters.", good}}
	text, spent := s04scores.Rationale(context.Background(), m, "run", score)
	if text != good || m.calls != 2 || spent != 14 {
		t.Errorf("text=%q calls=%d spent=%d, want the second reply, 2 calls, 14 micros", text, m.calls, spent)
	}

	m = &scriptedModels{err: errors.New("down")}
	text, _ = s04scores.Rationale(context.Background(), m, "run", score)
	if text != s04scores.TemplateRationale(score) || m.calls != 1 {
		t.Errorf("text=%q calls=%d, want the template after one failed call", text, m.calls)
	}

	if text, _ := s04scores.Rationale(context.Background(), nil, "run", score); text != s04scores.TemplateRationale(score) {
		t.Errorf("nil models gave %q, want the template", text)
	}
}

func TestS04_AC4_sameImpactSetGivesIdenticalIntegers(t *testing.T) {
	a := runStage(t, heavyImpact(), s04scores.Options{}, nil)
	b := runStage(t, heavyImpact(), s04scores.Options{}, nil)
	for _, kind := range []string{s04scores.KindTask, s04scores.KindTesting, s04scores.KindBlastRadius} {
		if x, y := scoreOf(a.scores, kind).Score, scoreOf(b.scores, kind).Score; x != y {
			t.Errorf("%s: %d then %d", kind, x, y)
		}
	}
	in := s04scores.Input{Impact: heavyImpact(), Callers: 45, Ticket: testTicket()}
	x, _ := json.Marshal(s04scores.Compute(in, s04scores.DefaultWeights()))
	y, _ := json.Marshal(s04scores.Compute(in, s04scores.DefaultWeights()))
	if string(x) != string(y) {
		t.Errorf("Compute is not deterministic:\n%s\n%s", x, y)
	}
}

type fixedHistory struct {
	texts []string
	err   error
}

func (h fixedHistory) PreviousTickets(context.Context, string, []string) ([]string, error) {
	return h.texts, h.err
}

type fixedWeights struct {
	raw json.RawMessage
	err error
}

func (w fixedWeights) ScoreWeights(context.Context, string) (json.RawMessage, error) {
	return w.raw, w.err
}

func noveltyOf(out common.ScoresOutput) float64 {
	for _, f := range out.Task.Factors {
		if f.Name == s04scores.FactorNovelty {
			return f.Value
		}
	}
	return -1
}

func TestS04_AC5_noveltyUsesEmbeddingsOfPreviousTickets(t *testing.T) {
	same := testTicket().Summary + "\n" + testTicket().What
	cases := map[string]struct {
		history s04scores.History
		want    float64
	}{
		"no history source":   {nil, 0.5},
		"empty history":       {fixedHistory{}, 0.5},
		"history read fails":  {fixedHistory{err: errors.New("db down")}, 0.5},
		"an identical ticket": {fixedHistory{texts: []string{"something else entirely", same}}, 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := runStage(t, leafImpact(), s04scores.Options{History: tc.history}, nil)
			if got := noveltyOf(r.scores); got != tc.want {
				t.Errorf("novelty = %v, want %v", got, tc.want)
			}
		})
	}
	t.Run("a different ticket is less than fully similar", func(t *testing.T) {
		r := runStage(t, leafImpact(), s04scores.Options{History: fixedHistory{texts: []string{"unrelated text"}}}, nil)
		if got := noveltyOf(r.scores); got < 0 || got >= 1 || got == 0.5 {
			t.Errorf("novelty = %v, want a computed value in [0,1)", got)
		}
	})
}

func TestS04_AC5_scoreWeightsComeFromThresholds(t *testing.T) {
	base := runStage(t, heavyImpact(), s04scores.Options{}, nil)
	custom := runStage(t, heavyImpact(), s04scores.Options{Weights: fixedWeights{raw: json.RawMessage(`{"blastRadius":{"fanIn":0.05}}`)}}, nil)
	if custom.scores.BlastRadius.Score >= base.scores.BlastRadius.Score {
		t.Errorf("blast %d with a low fanIn weight, %d with the default", custom.scores.BlastRadius.Score, base.scores.BlastRadius.Score)
	}
	for _, f := range custom.scores.BlastRadius.Factors {
		if f.Name == s04scores.FactorFanIn && f.Weight != 0.05 {
			t.Errorf("fanIn weight = %v, want 0.05", f.Weight)
		}
	}
}

func TestS04_AC5_badWeightsFailTheStage(t *testing.T) {
	h := pipelinetest.RunWith(t, pipelinetest.Options{Stages: []common.StageID{common.StageS03, common.StageS04}},
		testTicket(), impactStage{}, s04scores.New(s04scores.Options{Weights: fixedWeights{raw: json.RawMessage(`{"task":{"novelty":4}}`)}}))
	if row, ok := h.Row(common.StageS04); !ok || row.Status != common.StageStatusFail {
		t.Fatalf("S04 row = %+v (found %v), want failed", row, ok)
	}
}

func TestS04_AC5_trackerFailureDoesNotChangeTheScores(t *testing.T) {
	base := runStage(t, heavyImpact(), s04scores.Options{}, nil)
	r := runStage(t, heavyImpact(), s04scores.Options{}, func(h *pipelinetest.Harness) {
		h.Deps.Tracker.(*fakes.Tracker).FailWith("SetFields", errors.New("jira 503"))
	})
	if r.scores.BlastRadius.Score != base.scores.BlastRadius.Score {
		t.Errorf("blast = %d, want %d", r.scores.BlastRadius.Score, base.scores.BlastRadius.Score)
	}
	if got := len(r.tracker.CallsTo("SetFields")); got != 1 {
		t.Errorf("SetFields calls = %d, want 1", got)
	}
}

func TestS04_AC5_stageCostIsTheRationaleSpend(t *testing.T) {
	r := runStage(t, leafImpact(), s04scores.Options{}, nil)
	row, _ := r.h.Row(common.StageS04)
	if row.CostUsdMicros <= 0 {
		t.Errorf("stage cost = %d, want the three rationale calls", row.CostUsdMicros)
	}
	for _, sc := range []common.ComplexityScore{r.scores.Task, r.scores.Testing, r.scores.BlastRadius} {
		if !s04scores.ValidRationale(sc.Rationale, sc) {
			t.Errorf("%s rationale %q is not valid", sc.Kind, sc.Rationale)
		}
	}
}

func TestS04_AC3_factorsAreMatchedAsWholeWordsNotSubstrings(t *testing.T) {
	score := s04scores.Compute(s04scores.Input{Impact: heavyImpact(), Callers: 45}, s04scores.DefaultWeights()).Task

	prose := "Integrations and novelty matter, and the metadata state is irrelevant."
	if got := s04scores.MentionedFactors(prose, score); len(got) != 2 {
		t.Errorf("MentionedFactors(%q) = %v, want only integrations and novelty", prose, got)
	}
	if s04scores.ValidRationale(prose, score) {
		t.Errorf("ValidRationale accepted %q, which names only two factors", prose)
	}

	for _, ok := range []string{
		"Integrations, novelty and data state drive this score.",
		"Integrations, novelty and dataState drive this score.",
		"Integrations, novelty and data-and-state drive this score.",
	} {
		if !s04scores.ValidRationale(ok, score) {
			t.Errorf("ValidRationale rejected %q", ok)
		}
	}
}
