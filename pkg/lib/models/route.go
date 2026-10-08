package models

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"sync"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Logical model names stages call.
const (
	LogicalPlanner     = "qa-planner"
	LogicalJudge       = "qa-judge"
	LogicalAuthor      = "qa-author"
	LogicalAnalyst     = "qa-analyst"
	LogicalVoiceWriter = "qa-voice-writer"
	LogicalResearcher  = "qa-researcher"
	LogicalExplorer    = "qa-explorer"
	LogicalEmbed       = "qa-embed"
)

// Logicals lists every logical model in a stable order.
var Logicals = []string{
	LogicalPlanner, LogicalJudge, LogicalAuthor, LogicalAnalyst,
	LogicalVoiceWriter, LogicalResearcher, LogicalExplorer, LogicalEmbed,
}

// TokenWindows is the default context window of each logical model. qa-author
// may use 1m where the provider offers it; qa-embed has no window.
var TokenWindows = map[string]int{
	LogicalPlanner: 200_000, LogicalJudge: 64_000, LogicalAuthor: 200_000, LogicalAnalyst: 200_000,
	LogicalVoiceWriter: 200_000, LogicalResearcher: 200_000, LogicalExplorer: 200_000,
}

// Provider names.
const (
	ProviderBifrost   = "bifrost"
	ProviderOpenAI    = "openai"
	ProviderAnthropic = "anthropic"
	ProviderVertex    = "vertex"
	ProviderAzure     = "azure"
	ProviderOllama    = "ollama"
	ProviderMock      = "mock"
)

// Providers lists every provider name a route may carry.
var Providers = []string{ProviderBifrost, ProviderOpenAI, ProviderAnthropic, ProviderVertex, ProviderAzure, ProviderOllama, ProviderMock}

// Where a resolved route came from.
const (
	SourceProject  = "project"
	SourcePlatform = "platform"
	SourceEnv      = "env"
)

// Route maps one logical model to a provider model and its prices.
type Route struct {
	ID        string
	ProjectID string // empty for a platform default or an env default
	Logical   string
	Provider  string
	Model     string
	// MaxTokens caps the completion when the request sets none. Zero means the
	// router default.
	MaxTokens int
	// Temperature is the default when the request sets none. Nil means the
	// logical model default (0 for planner and judge).
	Temperature *float64
	// PriceInMicrosPer1k and PriceOutMicrosPer1k are micros of a US dollar per
	// 1000 prompt and completion tokens.
	PriceInMicrosPer1k  int64
	PriceOutMicrosPer1k int64
	// Source is project, platform or env.
	Source string
}

// Validate checks the fields a stored route needs.
func (r Route) Validate() error {
	switch {
	case !slices.Contains(Logicals, r.Logical):
		return fmt.Errorf("%w: unknown logical model %q", ErrInvalid, r.Logical)
	case !slices.Contains(Providers, r.Provider):
		return fmt.Errorf("%w: unknown provider %q", ErrInvalid, r.Provider)
	case r.Model == "":
		return fmt.Errorf("%w: model is empty", ErrInvalid)
	case r.MaxTokens < 0 || r.PriceInMicrosPer1k < 0 || r.PriceOutMicrosPer1k < 0:
		return fmt.Errorf("%w: maxTokens and prices must not be negative", ErrInvalid)
	case r.Temperature != nil && (*r.Temperature < 0 || *r.Temperature > 2):
		return fmt.Errorf("%w: temperature must be between 0 and 2", ErrInvalid)
	}
	return nil
}

// RouteStore reads and writes qa_model_routes.
type RouteStore interface {
	// Find returns the route of logical for projectID: the project's own row,
	// else the platform default row. ok is false when neither exists. An empty
	// projectID reads the platform default only.
	Find(ctx context.Context, projectID, logical string) (Route, bool, error)
	// List returns every route that applies to projectID: its own rows and the
	// platform default rows, ordered by logical name, project rows first.
	List(ctx context.Context, projectID string) ([]Route, error)
	// Upsert writes the project's own rows, one per logical name.
	Upsert(ctx context.Context, projectID string, routes []Route) error
}

// Defaults are the QA_MODEL_* settings used when no row serves a logical model.
type Defaults struct {
	Provider string
}

// Resolver turns a logical name into a Route.
type Resolver struct {
	Store    RouteStore
	Defaults Defaults
}

// Resolve applies the resolution order: project row, platform default row,
// env default. With no env provider it returns ErrNoRoute.
func (r Resolver) Resolve(ctx context.Context, projectID, logical string) (Route, error) {
	if !slices.Contains(Logicals, logical) {
		return Route{}, fmt.Errorf("%w: unknown logical model %q", ErrInvalid, logical)
	}
	if r.Store != nil {
		rt, ok, err := r.Store.Find(ctx, projectID, logical)
		if err != nil {
			return Route{}, fmt.Errorf("models: read route %s: %w", logical, err)
		}
		if ok {
			return rt, nil
		}
	}
	if r.Defaults.Provider == "" {
		return Route{}, fmt.Errorf("%w: %s", ErrNoRoute, logical)
	}
	return Route{Logical: logical, Provider: r.Defaults.Provider, Model: logical, Source: SourceEnv}, nil
}

// Effective returns the route of every logical model for projectID, with the
// env default filling the gaps. Logical models with no route at all are left out.
func (r Resolver) Effective(ctx context.Context, projectID string) ([]Route, error) {
	out := make([]Route, 0, len(Logicals))
	for _, l := range Logicals {
		rt, err := r.Resolve(ctx, projectID, l)
		if err != nil {
			if isNoRoute(err) {
				continue
			}
			return nil, err
		}
		out = append(out, rt)
	}
	return out, nil
}

// MemoryRoutes is an in-memory RouteStore for tests and dev.
type MemoryRoutes struct {
	mu   sync.Mutex
	rows map[string]Route // key: projectID + "\x00" + logical
}

var _ RouteStore = (*MemoryRoutes)(nil)

// NewMemoryRoutes returns an empty store.
func NewMemoryRoutes() *MemoryRoutes { return &MemoryRoutes{rows: map[string]Route{}} }

func routeKey(projectID, logical string) string { return projectID + "\x00" + logical }

// Put stores rt under rt.ProjectID ("" for a platform default).
func (m *MemoryRoutes) Put(rt Route) *MemoryRoutes {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rt.ID == "" {
		rt.ID = ids.New()
	}
	m.rows[routeKey(rt.ProjectID, rt.Logical)] = rt
	return m
}

// Find implements RouteStore.
func (m *MemoryRoutes) Find(_ context.Context, projectID, logical string) (Route, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if projectID != "" {
		if rt, ok := m.rows[routeKey(projectID, logical)]; ok {
			rt.Source = SourceProject
			return rt, true, nil
		}
	}
	if rt, ok := m.rows[routeKey("", logical)]; ok {
		rt.Source = SourcePlatform
		return rt, true, nil
	}
	return Route{}, false, nil
}

// List implements RouteStore.
func (m *MemoryRoutes) List(_ context.Context, projectID string) ([]Route, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Route
	for _, rt := range m.rows {
		switch {
		case projectID != "" && rt.ProjectID == projectID:
			rt.Source = SourceProject
		case rt.ProjectID == "":
			rt.Source = SourcePlatform
		default:
			continue
		}
		out = append(out, rt)
	}
	sortRoutes(out)
	return out, nil
}

// Upsert implements RouteStore.
func (m *MemoryRoutes) Upsert(_ context.Context, projectID string, routes []Route) error {
	if projectID == "" {
		return fmt.Errorf("%w: project id is empty", ErrInvalid)
	}
	for _, rt := range routes {
		if err := rt.Validate(); err != nil {
			return err
		}
	}
	for _, rt := range routes {
		rt.ProjectID = projectID
		m.Put(rt)
	}
	return nil
}

func sortRoutes(rs []Route) {
	sort.SliceStable(rs, func(i, j int) bool {
		if rs[i].Logical != rs[j].Logical {
			return rs[i].Logical < rs[j].Logical
		}
		return rs[i].ProjectID > rs[j].ProjectID
	})
}

// DBRoutes is the qa_model_routes RouteStore. Reads and writes run as the
// project (WithSystem), so row level security applies as for every worker write.
type DBRoutes struct{ DB *db.DB }

var _ RouteStore = DBRoutes{}

// Find implements RouteStore.
func (s DBRoutes) Find(ctx context.Context, projectID, logical string) (Route, bool, error) {
	var rows []models.ModelRoute
	read := func(tx *gorm.DB) error {
		return tx.Where("logical = ? AND (project_id IS NULL OR project_id = ?)", logical, projectID).
			Order("project_id IS NULL").Limit(1).Find(&rows).Error
	}
	var err error
	if projectID == "" {
		err = s.DB.Gorm().WithContext(ctx).Where("logical = ? AND project_id IS NULL", logical).Limit(1).Find(&rows).Error
	} else {
		err = s.DB.WithSystem(ctx, projectID, read)
	}
	if err != nil {
		return Route{}, false, err
	}
	if len(rows) == 0 {
		return Route{}, false, nil
	}
	return fromRow(rows[0]), true, nil
}

// List implements RouteStore.
func (s DBRoutes) List(ctx context.Context, projectID string) ([]Route, error) {
	var rows []models.ModelRoute
	var err error
	if projectID == "" {
		err = s.DB.Gorm().WithContext(ctx).Where("project_id IS NULL").Find(&rows).Error
	} else {
		err = s.DB.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
			return tx.Where("project_id IS NULL OR project_id = ?", projectID).Find(&rows).Error
		})
	}
	if err != nil {
		return nil, err
	}
	out := make([]Route, len(rows))
	for i, r := range rows {
		out[i] = fromRow(r)
	}
	sortRoutes(out)
	return out, nil
}

// Upsert implements RouteStore.
func (s DBRoutes) Upsert(ctx context.Context, projectID string, routes []Route) error {
	if projectID == "" {
		return fmt.Errorf("%w: project id is empty", ErrInvalid)
	}
	for _, rt := range routes {
		if err := rt.Validate(); err != nil {
			return err
		}
	}
	return s.DB.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		for _, rt := range routes {
			res := tx.Model(&models.ModelRoute{}).Where("project_id = ? AND logical = ?", projectID, rt.Logical).
				Updates(map[string]any{
					"provider": rt.Provider, "model": rt.Model, "max_tokens": nullInt(rt.MaxTokens),
					"temperature": float32Ptr(rt.Temperature), "price_in_micros_per_1k": rt.PriceInMicrosPer1k,
					"price_out_micros_per_1k": rt.PriceOutMicrosPer1k,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected > 0 {
				continue
			}
			if err := tx.Create(toRow(projectID, rt)).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func float32Ptr(t *float64) *float32 {
	if t == nil {
		return nil
	}
	f := float32(*t)
	return &f
}

func nullInt(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

func toRow(projectID string, rt Route) *models.ModelRoute {
	row := &models.ModelRoute{
		ID: ids.New(), ProjectID: &projectID, Logical: rt.Logical, Provider: rt.Provider, Model: rt.Model,
		MaxTokens: nullInt(rt.MaxTokens), PriceInMicrosPer1k: &rt.PriceInMicrosPer1k, PriceOutMicrosPer1k: &rt.PriceOutMicrosPer1k,
	}
	row.Temperature = float32Ptr(rt.Temperature)
	return row
}

func fromRow(r models.ModelRoute) Route {
	rt := Route{ID: r.ID, Logical: r.Logical, Provider: r.Provider, Model: r.Model, Source: SourcePlatform}
	if r.ProjectID != nil {
		rt.ProjectID = *r.ProjectID
		rt.Source = SourceProject
	}
	if r.MaxTokens != nil {
		rt.MaxTokens = *r.MaxTokens
	}
	if r.Temperature != nil {
		t := math.Round(float64(*r.Temperature)*1e4) / 1e4
		rt.Temperature = &t
	}
	if r.PriceInMicrosPer1k != nil {
		rt.PriceInMicrosPer1k = *r.PriceInMicrosPer1k
	}
	if r.PriceOutMicrosPer1k != nil {
		rt.PriceOutMicrosPer1k = *r.PriceOutMicrosPer1k
	}
	return rt
}
