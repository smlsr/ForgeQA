---
title: Bitbucket Cloud and Data Center SCM connector
ticket: C-003
audience: technical
related: [C-001, I-006, P-018]
updated: 2026-10-07
---
# Bitbucket Cloud and Data Center SCM connector

`pkg/lib/connectors/bitbucket` is the source-control connector for Bitbucket. It registers two kinds in the [connector framework](connector-framework.md): `bitbucket` (Cloud, REST 2.0) and `bitbucket_dc` (Data Center, REST 1.0). Both implement `ports.Scm`, so the pipeline reads files, opens pull requests, upserts the verdict comment and publishes the `forge-qa` build status the same way on either host. Pull request events start Phase C through signed webhooks, or through polling for projects that cannot receive webhooks.

## How it works

```mermaid
sequenceDiagram
  participant BB as Bitbucket
  participant H as qa-api webhook route
  participant A as Adapter (Cloud or DC)
  participant S as SecretResolver
  participant W as qa-worker
  BB->>H: POST delivery, X-Hub-Signature, X-Event-Key
  H->>A: VerifyWebhook(request)
  A->>S: Resolve(webhookSecretRef)
  A->>A: HMAC-SHA256 of the raw body
  alt signature differs
    A-->>H: ErrBadSignature (body not parsed)
  else valid
    A->>A: parse event, extract ticket key
    A-->>H: Event{kind, prId, headSha, branch, ticketKey}
    H->>W: start Phase C for the pull request
  end
  W->>A: GetPRDetail, Diff, GetFile
  W->>A: SetStatus(sha, forge-qa, verdict, run url)
  W->>A: UpsertPRComment(pr, marker, body)
```

### Adapters

| Port method | Cloud (`/2.0/repositories/{workspace}/{repo}`) | Data Center (`/rest/api/1.0/projects/{key}/repos/{repo}`) |
|---|---|---|
| `ListFiles` | `GET src/{ref}/{path}/` | `GET browse/{path}?at={ref}` (`children`) |
| `GetFile` | `GET src/{ref}/{path}` | `GET raw/{path}?at={ref}` |
| `Blame` | `GET filehistory/{ref}/{path}`, then the file at each revision, line-diffed newest first | `GET browse/{path}?blame=true&noContent=true` |
| `Diff(base, head)` | `GET diff/{head}..{base}` and `diffstat/{head}..{base}` | `GET compare/diff` (`text/plain`) and `compare/changes` |
| `ListPRs` | `GET pullrequests?state=OPEN` | `GET pull-requests?state=OPEN` |
| `GetPR` | `GET pullrequests/{id}` | `GET pull-requests/{id}` |
| `UpsertPRComment` | list `comments`, `PUT comments/{id}` or `POST comments` | list `activities`, `PUT comments/{id}` with its `version`, or `POST comments` |
| `SetStatus` | `POST commit/{sha}/statuses/build` | `POST /rest/build-status/1.0/commits/{sha}` |
| `CreateBranch` | `GET refs/branches/{name}`, resolve `fromRef`, `POST refs/branches` | `GET branches?filterText`, `POST branches` |
| `OpenPR` | list open pull requests for the pair, else `POST pullrequests` | list outgoing pull requests of the head, else `POST pull-requests` |
| `Search` | `GET /2.0/workspaces/{workspace}/search/code`, restricted with `repo:{slug}` | `rg` in `localCloneDir` (Data Center has no code search API) |
| `Probe` | `GET` the repository | `GET` the repository |

Every request goes through the shared `connectors.HTTPClient` (timeout, 429/5xx retry, per-host rate limit, one `connector.http` span, redacted logs). A 404 is `ports.ErrNotFound`, 401 and 403 are `bitbucket.ErrUnauthorized`, 409 is `ports.ErrConflict`; the error text carries the first 200 characters of the redacted response. A pagination link that leaves the connector host is refused, so the token is never sent elsewhere.

### Credentials

`secret_ref` holds the credential, resolved once per call by the registry.

- Cloud with `username` set: an app password, sent as HTTP Basic.
- Cloud without `username`: a repository or workspace access token, or an OAuth access token, sent as Bearer.
- Data Center: a personal access token, sent as Bearer.

### Comments and statuses

A forge-qa comment starts with the line `<!-- <marker> -->`, which Bitbucket does not render. `UpsertPRComment` lists the pull request comments, finds the one whose first line is that marker and updates it in place (`PUT`); otherwise it creates one. Data Center sends the comment `version` it just read, so a concurrent edit returns 409 instead of being overwritten. `GetPRDetail` returns the comments that start with a marker line.

`SetStatus` accepts the port states (`pending`, `success`, `failure`, `error`), the verdict names (`pass`, `fail`, `risk`) and the native names. The key and name are `forge-qa` unless the caller passes another name. One call is one request; posting the same key again replaces the earlier status.

| Verdict | Port state | Cloud | Data Center |
|---|---|---|---|
| pass | `success` | `SUCCESSFUL` | `SUCCESSFUL` |
| fail | `failure` | `FAILED` | `FAILED` |
| risk | `error` | `STOPPED` | `FAILED` (Data Center has no stopped state; the description says RISK) |
| running | `pending` | `INPROGRESS` | `INPROGRESS` |

### Beyond the port

The frozen `ports.Scm` returns `common.PullRequest` and `common.ScmEvent`, which carry no files, comments or ticket key. Both adapters implement `bitbucket.Adapter`, which adds:

| Method | Purpose |
|---|---|
| `GetPRDetail(ctx, id)` | Pull request, description, changed files and forge-qa comments. |
| `VerifyWebhook(ctx, req)` | Signature check, then `Event{Kind, Repo, PRID, HeadSHA, Branch, Base, Title, TicketKey, Actor, Command, Merged}`. `WebhookVerify` is the same call in the port's `common.ScmEvent` shape. |
| `Poll(ctx, since)` | `PollResult{Events, Watermark}` for pull requests changed since `since`. |
| `ExtractTicketKey(jiraKey, texts...)` | The project's Jira key from the branch, title and description, in that order. |

### Webhooks

The adapter resolves `webhookSecretRef` for each delivery, computes the HMAC-SHA256 of the raw body and compares it in constant time with `X-Hub-Signature: sha256=<hex>`. A missing, malformed or wrong signature returns `ErrBadSignature` before the body is parsed. A connector without `webhookSecretRef` accepts nothing (`ErrWebhookNotConfigured`).

| Event | Cloud `X-Event-Key` | Data Center `X-Event-Key` | `Event.Kind` |
|---|---|---|---|
| Pull request opened | `pullrequest:created` | `pr:opened` | `pr_opened` |
| Source branch updated or edited | `pullrequest:updated` | `pr:from_ref_updated`, `pr:modified` | `pr_updated` |
| Merged, declined, deleted | `pullrequest:fulfilled`, `pullrequest:rejected` | `pr:merged`, `pr:declined`, `pr:deleted` | `pr_closed` (`Merged` set when merged) |
| Comment | `pullrequest:comment_created` | `pr:comment:added` | `comment`, only when the text starts with `/forge-qa`; `Command` is the rest |
| Push | `repo:push` | `repo:refs_changed` | `push`, first branch update |

Any other event, a comment that is not a `/forge-qa` command (including forge-qa's own marker comment) and a push without a branch update return `ErrEventIgnored`; answer those deliveries with 204.

The ticket key uses the config key `jiraKey` only: `HOS-7` is found in `feature/HOS-7-login`, `[HOS-7] title` or the description, matched case-insensitively and returned upper-case; `XHOS-7`, `HOS7` and `HOS-7a` are not keys. Without `jiraKey` the key is empty.

### Polling

`Poll(ctx, since)` lists open pull requests whose update time is after `since` (Cloud sorts by `-updated_on` and stops at the first old one; Data Center reads every open pull request) and reads the tip commit of each source branch for `HeadSHA`, falling back to the pull request's own sha when the branch lookup is 404. A pull request created after `since` is `pr_opened`, others `pr_updated`. `Watermark` is the newest update time seen on the server (never the local clock); store it and pass it to the next poll. A repeat poll with that watermark returns nothing.

## Interfaces

`bitbucket.Register(registry, secrets, opts...)` registers both kinds (call it from `cmd/qa-worker/wire.go` and `cmd/qa-poller/wire.go` once those wire the connector registry). `NewCloud(spec, secrets, opts...)` and `NewDC(spec, secrets, opts...)` build one adapter. `WithRunner` replaces the process runner of the local search for tests.

## Data

No tables and no migration. Rows live in `qa_connectors` (see the framework page).

## Config keys

`qa_connectors.config` of kind `bitbucket` (validated by `pkg/lib/connectors/bitbucket/schema.json`):

| Key | Required | Meaning |
|---|---|---|
| `workspace`, `repo` | yes | Workspace and repository slugs. |
| `baseUrl` | no | API root including `/2.0`; default `https://api.bitbucket.org/2.0`. |
| `username` | no | Set for an app password. |
| `jiraKey` | no | Jira project key for ticket-key extraction. |
| `webhookSecretRef` | no | Secret reference of the webhook secret. |
| `reviewers` | no | Reviewer uuids added to pull requests forge-qa opens. |

Kind `bitbucket_dc` requires `baseUrl` (site root, for example `https://git.example.org`), `projectKey` and `repo`, and accepts `jiraKey`, `webhookSecretRef`, `reviewers` (user names) and `localCloneDir` (a clone of the default branch for `Search`). Its schema file belongs to C-001 and does not forbid extra keys, so these optional keys validate; this ticket does not edit it.

No platform config keys are added.

## Pipelines include

`deploy/ci/bitbucket/bitbucket-pipelines-include.yml` defines a `FORGE-QA` step and wires it to `pull-requests`. It checks that the secured repository variable `FORGE_QA_API_KEY` is set and that `forge-qa` is on the PATH, then runs `forge-qa ci --pr $BITBUCKET_PR_ID`. The CLI mode itself is I-006; the repository variable `FORGE_QA_URL` points it at the API. `deploy/ci/bitbucket/test-include.sh` checks the file (command, key variable, pull-request wiring, no credential) and runs inside `go test`.

## Failure modes

| Symptom | Cause | What happens |
|---|---|---|
| Delivery rejected with `ErrBadSignature` | Wrong or missing secret, edited body | Nothing is parsed; the receiving route should answer 401. |
| `ErrWebhookNotConfigured` | No `webhookSecretRef` | Every delivery is refused; use polling or set the ref. |
| `ErrUnauthorized` or a failed probe | Expired token, missing scope | Probe reports `authentication failed or repository not readable`. |
| `ErrSearchUnavailable` | Data Center without `localCloneDir`, or no `rg` | Search returns the error; no other stage depends on it. |
| Cloud blame is slow on a long history | One file request per revision | History is read up to 50 commits; older lines are attributed to the oldest revision read. |
| Comment update returns 409 on Data Center | Someone edited the comment between read and write | The error is returned; the next upsert reads the new version. |

## Observability

Logs: `connector_http`, `connector_http_retry`, `connector_http_failed` (framework). No credential, token or body is logged. Traces: one `connector.http` span per call. No new metric.

## Tests and cassettes

The tests replay cassettes in `pkg/lib/connectors/bitbucket/testdata/` through the framework's `testutil` harness and never touch the network. The cassettes were recorded from the in-package fake servers (`fake_cloud_test.go`, `fake_dc_test.go`) because the build has no Bitbucket tenant. To re-record, run `QA_VCR_RECORD=1 go test ./pkg/lib/connectors/bitbucket/`; to record against a sandbox account, point `WithRealTransport` at it and review the files before committing. `portstest.ScmSuite` runs against both adapters.

## How to run

```bash
go test -race -cover ./pkg/lib/connectors/bitbucket/...
deploy/ci/bitbucket/test-include.sh
```

User guide: "Connect Bitbucket" in the user documentation (`docs/user/integrations/bitbucket-cloud-dc-scm-connector.md`).
