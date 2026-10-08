package scenario

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func hos42() (common.Ticket, []Case) {
	ticket := ticketWith("HOS-42", "Real-time translation for refund calls",
		ac("AC-1", "Given an ES caller disputing a charge and an EN agent, when the agent confirms the refund, then the call is translated both ways and the amount is spoken."))
	set := common.TestStepSet{Steps: []common.Step{
		voiceStep("vc1.1", "AC-1", "Caller says in Spanish that she was charged twice", "Agent hears the complaint in English"),
		voiceStep("vc1.2", "AC-1", "Agent confirms the refund", "Agent says the refund amount 49.99"),
		{ID: "api.1", ACID: "AC-1", Action: "POST /refunds", Expected: "201", ProvedBy: []string{"gotest"}},
	}}
	return ticket, CasesFromSteps(set)
}

func hos42Reply(t *testing.T) string {
	t.Helper()
	return mustJSON(t, map[string]any{
		"name":      "refund-es-en",
		"route":     "ignored-by-the-writer",
		"languages": map[string]string{"caller": "es-MX", "agent": "en-US"},
		"turns": []common.VoiceTurn{
			{Party: "caller", Lang: "es-MX", Text: "Me cobraron dos veces y quiero un reembolso."},
			{Party: "agent", Lang: "en-US", Text: "I am sorry. I will refund 49.99 right now."},
			{Party: "caller", Lang: "es-MX", Text: "Gracias."},
		},
		"expectations": []map[string]any{
			{"source": "STATS", "location": "legs", "op": "=", "expected": 2, "acId": "AC-1"},
			{"source": "SCORE", "location": "analysis.csat_score.score", "op": "Range", "expected": "3,5"},
		},
		"agentAssertions": []common.VoiceAgentAssertion{{Kind: "wer", Target: "caller", Threshold: 0.15}},
		"features":        []string{"translation"},
	})
}

func TestWriter_AC1_hos42TranslationScenario(t *testing.T) {
	ticket, cases := hos42()
	if len(cases) != 1 || cases[0].ID != "vc1" || len(cases[0].Steps) != 2 {
		t.Fatalf("CasesFromSteps = %+v, want one voice case vc1 with two steps", cases)
	}
	models := &stubModels{replies: []string{hos42Reply(t)}}
	store := NewMemStore()
	w := &Writer{Models: models, Store: store, ProjectID: "01PROJECT"}

	out, err := w.Write(context.Background(), ticket, cases, common.CodeBrief{}, nil, loadRoutes(t))
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("got %d scenarios, want one per voice case", len(out))
	}
	s := out[0]
	if s.Status != StatusDraft || !s.CanCompile() {
		t.Fatalf("status %q, can compile %v", s.Status, s.CanCompile())
	}
	if s.Route != "12345-deepl" {
		t.Fatalf("route = %q, want 12345-deepl", s.Route)
	}
	for _, want := range []string{"translation", "es"} {
		if !strings.Contains(s.RouteReason, want) {
			t.Errorf("routeReason %q lacks %q", s.RouteReason, want)
		}
	}
	if s.Languages == nil || s.Languages.Caller != "es-MX" || s.Languages.Agent != "en-US" {
		t.Fatalf("languages = %+v", s.Languages)
	}
	langs := []string{"es-MX", "en-US", "es-MX"}
	for i, turn := range s.Turns {
		wantParty := []string{"caller", "agent"}[i%2]
		if turn.Party != wantParty || turn.Lang != langs[i] {
			t.Errorf("turn %d = %s/%s, want %s/%s", i, turn.Party, turn.Lang, wantParty, langs[i])
		}
	}
	sources := map[string]bool{}
	for _, e := range s.Expectations {
		sources[e.Source] = true
		if e.ACID != "AC-1" {
			t.Errorf("expectation %+v has no acId AC-1", e)
		}
	}
	for _, want := range []string{"TRANSCRIPT", "STATS", "SCORE"} {
		if !sources[want] {
			t.Errorf("no %s expectation in %+v", want, s.Expectations)
		}
	}
	if rep := Validate(s); !rep.OK() {
		t.Fatalf("Validate: %v", rep.Errors)
	}
	if err := ValidateSchema(s.Timeline()); err != nil {
		t.Fatalf("schema: %v", err)
	}
	if got := s.ACIDs; len(got) != 1 || got[0] != "AC-1" {
		t.Fatalf("acIds = %v", got)
	}

	recs := store.All()
	if len(recs) != 1 || recs[0].Status != StatusDraft || recs[0].ProjectID != "01PROJECT" || recs[0].Route != "12345-deepl" || recs[0].ID != s.ID {
		t.Fatalf("persisted %+v", recs)
	}
	var tl common.VoiceScenario
	if err := json.Unmarshal(recs[0].Timeline, &tl); err != nil || tl.Route != "12345-deepl" {
		t.Fatalf("stored timeline: %v %+v", err, tl)
	}
}

func TestWriter_AC3_needsRouteWhenNoRouteOffersFeature(t *testing.T) {
	ticket := ticketWith("HOS-52", "Empathy scoring on translated calls",
		ac("AC-1", "Given a frustrated ES caller, when the agent is empathetic, then empathy_scoring rates the agent turns."))
	cases := CasesFromSteps(common.TestStepSet{Steps: []common.Step{
		voiceStep("e1.1", "AC-1", "Frustrated caller explains the problem", "Agent empathy is scored"),
	}})
	reply := mustJSON(t, map[string]any{
		"name": "empathy-es",
		"turns": []common.VoiceTurn{
			{Party: "caller", Lang: "es-MX", Text: "Estoy muy molesta."},
			{Party: "agent", Lang: "en-US", Text: "I understand."},
		},
		"features": []string{"empathy_scoring"},
	})
	store := NewMemStore()
	w := &Writer{Models: &stubModels{replies: []string{reply}}, Store: store, ProjectID: "01PROJECT"}
	out, err := w.Write(context.Background(), ticket, cases, common.CodeBrief{}, nil, loadRoutes(t))
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	s := out[0]
	if s.Status != StatusNeedsRoute {
		t.Fatalf("status = %q, want needs_route", s.Status)
	}
	if s.CanCompile() || s.Route != "" {
		t.Fatalf("a needs_route scenario must have no route and no compile: route %q", s.Route)
	}
	rr := s.RouteRequest
	if rr == nil || !contains(rr.Features, "empathy_scoring") || strings.Join(rr.Languages, ",") != "en,es" || rr.Dest == "" || rr.Reason == "" {
		t.Fatalf("routeRequest = %+v", rr)
	}
	if rep := Validate(s); !rep.OK() {
		t.Fatalf("Validate: %v", rep.Errors)
	}
	if err := ValidateSchema(s.Timeline()); err != nil {
		t.Fatalf("schema: %v", err)
	}
	if recs := store.All(); len(recs) != 1 || recs[0].Status != StatusNeedsRoute {
		t.Fatalf("persisted %+v", recs)
	}
}

func TestWriter_AC4_amountUsesContainsAnyIWithAlternates(t *testing.T) {
	ticket, cases := hos42()
	for name, reply := range map[string]string{
		"model gave no amount expectation": hos42Reply(t),
		"model asserted the amount with =": mustJSON(t, map[string]any{
			"name":  "refund",
			"turns": []common.VoiceTurn{{Party: "caller", Lang: "es-MX", Text: "Hola"}, {Party: "agent", Lang: "en-US", Text: "Refund 49.99."}},
			"expectations": []map[string]any{
				{"source": "TRANSCRIPT", "location": "elements[].text", "op": "=", "expected": "49.99", "acId": "AC-1"},
			},
		}),
	} {
		t.Run(name, func(t *testing.T) {
			w := &Writer{Models: &stubModels{replies: []string{reply}}}
			out, err := w.Write(context.Background(), ticket, cases, common.CodeBrief{}, nil, loadRoutes(t))
			if err != nil {
				t.Fatalf("Write: %v", err)
			}
			var found []common.VoiceExpectation
			for _, e := range out[0].Expectations {
				if e.Source == "TRANSCRIPT" {
					found = append(found, e)
				}
			}
			if len(found) != 1 {
				t.Fatalf("TRANSCRIPT expectations = %+v, want exactly one for the amount", found)
			}
			if found[0].Op != "ContainsAnyI" || string(found[0].Expected) != `"49.99|forty-nine ninety-nine|49,99"` || found[0].Op == "=" {
				t.Fatalf("expectation = %s %s", found[0].Op, found[0].Expected)
			}
		})
	}
}

func TestWriter_AC5_oneScenarioPerVoiceCase(t *testing.T) {
	ticket := ticketWith("HOS-60", "Two calls",
		ac("AC-1", "Given an EN caller, when it calls, then legs are 2."), ac("AC-2", "Given an EN caller, when it presses 1, then DTMF is counted."))
	cases := CasesFromSteps(common.TestStepSet{Steps: []common.Step{
		voiceStep("a.1", "AC-1", "call", "two legs"),
		voiceStep("b.1", "AC-2", "press 1", "dtmf counted"),
		voiceStep("b.2", "AC-2", "hang up", "bye seen"),
	}})
	if len(cases) != 2 || cases[0].ID != "a" || cases[1].ID != "b" || len(cases[1].Steps) != 2 {
		t.Fatalf("cases = %+v", cases)
	}
	reply := mustJSON(t, map[string]any{"turns": []common.VoiceTurn{
		{Party: "caller", Lang: "en-US", Text: "Hello", DTMF: "1"}, {Party: "agent", Lang: "en-US", Text: "Hi"}}})
	models := &stubModels{replies: []string{reply}}
	w := &Writer{Models: models}
	out, err := w.Write(context.Background(), ticket, cases, common.CodeBrief{}, nil, loadRoutes(t))
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if len(out) != 2 || len(models.requests) != 2 {
		t.Fatalf("scenarios %d, model calls %d, want 2 and 2", len(out), len(models.requests))
	}
	if out[0].ID == out[1].ID || out[0].ID == "" {
		t.Fatalf("ids %q %q must be distinct and set", out[0].ID, out[1].ID)
	}
	if out[1].ACIDs[0] != "AC-2" || out[0].ACIDs[0] != "AC-1" {
		t.Fatalf("acIds %v %v", out[0].ACIDs, out[1].ACIDs)
	}
	if out[0].Name != "hos-60-a" {
		t.Fatalf("default name = %q", out[0].Name)
	}
	if out[0].Audio == nil || out[0].Audio.LeadInMs != 3000 || out[0].Audio.Channels.Caller != "L" || out[0].Audio.Codec != "pcmu" {
		t.Fatalf("audio = %+v", out[0].Audio)
	}
	if out[0].Turns[1].GapMs != 600 {
		t.Fatalf("default gap = %d", out[0].Turns[1].GapMs)
	}
}

func TestWriter_AC5_requestCarriesPromptSchemaAndOnlyActiveVoiceMemory(t *testing.T) {
	ticket, cases := hos42()
	memory := []common.MemoryEntry{
		{Section: common.MemorySectionVoice, Status: common.MemoryStatusActive, Body: "caller is left channel"},
		{Section: common.MemorySectionVoice, Status: common.MemoryStatusProposed, Body: "proposed fact"},
		{Section: common.MemorySectionGlossary, Status: common.MemoryStatusActive, Body: "glossary fact"},
	}
	w := &Writer{Models: &stubModels{}, RunID: "run-1"}
	req, err := w.Request(ticket, cases[0], common.CodeBrief{Integrations: []string{"deepl"}}, memory, loadRoutes(t))
	if err != nil {
		t.Fatalf("Request: %v", err)
	}
	if req.Logical != "qa-voice-writer" || req.Stage != common.StageS06 || req.RunID != "run-1" {
		t.Fatalf("request = %+v", req)
	}
	if !strings.Contains(req.System, "S06 voice scenario writer") || !strings.HasPrefix(req.System, "---\nname: S06-voice-scenario") {
		t.Fatalf("system prompt is not the embedded prompt")
	}
	if req.JSONSchema == nil || !json.Valid([]byte(*req.JSONSchema)) || !strings.Contains(*req.JSONSchema, "VoiceTurn") {
		t.Fatalf("schema not attached")
	}
	body := req.Messages[0].Content
	for _, want := range []string{"caller is left channel", "12345-deepl", "49.99", "deepl"} {
		if !strings.Contains(body, want) {
			t.Errorf("user message lacks %q", want)
		}
	}
	for _, not := range []string{"proposed fact", "glossary fact"} {
		if strings.Contains(body, not) {
			t.Errorf("user message carries %q", not)
		}
	}
}

func TestWriter_AC5_badModelOutputIsReported(t *testing.T) {
	ticket, cases := hos42()
	routes := loadRoutes(t)
	bad := map[string]string{
		"not json":          "I cannot help with that",
		"no turns":          `{"name":"x"}`,
		"overlap w/o start": mustJSON(t, map[string]any{"turns": []common.VoiceTurn{{Party: "caller", Lang: "es-MX", Text: "a"}, {Party: "agent", Lang: "en-US", Text: "b", Overlap: true}}}),
		"dtmf with X":       mustJSON(t, map[string]any{"turns": []common.VoiceTurn{{Party: "caller", Lang: "es-MX", Text: "a", DTMF: "1X"}, {Party: "agent", Lang: "en-US", Text: "b"}}}),
	}
	for name, reply := range bad {
		t.Run(name, func(t *testing.T) {
			store := NewMemStore()
			w := &Writer{Models: &stubModels{replies: []string{reply}}, Store: store, ProjectID: "p"}
			out, err := w.Write(context.Background(), ticket, cases, common.CodeBrief{}, nil, routes)
			if !errors.Is(err, ErrInvalidDraft) {
				t.Fatalf("err = %v, want ErrInvalidDraft", err)
			}
			if len(out) != 0 || len(store.All()) != 0 {
				t.Fatalf("an invalid draft was returned or stored: %d %d", len(out), len(store.All()))
			}
		})
	}
}

func TestWriter_AC5_fencedJSONAndTextReply(t *testing.T) {
	ticket, cases := hos42()
	reply := "```json\n" + hos42Reply(t) + "\n```"
	m := &textModels{text: reply}
	w := &Writer{Models: m}
	out, err := w.Write(context.Background(), ticket, cases, common.CodeBrief{}, nil, loadRoutes(t))
	if err != nil || out[0].Route != "12345-deepl" {
		t.Fatalf("Write: %v %+v", err, out)
	}
}

type textModels struct {
	stubModels
	text string
}

func (m *textModels) Complete(context.Context, common.ModelRequest) (common.ModelResponse, error) {
	return common.ModelResponse{Text: m.text}, nil
}

func TestWriter_AC5_modelFailureAndMisconfiguration(t *testing.T) {
	ticket, cases := hos42()
	boom := errors.New("budget")
	w := &Writer{Models: &stubModels{err: boom}}
	if _, err := w.Write(context.Background(), ticket, cases, common.CodeBrief{}, nil, nil); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the model error", err)
	}
	if _, err := (&Writer{}).Write(context.Background(), ticket, cases, common.CodeBrief{}, nil, nil); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("no models: %v", err)
	}
	if _, err := (&Writer{Models: &stubModels{}, Store: NewMemStore()}).Write(context.Background(), ticket, cases, common.CodeBrief{}, nil, nil); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("store without project: %v", err)
	}
}

func TestWriter_AC5_fakeRouterUnscriptedIsInvalidDraft(t *testing.T) {
	ticket, cases := hos42()
	w := &Writer{Models: fakes.NewModels()}
	if _, err := w.Write(context.Background(), ticket, cases, common.CodeBrief{}, nil, loadRoutes(t)); !errors.Is(err, ErrInvalidDraft) {
		t.Fatalf("err = %v, want ErrInvalidDraft", err)
	}
}

func TestWriter_AC5_fakeRouterScriptedByPromptHash(t *testing.T) {
	ticket, cases := hos42()
	w := &Writer{Models: nil}
	req, err := w.Request(ticket, cases[0], common.CodeBrief{}, nil, loadRoutes(t))
	if err != nil {
		t.Fatal(err)
	}
	w.Models = fakes.NewModels().Reply(fakes.PromptHash(req), hos42Reply(t))
	out, err := w.Write(context.Background(), ticket, cases, common.CodeBrief{}, nil, loadRoutes(t))
	if err != nil || out[0].Route != "12345-deepl" {
		t.Fatalf("Write: %v %+v", err, out)
	}
}

func TestMemStore_AC5_saveReplacesAndRejectsBlankIDs(t *testing.T) {
	m := NewMemStore()
	if err := m.Save(context.Background(), Record{}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("blank: %v", err)
	}
	_ = m.Save(context.Background(), Record{ID: "1", ProjectID: "p", Name: "a"})
	_ = m.Save(context.Background(), Record{ID: "1", ProjectID: "p", Name: "b"})
	if recs := m.All(); len(recs) != 1 || recs[0].Name != "b" {
		t.Fatalf("records = %+v", recs)
	}
}
