package audio

import (
	"bytes"
	"errors"
	"math"
	"testing"
)

func tone(freq float64, rate, n int, amp float64) []int16 {
	out := make([]int16, n)
	for i := range out {
		out[i] = int16(amp * math.Sin(2*math.Pi*freq*float64(i)/float64(rate)))
	}
	return out
}

// rms returns the root-mean-square of s[from:to].
func rms(s []int16, from, to int) float64 {
	var sum float64
	for _, v := range s[from:to] {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(to-from))
}

// goertzel returns the amplitude of the freq component of s.
func goertzel(s []int16, freq float64, rate int) float64 {
	w := 2 * math.Pi * freq / float64(rate)
	var re, im float64
	for i, v := range s {
		re += float64(v) * math.Cos(w*float64(i))
		im -= float64(v) * math.Sin(w*float64(i))
	}
	return 2 * math.Hypot(re, im) / float64(len(s))
}

func TestAudio_AC5_resampleDownKeepsToneAndDuration(t *testing.T) {
	in := tone(1000, 24000, 24000, 10000)
	out, err := Resample(in, 24000, 8000)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 8000 {
		t.Fatalf("len = %d, want 8000", len(out))
	}
	margin := 200
	if got, want := goertzel(out[margin:len(out)-margin], 1000, 8000), 10000.0; math.Abs(got-want)/want > 0.01 {
		t.Fatalf("1 kHz amplitude = %.0f, want %.0f within 1%%", got, want)
	}
}

func TestAudio_AC5_resampleRejectsAliasing(t *testing.T) {
	in := tone(6000, 24000, 24000, 10000)
	out, err := Resample(in, 24000, 8000)
	if err != nil {
		t.Fatal(err)
	}
	margin := 200
	got := rms(out, margin, len(out)-margin)
	in0 := rms(in, 0, len(in))
	if db := 20 * math.Log10(got/in0); db > -60 {
		t.Fatalf("6 kHz tone above the new Nyquist leaked at %.1f dB, want below -60 dB", db)
	}
}

func TestAudio_AC5_resampleUpAndFractionalRatios(t *testing.T) {
	for _, tc := range []struct{ from, to int }{{8000, 16000}, {22050, 8000}, {44100, 8000}, {16000, 8000}, {8000, 8000}} {
		in := tone(500, tc.from, tc.from, 8000)
		out, err := Resample(in, tc.from, tc.to)
		if err != nil {
			t.Fatalf("%d->%d: %v", tc.from, tc.to, err)
		}
		if len(out) != tc.to {
			t.Fatalf("%d->%d: len = %d", tc.from, tc.to, len(out))
		}
		margin := tc.to / 40
		if got := goertzel(out[margin:len(out)-margin], 500, tc.to); math.Abs(got-8000)/8000 > 0.01 {
			t.Fatalf("%d->%d: amplitude = %.0f", tc.from, tc.to, got)
		}
	}
}

func TestAudio_AC5_resampleKeepsDC(t *testing.T) {
	in := make([]int16, 4800)
	for i := range in {
		in[i] = 5000
	}
	out, err := Resample(in, 24000, 8000)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range out[100 : len(out)-100] {
		if v < 4995 || v > 5005 {
			t.Fatalf("DC sample = %d, want 5000", v)
		}
	}
}

func TestAudio_AC5_resampleRejectsBadRatesAndHandlesEmpty(t *testing.T) {
	if _, err := Resample([]int16{1}, 0, 8000); !errors.Is(err, ErrFormat) {
		t.Fatalf("zero rate: %v", err)
	}
	if _, err := Resample([]int16{1}, 8000, 500000); !errors.Is(err, ErrFormat) {
		t.Fatalf("huge rate: %v", err)
	}
	if out, err := Resample(nil, 24000, 8000); err != nil || len(out) != 0 {
		t.Fatalf("empty = %v, %v", out, err)
	}
}

func TestAudio_AC5_resamplePCM16Bytes(t *testing.T) {
	pcm := SamplesToBytes(tone(1000, 16000, 1600, 9000))
	out, err := ResamplePCM16(pcm, 16000, 8000)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1600 {
		t.Fatalf("bytes = %d, want 1600", len(out))
	}
	if _, err := ResamplePCM16([]byte{1, 2, 3}, 16000, 8000); !errors.Is(err, ErrFormat) {
		t.Fatalf("odd length: %v", err)
	}
}

func TestAudio_AC5_wavRoundTrip(t *testing.T) {
	pcm := SamplesToBytes(tone(440, 8000, 800, 5000))
	w, err := DecodeWAV(EncodeWAV(pcm, 8000, 1))
	if err != nil {
		t.Fatal(err)
	}
	if w.SampleRate != 8000 || w.Channels != 1 || !bytes.Equal(w.PCM, pcm) {
		t.Fatalf("round trip lost data: rate %d channels %d pcm equal %v", w.SampleRate, w.Channels, bytes.Equal(w.PCM, pcm))
	}
}

func TestAudio_AC5_wavStreamedSizeIsClamped(t *testing.T) {
	pcm := SamplesToBytes(tone(440, 8000, 100, 5000))
	data := EncodeWAV(pcm, 8000, 1)
	data[40], data[41], data[42], data[43] = 0xff, 0xff, 0xff, 0x7f
	w, err := DecodeWAV(data)
	if err != nil || !bytes.Equal(w.PCM, pcm) {
		t.Fatalf("clamp failed: %v", err)
	}
}

func TestAudio_AC5_wavRejectsOtherFormats(t *testing.T) {
	if _, err := DecodeWAV([]byte("not a wav at all")); !errors.Is(err, ErrFormat) {
		t.Fatalf("garbage: %v", err)
	}
	bad := EncodeWAV(make([]byte, 8), 8000, 1)
	bad[20] = 7
	if _, err := DecodeWAV(bad); !errors.Is(err, ErrFormat) {
		t.Fatalf("mu-law tag: %v", err)
	}
	eight := EncodeWAV(make([]byte, 8), 8000, 1)
	eight[34] = 8
	if _, err := DecodeWAV(eight); !errors.Is(err, ErrFormat) {
		t.Fatalf("8-bit: %v", err)
	}
	if _, err := DecodeWAV(EncodeWAV(nil, 8000, 1)[:30]); !errors.Is(err, ErrFormat) {
		t.Fatalf("truncated: %v", err)
	}
}

func TestAudio_AC5_downmixAndDuration(t *testing.T) {
	stereo := SamplesToBytes([]int16{100, 300, -200, -400})
	m, err := DownmixMono(stereo, 2)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := BytesToSamples(m)
	if len(s) != 2 || s[0] != 200 || s[1] != -300 {
		t.Fatalf("downmix = %v", s)
	}
	if _, err := DownmixMono(stereo, 0); !errors.Is(err, ErrFormat) {
		t.Fatalf("zero channels: %v", err)
	}
	if got := DurationMs(16000, 8000); got != 1000 {
		t.Fatalf("DurationMs = %d", got)
	}
	if got := DurationMs(10, 0); got != 0 {
		t.Fatalf("DurationMs rate 0 = %d", got)
	}
}
