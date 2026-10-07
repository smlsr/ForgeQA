package s10analyze

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
)

// KindMeasurements is the artifact kind of the normalized measurements file a
// skill writes next to its report: one JSON object shaped like
// verdict.Measurements with every field optional.
const KindMeasurements = "measurements"

const maxMeasurementBytes = 1 << 20

func minOf(a, b *float64) *float64 {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case *b < *a:
		return b
	}
	return a
}

func maxOf(a, b *float64) *float64 {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case *b > *a:
		return b
	}
	return a
}

func sumOf(a, b *float64) *float64 {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	s := *a + *b
	return &s
}

// MergeMeasurements combines the measurements of two suites the way the gates
// read them: the worst value of a minimum or maximum gate, the sum of a count.
func MergeMeasurements(a, b verdict.Measurements) verdict.Measurements {
	return verdict.Measurements{
		CoverageChangedPct:    minOf(a.CoverageChangedPct, b.CoverageChangedPct),
		MutationScore:         minOf(a.MutationScore, b.MutationScore),
		AssertionDensityLines: maxOf(a.AssertionDensityLines, b.AssertionDensityLines),
		A11ySerious:           sumOf(a.A11ySerious, b.A11ySerious),
		SpectralErrors:        sumOf(a.SpectralErrors, b.SpectralErrors),
		APIBreaking:           sumOf(a.APIBreaking, b.APIBreaking),
		ZapHigh:               sumOf(a.ZapHigh, b.ZapHigh),
		SecurityHigh:          sumOf(a.SecurityHigh, b.SecurityHigh),
		K6:                    append(append([]verdict.K6Threshold(nil), a.K6...), b.K6...),
		VoiceWER:              maxOf(a.VoiceWER, b.VoiceWER),
		VoiceJudge:            minOf(a.VoiceJudge, b.VoiceJudge),
	}
}

// loadMeasurements reads every measurements artifact of the suites. An
// artifact that cannot be read or parsed is an error: a gate silently skipped
// because its file was broken would pass a run that must not pass.
func loadMeasurements(ctx context.Context, ev ports.Evidence, suites []common.SuiteResult) (verdict.Measurements, error) {
	var out verdict.Measurements
	for _, su := range suites {
		for _, ref := range su.Artifacts {
			if ref.Kind != KindMeasurements {
				continue
			}
			if ev == nil {
				return out, fmt.Errorf("s10analyze: suite %s has a measurements artifact and no evidence store is configured", su.SkillKey)
			}
			rc, err := ev.Open(ctx, ref)
			if err != nil {
				return out, fmt.Errorf("s10analyze: open measurements %s: %w", ref.Key, err)
			}
			raw, err := io.ReadAll(io.LimitReader(rc, maxMeasurementBytes+1))
			_ = rc.Close()
			if err != nil {
				return out, fmt.Errorf("s10analyze: read measurements %s: %w", ref.Key, err)
			}
			if len(raw) > maxMeasurementBytes {
				return out, fmt.Errorf("s10analyze: measurements %s exceed %d bytes", ref.Key, maxMeasurementBytes)
			}
			var m verdict.Measurements
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&m); err != nil {
				return out, fmt.Errorf("s10analyze: parse measurements %s: %w", ref.Key, err)
			}
			out = MergeMeasurements(out, m)
		}
	}
	return out, nil
}
