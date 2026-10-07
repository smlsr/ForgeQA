//go:build integration

package s05inventory_test

import (
	"context"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s05inventory"
)

func TestS05InventoryIntegration_AC1_TenantFromDBReadsTheProjectRow(t *testing.T) {
	env := dbtest.New(t)
	lookup := s05inventory.TenantFromDB(env.DB)
	tenant, err := lookup(context.Background(), dbtest.ProjectHOS)
	if err != nil || tenant == "" {
		t.Fatalf("tenant of %s = %q, %v", dbtest.ProjectHOS, tenant, err)
	}
	if _, err := lookup(context.Background(), "p-does-not-exist"); err == nil {
		t.Error("an unknown project returned a tenant")
	}
}
