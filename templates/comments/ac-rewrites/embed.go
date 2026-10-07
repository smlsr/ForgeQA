// Package acrewrites embeds the tracker comment S02 writes when the acceptance
// criteria are not sufficient.
package acrewrites

import _ "embed"

// Template is ac-rewrites.md, a text/template. See pkg/lib/stages/s02judge for its data.
//
//go:embed ac-rewrites.md
var Template string
