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
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/skills"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const tokenTable = `{"tokens":[
 {"token":"tok-admin","tenantId":"t1","subject":"u-padmin","roles":["project_admin"],"projectIds":["p-hos"]},
 {"token":"tok-platform","tenantId":"t1","subject":"u-platform","roles":["platform_admin"],"projectIds":[]},
 {"token":"tok-qa","tenantId":"t1","subject":"u-qa","roles":["qa"],"projectIds":["p-hos"]},
 {"token":"tok-viewer","tenantId":"t1","subject":"u-view","roles":["viewer"],"projectIds":["p-hos"]}
]}`

const (
	project   = "p-hos"
	tokAdmin  = "tok-admin"
	tokPlat   = "tok-platform"
	tokQA     = "tok-qa"
	tokViewer = "tok-viewer"
)

type env struct {
	t         *testing.T
	store     *skills.MemoryStore
	port      *fakes.Skills
	bus       *bus.FakeBus
	cfg       *fakes.ConfigReader
	approvals *fakes.Approvals
	objects   *fakes.ObjectStore
	sandbox   *fakes.Sandbox
	svc       *skills.Service
	h         http.Handler
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{
		t: t, store: skills.NewMemoryStore(), port: fakes.NewSkills(), bus: bus.NewFakeBus("qa-api"),
		cfg: fakes.NewConfigReader(), approvals: fakes.NewApprovals(), objects: fakes.NewObjectStore(), sandbox: fakes.NewSandbox(),
	}
	bundled := fstest.MapFS{
		"gotest-unit/skill.yaml": {Data: []byte("key: gotest-unit\nversion: 1.0.0\n")},
		"gotest-unit/SKILL.md":   {Data: []byte("# gotest-unit\nUse it for Go packages.\n")},
	}
	svc, err := skills.NewService(skills.Config{
		Store: e.store, Skills: e.port, Publisher: e.bus, Config: e.cfg, Approvals: e.approvals, Objects: e.objects,
		Git: skills.SandboxFetcher{Sandbox: e.sandbox}, Bundled: bundled, Keepalive: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.Close)
	e.svc = svc

	unpacker, err := auth.NewStubUnpackerFromJSON([]byte(tokenTable))
	if err != nil {
		t.Fatal(err)
	}
	rules := append(auth.Rules{{Method: "GET", Pattern: "/v1/voice/scenarios", Roles: auth.RolesRead, Project: true}}, auth.Routes...)
	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(unpacker))
		g.Use(auth.Project(authtest.Directory(t), rules, nil))
		g.Use(auth.Require(rules, nil))
		svc.Mount(g)
		g.With(svc.RequireSkill(skills.VoiceSkillKey)).Get("/v1/voice/scenarios", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})
	e.h = r
	return e
}

func manifestOf(key string, cost common.CostClass) common.SkillManifest {
	return common.SkillManifest{
		Key: key, Version: "1.2.0", Maturity: common.MaturityApproved, Title: "Title of " + key,
		Proves:        []common.TestKind{common.TestKindIntegration},
		Applicability: common.SkillApplicability{CostClass: cost},
		Execution:     common.SkillExecution{Runner: "gotest", Image: "img:1", Command: "go test ./..."},
		SelfTest:      &common.SkillSelfTest{Fixture: "fixtures/qa/go-service", Command: "make selftest", Expect: "pass"},
	}
}

// seedCatalog inserts a bundled skill per key; the voice skill costs high.
func (e *env) seedCatalog(keys ...string) {
	e.t.Helper()
	for _, k := range keys {
		cost := common.CostClassLow
		if k == skills.VoiceSkillKey {
			cost = common.CostClassHigh
		}
		m := manifestOf(k, cost)
		entry := skills.CatalogEntry{
			Key: k, Version: m.Version, Maturity: string(m.Maturity), Title: m.Title, Proves: m.Proves,
			Origin: skills.OriginBundled, SourceDigest: "digest-" + k, CostClass: cost, Manifest: m,
		}
		if err := e.store.InsertSkill(context.Background(), entry); err != nil {
			e.t.Fatal(err)
		}
	}
}

type response struct {
	*httptest.ResponseRecorder
}

func (r response) json(t *testing.T) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(r.Body.Bytes(), &out); err != nil {
		t.Fatalf("body is not a JSON object: %q", r.Body.String())
	}
	return out
}

func (e *env) do(method, target, token, body string, hdr ...string) response {
	e.t.Helper()
	return e.doReq(method, target, token, strings.NewReader(body), append([]string{"Content-Type", "application/json"}, hdr...))
}

func (e *env) doReq(method, target, token string, body io.Reader, hdr []string) response {
	e.t.Helper()
	req := httptest.NewRequest(method, target, body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(auth.HeaderProject, project)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return response{rec}
}

func (e *env) upload(token string, files map[string]string) response {
	e.t.Helper()
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	for name, content := range files {
		f, err := zw.Create(name)
		if err != nil {
			e.t.Fatal(err)
		}
		_, _ = io.WriteString(f, content)
	}
	if err := zw.Close(); err != nil {
		e.t.Fatal(err)
	}
	return e.uploadBytes(token, zbuf.Bytes())
}

func (e *env) uploadBytes(token string, data []byte) response {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "skill.zip")
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = mw.Close()
	return e.doReq(http.MethodPost, "/v1/skills/import", token, &body, []string{"Content-Type", mw.FormDataContentType()})
}

func (e *env) skillChanged() []bus.CloudEvent { return e.bus.EventsOfType(bus.TypeSkillChanged) }

const validSkillYAML = `key: redis-inject
version: 1.2.0
maturity: approved
title: Redis stream and key injection
proves: [integration, data]
applicability:
  costClass: low
execution:
  runner: gotest
  image: ghcr.io/forge-qa/skill-go:1
  command: "go test ./... -run Redis"
`

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
