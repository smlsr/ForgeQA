package s11dispose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// GormStore is the Store over qa_output_renders, qa_verdicts, qa_runs,
// qa_inventory_files and qa_inventory_ac_map. Every call runs inside
// db.WithSystem for the run's project, so row level security scopes it to the
// project's tenant.
type GormStore struct{ db *db.DB }

var _ Store = (*GormStore)(nil)

// NewGormStore returns a Store over d.
func NewGormStore(d *db.DB) *GormStore { return &GormStore{db: d} }

// SaveRender implements Store.
func (s *GormStore) SaveRender(ctx context.Context, projectID string, r Render) (string, error) {
	id := ids.New()
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var old models.OutputRender
		err := tx.Where("run_id = ? AND kind = ?", r.RunID, r.Kind).Take(&old).Error
		switch {
		case err == nil:
			id = old.ID
			return tx.Model(&models.OutputRender{}).Where("id = ?", old.ID).Update("body", r.Body).Error
		case errors.Is(err, gorm.ErrRecordNotFound):
			return tx.Create(&models.OutputRender{ID: id, RunID: r.RunID, Kind: r.Kind, Body: r.Body}).Error
		}
		return err
	})
	if err != nil {
		return "", fmt.Errorf("s11dispose: save %s render of run %s: %w", r.Kind, r.RunID, err)
	}
	return id, nil
}

// PreviousVerdicts implements Store.
func (s *GormStore) PreviousVerdicts(ctx context.Context, projectID, ticketRef string, beforePass int) ([]common.Verdict, error) {
	var rows []models.Verdict
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Joins("JOIN qa_runs r ON r.id = qa_verdicts.run_id").
			Where("r.project_id = ? AND r.ticket_ref = ? AND r.pass < ?", projectID, ticketRef, beforePass).
			Order("r.pass ASC").Find(&rows).Error
	})
	if err != nil {
		return nil, fmt.Errorf("s11dispose: read verdict history of %s: %w", ticketRef, err)
	}
	out := make([]common.Verdict, 0, len(rows))
	for _, row := range rows {
		var v common.Verdict
		if err := json.Unmarshal(row.Payload, &v); err != nil {
			return nil, fmt.Errorf("s11dispose: decode verdict of run %s: %w", row.RunID, err)
		}
		out = append(out, v)
	}
	return out, nil
}

// LinkACs implements Store.
func (s *GormStore) LinkACs(ctx context.Context, projectID string, l ACLink) error {
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		file := models.InventoryFile{ID: ids.New(), ProjectID: projectID, Path: l.Path}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "project_id"}, {Name: "path"}}, DoNothing: true}).Create(&file).Error; err != nil {
			return err
		}
		var stored models.InventoryFile
		if err := tx.Where("project_id = ? AND path = ?", projectID, l.Path).Take(&stored).Error; err != nil {
			return err
		}
		for _, ac := range l.ACIDs {
			link := models.InventoryACMap{FileID: stored.ID, ACID: ac, TicketRef: l.TicketRef}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&link).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("s11dispose: link %s to %v: %w", l.Path, l.ACIDs, err)
	}
	return nil
}
