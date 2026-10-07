// Package config holds the configuration routes of qa-api:
//
//	GET  /v1/config                          effective configuration of every kind, with the source of every key
//	GET  /v1/config/{kind}                   effective document of one kind
//	PUT  /v1/config/{kind}                   validate and write a new revision
//	GET  /v1/config/revisions                revisions with their diffs, newest first
//	POST /v1/config/revisions/{id}/rollback  write a new revision equal to an older one
//	POST /v1/config/sync                     pull .forge/qa/* into the store, or push the store as a pull request
//
// The project comes from X-Forge-Project, which the Project middleware has
// verified; a body never names it. The actor of a revision is the subject of
// the caller's token.
package config

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/config"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

const (
	// Path is the route of the effective configuration.
	Path = "/v1/config"
	// KindPath is the route of one kind.
	KindPath = "/v1/config/{kind}"
	// RevisionsPath is the route of the revision list.
	RevisionsPath = "/v1/config/revisions"
	// RollbackPath is the route of a rollback.
	RollbackPath = "/v1/config/revisions/{id}/rollback"
	// SyncPath is the route of the repository sync.
	SyncPath = "/v1/config/sync"

	maxBodyBytes = 1 << 20
)

// Config is what Mount needs.
type Config struct {
	// Engine serves every route; nil leaves them unmounted.
	Engine *lib.Engine
	// Project returns the project id the middleware verified for the request.
	Project func(ctx context.Context) string
	// Claims returns the caller's claims, whose subject is the actor of a write.
	Claims func(ctx context.Context) (common.Claims, bool)
}

// Mount registers the config routes on r. Without an Engine nothing is
// registered and the routes answer 404.
func Mount(r chi.Router, cfg Config) {
	if cfg.Engine == nil {
		return
	}
	r.Get(Path, httpx.Handle(effectiveHandler(cfg)))
	r.Get(RevisionsPath, httpx.Handle(revisionsHandler(cfg)))
	r.Post(RollbackPath, httpx.Handle(rollbackHandler(cfg)))
	r.Post(SyncPath, httpx.Handle(syncHandler(cfg)))
	r.Get(KindPath, httpx.Handle(kindHandler(cfg)))
	r.Put(KindPath, httpx.Handle(putHandler(cfg)))
}

func projectOf(cfg Config, r *http.Request) (string, error) {
	id := ""
	if cfg.Project != nil {
		id = cfg.Project(r.Context())
	}
	if id == "" {
		return "", httpx.BadRequest("X-Forge-Project is required")
	}
	return id, nil
}

func actorOf(cfg Config, r *http.Request) (string, error) {
	if cfg.Claims != nil {
		if c, ok := cfg.Claims(r.Context()); ok && c.Subject != "" {
			return c.Subject, nil
		}
	}
	return "", httpx.Unauthorized("no caller subject")
}

func kindOf(r *http.Request) (lib.Kind, error) {
	k, err := lib.ParseKind(chi.URLParam(r, "kind"))
	if err != nil {
		return "", httpx.NotFound("unknown config kind " + chi.URLParam(r, "kind"))
	}
	return k, nil
}

// fail maps an engine error to an API error.
func fail(err error) error {
	var ve *lib.ValidationError
	switch {
	case errors.As(err, &ve):
		return httpx.Unprocessable(ve.Error())
	case errors.Is(err, lib.ErrNotFound):
		return httpx.NotFound(err.Error())
	case errors.Is(err, lib.ErrNoRepo):
		return httpx.Conflict("the project has no repository to sync with")
	case errors.Is(err, lib.ErrInvalid):
		return httpx.Unprocessable(err.Error())
	default:
		return err
	}
}

func effectiveHandler(cfg Config) httpx.HandlerFunc {
	type body struct {
		lib.Config
		Sources lib.Sources `json:"sources"`
	}
	return func(w http.ResponseWriter, r *http.Request) error {
		project, err := projectOf(cfg, r)
		if err != nil {
			return err
		}
		eff, sources, err := cfg.Engine.Effective(r.Context(), project)
		if err != nil {
			return fail(err)
		}
		return httpx.WriteJSON(w, http.StatusOK, body{Config: eff, Sources: sources})
	}
}

func kindHandler(cfg Config) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		project, err := projectOf(cfg, r)
		if err != nil {
			return err
		}
		kind, err := kindOf(r)
		if err != nil {
			return err
		}
		view, err := cfg.Engine.EffectiveKind(r.Context(), project, kind)
		if err != nil {
			return fail(err)
		}
		return httpx.WriteJSON(w, http.StatusOK, view)
	}
}

type putResponse struct {
	lib.KindView
	Revision lib.RevisionView `json:"revision"`
	// Created is false when the body equalled the current revision.
	Created bool `json:"created"`
}

func putHandler(cfg Config) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		project, err := projectOf(cfg, r)
		if err != nil {
			return err
		}
		kind, err := kindOf(r)
		if err != nil {
			return err
		}
		actor, err := actorOf(cfg, r)
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		if err != nil {
			return httpx.E(httpx.CodePayloadTooLarge, "body is too large")
		}
		res, err := cfg.Engine.Put(r.Context(), project, kind, raw, actor)
		if err != nil {
			return fail(err)
		}
		view, err := cfg.Engine.EffectiveKind(r.Context(), project, kind)
		if err != nil {
			return fail(err)
		}
		status := http.StatusOK
		if res.Created {
			status = http.StatusCreated
		}
		return httpx.WriteJSON(w, status, putResponse{KindView: view, Revision: res.Revision, Created: res.Created})
	}
}

func revisionsHandler(cfg Config) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		project, err := projectOf(cfg, r)
		if err != nil {
			return err
		}
		limit, cursor, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		kind := lib.Kind(r.URL.Query().Get("kind"))
		if kind != "" {
			if kind, err = lib.ParseKind(string(kind)); err != nil {
				return httpx.Unprocessable(err.Error())
			}
		}
		items, next, err := cfg.Engine.Revisions(r.Context(), project, kind, limit, cursor)
		if err != nil {
			return fail(err)
		}
		return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
	}
}

func rollbackHandler(cfg Config) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		project, err := projectOf(cfg, r)
		if err != nil {
			return err
		}
		actor, err := actorOf(cfg, r)
		if err != nil {
			return err
		}
		res, err := cfg.Engine.Rollback(r.Context(), project, chi.URLParam(r, "id"), actor)
		if err != nil {
			return fail(err)
		}
		view, err := cfg.Engine.EffectiveKind(r.Context(), project, res.Revision.Kind)
		if err != nil {
			return fail(err)
		}
		status := http.StatusOK
		if res.Created {
			status = http.StatusCreated
		}
		return httpx.WriteJSON(w, status, putResponse{KindView: view, Revision: res.Revision, Created: res.Created})
	}
}

type syncRequest struct {
	Direction string `json:"direction"`
}

func syncHandler(cfg Config) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		project, err := projectOf(cfg, r)
		if err != nil {
			return err
		}
		actor, err := actorOf(cfg, r)
		if err != nil {
			return err
		}
		var req syncRequest
		if err := httpx.DecodeJSON(r, &req, 64<<10, httpx.Strict()); err != nil {
			return err
		}
		res, err := cfg.Engine.Sync(r.Context(), project, req.Direction, actor)
		if err != nil {
			return fail(err)
		}
		return httpx.WriteJSON(w, http.StatusOK, res)
	}
}
