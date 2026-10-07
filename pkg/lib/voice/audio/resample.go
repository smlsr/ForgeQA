package audio

import (
	"fmt"
	"math"
)

// Resampler quality: zero crossings of the sinc on each side of the centre and
// the Kaiser window shape. 16 crossings with beta 9 give a stop band better
// than 80 dB, far below what 16-bit speech can show.
const (
	sincZeros  = 16
	kaiserBeta = 9.0

	// MinRate and MaxRate bound the rates Resample accepts.
	MinRate = 1000
	MaxRate = 384000

	maxTableEntries = 1 << 24
)

// Resample converts mono PCM16 samples from one rate to another with a
// Kaiser-windowed sinc low-pass at the lower Nyquist frequency. The result has
// round(len(in)*to/from) samples, so duration is preserved to one sample, and
// output sample i sits at input time i*from/to.
func Resample(in []int16, from, to int) ([]int16, error) {
	if from < MinRate || from > MaxRate || to < MinRate || to > MaxRate {
		return nil, fmt.Errorf("%w: rates %d -> %d outside %d..%d", ErrFormat, from, to, MinRate, MaxRate)
	}
	if from == to {
		return append([]int16(nil), in...), nil
	}
	if len(in) == 0 {
		return []int16{}, nil
	}
	g := gcd(from, to)
	fr, tr := from/g, to/g
	cutoff := math.Min(1, float64(to)/float64(from))
	half := int(math.Ceil(sincZeros / cutoff))
	taps := 2 * half
	if tr*taps > maxTableEntries {
		return nil, fmt.Errorf("%w: rate pair %d -> %d needs a %d-entry filter table", ErrFormat, from, to, tr*taps)
	}

	table := make([]float64, tr*taps)
	for ph := 0; ph < tr; ph++ {
		frac := float64(ph) / float64(tr)
		row := table[ph*taps : (ph+1)*taps]
		var sum float64
		for k := range row {
			x := float64(k-half+1) - frac
			w := cutoff * sinc(cutoff*x) * kaiser(x/float64(half))
			row[k] = w
			sum += w
		}
		for k := range row {
			row[k] /= sum
		}
	}

	n := len(in)
	outLen := int((int64(n)*int64(to) + int64(from)/2) / int64(from))
	out := make([]int16, outLen)
	for i := range out {
		pos := int64(i) * int64(fr)
		idx := int(pos / int64(tr))
		row := table[int(pos%int64(tr))*taps : (int(pos%int64(tr))+1)*taps]
		start := idx - half + 1
		var acc float64
		for k, w := range row {
			if j := start + k; j >= 0 && j < n {
				acc += w * float64(in[j])
			}
		}
		out[i] = clip16(acc)
	}
	return out, nil
}

// ResamplePCM16 is Resample over little-endian PCM16 bytes.
func ResamplePCM16(pcm []byte, from, to int) ([]byte, error) {
	s, err := BytesToSamples(pcm)
	if err != nil {
		return nil, err
	}
	r, err := Resample(s, from, to)
	if err != nil {
		return nil, err
	}
	return SamplesToBytes(r), nil
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	px := math.Pi * x
	return math.Sin(px) / px
}

// kaiser is the Kaiser window at u in [-1, 1]; it is zero outside.
func kaiser(u float64) float64 {
	if u <= -1 || u >= 1 {
		return 0
	}
	return bessel0(kaiserBeta*math.Sqrt(1-u*u)) / bessel0(kaiserBeta)
}

// bessel0 is the modified Bessel function of the first kind, order zero.
func bessel0(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1; k < 60; k++ {
		term *= (x / (2 * float64(k))) * (x / (2 * float64(k)))
		sum += term
		if term < sum*1e-16 {
			break
		}
	}
	return sum
}

func clip16(v float64) int16 {
	r := math.Round(v)
	switch {
	case r > math.MaxInt16:
		return math.MaxInt16
	case r < math.MinInt16:
		return math.MinInt16
	}
	return int16(r)
}
