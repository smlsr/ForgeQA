package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Mixer builds the stereo call recording of a voice scenario from its clips.
type Mixer interface {
	// Build lays clips out on the two channels as the scenario's turns say and
	// returns the WAV. No clips returns ErrInvalid.
	Build(ctx context.Context, scenario common.VoiceScenario, clips []common.AudioClip) (common.AudioClip, error)
}
