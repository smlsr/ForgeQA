package s06plan_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s06plan"
)

const ticketKey = "HOS-77"

// fn is a stage that runs a function.
type fn struct {
	id  common.StageID
	run func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error)
}

func (f fn) ID() common.StageID { return f.id }
func (f fn) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	return f.run(ctx, rc)
}

func emit(id common.StageID, v any) fn {
	return fn{id: id, run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		return pipeline.StageOutput{Output: v}, nil
	}}
}

// logger77 is the hos-77 logger ticket: three criteria and one NFR.
func logger77() common.Ticket {
	return common.Ticket{
		Key: ticketKey, Source: common.TicketSourceJira, Summary: "Logger service writes redacted JSON lines",
		IssueType: common.IssueTypeStory, Layer: common.LayerBackend,
		AcceptanceCriteria: []common.AcceptanceCriterion{
			{ID: "AC-1", Kind: common.AcKindHappy, Text: "Given a log line carrying a bearer token, when it is written, then the token is replaced by a redaction marker."},
			{ID: "AC-2", Kind: common.AcKindHappy, Text: "Given a burst of 1000 events, when they are flushed, then the lines appear in order."},
			{ID: "AC-3", Kind: common.AcKindNegative, Text: "Given a line without a token, when it is written, then it is unchanged."},
		},
		NFRs:        []common.NFR{{ID: "NFR-1", Text: "Flush p95 latency stays under 50 ms and the error rate stays under 1%."}},
		Environment: &common.TicketEnvironment{Name: "local-compose", TestData: "fixtures/data/tokens.json"},
	}
}

func decision(kind common.TestKind, applicable bool, reason string) common.ApplicabilityDecision {
	return common.ApplicabilityDecision{Kind: kind, Applicable: applicable, Reason: reason, Source: common.DecisionSourceRule}
}

// inventory is the S05 output of the logger ticket: perf does not apply.
func inventory() common.InventoryOutput {
	return common.InventoryOutput{
		Coverage: common.CoverageMap{Entries: []common.CoverageEntry{
			{ACID: "AC-1", Decision: common.DecisionAmend, AssetID: "asset-redact", Path: "pkg/util/log/redact_test.go"},
			{ACID: "AC-2", Decision: common.DecisionNew},
			{ACID: "AC-3", Decision: common.DecisionReuse, AssetID: "asset-plain", Path: "pkg/util/log/plain_test.go"},
		}},
		Regression: common.RegressionSelection{Tests: []string{"pkg/util/log/log_test.go"}},
		Applicability: []common.ApplicabilityDecision{
			decision(common.TestKindUnit, true, "unit always considered"),
			decision(common.TestKindIntegration, true, "integration always considered"),
			decision(common.TestKindObservability, true, "service kind logger"),
			decision(common.TestKindPerf, false, "not applicable - no measurable load target"),
			decision(common.TestKindVoice, false, "not applicable - no voice surfaces"),
		},
	}
}

func kase(id string, kind common.TestKind, acs ...string) common.TestCase {
	return common.TestCase{
		ID: id, ACIDs: acs, Kind: kind, Target: "log.Write " + id, Steps: []string{"write " + id}, Expected: []string{"ok " + id},
		Data: "fixtures/data/tokens.json", Environment: "local-compose", Priority: common.CasePriorityP1,
	}
}

// fullPlan proves every criterion and the NFR, with the NFR on an observability case.
func fullPlan() []common.TestCase {
	return []common.TestCase{
		kase("c1", common.TestKindUnit, "AC-1"),
		kase("c2", common.TestKindUnit, "AC-1"),
		kase("c3", common.TestKindIntegration, "AC-2"),
		kase("c4", common.TestKindUnit, "AC-3"),
		kase("c5", common.TestKindObservability, "NFR-1"),
	}
}

func without(cases []common.TestCase, drop string) []common.TestCase {
	var out []common.TestCase
	for _, c := range cases {
		if c.ID != drop {
			out = append(out, c)
		}
	}
	return out
}

func answer(cases []common.TestCase, extra map[string]any) string {
	doc := map[string]any{"cases": cases, "exitCriteria": []string{"No open P0 defect"}}
	for k, v := range extra {
		doc[k] = v
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

// scriptedModels answers each call with the next reply and records the requests.
type scriptedModels struct {
	mu      sync.Mutex
	replies []string
	cost    int64
	reqs    []common.ModelRequest
}

func (m *scriptedModels) Complete(_ context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reqs = append(m.reqs, req)
	i := len(m.reqs) - 1
	if i >= len(m.replies) {
		return common.ModelResponse{}, fmt.Errorf("scriptedModels: call %d has no scripted reply", i+1)
	}
	return common.ModelResponse{Text: m.replies[i], JSON: json.RawMessage(m.replies[i]), CostUsdMicros: m.cost}, nil
}

func (m *scriptedModels) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, fmt.Errorf("scriptedModels: no embeddings")
}

func (m *scriptedModels) calls() []common.ModelRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]common.ModelRequest(nil), m.reqs...)
}

// kindSelector picks a skill per case kind, like the strategy engine would.
type kindSelector struct {
	skills map[common.TestKind]string
	seen   []string
}

func (s *kindSelector) Select(_ context.Context, c common.TestCase, _ common.SelectionFacts) (common.StrategySelection, error) {
	s.seen = append(s.seen, c.ID)
	skill, ok := s.skills[c.Kind]
	if !ok {
		return common.StrategySelection{CaseID: c.ID, Gap: true, Reasons: []string{"no skill proves " + string(c.Kind)}}, nil
	}
	return common.StrategySelection{CaseID: c.ID, SkillKey: skill, StrategyKey: "default", Score: 1, Reasons: []string{"proves " + string(c.Kind)}}, nil
}

func defaultSelector() *kindSelector {
	return &kindSelector{skills: map[common.TestKind]string{
		common.TestKindUnit: "gotest-unit", common.TestKindIntegration: "gotest-integration",
		common.TestKindObservability: "observability-logs-metrics", common.TestKindPerf: "k6-perf",
	}}
}

type scenario struct {
	replies  []string
	cfg      common.ProjectConfig
	selector ports.Selector
	mut      func(*s06plan.Options)
	mode     common.RunMode
	ticket   *common.Ticket
	inv      *common.InventoryOutput
	// twice runs the stage a second time in the same S06 execution with a fresh
	// plan store: the stage completing twice for the same pass.
	twice bool
	// tracker scripts the tracker fake before the run starts.
	tracker func(*fakes.Tracker)
	// retryAfterError runs the stage again, with the same plan store, when its
	// first run returns an error: the runner retrying a failed stage.
	retryAfterError bool
	// noApprovals removes the approvals port from the stage's run.
	noApprovals bool
}

type env struct {
	*pipelinetest.Harness
	store    *s06plan.MemStore
	models   *scriptedModels
	tracker  *fakes.Tracker
	bundle   *fakes.BundleWriter
	approval *fakes.Approvals
	selector ports.Selector
}

func run(t *testing.T, sc scenario) *env {
	t.Helper()
	e := &env{store: s06plan.NewMemStore(), models: &scriptedModels{replies: sc.replies, cost: 1000}, selector: sc.selector}
	if e.selector == nil {
		e.selector = defaultSelector()
	}
	opts := s06plan.Options{
		Plans: e.store, Cases: e.store, Models: e.models, Selector: e.selector,
		Environments: func(context.Context, string) ([]common.Environment, error) {
			return []common.Environment{{Name: "local-compose", Capabilities: []string{"docker"}}}, nil
		},
	}
	if sc.mut != nil {
		sc.mut(&opts)
	}
	var stage pipeline.Stage
	stage, err := s06plan.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if sc.twice {
		second := opts
		second.Plans, second.Cases = s06plan.NewMemStore(), nil
		again, err := s06plan.New(second)
		if err != nil {
			t.Fatal(err)
		}
		first := stage
		stage = fn{id: common.StageS06, run: func(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
			if _, err := first.Run(ctx, rc); err != nil {
				return pipeline.StageOutput{}, err
			}
			return again.Run(ctx, rc)
		}}
	}
	if sc.retryAfterError {
		first := stage
		stage = fn{id: common.StageS06, run: func(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
			if out, err := first.Run(ctx, rc); err == nil {
				return out, nil
			}
			return first.Run(ctx, rc)
		}}
	}
	if sc.noApprovals {
		inner := stage
		stage = fn{id: common.StageS06, run: func(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
			rc.Adapters.Approvals = nil
			return inner.Run(ctx, rc)
		}}
	}
	tk := logger77()
	if sc.ticket != nil {
		tk = *sc.ticket
	}
	inv := inventory()
	if sc.inv != nil {
		inv = *sc.inv
	}
	o := pipelinetest.Options{Mode: sc.mode, Prepare: func(h *pipelinetest.Harness) {
		e.tracker = h.Deps.Tracker.(*fakes.Tracker)
		e.bundle = h.Deps.BundleWriter.(*fakes.BundleWriter)
		e.approval = h.Deps.Approvals.(*fakes.Approvals)
		if sc.tracker != nil {
			sc.tracker(e.tracker)
		}
		e.tracker.OnGetIssue(ticketKey, common.RawIssue{Summary: tk.Summary, Description: "The logger writes lines."})
		h.Deps.Config.(*fakes.ConfigReader).Set(pipelinetest.ProjectID, sc.cfg, nil)
	}}
	e.Harness = pipelinetest.RunWith(t, o, tk, emit(common.StageS05, inv), emit(common.StageS03, common.ImpactOutput{}), stage)
	return e
}

func (e *env) output(t *testing.T) s06plan.Output {
	t.Helper()
	row, ok := e.Row(common.StageS06)
	if !ok || row.Status != common.StageStatusOk {
		t.Fatalf("S06 row = %+v (found %v), rows %v", row, ok, e.StageIDs())
	}
	var out s06plan.Output
	if err := json.Unmarshal(row.Output, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *env) status(t *testing.T) common.StageStatus {
	t.Helper()
	row, ok := e.Row(common.StageS06)
	if !ok {
		t.Fatalf("no S06 row, rows %v", e.StageIDs())
	}
	return row.Status
}

func caseByID(out s06plan.Output, id string) (common.TestCase, bool) {
	for _, c := range out.Plan.Cases {
		if c.ID == id {
			return c, true
		}
	}
	return common.TestCase{}, false
}

func rtmOf(out s06plan.Output, id string) []string {
	for _, e := range out.Plan.RTM {
		if e.ACID == id {
			return e.CaseIDs
		}
	}
	return nil
}

func mustContain(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Errorf("%q does not contain %q", haystack, needle)
	}
}
