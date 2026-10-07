package audit

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

// Entry is one row of the audit log as GET /v1/audit returns it.
type Entry struct {
	// ID is the row id; ids sort by time.
	ID string `json:"id"`
	// TenantID is the tenant whose log holds the row.
	TenantID string `json:"tenantId"`
	// ProjectID is the project the action touched, or null for a tenant level action.
	ProjectID *string `json:"projectId"`
	// Actor is the token subject that acted.
	Actor string `json:"actor"`
	// Action names what happened, for example project.created.
	Action string `json:"action"`
	// Payload is the redacted detail.
	Payload json.RawMessage `json:"payload"`
	// CreatedAt is when the row was written.
	CreatedAt time.Time `json:"createdAt"`
}

// Filter selects the rows of List. Rows are always limited to the caller's
// tenant by row level security; the fields below narrow them further.
type Filter struct {
	// Actor keeps rows of this subject when set.
	Actor string
	// Action keeps rows with this action when set.
	Action string
	// From keeps rows written at or after it when not zero.
	From time.Time
	// To keeps rows written before it when not zero.
	To time.Time
	// ProjectID keeps the rows of one project. The caller has been authorised
	// for it already. It wins over TenantWide and ProjectIDs.
	ProjectID string
	// TenantWide keeps every row of the tenant, including tenant level rows.
	TenantWide bool
	// ProjectIDs is the set of projects a caller without TenantWide may see. An
	// empty set sees nothing.
	ProjectIDs []string
	// Limit is the page size.
	Limit int
	// Cursor is the opaque cursor of the previous page.
	Cursor string
}

// List returns one page of the audit log, newest first, and the cursor of the
// next page, which is "" on the last page. A cursor that List did not issue is
// a 400.
func List(ctx context.Context, d *db.DB, claims common.Claims, f Filter) ([]Entry, string, error) {
	after, err := decodeCursor(f.Cursor)
	if err != nil {
		return nil, "", err
	}
	var rows []models.Audit
	err = d.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		q := tx.Model(&models.Audit{})
		switch {
		case f.ProjectID != "":
			q = q.Where("project_id = ?", f.ProjectID)
		case f.TenantWide:
		case len(f.ProjectIDs) > 0:
			q = q.Where("project_id IN ?", f.ProjectIDs)
		default:
			q = q.Where("1 = 0")
		}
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
		if after != nil {
			q = q.Where("(created_at, id) < (?, ?)", after.At, after.ID)
		}
		return q.Order("created_at DESC, id DESC").Limit(f.Limit + 1).Find(&rows).Error
	})
	if err != nil {
		return nil, "", fmt.Errorf("audit: list: %w", err)
	}
	next := ""
	if len(rows) > f.Limit {
		rows = rows[:f.Limit]
		last := rows[len(rows)-1]
		next = encodeCursor(position{At: last.CreatedAt, ID: last.ID})
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = Entry{
			ID: r.ID, TenantID: r.TenantID, ProjectID: r.ProjectID, Actor: r.Actor,
			Action: r.Action, Payload: json.RawMessage(r.Payload), CreatedAt: r.CreatedAt,
		}
		if len(out[i].Payload) == 0 {
			out[i].Payload = json.RawMessage("null")
		}
	}
	return out, next, nil
}

type position struct {
	At time.Time
	ID string
}

func encodeCursor(p position) string {
	raw := p.At.UTC().Format(time.RFC3339Nano) + "|" + p.ID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(c string) (*position, error) {
	if c == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return nil, httpx.BadRequest("cursor is not valid")
	}
	at, id, ok := strings.Cut(string(raw), "|")
	if !ok || id == "" {
		return nil, httpx.BadRequest("cursor is not valid")
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return nil, httpx.BadRequest("cursor is not valid")
	}
	return &position{At: t, ID: id}, nil
}
