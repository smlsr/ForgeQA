package brief_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/brief"
)

func TestBrief_normalizeFillsTheLiveSchemaFieldsFromTheRichOnes(t *testing.T) {
	b := validBrief()
	b.ExistingTestRefs = []brief.TestRef{{File: "service_test.go", RelatesToAC: []string{"AC-1"}}}
	b.UnknownQuestions = []brief.Question{{Text: " How is Redis seeded? ", Why: "needed", Blocks: []string{"AC-1"}}, {Text: "  "}}
	b.Normalize()

	if got := b.Workflows[0].Steps; len(got) != 3 || got[1] != "Service.Handle" {
		t.Errorf("steps = %v, want the symbols of stepRefs", got)
	}
	if len(b.ExistingTests) != 1 || b.ExistingTests[0] != "service_test.go" {
		t.Errorf("existingTests = %v", b.ExistingTests)
	}
	if len(b.Unknowns) != 1 || b.Unknowns[0] != "How is Redis seeded?" || len(b.UnknownQuestions) != 1 {
		t.Errorf("unknowns = %v, questions = %v", b.Unknowns, b.UnknownQuestions)
	}
	want := map[string]string{"build": "unknown", "run": "discovered", "seed": "unknown", "test": "memory"}
	for k, v := range want {
		if b.HowTo.Sources[k] != v {
			t.Errorf("howTo source %s = %q, want %q", k, b.HowTo.Sources[k], v)
		}
	}
}

func TestBrief_validateAcceptsTheLiveSchemaShapeWithTheExtras(t *testing.T) {
	b := validBrief()
	b.Normalize()
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(b)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc["howTo"]; !ok {
		t.Error("howTo is required by schemas/code-brief.json and must always be present")
	}
	steps := doc["workflows"].([]any)[0].(map[string]any)["steps"].([]any)
	if _, ok := steps[0].(string); !ok {
		t.Errorf("workflow steps must stay strings for the live schema, got %T", steps[0])
	}
}

func TestBrief_validateRejectsWhatTheSchemaAndTheRulesRefuse(t *testing.T) {
	cases := map[string]func(*brief.Brief){
		"negative tokens":       func(b *brief.Brief) { b.Tokens = -1 },
		"nameless structure":    func(b *brief.Brief) { b.DataStructures = []brief.DataStructure{{Fields: []string{"a"}}} },
		"nameless workflow":     func(b *brief.Brief) { b.Workflows = []brief.Workflow{{Steps: []string{"a"}}} },
		"step without a symbol": func(b *brief.Brief) { b.Workflows[0].StepRefs[0].Symbol = " " },
		"test without a file":   func(b *brief.Brief) { b.ExistingTestRefs = []brief.TestRef{{}} },
		"unknown how-to source": func(b *brief.Brief) { b.HowTo.Sources["run"] = "guessed" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			b := validBrief()
			b.Normalize()
			mutate(&b)
			if err := b.Validate(); !errors.Is(err, brief.ErrInvalidBrief) {
				t.Fatalf("Validate = %v, want ErrInvalidBrief", err)
			}
		})
	}
}

func TestLimits_defaultsAndConfig(t *testing.T) {
	d := brief.LimitsFrom(nil)
	if d.MaxTokens != 60000 || d.MaxMinutes != 10 || d.MaxToolCalls != 40 {
		t.Errorf("defaults = %+v, want 60000 tokens, 10 minutes, 40 tool calls", d)
	}
	c := brief.LimitsFrom(&common.BriefConfig{MaxTokens: 2000, MaxMinutes: 3})
	if c.MaxTokens != 2000 || c.MaxMinutes != 3 || c.MaxToolCalls != 40 {
		t.Errorf("configured = %+v", c)
	}
	if c.Wall().Minutes() != 3 {
		t.Errorf("Wall = %v", c.Wall())
	}
}

func TestMemStore_roundTripAndValidation(t *testing.T) {
	st := brief.NewMemStore()
	b := validBrief()
	b.Normalize()
	if got, err := st.ByRun(context.Background(), projectID, "r-1"); err != nil || got != nil {
		t.Fatalf("ByRun before Save = %v, %v", got, err)
	}
	if err := st.Save(context.Background(), projectID, "r-1", b, brief.Usage{TokensIn: 5, TokensOut: 7}); err != nil {
		t.Fatal(err)
	}
	got, err := st.ByRun(context.Background(), projectID, "r-1")
	if err != nil || got == nil || got.HowTo.Test != "make test" {
		t.Fatalf("ByRun = %+v, %v", got, err)
	}
	if st.UsageOf(projectID, "r-1").TokensOut != 7 || st.Rows() != 1 {
		t.Errorf("usage %+v rows %d", st.UsageOf(projectID, "r-1"), st.Rows())
	}
	b.Tokens = -1
	if err := st.Save(context.Background(), projectID, "r-2", b, brief.Usage{}); !errors.Is(err, brief.ErrInvalidBrief) {
		t.Errorf("Save of an invalid brief = %v, want ErrInvalidBrief", err)
	}
}
