---
ticket: V-004
prompt: Implement V-004
branch: warp/V-004-FQA-249
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:30
---
# V-004 — twoway template compiler and linter with the extensible artifact registry

## Goal
`pkg/lib/voice/twoway/compile` turns a voice scenario plus the mixer's WAV metadata and an artifact registry into a twoway template (`Compile`), lints it (`Lint`, run by `Compile`), and imports existing templates back into scenarios (`Decompile`). A new output is one registry row, no code change.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestCompile_AC1_translationRefundMatchesGolden` | `go test ./pkg/lib/voice/twoway/compile/... -run AC1` | pass |
| AC-2 | `TestLint_AC2_numericNotEqualIsAnError`, `TestLint_AC2_asrEqualityIsAnError` | `go test ./pkg/lib/voice/twoway/compile/... -run AC2` | pass |
| AC-3 | `TestCompile_AC3_newRegistryRowCompilesWithoutCodeChange` | `go test ./pkg/lib/voice/twoway/compile/... -run AC3` | pass |
| AC-4 | `TestCompile_AC4_unexpressibleExpectationIsReported` | `go test ./pkg/lib/voice/twoway/compile/... -run AC4` | pass |
| AC-5 | `TestDecompile_AC5_roundTripsEveryExampleTemplate` | `go test ./pkg/lib/voice/twoway/compile/... -run AC5` | pass |

## Files (all inside my lock units)
- `pkg/lib/voice/twoway/compile/` — `doc.go`, `template.go` (DSL types), `registry.go` (rows, seeds, YAML load, location matching), `location.go` (syntax, normalisation, resolution against a sample), `scenario.go`, `compile.go`, `lint.go`, `decompile.go`, `wav.go` (`MetaFromClip`), `port.go` (`ports.TwowayCompiler` adapter), tests and `testdata/`.
- `docs/technical/voice/twoway-template-compiler-linter-extensible.md`.
- `tasks/V-004/`.

## Steps
- [x] 1. Plan.
- [x] 2. Types, registry, location handling.
- [x] 3. Lint rules.
- [x] 4. Compile (baseline tests, naming, valueType inference, unexpressible), port adapter.
- [x] 5. Decompile.
- [x] 6. One test per AC plus rule/edge tests; port conformance suite run against the adapter.
- [x] 7. Technical page.
- [x] 8. Verify (`go test -race`, vet, gofmt, forbidden, `docs-check`), RESULT.json, PR.

## Decisions
- `pkg/common` is outside my locks, so the richer scenario and registry rows live in this package: `Scenario`/`Expectation` (named tests, optional source inferred from the registry) and `Artifact` rows (`source, objectSuffix, required, fieldMap, wellKnownPaths, sampleRef`). `Compiler` adapts `ports.TwowayCompiler` (`common.VoiceScenario`, `[]common.ArtifactSource`) onto them.
- The golden `examples/twoway/translation-refund-es-en.compiled.json` carries tests no scenario field can derive (`ContainsAnyI` alternates, hand-picked names). The AC-1 input scenario therefore carries the native expectations with names and alternates; the compiler adds the five call-health baseline tests (`LegsCheck`, `RTP_RXCheck`, `Caller_Hangup_RX`, `Agent_IsAgent_Verify`, `ASR_NoErrors_Caller`) in front. Only `forge.runId` is ignored in the comparison.
- `examples/` is not on `main` yet (bootstrap seeds it); tests read the identical copies under `FORGEQA/examples` and `FORGEQA/e2e-spec/examples` (read-only use).
- ASR-sensitive means `TRANSCRIPT` with a `.text` leaf. `translated` with `=` is allowed (the existing `test01_20s` template does it and AC-5 needs it to lint clean).
- `audioLength` is kept verbatim as a number (the port type is a float); a fractional value is a warning because twoway reads an int.
- Route features unknown → warning `route_scoring_unknown`; known and missing `qa_scoring` or `translation_scoring` → error `route_scoring_disabled`.

## Verification
- `go test -race -count=1 -cover ./pkg/lib/voice/twoway/compile/...`: ok, 98.2% of statements. Every AC test above passes; the port conformance suite (`portstest.TwowayCompilerSuite`) passes against `Compiler`.
- `go test -race -count=1 ./pkg/... ./cmd/...`, `make fmt-check vet lint forbidden`, `go run ./cmd/docs-check`: green. `gitleaks detect --log-opts origin/main..HEAD`: no leaks.
- AC-1: the compiled template equals `FORGEQA/examples/twoway/translation-refund-es-en.compiled.json` after dropping `forge.runId`; `audioLength` 38 and `audioPackets` 1900 are the `fakes.Mixer` output.
- AC-5: all 8 example templates decompile, compile back to the same test set, and lint with no error (two route warnings each).
- `make check` stops at the frontend step: the VM has Node 22.14 and `jsdom@30.1.2` needs 22.22 or newer (known, `tasks/lessons/console--U-018--jsdom-needs-newer-node.md`). Every Go step before it passed.

## Review
- Diff stays inside `pkg/lib/voice/twoway/compile`, `tasks/V-004` and the technical page. No `pkg/common` change: richer scenario and registry types live in this package and `Compiler` adapts the port types.
- Dead data removed (an unused `Route` field); no commented-out code, no TODOs.

## Blockers
- None.

## Re-plans
<!-- none yet -->
