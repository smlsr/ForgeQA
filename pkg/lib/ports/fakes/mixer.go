package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Mixer lays mono clips out one after another, even clips on the left channel
// and odd clips on the right, and returns a stereo 16-bit WAV.
type Mixer struct{ base }

var _ ports.Mixer = (*Mixer)(nil)

// NewMixer returns a mixer.
func NewMixer() *Mixer { return &Mixer{} }

// Build implements ports.Mixer. Every clip must be mono wav-pcm16 at one sample rate.
func (f *Mixer) Build(_ context.Context, scenario common.VoiceScenario, clips []common.AudioClip) (common.AudioClip, error) {
	unlock, err := f.begin("Build", scenario.ID, fmt.Sprintf("%d clips", len(clips)))
	if err != nil {
		return common.AudioClip{}, err
	}
	defer unlock()
	if len(clips) == 0 {
		return common.AudioClip{}, fmt.Errorf("%w: at least one clip is required", ports.ErrInvalid)
	}
	var out []int16
	rate := 0
	for i, c := range clips {
		if c.Format != WavFormat {
			return common.AudioClip{}, fmt.Errorf("%w: clip %d has format %q, want %s", ports.ErrInvalid, i, c.Format, WavFormat)
		}
		samples, r, ch, err := decodeWAV(c.Data)
		if err != nil || ch != 1 {
			return common.AudioClip{}, fmt.Errorf("%w: clip %d must be mono wav-pcm16 (%v)", ports.ErrInvalid, i, err)
		}
		if rate == 0 {
			rate = r
		} else if r != rate {
			return common.AudioClip{}, fmt.Errorf("%w: clip %d is %d Hz, want %d Hz", ports.ErrInvalid, i, r, rate)
		}
		for _, s := range samples {
			frame := [2]int16{}
			frame[i%2] = s
			out = append(out, frame[0], frame[1])
		}
	}
	frames := len(out) / 2
	return common.AudioClip{Format: WavFormat, SampleRate: rate, Channels: 2, DurationMs: int64(frames) * 1000 / int64(rate), Data: encodeWAV(out, rate, 2)}, nil
}
