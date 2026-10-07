// Package s10prompt embeds the qa-analyst prompt of stage S10 so the analyze
// stage never carries an inline prompt.
package s10prompt

import _ "embed"

// Prompt is skills/roles/qa/s10/S10-analyze.md, front-matter included.
//
//go:embed S10-analyze.md
var Prompt string
