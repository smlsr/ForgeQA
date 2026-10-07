package applicability

import (
	"context"
	"errors"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Planner confirms a kind a rule could not decide (the qa-planner model, or a
// scripted answer in tests).
type Planner interface {
	// Confirm answers whether the quoted phrase really asks for the kind.
	Confirm(ctx context.Context, q Question) (Verdict, error)
}

// PlannerFunc adapts a function to Planner.
type PlannerFunc func(ctx context.Context, q Question) (Verdict, error)

// Confirm implements Planner.
func (f PlannerFunc) Confirm(ctx context.Context, q Question) (Verdict, error) { return f(ctx, q) }

// Extras are the inputs ports.Applicability.Decide has no argument for.
type Extras struct {
	Areas     common.AreaTags
	Repo      RepoFacts
	Policy    Policy
	Overrides []Override
}

// ContextFunc supplies Extras for a run: area tags from S03, repository facts
// from the code index, the project policy and the recorded human overrides.
type ContextFunc func(ctx context.Context, run common.Run, ticket common.Ticket) (Extras, error)

// Option configures an Engine.
type Option func(*Engine)

// WithPlanner sets the planner that settles maybe answers. Without one a maybe
// stays not applicable.
func WithPlanner(p Planner) Option { return func(e *Engine) { e.planner = p } }

// WithContext sets the source of Extras for Decide.
func WithContext(f ContextFunc) Option { return func(e *Engine) { e.extras = f } }

// Engine decides applicability. It holds no per-run state and is safe for
// concurrent use when its planner and context function are.
type Engine struct {
	planner Planner
	extras  ContextFunc
}

var _ ports.Applicability = (*Engine)(nil)

// New returns an Engine.
func New(opts ...Option) *Engine {
	e := &Engine{}
	for _, o := range opts {
		o(e)
	}
	return e
}

// ErrInvalidOverride means an override names an unknown kind or has no actor.
var ErrInvalidOverride = errors.New("applicability: invalid override")

// Decide implements ports.Applicability. It returns one decision per kind.
func (e *Engine) Decide(ctx context.Context, run common.Run, impact common.ImpactSet, ticket common.Ticket, cfg common.ProjectConfig) ([]common.ApplicabilityDecision, error) {
	in := Input{Run: run, Impact: impact, Ticket: ticket, Config: cfg}
	if e.extras != nil {
		x, err := e.extras(ctx, run, ticket)
		if err != nil {
			return nil, fmt.Errorf("applicability: context for run %s: %w", run.ID, err)
		}
		in.Areas, in.Repo, in.Policy, in.Overrides = x.Areas, x.Repo, x.Policy, x.Overrides
	}
	ds, err := e.Evaluate(ctx, in)
	if err != nil {
		return nil, err
	}
	out := make([]common.ApplicabilityDecision, len(ds))
	for i, d := range ds {
		out[i] = d.Common()
	}
	return out, nil
}

// Evaluate returns one Decision per test kind in declaration order, each with a
// reason, applying the precedence in the package documentation.
func (e *Engine) Evaluate(ctx context.Context, in Input) ([]Decision, error) {
	overrides, err := lastOverrides(in.Overrides)
	if err != nil {
		return nil, err
	}
	c := &evalCtx{
		in:       in,
		acs:      ticketACs(in.Ticket),
		allText:  ticketText(in.Ticket),
		nfrTexts: nfrSnippets(in.Ticket),
		settled:  make(map[common.TestKind]bool, len(rules)),
	}
	out := make([]Decision, 0, len(rules))
	for _, r := range rules {
		d, err := e.decide(ctx, c, r)
		if err != nil {
			return nil, err
		}
		c.settled[r.kind] = d.Applicable
		if o, ok := overrides[r.kind]; ok {
			d = overridden(d, o)
		}
		out = append(out, d)
	}
	return out, nil
}

// decide applies the project default, then the rule, then the model tie-break.
func (e *Engine) decide(ctx context.Context, c *evalCtx, r rule) (Decision, error) {
	d := Decision{Kind: r.kind, Overridable: true}
	switch mode := c.in.Policy.Mode(r.kind); mode {
	case ModeNever:
		d.Source, d.Reason = SourceProjectDefault, "project default: never"
		return d, nil
	case ModeAlways:
		d.Applicable, d.Source, d.Reason = true, SourceProjectDefault, "project default: always"
		return d, nil
	}
	o := r.run(c)
	d.Source, d.Reason = SourceRule, o.reason
	switch o.answer {
	case answerYes:
		d.Applicable = true
	case answerMaybe:
		return e.tieBreak(ctx, c, d, o)
	}
	return d, nil
}

func (e *Engine) tieBreak(ctx context.Context, c *evalCtx, d Decision, o outcome) (Decision, error) {
	if e.planner == nil {
		d.Reason = fmt.Sprintf("%s; the ticket says %q but no planner confirmed it", o.reason, o.quote)
		return d, nil
	}
	v, err := e.planner.Confirm(ctx, Question{Kind: d.Kind, Quote: o.quote, Summary: c.in.Ticket.Summary, RunID: c.in.Run.ID})
	if cerr := ctx.Err(); cerr != nil {
		return Decision{}, cerr
	}
	if err != nil {
		d.Reason = fmt.Sprintf("%s; the ticket says %q but the planner was unavailable", o.reason, o.quote)
		return d, nil
	}
	d.Source, d.Applicable = SourceModel, v.Applicable
	switch {
	case v.Applicable && v.Reason != "":
		d.Reason = fmt.Sprintf("the ticket asks for it (%q); planner confirmed: %s", o.quote, v.Reason)
	case v.Applicable:
		d.Reason = fmt.Sprintf("the ticket asks for it (%q); planner confirmed", o.quote)
	case v.Reason != "":
		d.Reason = fmt.Sprintf("%s; the ticket says %q but the planner did not confirm: %s", o.reason, o.quote, v.Reason)
	default:
		d.Reason = fmt.Sprintf("%s; the ticket says %q but the planner did not confirm", o.reason, o.quote)
	}
	return d, nil
}

// lastOverrides keeps the last override per kind and rejects a malformed one.
func lastOverrides(list []Override) (map[common.TestKind]Override, error) {
	out := make(map[common.TestKind]Override, len(list))
	for _, o := range list {
		if !o.Kind.Valid() {
			return nil, fmt.Errorf("%w: unknown kind %q", ErrInvalidOverride, o.Kind)
		}
		if o.Actor == "" {
			return nil, fmt.Errorf("%w: %s has no actor", ErrInvalidOverride, o.Kind)
		}
		out[o.Kind] = o
	}
	return out, nil
}

func overridden(prev Decision, o Override) Decision {
	verb := "disabled"
	if o.Applicable {
		verb = "enabled"
	}
	return Decision{
		Kind:        prev.Kind,
		Applicable:  o.Applicable,
		Reason:      fmt.Sprintf("%s by %s (was: %s)", verb, o.Actor, prev.Reason),
		Source:      SourceHuman,
		Overridable: true,
		Actor:       o.Actor,
	}
}

func nfrSnippets(t common.Ticket) []snippet {
	out := make([]snippet, 0, len(t.NFRs))
	for _, n := range t.NFRs {
		out = append(out, snippet{label: n.ID, text: n.Text})
	}
	return out
}
