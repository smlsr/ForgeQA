package auth_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
)

func TestAuth_AC1_BearerPutsClaimsOnTheContext(t *testing.T) {
	g := newRig(t)
	rec := g.do("GET", "/v1/ping", "", bearer(authtest.TokenT1QA))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Claims  common.Claims `json:"claims"`
		Project string        `json:"project"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Claims.TenantID != "t1" {
		t.Errorf("TenantID = %q, want t1", got.Claims.TenantID)
	}
	if !reflect.DeepEqual(got.Claims.Roles, []common.Role{common.RoleQa}) {
		t.Errorf("Roles = %v, want [qa]", got.Claims.Roles)
	}
	if !reflect.DeepEqual(got.Claims.ProjectIDs, []string{authtest.ProjectHOS}) {
		t.Errorf("ProjectIDs = %v, want [p-hos]", got.Claims.ProjectIDs)
	}
	if got.Project != "" {
		t.Errorf("project = %q on a route without a project", got.Project)
	}
}

func TestAuth_AC2_MissingMalformedAndExpiredTokensAre401(t *testing.T) {
	cases := []struct {
		name string
		opts []reqOpt
	}{
		{"no header", nil},
		{"bare Bearer", []reqOpt{header("Authorization", "Bearer")}},
		{"wrong scheme", []reqOpt{header("Authorization", "Basic dXNlcjpwYXNz")}},
		{"extra part", []reqOpt{header("Authorization", "Bearer tok-t1-qa extra")}},
		{"unknown token", []reqOpt{bearer("tok-nobody")}},
		{"expired token", []reqOpt{bearer(authtest.TokenExpired)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newRig(t)
			for _, route := range []struct{ method, target string }{
				{"GET", "/v1/ping"}, {"GET", "/v1/projects/p-hos/runs"}, {"POST", "/v1/runs"}, {"POST", "/v1/projects"},
			} {
				rec := g.do(route.method, route.target, "{}", tc.opts...)
				wantError(t, rec, http.StatusUnauthorized, "unauthorized")
				if rec.Header().Get("WWW-Authenticate") != "Bearer" {
					t.Errorf("%s %s: WWW-Authenticate = %q", route.method, route.target, rec.Header().Get("WWW-Authenticate"))
				}
			}
		})
	}
}

func TestAuth_AC2_ReasonsAreDistinctAndHealthzStaysOpen(t *testing.T) {
	g := newRig(t)
	reasons := map[string]string{
		"":                                "missing bearer token",
		"Bearer":                          "malformed authorization header",
		"Bearer " + authtest.TokenExpired: "token expired",
		"Bearer tok-nobody":               "invalid token",
	}
	for header, want := range reasons {
		var opts []reqOpt
		if header != "" {
			opts = append(opts, func(r *http.Request) { r.Header.Set("Authorization", header) })
		}
		rec := g.do("GET", "/v1/ping", "", opts...)
		if msg := wantError(t, rec, http.StatusUnauthorized, "unauthorized"); msg != want {
			t.Errorf("header %q: message = %q, want %q", header, msg, want)
		}
	}
	if rec := g.do("GET", "/healthz", ""); rec.Code != http.StatusOK {
		t.Fatalf("/healthz = %d, want 200", rec.Code)
	}
}

func TestAuth_AC2_TokenWithoutTenantIs401(t *testing.T) {
	u, err := auth.NewStubUnpackerFromJSON([]byte(`{"tokens":[{"token":"tok-no-tenant","tenantId":"","roles":["qa"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.UnpackToken("tok-no-tenant"); err != auth.ErrNoTenant {
		t.Fatalf("stub error = %v, want ErrNoTenant", err)
	}
	// A module that forgets the tenant is caught by the middleware itself.
	auth.RegisterModule(func(string) (common.Claims, error) { return common.Claims{Subject: "x"}, nil })
	t.Cleanup(func() { auth.RegisterModule(nil) })
	mod, err := auth.NewModuleUnpacker()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mod.UnpackToken("anything"); err != auth.ErrNoTenant {
		t.Fatalf("module error = %v, want ErrNoTenant", err)
	}
}

func TestAuth_AC3_ProjectOutsideTheTokenIs403AndOtherTenantIs404(t *testing.T) {
	g := newRig(t)

	rec := g.do("GET", "/v1/ping", "", bearer(authtest.TokenT1Loom), header("X-Forge-Project", authtest.ProjectHOS))
	// /v1/ping carries no Project rule, but a header still names a project.
	wantError(t, rec, http.StatusForbidden, "forbidden")

	rec = g.do("GET", "/v1/projects/p-hos/runs", "", bearer(authtest.TokenT1Loom))
	wantError(t, rec, http.StatusForbidden, "forbidden")

	rec = g.do("POST", "/v1/runs", "{}", bearer(authtest.TokenT1Loom), header("X-Forge-Project", authtest.ProjectHOS))
	wantError(t, rec, http.StatusForbidden, "forbidden")

	rec = g.do("GET", "/v1/ping", "", bearer(authtest.TokenT2QA), header("X-Forge-Project", authtest.ProjectHOS))
	wantError(t, rec, http.StatusNotFound, "not_found")
	for _, leak := range []string{"HumanifyOS", "HOS", "Acme", "p-hos", "t1"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("404 body %q leaks %q", rec.Body.String(), leak)
		}
	}
	// The same 404 for a project that does not exist: the two cases cannot be told apart.
	missing := g.do("GET", "/v1/ping", "", bearer(authtest.TokenT2QA), header("X-Forge-Project", "p-does-not-exist"))
	if missing.Code != rec.Code || missing.Body.String() != rec.Body.String() {
		t.Errorf("unknown project answers %d %s, foreign project %d %s", missing.Code, missing.Body.String(), rec.Code, rec.Body.String())
	}
}

func TestAuth_AC3_GrantedProjectReachesTheHandler(t *testing.T) {
	g := newRig(t)
	for _, tc := range []struct {
		name   string
		token  string
		target string
		opts   []reqOpt
	}{
		{"token lists the project (header)", authtest.TokenT1QA, "/v1/ping", []reqOpt{header("X-Forge-Project", "p-hos")}},
		{"token lists the project (path)", authtest.TokenT1QA, "/v1/projects/p-hos/runs", nil},
		{"tenant admin, any project of the tenant", authtest.TokenT1Admin, "/v1/projects/p-loom/runs", nil},
		{"path and header agree", authtest.TokenT1QA, "/v1/projects/p-hos/runs", []reqOpt{header("X-Forge-Project", "p-hos")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := g.do("GET", tc.target, "", append([]reqOpt{bearer(tc.token)}, tc.opts...)...)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestAuth_ProjectEdgeCases(t *testing.T) {
	t.Run("path and header disagree is 400", func(t *testing.T) {
		g := newRig(t)
		rec := g.do("GET", "/v1/projects/p-hos/runs", "", bearer(authtest.TokenT1Admin), header("X-Forge-Project", "p-loom"))
		wantError(t, rec, http.StatusBadRequest, "bad_request")
	})
	t.Run("project route without a project is 400", func(t *testing.T) {
		g := newRig(t)
		rec := g.do("POST", "/v1/runs", "{}", bearer(authtest.TokenT1QA))
		wantError(t, rec, http.StatusBadRequest, "bad_request")
	})
	t.Run("tenant admin cannot cross tenants", func(t *testing.T) {
		g := newRig(t)
		rec := g.do("GET", "/v1/projects/p-other/runs", "", bearer(authtest.TokenT1Admin))
		wantError(t, rec, http.StatusNotFound, "not_found")
	})
	t.Run("project of another sub-tenant is 404, of the same or none is 200", func(t *testing.T) {
		dir := auth.NewMemoryDirectory(
			auth.ProjectInfo{ID: "p-sub-y", TenantID: "t1", SubtenantID: "sub-y"},
			auth.ProjectInfo{ID: "p-sub-x", TenantID: "t1", SubtenantID: "sub-x"},
			auth.ProjectInfo{ID: "p-whole", TenantID: "t1"},
		)
		tokens, err := auth.NewStubUnpackerFromJSON([]byte(`{"tokens":[{"token":"tok-sub-x","tenantId":"t1","subTenantId":"sub-x","subject":"u","roles":["tenant_admin"]}]}`))
		if err != nil {
			t.Fatal(err)
		}
		g := newRig(t, func(c *rigConfig) { c.dir = dir; c.unpacker = tokens })
		wantError(t, g.do("GET", "/v1/projects/p-sub-y/runs", "", bearer("tok-sub-x")), http.StatusNotFound, "not_found")
		for _, id := range []string{"p-sub-x", "p-whole"} {
			if rec := g.do("GET", "/v1/projects/"+id+"/runs", "", bearer("tok-sub-x")); rec.Code != http.StatusOK {
				t.Errorf("%s: status %d, want 200", id, rec.Code)
			}
		}
	})
	t.Run("membership row grants a project the token does not list", func(t *testing.T) {
		dir := authtest.Directory(t)
		g := newRig(t, func(c *rigConfig) { c.dir = dir })
		wantError(t, g.do("GET", "/v1/projects/p-loom/runs", "", bearer(authtest.TokenT1QA)), http.StatusForbidden, "forbidden")
		dir.AddMember("p-loom", "u-qa")
		if rec := g.do("GET", "/v1/projects/p-loom/runs", "", bearer(authtest.TokenT1QA)); rec.Code != http.StatusOK {
			t.Fatalf("member got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestAuth_AC6_RoleOutsideTheAllowListIs403AndAudited(t *testing.T) {
	g := newRig(t)
	rec := g.do("POST", "/v1/runs", `{"name":"x"}`, bearer(authtest.TokenT1Viewer), header("X-Forge-Project", authtest.ProjectHOS))
	wantError(t, rec, http.StatusForbidden, "forbidden")
	if g.creates.Load() != 0 {
		t.Fatal("the handler ran for a role that is not allowed")
	}
	events := g.audit.Events()
	if len(events) != 1 {
		t.Fatalf("audit has %d events, want 1: %+v", len(events), events)
	}
	ev := events[0]
	if ev.Action != auth.ActionDenied || ev.TenantID != "t1" || ev.Actor != "u-view" || ev.ProjectID != authtest.ProjectHOS {
		t.Errorf("audit event = %+v", ev)
	}
	if ev.Payload["action"] != "POST /v1/runs" || ev.Payload["reason"] != "role_not_allowed" {
		t.Errorf("audit payload = %v", ev.Payload)
	}
	if !reflect.DeepEqual(ev.Payload["roles"], []string{"viewer"}) || !reflect.DeepEqual(ev.Payload["required"], []string{"qa", "approver"}) {
		t.Errorf("audit roles = %v required = %v", ev.Payload["roles"], ev.Payload["required"])
	}
	for _, role := range []string{authtest.TokenT1QA, authtest.TokenT1Approver} {
		if rec := g.do("POST", "/v1/runs", "{}", bearer(role), header("X-Forge-Project", authtest.ProjectHOS)); rec.Code != http.StatusCreated {
			t.Errorf("%s: status %d, want 201", role, rec.Code)
		}
	}
}

func TestAuth_AC6_RouteWithoutARuleFailsClosed(t *testing.T) {
	g := newRig(t)
	rec := g.do("GET", "/v1/unlisted", "", bearer(authtest.TokenT1Admin))
	wantError(t, rec, http.StatusForbidden, "forbidden")
	events := g.audit.Events()
	if len(events) != 1 || events[0].Payload["reason"] != "route_without_rule" {
		t.Fatalf("audit = %+v", events)
	}
}

func TestAuth_DenialsLogAuthDeniedWithoutTheToken(t *testing.T) {
	g := newRig(t)
	g.do("POST", "/v1/runs", "{}", bearer(authtest.TokenT1Viewer), header("X-Forge-Project", authtest.ProjectHOS))
	g.do("GET", "/v1/ping", "", bearer("tok-secret-looking-value"))
	out := g.logs.String()
	if strings.Contains(out, authtest.TokenT1Viewer) || strings.Contains(out, "tok-secret-looking-value") {
		t.Fatalf("a token reached the log:\n%s", out)
	}
	var denials []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if m["message"] == "auth.denied" {
			denials = append(denials, m)
		}
	}
	if len(denials) != 2 {
		t.Fatalf("%d auth.denied lines, want 2:\n%s", len(denials), out)
	}
	for _, m := range denials {
		for _, k := range []string{"service", "module", "req_id", "reason", "route", "subject"} {
			if _, ok := m[k]; !ok {
				t.Errorf("auth.denied line lacks %q: %v", k, m)
			}
		}
		if m["level"] != "warn" {
			t.Errorf("level = %v, want warn", m["level"])
		}
	}
	if denials[0]["reason"] != "role_not_allowed" || denials[0]["subject"] != "u-view" || denials[1]["reason"] != "malformed_token" {
		t.Errorf("denials = %v", denials)
	}
}
