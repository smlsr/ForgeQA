// Package models holds the model router routes of qa-api:
//
//	GET  /v1/models/routes  effective route of every logical model for the project
//	PUT  /v1/models/routes  replace the project's own routes
//	POST /v1/models/probe   one-token completion per logical model, with latency
//
// The project comes from X-Forge-Project, which the Project middleware has
// verified; a body never names it.
package models

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
)

const (
	// RoutesPath is the route of the list and replace handlers.
	RoutesPath = "/v1/models/routes"
	// ProbePath is the route of the probe handler.
	ProbePath = "/v1/models/probe"

	maxBodyBytes = 64 << 10
)

// Prober probes logical models. *models.Router implements it.
type Prober interface {
	Probe(ctx context.Context, projectID, logical string) lib.ProbeResult
	ProbeAll(ctx context.Context, projectID string) []lib.ProbeResult
}

// Config is what Mount needs.
type Config struct {
	// Resolver reads and writes routes (its Store) and falls back to the env
	// default. Mount registers the routes handlers only when Store is set.
	Resolver lib.Resolver
	// Prober answers POST /v1/models/probe; nil leaves the route unmounted.
	Prober Prober
	// Project returns the project id the middleware verified for the request.
	Project func(ctx context.Context) string
}

// Mount registers the model routes on r. A route whose dependency is missing
// is not registered and answers 404.
func Mount(r chi.Router, cfg Config) {
	if cfg.Resolver.Store != nil {
		r.Get(RoutesPath, httpx.Handle(listHandler(cfg)))
		r.Put(RoutesPath, httpx.Handle(putHandler(cfg)))
	}
	if cfg.Prober != nil {
		r.Post(ProbePath, httpx.Handle(probeHandler(cfg)))
	}
}

// routeBody is a route as the API shows and accepts it.
type routeBody struct {
	Logical             string   `json:"logical"`
	Provider            string   `json:"provider"`
	Model               string   `json:"model"`
	MaxTokens           int      `json:"maxTokens,omitempty"`
	Temperature         *float64 `json:"temperature,omitempty"`
	PriceInMicrosPer1k  int64    `json:"priceInMicrosPer1k"`
	PriceOutMicrosPer1k int64    `json:"priceOutMicrosPer1k"`
	// Source is project, platform or env. It is read-only: PUT ignores it.
	Source string `json:"source,omitempty"`
}

type listBody struct {
	Items []routeBody `json:"items"`
}

type putRequest struct {
	Routes []routeBody `json:"routes"`
}

func toBody(rt lib.Route) routeBody {
	return routeBody{
		Logical: rt.Logical, Provider: rt.Provider, Model: rt.Model, MaxTokens: rt.MaxTokens, Temperature: rt.Temperature,
		PriceInMicrosPer1k: rt.PriceInMicrosPer1k, PriceOutMicrosPer1k: rt.PriceOutMicrosPer1k, Source: rt.Source,
	}
}

func (b routeBody) route() lib.Route {
	return lib.Route{
		Logical: b.Logical, Provider: b.Provider, Model: b.Model, MaxTokens: b.MaxTokens, Temperature: b.Temperature,
		PriceInMicrosPer1k: b.PriceInMicrosPer1k, PriceOutMicrosPer1k: b.PriceOutMicrosPer1k,
	}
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

func effective(ctx context.Context, cfg Config, projectID string) (listBody, error) {
	routes, err := cfg.Resolver.Effective(ctx, projectID)
	if err != nil {
		return listBody{}, err
	}
	out := listBody{Items: make([]routeBody, len(routes))}
	for i, rt := range routes {
		out.Items[i] = toBody(rt)
	}
	return out, nil
}

func listHandler(cfg Config) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		project, err := projectOf(cfg, r)
		if err != nil {
			return err
		}
		body, err := effective(r.Context(), cfg, project)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, body)
	}
}

func putHandler(cfg Config) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		project, err := projectOf(cfg, r)
		if err != nil {
			return err
		}
		var req putRequest
		if err := httpx.DecodeJSON(r, &req, maxBodyBytes); err != nil {
			return err
		}
		if len(req.Routes) == 0 {
			return httpx.Unprocessable("routes must list at least one route")
		}
		routes := make([]lib.Route, len(req.Routes))
		seen := map[string]bool{}
		for i, b := range req.Routes {
			rt := b.route()
			if err := rt.Validate(); err != nil {
				return httpx.Unprocessable(reason(err))
			}
			if seen[rt.Logical] {
				return httpx.Unprocessable("logical model " + rt.Logical + " appears twice")
			}
			seen[rt.Logical] = true
			routes[i] = rt
		}
		if err := cfg.Resolver.Store.Upsert(r.Context(), project, routes); err != nil {
			if errors.Is(err, lib.ErrInvalid) {
				return httpx.Unprocessable(reason(err))
			}
			return err
		}
		body, err := effective(r.Context(), cfg, project)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, body)
	}
}

type probeRequest struct {
	Logical string `json:"logical,omitempty"`
}

type probeBody struct {
	Items []lib.ProbeResult `json:"items"`
}

func probeHandler(cfg Config) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		project, err := projectOf(cfg, r)
		if err != nil {
			return err
		}
		var req probeRequest
		if r.ContentLength != 0 {
			if err := httpx.DecodeJSON(r, &req, maxBodyBytes, httpx.Strict()); err != nil {
				return err
			}
		}
		if req.Logical == "" {
			return httpx.WriteJSON(w, http.StatusOK, probeBody{Items: cfg.Prober.ProbeAll(r.Context(), project)})
		}
		if !slices.Contains(lib.Logicals, req.Logical) {
			return httpx.Unprocessable("unknown logical model " + req.Logical)
		}
		return httpx.WriteJSON(w, http.StatusOK, probeBody{Items: []lib.ProbeResult{cfg.Prober.Probe(r.Context(), project, req.Logical)}})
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
