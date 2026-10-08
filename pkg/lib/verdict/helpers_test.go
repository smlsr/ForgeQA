package verdict_test

import (
	"encoding/json"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

func ac(ids ...string) []common.AcceptanceCriterion {
	var out []common.AcceptanceCriterion
	for _, id := range ids {
		out = append(out, common.AcceptanceCriterion{ID: id, Kind: common.AcKindHappy, Text: "given when then"})
	}
	return out
}

// planCase is case "c-<ac>" proving one criterion.
func planCase(acID string) common.TestCase {
	return common.TestCase{ID: "c-" + acID, ACIDs: []string{acID}, Kind: common.TestKindUnit, SkillKey: "gotest-unit"}
}

func passing(acID string) verdict.Test {
	return verdict.Test{
		TestResult: common.TestResult{
			ID: "t-" + acID, CaseID: "c-" + acID, Name: "Test_" + acID, Status: common.TestStatusPass,
			Evidence: []string{"qa/t1/p/FQA-1/pass1/junit.xml"},
		},
		SkillKey: "gotest-unit",
	}
}

func failing(acID string, class common.Classification) verdict.Test {
	t := passing(acID)
	t.Status = common.TestStatusFail
	t.Attempts = []common.Attempt{{N: 1, Status: common.TestStatusFail, Error: "boom"}}
	t.Class = class
	return t
}

// retried passed on its second attempt.
func retried(acID string) verdict.Test {
	t := passing(acID)
	t.Attempts = []common.Attempt{{N: 1, Status: common.TestStatusFail, Error: "timeout"}, {N: 2, Status: common.TestStatusPass}}
	t.Class = common.ClassFlaky
	return t
}

func input(acs []string, tests ...verdict.Test) verdict.Input {
	in := verdict.Input{
		RunID: "run-2", ProjectID: "p-hos", TicketRef: "FQA-1", Pass: 1,
		ACs: ac(acs...), Tests: tests, Thresholds: verdict.DefaultThresholds(),
		Artifacts: []string{"qa/t1/p/FQA-1/pass1/junit.xml"},
	}
	for _, id := range acs {
		in.Cases = append(in.Cases, planCase(id))
	}
	return in
}

func compute(t *testing.T, in verdict.Input) verdict.Result {
	t.Helper()
	res, err := verdict.Compute(in)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	raw, err := json.Marshal(res.Verdict)
	if err != nil {
		t.Fatal(err)
	}
	if err := jsonschema.Validate("verdict", raw); err != nil {
		t.Fatalf("verdict does not satisfy schemas/verdict.json: %v\n%s", err, raw)
	}
	return res
}

func perAC(t *testing.T, v common.Verdict, id string) common.AcResult {
	t.Helper()
	for _, a := range v.PerAC {
		if a.ACID == id {
			return a
		}
	}
	t.Fatalf("no perAc entry for %s in %+v", id, v.PerAC)
	return common.AcResult{}
}

func gate(t *testing.T, v common.Verdict, name string) common.Gate {
	t.Helper()
	for _, g := range v.Gates {
		if g.Name == name {
			return g
		}
	}
	t.Fatalf("no gate %s in %+v", name, v.Gates)
	return common.Gate{}
}

func f(v float64) *float64 { return &v }

func hasReason(a common.AcResult, prefix string) bool {
	for _, r := range a.Reasons {
		if len(r) >= len(prefix) && r[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}
