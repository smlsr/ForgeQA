---
area: api
ticket: A-015
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# Typing an OpenAPI response changes the console and its mock handlers

**Pattern.** `packages/contracts` generates zod from `api/openapi`. Giving a response a real schema (here `GET /v1/memory/entries`) turned `zod.any()` into a strict object; the console parses every response with it, and the shared MSW handlers in `packages/testing` return other shapes, so console typecheck and tests failed. A `text/markdown` response also dropped the JSON schema the console imports.

**Rule.** An API ticket that touches `api/openapi` regenerates `packages/contracts` and runs `pnpm turbo run typecheck test` before the PR. Add request bodies, query parameters, summaries and new operations freely. Tighten a response schema only when the console and `packages/testing` already use that shape; otherwise describe it in the technical page, list it in `RESULT.json` openQuestions and leave the response opaque.

**Check.** `cd packages/contracts && pnpm gen && git diff --stat` shows only the operations you meant; `pnpm turbo run typecheck test` is green apart from tests that need a browser binary. Use a Node that satisfies `pnpm-lock.yaml` engines (`node -v` >= 22.22).
