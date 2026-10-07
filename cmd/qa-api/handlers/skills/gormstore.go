package skills

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// selftestRow maps qa_skill_selftests (009_skills.sql).
type selftestRow struct {
	ID        string         `gorm:"column:id;primaryKey"`
	ProjectID string         `gorm:"column:project_id"`
	SkillKey  string         `gorm:"column:skill_key"`
	Version   string         `gorm:"column:version"`
	Status    string         `gorm:"column:status"`
	Output    datatypes.JSON `gorm:"column:output;type:jsonb"`
	CreatedAt time.Time      `gorm:"column:created_at;autoCreateTime"`
}

func (selftestRow) TableName() string { return "qa_skill_selftests" }

// GormStore is the Postgres Store. Every call runs in one transaction scoped to
// the tenant of the caller's claims, so row level security decides what the
// caller sees; a call without claims is db.ErrNoTenant.
type GormStore struct {
	db     *db.DB
	claims func(context.Context) (common.Claims, bool)
}

var _ Store = (*GormStore)(nil)

// NewGormStore returns a Store over d. claims reads the caller's claims from
// the request context (auth.ClaimsFrom).
func NewGormStore(d *db.DB, claims func(context.Context) (common.Claims, bool)) *GormStore {
	return &GormStore{db: d, claims: claims}
}

func (s *GormStore) run(ctx context.Context, fn func(tx *gorm.DB) error) error {
	c, _ := s.claims(ctx)
	return s.db.WithTenant(ctx, c, fn)
}

func entryOf(row models.Skill) (CatalogEntry, error) {
	var m common.SkillManifest
	if err := json.Unmarshal(row.Manifest, &m); err != nil {
		return CatalogEntry{}, fmt.Errorf("skills: manifest of %s: %w", row.SkillKey, err)
	}
	e := entryFromManifest(m, row.Origin, deref(row.SourceDigest), deref(row.ProjectID))
	e.Key, e.Version, e.Maturity = row.SkillKey, row.Version, row.Maturity
	e.Manifest.Maturity = common.Maturity(row.Maturity)
	return e, nil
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

// Catalog implements Store.
func (s *GormStore) Catalog(ctx context.Context) ([]CatalogEntry, error) {
	var out []CatalogEntry
	err := s.run(ctx, func(tx *gorm.DB) error {
		var rows []models.Skill
		if err := tx.Order("skill_key").Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			e, err := entryOf(r)
			if err != nil {
				return err
			}
			out = append(out, e)
		}
		return nil
	})
	return out, err
}

// Skill implements Store.
func (s *GormStore) Skill(ctx context.Context, key string) (e CatalogEntry, found bool, err error) {
	err = s.run(ctx, func(tx *gorm.DB) error {
		e, found, err = skillIn(tx, key)
		return err
	})
	return e, found, err
}

func skillIn(tx *gorm.DB, key string) (CatalogEntry, bool, error) {
	var row models.Skill
	err := tx.Where("skill_key = ?", key).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return CatalogEntry{}, false, nil
	}
	if err != nil {
		return CatalogEntry{}, false, err
	}
	e, err := entryOf(row)
	return e, err == nil, err
}

// InsertSkill implements Store.
func (s *GormStore) InsertSkill(ctx context.Context, e CatalogEntry) error {
	manifest, err := json.Marshal(e.Manifest)
	if err != nil {
		return err
	}
	return s.run(ctx, func(tx *gorm.DB) error {
		if _, found, err := skillIn(tx, e.Key); err != nil || found {
			if found {
				return ErrDuplicate
			}
			return err
		}
		row := models.Skill{
			ID: ids.NewPrefixed("sk"), SkillKey: e.Key, Version: e.Version, Maturity: e.Maturity,
			Manifest: manifest, SourceDigest: ptr(e.SourceDigest), Origin: e.Origin, ProjectID: ptr(e.ProjectID),
		}
		if err := tx.Create(&row).Error; err != nil {
			if _, found, lookup := skillIn(tx, e.Key); lookup == nil && found {
				return ErrDuplicate
			}
			return err
		}
		return nil
	})
}

// SetMaturity implements Store.
func (s *GormStore) SetMaturity(ctx context.Context, key, maturity string) error {
	return s.run(ctx, func(tx *gorm.DB) error {
		var row models.Skill
		if err := tx.Where("skill_key = ?", key).Take(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		var m common.SkillManifest
		if err := json.Unmarshal(row.Manifest, &m); err != nil {
			return err
		}
		m.Maturity = common.Maturity(maturity)
		manifest, err := json.Marshal(m)
		if err != nil {
			return err
		}
		row.Maturity, row.Manifest = maturity, manifest
		return tx.Save(&row).Error
	})
}

// DeleteSkill implements Store.
func (s *GormStore) DeleteSkill(ctx context.Context, key string) error {
	return s.run(ctx, func(tx *gorm.DB) error {
		if err := tx.Where("skill_key = ?", key).Delete(&selftestRow{}).Error; err != nil {
			return err
		}
		if err := tx.Where("skill_key = ? AND NOT enabled", key).Delete(&models.ProjectSkill{}).Error; err != nil {
			return err
		}
		return tx.Where("skill_key = ?", key).Delete(&models.Skill{}).Error
	})
}

func pinOf(r models.ProjectSkill) Pin {
	return Pin{ProjectID: r.ProjectID, Key: r.SkillKey, Version: r.Version, Enabled: r.Enabled, Origin: r.Origin, SourceDigest: deref(r.SourceDigest)}
}

// Pins implements Store.
func (s *GormStore) Pins(ctx context.Context, projectID string) ([]Pin, error) {
	var out []Pin
	err := s.run(ctx, func(tx *gorm.DB) error {
		var rows []models.ProjectSkill
		if err := tx.Where("project_id = ?", projectID).Order("skill_key").Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, pinOf(r))
		}
		return nil
	})
	return out, err
}

// Pin implements Store.
func (s *GormStore) Pin(ctx context.Context, projectID, key string) (p Pin, found bool, err error) {
	err = s.run(ctx, func(tx *gorm.DB) error {
		var row models.ProjectSkill
		e := tx.Where("project_id = ? AND skill_key = ?", projectID, key).Take(&row).Error
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil
		}
		if e != nil {
			return e
		}
		p, found = pinOf(row), true
		return nil
	})
	return p, found, err
}

// SavePin implements Store.
func (s *GormStore) SavePin(ctx context.Context, p Pin) error {
	return s.run(ctx, func(tx *gorm.DB) error {
		var row models.ProjectSkill
		err := tx.Where("project_id = ? AND skill_key = ?", p.ProjectID, p.Key).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			row = models.ProjectSkill{ID: ids.NewPrefixed("ps"), ProjectID: p.ProjectID, SkillKey: p.Key}
		} else if err != nil {
			return err
		}
		row.Version, row.Enabled, row.Origin, row.SourceDigest = p.Version, p.Enabled, p.Origin, ptr(p.SourceDigest)
		return tx.Save(&row).Error
	})
}

// References implements Store.
func (s *GormStore) References(ctx context.Context, key string) (r Refs, err error) {
	err = s.run(ctx, func(tx *gorm.DB) error {
		var runCases, assets, pins int64
		if err := tx.Model(&models.RunCase{}).Where("skill_key = ?", key).Count(&runCases).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.TestAsset{}).Where("skill_key = ?", key).Count(&assets).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.ProjectSkill{}).Where("skill_key = ? AND enabled", key).Count(&pins).Error; err != nil {
			return err
		}
		r = Refs{RunCases: int(runCases), TestAssets: int(assets), ProjectSkills: int(pins)}
		return nil
	})
	return r, err
}

// InsertSelftest implements Store.
func (s *GormStore) InsertSelftest(ctx context.Context, t Selftest) error {
	output := datatypes.JSON(t.Output)
	if len(output) == 0 {
		output = datatypes.JSON("{}")
	}
	return s.run(ctx, func(tx *gorm.DB) error {
		row := selftestRow{ID: t.ID, ProjectID: t.ProjectID, SkillKey: t.SkillKey, Version: t.Version, Status: t.Status, Output: output}
		if !t.CreatedAt.IsZero() {
			row.CreatedAt = t.CreatedAt
		}
		return tx.Create(&row).Error
	})
}

// UpdateSelftest implements Store.
func (s *GormStore) UpdateSelftest(ctx context.Context, id, status string, output []byte) error {
	if len(output) == 0 {
		output = []byte("{}")
	}
	return s.run(ctx, func(tx *gorm.DB) error {
		res := tx.Model(&selftestRow{}).Where("id = ?", id).Updates(map[string]any{"status": status, "output": datatypes.JSON(output)})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// LatestSelftest implements Store.
func (s *GormStore) LatestSelftest(ctx context.Context, projectID, key string) (t Selftest, found bool, err error) {
	err = s.run(ctx, func(tx *gorm.DB) error {
		var row selftestRow
		e := tx.Where("project_id = ? AND skill_key = ?", projectID, key).Order("created_at DESC, id DESC").Take(&row).Error
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil
		}
		if e != nil {
			return e
		}
		t = Selftest{ID: row.ID, ProjectID: row.ProjectID, SkillKey: row.SkillKey, Version: row.Version, Status: row.Status, Output: json.RawMessage(row.Output), CreatedAt: row.CreatedAt}
		found = true
		return nil
	})
	return t, found, err
}
