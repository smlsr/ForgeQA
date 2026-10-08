package s07authoring

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	authoringtemplates "bitbucket.org/ttec-digital-ip/hos-forgeqa/templates/authoring"
)

var ticketTemplate = template.Must(template.New("ticket.md").
	Funcs(template.FuncMap{"join": strings.Join}).
	ParseFS(authoringtemplates.FS, "ticket.md"))

// RenderMarkdown renders t in the Forge ticket format: Inputs, Outputs,
// Acceptance criteria and Tests. The same ticket always gives the same text.
func RenderMarkdown(t common.TestAuthoringTicket) (string, error) {
	var buf bytes.Buffer
	if err := ticketTemplate.Execute(&buf, t); err != nil {
		return "", fmt.Errorf("s07authoring: render %s: %w", t.ID, err)
	}
	return buf.String(), nil
}
