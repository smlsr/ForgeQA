package s04scores

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// BundleName is the S04 file in the run bundle.
const BundleName = "04-scores.json"

// Tracker field names. Each is the logical field name; the project maps it to a
// tracker custom field id in jira.fields.
const (
	FieldTaskComplexity    = "QA Task Complexity"
	FieldTestingComplexity = "QA Testing Complexity"
	FieldBlastRadius       = "QA Blast Radius"
	// EmbedModel is the model route that embeds ticket text for novelty.
	EmbedModel = "qa-embed"
)

// WeightSource returns the raw JSON of thresholds.scoreWeights for a project.
// A nil result means the project sets none and the defaults apply.
type WeightSource interface {
	ScoreWeights(ctx context.Context, projectID string) (json.RawMessage, error)
}

// History returns the text (summary and what) of previous tickets that carry
// any of the areas, for the novelty factor.
type History interface {
	PreviousTickets(ctx context.Context, projectID string, areas []string) ([]string, error)
}

// Options are the optional collaborators of the stage.
type Options struct {
	// Weights reads thresholds.scoreWeights. Nil uses the defaults.
	Weights WeightSource
	// History feeds novelty. Nil gives novelty its 0.5 default.
	History History
}

// Stage is pipeline stage S04.
type Stage struct{ opts Options }

var _ pipeline.Stage = (*Stage)(nil)

// New returns the S04 stage.
func New(o Options) *Stage { return &Stage{opts: o} }

func init() { pipeline.Register(New(Options{})) }

// ID implements pipeline.Stage.
func (*Stage) ID() common.StageID { return common.StageS04 }

// Run implements pipeline.Stage. It reads the S03 impact set (and the S03b code
// brief when there is one), computes the numbers, asks for the rationales,
// writes the bundle file and the tracker fields, and returns the S04 document.
func (s *Stage) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	var impact common.ImpactOutput
	if err := rc.DecodeOutput(common.StageS03, &impact); err != nil {
		return pipeline.StageOutput{}, err
	}
	weights, err := s.weights(ctx, rc)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	in := Input{Impact: impact.Impact}
	if rc.Ticket != nil {
		in.Ticket = *rc.Ticket
	}
	if raw, ok := rc.Output(common.StageS03b); ok {
		var brief common.CodeBrief
		if json.Unmarshal(raw, &brief) == nil {
			in.Brief = &brief
		}
	}
	if in.Callers, err = countCallers(ctx, rc.Adapters.CodeIndex, impact.Impact); err != nil {
		return pipeline.StageOutput{}, err
	}
	in.Similarity = s.similarity(ctx, rc, in.Ticket, impact.Areas)

	out := Compute(in, weights)
	var spent int64
	for _, sc := range []*common.ComplexityScore{&out.Task, &out.Testing, &out.BlastRadius} {
		var cost int64
		sc.Rationale, cost = Rationale(ctx, rc.Adapters.Models, rc.Run.ID, *sc)
		spent += cost
	}

	raw, err := json.Marshal(out)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	if w := rc.Adapters.BundleWriter; w != nil {
		if _, err := w.PutStage(ctx, rc.Run.ID, BundleName, raw); err != nil {
			return pipeline.StageOutput{}, fmt.Errorf("s04scores: write %s: %w", BundleName, err)
		}
	}
	s.writeFields(ctx, rc, out)
	return pipeline.StageOutput{Output: out, CostUSDMicros: spent}, nil
}

func (s *Stage) weights(ctx context.Context, rc *pipeline.RunContext) (Weights, error) {
	if s.opts.Weights == nil {
		return DefaultWeights(), nil
	}
	raw, err := s.opts.Weights.ScoreWeights(ctx, rc.Run.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("s04scores: read scoreWeights: %w", err)
	}
	return ParseWeights(raw)
}

// countCallers is the number of distinct symbols that refer to an impacted
// symbol. Without a code index, or without symbols, it is zero.
func countCallers(ctx context.Context, idx ports.CodeIndex, impact common.ImpactSet) (int, error) {
	if idx == nil {
		return 0, nil
	}
	seen := map[string]bool{}
	symbols := append([]string(nil), impact.Symbols...)
	sort.Strings(symbols)
	for _, sym := range symbols {
		refs, err := idx.References(ctx, sym)
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				continue
			}
			return 0, fmt.Errorf("s04scores: references of %s: %w", sym, err)
		}
		for _, r := range refs {
			seen[r.Name+"|"+r.File] = true
		}
	}
	return len(seen), nil
}

// similarity is the highest cosine similarity between this ticket and a
// previous ticket in the same areas. Any missing collaborator, an empty
// history or an error gives nil, so novelty uses its default.
func (s *Stage) similarity(ctx context.Context, rc *pipeline.RunContext, t common.Ticket, areas common.AreaTags) *float64 {
	if s.opts.History == nil || rc.Adapters.Models == nil {
		return nil
	}
	slugs := make([]string, 0, len(areas.Applied))
	for _, a := range areas.Applied {
		slugs = append(slugs, a.Area)
	}
	sort.Strings(slugs)
	prev, err := s.opts.History.PreviousTickets(ctx, rc.Run.ProjectID, slugs)
	if err != nil || len(prev) == 0 {
		return nil
	}
	vecs, err := rc.Adapters.Models.Embed(ctx, EmbedModel, append([]string{t.Summary + "\n" + t.What}, prev...))
	if err != nil || len(vecs) != len(prev)+1 {
		return nil
	}
	best := 0.0
	for _, v := range vecs[1:] {
		best = math.Max(best, cosine(vecs[0], v))
	}
	return &best
}

func cosine(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return clamp01(dot / (math.Sqrt(na) * math.Sqrt(nb)))
}

// writeFields sets the three score fields on the ticket's issue. A ticket with
// no tracker key, or a run with no tracker, writes nothing. A tracker error is
// logged and does not fail the stage: the numbers are already in the bundle and
// the poller rewrites the fields when the run finishes.
func (s *Stage) writeFields(ctx context.Context, rc *pipeline.RunContext, out common.ScoresOutput) {
	if rc.Adapters.Tracker == nil || rc.Ticket == nil || strings.TrimSpace(rc.Ticket.Key) == "" {
		return
	}
	var fieldIDs map[string]string
	if rc.Project != nil && rc.Project.Jira != nil {
		fieldIDs = rc.Project.Jira.Fields
	}
	fields := FieldValues(out, fieldIDs)
	if err := rc.Adapters.Tracker.SetFields(ctx, rc.Ticket.Key, fields); err != nil {
		rc.Logger.Warn().Err(err).Str("ticket", rc.Ticket.Key).Msg("s04 score fields not written")
	}
}

// FieldValues maps the three scores to tracker fields. ids maps a logical field
// name to the tracker's custom field id; a name with no entry is used as is.
// Values are integers.
func FieldValues(out common.ScoresOutput, ids map[string]string) map[string]any {
	key := func(logical string) string {
		if id := ids[logical]; id != "" {
			return id
		}
		return logical
	}
	return map[string]any{
		key(FieldTaskComplexity):    out.Task.Score,
		key(FieldTestingComplexity): out.Testing.Score,
		key(FieldBlastRadius):       out.BlastRadius.Score,
	}
}
