//go:build integration

package audit_test

import (
	"context"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/audit"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
)

func TestAudit_AC1_DBRecordAndListUnderTheCallersTenant(t *testing.T) {
	env := dbtest.New(t)
	log := audit.NewDBLog(env.DB)
	ctx := audit.WithSink(ctxFor("t1", "u-admin", "p-hos"), log)

	if err := audit.Record(ctx, "project.updated", map[string]any{"fields": []string{"name"}, "token": "secret-value"}); err != nil {
		t.Fatal(err)
	}
	if err := audit.Record(audit.WithSink(ctxFor("t1", "u-admin", ""), log), "tenant.noted", nil); err != nil {
		t.Fatal(err)
	}

	admin := common.Claims{TenantID: "t1", Subject: "u-admin"}
	all, err := log.List(context.Background(), admin, audit.Filter{TenantWide: true})
	if err != nil || len(all) != 2 {
		t.Fatalf("tenant wide list = %+v err=%v, want 2 rows", all, err)
	}
	if all[0].Action != "project.updated" || all[0].ProjectID != "p-hos" || all[0].Payload["token"] == "secret-value" {
		t.Errorf("first row = %+v", all[0])
	}
	scoped, err := log.List(context.Background(), admin, audit.Filter{ProjectIDs: []string{"p-hos"}})
	if err != nil || len(scoped) != 1 {
		t.Errorf("project scoped list = %+v err=%v, want 1 row", scoped, err)
	}
	if rows, err := log.List(context.Background(), common.Claims{TenantID: "t2", Subject: "u"}, audit.Filter{TenantWide: true}); err != nil || len(rows) != 0 {
		t.Errorf("tenant t2 reads %d rows of tenant t1 (err=%v)", len(rows), err)
	}
	if rows, err := log.List(context.Background(), admin, audit.Filter{TenantWide: true, Actor: "u-admin", Action: "tenant.noted"}); err != nil || len(rows) != 1 {
		t.Errorf("actor+action list = %d err=%v", len(rows), err)
	}
}
