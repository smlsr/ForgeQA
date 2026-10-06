package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// SelectorSuite runs the Selector conformance cases.
func SelectorSuite(t T, newSelector func() ports.Selector) {
	t.Helper()
	run(t, "selection_echoes_the_case", func(t T) {
		s, err := newSelector().Select(ctx(), sampleCase(), common.SelectionFacts{ProjectID: "01PROJ"})
		fatalIf(t, err, "Select")
		if s.CaseID != "TC-1" {
			t.Errorf("CaseID = %q, want TC-1", s.CaseID)
		}
	})
	run(t, "a_gap_has_no_skill_and_a_pick_has_one", func(t T) {
		s, err := newSelector().Select(ctx(), sampleCase(), common.SelectionFacts{ProjectID: "01PROJ"})
		fatalIf(t, err, "Select")
		if s.Gap && s.SkillKey != "" {
			t.Errorf("a gap names skill %q", s.SkillKey)
		}
		if !s.Gap && s.SkillKey == "" {
			t.Errorf("a selection that is not a gap names no skill")
		}
	})
}
