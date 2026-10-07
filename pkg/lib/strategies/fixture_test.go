package strategies_test

import (
	"context"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/strategies"
)

const proj = "01PROJECT0000000000000000A"

type memStore struct {
	mu         sync.Mutex
	strategies map[string][]common.StrategyBody
	saved      map[string][]common.StrategySelection
}

func newMemStore() *memStore {
	return &memStore{strategies: map[string][]common.StrategyBody{}, saved: map[string][]common.StrategySelection{}}
}

func (s *memStore) ActiveStrategies(_ context.Context, projectID string) ([]common.StrategyBody, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]common.StrategyBody(nil), s.strategies[projectID]...), nil
}

func (s *memStore) SaveSelections(_ context.Context, projectID, runID string, sels []common.StrategySelection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved[projectID+"/"+runID] = append([]common.StrategySelection(nil), sels...)
	return nil
}

type memSource struct {
	cases map[string]strategies.CaseInputs
	tools map[string][]string
}

func (s *memSource) Case(_ context.Context, _ string, c common.TestCase) (strategies.CaseInputs, error) {
	return s.cases[c.ID], nil
}

func (s *memSource) ImageTools(_ context.Context, image string) ([]string, error) {
	return s.tools[image], nil
}

type memHistory struct {
	stats map[string]strategies.SkillStats
}

func (h *memHistory) Stats(_ context.Context, _, key string) (strategies.SkillStats, error) {
	return h.stats[key], nil
}

type fakeLearner struct {
	mu   sync.Mutex
	gaps []strategies.Gap
}

func (l *fakeLearner) ProposeGap(_ context.Context, g strategies.Gap) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.gaps = append(l.gaps, g)
	return nil
}

type fakeRisks struct {
	mu    sync.Mutex
	notes map[string][]string
}

func (r *fakeRisks) NoteRisk(_ context.Context, _, acID, note string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.notes == nil {
		r.notes = map[string][]string{}
	}
	r.notes[acID] = append(r.notes[acID], note)
	return nil
}

// env is one fully faked set of collaborators.
type env struct {
	skills    *fakes.Skills
	config    *fakes.ConfigReader
	memory    *fakes.Memory
	secrets   *fakes.SecretResolver
	approvals *fakes.Approvals
	bundle    *fakes.BundleWriter
	store     *memStore
	source    *memSource
	history   *memHistory
	learner   *fakeLearner
	risks     *fakeRisks
}

func newEnv() *env {
	e := &env{
		skills: fakes.NewSkills(), config: fakes.NewConfigReader(), memory: fakes.NewMemory(),
		secrets: fakes.NewSecretResolver(), approvals: fakes.NewApprovals(), bundle: fakes.NewBundleWriter(),
		store:   newMemStore(),
		source:  &memSource{cases: map[string]strategies.CaseInputs{}, tools: map[string][]string{}},
		history: &memHistory{stats: map[string]strategies.SkillStats{}},
		learner: &fakeLearner{}, risks: &fakeRisks{},
	}
	e.config.Set(proj, common.ProjectConfig{}, nil)
	return e
}

func (e *env) deps() strategies.Deps {
	return strategies.Deps{
		Skills: e.skills, Config: e.config, Memory: e.memory, Secrets: e.secrets, Approvals: e.approvals,
		Bundle: e.bundle, Store: e.store, Source: e.source, History: e.history, Learner: e.learner, Risks: e.risks,
	}
}

func (e *env) engine(t testing.TB, opts strategies.Options) *strategies.Engine {
	t.Helper()
	eng, err := strategies.New(e.deps(), opts)
	if err != nil {
		t.Fatalf("strategies.New: %v", err)
	}
	return eng
}

func (e *env) enable(ms ...common.SkillManifest) {
	for _, m := range ms {
		e.skills.Enable(proj, m)
	}
}

func (e *env) ceiling(c common.CostClass) {
	e.config.Set(proj, common.ProjectConfig{Skills: &common.SkillsConfig{CostCeiling: c}}, nil)
}

func (e *env) doNot(t testing.TB, body string) {
	t.Helper()
	m, err := e.memory.Propose(context.Background(), common.MemoryEntry{ProjectID: proj, Section: common.MemorySectionDoNot, Body: body})
	if err != nil {
		t.Fatalf("propose do_not: %v", err)
	}
	if _, err := e.memory.Confirm(context.Background(), m.ID, "tester"); err != nil {
		t.Fatalf("confirm do_not: %v", err)
	}
}

func (e *env) strategy(st common.StrategyBody) {
	e.store.strategies[proj] = append(e.store.strategies[proj], st)
}

func (e *env) inputs(caseID string, in strategies.CaseInputs) { e.source.cases[caseID] = in }

func sig(key string, values ...string) map[string][]string { return map[string][]string{key: values} }

func skill(key string, m common.Maturity, cost common.CostClass, proves []common.TestKind, signals ...map[string][]string) common.SkillManifest {
	return common.SkillManifest{
		Key: key, Version: "1.0.0", Maturity: m, Title: key, Proves: proves,
		Applicability: common.SkillApplicability{Signals: signals, CostClass: cost},
		Execution:     common.SkillExecution{Runner: common.RunnerCustom, Image: "img/" + key},
	}
}

func withEnv(m common.SkillManifest, caps ...string) common.SkillManifest {
	m.Requires.Env = caps
	return m
}

func withVeto(m common.SkillManifest, veto ...map[string][]string) common.SkillManifest {
	m.Applicability.VetoSignals = veto
	return m
}

func kinds(k ...common.TestKind) []common.TestKind { return k }

func tcase(id string, kind common.TestKind, acs ...string) common.TestCase {
	if len(acs) == 0 {
		acs = []string{"AC-1"}
	}
	return common.TestCase{ID: id, ACIDs: acs, Kind: kind}
}

func approved(key string, cost common.CostClass, proves []common.TestKind, signals ...map[string][]string) common.SkillManifest {
	return skill(key, common.MaturityApproved, cost, proves, signals...)
}

var allCaps = []string{"docker", "redis", "db", "browser", "sip"}

// catalog is the skill set of the 12-case fixture.
func catalog() []common.SkillManifest {
	return []common.SkillManifest{
		withEnv(approved("redis-inject", common.CostClassLow, kinds(common.TestKindIntegration, common.TestKindData, common.TestKindObservability),
			sig("ac.mentions", "redis", "stream", "XADD"), sig("impact.integrations", "redis")), "redis"),
		approved("gotest-unit", common.CostClassLow, kinds(common.TestKindUnit, common.TestKindIntegration), sig("layer", "backend")),
		withEnv(approved("db-seed-and-query", common.CostClassLow, kinds(common.TestKindIntegration, common.TestKindData),
			sig("ac.mentions", "database", "row")), "db"),
		withEnv(approved("playwright-ui", common.CostClassMedium, kinds(common.TestKindUi, common.TestKindVisual), sig("layer", "ui")), "browser"),
		approved("schemathesis-api", common.CostClassLow, kinds(common.TestKindApi, common.TestKindContract), sig("ac.mentions", "endpoint")),
		withEnv(approved("k6-perf", common.CostClassMedium, kinds(common.TestKindPerf), sig("ac.mentions", "latency", "p95")), "docker"),
		withEnv(approved("twoway-voice-e2e", common.CostClassHigh, kinds(common.TestKindVoice), sig("ac.mentions", "call", "voice")), "sip"),
		skill("axe-a11y", common.MaturityExperimental, common.CostClassLow, kinds(common.TestKindA11y), sig("ac.mentions", "keyboard")),
		withSecret(approved("zap-security", common.CostClassMedium, kinds(common.TestKindSecurity), sig("ac.mentions", "injection")), "store:zap-key"),
		withVeto(approved("legacy-cli", common.CostClassLow, kinds(common.TestKindCli), sig("ac.mentions", "command")), sig("area", "frozen")),
	}
}

func withSecret(m common.SkillManifest, refs ...string) common.SkillManifest {
	m.Requires.Secrets = refs
	return m
}

type fixtureCase struct {
	c        common.TestCase
	in       strategies.CaseInputs
	wantSkil string
	wantGap  bool
}

// fixture12 returns the twelve cases and what each must select.
func fixture12() []fixtureCase {
	backend := func(ac string, caps ...string) strategies.CaseInputs {
		return strategies.CaseInputs{ACTexts: []string{ac}, Areas: []string{"worker"}, Layer: common.LayerBackend, Capabilities: caps}
	}
	return []fixtureCase{
		{tcase("TC-01", common.TestKindIntegration), backend("The consumer writes to the redis stream", allCaps...), "redis-inject", false},
		{tcase("TC-02", common.TestKindUnit), backend("The parser rejects empty input", allCaps...), "gotest-unit", false},
		{tcase("TC-03", common.TestKindIntegration), backend("Each database row has a created timestamp", "docker", "db"), "gotest-unit", false},
		{tcase("TC-04", common.TestKindUi), strategies.CaseInputs{ACTexts: []string{"The page shows the run list"}, Areas: []string{"console"}, Layer: common.LayerUi, Capabilities: allCaps}, "playwright-ui", false},
		{tcase("TC-05", common.TestKindApi), backend("The endpoint returns 404 for an unknown run", allCaps...), "schemathesis-api", false},
		{tcase("TC-06", common.TestKindPerf), backend("The p95 latency stays below 200 ms", allCaps...), "k6-perf", false},
		{tcase("TC-07", common.TestKindVoice), backend("The caller hears the greeting on a voice call", allCaps...), "twoway-voice-e2e", false},
		{tcase("TC-08", common.TestKindA11y), strategies.CaseInputs{ACTexts: []string{"Every control works with the keyboard"}, Areas: []string{"console"}, Layer: common.LayerUi, Capabilities: allCaps}, "axe-a11y", false},
		{tcase("TC-09", common.TestKindSecurity), backend("The form rejects sql injection", allCaps...), "", true},
		{tcase("TC-10", common.TestKindContract), backend("The contract is stable", allCaps...), "schemathesis-api", false},
		{tcase("TC-11", common.TestKindIntegration), backend("The consumer writes to the redis stream", "docker", "db"), "gotest-unit", false},
		{tcase("TC-12", common.TestKindCli), strategies.CaseInputs{ACTexts: []string{"The command prints the version"}, Areas: []string{"frozen"}, Layer: common.LayerBackend, Capabilities: allCaps}, "", true},
	}
}
