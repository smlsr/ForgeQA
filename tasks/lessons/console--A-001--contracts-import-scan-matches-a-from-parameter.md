---
area: console
ticket: A-001
trigger: red CI
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# Regenerate packages/contracts and run its tests before the PR when an OpenAPI path gains a `from` parameter

**Pattern.** `packages/contracts/test/imports.test.ts` scanned generated sources with `(?:from|import)\s*\(?\s*["']`, which also matches the JSON key `"from": zod...` that orval writes for a query parameter named `from`. GET /v1/audit documents `from` and `to`, so the import test failed with a bogus offender.

**Rule.** After any change under `api/openapi/`, run `pnpm --filter @forge-qa/contracts run gen` and then the contracts tests, not only the drift test. The import scan now needs whitespace after `from` (`\bfrom\s+`), so a parameter or property named `from` is no longer an import.

**Check.** `pnpm --filter @forge-qa/contracts test` after `gen`.
