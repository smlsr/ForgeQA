package tickets

import (
	"errors"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// ErrInvalid is wrapped by every error that says the input is not a ticket:
// empty input, malformed JSON, an unknown enum value or a duplicate AC id.
var ErrInvalid = errors.New("tickets: invalid ticket input")

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Warning is a non-fatal finding of the parser. It never carries ticket text
// beyond a short code, so it is safe to log and to return from the API.
type Warning struct {
	// Code is a stable machine-readable id such as ai_expanded or duplicate_ac.
	Code string `json:"code"`
	// Section is the template section the finding belongs to, or "" for the whole ticket.
	Section string `json:"section,omitempty"`
	// Message is a short human sentence.
	Message string `json:"message"`
}

// Template is the rule set of the structural gate and of the AC syntax. It
// mirrors the config kind "template" (template v3 defaults when absent).
type Template struct {
	// ACIgnoreTags are AC tags the gate skips; such ACs are kept but not counted.
	ACIgnoreTags []string
	// WhyMinWords and WhyMaxWords bound the Why section.
	WhyMinWords int
	WhyMaxWords int
	// MinACs is the number of gating acceptance criteria the ticket needs.
	MinACs int
	// KnownEnvironments are the environment names a ticket may name.
	KnownEnvironments []string
	// ReleaseDescriptionMax and ReleaseImpactsMax bound the Release Notes section.
	ReleaseDescriptionMax int
	ReleaseImpactsMax     int
}

// DefaultTemplate returns the template v3 rules.
func DefaultTemplate() Template {
	return Template{
		ACIgnoreTags:          []string{"proposed", "declined"},
		WhyMinWords:           40,
		WhyMaxWords:           150,
		MinACs:                2,
		KnownEnvironments:     []string{"staging", "preview", "local-compose"},
		ReleaseDescriptionMax: 280,
		ReleaseImpactsMax:     3,
	}
}

// JiraFields names the Jira custom fields a project maps to ticket fields.
// An empty id means the project has no such field.
type JiraFields struct {
	// ForgeMode is the custom field id of Forge Mode, for example customfield_10201.
	ForgeMode string
	// ForgeRepo is the custom field id of Forge Repo.
	ForgeRepo string
	// Environment is the custom field id of Environment.
	Environment string
}

// Options tunes Parse. The zero value is template v3 with no custom fields.
type Options struct {
	// Template holds the AC and gate rules; a zero Template means DefaultTemplate.
	Template Template
	// Jira maps custom fields for the jira source.
	Jira JiraFields
}

func (o Options) template() Template {
	if len(o.Template.ACIgnoreTags) == 0 && o.Template.WhyMaxWords == 0 && o.Template.MinACs == 0 {
		return DefaultTemplate()
	}
	return o.Template
}

func (t Template) ignores(tag string) bool {
	for _, x := range t.ACIgnoreTags {
		if strings.EqualFold(x, tag) {
			return true
		}
	}
	return false
}

// GatingACs returns the acceptance criteria the gate counts: every AC without
// a tag the template ignores (proposed, declined).
func GatingACs(t common.Ticket, tpl Template) []common.AcceptanceCriterion {
	var out []common.AcceptanceCriterion
	for _, ac := range t.AcceptanceCriteria {
		skip := false
		for _, tag := range ac.Tags {
			if tpl.ignores(tag) {
				skip = true
				break
			}
		}
		if !skip {
			out = append(out, ac)
		}
	}
	return out
}
