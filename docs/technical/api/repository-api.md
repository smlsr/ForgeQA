---
title: Repository API
ticket: A-019
audience: technical
related: [P-008, P-018, C-001, C-006, C-010, U-016]
updated: 2026-10-07
---
# Repository API

Testers and reviewers read the code the agent tested without leaving the console: the folder tree, a file, blame, open pull requests, code search, and one write path, a small patch that touches only test files and arrives as a pull request. The handlers live in `cmd/qa-api/handlers/repo` and sit inside the `/v1` auth group of qa-api. They work over the `ports.Scm`, `ports.Git` and `ports.Policy` ports, so Bitbucket, GitHub, GitLab and local folders answer through the same code.

## How it works

Every route takes the project from the request context (path or `X-Forge-Project`, already membership-checked) and asks the `Resolver` for the repositories bound to it. `?repo=<name>` selects one; without it the first repository of the project settings is used. Each route needs the `viewer` role, except `POST /v1/repo/propose`, which needs `qa` (`pkg/lib/auth/routes.go`).

Reads are cached in memory for 60 seconds per (project, repo, operation, ref, path). Errors are never cached. A push webhook calls `Handler.Invalidate(project, repo)`, and a successful proposal drops the repository's entries so the new pull request shows at once.

```mermaid
sequenceDiagram
  participant C as console
  participant H as handlers/repo
  participant P as ports.Policy
  participant S as ports.Scm
  participant G as ports.Git
  C->>H: POST /v1/repo/propose {paths, message, ticketRef?}
  H->>H: clean every path, reject .., absolute, backslash
  loop each path
    H->>P: Evaluate(write, path)
    P-->>H: allow or deny
  end
  alt any path denied
    H-->>C: 422 outside_write_scope {path}
  else all allowed and total <= 2 MiB
    H->>S: CreateBranch(qa/propose/ULID, base)
    H->>G: Clone(url, tmp, branch)
    H->>H: write files (real path must stay inside the clone)
    H->>G: Add, Commit(message, Forge-Ticket trailer), Push
    H->>S: OpenPR(branch, base, title, message)
    H-->>C: 201 {prUrl, prId, branch, commit}
  end
```

### Reading

| Route | Answer |
|---|---|
| `GET /v1/repo/tree?ref=&path=` | Entries `{name, path, type: file or dir, size}`, folders first. `ref` defaults to the binding's default branch (`main`). |
| `GET /v1/repo/file?ref=&path=` | `{content, size, language, binary, truncated, masked}`. At most 1 MiB of content: a larger file sets `truncated` and returns its first 1 MiB. A file with a NUL byte or invalid UTF-8 in its first 8000 bytes is `binary` and carries no content. |
| `GET /v1/repo/blame?ref=&path=` | `lines: [{line, author, commit}]`. 403 `masked` for a masked path. |
| `GET /v1/repo/prs` | Open pull requests, each with `checkStatus` (the forge-qa commit status, or `unknown`). |
| `GET /v1/repo/pr/{id}` | The pull request, `checkStatus`, changed `files` (from `Scm.Diff(base, head)`) and the `comments` forge-qa wrote. |
| `GET /v1/repo/search?q=` | At most 200 `hits`, `truncated` when more exist. |

Language is guessed from the file name (`go.mod` is `go`, `Makefile` is `make`), the extension, then a shebang.

**Masking.** A path that matches one of the mask globs (default `**/.env*`, `**/*.pem`, `**/*.key`, `**/secrets/**`) is never fetched: the file route answers `masked: true` with content `[redacted by policy]`, blame answers 403 `masked`, and search drops it from the hits.

**Search.** The connector search (`Scm.Search`) answers first and returns file paths. When it finds nothing and a shallow clone exists under `QA_REPO_CACHE_DIR/<project>/<repo>`, the clone is scanned for the text (path order, `.git`, masked, binary and over-1-MiB files skipped) and each hit carries `path`, `line` and the matching line. The scan is plain Go, so no `rg` binary is needed on the API image.

**Pull request status and comments.** `ports.Scm` has no call that reads commit statuses or comments. An adapter that can implements the optional `CheckReader.CheckStatus(ctx, sha)` and `CommentReader.ForgeQAComments(ctx, prID)`; the handler detects them with a type assertion. Without them `checkStatus` is `unknown` and `comments` is empty.

### Proposing a patch

`POST /v1/repo/propose` takes `{paths: [{path, content}], message, base?, ticketRef?}`.

1. Each path is cleaned. An absolute path, a `..` segment, a backslash or a NUL is `422 invalid_path`.
2. Every path is put to `Policy.Evaluate` as a `write`. The first denial stops the call with `422 {code: "outside_write_scope", path}`. At that point nothing exists on the host: no branch, no clone, no commit. A policy error fails closed with `503 policy_unavailable`.
3. The total content must be at most 2 MiB, else `422 too_large`.
4. The branch `qa/propose/<ulid>` is created from `base` (default branch when omitted), cloned into a temporary folder, the files are written (the real path of each file, symlinks resolved, must stay inside the clone), committed in one commit with the trailer `Forge-Ticket: <ticketRef>` when `ticketRef` was sent, pushed, and a pull request is opened. The title is the first line of `message`. The temporary folder is removed afterwards.

Creating POSTs honour `Idempotency-Key` through the `/v1` middleware: the same key and body replays the first 201.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | `GET /v1/repo/tree`, `file`, `blame`, `prs`, `pr/{id}`, `search` | role `viewer`; contract in `api/openapi/forge-qa.yaml` |
| HTTP | `POST /v1/repo/propose` | role `qa`; 201, 400, 403, 422, 503 |
| Go | `repo.Mount(r, repo.Config)` | one line in `cmd/qa-api/routes.go` |
| Go | `repo.Resolver.Repos(ctx, projectID) []Binding` | binding = `{Name, Scm, Git, CloneURL, DefaultBranch, CacheDir}` |
| Go | `repo.CheckReader`, `repo.CommentReader` | optional capabilities of an `Scm` adapter |
| Port | `ports.Scm`, `ports.Git`, `ports.Policy` | the only things the handlers call |

## Data

No tables and no migration. Responses are defined in `api/openapi/forge-qa.yaml` (`Repo*` schemas) and generated into `@forge-qa/contracts/repo`.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `QA_REPO_CACHE_DIR` | `/var/lib/forge-qa/repos` | process; read with `repo.CacheDirFromEnv` | no |
| mask globs (`Config.MaskGlobs`) | `**/.env*`, `**/*.pem`, `**/*.key`, `**/secrets/**` | handler config; the project key `repo.maskGlobs` is not in `ProjectConfig` yet | no |

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| No resolver or no repository connector | `503 repo_unavailable` | `repo_resolve_failed` log when the resolver errors |
| No repository bound, unknown `?repo=` | `404 not_found` | nothing |
| Path outside the repository, bad `ref` | `400 bad_request` | nothing |
| Missing file, folder or pull request | `404 not_found` | nothing |
| Repository host error | `502 scm_unavailable` with a generic message; the host text is never returned | `repo_request_failed` log |
| Masked blame | `403 masked` | nothing |
| Write scope refused | `422 outside_write_scope` with `path`; nothing created | nothing |
| Policy engine error or no policy | `503 policy_unavailable`, fail closed | `repo_request_failed` log |
| Push or pull request fails after the branch was created | `502 scm_unavailable`; the empty `qa/propose/*` branch stays on the host | `repo_request_failed` log |
| Files identical to base | `422 nothing_to_commit` | nothing |

## Observability

The request logger adds `service`, `req_id`, tenant and project. The handlers add `module=repo` and log `repo_proposed` (repo, branch, number of files; never file content or paths) and the two failure events above. Spans come from the qa-api HTTP middleware; the handlers add none.

## Run and test locally

```bash
go test ./cmd/qa-api/... -run Repo
go test -race ./cmd/qa-api/handlers/repo/...
```

The tests bind a copy of `fixtures/qa/go-service` (plus a `cmd/` tree the fixture lacks) through a folder-backed `ports.Scm` that stands in for the `local_fs` connector, and use the fake Git, Policy and Scm from `pkg/lib/ports/fakes`.
