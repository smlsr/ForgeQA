package brief

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// GormStore is the Store over qa_code_briefs and qa_runs. Every call runs
// inside db.WithSystem for the project, so row level security scopes it to the
// project's tenant.
type GormStore struct{ db *db.DB }

var _ Store = (*GormStore)(nil)

// NewGormStore returns a Store over d.
func NewGormStore(d *db.DB) *GormStore { return &GormStore{db: d} }

// Save implements Store. The model hook validates the payload against
// schemas/code-brief.json and aborts the write on a violation.
func (s *GormStore) Save(ctx context.Context, projectID, runID string, b Brief, u Usage) error {
	payload, err := json.Marshal(b)
	if err != nil {
		return fmt.Errorf("brief: marshal brief of run %s: %w", runID, err)
	}
	in, out, wall := u.TokensIn, u.TokensOut, int(b.WallMs)
	err = s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var owned int64
		if err := tx.Model(&models.Run{}).Where("project_id = ? AND id = ?", projectID, runID).Count(&owned).Error; err != nil {
			return err
		}
		if owned == 0 {
			return fmt.Errorf("%w: %s", ErrRunNotFound, runID)
		}
		var cur models.CodeBrief
		err := tx.Where("run_id = ?", runID).Take(&cur).Error
		switch {
		case err == nil:
			cur.Body, cur.TokensIn, cur.TokensOut, cur.WallMs = datatypes.JSON(payload), &in, &out, &wall
			return tx.Save(&cur).Error
		case errors.Is(err, gorm.ErrRecordNotFound):
			return tx.Create(&models.CodeBrief{
				ID: ids.New(), RunID: runID, ProjectID: projectID, Body: datatypes.JSON(payload),
				TokensIn: &in, TokensOut: &out, WallMs: &wall,
			}).Error
		default:
			return err
		}
	})
	if err != nil {
		return fmt.Errorf("brief: save brief of run %s: %w", runID, err)
	}
	return nil
}

// ByRun implements Store.
func (s *GormStore) ByRun(ctx context.Context, projectID, runID string) (*Brief, error) {
	var out *Brief
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var row models.CodeBrief
		err := tx.Where("project_id = ? AND run_id = ?", projectID, runID).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		var b Brief
		if err := json.Unmarshal(row.Body, &b); err != nil {
			return fmt.Errorf("brief: stored brief of run %s: %w", runID, err)
		}
		out = &b
		return nil
	})
	return out, err
}
