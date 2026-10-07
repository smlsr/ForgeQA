---
title: Git operations library and local_fs SCM
ticket: C-006
audience: technical
related: [C-001, P-018, C-003, C-004, C-005]
updated: 2026-10-07
---
# Git operations library and local_fs SCM

Two packages let FORGE-QA work with a repository without a hosting service.

- `pkg/lib/git` runs the git CLI for the pipeline: shallow clones that authenticate with a short-lived token, branches, commits that carry the Forge trailers, pushes limited to `qa/*` and `feature/*`, rename-aware diffs and self-commit detection. It also keeps a size-bounded cache of clones. `git.Client` implements the frozen `ports.Git` port.
- `pkg/lib/connectors/localfs` is the `local_fs` source-control connector: a `ports.Scm` (`ScmAdapter`) over a local path or `file://` URL. Fixtures under `fixtures/qa/*`, air-gapped projects, the sandbox clone step and the promotion flow use it.

Pushing a commit goes through the git port, never through the SCM adapter. The SCM adapter reads files, blame and diffs, and for `local_fs` it also records pull requests, comments and statuses.

## How it works

```mermaid
sequenceDiagram
  participant S as stage
  participant C as git.Client
  participant D as credential dir (0700)
  participant G as git CLI
  participant R as remote
  S->>C: Clone(url, dir, ref)  [token set]
  C->>D: write token file (0600)
  C->>G: git -c credential.helper=!read-file clone
  G->>R: authenticated request
  G-->>C: exit status
  C->>D: remove directory (always)
  S->>C: CreateBranch, Add, Commit(message, trailers)
  S->>C: Push(origin, qa/HOS-77/pass1)
  alt main, master, or outside qa/ and feature/ without allowAny
    C-->>S: ErrProtectedBranch, no git process started
  else
    C->>D: write token file
    C->>G: git push origin refs/heads/b:refs/heads/b
    C->>D: remove directory
  end
```

1. **Run.** Every call is one `git` process. Each gets `core.hooksPath=/dev/null` (a repository under test cannot run hooks), `protocol.ext.allow=never`, `GIT_TERMINAL_PROMPT=0` and a C locale. Arguments that come from callers are validated first: a revision, URL, remote or branch that starts with `-` is `ports.ErrInvalid`, and a URL that carries a password is refused.
2. **Token.** `WithToken` (or `CloneOptions.Token`) is written to `forge-qa-git-cred-*/token` (directory 0700, file 0600) under `WithTempDir`. A one-shot credential helper passed with `git -c` reads that file, so the token is not in an argument list, in the environment, or in `.git/config`. The directory is removed when the command ends, on success and on failure. Git's stderr has the token replaced by `***` before it becomes an error.
3. **Clone.** `Clone(ctx, url, dir, ref)` accepts a branch, a tag or a full commit sha. `WithDepth` makes it shallow; for a sha in a shallow clone the commit is fetched at that depth and checked out detached.
4. **Commit.** The author and committer are `Forge QA <forge-qa@forge-qa.local>` unless `WithAuthor` says otherwise. The trailer block follows the message after a blank line, in the order `Forge-Ticket`, `Forge-QA-Pass`, `Forge-Skill`, then other keys sorted. Nothing staged is `ports.ErrNothingToCommit`.
5. **Push.** `qa/*` and `feature/*` pass. `main` and `master` (any case, also as `refs/heads/main`) are never pushable, not even with `WithAllowAny`. Any other branch is `ErrProtectedBranch` unless `WithAllowAny(true)`. The refspec is explicit (`refs/heads/b:refs/heads/b`) and never forced.
6. **Diff.** `Diff(base, head)` returns the unified patch (with binary hunks, so `git apply --check` accepts it) and the changed paths with rename detection. A rename is one entry with `Status: renamed` and `OldPath` set; the other statuses are `added`, `modified` and `deleted`.
7. **Self commits.** `IsSelfCommit` is true when the commit has a `Forge-QA-Pass` trailer. The poller uses it to ignore the push webhook of a commit FORGE-QA made itself.

Every operation that works on a working tree requires `dir` to be the root of a non-bare repository; a subdirectory of a repository or a missing directory is refused so a command never lands in the wrong repository.

### Repository cache

`git.NewCache(client, dir)` keeps one clone per project and repository under `dir/<project>/<hash of url>`.

- `Acquire(ctx, project, url, ref)` clones on first use, fetches and resets afterwards, checks out `ref` (a remote branch name is checked out at `origin/<ref>`; a shallow cache, `WithCloneDepth > 0`, first fetches a branch, tag or commit it does not hold yet with `Client.FetchRef`) and returns a `Checkout`. The caller must `Release` it. A held clone is exclusive: a second `Acquire` of the same repository waits for the release or for its context.
- `Refresh` fetches without handing anything out, for a webhook or a poll that saw new commits.
- After every `Release` the cache evicts the least recently used clones until the directory fits `WithMaxBytes` (default 2 GiB). A held clone is never evicted. Last use is stored in a `<hash>.json` file beside the clone, so the order survives a restart.

### local_fs adapter

`localfs.New(ctx, location)` accepts an absolute or relative path or a `file://` URL (host empty or `localhost`) that is the root of a git repository, bare or not. `localfs.Registration()` binds it to the `local_fs` connector kind; the config is `{"path": "..."}`.

| `ports.Scm` method | Behaviour |
|---|---|
| `ListFiles`, `GetFile`, `Blame`, `Diff`, `Search` | read through git without touching the working tree. A missing ref or path is `ports.ErrNotFound`; a path with `..` is `ports.ErrInvalid`. `Search` is a case-insensitive literal search of text files at `HEAD`. |
| `CreateBranch(name, from)` | creates the branch if it does not exist and leaves an existing one alone. |
| `OpenPR(head, base, title, body)` | the base must be a branch. A missing head branch is created at base. The open pull request for the same pair is returned instead of a second one. |
| `ListPRs`, `GetPR` | read the records; `headSha` is the branch's current commit. |
| `UpsertPRComment(pr, marker, body)` | the same marker replaces the body and keeps the comment id. |
| `SetStatus(sha, name, state, url, desc)` | the same name on the same sha replaces the status. |
| `WebhookVerify` | always `localfs.ErrWebhookUnsupported`; the poller reads the repository. |
| `Probe` | opens the repository. |

## Interfaces

`ports.Git` is implemented by `git.Client`. Beyond the port, `Client` offers `CloneWith`, `Log`, `Reset`, `RevParse`, `EnsureBranch`, `HasBranch`, `ListTree`, `ShowFile`, `Blame`, `Grep` and `IsBare`. The read helpers work on bare repositories.

| Option | Effect |
|---|---|
| `WithBinary(path)` | git executable, default `git` |
| `WithAuthor(name, email)` | identity of commits |
| `WithDepth(n)` | shallow clones |
| `WithToken(token)`, `WithTokenUser(user)` | credential for http(s) remotes, user defaults to `x-access-token` |
| `WithAllowAny(true)` | `Push` may write branches outside `qa/` and `feature/` |
| `WithTempDir(dir)` | where credential directories are created |
| `WithEnv(...)` | extra environment for every process |

## Data

`local_fs` records live in `.forge-qa/` of the repository so a fixture can assert them:

```text
.forge-qa/prs/<id>.json                       id, title, body, head, base, headSha, state, url, createdAt, comments[]
.forge-qa/statuses/<sha>/<escaped name>.json  sha, name, state, url, description, updatedAt
```

Pull request ids are 1, 2, 3 and so on. Files are written atomically and an id is claimed with `O_EXCL`, so two processes never share one. In a non-bare repository `.forge-qa/` is added to `.git/info/exclude`, so it never shows in `git status`. The records are not meant for concurrent writers in different processes: two simultaneous `OpenPR` calls for the same pair in two processes can both create a record.

## Config keys

| key | default | meaning |
|---|---|---|
| `QA_REPO_CACHE_DIR` | `$TMPDIR/forge-qa-repo-cache` | directory of the repository cache (`git.CacheDirFromEnv`) |

The cache size limit and clone depth are options (`WithMaxBytes`, `WithCloneDepth`), not keys.

## Failure modes

| Symptom | Cause | What happens |
|---|---|---|
| `ErrProtectedBranch` | push of `main`, `master`, or a branch outside `qa/` and `feature/` | nothing is sent; the process is not started |
| `ports.ErrInvalid` | option-like or empty argument, password in a URL, `..` in a path, a subdirectory instead of the repository root | refused before any git process |
| `ports.ErrNothingToCommit` | `Commit` with nothing staged | no commit |
| `ports.ErrConflict` | `CreateBranch` of an existing branch | branch untouched |
| `*git.Error` | git exited non-zero | carries the exit code and git's stderr with the token masked |
| `ports.ErrNotFound` | unknown revision, path or pull request, or a directory that is not a repository | read helpers and `local_fs` |
| the token left behind | cannot happen on a normal exit; if the process is killed mid-command the 0700 directory stays in the temp dir | clean it with the temp dir |

## Observability

Each git process logs one `git_exec` (or `git_exec_failed`) line at debug level with `module=git`, the operation name, `duration_ms` and the exit code. The request fields come from the context logger (`log.FromCtx`). Arguments and output are not logged, so a token, a URL or file content never reaches the log. The cache logs `repo_cache_hit` and `repo_cache_miss`.

## How to run

```bash
go test ./pkg/lib/git/... ./pkg/lib/connectors/localfs/...
go test -tags integration ./pkg/lib/git/... ./pkg/lib/connectors/localfs/...
```

The tests need only the `git` CLI. The http token test also uses `/usr/lib/git-core/git-http-backend` and is skipped when it is missing; the same checks run against a spy `git` in `TestGit_AC4_TokenCredentialFileRemovedAndNotInConfig`.

Use it from code:

```go
g := git.New(git.WithDepth(1), git.WithToken(token))
err := g.Clone(ctx, "https://git.example/org/repo.git", dir, "main")
_ = g.CreateBranch(ctx, dir, "qa/HOS-77/pass1")
_ = g.Add(ctx, dir, "tests/a_test.go")
sha, _ := g.Commit(ctx, dir, "QA: add tests", map[string]string{git.TrailerTicket: "HOS-77", git.TrailerPass: "1"})
err = g.Push(ctx, dir, "origin", "qa/HOS-77/pass1")
```
