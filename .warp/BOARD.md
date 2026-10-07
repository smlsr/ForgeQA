# Warp board

Updated 2026-10-07T17:50:07Z · paused=False

- Tickets: **54/145** (37.2%)
- Tokens: **0** · agent minutes: **762**
- Remaining agent-hours: **909.5** · critical path left: **68.0h** · ETA ~**113.7h** at current cap
- Cap: 18 agents · model `claude-sonnet-5-5-high`

## Status

| status | n |
|---|---|
| queued | 65 |
| claimed | 1 |
| coding | 12 |
| review | 12 |
| fix | 1 |
| merged | 54 |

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

- **U-010** lock-escape — Voice Scenario Studio: timeline, compile lint, run, replay, routes, artifacts

## Awaiting approval

None.

## In flight

- **C-003** review agent=shuttle-C-003-r1 locks=pkg/lib/connectors/bitbucket, deploy/ci/bitbucket, …
- **K-001** coding agent=subagent:K-001 locks=pkg/lib/skills, skills/README.md, …
- **A-004** review agent=shuttle-A-004-r1 locks=cmd/qa-api/handlers/tickets, pkg/lib/tickets, …
- **A-002** coding agent=subagent:A-002 locks=cmd/qa-api/handlers/runs, pkg/lib/runs, …
- **A-024** coding agent=subagent:A-024 locks=cmd/qa-api/openapi, api/openapi/merge, …
- **W-013** coding agent=subagent:W-013 locks=pkg/lib/stages/s06plan, skills/roles/qa/s06-plan, …
- **W-009** coding agent=subagent:W-009 locks=pkg/lib/stages/s05inventory, pkg/lib/inventory, …
- **W-006** coding agent=subagent:W-006 locks=pkg/lib/stages/s03impact, pkg/lib/code, …
- **W-015** coding agent=subagent:W-015 locks=pkg/lib/clarify, templates/comments/clarification, …
- **P-015** coding agent=subagent:P-015 locks=pkg/lib/config, cmd/qa-api/handlers/config, …
- **P-012** coding agent=subagent:P-012 locks=pkg/lib/objstore, pkg/lib/evidence, …
- **A-012** coding agent=subagent:A-012 locks=cmd/qa-api/handlers/steps, tasks/A-012, …
- **W-005** coding agent=subagent:W-005 locks=pkg/lib/stages/s02judge, templates/comments/ac-rewrites, …
- **W-007** review agent=shuttle-W-007 locks=pkg/lib/stages/s03bbrief, pkg/lib/brief, …
- **W-016** coding agent=subagent:W-016 locks=pkg/lib/stages/s07authoring, templates/authoring, …
- **A-013** review agent=shuttle-A-013-r1 locks=cmd/qa-api/handlers/clarifications, tasks/A-013, …
- **W-019** review agent=shuttle-W-019 locks=pkg/lib/stages/s09execute, pkg/lib/runners, …
- **P-011** review agent=shuttle-P-011 locks=pkg/lib/vault, cmd/qa-api/handlers/secrets, …
- **A-011** review agent=shuttle-A-011 locks=cmd/qa-api/handlers/approvals, pkg/lib/approvals, …
- **W-008** review agent=None locks=pkg/lib/stages/s04scores, tasks/W-008, …
- **W-017** fix agent=shuttle-W-017 locks=pkg/lib/stages/s08author, pkg/lib/harness, …
- **A-015** review agent=shuttle-A-015-r2 locks=cmd/qa-api/handlers/memory, tasks/A-015, …
- **A-022** review agent=shuttle-A-022-r1 locks=cmd/qa-api/handlers/datasets, tasks/A-022, …
- **A-003** review agent=None locks=cmd/qa-api/handlers/queue, cmd/qa-api/handlers/dashboard, …
- **U-010** claimed agent=repair-U-010-2 locks=apps/web/console/src/modules/voice-studio, apps/web/console/src/routes/qa.voice.index.tsx, …
- **A-001** review agent=shuttle-A-001-r1 locks=cmd/qa-api/handlers/projects, pkg/lib/projects, …

## Merged

- **A-005** sha=1be3a7fb7cd4d6e1a8f0b76a044ac10a3e7c285c via=local jira=Done — Skills API: catalog, project pins, import, selftest, manifest, delete guard
- **A-006** sha=1c42e7d480272cdb13937b2e5cd8a1c704a9a877 via=local jira=Done — Library API: list, search by AC text, approve/retire, versions, provenance
- **A-018** sha=6505713b1fbcf20eab77ad3acfbfb1e4cb649430 via=local jira=Done — Voice API: scenarios, compile/run/replay/promote, routes, artifacts, gating
- **A-019** sha=231d869f8758210b2d02d2ff9fad17aa658018f2 via=local jira=not Done — Repository API: tree, file, blame, PRs, search, propose test-path patch
- **C-001** sha=ce34956278e38ada53ef09bfffd698f3d9e62d65 via=connected jira=Done — Connector framework: tracker/SCM interfaces, registry, probe, recorded HTTP
- **C-004** sha=c37819096bc9eb7f0cfa680149b7ec34fbc12a35 via=local jira=Done — GitHub SCM connector: App/PAT auth, check runs, comments, webhooks, Action
- **C-005** sha=108c4a95a5528a500a3010d0fc7ec50780c0f492 via=local jira=Done — GitLab SCM connector: MR notes, commit statuses, webhooks, browse, CI template
- **C-006** sha=7d9d0e3ea271aca2e506f834762e2837e1aaccb1 via=local jira=Done — Git operations library and local_fs SCM: clone, branch, commit trailers, push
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
- … 34 more

## Next ready (starred, then rank)

None — paused, capped, gated, or lock-blocked.
