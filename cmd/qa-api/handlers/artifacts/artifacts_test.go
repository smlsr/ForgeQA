package artifacts_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	artifactsapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/artifacts"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/evidence"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/objstore"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

var bg = context.Background()

// recordingStore wraps a store and records every SignedURL call. Its signed
// URLs point at a local server that serves the wrapped store, like a bucket.
type recordingStore struct {
	ports.ObjectStore
	mu    sync.Mutex
	signs []string
	ttls  []time.Duration
	base  string
}

func (s *recordingStore) SignedURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.signs = append(s.signs, key)
	s.ttls = append(s.ttls, ttl)
	return s.base + "/dl/" + key + "?sig=abc", nil
}

func (s *recordingStore) signCalls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.signs...)
}

type rig struct {
	h     http.Handler
	store *recordingStore
	idx   *evidence.MemoryIndex
	svc   *evidence.Service
	runs  map[string]common.Run
}

func newRig(t *testing.T) *rig {
	t.Helper()
	inner := fakes.NewObjectStore()
	store := &recordingStore{ObjectStore: inner}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/dl/")
		rc, info, err := inner.Get(bg, key)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer func() { _ = rc.Close() }()
		w.Header().Set("Content-Type", info.ContentType)
		_, _ = io.Copy(w, rc)
	}))
	t.Cleanup(srv.Close)
	store.base = srv.URL

	idx := evidence.NewMemoryIndex()
	idx.AddProject(authtest.ProjectHOS, "t1", 0)
	idx.AddProject(authtest.ProjectLoom, "t1", 0)
	idx.AddProject(authtest.ProjectOther, "t2", 0)
	g := &rig{store: store, idx: idx, svc: evidence.New(store, idx), runs: map[string]common.Run{
		"run-hos":   {ID: "run-hos", ProjectID: authtest.ProjectHOS, TicketRef: "HOS-1", Pass: 1},
		"run-loom":  {ID: "run-loom", ProjectID: authtest.ProjectLoom, TicketRef: "LOOM-1", Pass: 1},
		"run-other": {ID: "run-other", ProjectID: authtest.ProjectOther, TicketRef: "OTH-1", Pass: 1},
	}}
	for id, run := range g.runs {
		idx.AddRun(id, run.ProjectID)
	}
	g.mount(t, store)
	return g
}

func (g *rig) mount(t *testing.T, store ports.ObjectStore) {
	t.Helper()
	cfg := artifactsapi.Config{Index: g.idx, Store: store, Directory: authtest.Directory(t)}
	aud := &auth.MemoryAuditor{}
	r := chi.NewRouter()
	artifactsapi.MountPublic(r, cfg)
	r.Group(func(v chi.Router) {
		v.Use(auth.Bearer(authtest.Unpacker(t)))
		v.Use(auth.Project(authtest.Directory(t), auth.Routes, aud))
		v.Use(auth.Require(auth.Routes, aud))
		artifactsapi.Mount(v, cfg)
	})
	g.h = r
}

func (g *rig) save(t *testing.T, run, kind, name, body string) common.ArtifactRef {
	t.Helper()
	ref, err := g.svc.Save(bg, g.runs[run], kind, name, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func (g *rig) get(path, token string, hdr ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, http.NoBody)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	g.h.ServeHTTP(rec, req)
	return rec
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestArtifacts_AC1_getRedirectsToASignedURLThatDownloadsIdenticalBytes(t *testing.T) {
	g := newRig(t)
	body := bytes.Repeat([]byte("<testcase/>\n"), 2<<20/12)
	ref, err := g.svc.Save(bg, g.runs["run-hos"], "junit", "junit.xml", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if ref.Key != "qa/t1/p-hos/HOS-1/pass1/junit.xml" {
		t.Fatalf("key = %q", ref.Key)
	}

	rec := g.get("/v1/artifacts/"+ref.ID, authtest.TokenT1QA)
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	loc := rec.Header().Get("Location")
	if !strings.Contains(loc, "/dl/"+ref.Key) || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("Location %q, Cache-Control %q", loc, rec.Header().Get("Cache-Control"))
	}
	if calls := g.store.signCalls(); len(calls) != 1 || calls[0] != ref.Key || g.store.ttls[0] != 15*time.Minute {
		t.Errorf("SignedURL calls = %v ttls %v, want one for the key with a 15 minute ttl", calls, g.store.ttls)
	}
	resp, err := http.Get(loc)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	got, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || digest(got) != ref.SHA256 || digest(got) != digest(body) {
		t.Errorf("download = %d, %d bytes, sha %s; want sha %s", resp.StatusCode, len(got), digest(got), ref.SHA256)
	}
}

func TestArtifacts_AC2_anotherProjectsArtifactIsNotFoundAndNothingIsSigned(t *testing.T) {
	g := newRig(t)
	hos := g.save(t, "run-hos", "junit", "junit.xml", "<x/>")
	other := g.save(t, "run-other", "log", "run.log", "x")

	cases := map[string]struct {
		token string
		hdr   []string
		id    string
	}{
		"loom token, no project header":             {token: authtest.TokenT1Loom, id: hos.ID},
		"loom token naming its own project":         {token: authtest.TokenT1Loom, hdr: []string{"X-Forge-Project", authtest.ProjectLoom}, id: hos.ID},
		"other tenant":                              {token: authtest.TokenT2QA, id: hos.ID},
		"own token, artifact of another tenant":     {token: authtest.TokenT1QA, id: other.ID},
		"hos token naming another project":          {token: authtest.TokenT1QA, hdr: []string{"X-Forge-Project", authtest.ProjectHOS}, id: other.ID},
		"unknown id":                                {token: authtest.TokenT1QA, id: "01UNKNOWN"},
		"viewer of hos, artifact of another tenant": {token: authtest.TokenT1Viewer, id: other.ID},
	}
	for name, c := range cases {
		rec := g.get("/v1/artifacts/"+c.id, c.token, c.hdr...)
		var body struct{ Code, Message string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusNotFound || body.Code != "not_found" {
			t.Errorf("%s: status %d body %s, want 404 not_found", name, rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), hos.Key) || strings.Contains(rec.Body.String(), "p-hos") || rec.Header().Get("Location") != "" {
			t.Errorf("%s: the response names the artifact: %s %v", name, rec.Body, rec.Header())
		}
	}
	if calls := g.store.signCalls(); len(calls) != 0 {
		t.Errorf("SignedURL was called for refused requests: %v", calls)
	}
	if rec := g.get("/v1/artifacts/"+hos.ID, authtest.TokenT1Admin); rec.Code != http.StatusFound {
		t.Errorf("tenant admin: status %d", rec.Code)
	}
	if rec := g.get("/v1/artifacts/"+hos.ID, authtest.TokenT1Viewer); rec.Code != http.StatusFound {
		t.Errorf("viewer of p-hos: status %d", rec.Code)
	}
}

func TestArtifacts_AC2_authenticationIsRequired(t *testing.T) {
	g := newRig(t)
	ref := g.save(t, "run-hos", "log", "run.log", "x")
	for _, tok := range []string{"", "tok-nope", authtest.TokenExpired} {
		if rec := g.get("/v1/artifacts/"+ref.ID, tok); rec.Code != http.StatusUnauthorized {
			t.Errorf("token %q: status %d, want 401", tok, rec.Code)
		}
		if rec := g.get("/v1/runs/run-hos/artifacts", tok); rec.Code != http.StatusUnauthorized {
			t.Errorf("list, token %q: status %d, want 401", tok, rec.Code)
		}
	}
	if calls := g.store.signCalls(); len(calls) != 0 {
		t.Errorf("SignedURL calls = %v", calls)
	}
}

type listBody struct {
	Items []struct {
		ID, RunID, Kind, Key, SHA256, ContentType string
		Bytes                                     int64
		CreatedAt                                 time.Time
	}
	NextCursor *string
}

func TestArtifacts_AC1_runArtifactsListFiltersByKindAndPages(t *testing.T) {
	g := newRig(t)
	g.save(t, "run-hos", "junit", "junit.xml", "<x/>")
	g.save(t, "run-hos", "video", "flow.webm", "webm")
	g.save(t, "run-hos", "log", "run.log", "log")
	g.save(t, "run-hos", "junit", "unit/junit.xml", "<y/>")
	g.save(t, "run-loom", "junit", "junit.xml", "<z/>")

	var all listBody
	rec := g.get("/v1/runs/run-hos/artifacts", authtest.TokenT1QA)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &all) != nil || len(all.Items) != 4 || all.NextCursor != nil {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}
	for _, it := range all.Items {
		if it.RunID != "run-hos" || it.SHA256 == "" || !strings.HasPrefix(it.Key, "qa/t1/p-hos/HOS-1/pass1/") || it.CreatedAt.IsZero() {
			t.Errorf("item = %+v", it)
		}
	}
	if all.Items[1].ContentType != "video/webm" {
		t.Errorf("content type of flow.webm = %q", all.Items[1].ContentType)
	}

	var junit listBody
	rec = g.get("/v1/runs/run-hos/artifacts?kind=junit", authtest.TokenT1QA)
	if json.Unmarshal(rec.Body.Bytes(), &junit) != nil || len(junit.Items) != 2 {
		t.Errorf("kind filter = %s", rec.Body)
	}

	var seen []string
	cursor := ""
	for page := 0; page < 10; page++ {
		url := "/v1/runs/run-hos/artifacts?limit=3"
		if cursor != "" {
			url += "&cursor=" + cursor
		}
		var b listBody
		rec := g.get(url, authtest.TokenT1QA)
		if json.Unmarshal(rec.Body.Bytes(), &b) != nil {
			t.Fatal(rec.Body)
		}
		for _, it := range b.Items {
			seen = append(seen, it.ID)
		}
		if b.NextCursor == nil {
			break
		}
		cursor = *b.NextCursor
	}
	if len(seen) != 4 || seen[0] != all.Items[0].ID || seen[3] != all.Items[3].ID {
		t.Errorf("paged ids = %v, want the four in order", seen)
	}

	var none listBody
	rec = g.get("/v1/runs/run-hos/artifacts?kind=har", authtest.TokenT1QA)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &none) != nil || none.Items == nil || len(none.Items) != 0 {
		t.Errorf("empty kind = %d %s, want an empty items array", rec.Code, rec.Body)
	}
	if rec := g.get("/v1/runs/run-hos/artifacts?limit=0", authtest.TokenT1QA); rec.Code != http.StatusBadRequest {
		t.Errorf("limit=0: status %d", rec.Code)
	}
}

func TestArtifacts_AC2_runArtifactsOfAnotherProjectAreNotFound(t *testing.T) {
	g := newRig(t)
	g.save(t, "run-hos", "junit", "junit.xml", "<x/>")
	empty := g.get("/v1/runs/run-hos/artifacts", authtest.TokenT1Loom)
	unknown := g.get("/v1/runs/run-none/artifacts", authtest.TokenT1Loom)
	for name, rec := range map[string]*httptest.ResponseRecorder{"another project": empty, "unknown run": unknown} {
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "junit") {
			t.Errorf("%s: status %d body %s", name, rec.Code, rec.Body)
		}
	}
	if empty.Body.String() != unknown.Body.String() {
		t.Errorf("a run of another project answers differently from an unknown run:\n%s\n%s", empty.Body, unknown.Body)
	}
	if rec := g.get("/v1/runs/run-other/artifacts", authtest.TokenT1Admin); rec.Code != http.StatusNotFound {
		t.Errorf("tenant admin reading another tenant's run: status %d", rec.Code)
	}
}

func fsRig(t *testing.T) (*rig, *objstore.FS, *time.Time) {
	t.Helper()
	clock := time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)
	store, err := objstore.NewFS(objstore.FSConfig{
		Root: t.TempDir(), SignKey: []byte("0123456789abcdef"), Now: func() time.Time { return clock },
	})
	if err != nil {
		t.Fatal(err)
	}
	g := newRig(t)
	g.svc = evidence.New(store, g.idx)
	g.mount(t, store)
	return g, store, &clock
}

func TestArtifacts_AC1_fsStoreStreamsTheBytesItself(t *testing.T) {
	g, _, _ := fsRig(t)
	body := strings.Repeat("0123456789", 1000)
	ref := g.save(t, "run-hos", "video", "flow.webm", body)

	rec := g.get("/v1/artifacts/"+ref.ID, authtest.TokenT1QA)
	if rec.Code != http.StatusOK || rec.Body.String() != body {
		t.Fatalf("status %d, %d bytes", rec.Code, rec.Body.Len())
	}
	h := rec.Header()
	if h.Get("Content-Type") != "video/webm" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "private, no-store" ||
		h.Get("Content-Disposition") != `attachment; filename="flow.webm"` || h.Get("Content-Security-Policy") != "sandbox" {
		t.Errorf("headers = %v", h)
	}
	if h.Get("Location") != "" {
		t.Error("an fs download must not redirect")
	}
	rec = g.get("/v1/artifacts/"+ref.ID, authtest.TokenT1QA, "Range", "bytes=10-19")
	if rec.Code != http.StatusPartialContent || rec.Body.String() != body[10:20] {
		t.Errorf("range request = %d %q", rec.Code, rec.Body)
	}
	if rec := g.get("/v1/artifacts/"+ref.ID, authtest.TokenT1Loom); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "0123") {
		t.Errorf("loom token read an hos artifact: %d", rec.Code)
	}
}

func TestArtifacts_AC1_fsSignedURLIsServedByTokenWithoutABearerToken(t *testing.T) {
	g, store, clock := fsRig(t)
	ref := g.save(t, "run-hos", "log", "run.log", "log body")
	u, err := store.SignedURL(bg, ref.Key, objstore.SignedURLTTL)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(u, "/v1/objects/") {
		t.Fatalf("signed url = %q", u)
	}
	rec := g.get(u, "")
	if rec.Code != http.StatusOK || rec.Body.String() != "log body" || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" ||
		rec.Header().Get("Content-Disposition") != `attachment; filename="run.log"` {
		t.Errorf("signed download = %d %q %v", rec.Code, rec.Body, rec.Header())
	}
	token := strings.TrimPrefix(u, "/v1/objects/")
	for name, path := range map[string]string{
		"tampered": "/v1/objects/" + token[:len(token)-2] + "xx",
		"garbage":  "/v1/objects/abc",
	} {
		if rec := g.get(path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s token: status %d, want 404", name, rec.Code)
		}
	}
	*clock = clock.Add(objstore.SignedURLTTL + time.Second)
	if rec := g.get(u, ""); rec.Code != http.StatusNotFound {
		t.Errorf("expired token: status %d, want 404", rec.Code)
	}
}

func TestArtifacts_AC1_publicRouteIsAbsentForStoresThatSignThemselves(t *testing.T) {
	g := newRig(t)
	if rec := g.get("/v1/objects/abc", ""); rec.Code != http.StatusNotFound {
		t.Errorf("a non-fs store must not mount /v1/objects: status %d", rec.Code)
	}
}

func TestArtifacts_AC1_aConfigWithoutCollaboratorsMountsNothing(t *testing.T) {
	r := chi.NewRouter()
	artifactsapi.Mount(r, artifactsapi.Config{})
	artifactsapi.MountPublic(r, artifactsapi.Config{})
	for _, p := range []string{"/v1/artifacts/x", "/v1/runs/x/artifacts", "/v1/objects/x"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, http.NoBody))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404 from an empty router", p, rec.Code)
		}
	}
}

func TestArtifacts_AC1_aMissingObjectIsNotFound(t *testing.T) {
	g, store, _ := fsRig(t)
	ref := g.save(t, "run-hos", "log", "run.log", "x")
	if err := store.Delete(bg, ref.Key); err != nil {
		t.Fatal(err)
	}
	if rec := g.get("/v1/artifacts/"+ref.ID, authtest.TokenT1QA); rec.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", rec.Code)
	}
}

func TestArtifacts_theRouteTableListsBothAuthRoutes(t *testing.T) {
	for _, p := range []string{artifactsapi.ArtifactPath, artifactsapi.RunArtifactsPath} {
		rule, ok := auth.Routes.Lookup("GET", p)
		if !ok || !rule.Allows([]common.Role{common.RoleViewer}) {
			t.Errorf("GET %s: rule %+v found %v, want a viewer to pass", p, rule, ok)
		}
	}
}
