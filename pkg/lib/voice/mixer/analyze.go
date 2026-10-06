package mixer

import (
	"math"
	"sort"
	"strings"
)

const (
	// SilenceFloorDBFS is what a silent window reports.
	SilenceFloorDBFS = -120.0
	// silenceThresholdDBFS is the RMS under which a 20 ms frame counts as silent.
	silenceThresholdDBFS = -50.0
)

// Span is a time range in milliseconds.
type Span struct {
	StartMs int `json:"startMs"`
	EndMs   int `json:"endMs"`
}

// ChannelStats describes one channel of a WAV.
type ChannelStats struct {
	Name     string  `json:"name"`
	RMSdBFS  float64 `json:"rmsDbfs"`
	PeakdBFS float64 `json:"peakDbfs"`
	// FirstSoundMs is the millisecond of the first non-zero sample, or -1.
	FirstSoundMs int `json:"firstSoundMs"`
	// Silence lists the 20 ms-grained stretches under -50 dBFS RMS.
	Silence []Span `json:"silence"`
}

// Analysis is what Analyze reads from a WAV.
type Analysis struct {
	Samples    int             `json:"samples"`
	DurationMs int             `json:"durationMs"`
	Packets    int             `json:"packets"`
	Channels   [2]ChannelStats `json:"channels"`
	// DTMF lists detected digits of both channels by start time.
	DTMF []DTMFEvent `json:"dtmf"`

	pcm [2][]int16
}

// Analyze reads a stereo 16-bit 8 kHz WAV: per-channel RMS and peak, the
// silence map, and the DTMF digits found with a Goertzel detector. It returns
// ports.ErrInvalid for any other format.
func Analyze(wav []byte) (Analysis, error) {
	l, r, err := decodeStereo(wav)
	if err != nil {
		return Analysis{}, err
	}
	a := Analysis{
		Samples:    len(l),
		DurationMs: ceilDiv(len(l), samplesPerMs),
		Packets:    ceilDiv(len(l), PacketSamples),
		pcm:        [2][]int16{l, r},
	}
	for ch, name := range []string{"L", "R"} {
		x := a.pcm[ch]
		a.Channels[ch] = ChannelStats{
			Name: name, RMSdBFS: rmsDBFS(x), PeakdBFS: peakDBFS(x),
			FirstSoundMs: firstSoundMs(x), Silence: silenceMap(x),
		}
		a.DTMF = append(a.DTMF, detectDTMF(name, x)...)
	}
	sortEvents(a.DTMF)
	return a, nil
}

// RMSdBFS is the RMS level of channel ("L" or "R") between fromMs and toMs.
// A window outside the WAV is clipped to it; an empty or silent one returns
// SilenceFloorDBFS.
func (a Analysis) RMSdBFS(channel string, fromMs, toMs int) float64 {
	ch, ok := channelIndex(channel)
	if !ok {
		return SilenceFloorDBFS
	}
	x := a.pcm[ch]
	from, to := max(fromMs*samplesPerMs, 0), min(toMs*samplesPerMs, len(x))
	if from >= to {
		return SilenceFloorDBFS
	}
	return rmsDBFS(x[from:to])
}

// DigitsIn returns, in order, the digits detected on channel whose events lie
// inside [fromMs, toMs].
func (a Analysis) DigitsIn(channel string, fromMs, toMs int) string {
	var b strings.Builder
	for _, e := range a.DTMF {
		if e.Channel == channel && e.StartMs >= fromMs && e.EndMs <= toMs {
			b.WriteString(e.Digit)
		}
	}
	return b.String()
}

// Digits returns, in order, every digit detected on channel.
func (a Analysis) Digits(channel string) string {
	return a.DigitsIn(channel, 0, math.MaxInt)
}

func sortEvents(ev []DTMFEvent) {
	sort.SliceStable(ev, func(i, j int) bool { return ev[i].StartMs < ev[j].StartMs })
}

func dbfs(rms float64) float64 {
	if rms <= 0 {
		return SilenceFloorDBFS
	}
	return math.Max(SilenceFloorDBFS, 20*math.Log10(rms/fullScale))
}

func rmsDBFS(x []int16) float64 {
	if len(x) == 0 {
		return SilenceFloorDBFS
	}
	var sum float64
	for _, v := range x {
		sum += float64(v) * float64(v)
	}
	return dbfs(math.Sqrt(sum / float64(len(x))))
}

func peakDBFS(x []int16) float64 {
	var peak float64
	for _, v := range x {
		peak = math.Max(peak, math.Abs(float64(v)))
	}
	return dbfs(peak)
}

func firstSoundMs(x []int16) int {
	for i, v := range x {
		if v != 0 {
			return i / samplesPerMs
		}
	}
	return -1
}

func silenceMap(x []int16) []Span {
	var spans []Span
	open := -1
	closeAt := func(endSample int) {
		if open >= 0 {
			spans = append(spans, Span{StartMs: open / samplesPerMs, EndMs: ceilDiv(endSample, samplesPerMs)})
			open = -1
		}
	}
	for pos := 0; pos < len(x); pos += PacketSamples {
		end := min(pos+PacketSamples, len(x))
		if rmsDBFS(x[pos:end]) < silenceThresholdDBFS {
			if open < 0 {
				open = pos
			}
		} else {
			closeAt(pos)
		}
	}
	closeAt(len(x))
	return spans
}
