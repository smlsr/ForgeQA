---
title: GitHub SCM connector
ticket: C-004
audience: technical
related: [C-001, C-003, C-005, P-018, I-006]
updated: 2026-10-07
---
# GitHub SCM connector

`pkg/lib/connectors/github` is the `ports.Scm` implementation for GitHub.com and GitHub Enterprise Server. A PR-triggered run reads the repository, posts one upserted comment, publishes a check run named `forge-qa`, and takes `/forge-qa` commands from comments. `deploy/ci/github-action` is the composite action that runs the `forge-qa` CLI in CI. The framework it plugs into (registry, schema, HTTP client, cassettes) is described in [connector framework](connector-framework.md).

## How it works

```mermaid
sequenceDiagram
  participant GH as GitHub
  participant W as webhook receiver
  participant A as github.Adapter
  participant R as pipeline
  GH->>W: POST delivery (X-Hub-Signature-256)
  W->>A: WebhookVerify(request)
  A-->>W: ScmEvent (pr_opened, pr_updated, pr_closed, push, command)
  W->>R: start or update a run
  R->>A: GetPR, Diff, GetFile, Blame
  R->>A: UpsertPRComment(marker, verdict)
  R->>A: SetStatus(sha, forge-qa, verdict)
  A->>GH: check run (create, or update by sha)
  Note over A,GH: 403 on checks: commit status with the same context
```

1. **Registration.** `github.Register(registry, secrets, clock)` adds kind `github`. The factory reads the row's `config`, takes the row's `secret_ref` value (resolved once per call by the registry) and builds an `Adapter` for one repository.
2. **Authentication.** With `appId` and `installationId` in the config, `secret_ref` holds the App private key (PEM, PKCS#1 or PKCS#8; a single-line value with literal `\n` also works). The adapter signs a 9 minute RS256 JWT, exchanges it at `POST /app/installations/{id}/access_tokens` and caches the installation token until 5 minutes before `expires_at` (the injected clock decides). A 401 drops the cache and retries the call once with a new token. Without `appId`, `secret_ref` is a personal access token used as is.
3. **Calls.** Every request goes through the shared `connectors.HTTPClient` (timeout, retry on 429 and 5xx, rate limit per host, `connector.http` span) with `Authorization`, `Accept: application/vnd.github+json`, `X-GitHub-Api-Version: 2022-11-28`. List endpoints follow `Link: rel="next"` up to 20 pages.
4. **Webhooks.** `WebhookVerify` reads the body (up to 25 MiB), compares `X-Hub-Signature-256` with HMAC-SHA256 of the body in constant time using the secret named by `webhookSecretRef` (resolved at delivery time), then decodes by `X-GitHub-Event`.

## Interfaces

| Method | GitHub API | Notes |
|---|---|---|
| `ListFiles(ref, path)` | `GET /contents/{path}?ref=` | A directory lists its children; a file lists itself. |
| `GetFile(ref, path)` | `GET /contents/{path}`, then the `raw` media type | The JSON form is used up to 1 MiB; a larger file is read raw. A directory is `ports.ErrInvalid`. |
| `Blame(ref, path)` | GraphQL `object(expression).blame(path)` | One `BlameLine` per line. Needs a ref. GHES uses `HOST/api/graphql`. |
| `Diff(base, head)` | `GET /compare/{base}...{head}` and the `patch` media type | Files are paged by 100. `renamed` keeps `OldPath`; `removed` is `deleted`. |
| `ListPRs`, `GetPR` | `GET /pulls`, `GET /pulls/{n}` | `State` is `open`, `closed` or `merged`. Extra reads: `PRFiles`, `PRReviews`, `PRComments`. |
| `UpsertPRComment(pr, marker, body)` | issue comments | The body starts with `<!-- forge-qa:<marker> -->`. The comment carrying the marker is updated in place; an identical body is not written again. |
| `SetStatus(sha, name, state, url, desc)` / `SetCheck` | check runs, else commit status | See below. |
| `CreateBranch(name, from)` | `GET /commits/{ref}` (sha media type), `POST /git/refs` | An existing branch is left as is. |
| `OpenPR(head, base, title, body)` | `GET /pulls?head=owner:head&base=`, `POST /pulls` | Returns the open pull request for the pair when there is one. |
| `Search(query)` | `GET /search/code?q=<query> repo:owner/repo` | Default branch only. See rate limits. |
| `WebhookVerify`, `Verify` | none | `Verify` returns `github.Event` with `Command` and `Args`. |
| `Probe` | `GET /repos/{owner}/{repo}` | `401`, `403` and `404` are a failed probe with a one-line reason, not an error. |
| `Poll(state)` | pulls and `GET /issues/comments?since=` | The fallback when GitHub cannot reach a webhook endpoint. |
| `ExtractTicketKeys(texts...)`, `PRTicketKeys(pr)` | none | Keys matching `[A-Z][A-Z0-9]{1,9}-\d+` from branch, title and body, deduplicated, in order. |

### Check run and commit status

`SetStatus` maps the state to a check run named `forge-qa` (`name` empty means `forge-qa`):

| State | Check run | Commit status fallback |
|---|---|---|
| `pending` | `in_progress` | `pending` |
| `success` | `completed`, `success` | `success` |
| `failure` | `completed`, `failure` | `failure` |
| `error` | `completed`, `failure` | `error` |
| `neutral` (alias `risk`) | `completed`, `neutral` | `success`, description starts `RISK:` |

The adapter lists the commit's check runs by name first and updates the one it finds, so a second call for the same sha changes the same check run id. `desc` is the summary markdown (65,000 characters at most); `SetCheck` also takes a title and the details URL. When GitHub answers 403 (a PAT, or an App without the `checks: write` permission), the adapter logs `checks_permission_missing` once per adapter, publishes a commit status with context `forge-qa` (description cut to 140 characters) and stops trying checks for that adapter.

### Webhook events

| `X-GitHub-Event` | Condition | `ScmEvent.Kind` | Other fields |
|---|---|---|---|
| `pull_request` | `opened`, `reopened` | `pr_opened` | `PRID`, `Ref` (head branch), `SHA` (head) |
| `pull_request` | `synchronize` | `pr_updated` | same |
| `pull_request` | `closed` | `pr_closed` | same |
| `push` | not a branch delete | `push` | `Ref` (`refs/heads/...`), `SHA` (after) |
| `issue_comment` | `created`, on a pull request, a line starts with `/forge-qa <command>` | `command` | `PRID`; `Verify` fills `Command` (lower-case) and `Args` |

Everything else (a `ping`, a plain comment, a comment on an issue, `labeled`) returns `ErrEventIgnored`: answer 202 and do nothing. A missing or wrong signature returns `ErrBadSignature`, which also matches `ports.ErrInvalid`: answer 401. `common.ScmEvent` has no command field, so `WebhookVerify` (the port) returns the command name in `Ref`; callers that need the arguments use `Verify`. Who may issue a command is the caller's decision: the adapter does not check `author_association`.

### Rate limits

Code search has its own budget. The adapter remembers `X-RateLimit-Remaining` and `-Reset` per resource. With `code_search` spent it sleeps on the clock until the reset when that is within one minute; a 403 or 429 carrying a rate limit (or `Retry-After`) is waited out once. Beyond one minute, or on a second refusal, `Search` returns `*RateLimitError` with the resource and reset time.

## Data

No table. The connector row is `qa_connectors` (`kind = github`); `config` follows `pkg/lib/connectors/github/schema.json`:

| Key | Required | Meaning |
|---|---|---|
| `owner`, `repo` | yes | The repository. |
| `baseUrl` | no | REST root. Default `https://api.github.com`; GHES `https://HOST/api/v3`. |
| `appId`, `installationId` | together | Selects App authentication. `secret_ref` is then the private key. |
| `webhookSecretRef` | no | Secret reference of the webhook signing secret. Without it every delivery is rejected. |

No new platform config key and no migration.

## The GitHub Action

`deploy/ci/github-action/action.yml` is a composite action. Inputs: `api-url`, `api-key`, `project` (required), `pr` (default: the pull request or issue number of the event) and `cli` (the `forge-qa` binary, default `forge-qa`; it must be on the runner already). `run.sh` validates the inputs, masks the key, runs `forge-qa ci --api-url … --project … --pr …` with the key in `FORGE_QA_API_KEY` (never on the command line), writes `exit-code` to the step output and returns the CLI's exit code. Inputs reach the script only through `INPUT_*` environment variables, so a hostile input cannot run as shell. `examples/github-action-usage.yml` is a full workflow: pull request and `/forge-qa` comment triggers, `checks: write`. The `ci` subcommand of the CLI belongs to I-006.

## Failure modes

| Symptom | Cause | What happens |
|---|---|---|
| Probe `401` | Wrong PAT, wrong private key, or `appId` and `installationId` swapped | Failed probe with `github rejected the credential (401)`. |
| Probe `404` | Repository name wrong, or the credential cannot see it | Failed probe naming `owner/repo`. |
| `checks_permission_missing` in the log | PAT, or App without `checks: write` | Statuses are published as commit statuses; grant the permission to get check runs. |
| `ErrBadSignature` | Wrong webhook secret or a proxy changed the body | Reject with 401; nothing is processed. |
| `*RateLimitError` from `Search` | Code search budget spent for more than a minute | The caller retries later. |
| Connector row skipped, reason mentions `secret_ref` | No secret reference | The registry skips the row. |

## Observability

Logs (all through the connector logger, never a token or key): `checks_permission_missing`, `github_rate_limit_wait`, `github_installation_token_minted` (debug, ids and expiry only). Installation tokens are registered with the redactor. Each call is one `connector.http` span. No new metric.

## How to run

```bash
go test -race ./pkg/lib/connectors/github/...
bash deploy/ci/github-action/test.sh
```

The tests run against an in-process GitHub stub, plus a go-vcr cassette (`testdata/app_check_run.yaml`) of the App flow. Re-record against a test repository with `QA_VCR_RECORD=1` and real credentials after replacing the stub transport in `cassette_test.go`.
