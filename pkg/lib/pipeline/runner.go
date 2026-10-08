package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel/attribute"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
	qalog "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/retry"
)

const (
	// DefaultStageTimeout bounds one stage unless Config says otherwise.
	DefaultStageTimeout = 20 * time.Minute
	// LongStageTimeout bounds the authoring (S08) and execution (S09) stages.
	LongStageTimeout = 60 * time.Minute
	// DefaultMemoryBudgetTokens is the MEMORY view budget of a run.
	DefaultMemoryBudgetTokens = 6000

	maxErrorChars = 500
)

// Reasons the runner writes into the document of a stage that did not end ok.
const (
	ReasonSchemaInvalid = "schema_invalid"
	ReasonStageError    = "stage_error"
	ReasonTimeout       = "timeout"
	ReasonBudget        = "budget"
	ReasonNotRegistered = "stage_not_registered"
	ReasonInvalidStatus = "invalid_status"
)

// OverallCancelled is the overall of a run.finished event for a cancelled run.
// common.Overall has no such value because a cancelled run has no verdict.
const OverallCancelled = "cancelled"

// Config tunes a Runner.
type Config struct {
	// Concurrency is how many runs execute at once (QA_WORKER_CONCURRENCY).
	Concurrency int
	// StageTimeout is the default per-stage timeout.
	StageTimeout time.Duration
	// StageTimeouts overrides it per stage (pipeline.stageTimeouts).
	StageTimeouts map[common.StageID]time.Duration
	// MemoryBudgetTokens is the token budget of the MEMORY view when the project
	// sets memory.injectTokens to nothing. Zero means DefaultMemoryBudgetTokens.
	MemoryBudgetTokens int
}

func (c Config) timeout(id common.StageID) time.Duration {
	if d := c.StageTimeouts[id]; d > 0 {
		return d
	}
	if c.StageTimeout > 0 {
		return c.StageTimeout
	}
	if id == common.StageS08 || id == common.StageS09 {
		return LongStageTimeout
	}
	return DefaultStageTimeout
}

// Options builds a Runner.
type Options struct {
	// Deps is every port of the process. Config, Memory and Budget are used by
	// the runner and may be nil.
	Deps ports.Deps
	// Store reads and writes runs and stage rows.
	Store Store
	// Queue moves the qa_work_queue item of a run.
	Queue *workqueue.Queue
	// Events publishes stage.completed, run.awaiting, run.finished and run.kicked_back.
	Events bus.Publisher
	// Registry holds the stages. Nil means Default.
	Registry *Registry
	// Config tunes timeouts and concurrency.
	Config Config
	// Clock stamps rows. Nil means the wall clock.
	Clock clock.Clock
	// Logger is the process logger. The zero value logs nothing.
	Logger zerolog.Logger
}

// Runner executes runs. It is safe for concurrent use.
type Runner struct {
	deps     ports.Deps
	store    Store
	queue    *workqueue.Queue
	events   bus.Publisher
	registry *Registry
	cfg      Config
	clock    clock.Clock
	logger   zerolog.Logger
	limiter  *Limiter
	projects sync.Map // run id -> project id, for run.resumed events that omit it
}

// NewRunner validates opts and returns a Runner.
func NewRunner(opts Options) (*Runner, error) {
	switch {
	case opts.Store == nil:
		return nil, errors.New("pipeline: Store is required")
	case opts.Queue == nil:
		return nil, errors.New("pipeline: Queue is required")
	case opts.Events == nil:
		return nil, errors.New("pipeline: Events is required")
	}
	reg := opts.Registry
	if reg == nil {
		reg = Default
	}
	clk := opts.Clock
	if clk == nil {
		clk = clock.Real{}
	}
	return &Runner{
		deps: opts.Deps, store: opts.Store, queue: opts.Queue, events: opts.Events, registry: reg,
		cfg: opts.Config, clock: clk, logger: opts.Logger, limiter: NewLimiter(opts.Config.Concurrency),
	}, nil
}

// Handle processes a run.started event: it runs the stages of the run until the
// run finishes, parks or stops. It returns an error only when the run could not
// be driven (database or bus trouble, shutdown); a run that fails, is kicked
// back or is cancelled is a normal outcome and returns nil. Calling Handle
// again for a run that finished does nothing, and for a run that stopped half
// way continues after its last completed stage.
func (r *Runner) Handle(ctx context.Context, ev RunStarted) error {
	return r.drive(ctx, job{
		projectID: ev.ProjectID, runID: ev.RunID,
		sel: Selection{Phase: ev.Phase, Stages: ev.Stages, From: ev.FromStage},
	})
}

// Resume processes a run.resumed event: the run continues from the stage it was
// parked at. Stages that already have an ok row are not run again.
func (r *Runner) Resume(ctx context.Context, ev RunResumed) error {
	project := ev.ProjectID
	if project == "" {
		if v, ok := r.projects.Load(ev.RunID); ok {
			project = v.(string)
		}
	}
	if project == "" {
		return fmt.Errorf("pipeline: run.resumed for run %s carries no projectId and the run is not known to this worker", ev.RunID)
	}
	return r.drive(ctx, job{projectID: project, runID: ev.RunID, resume: true, resumeFrom: ev.FromStage})
}

type job struct {
	projectID, runID string
	sel              Selection
	resume           bool
	resumeFrom       common.StageID
}

type outcome struct {
	overall string
	status  common.RunStatus
	state   common.WorkState
	reason  string
}

func (r *Runner) drive(ctx context.Context, j job) error {
	release, err := r.limiter.Acquire(ctx, j.projectID)
	if err != nil {
		return err
	}
	defer release()
	r.projects.Store(j.runID, j.projectID)

	ctx = qalog.WithReq(ctx, "", "", j.projectID, j.runID, "")
	run, err := r.store.LoadRun(ctx, j.projectID, j.runID)
	if err != nil {
		return err
	}
	logger := r.logger.With().Str("run_id", run.ID).Str("project_id", run.ProjectID).Logger()

	item, err := r.queue.Ensure(ctx, run.ProjectID, run.ID, run.TicketRef, string(j.sel.Phase))
	if err != nil {
		return err
	}
	if workqueue.Final(item.State) {
		logger.Info().Str("state", string(item.State)).Msg("run already finished, event ignored")
		return nil
	}
	if item.State != common.WorkStateRunning {
		if _, err := r.queue.Transition(ctx, run.ProjectID, run.ID, common.WorkStateRunning); err != nil {
			return err
		}
	}
	if run.Status == common.RunStatusCancelled {
		return r.finish(ctx, &run, logger, outcome{overall: OverallCancelled, status: common.RunStatusCancelled, state: common.WorkStateDone, reason: "cancelled"})
	}
	if run.Status != common.RunStatusRunning {
		if err := r.store.UpdateRun(ctx, run.ProjectID, run.ID, RunUpdate{Status: common.RunStatusRunning}); err != nil {
			return err
		}
		run.Status = common.RunStatusRunning
	}

	sel := j.sel
	if sel.Phase == "" {
		sel.Phase = run.Phase
	}
	if sel.From == "" {
		sel.From = run.FromStage
	}
	if j.resume && j.resumeFrom != "" {
		sel.From = j.resumeFrom
	}
	stages, err := Plan(sel)
	if err != nil {
		return r.finish(ctx, &run, logger, outcome{overall: string(common.OverallFail), status: common.RunStatusFailed, state: common.WorkStateFailed, reason: err.Error()})
	}

	rc, err := r.buildContext(ctx, &run, logger)
	if err != nil {
		return err
	}
	out, parked, err := r.runStages(ctx, rc, stages, j)
	if err != nil || parked {
		return err
	}
	return r.finish(ctx, &run, logger, out)
}

func (r *Runner) buildContext(ctx context.Context, run *common.Run, logger zerolog.Logger) (*RunContext, error) {
	rc := &RunContext{
		Run: run, Adapters: r.deps, Ledger: r.deps.LedgerSink, Events: r.events, Queue: r.queue, Logger: logger,
		Project: &common.ProjectConfig{}, results: map[common.StageID]common.StageResult{}, prevResults: map[common.StageID]common.StageResult{},
	}
	var err error
	if rc.Ticket, err = r.store.LoadTicket(ctx, run.ProjectID, run.TicketRef); err != nil {
		return nil, err
	}
	if r.deps.Config != nil {
		cfg, _, err := r.deps.Config.Effective(ctx, run.ProjectID)
		switch {
		case errors.Is(err, ports.ErrNotFound):
			logger.Warn().Msg("project has no configuration, using defaults")
		case err != nil:
			return nil, fmt.Errorf("pipeline: project config: %w", err)
		default:
			rc.Project = &cfg
		}
	}
	if r.deps.Memory != nil {
		budget := r.cfg.MemoryBudgetTokens
		if m := rc.Project.Memory; m != nil && m.InjectTokens > 0 {
			budget = m.InjectTokens
		}
		if budget <= 0 {
			budget = DefaultMemoryBudgetTokens
		}
		if rc.Memory, err = r.deps.Memory.View(ctx, run.ProjectID, nil, budget); err != nil {
			return nil, fmt.Errorf("pipeline: memory view: %w", err)
		}
	}
	rows, err := r.store.StageResults(ctx, run.ProjectID, run.ID)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		rc.results[row.Stage] = row
	}
	if run.PreviousRunID != "" {
		prev, err := r.store.LoadRun(ctx, run.ProjectID, run.PreviousRunID)
		switch {
		case err == nil:
			rc.Prev = &prev
		case errors.Is(err, ErrRunNotFound):
			logger.Warn().Str("previous_run_id", run.PreviousRunID).Msg("previous pass not found")
		default:
			return nil, err
		}
		if rc.Prev != nil {
			prevRows, err := r.store.StageResults(ctx, run.ProjectID, run.PreviousRunID)
			if err != nil {
				return nil, err
			}
			for _, row := range prevRows {
				rc.prevResults[row.Stage] = row
			}
		}
	}
	return rc, nil
}

// stageDone reports whether a stored row means the stage needs no new run. An
// ok row does; so does a skipped one unless the skip was a budget stop.
func stageDone(row common.StageResult) bool {
	switch row.Status {
	case common.StageStatusOk:
		return true
	case common.StageStatusSkipped:
		var doc struct {
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal(row.Output, &doc)
		return doc.Reason != ReasonBudget
	default:
		return false
	}
}

// reentryModes are the modes in which a person asks for a stage to be done
// again, so run.resumed re-runs its fromStage even when it has an ok row.
var reentryModes = map[common.RunMode]bool{
	common.RunModeRetest: true, common.RunModeTestFix: true, common.RunModeReplan: true, common.RunModeStepsRework: true,
}

func (r *Runner) runStages(ctx context.Context, rc *RunContext, stages []common.StageID, j job) (out outcome, parked bool, err error) {
	run := rc.Run
	total := sumCost(rc.results)
	for _, id := range stages {
		if err := ctx.Err(); err != nil {
			return outcome{}, false, err
		}
		cur, err := r.store.LoadRun(ctx, run.ProjectID, run.ID)
		if err != nil {
			return outcome{}, false, err
		}
		if cur.Status == common.RunStatusCancelled {
			rc.Logger.Info().Str("stage", string(id)).Msg("run cancelled, stopping before stage")
			return outcome{overall: OverallCancelled, status: common.RunStatusCancelled, state: common.WorkStateDone, reason: "cancelled"}, false, nil
		}

		rerun := j.resume && id == j.resumeFrom && reentryModes[run.Mode]
		if row, ok := rc.results[id]; ok && stageDone(row) && !rerun {
			continue
		}

		stage, err := r.registry.Get(id)
		if err != nil {
			res := r.record(rc, id, r.clock.Now(), StageOutput{Status: common.StageStatusFail, Reason: ReasonNotRegistered})
			return outcome{overall: string(common.OverallFail), status: common.RunStatusFailed, state: common.WorkStateFailed, reason: ReasonNotRegistered}, false, r.persist(ctx, rc, res, &total)
		}

		if r.deps.Budget != nil {
			berr := r.deps.Budget.Check(ctx, run.ID)
			switch {
			case errors.Is(berr, ports.ErrBudgetExceeded):
				otel.Counter("forgeqa_budget_stops_total").Add(ctx, 1, otel.Labels{"project_id": run.ProjectID})
				res := r.record(rc, id, r.clock.Now(), StageOutput{Status: common.StageStatusSkipped, Reason: ReasonBudget})
				if err := r.persist(ctx, rc, res, &total); err != nil {
					return outcome{}, false, err
				}
				return outcome{overall: string(common.OverallRisk), status: common.RunStatusRisk, state: common.WorkStateDone, reason: ReasonBudget}, false, nil
			case berr != nil:
				return outcome{}, false, fmt.Errorf("pipeline: budget check: %w", berr)
			}
		}

		if _, err := r.queue.Touch(ctx, run.ProjectID, run.ID, workqueue.WithStage(id)); err != nil {
			return outcome{}, false, err
		}
		res, awaiting := r.execute(ctx, rc, stage, id)
		if err := r.persist(ctx, rc, res, &total); err != nil {
			return outcome{}, false, err
		}

		switch {
		case awaiting != nil:
			if err := r.park(ctx, rc, id, *awaiting); err != nil {
				return outcome{}, false, err
			}
			return outcome{}, true, nil
		case res.Status == common.StageStatusFail:
			return outcome{overall: string(common.OverallFail), status: common.RunStatusFailed, state: common.WorkStateFailed, reason: reasonOf(res)}, false, nil
		case res.Status == common.StageStatusKickedBack:
			return outcome{overall: string(common.OverallKickedBack), status: common.RunStatusKickedBack, state: common.WorkStateWaitingAuthor, reason: reasonOf(res)}, false, nil
		}
	}
	return r.completed(rc), false, nil
}

// completed is the outcome of a run whose stages all ended ok or skipped. The
// overall comes from the S10 verdict when the run has one; S11 owns the
// disposition, so without a verdict the runner reports risk.
func (r *Runner) completed(rc *RunContext) outcome {
	overall := common.OverallRisk
	if raw, ok := rc.Output(common.StageS10); ok {
		var doc struct {
			Overall common.Overall `json:"overall"`
		}
		if json.Unmarshal(raw, &doc) == nil && doc.Overall.Valid() && doc.Overall != common.OverallRunning {
			overall = doc.Overall
		}
	}
	status := common.RunStatus(overall)
	if !status.Valid() {
		status = common.RunStatusRisk
	}
	return outcome{overall: string(overall), status: status, state: common.WorkStateDone}
}

func reasonOf(res common.StageResult) string {
	var doc struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(res.Output, &doc)
	return doc.Reason
}

func sumCost(rows map[common.StageID]common.StageResult) int64 {
	var n int64
	for _, row := range rows {
		n += row.CostUsdMicros
	}
	return n
}

// execute runs one stage under its span and timeout and turns what it returned
// into the row to store. A stage that parks the run also returns its ErrAwaiting.
func (r *Runner) execute(ctx context.Context, rc *RunContext, stage Stage, id common.StageID) (common.StageResult, *ErrAwaiting) {
	started := r.clock.Now()
	spanCtx, span := otel.StartSpan(otel.WithBudget(ctx), "pipeline", "pipeline.stage", attribute.String("stage", string(id)))
	defer span.End()
	spanCtx = qalog.WithReq(spanCtx, "", "", rc.Run.ProjectID, rc.Run.ID, string(id))

	// The stage runs to its end even when the worker is asked to stop: only the
	// timeout cuts it short. The runner stops before the next stage instead.
	stageCtx, cancel := context.WithTimeout(context.WithoutCancel(spanCtx), r.cfg.timeout(id))
	defer cancel()

	out, err := safeRun(stageCtx, stage, rc)
	var awaiting *ErrAwaiting
	switch {
	case err == nil:
		if out.Status == common.StageStatusAwaiting {
			out = StageOutput{Status: common.StageStatusFail, Reason: ReasonInvalidStatus, CostUSDMicros: out.CostUSDMicros}
		}
	case isAwaiting(err):
		a, _ := asAwaiting(err)
		awaiting = &a
		out = StageOutput{Status: common.StageStatusAwaiting, Output: map[string]any{
			"reason": a.Reason, "approvalId": a.ApprovalID, "clarificationId": a.ClarificationID,
		}, CostUSDMicros: out.CostUSDMicros}
	case errors.Is(err, context.DeadlineExceeded) && stageCtx.Err() != nil:
		out = StageOutput{Status: common.StageStatusFail, Reason: ReasonTimeout, CostUSDMicros: out.CostUSDMicros}
		otel.RecordFailure(span, err, ReasonTimeout)
	default:
		out = StageOutput{Status: common.StageStatusFail, Reason: ReasonStageError, CostUSDMicros: out.CostUSDMicros,
			Output: map[string]any{"reason": ReasonStageError, "error": truncate(redact.String(err.Error()))}}
		otel.RecordFailure(span, err, ReasonStageError)
	}
	res := r.record(rc, id, started, out)
	if res.Status != common.StageStatusOk {
		span.SetAttributes(attribute.String("overall", string(res.Status)))
	}
	return res, awaiting
}

func isAwaiting(err error) bool {
	_, ok := asAwaiting(err)
	return ok
}

func safeRun(ctx context.Context, stage Stage, rc *RunContext) (out StageOutput, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("stage %s panicked: %v", stage.ID(), p)
		}
	}()
	return stage.Run(ctx, rc)
}

// record builds the row of a stage from what it returned: it fills in the
// status, checks the output of an ok stage against schemas/stage-<id>.json
// (a violation makes the stage fail with reason schema_invalid) and stamps the
// times.
func (r *Runner) record(rc *RunContext, id common.StageID, started time.Time, out StageOutput) common.StageResult {
	status := out.Status
	if status == "" {
		status = common.StageStatusOk
	}
	doc, err := marshalOutput(out.Output, out.Reason)
	switch {
	case !status.Valid():
		status, doc = common.StageStatusFail, reasonDoc(ReasonInvalidStatus, string(out.Status))
	case err != nil:
		status, doc = common.StageStatusFail, reasonDoc(ReasonStageError, err.Error())
	case status == common.StageStatusOk:
		if verr := jsonschema.Validate("stage-"+string(id), doc); verr != nil {
			status, doc = common.StageStatusFail, schemaFailureDoc(verr)
		}
	}
	ended := r.clock.Now()
	res := common.StageResult{
		RunID: rc.Run.ID, Stage: id, Status: status, Output: doc, CostUsdMicros: max(out.CostUSDMicros, 0),
		StartedAt: ptrTime(common.NewTimestamp(started)), EndedAt: ptrTime(common.NewTimestamp(ended)),
	}
	otel.Histogram("forgeqa_stage_duration_ms").Record(context.Background(), float64(ended.Sub(started).Milliseconds()),
		otel.Labels{"stage": string(id), "status": string(status)})
	return res
}

func marshalOutput(v any, reason string) (json.RawMessage, error) {
	switch x := v.(type) {
	case nil:
		if reason != "" {
			return reasonDoc(reason, ""), nil
		}
		return json.RawMessage(`{}`), nil
	case json.RawMessage:
		if !json.Valid(x) {
			return nil, errors.New("stage output is not valid JSON")
		}
		return x, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("stage output cannot be encoded: %w", err)
	}
	return raw, nil
}

func reasonDoc(reason, detail string) json.RawMessage {
	doc := map[string]any{"reason": reason}
	if detail != "" {
		doc["detail"] = truncate(redact.String(detail))
	}
	raw, _ := json.Marshal(doc)
	return raw
}

func schemaFailureDoc(err error) json.RawMessage {
	doc := map[string]any{"reason": ReasonSchemaInvalid}
	var ve *jsonschema.ValidationError
	if errors.As(err, &ve) {
		doc["schema"] = ve.Schema
		doc["violations"] = ve.Violations
	} else {
		doc["detail"] = truncate(err.Error())
	}
	raw, _ := json.Marshal(doc)
	return raw
}

func truncate(s string) string {
	if len(s) > maxErrorChars {
		return s[:maxErrorChars]
	}
	return s
}

// persist writes the row, keeps the run's cost current and publishes
// stage.completed. The event is best effort: the row is the record.
func (r *Runner) persist(ctx context.Context, rc *RunContext, res common.StageResult, total *int64) error {
	if err := r.store.SaveStageResult(ctx, rc.Run.ProjectID, res); err != nil {
		return err
	}
	if prev, ok := rc.results[res.Stage]; ok {
		*total -= prev.CostUsdMicros
	}
	*total += res.CostUsdMicros
	rc.results[res.Stage] = res
	if err := r.store.UpdateRun(ctx, rc.Run.ProjectID, rc.Run.ID, RunUpdate{CostUSDMicros: total}); err != nil {
		return err
	}
	rc.Run.CostUsdMicros = *total
	r.publish(ctx, rc.Logger, bus.TypeStageCompleted, map[string]any{
		"runId": rc.Run.ID, "projectId": rc.Run.ProjectID, "stage": string(res.Stage),
		"status": string(res.Status), "costUsdMicros": res.CostUsdMicros,
	})
	return nil
}

// park records that the run waits for a person: run status awaiting, work item
// awaiting_*, and a run.awaiting event.
func (r *Runner) park(ctx context.Context, rc *RunContext, id common.StageID, a ErrAwaiting) error {
	run := rc.Run
	if err := r.store.UpdateRun(ctx, run.ProjectID, run.ID, RunUpdate{Status: common.RunStatusAwaiting}); err != nil {
		return err
	}
	if _, err := r.queue.Transition(ctx, run.ProjectID, run.ID, workqueue.AwaitingState(a.Reason),
		workqueue.WithStage(id), workqueue.WithReason(a.Reason)); err != nil {
		return err
	}
	data := map[string]any{"runId": run.ID, "projectId": run.ProjectID, "reason": a.Reason, "stage": string(id)}
	if a.ApprovalID != "" {
		data["approvalId"] = a.ApprovalID
	}
	if a.ClarificationID != "" {
		data["clarificationId"] = a.ClarificationID
	}
	r.publish(ctx, rc.Logger, bus.TypeRunAwaiting, data)
	rc.Logger.Info().Str("stage", string(id)).Str("reason", a.Reason).Msg("run awaiting")
	return nil
}

// finish ends the run: final run status and cost, final work-queue state, the
// ticket lock released and run.finished published once. The work-queue move is
// the guard: an item that is already final is not moved again, and a redelivered
// event for a finished run never reaches this function.
func (r *Runner) finish(ctx context.Context, run *common.Run, logger zerolog.Logger, out outcome) error {
	// A finished run is written even when the worker is shutting down.
	ctx = context.WithoutCancel(ctx)
	now := r.clock.Now().UTC()
	if err := r.store.UpdateRun(ctx, run.ProjectID, run.ID, RunUpdate{Status: out.status, EndedAt: &now}); err != nil {
		return err
	}
	item, err := r.queue.Get(ctx, run.ProjectID, run.ID)
	if err != nil {
		return err
	}
	if !workqueue.Final(item.State) {
		if _, err := r.queue.Transition(ctx, run.ProjectID, run.ID, out.state, workqueue.WithReason(out.reason)); err != nil {
			return err
		}
	}
	if err := r.store.ReleaseLock(ctx, run.ProjectID, run.TicketRef); err != nil {
		return err
	}
	data := map[string]any{
		"runId": run.ID, "overall": out.overall, "projectId": run.ProjectID, "ticketRef": run.TicketRef, "pass": run.Pass,
	}
	if run.Ref != nil && run.Ref.PRURL != "" {
		data["prRef"] = run.Ref.PRURL
	}
	r.publish(ctx, logger, bus.TypeRunFinished, data)
	otel.Counter("forgeqa_runs_finished_total").Add(ctx, 1, otel.Labels{
		"project_id": run.ProjectID, "mode": string(run.Mode), "overall": out.overall,
	})
	logger.Info().Str("overall", out.overall).Str("state", string(out.state)).Str("reason", out.reason).Msg("run finished")
	return nil
}

var publishRetry = retry.Config{MaxAttempts: 3, BaseDelay: 100 * time.Millisecond, MaxDelay: time.Second}

func (r *Runner) publish(ctx context.Context, logger zerolog.Logger, eventType string, data map[string]any) {
	cfg := publishRetry
	cfg.Clock = r.clock
	cfg.RetryIf = func(err error) bool {
		return !errors.Is(err, bus.ErrUnknownType) && !errors.Is(err, bus.ErrForbiddenKey) &&
			!errors.Is(err, bus.ErrMissingKey) && !errors.Is(err, bus.ErrMissingSubject)
	}
	err := retry.Do(context.WithoutCancel(ctx), cfg, func(ctx context.Context) error {
		return r.events.Publish(ctx, bus.Event{Type: eventType, Data: data})
	})
	if err != nil {
		logger.Error().Err(err).Str("event_type", eventType).Msg("event not published")
	}
}
