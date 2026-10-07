---
title: Repository API (tree, file, blame, PRs, search, propose)
ticket: A-019
audience: technical
related: [P-008, P-018, C-001, C-006]
updated: 2026-10-07
---
# Repository API: tree, file, blame, PRs, search, propose

The console shows the code a run tested without leaving FORGE-QA. These routes read the repository of a project (Bitbucket, GitHub, GitLab or a local folder) and let a person propose a small patch to its test files as a pull request. This page is for a developer who adds a repository backend or changes a route.

Code: `cmd/qa-api/handlers/repo`. Route table lines: `pkg/lib/auth/routes.go`. Registration: `cmd/qa-api/routes.go`.

## How it works

```mermaid
flowchart LR
  C[console] -->|GET /v1/repo/...| H[handlers/repo]
  H --> K{cache hit < 60 s?}
  K -- yes --> C
  K -- no --> R[Resolver: project + ?repo= -> Repo]
  R --> S[ports.Scm]
  S -->|local_fs, Bitbucket, GitHub, GitLab| X[(repository)]
  C -->|POST /v1/repo/propose| H
  H --> P[ports.Policy: write scope, per path]
  P -- any path denied --> E[422 outside_write_scope]
  P -- all allowed --> B[Scm.CreateBranch qa/propose/ULID]
  B --> W[Writer.Commit + trailer]
  W --> O[Scm.OpenPR]
  O --> C
```

Every route acts in one project, taken from the `X-Forge-Project` header after the auth middleware has checked membership. A `Resolver` turns the project and the optional `?repo=` into a `Repo`. Without `?repo=` the first repository in the project settings is used. An unknown repository is a 404.

The package consumes ports only (`ports.Scm`, `ports.Policy`) plus three small interfaces for what `ports.Scm` cannot do: `Writer` (commit file content to a branch), `Searcher` (ripgrep over the cached shallow clone) and `PRMeta` (the forge-qa check status and comments of a pull request). The repository layer (`pkg/lib/repo`, C-010) provides them. Until a `Resolver` is wired into `routeDeps.Repos`, every route answers `503 repo_unavailable`.

**Reads** go through `ports.Scm`. The default branch is used when `ref` is omitted. A file larger than 1 MiB returns its first 1 MiB with `truncated: true` and the full `size`. A file with a NUL byte or invalid UTF-8 returns `binary: true` and no content. `language` is guessed from the file name (`go.mod` is `go`). Successful reads are cached for 60 s per tenant, project, repository, ref and path (and per query for search); errors are never cached. A proposal drops the cached reads of its project so the new pull request shows at once.

**Masking.** A file whose path matches `.env`, `.env.*`, `*.pem` or a glob in the project's `repo.maskGlobs` returns `[redacted by policy]` with `redacted: true`, and never appears in search results. A glob without `/` matches the base name at any depth; `*` stays inside one folder and `**` crosses folders.

**Propose.** The body is `{paths:[{path, content}], message, base?, ticketRef?}`. The handler checks every path with `Policy.Evaluate(kind=write)` before anything else. The first path that is not allowed gives `422 {code:"outside_write_scope", path, reasons}` and nothing is created. A path that is not a clean relative file path counts as outside the scope. Only then does it create `qa/propose/<ulid>` from `base` (default branch when omitted), commit with the trailer `Forge-Ticket: <ticketRef>` when `ticketRef` is given, and open the pull request. The first line of `message` is the title.

## Interfaces

| Route | Roles | Success | Errors |
|---|---|---|---|
| `GET /v1/repo/tree?ref=&path=&repo=` | viewer and above | `{ref, path, entries:[{name, path, type: dir or file, size}]}` | 404 unknown path or repo |
| `GET /v1/repo/file?ref=&path=&repo=` | viewer and above | `{path, size, language, binary, truncated, redacted, content}` | 400 missing path, 404 |
| `GET /v1/repo/blame?ref=&path=&repo=` | viewer and above | `{lines:[{line, author, commit}]}` | 400, 404 |
| `GET /v1/repo/prs?repo=` | viewer and above | `{items:[{id, title, head, base, headSha, url, state, checkStatus}]}` | 502 |
| `GET /v1/repo/pr/{id}?repo=` | viewer and above | `{pr, files:[{path, status}], comments:[{id, body}]}` | 404 |
| `GET /v1/repo/search?q=&repo=` | viewer and above | `{q, items:[{path, line?, snippet?}], truncated}` (at most 200; `truncated` is true when the backend returned more than 200 hits, even if masking then hides the extra ones) | 400 missing `q` |
| `POST /v1/repo/propose` | qa and above | `201 {prUrl, prId, branch, sha}` | 400 shape, 413 over 2 MiB, 422 `outside_write_scope`, 502 |

`checkStatus` is `pending`, `success`, `failure`, `error` or `none`. Every error body is `{code, message}`; the 422 adds `path` and `reasons`.

## Data

No tables. The cache is in memory, per process, at most 512 entries and 32 MiB.

## Configuration

| Key | Meaning |
|---|---|
| `QA_REPO_CACHE_DIR` | Folder of the shallow clones searches may use. Default `/var/lib/forge-qa/repos`. `repo.CacheDir` reads it for the resolver. |
| `repo.maskGlobs` (project config) | Extra globs whose files are never returned. |
| `writeScope.allow[]` / `deny[]` (project config) | The write scope `Policy` enforces on a proposal. |

## Failure modes

- No resolver wired, or no `Writer` on the repository: 503 `repo_unavailable`.
- The source host fails or times out: 502 `scm_unavailable`. The message is generic; the cause is logged as `repo_scm_failed`.
- The policy engine fails: 500, and nothing is written. A write is never allowed by default.
- A commit or pull request fails after the branch exists: 502. The `qa/propose/*` branch is left for the next cleanup; a retry creates a new one.

## Observability

Logs carry `service`, `module`, `req_id`, `tenant_id`, `project_id` from the request logger. `repo_proposed` (info) records repository, branch and file count, never content. `repo_scm_failed` and `repo_policy_failed` are errors. File content, search queries and tokens are not logged.

## Run and test locally

```bash
go test ./cmd/qa-api/... -run Repo
```

The tests serve a temporary folder through a `ports.Scm` that reads the folder (the shape of the `local_fs` connector) and use `fakes.Scm` for branches and pull requests, so no network or token is needed.
