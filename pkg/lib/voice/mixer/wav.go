package mixer

import (
	"encoding/binary"
	"fmt"
	"math"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const (
	// SampleRate is the only rate the mixer writes, in hertz.
	SampleRate = 8000
	// PacketSamples is the number of samples in one 20 ms RTP packet.
	PacketSamples = 160
	// PacketMs is the packet duration in milliseconds.
	PacketMs = 20

	samplesPerMs = SampleRate / 1000
	headerBytes  = 44
	clipFormat   = "wav-pcm16"
)

// WAVFormat is the AudioClip.Format of the files the mixer reads and writes.
const WAVFormat = clipFormat

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: mixer: %s", ports.ErrInvalid, fmt.Sprintf(format, args...))
}

// encodeStereo returns a 44-byte RIFF header plus interleaved 16-bit samples.
func encodeStereo(l, r []int16) []byte {
	n := len(l)
	dataBytes := n * 4
	out := make([]byte, headerBytes+dataBytes)
	copy(out[0:], "RIFF")
	binary.LittleEndian.PutUint32(out[4:], uint32(36+dataBytes))
	copy(out[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(out[16:], 16)
	binary.LittleEndian.PutUint16(out[20:], 1)
	binary.LittleEndian.PutUint16(out[22:], 2)
	binary.LittleEndian.PutUint32(out[24:], SampleRate)
	binary.LittleEndian.PutUint32(out[28:], SampleRate*4)
	binary.LittleEndian.PutUint16(out[32:], 4)
	binary.LittleEndian.PutUint16(out[34:], 16)
	copy(out[36:], "data")
	binary.LittleEndian.PutUint32(out[40:], uint32(dataBytes))
	for i := 0; i < n; i++ {
		binary.LittleEndian.PutUint16(out[headerBytes+4*i:], uint16(l[i]))
		binary.LittleEndian.PutUint16(out[headerBytes+4*i+2:], uint16(r[i]))
	}
	return out
}

type wavInfo struct {
	channels int
	rate     int
	pcm      []byte
}

// parseWAV reads a RIFF/WAVE file holding 16-bit PCM.
func parseWAV(data []byte) (wavInfo, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return wavInfo{}, invalid("not a RIFF/WAVE file")
	}
	var info wavInfo
	haveFmt := false
	for i := 12; i+8 <= len(data); {
		size := int(binary.LittleEndian.Uint32(data[i+4 : i+8]))
		body := i + 8
		switch string(data[i : i+4]) {
		case "fmt ":
			if size < 16 || body+16 > len(data) {
				return wavInfo{}, invalid("fmt chunk is truncated")
			}
			if tag := binary.LittleEndian.Uint16(data[body:]); tag != 1 {
				return wavInfo{}, invalid("WAV format tag %d is not PCM", tag)
			}
			info.channels = int(binary.LittleEndian.Uint16(data[body+2:]))
			info.rate = int(binary.LittleEndian.Uint32(data[body+4:]))
			if bits := binary.LittleEndian.Uint16(data[body+14:]); bits != 16 {
				return wavInfo{}, invalid("WAV has %d bits per sample, want 16", bits)
			}
			haveFmt = true
		case "data":
			if !haveFmt {
				return wavInfo{}, invalid("data chunk comes before the fmt chunk")
			}
			end := min(body+size, len(data))
			info.pcm = data[body:end]
			if info.channels < 1 || info.rate < 1 {
				return wavInfo{}, invalid("WAV has %d channels at %d Hz", info.channels, info.rate)
			}
			return info, nil
		}
		i = body + size + size%2
	}
	return wavInfo{}, invalid("WAV has no data chunk")
}

// decodeStereo splits a stereo 16-bit 8 kHz WAV into its channels.
func decodeStereo(data []byte) (l, r []int16, err error) {
	info, err := parseWAV(data)
	if err != nil {
		return nil, nil, err
	}
	if info.channels != 2 || info.rate != SampleRate {
		return nil, nil, invalid("WAV is %d channel(s) at %d Hz, want 2 at %d Hz", info.channels, info.rate, SampleRate)
	}
	n := len(info.pcm) / 4
	l, r = make([]int16, n), make([]int16, n)
	for i := 0; i < n; i++ {
		l[i] = int16(binary.LittleEndian.Uint16(info.pcm[4*i:]))
		r[i] = int16(binary.LittleEndian.Uint16(info.pcm[4*i+2:]))
	}
	return l, r, nil
}

// decodeClip returns the clip as mono 8 kHz samples. Several channels are
// averaged; another rate is converted by linear interpolation. Data without a
// RIFF header is read as raw 16-bit little-endian samples in the clip's own
// rate and channel count.
func decodeClip(c common.AudioClip) ([]int16, error) {
	if c.Format != "" && c.Format != clipFormat {
		return nil, invalid("clip format %q is not %s", c.Format, clipFormat)
	}
	info := wavInfo{channels: max(c.Channels, 1), rate: c.SampleRate, pcm: c.Data}
	if info.rate <= 0 {
		info.rate = SampleRate
	}
	if len(c.Data) >= 4 && string(c.Data[:4]) == "RIFF" {
		var err error
		if info, err = parseWAV(c.Data); err != nil {
			return nil, err
		}
	}
	frames := len(info.pcm) / (2 * info.channels)
	mono := make([]float64, frames)
	for i := range mono {
		var sum int
		for ch := 0; ch < info.channels; ch++ {
			sum += int(int16(binary.LittleEndian.Uint16(info.pcm[2*(i*info.channels+ch):])))
		}
		mono[i] = float64(sum) / float64(info.channels)
	}
	if info.rate != SampleRate {
		mono = resample(mono, info.rate)
	}
	out := make([]int16, len(mono))
	for i, v := range mono {
		out[i] = clamp16(v)
	}
	return out, nil
}

func resample(x []float64, rate int) []float64 {
	if len(x) == 0 {
		return x
	}
	n := len(x) * SampleRate / rate
	out := make([]float64, n)
	step := float64(rate) / SampleRate
	for i := range out {
		pos := float64(i) * step
		j := int(pos)
		frac := pos - float64(j)
		next := x[j]
		if j+1 < len(x) {
			next = x[j+1]
		}
		out[i] = x[j]*(1-frac) + next*frac
	}
	return out
}

func clamp16(v float64) int16 {
	return int16(math.Max(-32768, math.Min(32767, math.Round(v))))
}
