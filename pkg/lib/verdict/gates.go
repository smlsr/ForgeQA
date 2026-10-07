package verdict

import (
	"slices"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Gate names.
const (
	GateCoverageChangedPct = "coverageChangedPct"
	GateMutationScore      = "mutationScore"
	GateAssertionDensity   = "assertionDensity"
	GateA11ySerious        = "a11ySerious"
	GateSpectralErrors     = "spectralErrors"
	GateAPIBreaking        = "apiBreaking"
	GateZapHigh            = "zapHigh"
	GateSecurityHigh       = "securityHigh"
	GateVoiceWERMax        = "voiceWerMax"
	GateVoiceJudgeMin      = "voiceJudgeMin"
	// GateK6Prefix starts the name of every k6 threshold gate: k6:<threshold>.
	GateK6Prefix = "k6:"
)

// LabelAPIBreakingApproved lets a breaking API change pass the apiBreaking gate.
const LabelAPIBreakingApproved = "api:breaking-approved"

// K6Threshold is one k6 threshold of the run, derived from the ticket's NFRs.
type K6Threshold struct {
	// Name is the threshold expression, for example http_req_duration:p(95)<500.
	Name string
	// Value is the measured value.
	Value float64
	// Limit is the threshold value.
	Limit float64
	// Passed is k6's own verdict on the threshold.
	Passed bool
}

// Measurements are the numbers the gates judge. A nil pointer means the number
// was not measured in this run, and its gate is not evaluated.
type Measurements struct {
	// CoverageChangedPct is the line coverage of the changed lines, percent.
	CoverageChangedPct *float64
	// MutationScore is the mutation smoke score, percent.
	MutationScore *float64
	// AssertionDensity is the lowest assertions-per-body-line over the authored
	// tests (S08 integrity).
	AssertionDensity *float64
	// A11ySerious counts serious axe violations.
	A11ySerious *int
	// SpectralErrors counts OpenAPI lint errors.
	SpectralErrors *int
	// APIBreaking counts breaking changes oasdiff found.
	APIBreaking *int
	// ZapHigh counts high-severity ZAP findings.
	ZapHigh *int
	// SecurityHigh counts high-severity findings of every security skill.
	SecurityHigh *int
	// K6 lists the k6 thresholds.
	K6 []K6Threshold
	// VoiceWER is the worst word error rate of the voice cases.
	VoiceWER *float64
	// VoiceJudge is the lowest judge score of the voice cases.
	VoiceJudge *float64
}

// Float returns a pointer to v.
func Float(v float64) *float64 { return &v }

// Int returns a pointer to v.
func Int(v int) *int { return &v }

// DefaultSeverity is what a failed gate does to the verdict when neither the
// policy nor the thresholds say otherwise. A failed gate is FAIL unless it is
// risk: PIPELINE.md makes a mutation score below its threshold RISK, and a
// weak assertion density is repaired by revert, so it is RISK too.
func DefaultSeverity(th common.Thresholds, name string) common.GateSeverity {
	switch name {
	case GateMutationScore, GateAssertionDensity:
		return common.GateSeverityRisk
	case GateAPIBreaking:
		if th.APIBreaking == common.APIBreakingPolicyRisk {
			return common.GateSeverityRisk
		}
	}
	return common.GateSeverityFail
}

// Gates evaluates every gate that has a measurement, in a fixed order. override
// sets the severity of a gate by name (thresholds.yaml merged with policy);
// labels are the ticket labels, read for api:breaking-approved.
func Gates(th common.Thresholds, m Measurements, labels []string, override map[string]common.GateSeverity) []common.Gate {
	var out []common.Gate
	add := func(name string, value, threshold float64, passed bool) {
		sev, ok := override[name]
		if !ok || !sev.Valid() {
			sev = DefaultSeverity(th, name)
		}
		out = append(out, common.Gate{Name: name, Value: value, Threshold: threshold, Passed: passed, Severity: sev})
	}
	atLeast := func(name string, v *float64, threshold float64) {
		if v != nil {
			add(name, *v, threshold, *v >= threshold)
		}
	}
	atMost := func(name string, v *int, threshold int) {
		if v != nil {
			add(name, float64(*v), float64(threshold), *v <= threshold)
		}
	}
	atLeast(GateCoverageChangedPct, m.CoverageChangedPct, th.CoverageChangedPct)
	atLeast(GateMutationScore, m.MutationScore, th.MutationScore)
	if th.AssertionDensityLines > 0 {
		atLeast(GateAssertionDensity, m.AssertionDensity, 1/float64(th.AssertionDensityLines))
	}
	atMost(GateA11ySerious, m.A11ySerious, th.A11ySerious)
	atMost(GateSpectralErrors, m.SpectralErrors, th.SpectralErrors)
	if m.APIBreaking != nil {
		approved := slices.Contains(labels, LabelAPIBreakingApproved)
		add(GateAPIBreaking, float64(*m.APIBreaking), 0, *m.APIBreaking == 0 || approved)
	}
	atMost(GateZapHigh, m.ZapHigh, th.ZapHigh)
	atMost(GateSecurityHigh, m.SecurityHigh, th.SecurityHigh)
	for _, k := range sortedK6(m.K6) {
		add(GateK6Prefix+k.Name, k.Value, k.Limit, k.Passed)
	}
	if m.VoiceWER != nil {
		add(GateVoiceWERMax, *m.VoiceWER, th.Voice.WERMax, *m.VoiceWER <= th.Voice.WERMax)
	}
	atLeast(GateVoiceJudgeMin, m.VoiceJudge, th.Voice.JudgeMin)
	return out
}

func sortedK6(in []K6Threshold) []K6Threshold {
	out := slices.Clone(in)
	slices.SortStableFunc(out, func(a, b K6Threshold) int {
		switch {
		case a.Name < b.Name:
			return -1
		case a.Name > b.Name:
			return 1
		}
		return 0
	})
	return out
}
