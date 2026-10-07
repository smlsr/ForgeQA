// Package reports embeds the report templates so pkg/lib/reports reads them from
// the binary and never from the working directory.
package reports

import "embed"

// FS holds monthly.html.tmpl, changelog.md.tmpl and changelog.html.tmpl at its root.
//
//go:embed monthly.html.tmpl changelog.md.tmpl changelog.html.tmpl
var FS embed.FS
