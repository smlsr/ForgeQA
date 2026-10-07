// Command unpack-stub is the local UnpackToken test double. It serves the
// stub token table (QA_UNPACK_STUB_FILE, default fixtures/data/tokens.json)
// over HTTP so the console dev login can turn a fixture token into claims:
//
//	GET /whoami   Authorization: Bearer tok-t1-qa   ->   200 {claims}
//	GET /healthz                                     ->   200 {"status":"ok"}
//
// qa-api never calls it: in stub mode the middleware reads the same table in
// process (auth.StubUnpacker). This binary is for development only and is
// never part of a production image.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	serviceName       = "unpack-stub"
	envAddr           = "QA_UNPACK_STUB_ADDR"
	envCORSOrigins    = "QA_CORS_ORIGINS"
	defaultAddr       = ":8099"
	defaultOrigins    = "http://localhost:3100"
	readHeaderTimeout = 5 * time.Second
	shutdownTimeout   = 5 * time.Second
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr, os.Getenv))
}

func run(args []string, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet(serviceName, flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", valueOr(getenv(envAddr), defaultAddr), "listen address")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	logger := log.New(serviceName, "main", log.WithOutput(stderr))
	handler, err := newHandler(getenv, logger)
	if err != nil {
		logger.Error().Err(err).Msg("startup failed")
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger.Info().Str("addr", *addr).Msg("starting")
	if err := serve(ctx, *addr, handler); err != nil {
		logger.Error().Err(err).Msg("server stopped")
		return 1
	}
	return 0
}

func valueOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// newHandler builds the router over the token table named by the environment.
func newHandler(getenv func(string) string, logger zerolog.Logger) (http.Handler, error) {
	path := valueOr(getenv(auth.EnvUnpackStubFile), auth.DefaultStubFile)
	stub, err := auth.NewStubUnpacker(path)
	if err != nil {
		return nil, err
	}
	r := chi.NewRouter()
	r.Use(log.RequestLogger(logger))
	r.Use(httpx.Recoverer)
	r.Use(httpx.CORS(httpx.ParseOrigins(valueOr(getenv(envCORSOrigins), defaultOrigins))))
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_ = httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(stub))
		g.Get("/whoami", whoami)
	})
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteError(w, http.StatusNotFound, httpx.CodeNotFound, "route not found")
	})
	return r, nil
}

// whoami answers with the claims Bearer stored for the token.
func whoami(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFrom(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, httpx.CodeUnauthorized, "authentication required")
		return
	}
	_ = httpx.WriteJSON(w, http.StatusOK, claims)
}

func serve(ctx context.Context, addr string, h http.Handler) error {
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: readHeaderTimeout}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("listen %s: %w", addr, err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
