package policy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/open-policy-agent/opa/v1/rego"
	"github.com/open-policy-agent/opa/v1/storage/inmem"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/fsx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/policies"
)

// ReasonPolicyError is the reason of every denial caused by a failure of the
// engine itself rather than by a rule.
const ReasonPolicyError = "policy_error"

// decisionQuery is the rule qa.rego exposes.
const decisionQuery = "data.forge.qa.decision"

// Engine evaluates policy inputs with a prepared OPA query. It is safe for
// concurrent use. Build it with New; derive per-project engines with
// WithOverlay.
type Engine struct {
	query    *rego.PreparedEvalQuery
	overlay  Overlay
	root     string
	initErr  error
	rootInit error
}

var _ ports.Policy = (*Engine)(nil)

type config struct {
	module  string
	data    []byte
	overlay Overlay
	root    string
}

// Option customises New.
type Option func(*config)

// WithRego replaces the embedded policies/qa.rego. Tests use it; production
// code runs the embedded file.
func WithRego(src string) Option { return func(c *config) { c.module = src } }

// WithData replaces the embedded policies/data.json.
func WithData(jsonData []byte) Option { return func(c *config) { c.data = jsonData } }

// WithOverlay sets the project overlay.
func WithOverlay(o Overlay) Option { return func(c *config) { c.overlay = o } }

// WithRoot sets the workspace root. Absolute paths under it are made relative
// before matching; absolute paths elsewhere never match a write scope.
func WithRoot(dir string) Option { return func(c *config) { c.root = dir } }

// New compiles the policy. It never returns nil and never panics: when the
// rego or data does not load, the returned engine denies every evaluation with
// reason policy_error, and Ready reports why.
func New(opts ...Option) *Engine {
	c := config{module: policies.Rego, data: policies.Data}
	for _, o := range opts {
		o(&c)
	}
	e := &Engine{overlay: c.overlay}
	if c.root != "" {
		real, err := fsx.RealPath(c.root)
		if err != nil {
			e.initErr = fmt.Errorf("policy: workspace root: %w", err)
			return e
		}
		e.root = real
	}
	e.initErr = e.prepare(c)
	return e
}

func (e *Engine) prepare(c config) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("policy: prepare panicked: %v", r)
		}
	}()
	var data map[string]any
	if err := json.Unmarshal(c.data, &data); err != nil {
		return fmt.Errorf("policy: parse data.json: %w", err)
	}
	pq, err := rego.New(
		rego.Query(decisionQuery),
		rego.Module("qa.rego", c.module),
		rego.Store(inmem.NewFromObjectWithOpts(data, inmem.OptReturnASTValuesOnRead(true))),
	).PrepareForEval(context.Background())
	if err != nil {
		return fmt.Errorf("policy: compile qa.rego: %w", err)
	}
	e.query = &pq
	return nil
}

// Ready returns nil when the policy compiled, otherwise the reason every
// evaluation is denied.
func (e *Engine) Ready() error {
	if e == nil {
		return errors.New("policy: nil engine")
	}
	return e.initErr
}

// WithOverlay returns an engine that shares the prepared policy but uses
// overlay. The receiver is unchanged.
func (e *Engine) WithOverlay(o Overlay) *Engine {
	if e == nil {
		return nil
	}
	cp := *e
	cp.overlay = o
	return &cp
}

type harnessKey struct{}

// WithHarnessCommit marks ctx as the harness commit step, the only caller
// allowed to run git push. Sandbox adapters never set it.
func WithHarnessCommit(ctx context.Context) context.Context {
	return context.WithValue(ctx, harnessKey{}, true)
}

func isHarnessCommit(ctx context.Context) bool {
	v, _ := ctx.Value(harnessKey{}).(bool)
	return v
}

// Evaluate implements ports.Policy. A failure of the engine returns a denial
// with reason policy_error together with the error, and logs the error.
func (e *Engine) Evaluate(ctx context.Context, in common.PolicyInput) (dec common.PolicyDecision, err error) {
	defer func() {
		if r := recover(); r != nil {
			dec, err = e.failClosed(ctx, in, fmt.Errorf("policy: evaluation panicked: %v", r))
		}
	}()
	if e == nil {
		return e.failClosed(ctx, in, errors.New("policy: nil engine"))
	}
	if e.initErr != nil {
		return e.failClosed(ctx, in, e.initErr)
	}
	if err := ctx.Err(); err != nil {
		return e.failClosed(ctx, in, fmt.Errorf("policy: context done before evaluation: %w", err))
	}
	rs, err := e.query.Eval(ctx, rego.EvalInput(e.input(ctx, in)))
	if err != nil {
		return e.failClosed(ctx, in, fmt.Errorf("policy: evaluate: %w", err))
	}
	dec, err = decode(rs)
	if err != nil {
		return e.failClosed(ctx, in, err)
	}
	return dec, nil
}

func (e *Engine) failClosed(ctx context.Context, in common.PolicyInput, err error) (common.PolicyDecision, error) {
	l := log.FromCtx(ctx)
	l.Error().Err(err).Str("kind", in.Kind).Str("policy_reason", ReasonPolicyError).Msg("policy evaluation failed; denying")
	return common.PolicyDecision{Allow: false, Reasons: []string{ReasonPolicyError}}, err
}

func decode(rs rego.ResultSet) (common.PolicyDecision, error) {
	if len(rs) != 1 || len(rs[0].Expressions) != 1 {
		return common.PolicyDecision{}, errors.New("policy: decision is undefined")
	}
	doc, ok := rs[0].Expressions[0].Value.(map[string]any)
	if !ok {
		return common.PolicyDecision{}, fmt.Errorf("policy: decision has type %T, want object", rs[0].Expressions[0].Value)
	}
	allow, ok := doc["allow"].(bool)
	if !ok {
		return common.PolicyDecision{}, errors.New("policy: decision.allow is not a boolean")
	}
	raw, ok := doc["reasons"].([]any)
	if !ok {
		return common.PolicyDecision{}, errors.New("policy: decision.reasons is not a list")
	}
	reasons := make([]string, 0, len(raw))
	for _, r := range raw {
		s, ok := r.(string)
		if !ok {
			return common.PolicyDecision{}, errors.New("policy: decision.reasons holds a non-string")
		}
		reasons = append(reasons, s)
	}
	if allow && len(reasons) == 0 {
		return common.PolicyDecision{}, errors.New("policy: allowed without a reason")
	}
	return common.PolicyDecision{Allow: allow, Reasons: reasons}, nil
}

// input shapes a PolicyInput into the document qa.rego reads.
func (e *Engine) input(ctx context.Context, in common.PolicyInput) map[string]any {
	doc := map[string]any{
		"kind":  in.Kind,
		"scope": e.overlay.scope(in.Run.SkillKeys, isHarnessCommit(ctx)),
		"run": map[string]any{
			"projectId": in.Run.ProjectID,
			"ticketRef": in.Run.TicketRef,
			"stage":     string(in.Run.Stage),
		},
	}
	if p := e.relative(in.Path); p != "" {
		doc["path"] = p
	}
	if p := e.relative(in.RealPath); p != "" {
		doc["realpath"] = p
	}
	if in.Command != "" {
		doc["command"] = in.Command
	}
	if len(in.Argv) > 0 {
		argv := make([]any, len(in.Argv))
		for i, a := range in.Argv {
			argv[i] = a
		}
		doc["argv"] = argv
	}
	if in.Host != "" {
		doc["host"] = in.Host
	}
	return doc
}

// relative cleans p and, when it lies under the workspace root, makes it
// relative to the root with forward slashes. Anything still absolute, or
// starting with .., is outside the workspace and qa.rego denies it.
func (e *Engine) relative(p string) string {
	if p == "" {
		return ""
	}
	slashed := filepath.ToSlash(p)
	if !path.IsAbs(slashed) && !filepath.IsAbs(p) {
		return path.Clean(slashed)
	}
	if e.root != "" {
		if rel, err := filepath.Rel(e.root, filepath.FromSlash(slashed)); err == nil {
			rel = filepath.ToSlash(rel)
			if rel != ".." && !strings.HasPrefix(rel, "../") {
				return rel
			}
		}
	}
	return path.Clean(slashed)
}
