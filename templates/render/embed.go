// Package rendertemplates embeds the output templates so pkg/lib/render can
// render them without reading the file system at run time.
//
// jira_comment.md.tmpl is the living Jira comment, pr_comment.md.tmpl the
// pull request comment, check_summary.tmpl the one-line summary of the
// forge-qa check and slack.tmpl the Slack message of a finished run.
package rendertemplates

import "embed"

// FS holds every *.tmpl file of this directory.
//
//go:embed *.tmpl
var FS embed.FS
