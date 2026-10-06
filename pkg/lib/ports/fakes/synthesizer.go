package fakes

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Synthesizer returns a sine tone whose pitch depends on the text and whose
// length is 60 ms per character, at least 200 ms. The same request gives the
// same bytes.
type Synthesizer struct{ base }

var _ ports.Synthesizer = (*Synthesizer)(nil)

// NewSynthesizer returns a synthesizer.
func NewSynthesizer() *Synthesizer { return &Synthesizer{} }

// Synthesize implements ports.Synthesizer.
func (f *Synthesizer) Synthesize(_ context.Context, req common.SynthRequest) (common.AudioClip, error) {
	unlock, err := f.begin("Synthesize", req.Language, req.Voice, fmt.Sprintf("%d chars", len(req.Text)))
	if err != nil {
		return common.AudioClip{}, err
	}
	defer unlock()
	if req.Text == "" || req.Language == "" {
		return common.AudioClip{}, fmt.Errorf("%w: text and language are required", ports.ErrInvalid)
	}
	rate := req.SampleRate
	if rate == 0 {
		rate = 8000
	}
	h := fnv.New32a()
	h.Write([]byte(req.Text))
	freq := 200 + float64(h.Sum32()%400)
	ms := max(200, 60*len(req.Text))
	n := rate * ms / 1000
	samples := make([]int16, n)
	for i := range samples {
		samples[i] = int16(8000 * math.Sin(2*math.Pi*freq*float64(i)/float64(rate)))
	}
	return common.AudioClip{Format: WavFormat, SampleRate: rate, Channels: 1, DurationMs: int64(ms), Data: encodeWAV(samples, rate, 1)}, nil
}
