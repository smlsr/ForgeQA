package verdict

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// DefaultThresholds returns the values of thresholds.yaml in FORGEQA/spec/PIPELINE.md.
func DefaultThresholds() common.Thresholds {
	return common.Thresholds{
		CoverageChangedPct:    80,
		MutationScore:         60,
		AssertionDensityLines: 12,
		Retries:               2,
		APIBreaking:           common.APIBreakingPolicyBlock,
		Voice:                 common.VoiceThresholds{WERMax: 0.15, JudgeMin: 4},
		ACSufficiency:         common.ACSufficiencyThresholds{Min: 3, Mean: 3.8},
		FlakeScoreRisk:        0.2,
		APIFuzzMinutes:        5,
		MutationMinutesCap:    10,
	}
}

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
	GateVoiceWER           = "voice.werMax"
	GateVoiceJudge         = "voice.judgeMin"
	gateK6Prefix           = "k6."
)

type gateBuilder struct {
	in  Input
	out []common.Gate
}

func (b *gateBuilder) add(name string, value, threshold float64, passed bool, def common.GateSeverity) {
	sev := def
	if o, ok := b.in.Severity[name]; ok && o.Valid() {
		sev = o
	}
	b.out = append(b.out, common.Gate{Name: name, Value: value, Threshold: threshold, Passed: passed, Severity: sev})
}

func (b *gateBuilder) atLeast(name string, v *float64, threshold float64, def common.GateSeverity) {
	if v != nil {
		b.add(name, *v, threshold, *v >= threshold, def)
	}
}

func (b *gateBuilder) atMost(name string, v *float64, threshold float64, def common.GateSeverity) {
	if v != nil {
		b.add(name, *v, threshold, *v <= threshold, def)
	}
}

// Gates evaluates every quality gate that has a measurement. Thresholds come
// from in.Thresholds (thresholds.yaml merged with the project policy), a failed
// gate has severity fail unless the table below or in.Severity says risk.
func Gates(in Input) []common.Gate {
	th, m := in.Thresholds, in.Measured
	b := &gateBuilder{in: in}
	b.atLeast(GateCoverageChangedPct, m.CoverageChangedPct, th.CoverageChangedPct, common.GateSeverityFail)
	b.atLeast(GateMutationScore, m.MutationScore, th.MutationScore, common.GateSeverityRisk)
	b.atMost(GateAssertionDensity, m.AssertionDensityLines, float64(th.AssertionDensityLines), common.GateSeverityFail)
	b.atMost(GateA11ySerious, m.A11ySerious, float64(th.A11ySerious), common.GateSeverityFail)
	b.atMost(GateSpectralErrors, m.SpectralErrors, float64(th.SpectralErrors), common.GateSeverityFail)
	if m.APIBreaking != nil {
		sev := common.GateSeverityFail
		if th.APIBreaking == common.APIBreakingPolicyRisk {
			sev = common.GateSeverityRisk
		}
		approved := hasLabel(in.Labels, LabelAPIBreakingApproved)
		b.add(GateAPIBreaking, *m.APIBreaking, 0, *m.APIBreaking <= 0 || approved, sev)
	}
	b.atMost(GateZapHigh, m.ZapHigh, float64(th.ZapHigh), common.GateSeverityFail)
	b.atMost(GateSecurityHigh, m.SecurityHigh, float64(th.SecurityHigh), common.GateSeverityFail)
	for _, k := range m.K6 {
		ok := k.Value <= k.Threshold
		if k.Op == ">=" {
			ok = k.Value >= k.Threshold
		}
		b.add(gateK6Prefix+k.Name, k.Value, k.Threshold, ok, common.GateSeverityFail)
	}
	b.atMost(GateVoiceWER, m.VoiceWER, th.Voice.WERMax, common.GateSeverityFail)
	b.atLeast(GateVoiceJudge, m.VoiceJudge, th.Voice.JudgeMin, common.GateSeverityFail)
	return b.out
}
