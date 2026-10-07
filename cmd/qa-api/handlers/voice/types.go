package voice

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/replay"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/scenario"
)

// Scenario statuses stored in qa_voice_scenarios.status.
const (
	StatusDraft    = "draft"
	StatusCompiled = "compiled"
	StatusRun      = "run"
	StatusPromoted = "promoted"
)

// Scenario is one qa_voice_scenarios row: the timeline plus the compile and run
// state around it.
type Scenario struct {
	ID          string
	ProjectID   string
	Name        string
	Route       string
	Status      string
	WavKey      string
	TemplateKey string
	LastRunID   string
	Timeline    common.VoiceScenario
}

// Route is one entry of the twoway route catalog.
type Route = scenario.Route

// Source is one row of the artifact registry: an output twoway writes for a
// call and the paths an expectation may address in it.
type Source struct {
	Source         string            `json:"source"`
	ObjectSuffix   string            `json:"objectSuffix"`
	Required       bool              `json:"required"`
	FieldMap       map[string]string `json:"fieldMap"`
	WellKnownPaths []string          `json:"wellKnownPaths"`
	SampleKey      string            `json:"sampleKey,omitempty"`
}

// Store keeps the scenarios, the route catalog and the artifact registry of a
// project. Methods return ports.ErrNotFound for a missing row and
// ports.ErrConflict for a duplicate key.
type Store interface {
	// ListScenarios returns one page in id order after cursor, and the cursor of the next page.
	ListScenarios(ctx context.Context, projectID, cursor string, limit int) (items []Scenario, next string, err error)
	GetScenario(ctx context.Context, projectID, id string) (Scenario, error)
	CreateScenario(ctx context.Context, s Scenario) error
	UpdateScenario(ctx context.Context, s Scenario) error
	DeleteScenario(ctx context.Context, projectID, id string) error

	ListRoutes(ctx context.Context, projectID string) ([]Route, error)
	GetRoute(ctx context.Context, projectID, dest string) (Route, error)
	CreateRoute(ctx context.Context, projectID string, r Route) error
	UpdateRoute(ctx context.Context, projectID string, r Route) error

	ListSources(ctx context.Context, projectID string) ([]Source, error)
	CreateSource(ctx context.Context, projectID string, s Source) error

	// Seed stores routes and sources only when the project has neither, and
	// reports whether it did. Two callers racing seed once.
	Seed(ctx context.Context, projectID string, routes []Route, sources []Source) (bool, error)
}

// Promotion is what a Promoter turns into a pull request.
type Promotion struct {
	ProjectID   string
	Scenario    Scenario
	WavKey      string
	TemplateKey string
}

// Promoter opens the suite-promotion pull request for a compiled scenario. It
// may only write test paths. Nil leaves POST …/promote at 501.
type Promoter interface {
	Promote(ctx context.Context, p Promotion) (prURL string, err error)
}

// ReplaySource renders the replay page of the scenario's last run. It returns
// ports.ErrNotFound when the scenario has no finished run. Nil leaves GET
// …/replay at 501.
type ReplaySource interface {
	Replay(ctx context.Context, projectID string, s Scenario) (replay.Output, error)
}
