package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"sort"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/audit"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
)

// MemoryStore is a Store over maps, for a dev run without a database and for
// tests. It enforces the tenant boundary the way row level security does: a
// transaction sees only the rows of its tenant. A failed transaction restores
// the state it started from. It is also an auth.Directory, so the Project
// middleware sees the projects the service creates.
type MemoryStore struct {
	mu        sync.Mutex
	tenants   map[string]Tenant
	projects  map[string]Project
	members   map[string][]Member
	skills    []SkillPin
	envs      []Environment
	revisions []ConfigRevision
	audit     []audit.Entry
}

var (
	_ Store          = (*MemoryStore)(nil)
	_ auth.Directory = (*MemoryStore)(nil)
)

// NewMemoryStore returns an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{tenants: map[string]Tenant{}, projects: map[string]Project{}, members: map[string][]Member{}}
}

// LoadSeed reads the tenants and projects of a seed-projects.json file.
func (s *MemoryStore) LoadSeed(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("projects: seed: %w", err)
	}
	var f struct {
		Tenants  []Tenant  `json:"tenants"`
		Projects []Project `json:"projects"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return fmt.Errorf("projects: seed %s: %w", path, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range f.Tenants {
		s.tenants[t.ID] = t
	}
	for _, p := range f.Projects {
		s.projects[p.ID] = p
	}
	return nil
}

type memoryState struct {
	tenants                          map[string]Tenant
	projects                         map[string]Project
	members                          map[string][]Member
	skills, envs, revisions, auditAt int
}

func (s *MemoryStore) snapshot() memoryState {
	members := make(map[string][]Member, len(s.members))
	for k, v := range s.members {
		members[k] = slices.Clone(v)
	}
	return memoryState{
		tenants: maps.Clone(s.tenants), projects: maps.Clone(s.projects), members: members,
		skills: len(s.skills), envs: len(s.envs), revisions: len(s.revisions), auditAt: len(s.audit),
	}
}

func (s *MemoryStore) restore(st memoryState) {
	s.tenants, s.projects, s.members = st.tenants, st.projects, st.members
	s.skills, s.envs = s.skills[:st.skills], s.envs[:st.envs]
	s.revisions, s.audit = s.revisions[:st.revisions], s.audit[:st.auditAt]
}

// Do implements Store.
func (s *MemoryStore) Do(_ context.Context, claims common.Claims, fn func(Tx) error) error {
	if claims.TenantID == "" {
		return fmt.Errorf("projects: claims carry no tenant")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	before := s.snapshot()
	if err := fn(&memoryTx{s: s, tenant: claims.TenantID}); err != nil {
		s.restore(before)
		return err
	}
	return nil
}

// CreateTenant implements Store.
func (s *MemoryStore) CreateTenant(_ context.Context, t Tenant) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tenants[t.ID]; ok {
		return ErrDuplicateTenant
	}
	s.tenants[t.ID] = t
	return nil
}

// Skills returns the base pack rows of a project.
func (s *MemoryStore) Skills(projectID string) []SkillPin {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.skills), func(p SkillPin) bool { return p.ProjectID != projectID })
}

// Environments returns the environments of a project.
func (s *MemoryStore) Environments(projectID string) []Environment {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.envs), func(e Environment) bool { return e.ProjectID != projectID })
}

// ConfigRevisions returns the revisions of one kind of a project, oldest first.
func (s *MemoryStore) ConfigRevisions(projectID, kind string) []ConfigRevision {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.revisions), func(r ConfigRevision) bool { return r.ProjectID != projectID || r.Kind != kind })
}

// AuditEntries returns every audit row of every tenant, oldest first.
func (s *MemoryStore) AuditEntries() []audit.Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.audit)
}

// LookupProject implements auth.Directory.
func (s *MemoryStore) LookupProject(_ context.Context, projectID string) (auth.ProjectInfo, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.projects[projectID]
	return auth.ProjectInfo{ID: p.ID, TenantID: p.TenantID}, ok, nil
}

// IsMember implements auth.Directory.
func (s *MemoryStore) IsMember(_ context.Context, claims common.Claims, projectID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.members[projectID] {
		if m.Subject == claims.Subject {
			return true, nil
		}
	}
	return false, nil
}

type memoryTx struct {
	s      *MemoryStore
	tenant string
}

func (t *memoryTx) own(id string) (Project, bool) {
	p, ok := t.s.projects[id]
	return p, ok && p.TenantID == t.tenant
}

func (t *memoryTx) InsertProject(p Project) error {
	for _, other := range t.s.projects {
		if other.TenantID == p.TenantID && other.Key == p.Key {
			return ErrDuplicateKey
		}
	}
	t.s.projects[p.ID] = p
	return nil
}

func (t *memoryTx) Project(id string) (Project, error) {
	p, ok := t.own(id)
	if !ok {
		return Project{}, ErrNotFound
	}
	return p, nil
}

func (t *memoryTx) ProjectByKey(key string) (Project, error) {
	for _, p := range t.s.projects {
		if p.TenantID == t.tenant && p.Key == key {
			return p, nil
		}
	}
	return Project{}, ErrNotFound
}

func (t *memoryTx) Projects(ids []string, cursor string, limit int) ([]Project, error) {
	var out []Project
	for _, p := range t.s.projects {
		if p.TenantID != t.tenant || p.ID <= cursor || (ids != nil && !slices.Contains(ids, p.ID)) {
			continue
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out[:min(len(out), limit+1)], nil
}

func (t *memoryTx) SaveProject(p Project) error {
	if _, ok := t.own(p.ID); !ok {
		return ErrNotFound
	}
	t.s.projects[p.ID] = p
	return nil
}

func (t *memoryTx) InsertSkills(pins []SkillPin) error {
	t.s.skills = append(t.s.skills, pins...)
	return nil
}

func (t *memoryTx) InsertEnvironment(e Environment) error {
	t.s.envs = append(t.s.envs, e)
	return nil
}

func (t *memoryTx) InsertConfigRevision(r ConfigRevision) error {
	t.s.revisions = append(t.s.revisions, r)
	return nil
}

func (t *memoryTx) Members(projectID string) ([]Member, error) {
	if _, ok := t.own(projectID); !ok {
		return nil, nil
	}
	out := slices.Clone(t.s.members[projectID])
	sort.Slice(out, func(i, j int) bool { return out[i].Subject < out[j].Subject })
	return out, nil
}

func (t *memoryTx) Member(projectID, subject string) (Member, bool, error) {
	if _, ok := t.own(projectID); !ok {
		return Member{}, false, nil
	}
	for _, m := range t.s.members[projectID] {
		if m.Subject == subject {
			return m, true, nil
		}
	}
	return Member{}, false, nil
}

func (t *memoryTx) MemberProjectIDs(subject string) ([]string, error) {
	var out []string
	for id, ms := range t.s.members {
		if _, ok := t.own(id); !ok {
			continue
		}
		if slices.ContainsFunc(ms, func(m Member) bool { return m.Subject == subject }) {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (t *memoryTx) InsertMember(m Member) error {
	if _, ok := t.own(m.ProjectID); !ok {
		return ErrNotFound
	}
	if slices.ContainsFunc(t.s.members[m.ProjectID], func(o Member) bool { return o.Subject == m.Subject }) {
		return ErrDuplicateMember
	}
	t.s.members[m.ProjectID] = append(t.s.members[m.ProjectID], m)
	return nil
}

func (t *memoryTx) DeleteMember(projectID, subject string) error {
	ms := t.s.members[projectID]
	i := slices.IndexFunc(ms, func(m Member) bool { return m.Subject == subject })
	if i < 0 {
		return ErrNotFound
	}
	t.s.members[projectID] = slices.Delete(slices.Clone(ms), i, i+1)
	return nil
}

func (t *memoryTx) Tenants(cursor string, limit int) ([]Tenant, error) {
	var out []Tenant
	for _, tn := range t.s.tenants {
		if tn.ID == t.tenant && tn.ID > cursor {
			out = append(out, tn)
		}
	}
	return out[:min(len(out), limit+1)], nil
}

func (t *memoryTx) InsertAudit(e audit.Entry) error {
	t.s.audit = append(t.s.audit, e)
	return nil
}

func (t *memoryTx) Audit(f audit.Filter) ([]audit.Entry, error) {
	var out []audit.Entry
	for _, e := range t.s.audit {
		if e.TenantID == t.tenant && f.Matches(e) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out[:min(len(out), f.PageLimit()+1)], nil
}
