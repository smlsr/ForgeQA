package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

const publishBody = `{"type":"com.forgeqa.run.started","data":{"runId":"r1","projectId":"p1","ticketRef":"FQA-1","pass":"A","mode":"server","phase":"intake"}}`

// platformAdminTokens adds the one role the fixture table has no token for.
const platformAdminTokens = `{"tokens":[
 {"token":"tok-platform","tenantId":"t1","subject":"u-platform","roles":["platform_admin"],"projectIds":[]},
 {"token":"tok-t1-qa","tenantId":"t1","subject":"u-qa","roles":["qa"],"projectIds":["p-hos"]}
]}`

func apiOptions(t *testing.T) routerOptions {
	t.Helper()
	unpacker, err := auth.NewStubUnpackerFromJSON([]byte(platformAdminTokens))
	if err != nil {
		t.Fatal(err)
	}
	return routerOptions{
		Env:         "dev",
		Registry:    NewRegistry(),
		Logger:      zerolog.Nop(),
		Unpacker:    unpacker,
		Directory:   authtest.Directory(t),
		Auditor:     &auth.MemoryAuditor{},
		Publisher:   bus.NewFakeBus("qa-api"),
		CORSOrigins: []string{"http://localhost:3100"},
	}
}

func call(h http.Handler, method, target, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func bearerHdr(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func TestRouter_AC2_V1Is401WithoutAValidTokenAndHealthStays200(t *testing.T) {
	h := newAPIRouter(apiOptions(t))
	for name, hdr := range map[string]map[string]string{
		"no header":  nil,
		"bare":       {"Authorization": "Bearer"},
		"expired":    bearerHdr(authtest.TokenExpired),
		"not a user": bearerHdr("tok-nobody"),
	} {
		rec := call(h, "POST", "/v1/_debug/publish", publishBody, hdr)
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if rec.Code != http.StatusUnauthorized || body["code"] != "unauthorized" || body["message"] == "" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	for _, path := range []string{"/healthz", "/readyz"} {
		if rec := call(h, "GET", path, "", nil); rec.Code != http.StatusOK {
			t.Errorf("%s = %d, want 200", path, rec.Code)
		}
	}
}

func TestRouter_AC2_RouterWithoutAnUnpackerRefusesEveryV1Request(t *testing.T) {
	o := apiOptions(t)
	o.Unpacker = nil
	h := newAPIRouter(o)
	if rec := call(h, "POST", "/v1/_debug/publish", publishBody, bearerHdr("tok-platform")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401: a router without an unpacker must fail closed", rec.Code)
	}
	if rec := call(newRouter(NewRegistry(), zerolog.Nop()), "POST", "/v1/_debug/publish", publishBody, bearerHdr("tok-platform")); rec.Code == http.StatusAccepted {
		t.Fatal("newRouter lets a request through to the debug route")
	}
}

func TestRouter_DebugRouteGoesThroughTheWholeChain(t *testing.T) {
	o := apiOptions(t)
	fb := o.Publisher.(*bus.FakeBus)
	h := newAPIRouter(o)

	if rec := call(h, "POST", "/v1/_debug/publish", publishBody, bearerHdr("tok-platform")); rec.Code != http.StatusAccepted || len(fb.Events()) != 1 {
		t.Fatalf("platform_admin: %d %s, %d events", rec.Code, rec.Body.String(), len(fb.Events()))
	}
	rec := call(h, "POST", "/v1/_debug/publish", publishBody, bearerHdr("tok-t1-qa"))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"code":"forbidden"`) || len(fb.Events()) != 1 {
		t.Fatalf("qa: %d %s", rec.Code, rec.Body.String())
	}
	events := o.Auditor.(*auth.MemoryAuditor).Events()
	if len(events) != 1 || events[0].Payload["action"] != "POST /v1/_debug/publish" {
		t.Fatalf("audit = %+v", events)
	}
	if rec := call(h, "GET", "/v1/nothing", "", bearerHdr("tok-platform")); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Errorf("unknown route: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRouter_AC7_EveryV1RouteHasARule(t *testing.T) {
	h := newAPIRouter(apiOptions(t)).(chi.Routes)
	var checked int
	err := chi.Walk(h, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.TrimSuffix(route, "/")
		if !strings.HasPrefix(route, "/v1/") {
			return nil
		}
		checked++
		if _, ok := auth.Routes.Lookup(method, route); !ok {
			t.Errorf("%s %s is registered but has no rule in pkg/lib/auth/routes.go", method, route)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("the walk found no /v1 route: the test is not looking at the router")
	}
}

func TestRouter_AC7_PublicRoutesNeedNoTokenAndPanicsAre500(t *testing.T) {
	o := apiOptions(t)
	o.Public = func(r chi.Router) {
		r.Get("/openapi.json", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "{}") })
		r.Post("/intake/jira", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) })
		r.Get("/intake/boom", func(http.ResponseWriter, *http.Request) { panic("secret internals") })
	}
	h := newAPIRouter(o)
	if rec := call(h, "GET", "/openapi.json", "", nil); rec.Code != http.StatusOK {
		t.Errorf("/openapi.json = %d", rec.Code)
	}
	if rec := call(h, "POST", "/intake/jira", "{}", nil); rec.Code != http.StatusAccepted {
		t.Errorf("/intake/jira = %d", rec.Code)
	}
	rec := call(h, "GET", "/intake/boom", "", map[string]string{"X-Request-ID": "req-9"})
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "req-9") || strings.Contains(rec.Body.String(), "secret internals") {
		t.Errorf("panic: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Request-ID") != "req-9" {
		t.Errorf("X-Request-ID = %q", rec.Header().Get("X-Request-ID"))
	}
}

func TestRouter_CORSPreflightSkipsAuthAndRateLimitApplies(t *testing.T) {
	o := apiOptions(t)
	o.RateLimitRPS = 1
	h := newAPIRouter(o)

	pre := call(h, "OPTIONS", "/v1/_debug/publish", "", map[string]string{"Origin": "http://localhost:3100", "Access-Control-Request-Method": "POST"})
	if pre.Code != http.StatusNoContent || pre.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3100" {
		t.Fatalf("preflight: %d %v", pre.Code, pre.Header())
	}

	first := call(h, "POST", "/v1/_debug/publish", publishBody, bearerHdr("tok-platform"))
	second := call(h, "POST", "/v1/_debug/publish", publishBody, bearerHdr("tok-platform"))
	if first.Code != http.StatusAccepted || second.Code != http.StatusTooManyRequests || second.Header().Get("Retry-After") == "" {
		t.Fatalf("rate limit: %d then %d", first.Code, second.Code)
	}
}

func TestRouter_DebugRouteStaysOffWithoutAPublisher(t *testing.T) {
	o := apiOptions(t)
	o.Publisher = nil
	rec := call(newAPIRouter(o), "POST", "/v1/_debug/publish", publishBody, bearerHdr("tok-platform"))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 so the handler never meets a nil publisher", rec.Code)
	}
}

func envOf(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

func TestRouter_LoadOptionsReadsTheEnvironment(t *testing.T) {
	tokens := authtest.TokensFile(t)
	opts, closeFn, err := loadRouterOptions(context.Background(), envOf("QA_ENV", "prod", "QA_UNPACK_STUB_FILE", tokens, "QA_RATE_LIMIT_RPS", "7.5", "QA_CORS_ORIGINS", "https://a.test, https://b.test/"), NewRegistry(), zerolog.Nop())
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	if opts.RateLimitRPS != 7.5 || len(opts.CORSOrigins) != 2 || opts.CORSOrigins[1] != "https://b.test" || opts.Unpacker == nil {
		t.Errorf("options = %+v", opts)
	}
	if opts.Directory != nil {
		t.Error("without DATABASE_URL outside dev the directory must stay empty (every project 404)")
	}

	def, _, err := loadRouterOptions(context.Background(), envOf("QA_UNPACK_STUB_FILE", tokens), NewRegistry(), zerolog.Nop())
	if err != nil || def.RateLimitRPS != 50 || len(def.CORSOrigins) != 1 || def.CORSOrigins[0] != "http://localhost:3100" {
		t.Errorf("defaults = %+v, %v", def, err)
	}
}

func TestRouter_LoadOptionsFailsClosedOrFatal(t *testing.T) {
	ctx := context.Background()
	// Nothing configured: starts, but refuses every /v1 request.
	opts, _, err := loadRouterOptions(ctx, envOf(), NewRegistry(), zerolog.Nop())
	if err != nil {
		t.Fatalf("an unconfigured process must still start: %v", err)
	}
	if opts.Unpacker != nil {
		t.Error("the unpacker should be nil so every /v1 request is a 401")
	}
	for name, env := range map[string]func(string) string{
		"unknown mode":       envOf("QA_UNPACK_TOKEN_MODE", "magic"),
		"explicit file gone": envOf("QA_UNPACK_STUB_FILE", "/nonexistent/tokens.json"),
		"bad rps":            envOf("QA_UNPACK_STUB_FILE", authtest.TokensFile(t), "QA_RATE_LIMIT_RPS", "fast"),
		"negative rps":       envOf("QA_UNPACK_STUB_FILE", authtest.TokensFile(t), "QA_RATE_LIMIT_RPS", "-1"),
		"module mode":        envOf("QA_UNPACK_TOKEN_MODE", "module"),
	} {
		if _, _, err := loadRouterOptions(ctx, env, NewRegistry(), zerolog.Nop()); err == nil {
			t.Errorf("%s: startup did not fail", name)
		}
	}
}

func TestRouter_DevWithoutADatabaseUsesTheSeededProjects(t *testing.T) {
	old := seedFile
	seedFile = authtest.SeedFile(t)
	t.Cleanup(func() { seedFile = old })

	opts, _, err := loadRouterOptions(context.Background(), envOf("QA_ENV", "dev", "QA_UNPACK_STUB_FILE", authtest.TokensFile(t)), NewRegistry(), zerolog.Nop())
	if err != nil {
		t.Fatal(err)
	}
	opts.Logger = zerolog.Nop()
	h := newAPIRouter(opts)
	if rec := call(h, "GET", "/healthz", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("healthz = %d", rec.Code)
	}
	info, found, _ := opts.Directory.LookupProject(context.Background(), "p-hos")
	if !found || info.TenantID != "t1" {
		t.Fatalf("seeded directory lost p-hos: %+v %v", info, found)
	}
	if opts.Auditor == nil {
		t.Error("dev mode keeps an in-memory auditor")
	}
}
