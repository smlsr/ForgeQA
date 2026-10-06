package db

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

var (
	// ErrNoTenant is returned by WithTenant when the claims carry no tenant.
	ErrNoTenant = errors.New("db: claims carry no tenant")
	// ErrProjectNotFound is returned by WithSystem when the project row does not exist.
	ErrProjectNotFound = errors.New("db: project not found")
)

// WithTenant runs fn in one transaction scoped to the tenant (and sub-tenant) of
// claims: qa_set_tenant is the first statement, so every query in fn sees only
// that tenant's rows. fn's error rolls the transaction back and is returned; a
// nil error commits. Claims without a tenant fail with ErrNoTenant before any
// SQL runs. Tenant and sub-tenant come only from verified claims, never from a
// request body.
//
// When d wraps a transaction already (a test), the call is a savepoint and the
// previous settings are restored when fn succeeds.
func (d *DB) WithTenant(ctx context.Context, claims common.Claims, fn func(tx *gorm.DB) error) error {
	if claims.TenantID == "" {
		return ErrNoTenant
	}
	ctx = log.WithReq(ctx, "", claims.TenantID, "", "", "")
	return d.scoped(ctx, claims.TenantID, claims.SubTenantID, fn)
}

// WithSystem runs fn for worker and poller code that acts on behalf of one
// project. It reads the project row, sets tenant and sub-tenant from it, and runs
// fn in the same transaction under the same policies as WithTenant. The project
// id is trusted input from the process itself (a bus event or a queue row), not
// from a caller. An unknown project fails with ErrProjectNotFound.
func (d *DB) WithSystem(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	if projectID == "" {
		return ErrProjectNotFound
	}
	ctx = log.WithReq(ctx, "", "", projectID, "", "")
	return d.g.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		restore, err := d.remember(tx)
		if err != nil {
			return err
		}
		var project models.Project
		if err := tx.Exec("SELECT set_config('app.project_id', ?, true)", projectID).Error; err != nil {
			return fmt.Errorf("db: select project: %w", err)
		}
		err = tx.Where("id = ?", projectID).Take(&project).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrProjectNotFound
		}
		if err != nil {
			return fmt.Errorf("db: read project: %w", err)
		}
		tx = tx.WithContext(log.WithReq(ctx, "", project.TenantID, "", "", ""))
		sub := ""
		if project.SubtenantID != nil {
			sub = *project.SubtenantID
		}
		if err := setTenant(tx, project.TenantID, sub); err != nil {
			return err
		}
		if err := tx.Exec("SELECT set_config('app.project_id', '', true)").Error; err != nil {
			return fmt.Errorf("db: clear project: %w", err)
		}
		return finish(tx, restore, fn)
	})
}

func (d *DB) scoped(ctx context.Context, tenantID, subTenantID string, fn func(tx *gorm.DB) error) error {
	return d.g.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		restore, err := d.remember(tx)
		if err != nil {
			return err
		}
		if err := setTenant(tx, tenantID, subTenantID); err != nil {
			return err
		}
		return finish(tx, restore, fn)
	})
}

// remember reads the tenant settings of an outer transaction so they can be put
// back: set_config(.., true) outlives a released savepoint. It returns nil when d
// owns a real connection pool, where commit discards the settings.
func (d *DB) remember(tx *gorm.DB) (func() error, error) {
	if _, nested := d.g.Statement.ConnPool.(gorm.TxCommitter); !nested {
		return nil, nil
	}
	var prev struct{ Tenant, Sub string }
	err := tx.Raw(`SELECT COALESCE(current_setting('app.tenant_id', true), '') AS tenant,
		COALESCE(current_setting('app.subtenant_id', true), '') AS sub`).Scan(&prev).Error
	if err != nil {
		return nil, fmt.Errorf("db: read tenant: %w", err)
	}
	return func() error { return setTenant(tx, prev.Tenant, prev.Sub) }, nil
}

func finish(tx *gorm.DB, restore func() error, fn func(tx *gorm.DB) error) error {
	if err := fn(tx); err != nil {
		return err
	}
	if restore != nil {
		return restore()
	}
	return nil
}

func setTenant(tx *gorm.DB, tenantID, subTenantID string) error {
	if err := tx.Exec("SELECT qa_set_tenant(?, ?)", tenantID, subTenantID).Error; err != nil {
		return fmt.Errorf("db: set tenant: %w", err)
	}
	return nil
}
