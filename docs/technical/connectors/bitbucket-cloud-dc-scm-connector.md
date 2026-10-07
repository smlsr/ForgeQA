---
title: Bitbucket Cloud and Data Center SCM connector
ticket: C-003
audience: technical
related: [C-001, P-018, P-010]
updated: 2026-10-07
---
# Bitbucket Cloud and Data Center SCM connector

`pkg/lib/connectors/bitbucket` connects a project to a Bitbucket repository. It registers two connector kinds, `bitbucket` (Cloud, REST 2.0, workspace and repo slug) and `bitbucket_dc` (Data Center, REST 1.0, project key and repo slug), and both implement `ports.Scm` from the [connector framework](connector-framework.md). Pull request events start Phase C, the verdict goes back as a build status and as one pull request comment that is updated in place, and the repository browser reads trees, files and blame through the same adapter.

## How it works

```mermaid
sequenceDiagram
  participant BB as Bitbucket
  participant P as qa-poller (webhook route)
  participant A as bitbucket.Adapter
  participant R as Registry
  participant W as qa-worker (Phase C)
  BB->>P: POST /hooks/scm  X-Hub-Signature, X-Event-Key
  P->>R: ForProject -> Scm
  P->>A: VerifyWebhook(request)
  A->>A: resolve webhookSecretRef, HMAC-SHA256 over the raw body
  alt signature wrong or missing
    A-->>P: ErrBadSignature (body never parsed)
  else signed
    A-->>P: Event{kind, prId, headSha, branch, ticketKey}
    P->>W: qa-bus event for the ticket
  end
  W->>A: GetPRDetail, Diff, GetFile ...
  W->>A: SetStatus(sha, forge-qa, state, console url)
  W->>A: UpsertPRComment(prId, marker, verdict)
  A->>BB: POST status, then PUT comment (POST on first run)
```

The registry builds one `Adapter` per call from the connector row. Whichever process builds the `connectors.Registry` calls `bitbucket.Register(reg, secretResolver)` once; no process builds a registry yet, so that line is added with the first one. The credential in `secret_ref` is resolved once by the registry; the webhook secret in `webhookSecretRef` is resolved by the adapter at each `VerifyWebhook`. Nothing is cached between calls, so a rotated secret takes effect at once.

### Read side

| Port call | Cloud (`/2.0/repositories/{workspace}/{repo}`) | Data Center (`/rest/api/1.0/projects/{key}/repos/{repo}`) |
|---|---|---|
| `ListFiles(ref, path)` | `GET /src/{ref}/{path}/` (follows `next`) | `GET /browse/{path}?at={ref}` (children, `start`/`limit` paging) |
| `GetFile` | `GET /src/{ref}/{path}` | `GET /raw/{path}?at={ref}` |
| `Blame` | derived: `GET /filehistory/{ref}/{path}`, then the file at each commit (see below) | `GET /browse/{path}?at={ref}&blame=true&noContent=true` |
| `Diff(base, head)` | `GET /diffstat/{head}..{base}` and `GET /diff/{head}..{base}` | `GET /compare/changes?from&to` and `GET /compare/diff?from&to` (text/plain) |
| `ListPRs` / `GetPR` | `GET /pullrequests?state=OPEN`, `GET /pullrequests/{id}` | `GET /pull-requests?state=OPEN`, `GET /pull-requests/{id}` |
| `Search` | `GET /workspaces/{workspace}/search/code` with `repo:{repo}` | no API: ripgrep over the local clone in `cloneDir` |

Cloud and Data Center return the same shapes: a directory entry has the full path from the repository root, `Blame` returns one `BlameLine{line, author, commit}` per line, and the conformance suite of `pkg/lib/ports/portstest` passes for both.

A missing file, directory or pull request is `ports.ErrNotFound`. A pull request id that is not a positive integer is `ErrNotFound` without a request.

**Cloud blame.** Cloud has no blame endpoint. The adapter reads the commits that touched the file (at most 50), fetches the file at each, and follows every line of the newest version backwards: a line with no counterpart (longest common subsequence) in the next older version was introduced by the newer one. Lines that survive to the oldest commit read belong to it. A file with more than 16 million line-pair cells between two versions counts its changed middle as new.

**Cloud diff direction.** Cloud reads `a..b` as source..destination and shows what the source adds, so `Diff(base, head)` asks for `head..base`. This direction is an assumption taken from the Cloud documentation; re-record `bitbucket_*` cassettes with `QA_VCR_RECORD=1` against a live workspace to confirm it.

### Write side

- **`SetStatus(sha, key, state, url, desc)`** sends one request. The port state maps to the host state:

  | Port state | Cloud | Data Center |
  |---|---|---|
  | `pending` | `INPROGRESS` | `INPROGRESS` |
  | `success` | `SUCCESSFUL` | `SUCCESSFUL` |
  | `failure` | `FAILED` | `FAILED` |
  | `error` (a RISK verdict, reason in `desc`) | `STOPPED` | `FAILED`, description prefixed `risk: ` |

  The native names and `pass`, `fail`, `risk` are accepted too. `key` is the status key (empty means `forge-qa`); `url` must be the console URL of the run; the description is redacted and cut to 255 bytes. Data Center has no STOPPED state, so a RISK blocks the merge there like a failure.
- **`UpsertPRComment(prId, marker, body)`** reads the pull request comments, looks for the hidden tag `<!-- forge-qa-marker: <marker> -->` and, when found, edits that comment (Cloud `PUT`, Data Center `PUT` with the comment `version`). Otherwise it adds one (`POST`). A body that did not change sends no write. The id returned is the host's comment id.
- **`CreateBranch(name, fromRef)`** leaves an existing branch alone; a start ref that is not a full sha is resolved to one on Cloud.
- **`OpenPR(head, base, title, body)`** returns the open pull request for the same pair, or opens one with the `reviewers` of the config.

### Webhooks

`VerifyWebhook` reads the body (10 MiB at most), resolves `webhookSecretRef`, and compares `X-Hub-Signature` (`sha256=` plus the hex HMAC-SHA256 of the raw body; `X-Hub-Signature-256` is accepted when the first is absent) in constant time. A bad or missing signature returns `ErrBadSignature` before any parsing; a connector without a webhook secret returns `ErrNoWebhookSecret`. Only then is the payload decoded.

| Host event (`X-Event-Key`) | `Event.Kind` |
|---|---|
| Cloud `pullrequest:created` / DC `pr:opened` | `pr_opened` |
| Cloud `pullrequest:updated` / DC `pr:from_ref_updated`, `pr:modified` | `pr_updated` |
| Cloud `pullrequest:fulfilled` / DC `pr:merged` | `pr_merged` |
| Cloud `pullrequest:rejected` / DC `pr:declined` | `pr_declined` |
| Cloud `repo:push` / DC `repo:refs_changed` (branch updates only) | `push` |
| Cloud `pullrequest:comment_created` / DC `pr:comment:added`, only when the comment starts with `/forge-qa` | `comment` (`Command` holds the text after it) |

Every other event, a comment that is not a command and a branch deletion return `ErrIgnoredEvent`; the route answers 204 (it is not an error). `ports.Scm.WebhookVerify` wraps `VerifyWebhook` and returns `common.ScmEvent` (`Ref` is the branch, `SHA` the head commit); the richer `Event` carries `prId`, `headSha`, `branch`, `base`, `ticketKey`, `actor`, `command` and `commentId`.

**Ticket key.** `ExtractTicketKey(jiraKey, branch, title, description)` returns the first `<jiraKey>-<n>` at a word edge, upper-cased, from the branch first, then the title, then the description. `jiraKey` comes from the connector config; keys of other projects and `XHOS-7` give nothing.

### Polling

For projects without webhooks `Poll(ctx, since)` lists the open pull requests and returns `pr_opened` for one created after `since`, `pr_updated` for one updated after it, and, for an unchanged one, a `push` event when a commit on its branch is newer than `since`. The new watermark is the newest timestamp seen, so passing it to the next call returns each change once. A zero `since` reports every open pull request.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Port | `ports.Scm` | All methods, Cloud and Data Center. |
| Go | `bitbucket.Register(reg, secrets)` | Adds the kinds `bitbucket` and `bitbucket_dc`. |
| Go | `Adapter.GetPRDetail(id)` | Pull request plus changed files and the forge-qa comments (those with a marker) plus ticket key. |
| Go | `Adapter.VerifyWebhook(ctx, req)` | Signature check and `Event`. |
| Go | `Adapter.Poll(ctx, since)` | Webhook-free path, `PollResult{Events, Watermark}`. |
| Go | `bitbucket.ExtractTicketKey`, `bitbucket.Sign` | Pure helpers (`Sign` is the sender side, used by tests). |
| Errors | `ErrBadSignature`, `ErrNoWebhookSecret`, `ErrIgnoredEvent`, `ErrUnauthorized`, `*HTTPError` | `HTTPError` unwraps to `ports.ErrNotFound` (404), `ErrUnauthorized` (401, 403), `ports.ErrConflict` (409) and `ports.ErrInvalid` (400, 422). |
| CI | `deploy/ci/bitbucket-pipelines-include.yml` | Pipelines step that runs `forge-qa ci --pr $BITBUCKET_PR_ID`. |

## Data

No table and no migration. The connector row (`qa_connectors`) holds the config below; the pull request comment carries the marker as an HTML comment, so it is invisible in the Bitbucket UI.

## Configuration

Per connector row (`config` JSON, validated against `pkg/lib/connectors/bitbucket/schema.json` for Cloud; the Data Center schema belongs to the framework ticket and does not forbid the optional keys).

| Key | Default | Scope | Secret |
|---|---|---|---|
| `baseUrl` | `https://api.bitbucket.org/2.0` (Cloud); required for Data Center (include any context path) | both | |
| `workspace`, `repo` | required | Cloud | |
| `projectKey`, `repo` | required | Data Center | |
| `username` | empty: the secret is an access token (bearer). Set: the secret is an app password (basic) | Cloud | |
| `jiraKey` | empty: no ticket key extraction | both | |
| `webhookSecretRef` | empty: webhooks are refused | both | yes (a secret reference) |
| `reviewers` | none | both | |
| `cloneDir` | none | Data Center | |
| `secret_ref` (column) | required: access token (Cloud), app password (Cloud with `username`) or personal access token (Data Center) | both | yes |

No process environment key is added.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| 401 or 403 from the host | `ErrUnauthorized`; the probe fails | Connector probe `repository not readable (status 401)`; no credential in the text |
| 404 | `ports.ErrNotFound` (file, pull request, branch, start ref) | Stage error naming the path |
| 429 or 5xx | Retried with backoff and `Retry-After` by the shared HTTP client; then an `HTTPError` | `connector_http_retry` warnings, then the error |
| Bad signature | `ErrBadSignature`; nothing parsed, nothing queued | The route that called `VerifyWebhook` answers 401 |
| Webhook for an event FORGE-QA ignores | `ErrIgnoredEvent` | The route answers 204 |
| Data Center search without `cloneDir` | `ports.ErrInvalid` | Message names `cloneDir` |
| Cloud pagination `next` on another host | Stops with `ports.ErrInvalid`; the credential is not sent there | Error in the stage |

## Observability

Every call goes through `connectors.HTTPClient`: one `connector.http` span per call (route is the host only) and `connector_http` debug logs without headers or query strings. Error messages carry the method, the path without query and the host's message after redaction, cut to 200 characters.

## Run and test locally

```bash
go test -race ./pkg/lib/connectors/bitbucket/...
bash deploy/ci/bitbucket/test-pipelines-include.sh
```

The tests make no network call. Cassettes in `pkg/lib/connectors/bitbucket/testdata/` (`bitbucket_*` for Cloud, `bitbucket_dc_*` for Data Center) replay a synthetic repository served by an in-process fake host (`fakecloud_test.go`, `fakedc_test.go`); `QA_VCR_RECORD=1 go test ./pkg/lib/connectors/bitbucket/ -run 'AC1_GetPR|AC2_SetStatusMaps|AC4_DataCenterReads'` writes them again from the fake. To record against a real Bitbucket, give the cassette a real transport (`testutil.WithRealTransport`) in `recorded` and use a throwaway repository; the harness scrubs credentials and the webhook secret. One limit of the harness: its redactor treats a Luhn-valid 13 digit run as a card number, so a Data Center epoch-millisecond timestamp can be masked in a recording; the fixtures avoid those values.

### Bitbucket Pipelines

`deploy/ci/bitbucket-pipelines-include.yml` defines the step `FORGE-QA verdict` and runs it on every pull request. Copy `definitions` and the `pull-requests` entry into `bitbucket-pipelines.yml`, set the secured repository variable `FORGE_QA_API_KEY` and the variable `FORGE_QA_CLI_IMAGE` (the image that ships the `forge-qa` CLI), and the step runs `forge-qa ci --pr "$BITBUCKET_PR_ID"`. It fails fast, without calling the CLI, outside a pull request or without the key, and never prints the key. The step is also described in the user page.
