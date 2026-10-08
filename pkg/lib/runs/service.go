package runs

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	// DefaultLockTTL is how long a ticket lock holds when its run does not finish.
	DefaultLockTTL = 2 * time.Hour
	// DefaultBudgetUSDMicros is the run budget when neither the request nor the
	// project sets one: 25 USD.
	DefaultBudgetUSDMicros int64 = 25_000_000

	maxTicketRefLen = 200
	maxStages       = 32

	// ActionStarted, ActionCancelled and ActionResumed are the qa_audit actions.
	ActionStarted   = "run.started"
	ActionCancelled = "run.cancelled"
	ActionResumed   = "run.resumed"

	// OverallCancelled is the overall of run.finished for a cancelled run.
	OverallCancelled = "cancelled"
)

// Config is what New needs.
type Config struct {
	// DB is the database every query runs through.
	DB *db.DB
	// Bus publishes run.started, run.resumed and run.finished.
	Bus bus.Publisher
	// Tracker confirms a ticket that is not a local ticket. Nil means a ticket
	// must be a local ticket.
	Tracker ports.Tracker
	// Clock is the time source; nil is the wall clock.
	Clock clock.Clock
	// NewID makes run ids; nil makes ULIDs.
	NewID func() string
	// LockTTL is the lifetime of a ticket lock; zero is DefaultLockTTL.
	LockTTL time.Duration
	// DefaultBudgetUSDMicros is the budget of a run without one; zero is
	// DefaultBudgetUSDMicros.
	DefaultBudgetUSDMicros int64
}

// Service implements the run lifecycle.
type Service struct{ cfg Config }

// New returns a Service. DB and Bus are required.
func New(cfg Config) (*Service, error) {
	if cfg.DB == nil || cfg.Bus == nil {
		return nil, errors.New("runs: DB and Bus are required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.Real{}
	}
	if cfg.NewID == nil {
		cfg.NewID = ids.New
	}
	if cfg.LockTTL <= 0 {
		cfg.LockTTL = DefaultLockTTL
	}
	if cfg.DefaultBudgetUSDMicros <= 0 {
		cfg.DefaultBudgetUSDMicros = DefaultBudgetUSDMicros
	}
	return &Service{cfg: cfg}, nil
}

// prelude is what the read-only first transaction of a start learns.
type prelude struct {
	replay      *models.Run
	budget      int64
	needTracker bool
}

type projectSettings struct {
	Pipeline *struct {
		RequireAcceptedSteps bool `json:"requireAcceptedSteps"`
	} `json:"pipeline"`
	Budget *struct {
		PerRunUsd float64 `json:"perRunUsd"`
	} `json:"budget"`
}

// Start creates a queued run of req.TicketRef in projectID, takes the ticket
// lock, numbers the pass and publishes com.forgeqa.run.started. A start with an
// IdempotencyKey that was used before returns that run; the same key for a
// different request is ErrIdempotencyConflict. A held lock is *LockedError.
func (s *Service) Start(ctx context.Context, claims common.Claims, projectID string, req common.RunRequest) (common.Run, error) {
	if projectID == "" {
		return common.Run{}, ErrProjectRequired
	}
	req, err := normalize(req)
	if err != nil {
		return common.Run{}, err
	}
	ctx = log.WithReq(ctx, "", claims.TenantID, projectID, "", "")

	pre, err := s.prepare(ctx, claims, projectID, req)
	if err != nil {
		return common.Run{}, err
	}
	if pre.replay != nil {
		return toRun(*pre.replay), nil
	}
	if pre.needTracker {
		if err := s.checkTracker(ctx, req.TicketRef); err != nil {
			return common.Run{}, err
		}
	}

	budget := pre.budget
	if req.Options.BudgetUsdMicros > 0 {
		budget = req.Options.BudgetUsdMicros
	}
	run, err := s.insert(ctx, claims, projectID, req, budget)
	if err != nil {
		return common.Run{}, err
	}
	if err := s.publishStarted(ctx, run, req); err != nil {
		s.abort(ctx, claims, run)
		return common.Run{}, fmt.Errorf("runs: publish run.started: %w", err)
	}
	otel.Counter("forgeqa_runs_started_total").Add(ctx, 1, otel.Labels{"project_id": projectID, "mode": string(run.Mode)})
	return run, nil
}

// StartPhase starts phase A, B or C of a ticket: a run restricted to the stages
// of that phase. Phase C is refused with ErrStepsNotAccepted while the project
// requires accepted steps and the latest step set of the ticket is not accepted.
func (s *Service) StartPhase(ctx context.Context, claims common.Claims, projectID string, p PhaseRequest) (common.Run, error) {
	stages := PhaseStages(p.Phase)
	if stages == nil {
		return common.Run{}, invalid("phase must be A, B or C")
	}
	opts := p.Options
	opts.Stages = stages
	return s.Start(ctx, claims, projectID, common.RunRequest{
		TicketRef: p.TicketRef, Trigger: common.TriggerManual, Mode: common.RunModeFresh,
		FromStage: stages[0], Phase: p.Phase, Ref: p.Ref, Options: opts, IdempotencyKey: p.IdempotencyKey,
	})
}

func normalize(req common.RunRequest) (common.RunRequest, error) {
	req.TicketRef = strings.TrimSpace(req.TicketRef)
	switch {
	case req.TicketRef == "":
		return req, invalid("ticketRef is required")
	case len(req.TicketRef) > maxTicketRefLen:
		return req, invalid("ticketRef is too long")
	}
	if req.Trigger == "" {
		req.Trigger = common.TriggerManual
	}
	if !slices.Contains(triggers, string(req.Trigger)) {
		return req, invalid("trigger must be one of %s", strings.Join(triggers, ", "))
	}
	if req.Mode == "" {
		req.Mode = common.RunModeFresh
	}
	if !slices.Contains(modes, req.Mode) {
		return req, invalid("mode must be fresh, retest, test_fix, replan or regression")
	}
	if req.Phase != "" && !req.Phase.Valid() {
		return req, invalid("phase must be A, B or C")
	}
	if req.FromStage != "" && !req.FromStage.Valid() {
		return req, invalid("fromStage is not a pipeline stage")
	}
	if len(req.Options.Stages) > maxStages {
		return req, invalid("options.stages lists too many stages")
	}
	for _, st := range req.Options.Stages {
		if !st.Valid() {
			return req, invalid("options.stages holds a value that is not a pipeline stage")
		}
	}
	if req.Options.BudgetUsdMicros < 0 {
		return req, invalid("options.budgetUsdMicros must not be negative")
	}
	if req.FromStage == "" {
		req.FromStage = common.StageS00
		if len(req.Options.Stages) > 0 {
			req.FromStage = req.Options.Stages[0]
		}
	}
	return req, nil
}

func (s *Service) prepare(ctx context.Context, claims common.Claims, projectID string, req common.RunRequest) (prelude, error) {
	var pre prelude
	err := s.cfg.DB.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		var p models.Project
		if err := tx.Where("id = ?", projectID).Take(&p).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if p.Archived {
			return ErrProjectArchived
		}
		var st projectSettings
		if len(p.Settings) > 0 {
			_ = json.Unmarshal(p.Settings, &st)
		}
		pre.budget = s.cfg.DefaultBudgetUSDMicros
		if st.Budget != nil && st.Budget.PerRunUsd > 0 {
			pre.budget = int64(math.Round(st.Budget.PerRunUsd * 1e6))
		}

		if req.IdempotencyKey != "" {
			var prev models.Run
			err := tx.Where("project_id = ? AND idempotency_key = ?", projectID, req.IdempotencyKey).Take(&prev).Error
			switch {
			case err == nil:
				if !sameRequest(prev, req) {
					return ErrIdempotencyConflict
				}
				pre.replay = &prev
				return nil
			case !errors.Is(err, gorm.ErrRecordNotFound):
				return err
			}
		}

		var n int64
		if err := tx.Model(&models.TicketLocal{}).
			Where("project_id = ? AND (temp_or_key = ? OR jira_key = ?)", projectID, req.TicketRef, req.TicketRef).
			Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			if s.cfg.Tracker == nil {
				return ErrTicketNotFound
			}
			pre.needTracker = true
		}

		if req.Phase == common.PhaseC && st.Pipeline != nil && st.Pipeline.RequireAcceptedSteps {
			var set models.TestStepSet
			err := tx.Where("project_id = ? AND ticket_ref = ?", projectID, req.TicketRef).Order("revision DESC, created_at DESC").Take(&set).Error
			if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && set.Status != string(common.StepSetStatusAccepted)) {
				return ErrStepsNotAccepted
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	return pre, err
}

func sameRequest(prev models.Run, req common.RunRequest) bool {
	return prev.TicketRef == req.TicketRef && prev.Mode == string(req.Mode) &&
		deref(prev.Phase) == string(req.Phase) && deref(prev.FromStage) == string(req.FromStage)
}

func (s *Service) checkTracker(ctx context.Context, ticketRef string) error {
	if _, err := s.cfg.Tracker.GetIssue(ctx, ticketRef); err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return ErrTicketNotFound
		}
		return fmt.Errorf("runs: tracker lookup: %w", err)
	}
	return nil
}

func (s *Service) insert(ctx context.Context, claims common.Claims, projectID string, req common.RunRequest, budget int64) (common.Run, error) {
	now := s.cfg.Clock.Now().UTC()
	runID := s.cfg.NewID()
	var run common.Run
	err := s.cfg.DB.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		if err := s.takeLock(tx, projectID, req.TicketRef, runID, now); err != nil {
			return err
		}
		var last models.Run
		pass, prev := 1, (*string)(nil)
		err := tx.Where("project_id = ? AND ticket_ref = ?", projectID, req.TicketRef).Order("pass DESC, started_at DESC").Take(&last).Error
		switch {
		case err == nil:
			pass, prev = last.Pass+1, &last.ID
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}

		ref := datatypes.JSON(`{}`)
		if req.Ref != nil {
			raw, err := json.Marshal(req.Ref)
			if err != nil {
				return err
			}
			ref = raw
		}
		caller := string(req.Caller)
		if caller == "" {
			caller = string(common.CallerServer)
		}
		row := models.Run{
			ID: runID, ProjectID: projectID, TicketRef: req.TicketRef, Pass: pass, Mode: string(req.Mode),
			Status: string(common.RunStatusQueued), Trigger: string(req.Trigger), FromStage: strPtr(string(req.FromStage)),
			StartedAt: now, PreviousRunID: prev, Ref: ref, Phase: strPtr(string(req.Phase)), BudgetUSDMicros: &budget,
			Caller: caller, IdempotencyKey: strPtr(req.IdempotencyKey),
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		queue := models.WorkQueueItem{
			ID: s.cfg.NewID(), ProjectID: projectID, RunID: &runID, TicketRef: req.TicketRef,
			State: string(common.WorkStateQueued), Phase: strPtr(string(req.Phase)), Stage: strPtr(string(req.FromStage)),
		}
		if err := tx.Create(&queue).Error; err != nil {
			return err
		}
		if err := s.audit(tx, claims, projectID, ActionStarted, map[string]any{
			"runId": runID, "ticketRef": req.TicketRef, "pass": pass, "mode": string(req.Mode), "trigger": string(req.Trigger),
		}); err != nil {
			return err
		}
		run = toRun(row)
		return nil
	})
	return run, err
}

// takeLock inserts the lock of the ticket, or takes over a lapsed one. The
// insert is the serialization point of two starts of the same ticket: the
// second waits for the first transaction and then finds the row.
func (s *Service) takeLock(tx *gorm.DB, projectID, ticketRef, holder string, now time.Time) error {
	expires := now.Add(s.cfg.LockTTL)
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&models.Lock{ProjectID: projectID, TicketRef: ticketRef, Holder: holder, ExpiresAt: expires})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 1 {
		return nil
	}
	var held models.Lock
	if err := tx.Where("project_id = ? AND ticket_ref = ?", projectID, ticketRef).Take(&held).Error; err != nil {
		return err
	}
	if held.ExpiresAt.After(now) {
		return &LockedError{Holder: held.Holder, ExpiresAt: held.ExpiresAt.UTC()}
	}
	take := tx.Model(&models.Lock{}).
		Where("project_id = ? AND ticket_ref = ? AND holder = ? AND expires_at = ?", projectID, ticketRef, held.Holder, held.ExpiresAt).
		Updates(map[string]any{"holder": holder, "expires_at": expires})
	if take.Error != nil {
		return take.Error
	}
	if take.RowsAffected == 0 {
		return &LockedError{Holder: held.Holder, ExpiresAt: held.ExpiresAt.UTC()}
	}
	return nil
}

func (s *Service) audit(tx *gorm.DB, claims common.Claims, projectID, action string, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return tx.Create(&models.Audit{
		ID: s.cfg.NewID(), TenantID: claims.TenantID, ProjectID: &projectID, Actor: claims.Subject, Action: action, Payload: raw,
	}).Error
}

func (s *Service) publishStarted(ctx context.Context, run common.Run, req common.RunRequest) error {
	data := map[string]any{
		"runId": run.ID, "projectId": run.ProjectID, "ticketRef": run.TicketRef, "pass": run.Pass,
		"mode": string(run.Mode), "phase": string(run.Phase), "fromStage": string(run.FromStage),
	}
	if len(req.Options.Stages) > 0 {
		data["stages"] = req.Options.Stages
	}
	if req.Options.DryRun {
		data["dryRun"] = true
	}
	if req.Options.PlanApproval {
		data["planApproval"] = true
	}
	return s.cfg.Bus.Publish(ctx, bus.Event{Type: bus.TypeRunStarted, Subject: run.ID, Data: data})
}

// abort ends a run whose start event could not be published, so the ticket is
// not locked by a run no worker will ever pick up. It uses a context that
// outlives a cancelled request.
func (s *Service) abort(ctx context.Context, claims common.Claims, run common.Run) {
	ctx = context.WithoutCancel(ctx)
	l := log.FromCtx(ctx)
	err := s.cfg.DB.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		now := s.cfg.Clock.Now().UTC()
		if err := tx.Model(&models.Run{}).Where("id = ?", run.ID).
			Updates(map[string]any{"status": string(common.RunStatusFailed), "ended_at": now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.WorkQueueItem{}).Where("run_id = ?", run.ID).
			Updates(map[string]any{"state": string(common.WorkStateFailed), "reason": "publish_failed"}).Error; err != nil {
			return err
		}
		return s.release(tx, run.ProjectID, run.TicketRef, run.ID)
	})
	if err != nil {
		l.Error().Err(err).Str("run_id", run.ID).Msg("run_abort_failed")
	}
}

func (s *Service) release(tx *gorm.DB, projectID, ticketRef, holder string) error {
	return tx.Where("project_id = ? AND ticket_ref = ? AND holder = ?", projectID, ticketRef, holder).Delete(&models.Lock{}).Error
}

// visible loads a run the caller may see. A project named in the request must
// be the run's project. Without one the caller needs a grant on the run's
// project: tenant or platform admin, the project in the token, or membership.
// Row level security has already hidden the runs of other tenants.
func (s *Service) visible(tx *gorm.DB, sc Scope, id string) (models.Run, error) {
	var run models.Run
	if err := tx.Where("id = ?", id).Take(&run).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.Run{}, ErrNotFound
		}
		return models.Run{}, err
	}
	if sc.ProjectID != "" {
		if run.ProjectID != sc.ProjectID {
			return models.Run{}, ErrNotFound
		}
		return run, nil
	}
	c := sc.Claims
	if c.HasRole(common.RoleTenantAdmin) || c.HasRole(common.RolePlatformAdmin) || slices.Contains(c.ProjectIDs, run.ProjectID) {
		return run, nil
	}
	var members int64
	if err := tx.Model(&models.ProjectMember{}).Where("project_id = ? AND subject = ?", run.ProjectID, c.Subject).Count(&members).Error; err != nil {
		return models.Run{}, err
	}
	if members == 0 {
		return models.Run{}, ErrNotFound
	}
	return run, nil
}

// Get returns the detail of a run. A run the caller may not see is ErrNotFound.
func (s *Service) Get(ctx context.Context, sc Scope, id string) (Detail, error) {
	var d Detail
	err := s.cfg.DB.WithTenant(ctx, sc.Claims, func(tx *gorm.DB) error {
		run, err := s.visible(tx, sc, id)
		if err != nil {
			return err
		}
		var cases []models.RunCase
		if err := tx.Where("run_id = ?", id).Order("ac_id, id").Find(&cases).Error; err != nil {
			return err
		}
		var stages []models.StageResult
		if err := tx.Where("run_id = ?", id).Order("started_at, id").Find(&stages).Error; err != nil {
			return err
		}
		verdict, err := s.verdictOf(tx, id)
		if err != nil {
			return err
		}

		d = Detail{Run: toRun(run), Cases: make([]Case, 0, len(cases)), Stages: make([]StageSummary, 0, len(stages))}
		counts := map[string]int{}
		for _, c := range cases {
			d.Cases = append(d.Cases, Case{ACID: c.ACID, SkillKey: deref(c.SkillKey), Status: deref(c.Status)})
			counts[deref(c.Status)]++
		}
		for _, st := range stages {
			d.Stages = append(d.Stages, StageSummary{ID: st.ID, RunID: st.RunID, Stage: st.Stage, Status: st.Status, CostUsdMicros: st.CostUSDMicros, StartedAt: st.StartedAt, EndedAt: st.EndedAt})
		}
		d.Overall = OverallOf(d.Status, verdict)
		if verdict != "" {
			d.Verdict = &VerdictSummary{Overall: verdict, Cases: counts}
		}
		base := "/v1/runs/" + id
		d.Links = Links{
			Bundle: base + "/bundle", Plan: base + "/plan", Stages: base + "/stages", Events: base + "/events",
			Steps: "/v1/steps?ticketRef=" + run.TicketRef,
		}
		return nil
	})
	return d, err
}

func (s *Service) verdictOf(tx *gorm.DB, runID string) (string, error) {
	var v models.Verdict
	err := tx.Where("run_id = ?", runID).Take(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	return v.Overall, err
}

// Stages returns every stage result of a run with its output redacted.
func (s *Service) Stages(ctx context.Context, sc Scope, id string) ([]StageOutput, error) {
	out := []StageOutput{}
	err := s.cfg.DB.WithTenant(ctx, sc.Claims, func(tx *gorm.DB) error {
		if _, err := s.visible(tx, sc, id); err != nil {
			return err
		}
		var rows []models.StageResult
		if err := tx.Where("run_id = ?", id).Order("started_at, id").Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, StageOutput{
				ID: r.ID, Stage: r.Stage, Status: r.Status, Output: redact.JSON(r.Output),
				CostUsdMicros: r.CostUSDMicros, StartedAt: r.StartedAt, EndedAt: r.EndedAt,
			})
		}
		return nil
	})
	return out, err
}

// List returns one page of the runs of the project in sc, newest first, and the
// cursor of the next page or "" on the last.
func (s *Service) List(ctx context.Context, sc Scope, f ListFilter) ([]common.Run, string, error) {
	if sc.ProjectID == "" {
		return nil, "", ErrProjectRequired
	}
	limit := f.Limit
	if limit < 1 {
		limit = 50
	}
	var after *cursor
	if f.Cursor != "" {
		c, err := decodeCursor(f.Cursor)
		if err != nil {
			return nil, "", err
		}
		after = &c
	}

	var rows []models.Run
	err := s.cfg.DB.WithTenant(ctx, sc.Claims, func(tx *gorm.DB) error {
		q := tx.Where("project_id = ?", sc.ProjectID)
		if f.TicketRef != "" {
			q = q.Where("ticket_ref = ?", f.TicketRef)
		}
		if f.Status != "" {
			q = q.Where("status = ?", string(f.Status))
		}
		if f.Mode != "" {
			q = q.Where("mode = ?", string(f.Mode))
		}
		if f.From != nil {
			q = q.Where("started_at >= ?", *f.From)
		}
		if f.To != nil {
			q = q.Where("started_at < ?", *f.To)
		}
		if after != nil {
			q = q.Where("started_at < ? OR (started_at = ? AND id < ?)", after.at, after.at, after.id)
		}
		return q.Order("started_at DESC, id DESC").Limit(limit + 1).Find(&rows).Error
	})
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		next = encodeCursor(cursor{at: rows[limit-1].StartedAt, id: rows[limit-1].ID})
	}
	out := make([]common.Run, 0, len(rows))
	for _, r := range rows {
		out = append(out, toRun(r))
	}
	return out, next, nil
}

type cursor struct {
	at time.Time
	id string
}

func encodeCursor(c cursor) string {
	raw := strconv.FormatInt(c.at.UnixNano(), 10) + "|" + c.id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(s string) (cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return cursor{}, ErrBadCursor
	}
	ns, id, ok := strings.Cut(string(raw), "|")
	n, perr := strconv.ParseInt(ns, 10, 64)
	if !ok || perr != nil || id == "" {
		return cursor{}, ErrBadCursor
	}
	return cursor{at: time.Unix(0, n).UTC(), id: id}, nil
}

// Replay returns the stage events of a run after position after (0 is all of
// them) together with the run itself, for a stream that is connecting.
func (s *Service) Replay(ctx context.Context, sc Scope, id string, after int) (Replay, error) {
	var rp Replay
	err := s.cfg.DB.WithTenant(ctx, sc.Claims, func(tx *gorm.DB) error {
		run, err := s.visible(tx, sc, id)
		if err != nil {
			return err
		}
		var rows []models.StageResult
		if err := tx.Where("run_id = ?", id).Order("started_at, id").Find(&rows).Error; err != nil {
			return err
		}
		verdict, err := s.verdictOf(tx, id)
		if err != nil {
			return err
		}
		rp = Replay{Run: toRun(run), Total: len(rows), Overall: OverallOf(common.RunStatus(run.Status), verdict)}
		for i, r := range rows {
			if i+1 <= after {
				continue
			}
			rp.Events = append(rp.Events, StageEvent{ID: i + 1, Data: map[string]any{
				"runId": id, "stage": r.Stage, "status": r.Status, "costUsdMicros": r.CostUSDMicros,
			}})
		}
		return nil
	})
	return rp, err
}

// Cancel ends an active run as cancelled: the lock is released, the queue item
// is done and com.forgeqa.run.finished is published with overall cancelled. The
// worker sees the status at its next stage boundary. A failed publish is logged,
// not returned: the cancel is already committed. Cancelling a cancelled run
// returns it unchanged; a run that finished with a result is ErrNotCancellable.
func (s *Service) Cancel(ctx context.Context, sc Scope, id string) (common.Run, error) {
	var (
		run     models.Run
		changed bool
	)
	err := s.cfg.DB.WithTenant(ctx, sc.Claims, func(tx *gorm.DB) error {
		cur, err := s.visible(tx, sc, id)
		if err != nil {
			return err
		}
		run = cur
		status := common.RunStatus(cur.Status)
		switch {
		case status == common.RunStatusCancelled:
			return nil
		case !active(status):
			return ErrNotCancellable
		}
		now := s.cfg.Clock.Now().UTC()
		if err := tx.Model(&models.Run{}).Where("id = ?", id).
			Updates(map[string]any{"status": string(common.RunStatusCancelled), "ended_at": now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.WorkQueueItem{}).Where("run_id = ?", id).
			Updates(map[string]any{"state": string(common.WorkStateDone), "reason": "cancelled"}).Error; err != nil {
			return err
		}
		if err := s.release(tx, cur.ProjectID, cur.TicketRef, id); err != nil {
			return err
		}
		if err := s.audit(tx, sc.Claims, cur.ProjectID, ActionCancelled, map[string]any{"runId": id, "ticketRef": cur.TicketRef, "pass": cur.Pass}); err != nil {
			return err
		}
		run.Status, run.EndedAt, changed = string(common.RunStatusCancelled), &now, true
		return nil
	})
	if err != nil {
		return common.Run{}, err
	}
	if changed {
		if err := s.cfg.Bus.Publish(ctx, bus.Event{Type: bus.TypeRunFinished, Subject: id, Data: map[string]any{
			"runId": id, "projectId": run.ProjectID, "ticketRef": run.TicketRef, "pass": run.Pass, "overall": OverallCancelled,
		}}); err != nil {
			l := log.FromCtx(ctx)
			l.Error().Err(err).Str("run_id", id).Msg("run_finished_publish_failed")
		}
	}
	return toRun(run), nil
}

// Resume continues an awaiting run from fromStage (empty means the stage it is
// parked at) and publishes com.forgeqa.run.resumed. A run that is running from
// that stage already is returned unchanged; any other state that is not
// awaiting is ErrNotAwaiting.
func (s *Service) Resume(ctx context.Context, sc Scope, id string, fromStage common.StageID) (common.Run, error) {
	if fromStage != "" && !fromStage.Valid() {
		return common.Run{}, invalid("fromStage is not a pipeline stage")
	}
	var (
		run     models.Run
		changed bool
	)
	err := s.cfg.DB.WithTenant(ctx, sc.Claims, func(tx *gorm.DB) error {
		cur, err := s.visible(tx, sc, id)
		if err != nil {
			return err
		}
		run = cur
		status := common.RunStatus(cur.Status)
		if status == common.RunStatusRunning && fromStage != "" && deref(cur.FromStage) == string(fromStage) {
			return nil
		}
		if status != common.RunStatusAwaiting {
			return ErrNotAwaiting
		}
		if fromStage == "" {
			if fromStage, err = s.parkedStage(tx, cur); err != nil {
				return err
			}
		}
		now := s.cfg.Clock.Now().UTC()
		if err := tx.Model(&models.Run{}).Where("id = ?", id).
			Updates(map[string]any{"status": string(common.RunStatusRunning), "from_stage": string(fromStage)}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.WorkQueueItem{}).Where("run_id = ?", id).
			Updates(map[string]any{"state": string(common.WorkStateRunning), "stage": string(fromStage)}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Lock{}).Where("project_id = ? AND ticket_ref = ? AND holder = ?", cur.ProjectID, cur.TicketRef, id).
			Update("expires_at", now.Add(s.cfg.LockTTL)).Error; err != nil {
			return err
		}
		if err := s.audit(tx, sc.Claims, cur.ProjectID, ActionResumed, map[string]any{"runId": id, "ticketRef": cur.TicketRef, "fromStage": string(fromStage)}); err != nil {
			return err
		}
		run.Status, run.FromStage, changed = string(common.RunStatusRunning), strPtr(string(fromStage)), true
		return nil
	})
	if err != nil {
		return common.Run{}, err
	}
	if changed {
		if err := s.cfg.Bus.Publish(ctx, bus.Event{Type: bus.TypeRunResumed, Subject: id, Data: map[string]any{
			"runId": id, "projectId": run.ProjectID, "fromStage": deref(run.FromStage), "actor": sc.Claims.Subject,
		}}); err != nil {
			// The resume is committed: the run is running and its queue row carries
			// the stage, which is what a polling worker claims. Failing the call
			// would report a resume that already happened.
			l := log.FromCtx(ctx)
			l.Error().Err(err).Str("run_id", id).Msg("run_resumed_publish_failed")
		}
	}
	return toRun(run), nil
}

// parkedStage is the stage an awaiting run stopped at: the latest awaiting stage
// result, else the run's own fromStage, else S00.
func (s *Service) parkedStage(tx *gorm.DB, run models.Run) (common.StageID, error) {
	var st models.StageResult
	err := tx.Where("run_id = ? AND status = ?", run.ID, string(common.StageStatusAwaiting)).Order("started_at DESC, id DESC").Take(&st).Error
	switch {
	case err == nil:
		return common.StageID(st.Stage), nil
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return "", err
	}
	if run.FromStage != nil && *run.FromStage != "" {
		return common.StageID(*run.FromStage), nil
	}
	return common.StageS00, nil
}

func toRun(m models.Run) common.Run {
	r := common.Run{
		ID: m.ID, ProjectID: m.ProjectID, TicketRef: m.TicketRef, Pass: m.Pass, Mode: common.RunMode(m.Mode),
		Status: common.RunStatus(m.Status), Trigger: common.Trigger(m.Trigger), FromStage: common.StageID(deref(m.FromStage)),
		PreviousRunID: deref(m.PreviousRunID), Phase: common.Phase(deref(m.Phase)), Caller: common.Caller(m.Caller),
		CostUsdMicros: m.CostUSDMicros, IdempotencyKey: deref(m.IdempotencyKey),
	}
	if m.BudgetUSDMicros != nil {
		r.BudgetUsdMicros = *m.BudgetUSDMicros
	}
	if len(m.Ref) > 0 {
		var ref common.RunRef
		if json.Unmarshal(m.Ref, &ref) == nil && ref != (common.RunRef{}) {
			r.Ref = &ref
		}
	}
	started := common.NewTimestamp(m.StartedAt)
	r.StartedAt = &started
	if m.EndedAt != nil {
		ended := common.NewTimestamp(*m.EndedAt)
		r.EndedAt = &ended
	}
	return r
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
