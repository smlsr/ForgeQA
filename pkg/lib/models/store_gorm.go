package models

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	dbmodels "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// GormRouteStore reads and writes qa_model_routes through db.WithSystem. Row
// level security shows every project the platform default rows and only its
// own project rows.
type GormRouteStore struct{ db *db.DB }

var _ RouteStore = (*GormRouteStore)(nil)

// NewGormRouteStore returns a RouteStore over d.
func NewGormRouteStore(d *db.DB) *GormRouteStore { return &GormRouteStore{db: d} }

// Routes implements RouteStore.
func (s *GormRouteStore) Routes(ctx context.Context, projectID string) ([]Route, error) {
	var out []Route
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var rows []dbmodels.ModelRoute
		if err := tx.Where("project_id = ? OR project_id IS NULL", projectID).Order("logical, project_id").Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			out = append(out, routeOf(row))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("models: list routes for project %s: %w", projectID, err)
	}
	return out, nil
}

// ReplaceRoutes implements RouteStore.
func (s *GormRouteStore) ReplaceRoutes(ctx context.Context, projectID string, routes []Route) error {
	if projectID == "" {
		return fmt.Errorf("%w: routes are replaced per project", ports.ErrInvalid)
	}
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		if err := tx.Where("project_id = ?", projectID).Delete(&dbmodels.ModelRoute{}).Error; err != nil {
			return err
		}
		for _, r := range routes {
			row := rowOf(r)
			row.ID = ids.New()
			row.ProjectID = &projectID
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("models: replace routes of project %s: %w", projectID, err)
	}
	return nil
}

func routeOf(m dbmodels.ModelRoute) Route {
	r := Route{Logical: m.Logical, Provider: m.Provider, Model: m.Model}
	if m.ProjectID != nil {
		r.ProjectID = *m.ProjectID
	}
	if m.MaxTokens != nil {
		r.MaxTokens = *m.MaxTokens
	}
	if m.Temperature != nil {
		t := float64(*m.Temperature)
		r.Temperature = &t
	}
	if m.PriceInMicrosPer1k != nil {
		r.PriceInMicrosPer1k = *m.PriceInMicrosPer1k
	}
	if m.PriceOutMicrosPer1k != nil {
		r.PriceOutMicrosPer1k = *m.PriceOutMicrosPer1k
	}
	return r
}

func rowOf(r Route) dbmodels.ModelRoute {
	row := dbmodels.ModelRoute{Logical: r.Logical, Provider: r.Provider, Model: r.Model}
	if r.MaxTokens > 0 {
		n := r.MaxTokens
		row.MaxTokens = &n
	}
	if r.Temperature != nil {
		t := float32(*r.Temperature)
		row.Temperature = &t
	}
	in, out := r.PriceInMicrosPer1k, r.PriceOutMicrosPer1k
	row.PriceInMicrosPer1k, row.PriceOutMicrosPer1k = &in, &out
	return row
}
