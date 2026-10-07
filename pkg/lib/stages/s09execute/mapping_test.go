package s09execute

import (
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runners"
)

func TestS09Execute_AC7_junitTestsMapToPlanCases(t *testing.T) {
	cases := []common.TestCase{
		{ID: "c-1", ACIDs: []string{"AC-1"}, Target: "POST /orders"},
		{ID: "c-2", ACIDs: []string{"AC-2"}},
		{ID: "c-3", ACIDs: []string{"AC-3", "AC-4"}},
	}
	tests := []struct {
		name string
		tc   runners.TestCase
		want string
	}{
		{"go style name", runners.TestCase{Class: "pkg", Name: "TestService_AC1_OrderIsStored"}, "c-1"},
		{"hyphenated AC id", runners.TestCase{Name: "AC-2 total includes tax"}, "c-2"},
		{"annotation in the name", runners.TestCase{Name: "totals @ac AC-2 rounding"}, "c-2"},
		{"lower case with underscores", runners.TestCase{Name: "test_ac_2_total"}, "c-2"},
		{"camel case after Test", runners.TestCase{Name: "TestAC3Flow"}, "c-3"},
		{"second AC of a case", runners.TestCase{Name: "TestX_AC4_y"}, "c-3"},
		{"AC-1 is not inside AC-10", runners.TestCase{Name: "TestX_AC10_y"}, ""},
		{"AC1 is not inside AC12", runners.TestCase{Name: "TestX_AC12"}, ""},
		{"explicit case id", runners.TestCase{Name: "covers c-2 and nothing else"}, "c-2"},
		{"case id is a whole token", runners.TestCase{Name: "abc-22"}, ""},
		{"property ac", runners.TestCase{Name: "no id", Properties: map[string]string{"ac": "AC-2"}}, "c-2"},
		{"property case", runners.TestCase{Name: "no id", Properties: map[string]string{"caseId": "c-3"}}, "c-3"},
		{"target in the name", runners.TestCase{Name: "POST /orders returns 201"}, "c-1"},
		{"nothing matches", runners.TestCase{Name: "TestHelper"}, ""},
		{"earliest AC wins", runners.TestCase{Name: "TestAC2_then_AC1"}, "c-2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := newMapper(cases).caseFor(tt.tc); got != tt.want {
				t.Errorf("caseFor(%+v) = %q, want %q", tt.tc, got, tt.want)
			}
		})
	}
}

func TestS09Execute_AC7_severalCasesOfOneACShareTheTests(t *testing.T) {
	m := newMapper([]common.TestCase{{ID: "c-a", ACIDs: []string{"AC-1"}}, {ID: "c-b", ACIDs: []string{"AC-1"}}})
	var got []string
	for _, n := range []string{"TestAC1_one", "TestAC1_two", "TestAC1_three"} {
		got = append(got, m.caseFor(runners.TestCase{Name: n}))
	}
	if got[0] != "c-a" || got[1] != "c-b" || got[2] != "c-a" {
		t.Errorf("mapping = %v, want the tests spread over the cases of the AC", got)
	}
}

func TestS09Execute_AC5_loadGateFollowsTheSkillNotTheName(t *testing.T) {
	perfByKind := common.SkillManifest{Key: "x", Proves: []common.TestKind{common.TestKindPerf}, Execution: common.SkillExecution{Runner: common.RunnerCustom}}
	k6ByRunner := common.SkillManifest{Key: "y", Proves: []common.TestKind{common.TestKindUnit}, Execution: common.SkillExecution{Runner: common.RunnerK6}}
	plain := common.SkillManifest{Key: "z", Proves: []common.TestKind{common.TestKindUnit}, Execution: common.SkillExecution{Runner: common.RunnerGotest}}
	if !isLoad(perfByKind) || !isLoad(k6ByRunner) || isLoad(plain) {
		t.Error("a skill generates load when it proves perf or runs k6")
	}
	envs := []common.Environment{{Name: "e", AllowLoad: true}, {Name: "f"}}
	catalog := map[string]common.SkillManifest{"x": perfByKind}
	m := buildMatrix([]common.TestCase{
		{ID: "c-1", ACIDs: []string{"AC-1"}, SkillKey: "x", Environment: "e"},
		{ID: "c-2", ACIDs: []string{"AC-2"}, SkillKey: "x", Environment: "f"},
		{ID: "c-3", ACIDs: []string{"AC-3"}, SkillKey: "x", Environment: "missing"},
	}, catalog, envs, nil)
	if m.groups[0].decided() || m.groups[1].reason != ReasonLoadNotAllowed || m.groups[2].reason != ReasonLoadNotAllowed {
		t.Errorf("groups = %+v", m.groups)
	}
	if len(m.risks) != 2 {
		t.Errorf("risks = %+v, want one per refused AC", m.risks)
	}
}
