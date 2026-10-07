package learn

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Logical models the learner calls.
const (
	PlannerModel = "qa-planner"
	EmbedModel   = "qa-embed"
)

// EventStrategyProposed is the notifier event of a new proposal.
const EventStrategyProposed = "strategy.proposed"

// Config holds the detector thresholds. The zero value of a field means its
// default.
type Config struct {
	// VerifierMinRuns is how many runs must use near-identical custom verifiers (3).
	VerifierMinRuns int
	// VerifierSimilarity is the least cosine similarity of two manifests (0.85).
	VerifierSimilarity float64
	// PatternMinRuns is how many runs must author a similar template (5).
	PatternMinRuns int
	// PatternSimilarity is the least line-set overlap of two templates (0.8).
	PatternSimilarity float64
	// FailureMinRuns is how many runs must show the same failure signature (5).
	FailureMinRuns int
	// PromoteAfterGreenRuns and DemoteOnFlakeRate apply when neither the project
	// configuration nor the skill sets learning.* (5 and 0.25).
	PromoteAfterGreenRuns int
	DemoteOnFlakeRate     float64
	// DemoteMinRuns is how many runs a skill needs before its flake rate counts (3).
	DemoteMinRuns int
}

func (c Config) withDefaults() Config {
	def := func(v *int, d int) {
		if *v <= 0 {
			*v = d
		}
	}
	defF := func(v *float64, d float64) {
		if *v <= 0 {
			*v = d
		}
	}
	def(&c.VerifierMinRuns, 3)
	defF(&c.VerifierSimilarity, 0.85)
	def(&c.PatternMinRuns, 5)
	defF(&c.PatternSimilarity, 0.8)
	def(&c.FailureMinRuns, 5)
	def(&c.PromoteAfterGreenRuns, 5)
	defF(&c.DemoteOnFlakeRate, 0.25)
	def(&c.DemoteMinRuns, 3)
	return c
}

// Deps are what an Engine needs. Store is required. Every other field is
// needed only by the operation that uses it; that operation returns
// ports.ErrInvalidState naming the missing dependency when it is nil.
type Deps struct {
	Store Store

	Models   ports.Models
	Memory   ports.Memory
	Skills   ports.Skills
	Config   ports.ConfigReader
	Objects  ports.ObjectStore
	Notifier ports.Notifier
	Bus      bus.Publisher

	Catalog    Catalog
	Registry   Registry
	Strategies Strategies
	Patcher    TemplatePatcher

	// Fixture names the fixture a run tested, for the selftest of a drafted skill.
	Fixture func(ctx context.Context, projectID, runID string) string
	// Folder reads the text files of a verifier folder (path relative to the
	// folder) for the VerifierUsed adapter. Nil means no files.
	Folder func(ctx context.Context, projectID, runID, dir string) (map[string]string, error)

	Settings Config
	Clock    clock.Clock
	NewID    func() string
}

// Engine is the learner.
type Engine struct {
	d   Deps
	cfg Config
}

// New returns an Engine. It returns ports.ErrInvalid when Store is nil.
func New(d Deps) (*Engine, error) {
	if d.Store == nil {
		return nil, fmt.Errorf("%w: learn: a Store is required", ports.ErrInvalid)
	}
	if d.Clock == nil {
		d.Clock = clock.Real{}
	}
	return &Engine{d: d, cfg: d.Settings.withDefaults()}, nil
}

func (e *Engine) newID() string {
	if e.d.NewID != nil {
		return e.d.NewID()
	}
	return ids.New()
}

func missing(what string) error {
	return fmt.Errorf("%w: learn: %s is not configured", ports.ErrInvalidState, what)
}

// RunFinished is what stage S11 hands the learner when a run ends.
type RunFinished struct {
	Run        common.Run
	Cases      []common.TestCase
	Selections []common.StrategySelection
	// Facts are the selection facts of the run (impact signals).
	Facts     common.SelectionFacts
	Failures  []Failure
	Authored  []AuthoredTemplate
	SkillRuns []SkillRun
}

// Failure is one failed test after S10 classified it.
type Failure struct {
	CaseID         string
	SkillKey       string
	Classification common.Classification
	Message        string
}

// AuthoredTemplate is a template an authoring step wrote for a skill.
type AuthoredTemplate struct {
	CaseID   string
	SkillKey string
	Path     string
	Template string
}

// SkillRun is how one skill did in the run: Green when its suite passed, Flaky
// when it passed only on retry or failed in a way S10 classified flaky.
type SkillRun struct {
	SkillKey string
	Green    bool
	Flaky    bool
}

// OnRunFinished is the S11 hook. It records the run's observations, proposes
// for every selection gap and re-evaluates the project's experimental skills.
// It returns the proposals it created. A failure of one step does not stop the
// others; the errors are joined.
func (e *Engine) OnRunFinished(ctx context.Context, rf RunFinished) ([]Proposal, error) {
	run := rf.Run
	if run.ID == "" || run.ProjectID == "" {
		return nil, fmt.Errorf("%w: learn: run id and project id are required", ports.ErrInvalid)
	}
	var errs []error
	if err := e.record(ctx, rf); err != nil {
		errs = append(errs, err)
	}
	created, err := e.detectGaps(ctx, rf)
	if err != nil {
		errs = append(errs, err)
	}
	if e.d.Registry != nil {
		if _, err := e.Promote(ctx, run.ProjectID); err != nil {
			errs = append(errs, err)
		}
	}
	return created, errors.Join(errs...)
}

func (e *Engine) record(ctx context.Context, rf RunFinished) error {
	run, st := rf.Run, e.d.Store
	var errs []error
	for _, f := range rf.Failures {
		if f.Classification == "" || strings.TrimSpace(f.Message) == "" {
			continue
		}
		errs = append(errs, st.AddFailure(ctx, FailureObs{
			ProjectID: run.ProjectID, RunID: run.ID, CaseID: f.CaseID, SkillKey: f.SkillKey,
			Classification: f.Classification, Signature: Signature(f.Message), Excerpt: excerpt(f.Message),
		}))
	}
	for _, a := range rf.Authored {
		if a.SkillKey == "" || strings.TrimSpace(a.Template) == "" {
			continue
		}
		errs = append(errs, st.AddAuthored(ctx, Authored{
			ProjectID: run.ProjectID, RunID: run.ID, CaseID: a.CaseID, SkillKey: a.SkillKey, Path: a.Path, Template: a.Template,
		}))
	}
	for _, s := range rf.SkillRuns {
		if s.SkillKey == "" {
			continue
		}
		errs = append(errs, st.RecordSkillRun(ctx, run.ProjectID, run.ID, s.SkillKey, s.Green && !s.Flaky, s.Flaky))
	}
	return errors.Join(errs...)
}

// create stores a new proposal, announces it and notifies. When an open
// proposal of the same kind already covers the signature or shares evidence,
// the new evidence is added to it instead and nil is returned.
func (e *Engine) create(ctx context.Context, projectID string, kind Kind, ev []Evidence, d Draft) (*Proposal, error) {
	merged, err := e.mergeOpen(ctx, projectID, kind, d.Signature, ev)
	if err != nil || merged {
		return nil, err
	}
	p := Proposal{
		ID: e.newID(), ProjectID: projectID, Kind: kind, Evidence: ev, Draft: d,
		Status: StatusProposed, CreatedAt: e.d.Clock.Now().UTC(),
	}
	if err := e.d.Store.Create(ctx, p); err != nil {
		return nil, fmt.Errorf("learn: store proposal: %w", err)
	}
	if err := e.announce(ctx, p); err != nil {
		return &p, err
	}
	return &p, nil
}

// findOpen returns the open proposal of kind that has the signature or shares
// an evidence key with ev.
func (e *Engine) findOpen(ctx context.Context, projectID string, kind Kind, signature string, ev []Evidence) (Proposal, bool, error) {
	open, err := e.d.Store.List(ctx, projectID, StatusProposed, StatusInReview, StatusChangesRequested)
	if err != nil {
		return Proposal{}, false, fmt.Errorf("learn: list proposals: %w", err)
	}
	keys := map[string]bool{}
	for _, x := range ev {
		if x.RunID != "" {
			keys[x.key()] = true
		}
	}
	for _, p := range open {
		if p.Kind != kind {
			continue
		}
		if signature != "" && p.Draft.Signature == signature {
			return p, true, nil
		}
		for _, x := range p.Evidence {
			if x.RunID != "" && keys[x.key()] {
				return p, true, nil
			}
		}
	}
	return Proposal{}, false, nil
}

func (e *Engine) mergeOpen(ctx context.Context, projectID string, kind Kind, signature string, ev []Evidence) (bool, error) {
	p, ok, err := e.findOpen(ctx, projectID, kind, signature, ev)
	if err != nil || !ok {
		return false, err
	}
	have := map[string]bool{}
	for _, x := range p.Evidence {
		have[x.key()+x.Excerpt] = true
	}
	grew := false
	for _, x := range ev {
		if !have[x.key()+x.Excerpt] {
			p.Evidence = append(p.Evidence, x)
			grew = true
		}
	}
	if grew {
		if err := e.d.Store.Save(ctx, p); err != nil {
			return true, fmt.Errorf("learn: store proposal: %w", err)
		}
	}
	return true, nil
}

func (e *Engine) announce(ctx context.Context, p Proposal) error {
	var errs []error
	if e.d.Bus != nil {
		errs = append(errs, e.d.Bus.Publish(ctx, bus.Event{Type: bus.TypeStrategyProposed, Subject: p.ProjectID, Data: map[string]any{
			"proposalId": p.ID, "projectId": p.ProjectID, "kind": string(p.Kind),
		}}))
	}
	if e.d.Notifier != nil {
		errs = append(errs, e.d.Notifier.Send(ctx, p.ProjectID, EventStrategyProposed, map[string]any{
			"proposalId": p.ID, "kind": string(p.Kind),
		}))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("learn: announce proposal %s: %w", p.ID, err)
	}
	return nil
}

// recordDecision writes a decision into MEMORY section strategies and confirms
// it, so it is injected into later prompts with its provenance.
func (e *Engine) recordDecision(ctx context.Context, projectID, runID, actor, body string) error {
	if e.d.Memory == nil {
		return missing("Memory")
	}
	entry, err := e.d.Memory.Propose(ctx, common.MemoryEntry{
		ProjectID: projectID, Section: common.MemorySectionStrategies, Body: body, Confidence: 1,
		Source: &common.MemorySource{Kind: common.MemorySourceKindRunLearning, RunID: runID, Actor: actor},
	})
	if err != nil {
		return fmt.Errorf("learn: record decision: %w", err)
	}
	if _, err := e.d.Memory.Confirm(ctx, entry.ID, actor); err != nil {
		return fmt.Errorf("learn: confirm decision: %w", err)
	}
	return nil
}

func sortedKinds(in []common.TestKind) []common.TestKind {
	out := slices.Clone(in)
	slices.Sort(out)
	return slices.Compact(out)
}
