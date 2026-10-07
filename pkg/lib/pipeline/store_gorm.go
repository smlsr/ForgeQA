package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// GormStore is the Store over qa_runs, qa_stage_results, qa_tickets_local and
// qa_locks. Every call runs inside db.WithSystem for the run's project, so row
// level security scopes it to the project's tenant.
type GormStore struct{ db *db.DB }

// NewGormStore returns a Store over d.
func NewGormStore(d *db.DB) *GormStore { return &GormStore{db: d} }

// ownedByProject restricts a qa_stage_results query to the runs of one project.
const ownedByProject = "EXISTS (SELECT 1 FROM qa_runs r WHERE r.id = qa_stage_results.run_id AND r.project_id = ?)"

// LoadRun implements Store.
func (s *GormStore) LoadRun(ctx context.Context, projectID, runID string) (common.Run, error) {
	var row models.Run
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", projectID, runID).Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return common.Run{}, fmt.Errorf("%w: %s", ErrRunNotFound, runID)
	}
	if err != nil {
		return common.Run{}, fmt.Errorf("pipeline: read run %s: %w", runID, err)
	}
	return runFromRow(row), nil
}

// UpdateRun implements Store.
func (s *GormStore) UpdateRun(ctx context.Context, projectID, runID string, u RunUpdate) error {
	set := map[string]any{}
	if u.Status != "" {
		set["status"] = string(u.Status)
	}
	if u.CostUSDMicros != nil {
		set["cost_usd_micros"] = *u.CostUSDMicros
	}
	if u.EndedAt != nil {
		set["ended_at"] = *u.EndedAt
	}
	if len(set) == 0 {
		return nil
	}
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		res := tx.Model(&models.Run{}).Where("project_id = ? AND id = ?", projectID, runID).Updates(set)
		if res.Error == nil && res.RowsAffected == 0 {
			return fmt.Errorf("%w: %s", ErrRunNotFound, runID)
		}
		return res.Error
	})
	if err != nil && !errors.Is(err, ErrRunNotFound) {
		return fmt.Errorf("pipeline: update run %s: %w", runID, err)
	}
	return err
}

// LoadTicket implements Store.
func (s *GormStore) LoadTicket(ctx context.Context, projectID, ticketRef string) (*common.Ticket, error) {
	var row models.TicketLocal
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND (temp_or_key = ? OR jira_key = ?)", projectID, ticketRef, ticketRef).Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("pipeline: read ticket %s: %w", ticketRef, err)
	}
	var t common.Ticket
	if err := json.Unmarshal(row.Payload, &t); err != nil {
		return nil, fmt.Errorf("pipeline: ticket %s payload: %w", ticketRef, err)
	}
	return &t, nil
}

// StageResults implements Store.
func (s *GormStore) StageResults(ctx context.Context, projectID, runID string) ([]common.StageResult, error) {
	var rows []models.StageResult
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("run_id = ? AND "+ownedByProject, runID, projectID).Order("started_at, id").Find(&rows).Error
	})
	if err != nil {
		return nil, fmt.Errorf("pipeline: read stage results of %s: %w", runID, err)
	}
	out := make([]common.StageResult, 0, len(rows))
	for _, r := range rows {
		out = append(out, stageFromRow(r))
	}
	return out, nil
}

// SaveStageResult implements Store. The model hook validates the output of an
// ok row against schemas/stage-<id>.json. The documents of the other statuses
// carry a reason, not the stage output, so those writes skip the hook.
func (s *GormStore) SaveStageResult(ctx context.Context, projectID string, res common.StageResult) error {
	row := stageToRow(res)
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var owned int64
		if err := tx.Model(&models.Run{}).Where("project_id = ? AND id = ?", projectID, res.RunID).Count(&owned).Error; err != nil {
			return err
		}
		if owned == 0 {
			return fmt.Errorf("%w: %s", ErrRunNotFound, res.RunID)
		}
		if res.Status != common.StageStatusOk {
			tx = tx.Session(&gorm.Session{SkipHooks: true})
		}
		var cur models.StageResult
		err := tx.Where("run_id = ? AND stage = ?", res.RunID, string(res.Stage)).Take(&cur).Error
		switch {
		case err == nil:
			row.ID = cur.ID
			return tx.Save(&row).Error
		case errors.Is(err, gorm.ErrRecordNotFound):
			if row.ID == "" {
				row.ID = ids.New()
			}
			return tx.Create(&row).Error
		default:
			return err
		}
	})
	if err != nil {
		return fmt.Errorf("pipeline: save %s of run %s: %w", res.Stage, res.RunID, err)
	}
	return nil
}

// ReleaseLock implements Store.
func (s *GormStore) ReleaseLock(ctx context.Context, projectID, ticketRef string) error {
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND ticket_ref = ?", projectID, ticketRef).Delete(&models.Lock{}).Error
	})
	if err != nil {
		return fmt.Errorf("pipeline: release lock of %s: %w", ticketRef, err)
	}
	return nil
}

func ptrTime(t common.Timestamp) *common.Timestamp { return &t }

func runFromRow(r models.Run) common.Run {
	run := common.Run{
		ID: r.ID, ProjectID: r.ProjectID, TicketRef: r.TicketRef, Pass: r.Pass,
		Mode: common.RunMode(r.Mode), Status: common.RunStatus(r.Status), Trigger: common.Trigger(r.Trigger),
		Caller: common.Caller(r.Caller), CostUsdMicros: r.CostUSDMicros, StartedAt: ptrTime(common.NewTimestamp(r.StartedAt)),
	}
	if r.FromStage != nil {
		run.FromStage = common.StageID(*r.FromStage)
	}
	if r.PreviousRunID != nil {
		run.PreviousRunID = *r.PreviousRunID
	}
	if r.Phase != nil {
		run.Phase = common.Phase(*r.Phase)
	}
	if r.BudgetUSDMicros != nil {
		run.BudgetUsdMicros = *r.BudgetUSDMicros
	}
	if r.IdempotencyKey != nil {
		run.IdempotencyKey = *r.IdempotencyKey
	}
	if r.EndedAt != nil {
		run.EndedAt = ptrTime(common.NewTimestamp(*r.EndedAt))
	}
	if len(r.Ref) > 0 && string(r.Ref) != "{}" {
		var ref common.RunRef
		if json.Unmarshal(r.Ref, &ref) == nil {
			run.Ref = &ref
		}
	}
	return run
}

func stageFromRow(r models.StageResult) common.StageResult {
	res := common.StageResult{
		ID: r.ID, RunID: r.RunID, Stage: common.StageID(r.Stage), Status: common.StageStatus(r.Status),
		Output: json.RawMessage(r.Output), CostUsdMicros: r.CostUSDMicros, StartedAt: ptrTime(common.NewTimestamp(r.StartedAt)),
	}
	if r.EndedAt != nil {
		res.EndedAt = ptrTime(common.NewTimestamp(*r.EndedAt))
	}
	return res
}

func stageToRow(r common.StageResult) models.StageResult {
	row := models.StageResult{
		ID: r.ID, RunID: r.RunID, Stage: string(r.Stage), Status: string(r.Status),
		Output: datatypes.JSON(r.Output), CostUSDMicros: r.CostUsdMicros,
	}
	if r.StartedAt != nil {
		row.StartedAt = r.StartedAt.Time
	}
	if r.EndedAt != nil {
		t := r.EndedAt.Time
		row.EndedAt = &t
	}
	return row
}
