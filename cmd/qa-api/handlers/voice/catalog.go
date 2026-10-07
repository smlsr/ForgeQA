package voice

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

var (
	destShape   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	sourceShape = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)
	suffixShape = regexp.MustCompile(`^[A-Za-z0-9._-]{0,64}$`)
	costClasses = map[string]bool{"low": true, "medium": true, "high": true}
)

const maxListItems = 64

func (a *API) listRoutes(w http.ResponseWriter, r *http.Request) error {
	items, err := a.cfg.Store.ListRoutes(r.Context(), a.cfg.Project(r.Context()))
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, ""))
}

func readRoute(r *http.Request) (Route, error) {
	var rt Route
	if err := httpx.DecodeJSON(r, &rt, maxBodyBytes, httpx.Strict()); err != nil {
		return rt, err
	}
	rt.Features, rt.Languages, rt.Vendors = nz(rt.Features), nz(rt.Languages), nz(rt.Vendors)
	rt.RequiredSecrets, rt.EnabledIn = nz(rt.RequiredSecrets), nz(rt.EnabledIn)
	if rt.CostClass == "" {
		rt.CostClass = "medium"
	}
	switch {
	case !costClasses[rt.CostClass]:
		return rt, httpx.Unprocessable("costClass must be low, medium or high")
	case rt.GreetingLeadInMs != nil && *rt.GreetingLeadInMs < 0:
		return rt, httpx.Unprocessable("greetingLeadInMs must not be negative")
	}
	for _, list := range [][]string{rt.Features, rt.Languages, rt.Vendors, rt.RequiredSecrets, rt.EnabledIn} {
		if err := checkList(list); err != nil {
			return rt, err
		}
	}
	return rt, nil
}

func checkList(list []string) error {
	if len(list) > maxListItems {
		return httpx.Unprocessable(fmt.Sprintf("a list holds at most %d items", maxListItems))
	}
	for _, s := range list {
		if strings.TrimSpace(s) == "" || len(s) > 128 {
			return httpx.Unprocessable("list items must be non-empty and at most 128 characters")
		}
	}
	return nil
}

func (a *API) createRoute(w http.ResponseWriter, r *http.Request) error {
	rt, err := readRoute(r)
	if err != nil {
		return err
	}
	if !destShape.MatchString(rt.Dest) {
		return httpx.Unprocessable("dest must be a route user such as 12345-deepl")
	}
	if err := a.cfg.Store.CreateRoute(r.Context(), a.cfg.Project(r.Context()), rt); err != nil {
		if errors.Is(err, ports.ErrConflict) {
			return httpx.Conflict("route " + quote(rt.Dest) + " exists; use PUT to change it")
		}
		return err
	}
	w.Header().Set("Location", "/v1/voice/routes/"+rt.Dest)
	return httpx.WriteJSON(w, http.StatusCreated, rt)
}

func (a *API) updateRoute(w http.ResponseWriter, r *http.Request) error {
	dest := chi.URLParam(r, "dest")
	rt, err := readRoute(r)
	if err != nil {
		return err
	}
	if rt.Dest != "" && rt.Dest != dest {
		return httpx.Unprocessable("dest in the body differs from the path")
	}
	rt.Dest = dest
	if err := a.cfg.Store.UpdateRoute(r.Context(), a.cfg.Project(r.Context()), rt); err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return httpx.NotFound("route not found")
		}
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, rt)
}

func (a *API) listSources(w http.ResponseWriter, r *http.Request) error {
	items, err := a.cfg.Store.ListArtifactSources(r.Context(), a.cfg.Project(r.Context()))
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, ""))
}

func (a *API) createSource(w http.ResponseWriter, r *http.Request) error {
	var src ArtifactSource
	if err := httpx.DecodeJSON(r, &src, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	switch {
	case !sourceShape.MatchString(src.Source):
		return httpx.Unprocessable("source must be an upper-case name such as EMPATHY")
	case !suffixShape.MatchString(src.ObjectSuffix):
		return httpx.Unprocessable("objectSuffix may hold letters, digits, '.', '_' and '-' only")
	case len(src.WellKnownPaths) > 512 || len(src.FieldMap) > 512:
		return httpx.Unprocessable("too many paths")
	}
	for _, p := range src.WellKnownPaths {
		if strings.TrimSpace(p.Path) == "" {
			return httpx.Unprocessable("every well-known path needs a path")
		}
	}
	if src.FieldMap == nil {
		src.FieldMap = map[string]string{}
	}
	if src.WellKnownPaths == nil {
		src.WellKnownPaths = []WellKnownPath{}
	}
	if err := a.cfg.Store.CreateArtifactSource(r.Context(), a.cfg.Project(r.Context()), src); err != nil {
		if errors.Is(err, ports.ErrConflict) {
			return httpx.Conflict("artifact source " + quote(src.Source) + " exists")
		}
		return err
	}
	return httpx.WriteJSON(w, http.StatusCreated, src)
}

// RouteRequest is the body of POST /v1/voice/route-requests.
type RouteRequest struct {
	Dest      string   `json:"dest"`
	Features  []string `json:"features"`
	Flags     []string `json:"flags"`
	Languages []string `json:"languages"`
	Reason    string   `json:"reason"`
}

type routeRequestReply struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Subject  string `json:"subject"`
	State    string `json:"state"`
	Markdown string `json:"markdown"`
}

// createRouteRequest asks the dev team for a route the catalog lacks. It opens
// a route_request approval whose payload carries the request and a markdown
// rendering of it, which the approvals list shows as the summary.
func (a *API) createRouteRequest(w http.ResponseWriter, r *http.Request) error {
	if a.cfg.Approvals == nil {
		return notImplemented("route requests")
	}
	var body RouteRequest
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	if !destShape.MatchString(body.Dest) {
		return httpx.Unprocessable("dest must be the route user you want, such as 12345-empathy")
	}
	if len(body.Features)+len(body.Flags)+len(body.Languages) == 0 {
		return httpx.Unprocessable("name at least one feature, flag or language the route must offer")
	}
	for _, list := range [][]string{body.Features, body.Flags, body.Languages} {
		if err := checkList(list); err != nil {
			return err
		}
	}
	if len(body.Reason) > 2000 {
		return httpx.Unprocessable("reason is at most 2000 characters")
	}
	claims, _ := a.cfg.Claims(r.Context())
	projectID := a.cfg.Project(r.Context())
	md := RenderRouteRequest(projectID, claims.Subject, body)
	payload, err := json.Marshal(struct {
		RouteRequest
		Markdown string `json:"markdown"`
	}{body, md})
	if err != nil {
		return err
	}
	ap, err := a.cfg.Approvals.Request(r.Context(), common.ApprovalRequest{
		ProjectID: projectID, Kind: common.ApprovalKindRouteRequest, Subject: body.Dest,
		Payload: payload, RequestedBy: claims.Subject,
	})
	if err != nil {
		if errors.Is(err, ports.ErrInvalid) {
			return httpx.Unprocessable("the route request was refused")
		}
		return err
	}
	l := log.FromCtx(r.Context())
	l.Info().Str("module", "voice").Str("approval_id", ap.ID).Str("dest", body.Dest).Msg("voice_route_requested")
	return httpx.WriteJSON(w, http.StatusCreated, routeRequestReply{
		ID: ap.ID, Kind: string(ap.Kind), Subject: ap.Subject, State: string(ap.State), Markdown: md,
	})
}

// RenderRouteRequest renders a route request as markdown for the dev team.
// Every caller-supplied value is flattened to one line and kept out of
// markdown and HTML syntax, so a request cannot inject links or tags.
func RenderRouteRequest(projectID, requestedBy string, b RouteRequest) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "### Voice route request: %s\n\n", code(b.Dest))
	fmt.Fprintf(&sb, "- **Project:** %s\n", code(projectID))
	if requestedBy != "" {
		fmt.Fprintf(&sb, "- **Requested by:** %s\n", code(requestedBy))
	}
	for _, f := range []struct {
		label string
		items []string
	}{{"Features", b.Features}, {"Flags", b.Flags}, {"Languages", b.Languages}} {
		if len(f.items) == 0 {
			continue
		}
		parts := make([]string, len(f.items))
		for i, it := range f.items {
			parts[i] = code(it)
		}
		fmt.Fprintf(&sb, "- **%s:** %s\n", f.label, strings.Join(parts, ", "))
	}
	if reason := strings.TrimSpace(b.Reason); reason != "" {
		sb.WriteString("\n**Reason**\n\n")
		for _, line := range strings.Split(reason, "\n") {
			sb.WriteString("> " + plain(line) + "\n")
		}
	}
	sb.WriteString("\nAdd the route to the twoway server, then add it to the route catalog (`PUT /v1/voice/routes/{dest}`).\n")
	return sb.String()
}

var space = regexp.MustCompile(`\s+`)

func plain(s string) string {
	s = space.ReplaceAllString(strings.TrimSpace(s), " ")
	return strings.NewReplacer("<", "&lt;", ">", "&gt;", "&", "&amp;", "[", "\\[", "]", "\\]", "`", "'").Replace(s)
}

func code(s string) string {
	s = strings.ReplaceAll(space.ReplaceAllString(strings.TrimSpace(s), " "), "`", "'")
	return "`" + s + "`"
}

func quote(s string) string { return "\"" + plain(s) + "\"" }
