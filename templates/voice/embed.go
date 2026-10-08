// Package voice embeds the voice report templates so the replay renderer reads
// them from the binary and never from the working directory.
package voice

import "embed"

// FS holds replay.html.tmpl and summary.md.tmpl at its root.
//
//go:embed replay.html.tmpl summary.md.tmpl
var FS embed.FS
