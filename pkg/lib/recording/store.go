package recording

import (
	"context"
	"fmt"
	"sync"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// Store inserts the qa_recordings row of a finished recording.
type Store interface {
	// Insert records rec for run. bytes is the size of run.webm.
	Insert(ctx context.Context, run common.Run, rec common.Recording, bytes int64) error
}

// DBStore writes qa_recordings through the tenant-scoped database.
type DBStore struct{ DB *db.DB }

var _ Store = DBStore{}

// Insert implements Store. It runs as the run's project (WithSystem), so row
// level security applies exactly as it does for every worker write.
func (s DBStore) Insert(ctx context.Context, run common.Run, rec common.Recording, bytes int64) error {
	chapters := (*string)(nil)
	if rec.ChaptersKey != "" {
		chapters = &rec.ChaptersKey
	}
	duration := int(rec.DurationMs)
	row := models.Recording{
		ID: rec.ID, RunID: run.ID, Kind: rec.Kind, ObjectKey: rec.ObjectKey,
		ChaptersKey: chapters, DurationMs: &duration, Bytes: &bytes,
	}
	if err := s.DB.WithSystem(ctx, run.ProjectID, func(tx *gorm.DB) error {
		return tx.Create(&row).Error
	}); err != nil {
		return fmt.Errorf("recording: insert qa_recordings: %w", err)
	}
	return nil
}

// MemoryStore keeps the rows in memory, for tests of code that records.
type MemoryStore struct {
	mu   sync.Mutex
	rows []Row
}

// Row is one stored recording.
type Row struct {
	Run       common.Run
	Recording common.Recording
	Bytes     int64
}

var _ Store = (*MemoryStore)(nil)

// Insert implements Store.
func (m *MemoryStore) Insert(_ context.Context, run common.Run, rec common.Recording, bytes int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, Row{Run: run, Recording: rec, Bytes: bytes})
	return nil
}

// Rows returns the stored recordings in insert order.
func (m *MemoryStore) Rows() []Row {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Row(nil), m.rows...)
}
