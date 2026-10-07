package secrets_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/secrets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/vault"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	tokenProjectAdmin = "tok-t1-project-admin"
	tokenOtherAdmin   = "tok-t2-project-admin"
)

// tokens extends the fixture tokens with project_admin callers, which the
// fixture file does not have.
type tokens struct{ base auth.Unpacker }

func (u tokens) UnpackToken(tok string) (common.Claims, error) {
	switch tok {
	case tokenProjectAdmin:
		return common.Claims{TenantID: "t1", Subject: "u-padmin", Roles: []common.Role{common.RoleProjectAdmin}, ProjectIDs: []string{authtest.ProjectHOS}, Exp: time.Now().Add(time.Hour).Unix()}, nil
	case tokenOtherAdmin:
		return common.Claims{TenantID: "t2", Subject: "u-t2-padmin", Roles: []common.Role{common.RoleProjectAdmin}, ProjectIDs: []string{authtest.ProjectOther}, Exp: time.Now().Add(time.Hour).Unix()}, nil
	}
	return u.base.UnpackToken(tok)
}

type rig struct {
	h      http.Handler
	vault  *vault.Vault
	store  *vault.MemoryStore
	audit  *auth.MemoryAuditor
	logs   *bytes.Buffer
	denied *auth.MemoryAuditor
	ctx    context.Context
}

func newRig(t *testing.T) *rig {
	t.Helper()
	redact.ResetSecrets()
	t.Cleanup(redact.ResetSecrets)
	key, err := vault.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := vault.ParseKey(key)
	if err != nil {
		t.Fatal(err)
	}
	g := &rig{store: vault.NewMemoryStore(nil), audit: &auth.MemoryAuditor{}, denied: &auth.MemoryAuditor{}, logs: &bytes.Buffer{}}
	g.vault, err = vault.New(vault.Config{Store: g.store, Key: raw, Logger: zerolog.New(g.logs).Level(zerolog.DebugLevel)})
	if err != nil {
		t.Fatal(err)
	}
	g.ctx = vault.WithProject(context.Background(), authtest.ProjectHOS)
	r := chi.NewRouter()
	r.Group(func(v chi.Router) {
		v.Use(auth.Bearer(tokens{authtest.Unpacker(t)}))
		v.Use(auth.Project(authtest.Directory(t), auth.Routes, g.denied))
		v.Use(auth.Require(auth.Routes, g.denied))
		secrets.Mount(v, secrets.Config{Service: g.vault, Project: auth.ProjectFrom, Claims: auth.ClaimsFrom, Auditor: g.audit, Logger: zerolog.New(g.logs)})
	})
	g.h = r
	return g
}

func (g *rig) do(method, target, body, token, project string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if project != "" {
		req.Header.Set(auth.HeaderProject, project)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	g.h.ServeHTTP(rec, req)
	return rec
}

func (g *rig) admin(method, target, body string) *httptest.ResponseRecorder {
	return g.do(method, target, body, tokenProjectAdmin, authtest.ProjectHOS)
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, want int) T {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, want, rec.Body)
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return v
}

type errBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func TestSecrets_AC1_PostStoresAnEncryptedValueAndNeverEchoesIt(t *testing.T) {
	g := newRig(t)
	rec := g.admin(http.MethodPost, "/v1/secrets", `{"name":"jira","value":"s3cr3t"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST = %d %s, want 201", rec.Code, rec.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != 2 || body["name"] != "jira" || body["createdAt"] == nil || body["createdAt"] == "" {
		t.Fatalf("body = %v, want exactly {name, createdAt}", body)
	}
	if strings.Contains(rec.Body.String(), "s3cr3t") || strings.Contains(rec.Body.String(), "value") {
		t.Fatalf("response echoes the value: %s", rec.Body)
	}
	row, ok := g.store.Row(authtest.ProjectHOS, "jira")
	if !ok || bytes.Contains(row.Ciphertext, []byte("s3cr3t")) {
		t.Fatalf("stored row = %+v", row)
	}
	if got, err := g.vault.Resolve(g.ctx, "store:jira"); err != nil || got != "s3cr3t" {
		t.Fatalf("Resolve(store:jira) = %q, %v", got, err)
	}
}

func TestSecrets_AC1_OnlyProjectAdminAndAboveMayCall(t *testing.T) {
	g := newRig(t)
	for _, tc := range []struct {
		name, token string
		want        int
	}{
		{"no token", "", http.StatusUnauthorized},
		{"viewer", authtest.TokenT1Viewer, http.StatusForbidden},
		{"qa", authtest.TokenT1QA, http.StatusForbidden},
		{"approver", authtest.TokenT1Approver, http.StatusForbidden},
		{"tenant_admin", authtest.TokenT1Admin, http.StatusCreated},
		{"project_admin", tokenProjectAdmin, http.StatusCreated},
	} {
		rec := g.do(http.MethodPost, "/v1/secrets", `{"name":"k-`+strings.ReplaceAll(tc.name, " ", "-")+`","value":"role-test-value"}`, tc.token, authtest.ProjectHOS)
		if rec.Code != tc.want {
			t.Errorf("%s: POST = %d, want %d", tc.name, rec.Code, tc.want)
		}
		if got := g.do(http.MethodGet, "/v1/secrets", "", tc.token, authtest.ProjectHOS).Code; (tc.want == http.StatusCreated) != (got == http.StatusOK) {
			t.Errorf("%s: GET = %d, POST was %d", tc.name, got, tc.want)
		}
		if got := g.do(http.MethodDelete, "/v1/secrets/nope", "", tc.token, authtest.ProjectHOS).Code; (tc.want == http.StatusCreated) != (got == http.StatusNotFound) {
			t.Errorf("%s: DELETE = %d, POST was %d", tc.name, got, tc.want)
		}
	}
}

func TestSecrets_AC1_ProjectComesFromTheVerifiedHeaderOnly(t *testing.T) {
	g := newRig(t)
	if rec := g.do(http.MethodPost, "/v1/secrets", `{"name":"jira","value":"header-scoped","projectId":"p-loom","tenant_id":"t2"}`, tokenProjectAdmin, authtest.ProjectHOS); rec.Code != http.StatusCreated {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	if _, ok := g.store.Row(authtest.ProjectHOS, "jira"); !ok {
		t.Fatal("secret not stored in the header's project")
	}
	if _, ok := g.store.Row("p-loom", "jira"); ok {
		t.Fatal("a body projectId moved the secret to another project")
	}
	if rec := g.do(http.MethodGet, "/v1/secrets", "", tokenProjectAdmin, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("GET without a project = %d, want 400", rec.Code)
	}
	if rec := g.do(http.MethodGet, "/v1/secrets", "", tokenOtherAdmin, authtest.ProjectHOS); rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
		t.Fatalf("another tenant's admin on p-hos = %d, want 403 or 404", rec.Code)
	}
	list := decode[struct {
		Items []vault.Entry `json:"items"`
	}](t, g.do(http.MethodGet, "/v1/secrets", "", tokenOtherAdmin, authtest.ProjectOther), http.StatusOK)
	if len(list.Items) != 0 {
		t.Fatalf("tenant two lists %v", list.Items)
	}
}

func TestSecrets_AC1_BadRequestsAreRejectedWithoutTheValue(t *testing.T) {
	g := newRig(t)
	const value = "rejected-value-should-not-appear"
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"name with a space", `{"name":"bad name","value":"` + value + `"}`, http.StatusUnprocessableEntity},
		{"empty value", `{"name":"jira","value":""}`, http.StatusUnprocessableEntity},
		{"missing name", `{"value":"` + value + `"}`, http.StatusUnprocessableEntity},
		{"unknown field", `{"name":"jira","value":"` + value + `","extra":1}`, http.StatusBadRequest},
		{"not json", `{"name":"jira","value":"` + value, http.StatusBadRequest},
		{"no body", ``, http.StatusBadRequest},
	} {
		rec := g.admin(http.MethodPost, "/v1/secrets", tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s: POST = %d %s, want %d", tc.name, rec.Code, rec.Body, tc.want)
		}
		if strings.Contains(rec.Body.String(), value) {
			t.Errorf("%s: error body repeats the value: %s", tc.name, rec.Body)
		}
	}
	if items, _ := g.vault.List(g.ctx, authtest.ProjectHOS); len(items) != 0 {
		t.Fatalf("rejected requests stored %v", items)
	}
}

func TestSecrets_AC1_PostingTheSameNameOverwrites(t *testing.T) {
	g := newRig(t)
	for _, v := range []string{"first-written-value", "second-written-value"} {
		if rec := g.admin(http.MethodPost, "/v1/secrets", `{"name":"jira","value":"`+v+`"}`); rec.Code != http.StatusCreated {
			t.Fatalf("POST = %d %s", rec.Code, rec.Body)
		}
	}
	if got, _ := g.vault.Resolve(g.ctx, "store:jira"); got != "second-written-value" {
		t.Fatalf("Resolve = %q, want the second value", got)
	}
	list := decode[struct {
		Items []vault.Entry `json:"items"`
	}](t, g.admin(http.MethodGet, "/v1/secrets", ""), http.StatusOK)
	if len(list.Items) != 1 {
		t.Fatalf("list = %v, want one entry", list.Items)
	}
}

func TestSecrets_AC2_NoResponseOrLogHoldsTheValue(t *testing.T) {
	const value = "leak-canary-http-value-42"
	g := newRig(t)
	var out strings.Builder
	capture := func(rec *httptest.ResponseRecorder) { out.WriteString(rec.Body.String()); out.WriteString("\n") }

	capture(g.admin(http.MethodPost, "/v1/secrets", `{"name":"jira","value":"`+value+`"}`))
	capture(g.admin(http.MethodPost, "/v1/secrets", `{"name":"bad name","value":"`+value+`"}`))
	capture(g.admin(http.MethodPost, "/v1/secrets", `{"name":"jira","value":"`+value+`","oops":true}`))
	capture(g.admin(http.MethodGet, "/v1/secrets", ""))
	capture(g.admin(http.MethodDelete, "/v1/secrets/missing", ""))
	capture(g.do(http.MethodGet, "/v1/secrets", "", authtest.TokenT1Viewer, authtest.ProjectHOS))
	if _, err := g.vault.Resolve(g.ctx, "store:jira"); err != nil {
		t.Fatal(err)
	}
	out.WriteString(g.logs.String())
	for _, ev := range append(g.audit.Events(), g.denied.Events()...) {
		b, _ := json.Marshal(ev)
		out.Write(b)
	}
	if !strings.Contains(out.String(), "jira") || g.logs.Len() == 0 {
		t.Fatal("nothing was captured; the leak check would pass vacuously")
	}
	redact.Test_NoLeak(t, out.String(), value)
}

func TestSecrets_AC2_ListShowsNamesAndTimesOnly(t *testing.T) {
	g := newRig(t)
	for _, n := range []string{"zeta", "alpha"} {
		g.admin(http.MethodPost, "/v1/secrets", `{"name":"`+n+`","value":"listed-`+n+`-value"}`)
	}
	rec := g.admin(http.MethodGet, "/v1/secrets", "")
	raw := decode[struct {
		Items []map[string]any `json:"items"`
	}](t, rec, http.StatusOK)
	if len(raw.Items) != 2 || raw.Items[0]["name"] != "alpha" || raw.Items[1]["name"] != "zeta" {
		t.Fatalf("items = %v", raw.Items)
	}
	for _, it := range raw.Items {
		if len(it) != 2 || it["createdAt"] == nil {
			t.Fatalf("item %v must hold name and createdAt only", it)
		}
	}
	empty := newRig(t).admin(http.MethodGet, "/v1/secrets", "")
	if strings.TrimSpace(empty.Body.String()) != `{"items":[]}` {
		t.Fatalf("empty list = %s, want {\"items\":[]}", empty.Body)
	}
}

func TestSecrets_AC3_DeleteIs409WhileAConnectorUsesTheSecret(t *testing.T) {
	g := newRig(t)
	g.admin(http.MethodPost, "/v1/secrets", `{"name":"jira","value":"connector-bound-value"}`)
	g.store.AddReferrer(authtest.ProjectHOS, "jira", vault.Referrer{Kind: "connector", Name: "jira-prod"})

	rec := g.admin(http.MethodDelete, "/v1/secrets/jira", "")
	e := decode[errBody](t, rec, http.StatusConflict)
	if e.Code != "conflict" || !strings.Contains(e.Message, "connector jira-prod") {
		t.Fatalf("409 body = %+v, want a conflict naming the connector", e)
	}
	if got, err := g.vault.Resolve(g.ctx, "store:jira"); err != nil || got != "connector-bound-value" {
		t.Fatalf("a refused delete removed the secret: %q, %v", got, err)
	}

	g.store.ClearReferrers(authtest.ProjectHOS, "jira")
	if rec := g.admin(http.MethodDelete, "/v1/secrets/jira", ""); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("DELETE after the connector is gone = %d %q, want 204 and no body", rec.Code, rec.Body)
	}
	if _, err := g.vault.Resolve(g.ctx, "store:jira"); err == nil {
		t.Fatal("secret still resolves after delete")
	}
	if rec := g.admin(http.MethodDelete, "/v1/secrets/jira", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("second DELETE = %d, want 404", rec.Code)
	}
}

func TestSecrets_AC1_CreateAndDeleteAreAuditedWithTheNameOnly(t *testing.T) {
	g := newRig(t)
	g.admin(http.MethodPost, "/v1/secrets", `{"name":"jira","value":"audited-value-xyz"}`)
	g.admin(http.MethodDelete, "/v1/secrets/jira", "")
	g.admin(http.MethodDelete, "/v1/secrets/jira", "")
	events := g.audit.Events()
	if len(events) != 2 {
		t.Fatalf("audit events = %+v, want create and delete only (a 404 is not audited)", events)
	}
	for i, action := range []string{secrets.ActionCreated, secrets.ActionDeleted} {
		ev := events[i]
		if ev.Action != action || ev.ProjectID != authtest.ProjectHOS || ev.Actor != "u-padmin" || ev.TenantID != "t1" {
			t.Errorf("event %d = %+v", i, ev)
		}
		if len(ev.Payload) != 1 || ev.Payload["name"] != "jira" {
			t.Errorf("event %d payload = %v, want {name: jira}", i, ev.Payload)
		}
	}
}

type failingAudit struct{}

func (failingAudit) Record(context.Context, auth.AuditEvent) error { return errors.New("audit down") }

func TestSecrets_AC1_AFailedAuditWriteDoesNotUndoTheChange(t *testing.T) {
	g := newRig(t)
	r := chi.NewRouter()
	r.Group(func(v chi.Router) {
		v.Use(auth.Bearer(tokens{authtest.Unpacker(t)}))
		v.Use(auth.Project(authtest.Directory(t), auth.Routes, nil))
		v.Use(auth.Require(auth.Routes, nil))
		secrets.Mount(v, secrets.Config{Service: g.vault, Project: auth.ProjectFrom, Claims: auth.ClaimsFrom, Auditor: failingAudit{}, Logger: zerolog.New(g.logs)})
	})
	g.h = r
	if rec := g.admin(http.MethodPost, "/v1/secrets", `{"name":"jira","value":"audit-failure-value"}`); rec.Code != http.StatusCreated {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(g.logs.String(), "secret_audit_failed") {
		t.Fatalf("audit failure not logged: %s", g.logs)
	}
	redact.Test_NoLeak(t, g.logs, "audit-failure-value")
}

type brokenService struct{}

func (brokenService) List(context.Context, string) ([]vault.Entry, error) {
	return nil, errors.New("db down: password=hunter2")
}
func (brokenService) Store(context.Context, string, string, string) (vault.Entry, error) {
	return vault.Entry{}, errors.New("db down: password=hunter2")
}
func (brokenService) Delete(context.Context, string, string) error {
	return errors.New("db down: password=hunter2")
}

func TestSecrets_AC2_InternalErrorsAreGeneric(t *testing.T) {
	r := chi.NewRouter()
	r.Group(func(v chi.Router) {
		v.Use(auth.Bearer(tokens{authtest.Unpacker(t)}))
		v.Use(auth.Project(authtest.Directory(t), auth.Routes, nil))
		v.Use(auth.Require(auth.Routes, nil))
		secrets.Mount(v, secrets.Config{Service: brokenService{}, Project: auth.ProjectFrom})
	})
	g := &rig{h: r}
	for _, rec := range []*httptest.ResponseRecorder{
		g.admin(http.MethodGet, "/v1/secrets", ""),
		g.admin(http.MethodPost, "/v1/secrets", `{"name":"jira","value":"v-for-broken-store"}`),
		g.admin(http.MethodDelete, "/v1/secrets/jira", ""),
	} {
		if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "hunter2") || strings.Contains(rec.Body.String(), "v-for-broken-store") {
			t.Errorf("response = %d %s, want a generic 500", rec.Code, rec.Body)
		}
	}
}

func TestSecrets_AC1_NoServiceMountsNothing(t *testing.T) {
	r := chi.NewRouter()
	secrets.Mount(r, secrets.Config{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/secrets", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET = %d, want 404", rec.Code)
	}
}

func TestSecrets_AC1_EveryRouteHasARuleForProjectAdmin(t *testing.T) {
	g := newRig(t)
	walked := 0
	err := chi.Walk(g.h.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		walked++
		rule, ok := auth.Routes.Lookup(method, route)
		if !ok {
			t.Errorf("%s %s has no line in auth.Routes", method, route)
			return nil
		}
		if !rule.Project || rule.Allows([]common.Role{common.RoleQa}) || !rule.Allows([]common.Role{common.RoleProjectAdmin}) {
			t.Errorf("%s %s rule = %+v, want project scoped and project_admin only", method, route, rule)
		}
		return nil
	})
	if err != nil || walked != 3 {
		t.Fatalf("walked %d routes, %v; want 3", walked, err)
	}
}
