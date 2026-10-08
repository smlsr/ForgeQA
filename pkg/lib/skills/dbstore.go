package skills

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// OwnerFunc runs fn in a transaction as the table owner. Platform catalog
// rows (project_id NULL) are writable by the owner only (005_rls.sql), so the
// boot sync and Deprecate go through it; the application role cannot write them.
type OwnerFunc func(ctx context.Context, fn func(tx *gorm.DB) error) error

// DBStore is qa_skills and qa_project_skills.
type DBStore struct {
	// DB is the application connection; project rows and pins go through
	// DB.WithSystem so row level security applies.
	DB *db.DB
	// Owner writes platform rows. Nil makes platform writes fail.
	Owner OwnerFunc
}

var _ Store = (*DBStore)(nil)

// OwnerFromDB returns an OwnerFunc over a connection opened as the table owner.
func OwnerFromDB(owner *db.DB) OwnerFunc {
	return func(ctx context.Context, fn func(tx *gorm.DB) error) error {
		return owner.Gorm().WithContext(ctx).Transaction(fn)
	}
}

func (s *DBStore) owner(ctx context.Context, fn func(tx *gorm.DB) error) error {
	if s.Owner == nil {
		return fmt.Errorf("%w: DBStore has no owner connection for platform catalog rows", ports.ErrInvalid)
	}
	return s.Owner(ctx, fn)
}

func toModel(r CatalogRecord) models.Skill {
	m := models.Skill{ID: ids.New(), SkillKey: r.Key, Version: r.Version, Maturity: r.Maturity, Manifest: datatypes.JSON(r.Manifest), Origin: r.Origin}
	if r.Digest != "" {
		d := r.Digest
		m.SourceDigest = &d
	}
	if r.ProjectID != "" {
		p := r.ProjectID
		m.ProjectID = &p
	}
	return m
}

func fromModel(m models.Skill) CatalogRecord {
	r := CatalogRecord{Key: m.SkillKey, Version: m.Version, Maturity: m.Maturity, Manifest: []byte(m.Manifest), Origin: m.Origin}
	if m.SourceDigest != nil {
		r.Digest = *m.SourceDigest
	}
	if m.ProjectID != nil {
		r.ProjectID = *m.ProjectID
	}
	return r
}

func upsert(tx *gorm.DB, m *models.Skill) error {
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "skill_key"}},
		DoUpdates: clause.AssignmentColumns([]string{"version", "maturity", "manifest", "source_digest", "origin"}),
	}).Create(m).Error
}

func (s *DBStore) existing(tx *gorm.DB, key string) (*models.Skill, error) {
	var m models.Skill
	err := tx.Where("skill_key = ?", key).Take(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("skills: read %s: %w", key, err)
	}
	return &m, nil
}

// SyncCatalog implements Store.
func (s *DBStore) SyncCatalog(ctx context.Context, recs []CatalogRecord) error {
	return s.owner(ctx, func(tx *gorm.DB) error {
		for _, r := range recs {
			old, err := s.existing(tx, r.Key)
			if err != nil {
				return err
			}
			if old != nil && old.ProjectID != nil {
				return fmt.Errorf("%w: skill %s is already a project skill of %s", ports.ErrConflict, r.Key, *old.ProjectID)
			}
			r.ProjectID = ""
			m := toModel(r)
			if err := upsert(tx, &m); err != nil {
				return fmt.Errorf("skills: sync %s: %w", r.Key, err)
			}
		}
		return nil
	})
}

// PutProjectSkill implements Store.
func (s *DBStore) PutProjectSkill(ctx context.Context, rec CatalogRecord) error {
	if rec.ProjectID == "" {
		return fmt.Errorf("%w: a project skill needs a project", ports.ErrInvalid)
	}
	return s.DB.WithSystem(ctx, rec.ProjectID, func(tx *gorm.DB) error {
		old, err := s.existing(tx, rec.Key)
		if err != nil {
			return err
		}
		if old != nil && (old.ProjectID == nil || *old.ProjectID != rec.ProjectID) {
			return fmt.Errorf("%w: skill key %s is taken", ports.ErrConflict, rec.Key)
		}
		m := toModel(rec)
		if err := upsert(tx, &m); err != nil {
			if keyTakenElsewhere(err) {
				return fmt.Errorf("%w: skill key %s is taken", ports.ErrConflict, rec.Key)
			}
			return fmt.Errorf("skills: store %s: %w", rec.Key, err)
		}
		return nil
	})
}

const (
	sqlStateUniqueViolation = "23505"
	sqlStateInsufficientPrv = "42501"
)

// keyTakenElsewhere reports whether an upsert on skill_key hit a row this
// tenant cannot see. The pre-insert read is filtered by row level security, so
// another project's row passes it and the collision surfaces from the write: a
// unique violation for a concurrent insert, or an RLS rejection when
// ON CONFLICT DO UPDATE reaches a row the policy hides.
func keyTakenElsewhere(err error) bool {
	var se interface{ SQLState() string }
	if !errors.As(err, &se) {
		return false
	}
	switch se.SQLState() {
	case sqlStateUniqueViolation, sqlStateInsufficientPrv:
		return true
	}
	return false
}

// Row implements Store. Platform rows are readable by every session.
func (s *DBStore) Row(ctx context.Context, key string) (CatalogRecord, error) {
	var out *models.Skill
	read := func(tx *gorm.DB) error {
		m, err := s.existing(tx, key)
		out = m
		return err
	}
	var err error
	if s.Owner != nil {
		err = s.Owner(ctx, read)
	} else {
		err = s.DB.Gorm().WithContext(ctx).Transaction(read)
	}
	if err != nil {
		return CatalogRecord{}, err
	}
	if out == nil {
		return CatalogRecord{}, fmt.Errorf("%w: skill %s", ports.ErrNotFound, key)
	}
	return fromModel(*out), nil
}

// ProjectCatalog implements Store.
func (s *DBStore) ProjectCatalog(ctx context.Context, projectID string) ([]CatalogRecord, error) {
	var rows []models.Skill
	err := s.DB.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).Order("skill_key").Find(&rows).Error
	})
	if err != nil {
		return nil, fmt.Errorf("skills: project catalog: %w", err)
	}
	out := make([]CatalogRecord, len(rows))
	for i, m := range rows {
		out[i] = fromModel(m)
	}
	return out, nil
}

// Pins implements Store.
func (s *DBStore) Pins(ctx context.Context, projectID string) ([]Pin, error) {
	var rows []models.ProjectSkill
	err := s.DB.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).Order("skill_key").Find(&rows).Error
	})
	if err != nil {
		return nil, fmt.Errorf("skills: pins: %w", err)
	}
	out := make([]Pin, len(rows))
	for i, m := range rows {
		out[i] = Pin{ProjectID: m.ProjectID, Key: m.SkillKey, Version: m.Version, Enabled: m.Enabled, Origin: m.Origin}
		if m.SourceDigest != nil {
			out[i].Digest = *m.SourceDigest
		}
	}
	return out, nil
}

// SetPin implements Store.
func (s *DBStore) SetPin(ctx context.Context, p Pin) error {
	m := models.ProjectSkill{ID: ids.New(), ProjectID: p.ProjectID, SkillKey: p.Key, Version: p.Version, Enabled: p.Enabled, Origin: p.Origin}
	if p.Digest != "" {
		d := p.Digest
		m.SourceDigest = &d
	}
	return s.DB.WithSystem(ctx, p.ProjectID, func(tx *gorm.DB) error {
		err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "project_id"}, {Name: "skill_key"}},
			DoUpdates: clause.AssignmentColumns([]string{"version", "enabled", "origin", "source_digest"}),
		}).Create(&m).Error
		if err != nil {
			return fmt.Errorf("skills: pin %s: %w", p.Key, err)
		}
		return nil
	})
}

// SetMaturity implements Store.
func (s *DBStore) SetMaturity(ctx context.Context, key, maturity string, manifest []byte) error {
	return s.owner(ctx, func(tx *gorm.DB) error {
		old, err := s.existing(tx, key)
		if err != nil {
			return err
		}
		if old == nil {
			return fmt.Errorf("%w: skill %s", ports.ErrNotFound, key)
		}
		old.Maturity = maturity
		if manifest != nil {
			old.Manifest = datatypes.JSON(manifest)
		}
		return upsert(tx, old)
	})
}
