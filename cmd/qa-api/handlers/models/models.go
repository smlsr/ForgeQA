// Package models holds the HTTP routes of the model router:
//
//	GET  /v1/models/routes   effective route of every logical model for the project
//	PUT  /v1/models/routes   replace the project's own routes
//	POST /v1/models/probe    one-token completion per logical model, with latency
//
// The routes act inside one project (the X-Forge-Project header), which the
// auth middleware has already checked against the caller's token. They never
// return an API key, a key reference or a provider answer body.
package models

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	router "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
)

const (
	// RoutesPath is the path of the routes resource.
	RoutesPath = "/v1/models/routes"
	// ProbePath is the path of the probe action.
	ProbePath = "/v1/models/probe"

	maxBodyBytes = 64 << 10
)

// Config is what Mount needs.
type Config struct {
	// Router is the model router of the process. Nil mounts nothing, so a
	// process without a model backend answers 404.
	Router *router.Router
	// Project returns the project the auth middleware verified for the request.
	// Nil means auth.ProjectFrom.
	Project func(ctx context.Context) string
}

// Mount registers the model routes on r, which must sit inside the auth group.
func Mount(r chi.Router, cfg Config) {
	if cfg.Router == nil {
		return
	}
	h := &handler{router: cfg.Router, project: cfg.Project}
	if h.project == nil {
		h.project = auth.ProjectFrom
	}
	r.Get(RoutesPath, httpx.Handle(h.getRoutes))
	r.Put(RoutesPath, httpx.Handle(h.putRoutes))
	r.Post(ProbePath, httpx.Handle(h.probe))
}

type handler struct {
	router  *router.Router
	project func(ctx context.Context) string
}

// routeBody is one route as it travels over the API.
type routeBody struct {
	Logical             string   `json:"logical"`
	Provider            string   `json:"provider"`
	Model               string   `json:"model"`
	MaxTokens           int      `json:"maxTokens,omitempty"`
	Temperature         *float64 `json:"temperature,omitempty"`
	PriceInMicrosPer1k  int64    `json:"priceInMicrosPer1k"`
	PriceOutMicrosPer1k int64    `json:"priceOutMicrosPer1k"`
	Source              string   `json:"source,omitempty"`
}

type routesBody struct {
	Routes []routeBody `json:"routes"`
}

func toBody(r router.Route) routeBody {
	return routeBody{
		Logical: r.Logical, Provider: r.Provider, Model: r.Model, MaxTokens: r.MaxTokens, Temperature: r.Temperature,
		PriceInMicrosPer1k: r.PriceInMicrosPer1k, PriceOutMicrosPer1k: r.PriceOutMicrosPer1k, Source: r.Source,
	}
}

func (h *handler) projectOf(r *http.Request) (string, error) {
	id := h.project(r.Context())
	if id == "" {
		return "", httpx.BadRequest("a project is required: use the X-Forge-Project header")
	}
	return id, nil
}

func (h *handler) effective(w http.ResponseWriter, r *http.Request, projectID string, status int) error {
	routes, err := h.router.Resolver().Effective(r.Context(), projectID)
	if err != nil {
		return err
	}
	out := routesBody{Routes: make([]routeBody, 0, len(routes))}
	for _, route := range routes {
		out.Routes = append(out.Routes, toBody(route))
	}
	return httpx.WriteJSON(w, status, out)
}

func (h *handler) getRoutes(w http.ResponseWriter, r *http.Request) error {
	projectID, err := h.projectOf(r)
	if err != nil {
		return err
	}
	return h.effective(w, r, projectID, http.StatusOK)
}

func (h *handler) putRoutes(w http.ResponseWriter, r *http.Request) error {
	projectID, err := h.projectOf(r)
	if err != nil {
		return err
	}
	store := h.router.Routes()
	if store == nil {
		return httpx.Conflict("this process has no route store; routes come from the environment")
	}
	var body routesBody
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	rows := make([]router.Route, 0, len(body.Routes))
	seen := map[string]bool{}
	for _, b := range body.Routes {
		row := router.Route{
			Logical: b.Logical, Provider: b.Provider, Model: b.Model, MaxTokens: b.MaxTokens, Temperature: b.Temperature,
			PriceInMicrosPer1k: b.PriceInMicrosPer1k, PriceOutMicrosPer1k: b.PriceOutMicrosPer1k,
		}
		if err := row.Validate(); err != nil {
			return httpx.Unprocessable(err.Error())
		}
		if seen[row.Logical] {
			return httpx.Unprocessable("logical " + row.Logical + " appears twice")
		}
		seen[row.Logical] = true
		rows = append(rows, row)
	}
	if err := store.ReplaceRoutes(r.Context(), projectID, rows); err != nil {
		return err
	}
	return h.effective(w, r, projectID, http.StatusOK)
}

type probeRequest struct {
	Logicals []string `json:"logicals"`
}

type probeResponse struct {
	Results []router.ProbeResult `json:"results"`
}

func (h *handler) probe(w http.ResponseWriter, r *http.Request) error {
	projectID, err := h.projectOf(r)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return httpx.BadRequest("request body could not be read")
	}
	var req probeRequest
	if len(bytes.TrimSpace(raw)) > 0 {
		r.Body = io.NopCloser(bytes.NewReader(raw))
		if err := httpx.DecodeJSON(r, &req, maxBodyBytes, httpx.Strict()); err != nil {
			return err
		}
	}
	for _, l := range req.Logicals {
		if !router.IsLogical(l) {
			return httpx.Unprocessable("logical " + l + " is not one of " + strings.Join(router.Logicals, ", "))
		}
	}
	results := h.router.Probe(r.Context(), projectID, slices.Compact(slices.Clone(req.Logicals))...)
	return httpx.WriteJSON(w, http.StatusOK, probeResponse{Results: results})
}
