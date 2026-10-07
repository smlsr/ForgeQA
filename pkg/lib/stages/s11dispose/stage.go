package s11dispose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/render"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

const (
	// ReportFile is the bundle file that holds the stage output and the write plan.
	ReportFile = "11-report.json"
	// BundleIndexFile is the bundle index S11 writes last.
	BundleIndexFile = "bundle.json"

	// SkipWhenPassAndNoRisk is the manualQueue.skipWhen value that keeps a
	// clean pass out of the manual queue.
	SkipWhenPassAndNoRisk = "pass_and_no_risk"

	// DefaultSLAHours is the manual-queue SLA when manualQueue.slaHours is unset.
	DefaultSLAHours = 24

	queueEnqueued = "enqueued"
	queueKicked   = "kicked-back"
	queueSkipped  = "skipped"
)

// ErrNoVerdict is returned when the run has no S10 verdict to dispose.
var ErrNoVerdict = errors.New("s11dispose: no S10 verdict for the run")

// Config wires the stage. Renders is required; every other field is optional
// and the matching step is skipped when it is nil.
type Config struct {
	// Renders stores the rendered outputs.
	Renders RenderStore
	// Engine renders the outputs. Nil builds one from ConsoleURL.
	Engine *render.Engine
	// ConsoleURL is the base URL of the console, for deep links.
	ConsoleURL string
	// Assets registers authored tests in the library.
	Assets AssetRegistrar
	// Content reads authored test files. Nil reads them from the source host
	// port at the run's branch, else its commit.
	Content ContentSource
	// Inventory links authored tests to their criteria.
	Inventory Inventory
	// History supplies earlier passes for the history table.
	History History
	// Learner is told about the finished run.
	Learner Learner
	// Clock stamps the SLA and the ledger entry. Nil means the wall clock.
	Clock clock.Clock
}

// Stage is S11.
type Stage struct {
	cfg    Config
	engine *render.Engine
	clock  clock.Clock
}

var _ pipeline.Stage = (*Stage)(nil)

// New validates cfg and returns the stage.
func New(cfg Config) (*Stage, error) {
	if cfg.Renders == nil {
		return nil, fmt.Errorf("%w: s11dispose.Config.Renders is required", ports.ErrInvalid)
	}
	engine := cfg.Engine
	if engine == nil {
		var err error
		if engine, err = render.New(render.Options{ConsoleURL: cfg.ConsoleURL}); err != nil {
			return nil, err
		}
	}
	clk := cfg.Clock
	if clk == nil {
		clk = clock.Real{}
	}
	return &Stage{cfg: cfg, engine: engine, clock: clk}, nil
}

// ID implements pipeline.Stage.
func (*Stage) ID() common.StageID { return common.StageS11 }

// Report is the S11 output and the content of 11-report.json. The embedded
// ReportResult is what schemas/stage-S11.json describes; the rest is the
// write plan and what the stage did besides.
type Report struct {
	common.ReportResult
	// Overall is the verdict outcome the stage disposed.
	Overall common.Overall `json:"overall"`
	// QueueID is the manual-queue item, when the run entered the queue.
	QueueID string `json:"queueId,omitempty"`
	// WritePlan is what qa-poller performs on run.finished.
	WritePlan WritePlan `json:"writePlan"`
	// Assets lists the authored tests registered as library candidates.
	Assets []AssetResult `json:"assets,omitempty"`
	// AssetErrors lists tests that could not be registered and why.
	AssetErrors []string `json:"assetErrors,omitempty"`
}

// Run implements pipeline.Stage.
func (s *Stage) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	started := s.clock.Now()
	run := *rc.Run
	verdict, err := loadVerdict(rc)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	ticketless := isTicketless(rc)

	input, err := s.renderInput(ctx, rc, run, verdict, ticketless, started)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	texts, renderIDs, err := s.renderAll(ctx, run, input)
	if err != nil {
		return pipeline.StageOutput{}, err
	}

	queueState, queueID, err := s.dispose(ctx, rc, verdict)
	if err != nil {
		return pipeline.StageOutput{}, err
	}

	pin := planInput{
		run: run, project: rc.Project, verdict: verdict, ticketless: ticketless, consoleURL: s.cfg.ConsoleURL,
		renderIDs: renderIDs, check: texts[render.KindCheckSummary], slack: texts[render.KindSlack],
		scores: scoresOf(rc), enqueued: queueState == queueEnqueued,
	}
	plan, err := buildPlan(pin)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	report := Report{Overall: verdict.Overall, QueueID: queueID, WritePlan: plan}
	report.RenderIDs = []string{renderIDs[render.KindJiraComment], renderIDs[render.KindPRComment], renderIDs[render.KindVerdictJSON]}
	report.QueueState = queueState
	if ticketless {
		report.WouldWrite = wouldWriteEntries(pin, run)
	} else if plan.Tracker != nil {
		report.Labels = []string{plan.Tracker.Labels.Set}
		report.Transitions = []string{plan.Tracker.Transition}
	}

	report.Assets, report.AssetErrors = s.registerAssets(ctx, rc, run)

	if err := s.writeBundle(ctx, rc, run, report); err != nil {
		return pipeline.StageOutput{}, err
	}
	s.finalizeLedger(ctx, rc, run, started)
	s.tellLearner(ctx, rc, run, verdict)
	if err := s.announce(ctx, rc, run, verdict, queueState, queueID); err != nil {
		return pipeline.StageOutput{}, err
	}
	return pipeline.StageOutput{Output: report}, nil
}

func loadVerdict(rc *pipeline.RunContext) (common.Verdict, error) {
	var v common.Verdict
	if err := rc.DecodeOutput(common.StageS10, &v); err != nil {
		return common.Verdict{}, fmt.Errorf("%w: %v", ErrNoVerdict, err)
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
	if !v.Overall.Valid() {
		return common.Verdict{}, fmt.Errorf("s11dispose: verdict overall %q is not valid", v.Overall)
	}
	return v, nil
}

var trackerKey = regexp.MustCompile(`^[A-Z][A-Z0-9_]+-\d+$`)

// isTicketless reports whether the run has no tracker ticket: the stored
// ticket carries no key, or, with no stored ticket, the reference is not
// shaped like a tracker key.
func isTicketless(rc *pipeline.RunContext) bool {
	if rc.Ticket != nil {
		return rc.Ticket.Key == ""
	}
	return !trackerKey.MatchString(rc.Run.TicketRef)
}

func (s *Stage) renderInput(ctx context.Context, rc *pipeline.RunContext, run common.Run, v common.Verdict, ticketless bool, now time.Time) (render.Input, error) {
	in := render.Input{
		Bundle:     common.RunBundle{Index: common.Bundle{RunID: v.RunID, TicketRef: v.TicketRef, Pass: v.Pass, Overall: v.Overall}, Ticket: rc.Ticket, Verdict: &v},
		Run:        &run,
		Ticketless: ticketless,
	}
	for _, id := range pipeline.Stages() {
		if id == common.StageS11 {
			continue
		}
		if raw, ok := rc.Output(id); ok {
			in.Bundle.Stages = append(in.Bundle.Stages, common.StageResult{RunID: run.ID, Stage: id, Status: common.StageStatusOk, Output: raw})
		}
	}
	if run.StartedAt != nil {
		in.Elapsed = now.Sub(run.StartedAt.Time)
	}
	if s.cfg.History != nil {
		passes, err := s.cfg.History.Passes(ctx, run.ProjectID, v.TicketRef, v.Pass)
		if err != nil {
			rc.Logger.Warn().Err(err).Msg("pass history unavailable, rendering without it")
		}
		in.History = passes
	}
	in.Clarifications = openClarifications(rc)
	return in, nil
}

func openClarifications(rc *pipeline.RunContext) []string {
	var plan common.PlanOutput
	if err := rc.DecodeOutput(common.StageS06, &plan); err != nil || plan.Clarification == nil {
		return nil
	}
	if plan.Clarification.Status != common.ClarificationStatusOpen {
		return nil
	}
	answered := map[int]bool{}
	for _, a := range plan.Clarification.Answers {
		answered[a.N] = true
	}
	var out []string
	for _, q := range plan.Clarification.Questions {
		if !answered[q.N] {
			out = append(out, strconv.Itoa(q.N)+". "+q.Text)
		}
	}
	return out
}

// renderAll renders every output and stores the three that qa_output_renders
// keeps. It returns the texts of all kinds and the row ids of the stored ones.
func (s *Stage) renderAll(ctx context.Context, run common.Run, in render.Input) (map[string]string, map[string]string, error) {
	texts := map[string]string{}
	for _, kind := range render.Kinds() {
		body, err := s.engine.RenderInput(ctx, in, kind)
		if err != nil {
			return nil, nil, fmt.Errorf("s11dispose: render %s: %w", kind, err)
		}
		texts[kind] = body
	}
	ids := map[string]string{}
	for _, kind := range []string{render.KindJiraComment, render.KindPRComment, render.KindVerdictJSON} {
		id, err := s.cfg.Renders.Put(ctx, run.ProjectID, run.ID, kind, texts[kind])
		if err != nil {
			return nil, nil, fmt.Errorf("s11dispose: store %s render: %w", kind, err)
		}
		ids[kind] = id
	}
	return texts, ids, nil
}

func scoresOf(rc *pipeline.RunContext) scoreSet {
	var doc common.ScoresOutput
	if err := rc.DecodeOutput(common.StageS04, &doc); err != nil {
		return scoreSet{}
	}
	if doc.Task.Kind == "" && doc.Testing.Kind == "" && doc.BlastRadius.Kind == "" {
		return scoreSet{}
	}
	return scoreSet{task: &doc.Task.Score, testing: &doc.Testing.Score, blast: &doc.BlastRadius.Score}
}

// dispose applies the exclusive disposition: FAIL and kicked_back never enter
// the manual queue; pass and risk do, unless skipWhen skips a clean pass.
func (s *Stage) dispose(ctx context.Context, rc *pipeline.RunContext, v common.Verdict) (state, queueID string, err error) {
	switch v.Overall {
	case common.OverallFail, common.OverallKickedBack:
		return queueKicked, "", nil
	case common.OverallPass, common.OverallRisk:
	default:
		return "", "", fmt.Errorf("s11dispose: overall %q has no disposition", v.Overall)
	}
	if skipsManualQueue(rc.Project, v) {
		return queueSkipped, "", nil
	}
	if rc.Adapters.ManualQueue == nil {
		return "", "", fmt.Errorf("%w: the manual queue port is not wired", ports.ErrInvalid)
	}
	id, err := rc.Adapters.ManualQueue.Enqueue(ctx, v)
	if err != nil {
		return "", "", fmt.Errorf("s11dispose: enqueue for manual QA: %w", err)
	}
	return queueEnqueued, id, nil
}

func skipsManualQueue(p *common.ProjectConfig, v common.Verdict) bool {
	if p == nil || p.ManualQueue == nil || p.ManualQueue.SkipWhen != SkipWhenPassAndNoRisk {
		return false
	}
	return v.Overall == common.OverallPass && !hasRisk(v)
}

func hasRisk(v common.Verdict) bool {
	for _, ac := range v.PerAC {
		if ac.Status == common.AcStatusRisk {
			return true
		}
	}
	return false
}

func (s *Stage) writeBundle(ctx context.Context, rc *pipeline.RunContext, run common.Run, report Report) error {
	w := rc.Adapters.BundleWriter
	if w == nil {
		return nil
	}
	raw, err := json.Marshal(report)
	if err != nil {
		return fmt.Errorf("s11dispose: encode report: %w", err)
	}
	if _, err := w.PutStage(ctx, run.ID, ReportFile, raw); err != nil {
		return fmt.Errorf("s11dispose: write %s: %w", ReportFile, err)
	}
	idx, err := w.Index(ctx, run.ID)
	if err != nil {
		return fmt.Errorf("s11dispose: index bundle: %w", err)
	}
	now := common.NewTimestamp(s.clock.Now())
	idx.TicketRef, idx.Pass, idx.Overall, idx.CreatedAt = run.TicketRef, run.Pass, report.Overall, &now
	raw, err = json.Marshal(idx)
	if err != nil {
		return fmt.Errorf("s11dispose: encode bundle index: %w", err)
	}
	if _, err := w.PutStage(ctx, run.ID, BundleIndexFile, raw); err != nil {
		return fmt.Errorf("s11dispose: write %s: %w", BundleIndexFile, err)
	}
	return nil
}

// finalizeLedger closes the run's ledger with the stage's own wall time and
// the ticket and pull request references, so the per-PR and per-ticket
// reports find the run.
func (s *Stage) finalizeLedger(ctx context.Context, rc *pipeline.RunContext, run common.Run, started time.Time) {
	if rc.Ledger == nil {
		return
	}
	entry := common.LedgerEntry{
		ProjectID: run.ProjectID, RunID: run.ID, Kind: "tool", Stage: common.StageS11, TicketRef: run.TicketRef,
		WallMs: s.clock.Now().Sub(started).Milliseconds(),
	}
	if run.Ref != nil {
		entry.PRRef = run.Ref.PRURL
	}
	if err := rc.Ledger.Append(ctx, entry); err != nil {
		rc.Logger.Error().Err(err).Msg("ledger summary not written")
	}
}

func (s *Stage) tellLearner(ctx context.Context, rc *pipeline.RunContext, run common.Run, v common.Verdict) {
	if s.cfg.Learner == nil {
		return
	}
	if err := s.cfg.Learner.RunFinished(ctx, run, v); err != nil {
		rc.Logger.Error().Err(err).Msg("learner hook failed")
	}
}

// announce is the last thing the stage does: it moves a kicked-back run's work
// item to its final state and publishes the disposition events. The runner
// then releases the ticket lock and publishes run.finished.
func (s *Stage) announce(ctx context.Context, rc *pipeline.RunContext, run common.Run, v common.Verdict, state, queueID string) error {
	switch state {
	case queueKicked:
		if err := s.kickBack(ctx, rc, run, v); err != nil {
			return err
		}
	case queueEnqueued:
		due := s.clock.Now().UTC().Add(time.Duration(slaHours(rc.Project)) * time.Hour)
		s.publish(ctx, rc, bus.TypeQueueEnqueued, map[string]any{
			"queueId": queueID, "runId": run.ID, "projectId": run.ProjectID, "overall": string(v.Overall),
			"slaDueAt": due.Format(time.RFC3339),
		})
	}
	return nil
}

func slaHours(p *common.ProjectConfig) int {
	if p != nil && p.ManualQueue != nil && p.ManualQueue.SLAHours > 0 {
		return p.ManualQueue.SLAHours
	}
	return DefaultSLAHours
}

func (s *Stage) kickBack(ctx context.Context, rc *pipeline.RunContext, run common.Run, v common.Verdict) error {
	reason := "verdict_" + string(v.Overall)
	if rc.Queue != nil {
		item, err := rc.Queue.Get(ctx, run.ProjectID, run.ID)
		if err != nil {
			return fmt.Errorf("s11dispose: read work item: %w", err)
		}
		if item.State != common.WorkStateKickedBack {
			if _, err := rc.Queue.Transition(ctx, run.ProjectID, run.ID, common.WorkStateKickedBack, workqueue.WithStage(common.StageS11), workqueue.WithReason(reason)); err != nil {
				return fmt.Errorf("s11dispose: kick back work item: %w", err)
			}
		}
	}
	s.publish(ctx, rc, bus.TypeRunKickedBack, map[string]any{
		"runId": run.ID, "projectId": run.ProjectID, "ticketRef": v.TicketRef, "reason": reason, "missing": notPassing(v),
	})
	otel.Counter("forgeqa_kicked_back_total").Add(ctx, 1, otel.Labels{"project_id": run.ProjectID, "reason": reason})
	return nil
}

// notPassing lists the criteria that did not pass, for the engineering notification.
func notPassing(v common.Verdict) []string {
	out := []string{}
	for _, ac := range v.PerAC {
		if ac.Status != common.AcStatusPass && ac.Status != common.AcStatusNa {
			out = append(out, ac.ACID)
		}
	}
	return out
}

func (s *Stage) publish(ctx context.Context, rc *pipeline.RunContext, eventType string, data map[string]any) {
	if rc.Events == nil {
		return
	}
	if err := rc.Events.Publish(ctx, bus.Event{Type: eventType, Data: data}); err != nil {
		rc.Logger.Error().Err(err).Str("event_type", eventType).Msg("event not published")
	}
}
