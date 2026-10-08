package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// ErrFormat means the bytes are not a PCM16 WAV or raw PCM16 stream.
var ErrFormat = errors.New("audio: unsupported format")

const wavHeaderLen = 44

// WAV is the decoded content of a PCM16 WAV file.
type WAV struct {
	PCM        []byte
	SampleRate int
	Channels   int
}

// EncodeWAV wraps little-endian PCM16 bytes in a 44-byte RIFF/WAVE header.
func EncodeWAV(pcm []byte, sampleRate, channels int) []byte {
	out := make([]byte, wavHeaderLen, wavHeaderLen+len(pcm))
	copy(out[0:], "RIFF")
	binary.LittleEndian.PutUint32(out[4:], uint32(36+len(pcm)))
	copy(out[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(out[16:], 16)
	binary.LittleEndian.PutUint16(out[20:], 1)
	binary.LittleEndian.PutUint16(out[22:], uint16(channels))
	binary.LittleEndian.PutUint32(out[24:], uint32(sampleRate))
	binary.LittleEndian.PutUint32(out[28:], uint32(sampleRate*channels*2))
	binary.LittleEndian.PutUint16(out[32:], uint16(channels*2))
	binary.LittleEndian.PutUint16(out[34:], 16)
	copy(out[36:], "data")
	binary.LittleEndian.PutUint32(out[40:], uint32(len(pcm)))
	return append(out, pcm...)
}

// DecodeWAV reads a PCM16 WAV. A data chunk whose declared size runs past the
// end of the input (streamed output from tools that cannot seek back) is
// clamped to the bytes present. Compressed or non-16-bit WAVs return ErrFormat.
func DecodeWAV(data []byte) (WAV, error) {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return WAV{}, fmt.Errorf("%w: not a RIFF/WAVE file", ErrFormat)
	}
	var (
		w      WAV
		haveFm bool
	)
	for i := 12; i+8 <= len(data); {
		id := string(data[i : i+4])
		size := int(binary.LittleEndian.Uint32(data[i+4 : i+8]))
		body := i + 8
		switch id {
		case "fmt ":
			if size < 16 || body+16 > len(data) {
				return WAV{}, fmt.Errorf("%w: short fmt chunk", ErrFormat)
			}
			tag := binary.LittleEndian.Uint16(data[body:])
			if tag != 1 && tag != 0xFFFE {
				return WAV{}, fmt.Errorf("%w: format tag %d is not PCM", ErrFormat, tag)
			}
			w.Channels = int(binary.LittleEndian.Uint16(data[body+2:]))
			w.SampleRate = int(binary.LittleEndian.Uint32(data[body+4:]))
			if bits := binary.LittleEndian.Uint16(data[body+14:]); bits != 16 {
				return WAV{}, fmt.Errorf("%w: %d bits per sample, want 16", ErrFormat, bits)
			}
			haveFm = true
		case "data":
			if !haveFm {
				return WAV{}, fmt.Errorf("%w: data before fmt", ErrFormat)
			}
			end := body + size
			if size < 0 || end > len(data) || end < body {
				end = len(data)
			}
			w.PCM = data[body:end]
			if len(w.PCM)%2 == 1 {
				w.PCM = w.PCM[:len(w.PCM)-1]
			}
			if w.Channels < 1 || w.SampleRate < 1 {
				return WAV{}, fmt.Errorf("%w: channels %d, rate %d", ErrFormat, w.Channels, w.SampleRate)
			}
			return w, nil
		}
		i = body + size + size%2
	}
	return WAV{}, fmt.Errorf("%w: no data chunk", ErrFormat)
}

// BytesToSamples converts little-endian PCM16 bytes to samples.
func BytesToSamples(pcm []byte) ([]int16, error) {
	if len(pcm)%2 != 0 {
		return nil, fmt.Errorf("%w: odd PCM16 length %d", ErrFormat, len(pcm))
	}
	out := make([]int16, len(pcm)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(pcm[2*i:]))
	}
	return out, nil
}

// SamplesToBytes converts samples to little-endian PCM16 bytes.
func SamplesToBytes(s []int16) []byte {
	out := make([]byte, 2*len(s))
	for i, v := range s {
		binary.LittleEndian.PutUint16(out[2*i:], uint16(v))
	}
	return out
}

// DownmixMono averages interleaved channels of PCM16 into one channel.
// One channel is returned unchanged.
func DownmixMono(pcm []byte, channels int) ([]byte, error) {
	if channels < 1 {
		return nil, fmt.Errorf("%w: %d channels", ErrFormat, channels)
	}
	if channels == 1 {
		return pcm, nil
	}
	s, err := BytesToSamples(pcm)
	if err != nil {
		return nil, err
	}
	frames := len(s) / channels
	out := make([]int16, frames)
	for f := range out {
		var sum int
		for c := 0; c < channels; c++ {
			sum += int(s[f*channels+c])
		}
		out[f] = int16(sum / channels)
	}
	return SamplesToBytes(out), nil
}

// DurationMs returns the length of mono PCM16 bytes at sampleRate, rounded to
// the nearest millisecond.
func DurationMs(pcmBytes, sampleRate int) int64 {
	if sampleRate <= 0 {
		return 0
	}
	samples := int64(pcmBytes / 2)
	return (samples*1000 + int64(sampleRate)/2) / int64(sampleRate)
}
