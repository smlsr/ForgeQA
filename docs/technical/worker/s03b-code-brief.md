---
title: S03b code brief
ticket: W-007
audience: technical
related: [W-001, W-006, W-015, P-017, P-018, W-020]
updated: 2026-10-07
---
# S03b code brief

Test steps that name real endpoints, fields, states and commands come from understanding the whole repository, not the diff. Stage S03b runs a budgeted, read-only research worker that answers one question: what must a tester understand to validate these acceptance criteria? Its answer is a `CodeBrief` that the planner (S06), the reuse engine (S05) and the console read. What the worker cannot establish becomes an unknown, and an unknown that blocks a step becomes a clarification question instead of a guess.

The code is two packages:

- `pkg/lib/brief` is the research loop: `Brief` types, the `Toolbox`, the `Researcher` interface with its model-backed implementation, the `Worker` that bounds and seals the loop, and the `Store` over `qa_code_briefs`.
- `pkg/lib/stages/s03bbrief` is the stage. It decides whether to run, starts the sandbox, runs the worker, stores and bundles the brief and hands the blocking questions to the clarification port.

The prompt of `qa-researcher` is `skills/roles/qa/s03b/S03b-brief.md`.

## How it works

```mermaid
flowchart TD
  S[S03b stage] --> K{brief.enabled and not a<br/>kicked-back PR ticket?}
  K -->|no| SK[status skipped, reason]
  K -->|yes| R{brief stored for this run?}
  R -->|yes| O
  R -->|no| SB[start read-only sandbox<br/>repo at the run's ref]
  SB --> W[Worker loop]
  W -->|tool call| T[Toolbox: search, open_file, list_files,<br/>list_symbols, find_references,<br/>read_openapi, read_schema, read_docs, read_memory]
  T --> W
  W -->|final brief| V[normalize, validate against code-brief.json]
  W -->|token, time or tool-call budget| F[one final call: partial brief, truncated=true]
  F --> V
  V --> P[(qa_code_briefs)]
  V --> B[bundle 03b-code-brief.json]
  V --> L[ledger: tokens, wall]
  V --> C{unknown that blocks a step?}
  C -->|yes| CL[Clarify.Request, id in the output]
  C -->|no| O[stage output]
  CL --> O
```

### The loop

`Worker.Run` asks the `Researcher` for one step at a time. A step is a tool call or the final brief. The loop is bounded three ways; the first bound reached stops it:

| Bound | Default | Source |
|---|---|---|
| Tokens | 60000 | `brief.maxTokens` |
| Wall time | 10 minutes | `brief.maxMinutes` |
| Tool calls | 40 | fixed (`brief.Limits.MaxToolCalls`) |

The token check runs before every call and stops the loop when the tokens spent plus the size of the previous call would cross `brief.maxTokens`, so the total stays within the budget plus the one final call. The wall bound is enforced twice: by the clock before each call and by a context deadline that cuts a call that hangs. When a bound stops the loop, the worker makes one more call (`Researcher.Finalize`) that asks for the best brief the history supports. The result has `truncated: true` and an unknown that names the bound. If that call fails or its answer is invalid, the brief is empty apart from the truncation marker; a stopped loop is a result, never a failed stage. A cancelled context is an error.

A final brief that fails validation is fed back to the researcher as an observation and the loop goes on. Three invalid answers in a row (bad action or invalid brief) fail the stage with `ErrTooManyBadActions`.

### The researcher

`ports.Models` has no tool-call fields, so `ModelResearcher` speaks a small JSON protocol over `Complete` with a JSON schema: each turn the model answers `{"action":"tool","tool":"search","args":{...}}` or `{"action":"final","brief":{...}}`. The conversation is rebuilt from the history on every call: the task message (ticket, criteria, MEMORY), then an assistant action and a user observation per tool call. The logical model is `qa-researcher`. Tests use a scripted `Researcher`.

### The tools

Every tool runs against the read-only session or a port; tool output is capped (8 KiB), redacted and handed back to the model as an observation. A failing tool is an observation too, never a loop error.

| Tool | Does |
|---|---|
| `search` | `rg --line-number` with the pattern as one argument after `-e` and the path after `--`; no shell. |
| `open_file` | Reads a file through `Session.ReadFile` and numbers the lines (default window 1 to 200). |
| `list_files` | `rg --files` under a path. |
| `list_symbols`, `find_references` | `ports.CodeIndex` (the tree-sitter index of W-006 behind the port). |
| `read_openapi` | Lists the operations of the project's `openapi` files, or returns one by `operationId` or `METHOD /path`. URLs are skipped. |
| `read_schema` | Finds the definition of a table, message, type or enum in SQL, proto, GraphQL, Prisma and Go files, with 25 lines of context. |
| `read_docs` | Lists documentation files, or reads one `.md`, `.rst`, `.adoc` or `.txt` file. |
| `read_memory` | `ports.Memory.View` for the project, optionally for some sections. |

Paths are relative to the workspace root; an absolute path or one that climbs out is refused.

### Read-only enforcement

The session is started with `ReadOnly: true` and an empty write scope (`P-017`), so the sandbox itself refuses every write and delete. The toolbox has no write tool in the list it advertises, but a call to `write_file` or `edit_file` is passed to `Session.WriteFile` on purpose: the sandbox policy is the one place that denies, and the worker never enforces by its own rule. A denial is:

- returned to the model as a failed observation,
- logged at error level with `reason=outside_write_scope`, the tool, the path and the run id (never the content),
- listed in `integrityNote` of the brief (`the researcher tried N write(s) in a read-only session and the sandbox denied them: <paths>`).

The brief still completes. If the session ever accepts such a write, the worker stops with `ErrWriteAccepted`: the sandbox is broken and no brief is trustworthy.

### How-to commands and MEMORY

`howTo` has `build`, `run`, `seed` and `test`, each with a source in `howTo.sources`: `memory`, `discovered` or `unknown`. `Normalize` makes an empty command `unknown` and a command with no source `discovered`. The worker checks every `memory` claim: the command must appear in a MEMORY entry that was injected into the task or that the researcher read with `read_memory`; otherwise the source is downgraded to `discovered`. `integrityNote`, `truncated`, `tokens` and `wallMs` are set by the worker only; whatever the model wrote there is replaced.

### Unknowns and clarifications

`unknownQuestions[]` holds `{text, why, blocks[]}`. `blocks` names the acceptance criteria that cannot be tested without the answer. `unknowns[]` (the field of the live schema) lists every question text.

When `howTo.run` is unknown, the ticket has criteria and the researcher raised no blocking question itself, the worker adds one that blocks every criterion: the criteria are verified against the running system.

The stage sends the questions that have `blocks` to `ports.Clarify.Request` (numbered from 1, stage `S03b`) after the brief is stored, and puts the request id in the output as `clarificationId`. The port answers `ErrAwaiting` for an open request; the stage carries on. S03b does not park the run: S06 owns the wait and reads the brief's unknowns.

### Skip and reuse

| Condition | Result |
|---|---|
| `Options.Enabled` returns false (`brief.enabled=false`) | status `skipped`, reason `brief_disabled` |
| Ticket source is `pr` and S01 has no ok output | status `skipped`, reason `pr_ticket_kicked_back` |
| A brief is already stored for the run | reused; no sandbox, no model call |

A skipped stage costs nothing: no sandbox, no model call, no ledger entry, no row in `qa_code_briefs`.

## The brief document

`Brief` keeps every field of `schemas/code-brief.json` (the runner validates the stage output against `schemas/stage-S03b.json`) and adds the richer fields beside them. The schema allows extra properties and its string fields stay strings, so a stage output that carries both validates.

| Schema field | Added beside it | Content |
|---|---|---|
| `entryPoints[]` | | `Symbol (file:line)` |
| `dataStructures[{name,fields,usedBy}]` | | stream message, table, type |
| `workflows[{name,steps,mermaid}]` | `stepRefs[{symbol,file,line}]` | `steps` is derived from the symbols of `stepRefs`; `mermaid` is a `sequenceDiagram` as text |
| `existingTests[]` | `existingTestRefs[{file,relatesToAc[]}]` | `existingTests` is derived from the files |
| `unknowns[]` | `unknownQuestions[{text,why,blocks[]}]` | |
| `howTo{build,run,seed,test}` | `howTo.sources{build,run,seed,test}` | `memory`, `discovered`, `unknown` |
| `tokens`, `wallMs` | `truncated`, `integrityNote` | set by the worker |

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Stage | `s03bbrief.New(Options) (*Stage, error)` | Implements `pipeline.Stage`; register it for `S03b`. `Options.Store` is required. |
| Options | `Researcher`, `Enabled`, `Repo`, `Image`, `Limits`, `Clock` | All optional. `Enabled` exists because `common.BriefConfig` has no `enabled` key; nil means enabled. `Repo` defaults to the ticket's `forgeRepo` at the run's commit, else its branch. `Image` defaults to `skill-base`. |
| Go | `brief.Worker{Researcher, Tools, Limits, Clock, Logger}` | `Run(ctx, Task) (Result, error)`. |
| Go | `brief.Researcher` | `Next` and `Finalize`. `brief.ModelResearcher` is the `ports.Models` implementation. |
| Go | `brief.Toolbox` | `Call(ctx, ToolCall) (ToolResult, error)`; `Specs()` lists the advertised tools. |
| Go | `brief.Store` | `Save` (replaces the run's row, validates the payload), `ByRun`. `NewMemStore`, `NewGormStore`. |
| Output | S03b row | `s03bbrief.Output`: the brief plus `clarificationId`. The same brief is stored in `qa_code_briefs.body` and written as `03b-code-brief.json`. |

## Data

No migration. `qa_code_briefs` holds one row per run: `body` (validated against `schemas/code-brief.json` by the model hook), `tokens_in`, `tokens_out`, `wall_ms`. Every call runs inside `db.WithSystem` for the run's project; a run of another project is `ErrRunNotFound`.

## Configuration

| Key | Default | Used for |
|---|---|---|
| `brief.maxTokens` | 60000 | token bound |
| `brief.maxMinutes` | 10 | wall bound; the sandbox timeout is this plus 2 |
| `brief.enabled` | true | supplied through `Options.Enabled` |
| `openapi` | none | files read by `read_openapi` |

The tool-call cap (40) has no config key. `brief.enabled` is not yet a field of `common.BriefConfig`; this ticket adds no key.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| A budget is reached | One final call, partial brief, `truncated: true` | The brief shows the truncation and an unknown naming the bound |
| The researcher tries to write | Sandbox denies; brief completes | Error log `outside_write_scope`; `integrityNote` |
| The session accepts a write | The stage fails | `brief: read-only sandbox accepted a write` |
| Researcher answers badly three times in a row | The stage fails | `brief: researcher keeps answering with invalid actions` |
| Model router error or budget stop | The stage fails with the router's error | Stage row `fail`, reason `stage_error` |
| Sandbox cannot start | The stage fails | `s03bbrief: start sandbox: ...` |
| Brief violates `schemas/code-brief.json` | The researcher is told and may retry; `Store.Save` rejects an invalid brief | Validation error in the observation |
| Clarification port fails | The stage fails after the brief is stored; the retry reuses the brief | `s03bbrief: clarification: ...` |
| No clarification port | The blocking unknowns stay in the brief; a warning is logged | `s03b has blocking unknowns and no clarification port` |

## Observability

The stage logs one line per run: entry-point, workflow and unknown counts, `truncated`, whether an integrity note was set, tokens and wall time. A denied write logs `reason=outside_write_scope` with the tool, the path and the run id. No prompt, completion, tool output or file content is logged. The ledger gets one entry of kind `tool` for stage `S03b` with `tokensIn`, `tokensOut` and `wallMs`; its cost is zero because the model router already ledgers every call, and the stage cost reported to the runner is the sum of the router's costs.

## Run and test locally

```bash
go test ./pkg/lib/brief/... ./pkg/lib/stages/s03bbrief/...
go test -tags integration ./pkg/lib/brief/...   # needs the compose Postgres (make schema)
```

The stage tests run the stage through `pipelinetest` against `fixtures/qa/go-service` with a scripted researcher: the tool loop, the budget stop, the denied write, the unknown run with the clarification fake, the skip conditions and the reuse of a stored brief.
