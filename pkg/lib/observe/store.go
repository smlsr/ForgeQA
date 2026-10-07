package observe

import (
	"context"
	"fmt"
	"sync"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// MemoryStore keeps observation rows in memory, for tests and local runs.
type MemoryStore struct {
	mu   sync.Mutex
	rows []common.Observation
}

var _ Store = (*MemoryStore)(nil)

// Save implements Store.
func (m *MemoryStore) Save(_ context.Context, obs common.Observation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, obs)
	return nil
}

// Rows returns a copy of the saved rows in save order.
func (m *MemoryStore) Rows() []common.Observation {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]common.Observation(nil), m.rows...)
}

// DBStore writes qa_observations through GORM under the run's project, so row
// level security applies as it does for every worker write.
type DBStore struct {
	DB *db.DB
}

var _ Store = DBStore{}

// Save implements Store. The project comes from the run in ctx (WithRun).
func (s DBStore) Save(ctx context.Context, obs common.Observation) error {
	project := RunFrom(ctx).ProjectID
	if project == "" {
		return fmt.Errorf("observe: the run in the context has no project id")
	}
	row := models.Observation{ID: obs.ID, RunID: obs.RunID, Kind: obs.Kind, Source: obs.Source, Matched: obs.Matched}
	if obs.CaseID != "" {
		row.CaseID = &obs.CaseID
	}
	if obs.Query != "" {
		row.Query = &obs.Query
	}
	if obs.ExcerptKey != "" {
		row.ExcerptKey = &obs.ExcerptKey
	}
	return s.DB.WithSystem(ctx, project, func(tx *gorm.DB) error { return tx.Create(&row).Error })
}
