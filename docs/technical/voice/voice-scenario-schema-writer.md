---
title: Voice scenario schema and writer
ticket: V-001
audience: technical
related: [P-018, P-003, V-002, V-003, V-004, V-005, W-032]
updated: 2026-10-06
---
# Voice scenario schema and writer

`pkg/lib/voice/scenario` is where a voice test starts. A scenario says who speaks, in which language, with which pauses, DTMF and overlaps, and what must be true afterwards in the call artifacts. The package validates scenarios and writes them from the voice cases of a ticket. Later tickets turn a scenario into audio (V-002, V-003), a twoway template (V-004) and a call (V-005).

## How it works

```mermaid
flowchart TD
  steps["English steps proved by twoway-voice-e2e"] --> cases["CasesFromSteps: one case per step-id prefix"]
  cases --> model["qa-voice-writer (prompt S06-voice-scenario)"]
  model --> draft["draft: turns, expectations, agentAssertions, features"]
  draft --> harden["harden TRANSCRIPT expectations, add amount alternates"]
  harden --> need["need = detected features + model features, turn languages"]
  routes["route catalog (V-005)"] --> select["SelectRoute"]
  need --> select
  select -->|fits| draftSc["status draft, route, routeReason"]
  select -->|no fit| nr["status needs_route, routeRequest"]
  draftSc --> valid["Validate + schemas/voice-scenario.json"]
  nr --> valid
  valid --> store["Store.Save -> qa_voice_scenarios"]
```

### Scenario body

The body stored in `qa_voice_scenarios.timeline` is `common.VoiceScenario` and `schemas/voice-scenario.json`: `{id, name, acIds, route, languages, turns, expectations, agentAssertions, audio}`. The package wraps it as `scenario.VoiceScenario` and adds three fields that stay outside the timeline: `status`, `routeReason` and `routeRequest`. `status` goes to the `qa_voice_scenarios.status` column.

### Validate

`Validate` checks what the schema cannot. It returns a `Report` of errors and warnings; each `Issue` names its field, such as `turns[2].startMs`.

| Rule | Level |
|---|---|
| `party` is `caller` or `agent`; `lang` is a BCP-47 tag with a known language | error |
| a turn has text, ssml or dtmf | error |
| `dtmf` holds only `0-9 A-D * #`; the message names the bad digit | error |
| an `overlap` turn has `startMs`, and is not the first turn | error |
| `startMs`, `gapMs`, `leadInMs`, `hangupOffsetMs` are not negative | error |
| expectation `source` is APP, TRANSCRIPT, STATS, QA or SCORE and `op` is in that source's vocabulary | error |
| `expected` fits the operation: a string for `Contains*` and `RegexMatch`, `"min,max"` for `Range`, no numeric `!=` | error |
| every expectation has an `acId` that is in `acIds` | error |
| agent assertion kind, target and threshold (wer and chrf are ratios from 0 to 1) | error |
| audio: sample rate 8000, codec `pcmu` or `pcm16`, caller and agent on different channels | error |
| the same party speaks twice in a row; a turn language differs from the party's language | warning |
| a TRANSCRIPT text expectation uses `=` | warning |
| `draft` needs a route; `needs_route` needs a `routeRequest` | error |

Operation vocabulary: every source accepts `ISNULL NOTNULL = != < > <= >= Range Contains NotContains ContainsI NotContainsI ContainsAnyI RegexMatch`, except TRANSCRIPT and APP, which carry text and ids and reject `< > <= >= Range`. There is no numeric `!=` (`FORGEQA/spec/VOICE-TWOWAY.md`); `!=` with a JSON number is an error.

### Writer

`Writer.Write(ctx, ticket, cases, brief, memory, routes)` returns one scenario per voice case.

1. `Request` builds one model call to the logical model `qa-voice-writer`: the embedded prompt `skills/roles/qa/voice-scenario/S06-voice-scenario.md` as system prompt and, as data, the criteria of the case, its steps, the integrations and testing risks of the brief, the active `voice` memory entries and the route catalog. The response schema is `schemas/voice-scenario.json`.
2. The writer sets what it owns: a ULID, `acIds` from the case, an empty route, a default `gapMs` of 600, languages from the first turn of each party and the audio block (8000 Hz, caller L, agent R, `pcmu`, lead-in from the route's `greetingLeadInMs` or 3000 ms, hangup offset 500 ms).
3. Expectations are hardened against ASR. A TRANSCRIPT text expectation with `=` becomes `ContainsI`. A money amount becomes `ContainsAnyI` with alternates: `49.99` becomes `49.99|forty-nine ninety-nine|49,99`. Any amount named in a step's expected result that has no expectation gets one.
4. The route need is the union of the features detected in the ticket summary, the criteria of the case and its steps (`translation`, `numbers`, `glossary`, `dlp`, `ignoretags`, `empathy_scoring`, `qa_scoring`, `translation_scoring`) and the features the model reports, plus the language subtags of the turns.
5. `SelectRoute` keeps routes enabled in the writer's environment (default `ci`) that offer every feature and language. High-cost routes are skipped unless `AllowCostly` is set. The cheapest cost class wins, then the fewest surplus features, then the dest name. `routeReason` says why.
6. No route fits: the scenario has status `needs_route`, an empty route and `routeRequest{dest, features, languages, reason}` for the dev team. `CanCompile()` is false and the writer never calls a compiler.
7. The scenario is checked with `Validate` and the schema, then saved as a `Store` record with status `draft` or `needs_route`. A draft the model got wrong returns `ErrInvalidDraft`; nothing is saved for that case.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `scenario.Validate`, `ValidateTimeline`, `ValidateSchema` | rules above; schema through `pkg/util/jsonschema` |
| Go | `scenario.Writer.Write`, `Writer.Request` | needs a `ports.Models`; `Store` and `ProjectID` are optional together |
| Go | `scenario.SelectRoute`, `DetectFeatures`, `AmountAlternates` | pure functions |
| Go | `scenario.CasesFromSteps` | steps with `provedBy` `twoway-voice-e2e`; id `vc1.2` belongs to case `vc1` |
| Go | `scenario.Store`, `MemStore` | the SQL store arrives with the API and worker wiring |
| Prompt | `skills/roles/qa/voice-scenario/S06-voice-scenario.md` | front-matter name, model, schema, version; embedded by `voicescenario.Prompt` |
| Model | `qa-voice-writer` | stage S06, ledgered by the router |

`Route` is the catalog row of `FORGEQA/spec/VOICE-TWOWAY.md` (`dest`, `features`, `languages`, `vendors`, `requiredSecrets`, `enabledIn`, `costClass`, `greetingLeadInMs`, `notes`). V-005 owns the catalog and passes its rows to `Write`.

## Data

`qa_voice_scenarios` (`db/migrations/002_screens.sql`, `004_full_pipeline.sql`): `id, project_id, name, timeline JSONB, route, status`. `timeline` is valid against `schemas/voice-scenario.json`. The writer saves `draft` or `needs_route`; later stages move a scenario to `compiled`, `run` and `promoted`. No migration is part of this ticket.

## Configuration

None. The environment, cost permission, project and run id are fields of `Writer`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| model call fails or the budget is spent | `Write` returns the error wrapped with the case id; earlier scenarios are kept | the stage error |
| model output is not JSON, has no turns, or fails `Validate` or the schema | `ErrInvalidDraft` with the field names; nothing is saved for the case | the stage error naming `turns[i].field` |
| no catalog route fits | `needs_route` scenario with a route request | a route request for the dev team (verdict RISK downstream) |
| only a high-cost route fits | `needs_route`; the reason says `allow-costly` or an approver is needed | the same route request |
| store write fails | `Write` returns the error | the stage error |

## Observability

The package logs nothing. It never puts prompts, completions or transcripts in errors; errors carry field paths and rule text only. Model spend is ledgered by the router with stage S06.

## Run and test locally

```bash
go test ./pkg/lib/voice/scenario/...
go test ./pkg/lib/voice/scenario/... -run Eval -v   # voice-writer golden eval
```

The golden eval reads `pkg/lib/voice/scenario/testdata/eval/cases.json` and `threshold.json`. It runs the writer with a mock model reply per case, scores each case on schema validity, `Validate`, status, route, ASR-safe transcript expectations and turn alternation, and passes when the share of passing cases reaches `minScore`. W-032 can load the same files.
