package compile

import "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"

// packetMs is the length of one RTP packet.
const packetMs = 20

// MetaFromClip returns the WAV metadata a template carries for the clip the
// mixer built: its length in seconds and the number of 20 ms packets.
func MetaFromClip(filename string, clip common.AudioClip) common.WavMeta {
	return common.WavMeta{
		Filename:  filename,
		LengthSec: float64(clip.DurationMs) / 1000,
		Packets:   int((clip.DurationMs + packetMs - 1) / packetMs),
	}
}
