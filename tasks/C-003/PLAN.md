---
ticket: C-003
prompt: IMPLEMENT C-003
branch: warp/C-003-FQA-257
status: building            # planning | building | verifying | pr-open | partial
updated: 2026-10-07T02:00
---
# C-003 — Bitbucket Cloud and DC SCM connector: PRs, comments, build status, webhooks

## Goal
`pkg/lib/connectors/bitbucket` registers the kinds `bitbucket` (Cloud REST 2.0) and `bitbucket_dc` (Data Center REST 1.0), both implementing `ports.Scm`, plus webhook verification, ticket-key extraction, polling with watermarks and a Bitbucket Pipelines include.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestBitbucket_AC1_GetPRFromCassetteAndUpsertUpdatesInPlace` | `go test ./pkg/lib/connectors/bitbucket/ -run AC1` | todo |
| AC-2 | `TestBitbucket_AC2_SetStatusMapsVerdictsOneRequestEach` | `go test ./pkg/lib/connectors/bitbucket/ -run AC2` | todo |
| AC-3 | `TestBitbucket_AC3_WebhookSignatureAndEvent` | `go test ./pkg/lib/connectors/bitbucket/ -run AC3` | todo |
| AC-4 | `TestBitbucket_AC4_DataCenterReadsUse10EndpointsAndMatchCloudShape` | `go test ./pkg/lib/connectors/bitbucket/ -run AC4` | todo |
| AC-5 | whole package incl. conformance (Cloud, DC), key table, polling, pipelines include shell test | `go test ./pkg/lib/connectors/bitbucket/...` | todo |

## Files (all inside lock units)
- `pkg/lib/connectors/bitbucket/` — adapters (Cloud, DC), webhook, ticket keys, polling, factory, tests, cassettes, schema
- `deploy/ci/bitbucket-pipelines-include.yml`, `deploy/ci/bitbucket/` — pipelines include and its shell test
- `docs/technical/connectors/bitbucket-cloud-dc-scm-connector.md`, `docs/user/integrations/bitbucket-cloud-dc-scm-connector.md`
- `tasks/C-003/`

## Steps
- [x] 1. Plan committed
- [ ] 2. Shared helpers: config, HTTP calls, errors, pagination
- [ ] 3. Cloud adapter (files, blame via file history, diff, PRs, comments, status, branch, search, probe)
- [ ] 4. Data Center adapter
- [ ] 5. Webhook verify, ticket keys, polling, factory registration
- [ ] 6. Pipelines include + shell test
- [ ] 7. Tests per AC, cassettes, conformance suite on a stateful fake host
- [ ] 8. Docs pages
- [ ] 9. Verify (go test -race, make fmt-check vet lint forbidden docs-check), RESULT.json, PR

## Decisions
- `ports.Scm` is frozen and `common.ScmEvent` has no `headSha`, `branch` or `ticketKey`. The package adds `VerifyWebhook` returning a richer `Event`; `WebhookVerify` converts it (`Ref` = branch, `SHA` = head sha).
- Both kinds live in this package (the ticket's `what` says so); `bitbucket_dc/schema.json` belongs to C-001 and stays untouched. Extra optional config keys are accepted because the schemas do not forbid additional properties.
- Port status states map `pending→INPROGRESS`, `success→SUCCESSFUL`, `failure→FAILED`, `error→STOPPED` (the pipeline sends RISK as `error` with the description). Data Center has no STOPPED, so it gets FAILED with a `risk:` description prefix.
- Cloud has no blame endpoint: blame is derived from `filehistory` plus the file at each commit (line diff, bounded).
- The webhook secret is a second secret ref in the config (`webhookSecretRef`), resolved through the `SecretResolver` given to `Register` at verify time.
- The pipelines include is `deploy/ci/bitbucket-pipelines-include.yml` as the ticket's `what` names it; its shell test lives in `deploy/ci/bitbucket/`. `INSTALL.md` is outside the lock units, so the include is documented on the two pages of this ticket.
- Cassettes are generated from an in-process fake Bitbucket host that serves the vendor JSON shapes (no live call in this environment); `QA_VCR_RECORD=1` re-records them against it, and the same harness re-records against the real vendor with a real transport.

## Blockers

## Re-plans

## Verification

## Review
