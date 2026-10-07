package compile

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Lint rule codes. Errors fail the template; warnings are advice.
const (
	CodeNoTests              = "no_tests"
	CodeTestNameRequired     = "test_name_required"
	CodeDuplicateTestName    = "duplicate_test_name"
	CodeUnknownSource        = "unknown_source"
	CodeBadLocation          = "bad_location"
	CodeValueTypeRequired    = "value_type_required"
	CodeInvalidValueType     = "invalid_value_type"
	CodeUnknownOperation     = "unknown_operation"
	CodeOperationNotAllowed  = "operation_not_allowed"
	CodeNoNumericNotEqual    = "no_numeric_not_equal"
	CodeExpectedNotNumeric   = "expected_not_numeric"
	CodeExpectedNotBool      = "expected_not_bool"
	CodeBadRange             = "bad_range"
	CodeBadRegex             = "bad_regex"
	CodeExpectedRequired     = "expected_required"
	CodeASREquality          = "asr_equality"
	CodeNumberNotContiguous  = "number_not_contiguous"
	CodeRouteScoringDisabled = "route_scoring_disabled"
	CodeRegistryInvalid      = "registry_invalid"
	CodeOperationRequired    = "operation_required"
	CodeLocationUnknown      = "location_unknown"
	CodeRouteScoringUnknown  = "route_scoring_unknown"
	CodeAudioLengthFraction  = "audio_length_fractional"
	CodeSampleInvalid        = "sample_invalid"
	CodeSourceAmbiguous      = "source_ambiguous"
	CodeToleranceIgnored     = "tolerance_ignored"
)

// Finding is one lint result.
type Finding struct {
	Code    string `json:"code"`
	Test    string `json:"test,omitempty"`
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
}

// String renders the finding as "code: message (hint)".
func (f Finding) String() string {
	s := f.Code + ": "
	if f.Test != "" {
		s += f.Test + ": "
	}
	s += f.Message
	if f.Hint != "" {
		s += " (" + f.Hint + ")"
	}
	return s
}

// Unexpressible is an expectation no registered source can carry. Request is
// the text to send the E2E owners to add the output.
type Unexpressible struct {
	Expectation string   `json:"expectation"`
	ACIDs       []string `json:"acIds,omitempty"`
	Reason      string   `json:"reason"`
	Request     string   `json:"request"`
}

// LintReport is the verdict on a template.
type LintReport struct {
	Errors        []Finding       `json:"errors,omitempty"`
	Warnings      []Finding       `json:"warnings,omitempty"`
	Unexpressible []Unexpressible `json:"unexpressible,omitempty"`
}

// OK reports whether the report holds no error.
func (r LintReport) OK() bool { return len(r.Errors) == 0 }

// Has reports whether an error or warning with the code exists.
func (r LintReport) Has(code string) bool {
	return slices.ContainsFunc(r.Errors, func(f Finding) bool { return f.Code == code }) ||
		slices.ContainsFunc(r.Warnings, func(f Finding) bool { return f.Code == code })
}

// ErrorsFor returns the errors with the code.
func (r LintReport) ErrorsFor(code string) []Finding {
	var out []Finding
	for _, f := range r.Errors {
		if f.Code == code {
			out = append(out, f)
		}
	}
	return out
}

func (r *LintReport) errorf(code, test, hint, format string, args ...any) {
	r.Errors = append(r.Errors, Finding{Code: code, Test: test, Message: fmt.Sprintf(format, args...), Hint: hint})
}

func (r *LintReport) warnf(code, test, hint, format string, args ...any) {
	r.Warnings = append(r.Warnings, Finding{Code: code, Test: test, Message: fmt.Sprintf(format, args...), Hint: hint})
}

var (
	numericTypes = []string{"int", "int32", "int64"}
	valueTypes   = []string{"int", "int32", "int64", "string", "bool"}

	numericOps = []string{OpIsNull, OpNotNull, OpEqual, OpLess, OpGreater, OpLessEqual, OpGreaterEqual, OpRange}
	stringOps  = []string{OpIsNull, OpNotNull, OpEqual, OpNotEqual, OpContains, OpNotContains, OpContainsI, OpNotContainsI, OpContainsAnyI, OpRegexMatch}
	boolOps    = []string{OpIsNull, OpNotNull, OpEqual}

	numberRe = regexp.MustCompile(`^\s*\d[\d\s.,:/\-]*\d\s*[%$]?\s*$`)
	brokenRe = regexp.MustCompile(`\d\s+[.,:/\-]|[.,:/\-]\s+\d`)
)

// allOps is the DSL vocabulary in the order the specification lists it.
var allOps = []string{
	OpIsNull, OpNotNull, OpEqual, OpNotEqual, OpLess, OpGreater, OpLessEqual, OpGreaterEqual,
	OpRange, OpContains, OpNotContains, OpContainsI, OpNotContainsI, OpContainsAnyI, OpRegexMatch,
}

// canonicalOp maps an operation written in any case to the DSL spelling.
func canonicalOp(op string) (string, bool) {
	op = strings.TrimSpace(op)
	for _, c := range allOps {
		if strings.EqualFold(c, op) {
			return c, true
		}
	}
	return op, false
}

func isNullOp(op string) bool { return op == OpIsNull || op == OpNotNull }

func opsFor(valueType string) []string {
	switch {
	case slices.Contains(numericTypes, valueType):
		return numericOps
	case valueType == "string":
		return stringOps
	case valueType == "bool":
		return boolOps
	}
	return nil
}

// Lint checks a template against the twoway DSL and the registry. Route
// features, when known (WithRoute), decide whether the registry's required
// objects exist for the route; samples (WithSamples) let a path that is not
// well known still pass.
func Lint(t Template, reg Registry, opts ...Option) LintReport {
	o := applyOptions(opts)
	var r LintReport
	for _, p := range reg.Validate() {
		r.errorf(CodeRegistryInvalid, "", "", "artifact registry: %s", p)
	}
	if len(t.Tests) == 0 {
		r.errorf(CodeNoTests, "", "", "the template has no tests")
	}
	if t.AudioLength != math.Trunc(t.AudioLength) {
		r.warnf(CodeAudioLengthFraction, "", "round the audio length up to whole seconds when the template is written for twoway",
			"audioLength %v is not a whole number of seconds and twoway reads an integer", t.AudioLength)
	}
	samples := o.decodeSamples(&r)
	seen := map[string]bool{}
	for _, tc := range t.Tests {
		lintTest(&r, tc, reg, samples, seen)
	}
	lintRoute(&r, reg, o)
	return r
}

func lintTest(r *LintReport, tc Test, reg Registry, samples map[string]any, seen map[string]bool) {
	name := tc.Name
	switch {
	case strings.TrimSpace(name) == "":
		r.errorf(CodeTestNameRequired, "", "give every test a unique name; it becomes the gotest case name", "a test has no name (location %q)", tc.Location)
	case seen[name]:
		r.errorf(CodeDuplicateTestName, name, "rename one of them", "test name %q is used more than once", name)
	}
	seen[name] = true

	art, known := reg.Lookup(tc.Source)
	if !known {
		r.errorf(CodeUnknownSource, name, "register the source as an artifact row, or drop the test", "source %q is not in the artifact registry", tc.Source)
	}
	locationOK := true
	if _, err := parseLocation(tc.Location); err != nil {
		locationOK = false
		r.errorf(CodeBadLocation, name, "", "location %q: %v", tc.Location, err)
	}
	if known && locationOK {
		lintLocation(r, tc, art, samples)
	}
	lintOperation(r, tc)
	if tc.Source == SourceTranscript && leaf(tc.Location) == "text" && tc.Operation == OpEqual {
		r.errorf(CodeASREquality, name,
			fmt.Sprintf("ASR output varies between runs; assert ContainsAnyI with alternates (for example %q) or ContainsI on a short stable phrase", tc.Expected+"|<variant>"),
			"exact equality on recognised text is not stable")
	}
	if tc.Source == SourceTranscript {
		lintNumber(r, tc)
	}
}

func lintLocation(r *LintReport, tc Test, art Artifact, samples map[string]any) {
	if art.knows(tc.Location) {
		return
	}
	if sample, ok := samples[tc.Source]; ok {
		segs, _ := parseLocation(tc.Location)
		if resolves(sample, segs) {
			return
		}
	}
	r.warnf(CodeLocationUnknown, tc.Name, "check the path against the registry's wellKnownPaths or add it there",
		"location %q is not a well-known path of %s and no sample artifact has it", tc.Location, tc.Source)
}

func lintOperation(r *LintReport, tc Test) {
	name := tc.Name
	if _, ok := canonicalOp(tc.Operation); !ok || !slices.Contains(allOps, tc.Operation) {
		hint := "operations: " + strings.Join(allOps, " ")
		if c, ok := canonicalOp(tc.Operation); ok {
			hint = fmt.Sprintf("write it as %s", c)
		}
		r.errorf(CodeUnknownOperation, name, hint, "operation %q is not part of the DSL", tc.Operation)
		return
	}
	vt := tc.ValueType
	if vt == "" {
		if !isNullOp(tc.Operation) {
			r.errorf(CodeValueTypeRequired, name, "set valueType to int, int32, int64, string or bool", "valueType is required for operation %s", tc.Operation)
		}
		return
	}
	if !slices.Contains(valueTypes, vt) {
		r.errorf(CodeInvalidValueType, name, "use int, int32, int64, string or bool", "valueType %q is not part of the DSL", vt)
		return
	}
	allowed := opsFor(vt)
	if !slices.Contains(allowed, tc.Operation) {
		if tc.Operation == OpNotEqual && slices.Contains(numericTypes, vt) {
			r.errorf(CodeNoNumericNotEqual, name,
				`twoway has no numeric !=; assert the values you accept with Range("min,max") or "=", or use < or > when the value is a boundary (two tests, one per side, when both bounds matter)`,
				"numeric != on %s is not implemented by twoway", tc.Location)
			return
		}
		r.errorf(CodeOperationNotAllowed, name, "allowed for "+vt+": "+strings.Join(allowed, " "), "operation %s is not defined for valueType %s", tc.Operation, vt)
		return
	}
	lintExpected(r, tc)
}

func lintExpected(r *LintReport, tc Test) {
	name, vt, exp := tc.Name, tc.ValueType, tc.Expected
	switch {
	case isNullOp(tc.Operation):
	case slices.Contains(numericTypes, vt) && tc.Operation == OpRange:
		lo, hi, ok := strings.Cut(exp, ",")
		a, errA := strconv.ParseInt(strings.TrimSpace(lo), 10, 64)
		b, errB := strconv.ParseInt(strings.TrimSpace(hi), 10, 64)
		switch {
		case !ok || errA != nil || errB != nil:
			r.errorf(CodeBadRange, name, `write the range as "min,max"`, "expected %q is not a range of two integers", exp)
		case a > b:
			r.errorf(CodeBadRange, name, "put the smaller number first", "range %q has min above max", exp)
		}
	case slices.Contains(numericTypes, vt):
		bits := 64
		if vt == "int32" {
			bits = 32
		}
		if _, err := strconv.ParseInt(strings.TrimSpace(exp), 10, bits); err != nil {
			r.errorf(CodeExpectedNotNumeric, name, "", "expected %q is not a %s", exp, vt)
		}
	case vt == "bool":
		if exp != "true" && exp != "false" {
			r.errorf(CodeExpectedNotBool, name, `use "true" or "false"`, "expected %q is not a bool", exp)
		}
	case vt == "string":
		lintStringExpected(r, tc)
	}
}

func lintStringExpected(r *LintReport, tc Test) {
	switch tc.Operation {
	case OpRegexMatch:
		if _, err := regexp.Compile(tc.Expected); err != nil {
			r.errorf(CodeBadRegex, tc.Name, "twoway uses Go regexp syntax", "expected is not a valid regular expression: %v", err)
		}
	case OpContainsAnyI:
		if !slices.ContainsFunc(strings.Split(tc.Expected, "|"), func(s string) bool { return s != "" }) {
			r.errorf(CodeExpectedRequired, tc.Name, `write the alternatives as "a|b|c"`, "ContainsAnyI has no alternative")
		}
	case OpContains, OpNotContains, OpContainsI, OpNotContainsI:
		if tc.Expected == "" {
			r.errorf(CodeExpectedRequired, tc.Name, "", "%s needs a non-empty expected string", tc.Operation)
		}
	}
}

func lintNumber(r *LintReport, tc Test) {
	switch tc.Operation {
	case OpContains, OpContainsI, OpNotContains, OpNotContainsI, OpContainsAnyI:
	default:
		return
	}
	for _, alt := range strings.Split(tc.Expected, "|") {
		if numberRe.MatchString(alt) && brokenRe.MatchString(alt) {
			r.errorf(CodeNumberNotContiguous, tc.Name,
				fmt.Sprintf("assert the number as one string with no spaces around its punctuation, for example %q", compactNumber(alt)),
				"number %q is split by spaces; the recogniser emits it contiguously", strings.TrimSpace(alt))
		}
	}
}

func compactNumber(s string) string {
	return strings.Join(strings.Fields(s), "")
}

func lintRoute(r *LintReport, reg Registry, o options) {
	for _, a := range reg {
		if !a.Required || a.RequiresFeature == "" {
			continue
		}
		switch {
		case !o.routeKnown:
			r.warnf(CodeRouteScoringUnknown, "", "pass the route's features so the linter can check it",
				"the %s object needs the route feature %s and the route's features are unknown", a.Source, a.RequiresFeature)
		case !slices.Contains(o.routeFeatures, a.RequiresFeature):
			r.errorf(CodeRouteScoringDisabled, "",
				"enable "+a.RequiresFeature+" on the route (twoway loads the "+a.Source+" object for every full test)",
				"the route does not enable %s, so the %s object is missing and templateload fails", a.RequiresFeature, a.Source)
		}
	}
}
