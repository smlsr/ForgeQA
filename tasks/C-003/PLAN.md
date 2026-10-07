---
ticket: C-003
prompt: IMPLEMENT C-003
branch: warp/C-003-FQA-257
status: verifying            # planning | building | verifying | pr-open | partial
updated: 2026-10-07T02:00
---
# C-003 — Bitbucket Cloud and DC SCM connector: PRs, comments, build status, webhooks

## Goal
`pkg/lib/connectors/bitbucket` registers the kinds `bitbucket` (Cloud REST 2.0) and `bitbucket_dc` (Data Center REST 1.0), both implementing `ports.Scm`, plus webhook verification, ticket-key extraction, polling with watermarks and a Bitbucket Pipelines include.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestBitbucket_AC1_GetPRFromCassetteAndUpsertUpdatesInPlace` | `go test ./pkg/lib/connectors/bitbucket/ -run AC1` | pass |
| AC-2 | `TestBitbucket_AC2_SetStatusMapsVerdictsOneRequestEach` | `go test ./pkg/lib/connectors/bitbucket/ -run AC2` | pass |
| AC-3 | `TestBitbucket_AC3_InvalidSignatureIsRejectedBeforeParsing`, `TestBitbucket_AC3_ValidSignatureReturnsTheEvent` | `go test ./pkg/lib/connectors/bitbucket/ -run AC3` | pass |
| AC-4 | `TestBitbucket_AC4_DataCenterReadsUse10EndpointsAndMatchCloudShape` | `go test ./pkg/lib/connectors/bitbucket/ -run AC4` | pass |
| AC-5 | whole package incl. conformance (Cloud, DC), key table, polling, pipelines include shell test | `go test ./pkg/lib/connectors/bitbucket/...` | pass |

## Files (all inside lock units)
- `pkg/lib/connectors/bitbucket/` — adapters (Cloud, DC), webhook, ticket keys, polling, factory, tests, cassettes, schema
- `deploy/ci/bitbucket-pipelines-include.yml`, `deploy/ci/bitbucket/` — pipelines include and its shell test
- `docs/technical/connectors/bitbucket-cloud-dc-scm-connector.md`, `docs/user/integrations/bitbucket-cloud-dc-scm-connector.md`
- `tasks/C-003/`

## Steps
- [x] 1. Plan committed
- [x] 2. Shared helpers: config, HTTP calls, errors, pagination
- [x] 3. Cloud adapter (files, blame via file history, diff, PRs, comments, status, branch, search, probe)
- [x] 4. Data Center adapter
- [x] 5. Webhook verify, ticket keys, polling, factory registration
- [x] 6. Pipelines include + shell test
- [x] 7. Tests per AC, cassettes, conformance suite on a stateful fake host
- [x] 8. Docs pages
- [x] 9. Verify (go test -race, make fmt-check vet lint forbidden docs-check), RESULT.json, PR

## Decisions
- `ports.Scm` is frozen and `common.ScmEvent` has no `headSha`, `branch` or `ticketKey`. The package adds `VerifyWebhook` returning a richer `Event`; `WebhookVerify` converts it (`Ref` = branch, `SHA` = head sha).
- Both kinds live in this package (the ticket's `what` says so); `bitbucket_dc/schema.json` belongs to C-001 and stays untouched. Extra optional config keys are accepted because the schemas do not forbid additional properties.
- Port status states map `pending→INPROGRESS`, `success→SUCCESSFUL`, `failure→FAILED`, `error→STOPPED` (the pipeline sends RISK as `error` with the description). Data Center has no STOPPED, so it gets FAILED with a `risk:` description prefix.
- Cloud has no blame endpoint: blame is derived from `filehistory` plus the file at each commit (line diff, bounded).
- The webhook secret is a second secret ref in the config (`webhookSecretRef`), resolved through the `SecretResolver` given to `Register` at verify time.
- The pipelines include is `deploy/ci/bitbucket-pipelines-include.yml` as the ticket's `what` names it; its shell test lives in `deploy/ci/bitbucket/`. `INSTALL.md` is outside the lock units, so the include is documented on the two pages of this ticket.
- Port `ports.Scm` has no `files`/`comments` on `PullRequest`; `GetPRDetail` adds them as an adapter method instead of changing the frozen port or `pkg/common`.
- The marker travels as a hidden tag `<!-- forge-qa-marker: <marker> -->` appended to the comment; an unchanged body sends no write.
- Cassettes are generated from an in-process fake Bitbucket host that serves the vendor JSON shapes (no live call in this environment); `QA_VCR_RECORD=1` re-records them against it, and the same harness re-records against the real vendor with a real transport.

## Blockers
- `mkdocs build` (the second half of `make docs-check`) needs Docker, which this runner does not have. `go run ./cmd/docs-check` (frontmatter, ownership, images, Mermaid) passes.
- Frontend gates of `make check` (`pnpm turbo ...`) were not run: no frontend file is touched and the runner Node is older than the pinned one (see C-001).
- No process builds a `connectors.Registry` yet, so `bitbucket.Register` is not called from any `cmd/*/wire.go`. Adding it there is a one-line follow-up for the ticket that wires the registry.
- `INSTALL.md` is outside the lock units; the pipelines include is documented on the two pages of this ticket.
- Nothing was recorded against a live Bitbucket (no credentials, no network by design): the cassettes replay a synthetic repository served by an in-process fake host. The Cloud `diff/{head}..{base}` direction and the Data Center `text/plain` compare diff are taken from vendor docs and must be confirmed with one live recording.

## Re-plans
None.

## Verification
- `go test -race -count=1 -cover ./pkg/lib/connectors/bitbucket/...`: pass, 90.2 % statements, every AC1 to AC5 test, both kinds.
- Per-AC: `go test ./pkg/lib/connectors/bitbucket/ -run AC1|AC2|AC3|AC4|AC5` each pass.
- Mutation checks: reversing the Cloud diff spec fails `AC5_DiffReturnsPatchAndRenameAwareFiles`; shifting blame ownership fails `AC4_DataCenterReads...` and `AC5_BlameFollowsLines...`.
- `bash deploy/ci/bitbucket/test-pipelines-include.sh`: 10 checks ok (also run from `go test` by `AC5_PipelinesIncludeShellTest`).
- `make fmt-check vet forbidden schemas-check`, `golangci-lint run ./pkg/lib/connectors/...`, `go run ./cmd/docs-check` and `go test ./...`: pass. `gitleaks`: no leaks.
- Cassettes: no credential, no Authorization header, no webhook secret (`grep -c` on `testdata/*.yaml` is 0).

## Review
Changes: the `bitbucket` package (Cloud and Data Center backends behind one `Adapter` that implements `ports.Scm`; webhook verification with HMAC-SHA256; ticket-key extraction; polling with a watermark; Cloud blame derived from file history; DC local ripgrep search), six cassettes, optional keys in the Cloud schema, the Pipelines include and its shell test, two docs pages.
Risks: Cloud diff direction and DC text diff are unverified against a live host (see Blockers); Cloud blame costs up to 51 requests per file; the Data Center schema (C-001) does not validate the new optional keys, so `New` validates `jiraKey` itself.
Follow-ups: wire `bitbucket.Register` where the registry is built; confirm the two vendor assumptions with a live recording; harness limit with Luhn-valid timestamps goes to the owner of `testutil`.
Lessons: `connectors--C-003--cassette-scrubber-masks-luhn-valid-timestamps`, `quality--C-003--fmt-print-in-fixture-code-strings`.
