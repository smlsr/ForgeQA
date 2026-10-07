package datasets

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

var ctx = context.Background()

func keyOf(version int) string {
	return fmt.Sprintf("qa/t1/p-hos/datasets/orders-baseline/v%d/data.json", version)
}

func storedKeys(t *testing.T, f *fixture) []string {
	t.Helper()
	page, err := f.store.List(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]string, len(page.Items))
	for i, it := range page.Items {
		keys[i] = it.Key
	}
	return keys
}

func TestDatasets_AC1_generateIsIdempotentAndStored(t *testing.T) {
	f := newFixture(t)
	body := ordersBody(t, 42, 200)

	first := f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, body)
	second := f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, body)
	if first.Code != http.StatusCreated || second.Code != http.StatusCreated {
		t.Fatalf("POST twice: %d %s / %d %s", first.Code, first.Body.String(), second.Code, second.Body.String())
	}
	a, b := decode[datasetView](t, first), decode[datasetView](t, second)
	if a.Version != 1 || b.Version != 1 {
		t.Errorf("versions = %d and %d, want 1 and 1", a.Version, b.Version)
	}
	if a.Fingerprint == "" || a.Fingerprint != b.Fingerprint || a.ID != b.ID {
		t.Errorf("not idempotent: %+v vs %+v", a, b)
	}
	if a.RowCounts[ordersTable] != 200 || a.Seed != 42 || a.Name != "orders-baseline" {
		t.Errorf("view = %+v", a)
	}
	if a.ObjectKey != keyOf(1) {
		t.Errorf("objectKey = %q, want %q", a.ObjectKey, keyOf(1))
	}
	if _, err := f.store.Head(ctx, keyOf(1)); err != nil {
		t.Errorf("the object is not under the datasets key prefix: %v", err)
	}
	if _, err := f.store.Head(ctx, "qa/t1/p-hos/datasets/orders-baseline/v1/manifest.json"); err != nil {
		t.Errorf("manifest missing: %v", err)
	}
	if _, err := f.store.Head(ctx, keyOf(2)); err == nil {
		t.Error("a second version was stored by the repeated POST")
	}
}

func TestDatasets_AC1_bodyTenantAndProjectAreIgnored(t *testing.T) {
	f := newFixture(t)
	var m map[string]any
	if err := json.Unmarshal([]byte(ordersBody(t, 42, 200)), &m); err != nil {
		t.Fatal(err)
	}
	m["tenant_id"], m["projectId"] = "t2", "p-other"
	raw, _ := json.Marshal(m)
	rec := f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, string(raw))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := f.store.Head(ctx, keyOf(1)); err != nil {
		t.Errorf("dataset was not stored for the caller's tenant and project: %v", err)
	}
}

func TestDatasets_AC2_unknownGeneratorIs422(t *testing.T) {
	f := newFixture(t)
	body := strings.Replace(ordersBody(t, 42, 200), `weighted:[[\"paid\",6],[\"refunded\",3],[\"disputed\",1]]`, "unicorn", 1)
	if !strings.Contains(body, "unicorn") {
		t.Fatal("fixture schema changed: no weighted generator to replace")
	}
	rec := f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, body)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d %s, want 422", rec.Code, rec.Body.String())
	}
	got := decode[issuesBody](t, rec)
	if got.Code != CodeInvalidSchema || !strings.Contains(got.Message, "orders.status") {
		t.Errorf("422 does not name the field: %+v", got)
	}
	if len(got.Issues) != 1 || got.Issues[0].Path != "orders.status" || got.Issues[0].Code != "unknown_generator" {
		t.Errorf("issues = %+v", got.Issues)
	}
	if keys := storedKeys(t, f); len(keys) != 0 {
		t.Errorf("a refused schema stored objects: %v", keys)
	}
}

func TestDatasets_AC2_tooManyRowsIs422(t *testing.T) {
	cases := []struct {
		name string
		opts []fixtureOption
		rows int
	}{
		{"default limit", nil, DefaultMaxRows + 1},
		{"configured limit", []fixtureOption{withMaxRows(500)}, 501},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, c.opts...)
			rec := f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, ordersBody(t, 42, c.rows))
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status %d %s, want 422", rec.Code, rec.Body.String())
			}
			var e struct{ Code, Message string }
			if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil || e.Code != CodeTooManyRows {
				t.Errorf("body = %s, want code %s", rec.Body.String(), CodeTooManyRows)
			}
			if !strings.Contains(e.Message, ordersTable) {
				t.Errorf("message does not name the table: %q", e.Message)
			}
		})
	}
	f := newFixture(t, withMaxRows(500))
	if rec := f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, ordersBody(t, 42, 500)); rec.Code != http.StatusCreated {
		t.Errorf("rows equal to the limit: %d %s, want 201", rec.Code, rec.Body.String())
	}
}

func TestDatasets_AC2_rowsNamingAnUnknownTableIs422(t *testing.T) {
	f := newFixture(t)
	body := strings.Replace(ordersBody(t, 42, 200), `"rows":{"orders":200}`, `"rows":{"nope":5}`, 1)
	rec := f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, body)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "nope") {
		t.Errorf("status %d %s", rec.Code, rec.Body.String())
	}
}

func TestDatasets_AC4_regenerateKeepsOldVersionDownloadable(t *testing.T) {
	f := newFixture(t)
	v1 := decode[datasetView](t, f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, ordersBody(t, 42, 200)))

	rec := f.do(http.MethodPost, "/v1/datasets/"+v1.ID+"/regenerate", authtest.TokenT1QA, `{"seed":43}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("regenerate: %d %s", rec.Code, rec.Body.String())
	}
	v2 := decode[datasetView](t, rec)
	if v2.Version != 2 || v2.Seed != 43 || v2.Fingerprint == v1.Fingerprint || v2.ID == v1.ID {
		t.Errorf("v2 = %+v, v1 = %+v", v2, v1)
	}
	for _, v := range []datasetView{v1, v2} {
		dl := f.do(http.MethodGet, "/v1/datasets/"+v.ID+"/download", authtest.TokenT1Viewer, "")
		if dl.Code != http.StatusFound || !strings.Contains(dl.Header().Get("Location"), v.ObjectKey) {
			t.Errorf("download v%d: %d Location=%q", v.Version, dl.Code, dl.Header().Get("Location"))
		}
	}
}

func TestDatasets_AC5_regenerateWithoutSeedMakesANewVersion(t *testing.T) {
	f := newFixture(t)
	v1 := decode[datasetView](t, f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, ordersBody(t, 42, 200)))
	for want := 2; want <= 3; want++ {
		rec := f.do(http.MethodPost, "/v1/datasets/"+v1.ID+"/regenerate", authtest.TokenT1QA, "")
		if rec.Code != http.StatusCreated {
			t.Fatalf("regenerate: %d %s", rec.Code, rec.Body.String())
		}
		if got := decode[datasetView](t, rec); got.Version != want {
			t.Errorf("version = %d, want %d", got.Version, want)
		}
	}
}

func TestDatasets_AC5_downloadRedirectsToASignedURL(t *testing.T) {
	f := newFixture(t)
	v1 := decode[datasetView](t, f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, ordersBody(t, 42, 200)))
	base := "/v1/datasets/" + v1.ID + "/download"

	rec := f.do(http.MethodGet, base, authtest.TokenT1Viewer, "")
	if rec.Code != http.StatusFound || !strings.HasPrefix(rec.Header().Get("Location"), "fake://signed/"+keyOf(1)) {
		t.Errorf("download: %d Location=%q", rec.Code, rec.Header().Get("Location"))
	}
	if !strings.Contains(rec.Header().Get("Location"), "ttl=900") {
		t.Errorf("redirect ttl is not 15 minutes: %q", rec.Header().Get("Location"))
	}
	sql := f.do(http.MethodGet, base+"?file=data.sql", authtest.TokenT1Viewer, "")
	if sql.Code != http.StatusFound || !strings.Contains(sql.Header().Get("Location"), "/v1/data.sql") {
		t.Errorf("?file=data.sql: %d Location=%q", sql.Code, sql.Header().Get("Location"))
	}
	for file, want := range map[string]int{"..": 400, "a%2Fb": 400, "missing.bin": 404} {
		if got := f.do(http.MethodGet, base+"?file="+file, authtest.TokenT1Viewer, ""); got.Code != want {
			t.Errorf("?file=%s: %d, want %d", url.QueryEscape(file), got.Code, want)
		}
	}
	if got := f.do(http.MethodGet, "/v1/datasets/nope/download", authtest.TokenT1Viewer, ""); got.Code != http.StatusNotFound {
		t.Errorf("unknown id: %d", got.Code)
	}
}

func TestDatasets_AC5_getAndListShowTheVersions(t *testing.T) {
	f := newFixture(t)
	v1 := decode[datasetView](t, f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, ordersBody(t, 42, 200)))
	f.do(http.MethodPost, "/v1/datasets/"+v1.ID+"/regenerate", authtest.TokenT1QA, `{"seed":43}`)
	small := strings.Replace(ordersBody(t, 7, 10), "orders-baseline", "orders-small", 1)
	f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, small)

	got := decode[datasetView](t, f.do(http.MethodGet, "/v1/datasets/"+v1.ID, authtest.TokenT1Viewer, ""))
	if got.ID != v1.ID || got.Schema == nil || got.Schema["name"] != "orders-baseline" {
		t.Errorf("GET one = %+v", got)
	}

	var seen []string
	cursor := ""
	for page := 0; page < 5; page++ {
		target := "/v1/datasets?limit=2"
		if cursor != "" {
			target += "&cursor=" + url.QueryEscape(cursor)
		}
		rec := f.do(http.MethodGet, target, authtest.TokenT1Viewer, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
		}
		p := decode[httpx.Page[datasetView]](t, rec)
		for _, it := range p.Items {
			seen = append(seen, it.Name+"@"+string(rune('0'+it.Version)))
			if it.Schema != nil || it.Fingerprint == "" || it.RowCounts == nil || it.CreatedAt.IsZero() {
				t.Errorf("list item = %+v", it)
			}
		}
		if p.NextCursor == nil {
			break
		}
		cursor = *p.NextCursor
	}
	if want := "orders-baseline@1 orders-baseline@2 orders-small@1"; strings.Join(seen, " ") != want {
		t.Errorf("list = %v, want %s", seen, want)
	}
	if rec := f.do(http.MethodGet, "/v1/datasets?limit=0", authtest.TokenT1Viewer, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("limit=0: %d", rec.Code)
	}
}

func TestDatasets_AC5_otherProjectsAndTenantsSeeNothing(t *testing.T) {
	f := newFixture(t)
	v1 := decode[datasetView](t, f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, ordersBody(t, 42, 200)))

	rec := f.doAs(http.MethodGet, "/v1/datasets/"+v1.ID, authtest.TokenT1Loom, authtest.ProjectLoom, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("other project GET: %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.doAs(http.MethodGet, "/v1/datasets/"+v1.ID+"/download", authtest.TokenT1Loom, authtest.ProjectLoom, ""); rec.Code != http.StatusNotFound {
		t.Errorf("other project download: %d", rec.Code)
	}
	if rec := f.doAs(http.MethodPost, "/v1/datasets/"+v1.ID+"/regenerate", authtest.TokenT1Loom, authtest.ProjectLoom, ""); rec.Code != http.StatusNotFound {
		t.Errorf("other project regenerate: %d", rec.Code)
	}
	list := decode[httpx.Page[datasetView]](t, f.doAs(http.MethodGet, "/v1/datasets", authtest.TokenT1Loom, authtest.ProjectLoom, ""))
	if len(list.Items) != 0 {
		t.Errorf("other project lists %d datasets", len(list.Items))
	}
	if rec := f.doAs(http.MethodGet, "/v1/datasets", authtest.TokenT2QA, authtest.ProjectHOS, ""); rec.Code != http.StatusNotFound {
		t.Errorf("other tenant: %d", rec.Code)
	}
}

func TestDatasets_AC5_rolesAndProjectAreEnforced(t *testing.T) {
	f := newFixture(t)
	body := ordersBody(t, 42, 200)
	if rec := f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1Viewer, body); rec.Code != http.StatusForbidden {
		t.Errorf("viewer POST: %d", rec.Code)
	}
	if rec := f.do(http.MethodGet, "/v1/datasets", authtest.TokenT1Viewer, ""); rec.Code != http.StatusOK {
		t.Errorf("viewer GET: %d", rec.Code)
	}
	if rec := f.doAs(http.MethodGet, "/v1/datasets", authtest.TokenT1QA, "", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("no project: %d", rec.Code)
	}
	if rec := f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, `{"name":"x"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("no schema: %d", rec.Code)
	}
	if rec := f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, `{"name":"x","schema":{},"bogus":1}`); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown field: %d", rec.Code)
	}
}
