// Package configschemas embeds the JSON Schemas of the config kinds that have no
// Go type in pkg/common: environments, areas, template, voice, strategy and
// memory. The kinds qa and thresholds use schemas/project-config.json and
// schemas/thresholds.json, which tools/schemagen generates. pkg/lib/config reads
// both sets; these files are written by hand.
package configschemas

import "embed"

// FS holds every schemas/config/*.json file at its root.
//
//go:embed *.json
var FS embed.FS
