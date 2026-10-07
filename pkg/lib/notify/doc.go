// Package notify tells people about runs, queue items, questions, approvals
// and SLA breaches in the tools they already use: Slack, Microsoft Teams,
// email and a signed generic webhook. It implements ports.Notifier.
//
// Notifier.Send(ctx, project, event, payload) looks up the project's enabled
// qa_notifications rows for the event (Store), keeps only the payload keys on
// the event's allow-list (allowed.go), redacts every kept value with
// pkg/util/redact, renders templates/notify/<event>.<channel>.tmpl and hands
// the message to the channel's Adapter. The row's target_ref names a secret;
// the secret (a webhook URL or a recipient list) is resolved at send time and
// never logged.
//
// A delivery is retried three times on a 5xx, a 429 or a network error, with
// backoff. When the retries run out the failure is logged (notify_failed) and
// counted (forgeqa_notify_failed_total) and Send still returns nil, so a bus
// redelivery never re-sends to the channels that already succeeded. A project
// may send 60 notifications a minute; the next ones are dropped with a
// notify_rate_limited warning and one summary message goes out when the next
// window opens.
//
// Send needs only the stdlib and the ports it is given, so a test runs it
// against httptest servers, an SMTP double and ports/fakes.SecretResolver.
package notify
