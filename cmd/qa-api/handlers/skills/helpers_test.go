package skills_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/skills"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const (
	projectHOS = authtest.ProjectHOS

	tokAdmin    = "tok-project-admin"
	tokPlatform = "tok-platform"
	tokQA       = "tok-qa"
	tokViewer   = "tok-viewer"
)

const tokens = `{"tokens":[
 {"token":"tok-project-admin","tenantId":"t1","subject":"u-padmin","roles":["project_admin"],"projectIds":["p-hos"]},
 {"token":"tok-platform","tenantId":"t1","subject":"u-platform","roles":["platform_admin"],"projectIds":[]},
 {"token":"tok-qa","tenantId":"t1","subject":"u-qa","roles":["qa"],"projectIds":["p-hos"]},
 {"token":"tok-viewer","tenantId":"t1","subject":"u-view","roles":["viewer"],"projectIds":["p-hos"]}
]}`

// harness is a Service behind the real auth middleware and route table.
type harness struct {
	t         *testing.T
	store     *skills.MemStore
	bus       *bus.FakeBus
	runtime   *fakes.Skills
	approvals *fakes.Approvals
	config    *fakes.ConfigReader
	sandbox   *fakes.Sandbox
	svc       *skills.Service
	handler   http.Handler

	mu   sync.Mutex
	jobs []func()
}

// newHarness builds the service with every job running inline.
func newHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarnessWith(t, func(fn func()) { fn() })
	return h
}

// newDeferredHarness holds background jobs until runJobs is called.
func newDeferredHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t}
	h.build(func(fn func()) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.jobs = append(h.jobs, fn)
	})
	return h
}

func newHarnessWith(t *testing.T, goFn func(func())) *harness {
	t.Helper()
	h := &harness{t: t}
	h.build(goFn)
	return h
}

func (h *harness) build(goFn func(func())) {
	h.store = skills.NewMemStore()
	h.bus = bus.NewFakeBus("qa-api")
	h.runtime = fakes.NewSkills()
	h.approvals = fakes.NewApprovals()
	h.config = fakes.NewConfigReader().Set(projectHOS, common.ProjectConfig{}, nil)
	h.sandbox = fakes.NewSandbox()
	h.svc = &skills.Service{
		Store:     h.store,
		Validator: skills.SchemaValidator{},
		Fetcher:   &skills.SandboxFetcher{Sandbox: h.sandbox, Image: "forgeqa/git:test"},
		Runtime:   h.runtime,
		Approvals: h.approvals,
		Config:    h.config,
		Publisher: h.bus,
		Go:        goFn,
	}
	unpacker, err := auth.NewStubUnpackerFromJSON([]byte(tokens))
	if err != nil {
		h.t.Fatal(err)
	}
	aud := &auth.MemoryAuditor{}
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(unpacker))
		g.Use(auth.Project(authtest.Directory(h.t), auth.Routes, aud))
		g.Use(auth.Require(auth.Routes, aud))
		skills.Mount(g, h.svc)
	})
	h.handler = r
}

func (h *harness) runJobs() {
	h.mu.Lock()
	jobs := h.jobs
	h.jobs = nil
	h.mu.Unlock()
	for _, j := range jobs {
		j()
	}
}

type req struct {
	method, path, token, contentType string
	body                             io.Reader
	project                          string
}

func (h *harness) do(r req) *httptest.ResponseRecorder {
	h.t.Helper()
	if r.project == "" {
		r.project = projectHOS
	}
	hr := httptest.NewRequest(r.method, r.path, r.body)
	hr.Header.Set("Authorization", "Bearer "+r.token)
	hr.Header.Set(auth.HeaderProject, r.project)
	if r.contentType != "" {
		hr.Header.Set("Content-Type", r.contentType)
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, hr)
	return rec
}

func (h *harness) json(method, path, token, body string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(req{method: method, path: path, token: token, contentType: "application/json", body: strings.NewReader(body)})
}

func (h *harness) get(path, token string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(req{method: http.MethodGet, path: path, token: token})
}

func (h *harness) upload(token string, zipBytes []byte) *httptest.ResponseRecorder {
	h.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "skill.zip")
	if err != nil {
		h.t.Fatal(err)
	}
	_, _ = fw.Write(zipBytes)
	_ = mw.Close()
	return h.do(req{method: http.MethodPost, path: "/v1/skills/import", token: token, contentType: mw.FormDataContentType(), body: &buf})
}

func (h *harness) events(typ string) []bus.CloudEvent {
	var out []bus.CloudEvent
	for _, e := range h.bus.Events() {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("response is not the expected JSON: %v\n%s", err, rec.Body.String())
	}
	return v
}

func mustStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, want, rec.Body.String())
	}
}

type errBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Counts  struct {
		RunCases      int `json:"runCases"`
		TestAssets    int `json:"testAssets"`
		ProjectSkills int `json:"projectSkills"`
	} `json:"counts"`
	Errors []skills.FieldError `json:"errors"`
}

type page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func manifest(key, version string, cost common.CostClass, selfTest bool) common.SkillManifest {
	m := common.SkillManifest{
		Key: key, Version: version, Maturity: common.MaturityApproved, Title: "Title of " + key,
		Proves:        []common.TestKind{common.TestKindIntegration},
		Applicability: common.SkillApplicability{CostClass: cost},
		Execution:     common.SkillExecution{Runner: common.RunnerGotest},
	}
	if selfTest {
		m.SelfTest = &common.SkillSelfTest{Fixture: "fixtures/qa/go-service", Command: "make selftest", Expect: "pass"}
	}
	return m
}

func skillYAML(key, version string, withRunner bool) string {
	runner := "  runner: gotest\n"
	if !withRunner {
		runner = ""
	}
	return "key: " + key + "\nversion: " + version + "\ntitle: Imported " + key + "\nproves: [integration]\n" +
		"applicability:\n  costClass: low\nexecution:\n" + runner + "  timeoutMinutes: 5\n"
}

// seed adds a catalog row to the store.
func (h *harness) seed(origin, project string, m common.SkillManifest) {
	h.t.Helper()
	e := skills.CatalogEntry{
		Key: m.Key, Version: m.Version, Maturity: m.Maturity, Title: m.Title, Proves: m.Proves,
		Origin: origin, SourceDigest: "digest-" + m.Key + "-" + m.Version, ProjectID: project,
		Manifest: m, SkillYAML: "key: " + m.Key + "\n", SkillMD: "# " + m.Key + "\n",
	}
	if err := h.store.InsertCatalog(context.Background(), e); err != nil {
		h.t.Fatal(err)
	}
}

// seedBasePack adds the bundled base pack, twoway and redis-inject.
func (h *harness) seedBasePack() {
	h.t.Helper()
	for _, k := range skills.DefaultBasePack {
		h.seed(skills.OriginBundled, "", manifest(k, "1.0.0", common.CostClassLow, false))
	}
	h.seed(skills.OriginBundled, "", manifest(skills.TwowayKey, "1.0.0", common.CostClassHigh, true))
	h.seed(skills.OriginBundled, "", manifest("redis-inject", "1.2.0", common.CostClassLow, true))
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
