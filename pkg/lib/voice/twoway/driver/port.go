package driver

import (
	"context"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ForRun returns the driver as a ports.TwowayDriver whose evidence belongs to
// run. The port's spec has no run, so one adapter serves one run.
func (d *Driver) ForRun(run common.Run) ports.TwowayDriver {
	return portAdapter{d: d, run: run}
}

type portAdapter struct {
	d   *Driver
	run common.Run
}

var _ ports.TwowayDriver = portAdapter{}

// Run implements ports.TwowayDriver.
func (a portAdapter) Run(ctx context.Context, session ports.Session, spec common.TwowayRunSpec) (common.TwowayRunResult, error) {
	res, err := a.d.Run(ctx, session, RunSpec{
		Run: a.run, Route: spec.Route, WavKey: spec.WavKey, TemplateKey: spec.TemplateKey,
		Bucket: spec.Bucket, OutPrefix: spec.OutPrefix, Timeout: time.Duration(spec.TimeoutSec) * time.Second,
	})
	if err != nil {
		return common.TwowayRunResult{}, err
	}
	return res.TwowayRunResult, nil
}
