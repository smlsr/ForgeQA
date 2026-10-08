package scenario

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/text/language"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Issue is one problem found by Validate. Path names the field, for example
// turns[2].startMs.
type Issue struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (i Issue) String() string { return i.Path + ": " + i.Message }

// Report is the result of Validate.
type Report struct {
	Errors   []Issue `json:"errors,omitempty"`
	Warnings []Issue `json:"warnings,omitempty"`
}

// OK reports whether the scenario has no errors. Warnings do not fail it.
func (r Report) OK() bool { return len(r.Errors) == 0 }

// Err returns an error listing every error, or nil.
func (r Report) Err() error {
	if r.OK() {
		return nil
	}
	lines := make([]string, len(r.Errors))
	for i, e := range r.Errors {
		lines[i] = e.String()
	}
	return errors.New("scenario: invalid: " + strings.Join(lines, "; "))
}

func (r *Report) errorf(path, format string, args ...any) {
	r.Errors = append(r.Errors, Issue{Path: path, Message: fmt.Sprintf(format, args...)})
}

func (r *Report) warnf(path, format string, args ...any) {
	r.Warnings = append(r.Warnings, Issue{Path: path, Message: fmt.Sprintf(format, args...)})
}

var (
	langShape  = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
	dtmfDigit  = regexp.MustCompile(`^[0-9A-D*#]$`)
	rangeShape = regexp.MustCompile(`^\s*-?\d+(\.\d+)?\s*,\s*-?\d+(\.\d+)?\s*$`)
)

// Operations of the twoway template DSL (FORGEQA/spec/VOICE-TWOWAY.md).
const (
	opIsNull      = "ISNULL"
	opNotNull     = "NOTNULL"
	opEq          = "="
	opNe          = "!="
	opLt          = "<"
	opGt          = ">"
	opLe          = "<="
	opGe          = ">="
	opRange       = "Range"
	opContains    = "Contains"
	opNotContains = "NotContains"
	opContainsI   = "ContainsI"
	opNotContI    = "NotContainsI"
	opContainsAny = "ContainsAnyI"
	opRegex       = "RegexMatch"
)

var allOps = []string{opIsNull, opNotNull, opEq, opNe, opLt, opGt, opLe, opGe, opRange,
	opContains, opNotContains, opContainsI, opNotContI, opContainsAny, opRegex}

var numericOnlyOps = map[string]bool{opLt: true, opGt: true, opLe: true, opGe: true, opRange: true}

var stringOps = map[string]bool{opContains: true, opNotContains: true, opContainsI: true,
	opNotContI: true, opContainsAny: true, opRegex: true}

// sourceOps is the operation vocabulary of each artifact source. TRANSCRIPT and
// APP carry text and ids, so numeric comparisons have nothing to compare;
// STATS, QA and SCORE mix counters, booleans and text and accept every operation.
func sourceOps(source string) map[string]bool {
	set := map[string]bool{}
	for _, op := range allOps {
		if (source == "TRANSCRIPT" || source == "APP") && numericOnlyOps[op] {
			continue
		}
		set[op] = true
	}
	return set
}

// OpsFor lists the operations an expectation on source may use.
func OpsFor(source string) []string {
	set := sourceOps(source)
	out := make([]string, 0, len(set))
	for _, op := range allOps {
		if set[op] {
			out = append(out, op)
		}
	}
	return out
}

// ValidLanguage reports whether tag is a BCP-47 language tag with a known language.
func ValidLanguage(tag string) bool {
	if !langShape.MatchString(tag) {
		return false
	}
	_, err := language.Parse(tag)
	return err == nil
}

// primaryLang returns the lower-case language subtag of tag, or "" when tag is not valid.
func primaryLang(tag string) string {
	if !ValidLanguage(tag) {
		return ""
	}
	t, err := language.Parse(tag)
	if err != nil {
		return ""
	}
	base, _ := t.Base()
	return base.String()
}

// ValidateTimeline validates a stored timeline as a draft scenario.
func ValidateTimeline(tl common.VoiceScenario) Report {
	return Validate(VoiceScenario{VoiceScenario: tl, Status: StatusDraft})
}

// Validate checks the rules the JSON schema cannot express. Errors name the
// field as turns[i].field or expectations[i].field. Party alternation problems
// are warnings.
func Validate(s VoiceScenario) Report {
	var r Report
	if strings.TrimSpace(s.Name) == "" {
		r.errorf("name", "name is required")
	}
	switch s.Status {
	case StatusDraft:
		if s.Route == "" {
			r.errorf("route", "a draft scenario needs a route; use status needs_route when none fits")
		}
	case StatusNeedsRoute:
		if s.RouteRequest == nil {
			r.errorf("routeRequest", "a needs_route scenario needs a routeRequest")
		}
	default:
		r.errorf("status", "unknown status %q", s.Status)
	}
	validateLanguages(&r, s)
	validateTurns(&r, s)
	validateExpectations(&r, s)
	validateAgentAssertions(&r, s)
	validateAudio(&r, s)
	return r
}

func validateLanguages(r *Report, s VoiceScenario) {
	if s.Languages == nil {
		return
	}
	if !ValidLanguage(s.Languages.Caller) {
		r.errorf("languages.caller", "%q is not a BCP-47 language tag", s.Languages.Caller)
	}
	if !ValidLanguage(s.Languages.Agent) {
		r.errorf("languages.agent", "%q is not a BCP-47 language tag", s.Languages.Agent)
	}
}

func validateTurns(r *Report, s VoiceScenario) {
	if len(s.Turns) == 0 {
		r.errorf("turns", "at least one turn is required")
		return
	}
	for i, t := range s.Turns {
		at := func(field string) string { return fmt.Sprintf("turns[%d].%s", i, field) }
		switch t.Party {
		case "caller", "agent":
		default:
			r.errorf(at("party"), "party must be caller or agent, got %q", t.Party)
		}
		if !ValidLanguage(t.Lang) {
			r.errorf(at("lang"), "%q is not a BCP-47 language tag", t.Lang)
		} else if want := partyLanguage(s, t.Party); want != "" && primaryLang(t.Lang) != primaryLang(want) {
			r.warnf(at("lang"), "turn language %s differs from the %s language %s", t.Lang, t.Party, want)
		}
		if strings.TrimSpace(t.Text) == "" && strings.TrimSpace(t.SSML) == "" && t.DTMF == "" {
			r.errorf(at("text"), "a turn needs text, ssml or dtmf")
		}
		if t.StartMs < 0 {
			r.errorf(at("startMs"), "startMs must not be negative, got %d", t.StartMs)
		}
		if t.GapMs < 0 {
			r.errorf(at("gapMs"), "gapMs must not be negative, got %d", t.GapMs)
		}
		if t.DTMF != "" {
			for _, c := range t.DTMF {
				if !dtmfDigit.MatchString(string(c)) {
					r.errorf(at("dtmf"), "invalid digit %q; allowed are 0-9, A-D, * and #", string(c))
					break
				}
			}
		}
		if t.Overlap {
			if t.StartMs <= 0 {
				r.errorf(at("startMs"), "an overlap turn needs startMs, the absolute start offset in milliseconds")
			}
			if i == 0 {
				r.errorf(at("overlap"), "the first turn has no earlier turn to overlap")
			}
		}
		if i > 0 && !t.Overlap && t.Party == s.Turns[i-1].Party && (t.Party == "caller" || t.Party == "agent") {
			r.warnf(at("party"), "%s speaks twice in a row; turns normally alternate between caller and agent", t.Party)
		}
	}
}

func partyLanguage(s VoiceScenario, party string) string {
	if s.Languages == nil {
		return ""
	}
	if party == "caller" {
		return s.Languages.Caller
	}
	return s.Languages.Agent
}

func validateExpectations(r *Report, s VoiceScenario) {
	acs := map[string]bool{}
	for _, id := range s.ACIDs {
		acs[id] = true
	}
	for i, e := range s.Expectations {
		at := func(field string) string { return fmt.Sprintf("expectations[%d].%s", i, field) }
		if !isSource(e.Source) {
			r.errorf(at("source"), "source must be APP, TRANSCRIPT, STATS, QA or SCORE, got %q", e.Source)
			continue
		}
		if strings.TrimSpace(e.Location) == "" {
			r.errorf(at("location"), "location is required")
		}
		if !sourceOps(e.Source)[e.Op] {
			r.errorf(at("op"), "operation %q is not valid for source %s; use one of %s", e.Op, e.Source, strings.Join(OpsFor(e.Source), " "))
		} else {
			validateExpected(r, at("expected"), e)
		}
		if e.ACID == "" {
			r.errorf(at("acId"), "acId is required so the expectation traces to a criterion")
		} else if len(acs) > 0 && !acs[e.ACID] {
			r.errorf(at("acId"), "%s is not in acIds", e.ACID)
		}
		if e.Tolerance < 0 {
			r.errorf(at("tolerance"), "tolerance must not be negative")
		}
		if e.Source == "TRANSCRIPT" && e.Op == opEq && isTextLocation(e.Location) {
			r.warnf(at("op"), "ASR text is never exact; use ContainsAnyI with alternates instead of =")
		}
	}
}

func isSource(s string) bool {
	switch s {
	case "APP", "TRANSCRIPT", "STATS", "QA", "SCORE":
		return true
	}
	return false
}

func isTextLocation(loc string) bool {
	return strings.HasSuffix(loc, ".text") || strings.HasSuffix(loc, ".translated")
}

func validateExpected(r *Report, path string, e common.VoiceExpectation) {
	if e.Op == opIsNull || e.Op == opNotNull {
		return
	}
	raw := strings.TrimSpace(string(e.Expected))
	if raw == "" || raw == "null" {
		r.errorf(path, "expected is required for operation %s", e.Op)
		return
	}
	isNumber := json.Unmarshal(e.Expected, new(float64)) == nil
	var str string
	isString := json.Unmarshal(e.Expected, &str) == nil
	switch {
	case e.Op == opNe && isNumber:
		r.errorf(path, "there is no numeric !=; use Range or two tests")
	case e.Op == opRange:
		if !isString || !rangeShape.MatchString(str) {
			r.errorf(path, `Range expects a string "min,max" of two numbers`)
		}
	case stringOps[e.Op] && !isString:
		r.errorf(path, "%s expects a string", e.Op)
	case e.Op == opContainsAny && isString && !strings.Contains(str, "|"):
		r.warnf(path, "ContainsAnyI with a single alternative; separate alternates with |")
	}
}

func validateAgentAssertions(r *Report, s VoiceScenario) {
	for i, a := range s.AgentAssertions {
		at := func(field string) string { return fmt.Sprintf("agentAssertions[%d].%s", i, field) }
		switch a.Kind {
		case "wer", "chrf", "judge", "timing", "trend":
		default:
			r.errorf(at("kind"), "kind must be wer, chrf, judge, timing or trend, got %q", a.Kind)
		}
		if strings.TrimSpace(a.Target) == "" {
			r.errorf(at("target"), "target is required")
		}
		if a.Threshold < 0 {
			r.errorf(at("threshold"), "threshold must not be negative")
		}
		if (a.Kind == "wer" || a.Kind == "chrf") && a.Threshold > 1 {
			r.errorf(at("threshold"), "%s threshold is a ratio from 0 to 1, got %v", a.Kind, a.Threshold)
		}
	}
}

func validateAudio(r *Report, s VoiceScenario) {
	a := s.Audio
	if a == nil {
		return
	}
	if a.SampleRate != 8000 {
		r.errorf("audio.sampleRate", "sampleRate is always 8000, got %d", a.SampleRate)
	}
	if a.Codec != "pcmu" && a.Codec != "pcm16" {
		r.errorf("audio.codec", "codec must be pcmu or pcm16, got %q", a.Codec)
	}
	for _, side := range []struct{ field, ch string }{{"caller", a.Channels.Caller}, {"agent", a.Channels.Agent}} {
		if side.ch != "L" && side.ch != "R" {
			r.errorf("audio.channels."+side.field, "channel must be L or R, got %q", side.ch)
		}
	}
	if a.Channels.Caller == a.Channels.Agent && a.Channels.Caller != "" {
		r.errorf("audio.channels", "caller and agent need different channels, both are %s", a.Channels.Caller)
	}
	if a.LeadInMs < 0 {
		r.errorf("audio.leadInMs", "leadInMs must not be negative")
	}
	if a.HangupOffsetMs < 0 {
		r.errorf("audio.hangupOffsetMs", "hangupOffsetMs must not be negative")
	}
}

// sortedKeys returns the keys of set in order.
func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
