package connectors

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// GormStore reads and writes qa_connectors through db.WithSystem, so row level
// security scopes every query to the project's tenant.
type GormStore struct{ db *db.DB }

var _ Store = (*GormStore)(nil)

// NewGormStore returns a Store backed by d.
func NewGormStore(d *db.DB) *GormStore { return &GormStore{db: d} }

func rowOf(m models.Connector) Row {
	return Row{
		ID: m.ID, ProjectID: m.ProjectID, Kind: m.Kind, Name: m.Name, SecretRef: m.SecretRef,
		Config: []byte(m.Config), Enabled: m.Enabled, LastProbeOK: m.LastProbeOK, LastProbeAt: m.LastProbeAt,
	}
}

// Connectors implements Store.
func (s *GormStore) Connectors(ctx context.Context, projectID string) ([]Row, error) {
	var out []Row
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var ms []models.Connector
		if err := tx.Where("project_id = ?", projectID).Order("id").Find(&ms).Error; err != nil {
			return err
		}
		for _, m := range ms {
			out = append(out, rowOf(m))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("connectors: list for project %s: %w", projectID, err)
	}
	return out, nil
}

// Connector implements Store.
func (s *GormStore) Connector(ctx context.Context, projectID, id string) (Row, error) {
	var out Row
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var m models.Connector
		if err := tx.Where("project_id = ? AND id = ?", projectID, id).Take(&m).Error; err != nil {
			return err
		}
		out = rowOf(m)
		return nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Row{}, fmt.Errorf("%w: connector %s", ports.ErrNotFound, id)
	}
	if err != nil {
		return Row{}, fmt.Errorf("connectors: read %s: %w", id, err)
	}
	return out, nil
}

// SaveProbe implements Store.
func (s *GormStore) SaveProbe(ctx context.Context, projectID, id string, ok bool, at time.Time) error {
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		res := tx.Model(&models.Connector{}).Where("project_id = ? AND id = ?", projectID, id).
			Updates(map[string]any{"last_probe_ok": ok, "last_probe_at": at})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("%w: connector %s", ports.ErrNotFound, id)
	}
	if err != nil {
		return fmt.Errorf("connectors: save probe of %s: %w", id, err)
	}
	return nil
}
