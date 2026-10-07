package learn

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const sep = "\x00"

func join(parts ...string) string { return strings.Join(parts, sep) }

func hasPrefixKey(k, first string) bool { return strings.HasPrefix(k, first+sep) }
func hasSuffixKey(k, last string) bool  { return strings.HasSuffix(k, sep+last) }

func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}

const maxExcerpt = 300

// excerpt redacts s, collapses whitespace and clips it for evidence.
func excerpt(s string) string {
	s = strings.Join(strings.Fields(redact.String(s)), " ")
	if len(s) > maxExcerpt {
		s = strings.ToValidUTF8(s[:maxExcerpt], "") + "..."
	}
	return s
}
