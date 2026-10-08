package datasets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verifiers"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// VerifierRecord is one qa_custom_verifiers row.
type VerifierRecord struct {
	ID          string
	ProjectID   string
	Name        string
	Path        string
	Manifest    common.VerifierManifest
	Fingerprint string
	Approved    bool
}

// VerifierStore keeps the registered verifiers of every project. Get, Approve
// and Delete return ports.ErrNotFound for an id the project does not have.
type VerifierStore interface {
	// Upsert registers rec by (project, name). A new verifier, or one whose
	// fingerprint changed, is stored with Approved=false under a fresh or the
	// existing id; an unchanged one keeps its approval.
	Upsert(ctx context.Context, rec VerifierRecord) (VerifierRecord, error)
	// Get returns one verifier.
	Get(ctx context.Context, projectID, id string) (VerifierRecord, error)
	// List returns the verifiers of the project ordered by name.
	List(ctx context.Context, projectID string) ([]VerifierRecord, error)
	// Approve marks the verifier approved and returns the row. Approving an
	// approved verifier changes nothing.
	Approve(ctx context.Context, projectID, id string) (VerifierRecord, error)
	// Delete removes the verifier.
	Delete(ctx context.Context, projectID, id string) error
}

// CaseRefs answers whether a verifier is still used.
type CaseRefs interface {
	// VerifierInUse reports whether a run case of the project references the verifier.
	VerifierInUse(ctx context.Context, projectID string, v VerifierRecord) (bool, error)
}

// MemoryVerifierStore is a VerifierStore in memory, for tests and local runs.
type MemoryVerifierStore struct {
	mu   sync.Mutex
	rows map[string]VerifierRecord
}

var _ VerifierStore = (*MemoryVerifierStore)(nil)

// NewMemoryVerifierStore returns an empty store.
func NewMemoryVerifierStore() *MemoryVerifierStore {
	return &MemoryVerifierStore{rows: map[string]VerifierRecord{}}
}

// Upsert implements VerifierStore.
func (s *MemoryVerifierStore) Upsert(_ context.Context, rec VerifierRecord) (VerifierRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, old := range s.rows {
		if old.ProjectID == rec.ProjectID && old.Name == rec.Name {
			rec.ID = id
			rec.Approved = old.Approved && old.Fingerprint == rec.Fingerprint
			rec.Manifest.Approved = rec.Approved
			s.rows[id] = rec
			return rec, nil
		}
	}
	rec.ID = ids.New()
	rec.Approved = false
	rec.Manifest.Approved = false
	s.rows[rec.ID] = rec
	return rec, nil
}

// Get implements VerifierStore.
func (s *MemoryVerifierStore) Get(_ context.Context, projectID, id string) (VerifierRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.rows[id]
	if !ok || rec.ProjectID != projectID {
		return VerifierRecord{}, fmt.Errorf("%w: verifier %s", ports.ErrNotFound, id)
	}
	return rec, nil
}

// List implements VerifierStore.
func (s *MemoryVerifierStore) List(_ context.Context, projectID string) ([]VerifierRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []VerifierRecord
	for _, rec := range s.rows {
		if rec.ProjectID == projectID {
			out = append(out, rec)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Approve implements VerifierStore.
func (s *MemoryVerifierStore) Approve(_ context.Context, projectID, id string) (VerifierRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.rows[id]
	if !ok || rec.ProjectID != projectID {
		return VerifierRecord{}, fmt.Errorf("%w: verifier %s", ports.ErrNotFound, id)
	}
	rec.Approved = true
	rec.Manifest.Approved = true
	s.rows[id] = rec
	return rec, nil
}

// Delete implements VerifierStore.
func (s *MemoryVerifierStore) Delete(_ context.Context, projectID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.rows[id]
	if !ok || rec.ProjectID != projectID {
		return fmt.Errorf("%w: verifier %s", ports.ErrNotFound, id)
	}
	delete(s.rows, id)
	return nil
}

// MemoryCaseRefs is a CaseRefs that reports the verifiers it was told about.
type MemoryCaseRefs struct {
	mu   sync.Mutex
	used map[string]bool
}

var _ CaseRefs = (*MemoryCaseRefs)(nil)

// NewMemoryCaseRefs returns a CaseRefs that references nothing.
func NewMemoryCaseRefs() *MemoryCaseRefs { return &MemoryCaseRefs{used: map[string]bool{}} }

// Use makes VerifierInUse answer true for the verifier name in the project.
func (c *MemoryCaseRefs) Use(projectID, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.used[projectID+"\x00"+name] = true
}

// VerifierInUse implements CaseRefs.
func (c *MemoryCaseRefs) VerifierInUse(_ context.Context, projectID string, v VerifierRecord) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.used[projectID+"\x00"+v.Name], nil
}

// GormVerifierStore is the VerifierStore over qa_custom_verifiers.
type GormVerifierStore struct{ db *db.DB }

var _ VerifierStore = (*GormVerifierStore)(nil)

// NewGormVerifierStore returns a store on d.
func NewGormVerifierStore(d *db.DB) *GormVerifierStore { return &GormVerifierStore{db: d} }

func verifierRecord(m models.CustomVerifier) (VerifierRecord, error) {
	var cm common.VerifierManifest
	if err := json.Unmarshal(m.Manifest, &cm); err != nil {
		return VerifierRecord{}, fmt.Errorf("verifiers: row %s has an unreadable manifest: %w", m.ID, err)
	}
	cm.Approved = m.Approved
	return VerifierRecord{ID: m.ID, ProjectID: m.ProjectID, Name: m.Name, Path: m.Path, Manifest: cm, Fingerprint: m.Fingerprint, Approved: m.Approved}, nil
}

// Upsert implements VerifierStore.
func (s *GormVerifierStore) Upsert(ctx context.Context, rec VerifierRecord) (VerifierRecord, error) {
	var out VerifierRecord
	err := s.db.WithSystem(ctx, rec.ProjectID, func(tx *gorm.DB) error {
		var row models.CustomVerifier
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("project_id = ? AND name = ?", rec.ProjectID, rec.Name).Take(&row).Error
		found := err == nil
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		approved := found && row.Approved && row.Fingerprint == rec.Fingerprint
		rec.Manifest.Approved = false
		body, err := json.Marshal(rec.Manifest)
		if err != nil {
			return err
		}
		if !found {
			row = models.CustomVerifier{ID: ids.New(), ProjectID: rec.ProjectID, Name: rec.Name}
		}
		row.Path, row.Manifest, row.Fingerprint, row.Approved = rec.Path, datatypes.JSON(body), rec.Fingerprint, approved
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		out, err = verifierRecord(row)
		return err
	})
	return out, err
}

func (s *GormVerifierStore) one(tx *gorm.DB, projectID, id string) (models.CustomVerifier, error) {
	var row models.CustomVerifier
	err := tx.Where("project_id = ? AND id = ?", projectID, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, fmt.Errorf("%w: verifier %s", ports.ErrNotFound, id)
	}
	return row, err
}

// Get implements VerifierStore.
func (s *GormVerifierStore) Get(ctx context.Context, projectID, id string) (VerifierRecord, error) {
	var out VerifierRecord
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		row, err := s.one(tx, projectID, id)
		if err != nil {
			return err
		}
		out, err = verifierRecord(row)
		return err
	})
	return out, err
}

// List implements VerifierStore.
func (s *GormVerifierStore) List(ctx context.Context, projectID string) ([]VerifierRecord, error) {
	var out []VerifierRecord
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var rows []models.CustomVerifier
		if err := tx.Where("project_id = ?", projectID).Order("name ASC").Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			rec, err := verifierRecord(row)
			if err != nil {
				return err
			}
			out = append(out, rec)
		}
		return nil
	})
	return out, err
}

// Approve implements VerifierStore.
func (s *GormVerifierStore) Approve(ctx context.Context, projectID, id string) (VerifierRecord, error) {
	var out VerifierRecord
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		row, err := s.one(tx, projectID, id)
		if err != nil {
			return err
		}
		row.Approved = true
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		out, err = verifierRecord(row)
		return err
	})
	return out, err
}

// Delete implements VerifierStore.
func (s *GormVerifierStore) Delete(ctx context.Context, projectID, id string) error {
	return s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		if _, err := s.one(tx, projectID, id); err != nil {
			return err
		}
		return tx.Where("project_id = ? AND id = ?", projectID, id).Delete(&models.CustomVerifier{}).Error
	})
}

// GormCaseRefs is the CaseRefs over qa_run_cases: a verifier is referenced by a
// case whose skill_key is custom-verifier and whose asset_id is the verifier's
// id or name.
type GormCaseRefs struct{ db *db.DB }

var _ CaseRefs = (*GormCaseRefs)(nil)

// NewGormCaseRefs returns a CaseRefs on d.
func NewGormCaseRefs(d *db.DB) *GormCaseRefs { return &GormCaseRefs{db: d} }

// VerifierInUse implements CaseRefs.
func (c *GormCaseRefs) VerifierInUse(ctx context.Context, projectID string, v VerifierRecord) (bool, error) {
	var n int64
	err := c.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Table("qa_run_cases AS c").
			Joins("JOIN qa_runs r ON r.id = c.run_id").
			Where("r.project_id = ? AND c.skill_key = ? AND c.asset_id IN ?", projectID, verifiers.SkillKey, []string{v.ID, v.Name}).
			Count(&n).Error
	})
	return n > 0, err
}
