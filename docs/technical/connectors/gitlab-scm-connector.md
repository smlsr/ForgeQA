---
title: GitLab SCM connector
ticket: C-005
audience: technical
related: [C-001, C-003, C-004, I-006]
updated: 2026-10-07
---
# GitLab SCM connector

`pkg/lib/connectors/gitlab` is the `ports.Scm` implementation for gitlab.com and self-managed GitLab (REST API v4). It browses the repository, upserts one note per marker on a merge request, publishes the `forge-qa` commit status, opens merge requests, and turns webhook deliveries into events. `deploy/ci/gitlab/gitlab-ci-template.yml` is the include-able CI job that runs the QA step from a pipeline. The adapter plugs into the [connector framework](connector-framework.md) with one `gitlab.Register(registry, opts...)` call in a composition root.

## How it works

One `Adapter` serves one project. The registry builds it per call from a `qa_connectors` row of kind `gitlab`: the row config is checked against `pkg/lib/connectors/gitlab/schema.json`, the secret reference is resolved for this call only, and the token goes in as `Authorization: Bearer <token>` (a personal, project or group access token). Every request runs through `connectors.HTTPClient`, which adds the timeout, retries on 429 and 5xx, the per-host limit and the egress span.

```mermaid
sequenceDiagram
  participant G as GitLab
  participant API as qa-api (webhook intake)
  participant A as gitlab.Adapter
  participant P as pipeline
  G->>API: POST merge_request hook + X-Gitlab-Token
  API->>A: VerifyWebhook(request)
  A->>A: constant-time token check, then decode
  A-->>API: Event{pr_updated, prId, sha, branch, ticketKey}
  API->>P: start run for the ticket
  P->>A: GetPR / Diff / ListFiles
  P->>A: SetStatus(sha, forge-qa, pending)
  P->>A: UpsertPRComment(pr, marker, verdict)
  P->>A: SetStatus(sha, forge-qa, success|failed|canceled)
```

### URLs

The API root is `<baseUrl>/api/v4`. `baseUrl` defaults to `https://gitlab.com`; a self-managed instance served under a path prefix works (`https://git.corp.example/gitlab`), a trailing slash or an `/api/v4` suffix is tolerated, and a URL with credentials, a query or a fragment is refused. The project is addressed by its URL-encoded path (`group%2Fapp`, nested groups included); a numeric project id also works. Repository file paths are one encoded segment (`cmd%2Fapp%2Fmain.go`). `testdata/urls.golden` pins every URL shape.

### Method map

| Port method | GitLab call | Notes |
|---|---|---|
| `ListFiles(ref, path)` | `GET /repository/tree` | One level, paged. Empty ref is the default branch. |
| `GetFile(ref, path)` | `GET /repository/files/:path/raw` | Missing file is `ErrNotFound`. |
| `Blame(ref, path)` | `GET /repository/files/:path/blame` | Author name and commit per line; no email. |
| `Diff(base, head)` | `GET /repository/compare?straight=true` | Direct two-point diff. The patch gets `diff --git`, rename and mode headers rebuilt. |
| `ListPRs()` | `GET /merge_requests?state=opened` | Oldest first, all pages. |
| `GetPR(id)` | `GET /merge_requests/:iid` | `id` is the iid; `!5` works. Head is the source branch; `HeadSHA` is `diff_refs.head_sha`. |
| `GetMergeRequest(id)` | MR, `/changes` and `/notes` | Adds changed files and every note (GitLab-only; `common.PullRequest` has no room for them). |
| `UpsertPRComment(pr, marker, body)` | `GET/POST/PUT /notes` | See below. |
| `SetStatus(sha, name, state, url, desc)` | `POST /statuses/:sha` | See below. |
| `CreateBranch(name, from)` | `POST /repository/branches` | An existing branch is success; an unknown ref is `ErrNotFound`. |
| `OpenPR(head, base, title, body)` | `GET` then `POST /merge_requests` | Returns the open MR for the pair; a 409 race re-reads it. |
| `Search(query)` | blob search, or a local walk | See below. |
| `WebhookVerify(r)` | none | See below. |
| `Probe()` | `GET /projects/:id` | OK shows the path and default branch; 401/403 and 404 are failed probes with a reason. |

### Merge request notes

A marker becomes a hidden first line, `<!-- forge-qa:verdict -->`. `UpsertPRComment` lists the notes, takes the oldest non-system note holding the tag, and edits it in place; a note that already says the same is not written. With no match it creates one. A marker containing `-->` or a line break is `ErrInvalid`.

### Commit statuses

`name` defaults to `forge-qa`; `target_url` is the console link; the description is cut to 255 characters. State mapping:

| Verdict | Port state | GitLab state |
|---|---|---|
| pass | `success` | `success` |
| fail | `failure` | `failed` |
| risk | `error` | `canceled` |
| (running) | `pending` | `pending` |

GitLab's own names (`running`, `failed`, `canceled`) and the verdict names (`pass`, `fail`, `risk`) are accepted too. GitLab updates a status that is still `pending` or `running` and starts a new one after a final state, so a re-run on the same commit works. It refuses a repeated `pending` with a 400; the adapter treats a repeat of the state already set as done and a different forbidden move as `ErrConflict`.

### Webhooks

`VerifyWebhook` hashes the `X-Gitlab-Token` header and the configured secret with SHA-256 and compares them in constant time before it reads the body. No secret configured, or an empty token, is `ErrBadSignature` (fail closed). The secret is read through `WithWebhookSecretRef(resolver, ref)` on every delivery (`QA_WEBHOOK_SECRET_REF_GITLAB`), so a rotated secret applies at once.

| Delivery | Event kind | Fields |
|---|---|---|
| merge request `open`, `reopen` | `pr_opened` | `PRID` iid, `Ref` source branch, `SHA` last commit, `TicketKey` |
| merge request `update`, `merge` | `pr_updated` | same; `Action` tells `update` from `merge` |
| push to a branch | `push` | `Ref` branch, `SHA` checkout sha |
| note on a merge request starting with `/forge-qa` | `comment` | `Command` is the rest of the first line |

Everything else (other MR actions, tag pushes, branch deletions, plain comments, notes on issues, system notes) returns `ErrIgnoredEvent` after the token check; the receiver answers 200 and does nothing. `WebhookVerify` returns the port's `common.ScmEvent`; `VerifyWebhook` returns `gitlab.Event`, which adds `TicketKey`, `Action` and `Command`. `common.ScmEvent` has no branch or head-sha field, so `Ref` is the branch and `SHA` the head commit.

### Ticket key

`ExtractTicketKey` looks for `[A-Z][A-Z0-9_]+-[0-9]+` not glued to other letters or digits, in the branch name, then the MR title, then its description (for a push: the branch, then the commit messages). The first hit wins.

### Polling fallback

For instances that cannot reach FORGE-QA with webhooks, `PollEvents(ctx, since)` lists the open merge requests updated at or after `since` and returns one event each (`pr_opened` when created after `since`, else `pr_updated`) plus the cursor for the next call. The caller stores the cursor.

### Search

With `advancedSearch: true`, `Search` calls the project blob search (the indexed search on instances that have it). Otherwise, with `localClonePath` set, it walks that clone for the literal text (case-sensitive; skips `.git`, symlinks, binary files and files over 1 MiB; at most 200 hits). With neither, it uses GitLab's basic blob search.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Port | `ports.Scm` | Passes `portstest.ScmSuite`. |
| Go | `gitlab.Register(reg, opts...)`, `gitlab.Factory(opts...)`, `gitlab.New(cfg, secret, httpClient, opts...)` | `New` is for tests and tools. |
| Go | `Adapter.GetMergeRequest`, `VerifyWebhook`, `PollEvents`, `gitlab.ExtractTicketKey` | GitLab-specific reads. |
| CI | `deploy/ci/gitlab/gitlab-ci-template.yml` | Job `forge-qa`. |

## Data

No tables. The connector row keeps the config below and a `secret_ref`; no secret value is stored or logged.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `baseUrl` (connector config) | `https://gitlab.com` | connector row | no |
| `projectPath` (connector config) | required | connector row | no |
| `advancedSearch` (connector config) | `false` | connector row | no |
| `localClonePath` (connector config) | none | connector row | no |
| connector `secret_ref` | required | connector row | yes (access token) |
| `QA_WEBHOOK_SECRET_REF_GITLAB` | `store:webhook-gitlab` | qa-api | yes |

### CI template

The job `forge-qa` (stage `test`, merge request pipelines only, no checkout) stops with a clear message when `FORGE_QA_URL`, `FORGE_QA_PROJECT` or `FORGE_QA_API_KEY` is unset, then runs `forge-qa ci --artifacts --risk-exit "${FORGE_QA_RISK_EXIT:-3}"` and keeps `forge-qa-verdict.json`. The key reaches the CLI through the environment only. `FORGE_QA_IMAGE` overrides the CLI image. The `forge-qa ci` command itself is built by I-006. The lint in `template_test.go` checks the YAML, the job keywords, the rules, the artifacts and that no secret is set in the template; it does not call GitLab's CI lint API.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Token rejected (401, 403) | Call returns `ErrAuth`; a probe is not OK | Probe detail `authentication failed (http 401)` |
| Project missing or hidden (404) | `ErrNotFound` | Probe detail `project not found, or the token cannot see it` |
| 429 or 5xx | Retried with `Retry-After` by the HTTP client, then a plain error | `connector_http_retry` warnings |
| Webhook token wrong or missing | `ErrBadSignature`; nothing is decoded | Receiver answers 401 |
| Webhook secret cannot be resolved | Resolver error, not `ErrBadSignature` | Receiver answers 5xx and logs it |
| Authentic but irrelevant delivery | `ErrIgnoredEvent` | Receiver answers 200 |
| Status move GitLab forbids | `ErrConflict` | Error names the current state |
| Answer over 32 MiB or webhook over 10 MiB | Error | `ErrInvalid` for a webhook |

## Observability

Requests are traced and logged by `connectors.HTTPClient` (one `connector.http` span per call; method, host, path and status at debug; never a header or a query). Errors carry GitLab's message, cut to 200 characters, and never the token.

## Run and test locally

```bash
go test ./pkg/lib/connectors/gitlab/...
```

The tests use an in-process fixture GitLab and go-vcr cassettes in `testdata/cassettes/` (`mr5`, `statuses`, `browse`). There is no GitLab test project reachable from the build runner, so the cassettes are recorded from the fixture, which serves the documented v4 answer shapes. To record against a real project, point the test's base URL at it and run `QA_VCR_RECORD=1 go test ./pkg/lib/connectors/gitlab/ -run 'AC1|AC2|AC5_Browse'`; the harness scrubs the token. `go test ./pkg/lib/connectors/gitlab/ -run AC4 -update` rewrites `testdata/urls.golden`.
