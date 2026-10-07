package applicability

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

func evaluate(t *testing.T, e *Engine, in Input) []Decision {
	t.Helper()
	ds, err := e.Evaluate(ctx(), in)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	return ds
}

func mustFind(t *testing.T, ds []Decision, kind common.TestKind) Decision {
	t.Helper()
	d, ok := Find(ds, kind)
	if !ok {
		t.Fatalf("no decision for %s", kind)
	}
	return d
}

func TestApplicability_AC1_loggerTicketLoadsNoBrowserNoSIP(t *testing.T) {
	ds := evaluate(t, New(), loggerFixture())
	want := map[common.TestKind]bool{
		common.TestKindUi: false, common.TestKindVoice: false, common.TestKindPerf: false,
		common.TestKindObservability: true, common.TestKindUnit: true, common.TestKindIntegration: true,
		common.TestKindVisual: false, common.TestKindA11y: false,
	}
	for kind, applicable := range want {
		if d := mustFind(t, ds, kind); d.Applicable != applicable {
			t.Errorf("%s applicable = %v, want %v (reason %q)", kind, d.Applicable, applicable, d.Reason)
		}
	}
	voice := mustFind(t, ds, common.TestKindVoice)
	if voice.Reason != "no voice surfaces, no voice area, not requested" {
		t.Errorf("voice reason = %q", voice.Reason)
	}
	if voice.Source != SourceRule {
		t.Errorf("voice source = %q, want rule", voice.Source)
	}
	for _, d := range ds {
		if d.Reason == "" {
			t.Errorf("%s has no reason", d.Kind)
		}
	}

	cases := casesFor(ds)
	for _, banned := range []string{"playwright-ui", "twoway-voice-e2e", "visual-snapshot", "axe-a11y"} {
		if slices.Contains(cases, banned) {
			t.Errorf("S06/S08 would plan a %s case for a logger-only ticket (Q8)", banned)
		}
	}
	if !slices.Contains(cases, "structured-log-assert") || !slices.Contains(cases, "gotest") {
		t.Errorf("downstream cases = %v, want the log assertion and the unit test", cases)
	}
}

func TestApplicability_AC2_voiceSurfaceTurnsVoiceOn(t *testing.T) {
	d := mustFind(t, evaluate(t, New(), voiceFixture()), common.TestKindVoice)
	if !d.Applicable || d.Source != SourceRule {
		t.Fatalf("voice = %+v, want applicable from a rule", d)
	}
	for _, part := range []string{"services/voice/router.go", "services/voice/"} {
		if !strings.Contains(d.Reason, part) {
			t.Errorf("reason %q does not name the matched path %q", d.Reason, part)
		}
	}
}

func TestApplicability_AC3_projectNeverBeatsVoiceSurfaceHumanBeatsProject(t *testing.T) {
	in := voiceFixture()
	in.Policy = Policy{common.TestKindVoice: ModeNever}
	d := mustFind(t, evaluate(t, New(), in), common.TestKindVoice)
	if d.Applicable || d.Source != SourceProjectDefault {
		t.Fatalf("voice = %+v, want not applicable from project_default", d)
	}

	in.Overrides = []Override{{Kind: common.TestKindVoice, Applicable: true, Actor: "user:ana"}}
	d = mustFind(t, evaluate(t, New(), in), common.TestKindVoice)
	if !d.Applicable || d.Source != SourceHuman || d.Actor != "user:ana" {
		t.Fatalf("voice = %+v, want applicable from human user:ana", d)
	}
	if !strings.Contains(d.Reason, "user:ana") {
		t.Errorf("reason %q does not name the actor", d.Reason)
	}
	if got := d.Common(); got.Source != common.DecisionSourceHuman || got.Actor != "user:ana" {
		t.Errorf("Common() = %+v", got)
	}
}

func TestApplicability_AC4_realCallRequestConfirmedByPlanner(t *testing.T) {
	in := blank()
	in.Ticket.AcceptanceCriteria = []common.AcceptanceCriterion{
		ac("AC-1", "Given the greeting change, when we validate end-to-end with a real call, then the caller hears the new greeting."),
	}
	const phrase = "validate end-to-end with a real call"

	var asked []Question
	planner := PlannerFunc(func(_ context.Context, q Question) (Verdict, error) {
		asked = append(asked, q)
		return Verdict{Applicable: true, Reason: "the ticket asks for a real call"}, nil
	})
	d := mustFind(t, evaluate(t, New(WithPlanner(planner)), in), common.TestKindVoice)
	if !d.Applicable || d.Source != SourceModel {
		t.Fatalf("voice = %+v, want applicable from model", d)
	}
	if !strings.Contains(d.Reason, phrase) {
		t.Errorf("reason %q does not quote %q", d.Reason, phrase)
	}
	if len(asked) != 1 || asked[0].Kind != common.TestKindVoice || asked[0].RunID != in.Run.ID {
		t.Errorf("planner asked %+v, want one voice question for the run", asked)
	}

	for name, e := range map[string]*Engine{
		"no planner":       New(),
		"planner declines": New(WithPlanner(always(false))),
		"planner fails": New(WithPlanner(PlannerFunc(func(context.Context, Question) (Verdict, error) {
			return Verdict{}, errors.New("model down")
		}))),
	} {
		d := mustFind(t, evaluate(t, e, in), common.TestKindVoice)
		if d.Applicable {
			t.Errorf("%s: voice applies without confirmation: %+v", name, d)
		}
		if !strings.Contains(d.Reason, phrase) {
			t.Errorf("%s: reason %q does not quote the request", name, d.Reason)
		}
	}
}

func TestApplicability_AC4_modelPlannerThroughTheRouter(t *testing.T) {
	in := blank()
	in.Ticket.AcceptanceCriteria = []common.AcceptanceCriterion{
		ac("AC-1", "Given the change, when we validate end-to-end with a real call, then it works."),
	}
	q := Question{Kind: common.TestKindVoice, Quote: "Given the change, when we validate end-to-end with a real call, then it works", Summary: in.Ticket.Summary, RunID: in.Run.ID}
	schema := plannerSchema
	hash := fakes.PromptHash(common.ModelRequest{
		Logical: PlannerModel, System: plannerSystem,
		Messages: []common.ModelMessage{{Role: "user", Content: PlannerPrompt(q)}}, JSONSchema: &schema,
	})
	models := fakes.NewModels().Reply(hash, `{"applicable":true,"reason":"explicit call request"}`)
	d := mustFind(t, evaluate(t, New(WithPlanner(NewModelPlanner(models))), in), common.TestKindVoice)
	if !d.Applicable || d.Source != SourceModel || !strings.Contains(d.Reason, "explicit call request") {
		t.Fatalf("voice = %+v", d)
	}

	// An unscripted prompt gets {} from the fake: no "applicable" field, an invalid answer.
	d = mustFind(t, evaluate(t, New(WithPlanner(NewModelPlanner(fakes.NewModels()))), in), common.TestKindVoice)
	if d.Applicable || !strings.Contains(d.Reason, "planner was unavailable") {
		t.Fatalf("voice with an invalid planner answer = %+v", d)
	}
}

func TestApplicability_AC4_cancelledContextIsNotSwallowed(t *testing.T) {
	in := blank()
	in.Ticket.What = "Validate with a real call."
	c, cancel := context.WithCancel(context.Background())
	planner := PlannerFunc(func(context.Context, Question) (Verdict, error) {
		cancel()
		return Verdict{}, errors.New("interrupted")
	})
	if _, err := New(WithPlanner(planner)).Evaluate(c, in); !errors.Is(err, context.Canceled) {
		t.Fatalf("Evaluate error = %v, want context.Canceled", err)
	}
}

func TestApplicability_AC5_everyKindHasARuleAndAReason(t *testing.T) {
	ds := evaluate(t, New(), blank())
	kinds := common.TestKind("").Values()
	if len(ds) != len(kinds) {
		t.Fatalf("got %d decisions, want one per kind (%d)", len(ds), len(kinds))
	}
	for i, k := range kinds {
		if ds[i].Kind != k {
			t.Errorf("decision %d is %s, want %s", i, ds[i].Kind, k)
		}
		if ds[i].Reason == "" || !ds[i].Overridable {
			t.Errorf("%s: reason %q overridable %v", k, ds[i].Reason, ds[i].Overridable)
		}
	}
	for _, d := range ds {
		if d.Kind != common.TestKindUnit && d.Kind != common.TestKindIntegration && d.Applicable {
			t.Errorf("%s applies to a ticket that trips no rule: %s", d.Kind, d.Reason)
		}
	}
}

func TestApplicability_AC5_portConformance(t *testing.T) {
	portstest.ApplicabilitySuite(t, func() ports.Applicability { return New() })
}

func TestApplicability_AC5_decideReturnsSharedContract(t *testing.T) {
	in := voiceFixture()
	in.Policy = Policy{common.TestKindApi: ModeNever, common.TestKindVoice: ModeNever}
	e := New(WithContext(func(_ context.Context, run common.Run, _ common.Ticket) (Extras, error) {
		if run.ID != in.Run.ID {
			t.Errorf("context asked for run %q", run.ID)
		}
		return Extras{Policy: in.Policy}, nil
	}))
	got, err := e.Decide(ctx(), in.Run, in.Impact, in.Ticket, in.Config)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(rules) {
		t.Fatalf("Decide returned %d decisions", len(got))
	}
	for _, d := range got {
		if !d.Source.Valid() {
			t.Errorf("%s has source %q outside the shared enum", d.Kind, d.Source)
		}
		raw, _ := json.Marshal(d)
		if err := jsonschema.Validate("applicability", raw); err != nil {
			t.Errorf("%s: %v", d.Kind, err)
		}
	}
	for _, d := range got {
		if d.Kind == common.TestKindVoice && (d.Applicable || d.Source != common.DecisionSourceRule || !strings.HasPrefix(d.Reason, "project default")) {
			t.Errorf("project-default voice maps to %+v", d)
		}
	}

	failing := New(WithContext(func(context.Context, common.Run, common.Ticket) (Extras, error) {
		return Extras{}, errors.New("db down")
	}))
	if _, err := failing.Decide(ctx(), in.Run, in.Impact, in.Ticket, in.Config); err == nil {
		t.Error("Decide hid a context error")
	}
}

func TestApplicability_overridesAreValidatedAndLastOneWins(t *testing.T) {
	in := voiceFixture()
	in.Overrides = []Override{{Kind: "nope", Actor: "u"}}
	if _, err := New().Evaluate(ctx(), in); !errors.Is(err, ErrInvalidOverride) {
		t.Errorf("unknown kind: err = %v", err)
	}
	in.Overrides = []Override{{Kind: common.TestKindVoice, Applicable: true}}
	if _, err := New().Evaluate(ctx(), in); !errors.Is(err, ErrInvalidOverride) {
		t.Errorf("missing actor: err = %v", err)
	}
	in.Overrides = []Override{
		{Kind: common.TestKindVoice, Applicable: false, Actor: "user:a"},
		{Kind: common.TestKindVoice, Applicable: true, Actor: "user:b"},
	}
	if d := mustFind(t, evaluate(t, New(), in), common.TestKindVoice); !d.Applicable || d.Actor != "user:b" {
		t.Errorf("last override lost: %+v", d)
	}
}

func TestApplicability_dependentKindsFollowTheSettledUIDecision(t *testing.T) {
	in := blank()
	in.Impact.UIRoutes = []string{"/runs"}
	in.Repo.VisualBaseline = true
	in.Policy = Policy{common.TestKindUi: ModeNever}
	ds := evaluate(t, New(), in)
	for _, k := range []common.TestKind{common.TestKindUi, common.TestKindVisual, common.TestKindA11y} {
		if mustFind(t, ds, k).Applicable {
			t.Errorf("%s applies although the project turned ui off", k)
		}
	}
	in.Overrides = []Override{{Kind: common.TestKindUi, Applicable: true, Actor: "user:a"}}
	ds = evaluate(t, New(), in)
	if !mustFind(t, ds, common.TestKindUi).Applicable || mustFind(t, ds, common.TestKindVisual).Applicable {
		t.Error("a human enabling ui must not silently enable visual")
	}
}

func TestApplicability_policyJSON(t *testing.T) {
	var p Policy
	if err := json.Unmarshal([]byte(`{"voice":"never","security":"ALWAYS","perf":""}`), &p); err != nil {
		t.Fatal(err)
	}
	if p.Mode(common.TestKindVoice) != ModeNever || p.Mode(common.TestKindSecurity) != ModeAlways || p.Mode(common.TestKindPerf) != ModeAuto || p.Mode(common.TestKindUi) != ModeAuto {
		t.Errorf("policy = %v", p)
	}
	for _, bad := range []string{`{"telepathy":"never"}`, `{"voice":"sometimes"}`, `[1]`} {
		if err := json.Unmarshal([]byte(bad), &p); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestApplicability_planLinesRowsAndBundle(t *testing.T) {
	ds := evaluate(t, New(), loggerFixture())
	lines := PlanLines(ds)
	if len(lines) != len(ds) {
		t.Fatalf("%d lines for %d decisions", len(lines), len(ds))
	}
	if !slices.Contains(lines, "Voice E2E: not applicable — no voice surfaces, no voice area, not requested") {
		t.Errorf("no voice line in %q", lines)
	}
	for _, d := range ds {
		if d.Applicable {
			continue
		}
		if line := PlanLines([]Decision{d})[0]; !strings.Contains(line, "not applicable — "+d.Reason) {
			t.Errorf("line %q lost the reason of %s", line, d.Kind)
		}
	}

	in := voiceFixture()
	in.Policy = Policy{common.TestKindVoice: ModeNever}
	in.Overrides = []Override{{Kind: common.TestKindApi, Applicable: true, Actor: "user:ana"}}
	ds = evaluate(t, New(), in)
	n := 0
	rows := Rows("run-42", ds, func() string { n++; return "id-" + string(rune('a'+n)) })
	if len(rows) != len(ds) {
		t.Fatalf("%d rows", len(rows))
	}
	seen := map[common.TestKind]bool{}
	for _, r := range rows {
		if seen[r.Kind] || r.RunID != "run-42" || r.ID == "" || !r.Source.Valid() {
			t.Errorf("bad row %+v", r)
		}
		seen[r.Kind] = true
		if r.Kind == common.TestKindApi && (r.Source != common.DecisionSourceHuman || r.Actor != "user:ana") {
			t.Errorf("human row lost its actor: %+v", r)
		}
	}

	raw, err := BundleJSON(ds)
	if err != nil {
		t.Fatal(err)
	}
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil || len(list) != len(ds) {
		t.Fatalf("bundle body: %v (%d items)", err, len(list))
	}
	for _, item := range list {
		if err := jsonschema.Validate("applicability", item); err != nil {
			t.Errorf("%s: %v", item, err)
		}
	}

	w := fakes.NewBundleWriter()
	f, err := PutBundle(ctx(), w, "run-42", ds)
	if err != nil || f.Name != BundleName {
		t.Fatalf("PutBundle = %+v, %v", f, err)
	}
}

func TestApplicability_modelPlannerRejectsABadAnswer(t *testing.T) {
	p := NewModelPlanner(fakes.NewModels())
	_, err := p.Confirm(ctx(), Question{Kind: common.TestKindVoice, Quote: "x", Summary: "y"})
	if !errors.Is(err, ports.ErrInvalidJSON) {
		t.Errorf("err = %v, want ErrInvalidJSON", err)
	}
}
