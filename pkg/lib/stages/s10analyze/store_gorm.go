package s10analyze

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

// ErrRunNotFound is returned when the run does not belong to the project.
var ErrRunNotFound = errors.New("s10analyze: run not found")

// GormStore is the Store over qa_verdicts and qa_run_cases. Every call runs in
// db.WithSystem for the run's project, so row level security scopes it to the
// project's tenant, and every call first proves the run belongs to the project.
type GormStore struct{ db *db.DB }

var _ Store = (*GormStore)(nil)

// NewGormStore returns a Store over d.
func NewGormStore(d *db.DB) *GormStore { return &GormStore{db: d} }

func ownsRun(tx *gorm.DB, projectID, runID string) error {
	var n int64
	if err := tx.Model(&models.Run{}).Where("project_id = ? AND id = ?", projectID, runID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: %s", ErrRunNotFound, runID)
	}
	return nil
}

// SaveVerdict implements Store. The model hook validates the payload against
// schemas/verdict.json.
func (s *GormStore) SaveVerdict(ctx context.Context, projectID string, v common.Verdict) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("s10analyze: marshal verdict: %w", err)
	}
	err = s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		if err := ownsRun(tx, projectID, v.RunID); err != nil {
			return err
		}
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
	})
	if err != nil {
		return fmt.Errorf("s10analyze: save verdict of run %s: %w", v.RunID, err)
	}
	return nil
}

// SetCaseStatuses implements Store. A criterion without a qa_run_cases row is
// left alone: S08 or S06 creates the rows, S10 only reports their status.
func (s *GormStore) SetCaseStatuses(ctx context.Context, projectID, runID string, perAC []common.AcResult) error {
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		if err := ownsRun(tx, projectID, runID); err != nil {
			return err
		}
		for _, ac := range perAC {
			if err := tx.Model(&models.RunCase{}).Where("run_id = ? AND ac_id = ?", runID, ac.ACID).Update("status", string(ac.Status)).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("s10analyze: set case statuses of run %s: %w", runID, err)
	}
	return nil
}
