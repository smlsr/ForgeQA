package projects_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
)

func tenantAdmin(tenant, subject string) common.Claims {
	return common.Claims{TenantID: tenant, Subject: subject, Roles: []common.Role{common.RoleTenantAdmin}}
}

func assertStatus(t *testing.T, err error, status int, code string) {
	t.Helper()
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != status || he.Code != code {
		t.Fatalf("error = %v, want %d %s", err, status, code)
	}
}

func memService(t *testing.T) (*projects.Service, *projects.MemoryStore) {
	t.Helper()
	store := projects.NewMemoryStore()
	return projects.NewService(store, projects.WithClock(func() time.Time { return time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC) })), store
}

func as(c common.Claims) context.Context { return auth.WithClaims(context.Background(), c) }

func TestProjects_AC4_AssertActiveRefusesAnArchivedProject(t *testing.T) {
	if err := projects.AssertActive(projects.Project{ID: "p-hos"}); err != nil {
		t.Fatalf("active project: %v", err)
	}
	err := projects.AssertActive(projects.Project{ID: "p-hos", Archived: true})
	assertStatus(t, err, http.StatusConflict, "archived")
}

func TestProjects_AC4_AssertActiveOfAnUnknownProjectIs404(t *testing.T) {
	svc, _ := memService(t)
	assertStatus(t, svc.AssertActive(as(tenantAdmin("t1", "u")), "p-none"), http.StatusNotFound, "not_found")
}

func TestProjects_AC1_CreateValidatesTheKey(t *testing.T) {
	svc, _ := memService(t)
	ctx := as(tenantAdmin("t1", "u-admin"))
	for _, key := range []string{"", "A", "ab", "Ab", "A-B", "1AB", "ABCDEFGHIJK", "A B"} {
		_, _, err := svc.Create(ctx, projects.CreateInput{Key: key, Name: "x"})
		assertStatus(t, err, http.StatusUnprocessableEntity, "unprocessable")
	}
	for _, key := range []string{"AB", "A1", "DEMO", "ABCDEFGHIJ", "Z9Z9Z9Z9Z9"} {
		if _, _, err := svc.Create(ctx, projects.CreateInput{Key: key, Name: "x"}); err != nil {
			t.Errorf("key %q refused: %v", key, err)
		}
	}
}

func TestProjects_AC1_KeyIsUniquePerTenantNotGlobally(t *testing.T) {
	svc, _ := memService(t)
	if _, _, err := svc.Create(as(tenantAdmin("t1", "u1")), projects.CreateInput{Key: "SAME", Name: "one"}); err != nil {
		t.Fatal(err)
	}
	_, _, err := svc.Create(as(tenantAdmin("t1", "u1")), projects.CreateInput{Key: "SAME", Name: "two"})
	assertStatus(t, err, http.StatusConflict, "conflict")
	if _, _, err := svc.Create(as(tenantAdmin("t2", "u2")), projects.CreateInput{Key: "SAME", Name: "two"}); err != nil {
		t.Errorf("the same key in another tenant: %v", err)
	}
}

func TestProjects_AC2_CreateWithoutClaimsIs401(t *testing.T) {
	svc, _ := memService(t)
	_, _, err := svc.Create(context.Background(), projects.CreateInput{Key: "DEMO", Name: "x"})
	assertStatus(t, err, http.StatusUnauthorized, "unauthorized")
}

func TestProjects_AC6_CustomBasePackIsUsedWhenSettingsNameNone(t *testing.T) {
	store := projects.NewMemoryStore()
	svc := projects.NewService(store, projects.WithBasePack([]string{"manual", "gotest-unit"}))
	p, _, err := svc.Create(as(tenantAdmin("t1", "u")), projects.CreateInput{Key: "PACK", Name: "x"})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, pin := range store.Skills(p.ID) {
		keys = append(keys, pin.SkillKey)
	}
	if !slices.Equal(keys, []string{"manual", "gotest-unit"}) {
		t.Errorf("cloned skills = %v", keys)
	}
}

func TestProjects_AC6_FailedCreateLeavesNothingBehind(t *testing.T) {
	svc, store := memService(t)
	claims := tenantAdmin("t1", "u")
	err := store.Do(as(claims), claims, func(tx projects.Tx) error {
		if err := tx.InsertProject(projects.Project{ID: "p-x", TenantID: "t1", Key: "XX", Name: "x"}); err != nil {
			return err
		}
		if err := tx.InsertSkills([]projects.SkillPin{{ProjectID: "p-x", SkillKey: "manual"}}); err != nil {
			return err
		}
		return errors.New("boom")
	})
	if err == nil {
		t.Fatal("transaction did not fail")
	}
	if items, _, _ := svc.List(as(claims), "", 50); len(items) != 0 {
		t.Errorf("rolled back project is visible: %+v", items)
	}
	if n := len(store.Skills("p-x")); n != 0 {
		t.Errorf("rolled back skills = %d", n)
	}
}

func TestProjects_AC3_MemoryStoreHidesOtherTenants(t *testing.T) {
	svc, _ := memService(t)
	p, _, err := svc.Create(as(tenantAdmin("t1", "u1")), projects.CreateInput{Key: "ONE", Name: "one"})
	if err != nil {
		t.Fatal(err)
	}
	other := as(tenantAdmin("t2", "u2"))
	_, err = svc.Get(other, p.ID)
	assertStatus(t, err, http.StatusNotFound, "not_found")
	_, err = svc.Archive(other, p.ID)
	assertStatus(t, err, http.StatusNotFound, "not_found")
	_, err = svc.AddMember(other, p.ID, projects.MemberInput{Subject: "u", Role: common.RoleQa})
	assertStatus(t, err, http.StatusNotFound, "not_found")
	if items, _, _ := svc.List(other, "", 50); len(items) != 0 {
		t.Errorf("tenant t2 lists %+v", items)
	}
}

func TestProjects_AC5_TenantsNeedPlatformAdmin(t *testing.T) {
	svc, _ := memService(t)
	_, err := svc.CreateTenant(as(tenantAdmin("t1", "u")), projects.TenantInput{Name: "x"})
	assertStatus(t, err, http.StatusForbidden, "forbidden")
	_, _, err = svc.Tenants(as(tenantAdmin("t1", "u")), "", 10)
	assertStatus(t, err, http.StatusForbidden, "forbidden")
}

func TestProjects_AC5_MemberRoleIsValidated(t *testing.T) {
	svc, _ := memService(t)
	ctx := as(tenantAdmin("t1", "u"))
	p, _, err := svc.Create(ctx, projects.CreateInput{Key: "ROLE", Name: "x"})
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []common.Role{"", "tenant_admin", "platform_admin", "root"} {
		_, err := svc.AddMember(ctx, p.ID, projects.MemberInput{Subject: "u-x", Role: role})
		assertStatus(t, err, http.StatusUnprocessableEntity, "unprocessable")
	}
	_, err = svc.AddMember(ctx, p.ID, projects.MemberInput{Subject: " ", Role: common.RoleQa})
	assertStatus(t, err, http.StatusUnprocessableEntity, "unprocessable")
	for _, role := range projects.MemberRoles {
		if _, err := svc.AddMember(ctx, p.ID, projects.MemberInput{Subject: "u-" + string(role), Role: role}); err != nil {
			t.Errorf("role %s refused: %v", role, err)
		}
	}
	members, err := svc.Members(ctx, p.ID)
	if err != nil || len(members) != 5 {
		t.Errorf("members = %+v, %v; want the creator and four roles", members, err)
	}
}
