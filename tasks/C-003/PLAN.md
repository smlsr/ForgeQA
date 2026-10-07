---
ticket: C-003
prompt: IMPLEMENT C-003
branch: warp/C-003-FQA-257
status: building            # planning | building | verifying | pr-open | partial
updated: 2026-10-07T14:00
---
# C-003 — Bitbucket Cloud and DC SCM connector

## Goal
`pkg/lib/connectors/bitbucket` registers two SCM kinds, `bitbucket` (Cloud REST 2.0) and `bitbucket_dc` (Data Center REST 1.0), both implementing `ports.Scm`: files, blame, diff, PRs, marker comments, build status, branches, search, webhook verification and polling. A Pipelines include runs `forge-qa ci --pr $BITBUCKET_PR_ID`.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestBitbucket_AC1_*` (GetPRDetail on PR #12 cassette; upsert PUTs the existing comment) | `go test ./pkg/lib/connectors/bitbucket/ -run AC1` | todo |
| AC-2 | `TestBitbucket_AC2_*` (pass, fail, risk → SUCCESSFUL, FAILED, STOPPED; one request each) | `go test ./pkg/lib/connectors/bitbucket/ -run AC2` | todo |
| AC-3 | `TestBitbucket_AC3_*` (bad signature → ErrBadSignature, nothing parsed; valid → pr_updated, HOS-7) | `go test ./pkg/lib/connectors/bitbucket/ -run AC3` | todo |
| AC-4 | `TestBitbucket_AC4_*` (DC files/blame on 1.0 cassette, same shape as Cloud; `portstest.ScmSuite` for both) | `go test ./pkg/lib/connectors/bitbucket/ -run AC4` | todo |
| AC-5 | whole package + `deploy/ci/bitbucket/test-include.sh` + 12-form key table + polling watermarks | `go test ./pkg/lib/connectors/bitbucket/...` | todo |

## Files (inside lock units)
- `pkg/lib/connectors/bitbucket/` — package code, `schema.json` (optional keys added), `testdata/` cassettes
- `deploy/ci/bitbucket/` — `bitbucket-pipelines-include.yml`, `test-include.sh`
- `docs/technical/connectors/bitbucket-cloud-dc-scm-connector.md`, `docs/user/integrations/bitbucket-cloud-dc-scm-connector.md`
- `tasks/C-003/`

## Steps
- [x] 1. Plan committed
- [ ] 2. Shared types: config, auth, errors, state mapping, ticket-key extraction, webhook verify/parse
- [ ] 3. Cloud adapter
- [ ] 4. DC adapter
- [ ] 5. Polling, local ripgrep search
- [ ] 6. Fakes + cassettes, tests per AC, conformance
- [ ] 7. Pipelines include and shell test
- [ ] 8. Docs, RESULT.json, verify, PR

## Decisions
- The frozen `ports.Scm` returns `common.PullRequest` and `common.ScmEvent`, which carry no files, comments or ticket key. The package adds `GetPRDetail` (PR, description, files, forge-qa comments), `VerifyWebhook` (an `Event` with headSha, branch, ticketKey, command) and `Poll`. `GetPR` and `WebhookVerify` stay the port methods.
- One package serves both kinds; `Register(registry, secrets)` registers `bitbucket` and `bitbucket_dc`. The webhook secret is a second secret ref (`webhookSecretRef` in the config) that the adapter resolves when a delivery arrives; the factory gets the resolver from `Register`.
- Optional config keys (`jiraKey`, `webhookSecretRef`, `username`, `reviewers`, `consoleUrl`, `localCloneDir`) are read by the adapter. `bitbucket/schema.json` documents them; `bitbucket_dc/schema.json` is outside the lock and has no `additionalProperties: false`, so they validate.
- SetStatus accepts the port states (pending, success, failure, error), the verdicts (pass, fail, risk) and the native names. DC build status has no STOPPED, so RISK maps to FAILED with the description kept.
- Cloud blame: Cloud 2.0 has no blame endpoint, so blame is computed from `filehistory` plus the file at each revision (line diff, newest first).
- Pipelines include lives at `deploy/ci/bitbucket/bitbucket-pipelines-include.yml` (the lock unit is the directory `deploy/ci/bitbucket`; the ticket text names the sibling path).
- Cassettes are recorded with the C-001 harness against in-test fake servers (`QA_VCR_RECORD=1`) because no Bitbucket tenant is reachable; replay is the default.

## Blockers
- `INSTALL.md` (`install/`) is outside the lock units; the include is documented in the technical and user pages instead.

## Re-plans

## Verification

## Review
