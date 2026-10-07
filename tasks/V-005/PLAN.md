---
ticket: V-005
prompt: Implement V-005
branch: warp/V-005-FQA-264
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:20
---
# V-005 — twoway driver: route catalog, invocation, ports, bucket artifacts, ingestion

## Goal
`pkg/lib/voice/twoway/driver` selects a route from the catalog, runs a compiled template through `gotestsum` and the twoway CLI in a sandbox session on a free port with a unique output prefix, downloads the bucket artifacts, stores the evidence, parses JUnit into native results and reports what is missing. It adapts `ports.TwowayDriver`.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestIntegration_AC1_voiceMockRunReturnsIdsJUnitAndArtifacts`, `TestDriver_AC1_runStoresIdsNativeResultsAndArtifacts` | `go test -tags integration ./pkg/lib/voice/twoway/driver/... -run AC1` | pass |
| AC-2 | `TestIntegration_AC2_voiceMockWithoutScoreIsAnEnvironmentProblem`, `TestDriver_AC2_missingScoreIsAnEnvironmentProblem` | `... -run AC2` | pass |
| AC-3 | `TestIntegration_AC3_concurrentVoiceMockRunsDoNotCollide`, `TestDriver_AC3_concurrentRunsUseDistinctPortsAndPrefixes` | `... -run AC3` | pass |
| AC-4 | `TestDriver_AC4_costlyRouteNeedsAnApproval` (+2 edge tests) | `... -run AC4` | pass |
| AC-5 | `TestCatalog_AC5_noEsRouteReturnsErrNoRouteWithARouteRequest` (+1) | `... -run AC5` | pass |
| AC-6 | `TestCatalog_AC6_*`, `TestDriver_AC6_*`, `TestPortPool_AC6_*`, `TestJUnit_AC6_*`, `TestPort_AC6_*`, `TestConfig_AC6_*` | `go test -tags integration ./pkg/lib/voice/twoway/driver/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/voice/twoway/driver/`: `doc.go`, `config.go`, `catalog.go`, `portpool.go`, `junit.go`, `driver.go`, `port.go`, tests, `testdata/argv.golden`, `testdata/twowaywrap/main.go`.
- `images/skill-voice/Dockerfile`: `QA_TWOWAY_BIN` set to the image's twoway.
- `docs/technical/voice/twoway-driver.md`, `tasks/V-005/`.

## Steps
- [x] 1. Plan.
- [x] 2. Config, route catalog (voice.yaml seeding, Select, route request).
- [x] 3. Port pool, JUnit parser.
- [x] 4. Driver.Run (cost gate, staging, exec, ids, artifacts, evidence, classification), port adapter.
- [x] 5. Unit tests with fakes, integration tests with gotestsum and fixtures/qa/voice-mock.
- [x] 6. Technical page, Dockerfile env.
- [x] 7. Verify, RESULT.json, PR.

## Decisions
- `pkg/common` is outside my locks: `common.TwowayRunSpec` has no listen bind or port range, and `common.TwowayRunResult` has no hints. The driver has its own `RunSpec` (route row, bind, range, approval id) and `RunResult` (embeds the port result, adds `Hints`, `Native`, `Evidence`, `Argv`); `Port` adapts the port types.
- `Route` embeds `scenario.Route` (V-001) so the scenario writer and the driver select by the same rule; `Select` calls `scenario.SelectRoute` with costly routes allowed and leaves the cost gate to `Run`. `Route.Dest` is the route user; the SIP URI comes from `Config.DestTemplate`.
- The argv adds `--format standard-verbose` to the command of the ticket: with gotestsum's default format only failing tests are printed, so the call ids would not reach stdout (`FORGEQA/e2e-spec/RUNNING.md` uses the same format).
- `fixtures/qa/voice-mock` prints the ids as plain lines, which `gotestsum --raw-command` rejects. The fixture is outside my locks, so the integration tests put `testdata/twowaywrap` between gotestsum and the mock; the wrapper also models "mock omits `_score.json`".
- The tenant header travels as a SIP URI header (`?X-ADDI-Tenant=`) because twoway has no header flag in `RUNNING.md`. To confirm against twoway (open question 4 of VOICE-TWOWAY).
- The ADDI disk bucket lives at `data/buckets`; the voice-mock writes next to `-out`. `Config.DiskBucketDir` selects it; the default fits the mock.
- Tests read `FORGEQA/examples` and `FORGEQA/e2e-spec/examples` (read-only), as V-004 does, because `examples/` is not on main yet.
- No logging or spans: nothing to redact and the voice stage records the result.

## Verification
- `go test -race -count=1 -cover ./pkg/lib/voice/twoway/driver/...`: ok, 90.6 % of statements.
- `go test -tags integration -race -count=1 ./pkg/lib/voice/twoway/driver/...` with gotestsum v1.12.0 on PATH: AC-1, AC-2, AC-3 run the real gotestsum against the built fixtures/qa/voice-mock; ok.
- `go test ./pkg/lib/voice/... ./pkg/lib/ports/... ./images/... ./ci/...`, `make fmt-check vet forbidden`, `go run ./cmd/docs-check`: green.

## Review
- Diff stays inside the locks. No `pkg/common` or `FORGEQA/` change. No dead code, no TODOs.

## Blockers
- None.

## Re-plans
<!-- none yet -->
