package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// DefaultWER is the word error rate a new fake VoiceAsserter reports.
const DefaultWER = 0.05

// VoiceAsserter reports a fixed word error rate; the call passes when it is at
// most 0.1.
type VoiceAsserter struct {
	base
	wer float64
}

var _ ports.VoiceAsserter = (*VoiceAsserter)(nil)

// NewVoiceAsserter returns an asserter reporting DefaultWER.
func NewVoiceAsserter() *VoiceAsserter { return &VoiceAsserter{wer: DefaultWER} }

// WithWER sets the word error rate Assert reports.
func (f *VoiceAsserter) WithWER(wer float64) *VoiceAsserter {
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
	status := common.TestStatusPass
	if f.wer > 0.1 {
		status = common.TestStatusFail
	}
	return common.VoiceAssertions{WER: f.wer, Passed: f.wer <= 0.1, Results: []common.TestResult{{ID: "wer", Name: "word error rate", Status: status}}}, nil
}
