package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"
)

const (
	readHeaderTimeout = 5 * time.Second
	// shutdownTimeout is how long a stopping worker lets the stage it is in
	// finish. A stage that needs longer is cut by the container runtime; the
	// run stays running in the database and the bus redelivers its event.
	shutdownTimeout = 2 * time.Minute
)

// newRouter serves /healthz, /readyz and, under "/", the Dapr subscriber routes
// (GET /dapr/subscribe, POST /bus/events/<type>).
func newRouter(ready *readiness, bus http.Handler, logger zerolog.Logger) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.Recoverer)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, []byte(`{"status":"ok"}`))
	})
	r.Get("/readyz", handleReadyz(ready, logger))
	r.Mount("/", bus)
	return r
}

type readyBody struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}

func handleReadyz(ready *readiness, logger zerolog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		results, ok := ready.run(req.Context())
		body := readyBody{Status: "ok", Checks: make(map[string]string, len(results))}
		status := http.StatusOK
		for _, res := range results {
			body.Checks[res.name] = res.status
			if res.err != nil {
				logger.Error().Str("service", serviceName).Str("module", "readiness").Str("check", res.name).Err(res.err).Msg("readiness check failed")
			}
		}
		if !ok {
			body.Status, status = "unavailable", http.StatusServiceUnavailable
		}
		payload, err := json.Marshal(body)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, []byte(`{"code":"internal","message":"encoding failed"}`))
			return
		}
		writeJSON(w, status, payload)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

// serve runs the HTTP server until ctx is cancelled, then waits up to
// shutdownTimeout for in-flight deliveries, each of which finishes its current
// stage before it returns.
func serve(ctx context.Context, addr string, handler http.Handler) error {
	srv := &http.Server{
		Addr: addr, Handler: handler, ReadHeaderTimeout: readHeaderTimeout,
		// Request contexts end with ctx: the bus subscriber answers RETRY for a
		// delivery whose context ended, so Dapr redelivers what a stopping worker
		// did not finish.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
