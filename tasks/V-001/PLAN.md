---
ticket: V-001
prompt: IMPLEMENT V-001
branch: warp/V-001-FQA-248
status: pr-open
updated: 2026-10-06T22:30
---
# V-001 — Voice scenario schema and writer: multi-language turns, expectations, routes

## Goal
`pkg/lib/voice/scenario` validates voice scenarios (turn, expectation, audio rules) and a `Writer` turns the voice test cases of a ticket into persisted draft scenarios, with a catalog route chosen by features and languages or a `needs_route` scenario with a route request.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestWriter_AC1_hos42TranslationScenario` | `go test ./pkg/lib/voice/scenario/... -run AC1` | pass |
| AC-2 | `TestValidate_AC2_overlapWithoutStartMs`, `TestValidate_AC2_dtmfWithX` | `go test ./pkg/lib/voice/scenario/... -run AC2` | pass |
| AC-3 | `TestWriter_AC3_needsRouteWhenNoRouteOffersFeature` | `go test ./pkg/lib/voice/scenario/... -run AC3` | pass |
| AC-4 | `TestWriter_AC4_amountUsesContainsAnyIWithAlternates` | `go test ./pkg/lib/voice/scenario/... -run AC4` | pass |
| AC-5 | `TestScenario_AC5_*` (schema, validate, writer, route selection, needs_route) and `TestEval_AC5_voiceWriterGolden` | `go test ./pkg/lib/voice/scenario/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/voice/scenario/` — types, Validate, route selection, expectation mapping, Writer, Store + in-memory store, tests, golden eval cases in `testdata/`
- `skills/roles/qa/voice-scenario/` — qa-voice-writer prompt (`S06-voice-scenario.md`) and its Go embed
- `docs/technical/voice/voice-scenario-schema-writer.md`, `docs/user/voice/voice-scenario-schema-writer.md`
- `tasks/V-001/`

## Steps
- [x] 1. Plan, read spec, existing `common.VoiceScenario`, `schemas/voice-scenario.json`
- [x] 2. Types, Validate, schema validation — proves AC-2
- [x] 3. Route selection and feature detection — proves AC-3 selection
- [x] 4. Expectation mapping with alternates — proves AC-4
- [x] 5. Writer with prompt, store — proves AC-1, AC-3
- [x] 6. Golden eval — proves AC-5
- [x] Docs: technical and user pages
- [x] Verify: AC commands, `make check`, diff review
- [x] RESULT.json filled, PR opened

## Decisions
- `schemas/voice-scenario.json` and `common.VoiceScenario` already exist on main (P-003/P-018). They are outside this ticket's locks, so the package reuses them (embedded via `schemas.FS` through `pkg/util/jsonschema`) and adds only what the ticket needs on top: `Status`, `RouteReason`, `RouteRequest` live on the package's `VoiceScenario` wrapper, outside the `timeline` JSONB, which stays valid against the frozen schema.
- The prompt is `skills/roles/qa/voice-scenario/S06-voice-scenario.md` (the lock unit), not `skills/roles/qa/S06-voice-scenario.md` named in the ticket, because the latter is outside the locks. It carries the W-032 front-matter (name, model logical, schema, version) and is embedded by `skills/roles/qa/voice-scenario/embed.go`.
- The route catalog is V-005's. This package defines the `Route` row shape from VOICE-TWOWAY.md and takes `[]Route` as an argument; V-005 maps its rows to it. No port exists for `qa_voice_scenarios`, so the package defines a small `Store` interface with an in-memory implementation; the SQL store arrives with the API/worker wiring.
- A voice case is a group of steps proved by the `twoway-voice-e2e` skill; `CasesFromSteps` groups them by the step id prefix before the last `.` (`vc1.2` → case `vc1`), falling back to one case per run of steps when ids have no dot. Callers with their own grouping pass `[]Case` directly.
- Feature detection is deterministic (keyword table over ACs, steps and expected results, plus whatever the model reports) so route choice is reproducible: `translation`, `numbers` (amounts such as 49.99), `glossary`, `dlp`, `empathy_scoring`, `qa_scoring`. Languages come from the turns the model wrote.
- Route choice: enabled in the writer's environment (default `ci`), offers every feature and every language, `high` cost excluded unless `AllowCostly`; cheapest cost class wins, then fewest surplus features, then dest name. No fit → `needs_route`, empty route, `RouteRequest{Dest, Features, Languages, Reason}`. A scenario with that status reports `CanCompile() == false`; the writer never calls a compiler.
- Per-source op vocabulary: every source accepts ISNULL/NOTNULL, `=`, string ops and numeric ops, except TRANSCRIPT and APP, which carry text and ids and reject `< > <= >= Range`. Numeric `!=` is an error (VOICE-TWOWAY.md). `!=` is read as numeric when `expected` is a JSON number.
- ASR robustness (AC-4): the writer rewrites any TRANSCRIPT `=`/`Contains`/`ContainsI` expectation on text to `ContainsAnyI` with alternates; amounts get digit, spoken and comma forms. Validate warns on a TRANSCRIPT `=` that slips through (V-004 lints it as an error).

## Blockers
- Golden-eval suite W-032 (`tools/qa-eval`) is not on main. The writer ships its own golden cases under `pkg/lib/voice/scenario/testdata/eval/` and a threshold test; W-032 can load the same files.

## Re-plans

## Verification
- `go test ./pkg/lib/voice/scenario/... -run AC1|AC2|AC3|AC4`: pass.
- `go test -race -cover ./pkg/lib/voice/scenario/...`: ok, 93.6% of statements.
- Golden eval: 7/7 cases, score 1.00, threshold 1.00 (`-run Eval -v`); a case with a wrong expected route fails (`TestEval_AC5_aWrongRouteLowersTheScore`).
- `make check` with node v22.22.2: all gates green. Default node 22.14 fails the frontend gate on jsdom (known, see tasks/lessons/console--U-018--jsdom-needs-newer-node.md); unrelated to this ticket.
- Behaviour on main: package did not exist.

## Review
Adds `pkg/lib/voice/scenario` (Validate, schema check, route selection, ASR hardening, Writer, Store), the S06 voice prompt and two docs pages. Everything is inside the lock units. Risks: route need relies on keyword detection plus model-reported features, so a feature named in unusual words may need a route request; V-005 must map its catalog rows onto `scenario.Route`. Follow-ups: V-004 lint of the same rules, V-005 catalog, W-032 loader for the golden cases, SQL `Store`. No lessons written; no correction happened.
