package applicability

import (
	"encoding/json"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Mode is the project default for one test kind (config key applicability.<kind>).
type Mode string

// Declared Mode values.
const (
	// ModeAuto lets the rules decide. It is the default.
	ModeAuto Mode = "auto"
	// ModeAlways makes the kind apply whatever the rules say.
	ModeAlways Mode = "always"
	// ModeNever keeps the kind out whatever the rules say. Only a human override beats it.
	ModeNever Mode = "never"
)

// ParseMode converts s to a Mode. The empty string is ModeAuto.
func ParseMode(s string) (Mode, error) {
	switch m := Mode(strings.ToLower(strings.TrimSpace(s))); m {
	case "":
		return ModeAuto, nil
	case ModeAuto, ModeAlways, ModeNever:
		return m, nil
	}
	return "", fmt.Errorf("applicability: unknown mode %q (want auto, always or never)", s)
}

// Policy maps a test kind to its project default. A kind that is absent is ModeAuto.
type Policy map[common.TestKind]Mode

// UnmarshalJSON reads {"voice":"never",...} and rejects an unknown kind or mode.
func (p *Policy) UnmarshalJSON(data []byte) error {
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	out := make(Policy, len(raw))
	for k, v := range raw {
		kind, err := common.ParseTestKind(k)
		if err != nil {
			return err
		}
		mode, err := ParseMode(v)
		if err != nil {
			return err
		}
		out[kind] = mode
	}
	*p = out
	return nil
}

// Mode returns the project default for kind.
func (p Policy) Mode(kind common.TestKind) Mode {
	if m, ok := p[kind]; ok && m != "" {
		return m
	}
	return ModeAuto
}

// Source says what made a decision. It is common.DecisionSource plus
// SourceProjectDefault, which the shared enum does not have.
type Source string

// Declared Source values.
const (
	SourceRule           Source = "rule"
	SourceModel          Source = "model"
	SourceHuman          Source = "human"
	SourceProjectDefault Source = "project_default"
)

// Common maps the source to the shared enum. A project default is a rule that
// the project configured, so it maps to rule.
func (s Source) Common() common.DecisionSource {
	switch s {
	case SourceModel:
		return common.DecisionSourceModel
	case SourceHuman:
		return common.DecisionSourceHuman
	default:
		return common.DecisionSourceRule
	}
}

// Decision is the verdict for one test kind.
type Decision struct {
	Kind        common.TestKind
	Applicable  bool
	Reason      string
	Source      Source
	Overridable bool
	Actor       string
}

// Common converts the decision to the shared contract. A project-default
// decision keeps its source in the reason ("project default: ...").
func (d Decision) Common() common.ApplicabilityDecision {
	return common.ApplicabilityDecision{
		Kind:        d.Kind,
		Applicable:  d.Applicable,
		Reason:      d.Reason,
		Source:      d.Source.Common(),
		Overridable: d.Overridable,
		Actor:       d.Actor,
	}
}

// Override is a human decision recorded in qa_applicability with source human,
// from the console (A-014) or `/forge-qa enable|disable <kind>`. It must be
// recorded before S06 starts; a later override applies from the next pass.
type Override struct {
	Kind       common.TestKind
	Applicable bool
	Actor      string
}

// RepoFacts are the checked-out repository facts the impact set does not carry.
// The caller reads them from the code index; the package never touches a file.
type RepoFacts struct {
	// OpenAPIPresent is true when the repository has an OpenAPI document.
	OpenAPIPresent bool
	// ConsumerTests is true when consumer contract tests exist.
	ConsumerTests bool
	// HTTPIntegrations is true when the service calls or serves HTTP.
	HTTPIntegrations bool
	// VisualBaseline is true when a visual baseline is configured.
	VisualBaseline bool
	// EvalsDir is true when the repository has an evals/ directory.
	EvalsDir bool
	// VerifierManifests is true when custom verifier manifests exist.
	VerifierManifests bool
	// ManualSteps is true when the test steps include a manual step.
	ManualSteps bool
	// ServiceKind is the kind of service under change, for example logger,
	// collector, pipeline or api.
	ServiceKind string
	// CLIPackages are the cmd/* main packages that define flags, for example cmd/forge-qa.
	CLIPackages []string
	// AreaVoice is true when an area record is flagged voice.
	AreaVoice bool
}

// Input is everything one evaluation reads.
type Input struct {
	Run       common.Run
	Impact    common.ImpactSet
	Ticket    common.Ticket
	Config    common.ProjectConfig
	Areas     common.AreaTags
	Repo      RepoFacts
	Policy    Policy
	Overrides []Override
}

// Question is what the planner is asked to confirm for a kind a rule marked maybe.
type Question struct {
	Kind common.TestKind
	// Quote is the phrase of the ticket that raised the question.
	Quote string
	// Summary is the ticket's one-line title.
	Summary string
	// RunID is the run the answer is ledgered against.
	RunID string
}

// Verdict is the planner's answer.
type Verdict struct {
	Applicable bool
	// Reason is the planner's own words; it is optional.
	Reason string
}
