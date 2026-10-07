package scenario

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/schemas"
	voicescenario "bitbucket.org/ttec-digital-ip/hos-forgeqa/skills/roles/qa/voice-scenario"
)

// The voice-writer golden eval: every case in testdata/eval/cases.json runs the
// writer with the mock model and is scored on schema validity, Validate, status,
// route, ASR-safe transcript expectations and turn alternation. The suite
// passes when the share of passing cases reaches testdata/eval/threshold.json.

type evalCase struct {
	Name   string `json:"name"`
	Env    string `json:"env"`
	Ticket struct {
		Key     string `json:"key"`
		Summary string `json:"summary"`
		ACs     []struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"acs"`
	} `json:"ticket"`
	Steps []struct {
		ID       string `json:"id"`
		ACID     string `json:"acId"`
		Action   string `json:"action"`
		Expected string `json:"expected"`
	} `json:"steps"`
	Reply  json.RawMessage `json:"reply"`
	Expect struct {
		Status                Status   `json:"status"`
		Route                 string   `json:"route"`
		ReasonContains        []string `json:"reasonContains"`
		TranscriptAny         []string `json:"transcriptAny"`
		AlternatingTurns      bool     `json:"alternatingTurns"`
		RouteRequestFeatures  []string `json:"routeRequestFeatures"`
		RouteRequestLanguages []string `json:"routeRequestLanguages"`
	} `json:"expect"`
}

func loadEvalCases(t *testing.T) []evalCase {
	t.Helper()
	data, err := os.ReadFile("testdata/eval/cases.json")
	if err != nil {
		t.Fatalf("read cases: %v", err)
	}
	var cases []evalCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatalf("parse cases: %v", err)
	}
	return cases
}

func evalThreshold(t *testing.T) float64 {
	t.Helper()
	data, err := os.ReadFile("testdata/eval/threshold.json")
	if err != nil {
		t.Fatalf("read threshold: %v", err)
	}
	var th struct {
		MinScore float64 `json:"minScore"`
	}
	if err := json.Unmarshal(data, &th); err != nil {
		t.Fatalf("parse threshold: %v", err)
	}
	return th.MinScore
}

// runEvalCase returns the failed checks of one case; none means it passed.
func runEvalCase(t *testing.T, c evalCase, routes []Route) []string {
	t.Helper()
	ticket := common.Ticket{Key: c.Ticket.Key, Summary: c.Ticket.Summary}
	for _, a := range c.Ticket.ACs {
		ticket.AcceptanceCriteria = append(ticket.AcceptanceCriteria, ac(a.ID, a.Text))
	}
	var set common.TestStepSet
	for _, s := range c.Steps {
		set.Steps = append(set.Steps, voiceStep(s.ID, s.ACID, s.Action, s.Expected))
	}
	w := &Writer{Models: &stubModels{replies: []string{string(c.Reply)}}, Env: c.Env}
	out, err := w.Write(context.Background(), ticket, CasesFromSteps(set), common.CodeBrief{}, nil, routes)
	if err != nil {
		return []string{"write: " + err.Error()}
	}
	if len(out) != 1 {
		return []string{fmt.Sprintf("scenarios: got %d, want 1", len(out))}
	}
	s := out[0]
	var failed []string
	check := func(ok bool, what string) {
		if !ok {
			failed = append(failed, what)
		}
	}
	check(ValidateSchema(s.Timeline()) == nil, "schema")
	check(Validate(s).OK(), "validate")
	check(s.Status == c.Expect.Status, fmt.Sprintf("status %q, want %q", s.Status, c.Expect.Status))
	check(s.Route == c.Expect.Route, fmt.Sprintf("route %q, want %q", s.Route, c.Expect.Route))
	check(s.CanCompile() == (c.Expect.Status == StatusDraft), "canCompile")
	for _, want := range c.Expect.ReasonContains {
		check(strings.Contains(s.RouteReason, want), "reason lacks "+want)
	}
	if len(c.Expect.TranscriptAny) > 0 {
		found := false
		for _, e := range s.Expectations {
			var got string
			if e.Source == "TRANSCRIPT" && json.Unmarshal(e.Expected, &got) == nil &&
				(e.Op == "ContainsAnyI" || e.Op == "ContainsI") && got == strings.Join(c.Expect.TranscriptAny, "|") {
				found = true
			}
		}
		check(found, "no TRANSCRIPT expectation with alternates "+strings.Join(c.Expect.TranscriptAny, "|"))
	}
	for _, e := range s.Expectations {
		check(!(e.Source == "TRANSCRIPT" && e.Op == "="), "TRANSCRIPT equality survived")
	}
	if c.Expect.AlternatingTurns {
		for i := 1; i < len(s.Turns); i++ {
			check(s.Turns[i].Party != s.Turns[i-1].Party, fmt.Sprintf("turn %d repeats the party", i))
		}
	}
	if len(c.Expect.RouteRequestFeatures) > 0 {
		rr := s.RouteRequest
		check(rr != nil && sameSet(rr.Features, c.Expect.RouteRequestFeatures), "routeRequest features")
		check(rr != nil && sameSet(rr.Languages, c.Expect.RouteRequestLanguages), "routeRequest languages")
	}
	return failed
}

func sameSet(a, b []string) bool {
	x, y := append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	return strings.Join(x, ",") == strings.Join(y, ",")
}

func TestEval_AC5_voiceWriterGolden(t *testing.T) {
	cases, routes := loadEvalCases(t), loadRoutes(t)
	if len(cases) < 7 {
		t.Fatalf("golden suite has %d cases, want at least 7", len(cases))
	}
	passed := 0
	for _, c := range cases {
		if failed := runEvalCase(t, c, routes); len(failed) > 0 {
			t.Errorf("case %s failed: %s", c.Name, strings.Join(failed, "; "))
			continue
		}
		passed++
	}
	score := float64(passed) / float64(len(cases))
	t.Logf("voice-writer eval: %d/%d cases pass, score %.2f, threshold %.2f", passed, len(cases), score, evalThreshold(t))
	if score < evalThreshold(t) {
		t.Fatalf("score %.2f is below the threshold %.2f", score, evalThreshold(t))
	}
}

func TestEval_AC5_aWrongRouteLowersTheScore(t *testing.T) {
	cases, routes := loadEvalCases(t), loadRoutes(t)
	cases[0].Expect.Route = "glossary"
	failed := runEvalCase(t, cases[0], routes)
	if len(failed) == 0 {
		t.Fatal("a case expecting the wrong route passed")
	}
	if !strings.Contains(strings.Join(failed, ";"), "route") {
		t.Fatalf("failures %v do not name the route", failed)
	}
}

func TestPrompt_AC5_frontMatterNamesModelAndSchema(t *testing.T) {
	parts := strings.SplitN(voicescenario.Prompt, "---\n", 3)
	if len(parts) != 3 || parts[0] != "" {
		t.Fatalf("prompt has no front-matter")
	}
	meta := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(parts[1]), "\n") {
		k, v, _ := strings.Cut(line, ":")
		meta[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	if meta["name"] != "S06-voice-scenario" || meta["model"] != ModelLogical || meta["version"] == "" {
		t.Fatalf("front-matter = %v", meta)
	}
	if _, err := schemas.FS.ReadFile(meta["schema"] + ".json"); err != nil {
		t.Fatalf("schema %q does not exist: %v", meta["schema"], err)
	}
	for _, rule := range []string{"ContainsAnyI", "no numeric", "synthetic", "Do not invent"} {
		if !strings.Contains(strings.ToLower(parts[2]), strings.ToLower(rule)) {
			t.Errorf("prompt lacks the rule %q", rule)
		}
	}
}
