package s04scores

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func strs(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "x" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	return out
}

func ptr(f float64) *float64 { return &f }

func factorValue(t *testing.T, kind, name string, in Input) float64 {
	t.Helper()
	for _, f := range computeKind(kind, &in, DefaultWeights()[kind]).Factors {
		if f.Name == name {
			return f.Value
		}
	}
	t.Fatalf("no factor %s.%s", kind, name)
	return 0
}

func TestS04_AC5_factorNormalization(t *testing.T) {
	tests := []struct {
		name   string
		kind   string
		factor string
		in     Input
		want   float64
	}{
		{"files: none", KindTask, FactorFilesServices, Input{}, 0},
		{"files: 5 of 25", KindTask, FactorFilesServices, Input{Impact: common.ImpactSet{Files: strs(5)}}, 0.2},
		{"files: capped at 25", KindTask, FactorFilesServices, Input{Impact: common.ImpactSet{Files: strs(60)}}, 1},
		{"services outweigh few files", KindTask, FactorFilesServices, Input{Impact: common.ImpactSet{Files: strs(1), Services: strs(3)}}, 0.6},
		{"integrations: 2 of 4", KindTask, FactorIntegrations, Input{Impact: common.ImpactSet{Integrations: strs(2)}}, 0.5},
		{"integrations: capped", KindTask, FactorIntegrations, Input{Impact: common.ImpactSet{Integrations: strs(9)}}, 1},
		{"data: none", KindTask, FactorDataState, Input{}, 0},
		{"data: one entity", KindTask, FactorDataState, Input{Impact: common.ImpactSet{SchemaEntities: strs(1)}}, 0.5},
		{"data: two entities", KindTask, FactorDataState, Input{Impact: common.ImpactSet{SchemaEntities: strs(2)}}, 1},
		{"data: migration ships", KindTask, FactorDataState, Input{Ticket: common.Ticket{TechnicalDetails: &common.TechnicalDetails{DataMigration: "db/migrations/0042.sql"}}}, 0.5},
		{"data: migration none", KindTask, FactorDataState, Input{Ticket: common.Ticket{TechnicalDetails: &common.TechnicalDetails{DataMigration: "none"}}}, 0},
		{"concurrency: no terms", KindTask, FactorConcurrency, Input{Ticket: common.Ticket{What: "rename a label"}}, 0},
		{"concurrency: one term", KindTask, FactorConcurrency, Input{Ticket: common.Ticket{What: "adds a queue"}}, 1.0 / 3},
		{"concurrency: three terms", KindTask, FactorConcurrency, Input{Ticket: common.Ticket{What: "a worker pool with a mutex and retry"}}, 1},
		{"concurrency: whole words only", KindTask, FactorConcurrency, Input{Ticket: common.Ticket{What: "a block of trace output"}}, 0},
		{"ui/voice: 1 of 4", KindTask, FactorUIVoice, Input{Impact: common.ImpactSet{UIRoutes: strs(1)}}, 0.25},
		{"ui/voice: sum capped", KindTask, FactorUIVoice, Input{Impact: common.ImpactSet{UIRoutes: strs(3), VoiceSurfaces: strs(3)}}, 1},
		{"env needs: vendor and named env", KindTask, FactorEnvNeeds, Input{Ticket: common.Ticket{
			TechnicalDetails: &common.TechnicalDetails{Vendors: []string{"twilio"}},
			Environment:      &common.TicketEnvironment{Name: "staging"}}}, 0.5},
		{"env needs: local-compose is free", KindTask, FactorEnvNeeds, Input{Ticket: common.Ticket{Environment: &common.TicketEnvironment{Name: "local-compose"}}}, 0},
		{"novelty: default without history", KindTask, FactorNovelty, Input{}, 0.5},
		{"novelty: identical previous ticket", KindTask, FactorNovelty, Input{Similarity: ptr(1)}, 0},
		{"novelty: unrelated", KindTask, FactorNovelty, Input{Similarity: ptr(0.25)}, 0.75},
		{"novelty: similarity clamped", KindTask, FactorNovelty, Input{Similarity: ptr(7)}, 0},

		{"test kinds: unit only", KindTesting, FactorTestKinds, Input{}, 0.2},
		{"test kinds: api, contract, data, integration", KindTesting, FactorTestKinds, Input{Impact: common.ImpactSet{
			APIOperations: []common.APIOperationChange{{Change: "breaking"}}, SchemaEntities: strs(1), Integrations: strs(1)}}, 1},
		{"env provisioning: 1 of 3", KindTesting, FactorEnvProvisioning, Input{Impact: common.ImpactSet{Integrations: strs(1)}}, 1.0 / 3},
		{"env provisioning: extra services count", KindTesting, FactorEnvProvisioning, Input{Impact: common.ImpactSet{Services: strs(3)}}, 2.0 / 3},
		{"data setup: two entities", KindTesting, FactorDataSetup, Input{Impact: common.ImpactSet{SchemaEntities: strs(2)}}, 1},
		{"non-determinism: brief risks count", KindTesting, FactorNonDeterminism, Input{Brief: &common.CodeBrief{TestingRisks: []string{"flaky clock", "network"}}}, 0.5},
		{"voice: two surfaces", KindTesting, FactorVoiceRealtime, Input{Impact: common.ImpactSet{VoiceSurfaces: strs(2)}}, 1},
		{"voice: real-time term only", KindTesting, FactorVoiceRealtime, Input{Ticket: common.Ticket{What: "streams audio over a websocket"}}, 0.5},
		{"voice: SIP is not description", KindTesting, FactorVoiceRealtime, Input{Ticket: common.Ticket{What: "a description of the page"}}, 0},
		{"observability: 2 of 4", KindTesting, FactorObservability, Input{Ticket: common.Ticket{
			Logging: &common.LoggingSpec{Events: []common.LogEvent{{Name: "a"}}},
			Metrics: &common.MetricsSpec{Alerts: []string{"p1"}}}}, 0.5},
		{"coverage gap: unknown", KindTesting, FactorCoverageInverse, Input{}, 0.5},
		{"coverage gap: well tested", KindTesting, FactorCoverageInverse, Input{Brief: &common.CodeBrief{ExistingTests: strs(10)}}, 0},
		{"coverage gap: untested", KindTesting, FactorCoverageInverse, Input{Brief: &common.CodeBrief{}}, 1},

		{"fan-in: 0 callers", KindBlastRadius, FactorFanIn, Input{}, 0},
		{"fan-in: 10 of 40", KindBlastRadius, FactorFanIn, Input{Callers: 10}, 0.25},
		{"fan-in: capped", KindBlastRadius, FactorFanIn, Input{Callers: 400}, 1},
		{"shared: one of two", KindBlastRadius, FactorSharedModules, Input{Impact: common.ImpactSet{SharedModules: strs(1)}}, 0.5},
		{"schema: one entity", KindBlastRadius, FactorSchemaChanges, Input{Impact: common.ImpactSet{SchemaEntities: strs(1)}}, 0.5},
		{"schema: many entities", KindBlastRadius, FactorSchemaChanges, Input{Impact: common.ImpactSet{SchemaEntities: strs(5)}}, 1},
		{"integrations: 1 of 3", KindBlastRadius, FactorBlastIntegrations, Input{Impact: common.ImpactSet{Integrations: strs(1)}}, 1.0 / 3},
		{"api: additive is not breaking", KindBlastRadius, FactorAPIBreaking, Input{Impact: common.ImpactSet{APIOperations: []common.APIOperationChange{{Change: "added"}}}}, 0},
		{"api: breaking operation", KindBlastRadius, FactorAPIBreaking, Input{Impact: common.ImpactSet{APIOperations: []common.APIOperationChange{{Change: "breaking"}}}}, 1},
		{"api: removed operation", KindBlastRadius, FactorAPIBreaking, Input{Impact: common.ImpactSet{APIOperations: []common.APIOperationChange{{Change: "removed"}}}}, 1},
		{"api: ticket says breaking", KindBlastRadius, FactorAPIBreaking, Input{Ticket: common.Ticket{TechnicalDetails: &common.TechnicalDetails{APIContract: "Breaking: POST /v1/runs"}}}, 1},
		{"config: union of impact and ticket keys", KindBlastRadius, FactorConfigFlags, Input{
			Impact: common.ImpactSet{ConfigKeys: []string{"a", "b"}},
			Ticket: common.Ticket{TechnicalDetails: &common.TechnicalDetails{ConfigKeys: []string{"b", "c"}}}}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := factorValue(t, tc.kind, tc.factor, tc.in)
			if math.Abs(got-tc.want) > 1e-4 {
				t.Errorf("%s.%s = %v, want %v", tc.kind, tc.factor, got, tc.want)
			}
		})
	}
}

func TestS04_AC5_nonDeterminismDoesNotDoubleCountTestingRisks(t *testing.T) {
	in := Input{Brief: &common.CodeBrief{TestingRisks: []string{"retry timeout on the websocket"}}}
	if got := factorValue(t, KindTesting, FactorNonDeterminism, in); math.Abs(got-0.25) > 1e-4 {
		t.Errorf("risk with timing words scored %v, want 0.25 (one risk, no timing terms from the ticket)", got)
	}
	in.Ticket = common.Ticket{What: "retry with backoff"}
	if got := factorValue(t, KindTesting, FactorNonDeterminism, in); math.Abs(got-0.75) > 1e-4 {
		t.Errorf("2 ticket timing terms + 1 risk scored %v, want 0.75", got)
	}
}

func TestS04_AC5_defaultWeightsMatchThePublishedTable(t *testing.T) {
	want := map[string]map[string]float64{
		KindTask:        {"filesServices": .2, "integrations": .15, "dataState": .15, "concurrency": .15, "uiVoice": .15, "envNeeds": .1, "novelty": .1},
		KindTesting:     {"testKinds": .2, "envProvisioning": .15, "dataSetup": .15, "nonDeterminism": .15, "voiceRealtime": .15, "observability": .1, "coverageInverse": .1},
		KindBlastRadius: {"fanIn": .3, "sharedModules": .2, "schemaChanges": .15, "blastIntegrations": .15, "apiBreaking": .1, "configFlags": .1},
	}
	got := DefaultWeights()
	for kind, m := range want {
		sum := 0.0
		for name, w := range m {
			if got[kind][name] != w {
				t.Errorf("%s.%s = %v, want %v", kind, name, got[kind][name], w)
			}
			sum += w
		}
		if len(got[kind]) != len(m) || math.Abs(sum-1) > 1e-9 {
			t.Errorf("%s has %d weights summing to %v, want %d summing to 1", kind, len(got[kind]), sum, len(m))
		}
	}
}

func TestS04_AC5_weightsConfig(t *testing.T) {
	t.Run("empty and null give the defaults", func(t *testing.T) {
		for _, raw := range []string{"", "null", "{}"} {
			w, err := ParseWeights(json.RawMessage(raw))
			if err != nil || w[KindTask][FactorNovelty] != 0.1 {
				t.Errorf("ParseWeights(%q) = %v, %v", raw, w, err)
			}
		}
	})
	t.Run("an override replaces one weight and keeps the rest", func(t *testing.T) {
		w, err := ParseWeights(json.RawMessage(`{"blastRadius":{"fanIn":0.5}}`))
		if err != nil {
			t.Fatal(err)
		}
		if w[KindBlastRadius][FactorFanIn] != 0.5 || w[KindBlastRadius][FactorSharedModules] != 0.2 {
			t.Errorf("blast weights = %v", w[KindBlastRadius])
		}
		if DefaultWeights()[KindBlastRadius][FactorFanIn] != 0.3 {
			t.Error("the defaults were modified")
		}
	})
	t.Run("an override changes the score", func(t *testing.T) {
		in := Input{Callers: 40}
		def := Compute(in, DefaultWeights()).BlastRadius.Score
		w, _ := ParseWeights(json.RawMessage(`{"blastRadius":{"fanIn":0.6}}`))
		if got := Compute(in, w).BlastRadius.Score; def != 30 || got != 60 {
			t.Errorf("default %d, override %d, want 30 and 60", def, got)
		}
	})
	for name, raw := range map[string]string{
		"unknown kind":   `{"risk":{"fanIn":0.1}}`,
		"unknown factor": `{"task":{"mood":0.1}}`,
		"weight above 1": `{"task":{"novelty":1.5}}`,
		"negative":       `{"task":{"novelty":-0.1}}`,
		"not an object":  `[1]`,
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			if _, err := ParseWeights(json.RawMessage(raw)); err == nil {
				t.Errorf("ParseWeights(%s) accepted", raw)
			}
		})
	}
}

func TestS04_AC5_scoresAreRoundedAndClamped(t *testing.T) {
	for _, tc := range []struct {
		in   float64
		want int
	}{{-5, 0}, {0, 0}, {14.4, 14}, {14.5, 15}, {99.6, 100}, {140, 100}} {
		if got := clampScore(tc.in); got != tc.want {
			t.Errorf("clampScore(%v) = %d, want %d", tc.in, got, tc.want)
		}
	}
	all := Weights{KindBlastRadius: {}}
	for name := range DefaultWeights()[KindBlastRadius] {
		all[KindBlastRadius][name] = 1
	}
	w, err := WithOverrides(all)
	if err != nil {
		t.Fatal(err)
	}
	if got := Compute(Input{Impact: common.ImpactSet{SharedModules: strs(5), SchemaEntities: strs(5)}, Callers: 100}, w).BlastRadius.Score; got != 100 {
		t.Errorf("maxed factors with weights above 1 in total gave %d, want 100", got)
	}
	for _, f := range Compute(Input{Callers: 9999}, DefaultWeights()).BlastRadius.Factors {
		if f.Value < 0 || f.Value > 1 {
			t.Errorf("%s value %v is outside 0..1", f.Name, f.Value)
		}
	}
}

func TestS04_AC5_rationaleValidation(t *testing.T) {
	score := Compute(Input{Impact: common.ImpactSet{SharedModules: strs(2)}, Callers: 40}, DefaultWeights()).BlastRadius
	long := strings.Repeat("word ", MaxRationaleWords+1) + "fan-in shared modules schema changes"
	for name, tc := range map[string]struct {
		text string
		want bool
	}{
		"three factor names":      {"Fan-in, shared modules and schema changes lead.", true},
		"factor ids work":         {"fanIn, sharedModules, schemaChanges lead.", true},
		"case and spacing":        {"FAN IN and Shared-Modules and SCHEMA CHANGES.", true},
		"two factors":             {"Fan-in and shared modules lead.", false},
		"one factor":              {"The fan-in is wide.", false},
		"same factor three times": {"fan-in fan-in fan-in", false},
		"empty":                   {"  ", false},
		"over the word limit":     {long, false},
	} {
		if got := ValidRationale(tc.text, score); got != tc.want {
			t.Errorf("%s: ValidRationale = %v, want %v", name, got, tc.want)
		}
	}
	exactly := strings.Repeat("word ", MaxRationaleWords-5) + "fan-in shared modules schema changes"
	if n := len(strings.Fields(exactly)); n != MaxRationaleWords || !ValidRationale(exactly, score) {
		t.Errorf("a %d-word rationale was rejected", n)
	}
	if tmpl := TemplateRationale(score); !ValidRationale(tmpl, score) || len(strings.Fields(tmpl)) > MaxRationaleWords {
		t.Errorf("the template %q does not pass its own validation", tmpl)
	}
}

func TestS04_AC5_templateBreaksTiesByWeightThenName(t *testing.T) {
	score := common.ComplexityScore{Kind: KindBlastRadius, Score: 0, Factors: []common.ScoreFactor{
		{Name: FactorConfigFlags, Weight: 0.1}, {Name: FactorFanIn, Weight: 0.3}, {Name: FactorAPIBreaking, Weight: 0.1}, {Name: FactorSharedModules, Weight: 0.2},
	}}
	got := []string{}
	for _, f := range topFactors(score, 3) {
		got = append(got, f.Name)
	}
	if want := []string{FactorFanIn, FactorSharedModules, FactorAPIBreaking}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("top = %v, want %v", got, want)
	}
}

func TestS04_AC5_cosineAndNovelty(t *testing.T) {
	for name, tc := range map[string]struct {
		a, b []float32
		want float64
	}{
		"identical":  {[]float32{1, 2}, []float32{1, 2}, 1},
		"orthogonal": {[]float32{1, 0}, []float32{0, 1}, 0},
		"zero":       {[]float32{0, 0}, []float32{1, 1}, 0},
		"mismatch":   {[]float32{1}, []float32{1, 1}, 0},
		"opposite":   {[]float32{1, 0}, []float32{-1, 0}, 0},
	} {
		if got := cosine(tc.a, tc.b); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s: cosine = %v, want %v", name, got, tc.want)
		}
	}
}
