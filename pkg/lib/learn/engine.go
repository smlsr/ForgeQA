package learn

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/strategies"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	qalog "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// ErrNotConfigured is returned when an operation needs a collaborator the
// engine was built without.
var ErrNotConfigured = errors.New("learn: collaborator not configured")

// Thresholds the ticket fixes; Options can override them.
const (
	DefaultSimilarityMin       = 0.85
	DefaultMinVerifierRuns     = 3
	DefaultMinPatternRuns      = 5
	DefaultMinFailureRuns      = 5
	DefaultPromoteAfterGreen   = 5
	DefaultDemoteOnFlakeRate   = 0.25
	DefaultMinRunsBeforeDemote = 3
	// EmbedModel and PlannerModel are logical model names of pkg/lib/models.
	EmbedModel   = "qa-embed"
	PlannerModel = "qa-planner"

	maxExcerpt = 200
)

// Deps are the collaborators of an Engine. Store and Source are required.
// The rest are used by the operations that need them and report
// ErrNotConfigured otherwise.
type Deps struct {
	Store  Store
	Source Source
	// Models embeds manifests and drafts text (qa-embed, qa-planner).
	Models ports.Models
	// Memory records decisions in the strategies section and applies memory drafts.
	Memory ports.Memory
	// Skills tells whether a project has a skill enabled.
	Skills ports.Skills
	// Config supplies learning.promoteAfterGreenRuns and learning.demoteOnFlakeRate.
	Config ports.ConfigReader
	// Objects holds the zipped skill folders of repeated_verifier drafts.
	Objects ports.ObjectStore
	// Registry installs, enables and promotes skills.
	Registry SkillRegistry
	// Strategies applies strategy bodies as config revisions.
	Strategies StrategyWriter
	// Scm and Repo open the pull request of a template patch.
	Scm  ports.Scm
	Repo RepoWriter
	// Bus receives com.forgeqa.strategy.proposed; nil publishes nothing.
	Bus bus.Publisher
	// Notifier receives strategy.proposed; nil sends nothing.
	Notifier ports.Notifier
}

// Options tune an Engine; a zero field takes its default.
type Options struct {
	Clock  clock.Clock
	NewID  func() string
	Logger *zerolog.Logger
	// BaseRef is the branch a template patch pull request targets; default main.
	BaseRef string

	SimilarityMin       float64
	MinVerifierRuns     int
	MinPatternRuns      int
	MinFailureRuns      int
	MinRunsBeforeDemote int
	// PromoteAfterGreen and DemoteOnFlakeRate apply when neither the skill nor the project sets them.
	PromoteAfterGreen int
	DemoteOnFlakeRate float64
}

// Engine is the learning engine. It is safe for concurrent use; proposals of
// one project are created one at a time so dedupe holds within a process.
type Engine struct {
	deps Deps
	opts Options
	log  zerolog.Logger

	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

var _ strategies.Learner = (*Engine)(nil)

// New builds an Engine and reports every missing required collaborator.
func New(deps Deps, opts Options) (*Engine, error) {
	var missing []string
	if deps.Store == nil {
		missing = append(missing, "Store")
	}
	if deps.Source == nil {
		missing = append(missing, "Source")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: learn.Deps missing %v", ports.ErrInvalid, missing)
	}
	if opts.Clock == nil {
		opts.Clock = clock.Real{}
	}
	if opts.NewID == nil {
		opts.NewID = ids.New
	}
	if opts.BaseRef == "" {
		opts.BaseRef = "main"
	}
	if opts.SimilarityMin <= 0 {
		opts.SimilarityMin = DefaultSimilarityMin
	}
	if opts.MinVerifierRuns <= 0 {
		opts.MinVerifierRuns = DefaultMinVerifierRuns
	}
	if opts.MinPatternRuns <= 0 {
		opts.MinPatternRuns = DefaultMinPatternRuns
	}
	if opts.MinFailureRuns <= 0 {
		opts.MinFailureRuns = DefaultMinFailureRuns
	}
	if opts.MinRunsBeforeDemote <= 0 {
		opts.MinRunsBeforeDemote = DefaultMinRunsBeforeDemote
	}
	if opts.PromoteAfterGreen <= 0 {
		opts.PromoteAfterGreen = DefaultPromoteAfterGreen
	}
	if opts.DemoteOnFlakeRate <= 0 {
		opts.DemoteOnFlakeRate = DefaultDemoteOnFlakeRate
	}
	e := &Engine{deps: deps, opts: opts, locks: map[string]*sync.Mutex{}}
	if opts.Logger != nil {
		e.log = *opts.Logger
	} else {
		e.log = qalog.New("qa-worker", "learn")
	}
	return e, nil
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ports.ErrInvalid, fmt.Sprintf(format, args...))
}

func notConfigured(name string) error {
	return fmt.Errorf("%w: %s", ErrNotConfigured, name)
}

func (e *Engine) projectLock(projectID string) *sync.Mutex {
	e.mu.Lock()
	defer e.mu.Unlock()
	l, ok := e.locks[projectID]
	if !ok {
		l = &sync.Mutex{}
		e.locks[projectID] = l
	}
	return l
}

// submit is the one way a detector creates a proposal. Under the project lock
// it looks for a proposal with the same kind and signature: an open one gains
// the new evidence, an approved one or a rejected one that already cited every
// run blocks the repeat, otherwise build drafts the change and a new proposal
// is saved, published and notified.
func (e *Engine) submit(ctx context.Context, projectID string, kind Kind, signature string, ev []Evidence, build func() (Draft, error)) (Report, error) {
	l := e.projectLock(projectID)
	l.Lock()
	defer l.Unlock()

	ev = cleanEvidence(ev)
	existing, err := e.deps.Store.List(ctx, projectID)
	if err != nil {
		return Report{}, fmt.Errorf("learn: list proposals of %s: %w", projectID, err)
	}
	var open *Proposal
	cited := map[string]bool{}
	blocked := false
	for i := range existing {
		p := existing[i]
		if p.Kind != kind || p.Draft.Signature != signature {
			continue
		}
		switch {
		case p.Status.Open():
			if open == nil {
				open = &existing[i]
			}
		case p.Status == StatusApproved:
			blocked = true
		case p.Status == StatusRejected:
			for _, x := range p.Evidence {
				cited[evidenceKey(x)] = true
			}
		}
	}
	if open != nil {
		merged, changed := mergeEvidence(open.Evidence, ev)
		if !changed {
			return Report{}, nil
		}
		open.Evidence = merged
		if err := e.deps.Store.Save(ctx, *open); err != nil {
			return Report{}, fmt.Errorf("learn: save proposal %s: %w", open.ID, err)
		}
		return Report{Extended: []string{open.ID}}, nil
	}
	if blocked {
		return Report{}, nil
	}
	if len(cited) > 0 && allCited(ev, cited) {
		return Report{}, nil
	}

	draft, err := build()
	if err != nil {
		return Report{}, err
	}
	draft.Signature = signature
	p := Proposal{
		ID: e.opts.NewID(), ProjectID: projectID, Kind: kind, Evidence: ev, Draft: draft,
		Status: StatusProposed, CreatedAt: e.opts.Clock.Now().UTC(),
	}
	if err := e.deps.Store.Save(ctx, p); err != nil {
		return Report{}, fmt.Errorf("learn: save proposal: %w", err)
	}
	e.announce(ctx, p)
	return Report{Created: []Proposal{p.clone()}}, nil
}

// announce tells the bus and the notifier. The proposal is already saved, so a
// failure here is logged and does not undo it.
func (e *Engine) announce(ctx context.Context, p Proposal) {
	if e.deps.Bus != nil {
		err := e.deps.Bus.Publish(ctx, bus.Event{Type: bus.TypeStrategyProposed, Data: map[string]any{
			"proposalId": p.ID, "projectId": p.ProjectID, "kind": string(p.Kind),
		}})
		if err != nil {
			e.log.Error().Err(err).Str("project_id", p.ProjectID).Str("proposal_id", p.ID).Msg("strategy.proposed not published")
		}
	}
	if e.deps.Notifier != nil {
		err := e.deps.Notifier.Send(ctx, p.ProjectID, "strategy.proposed", map[string]any{"proposalId": p.ID, "kind": string(p.Kind)})
		if err != nil {
			e.log.Error().Err(err).Str("project_id", p.ProjectID).Str("proposal_id", p.ID).Msg("strategy.proposed not notified")
		}
	}
}

func evidenceKey(x Evidence) string {
	if x.RunID != "" {
		return x.RunID + "/" + x.CaseID
	}
	return "case/" + x.CaseID + "/" + x.Excerpt
}

func allCited(ev []Evidence, cited map[string]bool) bool {
	for _, x := range ev {
		if !cited[evidenceKey(x)] {
			return false
		}
	}
	return len(ev) > 0
}

// cleanEvidence shortens and redacts every excerpt and orders the list.
func cleanEvidence(in []Evidence) []Evidence {
	out := make([]Evidence, 0, len(in))
	for _, x := range in {
		x.Excerpt = excerpt(x.Excerpt)
		out = append(out, x)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].RunID != out[j].RunID {
			return out[i].RunID < out[j].RunID
		}
		return out[i].CaseID < out[j].CaseID
	})
	return out
}

func excerpt(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = redact.String(s)
	if r := []rune(s); len(r) > maxExcerpt {
		s = string(r[:maxExcerpt-1]) + "…"
	}
	return s
}

// mergeEvidence adds the evidence of add that have is missing. An entry
// without a run id (a gap seen at selection time) adopts the run id of the
// same case seen later instead of being listed twice.
func mergeEvidence(have, add []Evidence) ([]Evidence, bool) {
	out := append([]Evidence(nil), have...)
	changed := false
	for _, a := range add {
		dup := false
		for i, h := range out {
			switch {
			case h.RunID == a.RunID && h.CaseID == a.CaseID:
				dup = true
			case h.RunID == "" && a.RunID != "" && h.CaseID == a.CaseID && h.CaseID != "":
				out[i].RunID = a.RunID
				changed, dup = true, true
			}
			if dup {
				break
			}
		}
		if !dup && len(out) < maxEvidence {
			out = append(out, a)
			changed = true
		}
	}
	return cleanEvidence(out), changed
}

// threshold reads the learning thresholds for a skill: the skill's own block,
// then the project's, then the engine defaults.
func (e *Engine) thresholds(ctx context.Context, projectID string, m common.SkillManifest) (int, float64) {
	green, rate := e.opts.PromoteAfterGreen, e.opts.DemoteOnFlakeRate
	if e.deps.Config != nil {
		cfg, _, err := e.deps.Config.Effective(ctx, projectID)
		switch {
		case err == nil && cfg.Learning != nil:
			if cfg.Learning.PromoteAfterGreenRuns > 0 {
				green = cfg.Learning.PromoteAfterGreenRuns
			}
			if cfg.Learning.DemoteOnFlakeRate > 0 {
				rate = cfg.Learning.DemoteOnFlakeRate
			}
		case err != nil && !errors.Is(err, ports.ErrNotFound):
			e.log.Warn().Err(err).Str("project_id", projectID).Msg("learning thresholds unreadable, using defaults")
		}
	}
	if m.Learning != nil {
		if m.Learning.PromoteAfterGreenRuns > 0 {
			green = m.Learning.PromoteAfterGreenRuns
		}
		if m.Learning.DemoteOnFlakeRate > 0 {
			rate = m.Learning.DemoteOnFlakeRate
		}
	}
	return green, rate
}

// recordDecision writes a decision into the project's MEMORY strategies
// section. A human decision is confirmed at once; an automatic one stays
// proposed until a person confirms it. It never fails the caller: the decision
// is already applied.
func (e *Engine) recordDecision(ctx context.Context, projectID, body string, src common.MemorySource, confirmBy string) {
	if e.deps.Memory == nil {
		return
	}
	entry, err := e.deps.Memory.Propose(ctx, common.MemoryEntry{
		ProjectID: projectID, Section: common.MemorySectionStrategies, Body: body, Source: &src,
	})
	if err == nil && confirmBy != "" {
		_, err = e.deps.Memory.Confirm(ctx, entry.ID, confirmBy)
	}
	if err != nil {
		e.log.Error().Err(err).Str("project_id", projectID).Msg("decision not recorded in MEMORY strategies")
	}
}
