package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Synthesizer turns text into speech with a text-to-speech vendor or a mock.
type Synthesizer interface {
	// Synthesize returns one utterance. Empty text returns ErrInvalid.
	Synthesize(ctx context.Context, req common.SynthRequest) (common.AudioClip, error)
}
