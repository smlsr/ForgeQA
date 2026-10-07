---
title: Voice Scenario Studio
ticket: U-010
audience: technical
related: [U-001, U-017, A-018, V-001, V-004, V-007]
updated: 2026-10-07
---
# Voice Scenario Studio

The Voice Scenario Studio is screen 07 of the console (`/qa/voice`). It is where voice scenarios for the `twoway-voice-e2e` skill are authored and reviewed: turns on a timeline, expectations on twoway's output artifacts, agent assertions, a compile step that lints before a call costs money, a run with live progress, the replay of the call, promotion into the ADDI suite, the route catalog and the artifact registry. It is a module (`apps/web/console/src/modules/voice-studio/`) plus four thin route files; all server data comes from `src/api/voice.ts`, `src/api/runs.ts` and `src/api/skills.ts`.

## How it works

```mermaid
flowchart TD
  R["routes/qa.voice.*.tsx (validateSearch with Zod)"] --> G["VoiceGate"]
  G -->|"GET /v1/skills: twoway-voice-e2e off"| D["Skill disabled page + Enable link"]
  G -->|"on"| S["screen: list | editor | routes | artifact sources"]
  S --> API["src/api/voice.ts hooks (TanStack Query)"]
  S --> ST["draft store (Zustand factory)"]
  S --> F["TanStack Form + Zod"]
```

### Gating

Every screen renders inside `VoiceGate`. It reads the project's skills with `useSkills` (the same query the shell nav uses, so it costs no extra request). Until the answer is known it shows a loading state; with the skill off it shows the disabled page and never mounts the screen, so **no `/v1/voice/*` request is sent**. The nav item is hidden by the shell for the same skill (`src/app/nav.ts`).

### Routes

| File | Path | Search (Zod) | Screen |
|---|---|---|---|
| `qa.voice.index.tsx` | `/qa/voice` | `status`, `q`, `cursor` | scenario list |
| `qa.voice.$id.tsx` | `/qa/voice/:id` (`new` creates) | `turn`, `panel` (`lint` \| `run` \| `replay`) | editor |
| `qa.voice.routes.tsx` | `/qa/voice/routes` | `q`, `edit`, `add` | route catalog and editor dialog |
| `qa.voice.artifact-sources.tsx` | `/qa/voice/artifact-sources` | `add` | artifact registry and add dialog |

The selected turn, the lower panel, the filters, pagination and every open dialog that edits data are URL state, so a link reproduces the screen. The route files only validate the search and render the module screen.

### Editor

```mermaid
stateDiagram-v2
  [*] --> draft: Save
  draft --> compiled: Compile ok
  draft --> draft: Compile with lint errors (Run blocked)
  compiled --> run: Run
  run --> promoted: Promote
  compiled --> draft: edit and Save
  draft --> needs_route: no route serves it
```

- **Metadata** (TanStack Form + Zod): name, acceptance criteria, caller and agent language, route. The route picker lists the catalog with cost class and filters it by feature and language.
- **Timeline.** Caller turns sit on the top lane, agent turns below, on a millisecond axis (`model/layout.ts`: a turn starts at `startMs`, or halfway into the previous turn when it overlaps, or after the previous turn plus `gapMs`; its length is estimated from its text until a compile reports the real audio length). A turn is a button: click or Enter selects it (`?turn=`), a drag onto another turn reorders, and the turn editor has Move earlier, Move later and Remove for the keyboard. A DTMF turn shows a marker. After a compile the timeline shows a waveform preview.
- **Turn editor.** Party, language, text, SSML, voice, DTMF digits, gap, start offset, overlap.
- **Expectations.** Source, location, operation, expected value, AC. The location input completes from the well-known paths of the chosen source in the artifact registry (`GET /v1/voice/artifact-sources`), through a `<datalist>`; the expected value is a number when the registry types the path as `int`. A source added to the registry is offered at once, with no code change.
- **Agent assertions.** Kind (`wer`, `chrf`, `judge`, `timing`, `trend`), target, threshold.
- **Draft state.** The metadata is in the form. Turns, expectations, assertions and the features the author ticked are in a Zustand store made by `createDraftStore` (one per mounted editor, never a module singleton). Dirty means the draft differs from what was last loaded or saved.

### Actions

| Action | What it does |
|---|---|
| Save | `PUT /v1/voice/scenarios/{id}` (a new scenario: `POST`, then a `PUT` for the parts the create schema cannot carry, then the URL moves to the new id). The body holds only the keys of `schemas/voice-scenario.json`; the API decodes it strictly. |
| Validate | Local checks, no request: the contract schema (`postVoiceScenariosBody`), the form schema, no numeric `!=`, DTMF digits, overlap needs `startMs`. Findings go to the lint panel. |
| Compile | Saves first when the draft is dirty, then `POST …/compile`. A `422 lint_failed` carries `lint: [{level, rule, message}]`; a `422 invalid_scenario` from the save carries `issues`. Both land in the lint panel. |
| Run | `POST …/run` → `{runId}`. Disabled until the scenario is compiled and saved, while lint errors stand, and while no route serves it. A route with cost class `high` asks for confirmation first. |
| Replay | Opens `?panel=replay`. |
| Promote | `POST …/promote` → `{prUrl}`, shown as a link. A 403 says only an approver can promote. |
| Route request | Dialog, see below. |

**Lint panel.** Rule, level, the compiler's message and a fix hint for each finding (`model/lint.ts` keeps the hints per rule; an unknown rule gets a generic hint). The summary is a live region and says when Run is blocked.

**Run progress.** `RunPanel` mounts `useRunEvents(runId)` (SSE, `GET /v1/runs/{id}/events`) with `useRun` and `useRunStages` from `src/api/runs.ts`. Stage chips follow `com.forgeqa.stage.completed`; the run is finished when `overall` is `pass`, `fail`, `risk` or `kicked_back`. The summary line is a live region.

**Replay.** `ReplayPanel` shows two things.

- The replay page of the last call in `<iframe sandbox="" srcdoc>` (no scripts, no same-origin access). `GET …/replay` returns HTML, which `src/api` cannot read, so `model/replay.ts` fetches it through `useHttp().stream` with `Accept: text/html`. Its query key extends `voiceKeys.replay`, so every update or run that invalidates the replay refreshes it.
- A JSON viewer with the native twoway results and the agent-side results grouped by acceptance criterion, read from `useVoiceReplay` (the `replay.json` document of `pkg/lib/voice/replay`: `native`, `agent`, `verdicts`). When the server answers with HTML only, the viewer says the per-criterion data is not served yet and the iframe still works.

**needs_route.** The API stores `draft`, `compiled`, `run` or `promoted` and rejects a route that is not in the catalog, so `needs_route` is derived by the console: the scenario needs the `translation` feature when the caller and agent languages differ, plus the features ticked in the editor, and a route that speaks both language subtags (a route that lists no languages does not restrict them). When the selected route does not provide all of that, the editor shows an alert with **Route request…**, the header and the list show the status `needs_route` after a save, and Run is blocked. The dialog pre-fills the route user (the scenario name as a slug), the features and the languages, and posts `{dest, features, flags, languages, reason}` to `POST /v1/voice/route-requests`. The request becomes an approval of kind `route_request`.

### Routes and artifact sources

The routes tab is a table of the catalog (dest, features, languages, vendors, required secret names, enabled in, cost class, greeting lead-in) with an Add and an Edit dialog (`POST /v1/voice/routes`, `PUT /v1/voice/routes/{dest}`). The artifact sources tab is a table of the registry with an Add dialog (`POST /v1/voice/artifact-sources`): source, object suffix, required flag and well-known paths (`path` or `path:valueType`, comma-separated). Both dialogs are TanStack Form + Zod and show the API's message when it refuses.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | `GET`, `POST /v1/voice/scenarios`; `GET`, `PUT /v1/voice/scenarios/{id}` | list (`cursor`), create, read, replace |
| HTTP | `POST /v1/voice/scenarios/{id}/compile`, `/run`, `/promote`; `GET …/replay` | see Actions |
| HTTP | `GET`, `POST /v1/voice/routes`; `PUT /v1/voice/routes/{dest}` | catalog |
| HTTP | `GET`, `POST /v1/voice/artifact-sources` | registry |
| HTTP | `POST /v1/voice/route-requests` | route request |
| HTTP | `GET /v1/skills` | gate |
| HTTP | `GET /v1/runs/{id}`, `/stages`, `/events` (SSE) | run progress |
| Module | `src/modules/voice-studio/components/*` | `ScenarioListScreen`, `ScenarioEditorScreen`, `RoutesScreen`, `ArtifactSourcesScreen` |
| Module | `src/modules/voice-studio/model/*` | schemas, layout, route matching, lint, search schemas, draft store, wire body |

## Data

Nothing is stored in the browser except the draft in memory. The generated contract answers for `/v1/voice/*` are `zod.any()`, so `model/types.ts` parses them with loose Zod schemas that follow `docs/technical/api/voice-api.md` and keep unknown keys. The scenario schema accepts the A-018 shape (`timeline` holds the body) and the flat shape of the shared mock.

Request bodies are validated with `postVoiceScenariosBody` from `@forge-qa/contracts/voice`. That generated schema declares `expectations`, `agentAssertions` and `audio` as empty objects, and Zod drops keys a schema does not name, so a create through `useCreateVoiceScenario` would lose them; the studio therefore creates with the typed part and sends the whole body in a following `PUT`.

## Configuration

None. The route catalog, the artifact registry and the cost classes come from the project's `voice.yaml` through the API (`examples/.forge/qa/voice.yaml` seeds them).

## Failure modes

| What fails | What the studio does | What the user sees |
|---|---|---|
| `twoway-voice-e2e` is off | no voice request is sent | "Voice testing is off for this project" with an Enable link |
| Skill list fails | error state with Retry | the API message |
| Route catalog fails | error state with Retry | the API message |
| Artifact registry fails | the editor opens with suggestions off | a note above the expectations |
| `422 invalid_scenario` on save | nothing is compiled | each issue as a finding |
| `422 lint_failed` on compile | Run stays disabled | rule, message and hint per finding |
| `409 not_compiled`, run already active | the API message | an error line above the editor |
| `403` on promote | nothing changes | "Only an approver can promote a scenario." |
| Replay has no result (`404 no_result`) | empty state | "Nothing to replay yet" |
| Replay is HTML only | iframe loads, JSON viewer explains | "The server did not send per-criterion results for this replay yet." |
| SSE drops | the shared SSE client reconnects with `Last-Event-ID` | the run line shows the connection state |

## Observability

The console telemetry wrapper records `page_view` per resolved route and an `http.client` span per request (see `console-app-shell.md`). The studio adds no event of its own. Never logged: bearer tokens, secret values (route secrets are names only), email.

## Run and test locally

```bash
pnpm --filter @forge-qa/mock-api dev            # API on :8787
pnpm --filter @forge-qa/console dev             # console on :3100, open /qa/voice with twoway-voice-e2e enabled

pnpm --filter @forge-qa/console exec vitest run VoiceStudio     # component and model tests (MSW)
pnpm --filter @forge-qa/console exec playwright test --config src/modules/voice-studio/e2e/playwright.config.ts
pnpm --filter @forge-qa/console docs:shots -- --only 07         # docs/user/img/07-voice-studio.png
```

The shared mock handlers cover only the scenario list, read and create, the run start and the route list, so the Vitest suite adds MSW handlers for the rest in `src/modules/voice-studio/test/voice-api.ts`, shaped like `cmd/qa-api/handlers/voice`.
