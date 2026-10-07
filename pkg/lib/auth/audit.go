package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// ActionDenied is the Action of the audit row written for a refused request.
const ActionDenied = "auth.denied"

// AuditEvent is one row of the audit log.
type AuditEvent struct {
	// TenantID and SubTenantID are the caller's tenant, from the claims.
	TenantID    string
	SubTenantID string
	// ProjectID is the project of the request, or "" for a tenant level route.
	ProjectID string
	// Actor is the token subject.
	Actor string
	// Action is what happened, such as ActionDenied.
	Action string
	// Payload is the detail: method, route, reason and roles. It never holds a token.
	Payload map[string]any
}

// Auditor records security relevant events. A failure is logged by the caller
// and never turns a refusal into an allow.
type Auditor interface {
	// Record stores ev.
	Record(ctx context.Context, ev AuditEvent) error
}

// MemoryAuditor keeps events in memory, for local runs and tests.
type MemoryAuditor struct {
	mu     sync.Mutex
	events []AuditEvent
}

// Record implements Auditor.
func (a *MemoryAuditor) Record(_ context.Context, ev AuditEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, ev)
	return nil
}

// Events returns a copy of the recorded events, oldest first.
func (a *MemoryAuditor) Events() []AuditEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]AuditEvent(nil), a.events...)
}

// DBAuditor writes qa_audit rows under the caller's tenant.
type DBAuditor struct {
	db *db.DB
}

// NewDBAuditor returns an Auditor that writes through d.
func NewDBAuditor(d *db.DB) *DBAuditor { return &DBAuditor{db: d} }

// Record inserts one qa_audit row.
func (a *DBAuditor) Record(ctx context.Context, ev AuditEvent) error {
	payload, err := json.Marshal(ev.Payload)
	if err != nil {
		return fmt.Errorf("auth: audit payload: %w", err)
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
	claims := common.Claims{TenantID: ev.TenantID, SubTenantID: ev.SubTenantID, Subject: ev.Actor}
	return a.db.WithTenant(ctx, claims, func(tx *gorm.DB) error { return tx.Create(&row).Error })
}
