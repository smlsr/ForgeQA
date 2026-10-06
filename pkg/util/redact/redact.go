package redact

import (
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Mask replaces a redacted value.
const Mask = "***"

// minSecretLen is the shortest registered secret that is masked; shorter
// values would rewrite ordinary words.
const minSecretLen = 4

var (
	piiEnabled atomic.Bool
	secrets    atomic.Pointer[[]string]
	secretsMu  sync.Mutex
)

func init() { loadPII() }

func loadPII() {
	on := true
	if v, ok := os.LookupEnv("REDACT_PII"); ok {
		if b, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			on = b
		}
	}
	piiEnabled.Store(on)
}

// SetPII turns email masking on or off. The initial value comes from the
// REDACT_PII environment variable and defaults to true.
func SetPII(on bool) { piiEnabled.Store(on) }

// PIIEnabled reports whether emails are masked.
func PIIEnabled() bool { return piiEnabled.Load() }

// RegisterSecret makes String mask every occurrence of value from now on.
// The vault calls it for each decrypted secret. Values shorter than four
// bytes are ignored. It is safe for concurrent use.
func RegisterSecret(value string) {
	if len(value) < minSecretLen {
		return
	}
	secretsMu.Lock()
	defer secretsMu.Unlock()
	var cur []string
	if p := secrets.Load(); p != nil {
		cur = *p
	}
	for _, s := range cur {
		if s == value {
			return
		}
	}
	next := make([]string, 0, len(cur)+1)
	next = append(next, cur...)
	next = append(next, value)
	sort.Slice(next, func(i, j int) bool { return len(next[i]) > len(next[j]) })
	secrets.Store(&next)
}

// ResetSecrets forgets every registered secret. Tests use it for isolation.
func ResetSecrets() {
	secretsMu.Lock()
	defer secretsMu.Unlock()
	secrets.Store(nil)
}

// String returns s with secrets and personal data masked. It returns s
// itself, without allocating, when nothing matches.
func String(s string) string {
	if s == "" {
		return s
	}
	s = maskSecrets(s)
	s = maskBearer(s)
	s = maskJWT(s)
	s = maskPAN(s)
	if piiEnabled.Load() {
		s = maskEmail(s)
	}
	return s
}

func maskSecrets(s string) string {
	p := secrets.Load()
	if p == nil {
		return s
	}
	for _, secret := range *p {
		if strings.Contains(s, secret) {
			s = strings.ReplaceAll(s, secret, Mask)
		}
	}
	return s
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isAlnum(c byte) bool {
	return isDigit(c) || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

// spans collects replaced ranges lazily so a clean string costs no allocation.
type spans struct {
	src  string
	b    *strings.Builder
	last int
}

func (sp *spans) replace(start, end int, with string) {
	if sp.b == nil {
		sp.b = &strings.Builder{}
		sp.b.Grow(len(sp.src))
	}
	sp.b.WriteString(sp.src[sp.last:start])
	sp.b.WriteString(with)
	sp.last = end
}

func (sp *spans) result() string {
	if sp.b == nil {
		return sp.src
	}
	sp.b.WriteString(sp.src[sp.last:])
	return sp.b.String()
}

// indexFold returns the index of the first ASCII case-insensitive match of
// the lower-case word in s at or after from, or -1.
func indexFold(s, word string, from int) int {
	n := len(word)
	for i := from; i+n <= len(s); i++ {
		c := s[i] | 0x20
		if c != word[0] {
			continue
		}
		if strings.EqualFold(s[i:i+n], word) {
			return i
		}
	}
	return -1
}

func maskBearer(s string) string {
	const word = "bearer"
	idx := indexFold(s, word, 0)
	if idx < 0 {
		return s
	}
	sp := spans{src: s}
	for idx >= 0 {
		next := idx + len(word)
		if idx > 0 && isAlnum(s[idx-1]) {
			idx = indexFold(s, word, next)
			continue
		}
		j := next
		for j < len(s) && isSpace(s[j]) {
			j++
		}
		k := j
		for k < len(s) && !isSpace(s[k]) && s[k] != '"' && s[k] != '\'' && s[k] != '\\' {
			k++
		}
		if j == next || k == j {
			idx = indexFold(s, word, next)
			continue
		}
		sp.replace(j, k, Mask)
		idx = indexFold(s, word, k)
	}
	return sp.result()
}

func isB64URL(c byte) bool { return isAlnum(c) || c == '_' || c == '-' }

func maskJWT(s string) string {
	idx := strings.Index(s, "eyJ")
	if idx < 0 {
		return s
	}
	sp := spans{src: s}
	for idx >= 0 {
		next := idx + 3
		if idx > 0 && isB64URL(s[idx-1]) {
			idx = indexFrom(s, "eyJ", next)
			continue
		}
		end, ok := jwtEnd(s, idx)
		if !ok {
			idx = indexFrom(s, "eyJ", next)
			continue
		}
		sp.replace(idx, end, Mask)
		idx = indexFrom(s, "eyJ", end)
	}
	return sp.result()
}

func indexFrom(s, sub string, from int) int {
	if from >= len(s) {
		return -1
	}
	i := strings.Index(s[from:], sub)
	if i < 0 {
		return -1
	}
	return from + i
}

// jwtEnd returns the end of a header.payload.signature token starting at i.
// The signature may be empty (unsecured tokens).
func jwtEnd(s string, i int) (int, bool) {
	for seg := 0; seg < 3; seg++ {
		start := i
		for i < len(s) && isB64URL(s[i]) {
			i++
		}
		if i == start && seg < 2 {
			return 0, false
		}
		if seg < 2 {
			if i >= len(s) || s[i] != '.' {
				return 0, false
			}
			i++
		}
	}
	return i, true
}

const (
	minPAN = 13
	maxPAN = 19
)

func maskPAN(s string) string {
	sp := spans{src: s}
	i := 0
	for i < len(s) {
		if !isDigit(s[i]) {
			i++
			continue
		}
		blockEnd := i
		for blockEnd < len(s) && isDigit(s[blockEnd]) {
			blockEnd++
		}
		if blockEnd+1 < len(s) && isPANSep(s[blockEnd]) && isDigit(s[blockEnd+1]) {
			if end, n, ok := groupedPAN(s, i); ok {
				sp.replace(i, end, stars(n-4)+lastDigits(s[i:end]))
				i = end
				continue
			}
		}
		if n := blockEnd - i; n >= minPAN && n <= maxPAN && luhn(s[i:blockEnd]) {
			sp.replace(i, blockEnd, stars(n-4)+s[blockEnd-4:blockEnd])
		}
		i = blockEnd
	}
	return sp.result()
}

func isPANSep(c byte) bool { return c == ' ' || c == '-' }

// groupedPAN reads digits at i that may be separated by single spaces or
// dashes and reports the end index and digit count when they form a
// Luhn-valid number of 13-19 digits.
func groupedPAN(s string, i int) (end, digits int, ok bool) {
	var buf [maxPAN]byte
	for j := i; j < len(s); j++ {
		if isDigit(s[j]) {
			if digits == maxPAN {
				return 0, 0, false
			}
			buf[digits] = s[j]
			digits++
			end = j + 1
			continue
		}
		if !isPANSep(s[j]) || j+1 >= len(s) || !isDigit(s[j+1]) {
			break
		}
	}
	if digits < minPAN || !luhn(buf[:digits]) {
		return 0, 0, false
	}
	return end, digits, true
}

func lastDigits(s string) string {
	var out [4]byte
	n := 4
	for i := len(s) - 1; i >= 0 && n > 0; i-- {
		if isDigit(s[i]) {
			n--
			out[n] = s[i]
		}
	}
	return string(out[:])
}

func stars(n int) string { return strings.Repeat("*", n) }

func luhn[T ~string | ~[]byte](digits T) bool {
	sum, double := 0, false
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

func isLocalChar(c byte) bool {
	return isAlnum(c) || c == '.' || c == '_' || c == '%' || c == '+' || c == '-'
}

func isDomainChar(c byte) bool { return isAlnum(c) || c == '.' || c == '-' }

func maskEmail(s string) string {
	idx := strings.IndexByte(s, '@')
	if idx < 0 {
		return s
	}
	sp := spans{src: s}
	for idx >= 0 {
		start := idx
		for start > 0 && isLocalChar(s[start-1]) && start > sp.last {
			start--
		}
		end := idx + 1
		for end < len(s) && isDomainChar(s[end]) {
			end++
		}
		for end > idx+1 && (s[end-1] == '.' || s[end-1] == '-') {
			end--
		}
		domain := s[idx+1 : end]
		if start < idx && strings.Contains(domain, ".") && domain[0] != '.' && domain[0] != '-' {
			sp.replace(start, end, Mask+"@"+Mask)
		} else {
			end = idx + 1
		}
		idx = indexFrom(s, "@", end)
	}
	return sp.result()
}
