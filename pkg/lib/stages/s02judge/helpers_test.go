package s02judge_test

import (
	"context"
	_ "embed"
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
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s02judge"
)

//go:embed testdata/golden.json
var goldenJSON []byte

type goldenAC struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Label string `json:"label"`
	Judge struct {
		Scores  [5]int   `json:"scores"`
		Verdict string   `json:"verdict"`
		Rewrite string   `json:"rewrite"`
		Reasons []string `json:"reasons"`
	} `json:"judge"`
}

func golden(t *testing.T) []goldenAC {
	t.Helper()
	var g struct {
		ACs []goldenAC `json:"acs"`
	}
	if err := json.Unmarshal(goldenJSON, &g); err != nil {
		t.Fatal(err)
	}
	return g.ACs
}

// fixture is the scripted answer of the mock judge for one AC text.
type fixture struct {
	Scores  common.AcScores
	Verdict string
	Rewrite string
	Reasons []string
}

func good() fixture {
	return fixture{Scores: common.AcScores{Unambiguous: 4, Observable: 4, Bounded: 4, Coverage: 4, Measurable: 5}, Verdict: "ok"}
}

// mockModels is the mock judge: a ports.Models that answers the qa-judge request
// from fixtures keyed by AC text, and records every request.
type mockModels struct {
	mu       sync.Mutex
	byText   map[string]fixture
	proposed []s02judge.Proposal
	requests []common.ModelRequest
	raw      string
}

func newMock() *mockModels { return &mockModels{byText: map[string]fixture{}} }

func (m *mockModels) Calls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.requests)
}

func (m *mockModels) Requests() []common.ModelRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]common.ModelRequest(nil), m.requests...)
}

func (m *mockModels) Embed(context.Context, string, []string) ([][]float32, error) {
	return nil, fmt.Errorf("%w: not used", ports.ErrInvalid)
}

func (m *mockModels) Complete(_ context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests = append(m.requests, req)
	if m.raw != "" {
		return common.ModelResponse{Text: m.raw, JSON: json.RawMessage(m.raw), CostUsdMicros: 100}, nil
	}
	var in struct {
		AcceptanceCriteria []struct{ ID, Text string } `json:"acceptanceCriteria"`
		Score              []string                    `json:"score"`
	}
	if err := json.Unmarshal([]byte(req.Messages[0].Content), &in); err != nil {
		return common.ModelResponse{}, err
	}
	text := map[string]string{}
	for _, ac := range in.AcceptanceCriteria {
		text[ac.ID] = ac.Text
	}
	var items []common.AcAssessmentItem
	for _, id := range in.Score {
		f, ok := m.byText[text[id]]
		if !ok {
			f = good()
		}
		items = append(items, common.AcAssessmentItem{ACID: id, Scores: f.Scores, Verdict: f.Verdict, Rewrite: f.Rewrite, Reasons: f.Reasons})
	}
	raw, err := json.Marshal(s02judge.JudgeAnswer{Items: items, Proposed: m.proposed})
	if err != nil {
		return common.ModelResponse{}, err
	}
	return common.ModelResponse{Text: string(raw), JSON: raw, CostUsdMicros: 100}, nil
}

var _ ports.Models = (*mockModels)(nil)

func ac(n int, kind common.AcKind, text string, tags ...string) common.AcceptanceCriterion {
	return common.AcceptanceCriterion{ID: fmt.Sprintf("AC-%d", n), Number: n, Kind: kind, Text: text, Tags: tags}
}

const ticketKey = "FQA-1"

func newTicket(acs ...common.AcceptanceCriterion) common.Ticket {
	return common.Ticket{
		Key: ticketKey, Source: common.TicketSourceJira, Summary: "Project list", IssueType: "Story",
		Layer: common.LayerUi, AcceptanceCriteria: acs,
	}
}

// description renders ACs the way a Jira description holds them.
func description(acs ...common.AcceptanceCriterion) string {
	lines := []string{"h2. Acceptance criteria"}
	for _, a := range acs {
		lines = append(lines, fmt.Sprintf("%s (%s): %s", a.ID, a.Kind, a.Text))
	}
	return strings.Join(lines, "\n")
}

// env is one pipeline run with the S02 stage.
type env struct {
	*pipelinetest.Harness
	tracker *fakes.Tracker
	models  *mockModels
}

type scenario struct {
	ticket  common.Ticket
	models  *mockModels
	opts    s02judge.Options
	desc    string
	pass    int
	prepare func(h *pipelinetest.Harness)
	// noStore leaves Options.Store nil, so only ok rows of the previous pass are read.
	noStore bool
}

// deferredStore lets Options.Store point at the harness store, which exists only after the stage is built.
type deferredStore struct{ pipeline.Store }

func run(t *testing.T, sc scenario) *env {
	t.Helper()
	if sc.models == nil {
		sc.models = newMock()
	}
	ds := &deferredStore{}
	if sc.opts.Judge == nil {
		sc.opts.Judge = s02judge.ModelJudge{Models: sc.models}
	}
	if sc.prepare != nil && !sc.noStore {
		sc.opts.Store = ds
	}
	stage, err := s02judge.New(sc.opts)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{models: sc.models}
	o := pipelinetest.Options{Pass: max(sc.pass, 1), Prepare: func(h *pipelinetest.Harness) {
		e.tracker = h.Deps.Tracker.(*fakes.Tracker)
		e.tracker.OnGetIssue(ticketKey, common.RawIssue{Summary: sc.ticket.Summary, Description: sc.desc})
		ds.Store = h.Store
		if sc.prepare != nil {
			sc.prepare(h)
		}
	}}
	e.Harness = pipelinetest.RunWith(t, o, sc.ticket, stage)
	return e
}

// output decodes the S02 row.
func (e *env) output(t *testing.T) (common.StageStatus, s02judge.Output, map[string]any) {
	t.Helper()
	row, ok := e.Row(common.StageS02)
	if !ok {
		t.Fatalf("no S02 row, rows: %v", e.StageIDs())
	}
	var out s02judge.Output
	if err := json.Unmarshal(row.Output, &out); err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	_ = json.Unmarshal(row.Output, &doc)
	return row.Status, out, doc
}

func (e *env) issue(t *testing.T) common.RawIssue {
	t.Helper()
	raw, err := e.tracker.GetIssue(context.Background(), ticketKey)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func qaLabels(labels []string) []string {
	var out []string
	for _, l := range labels {
		if strings.HasPrefix(l, "qa:") {
			out = append(out, l)
		}
	}
	return out
}

func has(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
