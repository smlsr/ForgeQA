package skills

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// Config keys.
const (
	// EnvSkillsDir names the folder of bundled skills.
	EnvSkillsDir = "QA_SKILLS_DIR"
	// EnvImportedDir names the persistent volume of imported and learned skills.
	EnvImportedDir = "QA_SKILLS_IMPORTED_DIR"
	// DefaultSkillsDir is where the images ship the bundled skills.
	DefaultSkillsDir = "/opt/forge-qa/skills"
	// DefaultImportedDir is the default volume of imported skills.
	DefaultImportedDir = "/var/lib/forge-qa/skills-imported"
)

// DefaultCacheTTL is how long ForProject keeps a project's answer.
const DefaultCacheTTL = 30 * time.Second

// DefaultBasePack is the base pack when qa.yaml names none. twoway-voice-e2e
// is never part of it.
var DefaultBasePack = []string{
	"gotest-unit", "vitest-unit", "pytest-unit", "playwright-ui", "playwright-api",
	"openapi-schemathesis", "spectral-oasdiff", "k6-perf", "axe-a11y",
	"observability-logs-metrics", "synthetic-data", "custom-verifier", "manual",
}

// NeverBasePack lists skills that must be enabled explicitly, by a person.
var NeverBasePack = map[string]bool{"twoway-voice-e2e": true}

// Skill-changed actions.
const (
	ActionEnable    = "enable"
	ActionImport    = "import"
	ActionDeprecate = "deprecate"
)

// RegistryOptions configure a Registry.
type RegistryOptions struct {
	// Store is the catalog persistence. Nil means a MemStore.
	Store Store
	// Bus receives skill.changed. Nil publishes nothing.
	Bus bus.Publisher
	// Objects keeps the zip of an imported skill for redundancy. Nil skips it.
	Objects ports.ObjectStore
	// Clock times the cache. Nil is the real clock.
	Clock clock.Clock
	// CacheTTL is the ForProject cache lifetime; DefaultCacheTTL when zero.
	CacheTTL time.Duration
	// ImportedDir is the volume of imported skills (QA_SKILLS_IMPORTED_DIR).
	ImportedDir string
	// AllowFileGit lets InstallImported clone file:// URLs; for tests and dev only.
	AllowFileGit bool
	// Logger receives registry events. The zero value discards them.
	Logger zerolog.Logger
}

// DirsFromEnv returns the bundled skills folder and the imported volume from
// QA_SKILLS_DIR and QA_SKILLS_IMPORTED_DIR.
func DirsFromEnv(getenv func(string) string) (skillsDir, importedDir string) {
	if getenv == nil {
		getenv = os.Getenv
	}
	skillsDir, importedDir = getenv(EnvSkillsDir), getenv(EnvImportedDir)
	if skillsDir == "" {
		skillsDir = DefaultSkillsDir
	}
	if importedDir == "" {
		importedDir = DefaultImportedDir
	}
	return skillsDir, importedDir
}

type cacheEntry struct {
	at    time.Time
	skill []*Skill
}

// Registry is the skill catalog: bundled skills loaded from folders, imported
// and learned skills from the store, and the per-project enabled set.
type Registry struct {
	opts  RegistryOptions
	store Store
	clock clock.Clock
	ttl   time.Duration
	log   zerolog.Logger

	mu      sync.RWMutex
	bundled map[string]*Skill
	cache   map[string]cacheEntry
}

// NewRegistry returns an empty registry.
func NewRegistry(opts RegistryOptions) *Registry {
	r := &Registry{opts: opts, store: opts.Store, clock: opts.Clock, ttl: opts.CacheTTL, log: opts.Logger,
		bundled: map[string]*Skill{}, cache: map[string]cacheEntry{}}
	if r.store == nil {
		r.store = NewMemStore()
	}
	if r.clock == nil {
		r.clock = clock.Real{}
	}
	if r.ttl <= 0 {
		r.ttl = DefaultCacheTTL
	}
	return r
}

// Load parses and validates every <dir>/<key>/skill.yaml under dirs and
// replaces the bundled set with them. A folder without skill.yaml is not a
// skill and is skipped. Load either registers every skill or none: any
// invalid manifest (the error names the file and JSON pointer), any SKILL.md
// that lacks a required section (the error names the section) and any
// duplicate key (the error names both folders) fails the whole call and leaves
// the registry as it was. All problems are reported together.
func (r *Registry) Load(dirs ...string) error {
	found := map[string]*Skill{}
	var problems []error
	for _, root := range dirs {
		entries, err := os.ReadDir(root)
		if err != nil {
			problems = append(problems, &ProblemError{Path: root, Message: "cannot read skills folder: " + firstLine(err.Error())})
			continue
		}
		for _, e := range entries {
			dir := filepath.Join(root, e.Name())
			if !e.IsDir() && !isDirLink(dir) {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, FileSkillYAML)); err != nil {
				continue
			}
			sk, errs := loadFolder(dir, e.Name())
			if len(errs) > 0 {
				problems = append(problems, errs...)
				continue
			}
			if prev, dup := found[sk.Key()]; dup {
				problems = append(problems, &DuplicateKeyError{Key: sk.Key(), Paths: []string{prev.Dir, sk.Dir}})
				continue
			}
			found[sk.Key()] = sk
		}
	}
	if len(problems) > 0 {
		return errors.Join(problems...)
	}
	r.mu.Lock()
	r.bundled = found
	r.cache = map[string]cacheEntry{}
	r.mu.Unlock()
	return nil
}

func isDirLink(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// Boot is Load followed by Sync: what a worker or API process does at start.
func (r *Registry) Boot(ctx context.Context, dirs ...string) error {
	if err := r.Load(dirs...); err != nil {
		return err
	}
	return r.Sync(ctx)
}

// Sync writes every bundled skill to the catalog with its key, version and
// source digest. The maturity of a skill the catalog already holds at the same
// version is the catalog's (promotion and demotion belong to the learning
// engine); a new version takes the manifest's; deprecated stays deprecated.
func (r *Registry) Sync(ctx context.Context) error {
	r.mu.RLock()
	skills := make([]*Skill, 0, len(r.bundled))
	for _, s := range r.bundled {
		skills = append(skills, s)
	}
	r.mu.RUnlock()
	sort.Slice(skills, func(i, j int) bool { return skills[i].Key() < skills[j].Key() })

	recs := make([]CatalogRecord, 0, len(skills))
	maturities := map[string]common.Maturity{}
	for _, s := range skills {
		m := s.Manifest
		row, err := r.store.Row(ctx, s.Key())
		switch {
		case err == nil && row.ProjectID != "":
			return fmt.Errorf("%w: bundled skill %s collides with the project skill of %s", ErrDuplicateKey, s.Key(), row.ProjectID)
		case err == nil && (row.Maturity == string(common.MaturityDeprecated) || row.Version == m.Version):
			m.Maturity = common.Maturity(row.Maturity)
		case err != nil && !errors.Is(err, ports.ErrNotFound):
			return fmt.Errorf("skills: sync %s: %w", s.Key(), err)
		}
		js, err := json.Marshal(m)
		if err != nil {
			return fmt.Errorf("skills: sync %s: %w", s.Key(), err)
		}
		maturities[s.Key()] = m.Maturity
		recs = append(recs, CatalogRecord{Key: s.Key(), Version: m.Version, Maturity: string(m.Maturity), Manifest: js, Digest: s.Digest, Origin: OriginBundled})
	}
	if err := r.store.SyncCatalog(ctx, recs); err != nil {
		return err
	}
	r.mu.Lock()
	for k, mat := range maturities {
		if s := r.bundled[k]; s != nil {
			next := *s
			next.Manifest.Maturity = mat
			r.bundled[k] = &next
		}
	}
	r.cache = map[string]cacheEntry{}
	r.mu.Unlock()
	r.log.Info().Int("skills", len(recs)).Msg("skills_synced")
	return nil
}

// Catalog returns every bundled skill, sorted by key.
func (r *Registry) Catalog() []*Skill {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*Skill, 0, len(r.bundled))
	for _, s := range r.bundled {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out
}

// Get returns the bundled skill with key.
func (r *Registry) Get(key string) (*Skill, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.bundled[key]
	return s, ok
}

func (r *Registry) importedPath(projectID, key string) string {
	base := r.opts.ImportedDir
	if base == "" {
		_, base = DirsFromEnv(nil)
	}
	return filepath.Join(base, projectID, key)
}

func (r *Registry) skillFromRow(row CatalogRecord) (*Skill, error) {
	var m common.SkillManifest
	if err := json.Unmarshal(row.Manifest, &m); err != nil {
		return nil, fmt.Errorf("skills: catalog row %s has an unreadable manifest: %w", row.Key, err)
	}
	m.Maturity = common.Maturity(row.Maturity)
	return &Skill{Manifest: m, Dir: r.importedPath(row.ProjectID, row.Key), Digest: row.Digest, Origin: row.Origin, ProjectID: row.ProjectID}, nil
}

// ForProject returns the skills of the catalog that the project has enabled at
// the version it pinned, sorted by key. A pin whose version is not the
// catalog's is skipped until the project re-pins, and a deprecated skill is
// never returned. Imported and learned skills appear only for the project that
// owns them. The answer is cached for 30 s; Invalidate or a skill.changed
// event drops it.
func (r *Registry) ForProject(ctx context.Context, projectID string) ([]common.SkillManifest, error) {
	sk, err := r.projectSkills(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]common.SkillManifest, len(sk))
	for i, s := range sk {
		out[i] = s.Manifest
	}
	return out, nil
}

// Enabled reports whether the project may use the skill. An unknown key is false.
func (r *Registry) Enabled(ctx context.Context, projectID, key string) (bool, error) {
	s, err := r.projectSkill(ctx, projectID, key)
	if err != nil {
		return false, err
	}
	return s != nil, nil
}

func (r *Registry) projectSkill(ctx context.Context, projectID, key string) (*Skill, error) {
	sk, err := r.projectSkills(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, s := range sk {
		if s.Key() == key {
			return s, nil
		}
	}
	return nil, nil
}

func (r *Registry) projectSkills(ctx context.Context, projectID string) ([]*Skill, error) {
	if projectID == "" {
		return nil, invalid("a project id is required")
	}
	now := r.clock.Now()
	r.mu.RLock()
	c, ok := r.cache[projectID]
	r.mu.RUnlock()
	if ok && now.Sub(c.at) < r.ttl {
		return c.skill, nil
	}
	pins, err := r.store.Pins(ctx, projectID)
	if err != nil {
		return nil, err
	}
	own, err := r.store.ProjectCatalog(ctx, projectID)
	if err != nil {
		return nil, err
	}
	byKey := map[string]*Skill{}
	r.mu.RLock()
	for k, s := range r.bundled {
		byKey[k] = s
	}
	r.mu.RUnlock()
	for _, row := range own {
		s, err := r.skillFromRow(row)
		if err != nil {
			return nil, err
		}
		byKey[row.Key] = s
	}
	var out []*Skill
	for _, p := range pins {
		s := byKey[p.Key]
		switch {
		case s == nil || !p.Enabled:
			continue
		case s.Manifest.Maturity == common.MaturityDeprecated:
			continue
		case p.Version != "" && p.Version != s.Manifest.Version:
			r.log.Warn().Str("skill_key", p.Key).Str("pinned", p.Version).Str("catalog", s.Manifest.Version).
				Str("project_id", projectID).Msg("skill_pin_is_stale")
			continue
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	r.mu.Lock()
	r.cache[projectID] = cacheEntry{at: now, skill: out}
	r.mu.Unlock()
	return out, nil
}

// Invalidate drops the cached enabled set of a project, or of every project
// when projectID is empty.
func (r *Registry) Invalidate(projectID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if projectID == "" {
		r.cache = map[string]cacheEntry{}
		return
	}
	delete(r.cache, projectID)
}

// HandleSkillChanged is the bus.Handler for com.forgeqa.skill.changed: it
// drops the cache of the project the event names.
func (r *Registry) HandleSkillChanged(_ context.Context, evt bus.CloudEvent) error {
	var d struct {
		ProjectID string `json:"projectId"`
	}
	if err := evt.DecodeData(&d); err != nil {
		return err
	}
	r.Invalidate(d.ProjectID)
	return nil
}

// Subscribe registers HandleSkillChanged for consumer on b.
func (r *Registry) Subscribe(b interface {
	Subscribe(consumer, eventType string, h bus.Handler) error
}, consumer string) error {
	return b.Subscribe(consumer, bus.TypeSkillChanged, r.HandleSkillChanged)
}

func (r *Registry) changed(ctx context.Context, projectID, key, action string) error {
	r.Invalidate(projectID)
	if action == ActionDeprecate {
		r.Invalidate("")
	}
	if r.opts.Bus == nil {
		return nil
	}
	err := r.opts.Bus.Publish(ctx, bus.Event{Type: bus.TypeSkillChanged, Subject: key, Data: map[string]any{"projectId": projectID, "skillKey": key, "action": action}})
	if err != nil {
		return fmt.Errorf("skills: publish %s: %w", bus.TypeSkillChanged, err)
	}
	return nil
}

// CloneBasePack enables the base pack for a new project at the catalog's
// version of each skill. keys is qa.yaml skills.basePack[]; nil or empty means
// DefaultBasePack, whose members missing from the catalog are skipped. An
// explicit key missing from the catalog is ports.ErrNotFound, and a key in
// NeverBasePack (twoway-voice-e2e) is ports.ErrInvalid. It is idempotent and
// returns the keys it enabled.
func (r *Registry) CloneBasePack(ctx context.Context, projectID string, keys []string) ([]string, error) {
	if projectID == "" {
		return nil, invalid("a project id is required")
	}
	explicit := len(keys) > 0
	if !explicit {
		keys = DefaultBasePack
	}
	for _, k := range keys {
		if NeverBasePack[k] {
			return nil, invalid("skill %s is never part of the base pack: enable it explicitly", k)
		}
	}
	seen := map[string]bool{}
	var enabled []string
	for _, k := range keys {
		if seen[k] {
			continue
		}
		seen[k] = true
		s, ok := r.Get(k)
		if !ok {
			if explicit {
				return nil, fmt.Errorf("%w: base pack skill %s is not in the catalog", ports.ErrNotFound, k)
			}
			continue
		}
		if s.Manifest.Maturity == common.MaturityDeprecated {
			if explicit {
				return nil, invalid("base pack skill %s is deprecated", k)
			}
			continue
		}
		pin := Pin{ProjectID: projectID, Key: k, Version: s.Manifest.Version, Enabled: true, Origin: OriginBundled, Digest: s.Digest}
		if err := r.store.SetPin(ctx, pin); err != nil {
			return enabled, err
		}
		enabled = append(enabled, k)
	}
	if err := r.changedAll(ctx, projectID, enabled, ActionEnable); err != nil {
		return enabled, err
	}
	return enabled, nil
}

func (r *Registry) changedAll(ctx context.Context, projectID string, keys []string, action string) error {
	r.Invalidate(projectID)
	for _, k := range keys {
		if err := r.changed(ctx, projectID, k, action); err != nil {
			return err
		}
	}
	return nil
}

// Enable pins a visible skill for the project at its catalog version.
func (r *Registry) Enable(ctx context.Context, projectID, key string, enabled bool) error {
	s, err := r.visible(ctx, projectID, key)
	if err != nil {
		return err
	}
	if s.Manifest.Maturity == common.MaturityDeprecated && enabled {
		return invalid("skill %s is deprecated", key)
	}
	pin := Pin{ProjectID: projectID, Key: key, Version: s.Manifest.Version, Enabled: enabled, Origin: s.Origin, Digest: s.Digest}
	if err := r.store.SetPin(ctx, pin); err != nil {
		return err
	}
	return r.changed(ctx, projectID, key, ActionEnable)
}

// visible finds a skill the project could enable: bundled, or its own.
func (r *Registry) visible(ctx context.Context, projectID, key string) (*Skill, error) {
	if s, ok := r.Get(key); ok {
		return s, nil
	}
	own, err := r.store.ProjectCatalog(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, row := range own {
		if row.Key == key {
			return r.skillFromRow(row)
		}
	}
	return nil, fmt.Errorf("%w: skill %s", ports.ErrNotFound, key)
}

// Deprecate marks the skill deprecated in the catalog. A deprecated skill is
// never returned by ForProject; rows that reference it stay valid, which is why
// a skill is deprecated and never deleted.
func (r *Registry) Deprecate(ctx context.Context, key string) error {
	row, err := r.store.Row(ctx, key)
	if err != nil {
		return err
	}
	var m common.SkillManifest
	if err := json.Unmarshal(row.Manifest, &m); err != nil {
		return fmt.Errorf("skills: deprecate %s: %w", key, err)
	}
	m.Maturity = common.MaturityDeprecated
	js, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := r.store.SetMaturity(ctx, key, string(common.MaturityDeprecated), js); err != nil {
		return err
	}
	r.mu.Lock()
	if s := r.bundled[key]; s != nil {
		next := *s
		next.Manifest.Maturity = common.MaturityDeprecated
		r.bundled[key] = &next
	}
	r.mu.Unlock()
	return r.changed(ctx, row.ProjectID, key, ActionDeprecate)
}

// lookup returns the skill the project may run and the catalog row it must match.
func (r *Registry) lookup(ctx context.Context, projectID, key string) (*Skill, error) {
	s, err := r.projectSkill(ctx, projectID, key)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, &NotApplicableError{Skill: key, Reason: "not enabled for project " + projectID}
	}
	return s, nil
}

// verify is the tamper check: the folder on disk must hash to the digest of
// its catalog row, and the row to the digest the registry loaded.
func (r *Registry) verify(ctx context.Context, s *Skill) error {
	got, err := DigestDir(s.Dir)
	if err != nil {
		return fmt.Errorf("%w: %s: %v", ErrDigestMismatch, s.Key(), err)
	}
	want := s.Digest
	row, err := r.store.Row(ctx, s.Key())
	switch {
	case err == nil && row.Digest != "":
		want = row.Digest
	case err != nil && !errors.Is(err, ports.ErrNotFound):
		return err
	}
	if got != want || (s.Digest != "" && s.Digest != want) {
		r.log.Error().Str("skill_key", s.Key()).Str("folder_digest", got).Str("catalog_digest", want).Msg("skill_digest_mismatch")
		return fmt.Errorf("%w: %s (folder %s, catalog %s)", ErrDigestMismatch, s.Key(), short(got), short(want))
	}
	return nil
}

func short(d string) string {
	d = strings.TrimPrefix(d, "sha256:")
	if len(d) > 12 {
		return d[:12]
	}
	return d
}
