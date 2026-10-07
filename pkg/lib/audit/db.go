package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// DBLog is the Sink and reader over qa_audit. Every call runs under the tenant
// of the entry or the claims, so row level security applies.
type DBLog struct {
	db *db.DB
}

// NewDBLog returns a DBLog over d.
func NewDBLog(d *db.DB) *DBLog { return &DBLog{db: d} }

// Insert implements Sink in its own transaction.
func (l *DBLog) Insert(ctx context.Context, e Entry) error {
	claims := common.Claims{TenantID: e.TenantID, Subject: e.Actor}
	return l.db.WithTenant(ctx, claims, func(tx *gorm.DB) error { return InsertTx(tx, e) })
}

// List returns one page of the tenant's entries for claims, as ListTx does.
func (l *DBLog) List(ctx context.Context, claims common.Claims, f Filter) ([]Entry, error) {
	var out []Entry
	err := l.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		var err error
		out, err = ListTx(tx, claims.TenantID, f)
		return err
	})
	return out, err
}

// InsertTx inserts e inside the caller's tenant transaction, so the audit row
// commits or rolls back with the change it describes.
func InsertTx(tx *gorm.DB, e Entry) error {
	payload, err := json.Marshal(e.Payload)
	if err != nil {
		return fmt.Errorf("audit: payload: %w", err)
	}
	row := models.Audit{ID: e.ID, TenantID: e.TenantID, Actor: e.Actor, Action: e.Action, Payload: datatypes.JSON(payload), CreatedAt: e.CreatedAt}
	if e.ProjectID != "" {
		row.ProjectID = &e.ProjectID
	}
	return tx.Create(&row).Error
}

// ListTx reads the entries of tenantID selected by f inside the caller's tenant
// transaction, in id order, at most f.PageLimit()+1 of them.
func ListTx(tx *gorm.DB, tenantID string, f Filter) ([]Entry, error) {
	q := tx.Model(&models.Audit{}).Where("tenant_id = ?", tenantID)
	if f.Actor != "" {
		q = q.Where("actor = ?", f.Actor)
	}
	if f.Action != "" {
		q = q.Where("action = ?", f.Action)
	}
	if !f.From.IsZero() {
		q = q.Where("created_at >= ?", f.From)
	}
	if !f.To.IsZero() {
		q = q.Where("created_at < ?", f.To)
	}
	if f.Cursor != "" {
		q = q.Where("id > ?", f.Cursor)
	}
	switch {
	case len(f.ProjectIDs) > 0:
		q = q.Where("project_id IN ?", f.ProjectIDs)
	case !f.TenantWide:
		return nil, nil
	}
	var rows []models.Audit
	if err := q.Order("id ASC").Limit(f.PageLimit() + 1).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("audit: list: %w", err)
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		e := Entry{ID: r.ID, TenantID: r.TenantID, Actor: r.Actor, Action: r.Action, CreatedAt: r.CreatedAt}
		if r.ProjectID != nil {
			e.ProjectID = *r.ProjectID
		}
		if len(r.Payload) > 0 {
			if err := json.Unmarshal(r.Payload, &e.Payload); err != nil {
				return nil, fmt.Errorf("audit: payload of %s: %w", r.ID, err)
			}
		}
		out[i] = e
	}
	return out, nil
}
