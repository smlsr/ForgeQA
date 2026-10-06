// Package mixer authors the WAV that twoway plays for a voice scenario and
// reads such a WAV back.
//
// Build lays the per-turn clips of a common.VoiceScenario on a stereo, 16-bit,
// 8 kHz recording: one party per channel, turn starts on 20 ms packet
// boundaries, a lead-in of silence for call setup and the route greeting,
// optional overlaps, in-band DTMF, a G.711 mu-law round trip when the codec is
// pcmu and a per-channel loudness of -20 dBFS RMS. It returns the WAV, the
// timeline of the turns and the length and packet count a twoway template
// needs. Analyze reports channel levels, silence and detected DTMF digits.
//
// The package imports pkg/common and pkg/lib/ports only. It does no logging
// and keeps no state, so a call is safe from any goroutine.
package mixer
