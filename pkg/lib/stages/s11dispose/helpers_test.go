package s11dispose_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/render"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s11dispose"
)

const (
	console    = "https://qa.example.com"
	commitSHA  = "3f9c2a7d1e5b4c6a8f90"
	prURL      = "https://git.example.com/acme/app/pull-requests/7"
	testPathA  = "tests/api/ac1_test.go"
	testPathB  = "tests/api/ac2_test.go"
	ticketKey  = "FQA-12"
	ticketTemp = "T-12"
)

// lazyBus lets the library publish on the harness bus, which exists only after
// the stage is built.
type lazyBus struct {
	mu sync.Mutex
	p  bus.Publisher
}

func (b *lazyBus) set(p bus.Publisher) { b.mu.Lock(); b.p = p; b.mu.Unlock() }

func (b *lazyBus) Publish(ctx context.Context, e bus.Event) error {
	b.mu.Lock()
	p := b.p
	b.mu.Unlock()
	if p == nil {
		return errors.New("bus not ready")
	}
	return p.Publish(ctx, e)
}

type auditNop struct{}

func (auditNop) Audit(context.Context, library.AuditEntry) error { return nil }

type recLearner struct {
	mu    sync.Mutex
	runs  []string
	fails error
}

func (l *recLearner) RunFinished(_ context.Context, run common.Run, v common.Verdict) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.runs = append(l.runs, run.ID+":"+string(v.Overall))
	return l.fails
}

type staticHistory []int

func (s staticHistory) Passes(_ context.Context, _, _ string, before int) ([]renderPass, error) {
	var out []renderPass
	for _, p := range s {
		if p < before {
			out = append(out, renderPass{Pass: p, RunID: fmt.Sprintf("01PREV%d", p), Overall: common.OverallFail, ACsPassed: 1, ACsTotal: 2, Commit: "`9a8b7c6`", CostUsdMicros: 900_000})
		}
	}
	return out, nil
}

// scenario describes one S11 run.
type scenario struct {
	verdict    common.Verdict
	ticketless bool
	prURL      string
	commit     string
	project    common.ProjectConfig
	tests      []string
	plan       *common.PlanOutput
	content    map[string][]byte
	noVerdict  bool
	history    staticHistory
	learner    *recLearner
	noLibrary  bool
	noInv      bool
}

// result is what a scenario left behind.
type result struct {
	h       *pipelinetest.Harness
	stage   *s11dispose.Stage
	renders *s11dispose.MemRenderStore
	inv     *s11dispose.MemInventory
	libs    *library.MemStore
	queue   *fakes.ManualQueue
	bundle  *fakes.BundleWriter
	ledger  *fakes.LedgerSink
	learner *recLearner
}

func verdictOf(overall common.Overall) common.Verdict {
	v := common.Verdict{
		RunID: pipelinetest.RunID, ProjectID: pipelinetest.ProjectID, TicketRef: ticketKey, Pass: 2, Overall: overall, CostUsdMicros: 1_234_500,
		PerAC: []common.AcResult{
			{ACID: "AC-1", Status: common.AcStatusPass, EvidenceKeys: []string{"qa/t/p/FQA-12/pass2/junit/ac1.xml"}},
			{ACID: "AC-2", Status: common.AcStatusPass},
		},
		Cases: []common.CaseResult{{CaseID: "c1", ACID: "AC-1", SkillKey: "api-contract", Status: common.TestStatusPass}},
		Gates: []common.Gate{{Name: "coverageChangedPct", Value: 91.5, Threshold: 80, Passed: true}},
	}
	switch overall {
	case common.OverallFail:
		v.PerAC[1].Status = common.AcStatusFail
	case common.OverallRisk:
		v.PerAC[1].Status = common.AcStatusRisk
	}
	return v
}

func (s scenario) ticket() common.Ticket {
	t := common.Ticket{
		Key: ticketKey, Source: common.TicketSourceJira, Summary: "A ticket", IssueType: "Story",
		AcceptanceCriteria: []common.AcceptanceCriterion{
			{ID: "AC-1", Kind: common.AcKindHappy, Text: "Given a pass verdict, when S11 runs, then the comment is written."},
			{ID: "AC-2", Kind: common.AcKindNegative, Text: "Given a fail verdict, when S11 runs, then nothing is queued."},
		},
	}
	if s.ticketless {
		t.Key, t.TempID, t.Source = "", ticketTemp, common.TicketSourcePasted
	}
	return t
}

func raw(t testing.TB, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func run(t *testing.T, s scenario) result {
	t.Helper()
	renders := s11dispose.NewMemRenderStore()
	inv := s11dispose.NewMemInventory()
	libStore := library.NewMemStore()
	lazy := &lazyBus{}
	lib, err := library.New(library.Deps{Store: libStore, Bus: lazy, Memory: fakes.NewMemory(), Audit: auditNop{}}, library.Options{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := s11dispose.Config{Renders: renders, ConsoleURL: console}
	if !s.noLibrary {
		cfg.Assets = lib
		cfg.Content = contentMap(s.content)
	}
	if !s.noInv {
		cfg.Inventory = inv
	}
	if s.history != nil {
		cfg.History = s.history
	}
	if s.learner != nil {
		cfg.Learner = s.learner
	}
	stage, err := s11dispose.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ticket := s.ticket()
	ref := ticket.Key
	if ref == "" {
		ref = ticket.TempID
	}
	res := result{stage: stage, renders: renders, inv: inv, libs: libStore, learner: s.learner}
	res.h = pipelinetest.RunWith(t, pipelinetest.Options{
		Stages: []common.StageID{common.StageS11}, Pass: 2,
		Prepare: func(h *pipelinetest.Harness) {
			lazy.set(h.Bus)
			run := h.Run
			run.TicketRef = ref
			if s.prURL != "" || s.commit != "" {
				run.Ref = &common.RunRef{Branch: "feature/fqa-12", Commit: s.commit, PRURL: s.prURL, PRID: "7"}
			}
			h.Store.AddRun(run)
			if s.noVerdict {
				return
			}
			v := s.verdict
			v.TicketRef = ref
			h.Store.AddResult(common.StageResult{RunID: run.ID, Stage: common.StageS10, Status: common.StageStatusOk, Output: raw(t, v)})
			if s.plan != nil {
				h.Store.AddResult(common.StageResult{RunID: run.ID, Stage: common.StageS06, Status: common.StageStatusOk, Output: raw(t, s.plan)})
			}
			if len(s.tests) > 0 {
				h.Store.AddResult(common.StageResult{RunID: run.ID, Stage: common.StageS08, Status: common.StageStatusOk, Output: raw(t, common.AuthoringResult{TestsAdded: s.tests})})
			}
			cfgReader := h.Deps.Config.(*fakes.ConfigReader)
			cfgReader.Set(pipelinetest.ProjectID, s.project, nil)
		},
	}, ticket, stage)
	res.queue = res.h.Deps.ManualQueue.(*fakes.ManualQueue)
	res.bundle = res.h.Deps.BundleWriter.(*fakes.BundleWriter)
	res.ledger = res.h.Deps.LedgerSink.(*fakes.LedgerSink)
	return res
}

type contentMap map[string][]byte

func (m contentMap) Content(_ context.Context, _ common.Run, path string) ([]byte, error) {
	if b, ok := m[path]; ok {
		return b, nil
	}
	return nil, fmt.Errorf("%w: %s", ports.ErrNotFound, path)
}

// report decodes 11-report.json of the run from the bundle.
func (r result) report(t *testing.T) s11dispose.Report {
	t.Helper()
	b, ok := r.bundle.File(pipelinetest.RunID, s11dispose.ReportFile)
	if !ok {
		t.Fatalf("%s is not in the bundle", s11dispose.ReportFile)
	}
	var rep s11dispose.Report
	if err := json.Unmarshal(b, &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

func (r result) events(typ string) []bus.CloudEvent { return r.h.Events(typ) }

func (r result) stageRow(t *testing.T) common.StageResult {
	t.Helper()
	row, ok := r.h.Row(common.StageS11)
	if !ok {
		t.Fatal("no S11 row")
	}
	return row
}

type renderPass = render.PassRecord

var _ pipeline.Stage = (*s11dispose.Stage)(nil)
