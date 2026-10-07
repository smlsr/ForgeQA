---
area: console
ticket: U-015
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# Check Base UI popups, labels and a cold Vite cache before trusting a green component test

**Pattern.** Four things looked fine in code and failed in the first real run: (1) a `<label>` wrapped around a Base UI checkbox, radio or switch did not name it (they are role elements, not inputs); (2) a Base UI `Portal` given `container={null}` renders nothing instead of falling back to `document.body`; (3) the first Playwright test against a fresh Vite dev server died because dependency re-optimisation reloaded the page and the first render ran with two copies of React; (4) `pnpm <pkg> test lint typecheck` passes `lint typecheck` to the last command of the `test` script, so Playwright treated them as test filters.

**Rule.** Name Base UI toggles with `ControlLabel` from `@forge-qa/ui/primitives/label`, never a bare wrapping label. Spread `usePortalProps()` onto Portal parts so the container prop is absent, not null. List every gallery dependency in `optimizeDeps.include` and warm the page in Playwright `globalSetup`. When a ticket's command appends words to `test`, make the script read them as step names. Run axe in Chromium as well as jsdom: jsdom cannot compute colour contrast.

**Check.** `rm -rf packages/ui/node_modules/.vite && CI=1 pnpm --filter @forge-qa/ui test lint typecheck` passes on a cold cache, and `tests/a11y/a11y.test.tsx` plus `tests/visual/a11y.spec.ts` cover every new component in both themes.
