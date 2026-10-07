package s10analyze_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s10analyze"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
)

const failuresDir = "../../../../fixtures/data/failures"

var thresholds = common.Thresholds{
	CoverageChangedPct: 80, MutationScore: 60, AssertionDensityLines: 12, Retries: 2,
	APIBreaking: common.APIBreakingPolicyBlock, FlakeScoreRisk: 0.2,
	Voice: common.VoiceThresholds{WERMax: 0.15, JudgeMin: 4},
}

// fixedStage returns a canned output for one stage id.
type fixedStage struct {
	id  common.StageID
	out any
}

func (f fixedStage) ID() common.StageID { return f.id }
func (f fixedStage) Run(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
	return pipeline.StageOutput{Output: f.out}, nil
}

// source is a scripted s10analyze.Source.
type source struct {
	facts s10analyze.Facts
	logs  map[string]string
	err   error
}

func (s source) Facts(context.Context, *pipeline.RunContext) (s10analyze.Facts, error) {
	return s.facts, s.err
}

func (s source) FailureLog(_ context.Context, _ *pipeline.RunContext, t common.TestResult) (string, error) {
	return s.logs[t.ID], nil
}

// analystAnswer is what the mock analyst says about one test.
type analystAnswer struct {
	Class     string
	Assertion string
	Reasoning string
}

// mockAnalyst is a ports.Models that answers the S10 prompt from a table.
type mockAnalyst struct {
	mu      sync.Mutex
	answers map[string]analystAnswer
	notes   map[string]string
	err     error
	calls   int
	asked   []string
	system  string
	cost    int64
}

var _ ports.Models = (*mockAnalyst)(nil)

func (m *mockAnalyst) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, nil
}

func (m *mockAnalyst) Complete(_ context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	m.system = req.System
	if m.err != nil {
		return common.ModelResponse{}, m.err
	}
	var in struct {
		Failures []struct {
			TestID string   `json:"testId"`
			ACIDs  []string `json:"acIds"`
		} `json:"failures"`
	}
	if err := json.Unmarshal([]byte(req.Messages[0].Content), &in); err != nil {
		return common.ModelResponse{}, err
	}
	type cl struct {
		TestID    string `json:"testId"`
		ACID      string `json:"acId"`
		Class     string `json:"class"`
		Assertion string `json:"assertion"`
		Reasoning string `json:"reasoning"`
	}
	type note struct {
		ACID string `json:"acId"`
		Note string `json:"note"`
	}
	var out struct {
		Classifications []cl   `json:"classifications"`
		Notes           []note `json:"notes,omitempty"`
	}
	for _, f := range in.Failures {
		m.asked = append(m.asked, f.TestID)
		a, ok := m.answers[f.TestID]
		if !ok {
			continue
		}
		ac := ""
		if len(f.ACIDs) > 0 {
			ac = f.ACIDs[0]
		}
		out.Classifications = append(out.Classifications, cl{TestID: f.TestID, ACID: ac, Class: a.Class, Assertion: a.Assertion, Reasoning: a.Reasoning})
	}
	for ac, n := range m.notes {
		out.Notes = append(out.Notes, note{ACID: ac, Note: n})
	}
	body, _ := json.Marshal(out)
	return common.ModelResponse{Text: string(body), JSON: body, CostUsdMicros: m.cost}, nil
}

func (m *mockAnalyst) Calls() int { return m.calls }

type fixtureFailure struct {
	Name   string
	Golden common.Classification
	Log    string
}

func loadFixtures(t testing.TB) []fixtureFailure {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(failuresDir, "*.log"))
	if err != nil || len(files) != 20 {
		t.Fatalf("want 20 failure fixtures under %s, got %d (%v)", failuresDir, len(files), err)
	}
	var out []fixtureFailure
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimSuffix(filepath.Base(f), ".log")
		class, err := common.ParseClassification(strings.SplitN(name, "-", 2)[0])
		if err != nil {
			t.Fatalf("fixture %s: %v", name, err)
		}
		out = append(out, fixtureFailure{Name: name, Golden: class, Log: string(body)})
	}
	return out
}

// scenario describes the stage outputs a run starts from.
type scenario struct {
	ACs      []string
	Cases    []common.TestCase
	Suites   []common.SuiteResult
	Probes   []common.EnvProbe
	Facts    s10analyze.Facts
	Logs     map[string]string
	Models   ports.Models
	Ticket   *common.Ticket
	Integrit []common.IntegrityCheck
}

type outcome struct {
	h       *pipelinetest.Harness
	store   *s10analyze.MemStore
	bundle  *fakes.BundleWriter
	verdict common.Verdict
	row     common.StageResult
}

func ticketWith(acs ...string) common.Ticket {
	t := common.Ticket{Key: "FQA-1", Source: common.TicketSourceJira, Summary: "A ticket", IssueType: "Story"}
	for _, id := range acs {
		t.AcceptanceCriteria = append(t.AcceptanceCriteria, common.AcceptanceCriterion{
			ID: id, Kind: common.AcKindHappy, Text: "Given a " + id + " when run then it works",
		})
	}
	return t
}

func planOutput(cases []common.TestCase) map[string]any {
	var steps []any
	for i, c := range cases {
		steps = append(steps, map[string]any{"id": fmt.Sprintf("s%d", i+1), "acId": c.ACIDs[0], "order": i + 1, "action": "do", "expected": "ok", "kind": "manual"})
	}
	if len(steps) == 0 {
		steps = []any{map[string]any{"id": "s1", "acId": "AC-1", "order": 1, "action": "do", "expected": "ok", "kind": "manual"}}
	}
	plan := map[string]any{"cases": cases, "estimates": map[string]any{"cases": len(cases)}}
	if len(cases) == 0 {
		plan["cases"] = []any{map[string]any{"id": "stub-1", "acIds": []string{"AC-1"}, "kind": "manual"}}
	}
	return map[string]any{"plan": plan, "steps": map[string]any{"revision": 1, "status": "in_review", "source": "ai", "steps": steps}}
}

// run drives the pipeline harness through S06, S08, S09 and S10.
func run(t *testing.T, sc scenario, opts ...func(*pipelinetest.Options)) outcome {
	t.Helper()
	store := s10analyze.NewMemStore()
	deps := s10analyze.Deps{Store: store, Source: source{facts: sc.Facts, logs: sc.Logs}, Models: sc.Models}
	stage, err := s10analyze.New(deps, s10analyze.Options{})
	if err != nil {
		t.Fatal(err)
	}
	tk := ticketWith(sc.ACs...)
	if sc.Ticket != nil {
		tk = *sc.Ticket
	}
	po := pipelinetest.Options{}
	for _, o := range opts {
		o(&po)
	}
	h := pipelinetest.RunWith(t, po, tk,
		fixedStage{common.StageS06, planOutput(sc.Cases)},
		fixedStage{common.StageS08, common.AuthoringResult{Integrity: sc.Integrit}},
		fixedStage{common.StageS09, common.ExecutionResult{Suites: sc.Suites, EnvProbes: sc.Probes}},
		stage,
	)
	row, ok := h.Row(common.StageS10)
	if !ok {
		t.Fatalf("no S10 row; stages = %v", h.StageIDs())
	}
	if row.Status != common.StageStatusOk {
		t.Fatalf("S10 status = %s: %s", row.Status, row.Output)
	}
	var v common.Verdict
	if err := json.Unmarshal(row.Output, &v); err != nil {
		t.Fatal(err)
	}
	bw, _ := h.Deps.BundleWriter.(*fakes.BundleWriter)
	return outcome{h: h, store: store, bundle: bw, verdict: v, row: row}
}

func (o outcome) ac(t *testing.T, id string) common.AcResult {
	t.Helper()
	for _, a := range o.verdict.PerAC {
		if a.ACID == id {
			return a
		}
	}
	t.Fatalf("no AC %s in %+v", id, o.verdict.PerAC)
	return common.AcResult{}
}

var junitArtifact = common.ArtifactRef{Kind: "junit", Key: "qa/t1/p-hos/FQA-1/pass1/junit.xml"}

func suiteOf(skill string, tests ...common.TestResult) common.SuiteResult {
	return common.SuiteResult{SkillKey: skill, Status: common.TestStatusPass, Artifacts: []common.ArtifactRef{junitArtifact}, Tests: tests}
}

func testOf(id, caseID string, status common.TestStatus) common.TestResult {
	return common.TestResult{ID: id, CaseID: caseID, Name: id, Status: status}
}

func casesFor(acs ...string) []common.TestCase {
	var out []common.TestCase
	for _, ac := range acs {
		out = append(out, common.TestCase{ID: "C-" + ac, ACIDs: []string{ac}, Kind: common.TestKindUnit, SkillKey: "gotest-unit"})
	}
	return out
}

var _ = verdict.Float
