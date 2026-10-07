package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// probeTimeout bounds one Probe, auth and minimal read included.
const probeTimeout = 15 * time.Second

// Spec is what a factory receives to build one adapter. Secret holds the value
// resolved for this call only; the adapter that keeps it lives for one request.
type Spec struct {
	ID        string
	ProjectID string
	Kind      string
	Name      string
	Config    json.RawMessage
	Secret    Secret
	HTTP      *HTTPClient
}

// TrackerFactory builds a tracker adapter from a connector row.
type TrackerFactory func(ctx context.Context, spec Spec) (TrackerAdapter, error)

// ScmFactory builds a source-control adapter from a connector row.
type ScmFactory func(ctx context.Context, spec Spec) (ScmAdapter, error)

// OtherFactory builds the probe handle of a config-only kind.
type OtherFactory func(ctx context.Context, spec Spec) (Prober, error)

// Registration binds a connector kind to its factory. Exactly one factory is
// set; it decides the role of the kind.
type Registration struct {
	Kind    string
	Tracker TrackerFactory
	Scm     ScmFactory
	Other   OtherFactory
}

// Other is a resolved connector outside the tracker and SCM roles.
type Other struct {
	ID     string
	Kind   string
	Name   string
	Prober Prober
}

// Skipped explains why an enabled row produced no adapter. Reason never holds a
// secret or a config value.
type Skipped struct {
	ID     string
	Kind   string
	Reason string
}

// Resolved is what ForProject returns: the project's tracker (the logging no-op
// when it has none), its SCM host (nil when it has none), its other connectors
// and the rows it skipped.
type Resolved struct {
	Tracker TrackerAdapter
	Scm     ScmAdapter
	Others  []Other
	Skipped []Skipped
}

// Registry resolves a project's connectors. It is safe for concurrent use.
type Registry struct {
	store   Store
	secrets ports.SecretResolver
	http    *HTTPClient
	sink    Sink
	clock   clock.Clock

	mu   sync.RWMutex
	regs map[string]Registration
}

// RegistryOption tunes NewRegistry.
type RegistryOption func(*Registry)

// WithHTTPClient sets the shared HTTP client handed to factories.
func WithHTTPClient(c *HTTPClient) RegistryOption { return func(r *Registry) { r.http = c } }

// WithSink sets the sink a LoggingNoopTracker records into.
func WithSink(s Sink) RegistryOption { return func(r *Registry) { r.sink = s } }

// WithClock sets the clock that stamps last_probe_at.
func WithClock(c clock.Clock) RegistryOption { return func(r *Registry) { r.clock = c } }

// NewRegistry returns a registry reading rows from store and resolving secret
// references through secrets.
func NewRegistry(store Store, secrets ports.SecretResolver, opts ...RegistryOption) *Registry {
	r := &Registry{store: store, secrets: secrets, regs: map[string]Registration{}}
	for _, o := range opts {
		o(r)
	}
	if r.http == nil {
		r.http = NewHTTPClient(HTTPOptions{})
	}
	if r.sink == nil {
		r.sink = NewMemorySink()
	}
	if r.clock == nil {
		r.clock = clock.Real{}
	}
	return r
}

// Sink returns the sink the logging no-op tracker records into; the run bundle
// collects it.
func (r *Registry) Sink() Sink { return r.sink }

// Register adds a factory. It panics on an empty kind, on zero or several
// factories and on a kind registered twice: each is a programming error found at
// startup.
func (r *Registry) Register(reg Registration) {
	n := 0
	if reg.Tracker != nil {
		n++
	}
	if reg.Scm != nil {
		n++
	}
	if reg.Other != nil {
		n++
	}
	if reg.Kind == "" || n != 1 {
		panic(fmt.Sprintf("connectors: Register(%q): a kind and exactly one factory are required", reg.Kind))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.regs[reg.Kind]; dup {
		panic(fmt.Sprintf("connectors: Register: %q registered twice", reg.Kind))
	}
	r.regs[reg.Kind] = reg
}

// Kinds returns the registered kinds, sorted.
func (r *Registry) Kinds() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.regs))
	for k := range r.regs {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type built struct {
	tracker TrackerAdapter
	scm     ScmAdapter
	prober  Prober
}

// build validates the row, resolves its secret once and runs the factory.
func (r *Registry) build(ctx context.Context, row Row) (built, error) {
	if err := ValidateConfig(row.Kind, row.Config); err != nil {
		return built{}, err
	}
	r.mu.RLock()
	reg, ok := r.regs[row.Kind]
	r.mu.RUnlock()
	if !ok {
		return built{}, fmt.Errorf("connectors: no implementation registered for kind %s", row.Kind)
	}
	spec := Spec{ID: row.ID, ProjectID: row.ProjectID, Kind: row.Kind, Name: row.Name, Config: row.Config, HTTP: r.http}
	if row.SecretRef != "" {
		v, err := r.secrets.Resolve(ctx, row.SecretRef)
		if err != nil {
			return built{}, fmt.Errorf("connectors: resolve secret of %s: %w", row.ID, err)
		}
		redact.RegisterSecret(v)
		spec.Secret = NewSecret(v)
	}
	var (
		b   built
		err error
	)
	switch {
	case reg.Tracker != nil:
		b.tracker, err = reg.Tracker(ctx, spec)
	case reg.Scm != nil:
		b.scm, err = reg.Scm(ctx, spec)
	default:
		b.prober, err = reg.Other(ctx, spec)
	}
	if err != nil {
		return built{}, fmt.Errorf("connectors: build %s connector %s: %w", row.Kind, row.ID, err)
	}
	return b, nil
}

// ForProject returns the adapters of the project's enabled connectors. Each
// secret reference is resolved once per call and nothing is kept for the next
// call. A row that fails its schema, cannot resolve its secret or has no
// registered kind is skipped with an error log and listed in Resolved.Skipped.
// With no tracker the result carries a LoggingNoopTracker recording into Sink.
// The first enabled tracker and the first enabled SCM host by connector id win;
// a second of the same role is skipped.
func (r *Registry) ForProject(ctx context.Context, projectID string) (Resolved, error) {
	rows, err := r.store.Connectors(ctx, projectID)
	if err != nil {
		return Resolved{}, err
	}
	lg := log.FromCtx(ctx)
	var out Resolved
	skip := func(row Row, err error) {
		lg.Error().Err(err).Str("connector_id", row.ID).Str("kind", row.Kind).Msg("connector_skipped")
		out.Skipped = append(out.Skipped, Skipped{ID: row.ID, Kind: row.Kind, Reason: redact.String(err.Error())})
	}
	for _, row := range rows {
		if !row.Enabled {
			continue
		}
		b, err := r.build(ctx, row)
		switch {
		case err != nil:
			skip(row, err)
		case b.tracker != nil && out.Tracker != nil:
			skip(row, errors.New("connectors: a tracker connector is already in use for this project"))
		case b.scm != nil && out.Scm != nil:
			skip(row, errors.New("connectors: an scm connector is already in use for this project"))
		case b.tracker != nil:
			out.Tracker = b.tracker
		case b.scm != nil:
			out.Scm = b.scm
		default:
			out.Others = append(out.Others, Other{ID: row.ID, Kind: row.Kind, Name: row.Name, Prober: b.prober})
		}
	}
	if out.Tracker == nil {
		out.Tracker = NewLoggingNoopTracker(r.sink)
	}
	return out, nil
}

// Probe checks one connector (authentication plus a minimal read) and stores the
// outcome in last_probe_ok and last_probe_at. A config that fails its schema, a
// missing secret and an unregistered kind are failed probes with the reason in
// Detail, not errors. The returned error is for an unknown connector or a store
// failure. The connector may be disabled: the console probes before enabling.
func (r *Registry) Probe(ctx context.Context, projectID, id string) (common.ConnectorProbe, error) {
	row, err := r.store.Connector(ctx, projectID, id)
	if err != nil {
		return common.ConnectorProbe{}, err
	}
	res := r.probeRow(ctx, row)
	res.Detail = redact.String(res.Detail)
	if err := r.store.SaveProbe(ctx, projectID, id, res.OK, r.clock.Now().UTC()); err != nil {
		return res, err
	}
	if !res.OK {
		lg := log.FromCtx(ctx)
		lg.Warn().Str("connector_id", id).Str("kind", row.Kind).Msg("connector_probe_failed")
	}
	return res, nil
}

func (r *Registry) probeRow(ctx context.Context, row Row) common.ConnectorProbe {
	b, err := r.build(ctx, row)
	if err != nil {
		return common.ConnectorProbe{OK: false, Detail: err.Error()}
	}
	var p Prober
	switch {
	case b.tracker != nil:
		p = b.tracker
	case b.scm != nil:
		p = b.scm
	default:
		p = b.prober
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	start := r.clock.Now()
	res, err := p.Probe(ctx)
	if err != nil {
		return common.ConnectorProbe{OK: false, Detail: err.Error()}
	}
	if res.LatencyMs == 0 {
		res.LatencyMs = r.clock.Now().Sub(start).Milliseconds()
	}
	return res
}
