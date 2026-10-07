package library_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	libraryapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// IDs of the assets every rig is seeded with. seededID is the P-014 asset of
// p-hos; the other two are made up to give lists and rankings something to sort.
const (
	seededID   = "ta-p-hos-gotest-unit-1"
	retentionI = "ta-p-hos-retention"
	ordersID   = "ta-p-hos-orders"
	loomID     = "ta-p-loom-gotest-unit-1"
)

// fixedEmbedder is the mock embedder: it answers a fixed vector per text. The
// query is [1 0 0]; a document gets the vector of the first key its text holds.
type fixedEmbedder struct {
	mu      sync.Mutex
	calls   int
	fail    error
	vectors map[string][]float32
}

var _ ports.Models = (*fixedEmbedder)(nil)

func newFixedEmbedder() *fixedEmbedder {
	return &fixedEmbedder{vectors: map[string][]float32{
		"retention trims": {1, 0, 0},
		"retention":       {0.9, 0.1, 0},
		"orders":          {0.3, 0.9, 0},
		"loom":            {0.5, 0.5, 0},
	}}
}

func (e *fixedEmbedder) Complete(context.Context, common.ModelRequest) (common.ModelResponse, error) {
	return common.ModelResponse{}, errors.New("not used")
}

func (e *fixedEmbedder) Embed(_ context.Context, _ string, texts []string) ([][]float32, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls++
	if e.fail != nil {
		return nil, e.fail
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = []float32{0, 0, 1}
		for _, key := range []string{"retention trims", "retention", "orders", "loom"} {
			if strings.Contains(strings.ToLower(t), key) {
				out[i] = e.vectors[key]
				break
			}
		}
	}
	return out, nil
}

type memAudit struct {
	mu      sync.Mutex
	entries []library.AuditEntry
}

func (a *memAudit) Audit(_ context.Context, e library.AuditEntry) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, e)
	return nil
}

func (a *memAudit) all() []library.AuditEntry {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]library.AuditEntry(nil), a.entries...)
}

// rig is the library routes mounted behind the real auth chain and the live
// route table, over the engine of W-027 on an in-memory store.
type rig struct {
	h     http.Handler
	store *library.MemStore
	bus   *bus.FakeBus
	audit *memAudit
	embed *fixedEmbedder
}

type rigOption func(*rigConfig)

type rigConfig struct{ noEmbedder bool }

func withoutEmbedder() rigOption { return func(c *rigConfig) { c.noEmbedder = true } }

func newRig(t *testing.T, opts ...rigOption) *rig {
	t.Helper()
	var cfg rigConfig
	for _, o := range opts {
		o(&cfg)
	}
	g := &rig{store: library.NewMemStore(), bus: bus.NewFakeBus("qa-api"), audit: &memAudit{}, embed: newFixedEmbedder()}
	deps := library.Deps{Store: g.store, Bus: g.bus, Memory: fakes.NewMemory(), Audit: g.audit}
	if !cfg.noEmbedder {
		deps.Models = g.embed
	}
	engine, err := library.New(deps, library.Options{Clock: clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC))})
	if err != nil {
		t.Fatalf("library.New: %v", err)
	}
	g.seed(t)

	authAudit := &auth.MemoryAuditor{}
	r := chi.NewRouter()
	r.Group(func(v chi.Router) {
		v.Use(auth.Bearer(authtest.Unpacker(t)))
		v.Use(auth.Project(authtest.Directory(t), auth.Routes, authAudit))
		v.Use(auth.Require(auth.Routes, authAudit))
		libraryapi.Mount(v, libraryapi.Config{Store: g.store, Engine: engine})
	})
	g.h = r
	return g
}

func ts(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// seed stores the P-014 asset of p-hos (approved, provenance run-1), two more
// assets of p-hos and one asset of p-loom.
func (g *rig) seed(t *testing.T) {
	t.Helper()
	lastUsed := common.NewTimestamp(ts(t, "2026-10-06T10:00:00Z"))
	assets := []library.Record{
		{
			Asset: common.TestAsset{
				ID: seededID, ProjectID: authtest.ProjectHOS, SkillKey: "gotest-unit",
				Path: "fixtures/qa/go-service/service_test.go", Name: "TestService_AC1_OrderIsStored",
				Fingerprint: "fp-seeded", Origin: common.AssetOriginRun, Approval: common.AssetApprovalApproved,
				Kind: common.AssetKindTest, Reusable: true,
				Provenance: &common.AssetProvenance{RunID: "run-1", TicketRef: "FQA-1", StepsRev: 1, ACIDs: []string{"AC-9"}},
				Stats:      &common.AssetStats{Uses: 3, Passes: 3, LastUsedAt: &lastUsed},
			},
			Version: 1,
		},
		{
			Asset: common.TestAsset{
				ID: retentionI, ProjectID: authtest.ProjectHOS, SkillKey: "redis-inject",
				Path: "tests/redis/retention_ac1_test.go", Name: "TestRetention_AC1_trimsOldEntries",
				Fingerprint: "fp-retention-2", Origin: common.AssetOriginRun, Approval: common.AssetApprovalCandidate,
				Kind: common.AssetKindTest, Reusable: true,
				Provenance: &common.AssetProvenance{RunID: "run-2", TicketRef: "FQA-100", StepsRev: 3, ACIDs: []string{"AC-1"}},
			},
			Version: 2, ACTexts: []string{"retention trims entries older than 30 days"},
		},
		{
			Asset: common.TestAsset{
				ID: ordersID, ProjectID: authtest.ProjectHOS, SkillKey: "gotest-unit",
				Path: "services/orders/orders_test.go", Name: "TestOrders_AC2_listsOrders",
				Fingerprint: "fp-orders", Origin: common.AssetOriginRun, Approval: common.AssetApprovalCandidate,
				Kind: common.AssetKindK6, Reusable: true,
				Provenance: &common.AssetProvenance{RunID: "run-3", TicketRef: "FQA-101", StepsRev: 1, ACIDs: []string{"AC-2"}},
			},
			Version: 1, ACTexts: []string{"orders are listed"},
		},
		{
			Asset: common.TestAsset{
				ID: loomID, ProjectID: authtest.ProjectLoom, SkillKey: "gotest-unit",
				Path: "loom/loom_test.go", Name: "TestLoom_AC1_loom",
				Fingerprint: "fp-loom", Origin: common.AssetOriginRun, Approval: common.AssetApprovalApproved,
				Kind: common.AssetKindTest, Reusable: true,
			},
			Version: 1,
		},
	}
	for _, rec := range assets {
		prev := ""
		for n := 1; n <= rec.Version; n++ {
			v := library.Version{
				ID: rec.Asset.ID + "-v" + strconv.Itoa(n), AssetID: rec.Asset.ID, Version: n,
				Fingerprint: rec.Asset.Fingerprint + "-" + strconv.Itoa(n), Supersedes: prev,
				CreatedAt: ts(t, "2026-10-01T08:00:00Z").Add(time.Duration(n) * time.Hour),
			}
			prev = v.ID
			saved := rec
			saved.Version = n
			if err := g.store.Save(context.Background(), saved, &v); err != nil {
				t.Fatal(err)
			}
		}
		if err := g.store.Save(context.Background(), rec, nil); err != nil {
			t.Fatal(err)
		}
	}
}

type reqOpt func(*http.Request)

func as(token string) reqOpt {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}

func project(id string) reqOpt {
	return func(r *http.Request) { r.Header.Set(auth.HeaderProject, id) }
}

func (g *rig) do(method, target, body string, opts ...reqOpt) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for _, o := range opts {
		o(req)
	}
	rec := httptest.NewRecorder()
	g.h.ServeHTTP(rec, req)
	return rec
}

// qaGet is GET target as the QA user of p-hos.
func (g *rig) qaGet(target string) *httptest.ResponseRecorder {
	return g.do(http.MethodGet, target, "", as(authtest.TokenT1QA), project(authtest.ProjectHOS))
}

// approverPost is POST target as the approver of p-hos.
func (g *rig) approverPost(target, body string) *httptest.ResponseRecorder {
	return g.do(http.MethodPost, target, body, as(authtest.TokenT1Approver), project(authtest.ProjectHOS))
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, want int) T {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, want, rec.Body.String())
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return v
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	body := decode[map[string]string](t, rec, status)
	if body["code"] != code || body["message"] == "" || len(body) != 2 {
		t.Fatalf("error body = %v, want code %q and a message", body, code)
	}
}

type page struct {
	Items      []libraryapi.Item `json:"items"`
	NextCursor *string           `json:"nextCursor"`
}

type searchPage struct {
	Items      []libraryapi.SearchItem `json:"items"`
	NextCursor *string                 `json:"nextCursor"`
}

func ids(items []libraryapi.Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}
