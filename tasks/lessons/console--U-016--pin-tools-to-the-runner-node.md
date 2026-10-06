---
area: console
ticket: U-016
trigger: re-plan
severity: low
status: new
seen-before: [console--U-018--jsdom-needs-newer-node.md]
date: 2026-10-06
---
# Pin build tools to a version the runner Node can install

**Pattern.** The newest orval (and every 7.14+ release) declares `engines.node >=22.18`. `pnpm-workspace.yaml` sets `engineStrict: true` and the runner default is Node 22.14, so adding the latest orval would have failed `pnpm install` for the whole workspace.

**Rule.** Before adding a tool to the catalog, read `npm view <pkg>@<version> engines.node` and pick the newest version the runner Node satisfies. Pin it exactly (no caret) and put the reason in a comment next to the catalog line.

**Check.** `node -v` on the runner satisfies every `engines.node` in `pnpm-lock.yaml`: `pnpm install --frozen-lockfile` exits 0.
