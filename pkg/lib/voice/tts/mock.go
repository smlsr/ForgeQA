package tts

import (
	"bytes"
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"os/exec"
	"strings"
	"unicode"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/audio"
)

const (
	mockDefaultRate  = 16000
	mockDefaultMsPer = 50
	mockAmplitude    = 6000
	mockRampMs       = 5
	espeakBinary     = "espeak-ng"
)

// mockTones are single frequencies at least 40 Hz away from every DTMF row and
// column, so a mock clip never decodes as a keypress.
var mockTones = []float64{330, 392, 440, 523, 587, 1046, 1100, 1568, 1760, 2093, 2349, 2637}

// MockConfig tunes the mock vendor. The zero value is the deterministic tone
// generator at 16 kHz with 50 ms per character.
type MockConfig struct {
	// Rate is the vendor-side sample rate; zero means 16000.
	Rate int
	// MsPerRune is the length of one character; zero means 50.
	MsPerRune int
	// Espeak speaks the text with espeak-ng when the binary is on PATH and
	// falls back to tones when it is not. Off by default so output is byte
	// identical on every machine.
	Espeak bool
	// EspeakRun replaces the espeak-ng process in tests. It returns a WAV.
	EspeakRun func(ctx context.Context, lang, text string) ([]byte, error)
}

// Mock is a vendor that needs no network and no key. Each non-space character
// becomes a short sine tone chosen from the character and the voice, and each
// space is silence, so the clip is deterministic and its duration is
// proportional to the text length.
type Mock struct{ cfg MockConfig }

// NewMock returns the mock vendor.
func NewMock(cfg MockConfig) *Mock {
	if cfg.Rate <= 0 {
		cfg.Rate = mockDefaultRate
	}
	if cfg.MsPerRune <= 0 {
		cfg.MsPerRune = mockDefaultMsPer
	}
	return &Mock{cfg: cfg}
}

// Name implements Backend.
func (*Mock) Name() string { return VendorMock }

// Synthesize implements Backend.
func (m *Mock) Synthesize(ctx context.Context, req BackendRequest) (Audio, error) {
	if err := ctx.Err(); err != nil {
		return Audio{}, err
	}
	text := plainText(req.Text, req.SSML)
	if run := m.espeak(); run != nil {
		wav, err := run(ctx, req.Lang, text)
		if err != nil {
			return Audio{}, fmt.Errorf("%w: espeak-ng: %v", ErrVendor, err)
		}
		return decodeVendorWAV(VendorMock, wav)
	}
	return Audio{PCM: audio.SamplesToBytes(m.tones(req.Voice, text)), SampleRate: m.cfg.Rate}, nil
}

// espeak returns the speech function to use, or nil for tones.
func (m *Mock) espeak() func(ctx context.Context, lang, text string) ([]byte, error) {
	if !m.cfg.Espeak {
		return nil
	}
	if m.cfg.EspeakRun != nil {
		return m.cfg.EspeakRun
	}
	if _, err := exec.LookPath(espeakBinary); err != nil {
		return nil
	}
	return runEspeak
}

func (m *Mock) tones(voice, text string) []int16 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(voice))
	shift := int(h.Sum32() % uint32(len(mockTones)))
	seg := m.cfg.Rate * m.cfg.MsPerRune / 1000
	ramp := min(m.cfg.Rate*mockRampMs/1000, seg/2)
	out := make([]int16, 0, seg*len(text))
	for _, r := range text {
		if unicode.IsSpace(r) {
			out = append(out, make([]int16, seg)...)
			continue
		}
		freq := mockTones[(int(r)+shift)%len(mockTones)]
		for i := 0; i < seg; i++ {
			env := 1.0
			if ramp > 0 {
				if i < ramp {
					env = float64(i) / float64(ramp)
				} else if i >= seg-ramp {
					env = float64(seg-1-i) / float64(ramp)
				}
			}
			v := mockAmplitude * env * math.Sin(2*math.Pi*freq*float64(i)/float64(m.cfg.Rate))
			out = append(out, int16(math.Round(v)))
		}
	}
	return out
}

// runEspeak speaks text with espeak-ng and returns its WAV. The text goes in on
// stdin so it never shows in a process list or an error message.
func runEspeak(ctx context.Context, lang, text string) ([]byte, error) {
	voice, _, _ := strings.Cut(lang, "-")
	cmd := exec.CommandContext(ctx, espeakBinary, "-v", voice, "--stdout", "--stdin")
	cmd.Stdin = strings.NewReader(text)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("exit: %w", err)
	}
	return out.Bytes(), nil
}
