// Package voice holds the /v1/voice/* routes of qa-api: scenarios, compile,
// run, replay and promote, the route catalog, the artifact registry and route
// requests.
//
// Every route sits behind a gate that answers 403 {"code":"skill_disabled"}
// unless the project has the twoway-voice-e2e skill enabled, so a project
// without it cannot tell the routes exist. The first request that finds the
// skill enabled seeds the project's route catalog and artifact registry from
// examples/.forge/qa/voice.yaml.
//
// The handlers reach the V-tickets through ports (TwowayCompiler, Synthesizer,
// Mixer, Replay, ObjectStore). A port that is not wired makes compile, run,
// replay or promote answer 501 {"code":"not_implemented"}; the CRUD routes
// never depend on one. See docs/technical/api/voice-api.md.
package voice

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// SkillKey is the skill every /v1/voice/* route requires.
const SkillKey = "twoway-voice-e2e"

// Codes the voice routes add to the shared API error codes.
const (
	CodeSkillDisabled   = "skill_disabled"
	CodeNotImplemented  = "not_implemented"
	CodeUnknownRoute    = "unknown_route"
	CodeInvalidScenario = "invalid_scenario"
	CodeLintFailed      = "lint_failed"
	CodeNotCompiled     = "not_compiled"
	CodeNoResult        = "no_result"
)

const (
	// DefaultSkillTTL is how long a skill lookup is cached.
	DefaultSkillTTL = 30 * time.Second

	maxScenarioBytes = 1 << 20
	maxBodyBytes     = 64 << 10
)

// SkillChecker answers whether a project has a skill enabled. ports.Skills
// satisfies it.
type SkillChecker interface {
	Enabled(ctx context.Context, projectID, key string) (bool, error)
}

// Promoter turns a compiled scenario into a pull request that adds the twoway
// template and the WAV to the repository under test.
type Promoter interface {
	// Promote opens the pull request and returns its URL.
	Promote(ctx context.Context, req PromoteRequest) (prURL string, err error)
}

// PromoteRequest is what a Promoter needs.
type PromoteRequest struct {
	ProjectID string
	Scenario  Scenario
}

// ResultSource returns the twoway result of the scenario's last call, which
// the replay page renders. A missing result returns ports.ErrNotFound.
type ResultSource interface {
	Result(ctx context.Context, projectID, scenarioID string) (common.TwowayRunResult, error)
}

// Config is what Mount needs. Store and Skills are required; every other port
// may be nil, and the route that needs it then answers 501.
type Config struct {
	// Store persists scenarios, routes and artifact sources.
	Store Store
	// Skills tells whether the twoway skill is enabled for a project.
	Skills SkillChecker
	// Compiler, Synthesizer, Mixer and Objects serve compile.
	Compiler    ports.TwowayCompiler
	Synthesizer ports.Synthesizer
	Mixer       ports.Mixer
	Objects     ports.ObjectStore
	// Runs starts a run for the scenario.
	Runs ports.Runs
	// Replay renders the replay page; Results supplies what it renders.
	Replay  ports.Replay
	Results ResultSource
	// Approvals opens route requests.
	Approvals ports.Approvals
	// Promoter opens the promotion pull request.
	Promoter Promoter
	// Catalog loads the seed catalog. Nil reads DefaultSeedPath.
	Catalog func() (Catalog, error)
	// Claims reads the caller's claims. Nil uses auth.ClaimsFrom.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Project reads the project the middleware verified. Nil uses auth.ProjectFrom.
	Project func(ctx context.Context) string
	// Now is the clock of the skill cache. Nil uses time.Now.
	Now func() time.Time
	// SkillTTL is the cache lifetime of a skill lookup. Zero is DefaultSkillTTL.
	SkillTTL time.Duration
}

// API is the mounted voice API.
type API struct {
	cfg Config

	mu     sync.Mutex
	skills map[string]skillEntry
	seeded map[string]bool
}

type skillEntry struct {
	enabled bool
	until   time.Time
}

// Mount registers the /v1/voice/* routes on r, which must sit inside the auth
// middleware group, and returns the API so the process can subscribe
// HandleSkillChanged to com.forgeqa.skill.changed. A route and its role line in
// pkg/lib/auth/routes.go go together.
func Mount(r chi.Router, cfg Config) *API {
	if cfg.Claims == nil {
		cfg.Claims = auth.ClaimsFrom
	}
	if cfg.Project == nil {
		cfg.Project = auth.ProjectFrom
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.SkillTTL <= 0 {
		cfg.SkillTTL = DefaultSkillTTL
	}
	if cfg.Catalog == nil {
		cfg.Catalog = func() (Catalog, error) { return LoadCatalogFile(DefaultSeedPath) }
	}
	a := &API{cfg: cfg, skills: map[string]skillEntry{}, seeded: map[string]bool{}}
	r.Group(func(g chi.Router) {
		g.Use(a.requireSkill)
		g.Get("/v1/voice/scenarios", httpx.Handle(a.listScenarios))
		g.Post("/v1/voice/scenarios", httpx.Handle(a.createScenario))
		g.Get("/v1/voice/scenarios/{id}", httpx.Handle(a.getScenario))
		g.Put("/v1/voice/scenarios/{id}", httpx.Handle(a.updateScenario))
		g.Delete("/v1/voice/scenarios/{id}", httpx.Handle(a.deleteScenario))
		g.Post("/v1/voice/scenarios/{id}/compile", httpx.Handle(a.compileScenario))
		g.Post("/v1/voice/scenarios/{id}/run", httpx.Handle(a.runScenario))
		g.Get("/v1/voice/scenarios/{id}/replay", httpx.Handle(a.replayScenario))
		g.Post("/v1/voice/scenarios/{id}/promote", httpx.Handle(a.promoteScenario))
		g.Get("/v1/voice/routes", httpx.Handle(a.listRoutes))
		g.Post("/v1/voice/routes", httpx.Handle(a.createRoute))
		g.Put("/v1/voice/routes/{dest}", httpx.Handle(a.updateRoute))
		g.Get("/v1/voice/artifact-sources", httpx.Handle(a.listSources))
		g.Post("/v1/voice/artifact-sources", httpx.Handle(a.createSource))
		g.Post("/v1/voice/route-requests", httpx.Handle(a.createRouteRequest))
	})
	return a
}

// requireSkill is RequireSkill('twoway-voice-e2e'): 403 skill_disabled when the
// project has not enabled the skill, otherwise it makes sure the catalog is
// seeded and calls next.
func (a *API) requireSkill(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		projectID := a.cfg.Project(r.Context())
		if projectID == "" {
			httpx.WriteErr(w, r, httpx.BadRequest("a project is required: use the X-Forge-Project header"))
			return
		}
		enabled, err := a.skillEnabled(r.Context(), projectID)
		if err != nil {
			httpx.WriteErr(w, r, err)
			return
		}
		if !enabled {
			httpx.WriteError(w, http.StatusForbidden, CodeSkillDisabled, "the "+SkillKey+" skill is not enabled for this project")
			return
		}
		if err := a.ensureSeeded(r.Context(), projectID); err != nil {
			httpx.WriteErr(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *API) skillEnabled(ctx context.Context, projectID string) (bool, error) {
	now := a.cfg.Now()
	a.mu.Lock()
	e, ok := a.skills[projectID]
	a.mu.Unlock()
	if ok && now.Before(e.until) {
		return e.enabled, nil
	}
	enabled, err := a.cfg.Skills.Enabled(ctx, projectID, SkillKey)
	if err != nil {
		return false, err
	}
	a.mu.Lock()
	a.skills[projectID] = skillEntry{enabled: enabled, until: now.Add(a.cfg.SkillTTL)}
	a.mu.Unlock()
	return enabled, nil
}

// InvalidateSkill forgets the cached skill lookup of a project, so the next
// request asks again. A project that is enabled again is checked for seeding.
func (a *API) InvalidateSkill(projectID string) {
	a.mu.Lock()
	delete(a.skills, projectID)
	delete(a.seeded, projectID)
	a.mu.Unlock()
}

// HandleSkillChanged is the bus.Handler for com.forgeqa.skill.changed: a change
// to the twoway skill drops the cached lookup of its project.
func (a *API) HandleSkillChanged(_ context.Context, evt bus.CloudEvent) error {
	var data struct {
		ProjectID string `json:"projectId"`
		SkillKey  string `json:"skillKey"`
	}
	if err := evt.DecodeData(&data); err != nil {
		return err
	}
	if data.SkillKey == SkillKey && data.ProjectID != "" {
		a.InvalidateSkill(data.ProjectID)
	}
	return nil
}

// ensureSeeded fills an empty catalog from the seed file once per project and
// process. A seed file that cannot be read is logged and leaves the catalog
// empty; the project can still add routes by hand.
func (a *API) ensureSeeded(ctx context.Context, projectID string) error {
	a.mu.Lock()
	done := a.seeded[projectID]
	a.mu.Unlock()
	if done {
		return nil
	}
	cat, err := a.cfg.Catalog()
	if err != nil {
		l := log.FromCtx(ctx)
		l.Warn().Str("module", "voice").Err(err).Msg("voice_seed_unavailable")
		return nil
	}
	seeded, err := a.cfg.Store.SeedCatalog(ctx, projectID, cat.Routes, cat.Sources)
	if err != nil {
		return err
	}
	if seeded {
		l := log.FromCtx(ctx)
		l.Info().Str("module", "voice").Int("routes", len(cat.Routes)).Int("artifact_sources", len(cat.Sources)).Msg("voice_catalog_seeded")
	}
	a.mu.Lock()
	a.seeded[projectID] = true
	a.mu.Unlock()
	return nil
}

func apiErr(status int, code, msg string) *httpx.Error {
	return &httpx.Error{Status: status, Code: code, Message: msg}
}

func notImplemented(what string) *httpx.Error {
	return apiErr(http.StatusNotImplemented, CodeNotImplemented, what+" is not available yet")
}

func unknownRoute(dest string) *httpx.Error {
	return apiErr(http.StatusUnprocessableEntity, CodeUnknownRoute, "route "+quote(dest)+" is not in the route catalog")
}
