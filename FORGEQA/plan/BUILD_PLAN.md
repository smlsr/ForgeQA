# BUILD_PLAN.md — FORGE-QA step-by-step agent runbook

Repo **`ADDI/HOS-FORGEQA`** (https://bitbucket.org/ttec-digital-ip/hos-forgeqa). Every path below is relative to the repo root: `FORGEQA/…` is the read-only spec pack, everything else is product code. Tickets: `FORGEQA/tickets/forge-qa-tickets.json` (Jira: `FORGEQA/JIRA_IMPORT.json`). Cursor loads the FORGE-QA rules automatically (`.cursor/rules/forge-qa/*.mdc` + `AGENTS.md`, installed by `FORGEQA/bootstrap.sh`), so an agent needs only `Implement <TEMP_ID>`; other harnesses paste `FORGEQA/spec/CURSOR_PREAMBLE.md`.

## The numbers

| | |
|---|---|
| Tickets | **145** |
| People × agent windows | **3 × 6 = 18** concurrent Cloud Agents |
| Merge windows | **3 per day: 08:30 · 13:00 · 17:00** (the only times PRs merge and new agents start) |
| Total agent work | **1421.5 agent-hours** ≈ 157.9 agent-days (S 4 h · M 7 h · L 11 h · XL 16 h of working time per ticket, incl. review fixes) |
| Planned finish | **Day 13 13:00** — 13 working days |
| Peak agents running | **18** of 18 |
| Critical path | 9 tickets / 115 agent-hours: P-001 → P-003 → P-007 → P-008 → A-004 → C-002 → E-001 → E-005 → E-004 |

## Daily rhythm

| Time | What everyone does |
|---|---|
| **08:30 merge window** | Review the PRs agents produced overnight (tickets started at 17:00) and anything that missed the 17:00 merge; merge what is green (◆ first); start what that unblocks. The forecast puts most merges at 13:00 and 17:00, because an overnight pass alone rarely finishes a ticket. Anything that does merge at 08:30 pulls the plan forward. |
| **13:00 merge window** | Same: merge what finished this morning, run gates, start the next batch. |
| **17:00 merge window** | Same, then start the next batch before leaving. Those agents do their first autonomous pass overnight (the plan credits 3 working hours), so their PRs are ready for review at 08:30 or 13:00. |
| Between windows | Agents never ask questions and never wait for approval, so there is nothing to answer. Review PRs as they turn green (PR body + `tasks/<TEMP_ID>/PLAN.md` § Decisions and § Blockers) so the next window is a quick merge; for review findings start `Rework <TEMP_ID>` in that ticket's window. Nothing merges between windows. |
| **After every merge window** | `Main` red → start `Fix Main` in the first free window before anything else. |
| **17:00, after merging** | One person starts `Sweep lessons` in a free window (about 30 minutes): it promotes repeated lessons from `tasks/lessons/` into `.cursor/rules/forge-qa-lessons/`, so the next morning's agents start smarter. |

## How to run this plan (read once)

1. **A merge window is the trigger.** Each step below is one merge window: *merge these PRs → run these gates → start these agents*. Times are the forecast. If a PR is late or early, follow the rule instead of the clock: at every window a ticket starts when **all** of its blockers are merged (trigger table at the bottom), or run `python3 FORGEQA/tools/ticket-gen/next.py --merged <ids> --running <ids>`.
2. **One ticket = one Cloud Agent window = one branch** `feature/<TEMP_ID>-<slug>`. Start it with `Implement <TEMP_ID>` (or the Jira key); the FORGE-QA Cursor rules load automatically and the agent reads the ticket from `tickets/forge-qa-tickets.json`. The window stays with that ticket until it merges, so the same agent takes the review fixes (`Rework <TEMP_ID>`). Agents run fully autonomously: they plan in `tasks/<TEMP_ID>/PLAN.md`, decide instead of asking, record decisions and blockers there, and open the PR ready for review.
3. **Never two agents on the same lock folder.** The plan guarantees it (zero lock clashes between tickets that run at the same time). If you start something out of order, check its locks in the trigger table first.
4. **Home lane, then borrow.** Shawn = platform, skills, install, quality · Dev 1 = API, connectors, console · Dev 2 = worker stages/engines, voice. Each person runs up to 6 windows; when yours are full and someone has a free one, they take it (**borrowed** below).
5. **Merge order inside a window:** critical-path ◆ PRs first, then by ticket id. You (not the agent) merge after `make check` is green and `tasks/<TEMP_ID>/RESULT.json`, the plan and the docs pages are in the PR. Append-only files (`cmd/qa-api/routes.go`, `pnpm-workspace.yaml` catalog, `apps/web/console/package.json` deps, `cmd/*/wire.go`, `pkg/lib/bus/types.go`, `cmd/qa-api/ready.go`, `pkg/lib/auth/routes.go`, `api/openapi/*.yaml`, `docs/technical/contracts/*.md`, `db/migrations/`, `deploy/compose/docker-compose.yml` include list): rebase and keep both sides. Task folders, docs pages and lesson files never conflict (one owner each). `pnpm-lock.yaml`: run `pnpm install` after rebase, never hand-merge; `routeTree.gen.ts` is generated and gitignored.
6. **Gates** (G0–G8) run in the window where their last ticket merges. G0 and G1 are blocking for everyone; the rest stop only the lane that is red.

## The five prompts (all one line; the rules do the rest)

| Prompt | When | Branch | What the agent does |
|---|---|---|---|
| `Implement <TEMP_ID>` | the ticket's start window | `feature/<TEMP_ID>-<slug>` | plan in `tasks/<TEMP_ID>/PLAN.md` → build → prove every AC → docs → PR ready for review |
| `Rework <TEMP_ID>` | review comments or red checks on its PR | same branch | fixes every comment and check, writes a lesson per correction |
| `Fix <TEMP_ID>: <symptom>` | a bug in a merged ticket | `fix/<TEMP_ID>-<slug>` | failing test first, root-cause fix inside that ticket's locks, lesson |
| `Fix Main` | `Main` red after a merge window | `fix/main-<time>` | finds the breaking PR by its `Forge-Ticket` trailer, fixes the root cause, lesson |
| `Sweep lessons` | daily after the 17:00 merge | `chore/lessons-<date>` | promotes repeated or high-severity lessons into `.cursor/rules/forge-qa-lessons/` |

`Rework`, `Fix` and `Sweep lessons` PRs merge at the next window like any other. They are not in the forecast: budget roughly one window-slot a day for them.

## Gates

| Gate | Name | Reached (forecast window) | Tickets | Blocking |
|---|---|---|---|---|
| **G0** | Skeleton | Day 1 17:00 (after P-001) | 1 | yes |
| **G1** | Contracts (types, utils, CI, ports) | Day 3 17:00 (after P-018) | 4 | yes |
| **G2** | Platform core | Day 11 17:00 (after P-013) | 14 | lane only |
| **G3** | API surface + connectors | Day 11 08:30 (after C-010) | 36 | lane only |
| **G4** | Pipeline Phase A/B | Day 9 13:00 (after E-001) | 20 | lane only |
| **G5** | Phase C + skills | Day 12 13:00 (after W-032) | 27 | lane only |
| **G6** | Voice | Day 11 13:00 (after V-009) | 9 | lane only |
| **G7** | Console + surfaces | Day 13 13:00 (after E-006) | 21 | lane only |
| **G8** | Release | Day 13 08:30 (after F-003) | 13 | lane only |

### G0 — Skeleton

Members: P-001

Run:
- `make check` green on Main (lint, forbidden imports, unit tests)
- `make compose-up` then `curl localhost:8080/healthz` → 200 {"status":"ok"}
- `VERSION` and `versions.yaml` present at the repo root; CI runs on every PR

If red: Nobody starts anything. Fix on the P-001 branch; every later agent copies these conventions.

### G1 — Contracts (types, utils, CI, ports)

Members: P-002, P-003, P-004, P-018

Run:
- `go build ./...` and `go vet ./...` clean
- `go test ./pkg/lib/ports/...` — every fake passes its `portstest` conformance suite
- `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`, `cmd/qa-poller/wire.go` compile with fakes wired
- CI (P-002) runs on every PR and blocks merge when red

If red: Freeze the fan-out: the next batch (≈30 agents' worth) codes against these ports. Fix the port/fake first, then release the batch.

### G2 — Platform core

Members: P-005, P-006, P-007, P-008, P-009, P-010, P-011, P-012, P-013, P-014, P-015, P-016, P-017, P-019

Run:
- `go test ./pkg/lib/db/... -run Isolation` (RLS via qa_set_tenant; Q7 cross-project → 404)
- bus round-trip test (publish → subscribe → dedupe) on `qa-bus`
- `go test ./pkg/lib/sandbox/... ./pkg/lib/policy/...` (fail-closed policy, egress rules)
- `scripts/seed-dev.sh` seeds t1/t2 and fixtures boot with `make -C fixtures/qa/<name> selftest-*`

If red: Stop starting new tickets whose blockers include the red ticket; everything else keeps running.

### G3 — API surface + connectors

Members: A-001, A-002, A-003, A-004, A-005, A-006, A-007, A-008, A-009, A-010, A-011, A-012, A-013, A-014, A-015, A-016, A-017, A-018, A-019, A-020, A-021, A-022, A-023, A-024, C-001, C-002, C-003, C-004, C-005, C-006, C-007, C-008, C-009, C-010, C-011, C-012

Run:
- A-024 OpenAPI contract test green (routes ⇔ `spec/openapi/*.yaml`)
- every handler registered in `cmd/qa-api/routes.go`; UnpackToken + membership on every route
- connector suites replay recorded HTTP fixtures (no live Jira/Bitbucket in tests)

If red: Console pages that call the red area wait; other lanes continue.

### G4 — Pipeline Phase A/B

Members: W-001, W-003, W-004, W-005, W-006, W-007, W-008, W-009, W-010, W-011, W-012, W-013, W-014, W-015, W-016, W-024, W-025, W-027, K-001, E-001

Run:
- E-001 green: `go test ./tests/e2e/phaseab/...` (gate, judge, plan, steps rework, clarifications)
- RunBundle for each scenario contains stage JSON S00–S07 and events.jsonl

If red: Phase C tickets that are not yet started wait; running ones continue on fakes.

### G5 — Phase C + skills

Members: W-002, W-017, W-018, W-019, W-020, W-021, W-022, W-023, W-026, W-028, W-029, W-030, W-031, W-032, K-002, K-003, K-004, K-005, K-006, K-007, K-008, K-009, K-010, K-011, K-012, K-013, E-005

Run:
- E-005 green: `go test ./tests/e2e/phasec/...` (PASS/FAIL/RISK, Q6 FAIL never in manual queue, Q8 logger ticket loads no browser/SIP, Q10–Q12, re-entry)
- each built-in skill passes `forge-qa skills selftest <key>`

If red: Release work (G8) waits; fix-forward on the owning ticket's branch.

### G6 — Voice

Members: V-001, V-002, V-003, V-004, V-005, V-006, V-007, V-008, V-009

Run:
- V-008 green: twoway voice E2E against `fixtures/qa/voice-mock` (four artifacts, WER assert, replay HTML)
- voice stays opt-in: applicability skips voice unless the project enables it

If red: Voice lane fixes; nothing else is blocked by voice.

### G7 — Console + surfaces

Members: U-020, U-016, U-018, U-015, U-019, U-001, U-017, U-002, U-003, U-004, U-005, U-006, U-007, U-008, U-009, U-010, U-011, U-012, U-013, U-014, E-006

Run:
- E-006 green: `go test ./tests/e2e/surfaces/...` (web UI, API contract, voice, all-in-one)
- `pnpm turbo run lint typecheck test` + console Playwright smoke against services/mock-api and qa-api; visual baselines match `ui/screens/*.png`; boundary lint clean

If red: Only the page ticket that is red is reopened.

### G8 — Release

Members: I-001, I-002, I-003, I-004, I-005, I-006, I-007, F-001, F-002, F-003, E-002, E-003, E-004

Run:
- E-002 security suite, E-004 perf/load targets, E-003 docs build
- I-007 release pipeline dry run; installers (I-*) and Forge mount (F-*) green
- tag `forge-qa/v1.0.0`

If red: Do not tag. Reopen the failing ticket.

## Day 0 (humans, before any agent)

1. Create the empty Bitbucket repo `HOS-FORGEQA` in project `ADDI` (slug `hos-forgeqa`). Unzip `FORGEQA.zip` at its root so `FORGEQA/` exists (nothing else goes in that folder).
   Run `./FORGEQA/bootstrap.sh` from the repo root: it installs `.cursor/rules/forge-qa/`, `AGENTS.md` and `CLAUDE.md`, seeds the live contracts (`api/openapi/`, `db/migrations/`, `fixtures/data/`, `docs/technical/contracts/`, `examples/`, `install/`) and the agent workspace templates (`tasks/` with the per-ticket PLAN/RESULT templates and `tasks/lessons/`, `docs/` with page templates). Commit everything on `Main`.
2. Jira: import `FORGEQA/JIRA_IMPORT.json` (System → External system import → JSON). Fallback: `FORGEQA/tickets/JIRA_IMPORT.csv`. See `FORGEQA/tickets/JIRA_IMPORT_README.md`.
3. Each person opens Cursor → Cloud Agents and confirms 6 agent windows can run in parallel on `ADDI/HOS-FORGEQA` (default branch `Main`), and that the Atlassian plugin is connected so agents can read FORGE-QA issues and post progress. Prompts can use the temp id or the Jira key: `Implement P-001` or `Implement FQA-1`.
4. Put the three merge windows (08:30 · 13:00 · 17:00) on everyone's calendar.
5. Open `FORGEQA/plan/CURSOR_SWIMLANE.pdf` (page 1 = who runs what, when) and `FORGEQA/plan/BUILD_MAP.html` (tracker).

## The runbook — one step per merge window

### Step 1 — Day 1 08:00 · kick-off

Start **1** agent:

- **Shawn · agent 1** → **P-001** Monorepo skeleton: Makefile, qa-api healthz/readyz, compose, li… (M·7.5h; green ≈ Day 1 15:30, merge Day 1 17:00) — no blockers · **critical path** · locks `cmd/qa-api`, `Makefile`, `deploy/compose` +8

### Step 2 — Day 1 17:00 · merge window

Merge **1** PR: **P-001** ◆ (Shawn a1, green ≈ 15:30)

> **GATE G0 — Skeleton** is complete in this window. Run: `make check` green on Main (lint, forbidden imports, unit tests); `make compose-up` then `curl localhost:8080/healthz` → 200 {"status":"ok"}; `VERSION` and `versions.yaml` present at the repo root; CI runs on every PR. **Blocking** — If red: Nobody starts anything. Fix on the P-001 branch; every later agent copies these conventions.

Start **6** agents:

- **Shawn · agent 1** → **P-003** pkg/common shared types, enums, IDs and spec/schemas JSON Schem… (L·11.5h; green ≈ Day 2 16:30, merge Day 2 17:00) — unblocked by P-001 · **critical path** · locks `pkg/common`, `pkg/util/jsonschema`, `schemas` +3
- **Shawn · agent 2** → **P-004** pkg/util: zerolog helper, redaction, ULIDs, clock, retry, fs he… (L·11.5h; green ≈ Day 2 16:30, merge Day 2 17:00) — unblocked by P-001 · locks `pkg/util/log`, `pkg/util/redact`, `pkg/util/ids` +5
- **Shawn · agent 3** → **P-006** Schema install script applying sql/001–004, qa_set_tenant, idem… (M·7.5h; green ≈ Day 2 12:30, merge Day 2 13:00) — unblocked by P-001 · locks `scripts/install-schema.sh`, `db/migrations/README.md`, `tasks/P-006` +1
- **Dev 1 · agent 1** → **U-020** Front-end workspace: pnpm catalogs, Turborepo, tooling presets,… (L·11.5h; green ≈ Day 2 16:30, merge Day 2 17:00) — unblocked by P-001 · locks `package.json`, `pnpm-workspace.yaml`, `turbo.json` +8
- **Shawn · agent 4** → **P-002** CI pipeline: make ci on Bitbucket Pipelines with GitHub Actions… (M·7.5h; green ≈ Day 2 12:30, merge Day 2 13:00) — unblocked by P-001 · locks `ci`, `bitbucket-pipelines.yml`, `.github/workflows` +3
- **Shawn · agent 5** → **P-019** Living docs toolchain: technical and user MkDocs sites, Mermaid… (L·11.5h; green ≈ Day 2 16:30, merge Day 2 17:00) — unblocked by P-001 · locks `docs/mkdocs.technical.yml`, `docs/mkdocs.user.yml`, `docs/technical/index.md` +5

_Free windows after this step: 12._

### Step 3 — Day 2 13:00 · merge window

Merge **2** PRs: **P-002** (Shawn a4, green ≈ 12:30), **P-006** (Shawn a3, green ≈ 12:30)

Start **1** agent:

- **Shawn · agent 3** → **K-013** Skill images: Dockerfiles per family, pinned digests, CI build … (XL·16.5h; green ≈ Day 4 11:30, merge Day 4 13:00) — unblocked by P-002 · locks `images/skill-go`, `images/skill-node`, `images/skill-ui` +9

Still running (4): U-020, P-003, P-004, P-019

_Free windows after this step: 13._

### Step 4 — Day 2 17:00 · merge window

Merge **4** PRs: **P-003** ◆ (Shawn a1, green ≈ 16:30), **P-004** (Shawn a2, green ≈ 16:30), **P-019** (Shawn a5, green ≈ 16:30), **U-020** (Dev 1 a1, green ≈ 16:30)

Start **6** agents:

- **Shawn · agent 1** → **P-018** Ports: every engine/adapter interface + in-memory fakes + confo… (L·11.5h; green ≈ Day 3 16:30, merge Day 3 17:00) — unblocked by P-003 · locks `pkg/lib/ports`, `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go` +4
- **Shawn · agent 2** → **P-007** GORM models for all qa_* tables, tenant session hook, isolation… (L·11.5h; green ≈ Day 3 16:30, merge Day 3 17:00) — unblocked by P-003 · **critical path** · locks `pkg/lib/db`, `db/migrations/005_rls.sql`, `tasks/P-007` +1
- **Shawn · agent 4** → **P-010** Dapr qa-bus pub/sub, CloudEvents publisher/subscriber, type cat… (L·11.5h; green ≈ Day 3 16:30, merge Day 3 17:00) — unblocked by P-003, P-004 · locks `pkg/lib/bus`, `deploy/dapr`, `deploy/compose/dapr` +3
- **Dev 1 · agent 1** → **U-018** packages/platform: HTTP client, auth core + adapters, SSE, tele… (M·7.5h; green ≈ Day 3 12:30, merge Day 3 13:00) — unblocked by U-020 · locks `packages/platform`, `tasks/U-018`, `docs/technical/console/packages-platform.md`
- **Shawn · agent 5** → **P-005** OpenTelemetry helper, collector compose, span budget, metric ca… (M·7.5h; green ≈ Day 3 12:30, merge Day 3 13:00) — unblocked by P-004 · locks `pkg/util/otel`, `deploy/otel`, `tasks/P-005` +1
- **Dev 1 · agent 2** → **U-015** packages/ui: tokens, vendored shadcn on Base UI, Tailwind v4 pr… (XL·16.5h; green ≈ Day 4 12:30, merge Day 4 13:00) — unblocked by U-020 · locks `packages/ui`, `tasks/U-015`, `docs/technical/console/packages-ui.md` · screens: `FORGEQA/ui/screens/00-shell-and-states.png`

Still running (1): K-013

_Free windows after this step: 11._

### Step 5 — Day 3 13:00 · merge window

Merge **2** PRs: **P-005** (Shawn a5, green ≈ 12:30), **U-018** (Dev 1 a1, green ≈ 12:30)

Start **1** agent:

- **Dev 1 · agent 1** → **U-016** packages/contracts: Zod schemas generated from spec/openapi, dr… (M·7.5h; green ≈ Day 4 11:30, merge Day 4 13:00) — unblocked by U-018 · locks `packages/contracts`, `tasks/U-016`, `docs/technical/console/packages-contracts.md`

Still running (5): U-015, P-018, P-007, K-013, P-010

_Free windows after this step: 12._

### Step 6 — Day 3 17:00 · merge window

Merge **3** PRs: **P-007** ◆ (Shawn a2, green ≈ 16:30), **P-010** (Shawn a4, green ≈ 16:30), **P-018** (Shawn a1, green ≈ 16:30)

> **GATE G1 — Contracts (types, utils, CI, ports)** is complete in this window. Run: `go build ./...` and `go vet ./...` clean; `go test ./pkg/lib/ports/...` — every fake passes its `portstest` conformance suite; `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`, `cmd/qa-poller/wire.go` compile with fakes wired; CI (P-002) runs on every PR and blocks merge when red. **Blocking** — If red: Freeze the fan-out: the next batch (≈30 agents' worth) codes against these ports. Fix the port/fake first, then release the batch.

Start **15** agents:

- **Shawn · agent 1** → **P-008** Chi middleware: UnpackToken auth, membership, roles, errors, pa… (XL·16.5h; green ≈ Day 5 12:30, merge Day 5 13:00) — unblocked by P-007 · **critical path** · locks `pkg/lib/auth`, `pkg/lib/httpx`, `cmd/qa-api/router` +4
- **Dev 2 · agent 1** → **W-001** Worker skeleton: bus subscriber, pipeline runner, awaiting/resu… (XL·16.5h; green ≈ Day 5 12:30, merge Day 5 13:00) — unblocked by P-007, P-010, P-018 · locks `cmd/qa-worker`, `pkg/lib/pipeline`, `pkg/lib/workqueue` +2
- **Shawn · agent 2** → **P-014** seed-dev fixtures and fixtures/qa systems under test (6 tiny pr… (L·11.5h; green ≈ Day 4 16:30, merge Day 4 17:00) — unblocked by P-007 · locks `scripts/seed-dev.sh`, `pkg/lib/seed`, `fixtures/qa` +3
- **Shawn · agent 4** → **P-017** Sandbox adapter: interface, docker impl, host dev mode, egress … (L·11.5h; green ≈ Day 4 16:30, merge Day 4 17:00) — unblocked by P-018 · locks `pkg/lib/sandbox`, `cmd/qa-egress`, `images/qa-egress` +2
- **Dev 1 · agent 3** → **C-001** Connector framework: tracker/SCM interfaces, registry, probe, r… (M·7.5h; green ≈ Day 4 12:30, merge Day 4 13:00) — unblocked by P-007, P-018 · locks `pkg/lib/connectors`, `pkg/lib/connectors/testutil`, `tasks/C-001` +1
- **Dev 2 · agent 2** → **W-018** Integrity: forge-qa integrity checks, post-hoc diff, mutation s… (XL·16.5h; green ≈ Day 5 12:30, merge Day 5 13:00) — unblocked by P-018 · locks `pkg/lib/integrity`, `scripts/hooks`, `tasks/W-018` +1
- **Dev 2 · agent 3** → **W-011** S05a applicability engine: nothing mandatory, voice strictly op… (L·11.5h; green ≈ Day 4 16:30, merge Day 4 17:00) — unblocked by P-018 · locks `pkg/lib/applicability`, `tasks/W-011`, `docs/technical/worker/s05a-applicability-engine.md`
- **Dev 1 · agent 4** → **C-008** Notifications: Slack, Teams, email, generic webhook with templa… (S·5h; green ≈ Day 4 10:00, merge Day 4 13:00) — unblocked by P-010, P-018 · locks `pkg/lib/notify`, `templates/notify`, `tasks/C-008` +2
- **Dev 2 · agent 4** → **W-024** Memory engine: entries, injection budget, learning, render, imp… (L·11.5h; green ≈ Day 4 16:30, merge Day 4 17:00) — unblocked by P-007, P-018 · locks `pkg/lib/memory`, `tasks/W-024`, `docs/technical/worker/memory-engine.md`
- **Shawn · agent 5** → **P-016** Policy engine: embedded OPA, qa.rego write-scope and tool rules… (M·7.5h; green ≈ Day 4 12:30, merge Day 4 13:00) — unblocked by P-018 · locks `pkg/lib/policy`, `policies`, `tasks/P-016` +1
- **Dev 2 · agent 5** → **W-012** Strategy selection engine: signals, maturity, history, vetoes, … (M·7.5h; green ≈ Day 4 12:30, merge Day 4 13:00) — unblocked by P-018 · locks `pkg/lib/strategies`, `tasks/W-012`, `docs/technical/worker/strategy-selection-engine.md`
- **Dev 2 · agent 6** → **W-027** Library engine: registration, fingerprints, approval, stats, re… (M·7.5h; green ≈ Day 4 12:30, merge Day 4 13:00) — unblocked by P-007, P-018 · locks `pkg/lib/library`, `tasks/W-027`, `docs/technical/worker/library-engine.md`
- **Dev 1 · agent 5** → **W-028** Synthetic datasets engine: schema-driven generation, seeds, ver… (S·4.5h; green ≈ Day 4 09:30, merge Day 4 13:00) — unblocked by P-007, P-018; borrowed from Dev 2's lane · locks `pkg/lib/datasets`, `skills/synthetic-data`, `tasks/W-028` +1
- **Shawn · agent 6** → **V-004** twoway template compiler and linter with the extensible artifac… (M·7.5h; green ≈ Day 4 12:30, merge Day 4 13:00) — unblocked by P-018; borrowed from Dev 2's lane · locks `pkg/lib/voice/twoway/compile`, `tasks/V-004`, `docs/technical/voice/twoway-template-compiler-linter-extensible.md`
- **Dev 1 · agent 6** → **V-001** Voice scenario schema and writer: multi-language turns, expecta… (M·8h; green ≈ Day 4 13:00, merge Day 4 13:00) — unblocked by P-018; borrowed from Dev 2's lane · locks `pkg/lib/voice/scenario`, `skills/roles/qa/voice-scenario`, `tasks/V-001` +2

Ready but waiting: V-007 (no free agent window); V-002 (no free agent window); V-003 (no free agent window); C-011 (no free agent window); V-006 (no free agent window); W-026 (no free agent window); P-013 (no free agent window)

Still running (3): U-016, U-015, K-013

### Step 7 — Day 4 13:00 · merge window

Merge **11** PRs: **C-001** (Dev 1 a3, green ≈ 12:30), **C-008** (Dev 1 a4, green ≈ 10:00), **K-013** (Shawn a3, green ≈ 11:30), **P-016** (Shawn a5, green ≈ 12:30), **U-015** (Dev 1 a2, green ≈ 12:30), **U-016** (Dev 1 a1, green ≈ 11:30), **V-001** (Dev 1 a6, green ≈ 13:00), **V-004** (Shawn a6, green ≈ 12:30), **W-012** (Dev 2 a5, green ≈ 12:30), **W-027** (Dev 2 a6, green ≈ 12:30), **W-028** (Dev 1 a5, green ≈ 09:30)

Start **11** agents:

- **Dev 1 · agent 1** → **U-019** packages/testing + services/mock-api: MSW handlers, fixtures, l… (M·7.5h; green ≈ Day 5 11:30, merge Day 5 13:00) — unblocked by U-016 · locks `packages/testing`, `services/mock-api`, `tasks/U-019` +1
- **Dev 2 · agent 5** → **V-005** twoway driver: route catalog, invocation, ports, bucket artifac… (L·11.5h; green ≈ Day 5 15:30, merge Day 5 17:00) — unblocked by K-013 · locks `pkg/lib/voice/twoway/driver`, `images/skill-voice`, `tasks/V-005` +1
- **Dev 2 · agent 6** → **V-007** Voice replay: two-column transcript HTML, timeline, audio, twow… (M·8h; green ≈ Day 5 12:00, merge Day 5 13:00) — was waiting 5 h for an agent window · locks `pkg/lib/voice/replay`, `templates/voice/replay.html.tmpl`, `templates/voice/summary.md.tmpl` +3
- **Dev 1 · agent 2** → **V-002** TTS adapters: Google, Deepgram, Azure and mock with caching and… (M·7.5h; green ≈ Day 5 11:30, merge Day 5 13:00) — was waiting 5 h for an agent window; borrowed from Dev 2's lane · locks `pkg/lib/voice/tts`, `pkg/lib/voice/audio`, `tasks/V-002` +1
- **Dev 1 · agent 3** → **V-003** WAV authoring for twoway: stereo 8 kHz, channel mapping, μ-law,… (M·7.5h; green ≈ Day 5 11:30, merge Day 5 13:00) — was waiting 5 h for an agent window; borrowed from Dev 2's lane · locks `pkg/lib/voice/mixer`, `tasks/V-003`, `docs/technical/voice/wav-authoring-twoway.md`
- **Dev 1 · agent 4** → **C-003** Bitbucket Cloud and DC SCM connector: PRs, comments, build stat… (M·8h; green ≈ Day 5 12:00, merge Day 5 13:00) — unblocked by C-001 · locks `pkg/lib/connectors/bitbucket`, `deploy/ci/bitbucket`, `tasks/C-003` +2
- **Dev 1 · agent 5** → **C-004** GitHub SCM connector: App/PAT auth, check runs, comments, webho… (M·8h; green ≈ Day 5 12:00, merge Day 5 13:00) — unblocked by C-001 · locks `pkg/lib/connectors/github`, `deploy/ci/github-action`, `tasks/C-004` +2
- **Dev 1 · agent 6** → **C-011** Reports engine: ledger aggregations, monthly report, weekly cha… (M·7.5h; green ≈ Day 5 11:30, merge Day 5 13:00) — was waiting 5 h for an agent window · locks `pkg/lib/reports`, `templates/reports`, `images/qa-worker/pdf` +2
- **Shawn · agent 3** → **V-006** Agent-side voice assertions: WER, chrF/judge, timing, trends; m… (S·4.5h; green ≈ Day 5 08:30, merge Day 5 08:30) — was waiting 5 h for an agent window; borrowed from Dev 2's lane · locks `pkg/lib/voice/assert`, `tasks/V-006`, `docs/technical/voice/agent-side-voice-assertions.md`
- **Shawn · agent 5** → **W-026** Learning engine: proposals from gaps, verifiers, patterns, fail… (M·7.5h; green ≈ Day 5 11:30, merge Day 5 13:00) — was waiting 5 h for an agent window; borrowed from Dev 2's lane · locks `pkg/lib/learn`, `tasks/W-026`, `docs/technical/worker/learning-engine.md`
- **Shawn · agent 6** → **C-005** GitLab SCM connector: MR notes, commit statuses, webhooks, brow… (S·5h; green ≈ Day 5 09:00, merge Day 5 13:00) — unblocked by C-001; borrowed from Dev 1's lane · locks `pkg/lib/connectors/gitlab`, `deploy/ci/gitlab`, `tasks/C-005` +2

Ready but waiting: C-006 (no free agent window); P-013 (no free agent window)

Still running (7): W-001, W-018, W-011, W-024, P-008, P-014, P-017

### Step 8 — Day 4 17:00 · merge window

Merge **4** PRs: **P-014** (Shawn a2, green ≈ 16:30), **P-017** (Shawn a4, green ≈ 16:30), **W-011** (Dev 2 a3, green ≈ 16:30), **W-024** (Dev 2 a4, green ≈ 16:30)

Start **4** agents:

- **Shawn · agent 2** → **K-001** Skill registry and runtime: manifests, loader, project pins, se… (L·11.5h; green ≈ Day 5 16:30, merge Day 5 17:00) — unblocked by P-017 · locks `pkg/lib/skills`, `skills/README.md`, `schemas/skill` +2
- **Dev 2 · agent 3** → **W-025** Scout engine: repository scan to ScoutReport and proposals; nig… (M·7.5h; green ≈ Day 5 12:30, merge Day 5 13:00) — unblocked by P-017 · locks `pkg/lib/scout`, `tasks/W-025`, `docs/technical/worker/scout-engine.md`
- **Dev 2 · agent 4** → **W-029** Recording service: Playwright video, desktop ffmpeg capture, We… (M·7.5h; green ≈ Day 5 12:30, merge Day 5 13:00) — unblocked by P-017 · locks `pkg/lib/recording`, `skills/screen-recording`, `tasks/W-029` +1
- **Shawn · agent 4** → **W-030** Observability verifiers: logs, metrics, statistics, traces as e… (M·7.5h; green ≈ Day 5 12:30, merge Day 5 13:00) — unblocked by P-017; borrowed from Dev 2's lane · locks `pkg/lib/observe`, `skills/observability-logs-metrics`, `tasks/W-030` +1

Ready but waiting: W-031 (no free agent window); C-006 (no free agent window); P-013 (no free agent window)

Still running (14): U-019, V-002, V-003, C-003, C-004, C-011, W-001, W-018, V-005, V-007, P-008, V-006, W-026, C-005

### Step 9 — Day 5 08:30 · merge window

Merge **1** PR: **V-006** (Shawn a3, green ≈ 08:30)

Start **1** agent:

- **Shawn · agent 3** → **W-031** Custom verifier tools: manifest, sandboxed run, evidence, regis… (S·4.5h; green ≈ Day 5 13:00, merge Day 5 13:00) — was waiting 0.5 h for an agent window; borrowed from Dev 2's lane · locks `pkg/lib/verifiers`, `skills/custom-verifier`, `tasks/W-031` +1

Ready but waiting: C-006 (no free agent window); P-013 (no free agent window)

Still running (17): U-019, V-002, V-003, C-003, C-004, C-011, W-001, W-018, W-025, W-029, V-005, V-007, P-008, K-001, W-030, W-026, C-005

### Step 10 — Day 5 13:00 · merge window

Merge **16** PRs: **P-008** ◆ (Shawn a1, green ≈ 12:30), **C-003** (Dev 1 a4, green ≈ 12:00), **C-004** (Dev 1 a5, green ≈ 12:00), **C-005** (Shawn a6, green ≈ 09:00), **C-011** (Dev 1 a6, green ≈ 11:30), **U-019** (Dev 1 a1, green ≈ 11:30), **V-002** (Dev 1 a2, green ≈ 11:30), **V-003** (Dev 1 a3, green ≈ 11:30), **V-007** (Dev 2 a6, green ≈ 12:00), **W-001** (Dev 2 a1, green ≈ 12:30), **W-018** (Dev 2 a2, green ≈ 12:30), **W-025** (Dev 2 a3, green ≈ 12:30), **W-026** (Shawn a5, green ≈ 11:30), **W-029** (Dev 2 a4, green ≈ 12:30), **W-030** (Shawn a4, green ≈ 12:30), **W-031** (Shawn a3, green ≈ 13:00)

Start **16** agents:

- **Dev 1 · agent 1** → **A-004** Tickets API: one parser (Jira/paste/JSON/file), workbench GET/P… (L·11.5h; green ≈ Day 6 15:30, merge Day 6 17:00) — unblocked by P-008 · **critical path** · locks `cmd/qa-api/handlers/tickets`, `pkg/lib/tickets`, `tasks/A-004` +1
- **Dev 1 · agent 2** → **U-001** Console app shell: TanStack Router SPA, providers, auth, switch… (XL·17h; green ≈ Day 7 12:00, merge Day 7 13:00) — unblocked by U-019 · locks `apps/web/console/src/main.tsx`, `apps/web/console/src/app`, `apps/web/console/src/lib` +10 · screens: `FORGEQA/ui/screens/00-shell-and-states.png`
- **Dev 1 · agent 3** → **A-023** Intake webhooks (signed, audited) and the /forge-qa command end… (L·11.5h; green ≈ Day 6 15:30, merge Day 6 17:00) — unblocked by P-008 · locks `cmd/qa-api/handlers/intake`, `pkg/lib/commands`, `pkg/lib/intake` +2
- **Dev 2 · agent 1** → **W-013** S06 plan generator: cases, RTM, environments, data needs, gates… (M·7.5h; green ≈ Day 6 11:30, merge Day 6 13:00) — unblocked by W-001 · locks `pkg/lib/stages/s06plan`, `skills/roles/qa/s06-plan`, `tasks/W-013` +1
- **Dev 2 · agent 2** → **W-009** S05 inventory indexer: frameworks, test parsing, incremental ca… (M·7.5h; green ≈ Day 6 11:30, merge Day 6 13:00) — unblocked by W-001 · locks `pkg/lib/stages/s05inventory`, `pkg/lib/inventory`, `tasks/W-009` +1
- **Shawn · agent 1** → **P-015** Config engine: schemas, DB revisions, precedence merge, rollbac… (L·11.5h; green ≈ Day 6 15:30, merge Day 6 17:00) — unblocked by P-008 · locks `pkg/lib/config`, `cmd/qa-api/handlers/config`, `schemas/config` +3
- **Dev 1 · agent 4** → **A-002** Runs API: start (lock, pass, idempotency), list, detail, SSE, c… (XL·16.5h; green ≈ Day 7 11:30, merge Day 7 13:00) — unblocked by P-008 · locks `cmd/qa-api/handlers/runs`, `pkg/lib/runs`, `tasks/A-002` +1
- **Dev 1 · agent 5** → **A-024** Merged /openapi.json, readiness aggregation, docs page, route c… (M·7.5h; green ≈ Day 6 11:30, merge Day 6 13:00) — unblocked by P-008 · locks `cmd/qa-api/openapi`, `api/openapi/merge`, `tasks/A-024` +1
- **Shawn · agent 3** → **P-009** API keys for CLI/CI: create-once keys, hashing, roles, expiry, … (S·5h; green ≈ Day 6 09:00, merge Day 6 13:00) — unblocked by P-008 · locks `pkg/lib/auth`, `cmd/qa-api/handlers/apikeys`, `tasks/P-009` +2
- **Shawn · agent 4** → **P-012** Object store adapter (S3/GCS/fs), evidence keys, artifact index… (M·7.5h; green ≈ Day 6 11:30, merge Day 6 13:00) — unblocked by P-008 · locks `pkg/lib/objstore`, `pkg/lib/evidence`, `cmd/qa-api/handlers/artifacts` +3
- **Dev 1 · agent 6** → **A-007** Manual queue API: enqueue rule (FAIL never), list, accept/rejec… (M·7.5h; green ≈ Day 6 11:30, merge Day 6 13:00) — unblocked by P-008 · locks `cmd/qa-api/handlers/manualqueue`, `pkg/lib/queue`, `tasks/A-007` +1
- **Dev 2 · agent 3** → **U-017** Console api layer: TanStack Query queries, mutations, keys per … (XL·16.5h; green ≈ Day 7 11:30, merge Day 7 13:00) — unblocked by U-019; borrowed from Dev 1's lane · locks `apps/web/console/src/api/dashboard.ts`, `apps/web/console/src/api/queue.ts`, `apps/web/console/src/api/manual.ts` +31
- **Dev 2 · agent 4** → **W-006** S03 impact analysis and area tagging (symbols, diff, OpenAPI, s… (L·11.5h; green ≈ Day 6 15:30, merge Day 6 17:00) — unblocked by W-001 · locks `pkg/lib/stages/s03impact`, `pkg/lib/code`, `images/qa-worker/code-tools` +2
- **Dev 2 · agent 6** → **W-015** Clarification engine: questions, delivery, parking, answers, as… (L·11.5h; green ≈ Day 6 15:30, merge Day 6 17:00) — unblocked by W-001 · locks `pkg/lib/clarify`, `templates/comments/clarification`, `tasks/W-015` +1
- **Shawn · agent 5** → **A-012** Test steps API: revisions, comments, English rework, accept/rej… (M·7.5h; green ≈ Day 6 11:30, merge Day 6 13:00) — unblocked by P-008; borrowed from Dev 1's lane · locks `cmd/qa-api/handlers/steps`, `tasks/A-012`, `docs/technical/api/test-steps-api.md`
- **Shawn · agent 6** → **W-005** S02 AC sufficiency judge: rubric scoring, rewrites, proposed AC… (M·7.5h; green ≈ Day 6 11:30, merge Day 6 13:00) — unblocked by W-001; borrowed from Dev 2's lane · locks `pkg/lib/stages/s02judge`, `templates/comments/ac-rewrites`, `skills/roles/qa/s02` +2

Ready but waiting: W-007 (no free agent window); W-016 (no free agent window); A-013 (no free agent window); P-011 (no free agent window); W-019 (no free agent window); A-011 (no free agent window); W-008 (no free agent window); W-017 (no free agent window); W-020 (no free agent window); W-021 (no free agent window); A-005 (no free agent window); A-015 (no free agent window); A-006 (no free agent window); A-018 (no free agent window); A-022 (no free agent window); A-003 (no free agent window); A-019 (no free agent window); C-006 (no free agent window); A-001 (no free agent window); P-013 (no free agent window)

Still running (2): V-005, K-001

### Step 11 — Day 5 17:00 · merge window

Merge **2** PRs: **K-001** (Shawn a2, green ≈ 16:30), **V-005** (Dev 2 a5, green ≈ 15:30)

Start **2** agents:

- **Dev 2 · agent 5** → **W-007** S03b code brief: read-only whole-repo research worker with budg… (M·7.5h; green ≈ Day 6 12:30, merge Day 6 13:00) — was waiting 4 h for an agent window · locks `pkg/lib/stages/s03bbrief`, `pkg/lib/brief`, `skills/roles/qa/s03b` +2
- **Shawn · agent 2** → **W-016** S07 authoring ticket: Forge-format render, split by kind, inlin… (M·7.5h; green ≈ Day 6 12:30, merge Day 6 13:00) — was waiting 4 h for an agent window; borrowed from Dev 2's lane · locks `pkg/lib/stages/s07authoring`, `templates/authoring`, `tasks/W-016` +1

Ready but waiting: A-013 (no free agent window); P-011 (no free agent window); W-019 (no free agent window); A-011 (no free agent window); W-008 (no free agent window); W-017 (no free agent window); W-020 (no free agent window); K-002 (no free agent window); W-021 (no free agent window); A-005 (no free agent window); A-015 (no free agent window); K-011 (no free agent window); K-012 (no free agent window); A-006 (no free agent window); A-018 (no free agent window); A-022 (no free agent window); K-010 (no free agent window); A-003 (no free agent window); A-019 (no free agent window); C-006 (no free agent window); A-001 (no free agent window); K-005 (no free agent window); K-007 (no free agent window); K-008 (no free agent window); K-003 (no free agent window); K-004 (no free agent window); K-006 (no free agent window); K-009 (no free agent window); P-013 (no free agent window)

Still running (16): A-004, U-001, A-023, A-002, A-024, A-007, W-013, W-009, U-017, W-006, W-015, P-015, P-009, P-012, A-012, W-005

### Step 12 — Day 6 13:00 · merge window

Merge **10** PRs: **A-007** (Dev 1 a6, green ≈ 11:30), **A-012** (Shawn a5, green ≈ 11:30), **A-024** (Dev 1 a5, green ≈ 11:30), **P-009** (Shawn a3, green ≈ 09:00), **P-012** (Shawn a4, green ≈ 11:30), **W-005** (Shawn a6, green ≈ 11:30), **W-007** (Dev 2 a5, green ≈ 12:30), **W-009** (Dev 2 a2, green ≈ 11:30), **W-013** (Dev 2 a1, green ≈ 11:30), **W-016** (Shawn a2, green ≈ 12:30)

Start **10** agents:

- **Dev 2 · agent 1** → **W-014** S06 English test steps: revisions, diff, rework mode, comments,… (L·11.5h; green ≈ Day 7 15:30, merge Day 7 17:00) — unblocked by W-013 · locks `pkg/lib/steps`, `pkg/lib/stages/s06plan`, `skills/roles/qa/s06-steps` +2
- **Dev 2 · agent 2** → **W-010** S05 reuse engine (library-first) and regression selection (TIA) (L·11.5h; green ≈ Day 7 15:30, merge Day 7 17:00) — unblocked by W-009 · locks `pkg/lib/stages/s05inventory`, `tasks/W-010`, `docs/technical/worker/s05-reuse-engine-library-first.md`
- **Shawn · agent 2** → **I-001** CLI forge-qa: run/phase/steps/memory/skills/library/integrity/d… (L·12h; green ≈ Day 7 16:00, merge Day 7 17:00) — unblocked by A-024, P-009 · locks `cmd/qa-cli`, `pkg/client`, `tasks/I-001` +2
- **Dev 1 · agent 5** → **A-013** Clarifications API: list, answer, resume run, memory qa_answers (S·4.5h; green ≈ Day 7 08:30, merge Day 7 08:30) — was waiting 9 h for an agent window · locks `cmd/qa-api/handlers/clarifications`, `tasks/A-013`, `docs/technical/api/clarifications-api.md`
- **Dev 1 · agent 6** → **A-008** Manual-only sessions and per-AC marks (M·7.5h; green ≈ Day 7 11:30, merge Day 7 13:00) — unblocked by A-007 · locks `cmd/qa-api/handlers/manualqa`, `pkg/lib/manualqa`, `tasks/A-008` +1
- **Shawn · agent 3** → **P-011** Secret vault: AES-GCM store, secret_ref resolver, write-only API (M·7.5h; green ≈ Day 7 11:30, merge Day 7 13:00) — was waiting 9 h for an agent window · locks `pkg/lib/vault`, `cmd/qa-api/handlers/secrets`, `db/migrations/007_secrets.sql` +2
- **Dev 2 · agent 5** → **W-019** S09 execute and capture: skill runners, evidence rules, probes,… (XL·16.5h; green ≈ Day 8 11:30, merge Day 8 13:00) — was waiting 9 h for an agent window · locks `pkg/lib/stages/s09execute`, `pkg/lib/runners`, `tasks/W-019` +1
- **Shawn · agent 4** → **A-011** Plan API and approvals inbox: approve/rework plan, generic appr… (L·11.5h; green ≈ Day 7 15:30, merge Day 7 17:00) — was waiting 9 h for an agent window; borrowed from Dev 1's lane · locks `cmd/qa-api/handlers/approvals`, `pkg/lib/approvals`, `tasks/A-011` +1
- **Shawn · agent 5** → **W-008** S04 complexity scores and blast radius: deterministic factors, … (S·4.5h; green ≈ Day 7 08:30, merge Day 7 08:30) — was waiting 9 h for an agent window; borrowed from Dev 2's lane · locks `pkg/lib/stages/s04scores`, `tasks/W-008`, `docs/technical/worker/s04-complexity-scores-blast-radius.md`
- **Shawn · agent 6** → **W-017** S08 authoring worker: harness adapter, skill injection, RESULT.… (L·11.5h; green ≈ Day 7 15:30, merge Day 7 17:00) — was waiting 9 h for an agent window; borrowed from Dev 2's lane · locks `pkg/lib/stages/s08author`, `pkg/lib/harness`, `images/qa-worker/harness` +2

Ready but waiting: W-020 (no free agent window); A-020 (no free agent window); K-002 (no free agent window); W-021 (no free agent window); A-005 (no free agent window); A-015 (no free agent window); K-011 (no free agent window); K-012 (no free agent window); W-002 (no free agent window); A-006 (no free agent window); A-018 (no free agent window); A-022 (no free agent window); K-010 (no free agent window); A-003 (no free agent window); A-019 (no free agent window); C-006 (no free agent window); A-001 (no free agent window); K-005 (no free agent window); K-007 (no free agent window); K-008 (no free agent window); K-003 (no free agent window); K-004 (no free agent window); K-006 (no free agent window); K-009 (no free agent window); P-013 (no free agent window)

Still running (8): A-004, U-001, A-023, A-002, U-017, W-006, W-015, P-015

### Step 13 — Day 6 17:00 · merge window

Merge **5** PRs: **A-004** ◆ (Dev 1 a1, green ≈ 15:30), **A-023** (Dev 1 a3, green ≈ 15:30), **P-015** (Shawn a1, green ≈ 15:30), **W-006** (Dev 2 a4, green ≈ 15:30), **W-015** (Dev 2 a6, green ≈ 15:30)

Start **5** agents:

- **Dev 1 · agent 1** → **C-002** Jira Cloud and DC connector: issues, comments, labels, fields, … (L·12h; green ≈ Day 7 17:00, merge Day 7 17:00) — unblocked by A-004 · **critical path** · locks `pkg/lib/connectors/jira`, `tasks/C-002`, `docs/technical/connectors/jira-cloud-dc-connector.md` +1
- **Dev 1 · agent 3** → **C-007** qa-poller: Jira/PR writes, comment commands, polling loops, sch… (L·12h; green ≈ Day 7 17:00, merge Day 7 17:00) — unblocked by A-023 · locks `cmd/qa-poller`, `pkg/lib/poller`, `db/migrations/010_poller.sql` +3
- **Dev 2 · agent 4** → **W-004** S01 completeness gate: structural rules, semantic rubric, kick-… (L·11.5h; green ≈ Day 7 16:30, merge Day 7 17:00) — unblocked by A-004 · locks `pkg/lib/stages/s01gate`, `pkg/lib/gate`, `templates/comments/completeness` +3
- **Dev 2 · agent 6** → **W-003** S00 intake: ticket sources, config, pass numbering, lock, marke… (M·7.5h; green ≈ Day 7 12:30, merge Day 7 13:00) — unblocked by A-004 · locks `pkg/lib/stages/s00intake`, `tasks/W-003`, `docs/technical/worker/s00-intake.md`
- **Shawn · agent 1** → **W-020** S10 analyze: classification, per-AC verdict, gates, pass diff, … (XL·16.5h; green ≈ Day 8 12:30, merge Day 8 13:00) — was waiting 13 h for an agent window; borrowed from Dev 2's lane · locks `pkg/lib/stages/s10analyze`, `pkg/lib/verdict`, `skills/roles/qa/s10` +2

Ready but waiting: A-017 (no free agent window); A-020 (no free agent window); K-002 (no free agent window); W-021 (no free agent window); A-005 (no free agent window); A-015 (no free agent window); A-016 (no free agent window); A-014 (no free agent window); K-011 (no free agent window); K-012 (no free agent window); W-002 (no free agent window); A-006 (no free agent window); A-018 (no free agent window); A-022 (no free agent window); K-010 (no free agent window); A-003 (no free agent window); A-019 (no free agent window); C-006 (no free agent window); A-001 (no free agent window); K-005 (no free agent window); K-007 (no free agent window); K-008 (no free agent window); K-003 (no free agent window); K-004 (no free agent window); K-006 (no free agent window); K-009 (no free agent window); P-013 (no free agent window)

Still running (13): U-001, A-002, A-013, A-008, W-014, W-010, U-017, W-019, I-001, P-011, A-011, W-008, W-017

### Step 14 — Day 7 08:30 · merge window

Merge **2** PRs: **A-013** (Dev 1 a5, green ≈ 08:30), **W-008** (Shawn a5, green ≈ 08:30)

Start **2** agents:

- **Dev 1 · agent 5** → **A-017** Inventory, Areas, Regression plans and Schedules API (M·7.5h; green ≈ Day 7 16:00, merge Day 7 17:00) — was waiting 0.5 h for an agent window · locks `cmd/qa-api/handlers/catalog`, `tasks/A-017`, `docs/technical/api/inventory-areas-regression-plans-schedules.md`
- **Shawn · agent 5** → **A-020** Reports, outputs and bundle API: ledger, monthly, changelog, CS… (M·7.5h; green ≈ Day 7 16:00, merge Day 7 17:00) — was waiting 4.5 h for an agent window; borrowed from Dev 1's lane · locks `cmd/qa-api/handlers/reports`, `tasks/A-020`, `docs/technical/api/reports-outputs-bundle-api.md`

Ready but waiting: K-002 (no free agent window); W-021 (no free agent window); A-005 (no free agent window); A-015 (no free agent window); A-016 (no free agent window); A-014 (no free agent window); K-011 (no free agent window); K-012 (no free agent window); W-002 (no free agent window); A-006 (no free agent window); A-018 (no free agent window); A-022 (no free agent window); K-010 (no free agent window); A-003 (no free agent window); A-019 (no free agent window); C-006 (no free agent window); A-001 (no free agent window); K-005 (no free agent window); K-007 (no free agent window); K-008 (no free agent window); K-003 (no free agent window); K-004 (no free agent window); K-006 (no free agent window); K-009 (no free agent window); P-013 (no free agent window)

Still running (16): C-002, U-001, C-007, A-002, A-008, W-014, W-010, U-017, W-004, W-019, W-003, W-020, I-001, P-011, A-011, W-017

### Step 15 — Day 7 13:00 · merge window

Merge **6** PRs: **A-002** (Dev 1 a4, green ≈ 11:30), **A-008** (Dev 1 a6, green ≈ 11:30), **P-011** (Shawn a3, green ≈ 11:30), **U-001** (Dev 1 a2, green ≈ 12:00), **U-017** (Dev 2 a3, green ≈ 11:30), **W-003** (Dev 2 a6, green ≈ 12:30)

Start **6** agents:

- **Dev 1 · agent 2** → **A-010** Manual submit: overall pass/fail/accept_risk/request_test_fix w… (M·7.5h; green ≈ Day 8 11:30, merge Day 8 13:00) — unblocked by A-008 · locks `cmd/qa-api/handlers/manualqa`, `pkg/lib/manualqa`, `tasks/A-010` +1
- **Dev 1 · agent 4** → **A-021** Connectors, environments, models, setup wizard and notification… (L·11.5h; green ≈ Day 8 15:30, merge Day 8 17:00) — unblocked by P-011 · locks `cmd/qa-api/handlers/connectors`, `cmd/qa-api/handlers/setup`, `cmd/qa-api/handlers/notifications` +3
- **Dev 1 · agent 6** → **A-009** Manual evidence files: upload, list, stream, delete with limits (S·4.5h; green ≈ Day 8 08:30, merge Day 8 08:30) — unblocked by A-008 · locks `cmd/qa-api/handlers/manualevidence`, `tasks/A-009`, `docs/technical/api/manual-evidence-files.md`
- **Shawn · agent 3** → **K-002** Unit framework skills: gotest-unit, vitest-unit, pytest-unit, j… (L·12h; green ≈ Day 8 16:00, merge Day 8 17:00) — was waiting 14 h for an agent window · locks `skills/gotest-unit`, `skills/vitest-unit`, `skills/pytest-unit` +5
- **Dev 2 · agent 3** → **W-021** S11 dispose: render engine, Jira/PR write plan, queue XOR kick-… (L·11.5h; green ≈ Day 8 15:30, merge Day 8 17:00) — was waiting 18 h for an agent window · locks `pkg/lib/stages/s11dispose`, `pkg/lib/render`, `templates/render` +2
- **Dev 2 · agent 6** → **W-022** Re-entry modes: retest, test_fix, replan, steps_rework, regress… (L·11.5h; green ≈ Day 8 15:30, merge Day 8 17:00) — unblocked by A-002 · locks `pkg/lib/reentry`, `pkg/lib/pipeline`, `tasks/W-022` +1

Ready but waiting: A-005 (no free agent window); A-015 (no free agent window); A-016 (no free agent window); A-014 (no free agent window); K-011 (no free agent window); K-012 (no free agent window); W-002 (no free agent window); A-006 (no free agent window); A-018 (no free agent window); A-022 (no free agent window); K-010 (no free agent window); A-003 (no free agent window); A-019 (no free agent window); U-004 (no free agent window); C-006 (no free agent window); A-001 (no free agent window); K-005 (no free agent window); K-007 (no free agent window); K-008 (no free agent window); K-003 (no free agent window); K-004 (no free agent window); K-006 (no free agent window); K-009 (no free agent window); P-013 (no free agent window)

Still running (12): C-002, C-007, A-017, W-014, W-010, W-004, W-019, W-020, I-001, A-011, A-020, W-017

### Step 16 — Day 7 17:00 · merge window

Merge **10** PRs: **C-002** ◆ (Dev 1 a1, green ≈ 17:00), **A-011** (Shawn a4, green ≈ 15:30), **A-017** (Dev 1 a5, green ≈ 16:00), **A-020** (Shawn a5, green ≈ 16:00), **C-007** (Dev 1 a3, green ≈ 17:00), **I-001** (Shawn a2, green ≈ 16:00), **W-004** (Dev 2 a4, green ≈ 16:30), **W-010** (Dev 2 a2, green ≈ 15:30), **W-014** (Dev 2 a1, green ≈ 15:30), **W-017** (Shawn a6, green ≈ 15:30)

Start **10** agents:

- **Shawn · agent 2** → **E-001** E2E harness + Phase A/B: gate, judge, plan, steps rework, clari… (XL·16.5h; green ≈ Day 9 12:30, merge Day 9 13:00) — unblocked by W-004, W-010, W-014, C-002 · **critical path** · locks `tests/e2e/harness`, `tests/e2e/phaseab`, `Makefile.e2e` +2
- **Shawn · agent 4** → **I-002** All-in-one: serve --all with embedded console, images, compose,… (L·12h; green ≈ Day 8 17:00, merge Day 8 17:00) — unblocked by I-001, C-007 · locks `cmd/qa-cli/serve`, `images/forge-qa`, `deploy/compose/all-in-one` +4
- **Dev 1 · agent 1** → **A-005** Skills API: catalog, project pins, import, selftest, manifest, … (M·7.5h; green ≈ Day 8 12:30, merge Day 8 13:00) — was waiting 22 h for an agent window · locks `cmd/qa-api/handlers/skills`, `tasks/A-005`, `docs/technical/api/skills-api.md`
- **Dev 1 · agent 3** → **A-015** Memory and Scout API: entries, confirm/reject, render, import, … (M·7.5h; green ≈ Day 8 12:30, merge Day 8 13:00) — was waiting 22 h for an agent window · locks `cmd/qa-api/handlers/memory`, `tasks/A-015`, `docs/technical/api/memory-scout-api.md`
- **Dev 1 · agent 5** → **A-016** Strategies API: CRUD, versions, proposals list/decide, human pr… (M·7.5h; green ≈ Day 8 12:30, merge Day 8 13:00) — was waiting 9 h for an agent window · locks `cmd/qa-api/handlers/strategies`, `tasks/A-016`, `docs/technical/api/strategies-api.md`
- **Dev 2 · agent 1** → **A-014** Applicability override API and strategy selections read API (S·4.5h; green ≈ Day 8 09:30, merge Day 8 13:00) — was waiting 9 h for an agent window; borrowed from Dev 1's lane · locks `cmd/qa-api/handlers/applicability`, `tasks/A-014`, `docs/technical/api/applicability-override-api-strategy-selections.md`
- **Shawn · agent 5** → **K-011** Injector skills: redis, kafka, http-webhook inject and db-seed-… (M·8h; green ≈ Day 8 13:00, merge Day 8 13:00) — was waiting 18 h for an agent window · locks `skills/redis-inject`, `skills/kafka-inject`, `skills/http-webhook-inject` +4
- **Shawn · agent 6** → **K-012** Utility skills: cli-golden, synthetic-data, recording, manual, … (M·8h; green ≈ Day 8 13:00, merge Day 8 13:00) — was waiting 18 h for an agent window · locks `skills/cli-golden`, `skills/manual`, `skills/custom-verifier/authoring` +5
- **Dev 2 · agent 2** → **W-002** RunBundle writer, ledger recorder, events.jsonl, artifacts inde… (M·7.5h; green ≈ Day 8 12:30, merge Day 8 13:00) — was waiting 13 h for an agent window · locks `pkg/lib/bundle`, `pkg/lib/ledger`, `tasks/W-002` +1
- **Dev 2 · agent 4** → **W-023** Approvals engine handlers: plan, steps, risk, costly skill, pro… (M·7.5h; green ≈ Day 8 12:30, merge Day 8 13:00) — unblocked by A-011 · locks `pkg/lib/approvals`, `tasks/W-023`, `docs/technical/worker/approvals-engine-handlers.md`

Ready but waiting: A-006 (no free agent window); A-018 (no free agent window); A-022 (no free agent window); K-010 (no free agent window); A-003 (no free agent window); A-019 (no free agent window); U-004 (no free agent window); U-012 (no free agent window); U-014 (no free agent window); C-006 (no free agent window); A-001 (no free agent window); C-009 (no free agent window); C-012 (no free agent window); K-005 (no free agent window); K-007 (no free agent window); K-008 (no free agent window); K-003 (no free agent window); K-004 (no free agent window); K-006 (no free agent window); K-009 (no free agent window); P-013 (no free agent window); I-006 (no free agent window)

Still running (8): A-010, A-021, A-009, W-021, W-019, W-022, W-020, K-002

### Step 17 — Day 8 08:30 · merge window

Merge **1** PR: **A-009** (Dev 1 a6, green ≈ 08:30)

Start **1** agent:

- **Dev 1 · agent 6** → **A-006** Library API: list, search by AC text, approve/retire, versions,… (S·4.5h; green ≈ Day 8 13:00, merge Day 8 13:00) — was waiting 22.5 h for an agent window · locks `cmd/qa-api/handlers/library`, `tasks/A-006`, `docs/technical/api/library-api.md`

Ready but waiting: A-018 (no free agent window); A-022 (no free agent window); K-010 (no free agent window); A-003 (no free agent window); A-019 (no free agent window); U-004 (no free agent window); U-012 (no free agent window); U-014 (no free agent window); C-006 (no free agent window); A-001 (no free agent window); C-009 (no free agent window); C-012 (no free agent window); K-005 (no free agent window); K-007 (no free agent window); K-008 (no free agent window); K-003 (no free agent window); K-004 (no free agent window); K-006 (no free agent window); K-009 (no free agent window); P-013 (no free agent window); I-006 (no free agent window)

Still running (17): A-005, A-010, A-015, A-021, A-016, A-014, W-002, W-021, W-023, W-019, W-022, W-020, E-001, K-002, I-002, K-011, K-012

### Step 18 — Day 8 13:00 · merge window

Merge **12** PRs: **A-005** (Dev 1 a1, green ≈ 12:30), **A-006** (Dev 1 a6, green ≈ 13:00), **A-010** (Dev 1 a2, green ≈ 11:30), **A-014** (Dev 2 a1, green ≈ 09:30), **A-015** (Dev 1 a3, green ≈ 12:30), **A-016** (Dev 1 a5, green ≈ 12:30), **K-011** (Shawn a5, green ≈ 13:00), **K-012** (Shawn a6, green ≈ 13:00), **W-002** (Dev 2 a2, green ≈ 12:30), **W-019** (Dev 2 a5, green ≈ 11:30), **W-020** (Shawn a1, green ≈ 12:30), **W-023** (Dev 2 a4, green ≈ 12:30)

Start **12** agents:

- **Dev 1 · agent 1** → **A-018** Voice API: scenarios, compile/run/replay/promote, routes, artif… (S·4.5h; green ≈ Day 9 08:30, merge Day 9 08:30) — was waiting 27 h for an agent window · locks `cmd/qa-api/handlers/voice`, `tasks/A-018`, `docs/technical/api/voice-api.md`
- **Dev 1 · agent 2** → **A-022** Datasets and custom verifiers API (S·4.5h; green ≈ Day 9 08:30, merge Day 9 08:30) — was waiting 27 h for an agent window · locks `cmd/qa-api/handlers/datasets`, `tasks/A-022`, `docs/technical/api/datasets-custom-verifiers-api.md`
- **Shawn · agent 1** → **K-010** observability-logs-metrics skill: author observation assertions… (S·5h; green ≈ Day 9 09:00, merge Day 9 13:00) — was waiting 23 h for an agent window · locks `skills/observability-logs-metrics`, `tasks/K-010`, `docs/technical/skills/observability-logs-metrics-skill.md` +1
- **Dev 1 · agent 3** → **A-003** Work queue API and dashboard counters (S·4.5h; green ≈ Day 9 08:30, merge Day 9 08:30) — was waiting 27 h for an agent window · locks `cmd/qa-api/handlers/queue`, `cmd/qa-api/handlers/dashboard`, `tasks/A-003` +1
- **Dev 1 · agent 5** → **A-019** Repository API: tree, file, blame, PRs, search, propose test-pa… (S·4.5h; green ≈ Day 9 08:30, merge Day 9 08:30) — was waiting 27 h for an agent window · locks `cmd/qa-api/handlers/repo`, `tasks/A-019`, `docs/technical/api/repository-api.md`
- **Dev 2 · agent 1** → **V-008** twoway-voice-e2e skill and S06/S08/S09/S10 stage integration (XL·16.5h; green ≈ Day 10 11:30, merge Day 10 13:00) — unblocked by W-019 · locks `skills/twoway-voice-e2e`, `pkg/lib/stages/s06plan`, `pkg/lib/stages/s08author` +4
- **Dev 1 · agent 6** → **U-003** Manual QA inbox and Manual review page: marks, evidence upload,… (XL·17h; green ≈ Day 10 12:00, merge Day 10 13:00) — unblocked by A-010 · locks `apps/web/console/src/modules/manual-qa`, `apps/web/console/src/routes/qa.queue.manual.index.tsx`, `apps/web/console/src/routes/qa.queue.manual.$id.tsx` +5 · screens: `FORGEQA/ui/screens/02b-manual-qa-inbox.png`, `FORGEQA/ui/screens/02c-manual-review.png`
- **Dev 2 · agent 2** → **U-004** Ticket workbench: paste/load, gate, code brief, steps editor, A… (XL·17h; green ≈ Day 10 12:00, merge Day 10 13:00) — was waiting 9 h for an agent window; borrowed from Dev 1's lane · locks `apps/web/console/src/modules/workbench`, `apps/web/console/src/routes/qa.tickets.new.tsx`, `apps/web/console/src/routes/qa.tickets.$ref.tsx` +5 · screens: `FORGEQA/ui/screens/03a-ticket-new.png`, `FORGEQA/ui/screens/03-ticket-workbench.png`
- **Shawn · agent 5** → **U-005** Run detail and output previews: stages, AC matrix, evidence, in… (XL·17h; green ≈ Day 10 12:00, merge Day 10 13:00) — unblocked by A-014; borrowed from Dev 1's lane · locks `apps/web/console/src/modules/run-detail`, `apps/web/console/src/routes/qa.runs.$id.index.tsx`, `apps/web/console/src/routes/qa.runs.$id.outputs.jira.tsx` +9 · screens: `FORGEQA/ui/screens/04-run-detail.png`, `FORGEQA/ui/screens/12-output-jira-comment.png`, `FORGEQA/ui/screens/13-output-pr-check.png`, `FORGEQA/ui/screens/14-output-bundle.png`
- **Dev 2 · agent 4** → **U-008** Strategies (editor, versions, proposals review) and Skills scre… (XL·17h; green ≈ Day 10 12:00, merge Day 10 13:00) — unblocked by A-016, A-005; borrowed from Dev 1's lane · locks `apps/web/console/src/modules/strategies-skills`, `apps/web/console/src/routes/qa.strategies.index.tsx`, `apps/web/console/src/routes/qa.strategies.$key.tsx` +7 · screens: `FORGEQA/ui/screens/16-strategies.png`, `FORGEQA/ui/screens/18-skills.png`
- **Shawn · agent 6** → **U-009** Memory, Scout review, Areas & regression and Schedules screens (XL·17h; green ≈ Day 10 12:00, merge Day 10 13:00) — unblocked by A-015; borrowed from Dev 1's lane · locks `apps/web/console/src/modules/memory-scout-areas`, `apps/web/console/src/routes/qa.memory.tsx`, `apps/web/console/src/routes/qa.scout.tsx` +8 · screens: `FORGEQA/ui/screens/19-memory.png`, `FORGEQA/ui/screens/20-scout.png`, `FORGEQA/ui/screens/21-areas-regression.png`
- **Dev 2 · agent 5** → **U-012** Reports (ledger, trends, monthly, changelog, export) and Audit … (XL·17h; green ≈ Day 10 12:00, merge Day 10 13:00) — was waiting 5 h for an agent window; borrowed from Dev 1's lane · locks `apps/web/console/src/modules/reports-audit`, `apps/web/console/src/routes/qa.reports.index.tsx`, `apps/web/console/src/routes/qa.reports.monthly.tsx` +9 · screens: `FORGEQA/ui/screens/09-reports.png`, `FORGEQA/ui/screens/09b-monthly-report.png`, `FORGEQA/ui/screens/09c-changelog.png`, `FORGEQA/ui/screens/25-audit.png`

Ready but waiting: U-014 (no free agent window); C-006 (no free agent window); U-006 (no free agent window); A-001 (no free agent window); C-009 (no free agent window); C-012 (no free agent window); K-005 (no free agent window); K-007 (no free agent window); K-008 (no free agent window); K-003 (no free agent window); K-004 (no free agent window); K-006 (no free agent window); K-009 (no free agent window); P-013 (no free agent window); I-006 (no free agent window)

Still running (6): A-021, W-021, W-022, E-001, K-002, I-002

### Step 19 — Day 8 17:00 · merge window

Merge **5** PRs: **A-021** (Dev 1 a4, green ≈ 15:30), **I-002** (Shawn a4, green ≈ 17:00), **K-002** (Shawn a3, green ≈ 16:00), **W-021** (Dev 2 a3, green ≈ 15:30), **W-022** (Dev 2 a6, green ≈ 15:30)

Start **5** agents:

- **Dev 1 · agent 4** → **U-013** Setup wizard and Configuration: integrations, vault, environmen… (XL·17h; green ≈ Day 10 13:00, merge Day 10 13:00) — unblocked by A-021 · locks `apps/web/console/src/modules/setup-config`, `apps/web/console/src/routes/qa.setup.tsx`, `apps/web/console/src/routes/qa.config.index.tsx` +6 · screens: `FORGEQA/ui/screens/10-setup-wizard.png`, `FORGEQA/ui/screens/11-configuration.png`
- **Shawn · agent 3** → **U-014** Approvals inbox, Clarifications, Steps browser and Tenants admi… (XL·17h; green ≈ Day 10 13:00, merge Day 10 13:00) — was waiting 9 h for an agent window; borrowed from Dev 1's lane · locks `apps/web/console/src/modules/approvals-clarifications-admin`, `apps/web/console/src/routes/qa.approvals.tsx`, `apps/web/console/src/routes/qa.clarifications.tsx` +9 · screens: `FORGEQA/ui/screens/22-approvals.png`, `FORGEQA/ui/screens/23-steps-browser.png`, `FORGEQA/ui/screens/26-clarifications.png`, `FORGEQA/ui/screens/27-tenants-admin.png`
- **Dev 2 · agent 3** → **C-006** Git operations library and local_fs SCM: clone, branch, commit … (M·7.5h; green ≈ Day 9 12:30, merge Day 9 13:00) — was waiting 40 h for an agent window; borrowed from Dev 1's lane · locks `pkg/lib/git`, `pkg/lib/connectors/localfs`, `tasks/C-006` +1
- **Shawn · agent 4** → **I-003** install.sh, upgrade/backup/uninstall, systemd unit, cloud-init … (L·12h; green ≈ Day 9 17:00, merge Day 9 17:00) — unblocked by I-002 · locks `scripts/install`, `install`, `deploy/systemd` +4
- **Dev 2 · agent 6** → **U-006** Plan review: cases, RTM, applicability overrides, selections, a… (L·12h; green ≈ Day 9 17:00, merge Day 9 17:00) — was waiting 4 h for an agent window; borrowed from Dev 1's lane · locks `apps/web/console/src/modules/plan-review`, `apps/web/console/src/routes/qa.runs.$id.plan.tsx`, `tasks/U-006` +3 · screens: `FORGEQA/ui/screens/05-plan-review.png`

Ready but waiting: A-001 (no free agent window); C-009 (no free agent window); C-012 (no free agent window); K-005 (no free agent window); K-007 (no free agent window); K-008 (no free agent window); K-003 (no free agent window); K-004 (no free agent window); K-006 (no free agent window); K-009 (no free agent window); P-013 (no free agent window); I-004 (no free agent window); I-005 (no free agent window); I-006 (no free agent window)

Still running (13): A-018, A-022, A-003, A-019, U-003, V-008, U-004, U-008, U-012, K-010, E-001, U-005, U-009

### Step 20 — Day 9 08:30 · merge window

Merge **4** PRs: **A-003** (Dev 1 a3, green ≈ 08:30), **A-018** (Dev 1 a1, green ≈ 08:30), **A-019** (Dev 1 a5, green ≈ 08:30), **A-022** (Dev 1 a2, green ≈ 08:30)

Start **4** agents:

- **Dev 1 · agent 1** → **U-007** Inventory, Library and Datasets screens (XL·17h; green ≈ Day 10 16:30, merge Day 10 17:00) — unblocked by A-022 · locks `apps/web/console/src/modules/inventory-library-datasets`, `apps/web/console/src/routes/qa.inventory.tsx`, `apps/web/console/src/routes/qa.library.tsx` +7 · screens: `FORGEQA/ui/screens/06-test-inventory.png`, `FORGEQA/ui/screens/17-library.png`, `FORGEQA/ui/screens/24-datasets.png`
- **Dev 1 · agent 2** → **U-010** Voice Scenario Studio: timeline, compile lint, run, replay, rou… (XL·17h; green ≈ Day 10 16:30, merge Day 10 17:00) — unblocked by A-018 · locks `apps/web/console/src/modules/voice-studio`, `apps/web/console/src/routes/qa.voice.index.tsx`, `apps/web/console/src/routes/qa.voice.$id.tsx` +6 · screens: `FORGEQA/ui/screens/07-voice-studio.png`
- **Dev 1 · agent 3** → **U-002** Dashboard and Work queue screens with live stage chips (L·12h; green ≈ Day 10 11:30, merge Day 10 13:00) — unblocked by A-003 · locks `apps/web/console/src/modules/dashboard-queue`, `apps/web/console/src/routes/qa.index.tsx`, `apps/web/console/src/routes/qa.queue.index.tsx` +5 · screens: `FORGEQA/ui/screens/01-dashboard.png`, `FORGEQA/ui/screens/02-work-queue.png`
- **Dev 1 · agent 5** → **U-011** Repository browser: tree, file viewer, blame, PRs, search, prop… (L·12h; green ≈ Day 10 11:30, merge Day 10 13:00) — unblocked by A-019 · locks `apps/web/console/src/modules/repo`, `apps/web/console/src/routes/qa.repo.index.tsx`, `apps/web/console/src/routes/qa.repo.prs.tsx` +5 · screens: `FORGEQA/ui/screens/08-repository.png`

Ready but waiting: A-001 (no free agent window); C-009 (no free agent window); C-012 (no free agent window); K-005 (no free agent window); K-007 (no free agent window); K-008 (no free agent window); K-003 (no free agent window); K-004 (no free agent window); K-006 (no free agent window); K-009 (no free agent window); P-013 (no free agent window); I-004 (no free agent window); I-005 (no free agent window); I-006 (no free agent window)

Still running (14): U-013, U-003, V-008, U-004, C-006, U-008, U-012, U-006, K-010, E-001, U-014, I-003, U-005, U-009

### Step 21 — Day 9 13:00 · merge window

Merge **3** PRs: **E-001** ◆ (Shawn a2, green ≈ 12:30), **C-006** (Dev 2 a3, green ≈ 12:30), **K-010** (Shawn a1, green ≈ 09:00)

> **GATE G4 — Pipeline Phase A/B** is complete in this window. Run: E-001 green: `go test ./tests/e2e/phaseab/...` (gate, judge, plan, steps rework, clarifications); RunBundle for each scenario contains stage JSON S00–S07 and events.jsonl. If red: Phase C tickets that are not yet started wait; running ones continue on fakes.

Start **3** agents:

- **Shawn · agent 1** → **E-005** E2E Phase C: PASS/FAIL/RISK, Q6/Q8/Q10–Q12, re-entry, manual QA… (XL·16.5h; green ≈ Day 11 11:30, merge Day 11 13:00) — unblocked by E-001, K-010 · **critical path** · locks `tests/e2e/phasec`, `tasks/E-005`, `docs/technical/quality/e2e-phase-c.md`
- **Shawn · agent 2** → **A-001** Projects, members, tenants, archive and audit API with tenancy … (L·11.5h; green ≈ Day 10 15:30, merge Day 10 17:00) — was waiting 36 h for an agent window; borrowed from Dev 1's lane · locks `cmd/qa-api/handlers/projects`, `pkg/lib/projects`, `pkg/lib/audit` +2
- **Dev 2 · agent 3** → **C-009** Jira Rovo MCP tracker connector for Forge deployments with REST… (S·5h; green ≈ Day 10 09:00, merge Day 10 13:00) — was waiting 14 h for an agent window; borrowed from Dev 1's lane · locks `pkg/lib/connectors/jira_rovo`, `pkg/lib/mcp`, `tasks/C-009` +2

Ready but waiting: C-012 (no free agent window); K-005 (no free agent window); K-007 (no free agent window); K-008 (no free agent window); K-003 (no free agent window); K-004 (no free agent window); K-006 (no free agent window); K-009 (no free agent window); C-010 (no free agent window); P-013 (no free agent window); I-004 (no free agent window); I-005 (no free agent window); I-006 (no free agent window); V-009 (no free agent window)

Still running (15): U-007, U-010, U-002, U-013, U-011, U-003, V-008, U-004, U-008, U-012, U-006, U-014, I-003, U-005, U-009

### Step 22 — Day 9 17:00 · merge window

Merge **2** PRs: **I-003** (Shawn a4, green ≈ 17:00), **U-006** (Dev 2 a6, green ≈ 17:00)

Start **2** agents:

- **Shawn · agent 4** → **C-012** Jira setup: custom fields, transitions bootstrap and template c… (M·8h; green ≈ Day 10 13:00, merge Day 10 13:00) — was waiting 18 h for an agent window; borrowed from Dev 1's lane · locks `pkg/lib/connectors/jira`, `tasks/C-012`, `docs/technical/connectors/jira-setup.md` +1
- **Dev 2 · agent 6** → **K-005** API contract skills: openapi-schemathesis, spectral-oasdiff, pa… (M·8h; green ≈ Day 10 13:00, merge Day 10 13:00) — was waiting 36 h for an agent window; borrowed from Shawn's lane · locks `skills/openapi-schemathesis`, `skills/spectral-oasdiff`, `skills/pact-contract` +3

Ready but waiting: K-007 (no free agent window); K-008 (no free agent window); K-003 (no free agent window); K-004 (no free agent window); K-006 (no free agent window); K-009 (no free agent window); C-010 (no free agent window); P-013 (no free agent window); I-004 (no free agent window); I-005 (no free agent window); I-006 (no free agent window); V-009 (no free agent window)

Still running (16): U-007, U-010, U-002, U-013, U-011, U-003, V-008, U-004, C-009, U-008, U-012, E-005, A-001, U-014, U-005, U-009

### Step 23 — Day 10 13:00 · merge window

Merge **14** PRs: **C-009** (Dev 2 a3, green ≈ 09:00), **C-012** (Shawn a4, green ≈ 13:00), **K-005** (Dev 2 a6, green ≈ 13:00), **U-002** (Dev 1 a3, green ≈ 11:30), **U-003** (Dev 1 a6, green ≈ 12:00), **U-004** (Dev 2 a2, green ≈ 12:00), **U-005** (Shawn a5, green ≈ 12:00), **U-008** (Dev 2 a4, green ≈ 12:00), **U-009** (Shawn a6, green ≈ 12:00), **U-011** (Dev 1 a5, green ≈ 11:30), **U-012** (Dev 2 a5, green ≈ 12:00), **U-013** (Dev 1 a4, green ≈ 13:00), **U-014** (Shawn a3, green ≈ 13:00), **V-008** (Dev 2 a1, green ≈ 11:30)

Start **14** agents:

- **Shawn · agent 3** → **K-007** Security skills: zap-baseline scan and sast-pack (semgrep, gitl… (M·8h; green ≈ Day 11 12:00, merge Day 11 13:00) — was waiting 41 h for an agent window · locks `skills/zap-baseline`, `skills/sast-pack`, `tasks/K-007` +2
- **Shawn · agent 4** → **K-008** Accessibility and visual skills: axe-a11y and lostpixel-visual … (M·8h; green ≈ Day 11 12:00, merge Day 11 13:00) — was waiting 41 h for an agent window · locks `skills/axe-a11y`, `skills/lostpixel-visual`, `tasks/K-008` +2
- **Shawn · agent 5** → **K-003** playwright-ui skill: video/trace/HAR, axe and visual hooks, Pla… (S·5h; green ≈ Day 11 09:00, merge Day 11 13:00) — was waiting 41 h for an agent window · locks `skills/playwright-ui`, `tasks/K-003`, `docs/technical/skills/playwright-ui-skill.md` +1
- **Shawn · agent 6** → **K-004** API request skills: playwright-api and python-api-pytest with s… (S·5h; green ≈ Day 11 09:00, merge Day 11 13:00) — was waiting 41 h for an agent window · locks `skills/playwright-api`, `skills/python-api-pytest`, `tasks/K-004` +2
- **Dev 2 · agent 1** → **K-006** k6-perf skill: thresholds from NFR ACs, scripts, summary JSON, … (S·5h; green ≈ Day 11 09:00, merge Day 11 13:00) — was waiting 41 h for an agent window; borrowed from Shawn's lane · locks `skills/k6-perf`, `tasks/K-006`, `docs/technical/skills/k6-perf-skill.md` +1
- **Dev 2 · agent 2** → **K-009** promptfoo-ai skill: eval suites for AI features with judge and … (S·5h; green ≈ Day 11 09:00, merge Day 11 13:00) — was waiting 41 h for an agent window; borrowed from Shawn's lane · locks `skills/promptfoo-ai`, `tasks/K-009`, `docs/technical/skills/promptfoo-ai-skill.md` +1
- **Dev 1 · agent 3** → **C-010** Repository service: tree, file, blame, PRs, code search, test-p… (S·4.5h; green ≈ Day 11 08:30, merge Day 11 08:30) — was waiting 9 h for an agent window · locks `pkg/lib/repo`, `tasks/C-010`, `docs/technical/connectors/repository-service.md`
- **Dev 2 · agent 3** → **F-001** Forge adapters: sandbox-agent, evidence service, OPA, Bifrost, … (M·7.5h; green ≈ Day 11 11:30, merge Day 11 13:00) — unblocked by C-009; borrowed from Shawn's lane · locks `pkg/lib/sandbox/forge`, `pkg/lib/evidence/forge`, `pkg/lib/policy/forge` +4
- **Dev 1 · agent 4** → **P-013** Model router: logical models, providers, JSON-mode, pricing, le… (L·11.5h; green ≈ Day 11 15:30, merge Day 11 17:00) — was waiting 59 h for an agent window; borrowed from Shawn's lane · locks `pkg/lib/models`, `cmd/qa-api/handlers/models`, `tasks/P-013` +1
- **Dev 2 · agent 4** → **E-003** Docs and runbooks: getting started, concepts, guides, reference… (XL·16.5h; green ≈ Day 12 11:30, merge Day 12 13:00) — unblocked by U-013; borrowed from Shawn's lane · locks `docs/user/getting-started`, `docs/user/concepts`, `docs/user/guides` +11
- **Dev 1 · agent 5** → **I-004** Helm chart, k8s-job sandbox implementation, ExternalSecrets, HPA (M·8h; green ≈ Day 11 12:00, merge Day 11 13:00) — was waiting 14 h for an agent window; borrowed from Shawn's lane · locks `deploy/helm/forge-qa`, `pkg/lib/sandbox/k8sjob`, `tasks/I-004` +2
- **Dev 2 · agent 5** → **I-005** GCP Terraform: Cloud Run/GKE, Cloud SQL, GCS, Pub/Sub, Memoryst… (M·8h; green ≈ Day 11 12:00, merge Day 11 13:00) — was waiting 14 h for an agent window; borrowed from Shawn's lane · locks `deploy/terraform/gcp`, `tasks/I-005`, `docs/technical/install/gcp-terraform.md` +1
- **Dev 1 · agent 6** → **I-006** CI includes: Bitbucket pipe, GitHub Action, GitLab template and… (M·8h; green ≈ Day 11 12:00, merge Day 11 13:00) — was waiting 23 h for an agent window; borrowed from Shawn's lane · locks `cmd/qa-cli/ci`, `deploy/ci`, `examples/ci` +3
- **Dev 2 · agent 6** → **V-009** Suite promotion PR into the ADDI repo and route requests for mi… (M·7.5h; green ≈ Day 11 11:30, merge Day 11 13:00) — was waiting 9 h for an agent window · locks `pkg/lib/voice/promote`, `templates/voice/route-request.md.tmpl`, `templates/voice/suite-row.md.tmpl` +2

Still running (4): U-007, U-010, E-005, A-001

### Step 24 — Day 10 17:00 · merge window

Merge **3** PRs: **A-001** (Shawn a2, green ≈ 15:30), **U-007** (Dev 1 a1, green ≈ 16:30), **U-010** (Dev 1 a2, green ≈ 16:30)

No new agents: nothing else is unblocked yet.

Still running (15): C-010, P-013, I-004, I-006, K-006, K-009, F-001, E-003, I-005, V-009, E-005, K-007, K-008, K-003, K-004

_Free windows after this step: 3._

### Step 25 — Day 11 08:30 · merge window

Merge **1** PR: **C-010** (Dev 1 a3, green ≈ 08:30)

> **GATE G3 — API surface + connectors** is complete in this window. Run: A-024 OpenAPI contract test green (routes ⇔ `spec/openapi/*.yaml`); every handler registered in `cmd/qa-api/routes.go`; UnpackToken + membership on every route; connector suites replay recorded HTTP fixtures (no live Jira/Bitbucket in tests). If red: Console pages that call the red area wait; other lanes continue.

No new agents: nothing else is unblocked yet.

Still running (14): P-013, I-004, I-006, K-006, K-009, F-001, E-003, I-005, V-009, E-005, K-007, K-008, K-003, K-004

_Free windows after this step: 4._

### Step 26 — Day 11 13:00 · merge window

Merge **12** PRs: **E-005** ◆ (Shawn a1, green ≈ 11:30), **F-001** (Dev 2 a3, green ≈ 11:30), **I-004** (Dev 1 a5, green ≈ 12:00), **I-005** (Dev 2 a5, green ≈ 12:00), **I-006** (Dev 1 a6, green ≈ 12:00), **K-003** (Shawn a5, green ≈ 09:00), **K-004** (Shawn a6, green ≈ 09:00), **K-006** (Dev 2 a1, green ≈ 09:00), **K-007** (Shawn a3, green ≈ 12:00), **K-008** (Shawn a4, green ≈ 12:00), **K-009** (Dev 2 a2, green ≈ 09:00), **V-009** (Dev 2 a6, green ≈ 11:30)

> **GATE G6 — Voice** is complete in this window. Run: V-008 green: twoway voice E2E against `fixtures/qa/voice-mock` (four artifacts, WER assert, replay HTML); voice stays opt-in: applicability skips voice unless the project enables it. If red: Voice lane fixes; nothing else is blocked by voice.

Start **5** agents:

- **Shawn · agent 1** → **E-006** E2E surfaces: web UI, API contract, voice, console smoke, all-i… (XL·16.5h; green ≈ Day 13 11:30, merge Day 13 13:00) — unblocked by K-003, K-004, K-006, K-007, K-008, K-009 · locks `tests/e2e/surfaces`, `tasks/E-006`, `docs/technical/quality/e2e-surfaces.md`
- **Shawn · agent 2** → **F-002** Forge executor: Temporal activity per stage, console mount, F-1… (M·8h; green ≈ Day 12 12:00, merge Day 12 13:00) — unblocked by F-001 · locks `cmd/qa-forge-worker`, `pkg/forge`, `apps/web/console/src/mount` +3
- **Shawn · agent 3** → **E-002** Security hardening: redaction proofs, secret scans, upload limi… (L·11.5h; green ≈ Day 12 15:30, merge Day 12 17:00) — unblocked by E-005 · locks `tests/security`, `docs/technical/security`, `tasks/E-002` +1
- **Shawn · agent 4** → **E-004** Performance and limits: API load test, worker concurrency, inde… (L·11.5h; green ≈ Day 12 15:30, merge Day 12 17:00) — unblocked by E-005 · **critical path** · locks `tests/perf`, `tests/load-worker`, `db/migrations/011_perf.sql` +2
- **Shawn · agent 5** → **I-007** Installer CI on clean VM, system-works gate script, forge-qa do… (M·8h; green ≈ Day 12 12:00, merge Day 12 13:00) — unblocked by E-005 · locks `scripts/system-works.sh`, `cmd/qa-cli/doctor`, `ci/install-e2e` +3

Still running (2): P-013, E-003

_Free windows after this step: 11._

### Step 27 — Day 11 17:00 · merge window

Merge **1** PR: **P-013** (Dev 1 a4, green ≈ 15:30)

> **GATE G2 — Platform core** is complete in this window. Run: `go test ./pkg/lib/db/... -run Isolation` (RLS via qa_set_tenant; Q7 cross-project → 404); bus round-trip test (publish → subscribe → dedupe) on `qa-bus`; `go test ./pkg/lib/sandbox/... ./pkg/lib/policy/...` (fail-closed policy, egress rules); `scripts/seed-dev.sh` seeds t1/t2 and fixtures boot with `make -C fixtures/qa/<name> selftest-*`. If red: Stop starting new tickets whose blockers include the red ticket; everything else keeps running.

Start **1** agent:

- **Dev 2 · agent 1** → **W-032** Golden-eval framework for stage prompts: fixtures, rubric, dete… (M·7.5h; green ≈ Day 12 12:30, merge Day 12 13:00) — unblocked by P-013 · locks `tools/qa-eval`, `evals`, `tasks/W-032` +1

Still running (6): E-003, E-006, F-002, E-002, E-004, I-007

_Free windows after this step: 11._

### Step 28 — Day 12 13:00 · merge window

Merge **4** PRs: **E-003** (Dev 2 a4, green ≈ 11:30), **F-002** (Shawn a2, green ≈ 12:00), **I-007** (Shawn a5, green ≈ 12:00), **W-032** (Dev 2 a1, green ≈ 12:30)

> **GATE G5 — Phase C + skills** is complete in this window. Run: E-005 green: `go test ./tests/e2e/phasec/...` (PASS/FAIL/RISK, Q6 FAIL never in manual queue, Q8 logger ticket loads no browser/SIP, Q10–Q12, re-entry); each built-in skill passes `forge-qa skills selftest <key>`. If red: Release work (G8) waits; fix-forward on the owning ticket's branch.

Start **1** agent:

- **Shawn · agent 2** → **F-003** Parity suite: identical outputs across standalone worker and Fo… (S·4.5h; green ≈ Day 13 08:30, merge Day 13 08:30) — unblocked by F-002 · locks `tests/parity`, `tasks/F-003`, `docs/technical/forge/parity-suite.md`

Still running (3): E-006, E-002, E-004

_Free windows after this step: 14._

### Step 29 — Day 12 17:00 · merge window

Merge **2** PRs: **E-004** ◆ (Shawn a4, green ≈ 15:30), **E-002** (Shawn a3, green ≈ 15:30)

No new agents: nothing else is unblocked yet.

Still running (2): E-006, F-003

_Free windows after this step: 16._

### Step 30 — Day 13 08:30 · merge window

Merge **1** PR: **F-003** (Shawn a2, green ≈ 08:30)

> **GATE G8 — Release** is complete in this window. Run: E-002 security suite, E-004 perf/load targets, E-003 docs build; I-007 release pipeline dry run; installers (I-*) and Forge mount (F-*) green; tag `forge-qa/v1.0.0`. If red: Do not tag. Reopen the failing ticket.

No new agents: nothing else is unblocked yet.

Still running (1): E-006

_Free windows after this step: 17._

### Step 31 — Day 13 13:00 · merge window

Merge **1** PR: **E-006** (Shawn a1, green ≈ 11:30)

> **GATE G7 — Console + surfaces** is complete in this window. Run: E-006 green: `go test ./tests/e2e/surfaces/...` (web UI, API contract, voice, all-in-one); `pnpm turbo run lint typecheck test` + console Playwright smoke against services/mock-api and qa-api; visual baselines match `ui/screens/*.png`; boundary lint clean. If red: Only the page ticket that is red is reopened.

No new agents: nothing else is unblocked yet.

_Free windows after this step: 18._

**Done: all 145 tickets merged at Day 13 13:00.** Tag `forge-qa/v1.0.0` after G8.

## Per-person view

### Shawn — 58 tickets (574.5 agent-hours)

- **agent 1:** P-001 (D1 08:00) → P-003 (D1 17:00) → P-018 (D2 17:00) → P-008 (D3 17:00) → P-015 (D5 13:00) → W-020* (D6 17:00) → K-010 (D8 13:00) → E-005 (D9 13:00) → E-006 (D11 13:00)
- **agent 2:** P-004 (D1 17:00) → P-007 (D2 17:00) → P-014 (D3 17:00) → K-001 (D4 17:00) → W-016* (D5 17:00) → I-001 (D6 13:00) → E-001 (D7 17:00) → A-001* (D9 13:00) → F-002 (D11 13:00) → F-003 (D12 13:00)
- **agent 3:** P-006 (D1 17:00) → K-013 (D2 13:00) → V-006* (D4 13:00) → W-031* (D5 08:30) → P-009 (D5 13:00) → P-011 (D6 13:00) → K-002 (D7 13:00) → U-014* (D8 17:00) → K-007 (D10 13:00) → E-002 (D11 13:00)
- **agent 4:** P-002 (D1 17:00) → P-010 (D2 17:00) → P-017 (D3 17:00) → W-030* (D4 17:00) → P-012 (D5 13:00) → A-011* (D6 13:00) → I-002 (D7 17:00) → I-003 (D8 17:00) → C-012* (D9 17:00) → K-008 (D10 13:00) → E-004 (D11 13:00)
- **agent 5:** P-019 (D1 17:00) → P-005 (D2 17:00) → P-016 (D3 17:00) → W-026* (D4 13:00) → A-012* (D5 13:00) → W-008* (D6 13:00) → A-020* (D7 08:30) → K-011 (D7 17:00) → U-005* (D8 13:00) → K-003 (D10 13:00) → I-007 (D11 13:00)
- **agent 6:** V-004* (D3 17:00) → C-005* (D4 13:00) → W-005* (D5 13:00) → W-017* (D6 13:00) → K-012 (D7 17:00) → U-009* (D8 13:00) → K-004 (D10 13:00)

### Dev 1 — 46 tickets (421.5 agent-hours)

- **agent 1:** U-020 (D1 17:00) → U-018 (D2 17:00) → U-016 (D3 13:00) → U-019 (D4 13:00) → A-004 (D5 13:00) → C-002 (D6 17:00) → A-005 (D7 17:00) → A-018 (D8 13:00) → U-007 (D9 08:30)
- **agent 2:** U-015 (D2 17:00) → V-002* (D4 13:00) → U-001 (D5 13:00) → A-010 (D7 13:00) → A-022 (D8 13:00) → U-010 (D9 08:30)
- **agent 3:** C-001 (D3 17:00) → V-003* (D4 13:00) → A-023 (D5 13:00) → C-007 (D6 17:00) → A-015 (D7 17:00) → A-003 (D8 13:00) → U-002 (D9 08:30) → C-010 (D10 13:00)
- **agent 4:** C-008 (D3 17:00) → C-003 (D4 13:00) → A-002 (D5 13:00) → A-021 (D7 13:00) → U-013 (D8 17:00) → P-013* (D10 13:00)
- **agent 5:** W-028* (D3 17:00) → C-004 (D4 13:00) → A-024 (D5 13:00) → A-013 (D6 13:00) → A-017 (D7 08:30) → A-016 (D7 17:00) → A-019 (D8 13:00) → U-011 (D9 08:30) → I-004* (D10 13:00)
- **agent 6:** V-001* (D3 17:00) → C-011 (D4 13:00) → A-007 (D5 13:00) → A-008 (D6 13:00) → A-009 (D7 13:00) → A-006 (D8 08:30) → U-003 (D8 13:00) → I-006* (D10 13:00)

### Dev 2 — 41 tickets (425.5 agent-hours)

- **agent 1:** W-001 (D3 17:00) → W-013 (D5 13:00) → W-014 (D6 13:00) → A-014* (D7 17:00) → V-008 (D8 13:00) → K-006* (D10 13:00) → W-032 (D11 17:00)
- **agent 2:** W-018 (D3 17:00) → W-009 (D5 13:00) → W-010 (D6 13:00) → W-002 (D7 17:00) → U-004* (D8 13:00) → K-009* (D10 13:00)
- **agent 3:** W-011 (D3 17:00) → W-025 (D4 17:00) → U-017* (D5 13:00) → W-021 (D7 13:00) → C-006* (D8 17:00) → C-009* (D9 13:00) → F-001* (D10 13:00)
- **agent 4:** W-024 (D3 17:00) → W-029 (D4 17:00) → W-006 (D5 13:00) → W-004 (D6 17:00) → W-023 (D7 17:00) → U-008* (D8 13:00) → E-003* (D10 13:00)
- **agent 5:** W-012 (D3 17:00) → V-005 (D4 13:00) → W-007 (D5 17:00) → W-019 (D6 13:00) → U-012* (D8 13:00) → I-005* (D10 13:00)
- **agent 6:** W-027 (D3 17:00) → V-007 (D4 13:00) → W-015 (D5 13:00) → W-003 (D6 17:00) → W-022 (D7 13:00) → U-006* (D8 17:00) → K-005* (D9 17:00) → V-009 (D10 13:00)

`*` = borrowed from another lane. Time = forecast start (a merge window).

## Trigger table (every ticket)

| Ticket | Summary | Agent | Size | Start (window) | Merge (window) | Start when merged | Unlocks | Gate |
|---|---|---|---|---|---|---|---|---|
| **P-001** ◆ | Monorepo skeleton: Makefile, qa-api healthz/readyz, compose, lint gat… | Shawn · agent 1 | M·7.5h | Day 1 08:00 | Day 1 17:00 | — | P-002, P-003, P-004, P-006, P-019, U-020 | G0 |
| **P-002** | CI pipeline: make ci on Bitbucket Pipelines with GitHub Actions mirror | Shawn · agent 4 | M·7.5h | Day 1 17:00 | Day 2 13:00 | P-001 | K-013 | G1 |
| **P-003** ◆ | pkg/common shared types, enums, IDs and spec/schemas JSON Schemas | Shawn · agent 1 | L·11.5h | Day 1 17:00 | Day 2 17:00 | P-001 | P-007, P-010, P-018 | G1 |
| **P-004** | pkg/util: zerolog helper, redaction, ULIDs, clock, retry, fs helpers | Shawn · agent 2 | L·11.5h | Day 1 17:00 | Day 2 17:00 | P-001 | P-005, P-008, P-010, P-016, P-017 | G1 |
| **P-006** | Schema install script applying sql/001–004, qa_set_tenant, idempotency | Shawn · agent 3 | M·7.5h | Day 1 17:00 | Day 2 13:00 | P-001 | P-007 | G2 |
| **P-019** | Living docs toolchain: technical and user MkDocs sites, Mermaid, docs… | Shawn · agent 5 | L·11.5h | Day 1 17:00 | Day 2 17:00 | P-001 | — | G2 |
| **U-020** | Front-end workspace: pnpm catalogs, Turborepo, tooling presets, bound… | Dev 1 · agent 1 | L·11.5h | Day 1 17:00 | Day 2 17:00 | P-001 | U-015, U-016, U-018 | G7 |
| **K-013** | Skill images: Dockerfiles per family, pinned digests, CI build and sc… | Shawn · agent 3 | XL·16.5h | Day 2 13:00 | Day 4 13:00 | P-002 | I-002, K-002, K-003, K-004, K-005, K-006, K-007, K-008, K-009, K-011, V-005 | G5 |
| **P-005** | OpenTelemetry helper, collector compose, span budget, metric catalog | Shawn · agent 5 | M·7.5h | Day 2 17:00 | Day 3 13:00 | P-004 | C-001 | G2 |
| **P-007** ◆ | GORM models for all qa_* tables, tenant session hook, isolation tests | Shawn · agent 2 | L·11.5h | Day 2 17:00 | Day 3 17:00 | P-003, P-006 | C-001, C-011, P-008, P-013, P-014, W-001, W-024, W-026, W-027, W-028 | G2 |
| **P-010** | Dapr qa-bus pub/sub, CloudEvents publisher/subscriber, type catalog, … | Shawn · agent 4 | L·11.5h | Day 2 17:00 | Day 3 17:00 | P-003, P-004 | A-002, A-007, A-023, C-008, P-013, P-015, W-001 | G2 |
| **P-018** | Ports: every engine/adapter interface + in-memory fakes + conformance… | Shawn · agent 1 | L·11.5h | Day 2 17:00 | Day 3 17:00 | P-003 | A-001, A-002, A-004, A-005, A-006, A-007, A-011, A-012, A-013, A-015, A-016, A-018, A-019, A-020, A-022, A-023, C-001, C-008, C-011, P-012, P-013, P-016, P-017, V-001, V-002, V-003, V-004, V-005, V-006, V-007, W-001, W-011, W-012, W-018, W-024, W-026, W-027, W-028 | G1 |
| **U-015** | packages/ui: tokens, vendored shadcn on Base UI, Tailwind v4 preset, … | Dev 1 · agent 2 | XL·16.5h | Day 2 17:00 | Day 4 13:00 | U-020 | E-006, U-001 | G7 |
| **U-018** | packages/platform: HTTP client, auth core + adapters, SSE, telemetry,… | Dev 1 · agent 1 | M·7.5h | Day 2 17:00 | Day 3 13:00 | U-020 | U-001, U-016, U-017 | G7 |
| **U-016** | packages/contracts: Zod schemas generated from spec/openapi, drift ch… | Dev 1 · agent 1 | M·7.5h | Day 3 13:00 | Day 4 13:00 | U-020, U-018 | U-001, U-017, U-019 | G7 |
| **C-001** | Connector framework: tracker/SCM interfaces, registry, probe, recorde… | Dev 1 · agent 3 | M·7.5h | Day 3 17:00 | Day 4 13:00 | P-005, P-007, P-018 | A-021, C-002, C-003, C-004, C-005, C-006, C-007 | G3 |
| **C-008** | Notifications: Slack, Teams, email, generic webhook with templates an… | Dev 1 · agent 4 | S·5h | Day 3 17:00 | Day 4 13:00 | P-010, P-018 | C-007 | G3 |
| **P-008** ◆ | Chi middleware: UnpackToken auth, membership, roles, errors, paginati… | Shawn · agent 1 | XL·16.5h | Day 3 17:00 | Day 5 13:00 | P-004, P-007 | A-001, A-002, A-003, A-004, A-005, A-006, A-007, A-011, A-012, A-013, A-014, A-015, A-016, A-017, A-018, A-019, A-020, A-022, A-023, A-024, P-009, P-011, P-012, P-015 | G2 |
| **P-014** | seed-dev fixtures and fixtures/qa systems under test (6 tiny projects) | Shawn · agent 2 | L·11.5h | Day 3 17:00 | Day 4 17:00 | P-007 | A-004, A-021, A-023, E-001, K-002, V-008 | G2 |
| **P-016** | Policy engine: embedded OPA, qa.rego write-scope and tool rules, fail… | Shawn · agent 5 | M·7.5h | Day 3 17:00 | Day 4 13:00 | P-004, P-018 | C-010, E-001, F-001 | G2 |
| **P-017** | Sandbox adapter: interface, docker impl, host dev mode, egress and wr… | Shawn · agent 4 | L·11.5h | Day 3 17:00 | Day 4 17:00 | P-004, P-018 | E-001, F-001, I-004, K-001, V-008, W-025, W-029, W-030, W-031 | G2 |
| **V-001** | Voice scenario schema and writer: multi-language turns, expectations,… | Dev 1 · agent 6 (borrowed) | M·8h | Day 3 17:00 | Day 4 13:00 | P-018 | V-008 | G6 |
| **V-004** | twoway template compiler and linter with the extensible artifact regi… | Shawn · agent 6 (borrowed) | M·7.5h | Day 3 17:00 | Day 4 13:00 | P-018 | V-008, V-009 | G6 |
| **W-001** | Worker skeleton: bus subscriber, pipeline runner, awaiting/resume, st… | Dev 2 · agent 1 | XL·16.5h | Day 3 17:00 | Day 5 13:00 | P-007, P-010, P-018 | F-002, I-002, W-003, W-004, W-005, W-006, W-007, W-008, W-009, W-013, W-015, W-016, W-017, W-019, W-020, W-021, W-022, W-023 | G4 |
| **W-011** | S05a applicability engine: nothing mandatory, voice strictly opt-in, … | Dev 2 · agent 3 | L·11.5h | Day 3 17:00 | Day 4 17:00 | P-018 | W-010 | G4 |
| **W-012** | Strategy selection engine: signals, maturity, history, vetoes, gaps →… | Dev 2 · agent 5 | M·7.5h | Day 3 17:00 | Day 4 13:00 | P-018 | E-001 | G4 |
| **W-018** | Integrity: forge-qa integrity checks, post-hoc diff, mutation smoke, … | Dev 2 · agent 2 | XL·16.5h | Day 3 17:00 | Day 5 13:00 | P-018 | I-001, W-017 | G5 |
| **W-024** | Memory engine: entries, injection budget, learning, render, import, r… | Dev 2 · agent 4 | L·11.5h | Day 3 17:00 | Day 4 17:00 | P-007, P-018 | E-001 | G4 |
| **W-027** | Library engine: registration, fingerprints, approval, stats, retire, … | Dev 2 · agent 6 | M·7.5h | Day 3 17:00 | Day 4 13:00 | P-007, P-018 | E-001 | G4 |
| **W-028** | Synthetic datasets engine: schema-driven generation, seeds, versions | Dev 1 · agent 5 (borrowed) | S·4.5h | Day 3 17:00 | Day 4 13:00 | P-007, P-018 | K-011, K-012 | G5 |
| **C-003** | Bitbucket Cloud and DC SCM connector: PRs, comments, build status, we… | Dev 1 · agent 4 | M·8h | Day 4 13:00 | Day 5 13:00 | C-001 | E-005, I-006 | G3 |
| **C-004** | GitHub SCM connector: App/PAT auth, check runs, comments, webhooks, A… | Dev 1 · agent 5 | M·8h | Day 4 13:00 | Day 5 13:00 | C-001 | E-005, I-006 | G3 |
| **C-005** | GitLab SCM connector: MR notes, commit statuses, webhooks, browse, CI… | Shawn · agent 6 (borrowed) | S·5h | Day 4 13:00 | Day 5 13:00 | C-001 | E-005, I-006 | G3 |
| **C-011** | Reports engine: ledger aggregations, monthly report, weekly changelog… | Dev 1 · agent 6 | M·7.5h | Day 4 13:00 | Day 5 13:00 | P-007, P-018 | E-005 | G3 |
| **U-019** | packages/testing + services/mock-api: MSW handlers, fixtures, local A… | Dev 1 · agent 1 | M·7.5h | Day 4 13:00 | Day 5 13:00 | U-016 | U-001, U-017 | G7 |
| **V-002** | TTS adapters: Google, Deepgram, Azure and mock with caching and voice… | Dev 1 · agent 2 (borrowed) | M·7.5h | Day 4 13:00 | Day 5 13:00 | P-018 | V-008 | G6 |
| **V-003** | WAV authoring for twoway: stereo 8 kHz, channel mapping, μ-law, DTMF,… | Dev 1 · agent 3 (borrowed) | M·7.5h | Day 4 13:00 | Day 5 13:00 | P-018 | V-008 | G6 |
| **V-005** | twoway driver: route catalog, invocation, ports, bucket artifacts, in… | Dev 2 · agent 5 | L·11.5h | Day 4 13:00 | Day 5 17:00 | P-018, K-013 | V-008 | G6 |
| **V-006** | Agent-side voice assertions: WER, chrF/judge, timing, trends; merged … | Shawn · agent 3 (borrowed) | S·4.5h | Day 4 13:00 | Day 5 08:30 | P-018 | V-008 | G6 |
| **V-007** | Voice replay: two-column transcript HTML, timeline, audio, twoway-nat… | Dev 2 · agent 6 | M·8h | Day 4 13:00 | Day 5 13:00 | P-018 | V-008 | G6 |
| **W-026** | Learning engine: proposals from gaps, verifiers, patterns, failures, … | Shawn · agent 5 (borrowed) | M·7.5h | Day 4 13:00 | Day 5 13:00 | P-018, P-007 | E-005 | G5 |
| **K-001** | Skill registry and runtime: manifests, loader, project pins, selftest… | Shawn · agent 2 | L·11.5h | Day 4 17:00 | Day 5 17:00 | P-017 | E-001, K-002, K-003, K-004, K-005, K-006, K-007, K-008, K-009, K-010, K-011, K-012, V-008 | G4 |
| **W-025** | Scout engine: repository scan to ScoutReport and proposals; nightly p… | Dev 2 · agent 3 | M·7.5h | Day 4 17:00 | Day 5 13:00 | P-017 | E-001 | G4 |
| **W-029** | Recording service: Playwright video, desktop ffmpeg capture, WebVTT c… | Dev 2 · agent 4 | M·7.5h | Day 4 17:00 | Day 5 13:00 | P-017 | K-003, K-012 | G5 |
| **W-030** | Observability verifiers: logs, metrics, statistics, traces as evidence | Shawn · agent 4 (borrowed) | M·7.5h | Day 4 17:00 | Day 5 13:00 | P-017 | E-005, K-010 | G5 |
| **W-031** | Custom verifier tools: manifest, sandboxed run, evidence, registration | Shawn · agent 3 (borrowed) | S·4.5h | Day 5 08:30 | Day 5 13:00 | P-017 | E-005, K-012 | G5 |
| **A-002** | Runs API: start (lock, pass, idempotency), list, detail, SSE, cancel,… | Dev 1 · agent 4 | XL·16.5h | Day 5 13:00 | Day 7 13:00 | P-008, P-010, P-018 | E-001, W-022 | G3 |
| **A-004** ◆ | Tickets API: one parser (Jira/paste/JSON/file), workbench GET/PUT, ga… | Dev 1 · agent 1 | L·11.5h | Day 5 13:00 | Day 6 17:00 | P-008, P-018, P-014 | C-002, E-001, U-004, W-003, W-004 | G3 |
| **A-007** | Manual queue API: enqueue rule (FAIL never), list, accept/reject, SLA | Dev 1 · agent 6 | M·7.5h | Day 5 13:00 | Day 6 13:00 | P-008, P-010, P-018 | A-008, E-005 | G3 |
| **A-012** | Test steps API: revisions, comments, English rework, accept/reject, J… | Shawn · agent 5 (borrowed) | M·7.5h | Day 5 13:00 | Day 6 13:00 | P-008, P-018 | E-001, U-004, U-014 | G3 |
| **A-023** | Intake webhooks (signed, audited) and the /forge-qa command endpoint | Dev 1 · agent 3 | L·11.5h | Day 5 13:00 | Day 6 17:00 | P-008, P-010, P-018, P-014 | C-007, E-005 | G3 |
| **A-024** | Merged /openapi.json, readiness aggregation, docs page, route coverag… | Dev 1 · agent 5 | M·7.5h | Day 5 13:00 | Day 6 13:00 | P-008 | I-001 | G3 |
| **P-009** | API keys for CLI/CI: create-once keys, hashing, roles, expiry, revoca… | Shawn · agent 3 | S·5h | Day 5 13:00 | Day 6 13:00 | P-008 | I-001, U-013 | G2 |
| **P-012** | Object store adapter (S3/GCS/fs), evidence keys, artifact index, sign… | Shawn · agent 4 | M·7.5h | Day 5 13:00 | Day 6 13:00 | P-008, P-018 | A-009, A-020, E-001, F-001, W-002 | G2 |
| **P-015** | Config engine: schemas, DB revisions, precedence merge, rollback, rep… | Shawn · agent 1 | L·11.5h | Day 5 13:00 | Day 6 17:00 | P-008, P-010 | A-014, A-016, A-017, C-012, U-013 | G2 |
| **U-001** | Console app shell: TanStack Router SPA, providers, auth, switcher, nav | Dev 1 · agent 2 | XL·17h | Day 5 13:00 | Day 7 13:00 | U-015, U-016, U-018, U-019 | F-002, I-002, U-002, U-003, U-004, U-005, U-006, U-007, U-008, U-009, U-010, U-011, U-012, U-013, U-014 | G7 |
| **U-017** | Console api layer: TanStack Query queries, mutations, keys per resour… | Dev 2 · agent 3 (borrowed) | XL·16.5h | Day 5 13:00 | Day 7 13:00 | U-016, U-018, U-019 | U-002, U-003, U-004, U-005, U-006, U-007, U-008, U-009, U-010, U-011, U-012, U-013, U-014 | G7 |
| **W-005** | S02 AC sufficiency judge: rubric scoring, rewrites, proposed ACs, aut… | Shawn · agent 6 (borrowed) | M·7.5h | Day 5 13:00 | Day 6 13:00 | W-001 | E-001, W-032 | G4 |
| **W-006** | S03 impact analysis and area tagging (symbols, diff, OpenAPI, schema) | Dev 2 · agent 4 | L·11.5h | Day 5 13:00 | Day 6 17:00 | W-001 | E-001 | G4 |
| **W-009** | S05 inventory indexer: frameworks, test parsing, incremental cache, f… | Dev 2 · agent 2 | M·7.5h | Day 5 13:00 | Day 6 13:00 | W-001 | W-010 | G4 |
| **W-013** | S06 plan generator: cases, RTM, environments, data needs, gates, Jira… | Dev 2 · agent 1 | M·7.5h | Day 5 13:00 | Day 6 13:00 | W-001 | W-014 | G4 |
| **W-015** | Clarification engine: questions, delivery, parking, answers, assume m… | Dev 2 · agent 6 | L·11.5h | Day 5 13:00 | Day 6 17:00 | W-001 | E-001 | G4 |
| **W-007** | S03b code brief: read-only whole-repo research worker with budget | Dev 2 · agent 5 | M·7.5h | Day 5 17:00 | Day 6 13:00 | W-001 | E-001 | G4 |
| **W-016** | S07 authoring ticket: Forge-format render, split by kind, inline or s… | Shawn · agent 2 (borrowed) | M·7.5h | Day 5 17:00 | Day 6 13:00 | W-001 | E-001 | G4 |
| **A-008** | Manual-only sessions and per-AC marks | Dev 1 · agent 6 | M·7.5h | Day 6 13:00 | Day 7 13:00 | A-007 | A-009, A-010, E-006 | G3 |
| **A-011** | Plan API and approvals inbox: approve/rework plan, generic approval k… | Shawn · agent 4 (borrowed) | L·11.5h | Day 6 13:00 | Day 7 17:00 | P-008, P-018 | U-006, U-014, W-023 | G3 |
| **A-013** | Clarifications API: list, answer, resume run, memory qa_answers | Dev 1 · agent 5 | S·4.5h | Day 6 13:00 | Day 7 08:30 | P-008, P-018 | E-001, U-004, U-014 | G3 |
| **I-001** | CLI forge-qa: run/phase/steps/memory/skills/library/integrity/doctor/… | Shawn · agent 2 | L·12h | Day 6 13:00 | Day 7 17:00 | A-024, P-009, W-018 | E-003, I-002, I-006 | G8 |
| **P-011** | Secret vault: AES-GCM store, secret_ref resolver, write-only API | Shawn · agent 3 | M·7.5h | Day 6 13:00 | Day 7 13:00 | P-008 | A-021 | G2 |
| **W-008** | S04 complexity scores and blast radius: deterministic factors, Jira f… | Shawn · agent 5 (borrowed) | S·4.5h | Day 6 13:00 | Day 7 08:30 | W-001 | E-001 | G4 |
| **W-010** | S05 reuse engine (library-first) and regression selection (TIA) | Dev 2 · agent 2 | L·11.5h | Day 6 13:00 | Day 7 17:00 | W-009, W-011 | E-001 | G4 |
| **W-014** | S06 English test steps: revisions, diff, rework mode, comments, accept | Dev 2 · agent 1 | L·11.5h | Day 6 13:00 | Day 7 17:00 | W-013 | E-001, V-008 | G4 |
| **W-017** | S08 authoring worker: harness adapter, skill injection, RESULT.json, … | Shawn · agent 6 (borrowed) | L·11.5h | Day 6 13:00 | Day 7 17:00 | W-001, W-018 | E-005, F-001, V-008 | G5 |
| **W-019** | S09 execute and capture: skill runners, evidence rules, probes, retri… | Dev 2 · agent 5 | XL·16.5h | Day 6 13:00 | Day 8 13:00 | W-001 | E-005, V-008 | G5 |
| **C-002** ◆ | Jira Cloud and DC connector: issues, comments, labels, fields, transi… | Dev 1 · agent 1 | L·12h | Day 6 17:00 | Day 7 17:00 | C-001, A-004 | C-009, C-012, E-001 | G3 |
| **C-007** | qa-poller: Jira/PR writes, comment commands, polling loops, schedules… | Dev 1 · agent 3 | L·12h | Day 6 17:00 | Day 7 17:00 | C-001, C-008, A-023 | E-005, I-002 | G3 |
| **W-003** | S00 intake: ticket sources, config, pass numbering, lock, marker, noo… | Dev 2 · agent 6 | M·7.5h | Day 6 17:00 | Day 7 13:00 | W-001, A-004 | E-001 | G4 |
| **W-004** | S01 completeness gate: structural rules, semantic rubric, kick-back r… | Dev 2 · agent 4 | L·11.5h | Day 6 17:00 | Day 7 17:00 | W-001, A-004 | E-001 | G4 |
| **W-020** | S10 analyze: classification, per-AC verdict, gates, pass diff, analys… | Shawn · agent 1 (borrowed) | XL·16.5h | Day 6 17:00 | Day 8 13:00 | W-001 | E-005 | G5 |
| **A-017** | Inventory, Areas, Regression plans and Schedules API | Dev 1 · agent 5 | M·7.5h | Day 7 08:30 | Day 7 17:00 | P-008, P-015 | E-005, U-007, U-009 | G3 |
| **A-020** | Reports, outputs and bundle API: ledger, monthly, changelog, CSV, ren… | Shawn · agent 5 (borrowed) | M·7.5h | Day 7 08:30 | Day 7 17:00 | P-008, P-012, P-018 | E-005, U-005, U-012 | G3 |
| **A-009** | Manual evidence files: upload, list, stream, delete with limits | Dev 1 · agent 6 | S·4.5h | Day 7 13:00 | Day 8 08:30 | A-008, P-012 | E-005, U-003 | G3 |
| **A-010** | Manual submit: overall pass/fail/accept_risk/request_test_fix with AC… | Dev 1 · agent 2 | M·7.5h | Day 7 13:00 | Day 8 13:00 | A-008 | E-005, U-003 | G3 |
| **A-021** | Connectors, environments, models, setup wizard and notifications API | Dev 1 · agent 4 | L·11.5h | Day 7 13:00 | Day 8 17:00 | P-011, C-001, P-014 | E-006, U-013 | G3 |
| **K-002** | Unit framework skills: gotest-unit, vitest-unit, pytest-unit, junit-u… | Shawn · agent 3 | L·12h | Day 7 13:00 | Day 8 17:00 | K-001, K-013, P-014 | E-005 | G5 |
| **W-021** | S11 dispose: render engine, Jira/PR write plan, queue XOR kick-back, … | Dev 2 · agent 3 | L·11.5h | Day 7 13:00 | Day 8 17:00 | W-001 | E-005 | G5 |
| **W-022** | Re-entry modes: retest, test_fix, replan, steps_rework, regression, r… | Dev 2 · agent 6 | L·11.5h | Day 7 13:00 | Day 8 17:00 | W-001, A-002 | E-005 | G5 |
| **A-005** | Skills API: catalog, project pins, import, selftest, manifest, delete… | Dev 1 · agent 1 | M·7.5h | Day 7 17:00 | Day 8 13:00 | P-008, P-018 | E-006, U-008 | G3 |
| **A-014** | Applicability override API and strategy selections read API | Dev 2 · agent 1 (borrowed) | S·4.5h | Day 7 17:00 | Day 8 13:00 | P-008, P-015 | U-005, U-006 | G3 |
| **A-015** | Memory and Scout API: entries, confirm/reject, render, import, scout … | Dev 1 · agent 3 | M·7.5h | Day 7 17:00 | Day 8 13:00 | P-008, P-018 | E-006, U-009 | G3 |
| **A-016** | Strategies API: CRUD, versions, proposals list/decide, human propose | Dev 1 · agent 5 | M·7.5h | Day 7 17:00 | Day 8 13:00 | P-008, P-015, P-018 | E-006, U-008 | G3 |
| **E-001** ◆ | E2E harness + Phase A/B: gate, judge, plan, steps rework, clarificati… | Shawn · agent 2 | XL·16.5h | Day 7 17:00 | Day 9 13:00 | P-012, P-016, P-017, W-003, W-004, W-005, W-006, W-007, W-008, W-010, W-012, W-014, W-015, W-016, W-024, W-025, W-027, A-002, A-004, A-012, A-013, C-002, P-014, K-001 | E-005, E-006 | G4 |
| **I-002** | All-in-one: serve --all with embedded console, images, compose, relea… | Shawn · agent 4 | L·12h | Day 7 17:00 | Day 8 17:00 | I-001, C-007, K-013, U-001, W-001 | E-006, I-003, I-004, I-005 | G8 |
| **K-011** | Injector skills: redis, kafka, http-webhook inject and db-seed-and-qu… | Shawn · agent 5 | M·8h | Day 7 17:00 | Day 8 13:00 | K-001, K-013, W-028 | E-005 | G5 |
| **K-012** | Utility skills: cli-golden, synthetic-data, recording, manual, custom… | Shawn · agent 6 | M·8h | Day 7 17:00 | Day 8 13:00 | K-001, W-028, W-029, W-031 | E-005 | G5 |
| **W-002** | RunBundle writer, ledger recorder, events.jsonl, artifacts index, exp… | Dev 2 · agent 2 | M·7.5h | Day 7 17:00 | Day 8 13:00 | P-012 | E-005 | G5 |
| **W-023** | Approvals engine handlers: plan, steps, risk, costly skill, proposal,… | Dev 2 · agent 4 | M·7.5h | Day 7 17:00 | Day 8 13:00 | A-011, W-001 | E-005 | G5 |
| **A-006** | Library API: list, search by AC text, approve/retire, versions, prove… | Dev 1 · agent 6 | S·4.5h | Day 8 08:30 | Day 8 13:00 | P-008, P-018 | E-006, U-007 | G3 |
| **A-003** | Work queue API and dashboard counters | Dev 1 · agent 3 | S·4.5h | Day 8 13:00 | Day 9 08:30 | P-008 | U-002 | G3 |
| **A-018** | Voice API: scenarios, compile/run/replay/promote, routes, artifacts, … | Dev 1 · agent 1 | S·4.5h | Day 8 13:00 | Day 9 08:30 | P-008, P-018 | E-006, U-010 | G3 |
| **A-019** | Repository API: tree, file, blame, PRs, search, propose test-path pat… | Dev 1 · agent 5 | S·4.5h | Day 8 13:00 | Day 9 08:30 | P-008, P-018 | E-006, U-011 | G3 |
| **A-022** | Datasets and custom verifiers API | Dev 1 · agent 2 | S·4.5h | Day 8 13:00 | Day 9 08:30 | P-008, P-018 | E-006, U-007 | G3 |
| **K-010** | observability-logs-metrics skill: author observation assertions from … | Shawn · agent 1 | S·5h | Day 8 13:00 | Day 9 13:00 | K-001, W-030 | E-005 | G5 |
| **U-003** | Manual QA inbox and Manual review page: marks, evidence upload, submi… | Dev 1 · agent 6 | XL·17h | Day 8 13:00 | Day 10 13:00 | U-017, U-001, A-010, A-009 | E-006 | G7 |
| **U-004** | Ticket workbench: paste/load, gate, code brief, steps editor, AI rewo… | Dev 2 · agent 2 (borrowed) | XL·17h | Day 8 13:00 | Day 10 13:00 | U-017, U-001, A-004, A-012, A-013 | E-006 | G7 |
| **U-005** | Run detail and output previews: stages, AC matrix, evidence, integrit… | Shawn · agent 5 (borrowed) | XL·17h | Day 8 13:00 | Day 10 13:00 | U-017, U-001, A-020, A-014 | E-006 | G7 |
| **U-008** | Strategies (editor, versions, proposals review) and Skills screens | Dev 2 · agent 4 (borrowed) | XL·17h | Day 8 13:00 | Day 10 13:00 | U-017, U-001, A-016, A-005 | E-006 | G7 |
| **U-009** | Memory, Scout review, Areas & regression and Schedules screens | Shawn · agent 6 (borrowed) | XL·17h | Day 8 13:00 | Day 10 13:00 | U-017, U-001, A-015, A-017 | E-006 | G7 |
| **U-012** | Reports (ledger, trends, monthly, changelog, export) and Audit screens | Dev 2 · agent 5 (borrowed) | XL·17h | Day 8 13:00 | Day 10 13:00 | U-017, U-001, A-020 | E-006 | G7 |
| **V-008** | twoway-voice-e2e skill and S06/S08/S09/S10 stage integration | Dev 2 · agent 1 | XL·16.5h | Day 8 13:00 | Day 10 13:00 | P-014, P-017, V-001, V-002, V-003, V-004, V-005, V-006, V-007, W-014, W-017, W-019, K-001 | E-006, F-003 | G6 |
| **C-006** | Git operations library and local_fs SCM: clone, branch, commit traile… | Dev 2 · agent 3 (borrowed) | M·7.5h | Day 8 17:00 | Day 9 13:00 | C-001 | C-010, V-009 | G3 |
| **I-003** | install.sh, upgrade/backup/uninstall, systemd unit, cloud-init (Go re… | Shawn · agent 4 | L·12h | Day 8 17:00 | Day 9 17:00 | I-002 | E-003, I-007 | G8 |
| **U-006** | Plan review: cases, RTM, applicability overrides, selections, approve… | Dev 2 · agent 6 (borrowed) | L·12h | Day 8 17:00 | Day 9 17:00 | U-017, U-001, A-011, A-014 | E-006 | G7 |
| **U-013** | Setup wizard and Configuration: integrations, vault, environments, mo… | Dev 1 · agent 4 | XL·17h | Day 8 17:00 | Day 10 13:00 | U-017, U-001, A-021, P-015, P-009 | E-003, E-006 | G7 |
| **U-014** | Approvals inbox, Clarifications, Steps browser and Tenants admin scre… | Shawn · agent 3 (borrowed) | XL·17h | Day 8 17:00 | Day 10 13:00 | U-017, U-001, A-011, A-013, A-012 | E-006 | G7 |
| **U-002** | Dashboard and Work queue screens with live stage chips | Dev 1 · agent 3 | L·12h | Day 9 08:30 | Day 10 13:00 | U-017, U-001, A-003 | E-006 | G7 |
| **U-007** | Inventory, Library and Datasets screens | Dev 1 · agent 1 | XL·17h | Day 9 08:30 | Day 10 17:00 | U-017, U-001, A-017, A-006, A-022 | E-006 | G7 |
| **U-010** | Voice Scenario Studio: timeline, compile lint, run, replay, routes, a… | Dev 1 · agent 2 | XL·17h | Day 9 08:30 | Day 10 17:00 | U-017, U-001, A-018 | E-006 | G7 |
| **U-011** | Repository browser: tree, file viewer, blame, PRs, search, propose pa… | Dev 1 · agent 5 | L·12h | Day 9 08:30 | Day 10 13:00 | U-017, U-001, A-019 | E-006 | G7 |
| **A-001** | Projects, members, tenants, archive and audit API with tenancy enforc… | Shawn · agent 2 (borrowed) | L·11.5h | Day 9 13:00 | Day 10 17:00 | P-008, P-018 | E-006 | G3 |
| **C-009** | Jira Rovo MCP tracker connector for Forge deployments with REST fallb… | Dev 2 · agent 3 (borrowed) | S·5h | Day 9 13:00 | Day 10 13:00 | C-002 | F-001 | G3 |
| **E-005** ◆ | E2E Phase C: PASS/FAIL/RISK, Q6/Q8/Q10–Q12, re-entry, manual QA, webh… | Shawn · agent 1 | XL·16.5h | Day 9 13:00 | Day 11 13:00 | E-001, W-017, W-019, W-020, W-021, W-022, W-023, W-026, W-030, W-031, K-002, K-010, K-011, K-012, C-003, C-004, C-005, C-007, A-007, A-009, A-010, A-017, A-023, W-002, C-011, A-020 | E-002, E-004, F-003, I-007 | G5 |
| **C-012** | Jira setup: custom fields, transitions bootstrap and template conform… | Shawn · agent 4 (borrowed) | M·8h | Day 9 17:00 | Day 10 13:00 | C-002, P-015 | E-006 | G3 |
| **K-005** | API contract skills: openapi-schemathesis, spectral-oasdiff, pact-con… | Dev 2 · agent 6 (borrowed) | M·8h | Day 9 17:00 | Day 10 13:00 | K-001, K-013 | E-006 | G5 |
| **C-010** | Repository service: tree, file, blame, PRs, code search, test-path pr… | Dev 1 · agent 3 | S·4.5h | Day 10 13:00 | Day 11 08:30 | C-006, P-016 | E-006 | G3 |
| **E-003** | Docs and runbooks: getting started, concepts, guides, reference, ADRs… | Dev 2 · agent 4 (borrowed) | XL·16.5h | Day 10 13:00 | Day 12 13:00 | I-003, U-013, I-001 | — | G8 |
| **F-001** | Forge adapters: sandbox-agent, evidence service, OPA, Bifrost, Rovo t… | Dev 2 · agent 3 (borrowed) | M·7.5h | Day 10 13:00 | Day 11 13:00 | P-017, C-009, P-012, W-017, P-016 | F-002 | G8 |
| **I-004** | Helm chart, k8s-job sandbox implementation, ExternalSecrets, HPA | Dev 1 · agent 5 (borrowed) | M·8h | Day 10 13:00 | Day 11 13:00 | I-002, P-017 | — | G8 |
| **I-005** | GCP Terraform: Cloud Run/GKE, Cloud SQL, GCS, Pub/Sub, Memorystore, s… | Dev 2 · agent 5 (borrowed) | M·8h | Day 10 13:00 | Day 11 13:00 | I-002 | — | G8 |
| **I-006** | CI includes: Bitbucket pipe, GitHub Action, GitLab template and forge… | Dev 1 · agent 6 (borrowed) | M·8h | Day 10 13:00 | Day 11 13:00 | I-001, C-003, C-004, C-005 | — | G8 |
| **K-003** | playwright-ui skill: video/trace/HAR, axe and visual hooks, Playwrigh… | Shawn · agent 5 | S·5h | Day 10 13:00 | Day 11 13:00 | K-001, K-013, W-029 | E-006 | G5 |
| **K-004** | API request skills: playwright-api and python-api-pytest with schema … | Shawn · agent 6 | S·5h | Day 10 13:00 | Day 11 13:00 | K-001, K-013 | E-006 | G5 |
| **K-006** | k6-perf skill: thresholds from NFR ACs, scripts, summary JSON, load g… | Dev 2 · agent 1 (borrowed) | S·5h | Day 10 13:00 | Day 11 13:00 | K-001, K-013 | E-006 | G5 |
| **K-007** | Security skills: zap-baseline scan and sast-pack (semgrep, gitleaks, … | Shawn · agent 3 | M·8h | Day 10 13:00 | Day 11 13:00 | K-001, K-013 | E-006 | G5 |
| **K-008** | Accessibility and visual skills: axe-a11y and lostpixel-visual baseli… | Shawn · agent 4 | M·8h | Day 10 13:00 | Day 11 13:00 | K-001, K-013 | E-006 | G5 |
| **K-009** | promptfoo-ai skill: eval suites for AI features with judge and datase… | Dev 2 · agent 2 (borrowed) | S·5h | Day 10 13:00 | Day 11 13:00 | K-001, K-013 | E-006 | G5 |
| **P-013** | Model router: logical models, providers, JSON-mode, pricing, ledger, … | Dev 1 · agent 4 (borrowed) | L·11.5h | Day 10 13:00 | Day 11 17:00 | P-007, P-010, P-018 | W-032 | G2 |
| **V-009** | Suite promotion PR into the ADDI repo and route requests for missing … | Dev 2 · agent 6 | M·7.5h | Day 10 13:00 | Day 11 13:00 | V-004, C-006 | — | G6 |
| **E-002** | Security hardening: redaction proofs, secret scans, upload limits, ID… | Shawn · agent 3 | L·11.5h | Day 11 13:00 | Day 12 17:00 | E-005 | — | G8 |
| **E-004** ◆ | Performance and limits: API load test, worker concurrency, indexes, s… | Shawn · agent 4 | L·11.5h | Day 11 13:00 | Day 12 17:00 | E-005 | — | G8 |
| **E-006** | E2E surfaces: web UI, API contract, voice, console smoke, all-in-one … | Shawn · agent 1 | XL·16.5h | Day 11 13:00 | Day 13 13:00 | E-001, K-003, K-004, K-005, K-006, K-007, K-008, K-009, V-008, U-002, U-003, U-004, U-005, U-006, U-007, U-008, U-009, U-010, U-011, U-012, U-013, U-014, U-015, I-002, A-001, A-005, A-006, A-008, A-015, A-016, A-018, A-019, A-021, A-022, C-010, C-012 | — | G7 |
| **F-002** | Forge executor: Temporal activity per stage, console mount, F-160 sup… | Shawn · agent 2 | M·8h | Day 11 13:00 | Day 12 13:00 | F-001, U-001, W-001 | F-003 | G8 |
| **I-007** | Installer CI on clean VM, system-works gate script, forge-qa doctor c… | Shawn · agent 5 | M·8h | Day 11 13:00 | Day 12 13:00 | I-003, E-005 | — | G8 |
| **W-032** | Golden-eval framework for stage prompts: fixtures, rubric, determinis… | Dev 2 · agent 1 | M·7.5h | Day 11 17:00 | Day 12 13:00 | P-013, W-005 | — | G5 |
| **F-003** | Parity suite: identical outputs across standalone worker and Forge ac… | Shawn · agent 2 | S·4.5h | Day 12 13:00 | Day 13 08:30 | F-002, E-005, V-008 | — | G8 |

◆ = on the critical path (review these first in every window).
