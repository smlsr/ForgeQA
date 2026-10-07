---
ticket: C-005
prompt: IMPLEMENT C-005
branch: warp/C-005-FQA-259
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T02:10
---
# C-005 — GitLab SCM connector: MR notes, commit statuses, webhooks, browse, CI template

## Goal
`pkg/lib/connectors/gitlab` implements `ports.Scm` for gitlab.com and self-managed (REST v4, PAT or project/group access token via secret ref), registers under the `gitlab` kind, and ships an include-able `forge-qa` CI job template.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestGitlab_AC1_GetPRReturnsMRAndUpsertUpdatesMarkerNote` | `go test ./pkg/lib/connectors/gitlab/... -run AC1` | todo |
| AC-2 | `TestGitlab_AC2_SetStatusMapsVerdictToCommitStatus` | `go test ./pkg/lib/connectors/gitlab/... -run AC2` | todo |
| AC-3 | `TestGitlab_AC3_WebhookVerifyRejectsBadTokenAndDecodesMRUpdate` | `go test ./pkg/lib/connectors/gitlab/... -run AC3` | todo |
| AC-4 | `TestGitlab_AC4_SelfManagedPathPrefixURLsGolden` | `go test ./pkg/lib/connectors/gitlab/... -run AC4` | todo |
| AC-5 | whole package: every method, verification, key extraction, template lint, `ScmSuite` | `go test ./pkg/lib/connectors/gitlab/...` | todo |

## Files (all inside lock units)
- `pkg/lib/connectors/gitlab/` — adapter, API client, webhook, ticket key, polling, local search, factory, tests, cassettes, golden
- `pkg/lib/connectors/gitlab/schema.json` — optional `advancedSearch`, `localClonePath`
- `deploy/ci/gitlab/gitlab-ci-template.yml` — include-able `forge-qa` job
- `docs/technical/connectors/gitlab-scm-connector.md`, `docs/user/integrations/gitlab-scm-connector.md`
- `tasks/C-005/`

## Steps
- [x] 1. Plan committed
- [ ] 2. Client (URL builder, auth, errors, pagination) + browse (ListFiles, GetFile, Blame, Diff, Search) — proves AC-4
- [ ] 3. MRs: ListPRs, GetPR, GetMR (changes + notes), UpsertPRComment, CreateBranch, OpenPR — proves AC-1
- [ ] 4. SetStatus, Probe — proves AC-2
- [ ] 5. Webhook verify + decode, ticket key extraction, polling fallback — proves AC-3
- [ ] 6. Factory + registry registration, `ScmSuite` conformance against a fixture GitLab server
- [ ] 7. CI template + lint test — proves AC-5
- [ ] Docs: technical page, user page
- [ ] Verify: every AC command, `make check`, self-review, RESULT.json, PR

## Decisions
- **Webhook payload shape.** `ports.Scm.WebhookVerify` returns `common.ScmEvent` (no ticket key). `Adapter.VerifyWebhook` returns `gitlab.Event` = `ScmEvent` + `TicketKey`, `Action`, `Command`; `WebhookVerify` returns its `ScmEvent`. Mapping of the ticket's `Event{prId, headSha, branch}`: `PRID`, `SHA`, `Ref`. (spec silent → simplest; `pkg/common` is outside the lock.)
- **`merge` action** maps to kind `pr_updated` with `Action: "merge"` (frozen kinds are pr_opened, pr_updated, push, comment). Other MR actions, tag pushes, branch deletes and notes without a `/forge-qa` command return `ErrIgnoredEvent` after the token check.
- **Webhook secret** is not the API token. `WithWebhookSecretRef(resolver, ref)` resolves `QA_WEBHOOK_SECRET_REF_GITLAB` at verify time; no secret configured fails closed with `ErrBadSignature`.
- **GetPR vs changes and notes.** `common.PullRequest` cannot carry changes or notes. `GetPR` returns the port shape; `GetMergeRequest` returns iid, branches, head sha, changed files and notes (AC-1 asserts both).
- **State names.** `SetStatus` accepts the port states (`pending|success|failure|error`), GitLab names (`running|failed|canceled`) and the verdict names (`pass|fail|risk`): success / failed / canceled (RISK). GitLab refuses a repeated transition with 400; a repeat of the same state is treated as done, a different one is `ErrConflict`.
- **Search.** `advancedSearch: true` uses project blob search; otherwise `localClonePath` is searched with a literal, case-sensitive walk (no `rg` dependency); with neither, the blob search API is used (basic search).
- **Polling fallback.** `PollEvents(ctx, since)` lists open MRs updated after `since` and returns `Event`s (pr_opened when created after `since`, else pr_updated).
- **Ticket-key pattern** `[A-Z][A-Z0-9]+-[0-9]+` on word boundaries, searched in branch, then title, then description.
- **CI template path.** Ticket `what` names `deploy/ci/gitlab-ci-template.yml`, but `deploy/ci` is I-006's lock and mine is `deploy/ci/gitlab`; the template is `deploy/ci/gitlab/gitlab-ci-template.yml` (ticket vs lock: lock wins). I-006 can re-export it.
- **Cassettes.** No live GitLab test project is reachable from the runner. Cassettes are recorded through the harness (`QA_VCR_RECORD=1`) against an in-process fixture server that serves GitLab v4 response shapes for MR !5; re-record against a real project with the same variable.
- **No Warp claim.** `.warp/beam.json` is absent on this runner; Jira key resolved by label `temp:C-005` → FQA-259 and moved to In Progress by hand.

## Blockers
- `cmd/qa-api|qa-worker/wire.go` registration of `gitlab.Register` is left to the wiring tickets; `Register(registry, opts...)` is the one-line hook.

## Re-plans

## Verification

## Review
