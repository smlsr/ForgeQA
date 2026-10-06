package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// WERThreshold is the word error rate above which the fake fails a call.
const WERThreshold = 0.15

// VoiceAsserter reports a fixed word error rate (0 unless SetWER changes it).
type VoiceAsserter struct {
	base
	wer float64
}

var _ ports.VoiceAsserter = (*VoiceAsserter)(nil)

// NewVoiceAsserter returns an asserter with WER 0.
func NewVoiceAsserter() *VoiceAsserter { return &VoiceAsserter{} }

// SetWER fixes the rate Assert reports.
func (f *VoiceAsserter) SetWER(wer float64) *VoiceAsserter {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wer = wer
	return f
}

// Assert implements ports.VoiceAsserter.
func (f *VoiceAsserter) Assert(_ context.Context, result common.TwowayRunResult, scenario common.VoiceScenario) (common.VoiceAssertions, error) {
	unlock, err := f.begin("Assert", result.TransactionID, scenario.ID)
	if err != nil {
		return common.VoiceAssertions{}, err
	}
	defer unlock()
	if result.TransactionID == "" {
		return common.VoiceAssertions{}, fmt.Errorf("%w: the call has no transaction id", ports.ErrInvalid)
	}
	return common.VoiceAssertions{WER: f.wer, Passed: f.wer <= WERThreshold}, nil
}
