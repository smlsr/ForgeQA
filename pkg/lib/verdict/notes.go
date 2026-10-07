package verdict

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// MaxNoteWords is the longest an analyst note may be.
const MaxNoteWords = 60

// Note validation errors.
var (
	// ErrNoteEmpty is returned for a blank note.
	ErrNoteEmpty = errors.New("verdict: note is empty")
	// ErrNoteTooLong is returned for a note over MaxNoteWords.
	ErrNoteTooLong = errors.New("verdict: note is longer than 60 words")
	// ErrNoteNoEvidence is returned for a note that names no artifact.
	ErrNoteNoEvidence = errors.New("verdict: note cites no artifact")
)

// ArtifactNames lists the labels a note may use to cite an artifact: the key,
// its file name, the file name without extension and the kind. Labels shorter
// than four characters are dropped so "a" or "ok" cannot satisfy the check.
func ArtifactNames(artifacts []common.ArtifactRef) []string {
	var out []string
	for _, a := range artifacts {
		file := path.Base(a.Key)
		out = append(out, a.Key, file, strings.TrimSuffix(file, path.Ext(file)), a.Kind)
	}
	return cleanNames(out)
}

func cleanNames(in []string) []string {
	var out []string
	for _, n := range in {
		if len(n) >= 4 && n != "." && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// ValidateNote checks one analyst note: not empty, at most 60 words, and it
// names at least one of the artifact labels as a whole word or path segment.
func ValidateNote(note string, names []string) error {
	words := strings.Fields(note)
	switch {
	case len(words) == 0:
		return ErrNoteEmpty
	case len(words) > MaxNoteWords:
		return fmt.Errorf("%w: %d words", ErrNoteTooLong, len(words))
	}
	for _, n := range names {
		if len(n) < 4 {
			continue
		}
		if regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_])` + regexp.QuoteMeta(n) + `($|[^A-Za-z0-9_])`).MatchString(note) {
			return nil
		}
	}
	return ErrNoteNoEvidence
}
