package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Mixer lays the clips end to end, one per turn in order. The caller's turns
// go to the left channel and every other party's to the right. A turn's GapMs
// of silence comes before its clip.
type Mixer struct{ base }

var _ ports.Mixer = (*Mixer)(nil)

// NewMixer returns the stereo builder.
func NewMixer() *Mixer { return &Mixer{} }

// Build implements ports.Mixer.
func (f *Mixer) Build(_ context.Context, scenario common.VoiceScenario, clips []common.AudioClip) (common.AudioClip, error) {
	unlock, err := f.begin("Build", scenario.ID, fmt.Sprint(len(clips)))
	if err != nil {
		return common.AudioClip{}, err
	}
	defer unlock()
	if len(clips) == 0 {
		return common.AudioClip{}, fmt.Errorf("%w: no clips to mix", ports.ErrInvalid)
	}
	rate := clips[0].SampleRate
	if rate <= 0 {
		rate = DefaultSampleRate
	}
	var left, right []int16
	for i, c := range clips {
		party := "caller"
		if i < len(scenario.Turns) {
			party = scenario.Turns[i].Party
		} else if i%2 == 1 {
			party = "agent"
		}
		var gap int
		if i < len(scenario.Turns) {
			gap = rate * scenario.Turns[i].GapMs / 1000
		}
		samples := toSamples(pcm16(c.Data))
		pad := make([]int16, gap+len(samples))
		copy(pad[gap:], samples)
		silence := make([]int16, len(pad))
		if party == "caller" {
			left, right = append(left, pad...), append(right, silence...)
		} else {
			left, right = append(left, silence...), append(right, pad...)
		}
	}
	pcm := make([]byte, 0, len(left)*4)
	for i := range left {
		pcm = append(pcm, byte(left[i]), byte(left[i]>>8), byte(right[i]), byte(right[i]>>8))
	}
	return common.AudioClip{
		Format: wavFormat, SampleRate: rate, Channels: 2, DurationMs: int64(len(left)) * 1000 / int64(rate),
		Data: append(wavHeader(len(pcm), 2, rate), pcm...),
	}, nil
}

func toSamples(pcm []byte) []int16 {
	out := make([]int16, len(pcm)/2)
	for i := range out {
		out[i] = int16(uint16(pcm[2*i]) | uint16(pcm[2*i+1])<<8)
	}
	return out
}
