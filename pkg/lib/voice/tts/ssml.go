package tts

import (
	"html"
	"regexp"
	"strings"
	"unicode/utf8"
)

var ssmlTag = regexp.MustCompile(`<[^>]*>`)

// plainText returns the text to bill and, for vendors without SSML, to speak:
// the request text, or the SSML with its markup removed.
func plainText(text, ssml string) string {
	if strings.TrimSpace(ssml) == "" {
		return text
	}
	return strings.Join(strings.Fields(html.UnescapeString(ssmlTag.ReplaceAllString(ssml, " "))), " ")
}

// billableChars counts the characters a vendor bills for: the text, or the
// SSML without its tags.
func billableChars(text, ssml string) int {
	if strings.TrimSpace(ssml) == "" {
		return utf8.RuneCountInString(text)
	}
	return utf8.RuneCountInString(html.UnescapeString(ssmlTag.ReplaceAllString(ssml, "")))
}
