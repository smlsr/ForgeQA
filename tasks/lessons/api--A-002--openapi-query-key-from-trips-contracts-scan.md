---
area: api
ticket: A-002
trigger: other
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# A query parameter named `from` in OpenAPI breaks the contracts import scan
**Pattern.** Declaring `from` as a query parameter makes orval emit `"from": zod...`, and `packages/contracts/test/imports.test.ts` finds `from"` followed by text and a later quote with its `from|import` regex, so AC-4 fails with an offender such as `src/generated/runs.ts: : zod.string().datetime({})...`.
**Rule.** Do not declare a parameter or property literally named `from` (or `import`) in `api/openapi/*.yaml`. Describe the filter in the operation description and read it in the handler, or name it `since`/`after` when the ticket allows. Always run `pnpm gen` and the contracts tests after an OpenAPI edit.
**Check.** `cd packages/contracts && pnpm gen && pnpm test` is green.
