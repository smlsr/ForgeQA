package config

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/config"
)

const testProject = "p-hos"

func setup(t *testing.T, project string) (http.Handler, *lib.MemoryStore) {
	t.Helper()
	store := lib.NewMemoryStore(testProject)
	engine, err := lib.New(lib.Options{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	Mount(r, Config{
		Engine:  engine,
		Project: func(context.Context) string { return project },
		Claims:  func(context.Context) (common.Claims, bool) { return common.Claims{Subject: "user-42"}, true },
	})
	return r, store
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return v
}

type effectiveBody struct {
	Config   map[string]map[string]any `json:"config"`
	Sources  map[string]string         `json:"sources"`
	Warnings []lib.Warning             `json:"warnings"`
}

type revisionBody struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Actor string `json:"actor"`
	Diff  []struct {
		Path string          `json:"path"`
		Op   string          `json:"op"`
		From json.RawMessage `json:"from"`
		To   json.RawMessage `json:"to"`
	} `json:"diff"`
	RollbackOf string `json:"rollbackOf"`
}

func TestConfigAPI_AC1_GetShowsDefaultsWithSourceDefault(t *testing.T) {
	h, _ := setup(t, testProject)
	rec := do(h, http.MethodGet, Path, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	body := decode[effectiveBody](t, rec)
	qa := body.Config["qa"]
	if qa["manualQueue"].(map[string]any)["slaHours"] != 24.0 || qa["budget"].(map[string]any)["perRunUsd"] != 25.0 || qa["evidence"].(map[string]any)["ttlDays"] != 90.0 {
		t.Errorf("qa defaults = %v", qa)
	}
	for _, k := range []string{"qa.manualQueue.slaHours", "qa.budget.perRunUsd", "qa.evidence.ttlDays", "thresholds.coverageChangedPct"} {
		if body.Sources[k] != "default" {
			t.Errorf("source of %s = %q", k, body.Sources[k])
		}
	}
	for k, v := range body.Sources {
		if v != "default" {
			t.Errorf("source of %s = %q on a project with no revisions", k, v)
		}
	}
	if body.Warnings == nil {
		t.Error("warnings must be [] not null")
	}
}

func TestConfigAPI_AC2_PutThenListRevisionsAndGetShowTheChange(t *testing.T) {
	h, _ := setup(t, testProject)
	rec := do(h, http.MethodPut, "/v1/config/thresholds", `{"coverageChangedPct":85}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d: %s", rec.Code, rec.Body)
	}
	put := decode[struct {
		Revision revisionBody `json:"revision"`
		Created  bool         `json:"created"`
		Config   map[string]any
		Sources  map[string]string `json:"sources"`
	}](t, rec)
	if !put.Created || put.Revision.Actor != "user-42" {
		t.Errorf("PUT body = %+v", put)
	}

	list := do(h, http.MethodGet, RevisionsPath, "")
	page := decode[struct {
		Items      []revisionBody `json:"items"`
		NextCursor *string        `json:"nextCursor"`
	}](t, list)
	if list.Code != http.StatusOK || len(page.Items) != 1 || page.NextCursor != nil {
		t.Fatalf("revisions = %d %+v", list.Code, page)
	}
	rev := page.Items[0]
	if rev.Kind != "thresholds" || rev.Actor != "user-42" || len(rev.Diff) != 1 || rev.Diff[0].Path != "/coverageChangedPct" ||
		string(rev.Diff[0].From) != "80" || string(rev.Diff[0].To) != "85" {
		t.Errorf("revision = %+v", rev)
	}

	eff := decode[effectiveBody](t, do(h, http.MethodGet, Path, ""))
	if eff.Config["thresholds"]["coverageChangedPct"] != 85.0 || eff.Sources["thresholds.coverageChangedPct"] != "revision:"+rev.ID {
		t.Errorf("GET /v1/config: %v from %q", eff.Config["thresholds"]["coverageChangedPct"], eff.Sources["thresholds.coverageChangedPct"])
	}
	one := decode[struct {
		Config     map[string]any    `json:"config"`
		Sources    map[string]string `json:"sources"`
		RevisionID string            `json:"revisionId"`
	}](t, do(h, http.MethodGet, "/v1/config/thresholds", ""))
	if one.Config["coverageChangedPct"] != 85.0 || one.RevisionID != rev.ID || one.Sources["coverageChangedPct"] != "revision:"+rev.ID {
		t.Errorf("GET /v1/config/thresholds = %+v", one)
	}

	again := do(h, http.MethodPut, "/v1/config/thresholds", `{"coverageChangedPct":85}`)
	if again.Code != http.StatusOK || decode[struct{ Created bool }](t, again).Created {
		t.Errorf("identical PUT = %d %s, want 200 and created=false", again.Code, again.Body)
	}
	if n := len(decode[struct {
		Items []revisionBody `json:"items"`
	}](t, do(h, http.MethodGet, RevisionsPath, "")).Items); n != 1 {
		t.Errorf("%d revisions after an identical PUT", n)
	}
}

func TestConfigAPI_AC3_InvalidBodyIs422WithThePointerAndNoRevision(t *testing.T) {
	h, store := setup(t, testProject)
	rec := do(h, http.MethodPut, "/v1/config/qa", `{"pipeline":{"planApproval":"maybe"}}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	e := decode[struct{ Code, Message string }](t, rec)
	if e.Code != "unprocessable" || !strings.Contains(e.Message, "/pipeline/planApproval") {
		t.Errorf("error = %+v", e)
	}
	if revs, _ := store.List(context.Background(), testProject, ""); len(revs) != 0 {
		t.Errorf("%d revisions after a 422", len(revs))
	}
	for body, want := range map[string]int{`[1]`: http.StatusUnprocessableEntity, `{`: http.StatusUnprocessableEntity, ``: http.StatusUnprocessableEntity} {
		if got := do(h, http.MethodPut, "/v1/config/qa", body).Code; got != want {
			t.Errorf("body %q = %d, want %d", body, got, want)
		}
	}
}

func TestConfigAPI_AC5_RollbackCreatesANewRevisionAndGetReturnsTheTarget(t *testing.T) {
	h, _ := setup(t, testProject)
	first := decode[struct{ Revision revisionBody }](t, do(h, http.MethodPut, "/v1/config/thresholds", `{"coverageChangedPct":85}`)).Revision
	do(h, http.MethodPut, "/v1/config/thresholds", `{"coverageChangedPct":95}`)

	rec := do(h, http.MethodPost, "/v1/config/revisions/"+first.ID+"/rollback", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("rollback = %d: %s", rec.Code, rec.Body)
	}
	rb := decode[struct{ Revision revisionBody }](t, rec).Revision
	if rb.ID == first.ID || rb.RollbackOf != first.ID || rb.Actor != "user-42" {
		t.Errorf("rollback revision = %+v", rb)
	}
	one := decode[struct{ Config map[string]any }](t, do(h, http.MethodGet, "/v1/config/thresholds", ""))
	if one.Config["coverageChangedPct"] != 85.0 {
		t.Errorf("after rollback = %v", one.Config["coverageChangedPct"])
	}
	items := decode[struct{ Items []revisionBody }](t, do(h, http.MethodGet, RevisionsPath+"?kind=thresholds&limit=10", "")).Items
	if len(items) != 3 {
		t.Errorf("%d revisions, want 3", len(items))
	}
	if got := do(h, http.MethodPost, "/v1/config/revisions/nope/rollback", "").Code; got != http.StatusNotFound {
		t.Errorf("unknown revision = %d, want 404", got)
	}
}

func TestConfigAPI_AC6_ErrorsAndProjectScoping(t *testing.T) {
	h, _ := setup(t, "")
	if got := do(h, http.MethodGet, Path, "").Code; got != http.StatusBadRequest {
		t.Errorf("no project = %d, want 400", got)
	}
	h, _ = setup(t, "p-missing")
	if got := do(h, http.MethodGet, Path, "").Code; got != http.StatusNotFound {
		t.Errorf("unknown project = %d, want 404", got)
	}
	h, _ = setup(t, testProject)
	if got := do(h, http.MethodGet, "/v1/config/secrets", "").Code; got != http.StatusNotFound {
		t.Errorf("unknown kind = %d, want 404", got)
	}
	if got := do(h, http.MethodPut, "/v1/config/secrets", `{}`).Code; got != http.StatusNotFound {
		t.Errorf("PUT unknown kind = %d, want 404", got)
	}
	if got := do(h, http.MethodGet, RevisionsPath+"?kind=secrets", "").Code; got != http.StatusUnprocessableEntity {
		t.Errorf("revisions with an unknown kind = %d, want 422", got)
	}
	if got := do(h, http.MethodGet, RevisionsPath+"?limit=0", "").Code; got != http.StatusBadRequest {
		t.Errorf("limit 0 = %d, want 400", got)
	}
	big := `{"voice":{"paths":["` + strings.Repeat("x", 2<<20) + `"]}}`
	if got := do(h, http.MethodPut, "/v1/config/qa", big).Code; got != http.StatusRequestEntityTooLarge {
		t.Errorf("2 MiB body = %d, want 413", got)
	}
}

func TestConfigAPI_AC6_PutNeedsACallerSubject(t *testing.T) {
	store := lib.NewMemoryStore(testProject)
	engine, _ := lib.New(lib.Options{Store: store})
	r := chi.NewRouter()
	Mount(r, Config{Engine: engine, Project: func(context.Context) string { return testProject }})
	if got := do(r, http.MethodPut, "/v1/config/qa", `{}`).Code; got != http.StatusUnauthorized {
		t.Errorf("PUT without claims = %d, want 401", got)
	}
	if got := do(r, http.MethodPost, SyncPath, `{"direction":"pull"}`).Code; got != http.StatusUnauthorized {
		t.Errorf("sync without claims = %d, want 401", got)
	}
}

func TestConfigAPI_AC6_SyncWithoutARepositoryIsAConflictAndABadDirectionIs422(t *testing.T) {
	h, _ := setup(t, testProject)
	if got := do(h, http.MethodPost, SyncPath, `{"direction":"pull"}`).Code; got != http.StatusConflict {
		t.Errorf("pull without a repo = %d, want 409", got)
	}
	if got := do(h, http.MethodPost, SyncPath, `{"direction":"push"}`).Code; got != http.StatusConflict {
		t.Errorf("push without a repo = %d, want 409", got)
	}
	if got := do(h, http.MethodPost, SyncPath, `{"direction":"up"}`).Code; got != http.StatusUnprocessableEntity {
		t.Errorf("bad direction = %d, want 422", got)
	}
	if got := do(h, http.MethodPost, SyncPath, `{"direction":"pull","extra":1}`).Code; got != http.StatusBadRequest {
		t.Errorf("unknown field = %d, want 400", got)
	}
}

func TestConfigAPI_AC6_NoEngineMountsNothing(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, Config{})
	if got := do(r, http.MethodGet, Path, "").Code; got != http.StatusNotFound {
		t.Errorf("unmounted = %d, want 404", got)
	}
}

// racingStore commits a competing write of the same kind the first time the
// engine reads a revision after one of its own appends, which is the window a
// handler that reads the effective view outside the write lock would hit.
type racingStore struct {
	*lib.MemoryStore
	mu    sync.Mutex
	armed bool
	racer func()
}

func (s *racingStore) Append(ctx context.Context, rev lib.Revision, settings lib.Doc) error {
	if err := s.MemoryStore.Append(ctx, rev, settings); err != nil {
		return err
	}
	s.mu.Lock()
	s.armed = s.racer != nil
	s.mu.Unlock()
	return nil
}

func (s *racingStore) Latest(ctx context.Context, projectID string, kind lib.Kind) (lib.Revision, bool, error) {
	s.mu.Lock()
	fire := s.armed
	s.armed = false
	s.mu.Unlock()
	if fire {
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.racer()
		}()
		select {
		case <-done:
		case <-time.After(300 * time.Millisecond):
		}
	}
	return s.MemoryStore.Latest(ctx, projectID, kind)
}

type writeBody struct {
	Revision   revisionBody `json:"revision"`
	RevisionID string       `json:"revisionId"`
	Created    bool         `json:"created"`
	Config     map[string]any
}

func racingSetup(t *testing.T) (http.Handler, *racingStore, *lib.Engine) {
	t.Helper()
	store := &racingStore{MemoryStore: lib.NewMemoryStore(testProject)}
	engine, err := lib.New(lib.Options{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	Mount(r, Config{
		Engine:  engine,
		Project: func(context.Context) string { return testProject },
		Claims:  func(context.Context) (common.Claims, bool) { return common.Claims{Subject: "user-42"}, true },
	})
	return r, store, engine
}

func TestConfigAPI_AC2_PutResponseDescribesTheRevisionItWrote(t *testing.T) {
	h, store, engine := racingSetup(t)
	store.racer = func() {
		if _, err := engine.Put(context.Background(), testProject, lib.KindThresholds, []byte(`{"coverageChangedPct":99}`), "racer"); err != nil {
			t.Errorf("competing write: %v", err)
		}
	}
	rec := do(h, http.MethodPut, "/v1/config/thresholds", `{"coverageChangedPct":85}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("PUT = %d: %s", rec.Code, rec.Body)
	}
	got := decode[writeBody](t, rec)
	if got.RevisionID != got.Revision.ID {
		t.Errorf("revisionId %q is not the revision written, %q", got.RevisionID, got.Revision.ID)
	}
	if got.Config["coverageChangedPct"] != 85.0 {
		t.Errorf("config coverageChangedPct = %v, want the 85 this request wrote", got.Config["coverageChangedPct"])
	}
}

func TestConfigAPI_AC5_RollbackResponseDescribesTheRevisionItWrote(t *testing.T) {
	h, store, engine := racingSetup(t)
	first := decode[writeBody](t, do(h, http.MethodPut, "/v1/config/thresholds", `{"coverageChangedPct":70}`))
	if rec := do(h, http.MethodPut, "/v1/config/thresholds", `{"coverageChangedPct":80}`); rec.Code != http.StatusCreated {
		t.Fatalf("second PUT = %d: %s", rec.Code, rec.Body)
	}
	store.racer = func() {
		if _, err := engine.Put(context.Background(), testProject, lib.KindThresholds, []byte(`{"coverageChangedPct":99}`), "racer"); err != nil {
			t.Errorf("competing write: %v", err)
		}
	}
	rec := do(h, http.MethodPost, "/v1/config/revisions/"+first.Revision.ID+"/rollback", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("rollback = %d: %s", rec.Code, rec.Body)
	}
	got := decode[writeBody](t, rec)
	if got.RevisionID != got.Revision.ID {
		t.Errorf("revisionId %q is not the revision written, %q", got.RevisionID, got.Revision.ID)
	}
	if got.Config["coverageChangedPct"] != 70.0 {
		t.Errorf("config coverageChangedPct = %v, want the 70 this rollback wrote", got.Config["coverageChangedPct"])
	}
}
