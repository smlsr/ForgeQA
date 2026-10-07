package queue

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	libqueue "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/queue"
)

// GormStore reads qa_work_queue through db.WithTenant, so row level security
// limits every query to the caller's tenant.
type GormStore struct{ db *db.DB }

// NewGormStore returns a Store over d.
func NewGormStore(d *db.DB) *GormStore { return &GormStore{db: d} }

// row is one result row of the list query.
type row struct {
	ID              string    `gorm:"column:id"`
	RunID           *string   `gorm:"column:run_id"`
	TicketRef       string    `gorm:"column:ticket_ref"`
	State           string    `gorm:"column:state"`
	Reason          *string   `gorm:"column:reason"`
	Phase           *string   `gorm:"column:phase"`
	Stage           *string   `gorm:"column:stage"`
	UpdatedAt       time.Time `gorm:"column:updated_at"`
	Pass            *int      `gorm:"column:pass"`
	Mode            *string   `gorm:"column:mode"`
	ClarificationID *string   `gorm:"column:clarification_id"`
	ApprovalID      *string   `gorm:"column:approval_id"`
}

// The newest-first keyset order matches qa_work_queue_updated (008). The
// lateral lookups run only for the awaiting rows of the page and use
// qa_clarifications_run and qa_approvals_run.
const listSelect = `
SELECT w.id, w.run_id, w.ticket_ref, w.state, w.reason, COALESCE(w.phase, r.phase) AS phase, w.stage, w.updated_at,
       r.pass, r.mode, c.id AS clarification_id, a.id AS approval_id
FROM qa_work_queue w
LEFT JOIN qa_runs r ON r.id = w.run_id AND r.project_id = w.project_id
LEFT JOIN LATERAL (
  SELECT id FROM qa_clarifications
  WHERE run_id = w.run_id AND status = 'open' AND w.state = 'awaiting_clarification'
  ORDER BY created_at DESC, id DESC LIMIT 1
) c ON true
LEFT JOIN LATERAL (
  SELECT id FROM qa_approvals
  WHERE run_id = w.run_id AND state = 'pending' AND w.state IN ('awaiting_plan_approval', 'awaiting_steps_accept')
  ORDER BY created_at DESC, id DESC LIMIT 1
) a ON true
WHERE w.project_id = ?`

// List implements Store.
func (s *GormStore) List(ctx context.Context, claims common.Claims, q Query) ([]Item, error) {
	var sb strings.Builder
	sb.WriteString(listSelect)
	args := []any{q.ProjectID}
	if q.State != "" {
		sb.WriteString(" AND w.state = ?")
		args = append(args, string(q.State))
	}
	if q.Phase != "" {
		sb.WriteString(" AND COALESCE(w.phase, r.phase) = ?")
		args = append(args, string(q.Phase))
	}
	if q.After != nil {
		sb.WriteString(" AND (w.updated_at, w.id) < (?, ?)")
		args = append(args, q.After.UpdatedAt, q.After.ID)
	}
	sb.WriteString(" ORDER BY w.updated_at DESC, w.id DESC LIMIT ?")
	args = append(args, q.Limit+1)

	var rows []row
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		return tx.Raw(sb.String(), args...).Scan(&rows).Error
	})
	if err != nil {
		return nil, fmt.Errorf("queue: list project %s: %w", q.ProjectID, err)
	}
	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		items = append(items, r.item())
	}
	return items, nil
}

func (r row) item() Item {
	it := Item{
		ID: r.ID, TicketRef: r.TicketRef, State: common.WorkState(r.State),
		Reason: deref(r.Reason), Phase: deref(r.Phase), Stage: deref(r.Stage),
		UpdatedAt: r.UpdatedAt.UTC(), Pass: r.Pass, Mode: r.Mode,
		RunID: deref(r.RunID), ClarificationID: deref(r.ClarificationID), ApprovalID: deref(r.ApprovalID),
	}
	if libqueue.Awaiting(it.State) {
		it.AwaitingReason = it.Reason
	}
	return it
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
