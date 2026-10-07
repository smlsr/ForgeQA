package main

import (
	"context"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/debug"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/voice"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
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
	// Ports are the ports this process built. A handler whose port is nil
	// answers 501 or, for the skill gate, keeps its routes disabled.
	Ports ports.Deps
	// DB is the Postgres pool; nil keeps dev stores in memory.
	DB *db.DB
}

// registerRoutes mounts the /v1 routes of qa-api on r, which must already sit
// inside the auth middleware group. A ticket that adds a route adds exactly one
// line here and never edits another ticket's line.
func registerRoutes(r chi.Router, d routeDeps) {
	debug.Mount(r, debug.Config{Env: d.Env, Publisher: d.Publisher, Claims: d.Claims})
	voice.Mount(r, voice.Config{
		Claims: d.Claims, DB: d.DB, Skills: d.Ports.Skills, Runs: d.Ports.Runs, Approvals: d.Ports.Approvals,
		Synthesizer: d.Ports.Synthesizer, Mixer: d.Ports.Mixer, Compiler: d.Ports.TwowayCompiler, Objects: d.Ports.ObjectStore,
	})
}
