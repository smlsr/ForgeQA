// Package s03bprompt embeds the qa-researcher prompt of stage S03b so the code
// brief stage never carries an inline prompt.
package s03bprompt

import _ "embed"

// Prompt is skills/roles/qa/s03b/S03b-brief.md, front-matter included.
//
//go:embed S03b-brief.md
var Prompt string
