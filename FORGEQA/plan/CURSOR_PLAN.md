# CURSOR_PLAN.md — rules, Day 0 and dependency levels

145 tickets for module `FORGEQA`, built by **one orchestrator agent driving up to 18 sub-agents at a time**. No owners, no hand-offs, no people in the loop: a ticket starts the moment its blockers are merged and a slot is free, and it merges the moment it is green. The step-by-step runbook (what merges, what that starts, on which slot) is **`FORGEQA/plan/BUILD_PLAN.md`**; the picture is **`FORGEQA/plan/CURSOR_SWIMLANE.pdf`**. This file is the rulebook, the dispatch order and the level view.

## Rules for the orchestrator

- **One orchestrator, one job:** dispatch, merge, track. It writes no ticket code and is the only thing that ever merges to `Main`.
- **Cap: 18 sub-agents in flight.** One sub-agent = one ticket = one branch = one isolated checkout (its own cloud-agent VM or its own git worktree). Never two agents in one working copy, never two agents on one ticket.
- **Ready** = every blocker in the ticket's `after` list is *merged to `Main`* (an open or green PR does not count) **and** none of its lock paths overlaps a lock path held by an in-flight ticket. Overlap = same path, or one path is a parent folder of the other. Check the ticket's full `technicalDetails.services` list — the lines below truncate long lists (`+N`).
- **Dispatch loop** — run at start and again after every merge, failure and freed slot: take the ready set, put ★ tickets first, then sort by `rank` (lowest first), and start tickets until 18 are in flight. Never hold a slot for a ticket that is not ready; never wait for a level to finish.
- **Slots and locks release at different moments.** The slot frees when the sub-agent reports a PR with green `make check`. The locks stay held until that PR is merged (or the ticket is parked).
- **Merge queue — serial, automatic, ★ first, then lowest `rank`.** For each PR: rebase on current `Main` → `make check` on the rebased head → merge → delete the branch → run the dispatch loop. One merge at a time. When several PRs are waiting, stack them in rank order into one candidate, run `make check` once and merge them all on green; on red, fall back to one-by-one to isolate the offender.
- **Conflicts.** Lock folders cannot conflict — the ready rule guarantees it. The only expected conflicts are in the append-only shared files listed in `.cursor/rules/forge-qa/10-forge-qa-core.mdc` (for example the one-line registrations in `cmd/*/wire.go`): resolve by keeping both sides, every line. Any other conflict means a ticket wrote outside its locks — send it back to a sub-agent, never hand-merge it.
- **Failures.** Red PR, or red after rebase → back to a sub-agent on the same branch with the failing output; it takes a slot at the ticket's own rank. Three failed attempts → park the ticket: release its locks, leave the branch and PR open with the blocker written in `tasks/<TEMP_ID>/PLAN.md`, and keep building everything that does not depend on it. Parked tickets and what they block are the end-of-run report.
- **`Main` stays green.** If `Main` goes red: stop merging (sub-agents keep working), dispatch a fix ahead of every rank, resume the queue when green.
- **State lives in git, so the run is restartable.** Merged = `tasks/<TEMP_ID>/RESULT.json` exists on `Main`. In flight = an open `feature/<TEMP_ID>-*` branch or PR. Everything else is pending. On start or restart, rebuild from that and run the dispatch loop.
- **Done** = 145 tickets merged and `Main` green.

## Rules for every sub-agent

- Branch `feature/<TEMP_ID>-<slug>` off the head of `Main` at dispatch — every blocker is already merged into it. In Cursor the rules in `.cursor/rules/forge-qa/` and `AGENTS.md` load automatically: prompt `Implement <TEMP_ID>`. Other harnesses: paste `FORGEQA/spec/CURSOR_PREAMBLE.md` first.
- All code lives at the repo root, outside `FORGEQA/` (Go module `go.mod`, console `apps/web/console`, front-end rules `FORGEQA/spec/FRONTEND.md`). `FORGEQA/` is read-only. Run every command from the repo root.
- Edit only the ticket's lock folders (`technicalDetails.services`) and the append-only shared files listed in `.cursor/rules/forge-qa/10-forge-qa-core.mdc`. Append-only means add your own lines at the end: never reorder, reformat or touch a line you did not write.
- Consume other areas through `pkg/lib/ports` and test with `pkg/lib/ports/fakes`; never import another ticket's implementation package. If something you need is not on `Main`, that is a blocker entry in `PLAN.md`, not a reason to build it yourself.
- Register your implementation with ONE line in the right `cmd/*/wire.go`.
- Fully autonomous: never ask, never wait for approval; plan, decisions, blockers and verification in `tasks/<TEMP_ID>/PLAN.md` (rules: `.cursor/rules/forge-qa/15-forge-qa-workflow.mdc`).
- PR must contain `tasks/<TEMP_ID>/PLAN.md` + `RESULT.json`, green `make check`, contract updates (OpenAPI, schema, bus events, config keys) when touched, and the ticket's docs pages (technical; user + screenshots when listed).
- UI tickets: build to the screen files in `ui/screens/<id>-<slug>.html|png` named in the ticket; those are the design of record. Front-end structure, stack and import rules: `spec/FRONTEND.md`.
- One ticket, then stop. Open the PR, report green, exit. Never merge, never push to `Main`, never touch another ticket's branch, never start a second ticket — the orchestrator does all of that.

## Day 0

1. **Preflight.** The orchestrator reads all 145 tickets, builds the blocker graph and the lock table from `technicalDetails.services`, and checks that every blocker ID exists and the graph has no cycle. It rebuilds state from git (a fresh run finds nothing merged).
2. **P-001 runs alone.** Every other ticket is behind it, so the run starts with 1 agent, not 18.
3. **P-001 merges → the six Level 1 tickets start together.** From here the dispatch loop runs unattended until Done.

## Expected run (simulated, 18 slots, rank order)

Hours are the tickets' own estimates, used here as relative weights — read the shape, not the clock.

| Window (est. h) | In flight | What is running |
|---|---|---|
| 0 – 7.5 | 1 | P-001 |
| 7.5 – 30.5 | 5 – 7 | Levels 1–2. Graph-limited: spare slots have nothing ready until P-007 and P-018 merge |
| 30.5 – 43 | 18 | Level 3 opens: engines, voice, P-008, W-001, console packages |
| 43 – 47 | 12 – 17 | Short dip while P-008 and W-001 finish |
| 47 – 94.5 | 18 | Levels 4–7. Cap is binding: 82 tickets start later than they would with unlimited slots, so rank order matters here |
| 94.5 – 115 | 2 – 12 | Tail behind E-005: E-002, E-004, E-006, E-003, I-007, F-002, F-003 |

- **Critical chain (★), 115h:** P-001 → P-003 → P-007 → P-008 → A-004 → C-002 → E-001 → E-005 → E-002 / E-004. Any delay on a ★ ticket delays the finish one-for-one, which is why a ready ★ ticket takes the next free slot and the front of the merge queue ahead of rank.
- **18 slots reach the chain's 115h** against 1,421.5h of total work — the chain, not the cap, sets the finish, and more slots would not shorten it. Fewer would lengthen it: 12 slots → 144h, 6 → 246.5h.
- **Lock check:** 70 ticket pairs share or nest a lock path in the lists below; all 70 are already ordered by a blocker, so they can never be in flight together. 73 tickets have truncated lists (`+N`) — the ready rule's check against the full list is what covers those.

## Levels (a ticket's level = longest chain of blockers under it)

Everything in one level can run at the same time (∥), up to the cap. Different levels are ordered only through the named blockers — you do **not** wait for a whole level to finish. Within a level, tickets are listed in dispatch order. `rank` = dispatch and merge priority across the whole build (1 first): longest remaining chain of work behind the ticket, ties broken by the number of tickets it unblocks. ★ = on the critical chain.

### Level 0 — 1 ticket ∥

- **P-001** Monorepo skeleton: Makefile, qa-api healthz/readyz, compose, lint gates (M·7.5h) · after — · rank 1 ★ · locks `cmd/qa-api`, `Makefile`, `deploy/compose`, `images/qa-api` +7

### Level 1 — 6 tickets ∥

- **P-003** pkg/common shared types, enums, IDs and spec/schemas JSON Schemas (L·11.5h) · after P-001 · rank 2 ★ · locks `pkg/common`, `pkg/util/jsonschema`, `schemas`, `tools/schemagen` +2
- **P-006** Schema install script applying sql/001–004, qa_set_tenant, idempotency (M·7.5h) · after P-001 · rank 3 · locks `scripts/install-schema.sh`, `db/migrations/README.md`, `tasks/P-006`, `docs/technical/platform/schema-install-script-applying-sql.md`
- **P-004** pkg/util: zerolog helper, redaction, ULIDs, clock, retry, fs helpers (L·11.5h) · after P-001 · rank 4 · locks `pkg/util/log`, `pkg/util/redact`, `pkg/util/ids`, `pkg/util/clock` +4
- **U-020** Front-end workspace: pnpm catalogs, Turborepo, tooling presets, boundary lint (L·11.5h) · after P-001 · rank 8 · locks `package.json`, `pnpm-workspace.yaml`, `turbo.json`, `tooling` +7
- **P-002** CI pipeline: make ci on Bitbucket Pipelines with GitHub Actions mirror (M·7.5h) · after P-001 · rank 17 · locks `ci`, `bitbucket-pipelines.yml`, `.github/workflows`, `scripts/ci-local.sh` +2
- **P-019** Living docs toolchain: technical and user MkDocs sites, Mermaid, docs check (L·11.5h) · after P-001 · rank 136 · locks `docs/mkdocs.technical.yml`, `docs/mkdocs.user.yml`, `docs/technical/index.md`, `docs/user/index.md` +4

### Level 2 — 7 tickets ∥

- **P-007** GORM models for all qa_* tables, tenant session hook, isolation tests (L·11.5h) · after P-003, P-006 · rank 5 ★ · locks `pkg/lib/db`, `db/migrations/005_rls.sql`, `tasks/P-007`, `docs/technical/platform/gorm-models-all-qa-tables.md`
- **P-018** Ports: every engine/adapter interface + in-memory fakes + conformance suites (L·11.5h) · after P-003 · rank 6 · locks `pkg/lib/ports`, `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`, `cmd/qa-poller/wire.go` +3
- **P-010** Dapr qa-bus pub/sub, CloudEvents publisher/subscriber, type catalog, dedupe (L·11.5h) · after P-003, P-004 · rank 7 · locks `pkg/lib/bus`, `deploy/dapr`, `deploy/compose/dapr`, `cmd/qa-api/handlers/debug` +2
- **U-018** packages/platform: HTTP client, auth core + adapters, SSE, telemetry, result (M·7.5h) · after U-020 · rank 11 · locks `packages/platform`, `tasks/U-018`, `docs/technical/console/packages-platform.md`
- **U-015** packages/ui: tokens, vendored shadcn on Base UI, Tailwind v4 preset, patterns (XL·16.5h) · after U-020 · rank 13 · locks `packages/ui`, `tasks/U-015`, `docs/technical/console/packages-ui.md`
- **P-005** OpenTelemetry helper, collector compose, span budget, metric catalog (M·7.5h) · after P-004 · rank 15 · locks `pkg/util/otel`, `deploy/otel`, `tasks/P-005`, `docs/technical/platform/opentelemetry-helper-collector-compose-span.md`
- **K-013** Skill images: Dockerfiles per family, pinned digests, CI build and scan (XL·16.5h) · after P-002 · rank 26 · locks `images/skill-go`, `images/skill-node`, `images/skill-ui`, `images/skill-python` +8

### Level 3 — 24 tickets ∥

- **P-008** Chi middleware: UnpackToken auth, membership, roles, errors, pagination (XL·16.5h) · after P-004, P-007 · rank 9 ★ · locks `pkg/lib/auth`, `pkg/lib/httpx`, `cmd/qa-api/router`, `cmd/unpack-stub` +3
- **W-001** Worker skeleton: bus subscriber, pipeline runner, awaiting/resume, stub stages (XL·16.5h) · after P-007, P-010, P-018 · rank 10 · locks `cmd/qa-worker`, `pkg/lib/pipeline`, `pkg/lib/workqueue`, `tasks/W-001` +1
- **P-014** seed-dev fixtures and fixtures/qa systems under test (6 tiny projects) (L·11.5h) · after P-007 · rank 12 · locks `scripts/seed-dev.sh`, `pkg/lib/seed`, `fixtures/qa`, `fixtures/data` +2
- **U-016** packages/contracts: Zod schemas generated from spec/openapi, drift check (M·7.5h) · after U-020, U-018 · rank 14 · locks `packages/contracts`, `tasks/U-016`, `docs/technical/console/packages-contracts.md`
- **W-018** Integrity: forge-qa integrity checks, post-hoc diff, mutation smoke, OPA wiring (XL·16.5h) · after P-018 · rank 16 · locks `pkg/lib/integrity`, `scripts/hooks`, `tasks/W-018`, `docs/technical/worker/integrity.md`
- **P-017** Sandbox adapter: interface, docker impl, host dev mode, egress and write scope (L·11.5h) · after P-004, P-018 · rank 19 · locks `pkg/lib/sandbox`, `cmd/qa-egress`, `images/qa-egress`, `tasks/P-017` +1
- **W-011** S05a applicability engine: nothing mandatory, voice strictly opt-in, overrides (L·11.5h) · after P-018 · rank 20 · locks `pkg/lib/applicability`, `tasks/W-011`, `docs/technical/worker/s05a-applicability-engine.md`
- **C-001** Connector framework: tracker/SCM interfaces, registry, probe, recorded HTTP (M·7.5h) · after P-005, P-007, P-018 · rank 22 · locks `pkg/lib/connectors`, `pkg/lib/connectors/testutil`, `tasks/C-001`, `docs/technical/connectors/connector-framework.md`
- **C-008** Notifications: Slack, Teams, email, generic webhook with templates and redaction (S·5h) · after P-010, P-018 · rank 30 · locks `pkg/lib/notify`, `templates/notify`, `tasks/C-008`, `docs/technical/connectors/notifications.md` +1
- **W-024** Memory engine: entries, injection budget, learning, render, import, repo sync (L·11.5h) · after P-007, P-018 · rank 36 · locks `pkg/lib/memory`, `tasks/W-024`, `docs/technical/worker/memory-engine.md`
- **P-016** Policy engine: embedded OPA, qa.rego write-scope and tool rules, fail-closed (M·7.5h) · after P-004, P-018 · rank 46 · locks `pkg/lib/policy`, `policies`, `tasks/P-016`, `docs/technical/platform/policy-engine.md`
- **W-012** Strategy selection engine: signals, maturity, history, vetoes, gaps → proposals (M·7.5h) · after P-018 · rank 49 · locks `pkg/lib/strategies`, `tasks/W-012`, `docs/technical/worker/strategy-selection-engine.md`
- **W-027** Library engine: registration, fingerprints, approval, stats, retire, search (M·7.5h) · after P-007, P-018 · rank 50 · locks `pkg/lib/library`, `tasks/W-027`, `docs/technical/worker/library-engine.md`
- **V-005** twoway driver: route catalog, invocation, ports, bucket artifacts, ingestion (L·11.5h) · after P-018, K-013 · rank 65 · locks `pkg/lib/voice/twoway/driver`, `images/skill-voice`, `tasks/V-005`, `docs/technical/voice/twoway-driver.md`
- **V-001** Voice scenario schema and writer: multi-language turns, expectations, routes (M·8h) · after P-018 · rank 70 · locks `pkg/lib/voice/scenario`, `skills/roles/qa/voice-scenario`, `tasks/V-001`, `docs/technical/voice/voice-scenario-schema-writer.md` +1
- **V-007** Voice replay: two-column transcript HTML, timeline, audio, twoway-native results (M·8h) · after P-018 · rank 71 · locks `pkg/lib/voice/replay`, `templates/voice/replay.html.tmpl`, `templates/voice/summary.md.tmpl`, `tasks/V-007` +2
- **W-028** Synthetic datasets engine: schema-driven generation, seeds, versions (S·4.5h) · after P-007, P-018 · rank 75 · locks `pkg/lib/datasets`, `skills/synthetic-data`, `tasks/W-028`, `docs/technical/worker/synthetic-datasets-engine.md`
- **V-004** twoway template compiler and linter with the extensible artifact registry (M·7.5h) · after P-018 · rank 79 · locks `pkg/lib/voice/twoway/compile`, `tasks/V-004`, `docs/technical/voice/twoway-template-compiler-linter-extensible.md`
- **V-002** TTS adapters: Google, Deepgram, Azure and mock with caching and voice selection (M·7.5h) · after P-018 · rank 80 · locks `pkg/lib/voice/tts`, `pkg/lib/voice/audio`, `tasks/V-002`, `docs/technical/voice/tts-adapters.md`
- **V-003** WAV authoring for twoway: stereo 8 kHz, channel mapping, μ-law, DTMF, lead-in (M·7.5h) · after P-018 · rank 81 · locks `pkg/lib/voice/mixer`, `tasks/V-003`, `docs/technical/voice/wav-authoring-twoway.md`
- **V-006** Agent-side voice assertions: WER, chrF/judge, timing, trends; merged result (S·4.5h) · after P-018 · rank 90 · locks `pkg/lib/voice/assert`, `tasks/V-006`, `docs/technical/voice/agent-side-voice-assertions.md`
- **C-011** Reports engine: ledger aggregations, monthly report, weekly changelog, CSV (M·7.5h) · after P-007, P-018 · rank 95 · locks `pkg/lib/reports`, `templates/reports`, `images/qa-worker/pdf`, `tasks/C-011` +1
- **W-026** Learning engine: proposals from gaps, verifiers, patterns, failures, humans (M·7.5h) · after P-018, P-007 · rank 96 · locks `pkg/lib/learn`, `tasks/W-026`, `docs/technical/worker/learning-engine.md`
- **P-013** Model router: logical models, providers, JSON-mode, pricing, ledger, budgets (L·11.5h) · after P-007, P-010, P-018 · rank 132 · locks `pkg/lib/models`, `cmd/qa-api/handlers/models`, `tasks/P-013`, `docs/technical/platform/model-router.md`

### Level 4 — 42 tickets ∥

- **A-004** Tickets API: one parser (Jira/paste/JSON/file), workbench GET/PUT, gate, link (L·11.5h) · after P-008, P-018, P-014 · rank 18 ★ · locks `cmd/qa-api/handlers/tickets`, `pkg/lib/tickets`, `tasks/A-004`, `docs/technical/api/tickets-api.md`
- **U-019** packages/testing + services/mock-api: MSW handlers, fixtures, local API (M·7.5h) · after U-016 · rank 21 · locks `packages/testing`, `services/mock-api`, `tasks/U-019`, `docs/technical/console/packages-testing-services-mock-api.md`
- **A-023** Intake webhooks (signed, audited) and the /forge-qa command endpoint (L·11.5h) · after P-008, P-010, P-018, P-014 · rank 23 · locks `cmd/qa-api/handlers/intake`, `pkg/lib/commands`, `pkg/lib/intake`, `tasks/A-023` +1
- **W-013** S06 plan generator: cases, RTM, environments, data needs, gates, Jira attachment (M·7.5h) · after W-001 · rank 24 · locks `pkg/lib/stages/s06plan`, `skills/roles/qa/s06-plan`, `tasks/W-013`, `docs/technical/worker/s06-plan-generator.md`
- **W-009** S05 inventory indexer: frameworks, test parsing, incremental cache, flake scores (M·7.5h) · after W-001 · rank 25 · locks `pkg/lib/stages/s05inventory`, `pkg/lib/inventory`, `tasks/W-009`, `docs/technical/worker/s05-inventory-indexer.md`
- **A-002** Runs API: start (lock, pass, idempotency), list, detail, SSE, cancel, resume (XL·16.5h) · after P-008, P-010, P-018 · rank 27 · locks `cmd/qa-api/handlers/runs`, `pkg/lib/runs`, `tasks/A-002`, `docs/technical/api/runs-api.md`
- **A-024** Merged /openapi.json, readiness aggregation, docs page, route coverage test (M·7.5h) · after P-008 · rank 28 · locks `cmd/qa-api/openapi`, `api/openapi/merge`, `tasks/A-024`, `docs/technical/api/merged-openapi-json-readiness-aggregation.md`
- **P-009** API keys for CLI/CI: create-once keys, hashing, roles, expiry, revocation (S·5h) · after P-008 · rank 31 · locks `pkg/lib/auth`, `cmd/qa-api/handlers/apikeys`, `tasks/P-009`, `docs/technical/platform/api-keys-cli-ci.md` +1
- **K-001** Skill registry and runtime: manifests, loader, project pins, selftest, Q8 guard (L·11.5h) · after P-017 · rank 33 · locks `pkg/lib/skills`, `skills/README.md`, `schemas/skill`, `tasks/K-001` +1
- **A-007** Manual queue API: enqueue rule (FAIL never), list, accept/reject, SLA (M·7.5h) · after P-008, P-010, P-018 · rank 34 · locks `cmd/qa-api/handlers/manualqueue`, `pkg/lib/queue`, `tasks/A-007`, `docs/technical/api/manual-queue-api.md`
- **W-006** S03 impact analysis and area tagging (symbols, diff, OpenAPI, schema) (L·11.5h) · after W-001 · rank 37 · locks `pkg/lib/stages/s03impact`, `pkg/lib/code`, `images/qa-worker/code-tools`, `tasks/W-006` +1
- **W-015** Clarification engine: questions, delivery, parking, answers, assume mode (L·11.5h) · after W-001 · rank 38 · locks `pkg/lib/clarify`, `templates/comments/clarification`, `tasks/W-015`, `docs/technical/worker/clarification-engine.md`
- **P-015** Config engine: schemas, DB revisions, precedence merge, rollback, repo sync (L·11.5h) · after P-008, P-010 · rank 41 · locks `pkg/lib/config`, `cmd/qa-api/handlers/config`, `schemas/config`, `examples/.forge/qa` +2
- **P-011** Secret vault: AES-GCM store, secret_ref resolver, write-only API (M·7.5h) · after P-008 · rank 44 · locks `pkg/lib/vault`, `cmd/qa-api/handlers/secrets`, `db/migrations/007_secrets.sql`, `tasks/P-011` +1
- **P-012** Object store adapter (S3/GCS/fs), evidence keys, artifact index, signed URLs (M·7.5h) · after P-008, P-018 · rank 45 · locks `pkg/lib/objstore`, `pkg/lib/evidence`, `cmd/qa-api/handlers/artifacts`, `deploy/compose/minio` +2
- **A-012** Test steps API: revisions, comments, English rework, accept/reject, Jira write (M·7.5h) · after P-008, P-018 · rank 47 · locks `cmd/qa-api/handlers/steps`, `tasks/A-012`, `docs/technical/api/test-steps-api.md`
- **W-005** S02 AC sufficiency judge: rubric scoring, rewrites, proposed ACs, auto-apply (M·7.5h) · after W-001 · rank 48 · locks `pkg/lib/stages/s02judge`, `templates/comments/ac-rewrites`, `skills/roles/qa/s02`, `tasks/W-005` +1
- **W-007** S03b code brief: read-only whole-repo research worker with budget (M·7.5h) · after W-001 · rank 51 · locks `pkg/lib/stages/s03bbrief`, `pkg/lib/brief`, `skills/roles/qa/s03b`, `tasks/W-007` +1
- **W-016** S07 authoring ticket: Forge-format render, split by kind, inline or sub-tasks (M·7.5h) · after W-001 · rank 52 · locks `pkg/lib/stages/s07authoring`, `templates/authoring`, `tasks/W-016`, `docs/technical/worker/s07-authoring-ticket.md`
- **W-025** Scout engine: repository scan to ScoutReport and proposals; nightly propose-only (M·7.5h) · after P-017 · rank 53 · locks `pkg/lib/scout`, `tasks/W-025`, `docs/technical/worker/scout-engine.md`
- **W-019** S09 execute and capture: skill runners, evidence rules, probes, retries, budget (XL·16.5h) · after W-001 · rank 56 · locks `pkg/lib/stages/s09execute`, `pkg/lib/runners`, `tasks/W-019`, `docs/technical/worker/s09-execute-capture.md`
- **A-013** Clarifications API: list, answer, resume run, memory qa_answers (S·4.5h) · after P-008, P-018 · rank 57 · locks `cmd/qa-api/handlers/clarifications`, `tasks/A-013`, `docs/technical/api/clarifications-api.md`
- **W-008** S04 complexity scores and blast radius: deterministic factors, Jira fields (S·4.5h) · after W-001 · rank 58 · locks `pkg/lib/stages/s04scores`, `tasks/W-008`, `docs/technical/worker/s04-complexity-scores-blast-radius.md`
- **A-011** Plan API and approvals inbox: approve/rework plan, generic approval kinds (L·11.5h) · after P-008, P-018 · rank 60 · locks `cmd/qa-api/handlers/approvals`, `pkg/lib/approvals`, `tasks/A-011`, `docs/technical/api/plan-api-approvals-inbox.md`
- **W-017** S08 authoring worker: harness adapter, skill injection, RESULT.json, commit, PR (L·11.5h) · after W-001, W-018 · rank 62 · locks `pkg/lib/stages/s08author`, `pkg/lib/harness`, `images/qa-worker/harness`, `tasks/W-017` +1
- **W-020** S10 analyze: classification, per-AC verdict, gates, pass diff, analyst notes (XL·16.5h) · after W-001 · rank 64 · locks `pkg/lib/stages/s10analyze`, `pkg/lib/verdict`, `skills/roles/qa/s10`, `tasks/W-020` +1
- **W-029** Recording service: Playwright video, desktop ffmpeg capture, WebVTT chapters (M·7.5h) · after P-017 · rank 66 · locks `pkg/lib/recording`, `skills/screen-recording`, `tasks/W-029`, `docs/technical/worker/recording-service.md`
- **A-005** Skills API: catalog, project pins, import, selftest, manifest, delete guard (M·7.5h) · after P-008, P-018 · rank 72 · locks `cmd/qa-api/handlers/skills`, `tasks/A-005`, `docs/technical/api/skills-api.md`
- **A-015** Memory and Scout API: entries, confirm/reject, render, import, scout run/apply (M·7.5h) · after P-008, P-018 · rank 73 · locks `cmd/qa-api/handlers/memory`, `tasks/A-015`, `docs/technical/api/memory-scout-api.md`
- **W-030** Observability verifiers: logs, metrics, statistics, traces as evidence (M·7.5h) · after P-017 · rank 76 · locks `pkg/lib/observe`, `skills/observability-logs-metrics`, `tasks/W-030`, `docs/technical/worker/observability-verifiers.md`
- **W-031** Custom verifier tools: manifest, sandboxed run, evidence, registration (S·4.5h) · after P-017 · rank 77 · locks `pkg/lib/verifiers`, `skills/custom-verifier`, `tasks/W-031`, `docs/technical/worker/custom-verifier-tools.md`
- **W-021** S11 dispose: render engine, Jira/PR write plan, queue XOR kick-back, assets (L·11.5h) · after W-001 · rank 83 · locks `pkg/lib/stages/s11dispose`, `pkg/lib/render`, `templates/render`, `tasks/W-021` +1
- **A-006** Library API: list, search by AC text, approve/retire, versions, provenance (S·4.5h) · after P-008, P-018 · rank 87 · locks `cmd/qa-api/handlers/library`, `tasks/A-006`, `docs/technical/api/library-api.md`
- **A-018** Voice API: scenarios, compile/run/replay/promote, routes, artifacts, gating (S·4.5h) · after P-008, P-018 · rank 88 · locks `cmd/qa-api/handlers/voice`, `tasks/A-018`, `docs/technical/api/voice-api.md`
- **A-022** Datasets and custom verifiers API (S·4.5h) · after P-008, P-018 · rank 89 · locks `cmd/qa-api/handlers/datasets`, `tasks/A-022`, `docs/technical/api/datasets-custom-verifiers-api.md`
- **C-003** Bitbucket Cloud and DC SCM connector: PRs, comments, build status, webhooks (M·8h) · after C-001 · rank 91 · locks `pkg/lib/connectors/bitbucket`, `deploy/ci/bitbucket`, `tasks/C-003`, `docs/technical/connectors/bitbucket-cloud-dc-scm-connector.md` +1
- **C-004** GitHub SCM connector: App/PAT auth, check runs, comments, webhooks, Action (M·8h) · after C-001 · rank 92 · locks `pkg/lib/connectors/github`, `deploy/ci/github-action`, `tasks/C-004`, `docs/technical/connectors/github-scm-connector.md` +1
- **C-005** GitLab SCM connector: MR notes, commit statuses, webhooks, browse, CI template (S·5h) · after C-001 · rank 109 · locks `pkg/lib/connectors/gitlab`, `deploy/ci/gitlab`, `tasks/C-005`, `docs/technical/connectors/gitlab-scm-connector.md` +1
- **A-003** Work queue API and dashboard counters (S·4.5h) · after P-008 · rank 111 · locks `cmd/qa-api/handlers/queue`, `cmd/qa-api/handlers/dashboard`, `tasks/A-003`, `docs/technical/api/work-queue-api-dashboard-counters.md`
- **A-019** Repository API: tree, file, blame, PRs, search, propose test-path patch (S·4.5h) · after P-008, P-018 · rank 112 · locks `cmd/qa-api/handlers/repo`, `tasks/A-019`, `docs/technical/api/repository-api.md`
- **C-006** Git operations library and local_fs SCM: clone, branch, commit trailers, push (M·7.5h) · after C-001 · rank 114 · locks `pkg/lib/git`, `pkg/lib/connectors/localfs`, `tasks/C-006`, `docs/technical/connectors/git-operations-library-local-fs.md`
- **A-001** Projects, members, tenants, archive and audit API with tenancy enforcement (L·11.5h) · after P-008, P-018 · rank 120 · locks `cmd/qa-api/handlers/projects`, `pkg/lib/projects`, `pkg/lib/audit`, `tasks/A-001` +1

### Level 5 — 32 tickets ∥

- **U-001** Console app shell: TanStack Router SPA, providers, auth, switcher, nav (XL·17h) · after U-015, U-016, U-018, U-019 · rank 29 · locks `apps/web/console/src/main.tsx`, `apps/web/console/src/app`, `apps/web/console/src/lib`, `apps/web/console/src/routes/__root.tsx` +9
- **C-002** Jira Cloud and DC connector: issues, comments, labels, fields, transitions, poll (L·12h) · after C-001, A-004 · rank 32 ★ · locks `pkg/lib/connectors/jira`, `tasks/C-002`, `docs/technical/connectors/jira-cloud-dc-connector.md`, `docs/user/integrations/jira-cloud-dc-connector.md`
- **W-014** S06 English test steps: revisions, diff, rework mode, comments, accept (L·11.5h) · after W-013 · rank 35 · locks `pkg/lib/steps`, `pkg/lib/stages/s06plan`, `skills/roles/qa/s06-steps`, `tasks/W-014` +1
- **W-004** S01 completeness gate: structural rules, semantic rubric, kick-back rendering (L·11.5h) · after W-001, A-004 · rank 39 · locks `pkg/lib/stages/s01gate`, `pkg/lib/gate`, `templates/comments/completeness`, `skills/roles/qa/s01` +2
- **W-010** S05 reuse engine (library-first) and regression selection (TIA) (L·11.5h) · after W-009, W-011 · rank 40 · locks `pkg/lib/stages/s05inventory`, `tasks/W-010`, `docs/technical/worker/s05-reuse-engine-library-first.md`
- **C-007** qa-poller: Jira/PR writes, comment commands, polling loops, schedules, SLA sweep (L·12h) · after C-001, C-008, A-023 · rank 42 · locks `cmd/qa-poller`, `pkg/lib/poller`, `db/migrations/010_poller.sql`, `tasks/C-007` +2
- **I-001** CLI forge-qa: run/phase/steps/memory/skills/library/integrity/doctor/jira/export (L·12h) · after A-024, P-009, W-018 · rank 43 · locks `cmd/qa-cli`, `pkg/client`, `tasks/I-001`, `docs/technical/install/cli-forge-qa.md` +1
- **W-003** S00 intake: ticket sources, config, pass numbering, lock, marker, noop tracker (M·7.5h) · after W-001, A-004 · rank 54 · locks `pkg/lib/stages/s00intake`, `tasks/W-003`, `docs/technical/worker/s00-intake.md`
- **U-017** Console api layer: TanStack Query queries, mutations, keys per resource (XL·16.5h) · after U-016, U-018, U-019 · rank 55 · locks `apps/web/console/src/api/dashboard.ts`, `apps/web/console/src/api/queue.ts`, `apps/web/console/src/api/manual.ts`, `apps/web/console/src/api/tickets.ts` +30
- **A-008** Manual-only sessions and per-AC marks (M·7.5h) · after A-007 · rank 59 · locks `cmd/qa-api/handlers/manualqa`, `pkg/lib/manualqa`, `tasks/A-008`, `docs/technical/api/manual-only-sessions-ac-marks.md`
- **A-021** Connectors, environments, models, setup wizard and notifications API (L·11.5h) · after P-011, C-001, P-014 · rank 61 · locks `cmd/qa-api/handlers/connectors`, `cmd/qa-api/handlers/setup`, `cmd/qa-api/handlers/notifications`, `cmd/qa-api/handlers/environments` +2
- **A-017** Inventory, Areas, Regression plans and Schedules API (M·7.5h) · after P-008, P-015 · rank 67 · locks `cmd/qa-api/handlers/catalog`, `tasks/A-017`, `docs/technical/api/inventory-areas-regression-plans-schedules.md`
- **A-020** Reports, outputs and bundle API: ledger, monthly, changelog, CSV, renders (M·7.5h) · after P-008, P-012, P-018 · rank 68 · locks `cmd/qa-api/handlers/reports`, `tasks/A-020`, `docs/technical/api/reports-outputs-bundle-api.md`
- **A-016** Strategies API: CRUD, versions, proposals list/decide, human propose (M·7.5h) · after P-008, P-015, P-018 · rank 74 · locks `cmd/qa-api/handlers/strategies`, `tasks/A-016`, `docs/technical/api/strategies-api.md`
- **K-002** Unit framework skills: gotest-unit, vitest-unit, pytest-unit, junit-unit (L·12h) · after K-001, K-013, P-014 · rank 82 · locks `skills/gotest-unit`, `skills/vitest-unit`, `skills/pytest-unit`, `skills/junit-unit` +4
- **W-022** Re-entry modes: retest, test_fix, replan, steps_rework, regression, resume (L·11.5h) · after W-001, A-002 · rank 84 · locks `pkg/lib/reentry`, `pkg/lib/pipeline`, `tasks/W-022`, `docs/technical/worker/re-entry-modes.md`
- **A-014** Applicability override API and strategy selections read API (S·4.5h) · after P-008, P-015 · rank 86 · locks `cmd/qa-api/handlers/applicability`, `tasks/A-014`, `docs/technical/api/applicability-override-api-strategy-selections.md`
- **K-011** Injector skills: redis, kafka, http-webhook inject and db-seed-and-query (M·8h) · after K-001, K-013, W-028 · rank 93 · locks `skills/redis-inject`, `skills/kafka-inject`, `skills/http-webhook-inject`, `skills/db-seed-and-query` +3
- **K-012** Utility skills: cli-golden, synthetic-data, recording, manual, custom-verifier (M·8h) · after K-001, W-028, W-029, W-031 · rank 94 · locks `skills/cli-golden`, `skills/manual`, `skills/custom-verifier/authoring`, `skills/synthetic-data/authoring` +4
- **W-002** RunBundle writer, ledger recorder, events.jsonl, artifacts index, export (M·7.5h) · after P-012 · rank 97 · locks `pkg/lib/bundle`, `pkg/lib/ledger`, `tasks/W-002`, `docs/technical/worker/runbundle-writer-ledger-recorder-events.md`
- **W-023** Approvals engine handlers: plan, steps, risk, costly skill, proposal, memory (M·7.5h) · after A-011, W-001 · rank 98 · locks `pkg/lib/approvals`, `tasks/W-023`, `docs/technical/worker/approvals-engine-handlers.md`
- **K-010** observability-logs-metrics skill: author observation assertions from steps (S·5h) · after K-001, W-030 · rank 110 · locks `skills/observability-logs-metrics`, `tasks/K-010`, `docs/technical/skills/observability-logs-metrics-skill.md`, `docs/user/skills/observability-logs-metrics-skill.md`
- **K-005** API contract skills: openapi-schemathesis, spectral-oasdiff, pact-contract (M·8h) · after K-001, K-013 · rank 122 · locks `skills/openapi-schemathesis`, `skills/spectral-oasdiff`, `skills/pact-contract`, `tasks/K-005` +2
- **K-007** Security skills: zap-baseline scan and sast-pack (semgrep, gitleaks, trivy) (M·8h) · after K-001, K-013 · rank 123 · locks `skills/zap-baseline`, `skills/sast-pack`, `tasks/K-007`, `docs/technical/skills/security-skills.md` +1
- **K-008** Accessibility and visual skills: axe-a11y and lostpixel-visual baselines (M·8h) · after K-001, K-013 · rank 124 · locks `skills/axe-a11y`, `skills/lostpixel-visual`, `tasks/K-008`, `docs/technical/skills/accessibility-visual-skills.md` +1
- **K-003** playwright-ui skill: video/trace/HAR, axe and visual hooks, Playwright MCP (S·5h) · after K-001, K-013, W-029 · rank 126 · locks `skills/playwright-ui`, `tasks/K-003`, `docs/technical/skills/playwright-ui-skill.md`, `docs/user/skills/playwright-ui-skill.md`
- **K-004** API request skills: playwright-api and python-api-pytest with schema validation (S·5h) · after K-001, K-013 · rank 127 · locks `skills/playwright-api`, `skills/python-api-pytest`, `tasks/K-004`, `docs/technical/skills/api-request-skills.md` +1
- **K-006** k6-perf skill: thresholds from NFR ACs, scripts, summary JSON, load guardrails (S·5h) · after K-001, K-013 · rank 128 · locks `skills/k6-perf`, `tasks/K-006`, `docs/technical/skills/k6-perf-skill.md`, `docs/user/skills/k6-perf-skill.md`
- **K-009** promptfoo-ai skill: eval suites for AI features with judge and dataset inputs (S·5h) · after K-001, K-013 · rank 129 · locks `skills/promptfoo-ai`, `tasks/K-009`, `docs/technical/skills/promptfoo-ai-skill.md`, `docs/user/skills/promptfoo-ai-skill.md`
- **C-010** Repository service: tree, file, blame, PRs, code search, test-path proposals (S·4.5h) · after C-006, P-016 · rank 130 · locks `pkg/lib/repo`, `tasks/C-010`, `docs/technical/connectors/repository-service.md`
- **V-009** Suite promotion PR into the ADDI repo and route requests for missing routes (M·7.5h) · after V-004, C-006 · rank 143 · locks `pkg/lib/voice/promote`, `templates/voice/route-request.md.tmpl`, `templates/voice/suite-row.md.tmpl`, `tasks/V-009` +1
- **W-032** Golden-eval framework for stage prompts: fixtures, rubric, determinism, cost (M·7.5h) · after P-013, W-005 · rank 144 · locks `tools/qa-eval`, `evals`, `tasks/W-032`, `docs/technical/worker/golden-eval-framework-stage-prompts.md`

### Level 6 — 20 tickets ∥

- **E-001** E2E harness + Phase A/B: gate, judge, plan, steps rework, clarifications (XL·16.5h) · after P-012, P-016, P-017, W-003, W-004, W-005, W-006, W-007, W-008, W-010, W-012, W-014, W-015, W-016, W-024, W-025, W-027, A-002, A-004, A-012, A-013, C-002, P-014, K-001 · rank 63 ★ · locks `tests/e2e/harness`, `tests/e2e/phaseab`, `Makefile.e2e`, `tasks/E-001` +1
- **A-010** Manual submit: overall pass/fail/accept_risk/request_test_fix with AC rule (M·7.5h) · after A-008 · rank 69 · locks `cmd/qa-api/handlers/manualqa`, `pkg/lib/manualqa`, `tasks/A-010`, `docs/technical/api/manual-submit.md`
- **I-002** All-in-one: serve --all with embedded console, images, compose, release (L·12h) · after I-001, C-007, K-013, U-001, W-001 · rank 78 · locks `cmd/qa-cli/serve`, `images/forge-qa`, `deploy/compose/all-in-one`, `Makefile.release` +3
- **A-009** Manual evidence files: upload, list, stream, delete with limits (S·4.5h) · after A-008, P-012 · rank 85 · locks `cmd/qa-api/handlers/manualevidence`, `tasks/A-009`, `docs/technical/api/manual-evidence-files.md`
- **U-013** Setup wizard and Configuration: integrations, vault, environments, models, YAML (XL·17h) · after U-017, U-001, A-021, P-015, P-009 · rank 99 · locks `apps/web/console/src/modules/setup-config`, `apps/web/console/src/routes/qa.setup.tsx`, `apps/web/console/src/routes/qa.config.index.tsx`, `apps/web/console/src/routes/qa.config.$tab.tsx` +5
- **U-004** Ticket workbench: paste/load, gate, code brief, steps editor, AI rework, Jira (XL·17h) · after U-017, U-001, A-004, A-012, A-013 · rank 100 · locks `apps/web/console/src/modules/workbench`, `apps/web/console/src/routes/qa.tickets.new.tsx`, `apps/web/console/src/routes/qa.tickets.$ref.tsx`, `tasks/U-004` +4
- **U-005** Run detail and output previews: stages, AC matrix, evidence, integrity, diff (XL·17h) · after U-017, U-001, A-020, A-014 · rank 101 · locks `apps/web/console/src/modules/run-detail`, `apps/web/console/src/routes/qa.runs.$id.index.tsx`, `apps/web/console/src/routes/qa.runs.$id.outputs.jira.tsx`, `apps/web/console/src/routes/qa.runs.$id.outputs.pr.tsx` +8
- **U-007** Inventory, Library and Datasets screens (XL·17h) · after U-017, U-001, A-017, A-006, A-022 · rank 102 · locks `apps/web/console/src/modules/inventory-library-datasets`, `apps/web/console/src/routes/qa.inventory.tsx`, `apps/web/console/src/routes/qa.library.tsx`, `apps/web/console/src/routes/qa.datasets.tsx` +6
- **U-008** Strategies (editor, versions, proposals review) and Skills screens (XL·17h) · after U-017, U-001, A-016, A-005 · rank 103 · locks `apps/web/console/src/modules/strategies-skills`, `apps/web/console/src/routes/qa.strategies.index.tsx`, `apps/web/console/src/routes/qa.strategies.$key.tsx`, `apps/web/console/src/routes/qa.strategies.proposals.tsx` +6
- **U-009** Memory, Scout review, Areas & regression and Schedules screens (XL·17h) · after U-017, U-001, A-015, A-017 · rank 104 · locks `apps/web/console/src/modules/memory-scout-areas`, `apps/web/console/src/routes/qa.memory.tsx`, `apps/web/console/src/routes/qa.scout.tsx`, `apps/web/console/src/routes/qa.areas.tsx` +7
- **U-010** Voice Scenario Studio: timeline, compile lint, run, replay, routes, artifacts (XL·17h) · after U-017, U-001, A-018 · rank 105 · locks `apps/web/console/src/modules/voice-studio`, `apps/web/console/src/routes/qa.voice.index.tsx`, `apps/web/console/src/routes/qa.voice.$id.tsx`, `apps/web/console/src/routes/qa.voice.routes.tsx` +5
- **U-012** Reports (ledger, trends, monthly, changelog, export) and Audit screens (XL·17h) · after U-017, U-001, A-020 · rank 106 · locks `apps/web/console/src/modules/reports-audit`, `apps/web/console/src/routes/qa.reports.index.tsx`, `apps/web/console/src/routes/qa.reports.monthly.tsx`, `apps/web/console/src/routes/qa.reports.changelog.tsx` +8
- **U-014** Approvals inbox, Clarifications, Steps browser and Tenants admin screens (XL·17h) · after U-017, U-001, A-011, A-013, A-012 · rank 107 · locks `apps/web/console/src/modules/approvals-clarifications-admin`, `apps/web/console/src/routes/qa.approvals.tsx`, `apps/web/console/src/routes/qa.clarifications.tsx`, `apps/web/console/src/routes/qa.steps.tsx` +8
- **V-008** twoway-voice-e2e skill and S06/S08/S09/S10 stage integration (XL·16.5h) · after P-014, P-017, V-001, V-002, V-003, V-004, V-005, V-006, V-007, W-014, W-017, W-019, K-001 · rank 113 · locks `skills/twoway-voice-e2e`, `pkg/lib/stages/s06plan`, `pkg/lib/stages/s08author`, `pkg/lib/stages/s09execute` +3
- **U-002** Dashboard and Work queue screens with live stage chips (L·12h) · after U-017, U-001, A-003 · rank 116 · locks `apps/web/console/src/modules/dashboard-queue`, `apps/web/console/src/routes/qa.index.tsx`, `apps/web/console/src/routes/qa.queue.index.tsx`, `tasks/U-002` +4
- **U-006** Plan review: cases, RTM, applicability overrides, selections, approve/rework (L·12h) · after U-017, U-001, A-011, A-014 · rank 117 · locks `apps/web/console/src/modules/plan-review`, `apps/web/console/src/routes/qa.runs.$id.plan.tsx`, `tasks/U-006`, `docs/technical/console/plan-review.md` +2
- **U-011** Repository browser: tree, file viewer, blame, PRs, search, propose patch (L·12h) · after U-017, U-001, A-019 · rank 118 · locks `apps/web/console/src/modules/repo`, `apps/web/console/src/routes/qa.repo.index.tsx`, `apps/web/console/src/routes/qa.repo.prs.tsx`, `apps/web/console/src/routes/qa.repo.search.tsx` +4
- **C-009** Jira Rovo MCP tracker connector for Forge deployments with REST fallback (S·5h) · after C-002 · rank 121 · locks `pkg/lib/connectors/jira_rovo`, `pkg/lib/mcp`, `tasks/C-009`, `docs/technical/connectors/jira-rovo-mcp-tracker-connector.md` +1
- **C-012** Jira setup: custom fields, transitions bootstrap and template conformance check (M·8h) · after C-002, P-015 · rank 125 · locks `pkg/lib/connectors/jira`, `tasks/C-012`, `docs/technical/connectors/jira-setup.md`, `docs/user/integrations/jira-setup.md`
- **I-006** CI includes: Bitbucket pipe, GitHub Action, GitLab template and forge-qa ci mode (M·8h) · after I-001, C-003, C-004, C-005 · rank 139 · locks `cmd/qa-cli/ci`, `deploy/ci`, `examples/ci`, `tasks/I-006` +2

### Level 7 — 6 tickets ∥

- **U-003** Manual QA inbox and Manual review page: marks, evidence upload, submit rules (XL·17h) · after U-017, U-001, A-010, A-009 · rank 108 · locks `apps/web/console/src/modules/manual-qa`, `apps/web/console/src/routes/qa.queue.manual.index.tsx`, `apps/web/console/src/routes/qa.queue.manual.$id.tsx`, `tasks/U-003` +4
- **I-003** install.sh, upgrade/backup/uninstall, systemd unit, cloud-init (Go re-target) (L·12h) · after I-002 · rank 115 · locks `scripts/install`, `install`, `deploy/systemd`, `deploy/cloud-init` +3
- **E-005** E2E Phase C: PASS/FAIL/RISK, Q6/Q8/Q10–Q12, re-entry, manual QA, webhooks (XL·16.5h) · after E-001, W-017, W-019, W-020, W-021, W-022, W-023, W-026, W-030, W-031, K-002, K-010, K-011, K-012, C-003, C-004, C-005, C-007, A-007, A-009, A-010, A-017, A-023, W-002, C-011, A-020 · rank 119 ★ · locks `tests/e2e/phasec`, `tasks/E-005`, `docs/technical/quality/e2e-phase-c.md`
- **F-001** Forge adapters: sandbox-agent, evidence service, OPA, Bifrost, Rovo tracker (M·7.5h) · after P-017, C-009, P-012, W-017, P-016 · rank 131 · locks `pkg/lib/sandbox/forge`, `pkg/lib/evidence/forge`, `pkg/lib/policy/forge`, `pkg/lib/harness/forge` +3
- **I-004** Helm chart, k8s-job sandbox implementation, ExternalSecrets, HPA (M·8h) · after I-002, P-017 · rank 140 · locks `deploy/helm/forge-qa`, `pkg/lib/sandbox/k8sjob`, `tasks/I-004`, `docs/technical/install/helm-chart-k8s-job-sandbox.md` +1
- **I-005** GCP Terraform: Cloud Run/GKE, Cloud SQL, GCS, Pub/Sub, Memorystore, secrets (M·8h) · after I-002 · rank 141 · locks `deploy/terraform/gcp`, `tasks/I-005`, `docs/technical/install/gcp-terraform.md`, `docs/user/install/gcp-terraform.md`

### Level 8 — 6 tickets ∥

- **E-003** Docs and runbooks: getting started, concepts, guides, reference, ADRs, help (XL·16.5h) · after I-003, U-013, I-001 · rank 133 · locks `docs/user/getting-started`, `docs/user/concepts`, `docs/user/guides`, `docs/user/release-notes.md` +10
- **E-006** E2E surfaces: web UI, API contract, voice, console smoke, all-in-one mode (XL·16.5h) · after E-001, K-003, K-004, K-005, K-006, K-007, K-008, K-009, V-008, U-002, U-003, U-004, U-005, U-006, U-007, U-008, U-009, U-010, U-011, U-012, U-013, U-014, U-015, I-002, A-001, A-005, A-006, A-008, A-015, A-016, A-018, A-019, A-021, A-022, C-010, C-012 · rank 134 · locks `tests/e2e/surfaces`, `tasks/E-006`, `docs/technical/quality/e2e-surfaces.md`
- **F-002** Forge executor: Temporal activity per stage, console mount, F-160 supersession (M·8h) · after F-001, U-001, W-001 · rank 135 · locks `cmd/qa-forge-worker`, `pkg/forge`, `apps/web/console/src/mount`, `tasks/F-002` +2
- **E-002** Security hardening: redaction proofs, secret scans, upload limits, IDOR fuzz (L·11.5h) · after E-005 · rank 137 ★ · locks `tests/security`, `docs/technical/security`, `tasks/E-002`, `docs/technical/quality/security-hardening.md`
- **E-004** Performance and limits: API load test, worker concurrency, indexes, sweepers (L·11.5h) · after E-005 · rank 138 ★ · locks `tests/perf`, `tests/load-worker`, `db/migrations/011_perf.sql`, `tasks/E-004` +1
- **I-007** Installer CI on clean VM, system-works gate script, forge-qa doctor checks (M·8h) · after I-003, E-005 · rank 142 · locks `scripts/system-works.sh`, `cmd/qa-cli/doctor`, `ci/install-e2e`, `tasks/I-007` +2

### Level 9 — 1 ticket ∥

- **F-003** Parity suite: identical outputs across standalone worker and Forge activities (S·4.5h) · after F-002, E-005, V-008 · rank 145 · locks `tests/parity`, `tasks/F-003`, `docs/technical/forge/parity-suite.md`

