// Package authoringtemplates embeds the S07 authoring ticket template so
// pkg/lib/stages/s07authoring renders it without reading the file system at
// run time.
package authoringtemplates

import "embed"

// FS holds ticket.md, the Forge-format markdown of one TestAuthoringTicket.
//
//go:embed ticket.md
var FS embed.FS
