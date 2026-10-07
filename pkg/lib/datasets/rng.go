package datasets

import (
	"hash/fnv"
	"math/bits"
)

// rng is PCG-XSH-RR 64/32 (O'Neill, pcg-random.org). It is written out here
// instead of taken from math/rand so that the stream, and therefore every
// dataset ever stored, cannot change with a Go release.
type rng struct {
	state, inc uint64
}

func newRNG(initState, initSeq uint64) *rng {
	r := &rng{inc: initSeq<<1 | 1}
	r.next()
	r.state += initState
	r.next()
	return r
}

func (r *rng) next() uint32 {
	old := r.state
	r.state = old*6364136223846793005 + r.inc
	xorshifted := uint32(((old >> 18) ^ old) >> 27)
	rot := int(old >> 59)
	return bits.RotateLeft32(xorshifted, -rot)
}

func (r *rng) uint64() uint64 { return uint64(r.next())<<32 | uint64(r.next()) }

// uint64n returns a uniform value in [0, n) without modulo bias.
func (r *rng) uint64n(n uint64) uint64 {
	if n&(n-1) == 0 {
		return r.uint64() & (n - 1)
	}
	threshold := -n % n
	for {
		if x := r.uint64(); x >= threshold {
			return x % n
		}
	}
}

// intn returns a uniform int in [0, n); n must be positive.
func (r *rng) intn(n int) int { return int(r.uint64n(uint64(n))) }

// between returns a uniform int64 in [lo, hi].
func (r *rng) between(lo, hi int64) int64 {
	return lo + int64(r.uint64n(uint64(hi-lo)+1))
}

// float returns a uniform float64 in [0, 1).
func (r *rng) float() float64 { return float64(r.uint64()>>11) / (1 << 53) }

func (r *rng) pick(list []string) string { return list[r.intn(len(list))] }

func fnv64(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

func splitmix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// tableRNG gives each table its own stream, so adding a table to a schema does
// not change the rows of the others.
func tableRNG(seed int64, table string) *rng {
	h := fnv64(table)
	return newRNG(splitmix64(uint64(seed)^h), h)
}
