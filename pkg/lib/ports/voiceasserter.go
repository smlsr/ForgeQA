package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// VoiceAsserter runs the agent-side voice assertions (WER, chrF, timing) over a call.
type VoiceAsserter interface {
	// Assert scores result against the scenario's expectations.
	Assert(ctx context.Context, result common.TwowayRunResult, scenario common.VoiceScenario) (common.VoiceAssertions, error)
}
