package datasets

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
)

func TestDatasets_AC1_PostTwiceIsIdempotentAndStoredUnderThePrefix(t *testing.T) {
	e := newEnv(t)
	body := createBody(t, 42, map[string]int{"orders": 200})

	first := e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, body)
	wantStatus(t, first, http.StatusCreated)
	second := e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, body)
	wantStatus(t, second, http.StatusCreated)

	a, b := decode[datasetView](t, first), decode[datasetView](t, second)
	if a.Version != 1 || b.Version != 1 {
		t.Fatalf("versions %d and %d, want 1 and 1", a.Version, b.Version)
	}
	if a.Fingerprint == "" || a.Fingerprint != b.Fingerprint || a.ID != b.ID {
		t.Fatalf("fingerprints %q / %q, ids %q / %q: want identical", a.Fingerprint, b.Fingerprint, a.ID, b.ID)
	}
	if a.RowCounts["orders"] != 200 || a.RowCounts["customers"] != 50 {
		t.Fatalf("rowCounts %v", a.RowCounts)
	}
	wantKey := "qa/t1/p-hos/datasets/orders-baseline/v1/data.json"
	if a.ObjectKey != wantKey {
		t.Fatalf("objectKey %q, want %q", a.ObjectKey, wantKey)
	}
	if _, err := e.store.Head(context.Background(), wantKey); err != nil {
		t.Fatalf("object %s is not in the store: %v", wantKey, err)
	}
	if got := len(e.cat.sorted(projectHOS, "")); got != 1 {
		t.Fatalf("%d catalog rows after two identical calls, want 1", got)
	}
}

func TestDatasets_AC1_SameSchemaAndSeedGiveTheSameFingerprintInAnotherProject(t *testing.T) {
	e := newEnv(t)
	hos := decode[datasetView](t, e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, createBody(t, 42, nil)))
	loom := decode[datasetView](t, e.do(t, "POST", "/v1/datasets", "tok-loom", projectLoom, createBody(t, 42, nil)))
	if hos.Fingerprint != loom.Fingerprint || hos.ID == loom.ID {
		t.Fatalf("fingerprints %q / %q, ids %q / %q", hos.Fingerprint, loom.Fingerprint, hos.ID, loom.ID)
	}
	if !strings.HasPrefix(loom.ObjectKey, "qa/t1/p-loom/datasets/") {
		t.Fatalf("objectKey %q is not under the loom prefix", loom.ObjectKey)
	}
}

func TestDatasets_AC2_UnknownGeneratorAndTooManyRowsAre422(t *testing.T) {
	e := newEnv(t)

	schema := ordersSchema()
	status := schema["tables"].([]any)[1].(map[string]any)["columns"].([]any)[3].(map[string]any)
	status["generator"] = "unicorn"
	rec := e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, jsonBody(t, map[string]any{"name": "orders-baseline", "schema": schema, "seed": 42}))
	body := wantCode(t, rec, http.StatusUnprocessableEntity, CodeInvalidSchema)
	if !strings.Contains(body["message"], "orders.status") || !strings.Contains(body["message"], "unicorn") {
		t.Fatalf("message %q does not name the field orders.status and the generator", body["message"])
	}

	rec = e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, createBody(t, 42, map[string]int{"orders": 100001}))
	body = wantCode(t, rec, http.StatusUnprocessableEntity, CodeTooManyRows)
	if !strings.Contains(body["message"], "orders") {
		t.Fatalf("message %q does not name the table", body["message"])
	}
	if got := len(e.cat.sorted(projectHOS, "")); got != 0 {
		t.Fatalf("%d catalog rows after two refusals, want none", got)
	}
}

func TestDatasets_MaxRowsIsConfigurable(t *testing.T) {
	e := newEnv(t, func(d *Deps) { d.MaxRows = 10 })
	small := map[string]int{"customers": 10, "orders": 10, "refunds": 10}
	wantStatus(t, e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, createBody(t, 1, small)), http.StatusCreated)
	small["orders"] = 11
	wantCode(t, e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, createBody(t, 1, small)), http.StatusUnprocessableEntity, CodeTooManyRows)
	wantCode(t, e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, createBody(t, 1, nil)), http.StatusUnprocessableEntity, CodeTooManyRows)
}

func TestDatasets_RejectsBadBodies(t *testing.T) {
	e := newEnv(t)
	for name, tc := range map[string]struct {
		body   string
		status int
		code   string
	}{
		"no schema":        {`{"name":"x"}`, http.StatusUnprocessableEntity, CodeInvalidSchema},
		"malformed schema": {`{"name":"x","schema":{"tables":{"a":1}}}`, http.StatusUnprocessableEntity, CodeInvalidSchema},
		"unknown rows":     {jsonBody(t, map[string]any{"name": "x", "schema": ordersSchema(), "rows": map[string]int{"nope": 5}}), http.StatusUnprocessableEntity, CodeInvalidSchema},
		"zero rows":        {jsonBody(t, map[string]any{"name": "x", "schema": ordersSchema(), "rows": map[string]int{"orders": 0}}), http.StatusUnprocessableEntity, CodeInvalidSchema},
		"bad name":         {jsonBody(t, map[string]any{"name": "Not Valid", "schema": ordersSchema()}), http.StatusUnprocessableEntity, CodeInvalidSchema},
		"unknown field":    {`{"name":"x","schema":{},"bogus":1}`, http.StatusBadRequest, "bad_request"},
		"not json":         {`nope`, http.StatusBadRequest, "bad_request"},
		"empty":            {``, http.StatusBadRequest, "bad_request"},
	} {
		t.Run(name, func(t *testing.T) {
			wantCode(t, e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, tc.body), tc.status, tc.code)
		})
	}
}

func TestDatasets_DefaultRowsComeFromTheProjectConfig(t *testing.T) {
	e := newEnv(t)
	e.cfg.Set(projectHOS, common.ProjectConfig{Datasets: &common.DatasetsConfig{DefaultRows: 7}}, nil)
	schema := map[string]any{"name": "tiny", "tables": []any{
		map[string]any{"name": "t", "columns": []any{map[string]any{"name": "n", "generator": "int"}}},
	}}
	rec := e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, jsonBody(t, map[string]any{"name": "tiny", "schema": schema, "seed": 1}))
	wantStatus(t, rec, http.StatusCreated)
	if got := decode[datasetView](t, rec).RowCounts["t"]; got != 7 {
		t.Fatalf("t has %d rows, want the configured default 7", got)
	}
	rec = e.do(t, "POST", "/v1/datasets", "tok-loom", projectLoom, jsonBody(t, map[string]any{"name": "tiny", "schema": schema, "seed": 1}))
	if got := decode[datasetView](t, rec).RowCounts["t"]; got != 200 {
		t.Fatalf("a project without config has %d rows, want the engine default 200", got)
	}
}

func TestDatasets_AC4_RegenerateWithANewSeedAddsVersion2AndKeepsVersion1(t *testing.T) {
	e := newEnv(t)
	v1 := decode[datasetView](t, e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, createBody(t, 42, nil)))

	rec := e.do(t, "POST", "/v1/datasets/"+v1.ID+"/regenerate", "tok-qa", projectHOS, `{"seed":43}`)
	wantStatus(t, rec, http.StatusCreated)
	v2 := decode[datasetView](t, rec)
	if v2.Version != 2 || v2.Seed != 43 || v2.ID == v1.ID {
		t.Fatalf("regenerated %+v from %+v, want version 2 with seed 43 and a new id", v2, v1)
	}
	if v2.Fingerprint == v1.Fingerprint {
		t.Fatalf("version 2 has the fingerprint of version 1: %s", v1.Fingerprint)
	}
	if v2.ObjectKey != "qa/t1/p-hos/datasets/orders-baseline/v2/data.json" {
		t.Fatalf("version 2 objectKey %q", v2.ObjectKey)
	}

	for _, v := range []datasetView{v1, v2} {
		dl := e.do(t, "GET", "/v1/datasets/"+v.ID+"/download", "tok-viewer", projectHOS, "")
		wantStatus(t, dl, http.StatusFound)
		if loc := dl.Header().Get("Location"); !strings.Contains(loc, v.ObjectKey) {
			t.Fatalf("version %d download points at %q, want a link to %s", v.Version, loc, v.ObjectKey)
		}
	}

	again := e.do(t, "POST", "/v1/datasets/"+v1.ID+"/regenerate", "tok-qa", projectHOS, `{"seed":43}`)
	wantStatus(t, again, http.StatusOK)
	if got := decode[datasetView](t, again); got.ID != v2.ID {
		t.Fatalf("a repeated seed returned %s, want version 2 again (%s)", got.ID, v2.ID)
	}

	next := decode[datasetView](t, e.do(t, "POST", "/v1/datasets/"+v1.ID+"/regenerate", "tok-qa", projectHOS, ""))
	if next.Version != 3 || next.Seed != 44 {
		t.Fatalf("regenerate without a body gave %+v, want version 3 with the next seed 44", next)
	}
}

func TestDatasets_DownloadRedirectsToTheSignedObject(t *testing.T) {
	e := newEnv(t)
	ds := decode[datasetView](t, e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, createBody(t, 42, nil)))
	rec := e.do(t, "GET", "/v1/datasets/"+ds.ID+"/download", "tok-viewer", projectHOS, "")
	wantStatus(t, rec, http.StatusFound)
	want, err := e.store.SignedURL(context.Background(), ds.ObjectKey, DefaultDownloadTTL)
	if err != nil {
		t.Fatal(err)
	}
	if got := rec.Header().Get("Location"); got != want {
		t.Fatalf("Location %q, want %q", got, want)
	}

	if err := e.store.Delete(context.Background(), ds.ObjectKey); err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.do(t, "GET", "/v1/datasets/"+ds.ID+"/download", "tok-viewer", projectHOS, ""), http.StatusNotFound, "not_found")
}

func TestDatasets_GetReturnsTheVersionWithItsSchemaAndFilesOfAnotherProjectAre404(t *testing.T) {
	e := newEnv(t)
	ds := decode[datasetView](t, e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, createBody(t, 42, nil)))

	rec := e.do(t, "GET", "/v1/datasets/"+ds.ID, "tok-viewer", projectHOS, "")
	wantStatus(t, rec, http.StatusOK)
	got := decode[datasetView](t, rec)
	if got.ID != ds.ID || got.CreatedAt == "" || len(got.Schema) == 0 || got.Schema["name"] != "orders-baseline" {
		t.Fatalf("detail %+v", got)
	}

	for _, path := range []string{"", "/download"} {
		wantCode(t, e.do(t, "GET", "/v1/datasets/"+ds.ID+path, "tok-loom", projectLoom, ""), http.StatusNotFound, "not_found")
	}
	wantCode(t, e.do(t, "POST", "/v1/datasets/"+ds.ID+"/regenerate", "tok-loom", projectLoom, `{"seed":1}`), http.StatusNotFound, "not_found")
	wantCode(t, e.do(t, "GET", "/v1/datasets/"+ds.ID, "tok-other", projectHOS, ""), http.StatusNotFound, "not_found")
	wantCode(t, e.do(t, "GET", "/v1/datasets/nope", "tok-viewer", projectHOS, ""), http.StatusNotFound, "not_found")
}

func TestDatasets_ListIsPagedAndScopedToTheProject(t *testing.T) {
	e := newEnv(t)
	for _, name := range []string{"b-set", "a-set"} {
		schema := ordersSchema()
		schema["name"] = name
		wantStatus(t, e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, jsonBody(t, map[string]any{"name": name, "schema": schema, "seed": 1})), http.StatusCreated)
	}
	type page struct {
		Items      []datasetView `json:"items"`
		NextCursor *string       `json:"nextCursor"`
	}
	rec := e.do(t, "GET", "/v1/datasets?limit=1", "tok-viewer", projectHOS, "")
	wantStatus(t, rec, http.StatusOK)
	p1 := decode[page](t, rec)
	if len(p1.Items) != 1 || p1.Items[0].Name != "a-set" || p1.NextCursor == nil {
		t.Fatalf("page 1 %+v", p1)
	}
	p2 := decode[page](t, e.do(t, "GET", "/v1/datasets?limit=1&cursor="+*p1.NextCursor, "tok-viewer", projectHOS, ""))
	if len(p2.Items) != 1 || p2.Items[0].Name != "b-set" || p2.NextCursor != nil {
		t.Fatalf("page 2 %+v", p2)
	}
	for _, v := range append(p1.Items, p2.Items...) {
		if v.Fingerprint == "" || v.RowCounts["orders"] != 200 || v.CreatedAt == "" || v.Version != 1 {
			t.Fatalf("list item lacks a field: %+v", v)
		}
		if v.Schema != nil {
			t.Fatalf("list item carries the schema")
		}
	}
	other := decode[page](t, e.do(t, "GET", "/v1/datasets", "tok-loom", projectLoom, ""))
	if len(other.Items) != 0 || other.NextCursor != nil {
		t.Fatalf("another project sees %+v", other)
	}
	wantCode(t, e.do(t, "GET", "/v1/datasets?cursor=!!", "tok-viewer", projectHOS, ""), http.StatusBadRequest, "bad_request")
	wantCode(t, e.do(t, "GET", "/v1/datasets?limit=0", "tok-viewer", projectHOS, ""), http.StatusBadRequest, "bad_request")
}

func TestDatasets_RolesAndProjectAreEnforcedByTheRouteTable(t *testing.T) {
	e := newEnv(t)
	ds := decode[datasetView](t, e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, createBody(t, 42, nil)))

	wantCode(t, e.do(t, "POST", "/v1/datasets", "tok-viewer", projectHOS, createBody(t, 1, nil)), http.StatusForbidden, "forbidden")
	wantCode(t, e.do(t, "POST", "/v1/datasets/"+ds.ID+"/regenerate", "tok-viewer", projectHOS, `{"seed":2}`), http.StatusForbidden, "forbidden")
	wantStatus(t, e.do(t, "GET", "/v1/datasets", "tok-viewer", projectHOS, ""), http.StatusOK)
	wantCode(t, e.do(t, "GET", "/v1/datasets", "tok-viewer", "", ""), http.StatusBadRequest, "bad_request")
	wantCode(t, e.do(t, "GET", "/v1/datasets", "", projectHOS, ""), http.StatusUnauthorized, "unauthorized")
	if got := len(e.cat.sorted(projectHOS, "")); got != 1 {
		t.Fatalf("a refused request changed the catalog: %d rows", got)
	}
}

func TestDatasets_TenantAndProjectKeysInTheBodyAreIgnored(t *testing.T) {
	e := newEnv(t)
	body := jsonBody(t, map[string]any{"name": "orders-baseline", "schema": ordersSchema(), "seed": 1, "projectId": projectLoom, "tenant_id": "t2"})
	rec := e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, body)
	wantStatus(t, rec, http.StatusCreated)
	if key := decode[datasetView](t, rec).ObjectKey; !strings.HasPrefix(key, "qa/t1/p-hos/") {
		t.Fatalf("objectKey %q follows the body, not the token", key)
	}
}

func TestDatasets_StoredDataIsReadableAndDeterministic(t *testing.T) {
	e := newEnv(t)
	ds := decode[datasetView](t, e.do(t, "POST", "/v1/datasets", "tok-qa", projectHOS, createBody(t, 42, map[string]int{"orders": 5})))
	rc, _, err := e.store.Get(context.Background(), ds.ObjectKey)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	raw, err := io.ReadAll(rc)
	if err != nil || !strings.Contains(string(raw), `"orders"`) {
		t.Fatalf("stored data is not the dataset: %v %.80s", err, raw)
	}
}

func TestDatasets_MountSkipsGroupsWithoutDependencies(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, Deps{})
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		t.Errorf("%s %s registered with no dependencies", method, route)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDatasets_AC5_EveryRouteIsMountedWithARoleRule(t *testing.T) {
	r := chi.NewRouter()
	e := newEnv(t)
	Mount(r, Deps{Catalog: e.cat, Store: e.store, Verifiers: e.ver, Scm: e.scm})
	n := 0
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		n++
		rule, ok := auth.Routes.Lookup(method, route)
		if !ok || !rule.Project || len(rule.Roles) == 0 {
			t.Errorf("%s %s has no project scoped rule in auth.Routes", method, route)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 9 {
		t.Fatalf("%d routes mounted, want 9", n)
	}
}

func TestDatasets_RouteWithoutClaimsIs401(t *testing.T) {
	e := newEnv(t)
	r := chi.NewRouter()
	Mount(r, Deps{Catalog: e.cat, Store: e.store, Project: func(context.Context) string { return projectHOS }})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/datasets", nil))
	wantCode(t, rec, http.StatusUnauthorized, "unauthorized")
}
