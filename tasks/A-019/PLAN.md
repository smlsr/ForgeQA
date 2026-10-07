---
ticket: A-019
prompt: Implement A-019
branch: warp/A-019-FQA-327
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:00
---
# A-019 — Repository API: tree, file, blame, PRs, search, propose test-path patch

## Goal
`cmd/qa-api/handlers/repo` serves `GET /v1/repo/tree|file|blame|prs|pr/{id}|search` and `POST /v1/repo/propose`. Reads are cached 60 s per (tenant, project, repo, ref, path); a propose is refused with 422 `outside_write_scope` naming the first path the policy denies, before any branch exists.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestRepo_AC1_treeAndFileOverLocalFS` | `go test ./cmd/qa-api/handlers/repo/ -run Repo_AC1` | pass |
| AC-2 | `TestRepo_AC2_proposeOutsideScopeIsRefused` | `go test ./cmd/qa-api/handlers/repo/ -run Repo_AC2` | pass |
| AC-3 | `TestRepo_AC3_proposeOpensPRWithTrailer` | `go test ./cmd/qa-api/handlers/repo/ -run Repo_AC3` | pass |
| AC-4 | `TestRepo_AC4_largeFileTruncatedAndBinaryFlagged` | `go test ./cmd/qa-api/handlers/repo/ -run Repo_AC4` | pass |
| AC-5 | `TestRepo_AC5_*` (tree/file/blame/prs/pr/search/propose/scope) | `go test ./cmd/qa-api/... -run Repo` | pass |

## Files
- `cmd/qa-api/handlers/repo/` (handlers, cache, glob, language guess, tests).
- Append-only: `cmd/qa-api/routes.go` (one `repo.Mount` line and a `Repos` field in `routeDeps`), `pkg/lib/auth/routes.go` (seven route lines).
- `docs/technical/api/repository-api.md`, `tasks/A-019/`.

## Steps
- [x] 1. Plan.
- [x] 2. Handlers, cache, masking, propose.
- [x] 3. Tests per AC against a local-folder `ports.Scm` and `fakes.Scm`.
- [x] 4. Route registration + route table lines.
- [x] 5. Docs, RESULT.json, verification.

## Decisions
- `pkg/lib/repo` (C-010) is not on `main`. The handler package declares the small interfaces it consumes (`Resolver`, `Writer`, `Searcher`, `PRMeta`) and builds on `ports.Scm` and `ports.Policy`. C-010 satisfies `Resolver`. Until a resolver is wired, every route answers 503 `repo_unavailable`.
- `ports.Scm` has no "commit files" method, so `Writer.Commit` carries it. The handler does the policy check, `Scm.CreateBranch`, `Writer.Commit`, `Scm.OpenPR`, in that order.
- `fixtures/qa/go-service` has no `cmd/` folder, so AC-1 builds a temp folder with `cmd/` subfolders and a `go.mod` and serves it through a test-only local-folder `ports.Scm`.
- Masking: built-in globs `.env`, `.env.*`, `*.pem` plus `Repo.MaskGlobs` (config `repo.maskGlobs`); a masked file returns `[redacted by policy]`, and masked paths never appear in search hits.
- A path that is not clean and relative (`..`, absolute, backslash) in a propose is treated as outside the write scope.
- Propose is `qa` role and above; reads are viewer and above.

## Blockers
- C-010 `pkg/lib/repo` and the local_fs `Scm` adapter are not on `main`; built against the ports and a test fake.

## Re-plans
<!-- none yet -->

## Verification
- AC-1..AC-5: `go test -count=1 -race -v ./cmd/qa-api/handlers/repo/` pass (20 tests, 89% statement coverage); `go test ./cmd/qa-api/... -run Repo` pass.
- `go test -count=1 ./cmd/qa-api/... ./pkg/lib/auth/...` pass: the router test confirms every new route has a line in `auth.Routes`.
- `make fmt-check vet forbidden`, `golangci-lint run ./cmd/qa-api/... ./pkg/lib/auth/...`, `go run ./cmd/docs-check`, `gitleaks dir` on the handler package: clean.
- Not run: full `make check` (MkDocs build needs Docker, absent on the VM, same as P-018).
- Behaviour diff vs `origin/main`: `/v1/repo/*` was 404 and now answers (503 `repo_unavailable` until a resolver is wired).

## Review
Adds one handler package, one field on `routeDeps`, and seven route lines. Risks: the resolver, `Writer`, `Searcher` and `PRMeta` have no production implementation until C-010 lands, so the routes answer 503 in a real process; `router.go` does not yet pass a resolver into `routeDeps` (C-010 adds that one line). The cache is per process, so two replicas can show 60 s of different data.
