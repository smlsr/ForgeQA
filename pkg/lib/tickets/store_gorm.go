package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/q"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// GormStore is the Store over qa_tickets_local, qa_runs, qa_stage_results and
// qa_test_step_sets. Every call runs in one tenant-scoped transaction.
type GormStore struct {
	db *db.DB
}

// NewGormStore returns a Store that reads and writes through d.
func NewGormStore(d *db.DB) *GormStore { return &GormStore{db: d} }

const refMatch = "project_id = ? AND (temp_or_key = ? OR jira_key = ?)"

// createAttempts bounds the retries of a LOCAL-<n> insert that lost a race for
// the same number.
const createAttempts = 4

func recordOf(row models.TicketLocal) (Record, error) {
	var t common.Ticket
	if err := json.Unmarshal(row.Payload, &t); err != nil {
		return Record{}, fmt.Errorf("tickets: payload of %s: %w", row.TempOrKey, err)
	}
	r := Record{
		ID: row.ID, ProjectID: row.ProjectID, Ref: row.TempOrKey,
		Source: common.TicketSource(row.Source), Payload: t, UpdatedAt: row.UpdatedAt.UTC(),
	}
	if row.JiraKey != nil {
		r.JiraKey = *row.JiraKey
	}
	if row.RawText != nil {
		r.RawText = *row.RawText
	}
	if row.GateStatus != nil {
		r.GateStatus = *row.GateStatus
	}
	return r, nil
}

func fillRow(row *models.TicketLocal, r Record) error {
	payload, err := json.Marshal(r.Payload)
	if err != nil {
		return err
	}
	row.Payload = datatypes.JSON(payload)
	row.Source = string(r.Source)
	row.JiraKey = nilIfEmpty(r.JiraKey)
	row.RawText = nilIfEmpty(r.RawText)
	row.GateStatus = nilIfEmpty(r.GateStatus)
	return nil
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func isUniqueViolation(err error) bool {
	return err != nil && (errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(err.Error(), "SQLSTATE 23505"))
}

// Create implements Store.
func (s *GormStore) Create(ctx context.Context, projectID string, r Record) (Record, error) {
	var out Record
	for attempt := 1; ; attempt++ {
		err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
			ref := r.JiraKey
			if ref == "" {
				var n int
				if err := tx.Raw(`SELECT COALESCE(MAX(CAST(SUBSTRING(temp_or_key FROM 7) AS INT)), 0)
					FROM qa_tickets_local WHERE project_id = ? AND temp_or_key ~ '^LOCAL-[0-9]+$'`, projectID).Scan(&n).Error; err != nil {
					return err
				}
				ref = fmt.Sprintf("%s%d", LocalPrefix, n+1)
			}
			row := models.TicketLocal{ID: ids.New(), ProjectID: projectID, TempOrKey: ref}
			if err := fillRow(&row, r); err != nil {
				return err
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			if err := tx.Where("id = ?", row.ID).Take(&row).Error; err != nil {
				return err
			}
			var convErr error
			out, convErr = recordOf(row)
			return convErr
		})
		if err == nil {
			return out, nil
		}
		if isUniqueViolation(err) {
			if r.JiraKey != "" || attempt >= createAttempts {
				return Record{}, fmt.Errorf("%w: ticket already exists", ports.ErrConflict)
			}
			continue
		}
		return Record{}, fmt.Errorf("tickets: create: %w", err)
	}
}

// Get implements Store.
func (s *GormStore) Get(ctx context.Context, projectID, ref string) (Record, error) {
	var row models.TicketLocal
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where(refMatch, projectID, ref, ref).Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Record{}, fmt.Errorf("%w: ticket %s", ports.ErrNotFound, ref)
	}
	if err != nil {
		return Record{}, fmt.Errorf("tickets: read %s: %w", ref, err)
	}
	return recordOf(row)
}

// Update implements Store.
func (s *GormStore) Update(ctx context.Context, projectID, ref string, ifMatch *time.Time, mutate func(*Record) error) (Record, error) {
	var out Record
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var row models.TicketLocal
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(refMatch, projectID, ref, ref).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("%w: ticket %s", ports.ErrNotFound, ref)
		}
		if err != nil {
			return err
		}
		cur, err := recordOf(row)
		if err != nil {
			return err
		}
		if ifMatch != nil && !cur.UpdatedAt.Equal(*ifMatch) {
			return fmt.Errorf("%w: ticket %s changed since it was read", ports.ErrConflict, ref)
		}
		next := cur
		if err := mutate(&next); err != nil {
			return err
		}
		if next.JiraKey != "" && next.JiraKey != cur.JiraKey {
			var taken int64
			if err := tx.Model(&models.TicketLocal{}).
				Where("project_id = ? AND id <> ? AND (temp_or_key = ? OR jira_key = ?)", projectID, row.ID, next.JiraKey, next.JiraKey).
				Count(&taken).Error; err != nil {
				return err
			}
			if taken > 0 {
				return fmt.Errorf("%w: %s is already used by another ticket", ports.ErrConflict, next.JiraKey)
			}
		}
		if err := fillRow(&row, next); err != nil {
			return err
		}
		row.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		out, err = recordOf(row)
		return err
	})
	if err != nil {
		if isUniqueViolation(err) {
			return Record{}, fmt.Errorf("%w: ticket key is already in use", ports.ErrConflict)
		}
		if errors.Is(err, ports.ErrNotFound) || errors.Is(err, ports.ErrConflict) || errors.Is(err, ErrInvalid) {
			return Record{}, err
		}
		return Record{}, fmt.Errorf("tickets: update %s: %w", ref, err)
	}
	return out, nil
}

// List implements Store.
func (s *GormStore) List(ctx context.Context, projectID string, f ListFilter) ([]Record, string, error) {
	var rows []models.TicketLocal
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		tx = tx.Scopes(q.ByProject(projectID))
		if f.GateStatus != "" {
			tx = tx.Where("gate_status = ?", f.GateStatus)
		}
		if f.Source != "" {
			tx = tx.Where("source = ?", string(f.Source))
		}
		return tx.Scopes(q.Paginate(f.Cursor, f.Limit)).Find(&rows).Error
	})
	if err != nil {
		return nil, "", fmt.Errorf("tickets: list: %w", err)
	}
	page, next := q.Trim(rows, f.Limit, func(r models.TicketLocal) string { return r.ID })
	out := make([]Record, 0, len(page))
	for _, row := range page {
		rec, err := recordOf(row)
		if err != nil {
			return nil, "", err
		}
		out = append(out, rec)
	}
	return out, next, nil
}

const ticketRuns = "project_id = ? AND ticket_ref IN ?"

func refsOf(r Record) []string {
	refs := []string{r.Ref}
	if r.JiraKey != "" && r.JiraKey != r.Ref {
		refs = append(refs, r.JiraKey)
	}
	return refs
}

// Runs implements Store.
func (s *GormStore) Runs(ctx context.Context, projectID string, r Record) ([]RunInfo, error) {
	var rows []models.Run
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where(ticketRuns, projectID, refsOf(r)).Order("started_at DESC, id DESC").Find(&rows).Error
	})
	if err != nil {
		return nil, fmt.Errorf("tickets: runs of %s: %w", r.Ref, err)
	}
	out := make([]RunInfo, 0, len(rows))
	for _, run := range rows {
		out = append(out, RunInfo{
			ID: run.ID, Pass: run.Pass, Mode: run.Mode, Status: run.Status, Trigger: run.Trigger,
			CostUsdMicros: run.CostUSDMicros, StartedAt: run.StartedAt.UTC(), EndedAt: run.EndedAt,
		})
	}
	return out, nil
}

// LatestStage implements Store.
func (s *GormStore) LatestStage(ctx context.Context, projectID string, r Record, stage common.StageID) (*StageOutput, error) {
	var row models.StageResult
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Joins("JOIN qa_runs ON qa_runs.id = qa_stage_results.run_id").
			Where("qa_runs.project_id = ? AND qa_runs.ticket_ref IN ? AND qa_stage_results.stage = ?", projectID, refsOf(r), string(stage)).
			Order("qa_runs.started_at DESC, qa_stage_results.started_at DESC").Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tickets: stage %s of %s: %w", stage, r.Ref, err)
	}
	return &StageOutput{RunID: row.RunID, Stage: stage, Status: row.Status, Output: json.RawMessage(row.Output)}, nil
}

// LatestSteps implements Store.
func (s *GormStore) LatestSteps(ctx context.Context, projectID string, r Record) (*StepsInfo, error) {
	var row models.TestStepSet
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND ticket_ref IN ?", projectID, refsOf(r)).Order("revision DESC, created_at DESC").Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tickets: steps of %s: %w", r.Ref, err)
	}
	return &StepsInfo{
		ID: row.ID, RunID: row.RunID, Revision: row.Revision, Status: row.Status, Source: row.Source,
		AcceptedAt: row.AcceptedAt, Body: json.RawMessage(row.Body),
	}, nil
}
