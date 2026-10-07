---
area: platform
ticket: A-005
trigger: red-check
severity: medium
status: new
seen-before: []
date: 2026-10-07
---
# A new qa_ table fails tests outside the ticket until three shared lists are updated
**Pattern.** Adding `qa_skill_selftests` in a migration made `TestModels_AC3_EveryMigratedTableHasExactlyOneModel` (pkg/lib/db/models) fail, and `schema_test.go` expected an exact version list. A new SSE operation in the OpenAPI made the contracts coverage test fail until it was added to `NON_JSON_OPERATIONS`.
**Rule.** When a migration adds a table, in the same PR add its GORM model in a new file of `pkg/lib/db/models`, append it to `models.All()`, bump the table count in `models_test.go`, add the version to `schema_test.go`, and document the table in `SCHEMA-ADDENDUM-2.md`. When a path answers `text/event-stream`, add `METHOD path` to `NON_JSON_OPERATIONS` in `packages/contracts/scripts/spec.mjs` and run `pnpm turbo run gen --filter=@forge-qa/contracts`.
**Check.** `go test ./pkg/lib/db/models/` and `go test -tags integration ./pkg/lib/db/` with a migrated database, and `pnpm --filter @forge-qa/contracts test`.
