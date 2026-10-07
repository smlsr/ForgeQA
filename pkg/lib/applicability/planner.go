package applicability

import (
	"context"
	"encoding/json"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// PlannerModel is the logical model that settles maybe answers.
const PlannerModel = "qa-planner"

const plannerSchema = `{"type":"object","required":["applicable"],"properties":{"applicable":{"type":"boolean"},"reason":{"type":"string"}},"additionalProperties":false}`

const plannerSystem = "You decide whether a ticket phrase explicitly asks for a kind of test. " +
	"Answer applicable=true only when the phrase clearly requests it for this change. " +
	"A passing mention, a negation or a hypothetical is not a request. " +
	"Reply with JSON: {\"applicable\": boolean, \"reason\": one short sentence}."

// ModelPlanner asks the qa-planner logical model through ports.Models. The
// prompt carries the kind, the quoted phrase and the ticket title, nothing else.
type ModelPlanner struct {
	models ports.Models
}

var _ Planner = (*ModelPlanner)(nil)

// NewModelPlanner returns a Planner backed by models.
func NewModelPlanner(models ports.Models) *ModelPlanner { return &ModelPlanner{models: models} }

// Confirm implements Planner.
func (p *ModelPlanner) Confirm(ctx context.Context, q Question) (Verdict, error) {
	schema := plannerSchema
	resp, err := p.models.Complete(ctx, common.ModelRequest{
		Logical:    PlannerModel,
		System:     plannerSystem,
		Messages:   []common.ModelMessage{{Role: "user", Content: PlannerPrompt(q)}},
		JSONSchema: &schema,
		MaxTokens:  200,
		RunID:      q.RunID,
		Stage:      common.StageS05,
	})
	if err != nil {
		return Verdict{}, fmt.Errorf("applicability: planner: %w", err)
	}
	body := resp.JSON
	if len(body) == 0 {
		body = json.RawMessage(resp.Text)
	}
	var out struct {
		Applicable *bool  `json:"applicable"`
		Reason     string `json:"reason"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Applicable == nil {
		return Verdict{}, fmt.Errorf("applicability: planner: %w", ports.ErrInvalidJSON)
	}
	return Verdict{Applicable: *out.Applicable, Reason: out.Reason}, nil
}

// PlannerPrompt is the user message sent for q. Tests script the fake router by
// the hash of this text.
func PlannerPrompt(q Question) string {
	return fmt.Sprintf("kind: %s\nticket: %s\nphrase: %q", q.Kind, q.Summary, q.Quote)
}
