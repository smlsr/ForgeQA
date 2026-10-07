package projects

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/audit"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/seed"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

const (
	maxNameLen    = 200
	maxSubjectLen = 200
	maxKindLen    = 64
)

// Service is the logic behind the projects, members, tenants and audit routes.
// Every method reads the caller from the claims on ctx and returns an
// *httpx.Error for anything the client caused, so a handler passes the error
// to httpx.WriteErr unchanged.
type Service struct {
	store    Store
	basePack []string
	now      func() time.Time
}

// Option changes a Service.
type Option func(*Service)

// WithBasePack sets the skill keys cloned into a project whose settings name no
// skills.basePack. The default is the base pack of FORGEQA/spec/SKILLS.md.
func WithBasePack(keys []string) Option {
	return func(s *Service) { s.basePack = slices.Clone(keys) }
}

// WithClock replaces time.Now, for tests.
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// NewService returns a Service over store.
func NewService(store Store, opts ...Option) *Service {
	s := &Service{store: store, basePack: slices.Clone(seed.DefaultBasePack), now: time.Now}
	for _, o := range opts {
		o(s)
	}
	return s
}

func (s *Service) claims(ctx context.Context) (common.Claims, error) {
	c, ok := auth.ClaimsFrom(ctx)
	if !ok {
		return common.Claims{}, httpx.Unauthorized("authentication required")
	}
	return c, nil
}

func isAdmin(c common.Claims) bool {
	return c.HasRole(common.RoleTenantAdmin) || c.HasRole(common.RolePlatformAdmin)
}

func errNotFound() *httpx.Error  { return httpx.NotFound("project not found") }
func errForbidden() *httpx.Error { return httpx.Forbidden("the token does not grant this project") }

// canAccess reports whether the caller may act in projectID, with the rule of
// auth.Project: an administrator, a token that lists the project, or a member.
func canAccess(tx Tx, c common.Claims, projectID string) (bool, error) {
	if isAdmin(c) || slices.Contains(c.ProjectIDs, projectID) {
		return true, nil
	}
	_, ok, err := tx.Member(projectID, c.Subject)
	return ok, err
}

// accessible returns the project when it exists in the caller's tenant and the
// caller may act in it: ErrNotFound-shaped 404 otherwise, 403 for a project of
// the tenant the caller has no access to.
func accessible(tx Tx, c common.Claims, id string) (Project, error) {
	p, err := tx.Project(id)
	if errors.Is(err, ErrNotFound) {
		return Project{}, errNotFound()
	}
	if err != nil {
		return Project{}, err
	}
	ok, err := canAccess(tx, c, id)
	if err != nil {
		return Project{}, err
	}
	if !ok {
		return Project{}, errForbidden()
	}
	return p, nil
}

// effectiveSettings validates the settings document of a request and, for a new
// project, fills skills.basePack from the defaults when the document names none.
func (s *Service) effectiveSettings(raw json.RawMessage, fillPack bool) (doc json.RawMessage, pack []string, err error) {
	obj := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, nil, httpx.Unprocessable("settings must be a JSON object")
		}
	}
	if fillPack {
		skills, _ := obj["skills"].(map[string]any)
		if skills == nil {
			skills = map[string]any{}
		}
		if _, ok := skills["basePack"]; !ok {
			skills["basePack"] = s.basePack
		}
		obj["skills"] = skills
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return nil, nil, httpx.Unprocessable("settings could not be encoded")
	}
	if err := jsonschema.Validate("project-config", out); err != nil {
		return nil, nil, httpx.Unprocessable("settings do not match the project configuration schema: " + err.Error())
	}
	if fillPack {
		var cfg common.ProjectConfig
		if err := json.Unmarshal(out, &cfg); err != nil || cfg.Skills == nil {
			return nil, nil, httpx.Unprocessable("settings.skills.basePack must be a list of skill keys")
		}
		pack = dedupe(cfg.Skills.BasePack)
	}
	return out, pack, nil
}

func dedupe(keys []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, k := range keys {
		if k = strings.TrimSpace(k); k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// Create makes a project in the caller's tenant: the project row, the base skill
// pack, the local-compose environment, the first qa configuration revision, the
// creator as project_admin member and the project.created audit row, in one
// transaction. replayed is true when an earlier request with the same
// Idempotency-Key made this project, which is then returned unchanged.
func (s *Service) Create(ctx context.Context, in CreateInput) (p Project, replayed bool, err error) {
	c, err := s.claims(ctx)
	if err != nil {
		return Project{}, false, err
	}
	name := strings.TrimSpace(in.Name)
	switch {
	case !keyPattern.MatchString(in.Key):
		return Project{}, false, httpx.Unprocessable("key must match ^[A-Z][A-Z0-9]{1,9}$")
	case name == "" || len(name) > maxNameLen:
		return Project{}, false, httpx.Unprocessable("name is required and at most 200 characters")
	case len(in.SCMKind) > maxKindLen || len(in.TrackerKind) > maxKindLen:
		return Project{}, false, httpx.Unprocessable("scmKind and trackerKind are at most 64 characters")
	}
	settings, pack, err := s.effectiveSettings(in.Settings, true)
	if err != nil {
		return Project{}, false, err
	}
	p = Project{
		ID: ids.NewPrefixed("p"), TenantID: c.TenantID, Key: in.Key, Name: name,
		SCMKind: in.SCMKind, TrackerKind: in.TrackerKind, Settings: settings, CreatedAt: s.now().UTC(),
	}
	err = s.store.Do(ctx, c, func(tx Tx) error {
		existing, err := tx.ProjectByKey(in.Key)
		switch {
		case err == nil:
			if prior, ok, err := s.priorCreate(tx, c, existing, in, name); err != nil {
				return err
			} else if ok {
				p, replayed = prior, true
				return nil
			}
			return httpx.Conflict("a project with this key already exists in the tenant")
		case !errors.Is(err, ErrNotFound):
			return err
		}
		if err := tx.InsertProject(p); err != nil {
			if errors.Is(err, ErrDuplicateKey) {
				return httpx.Conflict("a project with this key already exists in the tenant")
			}
			return err
		}
		pins := make([]SkillPin, len(pack))
		for i, k := range pack {
			pins[i] = SkillPin{ProjectID: p.ID, SkillKey: k, Version: basePackVersion, Enabled: true, Origin: basePackOrigin}
		}
		if err := tx.InsertSkills(pins); err != nil {
			return err
		}
		if err := tx.InsertEnvironment(Environment{ProjectID: p.ID, Name: DefaultEnvironment, Capabilities: []string{"docker", "redis", "db", "browser"}}); err != nil {
			return err
		}
		if err := tx.InsertConfigRevision(ConfigRevision{ProjectID: p.ID, Kind: KindQA, Body: settings, Actor: c.Subject}); err != nil {
			return err
		}
		if c.Subject != "" {
			if err := tx.InsertMember(Member{ProjectID: p.ID, Subject: c.Subject, Role: common.RoleProjectAdmin}); err != nil {
				return err
			}
		}
		payload := map[string]any{"key": p.Key, "name": p.Name, "skills": len(pins)}
		if in.IdempotencyKey != "" {
			payload["idempotencyKey"] = in.IdempotencyKey
		}
		return s.record(ctx, tx, ActionProjectCreated, payload, p.ID)
	})
	if err != nil {
		return Project{}, false, err
	}
	return p, replayed, nil
}

// priorCreate reports whether existing is the project an earlier request with
// the same Idempotency-Key, actor and name made.
func (s *Service) priorCreate(tx Tx, c common.Claims, existing Project, in CreateInput, name string) (Project, bool, error) {
	if in.IdempotencyKey == "" || existing.Name != name {
		return Project{}, false, nil
	}
	rows, err := tx.Audit(audit.Filter{Action: ActionProjectCreated, Actor: c.Subject, ProjectIDs: []string{existing.ID}, Limit: 1})
	if err != nil {
		return Project{}, false, err
	}
	for _, e := range rows {
		if e.Payload["idempotencyKey"] == in.IdempotencyKey {
			return existing, true, nil
		}
	}
	return Project{}, false, nil
}

// record builds an audit entry for the caller on ctx and inserts it in tx.
func (s *Service) record(ctx context.Context, tx Tx, action string, payload map[string]any, projectID string) error {
	var opts []audit.Option
	if projectID != "" {
		opts = append(opts, audit.ForProject(projectID))
	}
	e, err := audit.NewEntry(ctx, action, payload, opts...)
	if err != nil {
		return err
	}
	return tx.InsertAudit(e)
}

// List returns one page of the projects the caller may see: every project of the
// tenant for tenant_admin and platform_admin, otherwise the projects the token
// lists plus those the caller is a member of. next is "" on the last page.
func (s *Service) List(ctx context.Context, cursor string, limit int) (items []Project, next string, err error) {
	c, err := s.claims(ctx)
	if err != nil {
		return nil, "", err
	}
	limit = pageSize(limit)
	var rows []Project
	err = s.store.Do(ctx, c, func(tx Tx) error {
		var visible []string
		if !isAdmin(c) {
			var err error
			if visible, err = visibleProjects(tx, c); err != nil {
				return err
			}
		}
		var err error
		rows, err = tx.Projects(visible, cursor, limit)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	items, next = trim(rows, limit, func(p Project) string { return p.ID })
	return items, next, nil
}

// visibleProjects is the non-nil list of project ids a non-administrator may see.
func visibleProjects(tx Tx, c common.Claims) ([]string, error) {
	member, err := tx.MemberProjectIDs(c.Subject)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(c.ProjectIDs)
	for _, id := range member {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}

// Get returns one project. A project the caller's tenant does not hold is a 404
// that names nothing; a project of the tenant the caller has no access to is 403.
func (s *Service) Get(ctx context.Context, id string) (Project, error) {
	c, err := s.claims(ctx)
	if err != nil {
		return Project{}, err
	}
	var p Project
	err = s.store.Do(ctx, c, func(tx Tx) error {
		var err error
		p, err = accessible(tx, c, id)
		return err
	})
	return p, err
}

// AssertActive returns 409 {code:archived} when the project is archived, so run
// start refuses new runs; an unknown project is 404.
func (s *Service) AssertActive(ctx context.Context, id string) error {
	c, err := s.claims(ctx)
	if err != nil {
		return err
	}
	return s.store.Do(ctx, c, func(tx Tx) error {
		p, err := accessible(tx, c, id)
		if err != nil {
			return err
		}
		return AssertActive(p)
	})
}

// Update changes the name and the settings of a project. New settings are
// validated, stored on the project and written as a new qa configuration
// revision.
func (s *Service) Update(ctx context.Context, id string, in UpdateInput) (Project, error) {
	c, err := s.claims(ctx)
	if err != nil {
		return Project{}, err
	}
	var name string
	if in.Name != nil {
		if name = strings.TrimSpace(*in.Name); name == "" || len(name) > maxNameLen {
			return Project{}, httpx.Unprocessable("name must be 1 to 200 characters")
		}
	}
	var settings json.RawMessage
	if len(in.Settings) > 0 {
		if settings, _, err = s.effectiveSettings(in.Settings, false); err != nil {
			return Project{}, err
		}
	}
	if in.Name == nil && settings == nil {
		return Project{}, httpx.Unprocessable("name or settings is required")
	}
	var p Project
	err = s.store.Do(ctx, c, func(tx Tx) error {
		var err error
		if p, err = accessible(tx, c, id); err != nil {
			return err
		}
		changed := []string{}
		if in.Name != nil {
			p.Name = name
			changed = append(changed, "name")
		}
		if settings != nil {
			p.Settings = settings
			changed = append(changed, "settings")
		}
		if err := tx.SaveProject(p); err != nil {
			return err
		}
		if settings != nil {
			if err := tx.InsertConfigRevision(ConfigRevision{ProjectID: p.ID, Kind: KindQA, Body: settings, Actor: c.Subject}); err != nil {
				return err
			}
		}
		return s.record(ctx, tx, ActionProjectUpdated, map[string]any{"fields": changed}, p.ID)
	})
	return p, err
}

// Archive archives a project. Archiving twice changes and records nothing.
func (s *Service) Archive(ctx context.Context, id string) (Project, error) {
	c, err := s.claims(ctx)
	if err != nil {
		return Project{}, err
	}
	var p Project
	err = s.store.Do(ctx, c, func(tx Tx) error {
		var err error
		if p, err = accessible(tx, c, id); err != nil {
			return err
		}
		if p.Archived {
			return nil
		}
		p.Archived = true
		if err := tx.SaveProject(p); err != nil {
			return err
		}
		return s.record(ctx, tx, ActionProjectArchive, map[string]any{"key": p.Key}, p.ID)
	})
	return p, err
}

// Members lists the members of a project.
func (s *Service) Members(ctx context.Context, projectID string) ([]Member, error) {
	c, err := s.claims(ctx)
	if err != nil {
		return nil, err
	}
	var out []Member
	err = s.store.Do(ctx, c, func(tx Tx) error {
		if _, err := accessible(tx, c, projectID); err != nil {
			return err
		}
		var err error
		out, err = tx.Members(projectID)
		return err
	})
	if out == nil {
		out = []Member{}
	}
	return out, err
}

// AddMember makes a subject a member with a role. A subject that is a member
// already is a 409.
func (s *Service) AddMember(ctx context.Context, projectID string, in MemberInput) (Member, error) {
	c, err := s.claims(ctx)
	if err != nil {
		return Member{}, err
	}
	subject := strings.TrimSpace(in.Subject)
	switch {
	case subject == "" || len(subject) > maxSubjectLen:
		return Member{}, httpx.Unprocessable("subject is required and at most 200 characters")
	case !slices.Contains(MemberRoles, in.Role):
		return Member{}, httpx.Unprocessable("role must be project_admin, qa, approver or viewer")
	}
	m := Member{ProjectID: projectID, Subject: subject, Role: in.Role}
	err = s.store.Do(ctx, c, func(tx Tx) error {
		if _, err := accessible(tx, c, projectID); err != nil {
			return err
		}
		if err := tx.InsertMember(m); err != nil {
			if errors.Is(err, ErrDuplicateMember) {
				return httpx.Conflict("the subject is already a member of the project")
			}
			return err
		}
		return s.record(ctx, tx, ActionMemberAdded, map[string]any{"subject": subject, "role": string(in.Role)}, projectID)
	})
	return m, err
}

// RemoveMember removes a member. The last project_admin cannot be removed.
func (s *Service) RemoveMember(ctx context.Context, projectID, subject string) error {
	c, err := s.claims(ctx)
	if err != nil {
		return err
	}
	return s.store.Do(ctx, c, func(tx Tx) error {
		if _, err := accessible(tx, c, projectID); err != nil {
			return err
		}
		m, ok, err := tx.Member(projectID, subject)
		if err != nil {
			return err
		}
		if !ok {
			return httpx.NotFound("member not found")
		}
		if m.Role == common.RoleProjectAdmin {
			all, err := tx.Members(projectID)
			if err != nil {
				return err
			}
			admins := 0
			for _, other := range all {
				if other.Role == common.RoleProjectAdmin {
					admins++
				}
			}
			if admins <= 1 {
				return lastAdminError()
			}
		}
		if err := tx.DeleteMember(projectID, subject); err != nil {
			return err
		}
		return s.record(ctx, tx, ActionMemberRemoved, map[string]any{"subject": subject, "role": string(m.Role)}, projectID)
	})
}

// CreateTenant makes a tenant. Only a platform_admin may. The id is the request's
// or a generated t-<ulid>.
func (s *Service) CreateTenant(ctx context.Context, in TenantInput) (Tenant, error) {
	c, err := s.claims(ctx)
	if err != nil {
		return Tenant{}, err
	}
	if !c.HasRole(common.RolePlatformAdmin) {
		return Tenant{}, httpx.Forbidden("platform_admin role required")
	}
	name := strings.TrimSpace(in.Name)
	id := in.ID
	switch {
	case name == "" || len(name) > maxNameLen:
		return Tenant{}, httpx.Unprocessable("name is required and at most 200 characters")
	case id == "":
		id = "t-" + strings.ToLower(ids.New())
	case !tenantPattern.MatchString(id):
		return Tenant{}, httpx.Unprocessable("id must match ^[a-z0-9][a-z0-9-]{0,39}$")
	}
	t := Tenant{ID: id, Name: name, CreatedAt: s.now().UTC()}
	if err := s.store.CreateTenant(ctx, t); err != nil {
		if errors.Is(err, ErrDuplicateTenant) {
			return Tenant{}, httpx.Conflict("a tenant with this id already exists")
		}
		return Tenant{}, err
	}
	err = s.store.Do(ctx, c, func(tx Tx) error {
		return s.record(ctx, tx, ActionTenantCreated, map[string]any{"tenantId": t.ID, "name": t.Name}, "")
	})
	return t, err
}

// Tenants lists the tenants the connection can see. Row level security limits a
// tenant scoped transaction to the caller's own tenant, so a deployment that
// wants a platform wide list needs a platform scoped store.
func (s *Service) Tenants(ctx context.Context, cursor string, limit int) (items []Tenant, next string, err error) {
	c, err := s.claims(ctx)
	if err != nil {
		return nil, "", err
	}
	if !c.HasRole(common.RolePlatformAdmin) {
		return nil, "", httpx.Forbidden("platform_admin role required")
	}
	limit = pageSize(limit)
	var rows []Tenant
	err = s.store.Do(ctx, c, func(tx Tx) error {
		var err error
		rows, err = tx.Tenants(cursor, limit)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	items, next = trim(rows, limit, func(t Tenant) string { return t.ID })
	return items, next, nil
}

// AuditQuery is the query string of GET /v1/audit.
type AuditQuery struct {
	Actor     string
	Action    string
	From, To  time.Time
	ProjectID string
	Cursor    string
	Limit     int
}

// Audit returns one page of the audit log. tenant_admin and platform_admin see
// the whole tenant; everybody else sees the entries of the projects they belong
// to. ProjectID narrows either to one project; a project the caller may not see
// is an empty page.
func (s *Service) Audit(ctx context.Context, q AuditQuery) (items []audit.Entry, next string, err error) {
	c, err := s.claims(ctx)
	if err != nil {
		return nil, "", err
	}
	limit := pageSize(q.Limit)
	f := audit.Filter{Actor: q.Actor, Action: q.Action, From: q.From, To: q.To, Cursor: q.Cursor, Limit: limit}
	var rows []audit.Entry
	err = s.store.Do(ctx, c, func(tx Tx) error {
		if isAdmin(c) {
			f.TenantWide = true
			if q.ProjectID != "" {
				f.ProjectIDs = []string{q.ProjectID}
			}
		} else {
			visible, err := visibleProjects(tx, c)
			if err != nil {
				return err
			}
			if q.ProjectID != "" {
				visible = slices.DeleteFunc(visible, func(id string) bool { return id != q.ProjectID })
			}
			f.ProjectIDs = visible
		}
		var err error
		rows, err = tx.Audit(f)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	items, next = trim(rows, limit, func(e audit.Entry) string { return e.ID })
	if items == nil {
		items = []audit.Entry{}
	}
	return items, next, nil
}

func pageSize(limit int) int {
	if limit < 1 {
		return httpx.DefaultLimit
	}
	return min(limit, httpx.MaxLimit)
}

// trim cuts the limit+1 rows a Tx returned to one page and the cursor of the next.
func trim[T any](rows []T, limit int, id func(T) string) (page []T, next string) {
	if len(rows) <= limit {
		return rows, ""
	}
	page = rows[:limit]
	return page, id(page[limit-1])
}
