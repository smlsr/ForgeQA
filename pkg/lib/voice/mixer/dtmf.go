package mixer

import (
	"math"
	"strings"
)

const (
	dtmfOnSamples  = 100 * samplesPerMs
	dtmfOffSamples = 100 * samplesPerMs
	// dtmfToneAmp is the amplitude of each of the two tones as a share of full
	// scale; their sum peaks at 0.5, which is -6 dBFS.
	dtmfToneAmp = 0.25

	keypad = "123A456B789C*0#D"

	detectBlock     = 40 * samplesPerMs
	detectHop       = PacketMs * samplesPerMs
	detectMinRMS    = 200.0
	detectMinShare  = 0.8
	detectToneShare = 0.25
	detectMaxOther  = 0.1
	detectMinBlocks = 2
)

var (
	dtmfRows = [4]float64{697, 770, 852, 941}
	dtmfCols = [4]float64{1209, 1336, 1477, 1633}
)

func dtmfFreqs(digit byte) (row, col float64, ok bool) {
	i := strings.IndexByte(keypad, digit)
	if i < 0 {
		return 0, 0, false
	}
	return dtmfRows[i/4], dtmfCols[i%4], true
}

// dtmfSamples renders digits as dual tones, 100 ms on and 100 ms off each,
// at -6 dBFS peak. Samples are in units of the 16-bit scale.
func dtmfSamples(digits string) ([]float64, error) {
	out := make([]float64, 0, len(digits)*(dtmfOnSamples+dtmfOffSamples))
	for i := 0; i < len(digits); i++ {
		row, col, ok := dtmfFreqs(digits[i])
		if !ok {
			return nil, invalid("dtmf digit %q is not one of 0-9 A-D * #", digits[i])
		}
		for n := 0; n < dtmfOnSamples; n++ {
			t := float64(n) / SampleRate
			out = append(out, fullScale*dtmfToneAmp*(math.Sin(2*math.Pi*row*t)+math.Sin(2*math.Pi*col*t)))
		}
		out = append(out, make([]float64, dtmfOffSamples)...)
	}
	return out, nil
}

// goertzel returns the squared magnitude of the DFT of x at freq.
func goertzel(x []int16, freq float64) float64 {
	coeff := 2 * math.Cos(2*math.Pi*freq/SampleRate)
	var s1, s2 float64
	for _, v := range x {
		s := float64(v) + coeff*s1 - s2
		s2, s1 = s1, s
	}
	return s1*s1 + s2*s2 - coeff*s1*s2
}

// blockDigit names the DTMF digit in x, or 0 when x holds none. A digit needs
// one row tone and one column tone that together carry detectMinShare of the
// block's energy while every other keypad tone stays quiet.
func blockDigit(x []int16) byte {
	var energy float64
	for _, v := range x {
		energy += float64(v) * float64(v)
	}
	n := float64(len(x))
	if math.Sqrt(energy/n) < detectMinRMS {
		return 0
	}
	share := func(f float64) float64 { return 2 * goertzel(x, f) / (n * energy) }
	var rowShare, colShare [4]float64
	bestRow, bestCol := 0, 0
	for i := range dtmfRows {
		rowShare[i], colShare[i] = share(dtmfRows[i]), share(dtmfCols[i])
		if rowShare[i] > rowShare[bestRow] {
			bestRow = i
		}
		if colShare[i] > colShare[bestCol] {
			bestCol = i
		}
	}
	sum := rowShare[bestRow] + colShare[bestCol]
	if sum < detectMinShare || rowShare[bestRow] < detectToneShare || colShare[bestCol] < detectToneShare {
		return 0
	}
	for i := range dtmfRows {
		if (i != bestRow && rowShare[i] > detectMaxOther*sum) || (i != bestCol && colShare[i] > detectMaxOther*sum) {
			return 0
		}
	}
	return keypad[bestRow*4+bestCol]
}

// DTMFEvent is one detected digit. Times are on a 20 ms grid.
type DTMFEvent struct {
	Channel string `json:"channel"`
	Digit   string `json:"digit"`
	StartMs int    `json:"startMs"`
	EndMs   int    `json:"endMs"`
}

// detectDTMF scans x in 40 ms blocks every 20 ms. Adjacent blocks with the same
// digit form one event; a single block is treated as noise.
func detectDTMF(channel string, x []int16) []DTMFEvent {
	var events []DTMFEvent
	var cur byte
	start, blocks := 0, 0
	flush := func(end int) {
		if cur != 0 && blocks >= detectMinBlocks {
			events = append(events, DTMFEvent{Channel: channel, Digit: string(cur), StartMs: start / samplesPerMs, EndMs: end / samplesPerMs})
		}
		cur, blocks = 0, 0
	}
	lastEnd := 0
	for pos := 0; pos+detectBlock <= len(x); pos += detectHop {
		d := blockDigit(x[pos : pos+detectBlock])
		switch {
		case d != 0 && d == cur:
			blocks++
		case d != 0:
			flush(lastEnd)
			cur, start, blocks = d, pos, 1
		default:
			flush(lastEnd)
		}
		lastEnd = pos + detectBlock
	}
	flush(lastEnd)
	return events
}
