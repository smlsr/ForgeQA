//go:build integration

package projects_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/seed"
)

func dbService(t *testing.T) (*projects.Service, *dbtest.Env) {
	t.Helper()
	env := dbtest.New(t)
	return projects.NewService(projects.NewDBStore(env.DB)), env
}

func countRows(t *testing.T, env *dbtest.Env, claims common.Claims, model any, where string, args ...any) int64 {
	t.Helper()
	var n int64
	err := env.WithTenant(context.Background(), claims, func(tx *gorm.DB) error {
		return tx.Model(model).Where(where, args...).Count(&n).Error
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestProjects_AC1_DBCreateWritesProjectPackRevisionAndAudit(t *testing.T) {
	svc, env := dbService(t)
	admin := tenantAdmin("t1", "u-admin")
	ctx := auth.WithClaims(context.Background(), admin)

	p, replayed, err := svc.Create(ctx, projects.CreateInput{Key: "DEMO", Name: "Demo"})
	if err != nil || replayed {
		t.Fatalf("Create: replayed=%v err=%v", replayed, err)
	}
	if p.TenantID != "t1" || p.Key != "DEMO" || p.Archived {
		t.Fatalf("project = %+v", p)
	}
	if n := countRows(t, env, admin, &models.ProjectSkill{}, "project_id = ?", p.ID); n != int64(len(seed.DefaultBasePack)) {
		t.Errorf("qa_project_skills rows = %d, want %d", n, len(seed.DefaultBasePack))
	}
	if n := countRows(t, env, admin, &models.ConfigRevision{}, "project_id = ? AND kind = 'qa'", p.ID); n != 1 {
		t.Errorf("qa_config_revisions kind qa rows = %d, want 1", n)
	}
	if n := countRows(t, env, admin, &models.Environment{}, "project_id = ? AND name = 'local-compose'", p.ID); n != 1 {
		t.Errorf("local-compose environments = %d, want 1", n)
	}
	if n := countRows(t, env, admin, &models.Audit{}, "project_id = ? AND action = 'project.created' AND actor = 'u-admin'", p.ID); n != 1 {
		t.Errorf("qa_audit project.created rows = %d, want 1", n)
	}
	if n := countRows(t, env, admin, &models.ProjectMember{}, "project_id = ? AND subject = 'u-admin' AND role = 'project_admin'", p.ID); n != 1 {
		t.Errorf("creator membership rows = %d, want 1", n)
	}
}

func TestProjects_AC2_DBTenantComesFromTheClaims(t *testing.T) {
	svc, env := dbService(t)
	ctx := auth.WithClaims(context.Background(), tenantAdmin("t1", "u-admin"))
	p, _, err := svc.Create(ctx, projects.CreateInput{Key: "DEMO2", Name: "x"})
	if err != nil {
		t.Fatal(err)
	}
	var tenant string
	env.Admin(func(tx *gorm.DB) {
		if err := tx.Raw("SELECT tenant_id FROM qa_projects WHERE id = ?", p.ID).Scan(&tenant).Error; err != nil {
			t.Fatal(err)
		}
	})
	if tenant != "t1" {
		t.Errorf("stored tenant = %q, want t1", tenant)
	}
}

func TestProjects_AC3_DBOtherTenantIs404AndListIsFiltered(t *testing.T) {
	svc, _ := dbService(t)
	t2 := auth.WithClaims(context.Background(), common.Claims{TenantID: "t2", Subject: "u-t2", Roles: []common.Role{common.RoleQa}, ProjectIDs: []string{"p-other"}})
	_, err := svc.Get(t2, dbtest.ProjectHOS)
	assertStatus(t, err, http.StatusNotFound, "not_found")
	items, _, err := svc.List(t2, "", 50)
	if err != nil || len(items) != 1 || items[0].ID != dbtest.ProjectOther {
		t.Fatalf("t2 list = %+v err=%v, want only p-other", items, err)
	}

	t1qa := auth.WithClaims(context.Background(), common.Claims{TenantID: "t1", Subject: "u-qa", Roles: []common.Role{common.RoleQa}, ProjectIDs: []string{"p-hos"}})
	_, err = svc.Get(t1qa, dbtest.ProjectLoom)
	assertStatus(t, err, http.StatusForbidden, "forbidden")
}

func TestProjects_AC4_DBArchiveAndLastAdmin(t *testing.T) {
	svc, env := dbService(t)
	admin := tenantAdmin("t1", "u-admin")
	ctx := auth.WithClaims(context.Background(), admin)

	if p, err := svc.Archive(ctx, dbtest.ProjectHOS); err != nil || !p.Archived {
		t.Fatalf("Archive = %+v, %v", p, err)
	}
	if _, err := svc.Archive(ctx, dbtest.ProjectHOS); err != nil {
		t.Fatalf("second Archive: %v", err)
	}
	assertStatus(t, svc.AssertActive(ctx, dbtest.ProjectHOS), http.StatusConflict, "archived")
	if n := countRows(t, env, admin, &models.Audit{}, "project_id = 'p-hos' AND action = 'project.archived'"); n != 1 {
		t.Errorf("project.archived audit rows = %d, want 1", n)
	}

	if _, err := svc.AddMember(ctx, dbtest.ProjectLoom, projects.MemberInput{Subject: "u-boss", Role: common.RoleProjectAdmin}); err != nil {
		t.Fatal(err)
	}
	assertStatus(t, svc.RemoveMember(ctx, dbtest.ProjectLoom, "u-boss"), http.StatusConflict, "last_admin")
	if _, err := svc.AddMember(ctx, dbtest.ProjectLoom, projects.MemberInput{Subject: "u-boss", Role: common.RoleQa}); err == nil {
		t.Error("adding an existing member succeeded")
	} else {
		assertStatus(t, err, http.StatusConflict, "conflict")
	}
	if _, err := svc.AddMember(ctx, dbtest.ProjectLoom, projects.MemberInput{Subject: "u-boss2", Role: common.RoleProjectAdmin}); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveMember(ctx, dbtest.ProjectLoom, "u-boss"); err != nil {
		t.Fatalf("removing one of two admins: %v", err)
	}
}

func TestProjects_AC5_DBViewerAuditIsScopedToTheirProjects(t *testing.T) {
	svc, _ := dbService(t)
	admin := auth.WithClaims(context.Background(), tenantAdmin("t1", "u-admin"))
	for _, p := range []string{dbtest.ProjectHOS, dbtest.ProjectLoom} {
		if _, err := svc.AddMember(admin, p, projects.MemberInput{Subject: "u-" + p, Role: common.RoleQa}); err != nil {
			t.Fatal(err)
		}
	}
	viewer := auth.WithClaims(context.Background(), common.Claims{TenantID: "t1", Subject: "u-view", Roles: []common.Role{common.RoleViewer}, ProjectIDs: []string{"p-hos"}})
	items, _, err := svc.Audit(viewer, projects.AuditQuery{})
	if err != nil || len(items) != 1 || items[0].ProjectID != "p-hos" {
		t.Fatalf("viewer audit = %+v err=%v, want only the p-hos entry", items, err)
	}
	all, _, err := svc.Audit(admin, projects.AuditQuery{})
	if err != nil || len(all) != 2 {
		t.Fatalf("tenant admin audit = %d entries err=%v, want 2", len(all), err)
	}
	other := auth.WithClaims(context.Background(), common.Claims{TenantID: "t2", Subject: "u-t2", Roles: []common.Role{common.RoleTenantAdmin}})
	if items, _, err := svc.Audit(other, projects.AuditQuery{}); err != nil || len(items) != 0 {
		t.Errorf("tenant t2 sees %d entries of tenant t1 (err=%v)", len(items), err)
	}
}

func TestProjects_AC6_DBDuplicateKeyIdempotencyAndTenants(t *testing.T) {
	svc, _ := dbService(t)
	admin := auth.WithClaims(context.Background(), tenantAdmin("t1", "u-admin"))
	in := projects.CreateInput{Key: "IDEM", Name: "Idem", IdempotencyKey: "k-1"}
	first, _, err := svc.Create(admin, in)
	if err != nil {
		t.Fatal(err)
	}
	again, replayed, err := svc.Create(admin, in)
	if err != nil || !replayed || again.ID != first.ID {
		t.Fatalf("replay = %+v replayed=%v err=%v", again, replayed, err)
	}
	_, _, err = svc.Create(admin, projects.CreateInput{Key: "IDEM", Name: "Idem"})
	assertStatus(t, err, http.StatusConflict, "conflict")
	if _, _, err := svc.Create(admin, projects.CreateInput{Key: "HOS", Name: "Dup"}); err == nil {
		t.Error("a key of the seeded HOS project was accepted twice")
	}
	other := auth.WithClaims(context.Background(), tenantAdmin("t2", "u-t2admin"))
	if _, _, err := svc.Create(other, projects.CreateInput{Key: "HOS", Name: "Other tenant HOS"}); err != nil {
		t.Errorf("the same key in another tenant: %v", err)
	}

	platform := auth.WithClaims(context.Background(), common.Claims{TenantID: "t1", Subject: "u-platform", Roles: []common.Role{common.RolePlatformAdmin}})
	tn, err := svc.CreateTenant(platform, projects.TenantInput{ID: "t9", Name: "Ninth"})
	if err != nil || tn.ID != "t9" {
		t.Fatalf("CreateTenant = %+v, %v", tn, err)
	}
	_, err = svc.CreateTenant(platform, projects.TenantInput{ID: "t9", Name: "Again"})
	assertStatus(t, err, http.StatusConflict, "conflict")
	tenants, _, err := svc.Tenants(platform, "", 50)
	if err != nil || !slices.ContainsFunc(tenants, func(x projects.Tenant) bool { return x.ID == "t1" }) {
		t.Errorf("Tenants = %+v, %v", tenants, err)
	}
	p9 := auth.WithClaims(context.Background(), tenantAdmin("t9", "u-nine"))
	if _, _, err := svc.Create(p9, projects.CreateInput{Key: "NINE", Name: "First project of t9"}); err != nil {
		t.Errorf("a project in the new tenant: %v", err)
	}
}

func TestProjects_AC6_DBUpdateWritesARevision(t *testing.T) {
	svc, env := dbService(t)
	admin := tenantAdmin("t1", "u-admin")
	ctx := auth.WithClaims(context.Background(), admin)
	name := "Renamed"
	p, err := svc.Update(ctx, dbtest.ProjectHOS, projects.UpdateInput{Name: &name, Settings: []byte(`{"budget":{"perRunUsd":10}}`)})
	if err != nil || p.Name != name {
		t.Fatalf("Update = %+v, %v", p, err)
	}
	if n := countRows(t, env, admin, &models.ConfigRevision{}, "project_id = 'p-hos' AND kind = 'qa'"); n != 1 {
		t.Errorf("qa revisions = %d, want 1", n)
	}
	got, err := svc.Get(ctx, dbtest.ProjectHOS)
	if err != nil || got.Name != name || string(got.Settings) == "" {
		t.Errorf("Get after Update = %+v, %v", got, err)
	}
	_, err = svc.Update(ctx, dbtest.ProjectHOS, projects.UpdateInput{Settings: []byte(`{"budget":{"perRunUsd":-5}}`)})
	assertStatus(t, err, http.StatusUnprocessableEntity, "unprocessable")
}
