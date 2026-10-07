package models

import (
	"context"
	"fmt"
	"sync"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	dbmodels "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// LedgerSink records one unit of work. Its method set equals ports.LedgerSink,
// so the pipeline's ledger recorder satisfies it too; the default
// implementation is GormLedger.
type LedgerSink interface {
	// Append writes one entry. An entry without ProjectID or Kind returns ports.ErrInvalid.
	Append(ctx context.Context, entry common.LedgerEntry) error
}

var _ LedgerSink = ports.LedgerSink(nil)

// SpendReader totals what a run has spent.
type SpendReader interface {
	// RunSpend returns the sum of cost_usd_micros of the run's ledger rows.
	RunSpend(ctx context.Context, projectID, runID string) (int64, error)
}

func validEntry(e common.LedgerEntry) error {
	if e.ProjectID == "" || e.Kind == "" {
		return fmt.Errorf("%w: ledger entry needs projectId and kind", ports.ErrInvalid)
	}
	return nil
}

// GormLedger appends to qa_work_ledger through db.WithSystem, so row level
// security scopes the write to the project's tenant.
type GormLedger struct{ db *db.DB }

var (
	_ LedgerSink  = (*GormLedger)(nil)
	_ SpendReader = (*GormLedger)(nil)
)

// NewGormLedger returns a ledger over d.
func NewGormLedger(d *db.DB) *GormLedger { return &GormLedger{db: d} }

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Append implements LedgerSink.
func (l *GormLedger) Append(ctx context.Context, e common.LedgerEntry) error {
	if err := validEntry(e); err != nil {
		return err
	}
	id := e.ID
	if id == "" {
		id = ids.New()
	}
	tokensIn, tokensOut, cost, wall := e.TokensIn, e.TokensOut, e.CostUsdMicros, int(e.WallMs)
	row := dbmodels.WorkLedger{
		ID:            id,
		ProjectID:     e.ProjectID,
		RunID:         strPtr(e.RunID),
		Kind:          e.Kind,
		TokensIn:      &tokensIn,
		TokensOut:     &tokensOut,
		CostUSDMicros: &cost,
		WallMs:        &wall,
		Stage:         strPtr(string(e.Stage)),
		Model:         strPtr(e.Model),
		SkillKey:      strPtr(e.SkillKey),
		TicketRef:     strPtr(e.TicketRef),
		PRRef:         strPtr(e.PRRef),
	}
	err := l.db.WithSystem(ctx, e.ProjectID, func(tx *gorm.DB) error { return tx.Create(&row).Error })
	if err != nil {
		return fmt.Errorf("models: append ledger row: %w", err)
	}
	return nil
}

// RunSpend implements SpendReader.
func (l *GormLedger) RunSpend(ctx context.Context, projectID, runID string) (int64, error) {
	var total int64
	err := l.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Model(&dbmodels.WorkLedger{}).
			Where("project_id = ? AND run_id = ?", projectID, runID).
			Select("COALESCE(SUM(cost_usd_micros), 0)").Scan(&total).Error
	})
	if err != nil {
		return 0, fmt.Errorf("models: read run spend: %w", err)
	}
	return total, nil
}

// MemoryLedger is an in-memory LedgerSink and SpendReader for tests and
// database-less dev runs.
type MemoryLedger struct {
	mu      sync.Mutex
	entries []common.LedgerEntry
}

var (
	_ LedgerSink  = (*MemoryLedger)(nil)
	_ SpendReader = (*MemoryLedger)(nil)
)

// Append implements LedgerSink.
func (l *MemoryLedger) Append(_ context.Context, e common.LedgerEntry) error {
	if err := validEntry(e); err != nil {
		return err
	}
	if e.ID == "" {
		e.ID = ids.New()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, e)
	return nil
}

// RunSpend implements SpendReader.
func (l *MemoryLedger) RunSpend(_ context.Context, projectID, runID string) (int64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var total int64
	for _, e := range l.entries {
		if e.ProjectID == projectID && e.RunID == runID {
			total += e.CostUsdMicros
		}
	}
	return total, nil
}

// Entries returns a copy of every entry appended, in order.
func (l *MemoryLedger) Entries() []common.LedgerEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]common.LedgerEntry(nil), l.entries...)
}
