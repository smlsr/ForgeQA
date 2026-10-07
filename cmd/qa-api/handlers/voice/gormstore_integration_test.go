//go:build integration

package voice

import (
	"context"
	"errors"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func tenantCtx(tenant string) context.Context {
	return auth.WithClaims(context.Background(), common.Claims{TenantID: tenant, Subject: "u-qa", Roles: []common.Role{common.RoleQa}})
}

func TestVoice_GormStoreSuite(t *testing.T) {
	env := dbtest.New(t)
	s := NewGormStore(env.DB, auth.ClaimsFrom)
	ctx := tenantCtx(dbtest.TenantOne)
	storeSuite(t, ctx, s, dbtest.ProjectHOS, dbtest.ProjectLoom)
}

func TestVoice_GormStoreSeedsOnce(t *testing.T) {
	env := dbtest.New(t)
	s := NewGormStore(env.DB, auth.ClaimsFrom)
	seedSuite(t, tenantCtx(dbtest.TenantOne), s, dbtest.ProjectHOS)
}

func TestVoice_GormStoreIsolatesTenants(t *testing.T) {
	env := dbtest.New(t)
	s := NewGormStore(env.DB, auth.ClaimsFrom)
	one, two := tenantCtx(dbtest.TenantOne), tenantCtx(dbtest.TenantTwo)

	id := common.NewID()
	sc := Scenario{ID: id, ProjectID: dbtest.ProjectHOS, Name: "x", Route: "r1", Status: StatusDraft, Timeline: timeline("x", "r1")}
	if err := s.CreateScenario(one, sc); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetScenario(two, dbtest.ProjectHOS, id); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("tenant two reads tenant one's scenario: %v", err)
	}
	if got, _, err := s.ListScenarios(two, dbtest.ProjectHOS, "", 10); err != nil || len(got) != 0 {
		t.Errorf("tenant two lists %d scenarios: %v", len(got), err)
	}
	if err := s.CreateRoute(one, dbtest.ProjectHOS, Route{Dest: "r1", CostClass: "low"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetRoute(two, dbtest.ProjectHOS, "r1"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("tenant two reads tenant one's route: %v", err)
	}
	if _, err := NewGormStore(env.DB, func(context.Context) (common.Claims, bool) { return common.Claims{}, false }).GetRoute(context.Background(), dbtest.ProjectHOS, "r1"); !errors.Is(err, ErrNoClaims) {
		t.Errorf("a call without claims: %v", err)
	}
}
