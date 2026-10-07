---
ticket: W-007
prompt: Implement W-007
branch: warp/W-007-FQA-289
status: review
updated: 2026-10-07T16:00
---
# W-007 — S03b code brief: read-only whole-repo research worker with budget

## Goal
`pkg/lib/brief` is the research loop and its types; `pkg/lib/stages/s03bbrief` is stage S03b. The stage starts a read-only sandbox at the run's ref, drives `qa-researcher` through a bounded tool loop (search, open file, list symbols, references, OpenAPI, schema, docs, memory) and persists a `CodeBrief` in `qa_code_briefs` and the bundle file `03b-code-brief.json`. What it cannot infer becomes `unknowns[]`; unknowns that block a step go to the clarification port.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestStage_AC1_goServiceBriefListsEntryStructureWorkflowAndMemoryHowTo` | `go test ./pkg/lib/stages/s03bbrief/...` | pass |
| AC-2 | `TestWorker_AC2_deniedWriteIsLoggedAndMarksIntegrityNote`, `TestStage_AC2_deniedWriteStillCompletes` | `go test ./pkg/lib/brief/... ./pkg/lib/stages/s03bbrief/...` | pass |
| AC-3 | `TestWorker_AC3_tokenBudgetStopsWithPartialTruncatedBrief`, `TestStage_AC3_ledgerStaysWithinBudgetPlusOneFinalCall` | same | pass |
| AC-4 | `TestStage_AC4_unknownRunBlocksAnACAndAsksTheClarificationPort` | same | pass |
| AC-5 | the whole package set: tool loop, budget stop, read-only, schema validation, skip conditions, clarification hand-off | `go test ./pkg/lib/brief/... ./pkg/lib/stages/s03bbrief/...` | pass |

## Files (all inside the lock units)
- `pkg/lib/brief/`: `brief.go` (types, normalize, validate), `limits.go`, `tools.go` (toolbox), `researcher.go` (interface, `ModelResearcher`), `worker.go` (loop), `store.go`, `store_gorm.go`, tests.
- `pkg/lib/stages/s03bbrief/`: `stage.go`, tests.
- `skills/roles/qa/s03b/`: `S03b-brief.md`, `embed.go`.
- `docs/technical/worker/s03b-code-brief.md`, `tasks/W-007/`.

## Steps
- [x] 1. Plan from ticket, PIPELINE.md, ports, `schemas/code-brief.json`.
- [x] 2. Brief types, normalize, validate, limits.
- [x] 3. Toolbox over `ports.Session`, `ports.CodeIndex`, `ports.Memory`.
- [x] 4. Researcher interface and `ModelResearcher` (JSON action protocol over `ports.Models`).
- [x] 5. Worker loop: budgets, truncation, write denial, howTo/memory check, run guard.
- [x] 6. Store (memory, GORM) and stage.
- [x] 7. Prompt skill file.
- [x] 8. Tests per AC.
- [x] 9. Technical page.
- [x] 10. Verify: AC command, race, lint, docs-check, forbidden.

## Decisions
- `schemas/code-brief.json` and `common.CodeBrief` (outside the lock) type entry points, steps, tests and unknowns as strings. The ticket wants richer shapes (`steps[{symbol,file,line}]`, `existingTests[{file,relatesToAc}]`, question `why`/`blocks`, `howTo` sources, `truncated`, `integrityNote`). The runner validates the stage output against the live schema, so the brief keeps the live fields and adds the rich ones beside them (`stepRefs`, `existingTestRefs`, `unknownQuestions`, `howTo.sources`, `truncated`, `integrityNote`). The schema allows extra properties. `Normalize` derives the string fields from the rich ones.
- `ports.Models` and `common.ModelRequest` have no tool-call fields. The researcher speaks a JSON action protocol (`{"action":"tool"|"final"}`) over `Complete` with a JSON schema; a scripted `Researcher` replaces it in tests.
- `common.BriefConfig` has no `enabled` key and `pkg/common` is outside the lock: `Options.Enabled` is the hook; nil means enabled.
- S03b never parks the run. It asks the clarification port for the blocking questions and carries the request id in its output; S06 owns the wait.
- A synthesized PR ticket (`source: pr`) without an ok S01 output was kicked back by S01; S03b skips with reason `pr_ticket_kicked_back`.
- The write attempt reaches the sandbox policy through an unadvertised `write_file` tool, so the sandbox denies, and the worker logs `reason=outside_write_scope` and sets `integrityNote`.
- The model router ledgers model calls; the stage ledger entry is kind `tool` with tokens and wall time and cost 0 so spend is not counted twice.

## Blockers
- W-006 (tree-sitter index) is not on `main`: symbols come through the `ports.CodeIndex` port and its fake.
- W-015 (clarification engine) is not on `main`: the stage uses `ports.Clarify` and its fake.
- Registration in `cmd/qa-worker/wire.go` needs a researcher image, a store and an enabled-switch owned by other tickets; `cmd/` is outside the lock units.

## Verification
- `go test ./pkg/lib/brief/... ./pkg/lib/stages/s03bbrief/... -race -cover`: ok, 82.8% and 85.6%.
- `go test -tags integration ./pkg/lib/brief/...` against the compose Postgres: ok (`qa_code_briefs` row replaced, other project refused, invalid body refused).
- `golangci-lint run` on the three packages, `make fmt-check forbidden vet`, `go run ./cmd/docs-check`, gitleaks over the branch: clean.
- `go test ./pkg/... ./skills/... ./cmd/... ./images/... ./schemas/... ./ci/...`: ok.

## Re-plans
<!-- none -->

## Review
Self-review: every file is inside the lock units; no secret, prompt, completion, tool output or file content is logged; the write path goes through the sandbox policy and nothing else; no time or map-order dependence (operations are sorted); the token bound is checked before each call.
