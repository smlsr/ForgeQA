// Package strategies chooses, for every planned test case, the skill that
// proves it. Skills say how to prove something; strategies say when to pick
// which skill. The choice is deterministic: equal inputs give an identical
// result, and every result carries the reasons and the rejected alternatives.
package strategies

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// BundleStageName is the run bundle file the selections of one run are written to.
const BundleStageName = "06-strategy-selection.json"

// CaseInputs is what the engine knows about a case beyond the case itself.
// The S06 stage builds it from the ticket, the impact set, the area tags and
// the environment the case runs in.
type CaseInputs struct {
	// ACTexts are the texts of the acceptance criteria the case proves.
	ACTexts []string
	// Areas are the area slugs of the ticket.
	Areas []string
	// Layer is the layer of the ticket; empty when unknown.
	Layer common.Layer
	// Signals holds further named signals, for example impact.integrations or
	// service.kind, each with the values that are true for the case.
	Signals map[string][]string
	// Capabilities are the capabilities of the environment the case runs in.
	Capabilities []string
	// ApplicableKinds are the kinds the applicability decision allows. Empty
	// means every kind.
	ApplicableKinds []common.TestKind
}

// Source reads the per-case facts the engine cannot derive from the case.
type Source interface {
	// Case returns the inputs of c.
	Case(ctx context.Context, projectID string, c common.TestCase) (CaseInputs, error)
	// ImageTools lists the binaries present in a skill image.
	ImageTools(ctx context.Context, image string) ([]string, error)
}

// SkillStats is what the ledger and the asset statistics say about a skill.
type SkillStats struct {
	Runs   int
	Passes int
	Flakes int
}

// History reads the track record of a skill in a project.
type History interface {
	// Stats returns the counters of skillKey; a skill never run returns zeros.
	Stats(ctx context.Context, projectID, skillKey string) (SkillStats, error)
}

// Store is the strategy table and the selection table.
type Store interface {
	// ActiveStrategies returns the strategies of the project whose status is active.
	ActiveStrategies(ctx context.Context, projectID string) ([]common.StrategyBody, error)
	// SaveSelections replaces the qa_strategy_selections rows of a run.
	SaveSelections(ctx context.Context, projectID, runID string, selections []common.StrategySelection) error
}

// Gap is a case no skill fits. The learner turns it into a strategy proposal of kind gap.
type Gap struct {
	ProjectID    string
	CaseID       string
	ACIDs        []string
	Kind         common.TestKind
	Reasons      []string
	Alternatives []common.StrategyAlternative
}

// Learner receives selection gaps (learn.ProposeGap, W-026).
type Learner interface {
	// ProposeGap records a strategy proposal of kind gap.
	ProposeGap(ctx context.Context, gap Gap) error
}

// RiskSink attaches a RISK note to an acceptance criterion.
type RiskSink interface {
	// NoteRisk adds note to the criterion acID of the project's current run.
	NoteRisk(ctx context.Context, projectID, acID, note string) error
}

// Deps are the collaborators of an Engine. Every field except Bundle is required.
type Deps struct {
	Skills    ports.Skills
	Config    ports.ConfigReader
	Memory    ports.Memory
	Secrets   ports.SecretResolver
	Approvals ports.Approvals
	// Bundle is used by Plan only.
	Bundle  ports.BundleWriter
	Store   Store
	Source  Source
	History History
	Learner Learner
	Risks   RiskSink
}

// Options tune an Engine.
type Options struct {
	// AllowCostly lets a skill above the cost ceiling run without an approval
	// (the --allow-costly flag).
	AllowCostly bool
	// DefaultCostCeiling applies when neither the project nor a strategy sets
	// one. Empty means medium.
	DefaultCostCeiling common.CostClass
	// RunID and Actor label approval requests.
	RunID string
	Actor string
}

// Engine is the strategy selection engine. It implements ports.Selector.
type Engine struct {
	deps Deps
	opts Options
}

var _ ports.Selector = (*Engine)(nil)

// New builds an Engine and reports every missing required collaborator.
func New(deps Deps, opts Options) (*Engine, error) {
	var missing []string
	for _, c := range []struct {
		name string
		nil  bool
	}{
		{"Skills", deps.Skills == nil},
		{"Config", deps.Config == nil},
		{"Memory", deps.Memory == nil},
		{"Secrets", deps.Secrets == nil},
		{"Approvals", deps.Approvals == nil},
		{"Store", deps.Store == nil},
		{"Source", deps.Source == nil},
		{"History", deps.History == nil},
		{"Learner", deps.Learner == nil},
		{"Risks", deps.Risks == nil},
	} {
		if c.nil {
			missing = append(missing, c.name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: strategies.Deps missing %v", ports.ErrInvalid, missing)
	}
	if opts.DefaultCostCeiling == "" {
		opts.DefaultCostCeiling = common.CostClassMedium
	}
	return &Engine{deps: deps, opts: opts}, nil
}
