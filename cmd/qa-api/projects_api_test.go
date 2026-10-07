package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/seed"
)

const (
	tokPlatform = "tok-platform"
	tokT1PA     = "tok-t1-pa"
	tokT2Admin  = "tok-t2-admin"
)

// projectsRouter is the production router over the dbtest database, with the
// fixture token table plus a platform_admin and a project_admin token the
// fixture file has no row for.
func projectsRouter(t *testing.T) (http.Handler, *dbtest.Env) {
	t.Helper()
	raw, err := os.ReadFile(authtest.TokensFile(t))
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Tokens []map[string]any `json:"tokens"`
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	table.Tokens = append(table.Tokens,
		map[string]any{"token": tokPlatform, "tenantId": "t1", "subject": "u-root", "roles": []string{"platform_admin"}, "projectIds": []string{}},
		map[string]any{"token": tokT2Admin, "tenantId": "t2", "subject": "u-admin2", "roles": []string{"tenant_admin"}, "projectIds": []string{}},
		map[string]any{"token": tokT1PA, "tenantId": "t1", "subject": "u-pa", "roles": []string{"project_admin"}, "projectIds": []string{"p-hos"}},
	)
	merged, err := json.Marshal(table)
	if err != nil {
		t.Fatal(err)
	}
	unpacker, err := auth.NewStubUnpackerFromJSON(merged)
	if err != nil {
		t.Fatal(err)
	}
	env := dbtest.New(t)
	return newAPIRouter(routerOptions{
		Env:       "test",
		Registry:  NewRegistry(),
		Logger:    zerolog.Nop(),
		Unpacker:  unpacker,
		Directory: auth.NewDBDirectory(env.DB),
		Auditor:   auth.NewDBAuditor(env.DB),
		DB:        env.DB,
	}), env
}

func jsonHdr(token string, extra ...string) map[string]string {
	h := bearerHdr(token)
	h["Content-Type"] = "application/json"
	for i := 0; i+1 < len(extra); i += 2 {
		h[extra[i]] = extra[i+1]
	}
	return h
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return v
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body.String())
	}
	if code != "" {
		if got := decode[apiError](t, rec); got.Code != code {
			t.Fatalf("code = %q, want %q: %s", got.Code, code, rec.Body.String())
		}
	}
}

type page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func countRows(t *testing.T, env *dbtest.Env, tenant string, model any, where string, args ...any) int64 {
	t.Helper()
	var n int64
	err := env.WithTenant(context.Background(), common.Claims{TenantID: tenant, Subject: "u-test"}, func(tx *gorm.DB) error {
		return tx.Model(model).Where(where, args...).Count(&n).Error
	})
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func TestProjects_AC1_CreateReturns201ClonesBasePackWritesRevisionAndAudit(t *testing.T) {
	h, env := projectsRouter(t)
	rec := call(h, "POST", "/v1/projects", `{"key":"DEMO","name":"Demo"}`, jsonHdr(authtest.TokenT1Admin))
	wantStatus(t, rec, http.StatusCreated, "")
	p := decode[projects.Project](t, rec)
	if p.ID == "" || p.TenantID != "t1" || p.Key != "DEMO" || p.Name != "Demo" || p.Archived {
		t.Fatalf("project = %+v", p)
	}
	if loc := rec.Header().Get("Location"); loc != "/v1/projects/"+p.ID {
		t.Fatalf("Location = %q", loc)
	}
	if n := countRows(t, env, "t1", &models.ProjectSkill{}, "project_id = ?", p.ID); n != int64(len(seed.DefaultBasePack)) {
		t.Fatalf("qa_project_skills rows = %d, want the %d of the base pack", n, len(seed.DefaultBasePack))
	}
	if n := countRows(t, env, "t1", &models.ConfigRevision{}, "project_id = ? AND kind = 'qa'", p.ID); n != 1 {
		t.Fatalf("qa_config_revisions kind=qa rows = %d, want 1", n)
	}
	if n := countRows(t, env, "t1", &models.Environment{}, "project_id = ? AND name = 'local-compose'", p.ID); n != 1 {
		t.Fatalf("local-compose environments = %d, want 1", n)
	}
	if n := countRows(t, env, "t1", &models.Audit{}, "project_id = ? AND action = 'project.created' AND actor = 'u-admin'", p.ID); n != 1 {
		t.Fatalf("qa_audit project.created rows = %d, want 1", n)
	}

	got := call(h, "GET", "/v1/projects/"+p.ID, "", bearerHdr(authtest.TokenT1Admin))
	wantStatus(t, got, http.StatusOK, "")
	if again := decode[projects.Project](t, got); again.Key != "DEMO" {
		t.Fatalf("GET = %+v", again)
	}
}

func TestProjects_AC2_BodyTenantIsIgnored(t *testing.T) {
	h, env := projectsRouter(t)
	rec := call(h, "POST", "/v1/projects", `{"key":"DEMO2","name":"x","tenant_id":"t2","tenantId":"t2"}`, jsonHdr(authtest.TokenT1Admin))
	wantStatus(t, rec, http.StatusCreated, "")
	p := decode[projects.Project](t, rec)
	if p.TenantID != "t1" {
		t.Fatalf("response tenantId = %q, want t1", p.TenantID)
	}
	if n := countRows(t, env, "t1", &models.Project{}, "id = ? AND tenant_id = 't1'", p.ID); n != 1 {
		t.Fatalf("project not stored under t1")
	}
	if n := countRows(t, env, "t2", &models.Project{}, "key = 'DEMO2'"); n != 0 {
		t.Fatalf("project is visible to t2")
	}
}

func TestProjects_AC3_OtherTenantGets404WithoutNameOrKey(t *testing.T) {
	h, _ := projectsRouter(t)
	rec := call(h, "GET", "/v1/projects/p-hos", "", bearerHdr(authtest.TokenT2QA))
	wantStatus(t, rec, http.StatusNotFound, "not_found")
	for _, leak := range []string{"HumanifyOS", `"HOS"`, `"name"`, `"key"`} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Fatalf("404 body leaks %s: %s", leak, rec.Body.String())
		}
	}
	missing := call(h, "GET", "/v1/projects/p-does-not-exist", "", bearerHdr(authtest.TokenT2QA))
	if missing.Body.String() != rec.Body.String() {
		t.Fatalf("another tenant's project and a missing one must answer alike:\n%s\n%s", rec.Body.String(), missing.Body.String())
	}
}

func TestProjects_AC3_ListShowsOnlyOwnProjects(t *testing.T) {
	h, _ := projectsRouter(t)
	keys := func(token string) []string {
		t.Helper()
		rec := call(h, "GET", "/v1/projects", "", bearerHdr(token))
		wantStatus(t, rec, http.StatusOK, "")
		var out []string
		for _, p := range decode[page[projects.Project]](t, rec).Items {
			out = append(out, p.ID)
		}
		return out
	}
	if got := keys(authtest.TokenT2QA); len(got) != 1 || got[0] != "p-other" {
		t.Fatalf("t2 qa lists %v, want [p-other]", got)
	}
	if got := keys(authtest.TokenT1QA); len(got) != 1 || got[0] != "p-hos" {
		t.Fatalf("t1 qa lists %v, want [p-hos]", got)
	}
	if got := keys(authtest.TokenT1Admin); len(got) != 2 {
		t.Fatalf("tenant_admin lists %v, want both t1 projects", got)
	}
}

func TestProjects_AC3_SameTenantNonMemberGets403(t *testing.T) {
	h, _ := projectsRouter(t)
	rec := call(h, "GET", "/v1/projects/p-loom", "", bearerHdr(authtest.TokenT1QA))
	wantStatus(t, rec, http.StatusForbidden, "forbidden")
}

func TestProjects_AC4_ArchiveIsIdempotentAndAssertActiveSaysArchived(t *testing.T) {
	h, env := projectsRouter(t)
	for i := 0; i < 2; i++ {
		rec := call(h, "POST", "/v1/projects/p-hos/archive", "", bearerHdr(authtest.TokenT1Admin))
		wantStatus(t, rec, http.StatusOK, "")
		if p := decode[projects.Project](t, rec); !p.Archived {
			t.Fatalf("archive %d: %+v", i, p)
		}
	}
	err := env.WithTenant(context.Background(), common.Claims{TenantID: "t1", Subject: "u"}, func(tx *gorm.DB) error {
		return projects.AssertActive(tx, "p-hos")
	})
	if err == nil || err.Error() != "archived: the project is archived" {
		t.Fatalf("AssertActive = %v, want 409 archived", err)
	}
	if n := countRows(t, env, "t1", &models.Audit{}, "project_id = 'p-hos' AND action = 'project.archived'"); n != 1 {
		t.Fatalf("project.archived audit rows = %d, want 1", n)
	}
	rec := call(h, "POST", "/v1/projects/p-loom/archive", "", bearerHdr(authtest.TokenT1QA))
	wantStatus(t, rec, http.StatusForbidden, "forbidden")
}

func TestProjects_AC4_LastProjectAdminCannotBeRemoved(t *testing.T) {
	h, _ := projectsRouter(t)
	admin := jsonHdr(authtest.TokenT1Admin)
	wantStatus(t, call(h, "POST", "/v1/projects/p-hos/members", `{"subject":"u-boss","role":"project_admin"}`, admin), http.StatusCreated, "")
	wantStatus(t, call(h, "POST", "/v1/projects/p-hos/members", `{"subject":"u-dev","role":"qa"}`, admin), http.StatusCreated, "")
	wantStatus(t, call(h, "DELETE", "/v1/projects/p-hos/members/u-boss", "", admin), http.StatusConflict, "last_admin")
	if rec := call(h, "DELETE", "/v1/projects/p-hos/members/u-dev", "", admin); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("remove qa member: %d %s", rec.Code, rec.Body.String())
	}
	wantStatus(t, call(h, "DELETE", "/v1/projects/p-hos/members/u-dev", "", admin), http.StatusNotFound, "not_found")

	list := call(h, "GET", "/v1/projects/p-hos/members", "", bearerHdr(authtest.TokenT1Viewer))
	wantStatus(t, list, http.StatusOK, "")
	members := decode[page[projects.Member]](t, list).Items
	if len(members) != 1 || members[0].Subject != "u-boss" || members[0].Role != "project_admin" {
		t.Fatalf("members = %+v", members)
	}
}

func TestProjects_AC5_NonAdminCannotCreateProjectOrTenant(t *testing.T) {
	h, env := projectsRouter(t)
	qa := jsonHdr(authtest.TokenT1QA)
	wantStatus(t, call(h, "POST", "/v1/projects", `{"key":"NOPE","name":"x"}`, qa), http.StatusForbidden, "forbidden")
	wantStatus(t, call(h, "POST", "/v1/tenants", `{"name":"x"}`, qa), http.StatusForbidden, "forbidden")
	wantStatus(t, call(h, "POST", "/v1/tenants", `{"name":"x"}`, jsonHdr(authtest.TokenT1Admin)), http.StatusForbidden, "forbidden")
	wantStatus(t, call(h, "GET", "/v1/tenants", "", qa), http.StatusForbidden, "forbidden")
	if n := countRows(t, env, "t1", &models.Project{}, "key = 'NOPE'"); n != 0 {
		t.Fatalf("a refused create left a project behind")
	}
	if n := countRows(t, env, "t1", &models.Audit{}, "action = 'auth.denied'"); n < 4 {
		t.Fatalf("denials audited = %d, want the 4 refusals", n)
	}
}

func TestProjects_AC5_ViewerAuditShowsOnlyOwnProjects(t *testing.T) {
	h, _ := projectsRouter(t)
	admin := jsonHdr(authtest.TokenT1Admin)
	wantStatus(t, call(h, "POST", "/v1/projects/p-hos/members", `{"subject":"u-a","role":"qa"}`, admin), http.StatusCreated, "")
	wantStatus(t, call(h, "POST", "/v1/projects/p-loom/members", `{"subject":"u-b","role":"qa"}`, admin), http.StatusCreated, "")
	wantStatus(t, call(h, "POST", "/v1/projects", `{"key":"AUD1","name":"x"}`, jsonHdr(authtest.TokenT1QA)), http.StatusForbidden, "forbidden")

	rec := call(h, "GET", "/v1/audit", "", bearerHdr(authtest.TokenT1Viewer))
	wantStatus(t, rec, http.StatusOK, "")
	items := decode[page[map[string]any]](t, rec).Items
	if len(items) == 0 {
		t.Fatal("viewer sees no audit rows of their own project")
	}
	for _, it := range items {
		if it["projectId"] != "p-hos" {
			t.Fatalf("viewer sees a row of %v: %v", it["projectId"], it)
		}
	}

	rec = call(h, "GET", "/v1/audit", "", bearerHdr(authtest.TokenT1Admin))
	wantStatus(t, rec, http.StatusOK, "")
	projectsSeen := map[any]bool{}
	for _, it := range decode[page[map[string]any]](t, rec).Items {
		projectsSeen[it["projectId"]] = true
	}
	if !projectsSeen["p-hos"] || !projectsSeen["p-loom"] || !projectsSeen[nil] {
		t.Fatalf("tenant_admin sees projects %v, want p-hos, p-loom and tenant level rows", projectsSeen)
	}
}

func TestProjects_AC5_AuditFiltersAndPages(t *testing.T) {
	h, _ := projectsRouter(t)
	admin := jsonHdr(authtest.TokenT1Admin)
	for _, body := range []string{`{"subject":"u-1","role":"qa"}`, `{"subject":"u-2","role":"viewer"}`, `{"subject":"u-3","role":"viewer"}`} {
		wantStatus(t, call(h, "POST", "/v1/projects/p-hos/members", body, admin), http.StatusCreated, "")
	}
	wantStatus(t, call(h, "POST", "/v1/projects/p-loom/members", `{"subject":"u-4","role":"qa"}`, admin), http.StatusCreated, "")

	get := func(query string, hdr map[string]string) page[map[string]any] {
		t.Helper()
		rec := call(h, "GET", "/v1/audit"+query, "", hdr)
		wantStatus(t, rec, http.StatusOK, "")
		return decode[page[map[string]any]](t, rec)
	}
	if got := get("?action=project.member_added", bearerHdr(authtest.TokenT1Admin)); len(got.Items) != 4 {
		t.Fatalf("action filter = %d rows, want 4", len(got.Items))
	}
	if got := get("?actor=u-nobody", bearerHdr(authtest.TokenT1Admin)); len(got.Items) != 0 {
		t.Fatalf("actor filter = %d rows, want 0", len(got.Items))
	}
	if got := get("?actor=u-admin&action=project.member_added", jsonHdr(authtest.TokenT1Admin, "X-Forge-Project", "p-loom")); len(got.Items) != 1 {
		t.Fatalf("project header filter = %d rows, want 1", len(got.Items))
	}
	if got := get("?from=2999-01-01T00:00:00Z", bearerHdr(authtest.TokenT1Admin)); len(got.Items) != 0 {
		t.Fatalf("from in the future = %d rows", len(got.Items))
	}
	if got := get("?to=2000-01-01T00:00:00Z", bearerHdr(authtest.TokenT1Admin)); len(got.Items) != 0 {
		t.Fatalf("to in the past = %d rows", len(got.Items))
	}
	if got := get("?from=2000-01-01T00:00:00Z&to=2999-01-01T00:00:00Z&action=project.member_added", bearerHdr(authtest.TokenT1Admin)); len(got.Items) != 4 {
		t.Fatalf("time window = %d rows, want 4", len(got.Items))
	}

	first := get("?action=project.member_added&limit=3", bearerHdr(authtest.TokenT1Admin))
	if len(first.Items) != 3 || first.NextCursor == nil {
		t.Fatalf("first page = %d rows, cursor %v", len(first.Items), first.NextCursor)
	}
	second := get("?action=project.member_added&limit=3&cursor="+*first.NextCursor, bearerHdr(authtest.TokenT1Admin))
	if len(second.Items) != 1 || second.NextCursor != nil {
		t.Fatalf("second page = %d rows, cursor %v", len(second.Items), second.NextCursor)
	}
	wantStatus(t, call(h, "GET", "/v1/audit?from=yesterday", "", bearerHdr(authtest.TokenT1Admin)), http.StatusBadRequest, "bad_request")
	wantStatus(t, call(h, "GET", "/v1/audit?cursor=%25%25", "", bearerHdr(authtest.TokenT1Admin)), http.StatusBadRequest, "bad_request")
}

func TestProjects_AC6_CreateErrors401_403_409_422(t *testing.T) {
	h, _ := projectsRouter(t)
	admin := jsonHdr(authtest.TokenT1Admin)
	wantStatus(t, call(h, "POST", "/v1/projects", `{"key":"DEMO","name":"Demo"}`, nil), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, call(h, "POST", "/v1/projects", `{"key":"DEMO","name":"Demo"}`, jsonHdr(authtest.TokenExpired)), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, call(h, "POST", "/v1/projects", `{"key":"DEMO","name":"Demo"}`, jsonHdr(authtest.TokenT1Viewer)), http.StatusForbidden, "forbidden")

	wantStatus(t, call(h, "POST", "/v1/projects", `{"key":"DEMO","name":"Demo"}`, admin), http.StatusCreated, "")
	wantStatus(t, call(h, "POST", "/v1/projects", `{"key":"DEMO","name":"Again"}`, admin), http.StatusConflict, "conflict")
	for _, key := range []string{"demo", "D", "ABCDEFGHIJK", "9ABC", "AB-C"} {
		wantStatus(t, call(h, "POST", "/v1/projects", `{"key":"`+key+`","name":"x"}`, admin), http.StatusUnprocessableEntity, "unprocessable")
	}
	wantStatus(t, call(h, "POST", "/v1/projects", `{"key":"OKAY","name":""}`, admin), http.StatusUnprocessableEntity, "unprocessable")
	wantStatus(t, call(h, "POST", "/v1/projects", `{"key":"OKAY","name":"x","color":"red"}`, admin), http.StatusBadRequest, "bad_request")
	wantStatus(t, call(h, "POST", "/v1/projects", `{`, admin), http.StatusBadRequest, "bad_request")
	wantStatus(t, call(h, "POST", "/v1/projects", ``, admin), http.StatusBadRequest, "bad_request")
}

func TestProjects_AC6_UpdateNeedsProjectAdminAndWritesARevision(t *testing.T) {
	h, env := projectsRouter(t)
	body := `{"name":"Humanify","settings":{"pipeline":{"planApproval":true}}}`
	wantStatus(t, call(h, "PUT", "/v1/projects/p-hos", body, jsonHdr(authtest.TokenT1QA)), http.StatusForbidden, "forbidden")
	wantStatus(t, call(h, "PUT", "/v1/projects/p-hos", body, jsonHdr(authtest.TokenT1Viewer)), http.StatusForbidden, "forbidden")
	wantStatus(t, call(h, "PUT", "/v1/projects/p-loom", body, jsonHdr(tokT1PA)), http.StatusForbidden, "forbidden")

	rec := call(h, "PUT", "/v1/projects/p-hos", body, jsonHdr(tokT1PA))
	wantStatus(t, rec, http.StatusOK, "")
	if p := decode[projects.Project](t, rec); p.Name != "Humanify" || !strings.Contains(string(p.Settings), "planApproval") {
		t.Fatalf("updated = %+v", p)
	}
	if n := countRows(t, env, "t1", &models.ConfigRevision{}, "project_id = 'p-hos' AND kind = 'qa'"); n != 1 {
		t.Fatalf("qa revisions = %d, want 1", n)
	}
	wantStatus(t, call(h, "PUT", "/v1/projects/p-hos", `{}`, jsonHdr(tokT1PA)), http.StatusUnprocessableEntity, "unprocessable")
	wantStatus(t, call(h, "PUT", "/v1/projects/p-hos", `{"settings":{"clarification":{"mode":"nope"}}}`, jsonHdr(tokT1PA)), http.StatusUnprocessableEntity, "unprocessable")
	wantStatus(t, call(h, "PUT", "/v1/projects/p-hos", body, jsonHdr(authtest.TokenT2QA)), http.StatusNotFound, "not_found")
}

func TestProjects_AC6_MembersRoutesRefuseAndValidate(t *testing.T) {
	h, _ := projectsRouter(t)
	wantStatus(t, call(h, "POST", "/v1/projects/p-hos/members", `{"subject":"u-x","role":"qa"}`, jsonHdr(authtest.TokenT1QA)), http.StatusForbidden, "forbidden")
	wantStatus(t, call(h, "POST", "/v1/projects/p-hos/members", `{"subject":"u-x","role":"qa"}`, jsonHdr(authtest.TokenT2QA)), http.StatusNotFound, "not_found")
	wantStatus(t, call(h, "GET", "/v1/projects/p-hos/members", "", bearerHdr(authtest.TokenT2QA)), http.StatusNotFound, "not_found")
	pa := jsonHdr(tokT1PA)
	wantStatus(t, call(h, "POST", "/v1/projects/p-hos/members", `{"subject":"u-x","role":"qa"}`, pa), http.StatusCreated, "")
	wantStatus(t, call(h, "POST", "/v1/projects/p-hos/members", `{"subject":"u-x","role":"viewer"}`, pa), http.StatusConflict, "conflict")
	wantStatus(t, call(h, "POST", "/v1/projects/p-hos/members", `{"subject":"u-y","role":"tenant_admin"}`, pa), http.StatusUnprocessableEntity, "unprocessable")
	wantStatus(t, call(h, "POST", "/v1/projects/p-hos/members", `{"subject":"","role":"qa"}`, pa), http.StatusUnprocessableEntity, "unprocessable")
	wantStatus(t, call(h, "DELETE", "/v1/projects/p-hos/members/u-x", "", jsonHdr(authtest.TokenT1Viewer)), http.StatusForbidden, "forbidden")
	wantStatus(t, call(h, "GET", "/v1/projects/p-hos/members?limit=0", "", bearerHdr(authtest.TokenT1Viewer)), http.StatusBadRequest, "bad_request")
}

func TestProjects_AC6_TenantsAreForPlatformAdminsOnly(t *testing.T) {
	h, env := projectsRouter(t)
	root := jsonHdr(tokPlatform)
	rec := call(h, "POST", "/v1/tenants", `{"id":"t3","name":"Third"}`, root)
	wantStatus(t, rec, http.StatusCreated, "")
	if tn := decode[projects.Tenant](t, rec); tn.ID != "t3" || tn.Name != "Third" {
		t.Fatalf("tenant = %+v", tn)
	}
	wantStatus(t, call(h, "POST", "/v1/tenants", `{"id":"t3","name":"Third"}`, root), http.StatusConflict, "conflict")
	wantStatus(t, call(h, "POST", "/v1/tenants", `{"id":"NOT OK","name":"Third"}`, root), http.StatusUnprocessableEntity, "unprocessable")
	wantStatus(t, call(h, "POST", "/v1/tenants", `{"id":"t5"}`, root), http.StatusUnprocessableEntity, "unprocessable")

	list := call(h, "GET", "/v1/tenants", "", bearerHdr(tokPlatform))
	wantStatus(t, list, http.StatusOK, "")
	if items := decode[page[projects.Tenant]](t, list).Items; len(items) != 1 || items[0].ID != "t1" {
		t.Fatalf("tenants = %+v, want only the caller's tenant", items)
	}
	if n := countRows(t, env, "t3", &models.Audit{}, "action = 'tenant.created' AND actor = 'u-root'"); n != 1 {
		t.Fatalf("tenant.created audit rows = %d, want 1", n)
	}
}

func TestProjects_AC6_IdempotencyKeyReplaysTheFirstCreate(t *testing.T) {
	h, env := projectsRouter(t)
	hdr := jsonHdr(authtest.TokenT1Admin, "Idempotency-Key", "k-1")
	first := call(h, "POST", "/v1/projects", `{"key":"IDEM","name":"Once"}`, hdr)
	wantStatus(t, first, http.StatusCreated, "")
	second := call(h, "POST", "/v1/projects", `{"key":"IDEM","name":"Once"}`, hdr)
	wantStatus(t, second, http.StatusCreated, "")
	if second.Header().Get("Idempotent-Replayed") != "true" || second.Body.String() != first.Body.String() {
		t.Fatalf("replay = %s (replayed=%q), want the first answer", second.Body.String(), second.Header().Get("Idempotent-Replayed"))
	}
	if n := countRows(t, env, "t1", &models.Project{}, "key = 'IDEM'"); n != 1 {
		t.Fatalf("projects after a replay = %d, want 1", n)
	}
	wantStatus(t, call(h, "POST", "/v1/projects", `{"key":"IDEM","name":"Different"}`, hdr), http.StatusConflict, "idempotency_conflict")

	other := call(h, "POST", "/v1/projects", `{"key":"IDEM","name":"Once"}`, jsonHdr(tokT2Admin, "Idempotency-Key", "k-1"))
	wantStatus(t, other, http.StatusCreated, "")
	if other.Header().Get("Idempotent-Replayed") == "true" || decode[projects.Project](t, other).TenantID != "t2" {
		t.Fatalf("a replay crossed a tenant boundary: %s", other.Body.String())
	}
}

func TestProjects_AC6_RoutesAreMountedOnlyWithADatabaseAndAllHaveRules(t *testing.T) {
	withDB, _ := projectsRouter(t)
	o := apiOptions(t)
	withoutDB := newAPIRouter(o)
	rec := call(withoutDB, "GET", "/v1/projects", "", bearerHdr("tok-t1-qa"))
	wantStatus(t, rec, http.StatusNotFound, "not_found")

	seen := map[string]bool{}
	err := chi.Walk(withDB.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(route, "/")
		if !strings.HasPrefix(route, "/v1/") {
			return nil
		}
		seen[method+" "+route] = true
		if _, ok := auth.Routes.Lookup(method, route); !ok {
			t.Errorf("%s %s has no rule in pkg/lib/auth/routes.go", method, route)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"POST /v1/projects", "GET /v1/projects", "GET /v1/projects/{projectId}", "PUT /v1/projects/{projectId}",
		"POST /v1/projects/{projectId}/archive", "GET /v1/projects/{projectId}/members", "POST /v1/projects/{projectId}/members",
		"DELETE /v1/projects/{projectId}/members/{subject}", "GET /v1/tenants", "POST /v1/tenants", "GET /v1/audit",
	} {
		if !seen[want] {
			t.Errorf("%s is not registered", want)
		}
	}
}
