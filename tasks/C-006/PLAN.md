---
ticket: C-006
prompt: IMPLEMENT C-006
branch: warp/C-006-FQA-337
status: pr-open             # planning | building | verifying | pr-open | partial
updated: 2026-10-07T14:00
---
# C-006 — Git operations library and local_fs SCM

## Goal
`pkg/lib/git` wraps the git CLI behind the frozen `ports.Git` port (clone with a short-lived token, fetch, checkout, branch, add, commit with Forge trailers, push limited to `qa/*` and `feature/*`, rename-aware diff, head sha, self-commit detection) plus read helpers and a size-bounded LRU repository cache. `pkg/lib/connectors/localfs` implements `ports.Scm` (`ScmAdapter`) over a local path or `file://` URL, recording pull requests, comments and statuses as JSON under `.forge-qa/`.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestGit_AC1_CloneBranchCommitPushToBareRemote` | `go test ./pkg/lib/git/ -run AC1` | pass |
| AC-2 | `TestGit_AC2_PushToMainIsProtectedAndRunsNoGit` | `go test ./pkg/lib/git/ -run AC2` | pass |
| AC-3 | `TestGit_AC3_DiffReportsRenameAndPatchApplies` | `go test ./pkg/lib/git/ -run AC3` | pass |
| AC-4 | `TestGit_AC4_TokenCredentialFileRemovedAndNotInConfig` | `go test ./pkg/lib/git/ -run AC4` | pass |
| AC-5 | whole packages incl. `portstest.GitSuite`, `portstest.ScmSuite`, cache LRU, self commits, protected branches | `go test -tags integration ./pkg/lib/git/... ./pkg/lib/connectors/localfs/...` | pass |

## Files (inside lock units)
- `pkg/lib/git/` — client, credentials, push guard, diff, read helpers, log, repository cache, tests
- `pkg/lib/connectors/localfs/` — ScmAdapter, `.forge-qa/` records, factory, tests
- `docs/technical/connectors/git-operations-library-local-fs.md`
- `docs/technical/contracts/CONFIG-KEYS.md` — one row, `QA_REPO_CACHE_DIR` (shared append-only contract)
- `tasks/C-006/`

## Steps
- [x] 1. Plan committed
- [x] 2. `pkg/lib/git` client: runner, clone/fetch/checkout/branch/add/commit/push/diff/head/self-commit
- [x] 3. Token credential helper (0600 file, removed after), error redaction
- [x] 4. Read helpers (tree, file, blame, grep, log) and repository cache with LRU
- [x] 5. `localfs` ScmAdapter and factory
- [x] 6. Tests per AC, `portstest` suites
- [x] 7. Docs page, CONFIG-KEYS row
- [x] 8. Verify, RESULT.json, PR

## Decisions
- The git CLI does everything, including read paths. `go-git` is not added: the CLI covers the same reads, and a second git implementation in `go.mod` (outside the lock units) would add a large dependency tree for no AC.
- `ports.Git.Clone(ctx, url, dir, ref)` is the frozen shape. The ticket's `opts{depth, token}` live on the `Client` (`WithDepth`, `WithToken`) and on `CloneWith(ctx, url, dir, ref, CloneOptions)`.
- `common.ChangedFile.Status` is `renamed` (not the letter `R`); `OldPath` carries the old name. That is the frozen contract for the "status R" of AC-3.
- `main` and `master` are never pushable, even with `allowAny`. Other branches outside `qa/` and `feature/` need `allowAny`.
- Credentials never enter argv or `.git/config`: the token is written to a 0600 file in a 0700 temp dir, a one-shot `credential.helper` passed with `git -c` reads it, and the directory is removed when the command ends (also on failure).
- localfs state lives in `<repo>/.forge-qa/` (`prs/<id>.json`, `statuses/<sha>/<name>.json`); a non-bare repository gets `.forge-qa/` added to `.git/info/exclude`.
- `localfs` factory is exposed as `localfs.Registration()` for the connectors registry. The `cmd/*/wire.go` line is left to the wiring ticket: no process builds a connector registry yet.

## Blockers
None.

## Re-plans

## Verification
- `go test -count=1 -race -cover ./pkg/lib/git/... ./pkg/lib/connectors/localfs/...`: pass, 82.3 % (git), 86.8 % (localfs).
- `go test -count=1 -tags integration ./pkg/lib/git/... ./pkg/lib/connectors/localfs/...`: pass (AC-5 command).
- AC-4 two ways: a spy `git` that runs the credential helper and records argv, and a real `git-http-backend` that answers 401 without the token. Clone, Fetch, Push and a failed Clone leave the credential directory empty; the token is in no argv, `git config --list` or `.git` file.
- AC-2: the spy log is byte-identical before and after four refused pushes, so no git process ran.
- `golangci-lint run ./pkg/lib/git/... ./pkg/lib/connectors/...`, `make fmt-check vet forbidden`, `go run ./cmd/docs-check`, `go test -count=1 ./...`: pass. `gitleaks git --log-opts=origin/main..HEAD`: no leaks. `make check` frontend gates not run: this ticket touches no frontend file.

### Bugbot fix 1
Shallow cache `Acquire` of a `qa/*` or `feature/*` ref failed on a cache miss and on a hit: `--depth` clones are single-branch, so `origin/<ref>` did not exist. `Cache.prepare` now calls the new `Client.FetchRef` (branch refspec, falling back to a plain fetch for a tag or sha) when `origin/<ref>` is missing and the cache is shallow. Test: `TestCache_AC5_ShallowCacheChecksOutRequestedRefOnFirstAcquire` (fails without the fix: `invalid reference: qa/run-1`).

## Review
Changes: `pkg/lib/git` (client, credential helper, push guard, diff, read helpers, log, LRU cache), `pkg/lib/connectors/localfs` (ScmAdapter, `.forge-qa/` records, factory), technical page, one CONFIG-KEYS row.
Risks: `.forge-qa/` writers in two processes can create two records for the same open pull request pair; a killed process mid-command leaves its 0700 credential directory in the temp dir.
Follow-ups: a wiring ticket registers `localfs.Registration()` where a connectors registry is built; the Bitbucket, GitHub and GitLab connectors (C-003, C-004, C-005) push through `git.Client`.
