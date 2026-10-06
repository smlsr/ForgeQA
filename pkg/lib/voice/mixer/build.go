package mixer

import (
	"context"
	"math"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

const (
	// DefaultGapMs is the silence between sequential turns when a turn names none.
	DefaultGapMs = 600
	// DefaultLeadInMs is the lead-in when neither the scenario nor the route names one.
	DefaultLeadInMs = 3000
	// TargetRMSdBFS is the loudness each channel's speech is normalized to.
	TargetRMSdBFS = -20.0
	// MaxDurationMs bounds the length of one authored call.
	MaxDurationMs = 10 * 60 * 1000

	fullScale = 32768.0
	// ceiling is the highest sample a channel may reach after additive mixing.
	ceiling = 32000.0
)

// Clip is the audio of one turn: wav-pcm16, mono or stereo, at any rate.
type Clip = common.AudioClip

// WAV is the authored recording and what a twoway template needs to know of it.
type WAV struct {
	// Bytes is the RIFF file: 2 channels, 16 bit, 8000 Hz.
	Bytes []byte
	// DurationMs is the length rounded up to a whole millisecond.
	DurationMs int
	// Samples is the number of samples per channel.
	Samples int
	// Packets is ceil(Samples/160), the audioPackets of the template.
	Packets int
	// ChannelMap names the channel (L or R) of each party.
	ChannelMap map[string]string
}

// AudioLengthSec is the audioLength of the template.
func (w WAV) AudioLengthSec() float64 { return float64(w.Samples) / SampleRate }

// Meta returns the metadata the twoway compiler needs, for a WAV stored as filename.
func (w WAV) Meta(filename string) common.WavMeta {
	return common.WavMeta{Filename: filename, LengthSec: w.AudioLengthSec(), Packets: w.Packets}
}

// TimelineEntry is where one turn sits in the WAV.
type TimelineEntry struct {
	TurnIdx int    `json:"turnIdx"`
	Party   string `json:"party"`
	StartMs int    `json:"startMs"`
	EndMs   int    `json:"endMs"`
	DTMF    string `json:"dtmf,omitempty"`
}

// Option changes how Build resolves a default.
type Option func(*options)

type options struct{ routeLeadInMs int }

// WithRouteLeadIn sets the route's greetingLeadInMs, used when the scenario's
// audio.leadInMs is unset.
func WithRouteLeadIn(ms int) Option { return func(o *options) { o.routeLeadInMs = ms } }

type config struct {
	leadInMs    int
	hangupMs    int
	mulaw       bool
	channel     map[string]int
	channelName map[string]string
}

func channelIndex(name string) (int, bool) {
	switch name {
	case "L":
		return 0, true
	case "R":
		return 1, true
	}
	return 0, false
}

func resolve(sc common.VoiceScenario, opts []Option) (config, error) {
	var o options
	for _, f := range opts {
		f(&o)
	}
	var audio common.VoiceAudio
	if sc.Audio != nil {
		audio = *sc.Audio
	}
	if audio.SampleRate != 0 && audio.SampleRate != SampleRate {
		return config{}, invalid("sample rate %d is not %d", audio.SampleRate, SampleRate)
	}
	cfg := config{mulaw: true, channel: map[string]int{}, channelName: map[string]string{}}
	switch audio.Codec {
	case "", "pcmu":
	case "pcm16":
		cfg.mulaw = false
	default:
		return config{}, invalid("codec %q is not pcmu or pcm16", audio.Codec)
	}
	for _, p := range []struct{ party, set, def string }{
		{"caller", audio.Channels.Caller, "L"},
		{"agent", audio.Channels.Agent, "R"},
	} {
		name := p.def
		if p.set != "" {
			name = p.set
		}
		idx, ok := channelIndex(name)
		if !ok {
			return config{}, invalid("channel %q for the %s is not L or R", name, p.party)
		}
		cfg.channel[p.party], cfg.channelName[p.party] = idx, name
	}
	if cfg.channel["caller"] == cfg.channel["agent"] {
		return config{}, invalid("caller and agent share channel %s", cfg.channelName["caller"])
	}
	if audio.LeadInMs < 0 || audio.HangupOffsetMs < 0 {
		return config{}, invalid("leadInMs and hangupOffsetMs must not be negative")
	}
	cfg.leadInMs = DefaultLeadInMs
	switch {
	case audio.LeadInMs > 0:
		cfg.leadInMs = audio.LeadInMs
	case o.routeLeadInMs > 0:
		cfg.leadInMs = o.routeLeadInMs
	}
	cfg.hangupMs = audio.HangupOffsetMs
	return cfg, nil
}

type placed struct {
	turn  int
	ch    int
	start int
	clip  []int16
	tones []float64
}

func (p placed) end() int { return p.start + len(p.clip) + len(p.tones) }

func alignUp(samples int) int {
	return (samples + PacketSamples - 1) / PacketSamples * PacketSamples
}

// Build authors the WAV of a scenario. clips holds the audio of each turn by
// its index in sc.Turns; a turn with DTMF may have no clip. Defaults and rules
// are in docs/technical/voice/wav-authoring-twoway.md. Invalid input returns
// ports.ErrInvalid.
func Build(ctx context.Context, sc common.VoiceScenario, clips map[int]Clip, opts ...Option) (WAV, []TimelineEntry, error) {
	cfg, err := resolve(sc, opts)
	if err != nil {
		return WAV{}, nil, err
	}
	if len(sc.Turns) == 0 {
		return WAV{}, nil, invalid("scenario has no turns")
	}
	for idx := range clips {
		if idx < 0 || idx >= len(sc.Turns) {
			return WAV{}, nil, invalid("clip for turn %d but the scenario has %d turns", idx, len(sc.Turns))
		}
	}
	turns, err := place(ctx, sc, clips, cfg)
	if err != nil {
		return WAV{}, nil, err
	}
	total := 0
	for _, p := range turns {
		total = max(total, p.end())
	}
	total += cfg.hangupMs * samplesPerMs
	if total > MaxDurationMs*samplesPerMs {
		return WAV{}, nil, invalid("call is longer than %d ms", MaxDurationMs)
	}

	gains := channelGains(turns)
	var mix [2][]float64
	mix[0], mix[1] = make([]float64, total), make([]float64, total)
	for _, p := range turns {
		dst := mix[p.ch]
		for i, v := range p.clip {
			dst[p.start+i] += float64(v) * gains[p.ch]
		}
		for i, v := range p.tones {
			dst[p.start+len(p.clip)+i] += v
		}
	}
	var pcm [2][]int16
	for ch := range mix {
		limit(mix[ch])
		pcm[ch] = make([]int16, total)
		for i, v := range mix[ch] {
			pcm[ch][i] = clamp16(v)
		}
		if cfg.mulaw {
			mulawRoundTrip(pcm[ch])
		}
	}

	wav := WAV{
		Bytes:      encodeStereo(pcm[0], pcm[1]),
		DurationMs: ceilDiv(total, samplesPerMs),
		Samples:    total,
		Packets:    ceilDiv(total, PacketSamples),
		ChannelMap: map[string]string{"caller": cfg.channelName["caller"], "agent": cfg.channelName["agent"]},
	}
	timeline := make([]TimelineEntry, len(turns))
	for i, p := range turns {
		timeline[i] = TimelineEntry{
			TurnIdx: p.turn, Party: sc.Turns[p.turn].Party,
			StartMs: p.start / samplesPerMs, EndMs: ceilDiv(p.end(), samplesPerMs), DTMF: sc.Turns[p.turn].DTMF,
		}
	}
	return wav, timeline, nil
}

func ceilDiv(a, b int) int { return (a + b - 1) / b }

// place decodes the clips and decides where each turn starts.
func place(ctx context.Context, sc common.VoiceScenario, clips map[int]Clip, cfg config) ([]placed, error) {
	leadIn := cfg.leadInMs * samplesPerMs
	var out []placed
	cursor := 0
	for i, t := range sc.Turns {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ch, ok := cfg.channel[t.Party]
		if !ok {
			return nil, invalid("turn %d party %q is not caller or agent", i, t.Party)
		}
		if t.StartMs < 0 || t.GapMs < 0 {
			return nil, invalid("turn %d has a negative startMs or gapMs", i)
		}
		p := placed{turn: i, ch: ch}
		if c, have := clips[i]; have {
			clip, err := decodeClip(c)
			if err != nil {
				return nil, invalid("turn %d clip: %v", i, err)
			}
			p.clip = clip
		}
		if t.DTMF != "" {
			tones, err := dtmfSamples(t.DTMF)
			if err != nil {
				return nil, invalid("turn %d: %v", i, err)
			}
			p.tones = tones
		}
		if len(p.clip)+len(p.tones) == 0 {
			return nil, invalid("turn %d has no audio: give it a clip or dtmf digits", i)
		}

		explicit := t.StartMs * samplesPerMs
		var start int
		switch {
		case len(out) == 0 || explicit > 0:
			start = max(leadIn, explicit)
		case t.Overlap:
			prev := out[len(out)-1]
			start = prev.start + (prev.end()-prev.start)/2
		default:
			gap := t.GapMs
			if gap == 0 {
				gap = DefaultGapMs
			}
			start = cursor + gap*samplesPerMs
		}
		p.start = alignUp(start)
		if len(out) > 0 && explicit > 0 && !t.Overlap && p.start < cursor {
			return nil, invalid("turn %d starts at %d ms before the audio before it ends at %d ms; set overlap", i, p.start/samplesPerMs, cursor/samplesPerMs)
		}
		cursor = max(cursor, p.end())
		out = append(out, p)
	}
	return out, nil
}

// channelGains returns, per channel, the gain that brings the RMS of that
// channel's clips to TargetRMSdBFS. Tones are not part of the measurement.
func channelGains(turns []placed) [2]float64 {
	var sumSq [2]float64
	var count [2]int
	for _, p := range turns {
		for _, v := range p.clip {
			sumSq[p.ch] += float64(v) * float64(v)
		}
		count[p.ch] += len(p.clip)
	}
	target := fullScale * math.Pow(10, TargetRMSdBFS/20)
	gains := [2]float64{1, 1}
	for ch := range gains {
		if count[ch] == 0 || sumSq[ch] == 0 {
			continue
		}
		gains[ch] = target / math.Sqrt(sumSq[ch]/float64(count[ch]))
	}
	return gains
}

// limit scales x down so its peak does not pass ceiling.
func limit(x []float64) {
	var peak float64
	for _, v := range x {
		peak = math.Max(peak, math.Abs(v))
	}
	if peak <= ceiling {
		return
	}
	scale := ceiling / peak
	for i := range x {
		x[i] *= scale
	}
}
