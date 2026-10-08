package datasets

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/datasets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Catalog is the datasets.Catalog of the engine plus the project wide listing
// GET /v1/datasets needs.
type Catalog interface {
	datasets.Catalog
	// ListPage returns up to limit versions of the project ordered by name and
	// version, starting after the position the cursor names (empty for the first
	// page). next is empty on the last page.
	ListPage(ctx context.Context, projectID string, limit int, cursor string) (items []datasets.Record, next string, err error)
}

type position struct {
	Name    string `json:"n"`
	Version int    `json:"v"`
}

func encodeCursor(r datasets.Record) string {
	raw, _ := json.Marshal(position{Name: r.Name, Version: r.Version})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeCursor(cursor string) (position, error) {
	if cursor == "" {
		return position{}, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	var p position
	if err != nil || json.Unmarshal(raw, &p) != nil {
		return position{}, httpx.BadRequest("cursor is not valid")
	}
	return p, nil
}

func after(r datasets.Record, p position) bool {
	return r.Name > p.Name || (r.Name == p.Name && r.Version > p.Version)
}

// MemoryCatalog is a Catalog in memory, for tests and local runs.
type MemoryCatalog struct {
	mu   sync.Mutex
	rows map[string]datasets.Record
}

var _ Catalog = (*MemoryCatalog)(nil)

// NewMemoryCatalog returns an empty catalog.
func NewMemoryCatalog() *MemoryCatalog {
	return &MemoryCatalog{rows: map[string]datasets.Record{}}
}

// Create implements datasets.Catalog.
func (c *MemoryCatalog) Create(_ context.Context, r datasets.Record) (datasets.Record, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, x := range c.rows {
		if x.ProjectID == r.ProjectID && x.Name == r.Name && x.Version == r.Version {
			return datasets.Record{}, fmt.Errorf("%w: dataset %s v%d exists", ports.ErrConflict, r.Name, r.Version)
		}
	}
	r.CreatedAt = time.Now().UTC()
	c.rows[r.ID] = r
	return r, nil
}

// Get implements datasets.Catalog.
func (c *MemoryCatalog) Get(_ context.Context, projectID, id string) (datasets.Record, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.rows[id]
	if !ok || r.ProjectID != projectID {
		return datasets.Record{}, fmt.Errorf("%w: dataset %s", ports.ErrNotFound, id)
	}
	return r, nil
}

func (c *MemoryCatalog) sorted(projectID, name string) []datasets.Record {
	var out []datasets.Record
	for _, r := range c.rows {
		if r.ProjectID == projectID && (name == "" || r.Name == name) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Version < out[j].Version
	})
	return out
}

// List implements datasets.Catalog.
func (c *MemoryCatalog) List(_ context.Context, projectID, name string) ([]datasets.Record, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sorted(projectID, name), nil
}

// Delete implements datasets.Catalog.
func (c *MemoryCatalog) Delete(_ context.Context, projectID, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r, ok := c.rows[id]; ok && r.ProjectID == projectID {
		delete(c.rows, id)
	}
	return nil
}

// ListPage implements Catalog.
func (c *MemoryCatalog) ListPage(_ context.Context, projectID string, limit int, cursor string) ([]datasets.Record, string, error) {
	pos, err := decodeCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var page []datasets.Record
	for _, r := range c.sorted(projectID, "") {
		if cursor == "" || after(r, pos) {
			page = append(page, r)
		}
	}
	return cut(page, limit)
}

func cut(page []datasets.Record, limit int) ([]datasets.Record, string, error) {
	if len(page) <= limit {
		return page, "", nil
	}
	page = page[:limit]
	return page, encodeCursor(page[limit-1]), nil
}

// GormCatalog is the Catalog over qa_datasets. The engine side is
// datasets.GormCatalog; ListPage is the project wide query.
type GormCatalog struct {
	*datasets.GormCatalog
	db *db.DB
}

var _ Catalog = (*GormCatalog)(nil)

// NewGormCatalog returns a Catalog on d.
func NewGormCatalog(d *db.DB) *GormCatalog {
	return &GormCatalog{GormCatalog: datasets.NewGormCatalog(d), db: d}
}

// ListPage implements Catalog.
func (c *GormCatalog) ListPage(ctx context.Context, projectID string, limit int, cursor string) ([]datasets.Record, string, error) {
	pos, err := decodeCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	var out []datasets.Record
	err = c.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		q := tx.Where("project_id = ?", projectID)
		if cursor != "" {
			q = q.Where("(name, version) > (?, ?)", pos.Name, pos.Version)
		}
		var rows []models.Dataset
		if err := q.Order("name ASC, version ASC").Limit(limit + 1).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			r, err := recordOf(row)
			if err != nil {
				return err
			}
			out = append(out, r)
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return cut(out, limit)
}

func recordOf(m models.Dataset) (datasets.Record, error) {
	var st struct {
		datasets.Schema
		Generator string `json:"generator,omitempty"`
	}
	if err := json.Unmarshal(m.Schema, &st); err != nil {
		return datasets.Record{}, fmt.Errorf("datasets: row %s has an unreadable schema: %w", m.ID, err)
	}
	var counts map[string]int
	if len(m.RowCounts) > 0 {
		if err := json.Unmarshal(m.RowCounts, &counts); err != nil {
			return datasets.Record{}, fmt.Errorf("datasets: row %s has unreadable row counts: %w", m.ID, err)
		}
	}
	return datasets.Record{
		ID: m.ID, ProjectID: m.ProjectID, Name: m.Name, Version: m.Version, Schema: st.Schema, Seed: m.Seed,
		RowCounts: counts, ObjectKey: m.ObjectKey, Fingerprint: m.Fingerprint, Generator: st.Generator, CreatedAt: m.CreatedAt,
	}, nil
}
