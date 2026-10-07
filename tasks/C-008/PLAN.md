---
ticket: C-008
prompt: Implement C-008
branch: warp/C-008-FQA-243
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:40
---
# C-008 — Notifications: Slack, Teams, email, generic webhook with templates and redaction

## Goal
`pkg/lib/notify` implements `ports.Notifier`: `Send` resolves a project's `qa_notifications` rows, redacts and allow-lists the payload, renders `templates/notify/<event>.<channel>.tmpl`, and delivers through the Slack, Teams, email and signed-webhook adapters with retries and a per-project rate limit.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestNotify_AC1_SlackBlockKitCarriesOnlyAllowListedFields` | `go test ./pkg/lib/notify/... -run AC1` | todo |
| AC-2 | `TestNotify_AC2_TeamsCardRedactsBearerAndEmail` | `go test ./pkg/lib/notify/... -run AC2` | todo |
| AC-3 | `TestNotify_AC3_WebhookSignatureAndRetries` | `go test ./pkg/lib/notify/... -run AC3` | todo |
| AC-4 | `TestNotify_AC4_RateLimitDropsThe61stAndSendsOneSummary` | `go test ./pkg/lib/notify/... -run AC4` | todo |
| AC-5 | the whole package: adapters (httptest + SMTP fake), every event × channel golden, redaction, signature, retries, rate limit | `go test ./pkg/lib/notify/...` | todo |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/notify/` — `Notifier`, `Config`, stores, renderer + allow-lists, four adapters, rate limiter, metrics, `Fake`, tests, goldens
- `templates/notify/` — `<event>.<channel>.tmpl` for 11 events + the rate-limit summary; `embed.go` exposes them
- `docs/technical/connectors/notifications.md`, `docs/user/integrations/notifications.md`
- `docs/technical/contracts/CONFIG-KEYS.md` — append-only rows for the keys this ticket reads
- `tasks/C-008/`

## Steps
- [ ] 1. Plan committed
- [ ] 2. Templates + embed package
- [ ] 3. Types, store, renderer, allow-lists — proves: AC-1, AC-2
- [ ] 4. Adapters (slack, teams, webhook, email) + retries — proves: AC-3
- [ ] 5. Rate limiter + summary — proves: AC-4
- [ ] 6. Fake, bus-event helper, metrics
- [ ] Docs: technical page, user page, CONFIG-KEYS rows
- [ ] Verify: AC commands, `make check`, gitleaks, self-review
- [ ] RESULT.json filled, PR opened

## Decisions
- `Send` returns nil when a delivery fails after its retries (logged `notify_failed`, counter `forgeqa_notify_failed_total`). The bus subscriber retries a failing handler, which would re-send to channels that already succeeded. `Test(id)` returns the delivery error because a person is waiting for it.
- "Retried 3 times" is read literally: 1 attempt + 3 retries = 4 requests; only 5xx, 429 (honouring `Retry-After`) and network errors are retried.
- Rate limit counts `Send` calls that match at least one enabled subscription, per project, in a fixed one-minute window opened by the first counted call. The 61st is dropped (`notify_rate_limited` warn). The summary goes once, when the next window opens (next `Send` or `Flush`), to the targets that lost messages, and does not count against the new window.
- Webhook target (`target_ref`) resolves to the URL; the signing secret is a separate reference (`QA_NOTIFY_WEBHOOK_SECRET_REF`, default `store:notify-webhook`). The signature is the lowercase hex HMAC-SHA256 of the body.
- Email `target_ref` resolves to a comma-separated recipient list; SMTP credentials come from `QA_SMTP_USER_REF` / `QA_SMTP_PASS_REF`; sender from `QA_SMTP_FROM`.
- A row with an empty `target_ref` uses `QA_SLACK_WEBHOOK_REF` / `QA_TEAMS_WEBHOOK_REF` (defaults `store:slack` / `store:teams`).
- Allow-lists are per event (one Go table, identical for every channel of that event); a template that names a key outside the list fails to render (`missingkey=error`). `budget_stop` is not in the bus catalog; its keys are `runId, ticketRef, spentUsdMicros, budgetUsdMicros`.
- Templates live in `templates/notify/` and are embedded by a one-file Go package there (go:embed cannot reach outside its package directory).
- `go.mod` is untouched: stdlib `net/http`, `net/smtp`, `html/template`.

## Blockers
<!-- none yet -->

## Re-plans

## Verification

## Review
