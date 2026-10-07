// Package voice holds the /v1/voice/* routes of qa-api: scenarios and their
// compile, run, replay and promote actions, the twoway route catalog, the
// artifact registry and route requests.
//
// Every route sits behind a skill gate: a project without the twoway-voice-e2e
// skill gets 403 skill_disabled. The first request after a project enables the
// skill seeds its catalog and registry from voice.yaml. Compile, run, replay and
// promote work through ports and engines that are injected; one that is not
// wired answers 501 not_implemented while CRUD keeps working.
package voice

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Error codes of the voice routes, next to the generic ones in httpx.
const (
	CodeSkillDisabled     = "skill_disabled"
	CodeSkillsUnavailable = "skills_unavailable"
	CodeNotImplemented    = "not_implemented"
	CodeUnknownRoute      = "unknown_route"
	CodeInvalidScenario   = "invalid_scenario"
	CodeInvalidRoute      = "invalid_route"
	CodeInvalidSource     = "invalid_source"
	CodeInvalidRequest    = "invalid_request"
	CodeLintFailed        = "lint_failed"
	CodeNeedsRoute        = "needs_route"
	CodeNotCompiled       = "not_compiled"
	CodeRunLocked         = "run_locked"
	CodeNoReplay          = "no_replay"
	CodeRunNotFound       = "run_not_found"
)

const (
	maxBodyBytes = 1 << 20
)

// Config is what Mount needs. Only Claims is required; an engine left nil
// turns the routes that need it into 501.
type Config struct {
	// Claims returns the caller's claims put on the context by the auth middleware.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Project returns the project the auth middleware verified. Defaults to auth.ProjectFrom.
	Project func(ctx context.Context) string

	// Store keeps scenarios, routes and sources. When nil, DB selects Postgres
	// and no DB selects memory.
	Store Store
	// DB backs the Postgres store.
	DB *db.DB

	// Skills answers whether the twoway skill is enabled. Nil keeps every project disabled.
	Skills ports.Skills
	// Runs starts the run of POST …/run.
	Runs ports.Runs
	// Approvals opens the route_request approval.
	Approvals ports.Approvals
	// Synthesizer, Mixer, Compiler and Objects are the engines of POST …/compile.
	Synthesizer ports.Synthesizer
	Mixer       ports.Mixer
	Compiler    ports.TwowayCompiler
	Objects     ports.ObjectStore
	// Replay renders GET …/replay.
	Replay ReplaySource
	// Promoter opens the suite-promotion pull request.
	Promoter Promoter

	// SeedFile is the voice.yaml read on first enable. Defaults to DefaultSeedFile.
	SeedFile string
	// CacheTTL is the skill gate cache lifetime. Defaults to DefaultCacheTTL.
	CacheTTL time.Duration
	// Now is the clock of the gate cache. Defaults to time.Now.
	Now func() time.Time
}

type handlers struct {
	cfg   Config
	store Store
	gate  *Gate

	seedMu sync.Mutex
	seeded map[string]bool
}

// Mount registers the /v1/voice routes on r and returns the gate, whose
// HandleSkillChanged the process subscribes to com.forgeqa.skill.changed. r must
// sit inside the auth middleware group. Every route is listed in
// pkg/lib/auth/routes.go.
func Mount(r chi.Router, cfg Config) *Gate {
	h := newHandlers(cfg)
	r.Group(func(g chi.Router) {
		g.Use(h.requireSkill)

		g.Get("/v1/voice/scenarios", handle(h.listScenarios))
		g.Post("/v1/voice/scenarios", handle(h.createScenario))
		g.Get("/v1/voice/scenarios/{id}", handle(h.getScenario))
		g.Put("/v1/voice/scenarios/{id}", handle(h.updateScenario))
		g.Delete("/v1/voice/scenarios/{id}", handle(h.deleteScenario))
		g.Post("/v1/voice/scenarios/{id}/compile", handle(h.compileScenario))
		g.Post("/v1/voice/scenarios/{id}/run", handle(h.runScenario))
		g.Get("/v1/voice/scenarios/{id}/replay", handle(h.replayScenario))
		g.Post("/v1/voice/scenarios/{id}/promote", handle(h.promoteScenario))

		g.Get("/v1/voice/routes", handle(h.listRoutes))
		g.Post("/v1/voice/routes", handle(h.createRoute))
		g.Put("/v1/voice/routes/{dest}", handle(h.updateRoute))

		g.Get("/v1/voice/artifact-sources", handle(h.listSources))
		g.Post("/v1/voice/artifact-sources", handle(h.createSource))

		g.Post("/v1/voice/route-requests", handle(h.createRouteRequest))
	})
	return h.gate
}

func newHandlers(cfg Config) *handlers {
	if cfg.Project == nil {
		cfg.Project = auth.ProjectFrom
	}
	if cfg.SeedFile == "" {
		cfg.SeedFile = DefaultSeedFile
	}
	store := cfg.Store
	switch {
	case store != nil:
	case cfg.DB != nil:
		store = NewGormStore(cfg.DB, cfg.Claims)
	default:
		store = NewMemStore()
	}
	return &handlers{
		cfg: cfg, store: store, seeded: map[string]bool{},
		gate: NewGate(cfg.Skills, cfg.CacheTTL, cfg.Now),
	}
}

// requireSkill is RequireSkill('twoway-voice-e2e'): 403 skill_disabled unless
// the project has the skill, otherwise it makes sure the project is seeded.
func (h *handlers) requireSkill(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		project := h.cfg.Project(r.Context())
		if project == "" {
			httpx.WriteError(w, http.StatusBadRequest, httpx.CodeBadRequest, "a project is required")
			return
		}
		enabled, err := h.gate.Enabled(r.Context(), project)
		if err != nil {
			l := log.FromCtx(r.Context())
			l.Error().Err(err).Msg("voice_skill_check_failed")
			httpx.WriteError(w, http.StatusServiceUnavailable, CodeSkillsUnavailable, "the skill catalog is unavailable")
			return
		}
		if !enabled {
			httpx.WriteError(w, http.StatusForbidden, CodeSkillDisabled, "the "+SkillKey+" skill is not enabled for this project")
			return
		}
		if err := h.ensureSeeded(r.Context(), project); err != nil {
			httpx.WriteErr(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ensureSeeded fills the catalog and the registry of a project from voice.yaml
// the first time the project is seen enabled. A seed file that cannot be read is
// logged once and leaves the catalog empty; a store failure is retried.
func (h *handlers) ensureSeeded(ctx context.Context, project string) error {
	h.seedMu.Lock()
	defer h.seedMu.Unlock()
	if h.seeded[project] {
		return nil
	}
	routes, sources, err := loadSeed(h.cfg.SeedFile)
	if err != nil {
		l := log.FromCtx(ctx)
		l.Warn().Err(err).Msg("voice_seed_unavailable")
		h.seeded[project] = true
		return nil
	}
	done, err := h.store.Seed(ctx, project, routes, sources)
	if err != nil {
		return err
	}
	if done {
		l := log.FromCtx(ctx)
		l.Info().
			Int("routes", len(routes)).Int("sources", len(sources)).Msg("voice_seeded")
	}
	h.seeded[project] = true
	return nil
}

// apiErr builds an error the httpx writer renders as {code, message}.
func apiErr(status int, code, msg string) *httpx.Error {
	return &httpx.Error{Status: status, Code: code, Message: msg}
}

func notImplemented(what string) *httpx.Error {
	return apiErr(http.StatusNotImplemented, CodeNotImplemented, what+" is not available yet")
}

// storeErr maps a Store failure to an API error. what names the thing for the message.
func storeErr(err error, what string) error {
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return httpx.NotFound(what + " not found")
	case errors.Is(err, ports.ErrConflict):
		return httpx.Conflict(what + " already exists")
	default:
		return err
	}
}

// bodyError is an error with a JSON body of its own, for responses that carry
// more than {code, message}.
type bodyError struct {
	status int
	body   any
}

func (e *bodyError) Error() string { return http.StatusText(e.status) }

// handle runs fn and writes the error it returns: a bodyError as is, anything
// else through httpx.
func handle(fn httpx.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := fn(w, r)
		if err == nil {
			return
		}
		var be *bodyError
		if errors.As(err, &be) {
			_ = httpx.WriteJSON(w, be.status, be.body)
			return
		}
		httpx.WriteErr(w, r, err)
	}
}
