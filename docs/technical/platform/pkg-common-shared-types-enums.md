---
title: pkg/common shared types, enums, IDs and JSON Schemas
ticket: P-003
audience: technical
related: [P-001, P-007, P-010, P-018]
updated: 2026-10-06
---
# pkg/common shared types, enums, IDs and JSON Schemas

`pkg/common` is the one place where `qa-api`, `qa-worker`, `qa-poller` and the CLI agree on the vocabulary of the product: the `Claims` an UnpackToken yields, every closed enum (stage ids, run status, verdict outcomes, queue states, skill decisions, ...) and every struct that crosses a process boundary or lands in a JSONB column. The JSON Schemas under `schemas/` are generated from these types, and `pkg/util/jsonschema` validates payloads against them. The package has no HTTP, database or bus dependency.

## How it works

```mermaid
flowchart LR
  types["pkg/common types<br/>json + desc + constraint tags"] -->|reflection| gen["tools/schemagen"]
  gen -->|writes| files["schemas/*.json<br/>draft 2020-12"]
  files -->|go:embed| fs["schemas.FS"]
  fs --> val["pkg/util/jsonschema<br/>Validate(name, bytes)"]
  jsonb["JSONB write path<br/>(later tickets)"] --> val
  files -.->|make check: schemagen -check| gate["drift gate"]
  types -.-> gate
```

Edit a type, run `make gen-schemas` (`go run ./tools/schemagen -fixtures fixtures/data/schemas`) and commit the regenerated files. `make check` runs `schemas-check` (`go run ./tools/schemagen -check`) and the `TestSchemagen_AC5_*` tests; both fail with the stale file name when a field is renamed without regenerating:

```text
schemas/ticket.json: out of date
schemagen: schemas drifted from pkg/common; run `go run ./tools/schemagen` (make gen-schemas) and commit schemas/
```

### Enums

Every enum is a typed string (`type StageID string`) with constants, `Values()` (a copy, in declaration order), `Valid()`, `ParseX(string) (X, error)` and an `UnmarshalJSON` that rejects undeclared values. The decode error is a `*json.UnmarshalTypeError`, so `encoding/json` adds the struct and field path:

```text
json: cannot unmarshal string "bogus" (allowed: queued, running, awaiting, pass, fail, risk, kicked_back, cancelled, failed) into Go struct field Run.status of type common.RunStatus
```

The ticket lists the values for the headline enums; the others come from the spec files named in `enums.go` (`WorkState` from PIPELINE, `Maturity` from SKILLS, `ApprovalKind` and `ApprovalState` from migration 004, `Trigger` from the OpenAPI `forge-qa.yaml`, and so on). `schemagen` writes each enum as a JSON Schema `enum` taken from `Values()`, so Go and the schema cannot disagree.

### Structs and tags

JSON names are camelCase, matching the OpenAPI components and `fixtures/data/tokens.json`. Money is `int64` micros of a US dollar, named `...UsdMicros` (`costUsdMicros`). Time fields are `common.Timestamp`, a `time.Time` that always marshals as RFC 3339 in UTC. IDs are ULID strings: `common.NewID()` returns a 26-character ID that sorts in creation order, `ValidID`, `ParseID` and `IDTime` check and read it.

Struct tags drive the schema:

| Tag | Effect |
|---|---|
| `json:"name,omitempty"` | property name; without `omitempty` the property is `required` |
| `desc:"..."` | property `description`; mandatory, `schemagen` fails naming `Type.Field` when missing (DOCS-IN-CODE) |
| `pattern`, `minLength`, `maxLength`, `minItems`, `maxItems`, `minimum`, `maximum` | the matching JSON Schema keyword |
| `enum:"a,b"` | enum for plain strings and ints that are not declared enum types |

Go marshals a nil slice as `null`, so slices, maps and optional blocks are `omitempty` and only the fields that must never be empty (`acceptanceCriteria`, `steps`, `turns`, `cases`) are required.

### Acceptance criteria

`ParseAcceptanceCriterion("AC-7 (declined): Given x, when y, then z")` returns `Number 7`, `Tags [declined]`, `Text "Given x, when y, then z"` and `Raw` (the whole line). A `[negative]` annotation sets `Kind`, otherwise `Kind` is `happy`. Tags are lower-cased and split on commas; the S01 gate ignores `proposed` and `declined`. `ParseAcceptanceCriteria` reads many lines in order and never renumbers.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `common.Claims`, `Claims.HasRole` | JSON `tenantId`, `subTenantId`, `subject`, `roles`, `projectIds`, `exp` |
| Go | enums in `pkg/common/enums.go` | `Values`, `Valid`, `ParseX`, strict `UnmarshalJSON` |
| Go | `common.Ticket`, `AcceptanceCriterion`, `ParseAcceptanceCriterion` | normalized ticket; optional sections are pointers |
| Go | `Run`, `RunRequest`, `StageResult`, stage outputs, `Verdict`, `Bundle`, `LedgerEntry`, `SkillManifest`, `StrategyBody`, `TestAsset`, `MemoryEntry`, `ScoutReport`, `VoiceScenario`, `TwowayTemplate`, `Dataset`, `Recording`, `Observation`, `VerifierManifest`, `Approval`, `ProjectConfig`, `Thresholds`, `Environment`, `ErrorBody` | cross-process structs |
| Go | `common.Schemas()` | registry: schema file name to Go type |
| Go | `jsonschema.Validate(name, data)` | `name` is `ticket`, `ticket.json` or `schemas/ticket.json`; returns `*ValidationError` with JSON-pointer violations |
| Go | `jsonschema.New(fsys)` | validator over another file system, same cache |
| CLI | `go run ./tools/schemagen [-check] [-out dir] [-fixtures dir]` | generate, verify, create missing fixtures |
| make | `gen-schemas`, `schemas-check` | `schemas-check` is part of `CHECK_TARGETS` |

Validation example (AC-3):

```text
ticket.json: /acceptanceCriteria/0/kind: value must be one of 'happy', 'negative', 'edge', 'flag_on', 'flag_off', 'nfr'
```

Violations carry the schema name, an RFC 6901 pointer and the rule text. They never repeat a value from the document, so an error is safe to log.

## Data

The 32 schemas, one per Go type in `common.Schemas()`:

| File | Go type |
|---|---|
| `ticket.json` | `Ticket` |
| `run-request.json` | `RunRequest` |
| `stage-S00.json` ... `stage-S11.json`, `stage-S03b.json` | `IntakeResult`, `CompletenessReport`, `AcAssessment`, `ImpactOutput`, `CodeBrief`, `ScoresOutput`, `InventoryOutput`, `PlanOutput`, `AuthoringTicketsOutput`, `AuthoringResult`, `ExecutionResult`, `Verdict`, `ReportResult` |
| `verdict.json`, `bundle.json`, `ledger.json` | `Verdict`, `Bundle`, `LedgerEntry` |
| `test-step-set.json`, `code-brief.json`, `clarification.json`, `applicability.json`, `strategy-selection.json` | `TestStepSet`, `CodeBrief`, `ClarificationRequest`, `ApplicabilityDecision`, `StrategySelection` |
| `skill.json`, `strategy.json`, `verifier-manifest.json` | `SkillManifest`, `StrategyBody`, `VerifierManifest` |
| `voice-scenario.json`, `twoway-template.json`, `dataset.json`, `scout-report.json` | `VoiceScenario`, `TwowayTemplate`, `Dataset`, `ScoutReport` |
| `project-config.json`, `thresholds.json` | `ProjectConfig`, `Thresholds` |

Each schema is self-contained (`$defs` for nested structs, no cross-file `$ref`), draft 2020-12, with `$id` `https://forge-qa.example/schemas/<file>`. Unknown properties are allowed, so a newer writer does not break an older reader. The schemas are embedded by `schemas/embed.go`; processes validate without reading the repository.

Fixtures live in `fixtures/data/schemas/valid/<file>` and `.../invalid/<file>`, one pair per schema. `schemagen -fixtures` creates a minimal pair for a schema that has none and never overwrites; `ticket.json` is hand-written. `invalid/ticket.json` breaks `acceptanceCriteria[0].kind`.

## Configuration

None. The package reads no environment variable and the validator has no setting.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| An enum field holds an undeclared value | JSON decode returns `*json.UnmarshalTypeError` naming the struct field | The caller picks the HTTP status; the message lists the allowed values |
| A document breaks a schema | `jsonschema.Validate` returns `*ValidationError` | One line per violation: schema, JSON pointer, rule |
| Unknown schema name | error wrapping `ErrUnknownSchema` | `unknown schema: <file>` |
| Document is not JSON | error wrapping `ErrInvalidJSON` | `document is not valid JSON: ...` |
| A property has no `desc` tag | `schemagen` exits 1 | `Type.Field: missing desc tag` |
| A type changed without regenerating | `make check` fails in `schemas-check` and in the `go test` drift tests | `schemas/<file>.json: out of date` |
| A schema file has no Go type | the same gate fails | `schemas/<file>.json: no Go type generates it` |

## Observability

The package logs nothing and starts no span. Callers that validate a JSONB write log the schema name and the violation pointers, never the document.

## Run and test locally

```bash
make gen-schemas                                  # regenerate schemas/ and any missing fixtures
make schemas-check                                # fail on drift, naming each stale file
go test ./pkg/common/... ./pkg/util/jsonschema/... ./tools/schemagen/...
make check
```

Adding a type to a JSONB column: define it in `pkg/common` with `desc` on every field, add one `spec[...]` line to `common.Schemas()`, run `make gen-schemas`, review the generated schema and fixtures, and call `jsonschema.Validate("<file>", body)` before the write.
