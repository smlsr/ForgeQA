package bitbucket

import (
	"fmt"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var markerLine = regexp.MustCompile(`^<!-- (\S+) -->\n?`)

func markerTag(marker string) (string, error) {
	if strings.TrimSpace(marker) == "" || strings.ContainsAny(marker, " \t\r\n") || strings.Contains(marker, "--") {
		return "", fmt.Errorf("%w: comment marker %q", ports.ErrInvalid, marker)
	}
	return "<!-- " + marker + " -->", nil
}

// withMarker writes body under the marker line the next upsert will find.
func withMarker(tag, body string) string { return tag + "\n" + body }

// parseComment splits a comment into marker and body. ok is false for a
// comment that does not start with a marker line.
func parseComment(id, text string) (PRComment, bool) {
	m := markerLine.FindStringSubmatch(text)
	if m == nil {
		return PRComment{}, false
	}
	return PRComment{ID: id, Marker: m[1], Body: text[len(m[0]):]}, true
}

// hasMarker reports whether text starts with the marker line of tag.
func hasMarker(tag, text string) bool {
	return text == tag || strings.HasPrefix(text, tag+"\n")
}
