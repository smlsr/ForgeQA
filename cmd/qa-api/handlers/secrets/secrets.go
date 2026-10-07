// Package secrets holds the write-only secret routes of qa-api:
//
//	GET    /v1/secrets          names and creation times, never values
//	POST   /v1/secrets          {name, value} -> 201 {name, createdAt}; the value is not echoed
//	DELETE /v1/secrets/{name}   204, 404 when absent, 409 naming the connector that still uses it
//
// The project comes from the verified X-Forge-Project, never from a body. Every
// route needs project_admin or above (pkg/lib/auth/routes.go). Create and
// delete are audited with the secret name only. The handlers never hold a
// value after Store returns and never put one in a log line, an error or an
// audit payload.
package secrets

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/vault"
)

// Route patterns, exactly as registered and as listed in auth.Routes.
const (
	ListPath   = "/v1/secrets"
	CreatePath = "/v1/secrets"
	DeletePath = "/v1/secrets/{name}"

	maxBodyBytes = 96 << 10

	// ActionCreated and ActionDeleted are the audit actions.
	ActionCreated = "secret.created"
	ActionDeleted = "secret.deleted"
)

// Service is the part of *vault.Vault the handlers use.
type Service interface {
	List(ctx context.Context, project string) ([]vault.Entry, error)
	Store(ctx context.Context, project, name, value string) (vault.Entry, error)
	Delete(ctx context.Context, project, name string) error
}

var _ Service = (*vault.Vault)(nil)

// Config is what Mount needs.
type Config struct {
	// Service is the vault. Without it Mount registers nothing.
	Service Service
	// Project returns the project id the middleware verified for the request.
	Project func(ctx context.Context) string
	// Claims reads the caller's claims for the audit actor.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Auditor records create and delete. Nil records nothing.
	Auditor auth.Auditor
	// Logger receives a warning when an audit write fails; it never gets a value.
	Logger zerolog.Logger
}

// Mount registers the secret routes on r, which must sit inside the auth
// middleware group. A Config without a Service mounts nothing.
func Mount(r chi.Router, cfg Config) {
	if cfg.Service == nil {
		return
	}
	h := handler{cfg}
	r.Get(ListPath, httpx.Handle(h.list))
	r.Post(CreatePath, httpx.Handle(h.create))
	r.Delete(DeletePath, httpx.Handle(h.remove))
}

type handler struct{ cfg Config }

type listBody struct {
	Items []vault.Entry `json:"items"`
}

type createRequest struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func (h handler) project(r *http.Request) (string, error) {
	id := ""
	if h.cfg.Project != nil {
		id = h.cfg.Project(r.Context())
	}
	if id == "" {
		return "", httpx.BadRequest("X-Forge-Project is required")
	}
	return id, nil
}

func (h handler) list(w http.ResponseWriter, r *http.Request) error {
	project, err := h.project(r)
	if err != nil {
		return err
	}
	items, err := h.cfg.Service.List(r.Context(), project)
	if err != nil {
		return err
	}
	if items == nil {
		items = []vault.Entry{}
	}
	return httpx.WriteJSON(w, http.StatusOK, listBody{Items: items})
}

func (h handler) create(w http.ResponseWriter, r *http.Request) error {
	project, err := h.project(r)
	if err != nil {
		return err
	}
	var req createRequest
	if err := httpx.DecodeJSON(r, &req, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	entry, err := h.cfg.Service.Store(r.Context(), project, req.Name, req.Value)
	req.Value = ""
	if err != nil {
		if errors.Is(err, vault.ErrInvalid) {
			return httpx.Unprocessable(reason(err))
		}
		return err
	}
	h.audit(r, project, ActionCreated, entry.Name)
	return httpx.WriteJSON(w, http.StatusCreated, entry)
}

func (h handler) remove(w http.ResponseWriter, r *http.Request) error {
	project, err := h.project(r)
	if err != nil {
		return err
	}
	name := chi.URLParam(r, "name")
	if err := h.cfg.Service.Delete(r.Context(), project, name); err != nil {
		var inUse *vault.InUseError
		switch {
		case errors.As(err, &inUse):
			return httpx.Conflict(inUse.Error())
		case errors.Is(err, vault.ErrNotFound):
			return httpx.NotFound("secret " + name + " does not exist")
		}
		return err
	}
	h.audit(r, project, ActionDeleted, name)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// audit records action with the secret name only. A failed write is logged and
// does not undo the change, as in the auth middleware.
func (h handler) audit(r *http.Request, project, action, name string) {
	if h.cfg.Auditor == nil {
		return
	}
	ev := auth.AuditEvent{ProjectID: project, Action: action, Payload: map[string]any{"name": name}}
	if h.cfg.Claims != nil {
		if c, ok := h.cfg.Claims(r.Context()); ok {
			ev.TenantID, ev.SubTenantID, ev.Actor = c.TenantID, c.SubTenantID, c.Subject
		}
	}
	if err := h.cfg.Auditor.Record(r.Context(), ev); err != nil {
		h.cfg.Logger.Warn().Str("service", "qa-api").Str("module", "secrets").Str("project_id", project).Str("action", action).Msg("secret_audit_failed")
	}
}

// reason is the message of a validation error without the sentinel prefix.
func reason(err error) string {
	msg := err.Error()
	const prefix = "ports: invalid argument: "
	if len(msg) > len(prefix) && msg[:len(prefix)] == prefix {
		return msg[len(prefix):]
	}
	return msg
}
