---
ticket: U-001
prompt: Implement U-001
branch: warp/U-001-FQA-282
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T20:30
---
# U-001 — Console app shell: TanStack Router SPA, providers, auth, switcher, nav

## Goal
`apps/web/console` is a working SPA: file-based TanStack Router, providers, bearer / API-key sign-in, a per-user project switcher that scopes every request, a gated Work / Proof / System nav, and the 401 / 403 / cross-project-404 / loading / coming-soon states, proven by Vitest + MSW and a Playwright smoke against mock-api.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `it("AC-1 …")` in `src/app/switcher.test.tsx` | `pnpm --filter @forge-qa/console test` | todo |
| AC-2 | `it("AC-2 …")` in `src/app/states.test.tsx` | `pnpm --filter @forge-qa/console test` | todo |
| AC-3 | `it("AC-3 …")` in `src/app/nav.test.tsx` | `pnpm --filter @forge-qa/console test` | todo |
| AC-4 | `it("AC-4 …")` in `src/app/coming-soon.test.tsx` | `pnpm --filter @forge-qa/console test` | todo |
| AC-5 | all of the above + `e2e/smoke.spec.ts` | `pnpm --filter @forge-qa/console test lint typecheck` and `pnpm --filter @forge-qa/console e2e` | todo |

## Files (all inside my lock units or the append-only list)
- `apps/web/console/src/main.tsx` — mounts the app
- `apps/web/console/src/app/**` — providers, router, shell, nav model, states, styles, generated route tree
- `apps/web/console/src/lib/**` — config, session (auth + HTTP client), dev fixture tokens, API error helpers
- `apps/web/console/src/routes/{__root,qa,qa_.login}.tsx`
- `apps/web/console/src/api/{projects,skills}.ts`
- `apps/web/console/e2e/**` — Playwright harness, docs-shots, task runner
- `apps/web/console/package.json` (deps `catalog:` only + scripts), `pnpm-workspace.yaml` catalog (append `@tanstack/router-generator`), `pnpm-lock.yaml` (generated)
- `tasks/U-001/**`, `docs/technical/console/console-app-shell.md`, `docs/user/console/console-app-shell.md`, `docs/user/img/00-shell-and-states.png`

## Steps
- [x] 1. Read ticket, spec, packages (platform auth/http, ui patterns, testing handlers, mock-api)
- [ ] 2. Dependencies and scripts (catalog append, console package.json, vitest config, route generator)
- [ ] 3. `lib/` session, config, dev tokens, API-error helpers — proves: unit tests
- [ ] 4. `api/projects.ts`, `api/skills.ts` — proves: AC-1, AC-3
- [ ] 5. `app/` providers, router, shell, nav, states, styles — proves: AC-1..AC-4
- [ ] 6. Routes `__root`, `qa`, `qa_.login`
- [ ] 7. Vitest + MSW tests per AC
- [ ] 8. Playwright harness (mock-api + vite), smoke over every nav route, zero console errors
- [ ] 9. `docs-shots` + `e2e/shot-routes.ts`; capture screen 00
- [ ] Docs: technical page, user page, screenshot
- [ ] Verify: AC commands, `make check`, self-review of the full diff
- [ ] RESULT.json filled, PR opened

## Decisions
- **Route tree location.** `FRONTEND.md` names `src/routeTree.gen.ts`, but no ignore rule exists for it and the root `.gitignore` is outside my locks. The generated tree is written to `src/app/routeTree.gen.ts` (plugin option `generatedRouteTree`) with a `.gitignore` in `src/app/`. Source: ticket locks > spec.
- **Generating the tree outside Vite.** `tsc`, ESLint and Vitest need the tree before any Vite run, so `e2e/tasks.mjs gen` runs `@tanstack/router-generator` (catalog append) and the `test`, `lint` and `typecheck` scripts call it first. The same runner reads the extra words in `pnpm … test lint typecheck` as step names (lesson `console--U-015--base-ui-and-gallery-test-setup`).
- **API-key sign-in.** No exchange endpoint exists in `api/openapi`. `exchangeApiKey` verifies the key with `GET /v1/projects` and then uses it as the bearer credential (same path as a pasted bearer token). Source: spec silent → simplest.
- **User identity in the header.** No `/v1/me`; the user menu shows the selected project key and Sign out. No email or subject is displayed or logged.
- **Badge source.** `GET /v1/dashboard` is untyped in OpenAPI and has no mock-api handler (501). The shell reads it through a tolerant reader (`approvalsPending`, `manualPending`, both optional) in `src/app/shell-counts.ts`, because `src/api/dashboard.ts` belongs to U-017 and is outside my locks. A failure shows no badge, with no retry. Playwright stubs the route so the smoke has zero console errors; Vitest uses an MSW override.
- **Project persistence.** The selected project is the `projectId` of the platform web session (memory + `sessionStorage`), so it survives a reload and ends with the session, per user. After sign-in the first project from `GET /v1/projects` is selected when none is stored or the stored one is gone.
- **Project switch.** `onProjectChange` removes every project-scoped query (first key element is a project id) and invalidates the rest. Sign-out clears the whole cache.
- **Fixture token picker.** The console cannot import `@forge-qa/testing` outside tests (boundary rule), so `src/lib/dev-tokens.ts` lists the seven documented fixture tokens, shown only when `import.meta.env.DEV` or `VITE_FIXTURE_TOKENS=1`.
- **Navigation hrefs.** Taken from `FORGEQA/ui/screens/screens.json` (Manual QA = `/qa/queue/manual`).

## Blockers
<!-- none yet -->

## Re-plans

## Verification

## Review
