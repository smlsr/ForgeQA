//go:build integration

package projects_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/dbtest"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/seed"
)

// dbRig runs the real middleware chain over the Postgres store and directory.
func dbRig(t *testing.T) (http.Handler, *dbtest.Env) {
	t.Helper()
	env := dbtest.New(t)
	svc := lib.NewService(lib.NewDBStore(env.DB))
	h := chain(authtest.Unpacker(t), auth.NewDBDirectory(env.DB), auth.NewDBAuditor(env.DB), &auth.MemoryIdempotencyStore{}, svc)
	return h, env
}

func TestProjects_AC1_DBCreateThenReadThroughTheChain(t *testing.T) {
	h, _ := dbRig(t)
	rec := serve(h, "POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"DEMO","name":"Demo","scmKind":"github","trackerKind":"jira"}`)
	got := rec.want(t, http.StatusCreated, "")
	id, _ := got["id"].(string)
	if got["tenantId"] != "t1" || got["key"] != "DEMO" || got["archived"] != false || got["scmKind"] != "github" || got["trackerKind"] != "jira" {
		t.Fatalf("created = %v", got)
	}
	read := serve(h, "GET", "/v1/projects/"+id, authtest.TokenT1Admin, "").want(t, http.StatusOK, "")
	settings, _ := read["settings"].(map[string]any)
	skills, _ := settings["skills"].(map[string]any)
	pack, _ := skills["basePack"].([]any)
	if len(pack) != len(seed.DefaultBasePack) {
		t.Errorf("stored settings.skills.basePack = %v", pack)
	}
	actions := auditActions(t, h, authtest.TokenT1Admin, id)
	if !slices.Contains(actions, "project.created") {
		t.Errorf("audit actions of the new project = %v", actions)
	}
}

func TestProjects_AC2_DBBodyTenantIsIgnored(t *testing.T) {
	h, _ := dbRig(t)
	got := serve(h, "POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"DEMO2","name":"x","tenant_id":"t2","tenantId":"t2"}`).want(t, http.StatusCreated, "")
	if got["tenantId"] != "t1" {
		t.Fatalf("tenantId = %v, want t1", got["tenantId"])
	}
	id, _ := got["id"].(string)
	serve(h, "GET", "/v1/projects/"+id, authtest.TokenT2QA, "").want(t, http.StatusNotFound, "not_found")
}

func TestProjects_AC3_DBCrossTenantReadIs404WithoutNameOrKey(t *testing.T) {
	h, _ := dbRig(t)
	rec := serve(h, "GET", "/v1/projects/p-hos", authtest.TokenT2QA, "")
	body := rec.want(t, http.StatusNotFound, "not_found")
	if len(body) != 2 || strings.Contains(rec.Body.String(), "HumanifyOS") {
		t.Errorf("404 body = %s", rec.Body.String())
	}
	if got := ids(serve(h, "GET", "/v1/projects", authtest.TokenT2QA, "").items(t), "id"); !slices.Equal(got, []string{"p-other"}) {
		t.Errorf("tok-t2-qa lists %v, want only p-other", got)
	}
}

func TestProjects_AC4_DBArchiveAndLastAdmin(t *testing.T) {
	h, _ := dbRig(t)
	serve(h, "POST", "/v1/projects/p-hos/archive", authtest.TokenT1Admin, "").want(t, http.StatusOK, "")
	got := serve(h, "GET", "/v1/projects/p-hos", authtest.TokenT1Admin, "").want(t, http.StatusOK, "")
	if got["archived"] != true {
		t.Errorf("project = %v", got)
	}
	serve(h, "POST", "/v1/projects/p-loom/members", authtest.TokenT1Admin, `{"subject":"u-boss","role":"project_admin"}`).want(t, http.StatusCreated, "")
	serve(h, "DELETE", "/v1/projects/p-loom/members/u-boss", authtest.TokenT1Admin, "").want(t, http.StatusConflict, "last_admin")
}

func TestProjects_AC5_DBForbiddenAndViewerAudit(t *testing.T) {
	h, _ := dbRig(t)
	serve(h, "POST", "/v1/projects", authtest.TokenT1QA, `{"key":"NOPE","name":"x"}`).want(t, http.StatusForbidden, "forbidden")
	serve(h, "POST", "/v1/tenants", authtest.TokenT1QA, `{"name":"x"}`).want(t, http.StatusForbidden, "forbidden")

	serve(h, "POST", "/v1/projects/p-hos/members", authtest.TokenT1Admin, `{"subject":"u-a","role":"qa"}`).want(t, http.StatusCreated, "")
	serve(h, "POST", "/v1/projects/p-loom/members", authtest.TokenT1Admin, `{"subject":"u-b","role":"qa"}`).want(t, http.StatusCreated, "")
	items := serve(h, "GET", "/v1/audit", authtest.TokenT1Viewer, "").items(t)
	for _, it := range items {
		if it["projectId"] != "p-hos" {
			t.Errorf("viewer sees an entry of %v: %v", it["projectId"], it)
		}
	}
	if len(items) == 0 {
		t.Error("viewer sees no entry of p-hos")
	}
}

func TestProjects_AC6_DBStatusMatrix(t *testing.T) {
	h, _ := dbRig(t)
	serve(h, "POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"MATRIX","name":"Matrix"}`).want(t, http.StatusCreated, "")
	cases := []struct {
		name, method, path, token, body string
		status                          int
		code                            string
	}{
		{"401", "GET", "/v1/projects", "", "", 401, "unauthorized"},
		{"403", "POST", "/v1/projects", authtest.TokenT1QA, `{"key":"AB","name":"x"}`, 403, "forbidden"},
		{"404", "GET", "/v1/projects/p-other", authtest.TokenT1Admin, "", 404, "not_found"},
		{"409", "POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"MATRIX","name":"Again"}`, 409, "conflict"},
		{"422", "POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"demo","name":"x"}`, 422, "unprocessable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			serve(h, tc.method, tc.path, tc.token, tc.body).want(t, tc.status, tc.code)
		})
	}
}

func auditActions(t *testing.T, h http.Handler, token, projectID string) []string {
	t.Helper()
	return ids(serve(h, "GET", "/v1/audit?projectId="+projectID, token, "").items(t), "action")
}
