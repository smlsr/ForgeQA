package library_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

var ctx = context.Background()

// fixedEmbedder is the mock embedder: it returns one fixed vector per known
// text, found by a marker the text contains, and the query vector for the
// criterion text under test.
type fixedEmbedder struct {
	fail error
}

var markers = []struct {
	marker string
	vec    []float32
}{
	{"retention trims entries", []float32{1, 0, 0}},
	{"TestRetention", []float32{1, 0.1, 0}},
	{"TestCache", []float32{1, 1, 0}},
	{"TestOrder", []float32{0, 1, 0}},
}

func (e fixedEmbedder) Complete(context.Context, common.ModelRequest) (common.ModelResponse, error) {
	return common.ModelResponse{}, errors.New("not used")
}

func (e fixedEmbedder) Embed(_ context.Context, logical string, texts []string) ([][]float32, error) {
	if e.fail != nil {
		return nil, e.fail
	}
	if logical != lib.EmbedModel {
		return nil, errors.New("wrong model " + logical)
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = []float32{0, 0, 1}
		for _, m := range markers {
			if strings.Contains(t, m.marker) {
				out[i] = m.vec
				break
			}
		}
	}
	return out, nil
}

type memAudit struct {
	mu      sync.Mutex
	entries []lib.AuditEntry
}

func (a *memAudit) Audit(_ context.Context, e lib.AuditEntry) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, e)
	return nil
}

type stack struct {
	h     http.Handler
	lib   *lib.Library
	store *lib.MemStore
	bus   *bus.FakeBus
	audit *memAudit
}

// newStack mounts the library routes behind the real auth chain (Bearer,
// Project, Require over auth.Routes) so every test sees the same 401, 403
// and 404 the router gives.
func newStack(t *testing.T, models fixedEmbedder, withModels bool) *stack {
	t.Helper()
	s := &stack{store: lib.NewMemStore(), bus: bus.NewFakeBus("qa-api"), audit: &memAudit{}}
	deps := lib.Deps{Store: s.store, Bus: s.bus, Memory: fakes.NewMemory(), Audit: s.audit}
	if withModels {
		deps.Models = models
	}
	l, err := lib.New(deps, lib.Options{Clock: clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC))})
	if err != nil {
		t.Fatal(err)
	}
	s.lib = l

	aud := &auth.MemoryAuditor{}
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), auth.Routes, aud))
		g.Use(auth.Require(auth.Routes, aud))
		library.Mount(g, library.Backend{Store: s.store, Engine: l})
	})
	s.h = r
	return s
}

const project = authtest.ProjectHOS

func (s *stack) register(t *testing.T, projectID, runID string, a lib.Asset) lib.Registration {
	t.Helper()
	reg, err := s.lib.Register(ctx, lib.Run{ProjectID: projectID, RunID: runID, TicketRef: "FQA-100", StepsRev: 2}, a)
	if err != nil {
		t.Fatalf("Register(%s): %v", a.Name, err)
	}
	return reg
}

// seedAsset mirrors the asset P-014 seeds for p-hos.
func (s *stack) seedAsset(t *testing.T) lib.Registration {
	t.Helper()
	return s.register(t, project, "run-seed-1", lib.Asset{
		Kind: common.AssetKindTest, SkillKey: "gotest-unit",
		Path: "fixtures/qa/go-service/service_test.go", Name: "TestService_AC1_OrderIsStored",
		Content: []byte("package service\n\nfunc TestService_AC1_OrderIsStored(t *testing.T) {}\n"),
	})
}

func (s *stack) do(method, target, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(auth.HeaderProject, project)
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return v
}

type item struct {
	ID            string `json:"id"`
	SkillKey      string `json:"skillKey"`
	Kind          string `json:"kind"`
	Path          string `json:"path"`
	Name          string `json:"name"`
	Approval      string `json:"approval"`
	Reusable      bool   `json:"reusable"`
	LatestVersion int    `json:"latestVersion"`
	Provenance    struct {
		RunID     string   `json:"runId"`
		TicketRef string   `json:"ticketRef"`
		StepsRev  int      `json:"stepsRev"`
		ACIDs     []string `json:"acIds"`
	} `json:"provenance"`
	Stats struct {
		Uses int `json:"uses"`
	} `json:"stats"`
}

type page struct {
	Items      []item  `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

type errBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func names(items []item) []string {
	var out []string
	for _, i := range items {
		out = append(out, i.Name)
	}
	return out
}

func TestLibrary_AC1_ListBySkillReturnsTheSeededAsset(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	s.seedAsset(t)
	s.register(t, project, "run-9", lib.Asset{Kind: common.AssetKindTest, SkillKey: "redis-inject", Path: "tests/redis/a_test.go", Name: "TestRedis", Content: []byte("package redis\n")})

	rec := s.do("GET", "/v1/library?skill=gotest-unit", authtest.TokenT1QA, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	got := decode[page](t, rec)
	if len(got.Items) != 1 {
		t.Fatalf("items = %+v, want the one gotest-unit asset", got.Items)
	}
	it := got.Items[0]
	if it.Path != "fixtures/qa/go-service/service_test.go" || it.Name != "TestService_AC1_OrderIsStored" {
		t.Errorf("path/name = %q %q", it.Path, it.Name)
	}
	if it.Approval != "candidate" || it.SkillKey != "gotest-unit" || it.Kind != "test" || !it.Reusable {
		t.Errorf("item = %+v", it)
	}
	if it.Provenance.RunID != "run-seed-1" || it.Provenance.TicketRef != "FQA-100" || it.Provenance.StepsRev != 2 {
		t.Errorf("provenance = %+v", it.Provenance)
	}
	if it.LatestVersion != 1 || it.ID == "" {
		t.Errorf("latestVersion/id = %d %q", it.LatestVersion, it.ID)
	}
	if got.NextCursor != nil {
		t.Errorf("nextCursor = %v, want null", *got.NextCursor)
	}
}

func TestLibrary_AC2_OtherTenantIs404AndViewerCannotApprove(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	reg := s.seedAsset(t)

	rec := s.do("GET", "/v1/library", authtest.TokenT2QA, "")
	if rec.Code != http.StatusNotFound || decode[errBody](t, rec).Code != "not_found" {
		t.Fatalf("tok-t2-qa GET /v1/library: %d %s, want 404 not_found", rec.Code, rec.Body)
	}

	rec = s.do("POST", "/v1/library/"+reg.Asset.ID+"/approve", authtest.TokenT1Viewer, `{"approval":"approved"}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer approve: %d %s, want 403", rec.Code, rec.Body)
	}
	if got := s.lookup(t, reg.Asset.ID).Asset.Approval; got != common.AssetApprovalCandidate {
		t.Errorf("approval after the refused call = %s, want candidate", got)
	}
	if len(s.audit.entries) != 0 || len(s.bus.EventsOfType(bus.TypeAssetApproved)) != 0 {
		t.Error("a refused approve audited or published")
	}
}

func (s *stack) lookup(t *testing.T, id string) lib.Record {
	t.Helper()
	rec, err := s.store.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

func TestLibrary_AC3_AcFilterWithoutMatchIsAnEmptyPage(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	s.seedAsset(t)
	s.register(t, project, "run-2", lib.Asset{Kind: common.AssetKindTest, SkillKey: "gotest-unit", Path: "tests/b_test.go", Name: "TestB", Content: []byte("package b\n"), ACIDs: []string{"AC-2"}})

	rec := s.do("GET", "/v1/library?ac=AC-1", authtest.TokenT1QA, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"items":[],"nextCursor":null}` {
		t.Fatalf("body = %s, want {\"items\":[],\"nextCursor\":null}", got)
	}
}

type searchResp struct {
	Method string `json:"method"`
	Items  []struct {
		item
		Score     float64  `json:"score"`
		MatchedOn []string `json:"matchedOn"`
	} `json:"items"`
}

func (s *stack) searchAssets(t *testing.T) {
	t.Helper()
	for _, a := range []struct{ name, ac string }{
		{"TestOrder_AC1_isStored", "An order is stored."},
		{"TestRetention_AC1_trimsOldEntries", "Retention trims entries older than 30 days."},
		{"TestCache_AC1_expires", "A cache entry expires."},
	} {
		s.register(t, project, "run-s", lib.Asset{
			Kind: common.AssetKindTest, SkillKey: "gotest-unit", Path: "tests/redis/" + strings.ToLower(a.name) + "_test.go", Name: a.name,
			Content: []byte("package redis\n// " + a.name + "\n"), ACIDs: []string{"AC-1"}, ACTexts: []string{a.ac},
		})
	}
}

const searchBody = `{"acText":"retention trims entries older than 30 days","areas":["redis"],"skillKey":"gotest-unit"}`

func TestLibrary_AC4_SearchRanksByScoreWithMatchedOn(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	s.searchAssets(t)

	rec := s.do("POST", "/v1/library/search", authtest.TokenT1QA, searchBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	got := decode[searchResp](t, rec)
	want := []string{"TestRetention_AC1_trimsOldEntries", "TestCache_AC1_expires", "TestOrder_AC1_isStored"}
	if len(got.Items) != len(want) {
		t.Fatalf("items = %d, want %d: %s", len(got.Items), len(want), rec.Body)
	}
	for i, it := range got.Items {
		if it.Name != want[i] {
			t.Errorf("item %d = %s, want %s", i, it.Name, want[i])
		}
		if i > 0 && it.Score > got.Items[i-1].Score {
			t.Errorf("score %v of %s is above the previous %v", it.Score, it.Name, got.Items[i-1].Score)
		}
		if it.MatchedOn == nil || !slices.Contains(it.MatchedOn, "area") || !slices.Contains(it.MatchedOn, "skill") {
			t.Errorf("%s matchedOn = %v, want it to carry area and skill", it.Name, it.MatchedOn)
		}
	}
	top := got.Items[0]
	if top.Score < 0.99 || !slices.Contains(top.MatchedOn, "acText") {
		t.Errorf("top = score %v matchedOn %v", top.Score, top.MatchedOn)
	}
	if last := got.Items[2]; last.Score != 0 || slices.Contains(last.MatchedOn, "acText") {
		t.Errorf("unrelated asset = score %v matchedOn %v", last.Score, last.MatchedOn)
	}
	if got.Method != lib.MethodEmbedding {
		t.Errorf("method = %s, want embedding", got.Method)
	}
	for _, m := range got.Items {
		if m.LatestVersion != 1 {
			t.Errorf("%s latestVersion = %d", m.Name, m.LatestVersion)
		}
	}
}

func TestLibrary_AC5_SearchFallsBackToTrigramWithoutEmbeddings(t *testing.T) {
	for name, s := range map[string]*stack{
		"no embedder":     newStack(t, fixedEmbedder{}, false),
		"embedder failed": newStack(t, fixedEmbedder{fail: errors.New("qa-embed unavailable")}, true),
	} {
		s.searchAssets(t)
		rec := s.do("POST", "/v1/library/search", authtest.TokenT1QA, searchBody)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d, body %s", name, rec.Code, rec.Body)
		}
		got := decode[searchResp](t, rec)
		if got.Method != lib.MethodTrigram {
			t.Errorf("%s: method = %s, want trigram", name, got.Method)
		}
		if len(got.Items) == 0 || got.Items[0].Name != "TestRetention_AC1_trimsOldEntries" {
			t.Fatalf("%s: items = %s", name, rec.Body)
		}
		if !slices.Contains(got.Items[0].MatchedOn, "acText") || got.Items[0].Score <= got.Items[len(got.Items)-1].Score {
			t.Errorf("%s: top = %+v", name, got.Items[0])
		}
	}
}

func TestLibrary_AC5_SearchValidatesAndStaysInTheProject(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	s.searchAssets(t)
	s.register(t, authtest.ProjectLoom, "run-l", lib.Asset{Kind: common.AssetKindTest, SkillKey: "gotest-unit", Path: "tests/redis/loom_test.go", Name: "TestRetention_loom", Content: []byte("package l\n")})

	unranked := decode[searchResp](t, s.do("POST", "/v1/library/search", authtest.TokenT1QA, `{"skillKey":"gotest-unit"}`))
	if unranked.Method != lib.MethodNone || len(unranked.Items) != 3 || unranked.Items[0].Score != 0 || unranked.Items[0].MatchedOn == nil {
		t.Errorf("search without acText = %+v", unranked)
	}
	if rec := s.do("POST", "/v1/library/search", authtest.TokenT1QA, `not json`); rec.Code != http.StatusBadRequest {
		t.Errorf("malformed body: status %d, want 400", rec.Code)
	}
	got := decode[searchResp](t, s.do("POST", "/v1/library/search", authtest.TokenT1QA, `{"acText":"retention trims entries"}`))
	for _, it := range got.Items {
		if it.Name == "TestRetention_loom" {
			t.Error("search returned an asset of another project")
		}
	}
	if len(got.Items) != 3 {
		t.Errorf("items = %v", names(toItems(got)))
	}
	if rec := s.do("POST", "/v1/library/search", authtest.TokenT2QA, searchBody); rec.Code != http.StatusNotFound {
		t.Errorf("other tenant: status %d, want 404", rec.Code)
	}
}

func toItems(r searchResp) []item {
	var out []item
	for _, i := range r.Items {
		out = append(out, i.item)
	}
	return out
}

func TestLibrary_AC5_ListFiltersAndRetiredHidden(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	s.seedAsset(t)
	approved := s.register(t, project, "r1", lib.Asset{Kind: common.AssetKindTest, SkillKey: "redis-inject", Path: "tests/redis/a_test.go", Name: "TestA", Content: []byte("a\n"), ACIDs: []string{"AC-1", "AC-3"}})
	tmpl := s.register(t, project, "r2", lib.Asset{Kind: common.AssetKindTemplate, SkillKey: "twoway", Path: "templates/voice/t.json", Name: "greeting", Content: []byte("{}\n")})
	retired := s.register(t, project, "r3", lib.Asset{Kind: common.AssetKindTest, SkillKey: "redis-inject", Path: "tests/redis/old_test.go", Name: "TestOld", Content: []byte("o\n")})
	if _, err := s.lib.Approve(ctx, approved.Asset.ID, "u-appr", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.lib.Retire(ctx, retired.Asset.ID, "u-appr", "flaky"); err != nil {
		t.Fatal(err)
	}
	s.register(t, authtest.ProjectLoom, "r4", lib.Asset{Kind: common.AssetKindTest, SkillKey: "redis-inject", Path: "tests/redis/loom_test.go", Name: "TestLoom", Content: []byte("l\n")})

	list := func(q string) []string {
		t.Helper()
		rec := s.do("GET", "/v1/library"+q, authtest.TokenT1Viewer, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/library%s: %d %s", q, rec.Code, rec.Body)
		}
		return names(decode[page](t, rec).Items)
	}
	for q, want := range map[string][]string{
		"":                                      {"greeting", "TestService_AC1_OrderIsStored", "TestA"},
		"?skill=redis-inject":                   {"TestA"},
		"?status=approved":                      {"TestA"},
		"?status=candidate":                     {"greeting", "TestService_AC1_OrderIsStored"},
		"?status=retired":                       {"TestOld"},
		"?kind=template":                        {"greeting"},
		"?area=redis":                           {"TestA"},
		"?area=templates":                       {"greeting"},
		"?area=fixtures/qa":                     {"TestService_AC1_OrderIsStored"},
		"?ac=AC-3":                              {"TestA"},
		"?ac=ac-1&skill=redis-inject":           {"TestA"},
		"?ac=AC-1&skill=gotest-unit":            nil,
		"?status=approved&area=redis&kind=test": {"TestA"},
	} {
		got := list(q)
		slices.Sort(got)
		w := slices.Clone(want)
		slices.Sort(w)
		if !slices.Equal(got, w) {
			t.Errorf("GET /v1/library%s = %v, want %v", q, got, w)
		}
	}
	_ = tmpl

	for _, q := range []string{"?status=bogus", "?kind=bogus", "?limit=0", "?limit=x", "?cursor=%25%25"} {
		rec := s.do("GET", "/v1/library"+q, authtest.TokenT1QA, "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET /v1/library%s: status %d, want 400", q, rec.Code)
		}
	}
}

func TestLibrary_AC5_ListPaginatesByCursor(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	for _, n := range []string{"TestC", "TestA", "TestE", "TestB", "TestD"} {
		s.register(t, project, "r", lib.Asset{Kind: common.AssetKindTest, SkillKey: "k", Path: "tests/" + n + "_test.go", Name: n, Content: []byte(n + "\n")})
	}
	var all []string
	target := "/v1/library?limit=2"
	for pages := 0; ; pages++ {
		if pages > 5 {
			t.Fatal("pagination does not end")
		}
		rec := s.do("GET", target, authtest.TokenT1QA, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", target, rec.Code, rec.Body)
		}
		p := decode[page](t, rec)
		all = append(all, names(p.Items)...)
		if p.NextCursor == nil {
			if pages != 2 || len(p.Items) != 1 {
				t.Errorf("last page = %d items on page %d", len(p.Items), pages)
			}
			break
		}
		if len(p.Items) != 2 {
			t.Errorf("page %d has %d items", pages, len(p.Items))
		}
		target = "/v1/library?limit=2&cursor=" + *p.NextCursor
	}
	if want := []string{"TestA", "TestB", "TestC", "TestD", "TestE"}; !slices.Equal(all, want) {
		t.Errorf("paged names = %v, want %v", all, want)
	}
}

func TestLibrary_AC5_DetailCarriesProvenanceAndVersions(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	a := lib.Asset{Kind: common.AssetKindTest, SkillKey: "gotest-unit", Path: "tests/a_test.go", Name: "TestA", Content: []byte("v1\n"), ACIDs: []string{"AC-1", "AC-2"}}
	v1 := s.register(t, project, "run-1", a)
	a.Content = []byte("v2\n")
	v2 := s.register(t, project, "run-2", a)
	if v2.Version != 2 || v2.Asset.ID != v1.Asset.ID {
		t.Fatalf("second registration = %+v", v2)
	}

	rec := s.do("GET", "/v1/library/"+v1.Asset.ID, authtest.TokenT1Viewer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	d := decode[struct {
		item
		Origin      string `json:"origin"`
		Fingerprint string `json:"fingerprint"`
		Versions    []struct {
			ID          string `json:"id"`
			Version     int    `json:"version"`
			Fingerprint string `json:"fingerprint"`
			Supersedes  string `json:"supersedes"`
			CreatedAt   string `json:"createdAt"`
		} `json:"versions"`
	}](t, rec)
	if d.Provenance.RunID != "run-2" || d.Provenance.TicketRef != "FQA-100" || d.Provenance.StepsRev != 2 || !slices.Equal(d.Provenance.ACIDs, []string{"AC-1", "AC-2"}) {
		t.Errorf("provenance = %+v", d.Provenance)
	}
	if d.Fingerprint != v2.Asset.Fingerprint || d.Origin != "run" || d.LatestVersion != 2 {
		t.Errorf("detail = fingerprint %q origin %q latest %d", d.Fingerprint, d.Origin, d.LatestVersion)
	}
	if len(d.Versions) != 2 || d.Versions[1].Supersedes != d.Versions[0].ID || d.Versions[0].Fingerprint == d.Versions[1].Fingerprint {
		t.Errorf("versions = %+v", d.Versions)
	}

	rec = s.do("GET", "/v1/library/"+v1.Asset.ID+"/versions", authtest.TokenT1QA, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("versions: %d %s", rec.Code, rec.Body)
	}
	vs := decode[struct {
		Items []struct {
			Version     int    `json:"version"`
			Fingerprint string `json:"fingerprint"`
			CreatedAt   string `json:"createdAt"`
		} `json:"items"`
	}](t, rec)
	if len(vs.Items) != 2 || vs.Items[0].Version != 1 || vs.Items[1].Version != 2 || vs.Items[1].Fingerprint != v2.Asset.Fingerprint || vs.Items[0].CreatedAt == "" {
		t.Errorf("versions = %+v", vs.Items)
	}
}

func TestLibrary_AC5_AnotherProjectsAssetIs404(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	loom := s.register(t, authtest.ProjectLoom, "r", lib.Asset{Kind: common.AssetKindTest, SkillKey: "k", Path: "tests/l_test.go", Name: "TestL", Content: []byte("l\n")})

	for _, c := range []struct{ method, path, body string }{
		{"GET", "/v1/library/" + loom.Asset.ID, ""},
		{"GET", "/v1/library/" + loom.Asset.ID + "/versions", ""},
		{"GET", "/v1/library/01JNOSUCHASSET", ""},
		{"GET", "/v1/library/01JNOSUCHASSET/versions", ""},
		{"POST", "/v1/library/" + loom.Asset.ID + "/approve", `{"approval":"approved"}`},
		{"POST", "/v1/library/01JNOSUCHASSET/approve", `{"approval":"approved"}`},
	} {
		token := authtest.TokenT1Approver
		rec := s.do(c.method, c.path, token, c.body)
		if rec.Code != http.StatusNotFound || decode[errBody](t, rec).Code != "not_found" {
			t.Errorf("%s %s: %d %s, want 404 not_found", c.method, c.path, rec.Code, rec.Body)
		}
	}
	if got := s.lookup(t, loom.Asset.ID).Asset.Approval; got != common.AssetApprovalCandidate {
		t.Errorf("another project's asset changed to %s", got)
	}
}

func approveBody(approval, reason string) string {
	b, _ := json.Marshal(map[string]string{"approval": approval, "reason": reason})
	return string(b)
}

func TestLibrary_AC5_ApproveRetireAndReinstateAuditAndPublish(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	reg := s.seedAsset(t)
	path := "/v1/library/" + reg.Asset.ID + "/approve"
	events := func() []bus.CloudEvent { return s.bus.EventsOfType(bus.TypeAssetApproved) }

	rec := s.do("POST", path, authtest.TokenT1Approver, approveBody("approved", "reviewed"))
	if rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	if got := decode[item](t, rec); got.Approval != "approved" || !got.Reusable {
		t.Errorf("approved item = %+v", got)
	}
	if len(events()) != 1 || events()[0].Data["actor"] != "u-appr" || events()[0].Data["approval"] != "approved" || events()[0].Data["assetId"] != reg.Asset.ID {
		t.Fatalf("events = %+v", events())
	}
	if len(s.audit.entries) != 1 || s.audit.entries[0].Action != lib.AuditApprove || s.audit.entries[0].Actor != "u-appr" || s.audit.entries[0].ProjectID != project {
		t.Fatalf("audit = %+v", s.audit.entries)
	}

	if rec := s.do("POST", path, authtest.TokenT1Approver, approveBody("approved", "again")); rec.Code != http.StatusOK || len(events()) != 1 || len(s.audit.entries) != 1 {
		t.Errorf("approving an approved asset: %d, %d events, %d audits; want a quiet 200", rec.Code, len(events()), len(s.audit.entries))
	}
	if rec := s.do("POST", path, authtest.TokenT1Approver, approveBody("candidate", "")); rec.Code != http.StatusConflict {
		t.Errorf("approved -> candidate: %d %s, want 409", rec.Code, rec.Body)
	}
	if rec := s.do("POST", path, authtest.TokenT1Approver, approveBody("retired", "  ")); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("retire without a reason: %d %s, want 422", rec.Code, rec.Body)
	}

	rec = s.do("POST", path, authtest.TokenT1Approver, approveBody("retired", "flaky on CI"))
	if rec.Code != http.StatusOK {
		t.Fatalf("retire: %d %s", rec.Code, rec.Body)
	}
	if got := decode[item](t, rec); got.Approval != "retired" || got.Reusable {
		t.Errorf("retired item = %+v", got)
	}
	if n := len(events()); n != 2 || events()[1].Data["approval"] != "retired" || events()[1].Data["reason"] != "flaky on CI" {
		t.Errorf("retire events = %+v", events())
	}

	if rec := s.do("POST", path, authtest.TokenT1Approver, approveBody("approved", "")); rec.Code != http.StatusConflict {
		t.Errorf("approve a retired asset: %d %s, want 409", rec.Code, rec.Body)
	}
	rec = s.do("POST", path, authtest.TokenT1Approver, approveBody("candidate", "fixed"))
	if rec.Code != http.StatusOK || decode[item](t, rec).Approval != "candidate" {
		t.Errorf("reinstate: %d %s", rec.Code, rec.Body)
	}
	if actions := []string{s.audit.entries[0].Action, s.audit.entries[1].Action, s.audit.entries[2].Action}; !slices.Equal(actions, []string{lib.AuditApprove, lib.AuditRetire, lib.AuditReinstate}) {
		t.Errorf("audit actions = %v", actions)
	}
}

func TestLibrary_AC5_ApproveRejectsBadBodiesAndLowRoles(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	reg := s.seedAsset(t)
	path := "/v1/library/" + reg.Asset.ID + "/approve"

	for _, body := range []string{``, `not json`, `{}`, `{"approval":"bogus"}`, `{"approval":42}`} {
		if rec := s.do("POST", path, authtest.TokenT1Approver, body); rec.Code != http.StatusBadRequest {
			t.Errorf("body %q: %d %s, want 400", body, rec.Code, rec.Body)
		}
	}
	for _, token := range []string{authtest.TokenT1QA, authtest.TokenT1Viewer} {
		if rec := s.do("POST", path, token, approveBody("approved", "")); rec.Code != http.StatusForbidden {
			t.Errorf("token %s: %d, want 403", token, rec.Code)
		}
	}
	if rec := s.do("POST", path, authtest.TokenT1Admin, approveBody("approved", "")); rec.Code != http.StatusOK {
		t.Errorf("tenant admin: %d %s, want 200", rec.Code, rec.Body)
	}
}

func TestLibrary_AC5_RoutesNeedAToken(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	req := httptest.NewRequest("GET", "/v1/library", nil)
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("no token: %d, want 401", rec.Code)
	}
	if rec := s.do("GET", "/v1/library", authtest.TokenExpired, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("expired token: %d, want 401", rec.Code)
	}
}

func TestLibrary_AC5_EveryRouteHasARuleAndMountNeedsABackend(t *testing.T) {
	s := newStack(t, fixedEmbedder{}, true)
	var seen []string
	err := chi.Walk(s.h.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if _, ok := auth.Routes.Lookup(method, route); !ok {
			t.Errorf("%s %s has no rule in pkg/lib/auth/routes.go", method, route)
		}
		seen = append(seen, method+" "+route)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(seen)
	want := []string{"GET /v1/library", "GET /v1/library/{id}", "GET /v1/library/{id}/versions", "POST /v1/library/search", "POST /v1/library/{id}/approve"}
	slices.Sort(want)
	if !slices.Equal(seen, want) {
		t.Errorf("routes = %v, want %v", seen, want)
	}

	empty := chi.NewRouter()
	library.Mount(empty, library.Backend{})
	library.Mount(empty, library.Backend{Store: s.store})
	if rec := httptest.NewRecorder(); true {
		empty.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/library", nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("unmounted: %d, want 404", rec.Code)
		}
	}
}
