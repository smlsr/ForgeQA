// Package debug holds the dev-only HTTP routes of qa-api.
//
// POST /v1/_debug/publish publishes one event on the qa-bus so a developer or
// a test can watch it arrive at a subscriber. The route exists only when
// QA_ENV=dev and answers only a caller holding the platform_admin role.
package debug

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

const (
	// PublishPath is the route of the debug publish handler.
	PublishPath = "/v1/_debug/publish"
	// EnvDev is the QA_ENV value that turns the debug routes on.
	EnvDev = "dev"

	maxBodyBytes = 64 << 10
)

// Config is what Mount needs.
type Config struct {
	// Env is the value of QA_ENV. The routes are mounted only when it is "dev".
	Env string
	// Publisher sends the event. It applies the same catalog, key and
	// redaction rules as every other publish.
	Publisher bus.Publisher
	// Claims returns the caller's claims, put on the context by the
	// UnpackToken middleware. A request without claims is a 401.
	Claims func(ctx context.Context) (common.Claims, bool)
}

// Mount registers the debug routes on r when cfg.Env is "dev" and does nothing
// otherwise, so a production router answers 404 for every debug path.
func Mount(r chi.Router, cfg Config) {
	if cfg.Env != EnvDev {
		return
	}
	r.Post(PublishPath, publishHandler(cfg))
}

type publishRequest struct {
	Type    string         `json:"type"`
	Subject string         `json:"subject"`
	Data    map[string]any `json:"data"`
}

type publishResponse struct {
	Status string `json:"status"`
	Type   string `json:"type"`
}

// publishHandler publishes the event described by the JSON body
// {"type", "subject"?, "data"} and answers 202 once the publisher accepted it.
func publishHandler(cfg Config) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		claims, ok := cfg.Claims(req.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		if !claims.HasRole(common.RolePlatformAdmin) {
			writeError(w, http.StatusForbidden, "forbidden", "platform_admin role required")
			return
		}

		var body publishRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, req.Body, maxBodyBytes))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_body", "body must be a JSON object with type, subject and data")
			return
		}

		err := cfg.Publisher.Publish(req.Context(), bus.Event{Type: body.Type, Subject: body.Subject, Data: body.Data})
		if err != nil {
			status, code := classify(err)
			message := err.Error()
			if status == http.StatusBadGateway {
				message = "bus publish failed"
			}
			writeError(w, status, code, message)
			return
		}
		writeJSON(w, http.StatusAccepted, publishResponse{Status: "published", Type: body.Type})
	}
}

func classify(err error) (int, string) {
	switch {
	case errors.Is(err, bus.ErrUnknownType):
		return http.StatusBadRequest, "unknown_type"
	case errors.Is(err, bus.ErrForbiddenKey):
		return http.StatusBadRequest, "forbidden_key"
	case errors.Is(err, bus.ErrMissingKey):
		return http.StatusBadRequest, "missing_key"
	case errors.Is(err, bus.ErrMissingSubject):
		return http.StatusBadRequest, "missing_subject"
	case errors.Is(err, bus.ErrInvalidData):
		return http.StatusBadRequest, "invalid_data"
	default:
		return http.StatusBadGateway, "bus_unavailable"
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
