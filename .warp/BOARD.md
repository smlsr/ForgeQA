# Warp board

Updated 2026-10-07T14:01:43Z · paused=False

- Tickets: **42/145** (29.0%)
- Tokens: **0** · agent minutes: **762**
- Remaining agent-hours: **1009.5** · critical path left: **68.0h** · ETA ~**126.2h** at current cap
- Cap: 18 agents · model `claude-sonnet-5-5-high`

## Status

| status | n |
|---|---|
| queued | 85 |
| recovering | 17 |
| review | 1 |
| merged | 42 |

## Gates

| gate | status | members |
|---|---|---|
| G0 Skeleton | green | P-001 |
| G1 Contracts (types, utils, CI, ports) | green | P-002, P-003, P-004, P-018 |
| G2 Platform core | pending | P-005, P-006, P-007, P-008, P-009, P-010, P-011, P-012, P-013, P-014, P-015, P-016, P-017, P-019 |
| G3 API surface + connectors | pending | A-001, A-002, A-003, A-004, A-005, A-006, A-007, A-008, A-009, A-010, A-011, A-012, A-013, A-014, A-015, A-016, A-017, A-018, A-019, A-020, A-021, A-022, A-023, A-024, C-001, C-002, C-003, C-004, C-005, C-006, C-007, C-008, C-009, C-010, C-011, C-012 |
| G4 Pipeline Phase A/B | pending | W-001, W-003, W-004, W-005, W-006, W-007, W-008, W-009, W-010, W-011, W-012, W-013, W-014, W-015, W-016, W-024, W-025, W-027, K-001, E-001 |
| G5 Phase C + skills | pending | W-002, W-017, W-018, W-019, W-020, W-021, W-022, W-023, W-026, W-028, W-029, W-030, W-031, W-032, K-002, K-003, K-004, K-005, K-006, K-007, K-008, K-009, K-010, K-011, K-012, K-013, E-005 |
| G6 Voice | pending | V-001, V-002, V-003, V-004, V-005, V-006, V-007, V-008, V-009 |
| G7 Console + surfaces | pending | U-020, U-016, U-018, U-015, U-019, U-001, U-017, U-002, U-003, U-004, U-005, U-006, U-007, U-008, U-009, U-010, U-011, U-012, U-013, U-014, E-006 |
| G8 Release | pending | I-001, I-002, I-003, I-004, I-005, I-006, I-007, F-001, F-002, F-003, E-002, E-003, E-004 |

## Alarms

None.

## Awaiting approval

None.

## In flight

- **C-003** recovering agent=shuttle-C-003-r1 locks=pkg/lib/connectors/bitbucket, deploy/ci/bitbucket, …
- **C-004** recovering agent=shuttle-C-004-r1 locks=pkg/lib/connectors/github, deploy/ci/github-action, …
- **V-005** recovering agent=shuttle-V-005-r1 locks=pkg/lib/voice/twoway/driver, images/skill-voice, …
- **W-026** recovering agent=shuttle-W-026-r1 locks=pkg/lib/learn, tasks/W-026, …
- **C-005** recovering agent=shuttle-C-005-r1 locks=pkg/lib/connectors/gitlab, deploy/ci/gitlab, …
- **A-004** recovering agent=shuttle-A-004-r1 locks=cmd/qa-api/handlers/tickets, pkg/lib/tickets, …
- **W-020** recovering agent=shuttle-W-020-r1 locks=pkg/lib/stages/s10analyze, pkg/lib/verdict, …
- **W-021** recovering agent=shuttle-W-021-r1 locks=pkg/lib/stages/s11dispose, pkg/lib/render, …
- **A-005** recovering agent=shuttle-A-005-r1 locks=cmd/qa-api/handlers/skills, tasks/A-005, …
- **A-015** recovering agent=shuttle-A-015-r1 locks=cmd/qa-api/handlers/memory, tasks/A-015, …
- **A-006** review agent=shuttle-A-006-r1 locks=cmd/qa-api/handlers/library, tasks/A-006, …
- **A-018** recovering agent=shuttle-A-018-r1 locks=cmd/qa-api/handlers/voice, tasks/A-018, …
- **A-022** recovering agent=shuttle-A-022-r1 locks=cmd/qa-api/handlers/datasets, tasks/A-022, …
- **A-003** recovering agent=shuttle-A-003-r1 locks=cmd/qa-api/handlers/queue, cmd/qa-api/handlers/dashboard, …
- **A-019** recovering agent=shuttle-A-019-r1 locks=cmd/qa-api/handlers/repo, tasks/A-019, …
- **C-006** recovering agent=shuttle-C-006-r1 locks=pkg/lib/git, pkg/lib/connectors/localfs, …
- **A-001** recovering agent=shuttle-A-001-r1 locks=cmd/qa-api/handlers/projects, pkg/lib/projects, …
- **P-013** recovering agent=shuttle-P-013-r1 locks=pkg/lib/models, cmd/qa-api/handlers/models, …

## Merged

- **C-001** sha=ce34956278e38ada53ef09bfffd698f3d9e62d65 via=connected jira=Done — Connector framework: tracker/SCM interfaces, registry, probe, recorded HTTP
- **C-008** sha=c99bd5724020c7babe9b7e81a17af37a1406c14e via=connected jira=Done — Notifications: Slack, Teams, email, generic webhook with templates and redaction
- **C-011** sha=03e07a8234a6d9e1cf73f1be4f389d99aa228d5d via=connected jira=Done — Reports engine: ledger aggregations, monthly report, weekly changelog, CSV
- **K-013** sha=2c4827a12907a3641925f9d65951cf7827c268af via=connected jira=Done — Skill images: Dockerfiles per family, pinned digests, CI build and scan
- **P-001** sha=07f5cf95fd9ce7326ed43eb6672fa5d8fc255929 via=connected jira=Done — Monorepo skeleton: Makefile, qa-api healthz/readyz, compose, lint gates
- **P-002** sha=8d8abd5d6662afdc272f69d2cac0a8c8f58f8c59 via=connected jira=Done — CI pipeline: make ci on Bitbucket Pipelines with GitHub Actions mirror
- **P-003** sha=76cc585d2523ad5a8d63f52ca554ebd701996bb0 via=connected jira=Done — pkg/common shared types, enums, IDs and spec/schemas JSON Schemas
- **P-004** sha=00fef466a9b6b5cb814aadb1c6870583bb869a13 via=connected jira=Done — pkg/util: zerolog helper, redaction, ULIDs, clock, retry, fs helpers
- **P-005** sha=5e771cd4f9da82ba203e76d6888fc5bb968eea86 via=connected jira=Done — OpenTelemetry helper, collector compose, span budget, metric catalog
- **P-006** sha=6686fbbb40d622c7983ff29bfbe781dde805e153 via=connected jira=Done — Schema install script applying sql/001–004, qa_set_tenant, idempotency
- **P-007** sha=669c8bf41c195bd3b2d3873c45c6ee8fc0f84049 via=connected jira=Done — GORM models for all qa_* tables, tenant session hook, isolation tests
- **P-008** sha=85e3af4c7145b568879b24d4df0ba437ceb0e3f7 via=connected jira=Done — Chi middleware: UnpackToken auth, membership, roles, errors, pagination
- **P-010** sha=950422e87905c2f2e9b9a0b29032afac3afb56f9 via=connected jira=Done — Dapr qa-bus pub/sub, CloudEvents publisher/subscriber, type catalog, dedupe
- **P-014** sha=791377fa0701b564d2dae207e81f5304255b9b4c via=connected jira=Done — seed-dev fixtures and fixtures/qa systems under test (6 tiny projects)
- **P-016** sha=5d034978e2832d1ca8ab1770c37ad02cfa952dfb via=connected jira=Done — Policy engine: embedded OPA, qa.rego write-scope and tool rules, fail-closed
- **P-017** sha=f530768b051df3bb8bee2471cac436c78155b00b via=connected jira=Done — Sandbox adapter: interface, docker impl, host dev mode, egress and write scope
- **P-018** sha=a389083ec546aa0e5999366b8dc3861196da1797 via=connected jira=Done — Ports: every engine/adapter interface + in-memory fakes + conformance suites
- **P-019** sha=daefa1c7ab46590a7b0e766d570beed82afa2fdc via=connected jira=Done — Living docs toolchain: technical and user MkDocs sites, Mermaid, docs check
- **U-001** sha=b681087 via=connected jira=Done — Console app shell: TanStack Router SPA, providers, auth, switcher, nav
- **U-015** sha=c7fcf2f4788c2cd1f2ff5b763f8dc6d5f5f8ad85 via=connected jira=Done — packages/ui: tokens, vendored shadcn on Base UI, Tailwind v4 preset, patterns
- … 22 more

## Next ready (starred, then rank)

None — paused, capped, gated, or lock-blocked.
