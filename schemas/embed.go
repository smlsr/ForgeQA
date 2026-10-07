// Package schemas embeds the generated JSON Schema files so every process can
// validate payloads without reading the repository at run time. The files are
// generated from pkg/common by tools/schemagen; do not edit them by hand.
package schemas

import "embed"

// FS holds every schemas/*.json file at its root, for example FS.Open("ticket.json").
//
//go:embed *.json
var FS embed.FS
