---
area: console
ticket: U-018
trigger: re-plan
severity: medium
status: new
seen-before: []
date: 2026-10-06
---
# jsdom in the catalog needs Node 22.22+, but cloud runners default to Node 22.14

**Pattern.** `pnpm-workspace.yaml` pins `jsdom ^30.1.2` with `engineStrict: true`. jsdom 30 requires Node `^22.22.2 || ^24.15.0 || >=26`. The default `node` on the cloud runners is 22.14, so the first package that lists `jsdom` makes `pnpm install` fail for every package in the workspace, and `make check` fails with it.

**Rule.** Before adding `jsdom` (or any dependency with a stricter `engines.node`) to a package, run `pnpm install` on the runner's default Node. If it fails, test without it: React hooks over `useSyncExternalStore` render with `react-dom/server`, and logic belongs in framework-free stores that need no DOM. If a ticket truly needs a DOM, use `~/.nvm/versions/node/v22.22.2` and record the Node requirement in the ticket's PLAN.md Blockers so a person raises the runner version first.

**Check.** `node -v` on the runner satisfies every `engines.node` in `pnpm-lock.yaml` (`pnpm install --frozen-lockfile` exits 0).
