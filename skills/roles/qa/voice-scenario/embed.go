// Package voicescenario embeds the qa-voice-writer prompt so the scenario
// writer never carries an inline prompt.
package voicescenario

import _ "embed"

// Prompt is skills/roles/qa/voice-scenario/S06-voice-scenario.md, front-matter included.
//
//go:embed S06-voice-scenario.md
var Prompt string
