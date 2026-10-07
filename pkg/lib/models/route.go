package models

import (
	"context"
	"fmt"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Route maps one logical model to a provider, a vendor model and prices.
type Route struct {
	// ProjectID is empty for a platform default row.
	ProjectID string `json:"-"`
	// Logical is the logical model name.
	Logical string `json:"logical"`
	// Provider is one of Providers.
	Provider string `json:"provider"`
	// Model is the vendor model id (the deployment name on azure).
	Model string `json:"model"`
	// MaxTokens caps the completion; 0 means the router default.
	MaxTokens int `json:"maxTokens,omitempty"`
	// Temperature is the route default; nil means the logical model default.
	Temperature *float64 `json:"temperature,omitempty"`
	// PriceInMicrosPer1k and PriceOutMicrosPer1k are USD micros per 1000
	// prompt and completion tokens.
	PriceInMicrosPer1k  int64 `json:"priceInMicrosPer1k"`
	PriceOutMicrosPer1k int64 `json:"priceOutMicrosPer1k"`
	// Source says where resolution found the route: project, platform or env.
	Source string `json:"source,omitempty"`
}

// Validate reports why r cannot be stored.
func (r Route) Validate() error {
	switch {
	case !IsLogical(r.Logical):
		return fmt.Errorf("logical %q is not one of %v", r.Logical, Logicals)
	case !IsProvider(r.Provider):
		return fmt.Errorf("provider %q is not one of %v", r.Provider, Providers)
	case r.Model == "":
		return fmt.Errorf("route %s: model is empty", r.Logical)
	case r.MaxTokens < 0:
		return fmt.Errorf("route %s: maxTokens is negative", r.Logical)
	case r.PriceInMicrosPer1k < 0 || r.PriceOutMicrosPer1k < 0:
		return fmt.Errorf("route %s: a price is negative", r.Logical)
	case r.Temperature != nil && (*r.Temperature < 0 || *r.Temperature > 2):
		return fmt.Errorf("route %s: temperature is outside 0..2", r.Logical)
	}
	return nil
}

// RouteStore reads and writes qa_model_routes.
type RouteStore interface {
	// Routes returns the project's own rows and the platform default rows
	// (Route.ProjectID empty), in any order.
	Routes(ctx context.Context, projectID string) ([]Route, error)
	// ReplaceRoutes makes routes the complete set of the project's own rows.
	// An empty set removes them all, so the platform defaults apply again.
	ReplaceRoutes(ctx context.Context, projectID string, routes []Route) error
}

// Resolver finds the route of a logical model: the project row, else the
// platform default row, else the environment default.
type Resolver struct {
	store RouteStore
	cfg   Config
}

// NewResolver returns a Resolver over store and the environment defaults of cfg.
func NewResolver(store RouteStore, cfg Config) *Resolver { return &Resolver{store: store, cfg: cfg} }

// Resolve returns the route for logical in the project, or ErrNoRoute.
func (r *Resolver) Resolve(ctx context.Context, projectID, logical string) (Route, error) {
	var rows []Route
	if r.store != nil {
		var err error
		if rows, err = r.store.Routes(ctx, projectID); err != nil {
			return Route{}, fmt.Errorf("models: read routes: %w", err)
		}
	}
	return pick(rows, r.cfg, projectID, logical)
}

// Effective returns the route of every logical model that has one, in Logicals
// order. A logical model without any route is left out.
func (r *Resolver) Effective(ctx context.Context, projectID string) ([]Route, error) {
	var rows []Route
	if r.store != nil {
		var err error
		if rows, err = r.store.Routes(ctx, projectID); err != nil {
			return nil, fmt.Errorf("models: read routes: %w", err)
		}
	}
	var out []Route
	for _, logical := range Logicals {
		if route, err := pick(rows, r.cfg, projectID, logical); err == nil {
			out = append(out, route)
		}
	}
	return out, nil
}

func pick(rows []Route, cfg Config, projectID, logical string) (Route, error) {
	var platform *Route
	for i := range rows {
		row := rows[i]
		if row.Logical != logical {
			continue
		}
		switch {
		case projectID != "" && row.ProjectID == projectID:
			row.Source = SourceProject
			return row, nil
		case row.ProjectID == "":
			platform = &rows[i]
		}
	}
	if platform != nil {
		row := *platform
		row.Source = SourcePlatform
		return row, nil
	}
	if cfg.Provider != "" && IsProvider(cfg.Provider) {
		return Route{Logical: logical, Provider: cfg.Provider, Model: logical, Source: SourceEnv}, nil
	}
	return Route{}, fmt.Errorf("%w: %s", ErrNoRoute, logical)
}

// MemoryRouteStore is an in-memory RouteStore for tests and database-less dev runs.
type MemoryRouteStore struct {
	mu   sync.Mutex
	rows []Route
}

// NewMemoryRouteStore returns a store holding rows.
func NewMemoryRouteStore(rows ...Route) *MemoryRouteStore {
	return &MemoryRouteStore{rows: append([]Route(nil), rows...)}
}

// Routes implements RouteStore.
func (s *MemoryRouteStore) Routes(_ context.Context, projectID string) ([]Route, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Route
	for _, r := range s.rows {
		if r.ProjectID == "" || r.ProjectID == projectID {
			out = append(out, r)
		}
	}
	return out, nil
}

// ReplaceRoutes implements RouteStore.
func (s *MemoryRouteStore) ReplaceRoutes(_ context.Context, projectID string, routes []Route) error {
	if projectID == "" {
		return fmt.Errorf("%w: routes are replaced per project", ports.ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.rows[:0:0]
	for _, r := range s.rows {
		if r.ProjectID != projectID {
			kept = append(kept, r)
		}
	}
	for _, r := range routes {
		r.ProjectID = projectID
		r.Source = ""
		kept = append(kept, r)
	}
	s.rows = kept
	return nil
}
