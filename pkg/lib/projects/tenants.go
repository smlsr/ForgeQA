package projects

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/audit"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

const tenantIDPattern = `^[a-z][a-z0-9-]{1,31}$`

var tenantIDRE = regexp.MustCompile(tenantIDPattern)

// Tenant is a tenant as the API returns it.
type Tenant struct {
	// ID is the tenant id.
	ID string `json:"id"`
	// Name is the display name.
	Name string `json:"name"`
	// CreatedAt is when the tenant was created.
	CreatedAt time.Time `json:"createdAt"`
}

// TenantInput is the body of POST /v1/tenants.
type TenantInput struct {
	// ID is optional, lower case letters, digits and dashes; a missing id is generated.
	ID string `json:"id"`
	// Name is the display name.
	Name string `json:"name"`
}

// ListTenants returns the tenants row level security shows the caller, which is
// the caller's own tenant: qa_tenants is matched on id = the session tenant, and
// the application role has no way around it.
func (s *Service) ListTenants(ctx context.Context, claims common.Claims) ([]Tenant, error) {
	var rows []models.Tenant
	err := s.db.WithTenant(ctx, claims, func(tx *gorm.DB) error {
		return tx.Order("id ASC").Find(&rows).Error
	})
	if err != nil {
		return nil, fmt.Errorf("projects: list tenants: %w", err)
	}
	out := make([]Tenant, len(rows))
	for i, r := range rows {
		out[i] = Tenant{ID: r.ID, Name: r.Name, CreatedAt: r.CreatedAt}
	}
	return out, nil
}

// CreateTenant adds a tenant. The insert runs under the session of the new
// tenant, which is what the policy of qa_tenants lets through, and records
// tenant.created in the new tenant's log with the caller as actor. An id in use
// is 409; an invalid id or name is 422.
func (s *Service) CreateTenant(ctx context.Context, claims common.Claims, in TenantInput) (Tenant, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.ID == "" {
		in.ID = "t-" + strings.ToLower(ids.New())
	}
	switch {
	case !tenantIDRE.MatchString(in.ID):
		return Tenant{}, httpx.Unprocessable("id must match " + tenantIDPattern)
	case in.Name == "" || utf8.RuneCountInString(in.Name) > maxNameLen:
		return Tenant{}, httpx.Unprocessable("name is required and at most 200 characters")
	}
	scope := claims
	scope.TenantID, scope.SubTenantID = in.ID, ""
	row := models.Tenant{ID: in.ID, Name: in.Name}
	err := s.db.WithTenant(ctx, scope, func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			if uniqueViolation(err) {
				return httpx.Conflict("a tenant with this id already exists")
			}
			return fmt.Errorf("projects: create tenant: %w", err)
		}
		return audit.Record(auditCtx(ctx, tx, scope, ""), ActionTenantCreated, map[string]any{"id": row.ID, "name": row.Name})
	})
	if err != nil {
		return Tenant{}, err
	}
	return Tenant{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt}, nil
}
