---
title: twoway template compiler, linter and artifact registry
ticket: V-004
audience: technical
related: [P-018, P-003]
updated: 2026-10-06
---
# twoway template compiler, linter and artifact registry

`pkg/lib/voice/twoway/compile` turns a voice scenario into the JSON template that `twoway` evaluates after a call, and checks that template against the twoway DSL before a call is ever placed. The DSL is fixed (`FORGEQA/e2e-spec/SCRIPTING.md`). The outputs it can read are not: they are rows of a registry, so a new ADDI output becomes assertable by adding a row.

## How it works

```mermaid
flowchart LR
  scn[Scenario expectations] --> comp[Compile]
  wav[WavMeta from the mixer] --> comp
  reg[Artifact registry] --> comp
  comp --> tpl[Template]
  comp --> unx[Unexpressible entries]
  tpl --> lint[Lint]
  reg --> lint
  lint --> rep[LintReport]
  old[Existing template file] --> dec[Decompile]
  dec --> scn
```

`Compile(scenario, wav, registry, opts...)` returns `(Template, LintReport)`. Lint errors never make it fail; the caller reads the report. The steps are:

1. The header comes from the scenario and the mixer's metadata. `audioLength` and `audioPackets` are the mixer's values (`MetaFromClip` turns a mixed clip into `common.WavMeta`: seconds and 20 ms packets).
2. Five call-health tests go first: `LegsCheck`, `RTP_RXCheck` (capped at the packet count, never above 1000), `Caller_Hangup_RX`, `Agent_IsAgent_Verify`, `ASR_NoErrors_Caller`. `Scenario.NoBaseline` turns them off, and they are skipped when the registry has no `STATS` row.
3. Each expectation becomes one test, in order. An empty `source` is looked up from the location in the registry (first row wins, with a `source_ambiguous` warning when several have it). An empty `valueType` comes from the row's `fieldMap`, then from the operation, then from the expected value. An empty `name` is derived as `<AC id>_<source>_<leaf>` and made unique with `_2`, `_3`.
4. An expectation whose source is not registered, or whose location no row has, is left out of the template. It appears in `LintReport.Unexpressible` with the reason and an "add output to E2E" request that proposes the object name and the registry row.
5. `Lint` runs over the finished template.

`Decompile(template)` returns a `Scenario` and the `WavMeta` the template names. Compiling the result with the same registry gives the same tests. `ParseTemplate` reads a template file and ignores the documentation keys twoway ignores (`glossary_info`, `dlp_profile`).

## Template and location syntax

The template mirrors `FORGEQA/e2e-spec/template.go` plus the `forge` block (`scenarioId`, `ticketKey`, `runId`, `dslVersion`, `generatedAt`, `acMap`) and `participants`, which twoway ignores. A location is a dotted path with `[i]`, `[]` (iterate) and `[key]` (map key) brackets, and the substitutions `{APP.TransactionID}`, `{APP.ServerCID}`, `{APP.ClientCID}`. A dot inside brackets belongs to the key.

| valueType | operations |
|---|---|
| `int`, `int32`, `int64` | `ISNULL NOTNULL = < > <= >= Range("min,max")`; there is no `!=` |
| `string` | `ISNULL NOTNULL = != Contains NotContains ContainsI NotContainsI ContainsAnyI("a\|b\|c") RegexMatch` |
| `bool` | `ISNULL NOTNULL =` |

## Lint rules

Errors fail the template. Every finding has a `code`, the test name, a message and, where there is one, a hint.

| Code | Severity | Rule |
|---|---|---|
| `no_tests`, `test_name_required`, `duplicate_test_name` | error | at least one test; every name present and unique |
| `unknown_source`, `registry_invalid` | error | the source is a registry row; the registry rows are well formed |
| `bad_location` | error | brackets balance, no empty segment, only the three `{APP.*}` placeholders |
| `value_type_required`, `invalid_value_type` | error | `valueType` is set unless the operation is `ISNULL` or `NOTNULL`, and is one of the five |
| `unknown_operation`, `operation_not_allowed` | error | the operation exists, in DSL spelling, for the value type |
| `no_numeric_not_equal` | error | numeric `!=`; the hint rewrites it as `Range("min,max")`, `=`, or one `<` or `>` test |
| `expected_not_numeric`, `expected_not_bool`, `bad_range`, `bad_regex`, `expected_required` | error | the expected string parses for its type and operation |
| `asr_equality` | error | `TRANSCRIPT` text (`.text` leaf) compared with `=`; the hint suggests `ContainsAnyI` with alternates |
| `number_not_contiguous` | error | a number with punctuation asserted with spaces inside it; assert it as one string |
| `route_scoring_disabled` | error | the route's features are known and lack the feature a required row needs (`qa_scoring` for `QA`, `translation_scoring` for `SCORE`) |
| `route_scoring_unknown` | warning | the route's features are not known |
| `location_unknown` | warning | not a well-known path of the source, and no sample artifact has it |
| `audio_length_fractional` | warning | twoway reads `audioLength` as an integer |
| `source_ambiguous`, `sample_invalid`, `tolerance_ignored` | warning | see the options below |

Equality on `translated` text is allowed: it is machine-translation output, and the existing `test01_20s` template uses it. Only recognised (`text`) values are ASR-sensitive.

## Artifact registry

A row is `{source, objectSuffix, required, requiresFeature, fieldMap, wellKnownPaths, sampleRef}`; `voice.yaml` lists them under `artifacts:` and `LoadRegistry` reads that list. `DefaultRegistry()` returns the seeds from `FORGEQA/spec/VOICE-TWOWAY.md`: `TRANSCRIPT` (`.json`), `STATS` (`_stats.json`), `QA` (`_qa.json`, needs `qa_scoring`), `SCORE` (`_score.json`, needs `translation_scoring`) and the in-memory `APP`.

To make a new output assertable, add one row:

```yaml
artifacts:
  - source: EMPATHY
    objectSuffix: _empathy.json
    wellKnownPaths: [analysis.empathy.score]
```

An expectation on `analysis.empathy.score` then compiles to a test with source `EMPATHY` and no code change. Add `fieldMap: {analysis.empathy.score: int}` to type the field.

## Interfaces

- `Compile`, `Lint`, `Decompile`, `ParseTemplate`, `Marshal`, `MetaFromClip`.
- Options: `WithRoute(features...)` (route features; without it the linter warns), `WithSamples(map[source][]byte)` (example objects that make a path known), `WithRun(runID, at)` (written into `forge`).
- `Compiler` (`NewCompiler(opts...)`) implements `ports.TwowayCompiler` over `common.VoiceScenario` and `[]common.ArtifactSource`. Lint findings come back as `code: message (hint)`, unexpressible entries as `<expectation>: <request>`. `VoiceExpectation.Tolerance` is not applied and raises `tolerance_ignored`. It passes `portstest.TwowayCompilerSuite`.

## Data and configuration

No tables, bus events or config keys. The registry is passed in by the caller.

## Failure modes

- A registry row that is not upper case, is listed twice or has a suffix that is not `.json` is reported as `registry_invalid`; compilation continues.
- A cancelled context is the only error `Compiler.Compile` returns.
- A fractional `audioLength` is written as given (the port type is a float); twoway reads an integer, so round it up before the template is written to a file.

## Observability

The package does not log. The report is the output; the caller records it.

## How to run it

```sh
go test -race ./pkg/lib/voice/twoway/compile/...
```

The tests read the golden template and the example templates from `FORGEQA/`, which is read-only reference data.
