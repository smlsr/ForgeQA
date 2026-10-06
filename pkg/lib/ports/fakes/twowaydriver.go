package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// TwowayDriver returns voice-mock artifacts: a transcript and a recording
// path under the spec's output prefix, or a scripted result per route.
type TwowayDriver struct {
	base
	results map[string]common.TwowayRunResult
}

var _ ports.TwowayDriver = (*TwowayDriver)(nil)

// NewTwowayDriver returns a driver with no scripted routes.
func NewTwowayDriver() *TwowayDriver {
	return &TwowayDriver{results: map[string]common.TwowayRunResult{}}
}

// OnRun scripts the result for a route.
func (f *TwowayDriver) OnRun(route string, r common.TwowayRunResult) *TwowayDriver {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.results[route] = r
	return f
}

// Run implements ports.TwowayDriver.
func (f *TwowayDriver) Run(_ context.Context, _ ports.Session, spec common.TwowayRunSpec) (common.TwowayRunResult, error) {
	unlock, err := f.begin("Run", spec.Route)
	if err != nil {
		return common.TwowayRunResult{}, err
	}
	defer unlock()
	if spec.Route == "" {
		return common.TwowayRunResult{}, fmt.Errorf("%w: route is required", ports.ErrInvalid)
	}
	if r, ok := f.results[spec.Route]; ok {
		if len(r.Missing) > 0 && r.ClassificationHint == "" {
			r.ClassificationHint = "environment"
		}
		return r, nil
	}
	n := f.next()
	tx := fmt.Sprintf("tx-%s-%04d", spec.Route, n)
	return common.TwowayRunResult{
		TransactionID: tx,
		ServerCID:     fmt.Sprintf("srv-%04d", n),
		ClientCID:     fmt.Sprintf("cli-%04d", n),
		Artifacts: map[string]string{
			"TRANSCRIPT": spec.OutPrefix + "/" + tx + "_transcript.json",
			"RECORDING":  spec.OutPrefix + "/" + tx + "_call.wav",
		},
	}, nil
}
