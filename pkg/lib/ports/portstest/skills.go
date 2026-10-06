package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// SkillsSuite runs the Skills conformance cases.
func SkillsSuite(t T, newSkills func() ports.Skills) {
	t.Helper()
	manifest := common.SkillManifest{Key: "gotest", Version: "1.0.0", Maturity: common.MaturityApproved, Title: "Go test"}
	run(t, "an_unknown_skill_is_disabled_not_an_error", func(t T) {
		ok, err := newSkills().Enabled(ctx(), "01PROJ", "no-such-skill")
		fatalIf(t, err, "Enabled")
		if ok {
			t.Errorf("an unknown skill is enabled")
		}
	})
	run(t, "for_project_of_an_unknown_project_is_empty", func(t T) {
		got, err := newSkills().ForProject(ctx(), "01NOSUCHPROJECT")
		fatalIf(t, err, "ForProject")
		if len(got) != 0 {
			t.Errorf("ForProject(unknown) = %d manifests", len(got))
		}
	})
	run(t, "author_names_the_skill_and_the_case_acs", func(t T) {
		tk, err := newSkills().Author(ctx(), manifest, sampleCase())
		fatalIf(t, err, "Author")
		if !contains(tk.SkillKeys, "gotest") || !contains(tk.ACs, "AC-1") {
			t.Errorf("authoring ticket = %+v, want skill gotest and AC-1", tk)
		}
	})
	run(t, "self_test_reports_the_skill_it_ran", func(t T) {
		r, err := newSkills().SelfTest(ctx(), manifest)
		fatalIf(t, err, "SelfTest")
		if r.SkillKey != "gotest" {
			t.Errorf("SelfTest SkillKey = %q, want gotest", r.SkillKey)
		}
	})
}
