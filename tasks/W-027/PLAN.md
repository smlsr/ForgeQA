---
ticket: W-027
prompt: Implement W-027
branch: warp/W-027-FQA-255
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:50
---
# W-027 — Library engine: registration, fingerprints, approval, stats, retire, search

## Goal
`pkg/lib/library` registers every authored asset with a fingerprint and provenance, versions it when the content changes, approves it after repeated clean passes, retires it after repeated failures (with a known_flakes proposal when flaky), takes the human decisions of A-006 with audit, and ranks assets against an acceptance criterion by `qa-embed` similarity with a trigram fallback.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestLibrary_AC1_registerCreatesVersionedCandidate` (+ `newVersionReturnsToCandidate`, `registerValidates`, `objectKeyAssetIsFingerprintedFromTheObject`, `publishFailureKeepsTheStoredAsset`) | `go test ./pkg/lib/library/... -run AC1` | pass |
| AC-2 | `TestLibrary_AC2_twoCleanPassesApproveAutomatically` (+ flaky/failed runs, config thresholds, skipped, unknown id) | `go test ./pkg/lib/library/... -run AC2` | pass |
| AC-3 | `TestLibrary_AC3_threeFailuresRetireAndProposeAKnownFlake` (+ no proposal without a flaky failure, a pass breaks the streak, proposal failure) | `go test ./pkg/lib/library/... -run AC3` | pass |
| AC-4 | `TestLibrary_AC4_searchRanksTheRetentionAssetFirst`, `TestLibrary_AC4_forReuseReturnsApprovedBeforeCandidates` (+ vector cache, non-reusable) | `go test ./pkg/lib/library/... -run AC4` | pass |
| AC-5 | `go test ./pkg/lib/library/...`: normalization, auto-approve, retire, ranking, fallback (`TestLibrary_AC5_*`), port conformance | `go test ./pkg/lib/library/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/library/` — `doc.go`, `types.go`, `fingerprint.go`, `library.go`, `search.go`, `port.go`, `memstore.go`, tests.
- `docs/technical/worker/library-engine.md`
- `tasks/W-027/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan.
- [x] 2. Types, `Store` seam, `MemStore`, fingerprinting.
- [x] 3. Register (versions, supersedes, event), RecordResult (stats, auto-approve, retire, known_flakes), Approve/Retire/Reinstate with audit.
- [x] 4. Search and ForReuse (embedding, trigram fallback, filters, matchedOn), `ports.Library` adapter.
- [x] 5. Tests per AC; port conformance suite.
- [x] 6. Docs page.
- [x] 7. Verify: AC commands, fmt/vet/lint/forbidden, gitleaks, docs-check, full `go test -race ./pkg/...`.

## Decisions
- **Store seam, no GORM store.** The ticket's lock units are `pkg/lib/library` only. The engine talks to a package `Store` interface (like W-012's); `MemStore` ships for tests. The database `Store` is wired where the worker is assembled. It keeps the streaks and the search document in the existing `stats` and `provenance` JSONB columns under extra keys, so no migration and no API schema change.
- **Streaks are engine state.** `common.AssetStats` has no consecutive-failure counter, and changing it is outside the locks. `Record.Streak` carries `CleanPasses`, `Fails`, `FlakyFail`.
- **"Passed in 2 later runs and is not flaky"** is read as 2 passes in a row, neither classified flaky. A flaky pass or a failure restarts the count.
- **"3 consecutive fails"** counts `fail` and `error`; a pass resets; `skipped` is ignored. The known_flakes proposal is made when any failure of the run was flaky.
- **A new version resets the asset** to candidate with stats cleared; changed content has not passed anything.
- **Reinstate** returns a retired asset to candidate (not approved) with streaks cleared. Reason required for Retire and Reinstate.
- **Audit first.** A human decision writes its audit row before the save so no change is stored without a trace; the audit port is package-local (`Auditor`) since `pkg/lib/ports` has none.
- **Search document** = name + criteria texts + first 2 KB of normalized text, stored at register time (the repository and object store are not read at search time).
- **Areas** are slugs matched against the asset path (prefix or segment); assets carry no area column.
- **Mock embedder.** `fakes.Models.Embed` hashes text to a vector, which has no similarity meaning; the tests use a bag-of-words embedder to satisfy "with the mock embedder".
- Port adapter (`Library.Port()`) keeps `ports.Library` consumers working: precomputed fingerprint on Register, approved-only ForReuse.
- Bus actors are user ids: the bus masks e-mail addresses.

## Blockers
- None. The DB-backed `Store` and the A-006 handlers that call `Approve/Retire/Reinstate` belong to other tickets.

## Re-plans
<!-- none -->

## Verification
- `go test ./pkg/lib/library/... -run AC1|AC2|AC3|AC4` and the full package: pass, `-race`, coverage 90.7 percent.
- Mutation spot checks: auto-approve default 1 fails 7 tests; reversed ranking fails 3.
- `make fmt-check vet forbidden` exit 0; `golangci-lint run ./pkg/lib/library/...` clean; `go run ./cmd/docs-check` ok; gitleaks no leaks in the added paths; `go test -race -count=1 ./pkg/...` pass.
- Behaviour diff vs `origin/main`: none; the package and page are new. `make check` runs MkDocs through Docker and the frontend gates, which this ticket does not touch.

## Review
Self-review of the full diff: inside lock units, errors wrapped with sentinels, no content in events or audit rows, no dead code.
