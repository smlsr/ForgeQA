# BUILD_PLAN.md — the runbook

145 tickets for module `FORGEQA`, built by **one orchestrator agent driving up to 18 sub-agents at a time**, every ticket merging the moment it is green. This is the step-by-step view: what merges, what that unlocks, what starts, on which slot. The rules are in **`FORGEQA/plan/CURSOR_PLAN.md`**; the picture is **`FORGEQA/plan/CURSOR_SWIMLANE.pdf`**; the data behind all three is `FORGEQA/plan/schedule.json`. This replaces the three-person, merge-window runbook.

## The numbers

| | |
|---|---|
| Tickets | 145 (23 S · 58 M · 39 L · 25 XL) |
| Agent-hours (sum of ticket estimates) | 1,421.5 h |
| Orchestrators / sub-agent slots | 1 / 18 |
| Finish | **T+115h** |
| Critical chain | 115 h — P-001 → P-003 → P-007 → P-008 → A-004 → C-002 → E-001 → E-005 → E-002 / E-004 |
| Peak in flight | 18 of 18 |
| Time at the cap | 60 h of 115 h |
| Slot utilisation | 69% (the rest is the graph-limited start and the tail) |
| Tickets that wait for a slot | 82 start later than they would with unlimited slots |
| Steps (distinct merge moments) | 72 after the start |

Finish by slot count, same rule: 6 slots → T+246.5h · 12 → T+144h · **18 → T+115h** · 24 → T+115h. At 18 the chain sets the finish, not the cap.

| Lane | Tickets | Agent-hours |
|---|---|---|
| Platform | 19 | 189 |
| Console | 20 | 290 |
| API | 24 | 185 |
| Worker | 32 | 307 |
| Voice | 9 | 78.5 |
| Connectors | 12 | 90 |
| Skills | 13 | 105 |
| Install | 7 | 68 |
| Quality | 6 | 89 |
| Forge | 3 | 20 |

## How to read the clock

- **`T+h` is estimate-hours on a continuous clock.** No working day, no merge windows, no overnight. `T+0` is the moment P-001 is dispatched.
- **The hours are the tickets' size estimates, not a stopwatch.** If sub-agents turn tickets faster or slower than the estimate, every `T+` moves; the order, the unlocks and the critical chain do not.
- **The steps are the expected run, not the instructions.** The orchestrator never looks at this clock. It runs the dispatch loop on every merge. When the real run drifts from a step, the loop is right and the step is stale.
- **Slot numbers are labels for the picture.** Any free slot can take any ready ticket.

## How to run it

- **A merge is the trigger.** Every merge, failure or freed slot re-runs the dispatch loop: ready set → ★ first → lowest `rank` → fill to 18.
- **One ticket = one sub-agent = one branch = one isolated checkout.** Prompt: `Implement <TEMP_ID>`. Branch `feature/<TEMP_ID>-<slug>` off the head of `Main` at dispatch.
- **Ready** = every blocker merged to `Main` and no lock path overlapping a ticket in flight (checked against the full `technicalDetails.services` list).
- **Merge order:** serial queue, ★ first, then lowest `rank`. Rebase on `Main` → `make check` → merge → delete branch → dispatch. Waiting PRs may be stacked into one candidate and checked once.
- **Append-only conflict rule:** conflicts in the shared append-only files are resolved by keeping every line from both sides. Any other conflict goes back to a sub-agent.
- **Failures:** back to a sub-agent on the same branch; three failed attempts parks the ticket, releases its locks and the build carries on around it.
- **Restart:** state is in git. Merged = `tasks/<TEMP_ID>/RESULT.json` on `Main`; in flight = open `feature/<TEMP_ID>-*` branch or PR; the rest is pending.

## Your part (the one person)

1. **Start it.** Do Day 0, hand the orchestrator `FORGEQA/plan/CURSOR_PLAN.md` and let it run.
2. **Watch the ★ chain, not the fleet.** Ten tickets decide the finish. A ★ ticket that is slow costs the finish hour for hour; a ★ ticket that parks stops the chain and is the one event worth interrupting you for.
3. **Read checkpoints as they turn green.** Eight of them, below. A red one means `Main` is red: the orchestrator stops merging and fixes it without you.
4. **Clear the parked list at the end** — or sooner if a parked ticket is on the chain.

## Checkpoints

Automatic and non-blocking: nothing waits for a checkpoint. CP0 and CP1 hold everyone back only because every ticket is behind them in the blocker graph. A checkpoint is reached when every ticket in its set is merged; the check is `make check` green on the head of `Main` at that moment, plus what the row names.

| CP | Name | Expected | Tickets behind it | Closes when this merges | What it proves | If red |
|---|---|---|---|---|---|---|
| CP0 | Skeleton | T+7.5h | 1 | P-001 ★ | Repo builds; `make check` is green on an otherwise empty tree. Everything else is behind this. | Stop the merge queue, dispatch a fix ahead of every rank, resume when `Main` is green. Sub-agents keep working. |
| CP1 | Contracts | T+30.5h | 5 | P-007 ★, P-018 | Shared types, schema, DB models and every port + fake are on `Main`. Opens Level 3: 22 tickets become ready at this one merge. | Stop the merge queue, dispatch a fix ahead of every rank, resume when `Main` is green. Sub-agents keep working. |
| CP2 | Platform | T+61h | 19 | P-015 | All 19 platform tickets merged: auth, bus, vault, object store, config, policy, sandbox, model router, fixtures, docs toolchain. | Stop the merge queue, dispatch a fix ahead of every rank, resume when `Main` is green. Sub-agents keep working. |
| CP3 | Phase A/B proven | T+87h | 39 | E-001 ★ | E-001 E2E harness is on `Main` and green: gate, judge, plan, steps rework, clarifications. | Stop the merge queue, dispatch a fix ahead of every rank, resume when `Main` is green. Sub-agents keep working. |
| CP4 | Console | T+94.5h | 55 | U-014, U-003, U-011 | Workspace, packages, app shell, API layer and every screen module merged. | Stop the merge queue, dispatch a fix ahead of every rank, resume when `Main` is green. Sub-agents keep working. |
| CP5 | Phase C proven | T+103.5h | 74 | E-005 ★ | E-005 is on `Main` and green: PASS/FAIL/RISK, re-entry, manual QA, webhooks. | Stop the merge queue, dispatch a fix ahead of every rank, resume when `Main` is green. Sub-agents keep working. |
| CP6 | Surfaces and install proven | T+112.5h | 131 | E-006 | E-006 (UI, API contract, voice, all-in-one) and I-007 (clean-VM install, system-works gate) are on `Main` and green. | Stop the merge queue, dispatch a fix ahead of every rank, resume when `Main` is green. Sub-agents keep working. |
| CP7 | Done | T+115h | 145 | E-002 ★, E-004 ★ | All 145 merged, including security (E-002), performance (E-004), docs (E-003) and Forge parity (F-003). `Main` green. | Stop the merge queue, dispatch a fix ahead of every rank, resume when `Main` is green. Sub-agents keep working. |

## Day 0

Skip anything already done.

1. **Repo.** `ADDI/HOS-FORGEQA`, default branch `Main`, the pack at `FORGEQA/` in the repo root, this file and `CURSOR_PLAN.md` in `FORGEQA/plan/`.
2. **Bootstrap.** Run `FORGEQA/bootstrap.sh` once from the repo root so `.cursor/rules/forge-qa/` and `AGENTS.md` are installed and the live contracts are seeded. Confirm one sub-agent's context shows the rules.
3. **Jira.** The tickets are unchanged. Any `owner:` or `agent:` label from the three-person import is void — the slot is whichever is free.
4. **Orchestrator preflight.** Read all 145 tickets, build the blocker graph and the lock table from `technicalDetails.services`, check every blocker ID exists and there is no cycle, rebuild state from git.
5. **Go.** Dispatch **P-001** alone. That is Step 0.

## Steps

Each step is one moment when something merges. **Merge** = PRs landing at that moment. **Start** = tickets dispatched as a result, in slot order: size, when the PR should be green, why it can start now. **Queued** = ready but no slot, in dispatch order. A ticket marked *queued since* was ready earlier and had to wait for a slot.

### Step 0 — T+0h

- **Start (1):**
  - **P-001 ★** → slot 1 · M·7.5h · green ≈ T+7.5h · no blockers · rank 1 · locks `cmd/qa-api`, `Makefile`, `deploy/compose`, `images/qa-api` +7
- **In flight: 1 of 18** · free slots 17

### Step 1 — T+7.5h · CP0 Skeleton

- **Merge (1):** P-001 ★
- **Checkpoint:** CP0 Skeleton reached — 1 tickets behind it. `make check` on `Main`.
- **Start (6):**
  - **P-003 ★** → slot 1 · L·11.5h · green ≈ T+19h · unblocked by P-001 · rank 2 · locks `pkg/common`, `pkg/util/jsonschema`, `schemas`, `tools/schemagen` +2
  - **P-006** → slot 2 · M·7.5h · green ≈ T+15h · unblocked by P-001 · rank 3 · locks `scripts/install-schema.sh`, `db/migrations/README.md`, `tasks/P-006`, `docs/technical/platform/schema-install-script-applying-sql.md`
  - **P-004** → slot 3 · L·11.5h · green ≈ T+19h · unblocked by P-001 · rank 4 · locks `pkg/util/log`, `pkg/util/redact`, `pkg/util/ids`, `pkg/util/clock` +4
  - **U-020** → slot 4 · L·11.5h · green ≈ T+19h · unblocked by P-001 · rank 8 · locks `package.json`, `pnpm-workspace.yaml`, `turbo.json`, `tooling` +7
  - **P-002** → slot 5 · M·7.5h · green ≈ T+15h · unblocked by P-001 · rank 17 · locks `ci`, `bitbucket-pipelines.yml`, `.github/workflows`, `scripts/ci-local.sh` +2
  - **P-019** → slot 6 · L·11.5h · green ≈ T+19h · unblocked by P-001 · rank 136 · locks `docs/mkdocs.technical.yml`, `docs/mkdocs.user.yml`, `docs/technical/index.md`, `docs/user/index.md` +4
- **In flight: 6 of 18** · free slots 12

### Step 2 — T+15h

- **Merge (2):** P-006, P-002
- **Start (1):**
  - **K-013** → slot 2 · XL·16.5h · green ≈ T+31.5h · unblocked by P-002 · rank 26 · locks `images/skill-go`, `images/skill-node`, `images/skill-ui`, `images/skill-python` +8
- **In flight: 5 of 18** · free slots 13 · still running: P-003 ★, P-004, U-020, P-019

### Step 3 — T+19h

- **Merge (4):** P-003 ★, P-004, U-020, P-019
- **Start (6):**
  - **P-007 ★** → slot 1 · L·11.5h · green ≈ T+30.5h · unblocked by P-003 · rank 5 · locks `pkg/lib/db`, `db/migrations/005_rls.sql`, `tasks/P-007`, `docs/technical/platform/gorm-models-all-qa-tables.md`
  - **P-018** → slot 3 · L·11.5h · green ≈ T+30.5h · unblocked by P-003 · rank 6 · locks `pkg/lib/ports`, `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`, `cmd/qa-poller/wire.go` +3
  - **P-010** → slot 4 · L·11.5h · green ≈ T+30.5h · unblocked by P-003, P-004 · rank 7 · locks `pkg/lib/bus`, `deploy/dapr`, `deploy/compose/dapr`, `cmd/qa-api/handlers/debug` +2
  - **U-018** → slot 5 · M·7.5h · green ≈ T+26.5h · unblocked by U-020 · rank 11 · locks `packages/platform`, `tasks/U-018`, `docs/technical/console/packages-platform.md`
  - **U-015** → slot 6 · XL·16.5h · green ≈ T+35.5h · unblocked by U-020 · rank 13 · locks `packages/ui`, `tasks/U-015`, `docs/technical/console/packages-ui.md`
  - **P-005** → slot 7 · M·7.5h · green ≈ T+26.5h · unblocked by P-004 · rank 15 · locks `pkg/util/otel`, `deploy/otel`, `tasks/P-005`, `docs/technical/platform/opentelemetry-helper-collector-compose-span.md`
- **In flight: 7 of 18** · free slots 11 · still running: K-013

### Step 4 — T+26.5h

- **Merge (2):** U-018, P-005
- **Start (1):**
  - **U-016** → slot 5 · M·7.5h · green ≈ T+34h · unblocked by U-018 · rank 14 · locks `packages/contracts`, `tasks/U-016`, `docs/technical/console/packages-contracts.md`
- **In flight: 6 of 18** · free slots 12 · still running: P-007 ★, K-013, P-018, P-010, U-015

### Step 5 — T+30.5h · CP1 Contracts

- **Merge (3):** P-007 ★, P-018, P-010
- **Checkpoint:** CP1 Contracts reached — 5 tickets behind it. `make check` on `Main`.
- **Start (15):**
  - **P-008 ★** → slot 1 · XL·16.5h · green ≈ T+47h · unblocked by P-007 · rank 9 · locks `pkg/lib/auth`, `pkg/lib/httpx`, `cmd/qa-api/router`, `cmd/unpack-stub` +3
  - **W-001** → slot 3 · XL·16.5h · green ≈ T+47h · unblocked by P-007, P-010, P-018 · rank 10 · locks `cmd/qa-worker`, `pkg/lib/pipeline`, `pkg/lib/workqueue`, `tasks/W-001` +1
  - **P-014** → slot 4 · L·11.5h · green ≈ T+42h · unblocked by P-007 · rank 12 · locks `scripts/seed-dev.sh`, `pkg/lib/seed`, `fixtures/qa`, `fixtures/data` +2
  - **W-018** → slot 7 · XL·16.5h · green ≈ T+47h · unblocked by P-018 · rank 16 · locks `pkg/lib/integrity`, `scripts/hooks`, `tasks/W-018`, `docs/technical/worker/integrity.md`
  - **P-017** → slot 8 · L·11.5h · green ≈ T+42h · unblocked by P-018 · rank 19 · locks `pkg/lib/sandbox`, `cmd/qa-egress`, `images/qa-egress`, `tasks/P-017` +1
  - **W-011** → slot 9 · L·11.5h · green ≈ T+42h · unblocked by P-018 · rank 20 · locks `pkg/lib/applicability`, `tasks/W-011`, `docs/technical/worker/s05a-applicability-engine.md`
  - **C-001** → slot 10 · M·7.5h · green ≈ T+38h · unblocked by P-007, P-018 · rank 22 · locks `pkg/lib/connectors`, `pkg/lib/connectors/testutil`, `tasks/C-001`, `docs/technical/connectors/connector-framework.md`
  - **C-008** → slot 11 · S·5h · green ≈ T+35.5h · unblocked by P-010, P-018 · rank 30 · locks `pkg/lib/notify`, `templates/notify`, `tasks/C-008`, `docs/technical/connectors/notifications.md` +1
  - **W-024** → slot 12 · L·11.5h · green ≈ T+42h · unblocked by P-007, P-018 · rank 36 · locks `pkg/lib/memory`, `tasks/W-024`, `docs/technical/worker/memory-engine.md`
  - **P-016** → slot 13 · M·7.5h · green ≈ T+38h · unblocked by P-018 · rank 46 · locks `pkg/lib/policy`, `policies`, `tasks/P-016`, `docs/technical/platform/policy-engine.md`
  - **W-012** → slot 14 · M·7.5h · green ≈ T+38h · unblocked by P-018 · rank 49 · locks `pkg/lib/strategies`, `tasks/W-012`, `docs/technical/worker/strategy-selection-engine.md`
  - **W-027** → slot 15 · M·7.5h · green ≈ T+38h · unblocked by P-007, P-018 · rank 50 · locks `pkg/lib/library`, `tasks/W-027`, `docs/technical/worker/library-engine.md`
  - **V-001** → slot 16 · M·8h · green ≈ T+38.5h · unblocked by P-018 · rank 70 · locks `pkg/lib/voice/scenario`, `skills/roles/qa/voice-scenario`, `tasks/V-001`, `docs/technical/voice/voice-scenario-schema-writer.md` +1
  - **V-007** → slot 17 · M·8h · green ≈ T+38.5h · unblocked by P-018 · rank 71 · locks `pkg/lib/voice/replay`, `templates/voice/replay.html.tmpl`, `templates/voice/summary.md.tmpl`, `tasks/V-007` +2
  - **W-028** → slot 18 · S·4.5h · green ≈ T+35h · unblocked by P-007, P-018 · rank 75 · locks `pkg/lib/datasets`, `skills/synthetic-data`, `tasks/W-028`, `docs/technical/worker/synthetic-datasets-engine.md`
- **Queued (7):** V-004, V-002, V-003, V-006, C-011, W-026, P-013
- **In flight: 18 of 18** · free slots 0 · still running: K-013, U-016, U-015

### Step 6 — T+31.5h

- **Merge (1):** K-013
- **Start (1):**
  - **V-005** → slot 2 · L·11.5h · green ≈ T+43h · unblocked by K-013 · rank 65 · locks `pkg/lib/voice/twoway/driver`, `images/skill-voice`, `tasks/V-005`, `docs/technical/voice/twoway-driver.md`
- **Queued (7):** V-004, V-002, V-003, V-006, C-011, W-026, P-013
- **In flight: 18 of 18** · free slots 0 · still running: P-008 ★, W-001, P-014, U-016, U-015, W-018, P-017, W-011, C-001, C-008, W-024, P-016, W-012, W-027, V-001, V-007, W-028

### Step 7 — T+34h

- **Merge (1):** U-016
- **Start (1):**
  - **U-019** → slot 5 · M·7.5h · green ≈ T+41.5h · unblocked by U-016 · rank 21 · locks `packages/testing`, `services/mock-api`, `tasks/U-019`, `docs/technical/console/packages-testing-services-mock-api.md`
- **Queued (7):** V-004, V-002, V-003, V-006, C-011, W-026, P-013
- **In flight: 18 of 18** · free slots 0 · still running: P-008 ★, V-005, W-001, P-014, U-015, W-018, P-017, W-011, C-001, C-008, W-024, P-016, W-012, W-027, V-001, V-007, W-028

### Step 8 — T+35h

- **Merge (1):** W-028
- **Start (1):**
  - **V-004** → slot 18 · M·7.5h · green ≈ T+42.5h · queued since T+30.5h · rank 79 · locks `pkg/lib/voice/twoway/compile`, `tasks/V-004`, `docs/technical/voice/twoway-template-compiler-linter-extensible.md`
- **Queued (6):** V-002, V-003, V-006, C-011, W-026, P-013
- **In flight: 18 of 18** · free slots 0 · still running: P-008 ★, V-005, W-001, P-014, U-019, U-015, W-018, P-017, W-011, C-001, C-008, W-024, P-016, W-012, W-027, V-001, V-007

### Step 9 — T+35.5h

- **Merge (2):** U-015, C-008
- **Start (2):**
  - **V-002** → slot 6 · M·7.5h · green ≈ T+43h · queued since T+30.5h · rank 80 · locks `pkg/lib/voice/tts`, `pkg/lib/voice/audio`, `tasks/V-002`, `docs/technical/voice/tts-adapters.md`
  - **V-003** → slot 11 · M·7.5h · green ≈ T+43h · queued since T+30.5h · rank 81 · locks `pkg/lib/voice/mixer`, `tasks/V-003`, `docs/technical/voice/wav-authoring-twoway.md`
- **Queued (4):** V-006, C-011, W-026, P-013
- **In flight: 18 of 18** · free slots 0 · still running: P-008 ★, V-005, W-001, P-014, U-019, W-018, P-017, W-011, C-001, W-024, P-016, W-012, W-027, V-001, V-007, V-004

### Step 10 — T+38h

- **Merge (4):** C-001, P-016, W-012, W-027
- **Start (4):**
  - **V-006** → slot 10 · S·4.5h · green ≈ T+42.5h · queued since T+30.5h · rank 90 · locks `pkg/lib/voice/assert`, `tasks/V-006`, `docs/technical/voice/agent-side-voice-assertions.md`
  - **C-003** → slot 13 · M·8h · green ≈ T+46h · unblocked by C-001 · rank 91 · locks `pkg/lib/connectors/bitbucket`, `deploy/ci/bitbucket`, `tasks/C-003`, `docs/technical/connectors/bitbucket-cloud-dc-scm-connector.md` +1
  - **C-004** → slot 14 · M·8h · green ≈ T+46h · unblocked by C-001 · rank 92 · locks `pkg/lib/connectors/github`, `deploy/ci/github-action`, `tasks/C-004`, `docs/technical/connectors/github-scm-connector.md` +1
  - **C-011** → slot 15 · M·7.5h · green ≈ T+45.5h · queued since T+30.5h · rank 95 · locks `pkg/lib/reports`, `templates/reports`, `images/qa-worker/pdf`, `tasks/C-011` +1
- **Queued (4):** W-026, C-005, C-006, P-013
- **In flight: 18 of 18** · free slots 0 · still running: P-008 ★, V-005, W-001, P-014, U-019, V-002, W-018, P-017, W-011, V-003, W-024, V-001, V-007, V-004

### Step 11 — T+38.5h

- **Merge (2):** V-001, V-007
- **Start (2):**
  - **W-026** → slot 16 · M·7.5h · green ≈ T+46h · queued since T+30.5h · rank 96 · locks `pkg/lib/learn`, `tasks/W-026`, `docs/technical/worker/learning-engine.md`
  - **C-005** → slot 17 · S·5h · green ≈ T+43.5h · queued since T+38h · rank 109 · locks `pkg/lib/connectors/gitlab`, `deploy/ci/gitlab`, `tasks/C-005`, `docs/technical/connectors/gitlab-scm-connector.md` +1
- **Queued (2):** C-006, P-013
- **In flight: 18 of 18** · free slots 0 · still running: P-008 ★, V-005, W-001, P-014, U-019, V-002, W-018, P-017, W-011, V-006, V-003, W-024, C-003, C-004, C-011, V-004

### Step 12 — T+41.5h

- **Merge (1):** U-019
- **Start (1):**
  - **U-001** → slot 5 · XL·17h · green ≈ T+58.5h · unblocked by U-019 · rank 29 · locks `apps/web/console/src/main.tsx`, `apps/web/console/src/app`, `apps/web/console/src/lib`, `apps/web/console/src/routes/__root.tsx` +9
- **Queued (3):** U-017, C-006, P-013
- **In flight: 18 of 18** · free slots 0 · still running: P-008 ★, V-005, W-001, P-014, V-002, W-018, P-017, W-011, V-006, V-003, W-024, C-003, C-004, C-011, W-026, C-005, V-004

### Step 13 — T+42h

- **Merge (4):** P-014, P-017, W-011, W-024
- **Start (4):**
  - **K-001** → slot 4 · L·11.5h · green ≈ T+53.5h · unblocked by P-017 · rank 33 · locks `pkg/lib/skills`, `skills/README.md`, `schemas/skill`, `tasks/K-001` +1
  - **W-025** → slot 8 · M·7.5h · green ≈ T+49.5h · unblocked by P-017 · rank 53 · locks `pkg/lib/scout`, `tasks/W-025`, `docs/technical/worker/scout-engine.md`
  - **U-017** → slot 9 · XL·16.5h · green ≈ T+58.5h · queued since T+41.5h · rank 55 · locks `apps/web/console/src/api/dashboard.ts`, `apps/web/console/src/api/queue.ts`, `apps/web/console/src/api/manual.ts`, `apps/web/console/src/api/tickets.ts` +30
  - **W-029** → slot 12 · M·7.5h · green ≈ T+49.5h · unblocked by P-017 · rank 66 · locks `pkg/lib/recording`, `skills/screen-recording`, `tasks/W-029`, `docs/technical/worker/recording-service.md`
- **Queued (4):** W-030, W-031, C-006, P-013
- **In flight: 18 of 18** · free slots 0 · still running: P-008 ★, V-005, W-001, U-001, V-002, W-018, V-006, V-003, C-003, C-004, C-011, W-026, C-005, V-004

### Step 14 — T+42.5h

- **Merge (2):** V-004, V-006
- **Start (2):**
  - **W-030** → slot 10 · M·7.5h · green ≈ T+50h · queued since T+42h · rank 76 · locks `pkg/lib/observe`, `skills/observability-logs-metrics`, `tasks/W-030`, `docs/technical/worker/observability-verifiers.md`
  - **W-031** → slot 18 · S·4.5h · green ≈ T+47h · queued since T+42h · rank 77 · locks `pkg/lib/verifiers`, `skills/custom-verifier`, `tasks/W-031`, `docs/technical/worker/custom-verifier-tools.md`
- **Queued (2):** C-006, P-013
- **In flight: 18 of 18** · free slots 0 · still running: P-008 ★, V-005, W-001, K-001, U-001, V-002, W-018, W-025, U-017, V-003, W-029, C-003, C-004, C-011, W-026, C-005

### Step 15 — T+43h

- **Merge (3):** V-005, V-002, V-003
- **Start (2):**
  - **C-006** → slot 2 · M·7.5h · green ≈ T+50.5h · queued since T+38h · rank 114 · locks `pkg/lib/git`, `pkg/lib/connectors/localfs`, `tasks/C-006`, `docs/technical/connectors/git-operations-library-local-fs.md`
  - **P-013** → slot 6 · L·11.5h · green ≈ T+54.5h · queued since T+30.5h · rank 132 · locks `pkg/lib/models`, `cmd/qa-api/handlers/models`, `tasks/P-013`, `docs/technical/platform/model-router.md`
- **In flight: 17 of 18** · free slots 1 · still running: P-008 ★, W-001, K-001, U-001, W-018, W-025, U-017, W-030, W-029, C-003, C-004, C-011, W-026, C-005, W-031

### Step 16 — T+43.5h

- **Merge (1):** C-005
- **Start:** nothing — no ticket is ready.
- **In flight: 16 of 18** · free slots 2 · still running: P-008 ★, C-006, W-001, K-001, U-001, P-013, W-018, W-025, U-017, W-030, W-029, C-003, C-004, C-011, W-026, W-031

### Step 17 — T+45.5h

- **Merge (1):** C-011
- **Start:** nothing — no ticket is ready.
- **In flight: 15 of 18** · free slots 3 · still running: P-008 ★, C-006, W-001, K-001, U-001, P-013, W-018, W-025, U-017, W-030, W-029, C-003, C-004, W-026, W-031

### Step 18 — T+46h

- **Merge (3):** C-003, C-004, W-026
- **Start:** nothing — no ticket is ready.
- **In flight: 12 of 18** · free slots 6 · still running: P-008 ★, C-006, W-001, K-001, U-001, P-013, W-018, W-025, U-017, W-030, W-029, W-031

### Step 19 — T+47h

- **Merge (4):** P-008 ★, W-001, W-018, W-031
- **Start (10):**
  - **A-004 ★** → slot 1 · L·11.5h · green ≈ T+58.5h · unblocked by P-008 · rank 18 · locks `cmd/qa-api/handlers/tickets`, `pkg/lib/tickets`, `tasks/A-004`, `docs/technical/api/tickets-api.md`
  - **A-023** → slot 3 · L·11.5h · green ≈ T+58.5h · unblocked by P-008 · rank 23 · locks `cmd/qa-api/handlers/intake`, `pkg/lib/commands`, `pkg/lib/intake`, `tasks/A-023` +1
  - **W-013** → slot 7 · M·7.5h · green ≈ T+54.5h · unblocked by W-001 · rank 24 · locks `pkg/lib/stages/s06plan`, `skills/roles/qa/s06-plan`, `tasks/W-013`, `docs/technical/worker/s06-plan-generator.md`
  - **W-009** → slot 11 · M·7.5h · green ≈ T+54.5h · unblocked by W-001 · rank 25 · locks `pkg/lib/stages/s05inventory`, `pkg/lib/inventory`, `tasks/W-009`, `docs/technical/worker/s05-inventory-indexer.md`
  - **A-002** → slot 13 · XL·16.5h · green ≈ T+63.5h · unblocked by P-008 · rank 27 · locks `cmd/qa-api/handlers/runs`, `pkg/lib/runs`, `tasks/A-002`, `docs/technical/api/runs-api.md`
  - **A-024** → slot 14 · M·7.5h · green ≈ T+54.5h · unblocked by P-008 · rank 28 · locks `cmd/qa-api/openapi`, `api/openapi/merge`, `tasks/A-024`, `docs/technical/api/merged-openapi-json-readiness-aggregation.md`
  - **P-009** → slot 15 · S·5h · green ≈ T+52h · unblocked by P-008 · rank 31 · locks `pkg/lib/auth`, `cmd/qa-api/handlers/apikeys`, `tasks/P-009`, `docs/technical/platform/api-keys-cli-ci.md` +1
  - **A-007** → slot 16 · M·7.5h · green ≈ T+54.5h · unblocked by P-008 · rank 34 · locks `cmd/qa-api/handlers/manualqueue`, `pkg/lib/queue`, `tasks/A-007`, `docs/technical/api/manual-queue-api.md`
  - **W-006** → slot 17 · L·11.5h · green ≈ T+58.5h · unblocked by W-001 · rank 37 · locks `pkg/lib/stages/s03impact`, `pkg/lib/code`, `images/qa-worker/code-tools`, `tasks/W-006` +1
  - **W-015** → slot 18 · L·11.5h · green ≈ T+58.5h · unblocked by W-001 · rank 38 · locks `pkg/lib/clarify`, `templates/comments/clarification`, `tasks/W-015`, `docs/technical/worker/clarification-engine.md`
- **Queued (22):** P-015, P-011, P-012, A-012, W-005, W-007, W-016, W-019, A-013, W-008, A-011, W-017, W-020, A-005, A-015, W-021, A-006, A-018, A-022, A-003, A-019, A-001
- **In flight: 18 of 18** · free slots 0 · still running: C-006, K-001, U-001, P-013, W-025, U-017, W-030, W-029

### Step 20 — T+49.5h

- **Merge (2):** W-025, W-029
- **Start (2):**
  - **P-015** → slot 8 · L·11.5h · green ≈ T+61h · queued since T+47h · rank 41 · locks `pkg/lib/config`, `cmd/qa-api/handlers/config`, `schemas/config`, `examples/.forge/qa` +2
  - **P-011** → slot 12 · M·7.5h · green ≈ T+57h · queued since T+47h · rank 44 · locks `pkg/lib/vault`, `cmd/qa-api/handlers/secrets`, `db/migrations/007_secrets.sql`, `tasks/P-011` +1
- **Queued (20):** P-012, A-012, W-005, W-007, W-016, W-019, A-013, W-008, A-011, W-017, W-020, A-005, A-015, W-021, A-006, A-018, A-022, A-003, A-019, A-001
- **In flight: 18 of 18** · free slots 0 · still running: A-004 ★, C-006, A-023, K-001, U-001, P-013, W-013, U-017, W-030, W-009, A-002, A-024, P-009, A-007, W-006, W-015

### Step 21 — T+50h

- **Merge (1):** W-030
- **Start (1):**
  - **P-012** → slot 10 · M·7.5h · green ≈ T+57.5h · queued since T+47h · rank 45 · locks `pkg/lib/objstore`, `pkg/lib/evidence`, `cmd/qa-api/handlers/artifacts`, `deploy/compose/minio` +2
- **Queued (19):** A-012, W-005, W-007, W-016, W-019, A-013, W-008, A-011, W-017, W-020, A-005, A-015, W-021, A-006, A-018, A-022, A-003, A-019, A-001
- **In flight: 18 of 18** · free slots 0 · still running: A-004 ★, C-006, A-023, K-001, U-001, P-013, W-013, P-015, U-017, W-009, P-011, A-002, A-024, P-009, A-007, W-006, W-015

### Step 22 — T+50.5h

- **Merge (1):** C-006
- **Start (1):**
  - **A-012** → slot 2 · M·7.5h · green ≈ T+58h · queued since T+47h · rank 47 · locks `cmd/qa-api/handlers/steps`, `tasks/A-012`, `docs/technical/api/test-steps-api.md`
- **Queued (20):** W-005, W-007, W-016, W-019, A-013, W-008, A-011, W-017, W-020, A-005, A-015, W-021, A-006, A-018, A-022, A-003, A-019, A-001, C-010, V-009
- **In flight: 18 of 18** · free slots 0 · still running: A-004 ★, A-023, K-001, U-001, P-013, W-013, P-015, U-017, P-012, W-009, P-011, A-002, A-024, P-009, A-007, W-006, W-015

### Step 23 — T+52h

- **Merge (1):** P-009
- **Start (1):**
  - **W-005** → slot 15 · M·7.5h · green ≈ T+59.5h · queued since T+47h · rank 48 · locks `pkg/lib/stages/s02judge`, `templates/comments/ac-rewrites`, `skills/roles/qa/s02`, `tasks/W-005` +1
- **Queued (19):** W-007, W-016, W-019, A-013, W-008, A-011, W-017, W-020, A-005, A-015, W-021, A-006, A-018, A-022, A-003, A-019, A-001, C-010, V-009
- **In flight: 18 of 18** · free slots 0 · still running: A-004 ★, A-012, A-023, K-001, U-001, P-013, W-013, P-015, U-017, P-012, W-009, P-011, A-002, A-024, A-007, W-006, W-015

### Step 24 — T+53.5h

- **Merge (1):** K-001
- **Start (1):**
  - **W-007** → slot 4 · M·7.5h · green ≈ T+61h · queued since T+47h · rank 51 · locks `pkg/lib/stages/s03bbrief`, `pkg/lib/brief`, `skills/roles/qa/s03b`, `tasks/W-007` +1
- **Queued (29):** W-016, W-019, A-013, W-008, A-011, W-017, W-020, A-005, A-015, K-002, W-021, A-006, A-018, A-022, K-011, K-012, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009
- **In flight: 18 of 18** · free slots 0 · still running: A-004 ★, A-012, A-023, U-001, P-013, W-013, P-015, U-017, P-012, W-009, P-011, A-002, A-024, W-005, A-007, W-006, W-015

### Step 25 — T+54.5h

- **Merge (5):** W-013, W-009, A-024, A-007, P-013
- **Start (5):**
  - **W-014** → slot 6 · L·11.5h · green ≈ T+66h · unblocked by W-013 · rank 35 · locks `pkg/lib/steps`, `pkg/lib/stages/s06plan`, `skills/roles/qa/s06-steps`, `tasks/W-014` +1
  - **W-010** → slot 7 · L·11.5h · green ≈ T+66h · unblocked by W-009 · rank 40 · locks `pkg/lib/stages/s05inventory`, `tasks/W-010`, `docs/technical/worker/s05-reuse-engine-library-first.md`
  - **I-001** → slot 11 · L·12h · green ≈ T+66.5h · unblocked by A-024 · rank 43 · locks `cmd/qa-cli`, `pkg/client`, `tasks/I-001`, `docs/technical/install/cli-forge-qa.md` +1
  - **W-016** → slot 14 · M·7.5h · green ≈ T+62h · queued since T+47h · rank 52 · locks `pkg/lib/stages/s07authoring`, `templates/authoring`, `tasks/W-016`, `docs/technical/worker/s07-authoring-ticket.md`
  - **W-019** → slot 16 · XL·16.5h · green ≈ T+71h · queued since T+47h · rank 56 · locks `pkg/lib/stages/s09execute`, `pkg/lib/runners`, `tasks/W-019`, `docs/technical/worker/s09-execute-capture.md`
- **Queued (28):** A-013, W-008, A-008, A-011, W-017, W-020, A-005, A-015, K-002, W-021, A-006, A-018, A-022, K-011, K-012, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009
- **In flight: 18 of 18** · free slots 0 · still running: A-004 ★, A-012, A-023, W-007, U-001, P-015, U-017, P-012, P-011, A-002, W-005, W-006, W-015

### Step 26 — T+57h

- **Merge (1):** P-011
- **Start (1):**
  - **A-013** → slot 12 · S·4.5h · green ≈ T+61.5h · queued since T+47h · rank 57 · locks `cmd/qa-api/handlers/clarifications`, `tasks/A-013`, `docs/technical/api/clarifications-api.md`
- **Queued (28):** W-008, A-008, A-011, A-021, W-017, W-020, A-005, A-015, K-002, W-021, A-006, A-018, A-022, K-011, K-012, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009
- **In flight: 18 of 18** · free slots 0 · still running: A-004 ★, A-012, A-023, W-007, U-001, W-014, W-010, P-015, U-017, P-012, I-001, A-002, W-016, W-005, W-019, W-006, W-015

### Step 27 — T+57.5h

- **Merge (1):** P-012
- **Start (1):**
  - **W-008** → slot 10 · S·4.5h · green ≈ T+62h · queued since T+47h · rank 58 · locks `pkg/lib/stages/s04scores`, `tasks/W-008`, `docs/technical/worker/s04-complexity-scores-blast-radius.md`
- **Queued (29):** A-008, A-011, A-021, W-017, W-020, A-020, A-005, A-015, K-002, W-021, A-006, A-018, A-022, K-011, K-012, W-002, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009
- **In flight: 18 of 18** · free slots 0 · still running: A-004 ★, A-012, A-023, W-007, U-001, W-014, W-010, P-015, U-017, I-001, A-013, A-002, W-016, W-005, W-019, W-006, W-015

### Step 28 — T+58h

- **Merge (1):** A-012
- **Start (1):**
  - **A-008** → slot 2 · M·7.5h · green ≈ T+65.5h · queued since T+54.5h · rank 59 · locks `cmd/qa-api/handlers/manualqa`, `pkg/lib/manualqa`, `tasks/A-008`, `docs/technical/api/manual-only-sessions-ac-marks.md`
- **Queued (28):** A-011, A-021, W-017, W-020, A-020, A-005, A-015, K-002, W-021, A-006, A-018, A-022, K-011, K-012, W-002, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009
- **In flight: 18 of 18** · free slots 0 · still running: A-004 ★, A-023, W-007, U-001, W-014, W-010, P-015, U-017, W-008, I-001, A-013, A-002, W-016, W-005, W-019, W-006, W-015

### Step 29 — T+58.5h

- **Merge (6):** A-004 ★, A-023, U-001, W-006, W-015, U-017
- **Start (6):**
  - **C-002 ★** → slot 1 · L·12h · green ≈ T+70.5h · unblocked by A-004 · rank 32 · locks `pkg/lib/connectors/jira`, `tasks/C-002`, `docs/technical/connectors/jira-cloud-dc-connector.md`, `docs/user/integrations/jira-cloud-dc-connector.md`
  - **W-004** → slot 3 · L·11.5h · green ≈ T+70h · unblocked by A-004 · rank 39 · locks `pkg/lib/stages/s01gate`, `pkg/lib/gate`, `templates/comments/completeness`, `skills/roles/qa/s01` +2
  - **C-007** → slot 5 · L·12h · green ≈ T+70.5h · unblocked by A-023 · rank 42 · locks `cmd/qa-poller`, `pkg/lib/poller`, `db/migrations/010_poller.sql`, `tasks/C-007` +2
  - **W-003** → slot 9 · M·7.5h · green ≈ T+66h · unblocked by A-004 · rank 54 · locks `pkg/lib/stages/s00intake`, `tasks/W-003`, `docs/technical/worker/s00-intake.md`
  - **A-011** → slot 17 · L·11.5h · green ≈ T+70h · queued since T+47h · rank 60 · locks `cmd/qa-api/handlers/approvals`, `pkg/lib/approvals`, `tasks/A-011`, `docs/technical/api/plan-api-approvals-inbox.md`
  - **A-021** → slot 18 · L·11.5h · green ≈ T+70h · queued since T+57h · rank 61 · locks `cmd/qa-api/handlers/connectors`, `cmd/qa-api/handlers/setup`, `cmd/qa-api/handlers/notifications`, `cmd/qa-api/handlers/environments` +2
- **Queued (26):** W-017, W-020, A-020, A-005, A-015, K-002, W-021, A-006, A-018, A-022, K-011, K-012, W-002, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009
- **In flight: 18 of 18** · free slots 0 · still running: A-008, W-007, W-014, W-010, P-015, W-008, I-001, A-013, A-002, W-016, W-005, W-019

### Step 30 — T+59.5h

- **Merge (1):** W-005
- **Start (1):**
  - **W-017** → slot 15 · L·11.5h · green ≈ T+71h · queued since T+47h · rank 62 · locks `pkg/lib/stages/s08author`, `pkg/lib/harness`, `images/qa-worker/harness`, `tasks/W-017` +1
- **Queued (26):** W-020, A-020, A-005, A-015, K-002, W-021, A-006, A-018, A-022, K-011, K-012, W-002, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: C-002 ★, A-008, W-004, W-007, C-007, W-014, W-010, P-015, W-003, W-008, I-001, A-013, A-002, W-016, W-019, A-011, A-021

### Step 31 — T+61h · CP2 Platform

- **Merge (2):** P-015, W-007
- **Checkpoint:** CP2 Platform reached — 19 tickets behind it. `make check` on `Main`.
- **Start (2):**
  - **W-020** → slot 4 · XL·16.5h · green ≈ T+77.5h · queued since T+47h · rank 64 · locks `pkg/lib/stages/s10analyze`, `pkg/lib/verdict`, `skills/roles/qa/s10`, `tasks/W-020` +1
  - **A-017** → slot 8 · M·7.5h · green ≈ T+68.5h · unblocked by P-015 · rank 67 · locks `cmd/qa-api/handlers/catalog`, `tasks/A-017`, `docs/technical/api/inventory-areas-regression-plans-schedules.md`
- **Queued (27):** A-020, A-005, A-015, A-016, K-002, W-021, A-014, A-006, A-018, A-022, K-011, K-012, W-002, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: C-002 ★, A-008, W-004, C-007, W-014, W-010, W-003, W-008, I-001, A-013, A-002, W-016, W-017, W-019, A-011, A-021

### Step 32 — T+61.5h

- **Merge (1):** A-013
- **Start (1):**
  - **A-020** → slot 12 · M·7.5h · green ≈ T+69h · queued since T+57.5h · rank 68 · locks `cmd/qa-api/handlers/reports`, `tasks/A-020`, `docs/technical/api/reports-outputs-bundle-api.md`
- **Queued (27):** A-005, A-015, A-016, K-002, W-021, A-014, A-006, A-018, A-022, K-011, K-012, W-002, U-004, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: C-002 ★, A-008, W-004, W-020, C-007, W-014, W-010, A-017, W-003, W-008, I-001, A-002, W-016, W-017, W-019, A-011, A-021

### Step 33 — T+62h

- **Merge (2):** W-016, W-008
- **Start (2):**
  - **A-005** → slot 10 · M·7.5h · green ≈ T+69.5h · queued since T+47h · rank 72 · locks `cmd/qa-api/handlers/skills`, `tasks/A-005`, `docs/technical/api/skills-api.md`
  - **A-015** → slot 14 · M·7.5h · green ≈ T+69.5h · queued since T+47h · rank 73 · locks `cmd/qa-api/handlers/memory`, `tasks/A-015`, `docs/technical/api/memory-scout-api.md`
- **Queued (25):** A-016, K-002, W-021, A-014, A-006, A-018, A-022, K-011, K-012, W-002, U-004, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: C-002 ★, A-008, W-004, W-020, C-007, W-014, W-010, A-017, W-003, I-001, A-020, A-002, W-017, W-019, A-011, A-021

### Step 34 — T+63.5h

- **Merge (1):** A-002
- **Start (1):**
  - **A-016** → slot 13 · M·7.5h · green ≈ T+71h · queued since T+61h · rank 74 · locks `cmd/qa-api/handlers/strategies`, `tasks/A-016`, `docs/technical/api/strategies-api.md`
- **Queued (25):** K-002, W-021, W-022, A-014, A-006, A-018, A-022, K-011, K-012, W-002, U-004, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: C-002 ★, A-008, W-004, W-020, C-007, W-014, W-010, A-017, W-003, A-005, I-001, A-020, A-015, W-017, W-019, A-011, A-021

### Step 35 — T+65.5h

- **Merge (1):** A-008
- **Start (1):**
  - **A-010** → slot 2 · M·7.5h · green ≈ T+73h · unblocked by A-008 · rank 69 · locks `cmd/qa-api/handlers/manualqa`, `pkg/lib/manualqa`, `tasks/A-010`, `docs/technical/api/manual-submit.md`
- **Queued (26):** K-002, W-021, W-022, A-009, A-014, A-006, A-018, A-022, K-011, K-012, W-002, U-004, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: C-002 ★, W-004, W-020, C-007, W-014, W-010, A-017, W-003, A-005, I-001, A-020, A-016, A-015, W-017, W-019, A-011, A-021

### Step 36 — T+66h

- **Merge (3):** W-014, W-010, W-003
- **Start (3):**
  - **K-002** → slot 6 · L·12h · green ≈ T+78h · queued since T+53.5h · rank 82 · locks `skills/gotest-unit`, `skills/vitest-unit`, `skills/pytest-unit`, `skills/junit-unit` +4
  - **W-021** → slot 7 · L·11.5h · green ≈ T+77.5h · queued since T+47h · rank 83 · locks `pkg/lib/stages/s11dispose`, `pkg/lib/render`, `templates/render`, `tasks/W-021` +1
  - **W-022** → slot 9 · L·11.5h · green ≈ T+77.5h · queued since T+63.5h · rank 84 · locks `pkg/lib/reentry`, `pkg/lib/pipeline`, `tasks/W-022`, `docs/technical/worker/re-entry-modes.md`
- **Queued (23):** A-009, A-014, A-006, A-018, A-022, K-011, K-012, W-002, U-004, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: C-002 ★, A-010, W-004, W-020, C-007, A-017, A-005, I-001, A-020, A-016, A-015, W-017, W-019, A-011, A-021

### Step 37 — T+66.5h

- **Merge (1):** I-001
- **Start (1):**
  - **A-009** → slot 11 · S·4.5h · green ≈ T+71h · queued since T+65.5h · rank 85 · locks `cmd/qa-api/handlers/manualevidence`, `tasks/A-009`, `docs/technical/api/manual-evidence-files.md`
- **Queued (23):** A-014, A-006, A-018, A-022, K-011, K-012, W-002, U-004, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: C-002 ★, A-010, W-004, W-020, C-007, K-002, W-021, A-017, W-022, A-005, A-020, A-016, A-015, W-017, W-019, A-011, A-021

### Step 38 — T+68.5h

- **Merge (1):** A-017
- **Start (1):**
  - **A-014** → slot 8 · S·4.5h · green ≈ T+73h · queued since T+61h · rank 86 · locks `cmd/qa-api/handlers/applicability`, `tasks/A-014`, `docs/technical/api/applicability-override-api-strategy-selections.md`
- **Queued (22):** A-006, A-018, A-022, K-011, K-012, W-002, U-004, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: C-002 ★, A-010, W-004, W-020, C-007, K-002, W-021, W-022, A-005, A-009, A-020, A-016, A-015, W-017, W-019, A-011, A-021

### Step 39 — T+69h

- **Merge (1):** A-020
- **Start (1):**
  - **A-006** → slot 12 · S·4.5h · green ≈ T+73.5h · queued since T+47h · rank 87 · locks `cmd/qa-api/handlers/library`, `tasks/A-006`, `docs/technical/api/library-api.md`
- **Queued (22):** A-018, A-022, K-011, K-012, W-002, U-004, U-012, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: C-002 ★, A-010, W-004, W-020, C-007, K-002, W-021, A-014, W-022, A-005, A-009, A-016, A-015, W-017, W-019, A-011, A-021

### Step 40 — T+69.5h

- **Merge (2):** A-005, A-015
- **Start (2):**
  - **A-018** → slot 10 · S·4.5h · green ≈ T+74h · queued since T+47h · rank 88 · locks `cmd/qa-api/handlers/voice`, `tasks/A-018`, `docs/technical/api/voice-api.md`
  - **A-022** → slot 14 · S·4.5h · green ≈ T+74h · queued since T+47h · rank 89 · locks `cmd/qa-api/handlers/datasets`, `tasks/A-022`, `docs/technical/api/datasets-custom-verifiers-api.md`
- **Queued (21):** K-011, K-012, W-002, U-004, U-009, U-012, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: C-002 ★, A-010, W-004, W-020, C-007, K-002, W-021, A-014, W-022, A-009, A-006, A-016, W-017, W-019, A-011, A-021

### Step 41 — T+70h

- **Merge (3):** W-004, A-011, A-021
- **Start (3):**
  - **K-011** → slot 3 · M·8h · green ≈ T+78h · queued since T+53.5h · rank 93 · locks `skills/redis-inject`, `skills/kafka-inject`, `skills/http-webhook-inject`, `skills/db-seed-and-query` +3
  - **K-012** → slot 17 · M·8h · green ≈ T+78h · queued since T+53.5h · rank 94 · locks `skills/cli-golden`, `skills/manual`, `skills/custom-verifier/authoring`, `skills/synthetic-data/authoring` +4
  - **W-002** → slot 18 · M·7.5h · green ≈ T+77.5h · queued since T+57.5h · rank 97 · locks `pkg/lib/bundle`, `pkg/lib/ledger`, `tasks/W-002`, `docs/technical/worker/runbundle-writer-ledger-recorder-events.md`
- **Queued (21):** W-023, U-013, U-004, U-009, U-012, U-014, K-010, A-003, A-019, A-001, K-005, K-007, K-008, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: C-002 ★, A-010, W-020, C-007, K-002, W-021, A-014, W-022, A-018, A-009, A-006, A-016, A-022, W-017, W-019

### Step 42 — T+70.5h

- **Merge (2):** C-002 ★, C-007
- **Start (2):**
  - **E-001 ★** → slot 1 · XL·16.5h · green ≈ T+87h · unblocked by C-002 · rank 63 · locks `tests/e2e/harness`, `tests/e2e/phaseab`, `Makefile.e2e`, `tasks/E-001` +1
  - **I-002** → slot 5 · L·12h · green ≈ T+82.5h · unblocked by C-007 · rank 78 · locks `cmd/qa-cli/serve`, `images/forge-qa`, `deploy/compose/all-in-one`, `Makefile.release` +3
- **Queued (23):** W-023, U-013, U-004, U-009, U-012, U-014, K-010, A-003, A-019, A-001, C-009, K-005, K-007, K-008, C-012, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: A-010, K-011, W-020, K-002, W-021, A-014, W-022, A-018, A-009, A-006, A-016, A-022, W-017, W-019, K-012, W-002

### Step 43 — T+71h

- **Merge (4):** W-019, W-017, A-016, A-009
- **Start (4):**
  - **W-023** → slot 11 · M·7.5h · green ≈ T+78.5h · queued since T+70h · rank 98 · locks `pkg/lib/approvals`, `tasks/W-023`, `docs/technical/worker/approvals-engine-handlers.md`
  - **U-013** → slot 13 · XL·17h · green ≈ T+88h · queued since T+70h · rank 99 · locks `apps/web/console/src/modules/setup-config`, `apps/web/console/src/routes/qa.setup.tsx`, `apps/web/console/src/routes/qa.config.index.tsx`, `apps/web/console/src/routes/qa.config.$tab.tsx` +5
  - **U-004** → slot 15 · XL·17h · green ≈ T+88h · queued since T+61.5h · rank 100 · locks `apps/web/console/src/modules/workbench`, `apps/web/console/src/routes/qa.tickets.new.tsx`, `apps/web/console/src/routes/qa.tickets.$ref.tsx`, `tasks/U-004` +4
  - **U-008** → slot 16 · XL·17h · green ≈ T+88h · unblocked by A-016 · rank 103 · locks `apps/web/console/src/modules/strategies-skills`, `apps/web/console/src/routes/qa.strategies.index.tsx`, `apps/web/console/src/routes/qa.strategies.$key.tsx`, `apps/web/console/src/routes/qa.strategies.proposals.tsx` +6
- **Queued (21):** U-009, U-012, U-014, K-010, A-003, A-019, V-008, A-001, C-009, K-005, K-007, K-008, C-012, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-001 ★, A-010, K-011, W-020, I-002, K-002, W-021, A-014, W-022, A-018, A-006, A-022, K-012, W-002

### Step 44 — T+73h

- **Merge (2):** A-010, A-014
- **Start (2):**
  - **U-005** → slot 2 · XL·17h · green ≈ T+90h · unblocked by A-014 · rank 101 · locks `apps/web/console/src/modules/run-detail`, `apps/web/console/src/routes/qa.runs.$id.index.tsx`, `apps/web/console/src/routes/qa.runs.$id.outputs.jira.tsx`, `apps/web/console/src/routes/qa.runs.$id.outputs.pr.tsx` +8
  - **U-009** → slot 8 · XL·17h · green ≈ T+90h · queued since T+69.5h · rank 104 · locks `apps/web/console/src/modules/memory-scout-areas`, `apps/web/console/src/routes/qa.memory.tsx`, `apps/web/console/src/routes/qa.scout.tsx`, `apps/web/console/src/routes/qa.areas.tsx` +7
- **Queued (22):** U-012, U-014, U-003, K-010, A-003, A-019, V-008, U-006, A-001, C-009, K-005, K-007, K-008, C-012, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-001 ★, K-011, W-020, I-002, K-002, W-021, W-022, A-018, W-023, A-006, U-013, A-022, U-004, U-008, K-012, W-002

### Step 45 — T+73.5h

- **Merge (1):** A-006
- **Start (1):**
  - **U-012** → slot 12 · XL·17h · green ≈ T+90.5h · queued since T+69h · rank 106 · locks `apps/web/console/src/modules/reports-audit`, `apps/web/console/src/routes/qa.reports.index.tsx`, `apps/web/console/src/routes/qa.reports.monthly.tsx`, `apps/web/console/src/routes/qa.reports.changelog.tsx` +8
- **Queued (21):** U-014, U-003, K-010, A-003, A-019, V-008, U-006, A-001, C-009, K-005, K-007, K-008, C-012, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-001 ★, U-005, K-011, W-020, I-002, K-002, W-021, U-009, W-022, A-018, W-023, U-013, A-022, U-004, U-008, K-012, W-002

### Step 46 — T+74h

- **Merge (2):** A-018, A-022
- **Start (2):**
  - **U-007** → slot 10 · XL·17h · green ≈ T+91h · unblocked by A-022 · rank 102 · locks `apps/web/console/src/modules/inventory-library-datasets`, `apps/web/console/src/routes/qa.inventory.tsx`, `apps/web/console/src/routes/qa.library.tsx`, `apps/web/console/src/routes/qa.datasets.tsx` +6
  - **U-010** → slot 14 · XL·17h · green ≈ T+91h · unblocked by A-018 · rank 105 · locks `apps/web/console/src/modules/voice-studio`, `apps/web/console/src/routes/qa.voice.index.tsx`, `apps/web/console/src/routes/qa.voice.$id.tsx`, `apps/web/console/src/routes/qa.voice.routes.tsx` +5
- **Queued (21):** U-014, U-003, K-010, A-003, A-019, V-008, U-006, A-001, C-009, K-005, K-007, K-008, C-012, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-001 ★, U-005, K-011, W-020, I-002, K-002, W-021, U-009, W-022, W-023, U-012, U-013, U-004, U-008, K-012, W-002

### Step 47 — T+77.5h

- **Merge (4):** W-020, W-021, W-022, W-002
- **Start (4):**
  - **U-014** → slot 4 · XL·17h · green ≈ T+94.5h · queued since T+70h · rank 107 · locks `apps/web/console/src/modules/approvals-clarifications-admin`, `apps/web/console/src/routes/qa.approvals.tsx`, `apps/web/console/src/routes/qa.clarifications.tsx`, `apps/web/console/src/routes/qa.steps.tsx` +8
  - **U-003** → slot 7 · XL·17h · green ≈ T+94.5h · queued since T+73h · rank 108 · locks `apps/web/console/src/modules/manual-qa`, `apps/web/console/src/routes/qa.queue.manual.index.tsx`, `apps/web/console/src/routes/qa.queue.manual.$id.tsx`, `tasks/U-003` +4
  - **K-010** → slot 9 · S·5h · green ≈ T+82.5h · queued since T+53.5h · rank 110 · locks `skills/observability-logs-metrics`, `tasks/K-010`, `docs/technical/skills/observability-logs-metrics-skill.md`, `docs/user/skills/observability-logs-metrics-skill.md`
  - **A-003** → slot 18 · S·4.5h · green ≈ T+82h · queued since T+47h · rank 111 · locks `cmd/qa-api/handlers/queue`, `cmd/qa-api/handlers/dashboard`, `tasks/A-003`, `docs/technical/api/work-queue-api-dashboard-counters.md`
- **Queued (17):** A-019, V-008, U-006, A-001, C-009, K-005, K-007, K-008, C-012, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-001 ★, U-005, K-011, I-002, K-002, U-009, U-007, W-023, U-012, U-013, U-010, U-004, U-008, K-012

### Step 48 — T+78h

- **Merge (3):** K-002, K-011, K-012
- **Start (3):**
  - **A-019** → slot 3 · S·4.5h · green ≈ T+82.5h · queued since T+47h · rank 112 · locks `cmd/qa-api/handlers/repo`, `tasks/A-019`, `docs/technical/api/repository-api.md`
  - **V-008** → slot 6 · XL·16.5h · green ≈ T+94.5h · queued since T+71h · rank 113 · locks `skills/twoway-voice-e2e`, `pkg/lib/stages/s06plan`, `pkg/lib/stages/s08author`, `pkg/lib/stages/s09execute` +3
  - **U-006** → slot 17 · L·12h · green ≈ T+90h · queued since T+73h · rank 117 · locks `apps/web/console/src/modules/plan-review`, `apps/web/console/src/routes/qa.runs.$id.plan.tsx`, `tasks/U-006`, `docs/technical/console/plan-review.md` +2
- **Queued (14):** A-001, C-009, K-005, K-007, K-008, C-012, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-001 ★, U-005, U-014, I-002, U-003, U-009, K-010, U-007, W-023, U-012, U-013, U-010, U-004, U-008, A-003

### Step 49 — T+78.5h

- **Merge (1):** W-023
- **Start (1):**
  - **A-001** → slot 11 · L·11.5h · green ≈ T+90h · queued since T+47h · rank 120 · locks `cmd/qa-api/handlers/projects`, `pkg/lib/projects`, `pkg/lib/audit`, `tasks/A-001` +1
- **Queued (13):** C-009, K-005, K-007, K-008, C-012, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-001 ★, U-005, A-019, U-014, I-002, V-008, U-003, U-009, K-010, U-007, U-012, U-013, U-010, U-004, U-008, U-006, A-003

### Step 50 — T+82h

- **Merge (1):** A-003
- **Start (1):**
  - **U-002** → slot 18 · L·12h · green ≈ T+94h · unblocked by A-003 · rank 116 · locks `apps/web/console/src/modules/dashboard-queue`, `apps/web/console/src/routes/qa.index.tsx`, `apps/web/console/src/routes/qa.queue.index.tsx`, `tasks/U-002` +4
- **Queued (13):** C-009, K-005, K-007, K-008, C-012, K-003, K-004, K-006, K-009, C-010, I-006, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-001 ★, U-005, A-019, U-014, I-002, V-008, U-003, U-009, K-010, U-007, A-001, U-012, U-013, U-010, U-004, U-008, U-006

### Step 51 — T+82.5h

- **Merge (3):** I-002, K-010, A-019
- **Start (3):**
  - **I-003** → slot 3 · L·12h · green ≈ T+94.5h · unblocked by I-002 · rank 115 · locks `scripts/install`, `install`, `deploy/systemd`, `deploy/cloud-init` +3
  - **U-011** → slot 5 · L·12h · green ≈ T+94.5h · unblocked by A-019 · rank 118 · locks `apps/web/console/src/modules/repo`, `apps/web/console/src/routes/qa.repo.index.tsx`, `apps/web/console/src/routes/qa.repo.prs.tsx`, `apps/web/console/src/routes/qa.repo.search.tsx` +4
  - **C-009** → slot 9 · S·5h · green ≈ T+87.5h · queued since T+70.5h · rank 121 · locks `pkg/lib/connectors/jira_rovo`, `pkg/lib/mcp`, `tasks/C-009`, `docs/technical/connectors/jira-rovo-mcp-tracker-connector.md` +1
- **Queued (14):** K-005, K-007, K-008, C-012, K-003, K-004, K-006, K-009, C-010, I-006, I-004, I-005, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-001 ★, U-005, U-014, V-008, U-003, U-009, U-007, A-001, U-012, U-013, U-010, U-004, U-008, U-006, U-002

### Step 52 — T+87h · CP3 Phase A/B proven

- **Merge (1):** E-001 ★
- **Checkpoint:** CP3 Phase A/B proven reached — 39 tickets behind it. `make check` on `Main`.
- **Start (1):**
  - **E-005 ★** → slot 1 · XL·16.5h · green ≈ T+103.5h · unblocked by E-001 · rank 119 · locks `tests/e2e/phasec`, `tasks/E-005`, `docs/technical/quality/e2e-phase-c.md`
- **Queued (14):** K-005, K-007, K-008, C-012, K-003, K-004, K-006, K-009, C-010, I-006, I-004, I-005, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: U-005, I-003, U-014, U-011, V-008, U-003, U-009, C-009, U-007, A-001, U-012, U-013, U-010, U-004, U-008, U-006, U-002

### Step 53 — T+87.5h

- **Merge (1):** C-009
- **Start (1):**
  - **K-005** → slot 9 · M·8h · green ≈ T+95.5h · queued since T+53.5h · rank 122 · locks `skills/openapi-schemathesis`, `skills/spectral-oasdiff`, `skills/pact-contract`, `tasks/K-005` +2
- **Queued (14):** K-007, K-008, C-012, K-003, K-004, K-006, K-009, C-010, F-001, I-006, I-004, I-005, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-005 ★, U-005, I-003, U-014, U-011, V-008, U-003, U-009, U-007, A-001, U-012, U-013, U-010, U-004, U-008, U-006, U-002

### Step 54 — T+88h

- **Merge (3):** U-013, U-004, U-008
- **Start (3):**
  - **K-007** → slot 13 · M·8h · green ≈ T+96h · queued since T+53.5h · rank 123 · locks `skills/zap-baseline`, `skills/sast-pack`, `tasks/K-007`, `docs/technical/skills/security-skills.md` +1
  - **K-008** → slot 15 · M·8h · green ≈ T+96h · queued since T+53.5h · rank 124 · locks `skills/axe-a11y`, `skills/lostpixel-visual`, `tasks/K-008`, `docs/technical/skills/accessibility-visual-skills.md` +1
  - **C-012** → slot 16 · M·8h · green ≈ T+96h · queued since T+70.5h · rank 125 · locks `pkg/lib/connectors/jira`, `tasks/C-012`, `docs/technical/connectors/jira-setup.md`, `docs/user/integrations/jira-setup.md`
- **Queued (11):** K-003, K-004, K-006, K-009, C-010, F-001, I-006, I-004, I-005, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-005 ★, U-005, I-003, U-014, U-011, V-008, U-003, U-009, K-005, U-007, A-001, U-012, U-010, U-006, U-002

### Step 55 — T+90h

- **Merge (4):** U-005, U-009, U-006, A-001
- **Start (4):**
  - **K-003** → slot 2 · S·5h · green ≈ T+95h · queued since T+53.5h · rank 126 · locks `skills/playwright-ui`, `tasks/K-003`, `docs/technical/skills/playwright-ui-skill.md`, `docs/user/skills/playwright-ui-skill.md`
  - **K-004** → slot 8 · S·5h · green ≈ T+95h · queued since T+53.5h · rank 127 · locks `skills/playwright-api`, `skills/python-api-pytest`, `tasks/K-004`, `docs/technical/skills/api-request-skills.md` +1
  - **K-006** → slot 11 · S·5h · green ≈ T+95h · queued since T+53.5h · rank 128 · locks `skills/k6-perf`, `tasks/K-006`, `docs/technical/skills/k6-perf-skill.md`, `docs/user/skills/k6-perf-skill.md`
  - **K-009** → slot 17 · S·5h · green ≈ T+95h · queued since T+53.5h · rank 129 · locks `skills/promptfoo-ai`, `tasks/K-009`, `docs/technical/skills/promptfoo-ai-skill.md`, `docs/user/skills/promptfoo-ai-skill.md`
- **Queued (7):** C-010, F-001, I-006, I-004, I-005, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-005 ★, I-003, U-014, U-011, V-008, U-003, K-005, U-007, U-012, K-007, U-010, K-008, C-012, U-002

### Step 56 — T+90.5h

- **Merge (1):** U-012
- **Start (1):**
  - **C-010** → slot 12 · S·4.5h · green ≈ T+95h · queued since T+50.5h · rank 130 · locks `pkg/lib/repo`, `tasks/C-010`, `docs/technical/connectors/repository-service.md`
- **Queued (6):** F-001, I-006, I-004, I-005, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-005 ★, K-003, I-003, U-014, U-011, V-008, U-003, K-004, K-005, U-007, K-006, K-007, U-010, K-008, C-012, K-009, U-002

### Step 57 — T+91h

- **Merge (2):** U-007, U-010
- **Start (2):**
  - **F-001** → slot 10 · M·7.5h · green ≈ T+98.5h · queued since T+87.5h · rank 131 · locks `pkg/lib/sandbox/forge`, `pkg/lib/evidence/forge`, `pkg/lib/policy/forge`, `pkg/lib/harness/forge` +3
  - **I-006** → slot 14 · M·8h · green ≈ T+99h · queued since T+66.5h · rank 139 · locks `cmd/qa-cli/ci`, `deploy/ci`, `examples/ci`, `tasks/I-006` +2
- **Queued (4):** I-004, I-005, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-005 ★, K-003, I-003, U-014, U-011, V-008, U-003, K-004, K-005, K-006, C-010, K-007, K-008, C-012, K-009, U-002

### Step 58 — T+94h

- **Merge (1):** U-002
- **Start (1):**
  - **I-004** → slot 18 · M·8h · green ≈ T+102h · queued since T+82.5h · rank 140 · locks `deploy/helm/forge-qa`, `pkg/lib/sandbox/k8sjob`, `tasks/I-004`, `docs/technical/install/helm-chart-k8s-job-sandbox.md` +1
- **Queued (3):** I-005, V-009, W-032
- **In flight: 18 of 18** · free slots 0 · still running: E-005 ★, K-003, I-003, U-014, U-011, V-008, U-003, K-004, K-005, F-001, K-006, C-010, K-007, I-006, K-008, C-012, K-009

### Step 59 — T+94.5h · CP4 Console

- **Merge (5):** U-014, U-003, V-008, I-003, U-011
- **Checkpoint:** CP4 Console reached — 55 tickets behind it. `make check` on `Main`.
- **Start (4):**
  - **E-003** → slot 3 · XL·16.5h · green ≈ T+111h · unblocked by I-003 · rank 133 · locks `docs/user/getting-started`, `docs/user/concepts`, `docs/user/guides`, `docs/user/release-notes.md` +10
  - **I-005** → slot 4 · M·8h · green ≈ T+102.5h · queued since T+82.5h · rank 141 · locks `deploy/terraform/gcp`, `tasks/I-005`, `docs/technical/install/gcp-terraform.md`, `docs/user/install/gcp-terraform.md`
  - **V-009** → slot 5 · M·7.5h · green ≈ T+102h · queued since T+50.5h · rank 143 · locks `pkg/lib/voice/promote`, `templates/voice/route-request.md.tmpl`, `templates/voice/suite-row.md.tmpl`, `tasks/V-009` +1
  - **W-032** → slot 6 · M·7.5h · green ≈ T+102h · queued since T+59.5h · rank 144 · locks `tools/qa-eval`, `evals`, `tasks/W-032`, `docs/technical/worker/golden-eval-framework-stage-prompts.md`
- **In flight: 17 of 18** · free slots 1 · still running: E-005 ★, K-003, K-004, K-005, F-001, K-006, C-010, K-007, I-006, K-008, C-012, K-009, I-004

### Step 60 — T+95h

- **Merge (5):** K-003, K-004, K-006, K-009, C-010
- **Start:** nothing — no ticket is ready.
- **In flight: 12 of 18** · free slots 6 · still running: E-005 ★, E-003, I-005, V-009, W-032, K-005, F-001, K-007, I-006, K-008, C-012, I-004

### Step 61 — T+95.5h

- **Merge (1):** K-005
- **Start:** nothing — no ticket is ready.
- **In flight: 11 of 18** · free slots 7 · still running: E-005 ★, E-003, I-005, V-009, W-032, F-001, K-007, I-006, K-008, C-012, I-004

### Step 62 — T+96h

- **Merge (3):** K-007, K-008, C-012
- **Start (1):**
  - **E-006** → slot 2 · XL·16.5h · green ≈ T+112.5h · unblocked by K-007, K-008, C-012 · rank 134 · locks `tests/e2e/surfaces`, `tasks/E-006`, `docs/technical/quality/e2e-surfaces.md`
- **In flight: 9 of 18** · free slots 9 · still running: E-005 ★, E-003, I-005, V-009, W-032, F-001, I-006, I-004

### Step 63 — T+98.5h

- **Merge (1):** F-001
- **Start (1):**
  - **F-002** → slot 7 · M·8h · green ≈ T+106.5h · unblocked by F-001 · rank 135 · locks `cmd/qa-forge-worker`, `pkg/forge`, `apps/web/console/src/mount`, `tasks/F-002` +2
- **In flight: 9 of 18** · free slots 9 · still running: E-005 ★, E-006, E-003, I-005, V-009, W-032, I-006, I-004

### Step 64 — T+99h

- **Merge (1):** I-006
- **Start:** nothing — no ticket is ready.
- **In flight: 8 of 18** · free slots 10 · still running: E-005 ★, E-006, E-003, I-005, V-009, W-032, F-002, I-004

### Step 65 — T+102h

- **Merge (3):** I-004, V-009, W-032
- **Start:** nothing — no ticket is ready.
- **In flight: 5 of 18** · free slots 13 · still running: E-005 ★, E-006, E-003, I-005, F-002

### Step 66 — T+102.5h

- **Merge (1):** I-005
- **Start:** nothing — no ticket is ready.
- **In flight: 4 of 18** · free slots 14 · still running: E-005 ★, E-006, E-003, F-002

### Step 67 — T+103.5h · CP5 Phase C proven

- **Merge (1):** E-005 ★
- **Checkpoint:** CP5 Phase C proven reached — 74 tickets behind it. `make check` on `Main`.
- **Start (3):**
  - **E-002 ★** → slot 1 · L·11.5h · green ≈ T+115h · unblocked by E-005 · rank 137 · locks `tests/security`, `docs/technical/security`, `tasks/E-002`, `docs/technical/quality/security-hardening.md`
  - **E-004 ★** → slot 4 · L·11.5h · green ≈ T+115h · unblocked by E-005 · rank 138 · locks `tests/perf`, `tests/load-worker`, `db/migrations/011_perf.sql`, `tasks/E-004` +1
  - **I-007** → slot 5 · M·8h · green ≈ T+111.5h · unblocked by E-005 · rank 142 · locks `scripts/system-works.sh`, `cmd/qa-cli/doctor`, `ci/install-e2e`, `tasks/I-007` +2
- **In flight: 6 of 18** · free slots 12 · still running: E-006, E-003, F-002

### Step 68 — T+106.5h

- **Merge (1):** F-002
- **Start (1):**
  - **F-003** → slot 6 · S·4.5h · green ≈ T+111h · unblocked by F-002 · rank 145 · locks `tests/parity`, `tasks/F-003`, `docs/technical/forge/parity-suite.md`
- **In flight: 6 of 18** · free slots 12 · still running: E-002 ★, E-006, E-003, E-004 ★, I-007

### Step 69 — T+111h

- **Merge (2):** E-003, F-003
- **Start:** nothing — no ticket is ready.
- **In flight: 4 of 18** · free slots 14 · still running: E-002 ★, E-006, E-004 ★, I-007

### Step 70 — T+111.5h

- **Merge (1):** I-007
- **Start:** nothing — no ticket is ready.
- **In flight: 3 of 18** · free slots 15 · still running: E-002 ★, E-006, E-004 ★

### Step 71 — T+112.5h · CP6 Surfaces and install proven

- **Merge (1):** E-006
- **Checkpoint:** CP6 Surfaces and install proven reached — 131 tickets behind it. `make check` on `Main`.
- **Start:** nothing — no ticket is ready.
- **In flight: 2 of 18** · free slots 16 · still running: E-002 ★, E-004 ★

### Step 72 — T+115h · CP7 Done

- **Merge (2):** E-002 ★, E-004 ★
- **Checkpoint:** CP7 Done reached — 145 tickets behind it. `make check` on `Main`.
- **Start:** nothing — no ticket is ready.
- **In flight: 0.** Build complete.

## Slot sequences

What each slot runs, in order, with start → merge. For the picture only: the orchestrator assigns the lowest free slot.

- **Slot 1** (9 tickets, 115h busy): P-001 ★ (0–7.5) → P-003 ★ (7.5–19) → P-007 ★ (19–30.5) → P-008 ★ (30.5–47) → A-004 ★ (47–58.5) → C-002 ★ (58.5–70.5) → E-001 ★ (70.5–87) → E-005 ★ (87–103.5) → E-002 ★ (103.5–115)
- **Slot 2** (10 tickets, 104h busy): P-006 (7.5–15) → K-013 (15–31.5) → V-005 (31.5–43) → C-006 (43–50.5) → A-012 (50.5–58) → A-008 (58–65.5) → A-010 (65.5–73) → U-005 (73–90) → K-003 (90–95) → E-006 (96–112.5)
- **Slot 3** (9 tickets, 103.5h busy): P-004 (7.5–19) → P-018 (19–30.5) → W-001 (30.5–47) → A-023 (47–58.5) → W-004 (58.5–70) → K-011 (70–78) → A-019 (78–82.5) → I-003 (82.5–94.5) → E-003 (94.5–111)
- **Slot 4** (9 tickets, 106.5h busy): U-020 (7.5–19) → P-010 (19–30.5) → P-014 (30.5–42) → K-001 (42–53.5) → W-007 (53.5–61) → W-020 (61–77.5) → U-014 (77.5–94.5) → I-005 (94.5–102.5) → E-004 ★ (103.5–115)
- **Slot 5** (10 tickets, 98.5h busy): P-002 (7.5–15) → U-018 (19–26.5) → U-016 (26.5–34) → U-019 (34–41.5) → U-001 (41.5–58.5) → C-007 (58.5–70.5) → I-002 (70.5–82.5) → U-011 (82.5–94.5) → V-009 (94.5–102) → I-007 (103.5–111.5)
- **Slot 6** (9 tickets, 99h busy): P-019 (7.5–19) → U-015 (19–35.5) → V-002 (35.5–43) → P-013 (43–54.5) → W-014 (54.5–66) → K-002 (66–78) → V-008 (78–94.5) → W-032 (94.5–102) → F-003 (106.5–111)
- **Slot 7** (7 tickets, 79.5h busy): P-005 (19–26.5) → W-018 (30.5–47) → W-013 (47–54.5) → W-010 (54.5–66) → W-021 (66–77.5) → U-003 (77.5–94.5) → F-002 (98.5–106.5)
- **Slot 8** (7 tickets, 64.5h busy): P-017 (30.5–42) → W-025 (42–49.5) → P-015 (49.5–61) → A-017 (61–68.5) → A-014 (68.5–73) → U-009 (73–90) → K-004 (90–95)
- **Slot 9** (7 tickets, 65h busy): W-011 (30.5–42) → U-017 (42–58.5) → W-003 (58.5–66) → W-022 (66–77.5) → K-010 (77.5–82.5) → C-009 (82.5–87.5) → K-005 (87.5–95.5)
- **Slot 10** (9 tickets, 68h busy): C-001 (30.5–38) → V-006 (38–42.5) → W-030 (42.5–50) → P-012 (50–57.5) → W-008 (57.5–62) → A-005 (62–69.5) → A-018 (69.5–74) → U-007 (74–91) → F-001 (91–98.5)
- **Slot 11** (8 tickets, 60.5h busy): C-008 (30.5–35.5) → V-003 (35.5–43) → W-009 (47–54.5) → I-001 (54.5–66.5) → A-009 (66.5–71) → W-023 (71–78.5) → A-001 (78.5–90) → K-006 (90–95)
- **Slot 12** (8 tickets, 64.5h busy): W-024 (30.5–42) → W-029 (42–49.5) → P-011 (49.5–57) → A-013 (57–61.5) → A-020 (61.5–69) → A-006 (69–73.5) → U-012 (73.5–90.5) → C-010 (90.5–95)
- **Slot 13** (6 tickets, 64.5h busy): P-016 (30.5–38) → C-003 (38–46) → A-002 (47–63.5) → A-016 (63.5–71) → U-013 (71–88) → K-007 (88–96)
- **Slot 14** (8 tickets, 67.5h busy): W-012 (30.5–38) → C-004 (38–46) → A-024 (47–54.5) → W-016 (54.5–62) → A-015 (62–69.5) → A-022 (69.5–74) → U-010 (74–91) → I-006 (91–99)
- **Slot 15** (7 tickets, 64h busy): W-027 (30.5–38) → C-011 (38–45.5) → P-009 (47–52) → W-005 (52–59.5) → W-017 (59.5–71) → U-004 (71–88) → K-008 (88–96)
- **Slot 16** (6 tickets, 64.5h busy): V-001 (30.5–38.5) → W-026 (38.5–46) → A-007 (47–54.5) → W-019 (54.5–71) → U-008 (71–88) → C-012 (88–96)
- **Slot 17** (7 tickets, 61h busy): V-007 (30.5–38.5) → C-005 (38.5–43.5) → W-006 (47–58.5) → A-011 (58.5–70) → K-012 (70–78) → U-006 (78–90) → K-009 (90–95)
- **Slot 18** (9 tickets, 71.5h busy): W-028 (30.5–35) → V-004 (35–42.5) → W-031 (42.5–47) → W-015 (47–58.5) → A-021 (58.5–70) → W-002 (70–77.5) → A-003 (77.5–82) → U-002 (82–94) → I-004 (94–102)

## Trigger table — every ticket

Sorted by expected start. **Starts when** = the blockers that must be merged. **Unlocks** = tickets that name this one as a blocker. **Waited** = estimate-hours spent ready but queued for a slot.

| Ticket | Rank | Lane | Size | Slot | Start | Merge | Waited | Starts when merged | Unlocks | CP |
|---|---|---|---|---|---|---|---|---|---|---|
| P-001 ★ | 1 | Platform | M·7.5h | 1 | T+0h | T+7.5h | — | — | P-003, P-006, P-004, U-020, P-002, P-019 | CP0 |
| P-003 ★ | 2 | Platform | L·11.5h | 1 | T+7.5h | T+19h | — | P-001 | P-007, P-018, P-010 | CP1 |
| P-006 | 3 | Platform | M·7.5h | 2 | T+7.5h | T+15h | — | P-001 | P-007 | CP1 |
| P-004 | 4 | Platform | L·11.5h | 3 | T+7.5h | T+19h | — | P-001 | P-010, P-008, P-005, P-017, P-016 | CP2 |
| U-020 | 8 | Console | L·11.5h | 4 | T+7.5h | T+19h | — | P-001 | U-018, U-015, U-016 | CP4 |
| P-002 | 17 | Platform | M·7.5h | 5 | T+7.5h | T+15h | — | P-001 | K-013 | CP2 |
| P-019 | 136 | Platform | L·11.5h | 6 | T+7.5h | T+19h | — | P-001 | — | CP2 |
| K-013 | 26 | Skills | XL·16.5h | 2 | T+15h | T+31.5h | — | P-002 | V-005, I-002, K-002, K-011, K-005, K-007, K-008, K-003, K-004, K-006, K-009 | CP5 |
| P-007 ★ | 5 | Platform | L·11.5h | 1 | T+19h | T+30.5h | — | P-003, P-006 | P-008, W-001, P-014, C-001, W-024, W-027, W-028, C-011, W-026, P-013 | CP1 |
| P-018 | 6 | Platform | L·11.5h | 3 | T+19h | T+30.5h | — | P-003 | W-001, W-018, A-004, P-017, W-011, C-001, A-023, A-002, C-008, A-007, W-024, P-012, P-016, A-012, W-012, W-027, A-013, A-011, V-005, A-020, V-001, V-007, A-005, A-015, A-016, W-028, V-004, V-002, V-003, A-006, A-018, A-022, V-006, C-011, W-026, A-019, A-001, P-013 | CP1 |
| P-010 | 7 | Platform | L·11.5h | 4 | T+19h | T+30.5h | — | P-003, P-004 | W-001, A-023, A-002, C-008, A-007, P-015, P-013 | CP2 |
| U-018 | 11 | Console | M·7.5h | 5 | T+19h | T+26.5h | — | U-020 | U-016, U-001, U-017 | CP4 |
| U-015 | 13 | Console | XL·16.5h | 6 | T+19h | T+35.5h | — | U-020 | U-001, E-006 | CP4 |
| P-005 | 15 | Platform | M·7.5h | 7 | T+19h | T+26.5h | — | P-004 | C-001 | CP2 |
| U-016 | 14 | Console | M·7.5h | 5 | T+26.5h | T+34h | — | U-020, U-018 | U-019, U-001, U-017 | CP4 |
| P-008 ★ | 9 | Platform | XL·16.5h | 1 | T+30.5h | T+47h | — | P-004, P-007 | A-004, A-023, A-002, A-024, P-009, A-007, P-015, P-011, P-012, A-012, A-013, A-011, A-017, A-020, A-005, A-015, A-016, A-014, A-006, A-018, A-022, A-003, A-019, A-001 | CP2 |
| W-001 | 10 | Worker | XL·16.5h | 3 | T+30.5h | T+47h | — | P-007, P-010, P-018 | W-013, W-009, W-006, W-015, W-004, W-005, W-007, W-016, W-003, W-019, W-008, W-017, W-020, I-002, W-021, W-022, W-023, F-002 | CP3 |
| P-014 | 12 | Platform | L·11.5h | 4 | T+30.5h | T+42h | — | P-007 | A-004, A-023, A-021, E-001, K-002, V-008 | CP2 |
| W-018 | 16 | Worker | XL·16.5h | 7 | T+30.5h | T+47h | — | P-018 | I-001, W-017 | CP5 |
| P-017 | 19 | Platform | L·11.5h | 8 | T+30.5h | T+42h | — | P-004, P-018 | K-001, W-025, E-001, W-029, W-030, W-031, V-008, F-001, I-004 | CP2 |
| W-011 | 20 | Worker | L·11.5h | 9 | T+30.5h | T+42h | — | P-018 | W-010 | CP3 |
| C-001 | 22 | Connectors | M·7.5h | 10 | T+30.5h | T+38h | — | P-005, P-007, P-018 | C-002, C-007, A-021, C-003, C-004, C-005, C-006 | CP3 |
| C-008 | 30 | Connectors | S·5h | 11 | T+30.5h | T+35.5h | — | P-010, P-018 | C-007 | CP5 |
| W-024 | 36 | Worker | L·11.5h | 12 | T+30.5h | T+42h | — | P-007, P-018 | E-001 | CP3 |
| P-016 | 46 | Platform | M·7.5h | 13 | T+30.5h | T+38h | — | P-004, P-018 | E-001, C-010, F-001 | CP2 |
| W-012 | 49 | Worker | M·7.5h | 14 | T+30.5h | T+38h | — | P-018 | E-001 | CP3 |
| W-027 | 50 | Worker | M·7.5h | 15 | T+30.5h | T+38h | — | P-007, P-018 | E-001 | CP3 |
| V-001 | 70 | Voice | M·8h | 16 | T+30.5h | T+38.5h | — | P-018 | V-008 | CP6 |
| V-007 | 71 | Voice | M·8h | 17 | T+30.5h | T+38.5h | — | P-018 | V-008 | CP6 |
| W-028 | 75 | Worker | S·4.5h | 18 | T+30.5h | T+35h | — | P-007, P-018 | K-011, K-012 | CP5 |
| V-005 | 65 | Voice | L·11.5h | 2 | T+31.5h | T+43h | — | P-018, K-013 | V-008 | CP6 |
| U-019 | 21 | Console | M·7.5h | 5 | T+34h | T+41.5h | — | U-016 | U-001, U-017 | CP4 |
| V-004 | 79 | Voice | M·7.5h | 18 | T+35h | T+42.5h | 4.5 | P-018 | V-008, V-009 | CP6 |
| V-002 | 80 | Voice | M·7.5h | 6 | T+35.5h | T+43h | 5 | P-018 | V-008 | CP6 |
| V-003 | 81 | Voice | M·7.5h | 11 | T+35.5h | T+43h | 5 | P-018 | V-008 | CP6 |
| V-006 | 90 | Voice | S·4.5h | 10 | T+38h | T+42.5h | 7.5 | P-018 | V-008 | CP6 |
| C-003 | 91 | Connectors | M·8h | 13 | T+38h | T+46h | — | C-001 | E-005, I-006 | CP5 |
| C-004 | 92 | Connectors | M·8h | 14 | T+38h | T+46h | — | C-001 | E-005, I-006 | CP5 |
| C-011 | 95 | Connectors | M·7.5h | 15 | T+38h | T+45.5h | 7.5 | P-007, P-018 | E-005 | CP5 |
| W-026 | 96 | Worker | M·7.5h | 16 | T+38.5h | T+46h | 8 | P-018, P-007 | E-005 | CP5 |
| C-005 | 109 | Connectors | S·5h | 17 | T+38.5h | T+43.5h | 0.5 | C-001 | E-005, I-006 | CP5 |
| U-001 | 29 | Console | XL·17h | 5 | T+41.5h | T+58.5h | — | U-015, U-016, U-018, U-019 | I-002, U-013, U-004, U-005, U-007, U-008, U-009, U-010, U-012, U-014, U-003, U-002, U-006, U-011, F-002 | CP4 |
| K-001 | 33 | Skills | L·11.5h | 4 | T+42h | T+53.5h | — | P-017 | E-001, K-002, K-011, K-012, K-010, V-008, K-005, K-007, K-008, K-003, K-004, K-006, K-009 | CP3 |
| W-025 | 53 | Worker | M·7.5h | 8 | T+42h | T+49.5h | — | P-017 | E-001 | CP3 |
| U-017 | 55 | Console | XL·16.5h | 9 | T+42h | T+58.5h | 0.5 | U-016, U-018, U-019 | U-013, U-004, U-005, U-007, U-008, U-009, U-010, U-012, U-014, U-003, U-002, U-006, U-011 | CP4 |
| W-029 | 66 | Worker | M·7.5h | 12 | T+42h | T+49.5h | — | P-017 | K-012, K-003 | CP5 |
| W-030 | 76 | Worker | M·7.5h | 10 | T+42.5h | T+50h | 0.5 | P-017 | K-010, E-005 | CP5 |
| W-031 | 77 | Worker | S·4.5h | 18 | T+42.5h | T+47h | 0.5 | P-017 | K-012, E-005 | CP5 |
| C-006 | 114 | Connectors | M·7.5h | 2 | T+43h | T+50.5h | 5 | C-001 | C-010, V-009 | CP6 |
| P-013 | 132 | Platform | L·11.5h | 6 | T+43h | T+54.5h | 12.5 | P-007, P-010, P-018 | W-032 | CP2 |
| A-004 ★ | 18 | API | L·11.5h | 1 | T+47h | T+58.5h | — | P-008, P-018, P-014 | C-002, W-004, W-003, E-001, U-004 | CP3 |
| A-023 | 23 | API | L·11.5h | 3 | T+47h | T+58.5h | — | P-008, P-010, P-018, P-014 | C-007, E-005 | CP5 |
| W-013 | 24 | Worker | M·7.5h | 7 | T+47h | T+54.5h | — | W-001 | W-014 | CP3 |
| W-009 | 25 | Worker | M·7.5h | 11 | T+47h | T+54.5h | — | W-001 | W-010 | CP3 |
| A-002 | 27 | API | XL·16.5h | 13 | T+47h | T+63.5h | — | P-008, P-010, P-018 | E-001, W-022 | CP3 |
| A-024 | 28 | API | M·7.5h | 14 | T+47h | T+54.5h | — | P-008 | I-001 | CP6 |
| P-009 | 31 | Platform | S·5h | 15 | T+47h | T+52h | — | P-008 | I-001, U-013 | CP2 |
| A-007 | 34 | API | M·7.5h | 16 | T+47h | T+54.5h | — | P-008, P-010, P-018 | A-008, E-005 | CP4 |
| W-006 | 37 | Worker | L·11.5h | 17 | T+47h | T+58.5h | — | W-001 | E-001 | CP3 |
| W-015 | 38 | Worker | L·11.5h | 18 | T+47h | T+58.5h | — | W-001 | E-001 | CP3 |
| P-015 | 41 | Platform | L·11.5h | 8 | T+49.5h | T+61h | 2.5 | P-008, P-010 | A-017, A-016, A-014, U-013, C-012 | CP2 |
| P-011 | 44 | Platform | M·7.5h | 12 | T+49.5h | T+57h | 2.5 | P-008 | A-021 | CP2 |
| P-012 | 45 | Platform | M·7.5h | 10 | T+50h | T+57.5h | 3 | P-008, P-018 | E-001, A-020, A-009, W-002, F-001 | CP2 |
| A-012 | 47 | API | M·7.5h | 2 | T+50.5h | T+58h | 3.5 | P-008, P-018 | E-001, U-004, U-014 | CP3 |
| W-005 | 48 | Worker | M·7.5h | 15 | T+52h | T+59.5h | 5 | W-001 | E-001, W-032 | CP3 |
| W-007 | 51 | Worker | M·7.5h | 4 | T+53.5h | T+61h | 6.5 | W-001 | E-001 | CP3 |
| W-014 | 35 | Worker | L·11.5h | 6 | T+54.5h | T+66h | — | W-013 | E-001, V-008 | CP3 |
| W-010 | 40 | Worker | L·11.5h | 7 | T+54.5h | T+66h | — | W-009, W-011 | E-001 | CP3 |
| I-001 | 43 | Install | L·12h | 11 | T+54.5h | T+66.5h | — | A-024, P-009, W-018 | I-002, E-003, I-006 | CP6 |
| W-016 | 52 | Worker | M·7.5h | 14 | T+54.5h | T+62h | 7.5 | W-001 | E-001 | CP3 |
| W-019 | 56 | Worker | XL·16.5h | 16 | T+54.5h | T+71h | 7.5 | W-001 | V-008, E-005 | CP5 |
| A-013 | 57 | API | S·4.5h | 12 | T+57h | T+61.5h | 10 | P-008, P-018 | E-001, U-004, U-014 | CP3 |
| W-008 | 58 | Worker | S·4.5h | 10 | T+57.5h | T+62h | 10.5 | W-001 | E-001 | CP3 |
| A-008 | 59 | API | M·7.5h | 2 | T+58h | T+65.5h | 3.5 | A-007 | A-010, A-009, E-006 | CP4 |
| C-002 ★ | 32 | Connectors | L·12h | 1 | T+58.5h | T+70.5h | — | C-001, A-004 | E-001, C-009, C-012 | CP3 |
| W-004 | 39 | Worker | L·11.5h | 3 | T+58.5h | T+70h | — | W-001, A-004 | E-001 | CP3 |
| C-007 | 42 | Connectors | L·12h | 5 | T+58.5h | T+70.5h | — | C-001, C-008, A-023 | I-002, E-005 | CP5 |
| W-003 | 54 | Worker | M·7.5h | 9 | T+58.5h | T+66h | — | W-001, A-004 | E-001 | CP3 |
| A-011 | 60 | API | L·11.5h | 17 | T+58.5h | T+70h | 11.5 | P-008, P-018 | W-023, U-014, U-006 | CP4 |
| A-021 | 61 | API | L·11.5h | 18 | T+58.5h | T+70h | 1.5 | P-011, C-001, P-014 | U-013, E-006 | CP4 |
| W-017 | 62 | Worker | L·11.5h | 15 | T+59.5h | T+71h | 12.5 | W-001, W-018 | V-008, E-005, F-001 | CP5 |
| W-020 | 64 | Worker | XL·16.5h | 4 | T+61h | T+77.5h | 14 | W-001 | E-005 | CP5 |
| A-017 | 67 | API | M·7.5h | 8 | T+61h | T+68.5h | — | P-008, P-015 | U-007, U-009, E-005 | CP4 |
| A-020 | 68 | API | M·7.5h | 12 | T+61.5h | T+69h | 4 | P-008, P-012, P-018 | U-005, U-012, E-005 | CP4 |
| A-005 | 72 | API | M·7.5h | 10 | T+62h | T+69.5h | 15 | P-008, P-018 | U-008, E-006 | CP4 |
| A-015 | 73 | API | M·7.5h | 14 | T+62h | T+69.5h | 15 | P-008, P-018 | U-009, E-006 | CP4 |
| A-016 | 74 | API | M·7.5h | 13 | T+63.5h | T+71h | 2.5 | P-008, P-015, P-018 | U-008, E-006 | CP4 |
| A-010 | 69 | API | M·7.5h | 2 | T+65.5h | T+73h | — | A-008 | U-003, E-005 | CP4 |
| K-002 | 82 | Skills | L·12h | 6 | T+66h | T+78h | 12.5 | K-001, K-013, P-014 | E-005 | CP5 |
| W-021 | 83 | Worker | L·11.5h | 7 | T+66h | T+77.5h | 19 | W-001 | E-005 | CP5 |
| W-022 | 84 | Worker | L·11.5h | 9 | T+66h | T+77.5h | 2.5 | W-001, A-002 | E-005 | CP5 |
| A-009 | 85 | API | S·4.5h | 11 | T+66.5h | T+71h | 1 | A-008, P-012 | U-003, E-005 | CP4 |
| A-014 | 86 | API | S·4.5h | 8 | T+68.5h | T+73h | 7.5 | P-008, P-015 | U-005, U-006 | CP4 |
| A-006 | 87 | API | S·4.5h | 12 | T+69h | T+73.5h | 22 | P-008, P-018 | U-007, E-006 | CP4 |
| A-018 | 88 | API | S·4.5h | 10 | T+69.5h | T+74h | 22.5 | P-008, P-018 | U-010, E-006 | CP4 |
| A-022 | 89 | API | S·4.5h | 14 | T+69.5h | T+74h | 22.5 | P-008, P-018 | U-007, E-006 | CP4 |
| K-011 | 93 | Skills | M·8h | 3 | T+70h | T+78h | 16.5 | K-001, K-013, W-028 | E-005 | CP5 |
| K-012 | 94 | Skills | M·8h | 17 | T+70h | T+78h | 16.5 | K-001, W-028, W-029, W-031 | E-005 | CP5 |
| W-002 | 97 | Worker | M·7.5h | 18 | T+70h | T+77.5h | 12.5 | P-012 | E-005 | CP5 |
| E-001 ★ | 63 | Quality | XL·16.5h | 1 | T+70.5h | T+87h | — | P-012, P-016, P-017, W-003, W-004, W-005, W-006, W-007, W-008, W-010, W-012, W-014, W-015, W-016, W-024, W-025, W-027, A-002, A-004, A-012, A-013, C-002, P-014, K-001 | E-005, E-006 | CP3 |
| I-002 | 78 | Install | L·12h | 5 | T+70.5h | T+82.5h | — | I-001, C-007, K-013, U-001, W-001 | I-003, E-006, I-004, I-005 | CP6 |
| W-023 | 98 | Worker | M·7.5h | 11 | T+71h | T+78.5h | 1 | A-011, W-001 | E-005 | CP5 |
| U-013 | 99 | Console | XL·17h | 13 | T+71h | T+88h | 1 | U-017, U-001, A-021, P-015, P-009 | E-003, E-006 | CP4 |
| U-004 | 100 | Console | XL·17h | 15 | T+71h | T+88h | 9.5 | U-017, U-001, A-004, A-012, A-013 | E-006 | CP4 |
| U-008 | 103 | Console | XL·17h | 16 | T+71h | T+88h | — | U-017, U-001, A-016, A-005 | E-006 | CP4 |
| U-005 | 101 | Console | XL·17h | 2 | T+73h | T+90h | — | U-017, U-001, A-020, A-014 | E-006 | CP4 |
| U-009 | 104 | Console | XL·17h | 8 | T+73h | T+90h | 3.5 | U-017, U-001, A-015, A-017 | E-006 | CP4 |
| U-012 | 106 | Console | XL·17h | 12 | T+73.5h | T+90.5h | 4.5 | U-017, U-001, A-020 | E-006 | CP4 |
| U-007 | 102 | Console | XL·17h | 10 | T+74h | T+91h | — | U-017, U-001, A-017, A-006, A-022 | E-006 | CP4 |
| U-010 | 105 | Console | XL·17h | 14 | T+74h | T+91h | — | U-017, U-001, A-018 | E-006 | CP4 |
| U-014 | 107 | Console | XL·17h | 4 | T+77.5h | T+94.5h | 7.5 | U-017, U-001, A-011, A-013, A-012 | E-006 | CP4 |
| U-003 | 108 | Console | XL·17h | 7 | T+77.5h | T+94.5h | 4.5 | U-017, U-001, A-010, A-009 | E-006 | CP4 |
| K-010 | 110 | Skills | S·5h | 9 | T+77.5h | T+82.5h | 24 | K-001, W-030 | E-005 | CP5 |
| A-003 | 111 | API | S·4.5h | 18 | T+77.5h | T+82h | 30.5 | P-008 | U-002 | CP4 |
| A-019 | 112 | API | S·4.5h | 3 | T+78h | T+82.5h | 31 | P-008, P-018 | U-011, E-006 | CP4 |
| V-008 | 113 | Voice | XL·16.5h | 6 | T+78h | T+94.5h | 7 | P-014, P-017, V-001, V-002, V-003, V-004, V-005, V-006, V-007, W-014, W-017, W-019, K-001 | E-006, F-003 | CP6 |
| U-006 | 117 | Console | L·12h | 17 | T+78h | T+90h | 5 | U-017, U-001, A-011, A-014 | E-006 | CP4 |
| A-001 | 120 | API | L·11.5h | 11 | T+78.5h | T+90h | 31.5 | P-008, P-018 | E-006 | CP6 |
| U-002 | 116 | Console | L·12h | 18 | T+82h | T+94h | — | U-017, U-001, A-003 | E-006 | CP4 |
| I-003 | 115 | Install | L·12h | 3 | T+82.5h | T+94.5h | — | I-002 | E-003, I-007 | CP6 |
| U-011 | 118 | Console | L·12h | 5 | T+82.5h | T+94.5h | — | U-017, U-001, A-019 | E-006 | CP4 |
| C-009 | 121 | Connectors | S·5h | 9 | T+82.5h | T+87.5h | 12 | C-002 | F-001 | CP7 |
| E-005 ★ | 119 | Quality | XL·16.5h | 1 | T+87h | T+103.5h | — | E-001, W-017, W-019, W-020, W-021, W-022, W-023, W-026, W-030, W-031, K-002, K-010, K-011, K-012, C-003, C-004, C-005, C-007, A-007, A-009, A-010, A-017, A-023, W-002, C-011, A-020 | E-002, E-004, I-007, F-003 | CP5 |
| K-005 | 122 | Skills | M·8h | 9 | T+87.5h | T+95.5h | 34 | K-001, K-013 | E-006 | CP6 |
| K-007 | 123 | Skills | M·8h | 13 | T+88h | T+96h | 34.5 | K-001, K-013 | E-006 | CP6 |
| K-008 | 124 | Skills | M·8h | 15 | T+88h | T+96h | 34.5 | K-001, K-013 | E-006 | CP6 |
| C-012 | 125 | Connectors | M·8h | 16 | T+88h | T+96h | 17.5 | C-002, P-015 | E-006 | CP6 |
| K-003 | 126 | Skills | S·5h | 2 | T+90h | T+95h | 36.5 | K-001, K-013, W-029 | E-006 | CP6 |
| K-004 | 127 | Skills | S·5h | 8 | T+90h | T+95h | 36.5 | K-001, K-013 | E-006 | CP6 |
| K-006 | 128 | Skills | S·5h | 11 | T+90h | T+95h | 36.5 | K-001, K-013 | E-006 | CP6 |
| K-009 | 129 | Skills | S·5h | 17 | T+90h | T+95h | 36.5 | K-001, K-013 | E-006 | CP6 |
| C-010 | 130 | Connectors | S·4.5h | 12 | T+90.5h | T+95h | 40 | C-006, P-016 | E-006 | CP6 |
| F-001 | 131 | Forge | M·7.5h | 10 | T+91h | T+98.5h | 3.5 | P-017, C-009, P-012, W-017, P-016 | F-002 | CP7 |
| I-006 | 139 | Install | M·8h | 14 | T+91h | T+99h | 24.5 | I-001, C-003, C-004, C-005 | — | CP7 |
| I-004 | 140 | Install | M·8h | 18 | T+94h | T+102h | 11.5 | I-002, P-017 | — | CP7 |
| E-003 | 133 | Quality | XL·16.5h | 3 | T+94.5h | T+111h | — | I-003, U-013, I-001 | — | CP7 |
| I-005 | 141 | Install | M·8h | 4 | T+94.5h | T+102.5h | 12 | I-002 | — | CP7 |
| V-009 | 143 | Voice | M·7.5h | 5 | T+94.5h | T+102h | 44 | V-004, C-006 | — | CP7 |
| W-032 | 144 | Worker | M·7.5h | 6 | T+94.5h | T+102h | 35 | P-013, W-005 | — | CP7 |
| E-006 | 134 | Quality | XL·16.5h | 2 | T+96h | T+112.5h | — | E-001, K-003, K-004, K-005, K-006, K-007, K-008, K-009, V-008, U-002, U-003, U-004, U-005, U-006, U-007, U-008, U-009, U-010, U-011, U-012, U-013, U-014, U-015, I-002, A-001, A-005, A-006, A-008, A-015, A-016, A-018, A-019, A-021, A-022, C-010, C-012 | — | CP6 |
| F-002 | 135 | Forge | M·8h | 7 | T+98.5h | T+106.5h | — | F-001, U-001, W-001 | F-003 | CP7 |
| E-002 ★ | 137 | Quality | L·11.5h | 1 | T+103.5h | T+115h | — | E-005 | — | CP7 |
| E-004 ★ | 138 | Quality | L·11.5h | 4 | T+103.5h | T+115h | — | E-005 | — | CP7 |
| I-007 | 142 | Install | M·8h | 5 | T+103.5h | T+111.5h | — | I-003, E-005 | — | CP6 |
| F-003 | 145 | Forge | S·4.5h | 6 | T+106.5h | T+111h | — | F-002, E-005, V-008 | — | CP7 |
