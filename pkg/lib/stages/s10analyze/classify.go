package s10analyze

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Rule names recorded in Outcome.Rule.
const (
	RuleEnvProbe     = "environment.probe_failed"
	RuleEnvPattern   = "environment.signal"
	RuleEnvTimeout   = "environment.timeout_to_env_url"
	RuleFlakyRetry   = "flaky.passed_on_retry"
	RuleFlakyScore   = "flaky.score_and_signature"
	RuleInfraPattern = "infra.signal"
	RuleAnalyst      = "analyst"
	RuleAnalystLost  = "infra.analyst_unavailable"
)

// ACText is a criterion as the analyst reads it.
type ACText struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Facts is everything the classifier knows about one failed or flipped test.
type Facts struct {
	Test     common.TestResult
	SkillKey string
	ACs      []ACText
	// Environment is the environment of the test's case; empty when unknown.
	Environment string
	// Probes are the environment probes taken around the suites.
	Probes []common.EnvProbe
	// EnvHosts are the hosts of the environments' base URLs.
	EnvHosts []string
	// FlakeScore is the history-based flake score of the test, 0 to 1.
	FlakeScore float64
	// KnownSignatures are the normalized failure signatures seen before for this test.
	KnownSignatures []string
	// Evidence are the labels of the artifacts the analyst may cite.
	Evidence []string
}

// Outcome is the classification of one test.
type Outcome struct {
	Class     common.Classification
	Rule      string
	Reasoning string
	// Note is the analyst's note; empty for a deterministic outcome.
	Note          string
	CostUsdMicros int64
}

// Deterministic reports whether the class came from a rule, without a model call.
func (o Outcome) Deterministic() bool { return o.Rule != RuleAnalyst && o.Rule != RuleAnalystLost }

// Classifier classifies failures: deterministic rules first, the analyst for the rest.
type Classifier struct {
	Thresholds common.Thresholds
	// Analyst decides product versus test_defect. Nil classifies the rest as infra.
	Analyst Analyst
}

var (
	envPatterns = []string{
		"connection refused", "econnrefused", "no such host", "name or service not known", "enotfound",
		"missing seed", "seed missing", "no seed", "seed data not found", "seed command failed",
	}
	timeoutMarkers = []string{"timeout", "timed out", "deadline exceeded", "etimedout"}
	infraPatterns  = []string{
		"out of memory", "oomkilled", "oom-killed", "oom killed", "cannot allocate memory",
		"exit status 137", "exit code 137", "exited with code 137", "signal: killed", "sigkill",
		"executable file not found", "command not found", "runner not found", "runner missing",
		"sandbox crash", "sandbox exited", "sandbox terminated", "sandbox unavailable", "sandbox error",
		"tool crashed", "segmentation fault", "no space left on device",
	}
	volatile = regexp.MustCompile(`0x[0-9a-f]+|[0-9a-f]{8,}|\d+`)
	spaces   = regexp.MustCompile(`\s+`)
)

// Signature is the failure message with numbers, ids and addresses blanked, so
// two failures of the same cause compare equal.
func Signature(msg string) string {
	first := strings.SplitN(strings.TrimSpace(strings.ToLower(msg)), "\n", 2)[0]
	first = volatile.ReplaceAllString(first, "#")
	first = spaces.ReplaceAllString(first, " ")
	if len(first) > 160 {
		first = first[:160]
	}
	return first
}

func attemptErrors(t common.TestResult) []string {
	var out []string
	for _, a := range t.Attempts {
		if a.Status != common.TestStatusPass && strings.TrimSpace(a.Error) != "" {
			out = append(out, a.Error)
		}
	}
	return out
}

func containsAny(text string, needles []string) (string, bool) {
	for _, n := range needles {
		if strings.Contains(text, n) {
			return n, true
		}
	}
	return "", false
}

func (f Facts) probeFailure() (common.EnvProbe, bool) {
	for _, p := range f.Probes {
		if !p.OK && (f.Environment == "" || p.Environment == f.Environment) {
			return p, true
		}
	}
	return common.EnvProbe{}, false
}

func passedOnRetry(t common.TestResult) bool {
	var pass, fail bool
	for _, a := range t.Attempts {
		switch a.Status {
		case common.TestStatusPass:
			pass = true
		case common.TestStatusFail, common.TestStatusError:
			fail = true
		}
	}
	return pass && fail
}

// Deterministic applies the rules in the order environment, flaky, infra. It
// reports false when none matches and the analyst has to decide.
func (c Classifier) Deterministic(f Facts) (Outcome, bool) {
	errs := attemptErrors(f.Test)
	text := strings.ToLower(strings.Join(errs, "\n"))

	if p, ok := f.probeFailure(); ok {
		return Outcome{Class: common.ClassEnvironment, Rule: RuleEnvProbe,
			Reasoning: fmt.Sprintf("the %s probe of environment %s failed: %s", p.Phase, p.Environment, p.Detail)}, true
	}
	if m, ok := containsAny(text, envPatterns); ok {
		return Outcome{Class: common.ClassEnvironment, Rule: RuleEnvPattern, Reasoning: fmt.Sprintf("the failure says %q", m)}, true
	}
	if _, ok := containsAny(text, timeoutMarkers); ok {
		for _, h := range f.EnvHosts {
			if h != "" && strings.Contains(text, strings.ToLower(h)) {
				return Outcome{Class: common.ClassEnvironment, Rule: RuleEnvTimeout, Reasoning: fmt.Sprintf("timeout talking to the environment host %s", h)}, true
			}
		}
	}

	if passedOnRetry(f.Test) {
		return Outcome{Class: common.ClassFlaky, Rule: RuleFlakyRetry, Reasoning: "a failed attempt passed on retry"}, true
	}
	if f.FlakeScore > c.Thresholds.FlakeScoreRisk && nonDeterministic(errs, f.KnownSignatures) {
		return Outcome{Class: common.ClassFlaky, Rule: RuleFlakyScore,
			Reasoning: fmt.Sprintf("flake score %.2f is above %.2f and the failure signature varies", f.FlakeScore, c.Thresholds.FlakeScoreRisk)}, true
	}

	if m, ok := containsAny(text, infraPatterns); ok {
		return Outcome{Class: common.ClassInfra, Rule: RuleInfraPattern, Reasoning: fmt.Sprintf("the failure says %q", m)}, true
	}
	return Outcome{}, false
}

func nonDeterministic(errs, known []string) bool {
	seen := map[string]bool{}
	for _, e := range errs {
		seen[Signature(e)] = true
	}
	for _, k := range known {
		seen[k] = true
	}
	return len(seen) > 1
}

// Classify returns the class of a failed or flipped test. A budget stop or a
// cancelled context is returned as an error; any other analyst problem
// classifies the test infra, which is RISK, with the reason.
func (c Classifier) Classify(ctx context.Context, runID string, f Facts) (Outcome, error) {
	if o, ok := c.Deterministic(f); ok {
		return o, nil
	}
	if c.Analyst == nil {
		return Outcome{Class: common.ClassInfra, Rule: RuleAnalystLost, Reasoning: "no analyst is configured to decide product versus test_defect"}, nil
	}
	ans, cost, err := c.Analyst.Analyze(ctx, AnalystRequest{RunID: runID, Facts: f})
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, ports.ErrBudgetExceeded) {
			return Outcome{}, err
		}
		return Outcome{Class: common.ClassInfra, Rule: RuleAnalystLost, CostUsdMicros: cost, Reasoning: "the analyst could not decide: " + err.Error()}, nil
	}
	return Outcome{Class: ans.Class, Rule: RuleAnalyst, Reasoning: ans.Reasoning + " Assertion: " + ans.Assertion, Note: ans.Note, CostUsdMicros: cost}, nil
}
