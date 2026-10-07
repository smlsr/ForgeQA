package verdict

import (
	"regexp"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Classification sources.
const (
	// SourceRule marks a class decided by a deterministic rule.
	SourceRule = "rule"
	// SourceAnalyst marks a class decided by qa-analyst.
	SourceAnalyst = "analyst"
	// SourceFallback marks a class chosen because the analyst could not decide.
	SourceFallback = "fallback"
)

// Failure is one failed (or flipped) test with what the deterministic rules look at.
type Failure struct {
	// Test is the S09 result, retries included.
	Test common.TestResult
	// SkillKey is the skill that ran the suite.
	SkillKey string
	// Log is the failure output with secrets already redacted: attempt errors
	// plus the log artifact when one exists.
	Log string
	// FlakeScore is the flake score the executor reported; 0 means unknown and
	// is then read from the log ("flakeScore 0.35").
	FlakeScore float64
	// EnvProbeFailed is true when an environment probe around the suite failed.
	EnvProbeFailed bool
}

// Classified is the class of one failure with the reason that decided it.
type Classified struct {
	// TestID is the test the class belongs to.
	TestID string `json:"testId"`
	// Class is the classification.
	Class common.Classification `json:"class"`
	// Reason says why: the rule name, or the analyst's reasoning.
	Reason string `json:"reason"`
	// Source is rule, analyst or fallback.
	Source string `json:"source"`
}

type rule struct {
	name string
	re   *regexp.Regexp
}

func rules(defs ...[2]string) []rule {
	out := make([]rule, len(defs))
	for i, d := range defs {
		out[i] = rule{name: d[0], re: regexp.MustCompile(`(?i)` + d[1])}
	}
	return out
}

var infraRules = rules(
	[2]string{"infra.exit_137", `exit(?:ed)?\s+(?:with\s+)?(?:code|status)\s+137`},
	[2]string{"infra.oom", `oomkilled|out of memory|oom[- ]kill`},
	[2]string{"infra.tool_crash", `tool crashed|crashed before`},
	[2]string{"infra.runner_missing", `runner (?:not found|missing)|executable file not found|command not found`},
	[2]string{"infra.image_pull", `failed to pull image|errimagepull|image pull (?:failed|backoff)`},
	[2]string{"infra.no_results", `produced no junit|no junit\.xml`},
)

var environmentRules = rules(
	[2]string{"environment.connection_refused", `connection refused|econnrefused`},
	[2]string{"environment.dns", `enotfound|no such host|getaddrinfo|name resolution`},
	[2]string{"environment.io_timeout", `i/o timeout|etimedout|dial tcp [^\n]*time(?:d )?out`},
	[2]string{"environment.url_timeout", `(?:timeout|timed out)[^\n]*(?:https?://|localhost|127\.0\.0\.1)`},
	[2]string{"environment.probe_failed", `env(?:ironment)? probe[^\n]*\b(?:failed|unreachable|down)\b`},
	[2]string{"environment.capability_missing", `capability \S+ not provided`},
	[2]string{"environment.suite_skipped_by_probe", `suite skipped by probe`},
	[2]string{"environment.missing_seed", `missing seed|seed command[^\n]*not run|table \S+ has 0 rows|database is empty`},
)

var (
	retryPassed   = regexp.MustCompile(`(?i)retry\s*#?\d+(?:/\d+)?\s*[:\-]?[^\n]*\bpass(?:ed)?\b`)
	isolationPass = regexp.MustCompile(`(?i)(?:re-?run[^\n]*in isolation:?\s*pass|passed in isolation)`)
	nonDetMarker  = regexp.MustCompile(`(?i)non-?deterministic|intermittent|order-dependent`)
	flakeScoreRe  = regexp.MustCompile(`(?i)flake\s*score[:=\s]+(\d*\.?\d+)`)
)

// Problem reports whether a test needs a classification: it failed, errored, or
// passed only after an earlier attempt failed.
func Problem(t common.TestResult) bool {
	if t.Status == common.TestStatusFail || t.Status == common.TestStatusError {
		return true
	}
	return t.Status == common.TestStatusPass && failedBeforePass(t.Attempts)
}

func failed(s common.TestStatus) bool {
	return s == common.TestStatusFail || s == common.TestStatusError
}

func failedBeforePass(attempts []common.Attempt) bool {
	seenFail := false
	for _, a := range attempts {
		switch {
		case failed(a.Status):
			seenFail = true
		case a.Status == common.TestStatusPass && seenFail:
			return true
		}
	}
	return false
}

func attemptsDisagree(attempts []common.Attempt) bool {
	for i := 1; i < len(attempts); i++ {
		if attempts[i].Status != attempts[0].Status {
			return true
		}
		if attempts[i].Error != attempts[0].Error {
			return true
		}
	}
	return false
}

// Classify applies the deterministic rules in order: infra, environment, flaky.
// ok is false when no rule matches; the failure is then product or test_defect
// and needs qa-analyst. Rules never call a model.
func Classify(f Failure, th common.Thresholds) (Classified, bool) {
	out := func(class common.Classification, reason string) (Classified, bool) {
		return Classified{TestID: f.Test.ID, Class: class, Reason: reason, Source: SourceRule}, true
	}
	log := f.Log
	for _, a := range f.Test.Attempts {
		log += "\n" + a.Error
	}
	for _, r := range infraRules {
		if r.re.MatchString(log) {
			return out(common.ClassInfra, r.name)
		}
	}
	if f.EnvProbeFailed {
		return out(common.ClassEnvironment, "environment.probe_failed")
	}
	for _, r := range environmentRules {
		if r.re.MatchString(log) {
			return out(common.ClassEnvironment, r.name)
		}
	}
	if reason := flakyReason(f, log, th.FlakeScoreRisk); reason != "" {
		return out(common.ClassFlaky, reason)
	}
	return Classified{}, false
}

func flakyReason(f Failure, log string, risk float64) string {
	if failedBeforePass(f.Test.Attempts) {
		return "flaky.passed_on_retry"
	}
	if retryPassed.MatchString(log) || isolationPass.MatchString(log) {
		return "flaky.passed_on_retry"
	}
	score := f.FlakeScore
	if score == 0 {
		if m := flakeScoreRe.FindStringSubmatch(log); m != nil {
			score, _ = strconv.ParseFloat(m[1], 64)
		}
	}
	marker := nonDetMarker.MatchString(log)
	switch {
	case score > risk && (marker || attemptsDisagree(f.Test.Attempts)):
		return "flaky.score_above_risk"
	case marker && score == 0:
		return "flaky.non_deterministic"
	}
	return ""
}

// ClassOrder ranks classes from the one that matters most to the least; a case
// with several problems reports the first.
var ClassOrder = []common.Classification{
	common.ClassProduct, common.ClassTestDefect, common.ClassInfra, common.ClassEnvironment, common.ClassFlaky,
}

func classRank(c common.Classification) int {
	for i, v := range ClassOrder {
		if v == c {
			return i
		}
	}
	return len(ClassOrder)
}

// Counts returns the number of classified failures per class.
func Counts(classes map[string]Classified) map[string]int {
	out := map[string]int{}
	for _, c := range classes {
		out[string(c.Class)]++
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func basename(key string) string {
	if i := strings.LastIndexByte(key, '/'); i >= 0 {
		return key[i+1:]
	}
	return key
}
