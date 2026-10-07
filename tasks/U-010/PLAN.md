---
ticket: U-010
prompt: Implement U-010 (Warp shuttle, FQA-344)
branch: warp/U-010-FQA-344
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T15:30
---
# U-010 — Voice Scenario Studio: timeline, compile lint, run, replay, routes, artifacts

## Goal
`/qa/voice` is hidden unless the `twoway-voice-e2e` skill is on (a "skill disabled" page with an enable link otherwise). With it on, a QA engineer lists scenarios, edits one on a turn timeline, compiles it and reads the lint results, runs it with live progress, opens the replay (iframe plus per-AC JSON), promotes it, and maintains the route catalog and the artifact registry. Built to screen 07 (`FORGEQA/ui/screens/07-voice-studio.png`), proven with Vitest + MSW and a Playwright smoke.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `VoiceStudio gating` in `VoiceStudio.gating.test.tsx` | `pnpm --filter @forge-qa/console exec vitest run VoiceStudio` | pending |
| AC-2 | `VoiceStudio editor` AC-2 in `VoiceStudio.editor.test.tsx` | same | pending |
| AC-3 | `VoiceStudio compile` AC-3 in `VoiceStudio.compile.test.tsx` | same | pending |
| AC-4 | `VoiceStudio replay` AC-4 in `VoiceStudio.replay.test.tsx` | same | pending |
| AC-5 | `VoiceStudio route request` AC-5 in `VoiceStudio.needs-route.test.tsx` | same | pending |
| AC-6 | all of the above plus list, expectations autocomplete, run progress, routes and artifact-source tests; Playwright `voice-studio.spec.ts` | vitest filter above; `pnpm --filter @forge-qa/console e2e` | pending |

## Files (inside the lock units)
- `apps/web/console/src/modules/voice-studio/**` — `model/` (schemas, timeline logic, search schemas, Zustand store factory), `components/`, tests
- `apps/web/console/src/routes/qa.voice.index.tsx`, `qa.voice.$id.tsx`, `qa.voice.routes.tsx`, `qa.voice.artifact-sources.tsx`
- `docs/technical/console/voice-scenario-studio.md`, `docs/user/console/voice-scenario-studio.md`, `docs/user/img/07-voice-studio.png`
- `tasks/U-010/**`

## Steps
- [x] 1. Read ticket, FRONTEND.md, screen 07, VOICE-TWOWAY.md, A-018 voice API, `src/api/voice.ts`, shell, ui patterns
- [ ] 2. `model/`: schemas, timeline layout/reorder, route matching, lint hints, search schemas, store factory
- [ ] 3. Gate + list + tabs (AC-1)
- [ ] 4. Editor: metadata form, timeline, turn editor, expectations (autocomplete), assertions (AC-2)
- [ ] 5. Compile + lint panel, Run with SSE progress, Replay, Promote (AC-3, AC-4)
- [ ] 6. Route request dialog + needs_route (AC-5)
- [ ] 7. Routes tab and artifact-source dialogs
- [ ] 8. Vitest per AC; Playwright smoke
- [ ] 9. Docs and screenshot
- [ ] 10. Verify, self-review, RESULT.json, push, PR

## Decisions
- **Response schemas.** The generated `@forge-qa/contracts/voice` answers are `zod.any()` (the OpenAPI leaves them open). The module parses them with loose local Zod schemas (`model/types.ts`) that follow `docs/technical/api/voice-api.md` and tolerate the shared mock's flatter scenario shape. Request bodies are validated with `postVoiceScenariosBody` from `@forge-qa/contracts/voice`.
- **`needs_route` is a UI status.** The A-018 API has `draft | compiled | run | promoted` and rejects a route that is not in the catalog. The studio derives `needs_route` from the scenario: a route is missing when no catalog route provides the required features (`translation` when the caller and agent languages differ, plus features ticked in the editor) and both language subtags. The editor, the list chip and the route picker show it, and the Route request dialog pre-fills features and languages.
- **Replay HTML.** `GET /v1/voice/scenarios/{id}/replay` returns HTML (A-018) and `useVoiceReplay` asks for JSON. The iframe gets the HTML through `useHttp().stream` with `Accept: text/html` in a module hook whose key extends `voiceKeys.replay`, so run and update invalidations reach it. The per-AC JSON viewer reads `useVoiceReplay` (the replay `Document`: `native`, `agent`); when the server answers HTML only, the viewer says the per-AC data is not served yet. Follow-up for the owner of `src/api/voice.ts` (not in my locks): add `replayHtml` there.
- **Run progress.** `POST run` returns `{runId, status, scenarioId}`; progress is `useRunEvents` (SSE) plus `useRun` / `useRunStages` from `src/api/runs.ts`. "Finished" is `overall` in pass | fail | risk | kicked_back.
- **High-cost runs.** A route with cost class `high` asks for confirmation before Run (the spec's `--allow-costly`/approver rule is enforced by the server).
- **Draft state.** TanStack Form holds the metadata (name, ACs, languages, route) validated with the contract schema; a module Zustand store factory (`createDraftStore`, one per mounted editor) holds turns, expectations, assertions, the selected turn and ticked features. Nothing that Query or the URL owns is in it.
- **URL state.** `validateSearch` (Zod) on every route: list `{status, q, cursor}`, editor `{turn, panel}`, routes `{q, edit, add}`, artifact sources `{add}`.
- **Test files are named `VoiceStudio.*.test.tsx`** so the vitest filter `VoiceStudio` of AC-6 selects them.

## Blockers
- **Lock escape (U-001 placeholders).** `src/app/coming-soon.test.tsx` ("AC-4 clicking Voice shows Coming soon · /qa/voice") and `e2e/smoke.spec.ts` ("AC-3 … Voice … Coming soon · /qa/voice") assert that `/qa/voice` has no page. This ticket adds that page, so both must change. Escaped: `apps/web/console/src/app/coming-soon.test.tsx`, `apps/web/console/e2e/smoke.spec.ts`.
- **AC-6 command.** `pnpm --filter @forge-qa/console test -- VoiceStudio` fails: `e2e/tasks.mjs` reads every extra word as a step name (`unknown step: VoiceStudio`). Use `pnpm --filter @forge-qa/console exec vitest run VoiceStudio` until the runner passes a filter through. Escaped: `apps/web/console/e2e/tasks.mjs`.
- **Playwright wiring.** `playwright.config.ts` only matches `e2e/**/*.spec.ts`, outside my locks. The smoke is written in `src/modules/voice-studio/e2e/voice-studio.spec.ts` with its own config that reuses the stack, and moves to `e2e/voice-studio.spec.ts` once the lock is widened. Escaped: `apps/web/console/e2e/voice-studio.spec.ts`.
- `pnpm install` needs Node >= 22.22 (jsdom 30 under `engineStrict`); verified on 22.22.2.
- The shared mock handlers (`packages/testing`) lack compile, replay, promote, route-requests, artifact-source and PUT routes, and their scenario shape is flatter than A-018's; the tests add MSW overrides in `src/modules/voice-studio/test/`.

## Re-plans

## Verification

## Review
