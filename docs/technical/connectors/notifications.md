---
title: Notifications
ticket: C-008
audience: technical
related: [P-010, P-018, C-007, A-021]
updated: 2026-10-07
---
# Notifications

`pkg/lib/notify` tells people about verdicts, queue items, questions, approvals and SLA breaches in Slack, Microsoft Teams, email or a signed webhook. It implements the `Notifier` port (`pkg/lib/ports`). The qa-poller bus subscriber (C-007) calls `Notifier.Send` for the events below; the console's notification settings (A-021) read and write the rows and call `Notifier.Test`.

No process invents its own message. A message contains only the payload keys on the event's allow-list, every value is redacted, and the destination is a secret reference that is resolved at send time.

## How it works

```mermaid
sequenceDiagram
  participant P as qa-poller (bus subscriber)
  participant N as Notifier
  participant S as qa_notifications
  participant V as SecretResolver
  participant A as Adapter (slack, teams, email, webhook)
  P->>N: Send(project, event, payload)
  N->>S: enabled rows for project and event
  N->>N: rate limit per project
  N->>N: allow-list keys, redact, render template
  loop each row
    N->>V: Resolve(target_ref)
    N->>A: Deliver(target, message)
    A-->>N: ok, or error (retried)
  end
  N-->>P: nil
```

1. `Send` strips `com.forgeqa.` from the event name, so a bus type and a short name are the same event. No enabled row means nothing happens and `Send` returns nil.
2. The per-project limiter counts the call. See Rate limit.
3. The payload is reduced to the event's allow-list (`pkg/lib/notify/events.go`), and every value passes through `pkg/util/redact` (Bearer tokens, JWTs, card numbers, emails when `REDACT_PII=true`, registered secrets, and any key that names a secret). The rendered body is redacted once more.
4. The template `templates/notify/<event>.<channel>.tmpl` is executed with the redacted keys plus `event`, `title`, `project` and `link`. A template that names a key outside the allow-list fails to render.
5. The row's `target_ref` (or the channel default) is resolved to the destination and handed to the adapter. The resolved value is registered with the redactor.

### Events and their allow-lists

| Event | Keys a template may use | Console link |
|---|---|---|
| `run.finished` | runId, ticketRef, overall, pass | `/qa/runs/<runId>` |
| `run.kicked_back` | runId, ticketRef, reason, missing | `/qa/runs/<runId>` |
| `queue.enqueued` | queueId, runId, overall, slaDueAt | `/qa/queue/manual` |
| `queue.decided` | queueId, runId, state, overall, actor | `/qa/queue/manual` |
| `queue.sla_breached` | queueId, runId | `/qa/queue/manual` |
| `clarification.requested` | clarificationId, runId, ticketRef, questionCount | `/qa/clarifications` |
| `approval.requested` | approvalId, kind, runId, subject | `/qa/approvals` |
| `approval.decided` | approvalId, kind, state, actor | `/qa/approvals` |
| `strategy.proposed` | proposalId, kind | `/qa/strategies` |
| `scout.finished` | scoutRunId, proposalCount | `/qa/scout` |
| `budget_stop` | runId, ticketRef, spentUsdMicros, budgetUsdMicros | `/qa/runs/<runId>` |

Everything else in the payload (ticket bodies, prompts, completions, PR references, project ids) is dropped. `budget_stop` is not a bus type; the worker's budget guard sends it. Adding an event means adding its allow-list in `events.go` and five templates; a test fails when either is missing.

### Channels

| Channel | Destination (`target_ref` resolves to) | Body |
|---|---|---|
| `slack` | incoming webhook URL | Block Kit JSON (header, fields, project context, "Open in console" button) |
| `teams` | incoming webhook URL | Adaptive Card 1.4 in a `message` envelope |
| `email` | comma-separated recipients (`QA Team <qa@example.com>, lead@example.com`) | multipart/alternative: text from `<event>.email-text.tmpl`, HTML from `<event>.email.tmpl` |
| `webhook` | URL | JSON `{event, title, project, link, data}`; header `X-Forge-QA-Signature` |

The webhook signature is the lowercase hex HMAC-SHA256 of the exact request body, keyed with the secret named by `QA_NOTIFY_WEBHOOK_SECRET_REF`. A receiver recomputes it over the raw body and compares in constant time (`notify.VerifySignature`). Email goes through SMTP with STARTTLS when the server offers it; credentials are sent only over TLS, or to `localhost`.

### Retries

A delivery is tried once and retried three times, with exponential backoff from 500 ms (jittered, capped at 10 s). Retried: HTTP 5xx, HTTP 429 (the wait is at least `Retry-After`), SMTP 4xx, network errors. Not retried: other HTTP 4xx, SMTP 5xx, an invalid recipient list, a missing secret. After the last attempt the failure is logged as `notify_failed` and counted. `Send` still returns nil: the other channels have been tried, and a redelivered bus event would repeat the ones that worked. `Test(project, id)` returns the delivery error instead, because a person is waiting for the answer.

### Rate limit

Each project may send 60 notifications per one-minute window. A window opens at the first counted `Send`. Further calls in the window are dropped with a `notify_rate_limited` warning and counted. When the next window opens (the next `Send` for the project, or `Flush`), one summary message "Notifications dropped (rate limit)" goes to the channels that lost messages, and it does not count against the new window. A `Send` with no matching row is not counted.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Port | `ports.Notifier.Send(ctx, projectID, event, payload)` | empty event or project: `ErrInvalid`; no row: nil |
| Go | `Notifier.Test(ctx, projectID, id)` | sends a `[Test]` sample through one row; ignores the rate limit; returns the delivery error |
| Go | `Notifier.HandleBusEvent(ctx, type, data)` | for the qa-poller subscriber; reads `projectId` from `data`; ignores types that are not notifications |
| Go | `Notifier.Flush(ctx)` | sends summaries of ended windows; call about once a minute |
| Go | `Store`, `MemoryStore`, `DBStore` | `DBStore` reads `qa_notifications` through `db.WithSystem` |
| Go | `Adapter` | `Config.Adapters` replaces or adds a channel |
| Go | `Fake` | records the allow-listed, redacted payload; for other packages' tests |

## Data

Reads `qa_notifications` (`project_id`, `channel`, `event`, `target_ref`, `enabled`). It writes nothing. `target_ref` is a secret reference (`store:<name>`, `env:<VAR>`, `gcpsm:<resource>`, `vault:<path>`), never the URL. A row with an empty `target_ref` uses `QA_SLACK_WEBHOOK_REF` or `QA_TEAMS_WEBHOOK_REF`.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `QA_SLACK_WEBHOOK_REF` | `store:slack` | poller | yes |
| `QA_TEAMS_WEBHOOK_REF` | `store:teams` | poller | yes |
| `QA_SMTP_HOST` | (none: email fails with a clear log line) | poller | |
| `QA_SMTP_PORT` | `587` | poller | |
| `QA_SMTP_USER_REF` | (none: no SMTP auth) | poller | yes |
| `QA_SMTP_PASS_REF` | | poller | yes |
| `QA_SMTP_FROM` | `forge-qa@localhost` | poller | |
| `QA_NOTIFY_WEBHOOK_SECRET_REF` | `store:notify-webhook` | poller | yes |
| `QA_CONSOLE_BASE_URL` | `http://localhost:3100` | poller | |
| `REDACT_PII` | `true` | all | |

`notify.ConfigFromEnv` reads these keys. Retry count, backoff and the rate limit are fields of `notify.Config` with the defaults above.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Webhook returns 5xx or 429 | Retries three times, then gives up | `notify_failed` error log, `forgeqa_notify_failed_total{channel,event}` |
| Webhook returns another 4xx | No retry | same |
| Secret reference does not resolve | No delivery for that row; other rows still go | `notify_failed`, failed counter |
| SMTP host missing, recipient invalid, SMTP 5xx | No retry | `notify_failed` |
| More than 60 notifications a minute for a project | Drops the rest, sends one summary at the next window | `notify_rate_limited` warning, `forgeqa_notify_rate_limited_total` |
| Row names an event without templates (for example `run.completed`) | Skips it | `notify_unknown_event` warning |
| Store query fails | `Send` returns the error so the bus handler retries | error from `Send` |

## Observability

Log events (zerolog, module `notify`, with `project_id`): `notify_failed` (error; channel, event, notification id, error with secrets masked), `notify_rate_limited` (warn), `notify_unknown_event` (warn). Webhook URLs, SMTP passwords and signing secrets never appear in a log line or an error.

Metrics: `forgeqa_notify_sent_total{channel,event}`, `forgeqa_notify_failed_total{channel,event}`, `forgeqa_notify_rate_limited_total{project_id}`. They go through the `notify.Metrics` interface; the telemetry wiring adapts it to OpenTelemetry.

## Run and test locally

```bash
go test ./pkg/lib/notify/...
go test ./pkg/lib/notify -run Golden -update   # after changing a template
```

The tests use `httptest` receivers, an in-process SMTP server and `ports/fakes.SecretResolver`; nothing leaves the machine. Golden files are in `pkg/lib/notify/testdata/golden`, one per event and channel.
