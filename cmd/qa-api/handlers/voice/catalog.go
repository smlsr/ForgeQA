package voice

import (
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

var (
	destRe       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	sourceNameRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)
	suffixRe     = regexp.MustCompile(`^[A-Za-z0-9_.-]{0,64}$`)

	costClasses = []string{"low", "medium", "high"}
	valueTypes  = []string{"int", "int32", "int64", "string", "bool"}
)

func (h *handlers) listRoutes(w http.ResponseWriter, r *http.Request) error {
	routes, err := h.store.ListRoutes(r.Context(), h.cfg.Project(r.Context()))
	if err != nil {
		return err
	}
	for i := range routes {
		routes[i] = normalizeRoute(routes[i])
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(routes, ""))
}

func (h *handlers) createRoute(w http.ResponseWriter, r *http.Request) error {
	var in Route
	if err := httpx.DecodeJSON(r, &in, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	route, err := validRoute(in)
	if err != nil {
		return err
	}
	if err := h.store.CreateRoute(r.Context(), h.cfg.Project(r.Context()), route); err != nil {
		return storeErr(err, "route "+route.Dest)
	}
	return httpx.WriteJSON(w, http.StatusCreated, route)
}

// updateRoute replaces the route named in the path. A body dest, when present,
// must match it.
func (h *handlers) updateRoute(w http.ResponseWriter, r *http.Request) error {
	dest := chi.URLParam(r, "dest")
	var in Route
	if err := httpx.DecodeJSON(r, &in, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	if in.Dest != "" && in.Dest != dest {
		return httpx.BadRequest("dest in the body must match the path")
	}
	in.Dest = dest
	route, err := validRoute(in)
	if err != nil {
		return err
	}
	if err := h.store.UpdateRoute(r.Context(), h.cfg.Project(r.Context()), route); err != nil {
		return storeErr(err, "route "+dest)
	}
	return httpx.WriteJSON(w, http.StatusOK, route)
}

func validRoute(in Route) (Route, error) {
	in = normalizeRoute(in)
	switch {
	case !destRe.MatchString(in.Dest):
		return in, apiErr(http.StatusUnprocessableEntity, CodeInvalidRoute, "dest must be letters, digits, dot, dash or underscore")
	case !slices.Contains(costClasses, in.CostClass):
		return in, apiErr(http.StatusUnprocessableEntity, CodeInvalidRoute, "costClass must be low, medium or high")
	case in.GreetingLeadInMs < 0:
		return in, apiErr(http.StatusUnprocessableEntity, CodeInvalidRoute, "greetingLeadInMs must not be negative")
	}
	for _, list := range [][]string{in.Features, in.Languages, in.Vendors, in.RequiredSecrets, in.EnabledIn} {
		if slices.Contains(list, "") {
			return in, apiErr(http.StatusUnprocessableEntity, CodeInvalidRoute, "lists must not hold an empty value")
		}
	}
	return in, nil
}

// normalizeRoute trims list values and gives an absent list and cost class
// their stored default, so a route reads back as it will be saved.
func normalizeRoute(r Route) Route {
	r.Dest = strings.TrimSpace(r.Dest)
	r.Features = trimmed(r.Features)
	r.Languages = trimmed(r.Languages)
	r.Vendors = trimmed(r.Vendors)
	r.RequiredSecrets = trimmed(r.RequiredSecrets)
	r.EnabledIn = trimmed(r.EnabledIn)
	if r.CostClass == "" {
		r.CostClass = "medium"
	}
	return r
}

func trimmed(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		out = append(out, strings.TrimSpace(s))
	}
	return out
}

func (h *handlers) listSources(w http.ResponseWriter, r *http.Request) error {
	sources, err := h.store.ListSources(r.Context(), h.cfg.Project(r.Context()))
	if err != nil {
		return err
	}
	for i := range sources {
		sources[i] = normalizeSource(sources[i])
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(sources, ""))
}

type sourceBody struct {
	Source         string            `json:"source"`
	ObjectSuffix   string            `json:"objectSuffix"`
	Required       *bool             `json:"required"`
	FieldMap       map[string]string `json:"fieldMap"`
	WellKnownPaths []string          `json:"wellKnownPaths"`
	SampleKey      string            `json:"sampleKey"`
}

func (h *handlers) createSource(w http.ResponseWriter, r *http.Request) error {
	var in sourceBody
	if err := httpx.DecodeJSON(r, &in, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	src := Source{
		Source: in.Source, ObjectSuffix: in.ObjectSuffix, Required: in.Required == nil || *in.Required,
		FieldMap: in.FieldMap, WellKnownPaths: in.WellKnownPaths, SampleKey: in.SampleKey,
	}
	src = normalizeSource(src)
	switch {
	case !sourceNameRe.MatchString(src.Source):
		return apiErr(http.StatusUnprocessableEntity, CodeInvalidSource, "source must be upper case letters, digits and underscores")
	case !suffixRe.MatchString(src.ObjectSuffix):
		return apiErr(http.StatusUnprocessableEntity, CodeInvalidSource, "objectSuffix must be letters, digits, dot, dash or underscore")
	}
	for path, vt := range src.FieldMap {
		if strings.TrimSpace(path) == "" || !slices.Contains(valueTypes, vt) {
			return apiErr(http.StatusUnprocessableEntity, CodeInvalidSource, "fieldMap maps a path to int, int32, int64, string or bool")
		}
	}
	if slices.Contains(src.WellKnownPaths, "") {
		return apiErr(http.StatusUnprocessableEntity, CodeInvalidSource, "wellKnownPaths must not hold an empty path")
	}
	if err := h.store.CreateSource(r.Context(), h.cfg.Project(r.Context()), src); err != nil {
		return storeErr(err, "artifact source "+src.Source)
	}
	return httpx.WriteJSON(w, http.StatusCreated, src)
}

func normalizeSource(s Source) Source {
	s.Source = strings.TrimSpace(s.Source)
	s.ObjectSuffix = strings.TrimSpace(s.ObjectSuffix)
	if s.FieldMap == nil {
		s.FieldMap = map[string]string{}
	}
	s.WellKnownPaths = trimmed(s.WellKnownPaths)
	return s
}
