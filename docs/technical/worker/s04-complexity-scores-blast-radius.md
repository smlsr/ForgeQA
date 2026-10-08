---
title: S04 complexity scores and blast radius
ticket: W-008
audience: technical
related: [W-001, W-011, P-018, P-003]
updated: 2026-10-07
---
# S04 complexity scores and blast radius

`pkg/lib/stages/s04scores` is pipeline stage S04. It gives every ticket three comparable numbers from 0 to 100: task complexity, testing complexity and blast radius. Reviewers, planners and reports read them to see how hard a change is to build, how hard it is to prove, and how far it can reach. The three tracker fields `QA Task Complexity`, `QA Testing Complexity` and `QA Blast Radius` show them to engineering leaders at a glance.

The numbers are reproducible. They are a pure function of the S03 impact set (plus the ticket text and, when there is one, the S03b code brief) and of published weights. The model, `qa-planner`, writes a short rationale after the numbers are fixed. It cannot change them.

## How it works

```mermaid
flowchart TD
  s03[S03 ImpactOutput] --> in[Input]
  s03b[S03b CodeBrief, optional] --> in
  ci[CodeIndex.References] -->|distinct callers| in
  hist[History + qa-embed] -->|similarity or none| in
  cfg[thresholds.scoreWeights] --> w[Weights]
  in --> compute[Compute: sum of weight x value x 100]
  w --> compute
  compute --> nums[3 ComplexityScore with factor tables]
  nums --> ask{qa-planner rationale valid?}
  ask -->|names 3 or more factors, 120 words or fewer| keep[use it]
  ask -->|no| again[ask once more]
  again -->|valid| keep
  again -->|no or error| tmpl[template: top 3 factors by contribution]
  keep --> out[ScoresOutput]
  tmpl --> out
  out --> bundle[bundle 04-scores.json]
  out --> jira{ticket has a tracker key?}
  jira -->|yes| fields[SetFields: three integers]
  jira -->|no| none[no tracker call]
```

Each score is `round(sum(weight x value) x 100)`, clamped to 0..100. Every factor is emitted with its name, weight, normalized value (0 to 1, four decimals) and an evidence string that says what was measured, so a reader can redo the sum. The factor order is fixed, so equal inputs give byte-identical output.

## Factors and normalization

Weights are the defaults of PIPELINE.md S04. Each score's weights sum to 1.

| Score | Factor (weight) | Value |
|---|---|---|
| task | `filesServices` (.20) | max(min(1, files/25), min(1, services/5)) |
| task | `integrations` (.15) | min(1, integrations/4) |
| task | `dataState` (.15) | schema entities or a shipped migration: 0, 1 → 0.5, 2 or more → 1 |
| task | `concurrency` (.15) | min(1, concurrency terms/3) in the ticket and brief text |
| task | `uiVoice` (.15) | min(1, (UI routes + voice surfaces)/4) |
| task | `envNeeds` (.10) | min(1, needs/4): vendors, vendors in test, a named environment other than local-compose, integrations |
| task | `novelty` (.10) | 1 − similarity to the closest previous ticket in the same areas (qa-embed), or 0.5 with no history |
| testing | `testKinds` (.20) | min(1, implied kinds/5): unit always, integration, api, contract, ui, voice, data, observability by impact |
| testing | `envProvisioning` (.15) | min(1, (integrations + extra services + vendors in test)/3) |
| testing | `dataSetup` (.15) | same 0, 0.5, 1 steps as `dataState` |
| testing | `nonDeterminism` (.15) | min(1, (timing terms + brief testing risks)/4) |
| testing | `voiceRealtime` (.15) | min(1, voice surfaces/2 + 0.5 when the text names real-time transport) |
| testing | `observability` (.10) | min(1, (log events + metrics + alerts)/4) |
| testing | `coverageInverse` (.10) | 1 − min(1, existing tests in the brief/10); 0.5 without a brief |
| blastRadius | `fanIn` (.30) | min(1, callers/40) |
| blastRadius | `sharedModules` (.20) | min(1, shared modules/2) |
| blastRadius | `schemaChanges` (.15) | schema entities: 0, 1 → 0.5, 2 or more → 1 |
| blastRadius | `blastIntegrations` (.15) | min(1, integrations/3) |
| blastRadius | `apiBreaking` (.10) | 1 when an operation is `breaking` or `removed`, or the ticket's `apiContract` starts with "breaking"; else 0 |
| blastRadius | `configFlags` (.10) | min(1, distinct config and flag keys/3) |

Terms are matched as the start of a whole word, so `sip` does not match "description". Callers are the distinct symbols that `CodeIndex.References` returns for the impacted symbols.

Two worked fixtures from the tests:

| Fixture | Task | Testing | Blast radius |
|---|---|---|---|
| leaf change: 1 file, no callers, no schema, API or config | 6 | 9 | 0 |
| shared modules, 2 schema entities, breaking API, 3 integrations, 45 callers | 59 | 55 | 97 |

## Rationale

`Rationale` sends one `qa-planner` request per score. The request holds the factor table and no ticket text. A reply is valid when it has 120 words or fewer and names at least three distinct factors, by name (`fanIn`) or by label ("fan-in"), ignoring case and punctuation. An invalid reply is requested once more. A second miss, a model error or a missing model router uses the template: the score and its three largest contributions (weight × value × 100, ties by weight, then name). The numbers are never touched on any path.

## Interfaces

- `Compute(Input, Weights) common.ScoresOutput`: the pure numbers.
- `DefaultWeights`, `WithOverrides`, `ParseWeights(raw)`: weights. Unknown kinds or factors, and weights outside 0..1, are errors.
- `Rationale`, `RationaleRequest`, `ValidRationale`, `TemplateRationale`: the rationale rules.
- `FieldValues(out, ids)`: the tracker write, integers keyed by the `jira.fields` id of each logical field name.
- `New(Options) *Stage` implements `pipeline.Stage` for `S04`. An `init` function registers it in the default registry. `Options.Weights` supplies `thresholds.scoreWeights` and `Options.History` supplies previous tickets for novelty; both are optional.

## Data

Output is `common.ScoresOutput` (`schemas/stage-S04.json`). The same JSON is written to the bundle as `04-scores.json`. The stage keeps no state.

## Config keys

`thresholds.scoreWeights.<task|testing|blastRadius>.<factor>` overrides one weight and leaves the others at their default. `jira.fields` maps `QA Task Complexity`, `QA Testing Complexity` and `QA Blast Radius` to custom field ids; a name with no entry is sent as is. The key is read through `Options.Weights`, because `common.Thresholds` has no `scoreWeights` field yet (see the ticket blockers).

## Failure modes

| Failure | Result |
|---|---|
| No S03 output in the run | stage fails |
| `scoreWeights` unreadable or invalid | stage fails, so a typo cannot silently change the scores |
| `CodeIndex` missing | fan-in is 0 |
| History or embedding fails, or there is no history | novelty 0.5 |
| `qa-planner` fails or never names 3 factors | template rationale |
| Tracker write fails | warning logged, scores unchanged, stage ok |
| Ticket has no tracker key | no tracker call |

## Observability

The stage logs only on a failed field write (`s04 score fields not written`, with the ticket key and error). Rationale model spend is returned as the stage cost and ledgered by the model router. Prompt and completion bodies are never logged.

## How to run the tests

```bash
go test ./pkg/lib/stages/s04scores/... -race -cover
```
