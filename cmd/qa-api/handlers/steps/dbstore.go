package steps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/q"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// DBStore is the Postgres Store over qa_test_step_sets and qa_step_comments.
// A call that carries the caller's claims runs in db.WithTenant, so row level
// security scopes it; a call from the bus handler, which has no claims, runs in
// db.WithSystem for the project it names.
type DBStore struct{ db *db.DB }

var _ Store = (*DBStore)(nil)

// NewDBStore returns a Store over d.
func NewDBStore(d *db.DB) *DBStore { return &DBStore{db: d} }

func (s *DBStore) scope(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	if claims, ok := auth.ClaimsFrom(ctx); ok {
		return s.db.WithTenant(ctx, claims, fn)
	}
	return s.db.WithSystem(ctx, projectID, fn)
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// authorKey is the key the body carries next to the schema's own fields: the
// table has no author column, and the schema allows extra keys.
const authorKey = "author"

func rowOf(projectID string, rev Revision) (models.TestStepSet, error) {
	raw, err := json.Marshal(rev.Set)
	if err != nil {
		return models.TestStepSet{}, fmt.Errorf("steps: encode step set: %w", err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return models.TestStepSet{}, err
	}
	if rev.Author != "" {
		body[authorKey] = rev.Author
	}
	row := models.TestStepSet{
		ID: rev.Set.ID, ProjectID: projectID, RunID: rev.Set.RunID, TicketRef: rev.Set.TicketRef, Revision: rev.Set.Revision,
		Status: string(rev.Set.Status), Source: string(rev.Set.Source), Body: datatypes.JSON(mustJSON(body)),
		Instruction: ptr(rev.Set.Instruction), AcceptedBy: ptr(rev.Set.AcceptedBy), JiraWrittenAt: rev.JiraWrittenAt,
		CreatedAt: rev.CreatedAt,
	}
	if rev.Set.AcceptedAt != nil {
		t := rev.Set.AcceptedAt.Time
		row.AcceptedAt = &t
	}
	if rev.Diff != nil {
		row.Diff = datatypes.JSON(mustJSON(rev.Diff))
	}
	return row, nil
}

func mustJSON(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		return []byte("null")
	}
	return raw
}

func revOf(row models.TestStepSet) (Revision, error) {
	var set common.TestStepSet
	if err := json.Unmarshal(row.Body, &set); err != nil {
		return Revision{}, fmt.Errorf("steps: step set %s has an unreadable body: %w", row.ID, err)
	}
	var extra map[string]json.RawMessage
	_ = json.Unmarshal(row.Body, &extra)
	author := ""
	if raw, ok := extra[authorKey]; ok {
		_ = json.Unmarshal(raw, &author)
	}
	status, err := common.ParseStepSetStatus(row.Status)
	if err != nil {
		return Revision{}, err
	}
	source, err := common.ParseStepSource(row.Source)
	if err != nil {
		return Revision{}, err
	}
	set.ID, set.RunID, set.TicketRef, set.Revision, set.Status, set.Source = row.ID, row.RunID, row.TicketRef, row.Revision, status, source
	set.Instruction, set.AcceptedBy, set.AcceptedAt = deref(row.Instruction), deref(row.AcceptedBy), nil
	if row.AcceptedAt != nil {
		ts := common.NewTimestamp(*row.AcceptedAt)
		set.AcceptedAt = &ts
	}
	rev := Revision{Set: set, ProjectID: row.ProjectID, Author: author, CreatedAt: row.CreatedAt, JiraWrittenAt: row.JiraWrittenAt}
	if len(row.Diff) > 0 && string(row.Diff) != "null" {
		var d common.StepsDiff
		if err := json.Unmarshal(row.Diff, &d); err == nil {
			rev.Diff = &d
		}
	}
	return rev, nil
}

func commentRow(c Comment) models.StepComment {
	return models.StepComment{
		ID: c.ID, StepSetID: c.StepSetID, StepID: ptr(c.StepID), Author: c.Author, Body: c.Body,
		ResolvedByRevision: c.ResolvedByRevision, CreatedAt: c.CreatedAt,
	}
}

func commentFromRow(r models.StepComment) Comment {
	return Comment{
		ID: r.ID, StepSetID: r.StepSetID, StepID: deref(r.StepID), Author: r.Author, Body: r.Body,
		ResolvedByRevision: r.ResolvedByRevision, CreatedAt: r.CreatedAt,
	}
}

func lock(tx *gorm.DB, projectID, id string) (models.TestStepSet, error) {
	var row models.TestStepSet
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Scopes(q.ByProject(projectID)).Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, fmt.Errorf("%w: step set %s", ports.ErrNotFound, id)
	}
	return row, err
}

func setStatus(tx *gorm.DB, id string, cols map[string]any) error {
	return tx.Model(&models.TestStepSet{}).Where("id = ?", id).UpdateColumns(cols).Error
}

// List implements Store.
func (s *DBStore) List(ctx context.Context, projectID, ticketRef string) ([]Revision, error) {
	var rows []models.TestStepSet
	err := s.scope(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Scopes(q.ByProject(projectID)).Where("ticket_ref = ?", ticketRef).Order("revision ASC").Find(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	out := make([]Revision, 0, len(rows))
	for _, r := range rows {
		rev, err := revOf(r)
		if err != nil {
			return nil, err
		}
		out = append(out, rev)
	}
	return out, nil
}

// Get implements Store.
func (s *DBStore) Get(ctx context.Context, projectID, id string) (Revision, error) {
	var row models.TestStepSet
	err := s.scope(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Scopes(q.ByProject(projectID)).Where("id = ?", id).Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Revision{}, fmt.Errorf("%w: step set %s", ports.ErrNotFound, id)
	}
	if err != nil {
		return Revision{}, err
	}
	return revOf(row)
}

// Create implements Store.
func (s *DBStore) Create(ctx context.Context, projectID, baseID string, rev Revision) error {
	row, err := rowOf(projectID, rev)
	if err != nil {
		return err
	}
	return s.scope(ctx, projectID, func(tx *gorm.DB) error {
		base, err := lock(tx, projectID, baseID)
		if err != nil {
			return err
		}
		if base.Status != string(common.StepSetStatusInReview) {
			return fmt.Errorf("%w: step set %s is %s", ports.ErrInvalidState, baseID, base.Status)
		}
		var latest int
		if err := tx.Model(&models.TestStepSet{}).Scopes(q.ByProject(projectID)).Where("ticket_ref = ?", base.TicketRef).
			Select("COALESCE(MAX(revision), 0)").Scan(&latest).Error; err != nil {
			return err
		}
		if latest != base.Revision || rev.Set.Revision != latest+1 {
			return fmt.Errorf("%w: revision %d of %s is not the latest", ports.ErrConflict, base.Revision, base.TicketRef)
		}
		if err := setStatus(tx, baseID, map[string]any{"status": string(common.StepSetStatusSuperseded)}); err != nil {
			return err
		}
		return tx.Create(&row).Error
	})
}

// Accept implements Store.
func (s *DBStore) Accept(ctx context.Context, projectID, id, actor string, at time.Time) (Revision, bool, error) {
	var out Revision
	changed := false
	err := s.scope(ctx, projectID, func(tx *gorm.DB) error {
		row, err := lock(tx, projectID, id)
		if err != nil {
			return err
		}
		switch row.Status {
		case string(common.StepSetStatusAccepted):
			out, err = revOf(row)
			return err
		case string(common.StepSetStatusInReview):
		default:
			return fmt.Errorf("%w: step set %s is %s", ports.ErrInvalidState, id, row.Status)
		}
		err = tx.Model(&models.TestStepSet{}).Scopes(q.ByProject(projectID)).
			Where("ticket_ref = ? AND id <> ? AND status IN ?", row.TicketRef, id,
				[]string{string(common.StepSetStatusInReview), string(common.StepSetStatusAccepted)}).
			UpdateColumns(map[string]any{"status": string(common.StepSetStatusSuperseded)}).Error
		if err != nil {
			return err
		}
		at = at.UTC()
		if err := setStatus(tx, id, map[string]any{"status": string(common.StepSetStatusAccepted), "accepted_by": actor, "accepted_at": at}); err != nil {
			return err
		}
		row.Status, row.AcceptedBy, row.AcceptedAt = string(common.StepSetStatusAccepted), &actor, &at
		changed = true
		out, err = revOf(row)
		return err
	})
	if err != nil {
		return Revision{}, false, err
	}
	return out, changed, nil
}

// Reject implements Store.
func (s *DBStore) Reject(ctx context.Context, projectID, id string, reason Comment, at time.Time) (Revision, error) {
	var out Revision
	err := s.scope(ctx, projectID, func(tx *gorm.DB) error {
		row, err := lock(tx, projectID, id)
		if err != nil {
			return err
		}
		if row.Status != string(common.StepSetStatusInReview) {
			return fmt.Errorf("%w: step set %s is %s", ports.ErrInvalidState, id, row.Status)
		}
		if err := setStatus(tx, id, map[string]any{"status": string(common.StepSetStatusRejected)}); err != nil {
			return err
		}
		reason.StepSetID, reason.StepID, reason.CreatedAt = id, "", at.UTC()
		cr := commentRow(reason)
		if err := tx.Create(&cr).Error; err != nil {
			return err
		}
		row.Status = string(common.StepSetStatusRejected)
		out, err = revOf(row)
		return err
	})
	return out, err
}

// AddComment implements Store.
func (s *DBStore) AddComment(ctx context.Context, projectID string, c Comment) error {
	return s.scope(ctx, projectID, func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&models.TestStepSet{}).Scopes(q.ByProject(projectID)).Where("id = ?", c.StepSetID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: step set %s", ports.ErrNotFound, c.StepSetID)
		}
		row := commentRow(c)
		return tx.Create(&row).Error
	})
}

func ticketSets(tx *gorm.DB, projectID, ticketRef string) *gorm.DB {
	return tx.Model(&models.TestStepSet{}).Select("id").Scopes(q.ByProject(projectID)).Where("ticket_ref = ?", ticketRef)
}

// Comments implements Store.
func (s *DBStore) Comments(ctx context.Context, projectID, ticketRef string) ([]Comment, error) {
	var rows []models.StepComment
	err := s.scope(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("step_set_id IN (?)", ticketSets(tx.Session(&gorm.Session{NewDB: true}), projectID, ticketRef)).
			Order("created_at ASC, id ASC").Find(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	out := make([]Comment, 0, len(rows))
	for _, r := range rows {
		out = append(out, commentFromRow(r))
	}
	return out, nil
}

// ResolveComments implements Store.
func (s *DBStore) ResolveComments(ctx context.Context, projectID, ticketRef string, revision int) (int, error) {
	n := 0
	err := s.scope(ctx, projectID, func(tx *gorm.DB) error {
		older := ticketSets(tx.Session(&gorm.Session{NewDB: true}), projectID, ticketRef).Where("revision < ?", revision)
		res := tx.Model(&models.StepComment{}).Where("resolved_by_revision IS NULL AND step_set_id IN (?)", older).
			UpdateColumn("resolved_by_revision", revision)
		n = int(res.RowsAffected)
		return res.Error
	})
	return n, err
}
