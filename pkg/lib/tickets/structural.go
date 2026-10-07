package tickets

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Gate statuses stored in qa_tickets_local.gate_status.
const (
	GatePass    = "pass"
	GateFail    = "fail"
	GateUnknown = "unknown"
)

// Limits of the structural gate (template v3).
const (
	WhyMinWords = 40
	WhyMaxWords = 150
	// MinACs is the number of gating acceptance criteria the gate wants.
	MinACs = 2
	// ReleaseDescriptionMax is the longest release-note description, in characters.
	ReleaseDescriptionMax = 280
	// ReleaseImpactsMax is the largest number of release-note impacts.
	ReleaseImpactsMax = 3
)

// DefaultEnvironments are the environment names the structural gate accepts
// when the project config names no others.
var DefaultEnvironments = []string{"staging", "preview", "local-compose"}

// DefaultACIgnoreTags are the tags whose criteria the gate does not count.
var DefaultACIgnoreTags = []string{"proposed", "declined"}

// GateOptions are the template rules of a project (config kind template).
type GateOptions struct {
	// Environments are the accepted environment names; empty means DefaultEnvironments.
	Environments []string
	// ACIgnoreTags are the criterion tags the gate skips; empty means DefaultACIgnoreTags.
	ACIgnoreTags []string
}

func (o GateOptions) envs() []string {
	if len(o.Environments) == 0 {
		return DefaultEnvironments
	}
	return o.Environments
}

func (o GateOptions) ignored() []string {
	if len(o.ACIgnoreTags) == 0 {
		return DefaultACIgnoreTags
	}
	return o.ACIgnoreTags
}

var (
	gwtRe         = regexp.MustCompile(`(?is)\bgiven\b.+\bwhen\b.+\bthen\b`)
	placeholderRe = regexp.MustCompile(`(?i)^\s*(tbd|todo|n/?a|none|\.\.\.|\?+)\s*[.!:-]?\s*$|\btbd\b|\bto be (defined|decided|determined|written)\b|lorem ipsum|^\s*<[^>]*>\s*$`)
)

// GatingACs returns the criteria the gate counts: those with no ignored tag.
func GatingACs(t common.Ticket, opts GateOptions) []common.AcceptanceCriterion {
	var out []common.AcceptanceCriterion
	for _, ac := range t.AcceptanceCriteria {
		skip := false
		for _, tag := range opts.ignored() {
			if ac.HasTag(tag) {
				skip = true
			}
		}
		if !skip {
			out = append(out, ac)
		}
	}
	return out
}

// WordCount counts the words of s.
func WordCount(s string) int { return len(strings.Fields(s)) }

func words(n int) string {
	if n == 1 {
		return "1 word"
	}
	return fmt.Sprintf("%d words", n)
}

// Structural is the structural part of the S01 completeness gate: it checks
// the ticket against template v3 and reports what is missing, with a
// paste-ready fix for each finding. It reads only the ticket, so the API and
// the worker judge a ticket the same way. The semantic part of S01 (is the
// ticket understandable) is not here.
func Structural(t common.Ticket, opts GateOptions) common.CompletenessReport {
	var missing []common.MissingField
	checks := 0
	check := func(ok bool, m common.MissingField) {
		checks++
		if !ok {
			missing = append(missing, m)
		}
	}

	whyWords := WordCount(t.Why)
	switch {
	case whyWords == 0:
		check(false, common.MissingField{Field: "why", Kind: "absent", Expected: "40–150 words", Found: words(0), Fix: "## Why\nWho benefits, what changes for them, why now, and any number you have (40–150 words)."})
	case placeholderRe.MatchString(t.Why):
		check(false, common.MissingField{Field: "why", Kind: "placeholder", Expected: "40–150 words of real text", Found: "placeholder text", Fix: "Replace the placeholder with the real reason for the work."})
	default:
		check(whyWords >= WhyMinWords && whyWords <= WhyMaxWords, common.MissingField{Field: "why", Kind: "malformed", Expected: "40–150 words", Found: words(whyWords), Fix: fmt.Sprintf("Rewrite Why to between %d and %d words.", WhyMinWords, WhyMaxWords)})
	}

	switch {
	case WordCount(t.What) == 0:
		check(false, common.MissingField{Field: "what", Kind: "absent", Expected: "what changes and where", Found: words(0), Fix: "## What\nWhat changes and where: services, endpoints, screens, data, config."})
	default:
		check(!placeholderRe.MatchString(t.What), common.MissingField{Field: "what", Kind: "placeholder", Expected: "what changes and where", Found: "placeholder text", Fix: "Replace the placeholder with what will be built or changed."})
	}

	gating := GatingACs(t, opts)
	switch {
	case len(gating) == 0:
		check(false, common.MissingField{Field: "acceptanceCriteria", Kind: "absent", Expected: fmt.Sprintf("at least %d acceptance criteria", MinACs), Found: "0", Fix: "- [ ] AC-1: Given <precondition>, when <action>, then <observable result>."})
	default:
		check(len(gating) >= MinACs, common.MissingField{Field: "acceptanceCriteria", Kind: "malformed", Expected: fmt.Sprintf("at least %d acceptance criteria", MinACs), Found: fmt.Sprintf("%d", len(gating)), Fix: "Add an AC-n line in Given/When/Then form, including a negative or edge case."})
	}
	var notGWT []string
	for _, ac := range gating {
		if ac.Kind != common.AcKindNfr && !gwtRe.MatchString(ac.Text) {
			notGWT = append(notGWT, ac.ID)
		}
	}
	if len(gating) > 0 {
		verb := " is"
		if len(notGWT) > 1 {
			verb = " are"
		}
		check(len(notGWT) == 0, common.MissingField{Field: "acceptanceCriteria", Kind: "malformed", Expected: "Given … when … then …", Found: strings.Join(notGWT, ", ") + verb + " not in Given/When/Then form", Fix: "Rewrite each as: AC-n: Given <precondition>, when <action>, then <observable result>."})
	}

	if e := t.Environment; e != nil && e.Name != "" {
		allowed := opts.envs()
		check(slices.Contains(allowed, e.Name), common.MissingField{Field: "environment", Kind: "malformed", Expected: "one of " + strings.Join(allowed, ", "), Found: e.Name, Fix: "Set the environment to " + strings.Join(allowed, ", ") + "."})
	}
	if rn := t.ReleaseNotes; rn != nil {
		check(rn.Title != "", common.MissingField{Field: "releaseNotes.title", Kind: "absent", Expected: "a title", Found: "empty", Fix: "- Title: <customer-readable title>"})
		check(rn.Description != "", common.MissingField{Field: "releaseNotes.description", Kind: "absent", Expected: "a description", Found: "empty", Fix: "- Description: <one or two customer-readable sentences>"})
		check(len([]rune(rn.Description)) <= ReleaseDescriptionMax, common.MissingField{Field: "releaseNotes.description", Kind: "malformed", Expected: fmt.Sprintf("at most %d characters", ReleaseDescriptionMax), Found: fmt.Sprintf("%d characters", len([]rune(rn.Description))), Fix: "Shorten the release-note description."})
		check(len(rn.Impacts) <= ReleaseImpactsMax, common.MissingField{Field: "releaseNotes.impacts", Kind: "malformed", Expected: fmt.Sprintf("at most %d impacts", ReleaseImpactsMax), Found: fmt.Sprintf("%d", len(rn.Impacts)), Fix: "Keep the three most important impacts."})
	}
	if ff := t.FeatureFlag; ff != nil {
		check(ff.Name != "", common.MissingField{Field: "featureFlag.name", Kind: "absent", Expected: "the flag name", Found: "empty", Fix: "- Flag name: <FLAG_NAME>"})
		check(ff.Defaults != nil, common.MissingField{Field: "featureFlag.defaults", Kind: "absent", Expected: "a default per environment", Found: "none", Fix: "- Default per environment: local-compose=on · preview=on · staging=off · prod=off"})
	}

	var warnings []string
	if skipped := len(t.AcceptanceCriteria) - len(gating); skipped > 0 {
		warnings = append(warnings, fmt.Sprintf("%d acceptance criteria tagged %s are not counted by the gate", skipped, strings.Join(opts.ignored(), " or ")))
	}

	score := 1.0
	if checks > 0 {
		score = float64(checks-len(missing)) / float64(checks)
	}
	return common.CompletenessReport{Passed: len(missing) == 0, Missing: missing, Warnings: warnings, Score: score}
}

// StatusOf maps a report to the gate_status stored with the ticket.
func StatusOf(r common.CompletenessReport) string {
	if r.Passed {
		return GatePass
	}
	return GateFail
}
