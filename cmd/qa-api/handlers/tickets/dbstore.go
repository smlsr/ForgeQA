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
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

const (
	activityRuns   = 50
	createAttempts = 5
)

// DBStore is the Store over qa_tickets_local, qa_runs, qa_stage_results,
// qa_test_step_sets and qa_audit. Every call runs in db.WithTenant, so row
// level security scopes it to the caller's tenant.
type DBStore struct {
	db *db.DB
}

var _ Store = (*DBStore)(nil)

// NewDBStore returns a Store that reads and writes through d.
func NewDBStore(d *db.DB) *DBStore { return &DBStore{db: d} }

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "SQLSTATE 23505")
}

func toRecord(row models.TicketLocal) (Record, error) {
	var t common.Ticket
	if err := json.Unmarshal(row.Payload, &t); err != nil {
		return Record{}, fmt.Errorf("tickets: stored payload of %s is not a ticket: %w", row.TempOrKey, err)
	}
	rec := Record{Ref: row.TempOrKey, Source: common.TicketSource(row.Source), Ticket: t, UpdatedAt: stamp(row.UpdatedAt)}
	if row.JiraKey != nil {
		rec.JiraKey = *row.JiraKey
	}
	if row.RawText != nil {
		rec.RawText = *row.RawText
	}
	if row.GateStatus != nil {
		rec.GateStatus = *row.GateStatus
	}
	return rec, nil
}

func fill(row *models.TicketLocal, rec Record) error {
	payload, err := json.Marshal(rec.Ticket)
	if err != nil {
		return err
	}
	row.Payload = datatypes.JSON(payload)
	row.Source = string(rec.Source)
	row.JiraKey = nilIfEmpty(rec.JiraKey)
	row.RawText = &rec.RawText
	row.GateStatus = nilIfEmpty(rec.GateStatus)
	return nil
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Create implements Store.
func (s *DBStore) Create(ctx context.Context, claims common.Claims, projectID string, rec Record) (Record, error) {
	explicit := rec.Ref != ""
	attempts := createAttempts
	if explicit {
		attempts = 1
	}
	var lastErr error
	for range attempts {
		var out Record
		lastErr = s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
			ref := rec.Ref
			if !explicit {
				var next int
				if err := tx.Raw(`SELECT COALESCE(MAX(CAST(SUBSTRING(temp_or_key FROM 7) AS INTEGER)), 0) + 1
					FROM qa_tickets_local WHERE project_id = ? AND temp_or_key ~ '^LOCAL-[0-9]+$'`, projectID).Scan(&next).Error; err != nil {
					return err
				}
				ref = fmt.Sprintf("LOCAL-%d", next)
			}
			var taken int64
			if err := tx.Model(&models.TicketLocal{}).Where("project_id = ? AND (temp_or_key = ? OR jira_key = ?)", projectID, ref, ref).Count(&taken).Error; err != nil {
				return err
			}
			if taken > 0 {
				return ErrExists
			}
			row := models.TicketLocal{ID: ids.New(), ProjectID: projectID, TempOrKey: ref}
			rec.Ref = ref
			if err := fill(&row, rec); err != nil {
				return err
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			if err := tx.Where("id = ?", row.ID).Take(&row).Error; err != nil {
				return err
			}
			var err error
			out, err = toRecord(row)
			return err
		})
		if lastErr == nil {
			return out, nil
		}
		if !isUniqueViolation(lastErr) {
			return Record{}, lastErr
		}
		if explicit {
			return Record{}, ErrExists
		}
	}
	return Record{}, lastErr
}

func (s *DBStore) row(tx *gorm.DB, projectID, ref string, lock bool) (models.TicketLocal, error) {
	var row models.TicketLocal
	q := tx.Where("project_id = ? AND (temp_or_key = ? OR jira_key = ?)", projectID, ref, ref).
		Order(clause.Expr{SQL: "(temp_or_key = ?) DESC", Vars: []any{ref}})
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Limit(1).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, ErrNotFound
	}
	return row, err
}

// Get implements Store.
func (s *DBStore) Get(ctx context.Context, claims common.Claims, projectID, ref string) (Record, error) {
	var out Record
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		row, err := s.row(tx, projectID, ref, false)
		if err != nil {
			return err
		}
		out, err = toRecord(row)
		return err
	})
	return out, err
}

// List implements Store.
func (s *DBStore) List(ctx context.Context, claims common.Claims, projectID string, f ListFilter) ([]Record, string, error) {
	var out []Record
	next := ""
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		q := tx.Where("project_id = ?", projectID)
		if f.GateStatus != "" {
			q = q.Where("gate_status = ?", f.GateStatus)
		}
		if f.Source != "" {
			q = q.Where("source = ?", string(f.Source))
		}
		if f.Cursor != "" {
			q = q.Where("id > ?", f.Cursor)
		}
		var rows []models.TicketLocal
		if err := q.Order("id ASC").Limit(f.Limit + 1).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) > f.Limit {
			rows = rows[:f.Limit]
			next = rows[len(rows)-1].ID
		}
		for _, row := range rows {
			rec, err := toRecord(row)
			if err != nil {
				return err
			}
			out = append(out, rec)
		}
		return nil
	})
	return out, next, err
}

// Update implements Store.
func (s *DBStore) Update(ctx context.Context, claims common.Claims, projectID string, rec Record, expected time.Time) (Record, error) {
	var out Record
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		row, err := s.row(tx, projectID, rec.Ref, true)
		if err != nil {
			return err
		}
		if !expected.IsZero() && !stamp(expected).Equal(stamp(row.UpdatedAt)) {
			return ErrStale
		}
		rec.Source = common.TicketSource(row.Source)
		if err := fill(&row, rec); err != nil {
			return err
		}
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		if err := tx.Where("id = ?", row.ID).Take(&row).Error; err != nil {
			return err
		}
		out, err = toRecord(row)
		return err
	})
	return out, err
}

// Activity implements Store.
func (s *DBStore) Activity(ctx context.Context, claims common.Claims, projectID, ref string) (Activity, error) {
	var act Activity
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		row, err := s.row(tx, projectID, ref, false)
		if err != nil {
			return err
		}
		refs := []string{row.TempOrKey}
		if row.JiraKey != nil {
			refs = append(refs, *row.JiraKey)
		}
		var runs []models.Run
		if err := tx.Where("project_id = ? AND ticket_ref IN ?", projectID, refs).Order("started_at DESC, id DESC").Limit(activityRuns).Find(&runs).Error; err != nil {
			return err
		}
		for _, r := range runs {
			act.Runs = append(act.Runs, RunSummary{ID: r.ID, Pass: r.Pass, Mode: r.Mode, Status: r.Status, StartedAt: r.StartedAt, EndedAt: r.EndedAt})
		}
		var step models.TestStepSet
		err = tx.Where("project_id = ? AND ticket_ref IN ?", projectID, refs).Order("revision DESC").Limit(1).Take(&step).Error
		switch {
		case err == nil:
			act.Steps = &StepsRevision{ID: step.ID, Revision: step.Revision, Status: step.Status, Source: step.Source, RunID: step.RunID, CreatedAt: step.CreatedAt, Body: json.RawMessage(step.Body)}
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}
		completeness, runID, err := latestStage[common.CompletenessReport](tx, projectID, refs, "S01")
		if err != nil {
			return err
		}
		assessment, runID2, err := latestStage[common.AcAssessment](tx, projectID, refs, "S02")
		if err != nil {
			return err
		}
		act.Completeness, act.Assessment = completeness, assessment
		act.GateRunID = runID
		if act.GateRunID == "" {
			act.GateRunID = runID2
		}
		return nil
	})
	return act, err
}

// latestStage reads the newest output of a stage across the runs of a ticket.
func latestStage[T any](tx *gorm.DB, projectID string, refs []string, stage string) (*T, string, error) {
	var sr models.StageResult
	err := tx.Joins("JOIN qa_runs r ON r.id = qa_stage_results.run_id").
		Where("r.project_id = ? AND r.ticket_ref IN ? AND qa_stage_results.stage = ?", projectID, refs, stage).
		Order("qa_stage_results.started_at DESC").Limit(1).Take(&sr).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	var v T
	if err := json.Unmarshal(sr.Output, &v); err != nil {
		return nil, "", fmt.Errorf("tickets: %s output of run %s is not valid: %w", stage, sr.RunID, err)
	}
	return &v, sr.RunID, nil
}

// Audit implements Store.
func (s *DBStore) Audit(ctx context.Context, claims common.Claims, projectID, action string, payload map[string]any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	row := models.Audit{ID: ids.New(), TenantID: claims.TenantID, ProjectID: &projectID, Actor: claims.Subject, Action: action, Payload: datatypes.JSON(b)}
	return s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error { return tx.Create(&row).Error })
}
