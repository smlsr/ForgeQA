---
ticket: U-015
prompt: Implement U-015
branch: warp/U-015-FQA-239
status: verifying
updated: 2026-10-06T19:45
---
# U-015 — packages/ui: tokens, vendored shadcn on Base UI, Tailwind v4 preset, patterns

## Goal
`@forge-qa/ui` exists in `packages/ui` with brand tokens (light + dark), 19 vendored primitives on Base UI behind a `PortalContainerProvider`, the listed patterns and form bindings, a Vite gallery that renders every component from fixtures, axe checks per component, and Playwright visual baselines.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `tests/a11y/a11y.test.tsx`: `AC-1 <Component> (<kind>) renders its fixture in the light|dark theme without violations` and `... with its popup open ...` (jsdom axe, 100 tests). `tests/visual/a11y.spec.ts`: `AC-1 the whole gallery has no serious or critical violations in the light|dark theme`, `AC-1 every section on its own, <theme> theme, popups opened` (Chromium axe with colour contrast) | `pnpm --filter @forge-qa/ui test lint typecheck` | pass |
| AC-2 | `tests/portal/portal.test.tsx`: `AC-2 opened dialog content mounts inside the shadow root, not in document.body`, `AC-2 focus moves into the dialog and Tab keeps cycling inside the shadow root`, `AC-2 Escape closes ...`, `AC-2 without a provider ...`. `tests/visual/shadow-root.spec.ts`: the same in Chromium with real Tab | same | pass |
| AC-3 | `tests/visual/status-chip.spec.ts`: `AC-3 changing a StatusChip colour fails the screenshot comparison until the baseline is updated`, `AC-3 the changed colour really reaches the chip`; documented command `pnpm --filter @forge-qa/ui test:visual:update` | same | pass |
| AC-4 | `tests/components/evidence-viewer.test.tsx`: `AC-4 the tree shows nested suites and a status for every case`, `AC-4 the failure is expandable ...`, `AC-4 selecting a chapter seeks the video to its start time` and 8 more; `tests/visual/evidence.spec.ts` in Chromium with a real WebM | same | pass |
| AC-5 | `tests/components/package.test.ts`: `AC-5 src imports only declared third-party packages, relative files and @forge-qa/platform`, `AC-5 the manifest depends on no internal package other than @forge-qa/platform`; ESLint `boundaries/dependencies` through `lint`; `typecheck` | same | pass |

## Files (all inside my lock units or the append-only list)
- `packages/ui/` — the package: `src/{tokens,primitives,patterns,forms,lib,fixtures}`, `gallery/`, `tests/`
- `tasks/U-015/` — this plan and RESULT.json
- `docs/technical/console/packages-ui.md` — technical page
- `pnpm-workspace.yaml` (catalog, append-only) and `pnpm-lock.yaml` (generated)

## Steps
- [x] 1. Package scaffold (manifest, tsconfig, eslint, vitest, exports map) and tokens (CSS + TS, light/dark)
- [x] 2. Primitives on Base UI with PortalContainerProvider
- [x] 3. Patterns (shell, states, status chip, table, timeline, matrix, viewers, charts, editors)
- [x] 4. Forms (TanStack Form + Zod bindings)
- [x] 5. Gallery + fixtures
- [x] 6. Tests: component, a11y, portal (AC-2), EvidenceViewer (AC-4), tokens contrast, exports
- [x] 7. Playwright visual baselines + AC-3 negative + axe in Chromium
- [x] Docs: technical page `docs/technical/console/packages-ui.md`
- [x] Verify: AC commands, `make frontend` (the front-end part of `make check`), self-review
- [x] RESULT.json filled
- [ ] PR opened

## Decisions
- `@forge-qa/platform` has no class-name helper (its utils are formatting and `assertNever`), so `ui` keeps its own `cn` and imports nothing internal. That satisfies "imports nothing but @forge-qa/platform"; a test and the boundary lint enforce it.
- The Tailwind v4 preset (`tooling/tailwind/preset.css`) is outside the locks and already says tokens come from `@forge-qa/ui/tokens.css`; the ui package therefore ships `tokens.css` (`@theme` + light/dark variables, `@source` of its own components) and does not edit the preset.
- Packages expose source (`.tsx`) through wildcard subpath exports; the console's Vite compiles them. No barrel files.
- Spec design uses a purple for "awaiting"; the rules say no purple. Awaiting uses a slate blue (#3F5B7A); every status also has a distinct icon and a text label.
- Base UI has no Drawer in the pinned release: Drawer is a Dialog positioned at an edge.
- Monaco is loaded with a dynamic `import()` only when a CodeEditor or DiffEditor mounts; jsdom tests render the loading fallback.
- Fonts come from `@fontsource/ibm-plex-*` so the gallery and baselines are offline and deterministic.
- `pnpm test` runs Vitest (component, a11y, portal) then Playwright (visual, axe in Chromium) so AC-5's single command covers visual tests. The command in the ticket, `pnpm --filter @forge-qa/ui test lint typecheck`, would hand `lint typecheck` to Playwright as test filters, so `test` is `node scripts/run.mjs test`, which reads extra words as step names (test, lint, typecheck).
- Axe cannot compute colour contrast in jsdom, so AC-1 has two layers: jsdom axe over every fixture (structure, names, roles) and Chromium axe over the gallery (contrast included), light and dark, closed and popup-open.
- Base UI rc.0 puts unnamed focus-guard spans around popups; axe flags them as unnamed buttons. They are the single documented axe exclusion (`[data-base-ui-focus-guard]`).
- Base UI renders checkbox, radio and switch as role elements, so a wrapping `<label>` does not name them; `ControlLabel` (Field.Root + Field.Label) is the supported way and the fixtures use it.
- Base UI's Toast close button is `aria-hidden` until hover while still focusable; the primitive overrides it.
- Screen 00 uses purple for "awaiting"; the brand rules forbid it. Decision recorded above (slate blue plus icon plus word).
- Monaco: `monaco-editor/editor/editor.main` with three Vite `?worker` entries (editor, json, ts). Editor token colours come from the status tokens so the editors pass contrast too.
- Gallery dependencies are pre-bundled (`optimizeDeps.include`) and Playwright warms the page in `globalSetup`; otherwise Vite's first-load re-optimisation reload renders against two copies of React and fails the first test.
- Visual baselines are Linux Chromium PNGs with `maxDiffPixelRatio` 0.002; fonts come from `@fontsource`, not the network.
- U-020's `yaml` catalog entry (added by U-016, ^2.8.0) is reused; a second `yaml` line made pnpm refuse to parse the workspace file.

## Blockers
None inside the ticket. Operational: the Playwright part of `pnpm test` needs Chromium on the machine (`pnpm --filter @forge-qa/ui exec playwright install --with-deps chromium`) and Node >= 22.22 (jsdom 30, `engineStrict`). The CI image for `make check` must provide both; `mk/frontend.mk` is not mine to change.

## Re-plans

## Verification
- `pnpm --filter @forge-qa/ui test lint typecheck` (cold Vite cache, `CI=1` so Playwright starts its own server): Vitest 9 files / 203 tests pass; Playwright 36 tests pass; ESLint and `tsc --noEmit` clean. Log: `/opt/cursor/artifacts/u015-ac5-test-lint-typecheck.log`.
- `make frontend` (frozen lockfile install, `turbo run lint typecheck test` over 27 tasks, `check-boundaries`): exit 0, "6 packages, no boundary violations" before rebase; re-run after rebase on `35c3250`. Log: `/opt/cursor/artifacts/u015-make-frontend.log`.
- `go run ./cmd/docs-check`: ok. `make docs-check` stops at the MkDocs docker build, which this runner cannot start (no docker socket).
- AC-3 live: setting `--fqa-pass` to `#B45309` in `tokens.css` made `status chips match the light baseline` fail with "1137 pixels (ratio 0.02 of all image pixels) are different" and a diff image; the value was restored. Logs and images: `/opt/cursor/artifacts/u015-ac3-*`.
- Update mode never rewrites a baseline through the negative test: `pnpm test:visual:update` left both StatusChip PNGs byte-identical (md5 checked).
- Negative control for AC-2: with `<Dialog modal={false}>` the portal Tab test fails at "Tab 4: focus is inside the dialog"; with the real Dialog it passes.
- Real Chromium: zero console errors or warnings across every gallery section, both themes (`tests/visual/console.spec.ts`).

## Review
- Changed: new package `packages/ui` (20 primitives, 20 patterns plus 5 form fields, tokens, gallery, 3 test layers), `pnpm-workspace.yaml` catalog (append-only), `pnpm-lock.yaml` (generated), technical page.
- Why: one visual language and one a11y baseline for all 32 screens, and portals that work in a shadow root.
- Risks: Base UI is a release candidate (`1.0.0-rc.0`, pinned in the catalog by U-020); three workarounds (toast close button, focus-guard exclusion, `ControlLabel`) are documented and tested, and should be revisited at 1.0. TanStack Table v9 is new: `DataTable` hides its API behind plain column objects. Baselines depend on Chromium rasterisation; a Playwright upgrade can need `test:visual:update`.
- Follow-ups: U-001 adds `@forge-qa/ui` to the console and imports `tokens.css`; `mk/frontend.mk` or the CI image should run `playwright install --with-deps chromium` (not in this ticket's locks).
- Lessons: `tasks/lessons/console--U-015--base-ui-and-gallery-test-setup.md`.
