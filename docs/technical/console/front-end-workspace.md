---
title: Front-end workspace
ticket: U-020
audience: technical
related: [P-001, P-019, U-001, U-015, U-016, U-018]
updated: 2026-10-06
---
# Front-end workspace

The pnpm + Turborepo workspace at the repository root that every console ticket builds in. It fixes the shared pieces once: one version catalog, one task pipeline, shared `tsconfig`, ESLint, Vite and Tailwind presets, and two checks that keep packages inside the dependency rules of `FORGEQA/spec/FRONTEND.md` section 4. It also holds the empty `@forge-qa/console` package so later tickets can work in parallel.

## How it works

```mermaid
flowchart LR
  make["make check"] --> fe["make frontend"]
  fe --> install["pnpm install --frozen-lockfile"]
  fe --> turbo["pnpm turbo run lint typecheck test"]
  fe --> cb["node scripts/check-boundaries.mjs"]
  turbo --> lint["lint: ESLint per package"]
  lint --> bnd["boundaries/dependencies: imports"]
  lint --> cat["forge-qa/catalog-only: package.json"]
  cb --> graph["package.json dependency graph"]
```

`make check` appends the `frontend` gate through `mk/frontend.mk` (the extension point of the Makefile). The gate skips itself when the repo has no `package.json`.

Workspace packages are `apps/web/*`, `packages/*`, `services/*` and `tooling/*`. Third-party versions live once in the `catalog:` block of `pnpm-workspace.yaml`; a package writes `"catalog:"`. Internal packages use `workspace:*`.

Strict resolution is switched on in `pnpm-workspace.yaml`, where an `.npmrc` would otherwise hold it: `hoist: false`, no public hoisting, `strictPeerDependencies: true`, `autoInstallPeers: false`, `engineStrict: true`. A package that imports something it did not declare fails to resolve it.

### Task pipeline

`turbo.json` defines `build`, `lint`, `typecheck`, `test`, `e2e` and `gen`.

| Task | Depends on | Outputs | Cached |
|---|---|---|---|
| `build` | `^build` | `dist/**`, `bin/web/**` | yes |
| `lint`, `typecheck`, `test` | `^build` | none | yes |
| `e2e` | `build` | none | no |
| `gen` | `^gen` | `src/generated/**` | yes |

`tooling/eslint` also builds itself before `lint` and `test`, because its own lint run loads its compiled config.

The console builds into `bin/web/console` (already git-ignored), where `qa-api` can pick the static files up later.

The remote cache is opt-in: Turborepo uses it only when `TURBO_TOKEN` and `TURBO_TEAM` (and optionally `TURBO_API`) are set. CI passes without them.

### Tooling packages

| Package | Provides |
|---|---|
| `@forge-qa/tsconfig` | `base.json` (strict, `noUncheckedIndexedAccess`, `verbatimModuleSyntax`), `react-library.json` (adds DOM and `react-jsx`), `vite-app.json` |
| `@forge-qa/eslint-config` | `base`, `react`, `boundaries`, `catalog-only` (subpath exports, no barrel) |
| `@forge-qa/vite-config` | `app`: `forgeQaApp(options)` returns a Vite config |
| `@forge-qa/tailwind-config` | `preset.css` (Tailwind v4 entry) and `vite`: `forgeQaTailwind()` |

`forgeQaApp` turns the React Compiler on through the React plugin, adds the TanStack Router plugin only when `router` is set, keeps the `VITE_` env prefix, serves on the port of `QA_CONSOLE_ADDR` (default 3100) and proxies `/otlp` to the collector's OTLP/HTTP endpoint (`http://localhost:4318`) in dev. The Compiler plugin stays in this preset so every app, and a future WXT extension, share it.

The Tailwind preset declares no tokens. An app imports the preset, then `@forge-qa/ui/tokens` once U-015 has merged.

### Boundary rules

The rule table is `tooling/eslint/src/boundary-rules.json`. ESLint and `scripts/check-boundaries.mjs` both read it, so the two checks cannot drift.

| Element | Path | May depend on |
|---|---|---|
| `app` | `apps/web/*` | features, api, ui, contracts, platform |
| `features` | `packages/features` | api, ui, contracts, platform |
| `api` | `packages/api` | contracts, platform |
| `ui` | `packages/ui` | platform |
| `contracts` | `packages/contracts` | platform |
| `platform` | `packages/platform` | nothing internal |
| `testing` | `packages/testing` | contracts, platform |
| `service` | `services/*` | contracts, platform, testing |

- ESLint (`boundaries/dependencies`) checks every import, by package name (`@forge-qa/contracts/run`) and by relative path. A violation reads `ui → platform only. ui must not import "@forge-qa/contracts/run"`.
- Test files (`*.test.ts(x)`, `test/`, `tests/`, `e2e/`) may also import `@forge-qa/testing`.
- `check-boundaries.mjs` checks `dependencies`, `peerDependencies`, `optionalDependencies` and `devDependencies` of every workspace `package.json`. `testing` and `tooling` packages are allowed as `devDependencies` anywhere. A package in a folder that is no known element (for example `packages/widgets`) fails.
- `packages/api` and `packages/features` do not exist yet; only a second app creates them.
- Index files may not re-export (`export *`, `export { default }`, `export default`): packages expose subpath exports.

### Catalog-only versions

`forge-qa/catalog-only` runs through ESLint on every `package.json`. A third-party spec that is not `catalog:` or `workspace:` fails with `declare third-party versions in pnpm-workspace.yaml catalog`.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| CLI | `pnpm turbo run build lint typecheck test` | all packages, cached |
| CLI | `node scripts/check-boundaries.mjs [--root <dir>]` | exit 0 clean, 1 violation, 2 layout error |
| Make | `make frontend` | part of `make check` |
| ESLint | `boundaries/dependencies`, `forge-qa/catalog-only`, `no-restricted-syntax` (barrels) | from `@forge-qa/eslint-config` |
| Vite | `forgeQaApp({ router, port, otlpProxy, outDir, plugins })` | from `@forge-qa/vite-config/app` |

A package lints itself with an `eslint.config.mjs` like this:

```js
import { base } from "@forge-qa/eslint-config/base";
import { boundaries } from "@forge-qa/eslint-config/boundaries";
import { react } from "@forge-qa/eslint-config/react";

export default [...base, ...react, ...boundaries()];
```

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `QA_CONSOLE_ADDR` | `:3100` | console dev and preview port (existing key) | no |
| `TURBO_TOKEN`, `TURBO_TEAM`, `TURBO_API` | unset | remote Turborepo cache, opt-in | token |

No new FORGE-QA config key is added.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| A package imports across a boundary | `turbo run lint` fails | file, line and `ui → platform only` style message |
| A package.json edge breaks a rule | `check-boundaries.mjs` exits 1 | `boundary violation: packages/ui/package.json: ...` |
| A package declares `"zod": "^3.22.0"` | `turbo run lint` fails | `declare third-party versions in pnpm-workspace.yaml catalog` |
| `pnpm-lock.yaml` is out of date | `pnpm install --frozen-lockfile` fails | pnpm names the changed manifest; run `pnpm install` and commit the lockfile |
| Remote cache unreachable | Turborepo runs the task locally | a cache warning, no failure |

## Observability

None at runtime. Turborepo prints cache hits and misses per task; a second identical run ends with `FULL TURBO`.

## Run and test locally

```bash
pnpm install
pnpm turbo run build lint typecheck test   # run twice: the second run is all cache hits
node scripts/check-boundaries.mjs
pnpm --filter @forge-qa/console dev        # http://localhost:3100
make check                                 # includes the front-end gate
```

Tests live next to each tooling package: boundary and catalog fixtures in `tooling/eslint/test/`, preset smoke tests in `tooling/tsconfig/test/`, `tooling/vite/test/` and `tooling/tailwind/test/`.
