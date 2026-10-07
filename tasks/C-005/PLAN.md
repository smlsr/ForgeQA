---
ticket: C-005
prompt: IMPLEMENT C-005
branch: warp/C-005-FQA-259
status: pr-open             # planning | building | verifying | pr-open | partial
updated: 2026-10-07T14:00
---
# C-005 — GitLab SCM connector: MR notes, commit statuses, webhooks, browse, CI template

## Goal
`pkg/lib/connectors/gitlab` implements `ports.Scm` (`connectors.ScmAdapter`) for gitlab.com and self-managed GitLab over REST API v4: browse (tree, raw file, blame, compare), merge requests (list, get, open, notes upserted by marker), commit statuses, branches, search, `X-Gitlab-Token` webhooks, ticket-key extraction and a polling fallback. `deploy/ci/gitlab/gitlab-ci-template.yml` is the include-able `forge-qa` job.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestGitlab_AC1_GetPRAndUpsertCommentFromCassette` | `go test ./pkg/lib/connectors/gitlab/ -run AC1` | pass |
| AC-2 | `TestGitlab_AC2_SetStatusMapsVerdictToGitlabStates` | `go test ./pkg/lib/connectors/gitlab/ -run AC2` | pass |
| AC-3 | `TestGitlab_AC3_WebhookVerifyRejectsBadTokenAndDecodesMergeRequest` | `go test ./pkg/lib/connectors/gitlab/ -run AC3` | pass |
| AC-4 | `TestGitlab_AC4_SelfManagedPathPrefixURLsMatchGolden` | `go test ./pkg/lib/connectors/gitlab/ -run AC4` | pass |
| AC-5 | whole package + `TestGitlab_AC5_CITemplateLint` + `ScmSuite` conformance | `go test ./pkg/lib/connectors/gitlab/...` | pass |

## Files (inside lock units)
- `pkg/lib/connectors/gitlab/` — adapter, webhook, poller, search, schema.json (tightened), tests, `testdata/` cassettes and URL golden
- `deploy/ci/gitlab/gitlab-ci-template.yml`
- `docs/technical/connectors/gitlab-scm-connector.md`, `docs/user/integrations/gitlab-scm-connector.md`
- `tasks/C-005/`

## Steps
- [x] 1. Plan
- [x] 2. Adapter: HTTP, errors, browse, MR, notes, statuses, branches, search
- [x] 3. Webhook, ticket key, poller
- [x] 4. Registration + schema
- [x] 5. Tests per AC, cassettes, golden, conformance
- [x] 6. CI template + lint test
- [x] 7. Docs
- [x] 8. Verify, RESULT.json, PR

## Decisions
- `ports.Scm` is frozen and `common.ScmEvent` has no branch, head sha or ticket key. `WebhookVerify` returns the port type (`Kind`, `PRID`, `Ref` = branch, `SHA` = head sha, `Actor`, `Repo`); `ParseWebhook` returns `gitlab.Event` (the port event plus `HeadSHA`, `Branch`, `TicketKey`, `Action`, `Command`). `GetPR` returns `common.PullRequest`; `GetMergeRequest` adds `IID`, changed files and notes (AC-1 "changes and existing notes").
- `ErrBadSignature` is defined in the gitlab package (nothing outside the lock units defines it) and wraps `ports.ErrInvalid`.
- Port states map to GitLab: pending→pending, success→success, failure→failed, error→canceled. Verdict words are accepted too: pass→success, fail→failed, risk→canceled (RISK).
- The CI template lives in `deploy/ci/gitlab/` so it stays inside the lock `deploy/ci/gitlab`.
- The webhook token is a second secret: config `webhookSecretRef`, resolved by the factory through the `ports.SecretResolver` passed to `Registration`. An unresolved token never fails the connector; webhooks are then rejected.
- No live GitLab is reachable here; cassettes are recorded with the go-vcr harness against an in-test GitLab stub (`QA_VCR_RECORD=1`), re-record against a test project when one exists.

## Blockers
None.

## Re-plans

## Verification
- `go test -race -count=1 -cover ./pkg/lib/connectors/gitlab/...`: pass, 89.2 % statements, 22 tests (AC1 to AC5).
- Cassettes replayed offline; recorded with `QA_VCR_RECORD=1` against the in-test GitLab fake and checked for leaks (no token, no webhook secret, no loopback host).
- `golangci-lint run ./pkg/lib/connectors/gitlab/...`, `make fmt-check vet forbidden docs-check`, `go build ./...`: pass. gitleaks is not installed on this runner; frontend gates not run (no frontend file touched).
- `go test ./pkg/lib/connectors/... ./pkg/lib/ports/...`: pass.

## Review
Changes: the gitlab connector package, tightened schema, CI template, two docs pages.
Risks: webhook and poller consumers must use `ParseWebhook`/`Poller` to get branch and ticket key; `WebhookVerify` alone returns the port event. Cassettes come from a fake, not a live GitLab.
Follow-ups: register `gitlab.Registration` in the binaries that build the Registry; I-006 owns the `forge-qa` CLI the template calls.
