---
title: Memory engine
ticket: W-024
audience: technical
related: [P-007, P-018, W-012]
updated: 2026-10-07
---
# Memory engine

`pkg/lib/memory` is the project memory of FORGE-QA: what the agent knows about how a project is built, run, tested, seeded and observed. Entries live in `qa_memory_entries`. The engine picks the ones that fit a prompt's token budget, learns new ones from runs without a person typing them, lets people confirm or retire them, stops using facts that stop being true, renders the lot as `MEMORY.md`, and keeps `.forge/qa/MEMORY.md` in the repository in sync. The store is always the source of truth for injection. The product model is in `FORGEQA/spec/MEMORY.md`.

`Engine` implements `ports.Memory` (`View`, `Propose`, `Confirm`, `MarkStale`, `AnswerFromClarification`) and adds the rest of the lifecycle.

## How it works

```mermaid
flowchart LR
  subgraph learn[Learning]
    s09[S09 passed command] --> hooks
    flaky[flaky test] --> hooks
    quirk[environment quirk] --> hooks
    route[route found] --> hooks
    strat[strategy decision] --> hooks
    scout[scout, onboarding docs] --> hooks
    repo[".forge/qa/MEMORY.md push"] --> hooks
    hooks[Propose: dedupe at 0.9] --> prop[(proposed)]
  end
  prop -->|"Confirm: human, confidence 1.0"| act[(active)]
  act -->|"MarkStale / 2 failing runs"| stale[(stale)]
  stale -->|Confirm| act
  prop -->|Reject| ret[(retired)]
  act -->|Retire| ret
  act --> view["View: budget + priority"] --> prompt[S03b S05 S06 S08 S09 prompts]
  act --> render[Render MEMORY.md] --> pr["PushToRepo: PR touching only the file"]
```

### View: priority and budget

`View(ctx, projectID, sections, budgetTokens)`:

1. Only `active` entries of the project take part. Proposed, stale and retired entries are never injected.
2. Tier 0 is `build_run`, `test_commands` and `do_not`: they are always considered first. Tier 1 is the requested sections; no sections means every other section.
3. Inside a tier the order is `confidence × (1 + ln(1 + use_count)) × recency`, where `recency = 1 / (1 + days since updated_at / 30)`. Ties go to the section order of the spec, then the id, so the result is deterministic.
4. Entries are taken in that order while `EstimateTokens(body)` fits the remaining budget. An entry that does not fit is skipped and a smaller one after it may still be taken, so the budget is never exceeded and never wasted.
5. `use_count` is incremented, and `updated_at` set, for exactly the entries returned.

`EstimateTokens` is a tiktoken-style estimate: the larger of one token per four characters and one token per word. It over-counts rather than under-counts. A budget of 0 means `memory.injectTokens` of the project (default 6000).

Entries of a project are cached for 30 seconds (`Config.CacheTTL`). Every write by the engine updates the cache. A confirmation made in another process arrives as `com.forgeqa.memory.confirmed`; `Engine.Register(subscriber)` subscribes to it and drops the project's cache, so the qa-worker sees a new entry at once.

### Proposing and dedupe

`Propose` stores a `proposed` entry (confidence 0.5 unless given, capped at 0.9). A body that is at least 0.9 similar to a live (active or proposed) entry of the same section is not stored again. Similarity is `1 − editDistance / length` of the normalised bodies (lower case, no backticks, white space collapsed), so `make test` and `make  test` are the same fact.

When the match is still proposed, a sighting from a different run or file raises its confidence by 0.2, to at most 0.9. Seeing the fact again in the same run or file counts once. An active match is returned unchanged. A new proposal publishes `com.forgeqa.memory.proposed`.

### Confirm, reject, retire, stale

| Call | From | To | Notes |
|---|---|---|---|
| `Confirm(id, actor)` | proposed, stale | active, confidence 1.0 | A retired entry cannot be confirmed. Publishes `memory.confirmed`. |
| `Reject(id, actor)` | proposed | retired | Publishes `memory.confirmed` with status `retired`. |
| `Retire(id, actor)` | any live | retired | Idempotent. |
| `Add(project, section, body, actor)` | – | active, confidence 1.0 | A person's own entry; an existing similar entry is reused or confirmed. |
| `MarkStale(id, reason)` | active, proposed | stale | Immediate and idempotent; the reason goes to the log. |
| `FactFailed(id, runID, reason)` | – | stale at the second run | Counts failing runs (`Config.StaleAfter`, 2). Two reports from one run count once. `FactWorked` clears the count. |
| `TestCommandFailed(project, run, command)` | – | – | Finds the test_commands entries that state the command and calls `FactFailed` on each. |
| `AnswerFromClarification` | – | active, confidence 1.0 | Section `qa_answers`; the same answer twice is one entry. |

### Learning hooks

| Hook | Called by | Section |
|---|---|---|
| `TestCommandPassed(project, run, command)` | S09, command ran green | `test_commands` |
| `FlakyTestDetected(project, run, test, detail)` | S09/S10 retry | `known_flakes` |
| `EnvironmentQuirk(project, run, env, quirk)` | probe flapping | `environments` |
| `RouteDiscovered(project, run, route, detail)` | voice stages | `voice` |
| `StrategyDecided(project, run, decision)` | S06 / W-012 | `strategies` |
| `Onboard(project, docs)` | scout | `build_run`, `test_commands`, `do_not` from README, AGENTS.md, CONTRIBUTING, Makefile targets and fenced command blocks |

Every hook makes a proposal with source kind `run_learning` (or `onboarding`). Nothing is injected until a person confirms it.

### Render and import

`Render` writes the active entries as markdown: a title, then one `## <section>` per section that has entries, in the fixed order of the spec (`purpose`, `services`, `build_run`, `test_commands`, `environments`, `seed`, `data_and_fixtures`, `observe`, `areas`, `conventions`, `known_flakes`, `glossary`, `decisions`, `qa_answers`, `voice`, `strategies`, `do_not`). Each entry is a bullet that ends in a provenance footnote: `[human, alice]`, `[run_learning, 01RUN]`, `[import, .forge/qa/MEMORY.md]`, `[scout]`. A body of several lines is indented under its bullet.

`Import(project, markdown, file)` reads such a file back: bullets under a heading that names a section (or an alias such as `overview` for `purpose`, `services_topology` for `services`) become `import` proposals; the trailing footnote is dropped. Unknown headings, bullets before any heading and prose outside bullets are returned as `ImportResult.Warnings`, never as facts. A bullet that already exists is counted in `Unchanged`.

### Repo sync (`memory.sync`)

| Mode | Repository to store | Store to repository |
|---|---|---|
| `store_only` | no | no |
| `repo_file` | `SyncFromRepo` / `HandleScmEvent` import changed bullets as proposals | no |
| `both` | same | `PushToRepo`, and automatically after every confirmation, stale mark or retirement |

`SyncFromRepo(project, ref)` reads `.forge/qa/MEMORY.md`, skips a file whose content has not changed since the last call (so the poller is cheap) and imports it. `HandleScmEvent(project, event, defaultRef)` does the same for a verified `push` to the default branch.

`PushToRepo(project, baseRef)` renders the active entries, creates the branch `forge-qa/memory-sync` from `baseRef`, commits the file through `RepoWriter.PutFile`, checks with `Scm.Diff` that the branch changes `.forge/qa/MEMORY.md` and nothing else (C-006; otherwise `ErrOutsideFile` and no pull request), and opens the pull request, or returns the open one. One branch means one pull request that is updated by later confirmations. When the file on `baseRef` already equals the rendered text it returns `ErrUpToDate`.

## Interfaces

| Item | Purpose |
|---|---|
| `Store` | `List`, `Get`, `Save` over `qa_memory_entries`. `MemStore` is the in-memory implementation. |
| `Config` | `Store` (required), `Clock`, `Settings` (`ports.ConfigReader`: `memory.injectTokens`, `memory.sync`), `Bus`, `Scm`, `Writer`, `BaseRef` (default `main`), `Logger`, `CacheTTL`, `StaleAfter`, `NewID`. |
| `RepoWriter` | `PutFile(ctx, branch, path, content, message)`. `ports.Scm` cannot write file content, so the connector that owns the repository supplies this. |
| Errors | `ports.ErrInvalid`, `ports.ErrNotFound`, `ErrSyncOff`, `ErrNoRepo`, `ErrUpToDate`, `ErrOutsideFile`. |

## Data

Reads and writes `qa_memory_entries` through `Store`. No migration. Stale reasons are logged, not stored, and the failing-run counters are kept in the process: a restart forgets them, which delays staleness and never causes it.

## Config keys

`memory.injectTokens` (default 6000) and `memory.sync` (`store_only|repo_file|both`) exist already. No new keys.

## Bus events

Publishes `com.forgeqa.memory.proposed` and `com.forgeqa.memory.confirmed` as listed in `docs/technical/contracts/BUS_EVENTS.md`. Subscribes to `com.forgeqa.memory.confirmed` for cache invalidation. A failed publish is logged and never fails the entry change.

## Failure modes

| Failure | Result |
|---|---|
| Missing project, empty body, unknown section or source kind, missing actor | `ports.ErrInvalid`, nothing stored |
| Unknown entry id | `ports.ErrNotFound` |
| Store error | Returned wrapped; the project's cache is dropped |
| Repository write fails after a confirmation | Logged; the confirmation stands; the next one retries |
| `PushToRepo` with sync off, no repository, no change, or a foreign file on the branch | `ErrSyncOff`, `ErrNoRepo`, `ErrUpToDate`, `ErrOutsideFile` |

## Observability

Logs use the shared JSON logger (`service`, `module=memory`, `project_id`, `entry_id`). They never contain entry bodies. Events: `memory.proposed`, `memory.confirmed`.

## How to run the tests

```bash
go test ./pkg/lib/memory/... -race -cover
```

Tests are named `TestMemory_AC<n>_*`: AC-1 view budget and priority, AC-2 dedupe, AC-3 stale and restore plus the learning hooks, AC-4 import and render (fixture `testdata/MEMORY.md`, a copy of `FORGEQA/examples/.forge/qa/MEMORY.md`), AC-5 repo sync against `fakes.Scm`, AC-6 the whole package plus `portstest.MemorySuite`.
