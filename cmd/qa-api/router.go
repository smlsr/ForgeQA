package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"

	apidoc "bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/openapi"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	qaotel "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

// Environment keys read by loadRouterOptions.
const (
	envQAEnv        = "QA_ENV"
	envCORSOrigins  = "QA_CORS_ORIGINS"
	envRateLimitRPS = "QA_RATE_LIMIT_RPS"

	defaultCORSOrigins  = "http://localhost:3100"
	defaultRateLimitRPS = 50.0
	// defaultSeedFile is the project list of a dev run without a database.
	defaultSeedFile = "fixtures/data/seed-projects.json"
)

// seedFile is the project list of a dev run without a database; tests point it
// at the fixture.
var seedFile = defaultSeedFile

// routerOptions is everything newAPIRouter needs from the process.
type routerOptions struct {
	// Env is QA_ENV.
	Env string
	// Registry holds the readiness checks behind /readyz.
	Registry *Registry
	// Logger is the process logger; the request logger adds service, module and req_id.
	Logger zerolog.Logger
	// Unpacker decodes bearer tokens. Nil refuses every /v1 request with 401.
	Unpacker auth.Unpacker
	// Directory answers project lookups and membership. Nil knows no project.
	Directory auth.Directory
	// Auditor records denied actions. Nil records nothing.
	Auditor auth.Auditor
	// Idempotency stores replayable responses. Nil keeps them in memory.
	Idempotency auth.IdempotencyStore
	// RateLimitRPS is QA_RATE_LIMIT_RPS; zero or less turns the limit off.
	RateLimitRPS float64
	// CORSOrigins is QA_CORS_ORIGINS split into origins.
	CORSOrigins []string
	// Publisher is the bus publisher the debug route uses. Nil leaves the debug
	// route unmounted even when Env is dev.
	Publisher bus.Publisher
	// Public mounts routes that must answer without a token (/openapi.json,
	// /intake/*). It receives the root router, outside the Bearer group.
	Public func(r chi.Router)
}

// refuseAll is the Unpacker of a router built without one: no token is valid.
type refuseAll struct{}

func (refuseAll) UnpackToken(string) (claims common.Claims, err error) {
	return claims, auth.ErrMalformed
}

// newAPIRouter builds the qa-api router:
//
//	RequestLogger (req_id) -> client IP -> Recoverer -> CORS -> OTel span
//	  /healthz, /readyz, o.Public routes                  no token
//	  /v1/...  Bearer -> RateLimit -> Project -> Require -> Idempotency -> handler
//
// The /v1 middleware runs after routing, because Project and Require read the
// registered route pattern, so a path that matches no route is a plain 404.
func newAPIRouter(o routerOptions) http.Handler {
	if o.Unpacker == nil {
		o.Unpacker = refuseAll{}
	}
	if o.Directory == nil {
		o.Directory = auth.NewMemoryDirectory()
	}
	if o.Idempotency == nil {
		o.Idempotency = &auth.MemoryIdempotencyStore{}
	}
	if o.Registry == nil {
		o.Registry = NewRegistry()
	}
	httpLogger := o.Logger.With().Str("service", serviceName).Str("module", "http").Logger()

	r := chi.NewRouter()
	r.Use(log.RequestLogger(httpLogger))
	r.Use(chimw.ClientIPFromRemoteAddr)
	r.Use(httpx.Recoverer)
	r.Use(httpx.CORS(o.CORSOrigins))
	r.Use(qaotel.HTTPMiddleware("api"))

	r.Get("/healthz", handleHealthz)
	r.Get("/readyz", handleReadyz(o.Registry, o.Logger))
	apidoc.MountPublic(r)
	if o.Public != nil {
		o.Public(r)
	}

	deps := routeDeps{Env: o.Env, Publisher: o.Publisher, Claims: auth.ClaimsFrom}
	if o.Publisher == nil {
		deps.Env = ""
	}
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(o.Unpacker))
		g.Use(auth.RateLimit(o.RateLimitRPS))
		g.Use(auth.Project(o.Directory, auth.Routes, o.Auditor))
		g.Use(auth.Require(auth.Routes, o.Auditor))
		g.Use(auth.Idempotency(o.Idempotency))
		registerRoutes(g, deps)
	})

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, httpx.CodeNotFound, "route not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, httpx.CodeMethodNotAllowed, "method not allowed")
	})
	return r
}

// loadRouterOptions reads the router configuration from the environment.
//
// The token mode comes from QA_UNPACK_TOKEN_MODE. With DATABASE_URL set, the
// project directory, the audit log and the idempotency store use Postgres and
// a "db" readiness check is registered. Without it, QA_ENV=dev runs on the
// seeded projects and in-memory stores, and any other environment keeps an
// empty directory, so no project resolves and every project route answers 404.
// A default stub token file that does not exist leaves the Unpacker nil, so
// every /v1 request is a 401. Both cases log a warning and keep /healthz up.
// An explicit setting that cannot be honoured (unknown mode, unreadable
// QA_UNPACK_STUB_FILE, bad QA_RATE_LIMIT_RPS, unreachable DATABASE_URL) fails
// startup. The returned close function releases the database pool.
func loadRouterOptions(ctx context.Context, getenv func(string) string, reg *Registry, logger zerolog.Logger) (opts routerOptions, closeFn func(), err error) {
	closeFn = func() {}
	opts = routerOptions{Env: getenv(envQAEnv), Registry: reg, Logger: logger}

	opts.Unpacker, err = auth.NewUnpackerFromEnv(getenv)
	switch {
	case errors.Is(err, fs.ErrNotExist) && getenv(auth.EnvUnpackStubFile) == "" && getenv(auth.EnvUnpackTokenMode) == "":
		logger.Warn().Str("service", serviceName).Str("module", "auth").Err(err).Msg("auth_unpacker_missing")
		opts.Unpacker = nil
	case err != nil:
		return opts, closeFn, fmt.Errorf("token unpacker: %w", err)
	}
	if err := reg.RegisterDegradable("unpack", func(context.Context) error {
		if opts.Unpacker == nil {
			return errors.New("no token unpacker configured: every /v1 request is a 401")
		}
		return nil
	}); err != nil {
		return opts, closeFn, err
	}
	if opts.RateLimitRPS, err = parseRPS(getenv(envRateLimitRPS)); err != nil {
		return opts, closeFn, err
	}
	origins := getenv(envCORSOrigins)
	if origins == "" {
		origins = defaultCORSOrigins
	}
	opts.CORSOrigins = httpx.ParseOrigins(origins)

	url := getenv(db.EnvDatabaseURL)
	if url == "" {
		if opts.Env != "dev" {
			logger.Warn().Str("service", serviceName).Str("module", "auth").Msg("auth_database_missing")
			return opts, closeFn, nil
		}
		dir, err := auth.NewMemoryDirectoryFromSeed(seedFile)
		if err != nil {
			return opts, closeFn, err
		}
		opts.Directory = dir
		opts.Auditor = &auth.MemoryAuditor{}
		logger.Warn().Str("service", serviceName).Str("module", "auth").Msg("auth_using_memory_stores")
		return opts, closeFn, nil
	}

	pool, err := db.Open(ctx, url)
	if err != nil {
		return opts, closeFn, err
	}
	closeFn = func() { _ = pool.Close() }
	if err := reg.Register("db", pool.Ping); err != nil {
		closeFn()
		return opts, func() {}, err
	}
	opts.Directory = auth.NewDBDirectory(pool)
	opts.Auditor = auth.NewDBAuditor(pool)
	opts.Idempotency = auth.NewDBIdempotencyStore(pool)
	return opts, closeFn, nil
}

func parseRPS(raw string) (float64, error) {
	if raw == "" {
		return defaultRateLimitRPS, nil
	}
	rps, err := strconv.ParseFloat(raw, 64)
	if err != nil || rps < 0 {
		return 0, fmt.Errorf("%s=%q is not a non-negative number", envRateLimitRPS, raw)
	}
	return rps, nil
}
