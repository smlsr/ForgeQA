package queue

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
)

// workSelect joins the queue row with its run, and while a run is parked adds
// the open clarification or pending approval it waits for. Each lookup is a
// single indexed probe (qa_clarifications_run, qa_approvals_run) per returned
// row, so the cost follows the page size, not the table.
const workSelect = `
SELECT w.id, w.run_id, w.ticket_ref, r.pass, r.mode,
       COALESCE(w.phase, r.phase) AS phase, w.stage, w.state, w.reason,
       CASE WHEN w.state = 'awaiting_clarification' THEN (
         SELECT c.id FROM qa_clarifications c
          WHERE c.run_id = w.run_id AND c.status = 'open'
          ORDER BY c.created_at DESC, c.id DESC LIMIT 1) END AS clarification_id,
       CASE WHEN w.state IN ('awaiting_plan_approval', 'awaiting_steps_accept') THEN (
         SELECT a.id FROM qa_approvals a
          WHERE a.run_id = w.run_id AND a.state = 'pending'
            AND a.kind = ANY (CASE w.state WHEN 'awaiting_plan_approval'
                                           THEN ARRAY['plan', 'costly_skill']
                                           ELSE ARRAY['steps'] END)
          ORDER BY a.created_at DESC, a.id DESC LIMIT 1) END AS approval_id,
       w.updated_at
  FROM qa_work_queue w
  LEFT JOIN qa_runs r ON r.id = w.run_id
 WHERE w.project_id = ?`

type workRow struct {
	ID              string
	RunID           sql.NullString
	TicketRef       string
	Pass            sql.NullInt32
	Mode            sql.NullString
	Phase           sql.NullString
	Stage           sql.NullString
	State           string
	Reason          sql.NullString
	ClarificationID sql.NullString
	ApprovalID      sql.NullString
	UpdatedAt       time.Time
}

// PGStore reads the work queue from Postgres inside the caller's tenant
// transaction, so row level security applies on top of the project predicate.
type PGStore struct {
	db *db.DB
}

// NewPGStore returns a Store over d.
func NewPGStore(d *db.DB) *PGStore { return &PGStore{db: d} }

// List implements Store. Order is updated_at DESC, id DESC, which
// qa_work_queue_updated (and qa_work_queue_state_updated with a state filter)
// serves without a sort.
func (s *PGStore) List(ctx context.Context, claims common.Claims, projectID string, f Filter) ([]Item, error) {
	query, args := buildListQuery(projectID, f)
	var rows []workRow
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		return tx.Raw(query, args...).Scan(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, Item{
			ID: row.ID, RunID: row.RunID.String, TicketRef: row.TicketRef, Pass: int(row.Pass.Int32),
			Mode: row.Mode.String, Phase: row.Phase.String, Stage: row.Stage.String,
			State: common.WorkState(row.State), Reason: row.Reason.String,
			ClarificationID: row.ClarificationID.String, ApprovalID: row.ApprovalID.String,
			UpdatedAt: row.UpdatedAt.UTC(),
		})
	}
	return items, nil
}

func buildListQuery(projectID string, f Filter) (string, []any) {
	var sb strings.Builder
	sb.WriteString(workSelect)
	args := []any{projectID}
	if f.State != "" {
		sb.WriteString(" AND w.state = ?")
		args = append(args, string(f.State))
	}
	if f.Phase != "" {
		sb.WriteString(" AND COALESCE(w.phase, r.phase) = ?")
		args = append(args, string(f.Phase))
	}
	if f.After != nil {
		sb.WriteString(" AND (w.updated_at, w.id) < (?, ?)")
		args = append(args, f.After.UpdatedAt, f.After.ID)
	}
	fmt.Fprintf(&sb, " ORDER BY w.updated_at DESC, w.id DESC LIMIT %d", max(f.Limit, 1))
	return sb.String(), args
}
