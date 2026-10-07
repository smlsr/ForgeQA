package compile

import (
	"slices"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Decompile turns an existing template into a scenario and the WAV metadata it
// names. Compile of the result with the same registry gives back the same
// tests: every test keeps its name, source, location, value type, operation
// and expected string, and the scenario opts out of the baseline tests.
func Decompile(t Template) (Scenario, common.WavMeta) {
	s := Scenario{Name: t.Name, Description: t.Description, NoBaseline: true}
	acs := map[string][]string{}
	if t.Forge != nil {
		s.ID, s.TicketKey = t.Forge.ScenarioID, t.Forge.TicketKey
		for _, m := range t.Forge.ACMap {
			acs[m.TestName] = append(acs[m.TestName], m.ACIDs...)
			for _, id := range m.ACIDs {
				if !slices.Contains(s.ACIDs, id) {
					s.ACIDs = append(s.ACIDs, id)
				}
			}
		}
	}
	for _, p := range t.Participants {
		if s.Languages == nil {
			s.Languages = &Languages{}
		}
		switch p.Role {
		case "caller":
			s.Languages.Caller = p.Language
		case "agent":
			s.Languages.Agent = p.Language
		}
	}
	for _, tc := range t.Tests {
		s.Expectations = append(s.Expectations, Expectation{
			Name: tc.Name, Source: tc.Source, Location: tc.Location, Operation: tc.Operation,
			ValueType: tc.ValueType, Expected: tc.Expected, ACIDs: acs[tc.Name],
		})
	}
	return s, common.WavMeta{Filename: t.AudioFilename, LengthSec: t.AudioLength, Packets: t.AudioPackets}
}
