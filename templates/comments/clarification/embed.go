// Package clarificationcomments embeds the tracker comment template of the
// clarification engine so pkg/lib/clarify renders it from the binary and never
// from the working directory.
package clarificationcomments

import "embed"

// FS holds clarification.md at its root. The file defines the templates
// "requested" and "expired".
//
//go:embed clarification.md
var FS embed.FS
