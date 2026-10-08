package auth_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

func limited(t *testing.T, rps float64, clk clock.Clock) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	r.Use(log.RequestLogger(zerolog.Nop()))
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.RateLimitWithClock(rps, clk))
		g.Get("/v1/ping", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	})
	return r
}

func TestAuth_RateLimit_TokenBucketPerSubject(t *testing.T) {
	clk := clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC))
	g := &rig{h: limited(t, 2, clk)}

	for i := 0; i < 2; i++ {
		if rec := g.do("GET", "/v1/ping", "", bearer(authtest.TokenT1QA)); rec.Code != http.StatusNoContent {
			t.Fatalf("request %d inside the burst: %d", i+1, rec.Code)
		}
	}
	rec := g.do("GET", "/v1/ping", "", bearer(authtest.TokenT1QA))
	wantError(t, rec, http.StatusTooManyRequests, "rate_limited")
	if rec.Header().Get("Retry-After") != "1" {
		t.Errorf("Retry-After = %q, want 1", rec.Header().Get("Retry-After"))
	}
	if rec := g.do("GET", "/v1/ping", "", bearer(authtest.TokenT1Admin)); rec.Code != http.StatusNoContent {
		t.Errorf("another subject shares the bucket: %d", rec.Code)
	}

	if err := clk.Sleep(context.Background(), 500*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if rec := g.do("GET", "/v1/ping", "", bearer(authtest.TokenT1QA)); rec.Code != http.StatusNoContent {
		t.Errorf("after 0.5 s one token is back: %d", rec.Code)
	}
	if rec := g.do("GET", "/v1/ping", "", bearer(authtest.TokenT1QA)); rec.Code != http.StatusTooManyRequests {
		t.Errorf("and only one: %d", rec.Code)
	}
}

func TestAuth_RateLimit_ZeroTurnsItOff(t *testing.T) {
	g := &rig{h: limited(t, 0, clock.Real{})}
	for i := 0; i < 100; i++ {
		if rec := g.do("GET", "/v1/ping", "", bearer(authtest.TokenT1QA)); rec.Code != http.StatusNoContent {
			t.Fatalf("request %d: %d", i+1, rec.Code)
		}
	}
}
