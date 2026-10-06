package fakes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// TwowayDriver behaves like the voice-mock: ids derive from the spec and the
// TRANSCRIPT and STATS artifacts always arrive. OnRun scripts a result per
// route, for example one with a missing artifact.
type TwowayDriver struct {
	base
	scripted map[string]common.TwowayRunResult
}

var _ ports.TwowayDriver = (*TwowayDriver)(nil)

// NewTwowayDriver returns a driver with no scripted routes.
func NewTwowayDriver() *TwowayDriver {
	return &TwowayDriver{scripted: map[string]common.TwowayRunResult{}}
}

// OnRun scripts the result for a route.
func (f *TwowayDriver) OnRun(route string, r common.TwowayRunResult) *TwowayDriver {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scripted[route] = r
	return f
}

// Run implements ports.TwowayDriver.
func (f *TwowayDriver) Run(_ context.Context, session ports.Session, spec common.TwowayRunSpec) (common.TwowayRunResult, error) {
	unlock, err := f.begin("Run", spec.Route)
	if err != nil {
		return common.TwowayRunResult{}, err
	}
	defer unlock()
	if spec.Route == "" || session == nil {
		return common.TwowayRunResult{}, fmt.Errorf("%w: a route and a session are required", ports.ErrInvalid)
	}
	if r, ok := f.scripted[spec.Route]; ok {
		return r, nil
	}
	sum := sha256.Sum256([]byte(spec.Route + "\x00" + spec.WavKey + "\x00" + spec.TemplateKey))
	h := hex.EncodeToString(sum[:])
	tid := "tx-" + h[:8]
	return common.TwowayRunResult{
		TransactionID: tid, ServerCID: "srv-" + h[8:16], ClientCID: "cli-" + h[16:24],
		NativeResults: []common.TestResult{{ID: tid, Name: "twoway", Status: common.TestStatusPass}},
		Artifacts:     map[string]string{"TRANSCRIPT": spec.OutPrefix + "/" + tid + "_transcript.json", "STATS": spec.OutPrefix + "/" + tid + "_stats.json"},
	}, nil
}
