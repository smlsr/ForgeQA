// Package s06prompt embeds the qa-planner prompt of stage S06 so the plan
// stage never carries an inline prompt.
package s06prompt

import _ "embed"

// Prompt is skills/roles/qa/s06-plan/S06-plan.md, front-matter included.
//
//go:embed S06-plan.md
var Prompt string
