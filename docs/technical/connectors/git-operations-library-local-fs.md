---
title: Git operations library and local_fs SCM
ticket: C-006
audience: technical
related: [C-001, P-018, P-017]
updated: 2026-10-07
---
# Git operations library and local_fs SCM

`pkg/lib/git` is how FORGE-QA touches a git repository: a shallow clone with a short-lived token, a `qa/*` branch, a commit that carries Forge trailers, a guarded push, a rename-aware diff, and a size-bounded cache of clones. `Client` implements `ports.Git`, so stages and the promotion flow consume the port. `pkg/lib/connectors/localfs` implements `ports.Scm` over a repository on disk (a working copy or a bare repository, as a path or a `file://` URL), so fixtures and air-gapped projects work without Bitbucket, GitHub or GitLab.

## How it works

Every operation is one `git` process started by `Client.run`. The process gets a clean environment: no inherited `GIT_*` variable, no system or global config, no terminal prompt, literal pathspecs, hooks off, discovery stopped at the directory it was given, and the Forge QA identity (`Forge QA <forge-qa@forge-qa.invalid>`).

```mermaid
sequenceDiagram
  participant S as stage / promotion flow
  participant C as git.Client
  participant F as credential file (0600)
  participant G as git process
  participant R as remote
  S->>C: CloneOpts(url, dir, ref, {Depth 1, Token})
  C->>C: reject url with user or password
  C->>F: write https://x-access-token:TOKEN@host in a 0700 temp dir
  C->>G: git -c credential.helper=store --file=... clone --depth 1
  G->>R: fetch (reads the helper file on 401)
  R-->>G: objects
  G-->>C: exit 0
  C->>F: remove directory
  C-->>S: nil
  S->>C: Push(dir, origin, qa/HOS-77/pass1)
  C->>C: branch rule: qa/* or feature/*, never main or master
  C->>G: git push -- origin refs/heads/qa/...:refs/heads/qa/...
```

- **Credentials.** A token is never part of a URL, an argument, a log line or the clone's config. `CloneOpts`, `FetchOpts` and `PushOpts` write a `credential.helper=store` file (mode 0600, in a 0700 directory made with `os.MkdirTemp` under `Config.TempDir`) for the one command, pass it with the top-level `git -c`, which is not saved in the clone, and remove the directory when the command ends, success or failure. A URL that carries a password, or a user on `http(s)`, is rejected with `ports.ErrInvalid`. Stderr is scrubbed (the token, URL user info, then `redact.String`) and cut to 1 KiB before it becomes an error.
- **Clone.** `Depth` gives a shallow clone. `ref` is a branch, a tag or a sha: a branch or tag is cloned with `--branch`; a sha is reached by cloning the default branch and checking it out. `Checkout` of a ref the (shallow) clone lacks fetches it from `origin` first.
- **Branch and commit.** `CreateBranch` creates and switches to the branch; an existing branch is `ports.ErrConflict`. `Commit` returns `ports.ErrNothingToCommit` when nothing is staged, otherwise writes the message and the trailers (see below) and returns the new sha. Hooks and signing are off.
- **Push.** `Push` refuses before it starts git: `main`, `master` and `HEAD` (any case) never go out, not even with `Options.AllowAny`; any other branch must match `^(qa|feature)/.+` unless `AllowAny` is set. The error is `ErrProtectedBranch`, which also matches `ports.ErrPolicyDenied`. Pushes are never forced and use an explicit `refs/heads/x:refs/heads/x` refspec.
- **Diff.** `Diff(base, head)` returns the unified patch (`--binary --full-index`, renames detected) and `Files`: one `ChangedFile` per path with status `added`, `modified`, `deleted` or `renamed`; a rename also carries `OldPath`. The patch applies to the tree of `base` with `git apply`.
- **Self commits.** `IsSelfCommit(sha)` is true when the message ends with a `Forge-QA-Pass` trailer. The poller uses it so a push made by FORGE-QA does not start another run.
- **Reads for the SCM adapter.** `Inspect`, `ResolveRef`, `ListTree`, `ReadBlob`, `Blame`, `Grep`, `CreateBranchAt` and `BranchExists` are narrow read helpers (one git call each). The go-git library is not used: the CLI gives rename detection, blame and trailers without a second implementation to keep in step.

### Commit trailers

The message is the trimmed subject and body, a blank line, then one `Key: value` line per trailer. `Forge-Ticket`, `Forge-QA-Pass` and `Forge-Skill` come first in that order, the rest sorted by key. A key must match `[A-Za-z][A-Za-z0-9-]*` and a value must be one non-empty line, otherwise `ports.ErrInvalid`.

```text
QA: add tests for HOS-77

Forge-Ticket: HOS-77
Forge-QA-Pass: 1
```

### Repository cache

`Cache` keeps one clone per project and repository under `QA_REPO_CACHE_DIR`, at `<dir>/<project>-<hash>/<repo>-<hash>/repo`, plus a `used` marker whose modification time is the last use.

```mermaid
flowchart TD
  A[Acquire project, repo, url] --> B{clone exists?}
  B -- no --> C[clone into a temp dir, rename to repo/]
  B -- yes --> D[fetch --all --prune]
  C --> E[touch used, pin entry]
  D --> E
  E --> F{cache size above limit?}
  F -- yes --> G[remove least recently used entries that are not pinned]
  F -- no --> H[return Lease]
  G --> H
  H --> I[caller works in lease.Dir, then Release]
```

`Acquire` clones on first use and fetches on every later one, and holds the entry (a lease) against eviction until `Release`. `Refresh` is `Acquire` plus `Release`, for webhook and poll handlers. `Peek` returns the directory without network or touching the last-use time. `Evict` removes least recently used entries until the total size is within `MaxBytes` (default 5 GiB); an entry with an unreleased lease stays. A clone that fails leaves nothing behind. One process owns a cache directory.

### local_fs SCM

`localfs.New(path-or-file-URL)` returns a `ports.Scm`. File listings, file reads, blame, search and diffs are read with git at the given ref. Search runs over `HEAD`, the default branch. `CreateBranch` adds a branch without moving the working copy. There are no pull requests in a repository, so they are records:

| File under `.forge-qa/` | Content |
|---|---|
| `prs/<id>.json` | the pull request (`id`, `title`, `head`, `base`, `headSha`, `url`, `state`), its `body` and its `comments` (`id`, `marker`, `body`) |
| `statuses/<sha>--<name>.json` | `sha`, `name`, `state`, `url`, `description` of one commit status |

- `OpenPR(head, base, ...)` creates `head` from `base` when it is missing, then writes `prs/<n>.json` with the next number; the same head and base while open returns the existing record.
- `UpsertPRComment` rewrites the comment with the same marker and returns the same id; a new marker adds `c<n>`.
- `SetStatus` accepts `pending`, `success`, `failure` and `error` and overwrites the file for the same sha and name.
- `.forge-qa/` sits at the root of the repository (inside the folder of a bare repository). In a working copy it is added to `.git/info/exclude`, so `git status` stays clean.
- `WebhookVerify` always returns `ErrWebhookUnsupported`; the poller reads the repository. `Probe` is ok when the location is a repository.
- `localfs.Register(registry)` registers the `local_fs` kind with `Factory`, which reads `{"path": "..."}` from the connector row.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Port | `ports.Git` | implemented by `git.Client`: `Clone`, `Fetch`, `Checkout`, `CreateBranch`, `Add`, `Commit`, `Push`, `Diff`, `HeadSha`, `IsSelfCommit` |
| Go | `git.Client.CloneOpts`, `FetchOpts`, `CheckoutOpts`, `PushOpts` | the same calls with explicit `Options{Depth, Token, TokenUser, AllowAny}` |
| Go | `git.Client.Log`, `git.ParseTrailers`, `git.FormatMessage` | history with trailers; trailer helpers |
| Go | `git.Cache` | `Acquire`, `Refresh`, `Peek`, `Evict`, `Size`; `CacheDirFromEnv` |
| Port | `ports.Scm` | implemented by `localfs.Scm` |
| Registry | `localfs.Register`, `localfs.Factory` | kind `local_fs` |

## Data

No tables and no migration. Records of the local_fs SCM are JSON files under `.forge-qa/` (above). The cache holds clones on disk only.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `QA_REPO_CACHE_DIR` | `/var/lib/forge-qa/repos` | worker, poller | |

The cache size limit is a constructor argument (`CacheConfig.MaxBytes`), not a key. The token comes from the caller (resolved from a `secret_ref` at call time) and is never stored by this package.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Push of `main`, `master` or a branch outside `qa/*` and `feature/*` | refused before git starts, no network call | `ErrProtectedBranch` (`ports.ErrPolicyDenied`) |
| URL with credentials | refused | `ports.ErrInvalid` |
| Wrong or expired token | the command fails, the credential directory is removed | `git clone: exit 128: ... Authentication failed`, the token masked |
| Unknown ref, path or revision | mapped from git's message | `ports.ErrNotFound` |
| Nothing staged | no commit | `ports.ErrNothingToCommit` |
| Branch already exists (`git.Client.CreateBranch`) | nothing changes | `ports.ErrConflict` |
| Command runs longer than `Config.Timeout` (5 min) | process killed | context deadline error |
| Clone dies halfway in the cache | the temp directory is removed, no entry is created | the clone error |
| Cache over its limit and every entry leased | nothing is evicted | cache grows until leases are released |

## Observability

Each git command writes one debug log `git_command` with `op`, `exit` and `took` through `pkg/util/log`. Arguments, URLs, tokens and stderr are never logged; the error returned to the caller carries the scrubbed stderr. No spans: callers own the request span.

## Run and test locally

```bash
go test ./pkg/lib/git/... ./pkg/lib/connectors/localfs/... -count=1
go test -tags integration ./pkg/lib/git/... ./pkg/lib/connectors/localfs/... -count=1
```

The tests need the `git` CLI (they skip without it). The credential tests start `git http-backend` behind HTTP basic auth and skip when it is not installed. `fixtures/qa/go-service` is the repository under test for the clone, branch, commit and push case.
