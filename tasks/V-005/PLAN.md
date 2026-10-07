---
ticket: V-005
prompt: Implement V-005
branch: cursor/v-005-twoway-driver-31ef
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T02:30
---
# V-005 — twoway driver: route catalog, invocation, ports, bucket artifacts, ingestion

## Goal
`pkg/lib/voice/twoway/driver` selects a voice route from a catalog, places one twoway call inside a sandbox session (free port, unique output prefix), reads back JUnit, call ids and the registered bucket artifacts, stores them as evidence, and returns a `TwowayRunResult` with `missing[]` and an environment/product classification hint.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestDriver_AC1_voiceMockRunIngestsEverything` (integration tag) | `go test -tags integration ./pkg/lib/voice/twoway/driver/... -run AC1` | pass |
| AC-2 | `TestDriver_AC2_missingScoreIsAnEnvironmentHint` (integration tag) | `go test -tags integration ./pkg/lib/voice/twoway/driver/... -run AC2` | pass |
| AC-3 | `TestDriver_AC3_concurrentRunsUseDistinctPortsAndPrefixes` (integration tag; fake-session variants `TestDriver_AC3_overlappingRunsOfOneDriverLeaseDistinctPorts`, `TestPortAllocator_AC3_*`) | `go test -tags integration ./pkg/lib/voice/twoway/driver/... -run AC3` | pass |
| AC-4 | `TestDriver_AC4_costlyRouteNeedsAnApproval` and three more `TestDriver_AC4_*` | `go test -tags integration ./pkg/lib/voice/twoway/driver/... -run AC4` | pass |
| AC-5 | `TestCatalog_AC5_noEsRouteRendersARouteRequest` | `go test -tags integration ./pkg/lib/voice/twoway/driver/... -run AC5` | pass |
| AC-6 | `TestCatalog_AC6_*`, `TestDriver_AC6_argvGolden` (`testdata/argv.golden`), `TestPortAllocator_AC3_*`, `TestDriver_AC6_artifactsFromAGCSBucket`, `TestJUnit_AC6_*`, `TestDriver_AC6_*` hints, `TestDriver_AC4_*` | `go test -tags integration ./pkg/lib/voice/twoway/driver/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/voice/twoway/driver/` — catalog, config, ports, junit, ingestion, driver, port adapter, tests, `testdata/`.
- `docs/technical/voice/twoway-driver.md` — technical page.
- `tasks/V-005/` — plan and result.
- `images/skill-voice` — no change: the image already carries `twoway` and `gotestsum` on `PATH`; `QA_TWOWAY_BIN` is set by the worker.

## Steps
- [x] 1. Route catalog: `Route`, `Catalog`, `LoadCatalog` (voice.yaml shapes), `Select`, `NoRouteError` with rendered route request.
- [x] 2. Config from `QA_TWOWAY_BIN`, `QA_TWOWAY_BUCKET`, `QA_ALLOW_COSTLY_SKILLS`; port allocator.
- [x] 3. JUnit parser (`Have:` / `Expected:`), stdout id parser.
- [x] 4. Driver `Run`: costly gate, copy inputs, argv, exec, artifacts, evidence, result, hints.
- [x] 5. `ports.TwowayDriver` adapter.
- [x] 6. Tests per AC (integration tag for those that run the real voice-mock under the host sandbox with gotestsum) plus unit tests.
- [x] Docs: `docs/technical/voice/twoway-driver.md`.
- [x] Verify: AC commands, `go vet`, lint, forbidden, docs-check, self-review.
- [x] RESULT.json filled, PR opened.

## Decisions
- `pkg/common.TwowayRunSpec` has no listen bind, port range or run, so the driver has its own richer `RunSpec` (as the ticket lists) and `Adapter` maps the port's spec onto it.
- `Result` embeds `common.TwowayRunResult` and adds `Hints` (the human text of each environment cause) and `Evidence` (every stored `ArtifactRef`). `pkg/common` is outside my locks.
- The artifact registry is `compile.Registry` (V-004, same voice family); rows with `Required` are the sources the run needs. `APP` is virtual and skipped.
- `gotestsum` aborts on the first non-JSON line that twoway prints (`TransactionID: ...`), so the argv carries `--ignore-non-json-output-lines`; ids are parsed from the captured stdout. Verified against `fixtures/qa/voice-mock`.
- `X-ADDI-Tenant` passthrough: twoway has no header flag, so headers of the route go into the `-dest` URI as SIP URI header parameters (`sip:12345@host:5060?X-ADDI-Tenant=T`).
- voice.yaml in `examples/` carries `routes` under `e2e.twoway.routes` with `languages{source,target}`, `ciEnabled/localEnabled`, `requiresSecrets`; the spec shape is top-level `routes` with lists. `LoadCatalog` reads both.
- High cost: `Run` without `QA_ALLOW_COSTLY_SKILLS` opens a `costly_skill` approval and returns `*ApprovalRequiredError` (is `ErrApprovalRequired`, carries the approval id); the caller re-runs with `RunSpec.ApprovalID` once it is approved.
- Missing sources are those with `Required` in the registry; the hint for a source with `RequiresFeature` is exactly `route must enable qa_scoring/translation_scoring`. Tests of the template that read a missing source are reported as `error`, never `pass`, even when twoway's JUnit says pass.
- Run files live in `<WorkDir>/<run id>/` (default `.qa-voice`): `in.wav`, `<template>.json`, `e2e-report-<template>.xml` and `output_*`. The sandbox write scope must allow that directory.
- Ports are leased in-process; a lease is held until the call ends. Collisions between several worker processes are avoided by giving each its own `PortRange`.
- `portstest.TwowayDriverSuite` needs a driver that returns ids from an empty fake session; a real driver cannot, so only its empty-route case applies and is tested directly.

## Blockers
- None.

## Re-plans
<!-- none yet -->

## Verification
- `go test -tags integration -race -count=1 -cover ./pkg/lib/voice/twoway/driver/...`: ok, 45 tests, 94.9% of statements. AC-1 to AC-3 run the built `fixtures/qa/voice-mock` under `gotestsum` in the host sandbox.
- `go test -race ./pkg/lib/voice/... ./pkg/lib/ports/... ./pkg/lib/sandbox/...`: ok.
- Mutation check of AC-2: with `markUnprovable` disabled the test fails with `SCORE test Score_CallerSentiment_Range is marked passed although the SCORE object is missing`; restored, it passes.
- `make fmt-check vet forbidden`, `golangci-lint run` (with and without `-tags integration`), `go run ./cmd/docs-check`: clean. gitleaks is not installed on this VM; the diff has no secrets.
- Not run: `make check` end to end (the VM lacks the Node version the console needs, see `tasks/lessons/console--U-018--jsdom-needs-newer-node.md`); every Go step passed.
- Facts found while building: `gotestsum` v1.12 exits 3 on the mock's plain `TransactionID:` lines unless `--ignore-non-json-output-lines` is given; the mock's `voice-mock` writes artifacts next to `-out`, which is why the run directory is the default disk bucket directory.

## Review
- Diff is `pkg/lib/voice/twoway/driver`, `docs/technical/voice/twoway-driver.md` and `tasks/V-005`. `images/skill-voice` needed no change (the image already has `twoway` and `gotestsum` on `PATH`).
- No `pkg/common` change: `Result` embeds `common.TwowayRunResult`.
- The integration tests import `pkg/lib/sandbox` (host mode) to place a real process; production code only uses ports and `compile` (same voice family).
- No dead code, TODOs or commented-out code.
