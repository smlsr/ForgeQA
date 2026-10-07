package tickets

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var (
	gwt             = regexp.MustCompile(`(?is)\bgiven\b.*\bwhen\b.*\bthen\b`)
	placeholderText = regexp.MustCompile(`(?i)^\s*(tbd|tbc|todo|to be (defined|determined|decided)|n/?a|lorem ipsum|fill (this )?in|placeholder|xxx+|\?\?+)\b`)
)

// Structural runs the structural part of the S01 completeness gate: the core
// sections are present, Why is 40 to 150 words, no section is placeholder text,
// the gating ACs (proposed and declined ones do not count) are at least two and
// each reads Given/When/Then, the environment is a known one, and the optional
// sections that are present are well formed. It is pure; W-004 reuses it.
func Structural(t common.Ticket, tpl Template) common.CompletenessReport {
	if tpl.WhyMaxWords == 0 && tpl.MinACs == 0 {
		tpl = DefaultTemplate()
	}
	g := &gate{tpl: tpl}

	g.check(strings.TrimSpace(t.Summary) != "", common.MissingField{
		Field: "summary", Kind: "absent", Expected: "a one-line summary", Fix: "# <ticket id> — <imperative one-line summary>",
	})
	g.prose("why", t.Why, fmt.Sprintf("%d–%d words", tpl.WhyMinWords, tpl.WhyMaxWords), func(words int) bool {
		return words >= tpl.WhyMinWords && words <= tpl.WhyMaxWords
	}, "## Why\nWho benefits, what changes for them, why now, any number you have (40–150 words).")
	g.prose("what", t.What, "", nil, "## What\nWhat changes and where: services, endpoints, screens, data, config.")

	gating := GatingACs(t, tpl)
	enoughACs := len(gating) >= tpl.MinACs
	kind := "malformed"
	if len(gating) == 0 {
		kind = "absent"
	}
	g.check(enoughACs, common.MissingField{
		Field: "acceptanceCriteria", Kind: kind,
		Expected: fmt.Sprintf("at least %d acceptance criteria", tpl.MinACs), Found: plural(len(gating), "acceptance criterion", "acceptance criteria"),
		Fix: "- [ ] AC-n: Given <precondition>, when <action>, then <observable result with concrete data>",
	})
	for _, ac := range gating {
		if ac.Kind == common.AcKindNfr {
			continue
		}
		g.check(gwt.MatchString(ac.Text), common.MissingField{
			Field: "acceptanceCriteria", Kind: "malformed", Expected: "Given … when … then …",
			Found: ac.ID + ": " + clip(ac.Text, 80),
			Fix:   "- [ ] " + ac.ID + ": Given <precondition>, when <action>, then <observable result>",
		})
	}

	if e := t.Environment; e != nil && strings.TrimSpace(e.Name) != "" {
		g.check(knownEnvironment(e.Name, tpl.KnownEnvironments), common.MissingField{
			Field: "environment", Kind: "malformed", Expected: "one of " + strings.Join(tpl.KnownEnvironments, ", "), Found: e.Name,
			Fix: "## Environment & Test Data\n- Environment: " + firstOr(tpl.KnownEnvironments, "staging"),
		})
	} else {
		g.warn("no environment named; the project default is used")
	}

	if r := t.ReleaseNotes; r != nil {
		g.check(strings.TrimSpace(r.Title) != "", common.MissingField{Field: "releaseNotes.title", Kind: "absent", Expected: "a title", Fix: "- Title: <defaults to the summary>"})
		g.check(strings.TrimSpace(r.Description) != "", common.MissingField{Field: "releaseNotes.description", Kind: "absent", Expected: fmt.Sprintf("a description of at most %d characters", tpl.ReleaseDescriptionMax), Fix: "- Description: <customer wording>"})
		if n := len([]rune(r.Description)); n > tpl.ReleaseDescriptionMax {
			g.check(false, common.MissingField{Field: "releaseNotes.description", Kind: "malformed", Expected: fmt.Sprintf("at most %d characters", tpl.ReleaseDescriptionMax), Found: fmt.Sprintf("%d characters", n)})
		}
		if n := len(r.Impacts); n > tpl.ReleaseImpactsMax {
			g.check(false, common.MissingField{Field: "releaseNotes.impacts", Kind: "malformed", Expected: fmt.Sprintf("at most %d impacts", tpl.ReleaseImpactsMax), Found: fmt.Sprintf("%d impacts", n)})
		}
	}
	if f := t.FeatureFlag; f != nil {
		g.check(strings.TrimSpace(f.Name) != "", common.MissingField{Field: "featureFlag.name", Kind: "absent", Expected: "a flag name", Fix: "- Flag name: <FLAG>"})
		g.check(f.Defaults != nil, common.MissingField{Field: "featureFlag.defaults", Kind: "absent", Expected: "a default per environment", Fix: "- Default per environment: local-compose=on · preview=on · staging=off · prod=off"})
	}

	score := 1.0
	if g.total > 0 {
		score = math.Round(float64(g.passed)/float64(g.total)*100) / 100
	}
	return common.CompletenessReport{Passed: len(g.missing) == 0, Missing: g.missing, Warnings: g.warnings, Score: score}
}

type gate struct {
	tpl      Template
	missing  []common.MissingField
	warnings []string
	total    int
	passed   int
}

func (g *gate) check(ok bool, onFail common.MissingField) {
	g.total++
	if ok {
		g.passed++
		return
	}
	g.missing = append(g.missing, onFail)
}

func (g *gate) warn(msg string) { g.warnings = append(g.warnings, msg) }

// prose checks one required prose section: present, not placeholder text and,
// when ok is given, an acceptable word count.
func (g *gate) prose(field, text, expected string, ok func(int) bool, fix string) {
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		g.check(false, common.MissingField{Field: field, Kind: "absent", Expected: expectedOr(expected, "a "+field+" section"), Fix: fix})
	case placeholderText.MatchString(text):
		g.check(false, common.MissingField{Field: field, Kind: "placeholder", Expected: expectedOr(expected, "real content"), Found: clip(text, 40), Fix: fix})
	case ok != nil && !ok(wordCount(text)):
		g.check(false, common.MissingField{Field: field, Kind: "malformed", Expected: expected, Found: plural(wordCount(text), "word", "words"), Fix: fix})
	default:
		g.check(true, common.MissingField{})
	}
}

func expectedOr(expected, fallback string) string {
	if expected != "" {
		return expected
	}
	return fallback
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func firstOr(list []string, def string) string {
	if len(list) > 0 {
		return list[0]
	}
	return def
}

// knownEnvironment reports whether the leading word of name is a known
// environment; trailing quirks such as "staging (flags on)" are allowed.
func knownEnvironment(name string, known []string) bool {
	lead := strings.ToLower(strings.TrimSpace(name))
	if i := strings.IndexAny(lead, " (,·:"); i > 0 {
		lead = lead[:i]
	}
	for _, k := range known {
		if strings.EqualFold(k, lead) {
			return true
		}
	}
	return false
}

// StructuralGate is the ports.Gate backed by Structural. W-004 exposes the same
// rules as gate.Structural.
type StructuralGate struct {
	// Template holds the rules; the zero value is template v3.
	Template Template
}

var _ ports.Gate = StructuralGate{}

// Structural implements ports.Gate. template names the rule set; only "" and
// "v3" are built in.
func (g StructuralGate) Structural(_ context.Context, t common.Ticket, template string) (common.CompletenessReport, error) {
	if template != "" && template != "v3" {
		return common.CompletenessReport{}, fmt.Errorf("%w: unknown template %q", ports.ErrInvalid, template)
	}
	return Structural(t, g.Template), nil
}
