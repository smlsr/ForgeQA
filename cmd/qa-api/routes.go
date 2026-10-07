package main

import (
	"context"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/debug"
	modelsapi "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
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
	// Models is the model router; nil leaves /v1/models/* unmounted.
	Models *models.Router
}

// registerRoutes mounts the /v1 routes of qa-api on r, which must already sit
// inside the auth middleware group. A ticket that adds a route adds exactly one
// line here and never edits another ticket's line.
func registerRoutes(r chi.Router, d routeDeps) {
	debug.Mount(r, debug.Config{Env: d.Env, Publisher: d.Publisher, Claims: d.Claims})
	modelsapi.Mount(r, modelsapi.Config{Router: d.Models})
}
