---
area: api
ticket: A-001
trigger: red CI
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# A query parameter named `from` (or text like `from "x"`) fails the contracts import scan

**Pattern.** `packages/contracts/test/imports.test.ts` finds imports with `/(?:from|import)\s*\(?\s*["']([^"']+)["']/`. The generated key `"from": zod.string()...` for `GET /v1/audit?from=` matches it, and so does any description containing `from "`. The test then reports the Zod line as an import offender.

**Rule.** Until the scan ignores object keys, do not declare a parameter or property named `from` or `import` in the OpenAPI files, and keep descriptions free of `from` directly followed by a quote. Describe such parameters in the operation description instead and record it in `RESULT.json.openQuestions`.

**Check.** `pnpm --filter @forge-qa/contracts test` passes after `gen`; `grep -nE '(from|import)\s*\(?\s*["'"'"']' packages/contracts/src/generated/*.ts` finds only the `import zod from 'zod'` lines.
