package compile

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

type options struct {
	routeKnown    bool
	routeFeatures []string
	samples       map[string][]byte
	runID         string
	generatedAt   time.Time
}

// Option tunes Compile and Lint.
type Option func(*options)

// WithRoute tells the linter which features the route has enabled. Without it
// the route is unknown and the linter only warns.
func WithRoute(features ...string) Option {
	return func(o *options) {
		o.routeKnown = true
		o.routeFeatures = slices.Clone(features)
	}
}

// WithSamples gives the linter one example object per source. A location that
// is not well known still passes when the sample for its source has it.
func WithSamples(samples map[string][]byte) Option {
	return func(o *options) { o.samples = samples }
}

// WithRun records the run that produced the template in its forge block.
func WithRun(runID string, at time.Time) Option {
	return func(o *options) {
		o.runID = runID
		o.generatedAt = at
	}
}

func applyOptions(opts []Option) options {
	var o options
	for _, fn := range opts {
		fn(&o)
	}
	return o
}

func (o options) decodeSamples(r *LintReport) map[string]any {
	out := make(map[string]any, len(o.samples))
	for src, raw := range o.samples {
		v, err := decodeSample(raw)
		if err != nil {
			r.warnf(CodeSampleInvalid, "", "", "the sample for %s is not valid JSON: %v", src, err)
			continue
		}
		out[src] = v
	}
	return out
}

const maxRTPBaseline = 1000

var nonWordRe = regexp.MustCompile(`[^A-Za-z0-9]+`)

// Compile maps a scenario onto a twoway template.
//
// The template starts with the call-health tests (legs, RTP received, caller
// hangup, agent flag, caller ASR errors) unless the scenario opts out, then
// holds one test per expressible expectation in order. An expectation whose
// source is missing from the registry, or whose location no registered source
// has, is left out and reported as unexpressible. The returned report is the
// result of Lint plus what Compile itself found.
func Compile(s Scenario, wav common.WavMeta, reg Registry, opts ...Option) (Template, LintReport) {
	o := applyOptions(opts)
	tpl := Template{
		Name:          s.Name,
		Description:   s.Description,
		AudioFilename: wav.Filename,
		AudioLength:   wav.LengthSec,
		AudioPackets:  wav.Packets,
		Participants:  participants(s.Languages),
		Forge:         &Forge{ScenarioID: s.ID, TicketKey: s.TicketKey, RunID: o.runID, DSLVersion: DSLVersion},
	}
	if !o.generatedAt.IsZero() {
		tpl.Forge.GeneratedAt = o.generatedAt.UTC().Format(time.RFC3339)
	}
	var pre LintReport
	used := map[string]bool{}
	add := func(t Test, acIDs []string) {
		tpl.Tests = append(tpl.Tests, t)
		used[t.Name] = true
		if len(acIDs) > 0 {
			tpl.Forge.ACMap = append(tpl.Forge.ACMap, ACMapEntry{TestName: t.Name, ACIDs: slices.Clone(acIDs)})
		}
	}
	if !s.NoBaseline {
		if _, ok := reg.Lookup(SourceStats); ok {
			for _, t := range baseline(wav.Packets) {
				add(t, nil)
			}
		}
	}
	for i, e := range s.Expectations {
		t, ok := expectationTest(&pre, &tpl, e, i, reg, used)
		if ok {
			add(t, e.ACIDs)
		}
	}
	report := Lint(tpl, reg, opts...)
	report.Errors = append(pre.Errors, report.Errors...)
	report.Warnings = append(pre.Warnings, report.Warnings...)
	report.Unexpressible = pre.Unexpressible
	return tpl, report
}

func participants(l *Languages) []Participant {
	if l == nil {
		return nil
	}
	return []Participant{{Role: "caller", Language: l.Caller}, {Role: "agent", Language: l.Agent}}
}

func baseline(packets int) []Test {
	rtp := maxRTPBaseline
	if packets > 0 && packets < rtp {
		rtp = packets
	}
	const client, server = "sessions[{APP.ClientCID}].", "sessions[{APP.ServerCID}]."
	return []Test{
		{Name: "LegsCheck", Source: SourceStats, Location: "legs", ValueType: "int", Operation: OpEqual, Expected: "2"},
		{Name: "RTP_RXCheck", Source: SourceStats, Location: client + "telephony.rtp_rx", ValueType: "int", Operation: OpGreaterEqual, Expected: strconv.Itoa(rtp)},
		{Name: "Caller_Hangup_RX", Source: SourceStats, Location: client + "telephony.bye_rx", ValueType: "bool", Operation: OpEqual, Expected: "true"},
		{Name: "Agent_IsAgent_Verify", Source: SourceStats, Location: server + "telephony.is_agent", ValueType: "bool", Operation: OpEqual, Expected: "true"},
		{Name: "ASR_NoErrors_Caller", Source: SourceStats, Location: client + "asr_errors", ValueType: "int", Operation: OpEqual, Expected: "0"},
	}
}

// expectationTest builds the test of one expectation, or records why it has
// none. The bool is false when nothing is added to the template.
func expectationTest(r *LintReport, tpl *Template, e Expectation, i int, reg Registry, used map[string]bool) (Test, bool) {
	label := describe(e, i)
	source := strings.ToUpper(strings.TrimSpace(e.Source))
	location := strings.TrimSpace(e.Location)
	if source == "" && location != "" {
		cands := reg.infer(location)
		if len(cands) > 0 {
			source = cands[0]
		}
		if len(cands) > 1 {
			r.warnf(CodeSourceAmbiguous, e.Name, "set source on the expectation",
				"location %q exists in %s; %s was used", location, strings.Join(cands, ", "), source)
		}
	}
	art, known := reg.Lookup(source)
	if !known {
		r.Unexpressible = append(r.Unexpressible, unexpressible(e, label, source, location))
		return Test{}, false
	}
	op, _ := canonicalOp(e.Operation)
	if op == "" {
		r.errorf(CodeOperationRequired, e.Name, "set an operation such as = or ContainsAnyI", "expectation %s has no operation and was left out", label)
		return Test{}, false
	}
	name := e.Name
	if name == "" {
		name = uniqueName(derivedName(e, source, location), used)
	}
	vt := e.ValueType
	if vt == "" {
		vt = inferValueType(art, location, op, e.Expected)
	}
	return Test{Name: name, Source: source, Location: location, ValueType: vt, Operation: op, Expected: e.Expected}, true
}

func describe(e Expectation, i int) string {
	switch {
	case e.Text != "":
		return e.Text
	case e.Name != "":
		return e.Name
	case e.Location != "":
		return strings.TrimSpace(e.Source + " " + e.Location + " " + e.Operation + " " + e.Expected)
	}
	return fmt.Sprintf("expectation %d", i+1)
}

func derivedName(e Expectation, source, location string) string {
	parts := make([]string, 0, 3)
	if len(e.ACIDs) > 0 {
		parts = append(parts, strings.ReplaceAll(e.ACIDs[0], "-", ""))
	}
	parts = append(parts, strings.ToLower(source))
	if l := leaf(location); l != "" {
		parts = append(parts, l)
	}
	return nonWordRe.ReplaceAllString(strings.Join(parts, "_"), "_")
}

func uniqueName(base string, used map[string]bool) string {
	name := base
	for n := 2; used[name]; n++ {
		name = base + "_" + strconv.Itoa(n)
	}
	return name
}

// inferValueType takes the type from the registry's field map, then from the
// operation, then from the expected value.
func inferValueType(art Artifact, location, op, expected string) string {
	if vt := art.valueTypeOf(location); vt != "" {
		return vt
	}
	switch op {
	case OpRange, OpLess, OpGreater, OpLessEqual, OpGreaterEqual:
		return "int"
	case OpContains, OpNotContains, OpContainsI, OpNotContainsI, OpContainsAnyI, OpRegexMatch:
		return "string"
	case OpIsNull, OpNotNull:
		return ""
	}
	if expected == "true" || expected == "false" {
		return "bool"
	}
	if _, err := strconv.ParseInt(expected, 10, 64); err == nil {
		return "int"
	}
	return "string"
}

func unexpressible(e Expectation, label, source, location string) Unexpressible {
	reason := "no registered artifact source carries it"
	switch {
	case source != "":
		reason = fmt.Sprintf("source %s is not in the artifact registry", source)
	case location != "":
		reason = fmt.Sprintf("no registered artifact has the path %s", location)
	}
	return Unexpressible{Expectation: label, ACIDs: slices.Clone(e.ACIDs), Reason: reason, Request: outputRequest(e, label, source, location)}
}

// outputRequest is the text a person sends the E2E owners. It proposes the
// object name and the registry row, so adding the output is one registry entry.
func outputRequest(e Expectation, label, source, location string) string {
	slug := strings.Trim(nonWordRe.ReplaceAllString(strings.ToLower(firstNonEmpty(source, label)), "_"), "_")
	if slug == "" {
		slug = "output"
	}
	suffix := "_" + slug + ".json"
	path := firstNonEmpty(location, "<path to the value>")
	acs := ""
	if len(e.ACIDs) > 0 {
		acs = " (" + strings.Join(e.ACIDs, ", ") + ")"
	}
	return fmt.Sprintf("Add output to E2E: no artifact can carry %q%s. Write it as a new object <tid>%s next to the transcript, stats, qa and score objects, "+
		"then register one artifact row {source: %s, objectSuffix: %s, wellKnownPaths: [%s]}. No compiler change is needed.",
		label, acs, suffix, strings.ToUpper(slug), suffix, path)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
