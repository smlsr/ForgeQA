package main

import (
	"context"

	"github.com/go-chi/chi/v5"

	artifactsapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/artifacts"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/debug"
	libraryapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/library"
	modelsapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/repo"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/skills"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/voice"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
)

// routeDeps is what route registration takes from the process.
type routeDeps struct {
	// Env is QA_ENV.
	Env string
	// Publisher is the bus publisher of this process.
	Publisher bus.Publisher
	// Claims reads the caller's claims from the request context, where the
	// UnpackToken middleware put them.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Skills serves the skills API. Nil leaves its routes unmounted until the
	// process builds the service from the K-001 store.
	Skills *skills.Service
	// Voice configures the /v1/voice routes. Nil leaves them unmounted.
	Voice *voice.Config
	// Library is the store and engine behind /v1/library. Without both, the
	// library routes are not mounted.
	Library libraryapi.Config
	// ModelRoutes serves GET and PUT /v1/models/routes. Its Store is nil until
	// the composition root builds the model router (P-013); the routes are then
	// not mounted.
	ModelRoutes models.Resolver
	// ModelProber serves POST /v1/models/probe; nil leaves it unmounted.
	ModelProber modelsapi.Prober
	// Artifacts serves GET /v1/artifacts/{id} and GET /v1/runs/{id}/artifacts.
	// Without an Index, Store and Directory its routes are not mounted. The fs
	// store's public GET /v1/objects/{token} is mounted by the composition
	// root through artifactsapi.MountPublic, outside the bearer group.
	Artifacts artifactsapi.Config
	// Repos resolves the repositories of a project for the /v1/repo routes.
	// Nil answers those routes with 503 repo_unavailable.
	Repos repo.Resolver
}

// registerRoutes mounts the /v1 routes of qa-api on r, which must already sit
// inside the auth middleware group. A ticket that adds a route adds exactly one
// line here and never edits another ticket's line.
func registerRoutes(r chi.Router, d routeDeps) {
	debug.Mount(r, debug.Config{Env: d.Env, Publisher: d.Publisher, Claims: d.Claims})
	skills.Mount(r, d.Skills)
	if d.Voice != nil {
		voice.Mount(r, *d.Voice)
	}
	libraryapi.Mount(r, d.Library)
	modelsapi.Mount(r, modelsapi.Config{Resolver: d.ModelRoutes, Prober: d.ModelProber, Project: auth.ProjectFrom})
	artifactsapi.Mount(r, d.Artifacts)
	repo.Mount(r, repo.Config{Repos: d.Repos, Claims: d.Claims})
}
