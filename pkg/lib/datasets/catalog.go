package datasets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Record is a qa_datasets row.
type Record struct {
	ID          string
	ProjectID   string
	Name        string
	Version     int
	Schema      Schema
	Seed        int64
	RowCounts   map[string]int
	ObjectKey   string
	Fingerprint string
	// Generator is the GeneratorVersion the rows were made with. qa_datasets has
	// no column for it, so the catalog keeps it inside the stored schema document
	// under "generator".
	Generator string
	CreatedAt time.Time
}

// Catalog stores the qa_datasets rows. Create returns ports.ErrConflict when the
// (project, name, version) exists and ports.ErrNotFound is returned by Get for
// an unknown id.
type Catalog interface {
	Create(ctx context.Context, r Record) (Record, error)
	Get(ctx context.Context, projectID, id string) (Record, error)
	// List returns the versions of one name, oldest first.
	List(ctx context.Context, projectID, name string) ([]Record, error)
	// Delete removes a row; an unknown id is not an error.
	Delete(ctx context.Context, projectID, id string) error
}

// MemoryCatalog is a Catalog in memory, for tests and local runs.
type MemoryCatalog struct {
	mu   sync.Mutex
	rows map[string]Record
	now  func() time.Time
}

// NewMemoryCatalog returns an empty catalog.
func NewMemoryCatalog() *MemoryCatalog {
	return &MemoryCatalog{rows: map[string]Record{}, now: func() time.Time { return time.Now().UTC() }}
}

// Create implements Catalog.
func (c *MemoryCatalog) Create(_ context.Context, r Record) (Record, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, x := range c.rows {
		if x.ProjectID == r.ProjectID && x.Name == r.Name && x.Version == r.Version {
			return Record{}, fmt.Errorf("%w: dataset %s v%d exists", ports.ErrConflict, r.Name, r.Version)
		}
	}
	r.CreatedAt = c.now()
	c.rows[r.ID] = r
	return r, nil
}

// Get implements Catalog.
func (c *MemoryCatalog) Get(_ context.Context, projectID, id string) (Record, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.rows[id]
	if !ok || r.ProjectID != projectID {
		return Record{}, fmt.Errorf("%w: dataset %s", ports.ErrNotFound, id)
	}
	return r, nil
}

// List implements Catalog.
func (c *MemoryCatalog) List(_ context.Context, projectID, name string) ([]Record, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []Record
	for _, r := range c.rows {
		if r.ProjectID == projectID && r.Name == name {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

// Delete implements Catalog.
func (c *MemoryCatalog) Delete(_ context.Context, projectID, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r, ok := c.rows[id]; ok && r.ProjectID == projectID {
		delete(c.rows, id)
	}
	return nil
}

// GormCatalog stores the rows in qa_datasets through db.WithSystem, so row level
// security applies exactly as it does for every other worker query.
type GormCatalog struct{ db *db.DB }

// NewGormCatalog returns a Catalog on d.
func NewGormCatalog(d *db.DB) *GormCatalog { return &GormCatalog{db: d} }

// storedSchema is what the schema column holds: the schema plus the generator
// version it was generated with.
type storedSchema struct {
	Schema
	Generator string `json:"generator,omitempty"`
}

func toModel(r Record) (models.Dataset, error) {
	schema, err := json.Marshal(storedSchema{Schema: r.Schema, Generator: r.Generator})
	if err != nil {
		return models.Dataset{}, err
	}
	counts, err := json.Marshal(r.RowCounts)
	if err != nil {
		return models.Dataset{}, err
	}
	return models.Dataset{
		ID: r.ID, ProjectID: r.ProjectID, Name: r.Name, Version: r.Version, Schema: datatypes.JSON(schema),
		Seed: r.Seed, RowCounts: datatypes.JSON(counts), ObjectKey: r.ObjectKey, Fingerprint: r.Fingerprint,
	}, nil
}

func fromModel(m models.Dataset) (Record, error) {
	var st storedSchema
	if err := json.Unmarshal(m.Schema, &st); err != nil {
		return Record{}, fmt.Errorf("datasets: row %s has an unreadable schema: %w", m.ID, err)
	}
	var counts map[string]int
	if len(m.RowCounts) > 0 {
		if err := json.Unmarshal(m.RowCounts, &counts); err != nil {
			return Record{}, fmt.Errorf("datasets: row %s has unreadable row counts: %w", m.ID, err)
		}
	}
	return Record{
		ID: m.ID, ProjectID: m.ProjectID, Name: m.Name, Version: m.Version, Schema: st.Schema, Seed: m.Seed,
		RowCounts: counts, ObjectKey: m.ObjectKey, Fingerprint: m.Fingerprint, Generator: st.Generator, CreatedAt: m.CreatedAt,
	}, nil
}

// Create implements Catalog.
func (c *GormCatalog) Create(ctx context.Context, r Record) (Record, error) {
	m, err := toModel(r)
	if err != nil {
		return Record{}, err
	}
	var out Record
	err = c.db.WithSystem(ctx, r.ProjectID, func(tx *gorm.DB) error {
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&m)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("%w: dataset %s v%d exists", ports.ErrConflict, r.Name, r.Version)
		}
		var row models.Dataset
		if err := tx.Where("id = ?", r.ID).Take(&row).Error; err != nil {
			return err
		}
		out, err = fromModel(row)
		return err
	})
	return out, err
}

// Get implements Catalog.
func (c *GormCatalog) Get(ctx context.Context, projectID, id string) (Record, error) {
	var out Record
	err := c.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var row models.Dataset
		err := tx.Where("project_id = ? AND id = ?", projectID, id).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("%w: dataset %s", ports.ErrNotFound, id)
		}
		if err != nil {
			return err
		}
		out, err = fromModel(row)
		return err
	})
	return out, err
}

// List implements Catalog.
func (c *GormCatalog) List(ctx context.Context, projectID, name string) ([]Record, error) {
	var out []Record
	err := c.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var rows []models.Dataset
		if err := tx.Where("project_id = ? AND name = ?", projectID, name).Order("version ASC").Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			r, err := fromModel(row)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return nil
	})
	return out, err
}

// Delete implements Catalog.
func (c *GormCatalog) Delete(ctx context.Context, projectID, id string) error {
	return c.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", projectID, id).Delete(&models.Dataset{}).Error
	})
}
