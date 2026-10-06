---
ticket: P-018
prompt: Implement P-018
branch: warp/P-018-FQA-238
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T19:00
---
# P-018 — Ports: every engine/adapter interface + in-memory fakes + conformance suites

## Goal
`pkg/lib/ports` freezes every engine and adapter interface listed in `docs/technical/contracts/PORTS.md`, `ports/fakes` gives each one a deterministic in-memory fake, `ports/portstest` gives each one a conformance suite, and the three composition roots build `ports.Deps` from registered constructors (fakes only when `QA_ENV=dev`).

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestPorts_AC1_everyListedPortHasGodoc`, `TestPorts_AC1_methodsMatchContract`, `TestPorts_AC1_extraPortFails`, `TestPorts_AC1_missingPortFails` | `go vet ./pkg/lib/ports/... && go test ./pkg/lib/ports/ -run AC1` | todo |
| AC-2 | `TestFakes_AC2_conformance/<port>` (one per port) | `go test ./pkg/lib/ports/fakes/... -run AC2` | todo |
| AC-3 | `TestPortstest_AC3_trackerSuiteCatchesDuplicateComment` | `go test ./pkg/lib/ports/portstest/... -run AC3` | todo |
| AC-4 | `TestWire_AC4_devFallsBackToFake`, `TestWire_AC4_prodWithoutImplementationFails` (in `cmd/qa-worker`, `pkg/lib/ports/wiring`) | `go test ./cmd/qa-worker/... ./pkg/lib/ports/wiring/... -run AC4` | todo |
| AC-5 | `TestPorts_AC5_importsOnlyCommonAndStdlib` + `make check` | `go test ./pkg/lib/ports/... && make check` | todo |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/ports/` — one interface file per port, `Deps`, `Kind`, `Registry`, errors, doc.
- `pkg/lib/ports/fakes/` — one in-memory fake per port, concurrency-safe, call recording, scripted replies and failures.
- `pkg/lib/ports/portstest/` — one `<Port>Suite(t, newPort)` per port plus a `Recorder` so a suite's failure can itself be asserted.
- `pkg/lib/ports/wiring/` — `Build`: registry + `QA_PORT_<KIND>` selection, fakes in dev, startup error otherwise.
- `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`, `cmd/qa-poller/wire.go` (+ `wire_test.go` beside each).
- `docs/technical/contracts/PORTS.md` (live copy of the seeded contract; adds the conformance-suite column), `docs/technical/platform/ports.md`.
- `pkg/common/port_types.go` — request/result structs the ports need that P-003 did not define (the What allows it).
- `tasks/P-018/`.

## Steps
- [x] 1. Plan, contract file on the branch.
- [ ] 2. `pkg/common/port_types.go`.
- [ ] 3. Interfaces (`pkg/lib/ports/*.go`), `Deps`, `Registry`, AC-1 test.
- [ ] 4. `portstest` harness + suites.
- [ ] 5. Fakes; AC-2 table test.
- [ ] 6. `wiring.Build` and the three `wire.go`; AC-4 tests.
- [ ] 7. Docs (`PORTS.md` column, `ports.md`), AC-5 import test.
- [ ] Verify: every AC command, `make check`, self-review.
- [ ] RESULT.json filled, PR opened.

## Decisions
- Spec pack contracts (`docs/technical/contracts/`) were seeded by bootstrap but never committed to `main`; the AC-1 test needs `PORTS.md`, so this PR adds it (identical to `FORGEQA/spec/PORTS.md`, plus one column naming each suite).
- Method names in the `PORTS.md` table are the contract: the AC-1 test fails when an interface method is missing from or extra to its table cell.
- The ports tree (`ports`, `fakes`, `portstest`, `wiring`) imports only stdlib, `pkg/common` and itself. The `port_using_fake` warning therefore goes through a `func(event string, fields map[string]string)` hook; the `cmd/*/wire.go` files adapt zerolog to it.
- Implementation choice per port: `QA_PORT_<KIND>` names a registered implementation; unset with exactly one registered uses it; unset with several is a startup error (per-project adapters such as several trackers are resolved later by the connector registry, not by `Deps`).
- `QA_ENV` unset counts as not-dev (fail closed). Only `dev` and `test` may fall back to fakes. Outside dev a process fails only for ports it declares required in its `wire.go`; other unimplemented ports stay nil.
- `cmd/qa-worker` and `cmd/qa-poller` get no `main.go` (W-001 and C-007 own it). Their `wire.go` compiles and is tested, but `go build ./...` reports a missing `main` for those two directories until those tickets land; `make check`, `go vet` and `go test` are unaffected.
- Port methods take structs from `pkg/common`; where the ticket text and the table name only the argument list, a struct groups the arguments after the first when there are more than three.

## Blockers
- None.

## Re-plans
<!-- none yet -->

## Verification
<!-- filled before the PR -->

## Review
<!-- filled before the PR -->
