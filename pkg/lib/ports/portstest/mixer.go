package portstest

import (
	"bytes"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// MixerSuite runs the Mixer conformance cases.
func MixerSuite(t T, newMixer func() ports.Mixer) {
	t.Helper()
	scenario := common.VoiceScenario{ID: "01SCN", Name: "greeting", Turns: []common.VoiceTurn{{Party: "caller", Text: "hi"}, {Party: "agent", Text: "hello"}}}
	clips := []common.AudioClip{
		{Format: "wav-pcm16", SampleRate: 8000, Channels: 1, DurationMs: 100, Data: wavBytes(800)},
		{Format: "wav-pcm16", SampleRate: 8000, Channels: 1, DurationMs: 100, Data: wavBytes(800)},
	}
	run(t, "build_returns_a_stereo_riff_wave", func(t T) {
		out, err := newMixer().Build(ctx(), scenario, clips)
		fatalIf(t, err, "Build")
		if out.Channels != 2 || !bytes.HasPrefix(out.Data, []byte("RIFF")) || !bytes.Equal(out.Data[8:12], []byte("WAVE")) {
			t.Errorf("output channels=%d header=%q", out.Channels, out.Data[:min(12, len(out.Data))])
		}
		if out.DurationMs < 200 {
			t.Errorf("duration %d ms is shorter than the two clips (200 ms)", out.DurationMs)
		}
	})
	run(t, "no_clips_is_invalid", func(t T) {
		_, err := newMixer().Build(ctx(), scenario, nil)
		wantErr(t, err, ports.ErrInvalid, "Build(no clips)")
	})
}

// wavBytes returns a mono 8 kHz PCM16 WAV holding n zero samples.
func wavBytes(n int) []byte {
	data := make([]byte, n*2)
	var b bytes.Buffer
	b.WriteString("RIFF")
	writeLE32(&b, uint32(36+len(data)))
	b.WriteString("WAVEfmt ")
	writeLE32(&b, 16)
	writeLE16(&b, 1)
	writeLE16(&b, 1)
	writeLE32(&b, 8000)
	writeLE32(&b, 16000)
	writeLE16(&b, 2)
	writeLE16(&b, 16)
	b.WriteString("data")
	writeLE32(&b, uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}

func writeLE32(b *bytes.Buffer, v uint32) {
	b.Write([]byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)})
}
func writeLE16(b *bytes.Buffer, v uint16) { b.Write([]byte{byte(v), byte(v >> 8)}) }
