package verdict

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

// GormStore is the Store over qa_verdicts, qa_run_cases, qa_runs and
// qa_stage_results. Every call runs inside db.WithSystem for the project, so
// row level security scopes it to the project's tenant.
type GormStore struct{ db *db.DB }

// NewGormStore returns a Store over d.
func NewGormStore(d *db.DB) *GormStore { return &GormStore{db: d} }

// Save implements Store. The model hook validates the payload against
// schemas/verdict.json and aborts the write on a violation.
func (s *GormStore) Save(ctx context.Context, projectID string, v common.Verdict, rows []RunCaseRow) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("verdict: marshal verdict of run %s: %w", v.RunID, err)
	}
	err = s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var owned int64
		if err := tx.Model(&models.Run{}).Where("project_id = ? AND id = ?", projectID, v.RunID).Count(&owned).Error; err != nil {
			return err
		}
		if owned == 0 {
			return fmt.Errorf("%w: %s", ErrRunNotFound, v.RunID)
		}
		if err := saveVerdictRow(tx, v, payload); err != nil {
			return err
		}
		for _, r := range rows {
			if err := saveCaseRow(tx, v.RunID, r); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("verdict: save verdict of run %s: %w", v.RunID, err)
	}
	return nil
}

func saveVerdictRow(tx *gorm.DB, v common.Verdict, payload []byte) error {
	var cur models.Verdict
	err := tx.Where("run_id = ?", v.RunID).Take(&cur).Error
	switch {
	case err == nil:
		cur.Overall, cur.Payload = string(v.Overall), datatypes.JSON(payload)
		return tx.Save(&cur).Error
	case errors.Is(err, gorm.ErrRecordNotFound):
		return tx.Create(&models.Verdict{ID: ids.New(), RunID: v.RunID, Overall: string(v.Overall), Payload: datatypes.JSON(payload)}).Error
	default:
		return err
	}
}

func saveCaseRow(tx *gorm.DB, runID string, r RunCaseRow) error {
	status := string(r.Status)
	q := tx.Model(&models.RunCase{}).Where("run_id = ? AND ac_id = ?", runID, r.ACID)
	if r.SkillKey == "" {
		q = q.Where("skill_key IS NULL OR skill_key = ''")
	} else {
		q = q.Where("skill_key = ?", r.SkillKey)
	}
	res := q.Update("status", status)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	row := models.RunCase{ID: ids.New(), RunID: runID, ACID: r.ACID, Status: &status}
	if r.SkillKey != "" {
		key := r.SkillKey
		row.SkillKey = &key
	}
	return tx.Create(&row).Error
}

// previousLookback bounds how many earlier passes Previous inspects.
const previousLookback = 10

// Previous implements Store. It walks back through the ticket's earlier runs
// and takes the first that has a verdict, then reads that run's S09 output for
// the final status of each test.
func (s *GormStore) Previous(ctx context.Context, projectID, ticketRef string, beforePass int) (*Previous, error) {
	var out *Previous
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var runs []models.Run
		if err := tx.Where("project_id = ? AND ticket_ref = ? AND pass < ?", projectID, ticketRef, beforePass).
			Order("pass DESC").Limit(previousLookback).Find(&runs).Error; err != nil {
			return err
		}
		for _, r := range runs {
			var row models.Verdict
			err := tx.Where("run_id = ?", r.ID).Take(&row).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			p := &Previous{Tests: map[string]common.TestStatus{}}
			if err := json.Unmarshal(row.Payload, &p.Verdict); err != nil {
				return fmt.Errorf("decode verdict of run %s: %w", r.ID, err)
			}
			var st models.StageResult
			err = tx.Where("run_id = ? AND stage = ? AND status = ?", r.ID, string(common.StageS09), string(common.StageStatusOk)).Take(&st).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err == nil {
				var exec common.ExecutionResult
				if err := json.Unmarshal(st.Output, &exec); err != nil {
					return fmt.Errorf("decode S09 of run %s: %w", r.ID, err)
				}
				for _, su := range exec.Suites {
					for _, t := range su.Tests {
						p.Tests[t.ID] = t.Status
					}
				}
			}
			out = p
			return nil
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("verdict: previous pass of %s: %w", ticketRef, err)
	}
	return out, nil
}
