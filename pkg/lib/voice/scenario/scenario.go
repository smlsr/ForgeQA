// Package scenario defines the voice scenario that drives a two-way voice test
// and the writer that produces scenarios from the voice cases of a ticket.
//
// The timeline body (turns, expectations, agent assertions, audio) is the
// frozen common.VoiceScenario and its schema schemas/voice-scenario.json. This
// package adds the pieces a scenario needs before it can be compiled: a status,
// the reason a route was chosen, and a route request when no route fits.
//
// Validate checks the rules the schema cannot express (BCP-47 tags, DTMF
// digits, overlap needing startMs, the operation vocabulary of each artifact
// source). Writer builds one scenario per voice case from the English steps
// with the qa-voice-writer model, maps expected results onto artifact sources,
// selects a route from the catalog and persists the draft. See
// FORGEQA/spec/VOICE-TWOWAY.md.
package scenario

import (
	"encoding/json"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

// Status is the state of a scenario in qa_voice_scenarios.status.
type Status string

// Scenario statuses the writer produces. Later stages add compiled, run and promoted.
const (
	// StatusDraft is a scenario with a route, ready to be compiled.
	StatusDraft Status = "draft"
	// StatusNeedsRoute is a scenario no catalog route can carry. It has a
	// RouteRequest and is never compiled.
	StatusNeedsRoute Status = "needs_route"
)

// SchemaName is the schema the timeline is validated against.
const SchemaName = "voice-scenario"

// RouteRequest asks the dev team for a route the catalog does not have.
type RouteRequest struct {
	Dest      string   `json:"dest" desc:"Suggested route user."`
	Features  []string `json:"features" desc:"Features the route must offer."`
	Languages []string `json:"languages" desc:"Language subtags the route must support."`
	Reason    string   `json:"reason" desc:"Why no catalog route fits."`
}

// VoiceScenario is a scenario with its writer metadata. The embedded timeline
// is what is stored in qa_voice_scenarios.timeline.
type VoiceScenario struct {
	common.VoiceScenario
	Status       Status        `json:"status"`
	RouteReason  string        `json:"routeReason,omitempty"`
	RouteRequest *RouteRequest `json:"routeRequest,omitempty"`
}

// Timeline returns the body stored in qa_voice_scenarios.timeline.
func (s VoiceScenario) Timeline() common.VoiceScenario { return s.VoiceScenario }

// CanCompile reports whether the scenario may be handed to the twoway compiler:
// it is a draft with a route. A needs_route scenario never compiles.
func (s VoiceScenario) CanCompile() bool {
	return s.Status == StatusDraft && s.Route != ""
}

// ValidateSchema checks the timeline against schemas/voice-scenario.json.
func ValidateSchema(tl common.VoiceScenario) error {
	data, err := json.Marshal(tl)
	if err != nil {
		return fmt.Errorf("scenario: marshal timeline: %w", err)
	}
	if err := jsonschema.Validate(SchemaName, data); err != nil {
		return fmt.Errorf("scenario: timeline breaks %s: %w", SchemaName, err)
	}
	return nil
}
