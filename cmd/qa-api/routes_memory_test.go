package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	memoryapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/memory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	libmemory "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/memory"
)

func TestRoutes_MemoryAndScoutMountOnlyWithTheirDependencies(t *testing.T) {
	claims := func(context.Context) (common.Claims, bool) { return common.Claims{Subject: "u"}, true }
	store := libmemory.NewMemStore()
	engine, err := libmemory.New(libmemory.Config{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	cfg := &memoryapi.Config{Memory: engine, Entries: store, Scout: memoryapi.NewMemScoutStore(), Claims: claims}

	for name, tc := range map[string]struct {
		memory *memoryapi.Config
		want   int
	}{
		"unwired": {nil, http.StatusNotFound},
		"wired":   {cfg, http.StatusBadRequest},
	} {
		r := chi.NewRouter()
		registerRoutes(r, routeDeps{Publisher: bus.NewFakeBus("qa-api"), Claims: claims, Memory: tc.memory})
		for _, path := range []string{"/v1/memory/render", "/v1/scout"} {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != tc.want {
				t.Errorf("%s: GET %s = %d, want %d (a wired route with no project is a 400, an unwired one a 404)", name, path, rec.Code, tc.want)
			}
		}
	}
}
