package learn

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// HumanRequest is a person's wish in words: `/forge-qa strategy propose "..."`
// or the console button.
type HumanRequest struct {
	ProjectID string
	Actor     string
	Text      string
}

const humanSystem = "You turn a QA engineer's request into a draft. Answer with JSON only. " +
	"Use \"strategy\" when the request changes which skill is chosen for which cases " +
	"(pins, weights, required or forbidden kinds). Use \"skillOutline\" when the request " +
	"asks for a new kind of test or tool: a short Markdown outline of the skill. " +
	"Set exactly one of them, and \"summary\" to one sentence."

const humanSchema = `{"type":"object","required":["summary"],"properties":{"summary":{"type":"string"},` +
	`"strategy":{"type":"object"},"skillOutline":{"type":"string"}}}`

type humanReply struct {
	Summary      string               `json:"summary"`
	Strategy     *common.StrategyBody `json:"strategy"`
	SkillOutline string               `json:"skillOutline"`
}

// ProposeHuman asks qa-planner to draft a strategy body or a skill outline from
// the request and stores it as a proposal of kind human. The same text for the
// same project while a proposal is open adds nothing.
func (e *Engine) ProposeHuman(ctx context.Context, req HumanRequest) (Proposal, error) {
	text := strings.TrimSpace(req.Text)
	if req.ProjectID == "" || text == "" {
		return Proposal{}, fmt.Errorf("%w: learn: a project and a request text are required", ports.ErrInvalid)
	}
	if e.d.Models == nil {
		return Proposal{}, missing("Models")
	}
	sig := "human:" + shortHash(strings.ToLower(text))
	ev := []Evidence{{Excerpt: excerpt(text)}}
	if open, ok, err := e.findOpen(ctx, req.ProjectID, KindHuman, sig, nil); err != nil {
		return Proposal{}, err
	} else if ok {
		return open, nil
	}
	schema := humanSchema
	resp, err := e.d.Models.Complete(ctx, common.ModelRequest{
		Logical: PlannerModel, System: humanSystem, JSONSchema: &schema, MaxTokens: 1500,
		Messages: []common.ModelMessage{{Role: "user", Content: text}},
	})
	if err != nil {
		return Proposal{}, fmt.Errorf("learn: draft human proposal: %w", err)
	}
	var reply humanReply
	if err := json.Unmarshal(resp.JSON, &reply); err != nil {
		return Proposal{}, fmt.Errorf("%w: learn: draft is not json: %v", ports.ErrInvalidJSON, err)
	}
	d := Draft{Signature: sig, Summary: strings.TrimSpace(reply.Summary)}
	switch {
	case reply.Strategy != nil:
		body := *reply.Strategy
		if body.Status == "" {
			body.Status = common.StrategyStatusDraft
		}
		if strings.TrimSpace(body.Key) == "" || strings.TrimSpace(body.Title) == "" {
			return Proposal{}, fmt.Errorf("%w: learn: the strategy draft needs a key and a title", ports.ErrInvalidJSON)
		}
		if err := validate("strategy", body); err != nil {
			return Proposal{}, err
		}
		d.StrategyBody = &body
	case strings.TrimSpace(reply.SkillOutline) != "":
		d.Outline = strings.TrimSpace(reply.SkillOutline)
	default:
		return Proposal{}, fmt.Errorf("%w: learn: the draft has neither a strategy nor a skill outline", ports.ErrInvalidJSON)
	}
	if d.Summary == "" {
		d.Summary = excerpt(text)
	}
	p, err := e.create(ctx, req.ProjectID, KindHuman, ev, d)
	if p == nil {
		return Proposal{}, err
	}
	return *p, err
}
