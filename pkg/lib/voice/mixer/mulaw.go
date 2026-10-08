package mixer

const (
	mulawBias = 0x84
	mulawClip = 32635
)

// mulawEncode is the G.711 mu-law encoder (ITU-T G.711, bias 0x84).
func mulawEncode(s int16) byte {
	v := int(s)
	var sign byte
	if v < 0 {
		v = -v
		sign = 0x80
	}
	if v > mulawClip {
		v = mulawClip
	}
	v += mulawBias
	exp := 7
	for mask := 0x4000; v&mask == 0 && exp > 0; mask >>= 1 {
		exp--
	}
	mant := byte((v >> (exp + 3)) & 0x0F)
	return ^(sign | byte(exp)<<4 | mant)
}

// mulawDecode is the G.711 mu-law decoder.
func mulawDecode(u byte) int16 {
	u = ^u
	exp := (u >> 4) & 0x07
	mant := int(u & 0x0F)
	v := ((mant << 3) + mulawBias) << exp
	v -= mulawBias
	if u&0x80 != 0 {
		return int16(-v)
	}
	return int16(v)
}

// mulawRoundTrip returns x as a telephone line would deliver it.
func mulawRoundTrip(x []int16) {
	for i, s := range x {
		x[i] = mulawDecode(mulawEncode(s))
	}
}
