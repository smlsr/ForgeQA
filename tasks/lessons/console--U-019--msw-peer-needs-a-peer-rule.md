---
area: console
ticket: U-019
trigger: re-plan
severity: low
status: new
seen-before: [console--U-016--pin-tools-to-the-runner-node.md]
date: 2026-10-06
---
# A catalog dependency can clash with an optional peer range of another catalog dependency

**Pattern.** The catalog pins `msw ^3.0.2`, but `@vitest/mocker` (a dependency of every `vitest`) declares an optional peer `msw ^2.4.9`. With `strictPeerDependencies: true`, the first package to list both `msw` and `vitest` made `pnpm install` fail for the whole workspace. The catalog line alone looked fine because no package had used it yet.

**Rule.** The first ticket to install a catalog dependency runs `pnpm install` before writing code and reads the peer warnings. Fix a clash with a narrow `peerDependencyRules.allowedVersions` entry that names the one pair (`"@vitest/mocker>msw": "3"`), with a comment that says why. Never switch off `strictPeerDependencies`.

**Check.** `pnpm install --frozen-lockfile` exits 0 on a clean clone.
