package datasets

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// nullRate is the share of rows that get NULL in a nullable column.
const nullRate = 0.1

const maxUniqueAttempts = 200

type genCtx struct {
	r   *rng
	loc *locale
	row int // 1-based
}

// params are the ranges a numeric or time generator draws from.
type params struct {
	minI, maxI     int64
	minF, maxF     float64
	fromSec, toSec int64
}

func defaultParams() params {
	return params{minI: 0, maxI: 1_000_000, minF: 0, maxF: 1000, fromSec: defaultFrom.Unix(), toSec: defaultTo.Unix()}
}

func (c *ccol) params() params {
	p := defaultParams()
	switch c.g.kind {
	case "int":
		p.minI, p.maxI = c.minI, c.maxI
	case "float", "money":
		p.minF, p.maxF = c.minF, c.maxF
	case "date", "datetime":
		p.fromSec, p.toSec = c.fromSec, c.toSec
	}
	return p
}

func genSimple(kind string, p params, x *genCtx) any {
	r := x.r
	switch kind {
	case "uuid":
		return newUUID(r)
	case "name":
		return r.pick(x.loc.first) + " " + r.pick(x.loc.last)
	case "email":
		return strings.ToLower(r.pick(x.loc.first)) + "." + strings.ToLower(r.pick(x.loc.last)) +
			strconv.FormatInt(r.between(1, 9999), 10) + "@" + r.pick(emailDomains)
	case "phone":
		return expandMask(x.loc.phoneMask, r)
	case "address":
		return strings.NewReplacer(
			"{num}", strconv.FormatInt(r.between(1, 9999), 10),
			"{street}", r.pick(x.loc.streets),
			"{city}", r.pick(x.loc.cities),
			"{region}", r.pick(x.loc.regions),
			"{postal}", expandMask(x.loc.postMask, r),
		).Replace(x.loc.addrFmt)
	case "date":
		return time.Unix(r.between(p.fromSec, p.toSec), 0).UTC().Format("2006-01-02")
	case "datetime":
		return time.Unix(r.between(p.fromSec, p.toSec), 0).UTC().Format("2006-01-02T15:04:05Z")
	case "int":
		return r.between(p.minI, p.maxI)
	case "float":
		// The explicit conversion stops arm64 from fusing the multiply and add, which
		// would change the last bit and so the fingerprint.
		return math.Round(float64(p.minF+float64(r.float()*(p.maxF-p.minF)))*1e4) / 1e4
	case "bool":
		return r.intn(2) == 1
	case "text":
		return sentence(r, textWords, 3, 8)
	case "money":
		lo, hi := int64(math.Round(p.minF*100)), int64(math.Round(p.maxF*100))
		return float64(r.between(lo, hi)) / 100
	case "lorem":
		n := 1 + r.intn(3)
		parts := make([]string, n)
		for i := range parts {
			parts[i] = sentence(r, loremWords, 6, 12)
		}
		return strings.Join(parts, " ")
	}
	panic("datasets: no generator " + kind)
}

func sentence(r *rng, words []string, minWords, maxWords int) string {
	n := minWords + r.intn(maxWords-minWords+1)
	parts := make([]string, n)
	for i := range parts {
		parts[i] = r.pick(words)
	}
	s := strings.Join(parts, " ")
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

func newUUID(r *rng) string {
	var b [16]byte
	hi, lo := r.uint64(), r.uint64()
	for i := 0; i < 8; i++ {
		b[i] = byte(hi >> (8 * i))
		b[8+i] = byte(lo >> (8 * i))
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	const hexdigits = "0123456789abcdef"
	out := make([]byte, 0, 36)
	for i, v := range b {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			out = append(out, '-')
		}
		out = append(out, hexdigits[v>>4], hexdigits[v&0x0f])
	}
	return string(out)
}

// expandMask fills a mask: # digit, % digit 2-9, ? lowercase letter, @ uppercase
// letter, * lowercase letter or digit, \ escapes the next character.
func expandMask(mask string, r *rng) string {
	var sb strings.Builder
	rs := []rune(mask)
	for i := 0; i < len(rs); i++ {
		switch rs[i] {
		case '#':
			sb.WriteByte(byte('0' + r.intn(10)))
		case '%':
			sb.WriteByte(byte('2' + r.intn(8)))
		case '?':
			sb.WriteByte(byte('a' + r.intn(26)))
		case '@':
			sb.WriteByte(byte('A' + r.intn(26)))
		case '*':
			if k := r.intn(36); k < 26 {
				sb.WriteByte(byte('a' + k))
			} else {
				sb.WriteByte(byte('0' + k - 26))
			}
		case '\\':
			i++
			sb.WriteRune(rs[i])
		default:
			sb.WriteRune(rs[i])
		}
	}
	return sb.String()
}

func renderTemplate(segs []tmplSeg, x *genCtx) string {
	var sb strings.Builder
	for _, s := range segs {
		switch s.gen {
		case "":
			sb.WriteString(s.lit)
		case "row":
			sb.WriteString(strconv.Itoa(x.row))
		case "digits":
			for i := 0; i < s.size; i++ {
				sb.WriteByte(byte('0' + x.r.intn(10)))
			}
		case "hex":
			for i := 0; i < s.size; i++ {
				sb.WriteByte("0123456789abcdef"[x.r.intn(16)])
			}
		default:
			sb.WriteString(scalarString(genSimple(s.gen, defaultParams(), x)))
		}
	}
	return sb.String()
}

func pickWeighted(ws []weightedValue, total float64, r *rng) any {
	t := r.float() * total
	for _, w := range ws {
		if t < w.weight {
			return w.value
		}
		t -= w.weight
	}
	return ws[len(ws)-1].value
}
