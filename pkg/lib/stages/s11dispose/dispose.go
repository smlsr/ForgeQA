package s11dispose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/render"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
)

// Names of the bundle files S11 writes.
const (
	LedgerFile = "ledger.json"
	BundleFile = "bundle.json"
)

// SkipWhenPassAndNoRisk is the manualQueue.skipWhen value that keeps a clean
// PASS out of the manual queue.
const SkipWhenPassAndNoRisk = "pass_and_no_risk"

// Learner is the learning engine hook (W-026). S11 calls it once the run is
// disposed; a failing learner is logged and never fails the run.
type Learner interface {
	OnRunFinished(ctx context.Context, run common.Run) error
}

// StageSource reads the persisted qa_stage_results rows of a run. pipeline.Store
// satisfies it.
type StageSource interface {
	StageResults(ctx context.Context, projectID, runID string) ([]common.StageResult, error)
}

// Deps are the collaborators of the stage. Store and Renderer are required;
// every port it uses (library, manual queue, object store, bundle writer, SCM)
// comes from the run context and is optional.
type Deps struct {
	// Store keeps qa_output_renders and reads earlier verdicts.
	Store Store
	// Renderer renders the outputs. Nil means render.New().
	Renderer *render.Engine
	// Stages supplies the stage timings the rendered header shows as the run
	// duration. Nil leaves the duration out.
	Stages StageSource
	// Assets reads authored test files. Nil reads them from the SCM port.
	Assets AssetSource
	// Learner is the W-026 hook. Nil skips it.
	Learner Learner
	// BaseURL is the console base URL for run and evidence deep links.
	BaseURL string
	// EvidenceTTL turns evidence links into signed object-store URLs that live
	// this long. Zero keeps console deep links.
	EvidenceTTL time.Duration
}

// Stage is S11, the last stage of the pipeline: it renders the outputs of the
// run, plans the tracker and SCM writes, disposes of the run (engineering or
// manual queue), registers authored tests as library candidates and hands the
// run to the learner. Register it with pipeline.Register.
type Stage struct{ deps Deps }

var _ pipeline.Stage = (*Stage)(nil)

// New validates deps and returns the stage.
func New(deps Deps) (*Stage, error) {
	if deps.Store == nil {
		return nil, errors.New("s11dispose: Store is required")
	}
	if deps.Renderer == nil {
		r, err := render.New()
		if err != nil {
			return nil, err
		}
		deps.Renderer = r
	}
	return &Stage{deps: deps}, nil
}

// ID implements pipeline.Stage.
func (*Stage) ID() common.StageID { return common.StageS11 }

// Output is the S11 stage document stored as 11-report.json. It extends
// schemas/stage-S11.json with the write plan qa-poller applies.
type Output struct {
	common.ReportResult
	WritePlan WritePlan `json:"writePlan"`
	// Warnings lists what S11 could not do without failing the run, such as an
	// authored test it could not read.
	Warnings []string `json:"warnings,omitempty"`
}

// Run implements pipeline.Stage.
func (s *Stage) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	run := *rc.Run
	verdict, err := loadVerdict(rc)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	if _, err := render.LabelFor(verdict.Overall); err != nil {
		return pipeline.StageOutput{}, err
	}
	ticketless := isTicketless(rc)

	previous, err := s.deps.Store.PreviousVerdicts(ctx, run.ProjectID, run.TicketRef, verdict.Pass)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	in := render.Input{
		Bundle: bundleOf(rc, verdict, s.stageRows(ctx, rc)), Run: &run, Previous: previous, WouldWrite: ticketless,
		BaseURL: s.deps.BaseURL, EvidenceURLs: s.signEvidence(ctx, rc, verdict),
	}
	texts, err := s.renderAll(ctx, in)
	if err != nil {
		return pipeline.StageOutput{}, err
	}

	var out Output
	for _, kind := range []string{render.KindJiraComment, render.KindPRComment, render.KindVerdictJSON} {
		id, err := s.deps.Store.SaveRender(ctx, run.ProjectID, Render{RunID: run.ID, Kind: kind, Body: texts[kind]})
		if err != nil {
			return pipeline.StageOutput{}, err
		}
		out.RenderIDs = append(out.RenderIDs, id)
	}

	var scores *common.ScoresOutput
	var s04 common.ScoresOutput
	if rc.DecodeOutput(common.StageS04, &s04) == nil {
		scores = &s04
	}
	pin := planInput{
		run: run, project: rc.Project, verdict: verdict, scores: scores, ticketless: ticketless,
		jira: texts[render.KindJiraComment], pr: texts[render.KindPRComment], slack: texts[render.KindSlack], check: texts[render.KindCheckSummary],
	}
	if s.deps.BaseURL != "" {
		pin.runURL = strings.TrimRight(s.deps.BaseURL, "/") + "/runs/" + url.PathEscape(run.ID)
	}
	plan, wouldWrite, err := buildPlan(pin)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	out.WritePlan, out.WouldWrite = plan, wouldWrite
	if plan.Tracker != nil {
		out.Labels = plan.Tracker.Labels.Add
		out.Transitions = []string{plan.Tracker.Transition}
	}

	out.Warnings = append(out.Warnings, s.registerFromRun(ctx, rc, run)...)

	queueState, err := s.dispose(ctx, rc, verdict)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	out.QueueState = queueState

	out.Warnings = append(out.Warnings, s.finalizeBundle(ctx, rc, run, verdict)...)
	if s.deps.Learner != nil {
		if err := s.deps.Learner.OnRunFinished(ctx, run); err != nil {
			rc.Logger.Error().Err(err).Msg("learner hook failed")
			out.Warnings = append(out.Warnings, "learner hook failed: "+err.Error())
		}
	}
	return pipeline.StageOutput{Output: out}, nil
}

func loadVerdict(rc *pipeline.RunContext) (common.Verdict, error) {
	var v common.Verdict
	if err := rc.DecodeOutput(common.StageS10, &v); err != nil {
		return common.Verdict{}, fmt.Errorf("s11dispose: no verdict to dispose: %w", err)
	}
	if v.RunID == "" {
		v.RunID = rc.Run.ID
	}
	if v.ProjectID == "" {
		v.ProjectID = rc.Run.ProjectID
	}
	if v.TicketRef == "" {
		v.TicketRef = rc.Run.TicketRef
	}
	if v.Pass == 0 {
		v.Pass = rc.Run.Pass
	}
	return v, nil
}

// isTicketless reports whether the run has no tracker ticket to write to: the
// local ticket has no tracker key, or, when the project holds no local ticket,
// S00 read it from somewhere other than the tracker.
func isTicketless(rc *pipeline.RunContext) bool {
	if rc.Ticket != nil {
		return rc.Ticket.Key == ""
	}
	var s00 common.IntakeResult
	if rc.DecodeOutput(common.StageS00, &s00) == nil {
		return s00.Source != common.TicketSourceJira
	}
	return true
}

// stageRows returns the rows persisted for this run, by stage. A read error is
// logged and yields no rows: the rendering then omits the duration instead of
// failing a finished verdict.
func (s *Stage) stageRows(ctx context.Context, rc *pipeline.RunContext) map[common.StageID]common.StageResult {
	if s.deps.Stages == nil {
		return nil
	}
	rows, err := s.deps.Stages.StageResults(ctx, rc.Run.ProjectID, rc.Run.ID)
	if err != nil {
		rc.Logger.Warn().Err(err).Msg("stage timings not read")
		return nil
	}
	byStage := make(map[common.StageID]common.StageResult, len(rows))
	for _, r := range rows {
		byStage[r.Stage] = r
	}
	return byStage
}

func bundleOf(rc *pipeline.RunContext, v common.Verdict, rows map[common.StageID]common.StageResult) common.RunBundle {
	b := common.RunBundle{
		Index:   common.Bundle{RunID: rc.Run.ID, TicketRef: rc.Run.TicketRef, Pass: v.Pass, Overall: v.Overall},
		Ticket:  rc.Ticket,
		Verdict: &v,
	}
	for _, id := range pipeline.Stages() {
		if raw, ok := rc.Output(id); ok {
			res := common.StageResult{RunID: rc.Run.ID, Stage: id, Status: common.StageStatusOk, Output: raw}
			if row, found := rows[id]; found && row.Status == common.StageStatusOk {
				res.ID, res.CostUsdMicros, res.StartedAt, res.EndedAt = row.ID, row.CostUsdMicros, row.StartedAt, row.EndedAt
			}
			b.Stages = append(b.Stages, res)
		}
	}
	return b
}

func (s *Stage) renderAll(ctx context.Context, in render.Input) (map[string]string, error) {
	out := map[string]string{}
	for _, kind := range render.Kinds() {
		text, err := s.deps.Renderer.RenderInput(ctx, in, kind)
		if err != nil {
			return nil, fmt.Errorf("s11dispose: render %s: %w", kind, err)
		}
		out[kind] = text
	}
	return out, nil
}

// signEvidence maps every evidence key of the verdict to a signed object-store
// URL when EvidenceTTL is set. A key that cannot be signed keeps its console
// deep link.
func (s *Stage) signEvidence(ctx context.Context, rc *pipeline.RunContext, v common.Verdict) map[string]string {
	store := rc.Adapters.ObjectStore
	if s.deps.EvidenceTTL <= 0 || store == nil {
		return nil
	}
	urls := map[string]string{}
	for _, r := range v.PerAC {
		for _, k := range r.EvidenceKeys {
			if _, done := urls[k]; done {
				continue
			}
			u, err := store.SignedURL(ctx, k, s.deps.EvidenceTTL)
			if err != nil {
				rc.Logger.Warn().Err(err).Str("key", k).Msg("evidence link not signed")
				continue
			}
			urls[k] = u
		}
	}
	return urls
}

func (s *Stage) registerFromRun(ctx context.Context, rc *pipeline.RunContext, run common.Run) []string {
	var s08 common.AuthoringResult
	if rc.DecodeOutput(common.StageS08, &s08) != nil || len(s08.TestsAdded)+len(s08.TestsAmended) == 0 {
		return nil
	}
	var plan common.PlanOutput
	_ = rc.DecodeOutput(common.StageS06, &plan)
	files, skipped := authoredFiles(s08, plan)
	var warnings []string
	for _, p := range skipped {
		warnings = append(warnings, fmt.Sprintf("asset %s not registered: no plan case names its skill", p))
	}
	src := s.deps.Assets
	if src == nil && rc.Adapters.Scm != nil {
		src = scmSource{scm: rc.Adapters.Scm}
	}
	if src == nil {
		return append(warnings, "assets not registered: no asset source")
	}
	return append(warnings, s.registerAssets(ctx, registerContext{
		run: run, files: files, stepsRev: plan.Steps.Revision, library: rc.Adapters.Library, source: src,
	})...)
}

// dispose applies the disposition rule (Q6): FAIL and kicked-back go to
// engineering and never enter the manual queue; PASS and RISK enter it unless
// manualQueue.skipWhen keeps a clean PASS out. It returns the queueState.
func (s *Stage) dispose(ctx context.Context, rc *pipeline.RunContext, v common.Verdict) (string, error) {
	run := rc.Run
	if v.Overall == common.OverallFail || v.Overall == common.OverallKickedBack {
		if err := s.moveItem(ctx, rc, common.WorkStateKickedBack, string(v.Overall)); err != nil {
			return "", err
		}
		if rc.Events != nil {
			err := rc.Events.Publish(ctx, bus.Event{Type: bus.TypeRunKickedBack, Data: map[string]any{
				"runId": run.ID, "projectId": run.ProjectID, "ticketRef": run.TicketRef,
				"reason": "verdict " + string(v.Overall), "missing": []string{},
			}})
			if err != nil {
				return "", fmt.Errorf("s11dispose: publish %s: %w", bus.TypeRunKickedBack, err)
			}
		}
		return "kicked-back", nil
	}

	state := "skipped"
	if !skipsManualQueue(rc.Project, v) && rc.Adapters.ManualQueue != nil {
		if _, err := rc.Adapters.ManualQueue.Enqueue(ctx, v); err != nil && !isNotQueueable(err) {
			return "", fmt.Errorf("s11dispose: enqueue for manual QA: %w", err)
		} else if err == nil {
			state = "enqueued"
		}
	}
	if err := s.moveItem(ctx, rc, common.WorkStateDone, string(v.Overall)); err != nil {
		return "", err
	}
	return state, nil
}

// moveItem moves the work-queue item of the run. An item that already sits in
// the target state, as after a retried stage, is left alone.
func (s *Stage) moveItem(ctx context.Context, rc *pipeline.RunContext, to common.WorkState, reason string) error {
	if rc.Queue == nil {
		return nil
	}
	item, err := rc.Queue.Get(ctx, rc.Run.ProjectID, rc.Run.ID)
	if err != nil {
		return fmt.Errorf("s11dispose: read work item: %w", err)
	}
	if item.State == to {
		return nil
	}
	if _, err := rc.Queue.Transition(ctx, rc.Run.ProjectID, rc.Run.ID, to, workqueue.WithReason(reason), workqueue.WithStage(common.StageS11)); err != nil {
		return fmt.Errorf("s11dispose: move work item to %s: %w", to, err)
	}
	return nil
}

func isNotQueueable(err error) bool {
	return errors.Is(err, ports.ErrNotQueueable)
}

// skipsManualQueue applies manualQueue.skipWhen. pass_and_no_risk keeps a PASS
// whose criteria are all clear out of the queue; a RISK verdict, or a PASS that
// still carries a RISK criterion, always enters.
func skipsManualQueue(p *common.ProjectConfig, v common.Verdict) bool {
	if p == nil || p.ManualQueue == nil || p.ManualQueue.SkipWhen != SkipWhenPassAndNoRisk {
		return false
	}
	if v.Overall != common.OverallPass {
		return false
	}
	for _, r := range v.PerAC {
		if r.Status == common.AcStatusRisk {
			return false
		}
	}
	return true
}

type ledgerSummary struct {
	RunID         string           `json:"runId"`
	ProjectID     string           `json:"projectId"`
	TicketRef     string           `json:"ticketRef"`
	Pass          int              `json:"pass"`
	Overall       common.Overall   `json:"overall"`
	CostUsdMicros int64            `json:"costUsdMicros"`
	ByStage       map[string]int64 `json:"byStage,omitempty"`
}

// finalizeBundle writes ledger.json (the finished spend of the run) and then
// bundle.json, the index of every file. Both are skipped without a bundle
// writer. Problems come back as warnings: the verdict is already final.
func (s *Stage) finalizeBundle(ctx context.Context, rc *pipeline.RunContext, run common.Run, v common.Verdict) []string {
	bw := rc.Adapters.BundleWriter
	if bw == nil {
		return nil
	}
	sum := ledgerSummary{
		RunID: run.ID, ProjectID: run.ProjectID, TicketRef: run.TicketRef, Pass: v.Pass, Overall: v.Overall,
		CostUsdMicros: v.CostUsdMicros, ByStage: map[string]int64{},
	}
	var s08 common.AuthoringResult
	if rc.DecodeOutput(common.StageS08, &s08) == nil && s08.CostUsdMicros > 0 {
		sum.ByStage[string(common.StageS08)] = s08.CostUsdMicros
	}
	var s09 common.ExecutionResult
	if rc.DecodeOutput(common.StageS09, &s09) == nil && s09.CostUsdMicros > 0 {
		sum.ByStage[string(common.StageS09)] = s09.CostUsdMicros
	}
	put := func(name string, doc any) error {
		raw, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return err
		}
		_, err = bw.PutFile(ctx, run.ID, name, strings.NewReader(string(raw)+"\n"))
		return err
	}
	if err := put(LedgerFile, sum); err != nil {
		return []string{"ledger.json not written: " + err.Error()}
	}
	idx, err := bw.Index(ctx, run.ID)
	if err != nil {
		return []string{"bundle index not read: " + err.Error()}
	}
	idx.RunID, idx.TicketRef, idx.Pass, idx.Overall = run.ID, run.TicketRef, v.Pass, v.Overall
	now := common.Now()
	idx.CreatedAt = &now
	if err := put(BundleFile, idx); err != nil {
		return []string{"bundle.json not written: " + err.Error()}
	}
	return nil
}

// Register builds the stage and puts it in the default registry, replacing the
// S11 stub. The worker's composition root calls it once its Store exists.
func Register(deps Deps) error {
	s, err := New(deps)
	if err != nil {
		return err
	}
	pipeline.Register(s)
	return nil
}
