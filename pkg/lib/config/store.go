package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// Revision is one row of qa_config_revisions.
type Revision struct {
	ID        string
	ProjectID string
	Kind      Kind
	// Body is the document as it was written: only the keys the caller set.
	// The built-in defaults fill the rest when it is read.
	Body json.RawMessage
	// Actor is the subject that wrote the revision.
	Actor string
	// RollbackOf is the revision this one copied, empty for any other write.
	RollbackOf string
	CreatedAt  time.Time
}

// Store reads and writes revisions.
type Store interface {
	// CheckProject returns ErrNotFound when projectID is not a project.
	CheckProject(ctx context.Context, projectID string) error
	// Latest returns the newest revision of kind. ok is false when there is none.
	Latest(ctx context.Context, projectID string, kind Kind) (rev Revision, ok bool, err error)
	// Get returns one revision of the project. ok is false for an unknown id.
	Get(ctx context.Context, projectID, id string) (rev Revision, ok bool, err error)
	// List returns the revisions of the project, oldest first. An empty kind
	// lists every kind.
	List(ctx context.Context, projectID string, kind Kind) ([]Revision, error)
	// Append inserts rev. When settings is not nil it also replaces
	// qa_projects.settings in the same transaction.
	Append(ctx context.Context, rev Revision, settings Doc) error
}

// MemoryStore is an in-memory Store for tests and dev.
type MemoryStore struct {
	mu       sync.Mutex
	revs     []Revision
	projects map[string]bool
	settings map[string]Doc
}

var _ Store = (*MemoryStore)(nil)

// NewMemoryStore returns a store that knows the given projects. With none, every
// project id is accepted.
func NewMemoryStore(projects ...string) *MemoryStore {
	m := &MemoryStore{settings: map[string]Doc{}}
	if len(projects) > 0 {
		m.projects = map[string]bool{}
		for _, p := range projects {
			m.projects[p] = true
		}
	}
	return m
}

// Settings returns the snapshot Append last stored for projectID.
func (m *MemoryStore) Settings(projectID string) Doc {
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneValue(m.settings[projectID]).(Doc)
}

// CheckProject implements Store.
func (m *MemoryStore) CheckProject(_ context.Context, projectID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.projects != nil && !m.projects[projectID] {
		return fmt.Errorf("%w: project %s", ErrNotFound, projectID)
	}
	return nil
}

// Latest implements Store.
func (m *MemoryStore) Latest(_ context.Context, projectID string, kind Kind) (Revision, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.revs) - 1; i >= 0; i-- {
		if r := m.revs[i]; r.ProjectID == projectID && r.Kind == kind {
			return r, true, nil
		}
	}
	return Revision{}, false, nil
}

// Get implements Store.
func (m *MemoryStore) Get(_ context.Context, projectID, id string) (Revision, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.revs {
		if r.ProjectID == projectID && r.ID == id {
			return r, true, nil
		}
	}
	return Revision{}, false, nil
}

// List implements Store.
func (m *MemoryStore) List(_ context.Context, projectID string, kind Kind) ([]Revision, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Revision
	for _, r := range m.revs {
		if r.ProjectID == projectID && (kind == "" || r.Kind == kind) {
			out = append(out, r)
		}
	}
	return out, nil
}

// Append implements Store.
func (m *MemoryStore) Append(_ context.Context, rev Revision, settings Doc) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.revs = append(m.revs, rev)
	if settings != nil {
		m.settings[rev.ProjectID] = cloneValue(settings).(Doc)
	}
	return nil
}

// DBStore is the qa_config_revisions Store. Reads and writes run as the project
// (WithSystem), so row level security applies as for every worker write.
type DBStore struct{ DB *db.DB }

var _ Store = DBStore{}

const rollbackMarker = "|rollback:"

// The table has no column for the revision a rollback copied, so it rides in
// actor as "<subject>|rollback:<id>".
func encodeActor(actor, rollbackOf string) *string {
	if actor == "" && rollbackOf == "" {
		return nil
	}
	if rollbackOf != "" {
		actor += rollbackMarker + rollbackOf
	}
	return &actor
}

func decodeActor(p *string) (actor, rollbackOf string) {
	if p == nil {
		return "", ""
	}
	if i := strings.Index(*p, rollbackMarker); i >= 0 {
		return (*p)[:i], (*p)[i+len(rollbackMarker):]
	}
	return *p, ""
}

func fromRow(r models.ConfigRevision) Revision {
	actor, rb := decodeActor(r.Actor)
	return Revision{ID: r.ID, ProjectID: r.ProjectID, Kind: Kind(r.Kind), Body: json.RawMessage(r.Body), Actor: actor, RollbackOf: rb, CreatedAt: r.CreatedAt}
}

// CheckProject implements Store.
func (s DBStore) CheckProject(ctx context.Context, projectID string) error {
	err := s.DB.WithSystem(ctx, projectID, func(*gorm.DB) error { return nil })
	if errors.Is(err, db.ErrProjectNotFound) {
		return fmt.Errorf("%w: project %s", ErrNotFound, projectID)
	}
	return err
}

func (s DBStore) read(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	err := s.DB.WithSystem(ctx, projectID, fn)
	if errors.Is(err, db.ErrProjectNotFound) {
		return fmt.Errorf("%w: project %s", ErrNotFound, projectID)
	}
	return err
}

// Latest implements Store.
func (s DBStore) Latest(ctx context.Context, projectID string, kind Kind) (Revision, bool, error) {
	var rows []models.ConfigRevision
	err := s.read(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND kind = ?", projectID, string(kind)).Order("created_at DESC, id DESC").Limit(1).Find(&rows).Error
	})
	if err != nil || len(rows) == 0 {
		return Revision{}, false, err
	}
	return fromRow(rows[0]), true, nil
}

// Get implements Store.
func (s DBStore) Get(ctx context.Context, projectID, id string) (Revision, bool, error) {
	var rows []models.ConfigRevision
	err := s.read(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", projectID, id).Limit(1).Find(&rows).Error
	})
	if err != nil || len(rows) == 0 {
		return Revision{}, false, err
	}
	return fromRow(rows[0]), true, nil
}

// List implements Store.
func (s DBStore) List(ctx context.Context, projectID string, kind Kind) ([]Revision, error) {
	var rows []models.ConfigRevision
	err := s.read(ctx, projectID, func(tx *gorm.DB) error {
		q := tx.Where("project_id = ?", projectID)
		if kind != "" {
			q = q.Where("kind = ?", string(kind))
		}
		return q.Order("created_at ASC, id ASC").Find(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	out := make([]Revision, len(rows))
	for i, r := range rows {
		out[i] = fromRow(r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// Append implements Store.
func (s DBStore) Append(ctx context.Context, rev Revision, settings Doc) error {
	return s.read(ctx, rev.ProjectID, func(tx *gorm.DB) error {
		row := models.ConfigRevision{
			ID: rev.ID, ProjectID: rev.ProjectID, Kind: string(rev.Kind), Body: datatypes.JSON(rev.Body),
			Actor: encodeActor(rev.Actor, rev.RollbackOf), CreatedAt: rev.CreatedAt,
		}
		if err := tx.Create(&row).Error; err != nil {
			return fmt.Errorf("config: insert revision: %w", err)
		}
		if settings == nil {
			return nil
		}
		snap, err := json.Marshal(settings)
		if err != nil {
			return fmt.Errorf("config: encode settings: %w", err)
		}
		res := tx.Model(&models.Project{}).Where("id = ?", rev.ProjectID).UpdateColumn("settings", datatypes.JSON(snap))
		if res.Error != nil {
			return fmt.Errorf("config: store settings snapshot: %w", res.Error)
		}
		return nil
	})
}
