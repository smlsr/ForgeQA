package inventory

import (
	"context"
	"sort"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// ACLink ties a file to an acceptance criterion of a ticket.
type ACLink struct {
	ACID      string
	TicketRef string
}

// FileRow is one qa_inventory_files row with the qa_inventory_ac_map rows of the file.
type FileRow struct {
	Path       string
	Kind       Kind
	FlakeScore float64
	LastSeenAt time.Time
	ACs        []ACLink
}

// Store persists the inventory of a project.
type Store interface {
	// Upsert writes one row per path (insert, or update kind, flake score and
	// last seen time of the existing row) and adds the AC links. It never
	// removes a link another writer made.
	Upsert(ctx context.Context, projectID string, rows []FileRow) error
	// Remove deletes the rows and links of files that no longer exist.
	Remove(ctx context.Context, projectID string, paths []string) error
}

// MemStore is an in-memory Store for tests and local runs.
type MemStore struct {
	mu    sync.Mutex
	files map[string]map[string]FileRow
	links map[string]map[string]map[ACLink]bool
}

// NewMemStore returns an empty store.
func NewMemStore() *MemStore {
	return &MemStore{files: map[string]map[string]FileRow{}, links: map[string]map[string]map[ACLink]bool{}}
}

var _ Store = (*MemStore)(nil)

// Upsert implements Store.
func (m *MemStore) Upsert(_ context.Context, projectID string, rows []FileRow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.files[projectID] == nil {
		m.files[projectID], m.links[projectID] = map[string]FileRow{}, map[string]map[ACLink]bool{}
	}
	for _, r := range rows {
		m.files[projectID][r.Path] = FileRow{Path: r.Path, Kind: r.Kind, FlakeScore: r.FlakeScore, LastSeenAt: r.LastSeenAt}
		if m.links[projectID][r.Path] == nil {
			m.links[projectID][r.Path] = map[ACLink]bool{}
		}
		for _, l := range r.ACs {
			m.links[projectID][r.Path][l] = true
		}
	}
	return nil
}

// Remove implements Store.
func (m *MemStore) Remove(_ context.Context, projectID string, paths []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range paths {
		delete(m.files[projectID], p)
		delete(m.links[projectID], p)
	}
	return nil
}

// Rows returns the stored rows of a project sorted by path, each with its AC links.
func (m *MemStore) Rows(projectID string) []FileRow {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []FileRow
	for p, r := range m.files[projectID] {
		for l := range m.links[projectID][p] {
			r.ACs = append(r.ACs, l)
		}
		sort.Slice(r.ACs, func(i, j int) bool {
			if r.ACs[i].ACID != r.ACs[j].ACID {
				return r.ACs[i].ACID < r.ACs[j].ACID
			}
			return r.ACs[i].TicketRef < r.ACs[j].TicketRef
		})
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

const upsertBatch = 200

// GormStore is the Store over qa_inventory_files and qa_inventory_ac_map. Every
// call runs inside db.WithSystem for the project, so row level security scopes
// it to the project's tenant.
type GormStore struct{ db *db.DB }

// NewGormStore returns a Store over d.
func NewGormStore(d *db.DB) *GormStore { return &GormStore{db: d} }

var _ Store = (*GormStore)(nil)

// Upsert implements Store. Files are keyed by (project_id, path), so a file
// keeps its id across rebuilds and manual AC links made through the API stay valid.
func (s *GormStore) Upsert(ctx context.Context, projectID string, rows []FileRow) error {
	if len(rows) == 0 {
		return nil
	}
	return s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		files := make([]models.InventoryFile, 0, len(rows))
		for _, r := range rows {
			kind, flake, seen := string(r.Kind), float32(r.FlakeScore), r.LastSeenAt
			files = append(files, inventoryFile(projectID, r.Path, &kind, &flake, &seen))
		}
		err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "project_id"}, {Name: "path"}},
			DoUpdates: clause.AssignmentColumns([]string{"kind", "flake_score", "last_seen_at"}),
		}).CreateInBatches(&files, upsertBatch).Error
		if err != nil {
			return err
		}
		return s.link(tx, projectID, rows)
	})
}

func (s *GormStore) link(tx *gorm.DB, projectID string, rows []FileRow) error {
	paths := make([]string, 0, len(rows))
	for _, r := range rows {
		if len(r.ACs) > 0 {
			paths = append(paths, r.Path)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	idOf := map[string]string{}
	for lo := 0; lo < len(paths); lo += upsertBatch {
		var found []fileID
		if err := tx.Table("qa_inventory_files").Select("id, path").
			Where("project_id = ? AND path IN ?", projectID, paths[lo:min(lo+upsertBatch, len(paths))]).Scan(&found).Error; err != nil {
			return err
		}
		for _, f := range found {
			idOf[f.Path] = f.ID
		}
	}
	var links []inventoryLink
	for _, r := range rows {
		for _, l := range r.ACs {
			if id, ok := idOf[r.Path]; ok {
				links = append(links, inventoryLink{FileID: id, ACID: l.ACID, TicketRef: l.TicketRef})
			}
		}
	}
	if len(links) == 0 {
		return nil
	}
	return tx.Table("qa_inventory_ac_map").Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&links, upsertBatch).Error
}

// Remove implements Store.
func (s *GormStore) Remove(ctx context.Context, projectID string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	return s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		sub := tx.Table("qa_inventory_files").Select("id").Where("project_id = ? AND path IN ?", projectID, paths)
		if err := tx.Exec("DELETE FROM qa_inventory_ac_map WHERE file_id IN (?)", sub).Error; err != nil {
			return err
		}
		return tx.Exec("DELETE FROM qa_inventory_files WHERE project_id = ? AND path IN ?", projectID, paths).Error
	})
}

type fileID struct {
	ID   string `gorm:"column:id"`
	Path string `gorm:"column:path"`
}

type inventoryLink struct {
	FileID    string `gorm:"column:file_id"`
	ACID      string `gorm:"column:ac_id"`
	TicketRef string `gorm:"column:ticket_ref"`
}

func inventoryFile(projectID, path string, kind *string, flake *float32, seen *time.Time) models.InventoryFile {
	return models.InventoryFile{ID: ids.New(), ProjectID: projectID, Path: path, Kind: kind, FlakeScore: flake, LastSeenAt: seen}
}
