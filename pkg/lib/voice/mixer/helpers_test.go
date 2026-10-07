package mixer

import (
	"context"
	"encoding/binary"
	"math"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// rawTone is a mono 8 kHz clip of a sine, without a RIFF header.
func rawTone(freq float64, ms int, amp float64) Clip {
	n := ms * samplesPerMs
	data := make([]byte, 2*n)
	for i := 0; i < n; i++ {
		v := int16(amp * math.Sin(2*math.Pi*freq*float64(i)/SampleRate))
		binary.LittleEndian.PutUint16(data[2*i:], uint16(v))
	}
	return Clip{Format: WAVFormat, SampleRate: SampleRate, Channels: 1, DurationMs: int64(ms), Data: data}
}

// riffClip is a RIFF clip of channels interleaved samples at rate.
func riffClip(rate, channels int, samples []int16) Clip {
	data := make([]byte, 44+2*len(samples))
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(36+2*len(samples)))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], uint16(channels))
	binary.LittleEndian.PutUint32(data[24:], uint32(rate))
	binary.LittleEndian.PutUint32(data[28:], uint32(rate*channels*2))
	binary.LittleEndian.PutUint16(data[32:], uint16(2*channels))
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(2*len(samples)))
	for i, v := range samples {
		binary.LittleEndian.PutUint16(data[44+2*i:], uint16(v))
	}
	return Clip{Format: WAVFormat, SampleRate: rate, Channels: channels, Data: data}
}

func scenario(audio *common.VoiceAudio, turns ...common.VoiceTurn) common.VoiceScenario {
	return common.VoiceScenario{ID: "01SCN", Name: "greeting", Route: "12345", Turns: turns, Audio: audio}
}

func caller(t common.VoiceTurn) common.VoiceTurn { t.Party = "caller"; return t }
func agent(t common.VoiceTurn) common.VoiceTurn  { t.Party = "agent"; return t }

func mustBuild(t *testing.T, sc common.VoiceScenario, clips map[int]Clip, opts ...Option) (WAV, []TimelineEntry, Analysis) {
	t.Helper()
	w, tl, err := Build(context.Background(), sc, clips, opts...)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	a, err := Analyze(w.Bytes)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	return w, tl, a
}

func toInt16(x []float64) []int16 {
	out := make([]int16, len(x))
	for i, v := range x {
		out[i] = clamp16(v)
	}
	return out
}
