---
ticket: C-004
prompt: IMPLEMENT C-004
branch: warp/C-004-FQA-258
status: pr-open            # planning | building | verifying | pr-open | partial
updated: 2026-10-07T14:00
---
# C-004 — GitHub SCM connector: App/PAT auth, check runs, comments, webhooks, Action

## Goal
`pkg/lib/connectors/github` implements `ports.Scm` (`connectors.ScmAdapter`) for GitHub.com and GHES: GitHub App or PAT auth, contents/blame/diff/PR reads, PR comment upsert by marker, a `forge-qa` check run (commit-status fallback), branch and PR creation, code search with rate-limit awareness, HMAC-verified webhooks (incl. `/forge-qa` commands), ticket-key extraction and a polling fallback. `deploy/ci/github-action` is a composite action that runs the forge-qa CLI in CI mode.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestGithub_AC1_InstallationTokenMintedOnceAndRefreshedFiveMinutesBeforeExpiry` | `go test ./pkg/lib/connectors/github/ -run AC1` | pass |
| AC-2 | `TestGithub_AC2_RiskVerdictCreatesNeutralCheckRunThenUpdatesIt` | `go test ./pkg/lib/connectors/github/ -run AC2` | pass |
| AC-3 | `TestGithub_AC3_BadSignatureRejectedAndRetestCommandDecoded` | `go test ./pkg/lib/connectors/github/ -run AC3` | pass |
| AC-4 | `TestGithub_AC4_MissingChecksPermissionFallsBackToCommitStatusLoggedOnce` | `go test ./pkg/lib/connectors/github/ -run AC4` | pass |
| AC-5 | whole package (port conformance suite, every method, key extraction, poller) + `deploy/ci/github-action/test.sh` | `go test ./pkg/lib/connectors/github/... && bash deploy/ci/github-action/test.sh` | pass |

## Files (inside lock units)
- `pkg/lib/connectors/github/` — config, auth, client, adapter, checks, webhook, keys, poller, register, tests, `schema.json` (tightened)
- `deploy/ci/github-action/` — `action.yml`, `test.sh`, `examples/github-action-usage.yml`, `README.md`
- `docs/technical/connectors/github-scm-connector.md`, `docs/user/integrations/github-scm-connector.md`
- `tasks/C-004/`

## Steps
- [x] 1. Plan committed
- [x] 2. Config, auth (JWT, installation token cache), HTTP plumbing
- [x] 3. Reads: ListFiles, GetFile, Blame, Diff, PRs
- [x] 4. Writes: comments, check run, status fallback, branch, PR, search
- [x] 5. Webhook, key extraction, poller, registration
- [x] 6. Composite action + shell test
- [x] 7. Docs
- [x] 8. Verify, RESULT.json, PR

## Decisions
- No new Go module: the App JWT (RS256) is built with the standard library.
- `ports.Scm.SetStatus` takes pending|success|failure|error. A RISK verdict arrives as the extra state `neutral` (alias `risk`), which maps to a neutral check run; `SetCheck` takes the full summary markdown. With the commit-status fallback neutral becomes `success` with a `RISK:` description (the status API has no neutral).
- `common.ScmEvent` has no command field and `pkg/common` is outside the lock. `Adapter.Verify` returns `github.Event` (embeds `common.ScmEvent`, adds `Command`, `Args`); `WebhookVerify` returns the embedded event with `Kind: "command"` and `Ref` set to the command name.
- The webhook secret and the private key come from secret references resolved at call time: the connector row's `secret_ref` is the PAT or the App private key; `webhookSecretRef` (config) is the webhook HMAC secret, resolved through the `ports.SecretResolver` given to `Register`.
- Cassettes recorded against a live test repository need credentials this runner does not have; the tests run against an in-process GitHub stub (httptest) and one go-vcr cassette replay of the App flow built from the stub. See Blockers.
- `examples/github-action-usage.yml` is outside the lock; the example ships at `deploy/ci/github-action/examples/github-action-usage.yml`.

## Blockers
- Live cassette recording against a real test repository (no GitHub credentials here).

## Re-plans

## Verification
- `go test -race -count=1 -cover ./pkg/lib/connectors/github/...`: pass, 86.5 % statements; the whole `./pkg/... ./cmd/... ./ci/...` suite passes.
- `bash deploy/ci/github-action/test.sh`: 19 checks pass (also run from `TestGithub_AC5_ActionShellTest`).
- AC-1 on the fake clock: 1 installation token for 4 calls, none re-minted 6 minutes before expiry, one new token at 4m59s before expiry.
- AC-4: two `SetStatus` calls against a 403 stub write two commit statuses and `checks_permission_missing` appears once.
- `make fmt-check vet forbidden docs-check schemas-check`, `golangci-lint run ./...`, `gitleaks git` over `origin/main..HEAD`: clean. The frontend gates are untouched by this ticket.

## Review
Changes: the github connector package (App/PAT auth, reads, comment upsert, check run with status fallback, branches and PRs, search with rate-limit waits, webhooks, key extraction, poller, registration), the composite action with shell test and usage example, two docs pages.
Risks: the stub is a model of GitHub, not GitHub: re-record the cassette against a test repository before relying on exact response shapes (see Blockers). Command authorisation is left to the webhook receiver.
Follow-ups: C-004 consumers wire `github.Register` where the connector registry is built; I-006 ships the `forge-qa ci` subcommand the action calls; P-003 may add `Command` to `common.ScmEvent`.
