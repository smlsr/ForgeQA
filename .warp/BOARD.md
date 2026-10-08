# Warp board

Updated 2026-10-08T20:41:50Z · paused=True

- Tickets: **1/145** (0.7%)
- Tokens: **0** · agent minutes: **0**
- Remaining agent-hours: **1320** · critical path left: **0h** · ETA ~**165.0h** at current cap
- Cap: 10 agents · model `claude-sonnet-5-5-high`

## Status

| status | n |
|---|---|
| queued | 139 |
| coding | 2 |
| review | 3 |
| merged | 1 |

## Gates

| gate | status | members |
|---|---|---|
| CP0 Skeleton | green | P-001 |
| CP1 Contracts | pending | P-007, P-018 |
| CP2 Platform | pending | P-001, P-006, P-002, P-003, P-004, P-019, P-005, P-007, P-018, P-010, P-016, P-014, P-017, P-008, P-009, P-013, P-011, P-012, P-015 |
| CP3 Phase A/B proven | pending | E-001 |
| CP4 Console | pending | U-020, U-018, U-016, U-015, U-019, U-001, U-017, U-013, U-004, U-008, U-005, U-009, U-006, U-012, U-007, U-010, U-002, U-014, U-003, U-011 |
| CP5 Phase C proven | pending | E-005 |
| CP6 Surfaces and install proven | pending | I-007, E-006 |
| CP7 Done | pending | P-019, I-006, I-004, V-009, W-032, I-005, E-003, F-003, I-007, E-006, E-002, E-004 |

## Alarms

None.

## Awaiting approval

None.

## In flight

- **P-003** review agent=subagent:P-003 locks=pkg/common, pkg/util/jsonschema, …
- **P-006** review agent=subagent:P-006 locks=scripts/install-schema.sh, db/migrations/README.md, …
- **P-004** coding agent=subagent:P-004 locks=pkg/util/log, pkg/util/redact, …
- **P-002** coding agent=subagent:P-002 locks=ci, bitbucket-pipelines.yml, …
- **P-019** review agent=subagent:P-019 locks=docs/mkdocs.technical.yml, docs/mkdocs.user.yml, …

## Merged

- **P-001** sha=07f5cf9 via=connected jira=not Done — Monorepo skeleton: Makefile, qa-api healthz/readyz, compose, lint gates

## Next ready (starred, then rank)

None — paused, capped, gated, or lock-blocked.
