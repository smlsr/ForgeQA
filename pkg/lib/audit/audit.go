package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

var (
	// ErrNoClaims means Record ran on a context without claims; the auth
	// middleware puts them there.
	ErrNoClaims = errors.New("audit: context carries no claims")
	// ErrNoSink means Record had neither a transaction nor a sink on the context.
	ErrNoSink = errors.New("audit: context carries neither a transaction nor a sink")
	// ErrNoAction means Record was called with an empty action.
	ErrNoAction = errors.New("audit: action is required")
)

type ctxKey int

const (
	sinkKey ctxKey = iota
	txKey
)

// WithSink returns ctx carrying the sink Record uses when the context has no
// transaction.
func WithSink(ctx context.Context, sink auth.Auditor) context.Context {
	return context.WithValue(ctx, sinkKey, sink)
}

// WithTx returns ctx carrying tx, the open transaction of a write. Record
// then inserts the audit row through tx. tx must already run under the
// tenant of the claims on ctx.
func WithTx(ctx context.Context, tx *gorm.DB) context.Context {
	return context.WithValue(ctx, txKey, tx)
}

// Middleware puts sink on the context of every request so handlers can call
// Record without a transaction.
func Middleware(sink auth.Auditor) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithSink(r.Context(), sink)))
		})
	}
}

// Record stores one audit row for action. The tenant, sub-tenant and actor come
// from the claims on ctx (auth.ClaimsFrom) and the project from auth.ProjectFrom,
// never from payload. payload is passed through redact.Map first, so a token,
// password or card number in it is masked before it reaches the database.
func Record(ctx context.Context, action string, payload map[string]any) error {
	if action == "" {
		return ErrNoAction
	}
	claims, ok := auth.ClaimsFrom(ctx)
	if !ok {
		return ErrNoClaims
	}
	ev := auth.AuditEvent{
		TenantID:    claims.TenantID,
		SubTenantID: claims.SubTenantID,
		ProjectID:   auth.ProjectFrom(ctx),
		Actor:       claims.Subject,
		Action:      action,
		Payload:     redact.Map(payload),
	}
	if tx, ok := ctx.Value(txKey).(*gorm.DB); ok && tx != nil {
		return insert(tx, ev)
	}
	sink, ok := ctx.Value(sinkKey).(auth.Auditor)
	if !ok || sink == nil {
		return ErrNoSink
	}
	return sink.Record(ctx, ev)
}

func insert(tx *gorm.DB, ev auth.AuditEvent) error {
	payload, err := json.Marshal(ev.Payload)
	if err != nil {
		return fmt.Errorf("audit: encode payload: %w", err)
	}
	row := models.Audit{
		ID:       ids.New(),
		TenantID: ev.TenantID,
		Actor:    ev.Actor,
		Action:   ev.Action,
		Payload:  datatypes.JSON(payload),
	}
	if ev.ProjectID != "" {
		row.ProjectID = &ev.ProjectID
	}
	if err := tx.Create(&row).Error; err != nil {
		return fmt.Errorf("audit: insert %s: %w", ev.Action, err)
	}
	return nil
}
