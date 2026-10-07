// Package render embeds the output templates so pkg/lib/render reads them from
// the binary and never from the working directory.
package render

import "embed"

// FS holds jira_comment.md.tmpl, pr_comment.md.tmpl, check_summary.tmpl and
// slack.tmpl at its root.
//
//go:embed jira_comment.md.tmpl pr_comment.md.tmpl check_summary.tmpl slack.tmpl
var FS embed.FS
