package models

import (
	"context"
	"fmt"
	"sync"

	"github.com/rs/zerolog"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// KindModelCall is the qa_work_ledger kind of a provider call.
const KindModelCall = "model_call"

// LedgerSink records one unit of work. W-002's ledger.Recorder implements the
// same method, so stages and skills share one sink; ports.LedgerSink has the
// same shape.
type LedgerSink interface {
	// Append writes one entry. An entry without ProjectID or Kind returns ErrInvalid.
	Append(ctx context.Context, entry common.LedgerEntry) error
}

// SpendReader totals what a run has spent.
type SpendReader interface {
	// RunSpend returns the sum of cost_usd_micros of every ledger row of runID.
	RunSpend(ctx context.Context, projectID, runID string) (int64, error)
}

func validEntry(e common.LedgerEntry) error {
	if e.ProjectID == "" || e.Kind == "" {
		return fmt.Errorf("%w: ledger entry needs projectId and kind", ErrInvalid)
	}
	return nil
}

// MemoryLedger keeps entries in memory. It is a LedgerSink and a SpendReader.
type MemoryLedger struct {
	mu      sync.Mutex
	entries []common.LedgerEntry
}

var (
	_ LedgerSink  = (*MemoryLedger)(nil)
	_ SpendReader = (*MemoryLedger)(nil)
)

// Append implements LedgerSink.
func (m *MemoryLedger) Append(_ context.Context, e common.LedgerEntry) error {
	if err := validEntry(e); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if e.ID == "" {
		e.ID = ids.New()
	}
	m.entries = append(m.entries, e)
	return nil
}

// Entries returns a copy of every appended entry.
func (m *MemoryLedger) Entries() []common.LedgerEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]common.LedgerEntry(nil), m.entries...)
}

// RunSpend implements SpendReader.
func (m *MemoryLedger) RunSpend(_ context.Context, projectID, runID string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var sum int64
	for _, e := range m.entries {
		if e.ProjectID == projectID && e.RunID == runID {
			sum += e.CostUsdMicros
		}
	}
	return sum, nil
}

// DBLedger appends to qa_work_ledger as the entry's project and reads run spend
// from it. It is the default LedgerSink.
type DBLedger struct{ DB *db.DB }

var (
	_ LedgerSink  = DBLedger{}
	_ SpendReader = DBLedger{}
)

// Append implements LedgerSink.
func (l DBLedger) Append(ctx context.Context, e common.LedgerEntry) error {
	if err := validEntry(e); err != nil {
		return err
	}
	if e.ID == "" {
		e.ID = ids.New()
	}
	row := models.WorkLedger{
		ID: e.ID, ProjectID: e.ProjectID, Kind: e.Kind,
		TokensIn: &e.TokensIn, TokensOut: &e.TokensOut, CostUSDMicros: &e.CostUsdMicros,
		RunID: nilIfEmpty(e.RunID), Stage: nilIfEmpty(string(e.Stage)), Model: nilIfEmpty(e.Model),
		SkillKey: nilIfEmpty(e.SkillKey), TicketRef: nilIfEmpty(e.TicketRef), PRRef: nilIfEmpty(e.PRRef),
	}
	wall := int(e.WallMs)
	row.WallMs = &wall
	return l.DB.WithSystem(ctx, e.ProjectID, func(tx *gorm.DB) error {
		return tx.Create(&row).Error
	})
}

// RunSpend implements SpendReader.
func (l DBLedger) RunSpend(ctx context.Context, projectID, runID string) (int64, error) {
	var sum int64
	err := l.DB.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Model(&models.WorkLedger{}).Where("run_id = ?", runID).
			Select("COALESCE(SUM(cost_usd_micros), 0)").Scan(&sum).Error
	})
	return sum, err
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// EventedSink publishes com.forgeqa.ledger.appended after every append that
// the inner sink accepted. A publish failure is logged and does not fail the
// append: the ledger row is the record, the event only feeds live cost.
type EventedSink struct {
	Inner     LedgerSink
	Publisher bus.Publisher
	Logger    zerolog.Logger
}

var _ LedgerSink = EventedSink{}

// Append implements LedgerSink. The event carries ids, kind, model, stage and
// cost only, never token counts or text.
func (s EventedSink) Append(ctx context.Context, e common.LedgerEntry) error {
	if err := s.Inner.Append(ctx, e); err != nil {
		return err
	}
	if s.Publisher == nil {
		return nil
	}
	data := map[string]any{
		"projectId": e.ProjectID, "runId": e.RunID, "kind": e.Kind, "costUsdMicros": e.CostUsdMicros,
	}
	if e.Model != "" {
		data["model"] = e.Model
	}
	if e.Stage != "" {
		data["stage"] = string(e.Stage)
	}
	if err := s.Publisher.Publish(ctx, bus.Event{Type: bus.TypeLedgerAppended, Data: data}); err != nil {
		s.Logger.Warn().Str("module", "models").Str("project_id", e.ProjectID).Str("run_id", e.RunID).
			Err(err).Msg("ledger_event_publish_failed")
	}
	return nil
}
