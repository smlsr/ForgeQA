package portstest

import (
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// SynthesizerSuite runs the Synthesizer conformance cases.
func SynthesizerSuite(t T, newSynth func() ports.Synthesizer) {
	t.Helper()
	run(t, "synthesize_returns_audio_with_a_duration", func(t T) {
		clip, err := newSynth().Synthesize(ctx(), common.SynthRequest{Text: "Hello, how can I help?", Language: "en-US", SampleRate: 8000})
		fatalIf(t, err, "Synthesize")
		if len(clip.Data) == 0 || clip.DurationMs <= 0 || clip.SampleRate != 8000 || clip.Format == "" {
			t.Errorf("clip = format %q rate %d duration %d bytes %d", clip.Format, clip.SampleRate, clip.DurationMs, len(clip.Data))
		}
	})
	run(t, "empty_text_is_invalid", func(t T) {
		_, err := newSynth().Synthesize(ctx(), common.SynthRequest{Language: "en-US"})
		wantErr(t, err, ports.ErrInvalid, "Synthesize(empty)")
	})
}
