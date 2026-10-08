package openapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/api/openapi/merge"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
)

const repoRoot = "../../.."

func get(h http.Handler, target string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, http.NoBody)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func publicRouter() http.Handler {
	r := chi.NewRouter()
	MountPublic(r)
	return r
}

func TestOpenAPI_AC1_ServedDocumentIsValidAndHasEveryPathOfTheFourFiles(t *testing.T) {
	rec := get(publicRouter(), SpecPath, nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("GET /openapi.json = %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if err := merge.Validate(rec.Body.Bytes()); err != nil {
		t.Fatalf("served document is not valid OpenAPI: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if v, _ := doc["openapi"].(string); !strings.HasPrefix(v, "3.1") {
		t.Errorf("openapi = %q, want 3.1.x", v)
	}
	served := doc["paths"].(map[string]any)

	srcs, err := merge.Sources(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(srcs) != 4 {
		t.Fatalf("%d source files, want the four of api/openapi", len(srcs))
	}
	for _, src := range srcs {
		var file struct {
			Paths map[string]any `yaml:"paths"`
		}
		if err := yaml.Unmarshal(src.Data, &file); err != nil {
			t.Fatalf("%s: %v", src.Name, err)
		}
		for route := range file.Paths {
			if _, ok := served[route]; !ok {
				t.Errorf("%s: path %s is missing from /openapi.json", src.Name, route)
			}
		}
	}

	ids := map[string]string{}
	for _, op := range merge.Operations(doc) {
		if op.OperationID == "" {
			t.Errorf("%s %s has no operationId", op.Method, op.Path)
		}
		if prev, dup := ids[op.OperationID]; dup {
			t.Errorf("operationId %s is used by %s and by %s %s", op.OperationID, prev, op.Method, op.Path)
		}
		ids[op.OperationID] = op.Method + " " + op.Path
	}
}

func TestOpenAPI_AC1_ServerURLComesFromTheRequest(t *testing.T) {
	server := func(hdr map[string]string, target string) string {
		var doc struct {
			Servers []struct {
				URL string `json:"url"`
			} `json:"servers"`
		}
		rec := get(publicRouter(), target, hdr)
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || len(doc.Servers) != 1 {
			t.Fatalf("servers: %v %s", err, rec.Body.String()[:80])
		}
		return doc.Servers[0].URL
	}
	if got := server(nil, "http://qa.example.test:8080/openapi.json"); got != "http://qa.example.test:8080" {
		t.Errorf("plain request: %s", got)
	}
	if got := server(map[string]string{"X-Forwarded-Proto": "https"}, "http://qa.example.test/openapi.json"); got != "https://qa.example.test" {
		t.Errorf("behind a TLS proxy: %s", got)
	}
	if got := server(map[string]string{"X-Forwarded-Proto": "javascript"}, "http://qa.example.test/openapi.json"); got != "http://qa.example.test" {
		t.Errorf("an unknown forwarded scheme must be ignored: %s", got)
	}
	req := httptest.NewRequest(http.MethodGet, "/openapi.json", http.NoBody)
	req.Host = "evil.test/x"
	if requestOrigin(req) != "" {
		t.Error("a Host header with a path must not become a server URL")
	}
}

func TestOpenAPI_AC1_DocsPageLoadsTheSpecFromTheSameOrigin(t *testing.T) {
	rec := get(publicRouter(), DocsPath, nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("GET /docs = %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), `spec-url="/openapi.json"`) {
		t.Errorf("the page does not point at /openapi.json:\n%s", rec.Body)
	}
}

func TestOpenAPI_AC5_GeneratedFileMatchesAFreshMerge(t *testing.T) {
	fresh, err := merge.Build(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	if string(fresh.JSON) != string(Generated()) {
		t.Fatal("cmd/qa-api/openapi/openapi_gen.json is stale: run `make openapi-gen` (go generate ./cmd/qa-api/openapi)")
	}
}

var openapiExamples = regexp.MustCompile(`#/components/examples/`)

func TestOpenAPI_AC5_TenMostUsedEndpointsCarryExamples(t *testing.T) {
	doc := map[string]any{}
	if err := json.Unmarshal(Generated(), &doc); err != nil {
		t.Fatal(err)
	}
	examples := doc["components"].(map[string]any)["examples"].(map[string]any)
	if len(examples) < 10 {
		t.Errorf("%d component examples, want at least 10", len(examples))
	}
	used := map[string]bool{}
	for _, op := range merge.Operations(doc) {
		item := doc["paths"].(map[string]any)[op.Path].(map[string]any)[strings.ToLower(op.Method)]
		raw, _ := json.Marshal(item)
		if openapiExamples.Match(raw) {
			used[op.Method+" "+op.Path] = true
		}
	}
	if len(used) < 10 {
		names := make([]string, 0, len(used))
		for k := range used {
			names = append(names, k)
		}
		sort.Strings(names)
		t.Errorf("%d operations reference an example, want at least 10: %v", len(used), names)
	}
}

func TestVersion_AC5_BodyHasTheFourFieldsAndTheSchemaVersionIsTheNewestMigration(t *testing.T) {
	r := chi.NewRouter()
	MountVersion(r, NewVersionInfo("1.2.3"))
	rec := get(r, VersionPath, nil)
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %v %s", rec.Code, err, rec.Body)
	}
	for _, k := range []string{"version", "commit", "buildTime", "schemaVersion"} {
		if body[k] == "" {
			t.Errorf("%s is empty in %v", k, body)
		}
	}
	if body["version"] != "1.2.3" {
		t.Errorf("version = %q", body["version"])
	}

	files, err := filepath.Glob(filepath.Join(repoRoot, "db", "migrations", "[0-9][0-9][0-9]_*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations: %v %v", files, err)
	}
	sort.Strings(files)
	newest := filepath.Base(files[len(files)-1])[:3]
	if body["schemaVersion"] != newest {
		t.Errorf("schemaVersion = %q but the newest migration is %s: bump SchemaVersion in version.go", body["schemaVersion"], newest)
	}
}

func TestVersion_AC5_LinkTimeStampsWin(t *testing.T) {
	oldC, oldB := Commit, BuildTime
	t.Cleanup(func() { Commit, BuildTime = oldC, oldB })
	Commit, BuildTime = "abc1234", "2026-10-07T08:30:00Z"
	info := NewVersionInfo("dev")
	if info.Commit != "abc1234" || info.BuildTime != "2026-10-07T08:30:00Z" {
		t.Errorf("info = %+v", info)
	}
}

func scratchDoc(t *testing.T) map[string]any {
	t.Helper()
	res, err := merge.Merge([]merge.Source{{Name: "core.yaml", Data: []byte(`
openapi: 3.1.0
info: { title: t, version: "1" }
paths:
  /v1/things:
    get: { operationId: listThings, responses: { "200": { description: ok } } }
  /v1/things/{id}:
    get: { operationId: getThing, responses: { "200": { description: ok } } }
`)}})
	if err != nil {
		t.Fatal(err)
	}
	return res.Doc
}

func ok(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

func TestOpenAPI_AC2_AnUnlistedRouteIsNamedByTheCoverageCheck(t *testing.T) {
	rules := auth.Rules{
		{Method: "GET", Pattern: "/v1/things", Roles: auth.RolesRead},
		{Method: "GET", Pattern: "/v1/things/{id}", Roles: auth.RolesRead},
	}
	r := chi.NewRouter()
	r.Get("/v1/things", ok)
	r.Get("/v1/things/{thingId}", ok)
	if got := Check(Coverage{Routers: []chi.Routes{r}, Doc: scratchDoc(t), Rules: rules}); len(got) != 0 {
		t.Fatalf("a router that agrees with the document must pass: %v", got)
	}

	r.Get("/v1/unlisted", ok)
	got := Check(Coverage{Routers: []chi.Routes{r}, Doc: scratchDoc(t), Rules: rules})
	want := "GET /v1/unlisted: registered but missing from the merged OpenAPI document"
	if !slices.Contains(got, want) {
		t.Fatalf("offenders = %q, want %q among them", got, want)
	}
	for _, line := range got {
		if !strings.HasPrefix(line, "GET /v1/unlisted") {
			t.Errorf("only the unlisted route may be named, got %q", line)
		}
	}
}

func TestOpenAPI_AC2_ARouteWithoutARoleRuleIsNamedByTheCoverageCheck(t *testing.T) {
	r := chi.NewRouter()
	r.Get("/v1/things", ok)
	r.Get("/v1/things/{id}", ok)
	rules := auth.Rules{{Method: "GET", Pattern: "/v1/things", Roles: auth.RolesRead}}
	got := Check(Coverage{Routers: []chi.Routes{r}, Doc: scratchDoc(t), Rules: rules})
	if len(got) != 1 || !strings.HasPrefix(got[0], "GET /v1/things/{id}: registered but missing from pkg/lib/auth/routes.go") {
		t.Fatalf("offenders = %q, want GET /v1/things/{id} missing from routes.go", got)
	}
}

func TestOpenAPI_AC2_AnOpenAPIPathWithoutAHandlerIsNamedUnlessListedAsUnmounted(t *testing.T) {
	r := chi.NewRouter()
	r.Get("/v1/things", ok)
	rules := auth.Rules{{Method: "GET", Pattern: "/v1/things", Roles: auth.RolesRead}}
	got := Check(Coverage{Routers: []chi.Routes{r}, Doc: scratchDoc(t), Rules: rules})
	if len(got) != 1 || !strings.HasPrefix(got[0], "GET /v1/things/{id}: in the OpenAPI document but not registered") {
		t.Fatalf("offenders = %q", got)
	}
	if got := Check(Coverage{Routers: []chi.Routes{r}, Doc: scratchDoc(t), Rules: rules, Unmounted: []string{"GET /v1/things/{id}"}}); len(got) != 0 {
		t.Errorf("an unmounted entry must silence the operation: %v", got)
	}
	r.Get("/v1/things/{id}", ok)
	rules = append(rules, auth.RouteRule{Method: "GET", Pattern: "/v1/things/{id}", Roles: auth.RolesRead})
	got = Check(Coverage{Routers: []chi.Routes{r}, Doc: scratchDoc(t), Rules: rules, Unmounted: []string{"GET /v1/things/{id}"}})
	if len(got) != 1 || !strings.Contains(got[0], "listed in unmounted.txt but implemented") {
		t.Errorf("a stale unmounted entry must fail: %v", got)
	}
	if got := Check(Coverage{Routers: []chi.Routes{r}, Doc: scratchDoc(t), Rules: rules, Unmounted: []string{"GET /v1/gone"}}); len(got) != 1 || !strings.Contains(got[0], "GET /v1/gone") {
		t.Errorf("an unmounted entry for an operation that is not documented must fail: %v", got)
	}
}

func TestOpenAPI_AC2_UnmountedFileHasOnlyDocumentedOperations(t *testing.T) {
	doc := map[string]any{}
	if err := json.Unmarshal(Generated(), &doc); err != nil {
		t.Fatal(err)
	}
	documented := map[string]bool{}
	for _, op := range merge.Operations(doc) {
		documented[key(op.Method, op.Path)] = true
	}
	for _, line := range Unmounted() {
		method, path, found := strings.Cut(line, " ")
		if !found || !documented[key(method, path)] {
			t.Errorf("unmounted.txt line %q is not an operation of the merged document", line)
		}
	}
	if _, err := os.Stat("unmounted.txt"); err != nil {
		t.Error(err)
	}
}
