---
area: console
ticket: A-001
trigger: red CI
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# Replace a stub response schema and the shared mock fixtures in the same change

**Pattern.** The frozen OpenAPI stubs for `/v1/tenants` and `/v1/audit` generated `zod.any()` responses, so `packages/testing` fixtures and the console API tests drifted from the real shape (`at` and `target` instead of `createdAt` and `payload`, no `createdAt` on a tenant). Writing the full schema made three console tests fail.

**Rule.** When a ticket turns a stub response into a full schema, regenerate `packages/contracts`, then run `pnpm turbo run lint typecheck test` and fix the shared handlers and fixtures (`packages/testing/src/fixtures`, `handlers`) to emit the documented shape, in the same PR.

**Check.** `pnpm turbo run lint typecheck test` is green after `pnpm --filter @forge-qa/contracts run gen`.
