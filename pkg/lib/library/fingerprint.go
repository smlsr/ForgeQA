package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"unicode/utf8"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

var bom = []byte{0xEF, 0xBB, 0xBF}

// Fingerprint is the sha256 of content, in hex. Text is normalized first so
// that a checkout on another platform does not look like a change: a leading
// byte order mark is dropped, CRLF and CR become LF, trailing whitespace is
// cut from every line and leading and trailing blank lines are removed. Binary
// content, which has a NUL byte or is not valid UTF-8, is hashed as it is.
// Verifiers and datasets use the same function so equal bytes agree everywhere.
func Fingerprint(content []byte) string {
	if isBinary(content) {
		return FingerprintRaw(content)
	}
	return FingerprintRaw(normalizeText(content))
}

// FingerprintRaw is the sha256 of content, in hex, with no normalization.
func FingerprintRaw(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func fingerprintOf(kind common.AssetKind, content []byte) string {
	if kind == common.AssetKindWav {
		return FingerprintRaw(content)
	}
	return Fingerprint(content)
}

func isBinary(b []byte) bool {
	return bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b)
}

func normalizeText(b []byte) []byte {
	b = bytes.TrimPrefix(b, bom)
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	b = bytes.ReplaceAll(b, []byte("\r"), []byte("\n"))
	lines := bytes.Split(b, []byte("\n"))
	for i, l := range lines {
		lines[i] = bytes.TrimRight(l, " \t\f\v")
	}
	return bytes.Trim(bytes.Join(lines, []byte("\n")), "\n")
}

// excerptOf returns the first ExcerptBytes of normalized text, cut on a rune
// boundary; binary content has no excerpt.
func excerptOf(content []byte) string {
	if len(content) == 0 || isBinary(content) {
		return ""
	}
	text := normalizeText(content)
	if len(text) <= ExcerptBytes {
		return string(text)
	}
	cut := ExcerptBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return string(text[:cut])
}
