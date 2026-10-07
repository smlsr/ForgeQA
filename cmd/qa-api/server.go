package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	serviceName       = "qa-api"
	readHeaderTimeout = 5 * time.Second
	shutdownTimeout   = 10 * time.Second
)

// newRouter builds the router of a process that has no auth backend wired:
// /healthz and /readyz answer, and every /v1 route is refused with 401. The
// process builds the full router with newAPIRouter.
func newRouter(reg *Registry, logger zerolog.Logger) http.Handler {
	return newAPIRouter(routerOptions{Registry: reg, Logger: logger})
}

func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, []byte(`{"status":"ok"}`))
}

// readyCheck is one entry of /readyz. The overall status and every check use
// ok, degraded (a degradable check failed; /readyz stays 200) or fail (503).
type readyCheck struct {
	Status    string `json:"status"`
	LatencyMs int64  `json:"latencyMs"`
}

type readyBody struct {
	Status string                `json:"status"`
	Checks map[string]readyCheck `json:"checks"`
}

func handleReadyz(reg *Registry, logger zerolog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		results, ok := reg.Run(req.Context())
		body := readyBody{Status: checkOK, Checks: make(map[string]readyCheck, len(results))}
		status := http.StatusOK
		for _, res := range results {
			body.Checks[res.Name] = readyCheck{Status: res.Status, LatencyMs: res.Latency.Milliseconds()}
			if res.Status == checkDegraded && body.Status == checkOK {
				body.Status = checkDegraded
			}
			if res.Err != nil {
				logger.Error().Str("service", serviceName).Str("module", "readiness").
					Str("req_id", log.ReqFields(req.Context()).ReqID).
					Str("check", res.Name).Err(res.Err).Msg("readiness check failed")
			}
		}
		if !ok {
			body.Status = checkFailed
			status = http.StatusServiceUnavailable
		}
		payload, err := json.Marshal(body)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal", "encoding failed")
			return
		}
		writeJSON(w, status, payload)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	payload, err := json.Marshal(map[string]string{"code": code, "message": message})
	if err != nil {
		http.Error(w, message, status)
		return
	}
	writeJSON(w, status, payload)
}

func writeJSON(w http.ResponseWriter, status int, payload []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

// serve runs the HTTP server until ctx is cancelled, then drains in-flight requests.
func serve(ctx context.Context, addr string, handler http.Handler) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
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
