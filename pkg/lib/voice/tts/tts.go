package tts

import (
	"context"
	"errors"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/audio"
)

// Party is the side of the call that speaks.
type Party string

// The two parties of a voice scenario.
const (
	Caller Party = "caller"
	Agent  Party = "agent"
)

// MetaVoiceFallback is the Clip.Metadata key set when the requested language
// had no voice entry and a broader one was used. Its value is the language tag
// of the entry that answered.
const MetaVoiceFallback = "voice_fallback"

// Errors returned by the package. Match them with errors.Is.
var (
	// ErrRateLimited means the vendor kept answering 429 until the attempts ran out.
	ErrRateLimited = errors.New("tts: vendor rate limited the request")
	// ErrVendor means a 5xx answer or a transport failure that outlasted the retries.
	ErrVendor = errors.New("tts: vendor unavailable")
	// ErrRejected means the vendor refused the request (4xx other than 429); it is never retried.
	ErrRejected = errors.New("tts: vendor rejected the request")
	// ErrNoVoice means voices.yaml and the overrides name no voice for the language.
	ErrNoVoice = errors.New("tts: no voice for language")
	// ErrInvalidRequest means the request failed validation before any work was done.
	ErrInvalidRequest = errors.New("tts: invalid request")
)

// Request asks for one utterance.
type Request struct {
	// Text is the plain text to speak. SSML, when set, is spoken instead.
	Text string
	// SSML is a Speech Synthesis Markup Language document or fragment.
	SSML string
	// Lang is a BCP 47 tag such as es-ES.
	Lang string
	// Voice overrides the catalog choice. It is a vendor voice name.
	Voice string
	// Party picks the catalog default voice. Empty means Caller.
	Party Party
	// RunID names the run the work ledger entry is written for. Optional.
	RunID string
}

// Clip is one synthesized utterance: mono PCM16 little-endian.
type Clip struct {
	PCM        []byte
	SampleRate int
	DurationMs int64
	Vendor     string
	Voice      string
	Lang       string
	// Characters is the billable character count of the request.
	Characters int
	// CacheHit reports that the vendor was not called.
	CacheHit bool
	// Metadata carries facts about how the voice was chosen, for example MetaVoiceFallback.
	Metadata map[string]string
}

// WAV returns the clip as a mono PCM16 WAV file.
func (c Clip) WAV() []byte { return audio.EncodeWAV(c.PCM, c.SampleRate, 1) }

// Synthesizer turns a request into a clip.
type Synthesizer interface {
	Synthesize(ctx context.Context, req Request) (Clip, error)
}
