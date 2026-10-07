---
ticket: C-006
prompt: IMPLEMENT C-006
branch: cursor/c-006-git-localfs-d955
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T02:10
---
# C-006 — Git operations library and local_fs SCM: clone, branch, commit trailers, push

## Goal
`pkg/lib/git` wraps the git CLI behind `ports.Git` (shallow clone with a short-lived credential file, branch, commit with Forge trailers, push guarded to `qa/*` and `feature/*`, rename-aware diff, self-commit check) plus a size-bounded LRU repository cache; `pkg/lib/connectors/localfs` implements `ports.Scm` over a local path or `file://` URL and records PRs, comments and statuses under `.forge-qa/`.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestGit_AC1_CloneBranchCommitPushToBareRemote` | `go test ./pkg/lib/git/ -run AC1` | pass |
| AC-2 | `TestGit_AC2_PushToMainIsRefusedBeforeAnyGitCall` | `go test ./pkg/lib/git/ -run AC2` | pass |
| AC-3 | `TestGit_AC3_DiffListsRenameAndModificationAndPatchApplies` | `go test ./pkg/lib/git/ -run AC3` | pass |
| AC-4 | `TestGit_AC4_CredentialFileIsRemovedAndNoTokenInConfig` | `go test ./pkg/lib/git/ -run AC4` | pass |
| AC-5 | `TestGit_AC5_*`, `TestLocalfs_AC5_*` (port suites, self commit, cache LRU, SCM conformance) | `go test -tags integration ./pkg/lib/git/... ./pkg/lib/connectors/localfs/...` | pass |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/git/` — Client (ports.Git), credential file, push guard, diff, trailers, repository cache
- `pkg/lib/connectors/localfs/` — ports.Scm over a local repo, `.forge-qa/` records, `Register`
- `docs/technical/connectors/git-operations-library-local-fs.md`
- `docs/technical/contracts/CONFIG-KEYS.md` — one row for `QA_REPO_CACHE_DIR` (append-only shared file)
- `tasks/C-006/`

## Steps
- [x] 1. Plan committed
- [x] 2. pkg/lib/git: runner, Clone/Fetch/Checkout/CreateBranch/Add/Commit/Push/Diff/HeadSha/Log/IsSelfCommit
- [x] 3. pkg/lib/git: repository cache with LRU by size
- [x] 4. pkg/lib/connectors/localfs: ports.Scm + records
- [x] 5. Tests per AC, portstest.GitSuite and portstest.ScmSuite
- [x] Docs: technical page, CONFIG-KEYS row
- [x] Verify: ACs, `make check` gates, self-review
- [x] RESULT.json filled, PR opened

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
- `make check` frontend gates and gitleaks are not installed on this runner (Node < 22.22.2, no gitleaks binary); this ticket touches no frontend file and its test strings are synthetic.
- `make docs-check` passes its own checks (`docs-check: ok`) but the site build step needs Docker, which is absent here; the same step fails on `main`.
- Credential tests need `git http-backend`; they skip where it is missing.

## Re-plans

## Verification
- `go test -race -count=1 ./pkg/lib/git/... ./pkg/lib/connectors/localfs/...`: pass; with `-tags integration`: pass (no test is tagged: every test needs only the git CLI). Combined statement coverage 84.7 %.
- AC-4 test fails when the credential directory is not removed (mutation check: `remove()` made a no-op, both AC4 tests reported the leftover `qa-git-cred-*` directories), and it proves the helper was used: the HTTP server saw a 0600 credential file during every authenticated request.
- AC-2 test runs git through a spy script and asserts the script was never started for refused pushes.
- `make fmt-check vet lint forbidden`: pass. `go test` over every package outside `FORGEQA/` and `fixtures/`: pass.

## Review
Changes: `pkg/lib/git` (Client for `ports.Git`, credential file, push guard, trailers, diff, read helpers, repository cache), `pkg/lib/connectors/localfs` (`ports.Scm`, `.forge-qa/` records, `Register`), technical page, `QA_REPO_CACHE_DIR` row in CONFIG-KEYS.
Risks: the cache is owned by one process (no cross-process lock); `ChangedFile.Status` says `renamed`, not `R`; `main`/`master` can never be pushed through this package, even with `AllowAny`.
Follow-ups: the sandbox clone step and the promotion flow switch to `git.Client`/`git.Cache`; `cmd/*/wire.go` gets one `localfs.Register` line when a connector registry is wired there.
Lessons: none (no correction came in).
