---
title: GitLab SCM connector
ticket: C-005
audience: technical
related: [C-001, P-018]
updated: 2026-10-07
---
# GitLab SCM connector

`pkg/lib/connectors/gitlab` is the source-control connector of kind `gitlab`. It implements `ports.Scm` (`connectors.ScmAdapter`) over the GitLab REST API v4 for gitlab.com and self-managed instances, so a pipeline stage reads trees, files, blame and diffs, reads and writes merge requests (MRs), publishes the verdict as a commit status plus one MR note that is updated in place, and receives webhooks, without knowing the vendor. The framework (registry, schema check, shared HTTP client, recorded HTTP) is described in [connector-framework](connector-framework.md).

## How it works

```mermaid
sequenceDiagram
  participant GL as GitLab
  participant API as qa-api webhook route
  participant A as gitlab.Adapter
  participant S as stage
  GL->>API: POST merge_request (X-Gitlab-Token)
  API->>A: WebhookVerify(request)
  A->>A: constant-time token compare
  alt token wrong
    A-->>API: ErrBadSignature
  else
    A-->>API: ScmEvent{pr_updated, prId, sha, ref}
  end
  S->>A: GetMergeRequest(prId)
  A->>GL: GET merge_requests/:iid, /diffs, /notes
  S->>A: SetStatus(sha, "forge-qa", state, consoleUrl)
  A->>GL: POST statuses/:sha
  S->>A: UpsertPRComment(prId, marker, verdict)
  A->>GL: GET notes, then PUT note (found) or POST note
```

- **Factory.** `gitlab.Registration(secrets)` registers kind `gitlab`; The binaries that build a `connectors.Registry` add one `reg.Register(gitlab.Registration(secrets))` line in their wiring; this ticket does not touch `cmd/*`. The registry resolves the row's `secret_ref` (the access token) once per call and hands it over as `connectors.Secret`.
- **Authentication.** Every request carries `PRIVATE-TOKEN: <token>`, which GitLab accepts for personal, project and group access tokens. The token needs the `api` scope (`read_api` is enough for a read-only project).
- **URLs.** `baseUrl` (default `https://gitlab.com`, any path prefix kept) plus `/api/v4/projects/<url-escaped projectPath>/...`. `group/sub/app` becomes `group%2Fsub%2Fapp`; file paths are escaped the same way (`src%2Fmain.go`). A numeric project id also works.
- **Pagination.** List calls ask for 100 per page and follow `X-Next-Page` up to 50 pages.
- **HTTP.** All calls go through `connectors.HTTPClient`: 30 s timeout, retries on 429 and 5xx, per-host rate limit, one `connector.http` span. No header, query string or body reaches a log.

## Interfaces

| Port method | GitLab call | Notes |
|---|---|---|
| `ListFiles(ref, path)` | `GET /repository/tree` | `IsDir` for `tree` nodes. GitLab reports no sizes in a listing. |
| `GetFile(ref, path)` | `GET /repository/files/:path/raw` | 404 returns `ports.ErrNotFound`. An empty ref is `HEAD`. |
| `Blame(ref, path)` | `GET /repository/files/:path/blame` | Each returned range is expanded to one `BlameLine` per line. |
| `Diff(base, head)` | `GET /repository/compare?from&to` | Merge-base semantics, like an MR. The patch is rebuilt as `diff --git` headers plus GitLab's hunks; `Files` are rename aware (`added`, `modified`, `deleted`, `renamed` + `OldPath`). |
| `ListPRs()` | `GET /merge_requests?state=opened` | `State` is `open`. |
| `GetPR(id)` | `GET /merge_requests/:iid` | `id` is the MR iid. Unknown or non numeric id: `ErrNotFound`. |
| `GetMergeRequest(id)` | MR + `/diffs` + `/notes` | Adds `IID`, `Description`, `Changes` and `Notes` to the `PullRequest`. Not part of the port. |
| `UpsertPRComment(id, marker, body)` | `GET /notes`, then `PUT /notes/:id` or `POST /notes` | The note starts with `<!-- marker -->`. The first non-system note holding that line is updated in place, so a rerun never adds a second note. Returns the note id. |
| `SetStatus(sha, name, state, url, desc)` | `POST /statuses/:sha` | See the state table. Empty `name` is `forge-qa`. Repeating a state GitLab refuses to transition is not an error. |
| `CreateBranch(name, from)` | `POST /repository/branches` | "Branch already exists" is success. |
| `OpenPR(head, base, title, body)` | `GET /merge_requests?source_branch&target_branch`, then `POST` | Returns the open MR for the same pair; a 409 race re-reads it. |
| `Search(query)` | `GET /search?scope=blobs` or `rg` in `cloneDir` | See below. |
| `WebhookVerify(r)` | none | See below. |
| `Probe()` | `GET /projects/:id` | One call proves token, scope and project path. A rejected token, or a missing project, is `ok=false` with a hint, not an error. |

`ParseWebhook`, `GetMergeRequest`, `NewPoller`, `ExtractTicketKey`, `StatusState` and `MarkerComment` are the connector's own helpers.

### Commit status states

| Port state | Verdict word | GitLab state |
|---|---|---|
| `pending` | | `pending` |
| `success` | `pass` | `success` |
| `failure` | `fail` | `failed` |
| `error` | `risk` | `canceled` |

`running`, `failed` and `canceled` are accepted as given. Anything else is `ports.ErrInvalid`. The status name is `forge-qa` and `target_url` is the console link of the run.

### Search

`advancedSearch: true` calls GitLab's blob search (needs Elasticsearch or GitLab's zoekt on the instance) and returns the distinct paths. With it off, `cloneDir` must point to a local clone of the default branch; `Search` runs `rg --files-with-matches --fixed-strings --hidden --glob '!.git'` there and returns sorted paths with sizes. With neither, `Search` returns `ports.ErrInvalid`.

### Webhooks

`X-Gitlab-Token` is compared with the configured token in constant time (both sides are hashed first, so length does not leak). With no token configured every delivery is rejected. A wrong token returns `gitlab.ErrBadSignature` (wraps `ports.ErrInvalid`).

| GitLab event | Condition | `Kind` | Fields |
|---|---|---|---|
| `merge_request` | action `open` or `reopen` | `pr_opened` | `PRID` iid, `Ref` source branch, `SHA` head commit, `Actor`, `Repo` |
| `merge_request` | action `update` or `merge` | `pr_updated` | same; `Action` tells `merge` apart |
| `push` | `refs/heads/*` | `push` | `Ref` branch, `SHA` checkout sha |
| `note` | on a merge request, a line starting `/forge-qa` | `comment` | MR fields plus `Command` (text after `/forge-qa`) |

Everything else returns `gitlab.ErrUnsupportedEvent` (wraps `ports.ErrInvalid`); the caller should acknowledge it without starting a run. `common.ScmEvent` has no room for the head branch name, the ticket key or the command, so `ParseWebhook` returns `gitlab.Event` (the port event plus `HeadSHA`, `Branch`, `TicketKey`, `Action`, `Command`); `WebhookVerify` returns only the embedded port event.

The ticket key is the first `[A-Z][A-Z0-9_]+-[0-9]+` match, looked up in the branch name, then the MR title, then its description (for pushes: branch, then commit messages).

### Polling fallback

`adapter.NewPoller().Poll(ctx)` lists the open MRs and returns `pr_opened` for an MR it has not seen and `pr_updated` when its head sha moved, as the same `Event`. History is in memory: after a restart the first poll reports every open MR as opened, and consumers are idempotent by `(prId, headSha)`. The poller process owns the schedule and the `Poller` instance, for projects whose GitLab cannot reach the webhook route.

### CI template

`deploy/ci/gitlab/gitlab-ci-template.yml` defines the job `forge-qa` (stage `test`, merge request pipelines). It needs the CI/CD variables `FORGE_QA_URL`, `FORGE_QA_API_KEY` and `FORGE_QA_PROJECT`, finds the ticket key in the branch name or MR title (or `FORGE_QA_TICKET`), runs `forge-qa run <ticket> --ref $CI_COMMIT_SHA --wait --output json`, keeps `forge-qa-verdict.json` as an artifact and passes the CLI exit code through (2 fail and 4 awaiting fail the job; 3 risk is `allow_failure`).

## Data

No table and no migration. The row is `qa_connectors` with `kind = gitlab`.

## Config keys

`qa_connectors.config` (schema `pkg/lib/connectors/gitlab/schema.json`):

| Key | Required | Meaning |
|---|---|---|
| `projectPath` | yes | `group/sub/app`, or the numeric project id |
| `baseUrl` | no | Instance URL with its path prefix; default `https://gitlab.com` |
| `advancedSearch` | no | Use GitLab blob search for `Search` |
| `cloneDir` | no | Local clone `Search` greps when `advancedSearch` is off |
| `webhookSecretRef` | no | Secret reference of the `X-Gitlab-Token` value |

The access token is the row's `secret_ref`. No environment variable or config key is added.

## Failure modes

| Symptom | Cause | What happens |
|---|---|---|
| Probe `token rejected` | Expired token, missing `api` scope | `ErrUnauthorized` on calls; Probe is `ok=false`. |
| Probe `project not found` | Wrong `projectPath` or token cannot see it | 404 is `ports.ErrNotFound`. |
| Webhook answers 4xx | Token on the GitLab hook differs from `webhookSecretRef` | `ErrBadSignature`; nothing is processed. |
| `webhook secret unresolved` in the log | `webhookSecretRef` missing from the vault | The connector still works; every webhook is rejected. |
| `Search` is `ErrInvalid` | Neither `advancedSearch` nor `cloneDir` | Configure one. |
| 429 or 5xx | GitLab rate limit or outage | Retried by the HTTP client (`Retry-After` honoured), then returned as `*APIError`. |
| Status not shown on an MR | Commit sha not in the project | 404, `ErrNotFound`. |

Error text never contains the token, a header or a query string; GitLab's message is passed through the redactor and cut at 300 characters.

## Observability

Logs: `gitlab_webhook_secret_unresolved` (warn) plus the framework's `connector_http`, `connector_http_retry`, `connector_http_failed`. Traces: `connector.http`. No metric.

## Tests and cassettes

`go test ./pkg/lib/connectors/gitlab/...` replays the cassettes in `testdata/` (`ac1_mr5`, `ac2_status`, `browse`, `mr_flow`, `search`, `poll`, `probe`); a request outside a cassette fails and never reaches the network. `urls.golden` pins every URL for a self-managed instance below `/gitlab`. `testdata/webhooks/` holds the delivery fixtures. The conformance suite `portstest.ScmSuite` runs against an in-test GitLab (`fake_test.go`).

The cassettes were recorded with `QA_VCR_RECORD=1 go test ./pkg/lib/connectors/gitlab/` against that in-test GitLab, because no live instance is reachable from CI. To record against a real test project, point `baseUrl` and the token at it in the tests and run the same command; review the files before committing, the scrubber is a net and not a licence to record production data.

## How to run

```bash
go test -race ./pkg/lib/connectors/gitlab/...
UPDATE_GOLDEN=1 go test ./pkg/lib/connectors/gitlab/ -run AC4   # rewrite urls.golden
```
