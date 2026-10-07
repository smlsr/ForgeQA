package s06plan

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	s06prompt "bitbucket.org/ttec-digital-ip/hos-forgeqa/skills/roles/qa/s06-plan"
)

const maxTokens = 8000

const answerSchema = `{"type":"object","required":["cases"],"properties":{` +
	`"cases":{"type":"array","minItems":1,"items":{"type":"object","required":["id","acIds","kind"],"properties":{` +
	`"id":{"type":"string","minLength":1},"acIds":{"type":"array","minItems":1,"items":{"type":"string"}},` +
	`"kind":{"type":"string"},"target":{"type":"string"},` +
	`"preconditions":{"type":"array","items":{"type":"string"}},"steps":{"type":"array","items":{"type":"string"}},` +
	`"expected":{"type":"array","items":{"type":"string"}},"data":{"type":"string"},` +
	`"environment":{"type":"string"},"priority":{"type":"string","enum":["P0","P1","P2","P3"]}}}},` +
	`"environments":{"type":"array","items":{"type":"string"}},` +
	`"data":{"type":"array","items":{"type":"string"}},"exitCriteria":{"type":"array","items":{"type":"string"}},` +
	`"rtm":{"type":"array","items":{"type":"object","required":["acId","caseIds"],"properties":{` +
	`"acId":{"type":"string"},"caseIds":{"type":"array","items":{"type":"string"}}}}},` +
	`"risks":{"type":"array","items":{"type":"string"}}}}`

// planned is what the planner answers.
type planned struct {
	Cases        []common.TestCase `json:"cases"`
	Environments []string          `json:"environments,omitempty"`
	Data         []string          `json:"data,omitempty"`
	ExitCriteria []string          `json:"exitCriteria,omitempty"`
	RTM          []common.RTMEntry `json:"rtm,omitempty"`
	Risks        []string          `json:"risks,omitempty"`
}

// generated is the planner's answer after at most two attempts.
type generated struct {
	plan planned
	// missing are the criteria no case proves after the last attempt.
	missing []string
	cost    int64
	// regenerated is true when the second attempt ran.
	regenerated bool
}

// generate asks the planner for the plan. A plan with problems is asked for
// again once, with the problems named. Criteria still without a case after
// that are reported in missing; every other problem fails the stage.
func (s *Stage) generate(ctx context.Context, rc *pipeline.RunContext, g *gathered) (generated, error) {
	models := s.models(rc)
	out := generated{}
	var previous json.RawMessage
	for attempt := 0; attempt < 2; attempt++ {
		in := *g.in
		if attempt > 0 {
			in.PreviousAnswer = previous
		}
		body, err := json.Marshal(in)
		if err != nil {
			return out, fmt.Errorf("s06plan: marshal planner input: %w", err)
		}
		schema := answerSchema
		resp, err := models.Complete(ctx, common.ModelRequest{
			Logical: s.logical(), System: s.prompt(), Messages: []common.ModelMessage{{Role: "user", Content: string(body)}},
			JSONSchema: &schema, MaxTokens: maxTokens, RunID: rc.Run.ID, Stage: common.StageS06,
		})
		if err != nil {
			return out, err
		}
		out.cost += resp.CostUsdMicros
		raw := resp.JSON
		if len(raw) == 0 {
			raw = json.RawMessage(resp.Text)
		}

		var p planned
		var hard, missing []string
		if err := json.Unmarshal(raw, &p); err != nil {
			hard = []string{"the answer is not a valid plan: " + err.Error()}
		} else {
			hard, missing = validate(p, g)
		}
		if len(hard)+len(missing) == 0 {
			out.plan, out.missing = p, nil
			return out, nil
		}
		if attempt == 0 {
			rc.Logger.Info().Int("problems", len(hard)+len(missing)).Msg("s06 plan regenerated")
			g.in.ProblemsToFix = append(append([]string(nil), hard...), gapMessages(missing)...)
			previous, out.regenerated = raw, true
			continue
		}
		if len(hard) > 0 {
			return out, fmt.Errorf("%w: %s", ErrInvalidPlan, strings.Join(hard, "; "))
		}
		out.plan, out.missing = p, missing
	}
	return out, nil
}

func gapMessages(missing []string) []string {
	var out []string
	for _, id := range missing {
		out = append(out, id+" has no case: add at least one case whose acIds contains it")
	}
	return out
}

func (s *Stage) logical() string {
	if s.opts.Logical != "" {
		return s.opts.Logical
	}
	return Logical
}

func (s *Stage) prompt() string {
	if s.opts.Prompt != "" {
		return s.opts.Prompt
	}
	return s06prompt.Prompt
}

func (s *Stage) models(rc *pipeline.RunContext) ports.Models {
	if s.opts.Models != nil {
		return s.opts.Models
	}
	return rc.Adapters.Models
}

func (s *Stage) selector(rc *pipeline.RunContext) ports.Selector {
	if s.opts.Selector != nil {
		return s.opts.Selector
	}
	return rc.Adapters.Selector
}
