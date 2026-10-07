---
area: api
ticket: A-006
trigger: red CI
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# Keep new response schemas out of OpenAPI until the mock handlers return them

**Pattern.** I typed the 200 response of `POST /v1/library/search` (required `score`, `matchedOn`, `method`) and made `acText` required. After regenerating `packages/contracts`, `@forge-qa/testing` and `@forge-qa/console` tests failed: the shared mock handlers answer with the old shape and send `{skillKey}` without `acText`.

**Rule.** A backend ticket that edits `api/openapi/forge-qa.yaml` must run `pnpm turbo run typecheck test` after `pnpm --filter @forge-qa/contracts gen`. Add request or response constraints only when the mock-api handlers (U-019) and console hooks already satisfy them; otherwise document the shape in `summary` and leave the `200` untyped.

**Check.** `pnpm --filter @forge-qa/contracts gen && pnpm turbo run test --filter=@forge-qa/testing --filter=@forge-qa/console` is green.
