---
ticket: C-008
prompt: Implement C-008
branch: warp/C-008-FQA-243
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:55
---
# C-008 — Notifications: Slack, Teams, email, generic webhook with templates and redaction

## Goal
`pkg/lib/notify` implements `ports.Notifier`: `Send` resolves a project's `qa_notifications` rows, redacts and allow-lists the payload, renders `templates/notify/<event>.<channel>.tmpl`, and delivers through the Slack, Teams, email and signed-webhook adapters with retries and a per-project rate limit.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestNotify_AC1_SlackBlockKitCarriesOnlyAllowListedFields` | `go test ./pkg/lib/notify/... -run AC1` | pass |
| AC-2 | `TestNotify_AC2_TeamsCardRedactsBearerAndEmail` | `go test ./pkg/lib/notify/... -run AC2` | pass |
| AC-3 | `TestNotify_AC3_WebhookSignatureAndRetries` | `go test ./pkg/lib/notify/... -run AC3` | pass |
| AC-4 | `TestNotify_AC4_RateLimitDropsThe61stAndSendsOneSummary` | `go test ./pkg/lib/notify/... -run AC4` | pass |
| AC-5 | the whole package: adapters (httptest + SMTP fake), every event × channel golden, redaction, signature, retries, rate limit | `go test ./pkg/lib/notify/...` | pass |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/notify/` — `Notifier`, `Config`, stores, renderer + allow-lists, four adapters, rate limiter, metrics, `Fake`, tests, goldens
- `templates/notify/` — `<event>.<channel>.tmpl` for 11 events + the rate-limit summary; `embed.go` exposes them
- `docs/technical/connectors/notifications.md`, `docs/user/integrations/notifications.md`
- `docs/technical/contracts/CONFIG-KEYS.md` — append-only rows for the keys this ticket reads
- `tasks/C-008/`

## Steps
- [x] 1. Plan committed
- [x] 2. Templates + embed package
- [x] 3. Types, store, renderer, allow-lists — proves: AC-1, AC-2
- [x] 4. Adapters (slack, teams, webhook, email) + retries — proves: AC-3
- [x] 5. Rate limiter + summary — proves: AC-4
- [x] 6. Fake, bus-event helper, metrics
- [x] Docs: technical page, user page, CONFIG-KEYS rows
- [x] Verify: AC commands, `make check`, gitleaks, self-review
- [x] RESULT.json filled, PR opened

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
- The `forgeqa_notify_*` counters are not rows of the metric catalog in `pkg/util/otel/catalog.go` / OTEL.md (outside this ticket's locks). The notifier counts through its own `Metrics` interface; whoever wires qa-poller (C-007) adapts it to the OTel meter and adds the three catalog rows.
- The bus subscriber that calls `Notifier.HandleBusEvent` belongs to C-007 (qa-poller); this ticket ships the handler it calls, not the subscription.
- No live-Postgres test of `DBStore`: it is tested through gorm DryRun (SQL and arguments) and a failing Scoper; the compose database is not available to this run.

## Re-plans

## Verification
- `go test ./pkg/lib/notify/... -run AC1|AC2|AC3|AC4` each: ok. `go test ./pkg/lib/notify/... -race -cover`: ok, 92.6% of statements.
- `make fmt-check vet lint forbidden`: green. `go test ./...`: all packages ok. `go run ./cmd/docs-check`: ok. `gitleaks git --log-opts=origin/main..HEAD`: no leaks.
- `git diff --stat origin/main -- go.mod go.sum`: empty.
- Golden files: 60 (11 events + rate_limited x slack, teams, webhook, email, email-text) in `pkg/lib/notify/testdata/golden`.

## Review
Adds `pkg/lib/notify` (Notifier, stores, renderer with per-event allow-lists, Slack/Teams/webhook/email adapters, retries, per-project rate limit with summary, Fake) and the 60 templates under `templates/notify`. Risks: the retry wait happens inside `Send` (up to ~3.5 s per failing channel). Follow-ups: C-007 wires the bus subscriber and the metrics adapter; A-021 exposes CRUD and `Test`. No lessons: no correction happened.
