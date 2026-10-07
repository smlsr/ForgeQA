package voice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/q"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ErrNoClaims is returned when a store call runs without the caller's claims on
// the context. The tenant comes from verified claims only.
var ErrNoClaims = errors.New("voice: no claims on the context")

// GormStore keeps the voice tables in Postgres. Every call runs in one
// WithTenant transaction, so row level security limits it to the caller's
// tenant.
type GormStore struct {
	db     *db.DB
	claims func(context.Context) (common.Claims, bool)
}

var _ Store = (*GormStore)(nil)

// NewGormStore returns the Postgres store. claims reads the caller's claims
// from the request context.
func NewGormStore(d *db.DB, claims func(context.Context) (common.Claims, bool)) *GormStore {
	return &GormStore{db: d, claims: claims}
}

func (s *GormStore) tenant(ctx context.Context, fn func(tx *gorm.DB) error) error {
	c, ok := s.claims(ctx)
	if !ok {
		return ErrNoClaims
	}
	return s.db.WithTenant(ctx, c, fn)
}

// ListScenarios implements Store.
func (s *GormStore) ListScenarios(ctx context.Context, projectID, cursor string, limit int) ([]Scenario, string, error) {
	var rows []models.VoiceScenario
	err := s.tenant(ctx, func(tx *gorm.DB) error {
		return tx.Scopes(q.ByProject(projectID), q.Paginate(cursor, limit)).Find(&rows).Error
	})
	if err != nil {
		return nil, "", err
	}
	page, next := q.Trim(rows, limit, func(r models.VoiceScenario) string { return r.ID })
	out := make([]Scenario, 0, len(page))
	for _, r := range page {
		sc, err := scenarioFromRow(r)
		if err != nil {
			return nil, "", err
		}
		out = append(out, sc)
	}
	return out, next, nil
}

// GetScenario implements Store.
func (s *GormStore) GetScenario(ctx context.Context, projectID, id string) (Scenario, error) {
	var row models.VoiceScenario
	err := s.tenant(ctx, func(tx *gorm.DB) error {
		return tx.Scopes(q.ByProject(projectID)).Where("id = ?", id).Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Scenario{}, fmt.Errorf("%w: scenario %s", ports.ErrNotFound, id)
	}
	if err != nil {
		return Scenario{}, err
	}
	return scenarioFromRow(row)
}

// CreateScenario implements Store.
func (s *GormStore) CreateScenario(ctx context.Context, sc Scenario) error {
	row, err := scenarioToRow(sc)
	if err != nil {
		return err
	}
	return s.tenant(ctx, func(tx *gorm.DB) error { return tx.Create(&row).Error })
}

// UpdateScenario implements Store.
func (s *GormStore) UpdateScenario(ctx context.Context, sc Scenario) error {
	row, err := scenarioToRow(sc)
	if err != nil {
		return err
	}
	err = s.tenant(ctx, func(tx *gorm.DB) error {
		var cur models.VoiceScenario
		if err := tx.Scopes(q.ByProject(sc.ProjectID)).Where("id = ?", sc.ID).Take(&cur).Error; err != nil {
			return err
		}
		return tx.Save(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("%w: scenario %s", ports.ErrNotFound, sc.ID)
	}
	return err
}

// DeleteScenario implements Store.
func (s *GormStore) DeleteScenario(ctx context.Context, projectID, id string) error {
	var affected int64
	err := s.tenant(ctx, func(tx *gorm.DB) error {
		res := tx.Scopes(q.ByProject(projectID)).Where("id = ?", id).Delete(&models.VoiceScenario{})
		affected = res.RowsAffected
		return res.Error
	})
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("%w: scenario %s", ports.ErrNotFound, id)
	}
	return nil
}

// ListRoutes implements Store.
func (s *GormStore) ListRoutes(ctx context.Context, projectID string) ([]Route, error) {
	var rows []models.VoiceRoute
	err := s.tenant(ctx, func(tx *gorm.DB) error {
		return tx.Scopes(q.ByProject(projectID)).Order("id ASC").Find(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	return routesFromRows(rows)
}

// GetRoute implements Store.
func (s *GormStore) GetRoute(ctx context.Context, projectID, dest string) (Route, error) {
	var row models.VoiceRoute
	err := s.tenant(ctx, func(tx *gorm.DB) error {
		return tx.Scopes(q.ByProject(projectID)).Where("dest = ?", dest).Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Route{}, fmt.Errorf("%w: route %s", ports.ErrNotFound, dest)
	}
	if err != nil {
		return Route{}, err
	}
	return routeFromRow(row)
}

// CreateRoute implements Store.
func (s *GormStore) CreateRoute(ctx context.Context, projectID string, r Route) error {
	row, err := routeToRow(projectID, r)
	if err != nil {
		return err
	}
	var affected int64
	err = s.tenant(ctx, func(tx *gorm.DB) error {
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
		affected = res.RowsAffected
		return res.Error
	})
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("%w: route %s", ports.ErrConflict, r.Dest)
	}
	return nil
}

// UpdateRoute implements Store.
func (s *GormStore) UpdateRoute(ctx context.Context, projectID string, r Route) error {
	row, err := routeToRow(projectID, r)
	if err != nil {
		return err
	}
	var affected int64
	err = s.tenant(ctx, func(tx *gorm.DB) error {
		res := tx.Model(&models.VoiceRoute{}).Scopes(q.ByProject(projectID)).Where("dest = ?", r.Dest).Updates(map[string]any{
			"features": row.Features, "languages": row.Languages, "vendors": row.Vendors,
			"required_secrets": row.RequiredSecrets, "enabled_in": row.EnabledIn,
			"cost_class": row.CostClass, "greeting_lead_in_ms": row.GreetingLeadInMs, "notes": row.Notes,
		})
		affected = res.RowsAffected
		return res.Error
	})
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("%w: route %s", ports.ErrNotFound, r.Dest)
	}
	return nil
}

// ListSources implements Store.
func (s *GormStore) ListSources(ctx context.Context, projectID string) ([]Source, error) {
	var rows []models.VoiceArtifactSource
	err := s.tenant(ctx, func(tx *gorm.DB) error {
		return tx.Scopes(q.ByProject(projectID)).Order("id ASC").Find(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	out := make([]Source, 0, len(rows))
	for _, r := range rows {
		src, err := sourceFromRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	return out, nil
}

// CreateSource implements Store.
func (s *GormStore) CreateSource(ctx context.Context, projectID string, src Source) error {
	row, err := sourceToRow(projectID, src)
	if err != nil {
		return err
	}
	var affected int64
	err = s.tenant(ctx, func(tx *gorm.DB) error {
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
		affected = res.RowsAffected
		return res.Error
	})
	if err != nil {
		return err
	}
	if affected == 0 {
		return fmt.Errorf("%w: artifact source %s", ports.ErrConflict, src.Source)
	}
	return nil
}

// Seed implements Store. The insert skips rows that exist, so two racing
// callers leave one copy.
func (s *GormStore) Seed(ctx context.Context, projectID string, routes []Route, sources []Source) (bool, error) {
	seeded := false
	err := s.tenant(ctx, func(tx *gorm.DB) error {
		var nr, ns int64
		if err := tx.Model(&models.VoiceRoute{}).Scopes(q.ByProject(projectID)).Count(&nr).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.VoiceArtifactSource{}).Scopes(q.ByProject(projectID)).Count(&ns).Error; err != nil {
			return err
		}
		if nr > 0 || ns > 0 {
			return nil
		}
		for _, r := range routes {
			row, err := routeToRow(projectID, r)
			if err != nil {
				return err
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
				return err
			}
		}
		for _, src := range sources {
			row, err := sourceToRow(projectID, src)
			if err != nil {
				return err
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
				return err
			}
		}
		seeded = true
		return nil
	})
	return seeded, err
}

func scenarioToRow(sc Scenario) (models.VoiceScenario, error) {
	tl, err := json.Marshal(sc.Timeline)
	if err != nil {
		return models.VoiceScenario{}, fmt.Errorf("voice: encode timeline: %w", err)
	}
	return models.VoiceScenario{
		ID: sc.ID, ProjectID: sc.ProjectID, Name: sc.Name, Timeline: datatypes.JSON(tl),
		Route: &sc.Route, Status: sc.Status,
		WAVKey: nilIfEmpty(sc.WavKey), TemplateKey: nilIfEmpty(sc.TemplateKey), LastRunID: nilIfEmpty(sc.LastRunID),
	}, nil
}

func scenarioFromRow(r models.VoiceScenario) (Scenario, error) {
	var tl common.VoiceScenario
	if err := json.Unmarshal(r.Timeline, &tl); err != nil {
		return Scenario{}, fmt.Errorf("voice: decode timeline of %s: %w", r.ID, err)
	}
	return Scenario{
		ID: r.ID, ProjectID: r.ProjectID, Name: r.Name, Route: deref(r.Route), Status: r.Status,
		WavKey: deref(r.WAVKey), TemplateKey: deref(r.TemplateKey), LastRunID: deref(r.LastRunID), Timeline: tl,
	}, nil
}

func routeToRow(projectID string, r Route) (models.VoiceRoute, error) {
	cols := make([]datatypes.JSON, 5)
	for i, list := range [][]string{r.Features, r.Languages, r.Vendors, r.RequiredSecrets, r.EnabledIn} {
		raw, err := json.Marshal(nonNil(list))
		if err != nil {
			return models.VoiceRoute{}, fmt.Errorf("voice: encode route %s: %w", r.Dest, err)
		}
		cols[i] = raw
	}
	row := models.VoiceRoute{
		ID: common.NewID(), ProjectID: projectID, Dest: r.Dest,
		Features: cols[0], Languages: cols[1], Vendors: cols[2], RequiredSecrets: cols[3], EnabledIn: cols[4],
		CostClass: r.CostClass, Notes: nilIfEmpty(r.Notes),
	}
	if r.GreetingLeadInMs > 0 {
		ms := r.GreetingLeadInMs
		row.GreetingLeadInMs = &ms
	}
	return row, nil
}

func routeFromRow(r models.VoiceRoute) (Route, error) {
	out := Route{Dest: r.Dest, CostClass: r.CostClass, Notes: deref(r.Notes)}
	if r.GreetingLeadInMs != nil {
		out.GreetingLeadInMs = *r.GreetingLeadInMs
	}
	for dst, raw := range map[*[]string]datatypes.JSON{
		&out.Features: r.Features, &out.Languages: r.Languages, &out.Vendors: r.Vendors,
		&out.RequiredSecrets: r.RequiredSecrets, &out.EnabledIn: r.EnabledIn,
	} {
		if err := json.Unmarshal(raw, dst); err != nil {
			return Route{}, fmt.Errorf("voice: decode route %s: %w", r.Dest, err)
		}
	}
	return out, nil
}

func routesFromRows(rows []models.VoiceRoute) ([]Route, error) {
	out := make([]Route, 0, len(rows))
	for _, r := range rows {
		route, err := routeFromRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, route)
	}
	return out, nil
}

func sourceToRow(projectID string, s Source) (models.VoiceArtifactSource, error) {
	fm, err := json.Marshal(nonNilMap(s.FieldMap))
	if err != nil {
		return models.VoiceArtifactSource{}, fmt.Errorf("voice: encode source %s: %w", s.Source, err)
	}
	paths, err := json.Marshal(nonNil(s.WellKnownPaths))
	if err != nil {
		return models.VoiceArtifactSource{}, fmt.Errorf("voice: encode source %s: %w", s.Source, err)
	}
	return models.VoiceArtifactSource{
		ID: common.NewID(), ProjectID: projectID, Source: s.Source, ObjectSuffix: s.ObjectSuffix, Required: s.Required,
		FieldMap: fm, WellKnownPaths: paths, SampleKey: nilIfEmpty(s.SampleKey),
	}, nil
}

func sourceFromRow(r models.VoiceArtifactSource) (Source, error) {
	out := Source{Source: r.Source, ObjectSuffix: r.ObjectSuffix, Required: r.Required, SampleKey: deref(r.SampleKey)}
	if err := json.Unmarshal(r.FieldMap, &out.FieldMap); err != nil {
		return Source{}, fmt.Errorf("voice: decode source %s: %w", r.Source, err)
	}
	if err := json.Unmarshal(r.WellKnownPaths, &out.WellKnownPaths); err != nil {
		return Source{}, fmt.Errorf("voice: decode source %s: %w", r.Source, err)
	}
	return out, nil
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func nonNilMap(in map[string]string) map[string]string {
	if in == nil {
		return map[string]string{}
	}
	return in
}
