package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/audit"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// pgUniqueViolation is the SQLSTATE of a unique constraint violation.
const pgUniqueViolation = "23505"

// DBStore is the Store over Postgres. Every call runs through db.WithTenant, so
// row level security keeps it inside the caller's tenant.
type DBStore struct {
	db *db.DB
}

var _ Store = (*DBStore)(nil)

// NewDBStore returns a Store over d.
func NewDBStore(d *db.DB) *DBStore { return &DBStore{db: d} }

// Do implements Store.
func (s *DBStore) Do(ctx context.Context, claims common.Claims, fn func(Tx) error) error {
	return s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		return fn(&gormTx{g: tx, tenant: claims.TenantID})
	})
}

// CreateTenant implements Store. The tenant row is written under its own tenant
// id: row level security accepts an insert only for the tenant of the session,
// and the new tenant is the one that session names.
func (s *DBStore) CreateTenant(ctx context.Context, t Tenant) error {
	err := s.db.WithTenant(ctx, common.Claims{TenantID: t.ID}, func(tx *gorm.DB) error {
		return tx.Create(&models.Tenant{ID: t.ID, Name: t.Name, CreatedAt: t.CreatedAt}).Error
	})
	if isUnique(err) {
		return ErrDuplicateTenant
	}
	return err
}

func isUnique(err error) bool {
	var state interface{ SQLState() string }
	return errors.As(err, &state) && state.SQLState() == pgUniqueViolation
}

type gormTx struct {
	g      *gorm.DB
	tenant string
}

func (t *gormTx) InsertProject(p Project) error {
	row := models.Project{ID: p.ID, TenantID: p.TenantID, Key: p.Key, Name: p.Name, Archived: p.Archived, CreatedAt: p.CreatedAt, Settings: datatypes.JSON(p.Settings)}
	if p.SCMKind != "" {
		row.SCMKind = &p.SCMKind
	}
	if p.TrackerKind != "" {
		row.TrackerKind = &p.TrackerKind
	}
	if err := t.g.Create(&row).Error; err != nil {
		if isUnique(err) {
			return ErrDuplicateKey
		}
		return fmt.Errorf("projects: insert project: %w", err)
	}
	return nil
}

func toProject(r models.Project) Project {
	p := Project{ID: r.ID, TenantID: r.TenantID, Key: r.Key, Name: r.Name, Archived: r.Archived, Settings: json.RawMessage(r.Settings), CreatedAt: r.CreatedAt}
	if r.SCMKind != nil {
		p.SCMKind = *r.SCMKind
	}
	if r.TrackerKind != nil {
		p.TrackerKind = *r.TrackerKind
	}
	return p
}

func (t *gormTx) Project(id string) (Project, error) { return t.one("id = ?", id) }

func (t *gormTx) ProjectByKey(key string) (Project, error) { return t.one("key = ?", key) }

func (t *gormTx) one(cond string, arg any) (Project, error) {
	var r models.Project
	err := t.g.Where(cond, arg).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return Project{}, fmt.Errorf("projects: read project: %w", err)
	}
	return toProject(r), nil
}

func (t *gormTx) Projects(ids []string, cursor string, limit int) ([]Project, error) {
	q := t.g.Model(&models.Project{}).Where("id > ?", cursor)
	if ids != nil {
		if len(ids) == 0 {
			return nil, nil
		}
		q = q.Where("id IN ?", ids)
	}
	var rows []models.Project
	if err := q.Order("id ASC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("projects: list projects: %w", err)
	}
	out := make([]Project, len(rows))
	for i, r := range rows {
		out[i] = toProject(r)
	}
	return out, nil
}

func (t *gormTx) SaveProject(p Project) error {
	var r models.Project
	if err := t.g.Where("id = ?", p.ID).Take(&r).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return fmt.Errorf("projects: read project: %w", err)
	}
	r.Name, r.Archived = p.Name, p.Archived
	if len(p.Settings) > 0 {
		r.Settings = datatypes.JSON(p.Settings)
	}
	if err := t.g.Save(&r).Error; err != nil {
		return fmt.Errorf("projects: save project: %w", err)
	}
	return nil
}

func (t *gormTx) InsertSkills(pins []SkillPin) error {
	if len(pins) == 0 {
		return nil
	}
	rows := make([]models.ProjectSkill, len(pins))
	for i, p := range pins {
		rows[i] = models.ProjectSkill{ID: ids.New(), ProjectID: p.ProjectID, SkillKey: p.SkillKey, Version: p.Version, Enabled: p.Enabled, Origin: p.Origin}
	}
	if err := t.g.Create(&rows).Error; err != nil {
		return fmt.Errorf("projects: insert skills: %w", err)
	}
	return nil
}

func (t *gormTx) InsertEnvironment(e Environment) error {
	caps, err := json.Marshal(e.Capabilities)
	if err != nil {
		return fmt.Errorf("projects: environment capabilities: %w", err)
	}
	row := models.Environment{ID: ids.New(), ProjectID: e.ProjectID, Name: e.Name, Capabilities: datatypes.JSON(caps)}
	if err := t.g.Create(&row).Error; err != nil {
		return fmt.Errorf("projects: insert environment: %w", err)
	}
	return nil
}

func (t *gormTx) InsertConfigRevision(r ConfigRevision) error {
	row := models.ConfigRevision{ID: ids.New(), ProjectID: r.ProjectID, Kind: r.Kind, Body: datatypes.JSON(r.Body)}
	if r.Actor != "" {
		row.Actor = &r.Actor
	}
	if err := t.g.Create(&row).Error; err != nil {
		return fmt.Errorf("projects: insert config revision: %w", err)
	}
	return nil
}

func toMember(r models.ProjectMember) Member {
	return Member{ProjectID: r.ProjectID, Subject: r.Subject, Role: common.Role(r.Role)}
}

func (t *gormTx) Members(projectID string) ([]Member, error) {
	var rows []models.ProjectMember
	if err := t.g.Where("project_id = ?", projectID).Order("subject ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("projects: list members: %w", err)
	}
	out := make([]Member, len(rows))
	for i, r := range rows {
		out[i] = toMember(r)
	}
	return out, nil
}

func (t *gormTx) Member(projectID, subject string) (Member, bool, error) {
	var r models.ProjectMember
	err := t.g.Where("project_id = ? AND subject = ?", projectID, subject).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Member{}, false, nil
	}
	if err != nil {
		return Member{}, false, fmt.Errorf("projects: read member: %w", err)
	}
	return toMember(r), true, nil
}

func (t *gormTx) MemberProjectIDs(subject string) ([]string, error) {
	var out []string
	err := t.g.Model(&models.ProjectMember{}).Where("subject = ?", subject).Order("project_id ASC").Pluck("project_id", &out).Error
	if err != nil {
		return nil, fmt.Errorf("projects: list memberships: %w", err)
	}
	return out, nil
}

func (t *gormTx) InsertMember(m Member) error {
	row := models.ProjectMember{ID: ids.New(), ProjectID: m.ProjectID, Subject: m.Subject, Role: string(m.Role)}
	if err := t.g.Create(&row).Error; err != nil {
		if isUnique(err) {
			return ErrDuplicateMember
		}
		return fmt.Errorf("projects: insert member: %w", err)
	}
	return nil
}

func (t *gormTx) DeleteMember(projectID, subject string) error {
	res := t.g.Where("project_id = ? AND subject = ?", projectID, subject).Delete(&models.ProjectMember{})
	if res.Error != nil {
		return fmt.Errorf("projects: delete member: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (t *gormTx) Tenants(cursor string, limit int) ([]Tenant, error) {
	var rows []models.Tenant
	if err := t.g.Where("id > ?", cursor).Order("id ASC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("projects: list tenants: %w", err)
	}
	out := make([]Tenant, len(rows))
	for i, r := range rows {
		out[i] = Tenant{ID: r.ID, Name: r.Name, CreatedAt: r.CreatedAt}
	}
	return out, nil
}

func (t *gormTx) InsertAudit(e audit.Entry) error { return audit.InsertTx(t.g, e) }

func (t *gormTx) Audit(f audit.Filter) ([]audit.Entry, error) { return audit.ListTx(t.g, t.tenant, f) }
