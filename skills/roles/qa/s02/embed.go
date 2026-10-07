// Package s02prompt embeds the qa-judge rubric of stage S02 so the AC
// sufficiency judge never carries an inline prompt.
package s02prompt

import _ "embed"

// Prompt is skills/roles/qa/s02/S02-ac-sufficiency.md, front-matter included.
//
//go:embed S02-ac-sufficiency.md
var Prompt string
