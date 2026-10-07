package s07authoring_test

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s07authoring"
)

var update = flag.Bool("update", false, "rewrite the golden files")

const ticketKey = "HOS-1"

type fn struct {
	id  common.StageID
	run func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error)
}

func (f fn) ID() common.StageID { return f.id }
func (f fn) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	return f.run(ctx, rc)
}

func goSkill() common.SkillManifest {
	return common.SkillManifest{
		Key: "gotest-unit", Languages: []string{"go"}, Proves: []common.TestKind{common.TestKindUnit, common.TestKindIntegration},
		OutputPaths:   map[string][]string{"go": {"**/*_test.go"}},
		Execution:     common.SkillExecution{Runner: "gotest", Command: "go test ./..."},
		EvidenceRules: common.EvidenceRules{Required: []string{"junit"}},
	}
}

func uiSkill() common.SkillManifest {
	return common.SkillManifest{
		Key: "playwright-ui", Languages: []string{"typescript"}, Proves: []common.TestKind{common.TestKindUi},
		OutputPaths:   map[string][]string{"typescript": {"tests/ui/**"}},
		Execution:     common.SkillExecution{Runner: "playwright", Command: "npx playwright test"},
		EvidenceRules: common.EvidenceRules{Required: []string{"junit", "video"}},
	}
}

// plan returns n unit cases then m ui cases, one criterion each.
func plan(unit, ui int) common.PlanOutput {
	p := common.PlanOutput{Steps: common.TestStepSet{Revision: 2, Status: "accepted", Source: "ai"}}
	add := func(prefix string, n int, kind common.TestKind, skill string) {
		for i := 1; i <= n; i++ {
			id := fmt.Sprintf("%s%d", prefix, i)
			ac := fmt.Sprintf("AC-%d", len(p.Plan.Cases)+1)
			p.Plan.Cases = append(p.Plan.Cases, common.TestCase{ID: id, ACIDs: []string{ac}, Kind: kind, SkillKey: skill})
			p.Steps.Steps = append(p.Steps.Steps, common.Step{ID: "s-" + id, ACID: ac, Order: len(p.Steps.Steps) + 1, Action: "do", Expected: "done", Kind: common.StepKindAutomated})
		}
	}
	add("u", unit, common.TestKindUnit, "gotest-unit")
	add("ui", ui, common.TestKindUi, "playwright-ui")
	p.Plan.Estimates.Cases = len(p.Plan.Cases)
	return p
}

type scenario struct {
	plan    common.PlanOutput
	cfg     common.ProjectConfig
	skills  []common.SkillManifest
	memory  []string
	twice   bool
	tracker func(*fakes.Tracker)
}

type env struct {
	*pipelinetest.Harness
	tracker *fakes.Tracker
	bundle  *fakes.BundleWriter
}

func run(t *testing.T, sc scenario) *env {
	t.Helper()
	if sc.skills == nil {
		sc.skills = []common.SkillManifest{goSkill(), uiSkill()}
	}
	if sc.cfg.WriteScope == nil {
		sc.cfg.WriteScope = &common.WriteScope{Allow: []string{"tests/**", "**/*_test.go"}}
	}
	var stage pipeline.Stage = s07authoring.New(s07authoring.Options{RepoRoot: t.TempDir()})
	if sc.twice {
		inner := stage
		stage = fn{id: common.StageS07, run: func(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
			if _, err := inner.Run(ctx, rc); err != nil {
				return pipeline.StageOutput{}, err
			}
			return inner.Run(ctx, rc)
		}}
	}
	tk := common.Ticket{Key: ticketKey, Source: common.TicketSourceJira, Summary: "Orders export", IssueType: "Story"}
	repo := "https://bitbucket.org/ttec-digital-ip/hos-orders"
	tk.ForgeRepo = &repo
	e := &env{}
	prepare := func(h *pipelinetest.Harness) {
		e.tracker = h.Deps.Tracker.(*fakes.Tracker)
		e.bundle = h.Deps.BundleWriter.(*fakes.BundleWriter)
		if key, err := e.tracker.CreateIssue(context.Background(), map[string]any{"project": "HOS", "summary": tk.Summary}); err != nil || key != ticketKey {
			t.Fatalf("seed parent issue = %q, %v; want %s", key, err, ticketKey)
		}
		if sc.tracker != nil {
			sc.tracker(e.tracker)
		}
		h.Deps.Config.(*fakes.ConfigReader).Set(pipelinetest.ProjectID, sc.cfg, nil)
		for _, m := range sc.skills {
			h.Deps.Skills.(*fakes.Skills).Enable(pipelinetest.ProjectID, m)
		}
		mem := h.Deps.Memory.(*fakes.Memory)
		for _, body := range sc.memory {
			entry, err := mem.Propose(context.Background(), common.MemoryEntry{ProjectID: pipelinetest.ProjectID, Section: common.MemorySectionConventions, Body: body})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := mem.Confirm(context.Background(), entry.ID, "u-test"); err != nil {
				t.Fatal(err)
			}
		}
	}
	s06 := fn{id: common.StageS06, run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		return pipeline.StageOutput{Output: sc.plan}, nil
	}}
	e.Harness = pipelinetest.RunWith(t, pipelinetest.Options{Prepare: prepare}, tk, s06, stage)
	return e
}

func (e *env) tickets(t *testing.T) []common.TestAuthoringTicket {
	t.Helper()
	row, ok := e.Row(common.StageS07)
	if !ok || row.Status != common.StageStatusOk {
		t.Fatalf("S07 row = %s (found %v): %s", row.Status, ok, row.Output)
	}
	var out common.AuthoringTicketsOutput
	if err := json.Unmarshal(row.Output, &out); err != nil {
		t.Fatal(err)
	}
	return out.Tickets
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read golden %s: %v (run with -update)", p, err)
	}
	if string(want) != got {
		t.Errorf("%s differs from the render:\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}

func TestS07_AC1_splitsByKindAndRendersGoldenMarkdown(t *testing.T) {
	cfg := common.ProjectConfig{Authoring: &common.AuthoringConfig{Target: common.AuthoringTargetInline, MaxCasesPerTicket: 12}}
	e := run(t, scenario{plan: plan(9, 5), cfg: cfg})
	got := e.tickets(t)
	if len(got) != 2 {
		t.Fatalf("tickets = %d, want 2: %+v", len(got), got)
	}
	if got[0].ID != "Q-HOS-1-1" || got[1].ID != "Q-HOS-1-2" {
		t.Fatalf("ids = %q, %q; want Q-HOS-1-1 and Q-HOS-1-2", got[0].ID, got[1].ID)
	}
	if len(got[0].Tests) != 9 || len(got[1].Tests) != 5 {
		t.Errorf("cases per ticket = %d and %d, want 9 unit and 5 ui", len(got[0].Tests), len(got[1].Tests))
	}
	if strings.Join(got[0].SkillKeys, ",") != "gotest-unit" || strings.Join(got[1].SkillKeys, ",") != "playwright-ui" {
		t.Errorf("skills = %v and %v", got[0].SkillKeys, got[1].SkillKeys)
	}
	for _, tk := range got {
		if len(tk.Outputs) == 0 {
			t.Errorf("%s has no outputs", tk.ID)
		}
		for _, o := range tk.Outputs {
			underTests := strings.HasPrefix(o, "tests/")
			goTest := strings.HasSuffix(o, "_test.go")
			if !underTests && !goTest {
				t.Errorf("%s output %q is neither under tests/** nor **/*_test.go", tk.ID, o)
			}
		}
	}
	for _, tk := range got {
		md, err := s07authoring.RenderMarkdown(tk)
		if err != nil {
			t.Fatal(err)
		}
		golden(t, tk.ID+".md", md)
	}
	if raw, ok := e.bundle.File(pipelinetest.RunID, s07authoring.BundleName); !ok || !json.Valid(raw) {
		t.Errorf("bundle %s missing or not JSON", s07authoring.BundleName)
	}
}

func TestS07_AC2_jiraSubtasksAreCreatedOnceAndCarryTheForgeFields(t *testing.T) {
	cfg := common.ProjectConfig{Authoring: &common.AuthoringConfig{Target: common.AuthoringTargetJiraSubtasks, MaxCasesPerTicket: 12}}
	e := run(t, scenario{plan: plan(9, 5), cfg: cfg, twice: true})
	tickets := e.tickets(t)
	if len(tickets) != 2 {
		t.Fatalf("tickets = %d, want 2", len(tickets))
	}
	if n := len(e.tracker.CallsTo("CreateSubtask")); n != 4 {
		t.Fatalf("CreateSubtask calls = %d, want 4 (two tickets, two runs)", n)
	}
	all, err := e.tracker.Search(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	var subs []common.RawIssue
	for _, is := range all {
		if is.Fields["parent"] == ticketKey {
			subs = append(subs, is)
		}
	}
	if len(subs) != 2 {
		t.Fatalf("sub-tasks under %s = %d, want 2 after two runs: %+v", ticketKey, len(subs), all)
	}
	byTask := map[string]common.RawIssue{}
	for _, is := range subs {
		byTask[fmt.Sprint(is.Fields["forgeTaskId"])] = is
	}
	for _, tk := range tickets {
		is, ok := byTask[tk.ID]
		if !ok {
			t.Fatalf("no sub-task with Forge Task Id %s: %v", tk.ID, byTask)
		}
		if strings.Join(is.Labels, ",") != "agent:test-coverage,qa:authoring" {
			t.Errorf("%s labels = %v", tk.ID, is.Labels)
		}
		if is.Fields["forgeMode"] != "test-coverage" {
			t.Errorf("%s Forge Mode = %v", tk.ID, is.Fields["forgeMode"])
		}
		if is.Fields["forgeRepo"] != "https://bitbucket.org/ttec-digital-ip/hos-orders" {
			t.Errorf("%s Forge Repo = %v", tk.ID, is.Fields["forgeRepo"])
		}
		links, _ := is.Fields["issueLinks"].([]map[string]string)
		if len(links) != 1 || links[0]["type"] != "is tested by" || links[0]["key"] != ticketKey {
			t.Errorf("%s links = %v", tk.ID, is.Fields["issueLinks"])
		}
		md, _ := s07authoring.RenderMarkdown(tk)
		if is.Description != md {
			t.Errorf("%s description is not the rendered ticket", tk.ID)
		}
	}
}

func TestS07_AC2_aMappedFieldIdReplacesTheLogicalName(t *testing.T) {
	cfg := common.ProjectConfig{
		Authoring: &common.AuthoringConfig{Target: common.AuthoringTargetJiraSubtasks},
		Jira:      &common.JiraConfig{Fields: map[string]string{"forgeMode": "customfield_10201", "forgeBudget": "customfield_10202"}},
		Budget:    &common.BudgetConfig{PerRunUsd: 25},
	}
	e := run(t, scenario{plan: plan(2, 0), cfg: cfg})
	tickets := e.tickets(t)
	all, _ := e.tracker.Search(context.Background(), "")
	for _, is := range all {
		if is.Fields["parent"] != ticketKey {
			continue
		}
		if is.Fields["customfield_10201"] != "test-coverage" || is.Fields["customfield_10202"] != 25.0 {
			t.Errorf("fields = %v, want Forge Mode and Forge Budget under their field ids", is.Fields)
		}
		if _, ok := is.Fields["forgeMode"]; ok {
			t.Errorf("logical name forgeMode was sent besides its field id")
		}
		return
	}
	t.Fatalf("no sub-task created for %d tickets", len(tickets))
}

func TestS07_AC3_aSkillPathOutsideTheWriteScopeFailsTheStage(t *testing.T) {
	bad := goSkill()
	bad.OutputPaths = map[string][]string{"go": {"src/**"}}
	cfg := common.ProjectConfig{WriteScope: &common.WriteScope{Allow: []string{"tests/**"}}}
	e := run(t, scenario{plan: plan(2, 0), cfg: cfg, skills: []common.SkillManifest{bad, uiSkill()}})
	row, ok := e.Row(common.StageS07)
	if !ok || row.Status != common.StageStatusFail {
		t.Fatalf("S07 row = %+v (found %v), want status fail", row, ok)
	}
	var doc struct {
		Reason string `json:"reason"`
		Path   string `json:"path"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(row.Output, &doc); err != nil {
		t.Fatal(err)
	}
	if s07authoring.ReasonOutputOutsideScope != "output_outside_scope" || doc.Reason != "output_outside_scope" {
		t.Errorf("reason = %q, want output_outside_scope", doc.Reason)
	}
	if doc.Path != "src/u1_test.go" || !strings.Contains(doc.Detail, "src/u1_test.go") {
		t.Errorf("path = %q, detail = %q; want the path src/u1_test.go named", doc.Path, doc.Detail)
	}
	if _, ok := e.bundle.File(pipelinetest.RunID, s07authoring.BundleName); ok {
		t.Errorf("a failed stage wrote %s", s07authoring.BundleName)
	}
}

func TestS07_AC3_aFirstGlobInsideTheScopeWinsOverOneOutsideIt(t *testing.T) {
	sk := uiSkill()
	sk.OutputPaths = map[string][]string{"typescript": {"e2e/**", "tests/ui/**"}}
	e := run(t, scenario{plan: plan(0, 1), skills: []common.SkillManifest{sk}})
	got := e.tickets(t)
	if len(got) != 1 || len(got[0].Outputs) != 1 || got[0].Outputs[0] != "tests/ui/ui1.spec.ts" {
		t.Fatalf("tickets = %+v, want one output tests/ui/ui1.spec.ts", got)
	}
}

func TestS07_AC3_aDenyGlobBeatsAnAllowGlob(t *testing.T) {
	cfg := common.ProjectConfig{WriteScope: &common.WriteScope{Allow: []string{"tests/**", "**/*_test.go"}, Deny: []string{"tests/ui/**"}}}
	e := run(t, scenario{plan: plan(0, 1), cfg: cfg})
	row, _ := e.Row(common.StageS07)
	if row.Status != common.StageStatusFail || !strings.Contains(string(row.Output), "output_outside_scope") {
		t.Errorf("S07 row = %s %s, want fail output_outside_scope", row.Status, row.Output)
	}
}

func TestS07_AC4_inlineMakesNoJiraCallsAndCarriesTicketsForS08(t *testing.T) {
	e := run(t, scenario{plan: plan(3, 2)})
	tickets := e.tickets(t)
	if len(tickets) != 1 || len(tickets[0].Tests) != 5 {
		t.Fatalf("tickets = %+v, want one ticket with 5 cases", tickets)
	}
	for _, c := range e.tracker.Calls() {
		if c.Method != "CreateIssue" {
			t.Errorf("inline target called the tracker: %s %v", c.Method, c.Args)
		}
	}
}

func TestS07_AC4_s08ReadsTheTicketsFromTheStageOutput(t *testing.T) {
	var seen []common.TestAuthoringTicket
	s08 := fn{id: common.StageS08, run: func(_ context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
		var out common.AuthoringTicketsOutput
		if err := rc.DecodeOutput(common.StageS07, &out); err != nil {
			return pipeline.StageOutput{}, err
		}
		seen = out.Tickets
		return pipeline.StageOutput{Output: common.AuthoringResult{}}, nil
	}}
	tk := common.Ticket{Key: ticketKey, Source: common.TicketSourceJira, Summary: "x", IssueType: "Story"}
	s06 := fn{id: common.StageS06, run: func(context.Context, *pipeline.RunContext) (pipeline.StageOutput, error) {
		return pipeline.StageOutput{Output: plan(2, 0)}, nil
	}}
	pipelinetest.RunWith(t, pipelinetest.Options{Prepare: func(h *pipelinetest.Harness) {
		h.Deps.Config.(*fakes.ConfigReader).Set(pipelinetest.ProjectID, common.ProjectConfig{WriteScope: &common.WriteScope{Allow: []string{"**/*_test.go"}}}, nil)
		h.Deps.Skills.(*fakes.Skills).Enable(pipelinetest.ProjectID, goSkill())
	}}, tk, s06, s07authoring.New(s07authoring.Options{RepoRoot: t.TempDir()}), s08)
	if len(seen) != 1 || seen[0].ID != "Q-HOS-1-1" {
		t.Errorf("S08 saw %+v, want Q-HOS-1-1", seen)
	}
}

func TestS07_AC5_pathsComeFromTheSkillScopeAndConventions(t *testing.T) {
	p := plan(2, 0)
	p.Plan.Cases[0].Data = "orders.csv"
	p.Plan.Cases[1].Path = "pkg/orders/amend_test.go"
	p.Plan.Cases[1].Decision = common.DecisionAmend
	cfg := common.ProjectConfig{WriteScope: &common.WriteScope{Allow: []string{"tests/**", "**/*_test.go", ".github/workflows/qa.yml"}}}
	e := run(t, scenario{plan: p, cfg: cfg, memory: []string{"Layout\n- layout.go: internal/orders\n- layout.fixtures: tests/data\nlayout.ci: .github/workflows/qa.yml"}})
	got := e.tickets(t)
	want := []string{".github/workflows/qa.yml", "internal/orders/u1_test.go", "pkg/orders/amend_test.go", "tests/data/u1.json"}
	if len(got) != 1 || strings.Join(got[0].Outputs, ",") != strings.Join(want, ",") {
		t.Fatalf("outputs = %+v, want %v", got, want)
	}
}

func TestS07_AC5_reuseManualAndSkilllessCasesGetNoTicket(t *testing.T) {
	p := plan(1, 0)
	p.Plan.Cases = append(p.Plan.Cases,
		common.TestCase{ID: "r1", ACIDs: []string{"AC-9"}, Kind: common.TestKindUnit, SkillKey: "gotest-unit", Decision: common.DecisionReuse},
		common.TestCase{ID: "m1", ACIDs: []string{"AC-9"}, Kind: common.TestKindManual},
		common.TestCase{ID: "g1", ACIDs: []string{"AC-9"}, Kind: common.TestKindPerf},
	)
	p.Selections = []common.StrategySelection{{CaseID: "g1", Gap: true}}
	got := run(t, scenario{plan: p}).tickets(t)
	if len(got) != 1 || strings.Join(got[0].Tests, ",") != "u1" {
		t.Fatalf("tickets = %+v, want one ticket with only u1", got)
	}
}

func TestS07_AC5_aSelectionGapSkipsACaseThatStillNamesASkill(t *testing.T) {
	p := plan(1, 0)
	p.Plan.Cases = append(p.Plan.Cases,
		common.TestCase{ID: "g2", ACIDs: []string{"AC-9"}, Kind: common.TestKindUnit, SkillKey: "gotest-unit"},
	)
	p.Selections = []common.StrategySelection{{CaseID: "g2", Gap: true}}
	got := run(t, scenario{plan: p}).tickets(t)
	if len(got) != 1 || strings.Join(got[0].Tests, ",") != "u1" {
		t.Fatalf("tickets = %+v, want one ticket with only u1", got)
	}
}

func TestS07_AC5_aSelectionOverridesTheCaseSkill(t *testing.T) {
	p := plan(1, 0)
	p.Selections = []common.StrategySelection{{CaseID: "u1", SkillKey: "playwright-ui"}}
	got := run(t, scenario{plan: p}).tickets(t)
	if len(got) != 1 || got[0].SkillKeys[0] != "playwright-ui" || got[0].Outputs[0] != "tests/ui/u1.spec.ts" {
		t.Fatalf("tickets = %+v, want playwright-ui output tests/ui/u1.spec.ts", got)
	}
}

func TestS07_AC5_anUnknownSkillFailsTheStage(t *testing.T) {
	e := run(t, scenario{plan: plan(1, 0), skills: []common.SkillManifest{uiSkill()}})
	row, _ := e.Row(common.StageS07)
	if row.Status != common.StageStatusFail || !strings.Contains(string(row.Output), "unknown_skill") {
		t.Errorf("S07 row = %s %s, want fail unknown_skill", row.Status, row.Output)
	}
}

func TestS07_AC5_anEmptyPlanRendersNoTickets(t *testing.T) {
	p := plan(1, 0)
	p.Plan.Cases = []common.TestCase{{ID: "m1", ACIDs: []string{"AC-1"}, Kind: common.TestKindManual}}
	got := run(t, scenario{plan: p}).tickets(t)
	if len(got) != 0 {
		t.Errorf("tickets = %+v, want none", got)
	}
}

func TestS07_AC5_idempotentRerunGivesTheSameTickets(t *testing.T) {
	a := run(t, scenario{plan: plan(14, 0)}).tickets(t)
	b := run(t, scenario{plan: plan(14, 0)}).tickets(t)
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Errorf("two renders differ:\n%s\n%s", ja, jb)
	}
	if len(a) != 2 || len(a[0].Tests) != 12 || len(a[1].Tests) != 2 {
		t.Errorf("14 unit cases gave %d tickets, want batches of 12 and 2", len(a))
	}
}
