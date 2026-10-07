package s10analyze_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s10analyze"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
)

type fixture struct {
	Test            common.TestResult         `json:"test"`
	ACs             []s10analyze.ACText       `json:"acs"`
	SkillKey        string                    `json:"skillKey"`
	Environment     string                    `json:"environment"`
	Probes          []common.EnvProbe         `json:"probes"`
	EnvHosts        []string                  `json:"envHosts"`
	FlakeScore      float64                   `json:"flakeScore"`
	KnownSignatures []string                  `json:"knownSignatures"`
	Analyst         *s10analyze.AnalystAnswer `json:"analyst"`
}

func (f fixture) facts() s10analyze.Facts {
	return s10analyze.Facts{
		Test: f.Test, SkillKey: f.SkillKey, ACs: f.ACs, Environment: f.Environment, Probes: f.Probes,
		EnvHosts: f.EnvHosts, FlakeScore: f.FlakeScore, KnownSignatures: f.KnownSignatures,
		Evidence: []string{"junit.xml"},
	}
}

func loadFixtures(t *testing.T) (map[string]fixture, map[string]common.Classification) {
	t.Helper()
	var golden map[string]common.Classification
	raw, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	out := map[string]fixture{}
	files, err := filepath.Glob("testdata/failures/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range files {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var f fixture
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		out[filepath.Base(p)] = f
	}
	return out, golden
}

// scriptedAnalyst answers from the fixture and records who it was asked about.
type scriptedAnalyst struct {
	mu      sync.Mutex
	answers map[string]*s10analyze.AnalystAnswer
	asked   []string
}

func (a *scriptedAnalyst) Analyze(_ context.Context, req s10analyze.AnalystRequest) (s10analyze.AnalystAnswer, int64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, req.Facts.Test.ID)
	ans := a.answers[req.Facts.Test.ID]
	if ans == nil {
		return s10analyze.AnalystAnswer{}, 0, errors.New("no scripted answer")
	}
	return *ans, 1000, nil
}

func TestS10Analyze_AC1_twentyFailureFixturesMatchGolden(t *testing.T) {
	fixtures, golden := loadFixtures(t)
	if len(fixtures) != 20 || len(golden) != 20 {
		t.Fatalf("%d fixtures, %d golden entries, want 20 each", len(fixtures), len(golden))
	}
	an := &scriptedAnalyst{answers: map[string]*s10analyze.AnalystAnswer{}}
	for _, f := range fixtures {
		an.answers[f.Test.ID] = f.Analyst
	}
	cl := s10analyze.Classifier{Thresholds: verdict.DefaultThresholds(), Analyst: an}
	names := make([]string, 0, len(fixtures))
	for n := range fixtures {
		names = append(names, n)
	}
	sort.Strings(names)
	matched := 0
	for _, n := range names {
		out, err := cl.Classify(context.Background(), "run-1", fixtures[n].facts())
		if err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		if out.Class == golden[n] {
			matched++
		} else {
			t.Errorf("%s: classified %s (%s), golden says %s", n, out.Class, out.Rule, golden[n])
		}
	}
	if matched < 18 {
		t.Fatalf("%d of 20 fixtures match the golden classification, want at least 18", matched)
	}
}

func TestS10Analyze_AC1_deterministicRulesNeverCallTheModel(t *testing.T) {
	fixtures, golden := loadFixtures(t)
	models := fakes.NewModels()
	cl := s10analyze.Classifier{Thresholds: verdict.DefaultThresholds(), Analyst: s10analyze.ModelAnalyst{Models: models}}
	deterministic, ambiguous := 0, 0
	for n, f := range fixtures {
		out, err := cl.Classify(context.Background(), "run-1", f.facts())
		if err != nil {
			t.Fatalf("%s: %v", n, err)
		}
		switch golden[n] {
		case common.ClassEnvironment, common.ClassInfra, common.ClassFlaky:
			deterministic++
			if !out.Deterministic() || out.Class != golden[n] {
				t.Errorf("%s: class %s via %s, want %s from a rule", n, out.Class, out.Rule, golden[n])
			}
		default:
			ambiguous++
			if out.Deterministic() {
				t.Errorf("%s: %s decided by rule %s, the analyst must decide product and test_defect", n, golden[n], out.Rule)
			}
		}
	}
	if deterministic != 14 || ambiguous != 6 {
		t.Fatalf("%d deterministic and %d ambiguous fixtures, want 14 and 6", deterministic, ambiguous)
	}
	if calls := len(models.CallsTo("Complete")); calls != ambiguous {
		t.Errorf("model calls = %d, want exactly %d (one per ambiguous fixture)", calls, ambiguous)
	}
}

func TestS10Analyze_AC1_analystOnlyForTheRest(t *testing.T) {
	fixtures, golden := loadFixtures(t)
	an := &scriptedAnalyst{answers: map[string]*s10analyze.AnalystAnswer{}}
	for _, f := range fixtures {
		an.answers[f.Test.ID] = f.Analyst
	}
	cl := s10analyze.Classifier{Thresholds: verdict.DefaultThresholds(), Analyst: an}
	for _, f := range fixtures {
		if _, err := cl.Classify(context.Background(), "run-1", f.facts()); err != nil {
			t.Fatal(err)
		}
	}
	var want []string
	for n, c := range golden {
		if c == common.ClassProduct || c == common.ClassTestDefect {
			want = append(want, fixtures[n].Test.ID)
		}
	}
	sort.Strings(want)
	sort.Strings(an.asked)
	if strings.Join(an.asked, ",") != strings.Join(want, ",") {
		t.Errorf("analyst asked about %v, want %v", an.asked, want)
	}
}

func TestS10Analyze_AC1_ruleOrderAndSignatures(t *testing.T) {
	cl := s10analyze.Classifier{Thresholds: verdict.DefaultThresholds()}
	failed := func(errs ...string) common.TestResult {
		r := common.TestResult{ID: "t", Status: common.TestStatusFail}
		for i, e := range errs {
			r.Attempts = append(r.Attempts, common.Attempt{N: i + 1, Status: common.TestStatusFail, Error: e})
		}
		return r
	}
	t.Run("environment beats flaky and infra", func(t *testing.T) {
		tr := failed("connection refused", "out of memory")
		tr.Attempts = append(tr.Attempts, common.Attempt{N: 3, Status: common.TestStatusPass})
		out, ok := cl.Deterministic(s10analyze.Facts{Test: tr})
		if !ok || out.Class != common.ClassEnvironment {
			t.Fatalf("got %+v %v", out, ok)
		}
	})
	t.Run("a probe of another environment does not count", func(t *testing.T) {
		f := s10analyze.Facts{Test: failed("boom"), Environment: "a", Probes: []common.EnvProbe{{Environment: "b", Phase: "after", OK: false}}}
		if _, ok := cl.Deterministic(f); ok {
			t.Error("a failed probe of environment b classified a test of environment a")
		}
	})
	t.Run("a timeout needs the env host", func(t *testing.T) {
		f := s10analyze.Facts{Test: failed("request timed out after 5s calling payments.example"), EnvHosts: []string{"orders.example"}}
		if _, ok := cl.Deterministic(f); ok {
			t.Error("a timeout to another host was classified environment")
		}
	})
	t.Run("a high flake score with one stable signature stays with the analyst", func(t *testing.T) {
		f := s10analyze.Facts{Test: failed("expected 1 got 2", "expected 3 got 4"), FlakeScore: 0.9}
		if out, ok := cl.Deterministic(f); ok {
			t.Errorf("same signature classified %+v", out)
		}
	})
	t.Run("a low flake score is not flaky", func(t *testing.T) {
		f := s10analyze.Facts{Test: failed("timeout x", "element y"), FlakeScore: 0.1}
		if out, ok := cl.Deterministic(f); ok {
			t.Errorf("score 0.1 classified %+v", out)
		}
	})
	if a, b := s10analyze.Signature("Order 1234 failed at 0xDEADBEEF\nstack"), s10analyze.Signature("order 99 failed at 0xabc12345"); a != b {
		t.Errorf("signatures differ: %q vs %q", a, b)
	}
}

func TestS10Analyze_AC1_analystProblemsAreRiskNotPass(t *testing.T) {
	f := fixture{
		Test: common.TestResult{ID: "t1", Status: common.TestStatusFail, Attempts: []common.Attempt{{N: 1, Status: common.TestStatusFail, Error: "expected 1 got 2"}}},
		ACs:  []s10analyze.ACText{{ID: "AC-1", Text: "x"}}, SkillKey: "gotest-unit",
	}
	th := verdict.DefaultThresholds()
	t.Run("no analyst", func(t *testing.T) {
		out, err := s10analyze.Classifier{Thresholds: th}.Classify(context.Background(), "r", f.facts())
		if err != nil || out.Class != common.ClassInfra || out.Rule != s10analyze.RuleAnalystLost {
			t.Fatalf("got %+v %v", out, err)
		}
	})
	t.Run("analyst error", func(t *testing.T) {
		an := &scriptedAnalyst{answers: map[string]*s10analyze.AnalystAnswer{}}
		out, err := s10analyze.Classifier{Thresholds: th, Analyst: an}.Classify(context.Background(), "r", f.facts())
		if err != nil || out.Class != common.ClassInfra || !strings.Contains(out.Reasoning, "could not decide") {
			t.Fatalf("got %+v %v", out, err)
		}
	})
	t.Run("budget stop propagates", func(t *testing.T) {
		an := budgetAnalyst{}
		if _, err := (s10analyze.Classifier{Thresholds: th, Analyst: an}).Classify(context.Background(), "r", f.facts()); !errors.Is(err, ports.ErrBudgetExceeded) {
			t.Fatalf("err = %v, want ErrBudgetExceeded", err)
		}
	})
}

type budgetAnalyst struct{}

func (budgetAnalyst) Analyze(context.Context, s10analyze.AnalystRequest) (s10analyze.AnalystAnswer, int64, error) {
	return s10analyze.AnalystAnswer{}, 0, ports.ErrBudgetExceeded
}

func TestS10Analyze_AC1_analystCitationNeedsTheWholeCriterionID(t *testing.T) {
	facts := func(ids ...string) s10analyze.Facts {
		f := s10analyze.Facts{
			Test:     common.TestResult{ID: "t1", Status: common.TestStatusFail, Attempts: []common.Attempt{{N: 1, Status: common.TestStatusFail, Error: "expected 1 got 2"}}},
			SkillKey: "gotest-unit",
		}
		for _, id := range ids {
			f.ACs = append(f.ACs, s10analyze.ACText{ID: id, Text: "x"})
		}
		return f
	}
	cases := []struct {
		name      string
		ids       []string
		reasoning string
		valid     bool
	}{
		{"AC-1 is not AC-10", []string{"AC-1"}, "AC-10 promises a 404 and the assertion expects 200.", false},
		{"AC-1 is not AC-11", []string{"AC-1"}, "AC-11 and AC-12 disagree with the assertion.", false},
		{"AC-1 is not AC-1-2", []string{"AC-1"}, "AC-1-2 is the criterion that fails.", false},
		{"AC-1 is not inside a longer prefix", []string{"AC-1"}, "TAC-1 is not a criterion of the test.", false},
		{"AC-1 is not after a dash", []string{"AC-1"}, "see X-AC-1 for context.", false},
		{"AC-10 in the reasoning does not cite AC-1 of two", []string{"AC-1", "AC-2"}, "AC-10 and AC-20 are other criteria.", false},
		{"whole id at the start", []string{"AC-1"}, "AC-1 expects 200 and the assertion expects 404.", true},
		{"whole id before punctuation", []string{"AC-1"}, "The assertion contradicts AC-1.", true},
		{"whole id in parentheses", []string{"AC-1"}, "The assertion (AC-1) is outdated.", true},
		{"whole id after a longer one", []string{"AC-1"}, "AC-10 is fine, but AC-1, the one under review, is wrong.", true},
		{"whole id with a possessive", []string{"AC-1"}, "AC-1's value is 200.", true},
		{"second criterion is cited", []string{"AC-1", "AC-2"}, "AC-10 is unrelated; AC-2 says 404.", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body, err := json.Marshal(s10analyze.AnalystAnswer{Class: common.ClassProduct, Reasoning: c.reasoning, Assertion: "status == 200"})
			if err != nil {
				t.Fatal(err)
			}
			an := s10analyze.ModelAnalyst{Models: &capturingModels{body: string(body)}}
			_, _, err = an.Analyze(context.Background(), s10analyze.AnalystRequest{RunID: "r", Facts: facts(c.ids...)})
			if c.valid && err != nil {
				t.Fatalf("reasoning %q was rejected: %v", c.reasoning, err)
			}
			if !c.valid && !errors.Is(err, s10analyze.ErrInvalidAnswer) {
				t.Fatalf("reasoning %q err = %v, want ErrInvalidAnswer", c.reasoning, err)
			}
		})
	}
}
