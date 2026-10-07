package projects_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/projects"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/projects"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/seed"
)

func TestProjects_AC1_CreateReturns201AndClonesPackConfigAndAudit(t *testing.T) {
	g := newRig(t)
	rec := g.do("POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"DEMO","name":"Demo"}`)
	got := rec.want(t, http.StatusCreated, "")
	id, _ := got["id"].(string)
	if id == "" || got["tenantId"] != "t1" || got["key"] != "DEMO" || got["archived"] != false {
		t.Fatalf("created project = %v", got)
	}
	if loc := rec.Header().Get("Location"); loc != "/v1/projects/"+id {
		t.Errorf("Location = %q", loc)
	}

	pins := g.store.Skills(id)
	var keys []string
	for _, p := range pins {
		keys = append(keys, p.SkillKey)
		if !p.Enabled || p.Origin != "bundled" {
			t.Errorf("pin %+v is not an enabled bundled skill", p)
		}
	}
	if !slices.Equal(keys, seed.DefaultBasePack) {
		t.Errorf("cloned skills = %v, want the base pack %v", keys, seed.DefaultBasePack)
	}
	if slices.Contains(keys, "twoway-voice-e2e") {
		t.Error("twoway-voice-e2e is never in the base pack")
	}

	revs := g.store.ConfigRevisions(id, "qa")
	if len(revs) != 1 || !strings.Contains(string(revs[0].Body), `"basePack"`) {
		t.Errorf("config revisions of kind qa = %+v, want exactly one with the defaults", revs)
	}
	if envs := g.store.Environments(id); len(envs) != 1 || envs[0].Name != "local-compose" {
		t.Errorf("environments = %+v, want local-compose", envs)
	}

	var created int
	for _, e := range g.store.AuditEntries() {
		if e.Action == "project.created" && e.ProjectID == id && e.TenantID == "t1" && e.Actor == "u-admin" {
			created++
		}
	}
	if created != 1 {
		t.Errorf("project.created audit rows = %d, want 1", created)
	}
	g.do("GET", "/v1/projects/"+id, authtest.TokenT1Admin, "").want(t, http.StatusOK, "")
}

func TestProjects_AC1_SettingsBasePackOverridesTheDefault(t *testing.T) {
	g := newRig(t)
	body := `{"key":"PACK","name":"Pack","settings":{"skills":{"basePack":["gotest-unit","manual","gotest-unit"]}}}`
	id, _ := g.do("POST", "/v1/projects", authtest.TokenT1Admin, body).want(t, http.StatusCreated, "")["id"].(string)
	var keys []string
	for _, p := range g.store.Skills(id) {
		keys = append(keys, p.SkillKey)
	}
	if !slices.Equal(keys, []string{"gotest-unit", "manual"}) {
		t.Errorf("cloned skills = %v, want the named pack without the duplicate", keys)
	}
}

func TestProjects_AC2_BodyTenantIsIgnored(t *testing.T) {
	g := newRig(t)
	rec := g.do("POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"DEMO2","name":"x","tenant_id":"t2","tenantId":"t2"}`)
	got := rec.want(t, http.StatusCreated, "")
	if got["tenantId"] != "t1" {
		t.Fatalf("response tenantId = %v, want t1", got["tenantId"])
	}
	id, _ := got["id"].(string)
	g.do("GET", "/v1/projects/"+id, authtest.TokenT2QA, "").want(t, http.StatusNotFound, "not_found")
	g.do("GET", "/v1/projects/"+id, authtest.TokenT1Admin, "").want(t, http.StatusOK, "")
}

func TestProjects_AC3_OtherTenantProjectIs404AndListIsFiltered(t *testing.T) {
	g := newRig(t)
	rec := g.do("GET", "/v1/projects/p-hos", authtest.TokenT2QA, "")
	body := rec.want(t, http.StatusNotFound, "not_found")
	if len(body) != 2 || strings.Contains(rec.Body.String(), "HumanifyOS") || strings.Contains(rec.Body.String(), "HOS") {
		t.Fatalf("404 body must be only code and message, without the name or key: %s", rec.Body.String())
	}
	if got := ids(g.do("GET", "/v1/projects", authtest.TokenT2QA, "").items(t), "id"); !slices.Equal(got, []string{"p-other"}) {
		t.Errorf("tok-t2-qa lists %v, want only p-other", got)
	}
	if got := ids(g.do("GET", "/v1/projects", authtest.TokenT1QA, "").items(t), "id"); !slices.Equal(got, []string{"p-hos"}) {
		t.Errorf("tok-t1-qa lists %v, want only p-hos", got)
	}
	if got := ids(g.do("GET", "/v1/projects", authtest.TokenT1Admin, "").items(t), "id"); !slices.Equal(got, []string{"p-hos", "p-loom"}) {
		t.Errorf("tenant admin lists %v, want every project of t1", got)
	}
}

func TestProjects_AC3_SameTenantNonMemberIs403(t *testing.T) {
	g := newRig(t)
	g.do("GET", "/v1/projects/p-loom", authtest.TokenT1QA, "").want(t, http.StatusForbidden, "forbidden")
}

func TestProjects_AC3_MembershipFromTheTableGrantsListAndRead(t *testing.T) {
	g := newRig(t)
	g.do("POST", "/v1/projects/p-loom/members", authtest.TokenT1Admin, `{"subject":"u-qa","role":"qa"}`).want(t, http.StatusCreated, "")
	if got := ids(g.do("GET", "/v1/projects", authtest.TokenT1QA, "").items(t), "id"); !slices.Equal(got, []string{"p-hos", "p-loom"}) {
		t.Errorf("a member lists %v, want p-hos and p-loom", got)
	}
	g.do("GET", "/v1/projects/p-loom", authtest.TokenT1QA, "").want(t, http.StatusOK, "")
}

func TestProjects_AC4_ArchiveRefusesNewRunsAndIsIdempotent(t *testing.T) {
	g := newRig(t)
	if err := g.svc.AssertActive(authedCtx(t, g, authtest.TokenT1Admin), "p-hos"); err != nil {
		t.Fatalf("active project: %v", err)
	}
	for i := 0; i < 2; i++ {
		got := g.do("POST", "/v1/projects/p-hos/archive", authtest.TokenT1Admin, "").want(t, http.StatusOK, "")
		if got["archived"] != true {
			t.Fatalf("archive #%d: %v", i+1, got)
		}
	}
	err := g.svc.AssertActive(authedCtx(t, g, authtest.TokenT1Admin), "p-hos")
	assertCode(t, err, http.StatusConflict, "archived")

	var n int
	for _, e := range g.store.AuditEntries() {
		if e.Action == "project.archived" && e.ProjectID == "p-hos" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("project.archived audit rows = %d, want 1 (archive is idempotent)", n)
	}
}

func TestProjects_AC4_LastProjectAdminCannotBeRemoved(t *testing.T) {
	g := newRig(t)
	post := func(subject, role string) {
		t.Helper()
		g.do("POST", "/v1/projects/p-hos/members", authtest.TokenT1Admin, `{"subject":"`+subject+`","role":"`+role+`"}`).want(t, http.StatusCreated, "")
	}
	post("u-boss", "project_admin")
	post("u-reader", "viewer")

	g.do("DELETE", "/v1/projects/p-hos/members/u-boss", authtest.TokenT1Admin, "").want(t, http.StatusConflict, "last_admin")
	if rec := g.do("DELETE", "/v1/projects/p-hos/members/u-reader", authtest.TokenT1Admin, ""); rec.Code != http.StatusNoContent {
		t.Errorf("removing a viewer = %d, want 204", rec.Code)
	}
	post("u-boss2", "project_admin")
	if rec := g.do("DELETE", "/v1/projects/p-hos/members/u-boss", authtest.TokenT1Admin, ""); rec.Code != http.StatusNoContent {
		t.Errorf("removing one of two project_admins = %d, want 204", rec.Code)
	}
	g.do("DELETE", "/v1/projects/p-hos/members/u-ghost", authtest.TokenT1Admin, "").want(t, http.StatusNotFound, "not_found")
}

func TestProjects_AC5_NonAdminCannotCreateProjectsOrTenants(t *testing.T) {
	g := newRig(t)
	g.do("POST", "/v1/projects", authtest.TokenT1QA, `{"key":"NOPE","name":"x"}`).want(t, http.StatusForbidden, "forbidden")
	g.do("POST", "/v1/tenants", authtest.TokenT1QA, `{"name":"x"}`).want(t, http.StatusForbidden, "forbidden")
	g.do("POST", "/v1/tenants", authtest.TokenT1Admin, `{"name":"x"}`).want(t, http.StatusForbidden, "forbidden")
	g.do("GET", "/v1/tenants", authtest.TokenT1Admin, "").want(t, http.StatusForbidden, "forbidden")
	if n := len(g.deny.Events()); n != 4 {
		t.Errorf("denials audited = %d, want 4", n)
	}
}

func TestProjects_AC5_AuditIsScopedToTheCallersProjects(t *testing.T) {
	g := newRig(t)
	g.do("POST", "/v1/projects/p-hos/members", authtest.TokenT1Admin, `{"subject":"u-a","role":"qa"}`).want(t, http.StatusCreated, "")
	g.do("POST", "/v1/projects/p-loom/members", authtest.TokenT1Admin, `{"subject":"u-b","role":"qa"}`).want(t, http.StatusCreated, "")
	g.do("POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"NEW","name":"New"}`).want(t, http.StatusCreated, "")

	viewer := g.do("GET", "/v1/audit", authtest.TokenT1Viewer, "").items(t)
	if len(viewer) != 1 || viewer[0]["projectId"] != "p-hos" || viewer[0]["action"] != "project.member.added" {
		t.Fatalf("viewer sees %v, want only the p-hos entry", viewer)
	}
	admin := g.do("GET", "/v1/audit", authtest.TokenT1Admin, "").items(t)
	if len(admin) != 3 {
		t.Errorf("tenant admin sees %d entries, want all 3 of the tenant", len(admin))
	}
	only := g.do("GET", "/v1/audit?projectId=p-loom", authtest.TokenT1Admin, "").items(t)
	if got := ids(only, "projectId"); !slices.Equal(got, []string{"p-loom"}) {
		t.Errorf("projectId filter returned %v", got)
	}
	if got := g.do("GET", "/v1/audit?projectId=p-loom", authtest.TokenT1Viewer, "").items(t); len(got) != 0 {
		t.Errorf("viewer filtering on a foreign project got %v, want nothing", got)
	}
	if got := g.do("GET", "/v1/audit?action=project.created", authtest.TokenT1Admin, "").items(t); len(got) != 1 {
		t.Errorf("action filter returned %d entries, want 1", len(got))
	}
	if got := g.do("GET", "/v1/audit?actor=u-nobody", authtest.TokenT1Admin, "").items(t); len(got) != 0 {
		t.Errorf("actor filter returned %v", got)
	}
}

func TestProjects_AC5_AuditRejectsABadTimestampAndFiltersByTime(t *testing.T) {
	g := newRig(t)
	g.do("GET", "/v1/audit?from=yesterday", authtest.TokenT1Admin, "").want(t, http.StatusBadRequest, "bad_request")
	g.do("POST", "/v1/projects/p-hos/members", authtest.TokenT1Admin, `{"subject":"u-a","role":"qa"}`).want(t, http.StatusCreated, "")
	if got := g.do("GET", "/v1/audit?from=2999-01-01T00:00:00Z", authtest.TokenT1Admin, "").items(t); len(got) != 0 {
		t.Errorf("from in the future returned %v", got)
	}
	if got := g.do("GET", "/v1/audit?to=2999-01-01T00:00:00Z", authtest.TokenT1Admin, "").items(t); len(got) != 1 {
		t.Errorf("to in the future returned %d entries, want 1", len(got))
	}
}

func TestProjects_AC6_StatusMatrix(t *testing.T) {
	g := newRig(t)
	g.do("POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"MATRIX","name":"Matrix"}`).want(t, http.StatusCreated, "")

	cases := []struct {
		name          string
		method, path  string
		token, body   string
		status        int
		code          string
		extraHeaders  []string
		wantInHeaders string
	}{
		{name: "401 without a token", method: "GET", path: "/v1/projects", status: 401, code: "unauthorized"},
		{name: "401 expired token", method: "GET", path: "/v1/projects", token: authtest.TokenExpired, status: 401, code: "unauthorized"},
		{name: "403 qa creates", method: "POST", path: "/v1/projects", token: authtest.TokenT1QA, body: `{"key":"AB","name":"x"}`, status: 403, code: "forbidden"},
		{name: "404 unknown project", method: "GET", path: "/v1/projects/p-none", token: authtest.TokenT1Admin, status: 404, code: "not_found"},
		{name: "404 other tenant", method: "GET", path: "/v1/projects/p-other", token: authtest.TokenT1Admin, status: 404, code: "not_found"},
		{name: "409 duplicate key", method: "POST", path: "/v1/projects", token: authtest.TokenT1Admin, body: `{"key":"MATRIX","name":"Again"}`, status: 409, code: "conflict"},
		{name: "422 lower case key", method: "POST", path: "/v1/projects", token: authtest.TokenT1Admin, body: `{"key":"demo","name":"x"}`, status: 422, code: "unprocessable"},
		{name: "422 one letter key", method: "POST", path: "/v1/projects", token: authtest.TokenT1Admin, body: `{"key":"D","name":"x"}`, status: 422, code: "unprocessable"},
		{name: "422 eleven character key", method: "POST", path: "/v1/projects", token: authtest.TokenT1Admin, body: `{"key":"ABCDEFGHIJK","name":"x"}`, status: 422, code: "unprocessable"},
		{name: "422 key starting with a digit", method: "POST", path: "/v1/projects", token: authtest.TokenT1Admin, body: `{"key":"1AB","name":"x"}`, status: 422, code: "unprocessable"},
		{name: "422 missing name", method: "POST", path: "/v1/projects", token: authtest.TokenT1Admin, body: `{"key":"NONAME"}`, status: 422, code: "unprocessable"},
		{name: "422 invalid settings", method: "POST", path: "/v1/projects", token: authtest.TokenT1Admin, body: `{"key":"BADSET","name":"x","settings":{"budget":{"perRunUsd":-1}}}`, status: 422, code: "unprocessable"},
		{name: "400 unknown field", method: "POST", path: "/v1/projects", token: authtest.TokenT1Admin, body: `{"key":"EXTRA","name":"x","surprise":1}`, status: 400, code: "bad_request"},
		{name: "400 malformed body", method: "POST", path: "/v1/projects", token: authtest.TokenT1Admin, body: `{`, status: 400, code: "bad_request"},
		{name: "422 bad member role", method: "POST", path: "/v1/projects/p-hos/members", token: authtest.TokenT1Admin, body: `{"subject":"u-x","role":"tenant_admin"}`, status: 422, code: "unprocessable"},
		{name: "422 empty update", method: "PUT", path: "/v1/projects/p-hos", token: authtest.TokenT1Admin, body: `{}`, status: 422, code: "unprocessable"},
		{name: "403 qa updates", method: "PUT", path: "/v1/projects/p-hos", token: authtest.TokenT1QA, body: `{"name":"x"}`, status: 403, code: "forbidden"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g.do(tc.method, tc.path, tc.token, tc.body).want(t, tc.status, tc.code)
		})
	}
}

func TestProjects_AC6_UpdateWritesSettingsRevisionAndAudit(t *testing.T) {
	g := newRig(t)
	body := `{"name":"Renamed","settings":{"budget":{"perRunUsd":10},"pipeline":{"planApproval":true}}}`
	got := g.do("PUT", "/v1/projects/p-hos", tokT1ProjectAdm, body).want(t, http.StatusOK, "")
	if got["name"] != "Renamed" || got["key"] != "HOS" {
		t.Fatalf("updated project = %v", got)
	}
	revs := g.store.ConfigRevisions("p-hos", "qa")
	if len(revs) != 1 || !strings.Contains(string(revs[0].Body), `"perRunUsd":10`) || revs[0].Actor != "u-padmin" {
		t.Errorf("config revisions = %+v", revs)
	}
	g.do("PUT", "/v1/projects/p-hos", tokT1ProjectAdm, `{"name":"Only name"}`).want(t, http.StatusOK, "")
	if n := len(g.store.ConfigRevisions("p-hos", "qa")); n != 1 {
		t.Errorf("a rename wrote a config revision: %d revisions", n)
	}
	g.do("PUT", "/v1/projects/p-hos", tokT1ProjectAdm, `{"settings":{"budget":{"perRunUsd":-1}}}`).want(t, http.StatusUnprocessableEntity, "")
	if rec := g.do("GET", "/v1/projects/p-hos", authtest.TokenT1Admin, ""); rec.json(t)["name"] != "Only name" {
		t.Errorf("project after update = %s", rec.Body.String())
	}
}

func TestProjects_AC6_IdempotencyKeyReplaysTheCreate(t *testing.T) {
	g := newRig(t)
	first := g.do("POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"IDEM","name":"Idem"}`, "Idempotency-Key", "k-1")
	id, _ := first.want(t, http.StatusCreated, "")["id"].(string)
	again := g.do("POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"IDEM","name":"Idem"}`, "Idempotency-Key", "k-1")
	if got := again.want(t, http.StatusCreated, ""); got["id"] != id || again.Header().Get("Idempotent-Replayed") != "true" {
		t.Errorf("replay = %v headers %v, want the same project marked replayed", got, again.Header())
	}
	g.do("POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"IDEM","name":"Idem"}`, "Idempotency-Key", "k-2").want(t, http.StatusConflict, "conflict")
	g.do("POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"IDEM","name":"Idem"}`).want(t, http.StatusConflict, "conflict")
	g.do("POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"IDEM","name":"Other name"}`, "Idempotency-Key", "k-1").want(t, http.StatusConflict, "conflict")
	if n := len(g.store.Skills(id)); n != len(seed.DefaultBasePack) {
		t.Errorf("replays cloned the pack again: %d rows", n)
	}
}

func TestProjects_AC6_ProjectsListPaginates(t *testing.T) {
	g := newRig(t)
	for _, k := range []string{"AA", "BB", "CC"} {
		g.do("POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"`+k+`","name":"`+k+`"}`).want(t, http.StatusCreated, "")
	}
	var seen []string
	cursor := ""
	for page := 0; page < 10; page++ {
		rec := g.do("GET", "/v1/projects?limit=2&cursor="+cursor, authtest.TokenT1Admin, "")
		items := rec.items(t)
		if len(items) > 2 {
			t.Fatalf("page of %d items with limit 2", len(items))
		}
		seen = append(seen, ids(items, "key")...)
		next, _ := rec.json(t)["nextCursor"].(string)
		if next == "" {
			break
		}
		cursor = next
	}
	slices.Sort(seen)
	if want := []string{"AA", "BB", "CC", "HOS", "LOOM"}; !slices.Equal(seen, want) {
		t.Errorf("paged keys = %v, want %v", seen, want)
	}
}

func TestProjects_AC6_TenantsCreateAndList(t *testing.T) {
	g := newRig(t)
	rec := g.do("POST", "/v1/tenants", tokPlatform, `{"id":"t3","name":"Third"}`)
	if got := rec.want(t, http.StatusCreated, ""); got["id"] != "t3" || got["name"] != "Third" {
		t.Fatalf("created tenant = %v", got)
	}
	g.do("POST", "/v1/tenants", tokPlatform, `{"id":"t3","name":"Again"}`).want(t, http.StatusConflict, "conflict")
	g.do("POST", "/v1/tenants", tokPlatform, `{"id":"Bad Id","name":"x"}`).want(t, http.StatusUnprocessableEntity, "unprocessable")
	g.do("POST", "/v1/tenants", tokPlatform, `{"name":""}`).want(t, http.StatusUnprocessableEntity, "unprocessable")
	gen := g.do("POST", "/v1/tenants", tokPlatform, `{"name":"Generated"}`).want(t, http.StatusCreated, "")
	if id, _ := gen["id"].(string); !strings.HasPrefix(id, "t-") {
		t.Errorf("generated tenant id = %q", id)
	}
	if items := g.do("GET", "/v1/tenants", tokPlatform, "").items(t); len(items) != 1 || items[0]["id"] != "t1" {
		t.Errorf("platform_admin of t1 lists %v: row level security shows the caller's own tenant", items)
	}
	var n int
	for _, e := range g.store.AuditEntries() {
		if e.Action == "tenant.created" && e.TenantID == "t1" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("tenant.created audit rows = %d, want 2", n)
	}
}

func TestProjects_AC6_AuditPayloadIsRedacted(t *testing.T) {
	g := newRig(t)
	g.do("POST", "/v1/projects", authtest.TokenT1Admin, `{"key":"SEC","name":"Bearer abcdefghijklmnopqrstuvwxyz0123456789"}`).want(t, http.StatusCreated, "")
	for _, e := range g.store.AuditEntries() {
		if strings.Contains(strings.Join(stringsOf(e.Payload), " "), "abcdefghijklmnopqrstuvwxyz0123456789") {
			t.Errorf("audit payload %v carries a bearer token", e.Payload)
		}
	}
}

func TestProjects_EveryRegisteredRouteHasARule(t *testing.T) {
	r := chi.NewRouter()
	projects.Mount(r, projects.Config{Service: lib.NewService(lib.NewMemoryStore())})
	var seen int
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		seen++
		if _, ok := auth.Routes.Lookup(method, route); !ok {
			t.Errorf("%s %s has no rule in pkg/lib/auth/routes.go", method, route)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen != 11 {
		t.Errorf("mounted %d routes, want 11", seen)
	}
}

func TestProjects_NoClaimsIs401(t *testing.T) {
	r := chi.NewRouter()
	projects.Mount(r, projects.Config{Service: lib.NewService(lib.NewMemoryStore())})
	serve(r, "GET", "/v1/projects", "", "").want(t, http.StatusUnauthorized, "unauthorized")
}

func stringsOf(m map[string]any) []string {
	var out []string
	for _, v := range m {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
