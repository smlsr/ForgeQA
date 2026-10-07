// Package notifytemplates embeds the notification templates so pkg/lib/notify
// can render them without reading the file system at run time.
//
// A file is named <event>.<channel>.tmpl. The channels are slack (Block Kit
// JSON), teams (Adaptive Card JSON), webhook (generic JSON), email (HTML) and
// email-text (plain text). The rate_limited event is the summary the notifier
// sends after it dropped messages.
package notifytemplates

import "embed"

// FS holds every *.tmpl file of this directory.
//
//go:embed *.tmpl
var FS embed.FS
