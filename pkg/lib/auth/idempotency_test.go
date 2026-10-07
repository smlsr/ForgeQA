package auth_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
)

func qaPost(g *rig, body string, extra ...reqOpt) *httptest.ResponseRecorder {
	opts := append([]reqOpt{bearer(authtest.TokenT1QA), header("X-Forge-Project", authtest.ProjectHOS)}, extra...)
	return g.do("POST", "/v1/runs", body, opts...)
}

func TestAuth_AC5_SameKeyAndBodyReplaysTheFirstResponse(t *testing.T) {
	g := newRig(t)
	body := `{"key":"X","name":"Y"}`
	first := qaPost(g, body, header("Idempotency-Key", "k-1"))
	second := qaPost(g, body, header("Idempotency-Key", "k-1"))

	if first.Code != http.StatusCreated || second.Code != http.StatusCreated {
		t.Fatalf("statuses %d and %d, want 201 twice", first.Code, second.Code)
	}
	if g.creates.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", g.creates.Load())
	}
	if first.Body.String() != second.Body.String() {
		t.Errorf("replayed body %q differs from first %q", second.Body.String(), first.Body.String())
	}
	if first.Header().Get("Idempotent-Replayed") != "" {
		t.Error("the first response is marked as replayed")
	}
	if second.Header().Get("Idempotent-Replayed") != "true" {
		t.Errorf("Idempotent-Replayed = %q, want true", second.Header().Get("Idempotent-Replayed"))
	}
	if second.Header().Get("Location") != first.Header().Get("Location") || second.Header().Get("Content-Type") != "application/json" {
		t.Errorf("replay lost headers: %v vs %v", second.Header(), first.Header())
	}
}

func TestAuth_AC5_SameKeyWithAnotherBodyIs409(t *testing.T) {
	g := newRig(t)
	qaPost(g, `{"key":"X"}`, header("Idempotency-Key", "k-2"))
	rec := qaPost(g, `{"key":"Z"}`, header("Idempotency-Key", "k-2"))
	wantError(t, rec, http.StatusConflict, "idempotency_conflict")
	if g.creates.Load() != 1 {
		t.Fatalf("handler ran %d times, want 1", g.creates.Load())
	}
}

func TestAuth_Idempotency_KeyIsPerProjectAndPerRoute(t *testing.T) {
	g := newRig(t)
	body := `{"a":1}`
	qaPost(g, body, header("Idempotency-Key", "shared"))

	other := g.do("POST", "/v1/runs", body, bearer(authtest.TokenT1Loom), header("X-Forge-Project", authtest.ProjectLoom), header("Idempotency-Key", "shared"))
	if other.Code != http.StatusCreated || other.Header().Get("Idempotent-Replayed") != "" {
		t.Errorf("another project replayed the key: %d %v", other.Code, other.Header())
	}
	if g.creates.Load() != 2 {
		t.Fatalf("handler ran %d times, want 2", g.creates.Load())
	}

	// Same project, key and body but another path is a different request.
	elsewhere := g.do("POST", "/v1/projects", body, bearer(authtest.TokenT1Admin), header("X-Forge-Project", authtest.ProjectHOS), header("Idempotency-Key", "shared"))
	wantError(t, elsewhere, http.StatusConflict, "idempotency_conflict")
}

func TestAuth_Idempotency_OnlyCreatingPostsWithAKeyInsideAProject(t *testing.T) {
	g := newRig(t)
	body := `{"a":1}`
	for i := 0; i < 2; i++ {
		qaPost(g, body) // no key
	}
	if g.creates.Load() != 2 {
		t.Fatalf("no key: handler ran %d times, want 2", g.creates.Load())
	}
	for i := 0; i < 2; i++ {
		// POST /v1/projects is tenant level: no project on the context.
		g.do("POST", "/v1/projects", body, bearer(authtest.TokenT1Admin), header("Idempotency-Key", "k-t"))
	}
	if g.creates.Load() != 4 {
		t.Fatalf("outside a project: handler ran %d times in total, want 4", g.creates.Load())
	}
	for i := 0; i < 2; i++ {
		g.do("GET", "/v1/ping", "", bearer(authtest.TokenT1QA), header("Idempotency-Key", "k-g"))
	}
}

func TestAuth_Idempotency_FailuresAreNotStored(t *testing.T) {
	g := newRig(t)
	// A viewer is refused with 403 before the handler: nothing is stored, and the
	// same key works for an allowed caller afterwards.
	qaPost2 := func(token string) *httptest.ResponseRecorder {
		return g.do("POST", "/v1/runs", `{}`, bearer(token), header("X-Forge-Project", authtest.ProjectHOS), header("Idempotency-Key", "k-f"))
	}
	if rec := qaPost2(authtest.TokenT1Viewer); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer got %d", rec.Code)
	}
	rec := qaPost2(authtest.TokenT1QA)
	if rec.Code != http.StatusCreated || rec.Header().Get("Idempotent-Replayed") != "" {
		t.Fatalf("after a refusal: %d %v", rec.Code, rec.Header())
	}
}

func TestAuth_Idempotency_TTLIs24Hours(t *testing.T) {
	now := time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)
	store := &auth.MemoryIdempotencyStore{Now: func() time.Time { return now }}
	g := newRig(t, func(c *rigConfig) { c.store = store })
	qaPost(g, `{}`, header("Idempotency-Key", "k-ttl"))

	now = now.Add(auth.IdempotencyTTL - time.Minute)
	if rec := qaPost(g, `{}`, header("Idempotency-Key", "k-ttl")); rec.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("23h59m later the response was not replayed")
	}
	now = now.Add(2 * time.Minute)
	rec := qaPost(g, `{"different":true}`, header("Idempotency-Key", "k-ttl"))
	if rec.Code != http.StatusCreated || rec.Header().Get("Idempotent-Replayed") != "" {
		t.Fatalf("after 24h the key should be free: %d %v", rec.Code, rec.Header())
	}
	if g.creates.Load() != 2 {
		t.Fatalf("handler ran %d times, want 2", g.creates.Load())
	}
}

func TestAuth_Idempotency_ConcurrentSameKeyRunsTheHandlerOnce(t *testing.T) {
	g := newRig(t)
	var wg sync.WaitGroup
	replays := make(chan bool, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := qaPost(g, `{"same":true}`, header("Idempotency-Key", "k-race"))
			replays <- rec.Header().Get("Idempotent-Replayed") == "true"
		}()
	}
	wg.Wait()
	close(replays)
	n := 0
	for r := range replays {
		if r {
			n++
		}
	}
	if g.creates.Load() != 1 || n != 7 {
		t.Fatalf("handler ran %d times with %d replays, want 1 and 7", g.creates.Load(), n)
	}
}

func TestAuth_Idempotency_RejectsAnOversizedKey(t *testing.T) {
	g := newRig(t)
	rec := qaPost(g, `{}`, header("Idempotency-Key", strings.Repeat("k", 256)))
	wantError(t, rec, http.StatusBadRequest, "bad_request")
}
