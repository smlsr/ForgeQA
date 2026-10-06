package common

import (
	"crypto/rand"
	"errors"
	"sync"
	"time"
)

const (
	idAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	idLen      = 26
)

var (
	idMu       sync.Mutex
	idLastMs   uint64
	idLastRand [10]byte
)

// NewID returns a new ULID: 26 Crockford base32 characters, a 48-bit
// millisecond timestamp followed by 80 random bits. IDs created by one process
// sort in creation order, including several created in the same millisecond.
func NewID() string { return newIDAt(time.Now()) }

func newIDAt(now time.Time) string {
	ms := uint64(now.UnixMilli())
	idMu.Lock()
	defer idMu.Unlock()
	if ms <= idLastMs {
		ms = idLastMs
		incrementRandom(&idLastRand)
	} else {
		idLastMs = ms
		if _, err := rand.Read(idLastRand[:]); err != nil {
			panic("common: crypto/rand failed: " + err.Error())
		}
	}
	return encodeID(ms, idLastRand)
}

func incrementRandom(b *[10]byte) {
	for i := len(b) - 1; i >= 0; i-- {
		b[i]++
		if b[i] != 0 {
			return
		}
	}
}

func encodeID(ms uint64, r [10]byte) string {
	var raw [16]byte
	for i := 0; i < 6; i++ {
		raw[i] = byte(ms >> (8 * (5 - i)))
	}
	copy(raw[6:], r[:])
	var out [idLen]byte
	// 128 bits are written as 26 groups of 5 bits, the first group holding 3 bits.
	var acc uint
	var bits int
	pos := idLen - 1
	for i := len(raw) - 1; i >= 0; i-- {
		acc |= uint(raw[i]) << bits
		bits += 8
		for bits >= 5 {
			out[pos] = idAlphabet[acc&31]
			pos--
			acc >>= 5
			bits -= 5
		}
	}
	if bits > 0 {
		out[pos] = idAlphabet[acc&31]
	}
	return string(out[:])
}

// ErrInvalidID is returned by ParseID for anything that is not a ULID.
var ErrInvalidID = errors.New("invalid id: want a 26 character ULID")

// ValidID reports whether s is a well-formed ULID (upper-case Crockford base32,
// first character 0-7 so the 128-bit value does not overflow).
func ValidID(s string) bool {
	if len(s) != idLen || s[0] > '7' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isIDChar(s[i]) {
			return false
		}
	}
	return true
}

func isIDChar(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z' && c != 'I' && c != 'L' && c != 'O' && c != 'U')
}

// ParseID returns s unchanged when it is a valid ULID.
func ParseID(s string) (string, error) {
	if !ValidID(s) {
		return "", ErrInvalidID
	}
	return s, nil
}

// IDTime returns the creation time embedded in a ULID.
func IDTime(id string) (time.Time, error) {
	if !ValidID(id) {
		return time.Time{}, ErrInvalidID
	}
	var ms uint64
	for i := 0; i < 10; i++ {
		ms = ms<<5 | uint64(decodeIDChar(id[i]))
	}
	return time.UnixMilli(int64(ms)).UTC(), nil
}

func decodeIDChar(c byte) byte {
	for i := 0; i < len(idAlphabet); i++ {
		if idAlphabet[i] == c {
			return byte(i)
		}
	}
	return 0
}
