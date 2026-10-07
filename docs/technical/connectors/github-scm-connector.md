---
title: GitHub SCM connector
ticket: C-004
audience: technical
related: [C-001, C-003, C-007, I-006, P-018]
updated: 2026-10-07
---
# GitHub SCM connector

`pkg/lib/connectors/github` implements the `ports.Scm` contract (`ScmAdapter`) for GitHub.com and GitHub Enterprise Server. A project whose source host is GitHub gets the same behaviour as a Bitbucket project: pull-request runs, a check run named `forge-qa`, one comment per pull request that is edited in place, repository reads for the planner and a `/forge-qa` command line in comments. `deploy/ci/github-action` adds a composite GitHub Action that runs the `forge-qa ci` command in a workflow.

## How it works

The registry (C-001) builds one adapter per request from the project's `github` row. `github.Register(registry, secrets)` is the one line that adds the kind. The adapter sends every call through the shared `connectors.HTTPClient` (timeouts, retries on 429 and 5xx, an egress span, logs without headers), so tests replay a fake server and never reach GitHub.

```mermaid
sequenceDiagram
  participant S as stage
  participant A as github.Adapter
  participant C as token cache (shared)
  participant G as GitHub API
  S->>A: SetStatus(sha, forge-qa, risk, url, summary)
  A->>C: bearer()
  alt cached token has more than 5 min left
    C-->>A: installation token
  else none or about to expire
    C->>G: POST /app/installations/{id}/access_tokens (App JWT)
    G-->>C: token, expires_at
    C-->>A: installation token
  end
  A->>G: GET /commits/{sha}/check-runs?check_name=forge-qa
  alt a run of this App exists
    A->>G: PATCH /check-runs/{id}
  else
    A->>G: POST /check-runs (head_sha, conclusion neutral)
  end
  opt 403 on any check-run call
    A->>A: log checks_permission_missing (first time only)
    A->>G: POST /statuses/{sha} (context forge-qa)
  end
```

### Authentication

| `auth` | `secretRef` holds | How calls are authorised |
|---|---|---|
| `pat` (default) | a personal access token | `Authorization: Bearer <token>` on every call |
| `app` | the GitHub App private key (PEM, PKCS#1 or PKCS#8; `\n` escapes are accepted) | the adapter signs an RS256 JWT (`iss` = `appId`, issued 60 s in the past, valid 9 min), exchanges it for an installation token and sends that token |

The installation token is minted once and cached until five minutes before its `expires_at`; the cache is shared by every adapter one `Register` call builds, because the registry builds an adapter per request. A 401 on an installation token drops it and retries once. The token, the PAT and the key are registered with the log redactor and wrapped in `connectors.Secret`.

### Port methods

| Method | GitHub API |
|---|---|
| `ListFiles(ref, path)` | `GET /contents/{path}?ref=`; a file path lists that file |
| `GetFile(ref, path)` | `GET /contents/{path}`, base64 decoded; for files over 1 MiB (`encoding: none`) the same URL again with `Accept: application/vnd.github.raw+json`. A directory is `ErrInvalid`, a missing path `ErrNotFound` |
| `Blame(ref, path)` | GraphQL `repository.object(expression:).blame(path:)`; author is the login, or the git name when the commit has no GitHub user. GHES: `https://HOST/api/v3` maps to `https://HOST/api/graphql` |
| `Diff(base, head)` | `GET /compare/base...head` for the file list (`removed` becomes `deleted`) and the same URL with `Accept: application/vnd.github.patch` for the patch |
| `ListPRs`, `GetPR` | `GET /pulls?state=open` (100 per page, up to 20 pages), `GET /pulls/{n}`. `State` is `open`, `closed` or `merged` |
| `GetPRDetails(id)` | `GetPR` plus the description, changed files, reviews and conversation comments |
| `UpsertPRComment(pr, marker, body)` | lists `GET /issues/{n}/comments`, finds the comment whose body starts with `<!-- forge-qa:<marker> -->`, then `PATCH /issues/comments/{id}` or `POST /issues/{n}/comments` |
| `SetStatus(sha, name, state, url, desc)` | check run, see below |
| `CreateBranch(name, fromRef)` | `GET /git/ref/heads/{name}` (exists: done), resolve `fromRef` through `GET /commits/{ref}`, `POST /git/refs`; a 422 "already exists" is success |
| `OpenPR(head, base, title, body)` | `GET /pulls?head=owner:head&base=` first, then `POST /pulls`; a 422 "already exists" re-reads the open one |
| `Search(query)` | `GET /search/code?q=<query> repo:owner/repo` (default branch) |
| `WebhookVerify`, `Verify` | see Webhooks |
| `Probe` | `GET /repos/{owner}/{repo}`; a non-2xx is a failed probe with the status in `Detail` |
| `TicketKeys(pr)`, `ExtractTicketKeys(project, texts…)` | issue keys in the head branch, title and description |
| `PollEvents(since)` | the polling fallback, see below |

### Check run and commit-status fallback

`SetStatus` writes the check run named `name` (default `forge-qa`) on `sha`. It lists the check runs of the commit filtered by name, and updates the newest one this App owns; otherwise it creates one. `desc` is the summary markdown (cut at 65,000 characters) and `url` the details link.

| `state` | status | conclusion |
|---|---|---|
| `pending` | `in_progress` | none |
| `success` | `completed` | `success` |
| `failure`, `error` | `completed` | `failure` |
| `risk` (or `neutral`) | `completed` | `neutral` |

`ports.Scm` has four states and no RISK; the adapter accepts `risk` as a fifth. A 403 from any check-run call means the credential lacks the checks permission (a personal access token can never write check runs). The adapter then writes a commit status with `context` = the name instead: `pending`, `success`, `failure` and `error` pass through, and `risk` becomes `success` with the description prefixed `RISK:` (a neutral check run does not block a merge either). The description is the first line of the summary, cut at 140 characters. The first fallback logs `checks_permission_missing` once per credential and repository; a later successful check run re-arms the warning.

### Webhooks

`WebhookVerify` reads the body, compares `X-Hub-Signature-256` with the HMAC-SHA256 of the body keyed by the secret named in `webhookSecretRef` (constant-time), and returns `ErrBadSignature` on any mismatch, missing or malformed header; with no secret configured it returns `ErrNoWebhookSecret`. It then decodes `X-GitHub-Event`:

| Delivery | Result |
|---|---|
| `pull_request` `opened`, `reopened` | `pr_opened` (`PRID`, `Ref` = head branch, `SHA` = head sha) |
| `pull_request` `synchronize` | `pr_updated` |
| `pull_request` `closed` | `pr_closed` |
| `push` | `push` (`Ref` = `refs/heads/main`, `SHA` = after); a deleted branch is ignored |
| `issue_comment` `created` on a pull request, first line `/forge-qa <verb> …` | `command` |
| `issue_comment` `created` on a pull request, anything else | `comment` |
| anything else (ping, labeled, edited comment, comment on an issue) | `ErrEventIgnored`, which the receiver should answer with 200 |

`Verify` returns `Event`, which embeds `common.ScmEvent` and adds `Command` (lower case verb, for example `retest`) and `Args` (quotes removed). `common.ScmEvent` has no command field, so the port-level `WebhookVerify` returns `Kind: "command"` with the command line in `Ref` (`retest`, `fix "make it faster"`). The poller (C-007) should call `Verify` through a type assertion until the port grows a field. Whether the author is allowed to issue commands is a membership check outside the connector.

### Polling fallback

For a project that cannot receive webhooks, `PollEvents(since)` lists open pull requests ordered by update time and returns `pr_opened` (created after `since`) or `pr_updated` for those updated after `since`, then a `command` or `comment` event for each comment created after `since` on an open pull request. It returns the new watermark (the latest timestamp seen). A pull request that only received a comment also appears as `pr_updated`; consumers dedupe on the head sha.

### Rate limits

The adapter keeps the `X-RateLimit-*` window of each resource (`core`, `search`) per credential. When the last response said the window is spent it sleeps until the reset (at most 60 s) before the next call; a longer wait returns `ErrRateLimited`. A 403 with `Retry-After` (secondary limit) is retried once after that wait. Code search is limited to ten requests a minute by GitHub, which is why `Search` is the method this matters for.

### Ticket keys

`ExtractTicketKeys(project, texts…)` returns issue keys such as `FQA-12` in order of first appearance, without duplicates. A key must stand alone: `xFQA-1` and `FQA-12a` are not keys, `feature/FQA-12-fix` and `FQA-12_retry` are. `ticketKeyProject` restricts the result to one tracker project. `TicketKeys(pr)` searches the head branch, title and description, in that order.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Port | `ports.Scm` | implemented by `*github.Adapter` |
| Go | `github.Register(registry, secrets, opts…)` | adds kind `github`; resolves `webhookSecretRef` per build; `WithClock` for tests |
| Go | `github.New(Config, Options)`, `ParseConfig` | direct construction and config decoding |
| Go | `Verify`, `PollEvents`, `GetPRDetails`, `TicketKeys`, `ExtractTicketKeys`, `ParseCommand`, `Sign` | beyond the port |
| Errors | `ErrBadSignature`, `ErrNoWebhookSecret`, `ErrEventIgnored`, `ErrRateLimited`, `*APIError` | `*APIError` matches `ports.ErrNotFound` on 404 and `ports.ErrInvalid` on 422 |
| Action | `deploy/ci/github-action/action.yml` | composite action, see below |

## Data

No tables. The connector row (`qa_connectors`, kind `github`) holds the config below; `secret_ref` holds the PAT or the App private key.

## Configuration

Connector config (`pkg/lib/connectors/github/schema.json`):

| Key | Default | Notes |
|---|---|---|
| `owner`, `repo` | required | repository |
| `baseUrl` | `https://api.github.com` | GHES: `https://HOST/api/v3` |
| `auth` | `pat` | `pat` or `app` |
| `appId`, `installationId` | required when `auth` is `app` | |
| `webhookSecretRef` | none | secret reference of the webhook signing secret (C-007 documents the receiving route) |
| `ticketKeyProject` | none | restrict ticket keys to this tracker project, for example `FQA` |

GitHub App permissions: Contents read, Pull requests read and write, Issues write (comments), Checks write, Metadata read. A personal access token needs `repo` (classic) or the matching fine-grained permissions, and gets commit statuses instead of check runs.

### The composite action

`deploy/ci/github-action/action.yml` runs `run.sh`, which validates the inputs and calls `forge-qa ci` (I-006).

| Input | Required | Default |
|---|---|---|
| `api-url` | yes | |
| `api-key` | yes | |
| `project` | yes | |
| `pr` | no | the pull request or issue that triggered the workflow |
| `ticket` | no | empty: the CLI reads it from the branch and title |
| `timeout` | no | `60m` |
| `artifacts` | no | `false` |
| `risk-exit` | no | `3` |
| `cli` | no | `forge-qa` (name or path of the executable) |

Outputs: `overall`, `run-url` (both from `forge-qa-verdict.json`) and `exit-code`. The API key reaches the CLI only as `FORGE_QA_API_KEY`; no input is interpolated into a shell line (inputs travel as `INPUT_*` environment variables and are matched against a strict pattern), and the key is masked in the log. The step exits with the CLI's exit code (0 pass, 2 fail, `risk-exit` for risk) or 64 when an input is invalid. `deploy/ci/github-action/example-workflow.yml` is a complete workflow.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Credential lacks the checks permission | commit status instead of check run | `checks_permission_missing` warning once; status context `forge-qa` on the commit |
| Installation token revoked | drops the cached token, mints one, retries once | none |
| App key is not a PEM RSA key | `ports.ErrInvalid`, no request is sent | probe fails with the message |
| Rate limit spent for over 60 s | `ErrRateLimited` | stage error naming the resource |
| 5xx or 429 | shared HTTP client retries with backoff | `connector_http_retry` warning |
| Webhook signature wrong or secret missing | `ErrBadSignature` or `ErrNoWebhookSecret`; nothing is decoded | receiver answers 401 |
| Pull request unknown | `ports.ErrNotFound` | |
| Check run owned by another App with the same name | a new check run is created | two check runs named `forge-qa` on the commit |

## Observability

Log events (module `connectors`): `github_installation_token_minted` (debug; app id and expiry, never the token), `checks_permission_missing` (warn), `github_rate_limit_wait` (info), plus the shared client's `connector_http*` lines. Each request is one `connector.http` span.

## Run and test locally

```bash
go test -race ./pkg/lib/connectors/github/...
bash deploy/ci/github-action/test.sh
```

The tests run against `fakegithub_test.go`, an in-memory GitHub (contents, compare, pulls, comments, check runs, statuses, search, GraphQL blame and the App token endpoint that verifies the RS256 JWT). The App key is generated at test time. To record against a real test repository instead, use `connectors/testutil.New` with `QA_VCR_RECORD=1` and the repository's credentials.
