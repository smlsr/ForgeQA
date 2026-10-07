---
ticket: C-006
prompt: IMPLEMENT C-006
branch: warp/C-006-FQA-337
status: building            # planning | building | verifying | pr-open | partial
updated: 2026-10-07T14:00
---
# C-006 — Git operations library and local_fs SCM

## Goal
`pkg/lib/git` wraps the git CLI behind the frozen `ports.Git` port (clone with a short-lived token, fetch, checkout, branch, add, commit with Forge trailers, push limited to `qa/*` and `feature/*`, rename-aware diff, head sha, self-commit detection) plus read helpers and a size-bounded LRU repository cache. `pkg/lib/connectors/localfs` implements `ports.Scm` (`ScmAdapter`) over a local path or `file://` URL, recording pull requests, comments and statuses as JSON under `.forge-qa/`.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestGit_AC1_CloneBranchCommitPushToBareRemote` | `go test ./pkg/lib/git/ -run AC1` | todo |
| AC-2 | `TestGit_AC2_PushToMainIsProtectedAndRunsNoGit` | `go test ./pkg/lib/git/ -run AC2` | todo |
| AC-3 | `TestGit_AC3_DiffReportsRenameAndPatchApplies` | `go test ./pkg/lib/git/ -run AC3` | todo |
| AC-4 | `TestGit_AC4_TokenCredentialFileRemovedAndNotInConfig` | `go test ./pkg/lib/git/ -run AC4` | todo |
| AC-5 | whole packages incl. `portstest.GitSuite`, `portstest.ScmSuite`, cache LRU, self commits, protected branches | `go test -tags integration ./pkg/lib/git/... ./pkg/lib/connectors/localfs/...` | todo |

## Files (inside lock units)
- `pkg/lib/git/` — client, credentials, push guard, diff, read helpers, log, repository cache, tests
- `pkg/lib/connectors/localfs/` — ScmAdapter, `.forge-qa/` records, factory, tests
- `docs/technical/connectors/git-operations-library-local-fs.md`
- `docs/technical/contracts/CONFIG-KEYS.md` — one row, `QA_REPO_CACHE_DIR` (shared append-only contract)
- `tasks/C-006/`

## Steps
- [ ] 1. Plan committed
- [ ] 2. `pkg/lib/git` client: runner, clone/fetch/checkout/branch/add/commit/push/diff/head/self-commit
- [ ] 3. Token credential helper (0600 file, removed after), error redaction
- [ ] 4. Read helpers (tree, file, blame, grep, log) and repository cache with LRU
- [ ] 5. `localfs` ScmAdapter and factory
- [ ] 6. Tests per AC, `portstest` suites
- [ ] 7. Docs page, CONFIG-KEYS row
- [ ] 8. Verify, RESULT.json, PR

## Decisions
- The git CLI does everything, including read paths. `go-git` is not added: the CLI covers the same reads, and a second git implementation in `go.mod` (outside the lock units) would add a large dependency tree for no AC.
- `ports.Git.Clone(ctx, url, dir, ref)` is the frozen shape. The ticket's `opts{depth, token}` live on the `Client` (`WithDepth`, `WithToken`) and on `CloneWith(ctx, url, dir, ref, CloneOptions)`.
- `common.ChangedFile.Status` is `renamed` (not the letter `R`); `OldPath` carries the old name. That is the frozen contract for the "status R" of AC-3.
- `main` and `master` are never pushable, even with `allowAny`. Other branches outside `qa/` and `feature/` need `allowAny`.
- Credentials never enter argv or `.git/config`: the token is written to a 0600 file in a 0700 temp dir, a one-shot `credential.helper` passed with `git -c` reads it, and the directory is removed when the command ends (also on failure).
- localfs state lives in `<repo>/.forge-qa/` (`prs/<id>.json`, `statuses/<sha>/<name>.json`); a non-bare repository gets `.forge-qa/` added to `.git/info/exclude`.
- `localfs` factory is exposed as `localfs.Registration()` for the connectors registry. The `cmd/*/wire.go` line is left to the wiring ticket: no process builds a connector registry yet.

## Blockers

## Re-plans

## Verification

## Review
