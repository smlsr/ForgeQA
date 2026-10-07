---
area: api
ticket: A-001
trigger: red CI
severity: medium
status: new
seen-before: []
date: 2026-10-07
---
# Do not add `operationId` to an operation whose generated export a consumer already imports

**Pattern.** `packages/contracts` names each generated Zod export from `operationId`, or from method and path when there is none (`getProjectsByIdResponse`, `getTenantsResponse`). Adding `operationId: getProject` renamed the export to `getProjectResponse`, so `@forge-qa/testing`, `mock-api` and the console stopped type checking. Making `Tenant.id` required also broke a console test whose mock answers `{name}`.

**Rule.** After editing `api/openapi/*.yaml`, run `pnpm --filter @forge-qa/contracts gen` and `git diff --stat packages/contracts` to see what moved, then `pnpm turbo run typecheck test`. Keep existing export names (no new `operationId` on a path that already had a generated export), and loosen `required` lists rather than editing another ticket's fixture.

**Check.** `pnpm turbo run lint typecheck test` has no failure beyond the browser-missing `@forge-qa/ui` test.
