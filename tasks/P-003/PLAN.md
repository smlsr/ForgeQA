---
ticket: P-003
prompt: Implement P-003
branch: warp/P-003-FQA-229
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T18:40
---
# P-003 — pkg/common shared types, enums, IDs and spec/schemas JSON Schemas

## Goal
`pkg/common` is the one source of every enum and cross-process struct; `schemas/*.json` are generated from it by `go run ./tools/schemagen`, drift fails `make check`, and `pkg/util/jsonschema.Validate` validates JSONB payloads against them.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestClaims_AC1_roundTripByteEqual`, `TestClaims_AC1_tenantNonEmpty` | `go test ./pkg/common/... -run AC1` | pass |
| AC-2 | `TestEnums_AC2_valuesExact` (one subtest per enum), `TestEnums_AC2_validRejectsUnknown`, `TestEnums_AC2_unmarshalNamesField`, `TestEnums_AC2_parse` | `go test ./pkg/common/... -run AC2` | pass |
| AC-3 | `TestValidate_AC3_ticketKindPointer` | `go test ./pkg/util/jsonschema/... -run AC3` | pass |
| AC-4 | `TestAcceptanceCriterion_AC4_declinedTag` (+ edge cases) | `go test ./pkg/common/... -run AC4` | pass |
| AC-5 | `TestSchemagen_AC5_noDrift`, `TestSchemagen_AC5_renamedFieldFailsNamingFile`, `TestSchemagen_AC5_checkFlag` | `go test ./tools/schemagen/...` and `make gen-schemas && git diff --exit-code schemas/` | pass |
| AC-6 | `TestSchemas_AC6_validFixture/<file>`, `TestSchemas_AC6_invalidFixture/<file>` (one pair per schema file) | `go test ./pkg/common/... ./pkg/util/jsonschema/...` | pass |

## Files (all inside my lock units or the append-only list)
- `pkg/common/` — enums, Claims, IDs, Ticket and every cross-process struct, the schema registry (`schemas.go`).
- `pkg/util/jsonschema/` — `Validate(schemaName, bytes)` over santhosh-tekuri/jsonschema v6, compiled-schema cache, JSON-pointer violations.
- `schemas/` — generated `*.json` (32 files) and `embed.go` so processes validate without reading the repo.
- `tools/schemagen/` — reflection generator, `-check`, `-fixtures`.
- `tasks/P-003/`, `docs/technical/platform/pkg-common-shared-types-enums.md`.
- Named by the ACs/What but outside the lock list (see Decisions): `go.mod`/`go.sum` (jsonschema dependency), `mk/schemas.mk` (`make gen-schemas`, `schema-drift` gate), `fixtures/data/schemas/{valid,invalid}/` (AC-6 fixture path).

## Steps
- [x] 1. Enums (51 typed strings: Values/Valid/Parse/UnmarshalJSON naming the field), Claims, ULID IDs, Timestamp.
- [x] 2. Ticket, AcceptanceCriterion parser, run/stage/verdict/bundle/ledger/skill/strategy/voice/config structs with `desc` on every field.
- [x] 3. schemagen: reflection generator, drift check, fixture sampler; 32 schemas generated and checked in.
- [x] 4. `pkg/util/jsonschema` wrapper with cache and JSON-pointer violations.
- [x] 5. Tests for AC-1..AC-6.
- [x] 6. `mk/schemas.mk`: `make gen-schemas` and the drift gate in `CHECK_TARGETS`.
- [x] Docs: technical page `docs/technical/platform/pkg-common-shared-types-enums.md`.
- [x] Verify: every AC command, `make check`, self-review of the full diff.
- [x] RESULT.json filled, PR opened.

## Decisions
- The workspace clone is shared by parallel Shuttles and the checked-out branch changes under me, so all work happens in the git worktree `/tmp/wt-P-003` on `warp/P-003-FQA-229`.
- JSON names are camelCase (OpenAPI and `fixtures/data/tokens.json` use `tenantId`, `projectIds`). Money fields are `int64`, Go name `CostUsdMicros`, JSON `costUsdMicros` (camelCase wins over the `_usd_micros` DB column name).
- `UNPACK_TOKEN.md` shows `Claims` only as a Go struct, so the AC-1 example is a JSON literal built from that struct and the `tokens.json` shape. `Claims.Roles` is `[]Role`, so an unknown role fails to decode.
- Enum decode errors are `*json.UnmarshalTypeError`: `encoding/json` fills in the struct and field path, so the message reads `... into Go struct field Run.status of type common.RunStatus` (AC-2 "naming the field"). A bare enum names its type.
- Enum lists not spelled out in the ticket come from the spec: `WorkState` (PIPELINE work queue states, `kicked-back` and `waiting-author` keep their hyphens), `Maturity` (SKILLS), `ApprovalKind`/`ApprovalState` (004 migration comments), `TicketSource`, `Caller`, `Trigger` (forge-qa.yaml OpenAPI: manual, webhook, poll, schedule), `SandboxKind` (PREAMBLE), `ScmKind`/`TrackerKind` (004 comments), `ConnectorKind` (FUNCTION-CATALOG B1, without `mock`).
- Extra enums needed by struct fields (AcKind, Layer, StepKind, TestStatus, CostClass, Runner, MemorySection, ...) are declared from the same spec files; they are additive to the ticket list.
- Required slices are only those the schema must reject when nil (`acceptanceCriteria`, `steps`, `turns`, `cases`): Go marshals a nil slice as `null`, so all other slices, maps and optional blocks carry `omitempty`.
- A normalized `Ticket` requires only the core sections (summary, issueType, why, what, acceptanceCriteria) because optional sections may be absent and S01, not the schema, kicks back a ticket with a short Why or one AC.
- `ParseAcceptanceCriterion` defaults `Kind` to `happy` when no `[kind]` annotation is present, keeps `Text` as the Given/When/Then body and `Raw` as the whole line.
- Fixtures: the ticket's AC-6 names `fixtures/data/schemas/valid|invalid`; they are created there. `schemagen -fixtures` only creates missing fixtures (it never overwrites), so hand-written ones such as `ticket.json` stay.
- `go.mod`/`go.sum` (jsonschema/v6) and `mk/schemas.mk` are outside the lock list but are the only way to meet the What ("santhosh-tekuri/jsonschema wrapper") and AC-5 (`make gen-schemas`, `make check` failing); `mk/*.mk` is the extension point P-001 created for exactly this and a new file cannot conflict with another ticket.

## Blockers
- None.

## Re-plans
<!-- none yet -->

## Verification
- `go test ./pkg/common/... -run AC1` ok; `-run AC2` ok (51 enum subtests); `go test ./pkg/util/jsonschema/... -run AC3` ok; `go test ./pkg/common/... -run AC4` ok; `go test ./tools/schemagen/...` ok; `go test ./pkg/common/... ./pkg/util/jsonschema/...` ok (220 passing test and subtest lines, 0 FAIL, log artifact `p003-go-test-verbose.log`); `go test -race` ok.
- `make gen-schemas && git diff --exit-code schemas/` clean (no drift). Renaming a field without regenerating: `make schemas-check` exits 2 with `schemas/ticket.json: out of date`; `make check` fails in `test` with the same line (log artifact `ac5-drift-gate.log`). Reverted afterwards.
- `make check` on the rebased branch: fmt-check, vet, golangci-lint, go test, forbidden, schemas-check all pass; `docs-check` prints `docs-check: ok` (frontmatter, ownership, Mermaid) and then fails to build the MkDocs sites because the VM has no Docker socket (environment, not code).
- Behaviour diff vs Main: none, the packages are new.

## Review
Adds the shared vocabulary package, its generated schemas and the validator; no existing code changed except go.mod/go.sum. Risks: struct tags are the schema source, so a missing `desc` fails `schemagen` by design; new JSONB writers must register a type in `common.Schemas()`. Follow-ups for other tickets: P-007, P-010, P-018 consume these types; A-024 may fold `thresholds.json` into the config contract. Lessons written: two (private worktree, tidy only in a clean tree).
