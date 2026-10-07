// Package audio holds the small PCM16 and WAV helpers the voice pipeline
// shares: a RIFF/WAVE codec, byte and sample conversion, mono downmix and a
// band-limited sample-rate converter.
//
// Every function works on 16-bit signed little-endian PCM. Resample is a
// Kaiser-windowed sinc interpolator with a low-pass cutoff at the lower of the
// two Nyquist frequencies, so converting 24 kHz speech to 8 kHz removes what the
// narrow band cannot carry instead of folding it back as noise.
package audio
