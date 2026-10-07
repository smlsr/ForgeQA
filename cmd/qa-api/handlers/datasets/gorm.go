package datasets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	libds "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/datasets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// CustomVerifierSkillKey is the skill_key of a run case that ran a custom
// verifier; its asset_id is the verifier id.
const CustomVerifierSkillKey = "custom-verifier"

// errNoClaims is returned by a Gorm store called without the caller's claims.
var errNoClaims = errors.New("datasets: the request context carries no claims")

// inTenant runs fn in a transaction scoped to the tenant of the caller whose
// claims the auth middleware put on ctx.
func inTenant(ctx context.Context, d *db.DB, fn func(tx *gorm.DB) error) error {
	claims, ok := auth.ClaimsFrom(ctx)
	if !ok {
		return errNoClaims
	}
	return d.WithTenant(ctx, claims, fn)
}

// GormCatalog is the Catalog on qa_datasets: the engine's own catalog for
// create, get and per-name listing, and a project-wide listing on top.
type GormCatalog struct {
	*libds.GormCatalog
	db *db.DB
}

var _ Catalog = (*GormCatalog)(nil)

// NewGormCatalog returns a Catalog on d.
func NewGormCatalog(d *db.DB) *GormCatalog {
	return &GormCatalog{GormCatalog: libds.NewGormCatalog(d), db: d}
}

// ListAll implements Catalog. It does not read the schema column.
func (c *GormCatalog) ListAll(ctx context.Context, projectID string) ([]libds.Record, error) {
	var out []libds.Record
	err := inTenant(ctx, c.db, func(tx *gorm.DB) error {
		var rows []models.Dataset
		err := tx.Select("id", "project_id", "name", "version", "seed", "row_counts", "object_key", "fingerprint", "created_at").
			Where("project_id = ?", projectID).Order("name ASC, version ASC").Find(&rows).Error
		if err != nil {
			return err
		}
		for _, m := range rows {
			var counts map[string]int
			if len(m.RowCounts) > 0 {
				if err := json.Unmarshal(m.RowCounts, &counts); err != nil {
					return fmt.Errorf("datasets: row %s has unreadable row counts: %w", m.ID, err)
				}
			}
			out = append(out, libds.Record{
				ID: m.ID, ProjectID: m.ProjectID, Name: m.Name, Version: m.Version, Seed: m.Seed,
				RowCounts: counts, ObjectKey: m.ObjectKey, Fingerprint: m.Fingerprint, CreatedAt: m.CreatedAt,
			})
		}
		return nil
	})
	return out, err
}

// GormVerifierStore is the VerifierStore on qa_custom_verifiers.
type GormVerifierStore struct{ db *db.DB }

var _ VerifierStore = (*GormVerifierStore)(nil)

// NewGormVerifierStore returns a VerifierStore on d.
func NewGormVerifierStore(d *db.DB) *GormVerifierStore { return &GormVerifierStore{db: d} }

func verifierFromModel(m models.CustomVerifier) (Verifier, error) {
	var manifest common.VerifierManifest
	if err := json.Unmarshal(m.Manifest, &manifest); err != nil {
		return Verifier{}, fmt.Errorf("datasets: verifier %s has an unreadable manifest: %w", m.ID, err)
	}
	return Verifier{
		ID: m.ID, ProjectID: m.ProjectID, Name: m.Name, Path: m.Path, Manifest: manifest,
		Fingerprint: m.Fingerprint, Approved: m.Approved,
	}, nil
}

// Upsert implements VerifierStore.
func (s *GormVerifierStore) Upsert(ctx context.Context, v Verifier) (Verifier, error) {
	manifest, err := json.Marshal(v.Manifest)
	if err != nil {
		return Verifier{}, err
	}
	var out Verifier
	err = inTenant(ctx, s.db, func(tx *gorm.DB) error {
		var row models.CustomVerifier
		err := tx.Where("project_id = ? AND name = ?", v.ProjectID, v.Name).Take(&row).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			row = models.CustomVerifier{ID: ids.New(), ProjectID: v.ProjectID, Name: v.Name}
		case err != nil:
			return err
		default:
			row.Approved = row.Approved && row.Fingerprint == v.Fingerprint
		}
		row.Path, row.Manifest, row.Fingerprint = v.Path, datatypes.JSON(manifest), v.Fingerprint
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		out, err = verifierFromModel(row)
		return err
	})
	return out, err
}

// List implements VerifierStore.
func (s *GormVerifierStore) List(ctx context.Context, projectID string) ([]Verifier, error) {
	var out []Verifier
	err := inTenant(ctx, s.db, func(tx *gorm.DB) error {
		var rows []models.CustomVerifier
		if err := tx.Where("project_id = ?", projectID).Order("name ASC").Find(&rows).Error; err != nil {
			return err
		}
		for _, m := range rows {
			v, err := verifierFromModel(m)
			if err != nil {
				return err
			}
			out = append(out, v)
		}
		return nil
	})
	return out, err
}

func (s *GormVerifierStore) load(tx *gorm.DB, projectID, id string) (models.CustomVerifier, error) {
	var row models.CustomVerifier
	err := tx.Where("project_id = ? AND id = ?", projectID, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, fmt.Errorf("%w: verifier %s", ports.ErrNotFound, id)
	}
	return row, err
}

// Get implements VerifierStore.
func (s *GormVerifierStore) Get(ctx context.Context, projectID, id string) (Verifier, error) {
	var out Verifier
	err := inTenant(ctx, s.db, func(tx *gorm.DB) error {
		row, err := s.load(tx, projectID, id)
		if err != nil {
			return err
		}
		out, err = verifierFromModel(row)
		return err
	})
	return out, err
}

// Approve implements VerifierStore.
func (s *GormVerifierStore) Approve(ctx context.Context, projectID, id string) (Verifier, error) {
	var out Verifier
	err := inTenant(ctx, s.db, func(tx *gorm.DB) error {
		row, err := s.load(tx, projectID, id)
		if err != nil {
			return err
		}
		row.Approved = true
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		out, err = verifierFromModel(row)
		return err
	})
	return out, err
}

// Delete implements VerifierStore.
func (s *GormVerifierStore) Delete(ctx context.Context, projectID, id string) error {
	return inTenant(ctx, s.db, func(tx *gorm.DB) error {
		row, err := s.load(tx, projectID, id)
		if err != nil {
			return err
		}
		return tx.Delete(&row).Error
	})
}

// GormUsage is the VerifierUsage on qa_run_cases: a run case of the project
// whose skill_key is CustomVerifierSkillKey and whose asset_id is the verifier id.
type GormUsage struct{ db *db.DB }

var _ VerifierUsage = (*GormUsage)(nil)

// NewGormUsage returns a VerifierUsage on d.
func NewGormUsage(d *db.DB) *GormUsage { return &GormUsage{db: d} }

// Referenced implements VerifierUsage.
func (u *GormUsage) Referenced(ctx context.Context, projectID, id string) (bool, error) {
	var n int64
	err := inTenant(ctx, u.db, func(tx *gorm.DB) error {
		return tx.Table("qa_run_cases AS c").
			Joins("JOIN qa_runs r ON r.id = c.run_id").
			Where("r.project_id = ? AND c.skill_key = ? AND c.asset_id = ?", projectID, CustomVerifierSkillKey, id).
			Count(&n).Error
	})
	return n > 0, err
}
