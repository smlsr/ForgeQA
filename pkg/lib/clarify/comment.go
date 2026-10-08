package clarify

import (
	"bytes"
	"fmt"
	"text/template"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	clarificationcomments "bitbucket.org/ttec-digital-ip/hos-forgeqa/templates/comments/clarification"
)

var commentTemplates = template.Must(template.ParseFS(clarificationcomments.FS, "clarification.md"))

type commentData struct {
	Questions []common.ClarificationQuestion
	ExpiresAt string
}

func renderComment(name string, qs []common.ClarificationQuestion, expires *common.Timestamp) (string, error) {
	d := commentData{Questions: qs}
	if expires != nil {
		d.ExpiresAt = expires.UTC().Format(time.RFC3339)
	}
	var buf bytes.Buffer
	if err := commentTemplates.ExecuteTemplate(&buf, name, d); err != nil {
		return "", fmt.Errorf("clarify: render %s comment: %w", name, err)
	}
	return buf.String(), nil
}

// marker is the tracker comment marker of a clarification, so a second write
// updates the comment instead of adding one.
func marker(id string) string { return MarkerPrefix + id }
