---
ticket: C-006
prompt: IMPLEMENT C-006
branch: cursor/c-006-git-localfs-d955
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T02:10
---
# C-006 — Git operations library and local_fs SCM: clone, branch, commit trailers, push

## Goal
`pkg/lib/git` wraps the git CLI behind `ports.Git` (shallow clone with a short-lived credential file, branch, commit with Forge trailers, push guarded to `qa/*` and `feature/*`, rename-aware diff, self-commit check) plus a size-bounded LRU repository cache; `pkg/lib/connectors/localfs` implements `ports.Scm` over a local path or `file://` URL and records PRs, comments and statuses under `.forge-qa/`.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestGit_AC1_CloneBranchCommitPushToBareRemote` | `go test ./pkg/lib/git/ -run AC1` | todo |
| AC-2 | `TestGit_AC2_PushToMainIsRefusedBeforeAnyGitCall` | `go test ./pkg/lib/git/ -run AC2` | todo |
| AC-3 | `TestGit_AC3_DiffListsRenameAndModificationAndPatchApplies` | `go test ./pkg/lib/git/ -run AC3` | todo |
| AC-4 | `TestGit_AC4_CredentialFileIsRemovedAndNoTokenInConfig` | `go test ./pkg/lib/git/ -run AC4` | todo |
| AC-5 | `TestGit_AC5_*`, `TestLocalfs_AC5_*` (conformance, cache LRU) | `go test -tags integration ./pkg/lib/git/... ./pkg/lib/connectors/localfs/...` | todo |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/git/` — Client (ports.Git), credential file, push guard, diff, trailers, repository cache
- `pkg/lib/connectors/localfs/` — ports.Scm over a local repo, `.forge-qa/` records, `Register`
- `docs/technical/connectors/git-operations-library-local-fs.md`
- `docs/technical/contracts/CONFIG-KEYS.md` — one row for `QA_REPO_CACHE_DIR` (append-only shared file)
- `tasks/C-006/`

## Steps
- [ ] 1. Plan committed
- [ ] 2. pkg/lib/git: runner, Clone/Fetch/Checkout/CreateBranch/Add/Commit/Push/Diff/HeadSha/Log/IsSelfCommit
- [ ] 3. pkg/lib/git: repository cache with LRU by size
- [ ] 4. pkg/lib/connectors/localfs: ports.Scm + records
- [ ] 5. Tests per AC, portstest.GitSuite and portstest.ScmSuite
- [ ] Docs: technical page, CONFIG-KEYS row
- [ ] Verify: ACs, `make check` gates, self-review
- [ ] RESULT.json filled, PR opened

## Decisions
- The git CLI does everything. The ticket allows go-git for read paths; reads here are one `git` call each and the CLI gives rename detection, blame and trailers for free, so go-git (a large dependency tree) is not added.
- `ports.Git` has fixed signatures, so token, depth and `AllowAny` are per-client defaults (`Config`) and per-call (`Options` via `CloneOpts`, `FetchOpts`, `PushOpts`).
- Commit author is `Forge QA <forge-qa@forge-qa.invalid>`; trailers are written in the order Forge-Ticket, Forge-QA-Pass, Forge-Skill, then the rest sorted.
- `ChangedFile.Status` is the port's word (`renamed`), not the letter `R` from AC-3: the frozen port documents `added, modified, deleted, renamed`.
- `main` and `master` are refused even with `AllowAny` ("never main/master"); `AllowAny` only lifts the `qa/` / `feature/` prefix rule. The error wraps `ports.ErrPolicyDenied`.
- A URL that carries credentials is rejected (`ports.ErrInvalid`); tokens only travel in a 0600 `credential.helper=store` file in a 0700 temp dir that is removed when the command ends. The helper is set with top-level `git -c`, so it is never written to the clone's config.
- `CreateBranch` on an existing branch is `ports.ErrConflict`; localfs `CreateBranch` leaves an existing branch as is (port contract).
- localfs `OpenPR` creates the head branch from base when it is missing (ticket text), and returns the open record for the same head/base pair.
- Cache size limit is a constructor argument (default 5 GiB); the only new config key is `QA_REPO_CACHE_DIR`.
- No `cmd/*/wire.go` line: those registries hold ports, not connector kinds, and no connector registry is wired in a `cmd` yet. `localfs.Register(*connectors.Registry)` is the one-line hook for it.

## Blockers
none

## Re-plans

## Verification

## Review
