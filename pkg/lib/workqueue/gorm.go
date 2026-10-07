package workqueue

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// GormStore keeps items in qa_work_queue. Every call runs through
// db.WithSystem for the item's project, so row level security applies.
type GormStore struct{ db *db.DB }

// NewGormStore returns a Store over d.
func NewGormStore(d *db.DB) *GormStore { return &GormStore{db: d} }

// Get implements Store.
func (s *GormStore) Get(ctx context.Context, projectID, runID string) (Item, error) {
	var row models.WorkQueueItem
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND run_id = ?", projectID, runID).Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Item{}, fmt.Errorf("%w: run %s", ErrNotFound, runID)
	}
	if err != nil {
		return Item{}, fmt.Errorf("workqueue: read run %s: %w", runID, err)
	}
	return fromRow(row), nil
}

// Insert implements Store.
func (s *GormStore) Insert(ctx context.Context, item Item) error {
	row := toRow(item)
	err := s.db.WithSystem(ctx, item.ProjectID, func(tx *gorm.DB) error { return tx.Create(&row).Error })
	if err != nil {
		return fmt.Errorf("workqueue: insert run %s: %w", item.RunID, err)
	}
	return nil
}

// Update implements Store as UPDATE ... WHERE state = from.
func (s *GormStore) Update(ctx context.Context, from State, next Item) (bool, error) {
	var changed int64
	err := s.db.WithSystem(ctx, next.ProjectID, func(tx *gorm.DB) error {
		res := tx.Model(&models.WorkQueueItem{}).
			Where("project_id = ? AND run_id = ? AND state = ?", next.ProjectID, next.RunID, string(from)).
			Updates(map[string]any{
				"state": string(next.State), "reason": nullable(next.Reason),
				"stage": nullable(next.Stage), "phase": nullable(next.Phase), "updated_at": next.UpdatedAt,
			})
		changed = res.RowsAffected
		return res.Error
	})
	if err != nil {
		return false, fmt.Errorf("workqueue: update run %s: %w", next.RunID, err)
	}
	return changed == 1, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func val(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func toRow(i Item) models.WorkQueueItem {
	run := i.RunID
	return models.WorkQueueItem{
		ID: i.ID, ProjectID: i.ProjectID, RunID: &run, TicketRef: i.TicketRef, State: string(i.State),
		Reason: ptr(i.Reason), Phase: ptr(i.Phase), Stage: ptr(i.Stage), UpdatedAt: i.UpdatedAt,
	}
}

func fromRow(r models.WorkQueueItem) Item {
	return Item{
		ID: r.ID, ProjectID: r.ProjectID, RunID: val(r.RunID), TicketRef: r.TicketRef,
		State: common.WorkState(r.State), Reason: val(r.Reason), Phase: val(r.Phase), Stage: val(r.Stage), UpdatedAt: r.UpdatedAt,
	}
}
