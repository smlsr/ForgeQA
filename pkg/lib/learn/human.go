package learn

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// humanSchema is the answer shape asked of the planner: a strategy body or a skill outline.
const humanSchema = `{"type":"object","required":["kind","summary"],"properties":{"kind":{"enum":["strategy","skill_outline"]},"summary":{"type":"string"},"strategy":{"type":"object"},"outline":{"type":"string"}}}`

type humanAnswer struct {
	Kind     string               `json:"kind"`
	Summary  string               `json:"summary"`
	Strategy *common.StrategyBody `json:"strategy,omitempty"`
	Outline  string               `json:"outline,omitempty"`
}

// ProposeHuman turns a person's text (forge-qa strategy propose "...", or the
// console button) into a proposal. The planner drafts a strategy body, checked
// against schemas/strategy.json, or an outline of a skill. Every call makes a
// new proposal; people are not deduped.
func (e *Engine) ProposeHuman(ctx context.Context, projectID, actor, text string) (Proposal, error) {
	text = strings.TrimSpace(text)
	switch {
	case projectID == "":
		return Proposal{}, invalid("a human proposal needs a project id")
	case strings.TrimSpace(actor) == "":
		return Proposal{}, invalid("a human proposal needs an actor")
	case text == "":
		return Proposal{}, invalid("a human proposal needs text")
	}
	if e.deps.Models == nil {
		return Proposal{}, notConfigured("Models")
	}
	schema := humanSchema
	resp, err := e.deps.Models.Complete(ctx, common.ModelRequest{
		Logical: PlannerModel,
		System:  "You draft QA strategies and skill outlines. Answer with JSON: kind strategy (a strategy body with key, title, status draft, optional weights, pins, requireKinds, forbidKinds) or kind skill_outline (outline text).",
		Messages: []common.ModelMessage{
			{Role: "user", Content: redact.String(text)},
		},
		JSONSchema: &schema,
		MaxTokens:  1500,
	})
	if err != nil {
		return Proposal{}, fmt.Errorf("learn: draft human proposal: %w", err)
	}
	raw := resp.JSON
	if len(raw) == 0 {
		raw = []byte(resp.Text)
	}
	var ans humanAnswer
	if err := json.Unmarshal(raw, &ans); err != nil {
		return Proposal{}, fmt.Errorf("%w: planner answer: %v", ports.ErrInvalidJSON, err)
	}
	draft := Draft{Summary: strings.TrimSpace(ans.Summary)}
	switch ans.Kind {
	case "strategy":
		if ans.Strategy == nil {
			return Proposal{}, fmt.Errorf("%w: planner answered kind strategy without a strategy", ports.ErrInvalidJSON)
		}
		body := *ans.Strategy
		body.Status = common.StrategyStatusDraft
		if body.Key == "" {
			body.Key = "human-" + signatureHash(text)[:8]
		}
		enc, err := json.Marshal(body)
		if err != nil {
			return Proposal{}, fmt.Errorf("learn: encode strategy: %w", err)
		}
		if err := jsonschema.Validate("strategy", enc); err != nil {
			return Proposal{}, fmt.Errorf("%w: planner strategy: %v", ports.ErrInvalidJSON, err)
		}
		draft.StrategyBody = &body
	case "skill_outline":
		if strings.TrimSpace(ans.Outline) == "" {
			return Proposal{}, fmt.Errorf("%w: planner answered kind skill_outline without an outline", ports.ErrInvalidJSON)
		}
		draft.SkillOutline = strings.TrimSpace(ans.Outline)
	default:
		return Proposal{}, fmt.Errorf("%w: planner answered unknown kind %q", ports.ErrInvalidJSON, ans.Kind)
	}
	if draft.Summary == "" {
		draft.Summary = "Proposal from " + actor
	}
	draft.Facts = map[string]string{"proposedBy": actor}
	rep, err := e.submit(ctx, projectID, KindHuman, "human:"+e.opts.NewID(),
		[]Evidence{{Excerpt: text}}, func() (Draft, error) { return draft, nil })
	if err != nil {
		return Proposal{}, err
	}
	return rep.Created[0], nil
}
