package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// TwowayDriverSuite runs the TwowayDriver conformance cases.
func TwowayDriverSuite(t T, newDriver func() ports.TwowayDriver) {
	t.Helper()
	spec := common.TwowayRunSpec{Route: "qa-route-1", WavKey: "qa/p/t/pass1/in.wav", TemplateKey: "qa/p/t/pass1/greeting.json", Bucket: "disk", OutPrefix: "out", TimeoutSec: 480}
	run(t, "run_returns_the_call_ids", func(t T) {
		res, err := newDriver().Run(ctx(), scratchSession(t), spec)
		fatalIf(t, err, "Run")
		if res.TransactionID == "" {
			t.Errorf("the result has no transaction id")
		}
	})
	run(t, "a_missing_artifact_is_reported_with_an_environment_hint_not_an_error", func(t T) {
		res, err := newDriver().Run(ctx(), scratchSession(t), spec)
		fatalIf(t, err, "Run")
		if len(res.Missing) > 0 && res.ClassificationHint != "environment" {
			t.Errorf("missing %v with hint %q, want environment", res.Missing, res.ClassificationHint)
		}
	})
	run(t, "an_empty_route_is_invalid", func(t T) {
		bad := spec
		bad.Route = ""
		_, err := newDriver().Run(ctx(), scratchSession(t), bad)
		wantErr(t, err, ports.ErrInvalid, "Run(no route)")
	})
}
