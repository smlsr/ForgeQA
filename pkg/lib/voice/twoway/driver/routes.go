package driver

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Cost classes of a route, cheapest first.
const (
	CostLow    = "low"
	CostMedium = "medium"
	CostHigh   = "high"
)

// Environments a route can be enabled in.
const (
	EnvCI      = "ci"
	EnvLocal   = "local"
	EnvStaging = "staging"
)

// Route is one row of the route catalog (qa_voice_routes). Dest is what twoway
// receives as -dest: a SIP URI, or a bare route user that the driver completes
// with the SIP host of its Config.
type Route struct {
	Dest             string            `json:"dest" yaml:"dest"`
	User             string            `json:"user,omitempty" yaml:"user,omitempty"`
	Description      string            `json:"description,omitempty" yaml:"description,omitempty"`
	Features         []string          `json:"features,omitempty" yaml:"features,omitempty"`
	Languages        []string          `json:"languages,omitempty" yaml:"languages,omitempty"`
	Vendors          []string          `json:"vendors,omitempty" yaml:"vendors,omitempty"`
	RequiredSecrets  []string          `json:"requiredSecrets,omitempty" yaml:"requiredSecrets,omitempty"`
	EnabledIn        []string          `json:"enabledIn,omitempty" yaml:"enabledIn,omitempty"`
	CostClass        string            `json:"costClass,omitempty" yaml:"costClass,omitempty"`
	GreetingLeadInMs int               `json:"greetingLeadInMs,omitempty" yaml:"greetingLeadInMs,omitempty"`
	Headers          map[string]string `json:"headers,omitempty" yaml:"headers,omitempty"`
	Notes            string            `json:"notes,omitempty" yaml:"notes,omitempty"`
}

// Name is the route user: User when set, otherwise the user part of Dest.
func (r Route) Name() string {
	if r.User != "" {
		return r.User
	}
	return userOf(r.Dest)
}

func userOf(dest string) string {
	s := strings.TrimPrefix(strings.TrimPrefix(dest, "sips:"), "sip:")
	if i := strings.IndexByte(s, '@'); i >= 0 {
		return s[:i]
	}
	return s
}

// Is reports whether name addresses the route: its user or its Dest.
func (r Route) Is(name string) bool {
	return name != "" && (name == r.Dest || name == r.Name())
}

// EnabledFor reports whether the route may run in env. A route that names no
// environment runs everywhere.
func (r Route) EnabledFor(env string) bool {
	if len(r.EnabledIn) == 0 {
		return true
	}
	for _, e := range r.EnabledIn {
		if strings.EqualFold(e, env) {
			return true
		}
	}
	return false
}

// Offers reports whether the route has every feature and language.
func (r Route) Offers(features, languages []string) bool {
	have := lowerSet(r.Features)
	for _, f := range features {
		if !have[strings.ToLower(strings.TrimSpace(f))] {
			return false
		}
	}
	langs := map[string]bool{}
	for _, l := range r.Languages {
		langs[primaryLang(l)] = true
	}
	for _, l := range languages {
		if !langs[primaryLang(l)] {
			return false
		}
	}
	return true
}

func lowerSet(in []string) map[string]bool {
	out := make(map[string]bool, len(in))
	for _, s := range in {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			out[s] = true
		}
	}
	return out
}

// primaryLang reduces es-MX, es_MX and ES to es.
func primaryLang(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(tag, "-_"); i >= 0 {
		tag = tag[:i]
	}
	return tag
}

func costRank(c string) int {
	switch c {
	case CostLow, "":
		return 0
	case CostMedium:
		return 1
	default:
		return 2
	}
}

// Catalog is an immutable list of routes.
type Catalog struct {
	routes []Route
}

// NewCatalog returns a catalog of the routes. It rejects a route without a
// dest, an unknown cost class and two routes with the same name.
func NewCatalog(routes []Route) (*Catalog, error) {
	seen := map[string]bool{}
	out := make([]Route, 0, len(routes))
	for i, r := range routes {
		if strings.TrimSpace(r.Dest) == "" {
			return nil, fmt.Errorf("%w: route %d has no dest", ports.ErrInvalid, i+1)
		}
		switch r.CostClass {
		case "":
			r.CostClass = CostLow
		case CostLow, CostMedium, CostHigh:
		default:
			return nil, fmt.Errorf("%w: route %s has cost class %q, want low, medium or high", ports.ErrInvalid, r.Dest, r.CostClass)
		}
		if seen[r.Name()] {
			return nil, fmt.Errorf("%w: route %s is listed twice", ports.ErrInvalid, r.Name())
		}
		seen[r.Name()] = true
		out = append(out, r)
	}
	return &Catalog{routes: out}, nil
}

// Routes returns a copy of the routes in catalog order.
func (c *Catalog) Routes() []Route {
	return append([]Route(nil), c.routes...)
}

// Lookup returns the route addressed by name (its user or its dest).
func (c *Catalog) Lookup(name string) (Route, error) {
	for _, r := range c.routes {
		if r.Is(name) {
			return r, nil
		}
	}
	return Route{}, fmt.Errorf("%w: route %q is not in the catalog", ports.ErrNotFound, name)
}

// Select returns the cheapest route enabled in env that offers every feature
// and language: lowest cost class, then fewest surplus features, then name. An
// empty env means ci. When nothing fits it returns a *NoRouteError, which is
// ports.ErrNoRoute, carrying the rendered route request.
func (c *Catalog) Select(features, languages []string, env string) (Route, error) {
	if env == "" {
		env = EnvCI
	}
	var fit []Route
	for _, r := range c.routes {
		if r.EnabledFor(env) && r.Offers(features, languages) {
			fit = append(fit, r)
		}
	}
	if len(fit) == 0 {
		return Route{}, &NoRouteError{Request: NewRouteRequest(features, languages, env)}
	}
	sort.SliceStable(fit, func(i, j int) bool {
		a, b := fit[i], fit[j]
		if ra, rb := costRank(a.CostClass), costRank(b.CostClass); ra != rb {
			return ra < rb
		}
		if len(a.Features) != len(b.Features) {
			return len(a.Features) < len(b.Features)
		}
		return a.Name() < b.Name()
	})
	return fit[0], nil
}

// RouteRequest is the ask to the ADDI team for a route that does not exist
// yet: a suggested route user, the features and languages it must have, and the
// feature flags the test client has to enable for it.
type RouteRequest struct {
	DestSuggestion string   `json:"destSuggestion"`
	Features       []string `json:"features"`
	Languages      []string `json:"languages"`
	Flags          []string `json:"flags"`
	Env            string   `json:"env"`
}

// scoringFlags are the flags a route needs for STATS, QA and SCORE objects to
// be written, which every full twoway test loads.
var scoringFlags = []string{"qa_scoring", "translation_scoring"}

// NewRouteRequest builds the route request for the needs. Features and
// languages are lower-cased, de-duplicated and sorted.
func NewRouteRequest(features, languages []string, env string) RouteRequest {
	feats := sortedSet(features)
	langs := sortedSet(languages)
	flags := sortedSet(append(append([]string(nil), feats...), scoringFlags...))
	parts := append([]string{"12345"}, feats...)
	parts = append(parts, langs...)
	return RouteRequest{
		DestSuggestion: strings.Join(parts, "-"),
		Features:       feats,
		Languages:      langs,
		Flags:          flags,
		Env:            env,
	}
}

func sortedSet(in []string) []string {
	set := lowerSet(in)
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// Render returns the request as the text of an approval or a Jira comment.
func (r RouteRequest) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Route request: no voice route enabled in %s offers features [%s] and languages [%s].\n", r.Env, strings.Join(r.Features, ", "), strings.Join(r.Languages, ", "))
	fmt.Fprintf(&b, "- dest user: %s\n", r.DestSuggestion)
	fmt.Fprintf(&b, "- features: %s\n", strings.Join(r.Features, ", "))
	fmt.Fprintf(&b, "- languages: %s\n", strings.Join(r.Languages, ", "))
	fmt.Fprintf(&b, "- flags to enable on the test client: %s\n", strings.Join(r.Flags, ", "))
	return b.String()
}

// NoRouteError is returned by Select when no route fits.
type NoRouteError struct {
	Request RouteRequest
}

// Error implements error.
func (e *NoRouteError) Error() string {
	return fmt.Sprintf("%s: features [%s] languages [%s] in %s; request dest %s",
		ports.ErrNoRoute.Error(), strings.Join(e.Request.Features, ", "), strings.Join(e.Request.Languages, ", "), e.Request.Env, e.Request.DestSuggestion)
}

// Unwrap makes errors.Is(err, ports.ErrNoRoute) true.
func (e *NoRouteError) Unwrap() error { return ports.ErrNoRoute }

// stringList reads a YAML sequence, a mapping (its values, in key order) or a
// scalar, so one decoder takes both the spec's lists and the shapes of
// examples/.forge/qa/voice.yaml (languages {source, target}, vendors {asr: ...}).
type stringList []string

// UnmarshalYAML implements yaml.Unmarshaler.
func (s *stringList) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		*s = stringList{n.Value}
	case yaml.SequenceNode:
		out := make(stringList, 0, len(n.Content))
		for _, c := range n.Content {
			out = append(out, c.Value)
		}
		*s = out
	case yaml.MappingNode:
		keys := make([]string, 0, len(n.Content)/2)
		vals := map[string]string{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i+1].Kind != yaml.ScalarNode {
				return fmt.Errorf("line %d: the value of %q must be a string", n.Content[i+1].Line, n.Content[i].Value)
			}
			keys = append(keys, n.Content[i].Value)
			vals[n.Content[i].Value] = n.Content[i+1].Value
		}
		sort.Strings(keys)
		out := make(stringList, 0, len(keys))
		for _, k := range keys {
			out = append(out, vals[k])
		}
		*s = out
	default:
		return fmt.Errorf("line %d: want a list, a mapping or a string", n.Line)
	}
	return nil
}

type yamlRoute struct {
	Dest             string            `yaml:"dest"`
	User             string            `yaml:"user"`
	Description      string            `yaml:"description"`
	Features         stringList        `yaml:"features"`
	Languages        stringList        `yaml:"languages"`
	Vendors          stringList        `yaml:"vendors"`
	RequiredSecrets  stringList        `yaml:"requiredSecrets"`
	RequiresSecrets  stringList        `yaml:"requiresSecrets"`
	EnabledIn        stringList        `yaml:"enabledIn"`
	CIEnabled        *bool             `yaml:"ciEnabled"`
	LocalEnabled     *bool             `yaml:"localEnabled"`
	CostClass        string            `yaml:"costClass"`
	GreetingLeadInMs int               `yaml:"greetingLeadInMs"`
	Headers          map[string]string `yaml:"headers"`
	Notes            string            `yaml:"notes"`
}

func (y yamlRoute) route() Route {
	r := Route{
		Dest: y.Dest, User: y.User, Description: y.Description,
		Features: lowerAll(y.Features), Languages: y.Languages, Vendors: y.Vendors,
		RequiredSecrets: y.RequiredSecrets, EnabledIn: lowerAll(y.EnabledIn),
		CostClass: y.CostClass, GreetingLeadInMs: y.GreetingLeadInMs, Headers: y.Headers, Notes: y.Notes,
	}
	if len(r.RequiredSecrets) == 0 {
		r.RequiredSecrets = y.RequiresSecrets
	}
	if len(r.EnabledIn) == 0 && (y.CIEnabled != nil || y.LocalEnabled != nil) {
		if y.CIEnabled != nil && *y.CIEnabled {
			r.EnabledIn = append(r.EnabledIn, EnvCI)
		}
		if y.LocalEnabled != nil && *y.LocalEnabled {
			r.EnabledIn = append(r.EnabledIn, EnvLocal)
		}
		if len(r.EnabledIn) == 0 {
			r.EnabledIn = []string{"none"}
		}
	}
	return r
}

func lowerAll(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(strings.TrimSpace(s))
	}
	return out
}

// LoadCatalog seeds a catalog from a voice.yaml document. The routes are read
// from a top-level routes list (FORGEQA/spec/VOICE-TWOWAY.md) or, as in
// examples/.forge/qa/voice.yaml, from e2e.twoway.routes.
func LoadCatalog(r io.Reader) (*Catalog, error) {
	var doc struct {
		Routes []yamlRoute `yaml:"routes"`
		E2E    struct {
			Twoway struct {
				Routes []yamlRoute `yaml:"routes"`
			} `yaml:"twoway"`
		} `yaml:"e2e"`
	}
	if err := yaml.NewDecoder(r).Decode(&doc); err != nil {
		return nil, fmt.Errorf("%w: read voice.yaml routes: %v", ports.ErrInvalid, err)
	}
	rows := doc.Routes
	if len(rows) == 0 {
		rows = doc.E2E.Twoway.Routes
	}
	routes := make([]Route, 0, len(rows))
	for _, y := range rows {
		routes = append(routes, y.route())
	}
	return NewCatalog(routes)
}
