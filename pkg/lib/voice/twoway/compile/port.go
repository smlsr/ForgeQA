package compile

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Compiler implements ports.TwowayCompiler with Compile and Lint.
type Compiler struct{ opts []Option }

var _ ports.TwowayCompiler = (*Compiler)(nil)

// NewCompiler returns a compiler that passes opts (route features, samples,
// run) to every Compile call.
func NewCompiler(opts ...Option) *Compiler { return &Compiler{opts: opts} }

// Compile implements ports.TwowayCompiler. The registry rows the port carries
// have a name and paths only; lint findings come back as "code: message (hint)"
// and unexpressible expectations as "<expectation>: <request>".
func (c *Compiler) Compile(ctx context.Context, s common.VoiceScenario, meta common.WavMeta, registry []common.ArtifactSource) (common.TwowayTemplate, common.LintReport, error) {
	if err := ctx.Err(); err != nil {
		return common.TwowayTemplate{}, common.LintReport{}, fmt.Errorf("compile twoway template %s: %w", s.ID, err)
	}
	tpl, report := Compile(fromVoiceScenario(s), meta, FromPort(registry), c.opts...)
	for _, e := range s.Expectations {
		if e.Tolerance > 0 {
			report.Warnings = append(report.Warnings, Finding{
				Code: CodeToleranceIgnored, Message: fmt.Sprintf("tolerance %v on %s %s is not applied; twoway has no tolerance", e.Tolerance, e.Source, e.Location),
				Hint: "widen the expectation with Range or < and > instead",
			})
		}
	}
	return toPortTemplate(tpl), toPortReport(report), nil
}

func fromVoiceScenario(s common.VoiceScenario) Scenario {
	out := Scenario{ID: s.ID, Name: s.Name, Description: "scenario " + s.ID, ACIDs: s.ACIDs, Route: s.Route}
	if s.Languages != nil {
		out.Languages = &Languages{Caller: s.Languages.Caller, Agent: s.Languages.Agent}
	}
	for _, e := range s.Expectations {
		x := Expectation{Source: e.Source, Location: e.Location, Operation: e.Op, Expected: rawString(e.Expected)}
		if e.ACID != "" {
			x.ACIDs = []string{e.ACID}
		}
		out.Expectations = append(out.Expectations, x)
	}
	return out
}

func rawString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return strings.TrimSpace(string(raw))
}

func toPortTemplate(t Template) common.TwowayTemplate {
	out := common.TwowayTemplate{
		Name: t.Name, Description: t.Description, AudioFilename: t.AudioFilename,
		AudioLength: t.AudioLength, AudioPackets: t.AudioPackets,
	}
	for _, tc := range t.Tests {
		exp, _ := json.Marshal(tc.Expected)
		out.Tests = append(out.Tests, common.TwowayTest{
			Name: tc.Name, Source: tc.Source, Location: tc.Location, ValueType: tc.ValueType, Operation: tc.Operation, Expected: exp,
		})
	}
	if t.Forge != nil {
		out.Forge = &common.TwowayForge{ScenarioID: t.Forge.ScenarioID, RunID: t.Forge.RunID, ACMap: map[string]string{}}
		for _, m := range t.Forge.ACMap {
			out.Forge.ACMap[m.TestName] = strings.Join(m.ACIDs, ",")
		}
	}
	return out
}

func toPortReport(r LintReport) common.LintReport {
	var out common.LintReport
	for _, f := range r.Errors {
		out.Errors = append(out.Errors, f.String())
	}
	for _, f := range r.Warnings {
		out.Warnings = append(out.Warnings, f.String())
	}
	for _, u := range r.Unexpressible {
		out.Unexpressible = append(out.Unexpressible, u.Expectation+": "+u.Request)
	}
	return out
}
