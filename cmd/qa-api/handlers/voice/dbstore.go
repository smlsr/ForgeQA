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
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/q"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// DBStore is the Postgres Store. Each call runs in db.WithTenant with the
// claims the Bearer middleware put on ctx, so row level security scopes it.
type DBStore struct{ db *db.DB }

var _ Store = (*DBStore)(nil)

// NewDBStore returns a Store over d.
func NewDBStore(d *db.DB) *DBStore { return &DBStore{db: d} }

func (s *DBStore) tenant(ctx context.Context, fn func(tx *gorm.DB) error) error {
	claims, ok := auth.ClaimsFrom(ctx)
	if !ok {
		return errors.New("voice: no claims on the request context")
	}
	return s.db.WithTenant(ctx, claims, fn)
}

func jsonOf(v any) datatypes.JSON {
	raw, err := json.Marshal(v)
	if err != nil {
		return datatypes.JSON("null")
	}
	return raw
}

func strList(raw datatypes.JSON) []string {
	out := []string{}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = []string{}
	}
	return out
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func scenarioFromRow(row models.VoiceScenario) (Scenario, error) {
	s := Scenario{
		ID: row.ID, Name: row.Name, Route: deref(row.Route), Status: row.Status,
		WavKey: deref(row.WAVKey), TemplateKey: deref(row.TemplateKey), LastRunID: deref(row.LastRunID),
	}
	if err := json.Unmarshal(row.Timeline, &s.Timeline); err != nil {
		return Scenario{}, fmt.Errorf("voice: scenario %s has an unreadable timeline: %w", row.ID, err)
	}
	return s, nil
}

func scenarioRow(projectID string, s Scenario) (models.VoiceScenario, error) {
	body, err := json.Marshal(s.Timeline)
	if err != nil {
		return models.VoiceScenario{}, fmt.Errorf("voice: encode timeline: %w", err)
	}
	return models.VoiceScenario{
		ID: s.ID, ProjectID: projectID, Name: s.Name, Timeline: body,
		LastRunID: ptr(s.LastRunID), Route: ptr(s.Route), WAVKey: ptr(s.WavKey), TemplateKey: ptr(s.TemplateKey), Status: s.Status,
	}, nil
}

// ListScenarios implements Store.
func (s *DBStore) ListScenarios(ctx context.Context, projectID, cursor string, limit int) ([]Scenario, string, error) {
	var rows []models.VoiceScenario
	err := s.tenant(ctx, func(tx *gorm.DB) error {
		return tx.Scopes(q.ByProject(projectID), q.Paginate(cursor, limit)).Find(&rows).Error
	})
	if err != nil {
		return nil, "", err
	}
	rows, next := q.Trim(rows, limit, func(r models.VoiceScenario) string { return r.ID })
	out := make([]Scenario, 0, len(rows))
	for _, r := range rows {
		sc, err := scenarioFromRow(r)
		if err != nil {
			return nil, "", err
		}
		out = append(out, sc)
	}
	return out, next, nil
}

// GetScenario implements Store.
func (s *DBStore) GetScenario(ctx context.Context, projectID, id string) (Scenario, error) {
	var row models.VoiceScenario
	err := s.tenant(ctx, func(tx *gorm.DB) error {
		return tx.Scopes(q.ByProject(projectID)).Where("id = ?", id).Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Scenario{}, ports.ErrNotFound
	}
	if err != nil {
		return Scenario{}, err
	}
	return scenarioFromRow(row)
}

func exists(tx *gorm.DB, model any, projectID, col, val string) (bool, error) {
	var n int64
	err := tx.Model(model).Scopes(q.ByProject(projectID)).Where(col+" = ?", val).Count(&n).Error
	return n > 0, err
}

// CreateScenario implements Store.
func (s *DBStore) CreateScenario(ctx context.Context, projectID string, sc Scenario) error {
	row, err := scenarioRow(projectID, sc)
	if err != nil {
		return err
	}
	return s.tenant(ctx, func(tx *gorm.DB) error {
		var taken int64
		if err := tx.Model(&models.VoiceScenario{}).Where("id = ?", sc.ID).Count(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return ports.ErrConflict
		}
		return tx.Create(&row).Error
	})
}

// UpdateScenario implements Store.
func (s *DBStore) UpdateScenario(ctx context.Context, projectID string, sc Scenario) error {
	row, err := scenarioRow(projectID, sc)
	if err != nil {
		return err
	}
	return s.tenant(ctx, func(tx *gorm.DB) error {
		ok, err := exists(tx, &models.VoiceScenario{}, projectID, "id", sc.ID)
		if err != nil {
			return err
		}
		if !ok {
			return ports.ErrNotFound
		}
		return tx.Select("*").Where("id = ?", sc.ID).Updates(&row).Error
	})
}

// DeleteScenario implements Store.
func (s *DBStore) DeleteScenario(ctx context.Context, projectID, id string) error {
	return s.tenant(ctx, func(tx *gorm.DB) error {
		res := tx.Scopes(q.ByProject(projectID)).Where("id = ?", id).Delete(&models.VoiceScenario{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ports.ErrNotFound
		}
		return nil
	})
}

func routeFromRow(r models.VoiceRoute) Route {
	return Route{
		Dest: r.Dest, Features: strList(r.Features), Languages: strList(r.Languages), Vendors: strList(r.Vendors),
		RequiredSecrets: strList(r.RequiredSecrets), EnabledIn: strList(r.EnabledIn), CostClass: r.CostClass,
		GreetingLeadInMs: r.GreetingLeadInMs, Notes: deref(r.Notes),
	}
}

func routeRow(projectID string, r Route) models.VoiceRoute {
	return models.VoiceRoute{
		ID: common.NewID(), ProjectID: projectID, Dest: r.Dest, Features: jsonOf(nz(r.Features)), Languages: jsonOf(nz(r.Languages)),
		Vendors: jsonOf(nz(r.Vendors)), RequiredSecrets: jsonOf(nz(r.RequiredSecrets)), EnabledIn: jsonOf(nz(r.EnabledIn)),
		CostClass: r.CostClass, GreetingLeadInMs: r.GreetingLeadInMs, Notes: ptr(r.Notes),
	}
}

func nz(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// ListRoutes implements Store.
func (s *DBStore) ListRoutes(ctx context.Context, projectID string) ([]Route, error) {
	var rows []models.VoiceRoute
	err := s.tenant(ctx, func(tx *gorm.DB) error {
		return tx.Scopes(q.ByProject(projectID)).Order("dest ASC").Find(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	out := make([]Route, 0, len(rows))
	for _, r := range rows {
		out = append(out, routeFromRow(r))
	}
	return out, nil
}

// CreateRoute implements Store.
func (s *DBStore) CreateRoute(ctx context.Context, projectID string, r Route) error {
	return s.tenant(ctx, func(tx *gorm.DB) error {
		taken, err := exists(tx, &models.VoiceRoute{}, projectID, "dest", r.Dest)
		if err != nil {
			return err
		}
		if taken {
			return ports.ErrConflict
		}
		row := routeRow(projectID, r)
		return tx.Create(&row).Error
	})
}

// UpdateRoute implements Store.
func (s *DBStore) UpdateRoute(ctx context.Context, projectID string, r Route) error {
	return s.tenant(ctx, func(tx *gorm.DB) error {
		row := routeRow(projectID, r)
		res := tx.Model(&models.VoiceRoute{}).Scopes(q.ByProject(projectID)).Where("dest = ?", r.Dest).
			Select("features", "languages", "vendors", "required_secrets", "enabled_in", "cost_class", "greeting_lead_in_ms", "notes").
			Updates(&row)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ports.ErrNotFound
		}
		return nil
	})
}

func sourceFromRow(r models.VoiceArtifactSource) (ArtifactSource, error) {
	a := ArtifactSource{
		Source: r.Source, ObjectSuffix: r.ObjectSuffix, Required: r.Required, SampleKey: deref(r.SampleKey),
		FieldMap: map[string]string{}, WellKnownPaths: []WellKnownPath{},
	}
	if err := json.Unmarshal(r.FieldMap, &a.FieldMap); err != nil {
		return ArtifactSource{}, fmt.Errorf("voice: source %s has an unreadable field map: %w", r.Source, err)
	}
	if err := json.Unmarshal(r.WellKnownPaths, &a.WellKnownPaths); err != nil {
		return ArtifactSource{}, fmt.Errorf("voice: source %s has unreadable well-known paths: %w", r.Source, err)
	}
	if a.FieldMap == nil {
		a.FieldMap = map[string]string{}
	}
	if a.WellKnownPaths == nil {
		a.WellKnownPaths = []WellKnownPath{}
	}
	return a, nil
}

func sourceRow(projectID string, a ArtifactSource) models.VoiceArtifactSource {
	fm := a.FieldMap
	if fm == nil {
		fm = map[string]string{}
	}
	paths := a.WellKnownPaths
	if paths == nil {
		paths = []WellKnownPath{}
	}
	return models.VoiceArtifactSource{
		ID: common.NewID(), ProjectID: projectID, Source: a.Source, ObjectSuffix: a.ObjectSuffix, Required: a.Required,
		FieldMap: jsonOf(fm), WellKnownPaths: jsonOf(paths), SampleKey: ptr(a.SampleKey),
	}
}

// ListArtifactSources implements Store.
func (s *DBStore) ListArtifactSources(ctx context.Context, projectID string) ([]ArtifactSource, error) {
	var rows []models.VoiceArtifactSource
	err := s.tenant(ctx, func(tx *gorm.DB) error {
		return tx.Scopes(q.ByProject(projectID)).Order("source ASC").Find(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	out := make([]ArtifactSource, 0, len(rows))
	for _, r := range rows {
		a, err := sourceFromRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// CreateArtifactSource implements Store.
func (s *DBStore) CreateArtifactSource(ctx context.Context, projectID string, a ArtifactSource) error {
	return s.tenant(ctx, func(tx *gorm.DB) error {
		taken, err := exists(tx, &models.VoiceArtifactSource{}, projectID, "source", a.Source)
		if err != nil {
			return err
		}
		if taken {
			return ports.ErrConflict
		}
		row := sourceRow(projectID, a)
		return tx.Create(&row).Error
	})
}

// SeedCatalog implements Store. Two requests that enable the skill at the same
// time both try to seed; ON CONFLICT DO NOTHING on (project_id, dest) and
// (project_id, source) makes the second one a no-op.
func (s *DBStore) SeedCatalog(ctx context.Context, projectID string, routes []Route, sources []ArtifactSource) (bool, error) {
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
			row := routeRow(projectID, r)
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
				return err
			}
		}
		for _, a := range sources {
			row := sourceRow(projectID, a)
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
				return err
			}
		}
		seeded = true
		return nil
	})
	return seeded, err
}
