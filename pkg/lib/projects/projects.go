package projects

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/audit"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/seed"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Audit actions written by this package.
const (
	ActionProjectCreated = "project.created"
	ActionProjectUpdated = "project.updated"
	ActionProjectArchive = "project.archived"
	ActionMemberAdded    = "project.member_added"
	ActionMemberRemoved  = "project.member_removed"
	ActionTenantCreated  = "tenant.created"
)

const (
	// KindQA is the qa_config_revisions kind of the project configuration (qa.yaml).
	KindQA = "qa"
	// DefaultEnvironment is the environment every project starts with.
	DefaultEnvironment = "local-compose"

	maxNameLen = 200
	keyPattern = `^[A-Z][A-Z0-9]{1,9}$`

	skillVersion = "1.0.0"
	skillOrigin  = "bundled"
)

var keyRE = regexp.MustCompile(keyPattern)

// Project is a project as the API returns it.
type Project struct {
	// ID is the project id.
	ID string `json:"id"`
	// TenantID is the tenant that owns the project, always the caller's.
	TenantID string `json:"tenantId"`
	// Key is the short upper case key, unique per tenant.
	Key string `json:"key"`
	// Name is the display name.
	Name string `json:"name"`
	// Archived is true once the project was archived; an archived project rejects new runs.
	Archived bool `json:"archived"`
	// SCMKind is the source-control connector kind, when set.
	SCMKind *string `json:"scmKind,omitempty"`
	// TrackerKind is the issue-tracker connector kind, when set.
	TrackerKind *string `json:"trackerKind,omitempty"`
	// Settings is the project configuration (qa.yaml) document.
	Settings json.RawMessage `json:"settings,omitempty"`
	// CreatedAt is when the project was created.
	CreatedAt time.Time `json:"createdAt"`
}

// Page is the page request of a list.
type Page struct {
	// Limit is the page size.
	Limit int
	// Cursor is the opaque cursor of the previous page.
	Cursor string
}

// Service holds the project logic over one database.
type Service struct {
	db       *db.DB
	basePack []string
}

// Option changes a Service.
type Option func(*Service)

// WithBasePack sets the skill keys cloned into a project whose settings name
// none (skills.basePack). The default is seed.DefaultBasePack.
func WithBasePack(keys []string) Option {
	return func(s *Service) { s.basePack = slices.Clone(keys) }
}

// New returns a Service over d.
func New(d *db.DB, opts ...Option) *Service {
	s := &Service{db: d, basePack: slices.Clone(seed.DefaultBasePack)}
	for _, o := range opts {
		o(s)
	}
	return s
}

// CreateInput is the body of POST /v1/projects. The tenant is not part of it.
type CreateInput struct {
	// Key must match ^[A-Z][A-Z0-9]{1,9}$.
	Key string `json:"key"`
	// Name is the display name.
	Name string `json:"name"`
	// SCMKind is an optional common.ScmKind.
	SCMKind string `json:"scmKind"`
	// TrackerKind is an optional common.TrackerKind.
	TrackerKind string `json:"trackerKind"`
	// Settings is an optional project configuration object.
	Settings json.RawMessage `json:"settings"`
}

// Create makes a project in the tenant of claims, clones the base skill pack
// into qa_project_skills, adds the local-compose environment, writes the first
// qa config revision and records project.created, all in one transaction.
// A key already used in the tenant is 409 conflict; an invalid key, name,
// connector kind or settings document is 422.
func (s *Service) Create(ctx context.Context, claims common.Claims, in CreateInput) (Project, error) {
	in.Name = strings.TrimSpace(in.Name)
	if err := validateCreate(in); err != nil {
		return Project{}, err
	}
	settings, pack, err := effectiveSettings(in.Settings, s.basePack)
	if err != nil {
		return Project{}, err
	}
	row := models.Project{
		ID:       ids.NewPrefixed("p"),
		TenantID: claims.TenantID,
		Key:      in.Key,
		Name:     in.Name,
		Settings: settings,
	}
	if claims.SubTenantID != "" {
		row.SubtenantID = &claims.SubTenantID
	}
	if in.SCMKind != "" {
		row.SCMKind = &in.SCMKind
	}
	if in.TrackerKind != "" {
		row.TrackerKind = &in.TrackerKind
	}

	err = s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			if uniqueViolation(err) {
				return httpx.Conflict("a project with this key already exists in the tenant")
			}
			return schemaViolation(err)
		}
		if err := cloneBasePack(tx, row.ID, pack); err != nil {
			return err
		}
		if err := createEnvironment(tx, row.ID); err != nil {
			return err
		}
		if err := writeRevision(tx, row.ID, claims.Subject, settings); err != nil {
			return err
		}
		payload := map[string]any{"key": row.Key, "name": row.Name, "skills": len(pack)}
		return audit.Record(auditCtx(ctx, tx, claims, row.ID), ActionProjectCreated, payload)
	})
	if err != nil {
		return Project{}, err
	}
	return toProject(row), nil
}

func validateCreate(in CreateInput) error {
	switch {
	case !keyRE.MatchString(in.Key):
		return httpx.Unprocessable("key must match " + keyPattern)
	case in.Name == "" || utf8.RuneCountInString(in.Name) > maxNameLen:
		return httpx.Unprocessable(fmt.Sprintf("name is required and at most %d characters", maxNameLen))
	case in.SCMKind != "" && !common.ScmKind(in.SCMKind).Valid():
		return httpx.Unprocessable("scmKind is not a known source-control kind")
	case in.TrackerKind != "" && !common.TrackerKind(in.TrackerKind).Valid():
		return httpx.Unprocessable("trackerKind is not a known tracker kind")
	}
	return nil
}

// effectiveSettings returns the settings document to store and the skill keys
// it names. When the document has no skills.basePack and fallback is not nil,
// fallback is written into it, so the first config revision records what was
// cloned; a nil fallback leaves the document as the caller wrote it.
func effectiveSettings(raw json.RawMessage, fallback []string) (datatypes.JSON, []string, error) {
	doc := map[string]any{}
	if t := strings.TrimSpace(string(raw)); t != "" && t != "null" {
		if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
			return nil, nil, httpx.Unprocessable("settings must be a JSON object")
		}
	}
	skills, _ := doc["skills"].(map[string]any)
	if doc["skills"] != nil && skills == nil {
		return nil, nil, httpx.Unprocessable("settings.skills must be an object")
	}
	var pack []string
	if named, ok := skills["basePack"]; ok {
		list, ok := named.([]any)
		if !ok {
			return nil, nil, httpx.Unprocessable("settings.skills.basePack must be a list of skill keys")
		}
		for _, k := range list {
			key, ok := k.(string)
			if !ok || key == "" {
				return nil, nil, httpx.Unprocessable("settings.skills.basePack must be a list of skill keys")
			}
			pack = append(pack, key)
		}
	} else {
		pack = slices.Clone(fallback)
	}
	pack = dedupe(pack)
	if _, named := skills["basePack"]; named || fallback != nil {
		if skills == nil {
			skills = map[string]any{}
			doc["skills"] = skills
		}
		skills["basePack"] = pack
	}
	body, err := json.Marshal(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("projects: encode settings: %w", err)
	}
	return datatypes.JSON(body), pack, nil
}

func dedupe(keys []string) []string {
	seen := make(map[string]bool, len(keys))
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// cloneBasePack inserts one enabled qa_project_skills row per skill key. The
// skills registry (K-001) is not on main yet, so the rows carry the bundled
// version the seed script writes.
func cloneBasePack(tx *gorm.DB, projectID string, pack []string) error {
	if len(pack) == 0 {
		return nil
	}
	rows := make([]models.ProjectSkill, len(pack))
	for i, key := range pack {
		rows[i] = models.ProjectSkill{
			ID: ids.New(), ProjectID: projectID, SkillKey: key,
			Version: skillVersion, Enabled: true, Origin: skillOrigin,
		}
	}
	if err := tx.Create(&rows).Error; err != nil {
		return fmt.Errorf("projects: clone base pack: %w", err)
	}
	return nil
}

func createEnvironment(tx *gorm.DB, projectID string) error {
	env := models.Environment{
		ID: ids.New(), ProjectID: projectID, Name: DefaultEnvironment,
		Capabilities: datatypes.JSON(`[]`), SecretRefs: datatypes.JSON(`[]`),
	}
	if err := tx.Create(&env).Error; err != nil {
		return fmt.Errorf("projects: create environment: %w", err)
	}
	return nil
}

func writeRevision(tx *gorm.DB, projectID, actor string, body datatypes.JSON) error {
	rev := models.ConfigRevision{ID: ids.New(), ProjectID: projectID, Kind: KindQA, Body: body}
	if actor != "" {
		rev.Actor = &actor
	}
	if err := tx.Create(&rev).Error; err != nil {
		return fmt.Errorf("projects: write config revision: %w", err)
	}
	return nil
}

// auditCtx is the context audit.Record needs inside the write transaction tx:
// the claims, the project of the row, and tx itself.
func auditCtx(ctx context.Context, tx *gorm.DB, claims common.Claims, projectID string) context.Context {
	ctx = auth.WithClaims(ctx, claims)
	if projectID != "" {
		ctx = auth.WithProject(ctx, projectID)
	}
	return audit.WithTx(ctx, tx)
}

func toProject(m models.Project) Project {
	p := Project{
		ID: m.ID, TenantID: m.TenantID, Key: m.Key, Name: m.Name, Archived: m.Archived,
		SCMKind: m.SCMKind, TrackerKind: m.TrackerKind, CreatedAt: m.CreatedAt,
	}
	if len(m.Settings) > 0 {
		p.Settings = json.RawMessage(m.Settings)
	}
	return p
}

func isAdmin(claims common.Claims) bool {
	return claims.HasRole(common.RoleTenantAdmin) || claims.HasRole(common.RolePlatformAdmin)
}

// AccessibleProjectIDs returns the projects claims.Subject belongs to: the
// ids in the token plus the qa_project_members rows of the subject. It is the
// membership rule of auth.Project, as a list.
func (s *Service) AccessibleProjectIDs(ctx context.Context, claims common.Claims) ([]string, error) {
	set := make(map[string]bool, len(claims.ProjectIDs))
	for _, id := range claims.ProjectIDs {
		set[id] = true
	}
	var member []string
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		return tx.Model(&models.ProjectMember{}).Where("subject = ?", claims.Subject).Pluck("project_id", &member).Error
	})
	if err != nil {
		return nil, fmt.Errorf("projects: list memberships: %w", err)
	}
	for _, id := range member {
		set[id] = true
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	slices.Sort(out)
	return out, nil
}

// List returns one page of the projects the caller may see, ordered by key,
// and the cursor of the next page ("" on the last). tenant_admin and
// platform_admin see every project of the tenant; any other caller sees the
// projects in the token or with a membership row.
func (s *Service) List(ctx context.Context, claims common.Claims, page Page) ([]Project, string, error) {
	after, err := decodeKeyCursor(page.Cursor)
	if err != nil {
		return nil, "", err
	}
	var accessible []string
	if !isAdmin(claims) {
		if accessible, err = s.AccessibleProjectIDs(ctx, claims); err != nil {
			return nil, "", err
		}
	}
	var rows []models.Project
	err = s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		q := tx.Model(&models.Project{})
		if !isAdmin(claims) {
			if len(accessible) == 0 {
				return nil
			}
			q = q.Where("id IN ?", accessible)
		}
		if after != "" {
			q = q.Where("key > ?", after)
		}
		return q.Order("key ASC").Limit(page.Limit + 1).Find(&rows).Error
	})
	if err != nil {
		return nil, "", fmt.Errorf("projects: list: %w", err)
	}
	next := ""
	if len(rows) > page.Limit {
		rows = rows[:page.Limit]
		next = base64.RawURLEncoding.EncodeToString([]byte(rows[len(rows)-1].Key))
	}
	out := make([]Project, len(rows))
	for i, r := range rows {
		out[i] = toProject(r)
	}
	return out, next, nil
}

func decodeKeyCursor(c string) (string, error) {
	if c == "" {
		return "", nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil || len(raw) == 0 {
		return "", httpx.BadRequest("cursor is not valid")
	}
	return string(raw), nil
}

// Get returns one project of the caller's tenant; any other id is 404.
func (s *Service) Get(ctx context.Context, claims common.Claims, id string) (Project, error) {
	var row models.Project
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		var err error
		row, err = loadProject(tx, id, false)
		return err
	})
	if err != nil {
		return Project{}, err
	}
	return toProject(row), nil
}

func loadProject(tx *gorm.DB, id string, lock bool) (models.Project, error) {
	var row models.Project
	q := tx.Where("id = ?", id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, errProjectNotFound()
	}
	if err != nil {
		return row, fmt.Errorf("projects: load project: %w", err)
	}
	return row, nil
}

// UpdateInput is the body of PUT /v1/projects/{id}: a nil field is left as it is.
type UpdateInput struct {
	// Name replaces the display name.
	Name *string `json:"name"`
	// Settings replaces the project configuration and writes a new qa revision.
	Settings json.RawMessage `json:"settings"`
}

// Update changes the name and the settings of a project. New settings are
// checked against the project-config schema (422 when they do not match), stored
// and written as a new qa_config_revisions row; the change is audited as
// project.updated with the names of the fields, never their content.
func (s *Service) Update(ctx context.Context, claims common.Claims, id string, in UpdateInput) (Project, error) {
	hasSettings := len(in.Settings) > 0 && strings.TrimSpace(string(in.Settings)) != "null"
	if in.Name == nil && !hasSettings {
		return Project{}, httpx.Unprocessable("name or settings is required")
	}
	var name string
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" || utf8.RuneCountInString(name) > maxNameLen {
			return Project{}, httpx.Unprocessable(fmt.Sprintf("name is required and at most %d characters", maxNameLen))
		}
	}
	var settings datatypes.JSON
	if hasSettings {
		var err error
		if settings, _, err = effectiveSettings(in.Settings, nil); err != nil {
			return Project{}, err
		}
	}

	var row models.Project
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		var err error
		if row, err = loadProject(tx, id, true); err != nil {
			return err
		}
		var changed []string
		if in.Name != nil {
			row.Name = name
			changed = append(changed, "name")
		}
		if hasSettings {
			row.Settings = settings
			changed = append(changed, "settings")
		}
		if err := tx.Save(&row).Error; err != nil {
			return schemaViolation(err)
		}
		if hasSettings {
			if err := writeRevision(tx, row.ID, claims.Subject, settings); err != nil {
				return err
			}
		}
		return audit.Record(auditCtx(ctx, tx, claims, row.ID), ActionProjectUpdated, map[string]any{"fields": changed})
	})
	if err != nil {
		return Project{}, err
	}
	return toProject(row), nil
}

// Archive marks a project archived. It is idempotent: archiving an archived
// project answers the same project and writes no second audit row.
func (s *Service) Archive(ctx context.Context, claims common.Claims, id string) (Project, error) {
	var row models.Project
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		var err error
		if row, err = loadProject(tx, id, true); err != nil {
			return err
		}
		if row.Archived {
			return nil
		}
		if err := tx.Model(&models.Project{}).Where("id = ?", id).Update("archived", true).Error; err != nil {
			return fmt.Errorf("projects: archive: %w", err)
		}
		row.Archived = true
		return audit.Record(auditCtx(ctx, tx, claims, id), ActionProjectArchive, map[string]any{"key": row.Key})
	})
	if err != nil {
		return Project{}, err
	}
	return toProject(row), nil
}

// AssertActive returns nil when the project exists and is not archived, 404
// when tx cannot see it and the 409 ErrArchived answer when it is archived. A
// start-run handler calls it with the transaction it already holds.
func AssertActive(tx *gorm.DB, projectID string) error {
	var archived []bool
	err := tx.Model(&models.Project{}).Where("id = ?", projectID).Limit(1).Pluck("archived", &archived).Error
	switch {
	case err != nil:
		return fmt.Errorf("projects: check active: %w", err)
	case len(archived) == 0:
		return errProjectNotFound()
	case archived[0]:
		return ErrArchived()
	}
	return nil
}
