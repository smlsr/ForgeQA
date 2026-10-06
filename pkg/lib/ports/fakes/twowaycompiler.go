package fakes

import (
	"context"
	"encoding/json"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// TwowayCompiler compiles each expectation of a scenario into one string
// test. An expectation whose source is not in the registry is unexpressible and
// is left out; a missing operation and a numeric != are lint errors.
type TwowayCompiler struct{ base }

var _ ports.TwowayCompiler = (*TwowayCompiler)(nil)

// NewTwowayCompiler returns a compiler.
func NewTwowayCompiler() *TwowayCompiler { return &TwowayCompiler{} }

// Compile implements ports.TwowayCompiler.
func (f *TwowayCompiler) Compile(_ context.Context, sc common.VoiceScenario, meta common.WavMeta, registry []common.ArtifactSource) (common.TwowayTemplate, common.LintReport, error) {
	unlock, err := f.begin("Compile", sc.ID)
	if err != nil {
		return common.TwowayTemplate{}, common.LintReport{}, err
	}
	defer unlock()
	if sc.ID == "" {
		return common.TwowayTemplate{}, common.LintReport{}, fmt.Errorf("%w: scenario id is required", ports.ErrInvalid)
	}
	known := map[string]bool{}
	for _, s := range registry {
		known[s.Name] = true
	}
	tpl := common.TwowayTemplate{
		Name: sc.Name, Description: "compiled from scenario " + sc.ID, AudioFilename: meta.Filename, AudioLength: meta.LengthSec, AudioPackets: meta.Packets,
		Forge: &common.TwowayForge{ScenarioID: sc.ID, ACMap: map[string]string{}},
	}
	var lint common.LintReport
	for i, e := range sc.Expectations {
		name := fmt.Sprintf("%s_%d", sc.Name, i+1)
		switch {
		case !known[e.Source]:
			lint.Unexpressible = append(lint.Unexpressible, fmt.Sprintf("expectation %d: no registered artifact source %q", i+1, e.Source))
			continue
		case e.Op == "":
			lint.Errors = append(lint.Errors, fmt.Sprintf("expectation %d: operation is required", i+1))
			continue
		case e.Op == "!=" && isNumber(e.Expected):
			lint.Errors = append(lint.Errors, fmt.Sprintf("expectation %d: numeric != is not allowed, use Range or two tests", i+1))
			continue
		}
		tpl.Tests = append(tpl.Tests, common.TwowayTest{Name: name, Source: e.Source, Location: e.Location, ValueType: valueType(e.Expected), Operation: e.Op, Expected: e.Expected})
		tpl.Forge.ACMap[name] = e.ACID
	}
	return tpl, lint, nil
}

func isNumber(raw json.RawMessage) bool {
	var f float64
	return json.Unmarshal(raw, &f) == nil
}

func valueType(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return "string"
	}
	switch v.(type) {
	case float64:
		return "numeric"
	case bool:
		return "bool"
	}
	return "string"
}
