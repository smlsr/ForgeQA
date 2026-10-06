package fakes

import (
	"bytes"
	"encoding/binary"
)

const wavFormat = "wav-pcm16"

// wavHeader returns a 44-byte RIFF/WAVE header for pcm bytes of PCM16 audio.
func wavHeader(pcmBytes, channels, rate int) []byte {
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+pcmBytes))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, uint32(16))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1))
	_ = binary.Write(&b, binary.LittleEndian, uint16(channels))
	_ = binary.Write(&b, binary.LittleEndian, uint32(rate))
	_ = binary.Write(&b, binary.LittleEndian, uint32(rate*channels*2))
	_ = binary.Write(&b, binary.LittleEndian, uint16(channels*2))
	_ = binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(pcmBytes))
	return b.Bytes()
}

// pcm16 returns the sample data of a WAV, or data itself when it has no RIFF
// header.
func pcm16(data []byte) []byte {
	if len(data) < 12 || string(data[:4]) != "RIFF" {
		return data
	}
	for i := 12; i+8 <= len(data); {
		size := int(binary.LittleEndian.Uint32(data[i+4 : i+8]))
		if string(data[i:i+4]) == "data" {
			end := min(i+8+size, len(data))
			return data[i+8 : end]
		}
		i += 8 + size + size%2
	}
	return nil
}
