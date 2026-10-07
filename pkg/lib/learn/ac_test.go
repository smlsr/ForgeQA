package learn_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/learn"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/strategies"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

const sipFixture = "skills/custom-verifier/examples/sip-header-diff"

func sipVerifier(name, tweak string) common.VerifierManifest {
	return common.VerifierManifest{
		Name:           name,
		Description:    "Compares the SIP INVITE headers captured by an E2E run with the expected header set of a routing acceptance criterion. " + tweak,
		Command:        "python3 check.py",
		TimeoutMinutes: 1,
		Inputs:         []string{"expected", "observed"},
		Outputs:        []string{"out/results.xml", "out/diff.json"},
		Assertions: []string{
			"Every expected SIP header is present in the capture with the same values, in the same order",
			"The diff lists missing, changed and unexpected headers",
		},
	}
}

func sipUse(runID, name, tweak string) learn.VerifierUse {
	return learn.VerifierUse{
		RunID: runID, CaseID: "c1", Manifest: sipVerifier(name, tweak), Fixture: sipFixture,
		Usage: "Run `python3 check.py` with the expected and observed header files. Exit 0 when every header matches.",
		Files: map[string]string{"check.py": "# " + name + " compares SIP headers\nprint('ok')\n"},
	}
}

func queueUse(runID string) learn.VerifierUse {
	return learn.VerifierUse{
		RunID: runID, CaseID: "c2", Fixture: "fixtures/qa/logger-service",
		Manifest: common.VerifierManifest{
			Name: "queue-replay-count", Description: "Replays a Redis stream and counts the messages that came out of the consumer group.",
			Command: "go run main.go", Outputs: []string{"out/count.json"}, Assertions: []string{"the replayed count equals the produced count"},
		},
	}
}

func TestLearn_AC1_repeatedVerifierDraftsASkillZip(t *testing.T) {
	e := newEnv(t)
	e.models.Replies["qa-planner"] = "# sip-header-diff\n\nUse it to compare SIP headers of a routing criterion.\n"
	e.src.Verifier[project] = []learn.VerifierUse{
		sipUse("run-1", "sip-header-diff", "Variant one."),
		sipUse("run-2", "sip-header-diff-v2", "Variant two."),
		sipUse("run-3", "sip-header-diff-v3", "Variant three."),
		queueUse("run-4"),
	}

	rep, err := e.eng.Nightly(ctx)
	if err != nil {
		t.Fatalf("Nightly: %v", err)
	}
	if len(rep.Created) != 1 {
		t.Fatalf("created %d proposals, want 1: %+v", len(rep.Created), rep.Created)
	}
	p := e.only(learn.KindRepeatedVerifier)
	if p.Status != learn.StatusProposed || len(p.Evidence) != 3 {
		t.Fatalf("status %s evidence %d, want proposed with 3 entries", p.Status, len(p.Evidence))
	}
	runs := map[string]bool{}
	for _, ev := range p.Evidence {
		runs[ev.RunID] = true
		if ev.CaseID != "c1" || !strings.Contains(ev.Excerpt, "sip-header-diff") {
			t.Errorf("evidence %+v does not describe a sip verifier", ev)
		}
	}
	if len(runs) != 3 || runs["run-4"] {
		t.Errorf("evidence runs %v, want run-1..run-3 only", runs)
	}
	if p.Draft.SkillKey != "sip-header-diff" || p.Draft.SkillZipKey == "" {
		t.Fatalf("draft %+v, want skill sip-header-diff with a zip key", p.Draft)
	}

	files := readZip(t, e, p.Draft.SkillZipKey)
	for _, want := range []string{"skill.yaml", "SKILL.md", "templates/verifier.json.tmpl", "templates/check.py.tmpl", "selftest/run.sh", "selftest/README.md"} {
		if _, ok := files[want]; !ok {
			t.Errorf("zip lacks %s; has %v", want, keys(files))
		}
	}
	if !strings.Contains(files["SKILL.md"], "compare SIP headers") {
		t.Errorf("SKILL.md is not the planner's text: %q", files["SKILL.md"])
	}
	if !strings.Contains(files["templates/check.py.tmpl"], "{{.Name}}") || strings.Contains(files["templates/check.py.tmpl"], "sip-header-diff") {
		t.Errorf("template keeps the verifier name: %q", files["templates/check.py.tmpl"])
	}

	var generic map[string]any
	if err := yaml.Unmarshal([]byte(files["skill.yaml"]), &generic); err != nil {
		t.Fatalf("skill.yaml: %v", err)
	}
	raw, _ := json.Marshal(generic)
	if err := jsonschema.Validate("skill", raw); err != nil {
		t.Fatalf("skill.yaml does not validate against schemas/skill.json: %v", err)
	}
	if generic["key"] != "sip-header-diff" || generic["maturity"] != "proposed" {
		t.Errorf("skill.yaml key/maturity = %v/%v", generic["key"], generic["maturity"])
	}
	st, _ := generic["selfTest"].(map[string]any)
	if st["fixture"] != sipFixture {
		t.Errorf("selfTest.fixture = %v, want %s", st["fixture"], sipFixture)
	}
	if !strings.HasPrefix(files["skill.yaml"], "key: sip-header-diff\nversion: 0.1.0\nmaturity: proposed\n") {
		t.Errorf("skill.yaml is not in spec key order:\n%s", files["skill.yaml"])
	}

	if got := published(e, bus.TypeStrategyProposed); got != 1 {
		t.Errorf("strategy.proposed published %d times, want 1", got)
	}
	if req, ok := e.models.LastRequest(); !ok || req.Logical != "qa-planner" || !strings.Contains(req.Messages[0].Content, "Exit 0 when every header matches") {
		t.Errorf("planner request %+v does not carry the verifiers' usage text", req)
	}
}

func TestLearn_AC1_tooFewRunsOrTooDifferentMakeNoProposal(t *testing.T) {
	e := newEnv(t)
	e.src.Verifier[project] = []learn.VerifierUse{
		sipUse("run-1", "sip-header-diff", "One."), sipUse("run-1", "sip-header-diff-b", "Same run again."),
		sipUse("run-2", "sip-header-diff-v2", "Two."), queueUse("run-3"), queueUse("run-4"),
	}
	rep, err := e.eng.Nightly(ctx)
	if err != nil || len(rep.Created) != 0 {
		t.Fatalf("Nightly = %+v, %v; want nothing: two sip runs and two queue runs are below 3", rep, err)
	}
}

func TestLearn_AC1_secondNightIsDeduped(t *testing.T) {
	e := newEnv(t)
	e.src.Verifier[project] = []learn.VerifierUse{
		sipUse("run-1", "sip-header-diff", "One."), sipUse("run-2", "sip-header-diff-v2", "Two."), sipUse("run-3", "sip-header-diff-v3", "Three."),
	}
	if _, err := e.eng.Nightly(ctx); err != nil {
		t.Fatal(err)
	}
	puts := len(e.objects.CallsTo("Put"))
	rep, err := e.eng.Nightly(ctx)
	if err != nil || len(rep.Created) != 0 || len(rep.Extended) != 0 {
		t.Fatalf("second Nightly = %+v, %v; want no change", rep, err)
	}
	if len(e.objects.CallsTo("Put")) != puts || len(e.proposals("")) != 1 || published(e, bus.TypeStrategyProposed) != 1 {
		t.Errorf("second night wrote an object, a proposal or an event again")
	}

	e.src.Verifier[project] = append(e.src.Verifier[project], sipUse("run-4", "sip-header-diff-v4", "Four."))
	rep, err = e.eng.Nightly(ctx)
	if err != nil || len(rep.Created) != 0 || len(rep.Extended) != 1 {
		t.Fatalf("Nightly with a fourth run = %+v, %v; want the open proposal extended", rep, err)
	}
	if got := len(e.only(learn.KindRepeatedVerifier).Evidence); got != 4 {
		t.Errorf("evidence = %d, want 4", got)
	}
	if published(e, bus.TypeStrategyProposed) != 1 {
		t.Errorf("extending a proposal must not publish again")
	}
}

func TestLearn_AC1_embeddingFailureFallsBackToTrigrams(t *testing.T) {
	e := newEnv(t)
	e.models.EmbedErr = errors.New("embedder down")
	e.src.Verifier[project] = []learn.VerifierUse{
		sipUse("run-1", "sip-header-diff", "One."), sipUse("run-2", "sip-header-diff-v2", "Two."), sipUse("run-3", "sip-header-diff-v3", "Three."), queueUse("run-4"),
	}
	rep, err := e.eng.Nightly(ctx)
	if err != nil || len(rep.Created) != 1 {
		t.Fatalf("Nightly = %+v, %v; want one proposal found by trigram similarity", rep, err)
	}
	if e.models.EmbedCalls == 0 {
		t.Errorf("the embedder was never tried")
	}
}

func TestLearn_AC2_gapProposalFromARun(t *testing.T) {
	e := newEnv(t)
	e.src.Skills = []common.SkillManifest{
		{Key: "gotest-unit", Maturity: common.MaturityApproved, Proves: []common.TestKind{common.TestKindUnit}},
		{Key: "k6-perf", Maturity: common.MaturityApproved, Proves: []common.TestKind{common.TestKindPerf}},
	}
	e.skills.Enable(project, e.src.Skills[0])
	e.src.Gaps["run-1"] = []strategies.Gap{{
		ProjectID: project, CaseID: "c7", ACIDs: []string{"AC-3"}, Kind: common.TestKindPerf,
		Reasons: []string{"gap: no skill fits perf case c7"},
	}}

	rep, err := e.eng.OnRunFinished(ctx, run("run-1"))
	if err != nil {
		t.Fatalf("OnRunFinished: %v", err)
	}
	if len(rep.Created) != 1 {
		t.Fatalf("created %d, want 1", len(rep.Created))
	}
	p := e.only(learn.KindGap)
	if p.Status != learn.StatusProposed || len(p.Evidence) != 1 || p.Evidence[0].RunID != "run-1" || p.Evidence[0].CaseID != "c7" {
		t.Fatalf("proposal %+v does not cite run-1 case c7", p)
	}
	if p.Draft.EnableSkill != "k6-perf" {
		t.Errorf("enableSkill = %q, want k6-perf", p.Draft.EnableSkill)
	}
	body := p.Draft.StrategyBody
	if body == nil || len(body.Pins) != 1 || body.Pins[0].Kind != common.TestKindPerf || body.Pins[0].SkillKey != "k6-perf" {
		t.Fatalf("strategyBody %+v does not pin k6-perf for perf", body)
	}
	if p.Draft.Facts["neededKinds"] != "perf" || p.Draft.Facts["acIds"] != "AC-3" {
		t.Errorf("facts = %v, want the needed kind and criteria", p.Draft.Facts)
	}
	evs := e.bus.EventsOfType(bus.TypeStrategyProposed)
	if len(evs) != 1 || evs[0].Data["proposalId"] != p.ID || evs[0].Data["kind"] != "gap" || evs[0].Data["projectId"] != project {
		t.Fatalf("strategy.proposed events = %+v, want one for %s", evs, p.ID)
	}
	if msgs := e.notifier.Messages(); len(msgs) != 1 || msgs[0].Event != "strategy.proposed" || msgs[0].ProjectID != project {
		t.Errorf("notifier messages = %+v, want one strategy.proposed", msgs)
	}
}

func TestLearn_AC2_selectionTimeGapIsAdoptedByTheRunHook(t *testing.T) {
	e := newEnv(t)
	e.src.Skills = []common.SkillManifest{{Key: "k6-perf", Maturity: common.MaturityApproved, Proves: []common.TestKind{common.TestKindPerf}}}
	gap := strategies.Gap{ProjectID: project, CaseID: "c7", ACIDs: []string{"AC-3"}, Kind: common.TestKindPerf, Reasons: []string{"gap: no skill fits perf case c7"}}
	var l strategies.Learner = e.eng
	if err := l.ProposeGap(ctx, gap); err != nil {
		t.Fatal(err)
	}
	if got := e.only(learn.KindGap).Evidence; len(got) != 1 || got[0].RunID != "" {
		t.Fatalf("selection-time evidence = %+v, want one entry without a run", got)
	}
	e.src.Gaps["run-1"] = []strategies.Gap{gap}
	rep, err := e.eng.OnRunFinished(ctx, run("run-1"))
	if err != nil || len(rep.Created) != 0 {
		t.Fatalf("OnRunFinished = %+v, %v; want no second proposal", rep, err)
	}
	p := e.only(learn.KindGap)
	if len(p.Evidence) != 1 || p.Evidence[0].RunID != "run-1" {
		t.Errorf("evidence = %+v, want the one entry to adopt run-1", p.Evidence)
	}
	if published(e, bus.TypeStrategyProposed) != 1 {
		t.Errorf("published %d times, want 1", published(e, bus.TypeStrategyProposed))
	}
}

func TestLearn_AC2_gapsOfOneKindShareOneProposalAndOtherKindsDoNot(t *testing.T) {
	e := newEnv(t)
	for i, kind := range []common.TestKind{common.TestKindPerf, common.TestKindPerf, common.TestKindSecurity} {
		g := strategies.Gap{ProjectID: project, CaseID: fmt.Sprintf("c%d", i), Kind: kind, ACIDs: []string{"AC-1"}}
		if err := e.eng.ProposeGap(ctx, g); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(e.proposals(learn.KindGap)); got != 2 {
		t.Fatalf("gap proposals = %d, want 2 (perf, security)", got)
	}
	var perf learn.Proposal
	for _, p := range e.proposals(learn.KindGap) {
		if p.Draft.Signature == "gap:perf" {
			perf = p
		}
	}
	if len(perf.Evidence) != 2 {
		t.Errorf("perf evidence = %d, want 2", len(perf.Evidence))
	}
}

func TestLearn_AC2_noFreeSkillExplainsWhyTheEnabledOnesLost(t *testing.T) {
	e := newEnv(t)
	err := e.eng.ProposeGap(ctx, strategies.Gap{
		ProjectID: project, CaseID: "c1", Kind: common.TestKindVoice, ACIDs: []string{"AC-1"},
		Reasons:      []string{"gap: no skill fits voice case c1"},
		Alternatives: []common.StrategyAlternative{{SkillKey: "twoway-voice-e2e", WhyNot: "missing capability: sip"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	d := e.only(learn.KindGap).Draft
	if d.EnableSkill != "" || d.StrategyBody != nil || !strings.Contains(d.Summary, "twoway-voice-e2e: missing capability: sip") {
		t.Errorf("draft %+v should explain the exclusion and change nothing", d)
	}
	e2 := newEnv(t)
	if err := e2.eng.ProposeGap(ctx, strategies.Gap{ProjectID: project, CaseID: "c1", Kind: common.TestKindPerf}); err != nil {
		t.Fatal(err)
	}
	if d := e2.only(learn.KindGap).Draft; d.SkillOutline == "" || d.StrategyBody != nil {
		t.Errorf("draft %+v should outline the missing skill", d)
	}
}

func TestLearn_AC2_invalidGapIsRefused(t *testing.T) {
	e := newEnv(t)
	for _, g := range []strategies.Gap{{CaseID: "c", Kind: "perf"}, {ProjectID: project, Kind: "perf"}, {ProjectID: project, CaseID: "c"}} {
		if err := e.eng.ProposeGap(ctx, g); err == nil {
			t.Errorf("ProposeGap(%+v) succeeded", g)
		}
	}
}

func failures(class common.Classification, msg string, runs ...string) []learn.FailureRecord {
	var out []learn.FailureRecord
	for _, r := range runs {
		out = append(out, learn.FailureRecord{RunID: r, CaseID: "c1", Classification: class, Message: msg})
	}
	return out
}

func TestLearn_AC3_failurePatternDedupedPerSignature(t *testing.T) {
	e := newEnv(t)
	const msg = "connection refused 127.0.0.1:6379"
	e.src.Fails[project] = failures(common.ClassEnvironment, msg, "run-1", "run-2", "run-3", "run-4", "run-5")

	rep, err := e.eng.OnRunFinished(ctx, run("run-5"))
	if err != nil || len(rep.Created) != 1 {
		t.Fatalf("OnRunFinished = %+v, %v; want one proposal", rep, err)
	}
	p := e.only(learn.KindFailurePattern)
	if len(p.Evidence) != 5 {
		t.Errorf("evidence = %d, want 5", len(p.Evidence))
	}
	if m := p.Draft.Memory; m == nil || m.Section != common.MemorySectionEnvironments || !strings.Contains(m.Body, msg) {
		t.Errorf("memory draft = %+v, want an environments entry naming %q", m, msg)
	}
	if !strings.Contains(p.Draft.StrategyNote, msg) {
		t.Errorf("strategy note = %q, want it to name the signature", p.Draft.StrategyNote)
	}

	for i := 0; i < 2; i++ {
		if _, err := e.eng.OnRunFinished(ctx, run("run-5")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.eng.Nightly(ctx); err != nil {
		t.Fatal(err)
	}
	if got := len(e.proposals(learn.KindFailurePattern)); got != 1 {
		t.Fatalf("after repeated runs there are %d proposals, want 1 open proposal per signature", got)
	}
	e.src.Fails[project] = append(e.src.Fails[project], failures(common.ClassEnvironment, msg, "run-6")...)
	rep, err = e.eng.OnRunFinished(ctx, run("run-6"))
	if err != nil || len(rep.Created) != 0 || len(rep.Extended) != 1 {
		t.Fatalf("with a sixth run = %+v, %v; want the open proposal extended", rep, err)
	}
	if got := len(e.only(learn.KindFailurePattern).Evidence); got != 6 {
		t.Errorf("evidence = %d, want 6", got)
	}
}

func TestLearn_AC3_signatureIgnoresVolatileParts(t *testing.T) {
	e := newEnv(t)
	var fs []learn.FailureRecord
	for i := 1; i <= 5; i++ {
		fs = append(fs, learn.FailureRecord{
			RunID: fmt.Sprintf("run-%d", i), CaseID: "c1", Classification: common.ClassFlaky,
			Message: fmt.Sprintf("timeout after %d.5s waiting for 0x7f%06x at 2026-10-0%dT10:00:0%dZ id 3f2504e0-4f89-11d3-9a0c-0305e82c33%02d\nstack line", i, i*977, i, i, i),
		})
	}
	e.src.Fails[project] = fs
	if _, err := e.eng.OnRunFinished(ctx, run("run-5")); err != nil {
		t.Fatal(err)
	}
	p := e.only(learn.KindFailurePattern)
	if m := p.Draft.Memory; m == nil || m.Section != common.MemorySectionKnownFlakes {
		t.Fatalf("memory draft = %+v, want a known_flakes entry for a flaky failure", m)
	}
	if !strings.Contains(p.Draft.Memory.Body, "timeout after <duration> waiting for <hex> at <time> id <id>") {
		t.Errorf("signature = %q", p.Draft.Memory.Body)
	}
}

func TestLearn_AC3_belowThresholdAndUnlearnableClassesMakeNoProposal(t *testing.T) {
	e := newEnv(t)
	e.src.Fails[project] = append(append(append(
		failures(common.ClassEnvironment, "connection refused 127.0.0.1:6379", "run-1", "run-2", "run-3", "run-4"),
		failures(common.ClassProduct, "expected 200 got 500", "run-1", "run-2", "run-3", "run-4", "run-5", "run-6")...),
		failures(common.ClassTestDefect, "selector not found", "run-1", "run-2", "run-3", "run-4", "run-5")...),
		failures(common.ClassInfra, "", "run-1", "run-2", "run-3", "run-4", "run-5")...)
	rep, err := e.eng.OnRunFinished(ctx, run("run-6"))
	if err != nil || len(rep.Created) != 0 {
		t.Fatalf("OnRunFinished = %+v, %v; want nothing: 4 runs, product and test_defect are not hidden, empty message has no signature", rep, err)
	}
}

func TestLearn_AC3_sameRunCountsOnce(t *testing.T) {
	e := newEnv(t)
	var fs []learn.FailureRecord
	for i := 0; i < 8; i++ {
		fs = append(fs, learn.FailureRecord{RunID: "run-1", CaseID: fmt.Sprintf("c%d", i), Classification: common.ClassInfra, Message: "dns lookup failed"})
	}
	e.src.Fails[project] = fs
	if rep, err := e.eng.OnRunFinished(ctx, run("run-1")); err != nil || len(rep.Created) != 0 {
		t.Fatalf("eight failures in one run made %+v, %v; want none", rep, err)
	}
}

func skill(key string, learning *common.SkillLearning) common.SkillManifest {
	return common.SkillManifest{Key: key, Version: "0.1.0", Maturity: common.MaturityExperimental, Proves: []common.TestKind{common.TestKindCustom}, Learning: learning}
}

func TestLearn_AC4_promotesGreenSkillAndDemotesFlakySkill(t *testing.T) {
	e := newEnv(t)
	e.registry.Add(project, skill("green-skill", nil), true).Add(project, skill("flaky-skill", nil), true)
	e.src.Outcomes[learntestKey("green-skill")] = learn.SkillOutcomes{Runs: 5, GreenRuns: 5, FlakyRuns: 0}
	e.src.Outcomes[learntestKey("flaky-skill")] = learn.SkillOutcomes{Runs: 10, GreenRuns: 7, FlakyRuns: 3}

	promos, err := e.eng.PromoteSkills(ctx, project)
	if err != nil {
		t.Fatalf("PromoteSkills: %v", err)
	}
	if len(promos) != 2 {
		t.Fatalf("promotions = %+v, want 2", promos)
	}
	if m, on, _ := e.registry.State(project, "green-skill"); m != common.MaturityApproved || !on {
		t.Errorf("green-skill is %s enabled=%v, want approved and enabled", m, on)
	}
	if m, on, _ := e.registry.State(project, "flaky-skill"); m != common.MaturityProposed || on {
		t.Errorf("flaky-skill is %s enabled=%v, want proposed and disabled", m, on)
	}
	entries := e.memory.entries(common.MemorySectionStrategies)
	if len(entries) != 2 {
		t.Fatalf("MEMORY strategies entries = %+v, want 2", entries)
	}
	var joined string
	for _, en := range entries {
		joined += en.Body + "\n"
		if en.Source == nil || en.Source.Kind != common.MemorySourceKindRunLearning || en.Source.Actor != "learner" {
			t.Errorf("entry %q has source %+v, want run_learning by the learner", en.Body, en.Source)
		}
	}
	for _, want := range []string{"`green-skill` promoted to approved", "5 green runs", "`flaky-skill` demoted to proposed and disabled", "flake rate 0.30"} {
		if !strings.Contains(joined, want) {
			t.Errorf("MEMORY strategies lacks %q:\n%s", want, joined)
		}
	}

	again, err := e.eng.PromoteSkills(ctx, project)
	if err != nil || len(again) != 0 {
		t.Errorf("second call = %+v, %v; decided skills are no longer experimental", again, err)
	}
}

func learntestKey(skill string) string { return project + "/" + skill }

func TestLearn_AC4_runHookAndNightlyPromote(t *testing.T) {
	for name, call := range map[string]func(e *env) (learn.Report, error){
		"OnRunFinished": func(e *env) (learn.Report, error) { return e.eng.OnRunFinished(ctx, run("run-9")) },
		"Nightly":       func(e *env) (learn.Report, error) { return e.eng.Nightly(ctx) },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.registry.Add(project, skill("green-skill", nil), true)
			e.src.Outcomes[learntestKey("green-skill")] = learn.SkillOutcomes{Runs: 6, GreenRuns: 6}
			rep, err := call(e)
			if err != nil || len(rep.Promotions) != 1 || rep.Promotions[0].To != common.MaturityApproved {
				t.Fatalf("report = %+v, %v; want one promotion to approved", rep, err)
			}
		})
	}
}

func TestLearn_AC4_thresholdsComeFromSkillThenProjectThenDefault(t *testing.T) {
	e := newEnv(t)
	e.config.Set(project, common.ProjectConfig{Learning: &common.SkillLearning{PromoteAfterGreenRuns: 2, DemoteOnFlakeRate: 0.5}}, nil)
	e.registry.
		Add(project, skill("project-rule", nil), true).
		Add(project, skill("skill-rule", &common.SkillLearning{PromoteAfterGreenRuns: 8, DemoteOnFlakeRate: 0.1}), true)
	e.src.Outcomes[learntestKey("project-rule")] = learn.SkillOutcomes{Runs: 4, GreenRuns: 3, FlakyRuns: 1}
	e.src.Outcomes[learntestKey("skill-rule")] = learn.SkillOutcomes{Runs: 4, GreenRuns: 3, FlakyRuns: 1}
	if _, err := e.eng.PromoteSkills(ctx, project); err != nil {
		t.Fatal(err)
	}
	if m, _, _ := e.registry.State(project, "project-rule"); m != common.MaturityApproved {
		t.Errorf("project-rule = %s, want approved: 3 green >= 2 and flake 0.25 < 0.5", m)
	}
	if m, on, _ := e.registry.State(project, "skill-rule"); m != common.MaturityProposed || on {
		t.Errorf("skill-rule = %s enabled=%v, want demoted: flake 0.25 > the skill's own 0.1", m, on)
	}
}

func TestLearn_AC4_notEnoughEvidenceChangesNothing(t *testing.T) {
	e := newEnv(t)
	e.registry.Add(project, skill("young", nil), true).Add(project, skill("one-flake", nil), true).Add(project, skill("borderline", nil), true)
	e.src.Outcomes[learntestKey("young")] = learn.SkillOutcomes{Runs: 4, GreenRuns: 4}
	e.src.Outcomes[learntestKey("one-flake")] = learn.SkillOutcomes{Runs: 1, GreenRuns: 0, FlakyRuns: 1}
	e.src.Outcomes[learntestKey("borderline")] = learn.SkillOutcomes{Runs: 20, GreenRuns: 15, FlakyRuns: 5}
	promos, err := e.eng.PromoteSkills(ctx, project)
	if err != nil || len(promos) != 0 {
		t.Fatalf("PromoteSkills = %+v, %v; want nothing: 4 green < 5, one run is too few to demote, flake 0.25 is not above 0.25", promos, err)
	}
	if got := len(e.memory.entries(common.MemorySectionStrategies)); got != 0 {
		t.Errorf("recorded %d MEMORY entries, want 0", got)
	}
}

func TestLearn_AC4_registryFailureLeavesNoMemoryEntry(t *testing.T) {
	e := newEnv(t)
	e.registry.Add(project, skill("green-skill", nil), true)
	e.src.Outcomes[learntestKey("green-skill")] = learn.SkillOutcomes{Runs: 5, GreenRuns: 5}
	e.registry.Err = errors.New("registry down")
	promos, err := e.eng.PromoteSkills(ctx, project)
	if err == nil || len(promos) != 0 || len(e.memory.entries(common.MemorySectionStrategies)) != 0 {
		t.Fatalf("PromoteSkills = %+v, %v; want the error and no record of a change that did not happen", promos, err)
	}
}
