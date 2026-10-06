---
ticket: U-015
prompt: Implement U-015
branch: warp/U-015-FQA-239
status: planning
updated: 2026-10-06T18:55
---
# U-015 — packages/ui: tokens, vendored shadcn on Base UI, Tailwind v4 preset, patterns

## Goal
`@forge-qa/ui` exists in `packages/ui` with brand tokens (light + dark), 19 vendored primitives on Base UI behind a `PortalContainerProvider`, the listed patterns and form bindings, a Vite gallery that renders every component from fixtures, axe checks per component, and Playwright visual baselines.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `AC-1 …` per component in `tests/a11y/a11y.test.tsx` (jsdom axe, light + dark) and `tests/visual/a11y.spec.ts` (axe in Chromium on the gallery, with colour contrast) | `pnpm --filter @forge-qa/ui test` | todo |
| AC-2 | `AC-2 …` in `tests/portal/portal.test.tsx` (Dialog inside a shadow root) | `pnpm --filter @forge-qa/ui test` | todo |
| AC-3 | `AC-3 …` in `tests/visual/status-chip.spec.ts` (changed colours fail the screenshot comparison) | `pnpm --filter @forge-qa/ui test` | todo |
| AC-4 | `AC-4 …` in `tests/components/evidence-viewer.test.tsx` | `pnpm --filter @forge-qa/ui test` | todo |
| AC-5 | boundary lint + typecheck + test | `pnpm --filter @forge-qa/ui test lint typecheck` | todo |

## Files (all inside my lock units or the append-only list)
- `packages/ui/` — the package: `src/{tokens,primitives,patterns,forms,lib,fixtures}`, `gallery/`, `tests/`
- `tasks/U-015/` — this plan and RESULT.json
- `docs/technical/console/packages-ui.md` — technical page
- `pnpm-workspace.yaml` (catalog, append-only) and `pnpm-lock.yaml` (generated)

## Steps
- [ ] 1. Package scaffold (manifest, tsconfig, eslint, vitest, exports map) and tokens (CSS + TS, light/dark)
- [ ] 2. Primitives on Base UI with PortalContainerProvider
- [ ] 3. Patterns (shell, states, status chip, table, timeline, matrix, viewers, charts, editors)
- [ ] 4. Forms (TanStack Form + Zod bindings)
- [ ] 5. Gallery + fixtures
- [ ] 6. Tests: component, a11y, portal (AC-2), EvidenceViewer (AC-4), tokens contrast, exports
- [ ] 7. Playwright visual baselines + AC-3 negative + axe in Chromium
- [ ] Docs: technical page `docs/technical/console/packages-ui.md`
- [ ] Verify: AC commands, `make check`, self-review
- [ ] RESULT.json filled, PR opened

## Decisions
- `@forge-qa/platform` does not exist on `main` yet. `ui` keeps its own tiny `cn` helper and imports nothing internal, which satisfies "imports nothing but @forge-qa/platform". When platform ships utils, `lib/cn.ts` can re-export it.
- The Tailwind v4 preset (`tooling/tailwind/preset.css`) is outside the locks and already says tokens come from `@forge-qa/ui/tokens.css`; the ui package therefore ships `tokens.css` (`@theme` + light/dark variables, `@source` of its own components) and does not edit the preset.
- Packages expose source (`.tsx`) through wildcard subpath exports; the console's Vite compiles them. No barrel files.
- Spec design uses a purple for "awaiting"; the rules say no purple. Awaiting uses a slate blue (#3F5B7A); every status also has a distinct icon and a text label.
- Base UI has no Drawer in the pinned release: Drawer is a Dialog positioned at an edge.
- Monaco is loaded with a dynamic `import()` only when a CodeEditor or DiffEditor mounts; jsdom tests render the loading fallback.
- Fonts come from `@fontsource/ibm-plex-*` so the gallery and baselines are offline and deterministic.
- `pnpm test` runs Vitest (component, a11y, portal) then Playwright (visual, axe in Chromium) so AC-5's single command covers visual tests.

## Blockers
<!-- none yet -->

## Re-plans

## Verification

## Review
