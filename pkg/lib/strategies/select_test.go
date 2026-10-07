package strategies_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/strategies"
)

var ctx = context.Background()

func facts() common.SelectionFacts { return common.SelectionFacts{ProjectID: proj} }

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func alt(t *testing.T, sel common.StrategySelection, key string) common.StrategyAlternative {
	t.Helper()
	for _, a := range sel.Alternatives {
		if a.SkillKey == key {
			return a
		}
	}
	t.Fatalf("alternatives %+v do not list %s", sel.Alternatives, key)
	return common.StrategyAlternative{}
}

func TestSelect_AC1_redisStreamPicksRedisInject(t *testing.T) {
	e := newEnv()
	e.enable(catalog()[0], catalog()[1], catalog()[2])
	e.inputs("TC-1", strategies.CaseInputs{
		ACTexts: []string{"Events are appended to the redis stream"},
		Areas:   []string{"worker"}, Layer: common.LayerBackend,
		Signals:      sig("impact.integrations", "redis"),
		Capabilities: []string{"docker", "redis", "db"},
	})
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-1", common.TestKindIntegration), facts())
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if sel.SkillKey != "redis-inject" || sel.Gap {
		t.Fatalf("selection = %+v, want redis-inject", sel)
	}
	if !contains(sel.Reasons, "ac.mentions: redis") {
		t.Errorf("reasons %v lack 'ac.mentions: redis'", sel.Reasons)
	}
	if a := alt(t, sel, "gotest-unit"); a.WhyNot != "lower signal match" {
		t.Errorf("gotest-unit whyNot = %q, want 'lower signal match'", a.WhyNot)
	}
	if sel.CaseID != "TC-1" || sel.Score <= alt(t, sel, "gotest-unit").Score {
		t.Errorf("score %v does not beat gotest-unit %v", sel.Score, alt(t, sel, "gotest-unit").Score)
	}
}

func TestSelect_AC2_strategyWeightZeroExcludesAndMakesAGap(t *testing.T) {
	e := newEnv()
	e.enable(catalog()[3])
	e.strategy(common.StrategyBody{
		Key: "backend-default", Status: common.StrategyStatusActive,
		AppliesWhen: &common.StrategyScope{Layer: []common.Layer{common.LayerUi}},
		Weights:     map[string]float64{"playwright-ui": 0},
	})
	e.inputs("TC-UI", strategies.CaseInputs{Layer: common.LayerUi, Capabilities: []string{"browser"}})
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-UI", common.TestKindUi), facts())
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if !sel.Gap || sel.SkillKey != "" {
		t.Fatalf("selection = %+v, want a gap", sel)
	}
	if a := alt(t, sel, "playwright-ui"); a.WhyNot != "strategy weight 0" {
		t.Errorf("playwright-ui whyNot = %q, want 'strategy weight 0'", a.WhyNot)
	}
	if sel.StrategyKey != "backend-default" {
		t.Errorf("StrategyKey = %q, want backend-default", sel.StrategyKey)
	}
}

func TestSelect_AC2_weightZeroLeavesAnotherUISkill(t *testing.T) {
	e := newEnv()
	other := withEnv(approved("cypress-ui", common.CostClassLow, kinds(common.TestKindUi)), "browser")
	e.enable(catalog()[3], other)
	e.strategy(common.StrategyBody{Key: "s", Status: common.StrategyStatusActive, Weights: map[string]float64{"playwright-ui": 0}})
	e.inputs("TC-UI", strategies.CaseInputs{Layer: common.LayerUi, Capabilities: []string{"browser"}})
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-UI", common.TestKindUi), facts())
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if sel.SkillKey != "cypress-ui" || sel.Gap {
		t.Fatalf("selection = %+v, want cypress-ui", sel)
	}
	if a := alt(t, sel, "playwright-ui"); a.WhyNot != "strategy weight 0" {
		t.Errorf("playwright-ui whyNot = %q", a.WhyNot)
	}
}

func TestSelect_AC3_memoryDoNotVetoesAndProposesAGap(t *testing.T) {
	e := newEnv()
	e.enable(catalog()[5])
	e.doNot(t, "Never run k6-perf against staging")
	e.inputs("TC-P", strategies.CaseInputs{ACTexts: []string{"p95 latency below 200 ms"}, Capabilities: []string{"docker"}})
	c := tcase("TC-P", common.TestKindPerf, "AC-4", "AC-5")
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, c, facts())
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if !sel.Gap || sel.SkillKey != "" {
		t.Fatalf("selection = %+v, want a gap", sel)
	}
	if a := alt(t, sel, "k6-perf"); a.WhyNot != "memory.do_not" {
		t.Errorf("k6-perf whyNot = %q, want memory.do_not", a.WhyNot)
	}
	if !contains(sel.Reasons, "veto memory.do_not: k6-perf") {
		t.Errorf("reasons %v lack the memory.do_not veto", sel.Reasons)
	}
	if len(e.learner.gaps) != 1 {
		t.Fatalf("learner received %d gaps, want 1", len(e.learner.gaps))
	}
	g := e.learner.gaps[0]
	if g.CaseID != "TC-P" || g.Kind != common.TestKindPerf || g.ProjectID != proj || !reflect.DeepEqual(g.ACIDs, []string{"AC-4", "AC-5"}) {
		t.Errorf("gap = %+v", g)
	}
	for _, ac := range []string{"AC-4", "AC-5"} {
		if n := e.risks.notes[ac]; len(n) != 1 || !strings.HasPrefix(n[0], "RISK:") {
			t.Errorf("RISK notes on %s = %v", ac, n)
		}
	}
}

func TestSelect_AC4_costlyTopCandidateNeedsApproval(t *testing.T) {
	e := newEnv()
	e.enable(catalog()[6])
	e.ceiling(common.CostClassMedium)
	e.inputs("TC-V", strategies.CaseInputs{ACTexts: []string{"A voice call is answered"}, Capabilities: []string{"sip"}})
	rec := &recordingApprovals{Approvals: e.approvals}
	d := e.deps()
	d.Approvals = rec
	eng, err := strategies.New(d, strategies.Options{RunID: "01RUN"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := eng.Evaluate(ctx, tcase("TC-V", common.TestKindVoice), facts())
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if r.Selection.SkillKey != "twoway-voice-e2e" || !r.NeedsApproval || r.ApprovalID == "" {
		t.Fatalf("result = %+v, want twoway-voice-e2e needing approval", r)
	}
	if got := r.Selection.Reasons[len(r.Selection.Reasons)-1]; !strings.HasPrefix(got, "needsApproval: costly_skill twoway-voice-e2e") {
		t.Errorf("last reason = %q", got)
	}
	reqs := e.approvals.CallsTo("Request")
	if len(reqs) != 1 || reqs[0].Args[1] != string(common.ApprovalKindCostlySkill) {
		t.Fatalf("approvals.Request calls = %+v, want one costly_skill", reqs)
	}
	ap, err := e.approvals.Await(ctx, r.ApprovalID)
	if !errors.Is(err, ports.ErrAwaiting) {
		t.Fatalf("Await err = %v, want ErrAwaiting", err)
	}
	if ap.Kind != common.ApprovalKindCostlySkill || ap.Subject != "twoway-voice-e2e" || ap.RunID != "01RUN" {
		t.Errorf("approval = %+v", ap)
	}
	var payload map[string]string
	if err := json.Unmarshal(rec.payload, &payload); err != nil || payload["ceiling"] != "medium" || payload["costClass"] != "high" {
		t.Errorf("payload = %v (%v)", payload, err)
	}
}

type recordingApprovals struct {
	ports.Approvals
	payload []byte
}

func (r *recordingApprovals) Request(c context.Context, req common.ApprovalRequest) (common.Approval, error) {
	r.payload = req.Payload
	return r.Approvals.Request(c, req)
}

func TestSelect_AC4_ceilingAtOrAboveCostNeedsNoApproval(t *testing.T) {
	for _, c := range []struct {
		name    string
		ceiling common.CostClass
		allow   bool
	}{{"ceiling high", common.CostClassHigh, false}, {"allow costly", common.CostClassLow, true}} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv()
			e.enable(catalog()[6])
			e.ceiling(c.ceiling)
			e.inputs("TC-V", strategies.CaseInputs{ACTexts: []string{"A voice call is answered"}, Capabilities: []string{"sip"}})
			r, err := e.engine(t, strategies.Options{AllowCostly: c.allow}).Evaluate(ctx, tcase("TC-V", common.TestKindVoice), facts())
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			if r.NeedsApproval || len(e.approvals.CallsTo("Request")) != 0 {
				t.Errorf("result = %+v, approvals = %v; want none", r, e.approvals.Calls())
			}
		})
	}
}

func TestSelect_AC4_strategyCeilingLowersTheProjectCeiling(t *testing.T) {
	e := newEnv()
	e.enable(catalog()[3])
	e.ceiling(common.CostClassHigh)
	e.strategy(common.StrategyBody{Key: "cheap", Status: common.StrategyStatusActive, CostCeiling: common.CostClassLow})
	e.inputs("TC-UI", strategies.CaseInputs{Layer: common.LayerUi, Capabilities: []string{"browser"}})
	r, err := e.engine(t, strategies.Options{}).Evaluate(ctx, tcase("TC-UI", common.TestKindUi), facts())
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if r.Selection.SkillKey != "playwright-ui" || !r.NeedsApproval {
		t.Errorf("result = %+v, want playwright-ui needing approval under the strategy ceiling low", r)
	}
}

func TestSelect_AC5_twelveCasesAreDeterministicAndCorrect(t *testing.T) {
	run := func() []common.StrategySelection {
		e := newEnv()
		e.enable(catalog()...)
		e.ceiling(common.CostClassHigh)
		e.doNot(t, "never edit generated files")
		e.strategy(common.StrategyBody{Key: "backend-default", Status: common.StrategyStatusActive,
			AppliesWhen: &common.StrategyScope{Layer: []common.Layer{common.LayerBackend}},
			Weights:     map[string]float64{"gotest-unit": 1.5}})
		e.history.stats["redis-inject"] = strategies.SkillStats{Runs: 10, Passes: 9, Flakes: 1}
		eng := e.engine(t, strategies.Options{})
		var out []common.StrategySelection
		for _, fc := range fixture12() {
			e.inputs(fc.c.ID, fc.in)
			sel, err := eng.Select(ctx, fc.c, facts())
			if err != nil {
				t.Fatalf("%s: %v", fc.c.ID, err)
			}
			if sel.SkillKey != fc.wantSkil || sel.Gap != fc.wantGap {
				t.Errorf("%s: skill %q gap %v, want %q gap %v (%+v)", fc.c.ID, sel.SkillKey, sel.Gap, fc.wantSkil, fc.wantGap, sel)
			}
			out = append(out, sel)
		}
		return out
	}
	first, second := run(), run()
	if len(first) != 12 {
		t.Fatalf("fixture has %d cases, want 12", len(first))
	}
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(second)
	if string(a) != string(b) {
		t.Errorf("two runs differ:\n%s\n%s", a, b)
	}
}

func TestSelect_AC5_sameInputsInAnyOrderGiveTheSameChoice(t *testing.T) {
	forward := func(reverse bool) common.StrategySelection {
		e := newEnv()
		cs := catalog()
		if reverse {
			for i, j := 0, len(cs)-1; i < j; i, j = i+1, j-1 {
				cs[i], cs[j] = cs[j], cs[i]
			}
		}
		e.enable(cs...)
		e.inputs("TC-1", strategies.CaseInputs{ACTexts: []string{"redis stream"}, Layer: common.LayerBackend, Capabilities: allCaps})
		sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-1", common.TestKindIntegration), facts())
		if err != nil {
			t.Fatal(err)
		}
		return sel
	}
	if a, b := forward(false), forward(true); !reflect.DeepEqual(a, b) {
		t.Errorf("order changed the result:\n%+v\n%+v", a, b)
	}
}

func TestSelect_tieGoesToTheLowerKey(t *testing.T) {
	e := newEnv()
	e.enable(approved("b-skill", common.CostClassLow, kinds(common.TestKindUnit)), approved("a-skill", common.CostClassLow, kinds(common.TestKindUnit)))
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-1", common.TestKindUnit), facts())
	if err != nil {
		t.Fatal(err)
	}
	if sel.SkillKey != "a-skill" || alt(t, sel, "b-skill").WhyNot != "lower score" {
		t.Errorf("selection = %+v", sel)
	}
}

func TestSelect_scoreTerms(t *testing.T) {
	e := newEnv()
	m := skill("s", common.MaturityExperimental, common.CostClassMedium, kinds(common.TestKindUnit),
		sig("ac.mentions", "alpha", "beta"), sig("area", "core"), sig("impact.integrations", "kafka"))
	e.enable(m)
	e.history.stats["s"] = strategies.SkillStats{Runs: 4, Passes: 4, Flakes: 1}
	e.inputs("TC-1", strategies.CaseInputs{ACTexts: []string{"alpha and beta"}, Areas: []string{"core"}, Signals: sig("impact.integrations", "kafka")})
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-1", common.TestKindUnit), common.SelectionFacts{ProjectID: proj, Signals: map[string]float64{"s": 0.5}})
	if err != nil {
		t.Fatal(err)
	}
	// ac.mentions 2 + area 2 + integrations 1 + facts 0.5 + experimental 1 + (1*2 - 0.25*3) - medium cost 1
	if want := 2 + 2 + 1 + 0.5 + 1 + (2 - 0.75) - 1; sel.Score != want {
		t.Errorf("score = %v, want %v; reasons %v", sel.Score, want, sel.Reasons)
	}
	for _, r := range []string{"ac.mentions: alpha", "ac.mentions: beta", "area: core", "impact.integrations: kafka"} {
		if !contains(sel.Reasons, r) {
			t.Errorf("reasons %v lack %q", sel.Reasons, r)
		}
	}
}

func TestSelect_wordMatchNeedsWholeWords(t *testing.T) {
	e := newEnv()
	e.enable(approved("s", common.CostClassLow, kinds(common.TestKindUnit), sig("ac.mentions", "red")))
	e.inputs("TC-1", strategies.CaseInputs{ACTexts: []string{"the redis stream"}})
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-1", common.TestKindUnit), facts())
	if err != nil {
		t.Fatal(err)
	}
	if contains(sel.Reasons, "ac.mentions: red") {
		t.Errorf("'red' matched inside 'redis': %v", sel.Reasons)
	}
}

func TestSelect_historyDemotesAFlakySkill(t *testing.T) {
	e := newEnv()
	e.enable(approved("flaky", common.CostClassLow, kinds(common.TestKindUnit), sig("layer", "backend")),
		approved("steady", common.CostClassLow, kinds(common.TestKindUnit)))
	e.history.stats["flaky"] = strategies.SkillStats{Runs: 10, Passes: 10, Flakes: 10}
	e.history.stats["steady"] = strategies.SkillStats{Runs: 10, Passes: 10}
	e.inputs("TC-1", strategies.CaseInputs{Layer: common.LayerBackend})
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-1", common.TestKindUnit), facts())
	if err != nil {
		t.Fatal(err)
	}
	if sel.SkillKey != "steady" {
		t.Errorf("selection = %+v, want steady", sel)
	}
}

func TestSelect_strategyWeightMultipliesAndPinForceIncludes(t *testing.T) {
	e := newEnv()
	e.enable(approved("plain", common.CostClassLow, kinds(common.TestKindIntegration)),
		approved("pinned", common.CostClassLow, kinds(common.TestKindData)))
	e.strategy(common.StrategyBody{Key: "s", Status: common.StrategyStatusActive,
		Weights: map[string]float64{"plain": 0.5},
		Pins:    []common.StrategyPin{{Kind: common.TestKindIntegration, SkillKey: "pinned"}}})
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-1", common.TestKindIntegration), facts())
	if err != nil {
		t.Fatal(err)
	}
	if sel.SkillKey != "pinned" || alt(t, sel, "plain").Score != 1 {
		t.Errorf("selection = %+v, want pinned winning over plain (2 x 0.5)", sel)
	}
	if !contains(sel.Reasons, "strategy pin: s") {
		t.Errorf("reasons %v lack the pin", sel.Reasons)
	}
}

func TestSelect_forbidKindsDropsEverySkill(t *testing.T) {
	e := newEnv()
	e.enable(catalog()[6])
	e.strategy(common.StrategyBody{Key: "s", Status: common.StrategyStatusActive, ForbidKinds: kinds(common.TestKindVoice), RequireKinds: kinds(common.TestKindVoice)})
	e.inputs("TC-V", strategies.CaseInputs{ACTexts: []string{"voice call"}, Capabilities: []string{"sip"}})
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-V", common.TestKindVoice), facts())
	if err != nil {
		t.Fatal(err)
	}
	if !sel.Gap || alt(t, sel, "twoway-voice-e2e").WhyNot != "strategy forbids kind voice" {
		t.Errorf("selection = %+v", sel)
	}
	if !contains(sel.Reasons, "strategy s requires kind voice") {
		t.Errorf("reasons %v lack the requireKinds note", sel.Reasons)
	}
}

func TestSelect_firstMatchingStrategyIsTheMostSpecific(t *testing.T) {
	e := newEnv()
	e.enable(approved("a", common.CostClassLow, kinds(common.TestKindUnit)), approved("b", common.CostClassLow, kinds(common.TestKindUnit)))
	e.strategy(common.StrategyBody{Key: "general", Status: common.StrategyStatusActive, Weights: map[string]float64{"a": 2}})
	e.strategy(common.StrategyBody{Key: "worker-only", Status: common.StrategyStatusActive,
		AppliesWhen: &common.StrategyScope{Area: []string{"work*"}}, Weights: map[string]float64{"b": 2}})
	e.strategy(common.StrategyBody{Key: "not-worker", Status: common.StrategyStatusActive,
		AppliesWhen: &common.StrategyScope{Layer: []common.Layer{common.LayerBackend}, Not: &common.StrategyNot{Area: []string{"worker"}}}})
	e.strategy(common.StrategyBody{Key: "retired", Status: common.StrategyStatusRetired,
		AppliesWhen: &common.StrategyScope{Area: []string{"worker", "x", "y"}}})
	e.inputs("TC-1", strategies.CaseInputs{Areas: []string{"worker"}, Layer: common.LayerBackend})
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-1", common.TestKindUnit), facts())
	if err != nil {
		t.Fatal(err)
	}
	if sel.StrategyKey != "worker-only" || sel.SkillKey != "b" {
		t.Errorf("selection = %+v, want strategy worker-only picking b", sel)
	}
}

func TestSelect_environmentSecretsAndToolsExclude(t *testing.T) {
	e := newEnv()
	need := func(key string) common.SkillManifest {
		return approved(key, common.CostClassLow, kinds(common.TestKindSecurity))
	}
	caps := withEnv(need("needs-cap"), "sip")
	sec := withSecret(need("needs-secret"), "store:missing")
	have := withSecret(need("has-secret"), "store:present")
	tool := need("needs-tool")
	tool.Requires.Tools = []string{"zap-cli", "jq"}
	dep := need("old")
	dep.Maturity = common.MaturityDeprecated
	e.enable(caps, sec, have, tool, dep)
	e.secrets.Set("store:present", "s3cr3t")
	e.source.tools["img/needs-tool"] = []string{"jq"}
	e.inputs("TC-1", strategies.CaseInputs{Capabilities: []string{"docker"}})
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-1", common.TestKindSecurity), facts())
	if err != nil {
		t.Fatal(err)
	}
	if sel.SkillKey != "has-secret" {
		t.Fatalf("selection = %+v, want has-secret", sel)
	}
	want := map[string]string{
		"needs-cap": "missing capability: sip", "needs-secret": "unresolved secret: store:missing",
		"needs-tool": "missing tool: zap-cli", "old": "deprecated",
	}
	for k, w := range want {
		if got := alt(t, sel, k).WhyNot; got != w {
			t.Errorf("%s whyNot = %q, want %q", k, got, w)
		}
	}
	if strings.Contains(strings.Join(sel.Reasons, " "), "s3cr3t") {
		t.Errorf("a secret value leaked into the reasons: %v", sel.Reasons)
	}
}

func TestSelect_notApplicableKindIsAGap(t *testing.T) {
	e := newEnv()
	e.enable(catalog()[6])
	e.inputs("TC-V", strategies.CaseInputs{ACTexts: []string{"voice call"}, Capabilities: []string{"sip"}, ApplicableKinds: kinds(common.TestKindUnit)})
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-V", common.TestKindVoice), facts())
	if err != nil {
		t.Fatal(err)
	}
	if !sel.Gap || alt(t, sel, "twoway-voice-e2e").WhyNot != "kind not applicable: voice" {
		t.Errorf("selection = %+v", sel)
	}
}

func TestSelect_noCandidateIsAGapWithNoAlternatives(t *testing.T) {
	e := newEnv()
	e.enable(catalog()[1])
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-1", common.TestKindVoice), facts())
	if err != nil {
		t.Fatal(err)
	}
	if !sel.Gap || len(sel.Alternatives) != 0 || sel.Score != 0 {
		t.Errorf("selection = %+v", sel)
	}
	if len(e.learner.gaps) != 1 || len(e.risks.notes["AC-1"]) != 1 {
		t.Errorf("gaps %d, notes %v", len(e.learner.gaps), e.risks.notes)
	}
}

func TestSelect_aScoreAtOrBelowZeroIsAGap(t *testing.T) {
	e := newEnv()
	e.enable(skill("weak", common.MaturityProposed, common.CostClassLow, kinds(common.TestKindUnit)))
	sel, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-1", common.TestKindUnit), facts())
	if err != nil {
		t.Fatal(err)
	}
	if !sel.Gap || alt(t, sel, "weak").WhyNot != "score <= 0" {
		t.Errorf("selection = %+v", sel)
	}
}

func TestSelect_errorsFromCollaboratorsAreReturned(t *testing.T) {
	boom := errors.New("boom")
	for _, c := range []struct {
		name string
		arm  func(e *env)
	}{
		{"skills", func(e *env) { e.skills.FailWith("ForProject", boom) }},
		{"config", func(e *env) { e.config.FailWith("Effective", boom) }},
		{"memory", func(e *env) { e.memory.FailWith("View", boom) }},
		{"approvals", func(e *env) { e.approvals.FailWith("Request", boom) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv()
			e.enable(catalog()[6])
			e.ceiling(common.CostClassLow)
			e.inputs("TC-V", strategies.CaseInputs{ACTexts: []string{"voice call"}, Capabilities: []string{"sip"}})
			c.arm(e)
			_, err := e.engine(t, strategies.Options{}).Select(ctx, tcase("TC-V", common.TestKindVoice), facts())
			if !errors.Is(err, boom) {
				t.Errorf("err = %v, want boom", err)
			}
		})
	}
}

func TestSelect_invalidArgumentsAndMissingDeps(t *testing.T) {
	e := newEnv()
	eng := e.engine(t, strategies.Options{})
	if _, err := eng.Select(ctx, tcase("TC-1", common.TestKindUnit), common.SelectionFacts{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no project: err = %v", err)
	}
	if _, err := eng.Select(ctx, common.TestCase{Kind: common.TestKindUnit}, facts()); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no case id: err = %v", err)
	}
	if _, err := strategies.New(strategies.Deps{}, strategies.Options{}); !errors.Is(err, ports.ErrInvalid) || !strings.Contains(err.Error(), "Skills") {
		t.Errorf("New with no deps: err = %v", err)
	}
}

func TestSelect_planSavesSelectionsAndWritesTheBundle(t *testing.T) {
	e := newEnv()
	e.enable(catalog()...)
	e.ceiling(common.CostClassHigh)
	var cases []common.TestCase
	for _, fc := range fixture12() {
		e.inputs(fc.c.ID, fc.in)
		cases = append(cases, fc.c)
	}
	res, err := e.engine(t, strategies.Options{}).Plan(ctx, "01RUN", proj, cases)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if len(res) != 12 {
		t.Fatalf("Plan returned %d results", len(res))
	}
	saved := e.store.saved[proj+"/01RUN"]
	if len(saved) != 12 || saved[0].CaseID != "TC-01" || saved[11].CaseID != "TC-12" {
		t.Errorf("saved selections = %+v", saved)
	}
	raw, ok := e.bundle.File("01RUN", strategies.BundleStageName)
	if !ok {
		t.Fatalf("bundle lacks %s", strategies.BundleStageName)
	}
	var got []common.StrategySelection
	if err := json.Unmarshal(raw, &got); err != nil || !reflect.DeepEqual(got, saved) {
		t.Errorf("bundle file = %s (%v)", raw, err)
	}
	if strategies.BundleStageName != "06-strategy-selection.json" {
		t.Errorf("BundleStageName = %q", strategies.BundleStageName)
	}
}

func TestSelect_planNeedsABundleAndIds(t *testing.T) {
	e := newEnv()
	d := e.deps()
	d.Bundle = nil
	eng, err := strategies.New(d, strategies.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Plan(ctx, "01RUN", proj, nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no bundle: err = %v", err)
	}
	if _, err := e.engine(t, strategies.Options{}).Plan(ctx, "", proj, nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no run id: err = %v", err)
	}
}

func TestSelect_selectorConformance(t *testing.T) {
	portstest.SelectorSuite(t, func() ports.Selector {
		e := newEnv()
		e.config.Set("01PROJ", common.ProjectConfig{}, nil)
		e.skills.Enable("01PROJ", approved("api-skill", common.CostClassLow, kinds(common.TestKindApi)))
		return e.engine(t, strategies.Options{})
	})
}
