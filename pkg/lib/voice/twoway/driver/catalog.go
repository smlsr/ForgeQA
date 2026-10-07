package driver

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/scenario"
)

// Route is one row of qa_voice_routes. Dest is the route user, for example
// 12345-deepl; the driver turns it into the SIP destination.
type Route struct {
	scenario.Route
	// TenantHeader is the X-ADDI-Tenant value twoway must send. Empty means no header.
	TenantHeader string `json:"tenantHeader,omitempty"`
}

// Catalog is the route catalog of one project.
type Catalog struct{ routes []Route }

// NewCatalog returns a catalog of routes.
func NewCatalog(routes ...Route) *Catalog {
	return &Catalog{routes: append([]Route(nil), routes...)}
}

// Routes returns the rows in catalog order.
func (c *Catalog) Routes() []Route { return append([]Route(nil), c.routes...) }

// Lookup returns the route whose Dest is dest.
func (c *Catalog) Lookup(dest string) (Route, bool) {
	for _, r := range c.routes {
		if r.Dest == dest {
			return r, true
		}
	}
	return Route{}, false
}

type rawRoute struct {
	Dest             string   `yaml:"dest"`
	User             string   `yaml:"user"`
	Description      string   `yaml:"description"`
	Notes            string   `yaml:"notes"`
	Features         []string `yaml:"features"`
	Languages        any      `yaml:"languages"`
	Vendors          any      `yaml:"vendors"`
	RequiredSecrets  []string `yaml:"requiredSecrets"`
	RequiresSecrets  []string `yaml:"requiresSecrets"`
	EnabledIn        []string `yaml:"enabledIn"`
	CIEnabled        *bool    `yaml:"ciEnabled"`
	LocalEnabled     *bool    `yaml:"localEnabled"`
	StagingEnabled   *bool    `yaml:"stagingEnabled"`
	CostClass        string   `yaml:"costClass"`
	GreetingLeadInMs int      `yaml:"greetingLeadInMs"`
	TenantHeader     string   `yaml:"tenantHeader"`
}

// LoadCatalog seeds a catalog from the routes of a voice.yaml document, found
// at e2e.twoway.routes or at the top level. Both shapes of a row are read: the
// catalog shape (languages and vendors as lists, enabledIn) and the file shape
// (languages as source/target, vendors as asr/tts/mt, ciEnabled/localEnabled).
func LoadCatalog(r io.Reader) (*Catalog, error) {
	var doc struct {
		Routes []rawRoute `yaml:"routes"`
		E2E    struct {
			Twoway struct {
				Routes []rawRoute `yaml:"routes"`
			} `yaml:"twoway"`
		} `yaml:"e2e"`
	}
	if err := yaml.NewDecoder(r).Decode(&doc); err != nil {
		return nil, fmt.Errorf("driver: read route catalog: %w", err)
	}
	rows := doc.E2E.Twoway.Routes
	if len(rows) == 0 {
		rows = doc.Routes
	}
	routes := make([]Route, 0, len(rows))
	seen := map[string]bool{}
	for i, raw := range rows {
		route, err := raw.route()
		if err != nil {
			return nil, fmt.Errorf("driver: route %d: %w", i+1, err)
		}
		if seen[route.Dest] {
			return nil, fmt.Errorf("driver: route %d: dest %q is listed twice: %w", i+1, route.Dest, ports.ErrInvalid)
		}
		seen[route.Dest] = true
		routes = append(routes, route)
	}
	return NewCatalog(routes...), nil
}

func (raw rawRoute) route() (Route, error) {
	dest := strings.TrimSpace(raw.User)
	if dest == "" {
		dest = userOf(raw.Dest)
	}
	if dest == "" {
		return Route{}, fmt.Errorf("dest or user is required: %w", ports.ErrInvalid)
	}
	cost := strings.ToLower(strings.TrimSpace(raw.CostClass))
	if cost == "" {
		cost = scenario.CostMedium
	}
	if cost != scenario.CostLow && cost != scenario.CostMedium && cost != scenario.CostHigh {
		return Route{}, fmt.Errorf("route %s: costClass %q is not low, medium or high: %w", dest, raw.CostClass, ports.ErrInvalid)
	}
	notes := raw.Notes
	if notes == "" {
		notes = raw.Description
	}
	secrets := raw.RequiredSecrets
	if len(secrets) == 0 {
		secrets = raw.RequiresSecrets
	}
	return Route{
		Route: scenario.Route{
			Dest:             dest,
			Features:         raw.Features,
			Languages:        flatten(raw.Languages),
			Vendors:          flatten(raw.Vendors),
			RequiredSecrets:  secrets,
			EnabledIn:        raw.enabledIn(),
			CostClass:        cost,
			GreetingLeadInMs: raw.GreetingLeadInMs,
			Notes:            notes,
		},
		TenantHeader: raw.TenantHeader,
	}, nil
}

func (raw rawRoute) enabledIn() []string {
	if len(raw.EnabledIn) > 0 {
		return raw.EnabledIn
	}
	var out []string
	for _, f := range []struct {
		name string
		on   *bool
	}{{"ci", raw.CIEnabled}, {"local", raw.LocalEnabled}, {"staging", raw.StagingEnabled}} {
		if f.on != nil && *f.on {
			out = append(out, f.name)
		}
	}
	// An empty EnabledIn means every environment, so a route switched off
	// everywhere needs a value no environment has.
	if len(out) == 0 && (raw.CIEnabled != nil || raw.LocalEnabled != nil || raw.StagingEnabled != nil) {
		return []string{"none"}
	}
	return out
}

// userOf returns the user part of a SIP URI, or the value when it is not one.
func userOf(dest string) string {
	dest = strings.TrimSpace(dest)
	dest = strings.TrimPrefix(dest, "sip:")
	user, _, _ := strings.Cut(dest, "@")
	return user
}

// flatten reads a YAML list of strings or a map of strings. Map values come
// out in key order.
func flatten(v any) []string {
	var out []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			for _, have := range out {
				if have == s {
					return
				}
			}
			out = append(out, s)
		}
	}
	switch t := v.(type) {
	case []any:
		for _, e := range t {
			add(fmt.Sprint(e))
		}
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			add(fmt.Sprint(t[k]))
		}
	case string:
		add(t)
	}
	return out
}

// RouteRequest is what the dev team is asked to add when no route fits.
type RouteRequest struct {
	// Dest is the suggested route user.
	Dest      string
	Features  []string
	Languages []string
	Env       string
	// Text is the request as the dev team reads it.
	Text string
}

// NoRouteError is returned by Select when no enabled route offers the needed
// features and languages. It wraps ports.ErrNoRoute.
type NoRouteError struct {
	Reason  string
	Request RouteRequest
}

// Error implements error.
func (e *NoRouteError) Error() string { return e.Reason }

// Unwrap lets errors.Is match ports.ErrNoRoute.
func (e *NoRouteError) Unwrap() error { return ports.ErrNoRoute }

// Select returns the cheapest route enabled in env that offers every feature
// and language. A language matches on its primary tag, so es matches es-MX. A
// route of cost class high can be selected; Run applies the cost gate.
func (c *Catalog) Select(features, languages []string, env string) (Route, error) {
	feats := lowered(features)
	langs := primaryTags(languages)
	rows := make([]scenario.Route, len(c.routes))
	for i, r := range c.routes {
		rows[i] = r.Route
	}
	picked, _, err := scenario.SelectRoute(rows, scenario.Need{Features: feats, Languages: langs}, scenario.SelectOptions{Env: env, AllowCostly: true})
	if err != nil {
		if !errors.Is(err, ports.ErrNoRoute) {
			return Route{}, err
		}
		return Route{}, &NoRouteError{Reason: err.Error(), Request: newRouteRequest(feats, langs, env)}
	}
	route, _ := c.Lookup(picked.Dest)
	return route, nil
}

func lowered(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func primaryTags(in []string) []string {
	out := lowered(in)
	for i, s := range out {
		out[i], _, _ = strings.Cut(strings.ReplaceAll(s, "_", "-"), "-")
	}
	return out
}

func newRouteRequest(features, languages []string, env string) RouteRequest {
	if env == "" {
		env = defaultEnv
	}
	parts := append(append([]string{"12345"}, features...), languages...)
	req := RouteRequest{Dest: strings.Join(parts, "-"), Features: features, Languages: languages, Env: env}
	req.Text = fmt.Sprintf("Route request\n"+
		"Please add a twoway route for the voice tests.\n"+
		"  dest (suggested): %s\n"+
		"  features: %s\n"+
		"  languages: %s\n"+
		"  enabled in: %s\n"+
		"The route must be wired in XServer_Load_*.go by the ADDI team; the QA agent never edits XServer.",
		req.Dest, listOrNone(features), listOrNone(languages), env)
	return req
}

func listOrNone(in []string) string {
	if len(in) == 0 {
		return "none"
	}
	return strings.Join(in, ", ")
}
