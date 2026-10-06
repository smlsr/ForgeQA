package mixer

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const (
	// EvidenceKind is the ArtifactRef.Kind of a stored authored WAV.
	EvidenceKind = "wav"
	filesDir     = "test_files"
)

// FileName returns the path twoway and the suite repository use for the WAV
// of the scenario or template called name: test_files/<name>.wav. Characters
// outside letters, digits, dot, underscore and dash become a dash, and a
// trailing .wav is not doubled.
func FileName(name string) (string, error) {
	base := strings.TrimSuffix(strings.TrimSpace(name), ".wav")
	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(b.String(), ".-")
	if slug == "" {
		return "", invalid("name %q gives an empty file name", name)
	}
	return fmt.Sprintf("%s/%s.wav", filesDir, slug), nil
}

// Store saves the WAV as run evidence under test_files/<name>.wav and returns
// the artifact reference.
func Store(ctx context.Context, ev ports.Evidence, run common.Run, name string, w WAV) (common.ArtifactRef, error) {
	file, err := FileName(name)
	if err != nil {
		return common.ArtifactRef{}, err
	}
	if len(w.Bytes) == 0 {
		return common.ArtifactRef{}, invalid("WAV is empty")
	}
	return ev.Save(ctx, run, EvidenceKind, file, bytes.NewReader(w.Bytes))
}
