package s09execute

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runners"
)

// retry re-runs each failing test of the suite on its own, up to
// thresholds.retries times, and records every attempt. A test that passes on a
// later attempt ends passed with Retried set, so S10 can classify the flip as
// flaky; one that never passes ends failed. parsed is aligned with the suite's
// tests that came from junit.
func (r *suiteRun) retry(ctx context.Context, parsed []runners.TestCase) error {
	su := &r.res.suite
	retries := r.ex.th.Retries
	if retries <= 0 || !r.spec.CanIsolate() {
		return nil
	}
	for i := range su.Tests {
		if i >= len(parsed) || su.Tests[i].Status != common.TestStatusFail {
			continue
		}
		ref := runners.TestRef{Class: parsed[i].Class, Name: parsed[i].Name}
		t := &su.Tests[i]
		for n := 2; n <= retries+1; n++ {
			st, msg, ms, err := r.attempt(ctx, ref, n)
			if err != nil {
				return err
			}
			t.Attempts = append(t.Attempts, common.Attempt{N: n, Status: st, DurationMs: ms, Error: errorOf(st, msg)})
			t.DurationMs += ms
			t.Status = st
			if st == common.TestStatusPass {
				t.Retried = true
				break
			}
		}
	}
	return nil
}

// attempt runs one test in isolation and reads its outcome.
func (r *suiteRun) attempt(ctx context.Context, ref runners.TestRef, n int) (common.TestStatus, string, int64, error) {
	outDir := path.Join(runners.OutDir, fmt.Sprintf("retry-%d", n))
	params := r.params(outDir)
	argv := r.spec.Isolated(params, ref)
	if len(argv) == 0 {
		return common.TestStatusError, "the runner cannot run one test on its own", 0, nil
	}
	if err := r.sess.WriteFile(ctx, path.Join(outDir, ".keep"), nil); err != nil {
		if ctx.Err() != nil {
			return "", "", 0, ctx.Err()
		}
		return common.TestStatusError, "cannot create " + outDir + ": " + err.Error(), 0, nil
	}
	out, err := r.exec(ctx, argv, r.runEnv(params))
	if err != nil {
		if ctx.Err() != nil {
			return "", "", 0, ctx.Err()
		}
		return common.TestStatusError, err.Error(), 0, nil
	}
	var cases []runners.TestCase
	switch r.spec.Stdout {
	case runners.StdoutGoJSON:
		cases = runners.GoTestJSON([]byte(out.Stdout))
	default:
		data, rerr := r.sess.ReadFile(ctx, r.spec.JUnitPath(outDir, ref))
		if rerr != nil {
			if ctx.Err() != nil {
				return "", "", 0, ctx.Err()
			}
			return common.TestStatusError, "the isolated run left no junit file", out.DurationMs, nil
		}
		if cases, rerr = runners.ParseJUnit(data); rerr != nil {
			return common.TestStatusError, "the isolated run left an unreadable junit file", out.DurationMs, nil
		}
	}
	for _, c := range cases {
		if c.Name == ref.Name && (ref.Class == "" || c.Class == "" || c.Class == ref.Class) {
			return c.Status, c.Message, max(c.DurationMs, out.DurationMs), nil
		}
	}
	return common.TestStatusError, "the isolated run did not report " + ref.Name + ": " + lastLines(out.Stderr, out.Stdout), out.DurationMs, nil
}

// measurements is the JSON of a measurements artifact. Its names are those of
// verdict.Measurements, which S10 reads with unknown fields refused.
type measurements struct {
	CoverageChangedPct *float64 `json:"coverageChangedPct,omitempty"`
	A11ySerious        *float64 `json:"a11ySerious,omitempty"`
	ZapHigh            *float64 `json:"zapHigh,omitempty"`
}

func (m measurements) empty() bool {
	return m.CoverageChangedPct == nil && m.A11ySerious == nil && m.ZapHigh == nil
}

var coverageExts = []string{".out", ".info", ".xml", ".lcov", ".profile", ".txt"}

// measure computes the numbers S10's gates judge from the suite's artifacts:
// coverage of the changed lines of the run's diff, and the high ZAP and serious
// axe counts. It returns a reason when a report that must be read is broken.
func (r *suiteRun) measure(ctx context.Context, files []file) (string, error) {
	var m measurements
	cov := runners.LineCoverage{}
	parsedCov := false
	for _, f := range files {
		switch {
		case f.kind == KindCoverage && slices.Contains(coverageExts, path.Ext(f.path)):
			c, err := runners.ParseCoverage(f.data)
			if err != nil {
				r.ex.rc.Logger.Warn().Str("skill", r.g.skillKey).Str("file", f.path).Err(err).Msg("s09 coverage unreadable")
				continue
			}
			cov.Merge(c)
			parsedCov = true
		case r.g.skill.Execution.Runner == common.RunnerZap && strings.HasPrefix(path.Base(f.path), "zap") && path.Ext(f.path) == ".json":
			n, err := runners.ZapHighCount(f.data)
			if err != nil {
				return ReasonMeasurementsInvalid + ": " + err.Error(), nil
			}
			v := float64(n)
			m.ZapHigh = &v
		case r.g.skill.Execution.Runner == common.RunnerAxe && strings.HasPrefix(path.Base(f.path), "axe") && path.Ext(f.path) == ".json":
			n, err := runners.AxeSeriousCount(f.data)
			if err != nil {
				return ReasonMeasurementsInvalid + ": " + err.Error(), nil
			}
			v := float64(n)
			m.A11ySerious = &v
		}
	}
	if parsedCov && len(r.ex.changed) > 0 {
		if cc := runners.CoverageOfChanged(r.ex.changed, cov); cc.Measured() {
			v := math.Round(cc.Pct()*100) / 100
			m.CoverageChangedPct = &v
		}
	}
	if m.empty() {
		return "", nil
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return "", fmt.Errorf("s09execute: marshal measurements: %w", err)
	}
	ref, err := r.ex.rc.Adapters.Evidence.Save(ctx, *r.ex.rc.Run, KindMeasurements, r.artifactName(path.Join(runners.OutDir, "measurements.json")), bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("s09execute: save measurements: %w", err)
	}
	r.addArtifact(ref)
	return "", nil
}
