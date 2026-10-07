package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/voice"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func TestRoutes_VoiceMountsOnlyWhenConfigured(t *testing.T) {
	for name, cfg := range map[string]*voice.Config{
		"unconfigured": nil,
		"configured":   {Store: voice.NewMemStore(), Skills: fakes.NewSkills()},
	} {
		r := chi.NewRouter()
		registerRoutes(r, routeDeps{Voice: cfg})
		var voiceRoutes int
		_ = chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			if len(route) >= 10 && route[:10] == "/v1/voice/" {
				voiceRoutes++
				if _, ok := auth.Routes.Lookup(method, route); !ok {
					t.Errorf("%s: %s %s has no role rule", name, method, route)
				}
			}
			return nil
		})
		if (cfg != nil) != (voiceRoutes > 0) {
			t.Errorf("%s: %d voice routes mounted", name, voiceRoutes)
		}
	}
	r := chi.NewRouter()
	registerRoutes(r, routeDeps{Voice: &voice.Config{Store: voice.NewMemStore(), Skills: fakes.NewSkills(), Project: func(_ context.Context) string { return "p-hos" }}})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/voice/scenarios", http.NoBody))
	if rec.Code != http.StatusForbidden {
		t.Errorf("a project without the skill got %d, want 403", rec.Code)
	}
}
