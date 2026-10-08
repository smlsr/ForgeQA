package s02judge

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Default pass marks of thresholds.acSufficiency.
const (
	DefaultMin  = 3.0
	DefaultMean = 3.8
)

// Set-level issue codes carried by Output.SetIssues.
const (
	IssueMissingNegative   = "missing_negative"
	IssueMissingEdge       = "missing_edge"
	IssueNFRNotMeasurable  = "nfr_not_measurable"
	IssueVaguePhrase       = "vague_phrase"
	IssueMeanBelowMark     = "mean_below_threshold"
	IssueNoCountableACs    = "no_countable_acs"
	proposedTag            = "proposed"
	declinedTag            = "declined"
	dimensions             = 5
	maxProposedNewACs      = 5
	vagueCap               = 2
	missingCoverageCeiling = 2
)

// DefaultACRegex is the shape every written AC line must have, the same default
// as the S01 gate: `AC-n`, an optional (proposed) or (declined) tag, then Given, when, then.
var DefaultACRegex = regexp.MustCompile(`(?is)^AC-\d+\s*(\((proposed|declined)\))?\s*[:.]?\s*given .+ when .+ then .+`)

var (
	acPrefix = regexp.MustCompile(`(?is)^\s*AC-\d+\s*(?:\([^)]*\)\s*)*(?:\[[^\]]*\]\s*)?[:.]?\s*`)
	// proposedPrefix also removes the "(proposed)" tag a model may repeat.
	proposedPrefix = regexp.MustCompile(`(?i)^\s*\(proposed\)\s*`)
	vaguePhrase    = regexp.MustCompile(`(?i)\b(works? correctly|works? as expected|behaves? (correctly|as expected)|works? properly|is handled properly)\b`)
	negativeText   = regexp.MustCompile(`(?i)\b(invalid|reject(s|ed)?|refus(e|es|ed)|denied|forbidden|unauthori[sz]ed|not allowed|malformed|missing|without|fails?|failure|error)\b|\b4\d\d\b`)
	edgeText       = regexp.MustCompile(`(?i)\b(empty|zero|boundary|exactly|maximum|minimum|at most|at least|duplicate|concurrent|timeout|unicode|too (long|large)|more than|fewer than|only one)\b|[≥≤]`)
	numberUnit     = regexp.MustCompile(`(?i)\d+(\.\d+)?\s*(ms|milliseconds?|s|sec|seconds?|min|minutes?|%|percent|rps|req/s|requests?|mb|gb|kb|bytes?|tokens?|users?|errors?)\b`)
	timeUnit       = regexp.MustCompile(`(?i)\d\s*(ms|milliseconds?|s|sec|seconds?|min|minutes?)\b`)
	percentile     = regexp.MustCompile(`(?i)\b(p\d{2}(\.\d+)?|median|percentile)\b`)
)

// textHash is the key of the stored assessment of an AC: the sha256 of its
// text with whitespace collapsed.
func textHash(text string) string {
	sum := sha256.Sum256([]byte(strings.Join(strings.Fields(text), " ")))
	return hex.EncodeToString(sum[:])
}

// countable reports whether an AC takes part in scoring: proposed and declined
// criteria are not countable, the same rule as the S01 gate.
func countable(ac common.AcceptanceCriterion) bool {
	for _, t := range ac.Tags {
		switch strings.ToLower(t) {
		case proposedTag, declinedTag:
			return false
		}
	}
	return true
}

// acNumber returns the n of AC-n.
func acNumber(ac common.AcceptanceCriterion) int {
	if ac.Number > 0 {
		return ac.Number
	}
	n, _ := strconv.Atoi(strings.TrimPrefix(strings.ToUpper(ac.ID), "AC-"))
	return n
}

// nextACNumber is max(existing)+1 over every AC of the ticket, proposed and
// declined ones included, so a number is never reused.
func nextACNumber(acs []common.AcceptanceCriterion) int {
	hi := 0
	for _, ac := range acs {
		hi = max(hi, acNumber(ac))
	}
	return hi + 1
}

// bodyOf strips an "AC-n (tags) [kind]:" prefix from a line.
func bodyOf(s string) string {
	return strings.TrimSpace(acPrefix.ReplaceAllString(s, ""))
}

// rewriteLine renders a rewrite body as the paste-ready line "AC-n: body".
func rewriteLine(id, body string) string {
	return id + ": " + bodyOf(body)
}

// proposedLine renders a proposed criterion as "AC-n: (proposed) body".
func proposedLine(n int, body string) string {
	body = proposedPrefix.ReplaceAllString(bodyOf(body), "")
	return fmt.Sprintf("AC-%d: (proposed) %s", n, strings.TrimSpace(body))
}

// kindOf returns the effective kind of an AC: its explicit kind when it is not
// the default happy, else a tag, else a reading of the text.
func kindOf(ac common.AcceptanceCriterion) common.AcKind {
	if ac.Kind != "" && ac.Kind != common.AcKindHappy {
		return ac.Kind
	}
	for _, t := range ac.Tags {
		switch k := common.AcKind(strings.ToLower(t)); k {
		case common.AcKindNegative, common.AcKindEdge, common.AcKindNfr:
			return k
		}
	}
	switch {
	case negativeText.MatchString(ac.Text):
		return common.AcKindNegative
	case edgeText.MatchString(ac.Text):
		return common.AcKindEdge
	}
	return common.AcKindHappy
}

// normalizeKind maps a model's proposal kind to a kind of schemas/stage-S02.json:
// a security proposal is a negative case, an accessibility proposal a non-functional one.
func normalizeKind(k string) (common.AcKind, bool) {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "negative", "security":
		return common.AcKindNegative, true
	case "edge":
		return common.AcKindEdge, true
	case "nfr", "a11y":
		return common.AcKindNfr, true
	}
	return "", false
}

// setCheck is the deterministic part of the set-level judgement.
type setCheck struct {
	issues     []string
	vagueACs   map[string]bool
	needNeg    bool
	needEdge   bool
	nfrUnclear bool
}

// checkSet reads the countable ACs and NFRs of a ticket. A set that describes
// behaviour (at least one happy criterion) needs a negative and an edge case, every
// NFR needs a number with a unit (and a percentile for a duration), and no
// criterion may say "works correctly".
func checkSet(acs []common.AcceptanceCriterion, nfrs []common.NFR) setCheck {
	sc := setCheck{vagueACs: map[string]bool{}}
	var happy, neg, edge bool
	for _, ac := range acs {
		switch kindOf(ac) {
		case common.AcKindNegative:
			neg = true
		case common.AcKindEdge:
			edge = true
		case common.AcKindNfr:
			if !measurable(ac.Text) {
				sc.nfrUnclear = true
			}
		default:
			happy = true
		}
		if vaguePhrase.MatchString(ac.Text) {
			sc.vagueACs[ac.ID] = true
		}
	}
	for _, n := range nfrs {
		if !measurable(n.Text) {
			sc.nfrUnclear = true
		}
	}
	sc.needNeg, sc.needEdge = happy && !neg, happy && !edge
	if sc.needNeg {
		sc.issues = append(sc.issues, IssueMissingNegative)
	}
	if sc.needEdge {
		sc.issues = append(sc.issues, IssueMissingEdge)
	}
	if sc.nfrUnclear {
		sc.issues = append(sc.issues, IssueNFRNotMeasurable)
	}
	return sc
}

// measurable reports whether a requirement carries a number with a unit and,
// when the unit is a duration, a percentile.
func measurable(text string) bool {
	if !numberUnit.MatchString(text) {
		return false
	}
	return !timeUnit.MatchString(text) || percentile.MatchString(text)
}

// Thresholds are the S02 pass marks.
type Thresholds common.ACSufficiencyThresholds

func (t Thresholds) orDefault() Thresholds {
	if t.Min == 0 && t.Mean == 0 {
		return Thresholds{Min: DefaultMin, Mean: DefaultMean}
	}
	return t
}

// dims lists the five scores in rubric order with their names.
func dims(s common.AcScores) [dimensions]struct {
	name  string
	score int
} {
	return [dimensions]struct {
		name  string
		score int
	}{{"unambiguous", s.Unambiguous}, {"observable", s.Observable}, {"bounded", s.Bounded}, {"coverage", s.Coverage}, {"measurable", s.Measurable}}
}

// failing names the dimensions of s below min.
func failing(s common.AcScores, min float64) []string {
	var out []string
	for _, d := range dims(s) {
		if float64(d.score) < min {
			out = append(out, d.name)
		}
	}
	return out
}

// meanOf is the mean of every dimension of every item.
func meanOf(items []common.AcAssessmentItem) float64 {
	if len(items) == 0 {
		return 0
	}
	var sum int
	for _, it := range items {
		for _, d := range dims(it.Scores) {
			sum += d.score
		}
	}
	return float64(sum) / float64(len(items)*dimensions)
}

// Passes applies the rule: every dimension of every item is at least th.Min and
// the mean is at least th.Mean.
func Passes(items []common.AcAssessmentItem, th Thresholds) bool {
	if len(items) == 0 {
		return false
	}
	for _, it := range items {
		if len(failing(it.Scores, th.Min)) > 0 {
			return false
		}
	}
	return meanOf(items) >= th.Mean
}

func clamp(n int) int { return min(max(n, 0), 5) }
