---
ticket: C-004
prompt: IMPLEMENT C-004
branch: cursor/c-004-github-scm-connector-3d4c
status: pr-open            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T02:00
---
# C-004 — GitHub SCM connector: App/PAT auth, check runs, comments, webhooks, Action

## Goal
`pkg/lib/connectors/github` implements `ports.Scm` for GitHub.com and GHES (App or PAT auth, check run `forge-qa`, marker comments, verified webhooks with `/forge-qa` commands, polling fallback, ticket-key extraction) and `deploy/ci/github-action/action.yml` is a composite action that runs the forge-qa CLI in CI mode.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestGitHub_AC1_InstallationTokenMintedOnceAndReusedUntilFiveMinutesBeforeExpiry` | `go test ./pkg/lib/connectors/github/ -run AC1` | pass |
| AC-2 | `TestGitHub_AC2_RiskVerdictCreatesNeutralCheckRunAndSecondCallUpdatesIt` | `go test ./pkg/lib/connectors/github/ -run AC2` | pass |
| AC-3 | `TestGitHub_AC3_BadSignatureIsErrBadSignatureAndRetestCommentIsACommandEvent` | `go test ./pkg/lib/connectors/github/ -run AC3` | pass |
| AC-4 | `TestGitHub_AC4_MissingChecksPermissionFallsBackToCommitStatusAndLogsOnce` | `go test ./pkg/lib/connectors/github/ -run AC4` | pass |
| AC-5 | whole package (portstest.ScmSuite, every method, App auth, check runs, webhooks, key extraction) + `deploy/ci/github-action/test.sh` | `go test ./pkg/lib/connectors/github/...` and `bash deploy/ci/github-action/test.sh` | pass |

## Files (all inside lock units)
- `pkg/lib/connectors/github/` — adapter, auth, check runs, webhooks, polling, key extraction, schema.json (extended), tests
- `deploy/ci/github-action/` — `action.yml`, `test.sh`
- `docs/technical/connectors/github-scm-connector.md`, `docs/user/integrations/github-scm-connector.md`
- `tasks/C-004/`

## Steps
- [x] 1. Plan committed
- [x] 2. Config, schema, errors, HTTP wrapper (auth header, rate-limit awareness, status mapping)
- [x] 3. App/PAT auth with shared installation-token cache (fake clock)
- [x] 4. Contents, blame, diff, PRs, comments, branches, search
- [x] 5. Check run + commit-status fallback
- [x] 6. Webhook verify, command parsing, polling fallback, ticket-key extraction
- [x] 7. Registry `Register`, tests per AC and ScmSuite
- [x] 8. Composite action + shell test
- [x] 9. Docs pages
- [x] 10. Verify (go test -race, lint, forbidden, gitleaks), RESULT.json, PR

## Decisions
- Cassettes: no test repository or network is available to this runner, so the tests replay a fake GitHub server (`httptest`) behind the shared `connectors.HTTPClient`. Request/response shapes follow the GitHub REST docs. `testutil` cassettes can replace the fake when someone records against the real test repository.
- `ports.Scm.SetStatus` has four states and no RISK. The adapter accepts `risk` and `neutral` as extra states: check run conclusion `neutral`, commit-status fallback `success` with a `RISK:` description (a neutral check does not block a merge either).
- `common.ScmEvent` has no command field and is outside this lock. `WebhookVerify` returns `Kind: "command"` with `Ref` = the command line (`retest`, `fix "text"`); `Verify` returns the richer `Event` with `Command` and `Args`. Open question for the poller ticket (C-007).
- A GitHub App private key is the connector secret in `app` mode; the PAT is the secret in `pat` mode. The webhook secret is a second reference (`webhookSecretRef`) that `Register` resolves through the SecretResolver per build, since `connectors.Spec` carries one secret.
- The installation-token cache is shared by every adapter a `Register` call builds (the registry builds adapters per request) and keyed by base URL, app id, installation id and a hash of the key.
- No change to `cmd/*/wire.go`: those files wire the ports registry, not the connectors registry; `github.Register` is the one-line hook for whoever owns the connectors wiring.
- The composite action wraps `forge-qa ci` (ticket I-006, not yet on `main`); its shell test uses a stub `forge-qa` on PATH.

## Blockers
- Recording cassettes against a real test repository (see Decisions).

## Re-plans

## Verification
- `go test -race -count=1 -cover ./pkg/lib/connectors/github/...`: pass, 88.4 %. `go test ./pkg/lib/connectors/...` and `go test ./...`: pass.
- `bash deploy/ci/github-action/test.sh`: 69 passed, 0 failed; mutation check: removing the `project` input or hard-coding the api-key line makes it fail.
- `golangci-lint run ./pkg/lib/connectors/...`, `make forbidden fmt-check vet schemas-check`, `go run ./cmd/docs-check`: clean. `gitleaks git --log-opts=origin/main..HEAD`: no leaks.
- Not run: `make check` frontend gates and the mkdocs strict build (no Node/Docker on this runner); this ticket touches neither.
- No `.warp` beam or Jira key in the workspace, so no Jira transition was made.

## Review
Changes: the GitHub adapter (auth, repo reads, PRs, comments, check runs with fallback, webhooks, polling, ticket keys), extended `schema.json`, the composite action with its shell test, two docs pages.
Risks: `forge-qa ci` flags are assumed until I-006 lands; check-run ownership filter relies on `app.id` equalling the configured `appId`.
Follow-ups: C-007 (use `Verify` for commands, route `ErrEventIgnored` to a 200), wiring `github.Register` in the connectors composition root, recording cassettes against a test repository, console labels for the connector form.
Lessons: none (no corrections).
