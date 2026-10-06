package fakes

import (
	"context"
	"fmt"
	"math"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Synthesizer returns a 440 Hz tone that lasts 60 ms per character of text
// (at least 100 ms), as mono PCM16 WAV.
type Synthesizer struct{ base }

var _ ports.Synthesizer = (*Synthesizer)(nil)

// DefaultSampleRate is used when a request names none.
const DefaultSampleRate = 8000

// NewSynthesizer returns the tone generator.
func NewSynthesizer() *Synthesizer { return &Synthesizer{} }

// Synthesize implements ports.Synthesizer.
func (f *Synthesizer) Synthesize(_ context.Context, req common.SynthRequest) (common.AudioClip, error) {
	unlock, err := f.begin("Synthesize", req.Language, fmt.Sprint(len(req.Text)))
	if err != nil {
		return common.AudioClip{}, err
	}
	defer unlock()
	if strings.TrimSpace(req.Text) == "" {
		return common.AudioClip{}, fmt.Errorf("%w: text is required", ports.ErrInvalid)
	}
	rate := req.SampleRate
	if rate <= 0 {
		rate = DefaultSampleRate
	}
	ms := max(100, 60*len(req.Text))
	n := rate * ms / 1000
	pcm := make([]byte, 0, n*2)
	for i := 0; i < n; i++ {
		v := int16(8000 * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
		pcm = append(pcm, byte(v), byte(v>>8))
	}
	return common.AudioClip{
		Format: wavFormat, SampleRate: rate, Channels: 1, DurationMs: int64(ms),
		Data: append(wavHeader(len(pcm), 1, rate), pcm...),
	}, nil
}
