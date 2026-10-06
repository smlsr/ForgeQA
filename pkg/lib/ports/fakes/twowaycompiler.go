package fakes

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// TwowayCompiler turns each expectation whose source is in the registry into
// one test of the template. The rest are reported unexpressible, and an
// expectation without an operation is a lint error.
type TwowayCompiler struct{ base }

var _ ports.TwowayCompiler = (*TwowayCompiler)(nil)

// NewTwowayCompiler returns the golden-template compiler.
func NewTwowayCompiler() *TwowayCompiler { return &TwowayCompiler{} }

// Compile implements ports.TwowayCompiler.
func (f *TwowayCompiler) Compile(_ context.Context, s common.VoiceScenario, meta common.WavMeta, registry []common.ArtifactSource) (common.TwowayTemplate, common.LintReport, error) {
	unlock, err := f.begin("Compile", s.ID)
	if err != nil {
		return common.TwowayTemplate{}, common.LintReport{}, err
	}
	defer unlock()
	known := make([]string, 0, len(registry))
	for _, r := range registry {
		known = append(known, r.Name)
	}
	tpl := common.TwowayTemplate{
		Name: s.Name, Description: "scenario " + s.ID,
		AudioFilename: meta.Filename, AudioLength: meta.LengthSec, AudioPackets: meta.Packets,
		Forge: &common.TwowayForge{ScenarioID: s.ID, ACMap: map[string]string{}},
	}
	var lint common.LintReport
	for i, e := range s.Expectations {
		if !slices.Contains(known, e.Source) {
			lint.Unexpressible = append(lint.Unexpressible, fmt.Sprintf("%s (%s): no artifact source %q", e.ACID, e.Op, e.Source))
			continue
		}
		if e.Op == "" {
			lint.Errors = append(lint.Errors, fmt.Sprintf("expectation %d has no operation", i+1))
			continue
		}
		name := fmt.Sprintf("%s_%d", e.ACID, i+1)
		tpl.Tests = append(tpl.Tests, common.TwowayTest{
			Name: name, Source: e.Source, Location: e.Location, ValueType: valueType(e.Expected), Operation: e.Op, Expected: e.Expected,
		})
		tpl.Forge.ACMap[name] = e.ACID
	}
	return tpl, lint, nil
}

func valueType(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return "string"
	}
	switch v.(type) {
	case float64:
		return "number"
	case bool:
		return "bool"
	}
	return "string"
}
