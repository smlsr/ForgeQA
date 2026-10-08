---
ticket: W-024
prompt: Implement W-024
branch: warp/W-024-FQA-254
status: pr-open
updated: 2026-10-07T00:40
---
# W-024 — Memory engine: entries, injection budget, learning, render, import, repo sync

## Goal
`pkg/lib/memory` implements `ports.Memory` on a `Store`: budgeted priority `View`, deduplicating `Propose`, `Confirm/Reject/Add/Retire/MarkStale`, learning hooks, `Render`, `Import`, onboarding import, and repo sync (`SyncFromRepo`, `PushToRepo`), with a 30 s per-project cache invalidated by `com.forgeqa.memory.confirmed`.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestMemory_AC1_ViewBudgetAndPriority` | `go test ./pkg/lib/memory/...` | pass |
| AC-2 | `TestMemory_AC2_ProposeDedupe` | same | pass |
| AC-3 | `TestMemory_AC3_StaleAndConfirmRestores` | same | pass |
| AC-4 | `TestMemory_AC4_ImportAndRender` | same | pass |
| AC-5 | `TestMemory_AC5_PushToRepoOpensPROnlyForMemoryFile` | same | pass |
| AC-6 | whole package, `-race`, plus `portstest.MemorySuite` against the engine | `go test ./pkg/lib/memory/...` | pass |

## Files (all inside the lock units)
- `pkg/lib/memory/*.go`, `pkg/lib/memory/testdata/MEMORY.md` (copy of `FORGEQA/examples/.forge/qa/MEMORY.md`; `examples/` is not in the lock).
- `docs/technical/worker/memory-engine.md`
- `tasks/W-024/`

## Steps
- [x] 1. Types, `Store`, `MemStore`, text helpers (normalise, similarity, tokens).
- [x] 2. `Engine`: View, Propose, Confirm/Reject/Add/Retire/MarkStale, cache, bus.
- [x] 3. Learning hooks and failure strikes.
- [x] 4. Render, Import, onboarding import.
- [x] 5. Repo sync: SyncFromRepo, HandleScmEvent, PushToRepo.
- [x] 6. Tests per AC + conformance.
- [x] 7. Technical page.
- [x] 8. Verify and RESULT.json.

## Decisions
- Ticket beats the port where they differ: View always injects build_run, test_commands, do_not; the conformance suite runs through a wrapper that filters those for the one case that names glossary alone.
- Port `MarkStale` is immediate; two-failing-runs staleness is `FactFailed`/`TestCommandFailed`.
- +0.2 confidence counts independent sightings (different run id or file); AC-2 = run-1, run-1, run-2 -> 0.7.
- `RepoWriter` is a package interface because `ports.Scm` cannot write file content.
- One sync branch `forge-qa/memory-sync` so confirmations update one PR; guarded by `Scm.Diff` (C-006).
- Full list in RESULT.json assumptions.

## Blockers
- No GORM-backed `Store` and no registration in `cmd/qa-worker/wire.go`: both are outside the lock units.

## Re-plans
<!-- none -->

## Verification
- `go test ./pkg/lib/memory/... -race -count=1 -cover`: ok, 95.1%.
- `golangci-lint run ./pkg/lib/memory/...`, `make fmt-check vet forbidden`, `go run ./cmd/docs-check`: clean.

## Review
Self-review: only files in the lock units; no entry bodies in logs; no map-order dependence in View or Render; failures of the repository after a confirmation are logged and do not undo it. Follow-ups: GORM Store, RepoWriter connector, wiring (other tickets).
