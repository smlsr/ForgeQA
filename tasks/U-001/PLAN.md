---
ticket: U-001
prompt: Implement U-001
branch: warp/U-001-FQA-282
status: pr-open            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T20:45
---
# U-001 — Console app shell: TanStack Router SPA, providers, auth, switcher, nav

## Goal
`apps/web/console` is a working SPA: file-based TanStack Router, providers, bearer / API-key sign-in, a per-user project switcher that scopes every request, a gated Work / Proof / System nav, and the 401 / 403 / cross-project-404 / loading / coming-soon states, proven by Vitest + MSW and a Playwright smoke against mock-api.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `it("AC-1 switching to LOOM …")` in `src/app/switcher.test.tsx`; Playwright `AC-1 switching to LOOM …` | `pnpm --filter @forge-qa/console test` / `e2e` | pass |
| AC-2 | three `it("AC-2 …")` (401, 403, cross-project 404) in `src/app/states.test.tsx`; three Playwright `AC-2 …` | `pnpm --filter @forge-qa/console test` / `e2e` | pass |
| AC-3 | `it("AC-3 hides Voice …")` in `src/app/nav.test.tsx`; Playwright `AC-3 Voice is absent …` | `pnpm --filter @forge-qa/console test` / `e2e` | pass |
| AC-4 | `it("AC-4 clicking Voice …")` in `src/app/coming-soon.test.tsx`; Playwright `AC-4 a route no ticket has built …` | `pnpm --filter @forge-qa/console test` / `e2e` | pass |
| AC-5 | all of the above + `e2e/smoke.spec.ts` (`AC-5 every route in the nav …`) | `pnpm --filter @forge-qa/console test lint typecheck` and `pnpm --filter @forge-qa/console e2e` | pass |

## Files (all inside my lock units or the append-only list)
- `apps/web/console/src/main.tsx` — mounts the app
- `apps/web/console/src/app/**` — providers, router, shell, nav model, states, styles, generated route tree
- `apps/web/console/src/lib/**` — config, session (auth + HTTP client), dev fixture tokens, API error helpers
- `apps/web/console/src/routes/{__root,qa,qa_.login}.tsx`
- `apps/web/console/src/api/{projects,skills}.ts`
- `apps/web/console/e2e/**` — Playwright harness, docs-shots, task runner
- `apps/web/console/package.json` (deps `catalog:` only + scripts), `apps/web/console/vite.config.ts` (turns the router plugin on), `pnpm-workspace.yaml` catalog (append `@tanstack/router-generator`), `pnpm-lock.yaml` (generated)
- `tasks/lessons/console--U-001--*.md` (three new lessons)
- `tasks/U-001/**`, `docs/technical/console/console-app-shell.md`, `docs/user/console/console-app-shell.md`, `docs/user/img/00-shell-and-states.png`

## Steps
- [x] 1. Read ticket, spec, packages (platform auth/http, ui patterns, testing handlers, mock-api)
- [x] 2. Dependencies and scripts (catalog append, console package.json, vitest config, route generator)
- [x] 3. `lib/` session, config, dev tokens, API-error helpers — proves: unit tests
- [x] 4. `api/projects.ts`, `api/skills.ts` — proves: AC-1, AC-3
- [x] 5. `app/` providers, router, shell, nav, states, styles — proves: AC-1..AC-4
- [x] 6. Routes `__root`, `qa`, `qa_.login`
- [x] 7. Vitest + MSW tests per AC
- [x] 8. Playwright harness (mock-api + vite), smoke over every nav route, zero console errors
- [x] 9. `docs-shots` + `e2e/shot-routes.ts`; capture screen 00
- [x] Docs: technical page, user page, screenshot
- [x] Verify: AC commands, `make check`, self-review of the full diff
- [x] RESULT.json filled; branch pushed, PR opened by the environment from the `cursor/` mirror branch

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

- **Files outside the listed locks, kept to the minimum.** `vite.config.ts` must enable the router plugin (it was `router: false`); `package.json` needs scripts and deps (the ticket asks for the `docs:shots` script). The single Vitest config is `apps/web/console/vitest.config.ts` (package root, outside the written locks): CI runs a flagless `pnpm exec vitest run --passWithNoTests` from the package, which only finds a root config (it first lived in `e2e/vitest.config.ts`, which made 29 tests fail with `window is not defined` in CI). Setup is `src/lib/test-setup.ts`; `*.spec.ts` stays with Playwright.
- **Own project switcher.** `@forge-qa/ui/patterns/project-switcher` keeps its radio list open after a choice (Base UI default; the pattern passes no `closeOnClick`). `src/app/project-switcher.tsx` is the same markup with `closeOnClick`. Follow-up for the U-015 owner: add the prop to the pattern, then delete the copy.
- **Tabs style.** The vendored Tabs key off `data-selected`, Base UI rc.0 sets `data-active`; `login.tsx` passes `aria-selected:` classes. Same follow-up.
- **Screen 00 shot.** `/qa/login` is the one stable URL (the signed-in shell would show the dashboard once U-002 lands and drift).
- **Playwright and 4xx.** Chromium reports every 4xx/5xx response as a console error, so tests that provoke 401/403/404 declare the status (`problems.expectStatus`); any other console error or uncaught exception fails the test.

## Blockers
- `make docs-check` needs Docker (MkDocs build); not available on this runner. `go run ./cmd/docs-check` passes. Same as U-019.
- `pnpm install` needs Node >= 22.22 (jsdom 30 under `engineStrict`); verified on 22.22.2. Runner default is 22.14.
- `GET /v1/dashboard` has no handler in `@forge-qa/testing` / mock-api (501); tests and Playwright answer it themselves. The dashboard ticket should add the handler and the contract; then drop the stubs in `src/app/test/harness.tsx` and `e2e/stubs.ts`.

## Re-plans

## Verification
Run in `/tmp/wt-U-001` on Node 22.22.2.
- `pnpm --filter @forge-qa/console test lint typecheck`: 7 files, 40 tests passed; eslint clean; `tsc --noEmit` clean for `src` and `e2e`.
- `pnpm --filter @forge-qa/console e2e` (cold Vite cache too): 11 passed, zero console errors outside the declared 401/403/404 cases.
- `make frontend schemas-check`: 33 turbo tasks successful (all packages), `check-boundaries: no boundary violations`, `schemagen: 32 schemas up to date`.
- `make check`: fmt-check, vet, golangci-lint, go test, forbidden pass; `go run ./cmd/docs-check` ok; the Docker-based MkDocs build cannot run here (Blockers).
- `pnpm --filter @forge-qa/console docs:shots -- --only 00` wrote `docs/user/img/00-shell-and-states.png`; `-- --check --only 00` printed `ok 00`; a route still showing "Coming soon" is skipped with a notice (verified for the other 31 ids); an unknown id exits 2.
- Behaviour on `main`: `apps/web/console` was a placeholder `<main>FORGE-QA console</main>`; nothing to compare. Manual walk-through recorded as a Playwright video and screenshots (sign-in redirect, fixture sign-in, Voice gating, switcher, reload keeps LOOM, sign-out).

## Review
- Changed: the console app shell (router, providers, session, switcher, nav, states, sign-in), `api/projects.ts` and `api/skills.ts`, Vitest and Playwright harnesses, docs:shots, two docs pages and screen 00.
- Risks: the shell reads `GET /v1/dashboard` with a tolerant two-field reader until the dashboard ticket defines the body; the project-switcher copy and the tabs class override are small debts against `packages/ui`.
- Follow-ups: U-002 dashboard (handler, contract, drop the stubs, add `routes/qa.index.tsx`); U-017 owns the rest of `src/api/`; U-015 owner adds `closeOnClick` and fixes the Tabs state attribute.
- Lessons: `console--U-001--navigate-component-loops-on-fresh-props`, `console--U-001--query-removal-kills-started-queries`, `console--U-001--base-ui-rc0-sets-data-active-on-tabs`.
