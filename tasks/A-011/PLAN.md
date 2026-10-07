---
ticket: A-011
prompt: Implement A-011
branch: warp/A-011-FQA-292
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T15:30
---
# A-011 — Plan API and approvals inbox: approve/rework plan, generic approval kinds

## Goal
`GET/POST /v1/runs/{id}/plan` (plan assembled from stage outputs S05/S06, approve or rework, resume the run) and the generic approvals inbox `GET /v1/approvals`, `GET/POST /v1/approvals/{id}` over a new `pkg/lib/approvals` engine: one decision per approval, kind handlers registered with `approvals.Register(kind, fn)`, expiry sweep, role per kind.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestPlan_AC1_*` (handler), `TestPlan_AC1_*` (assembly) | `go test ./pkg/lib/approvals/... ./cmd/qa-api/... -run 'Plan\|Approvals'` | pending |
| AC-2 | `TestPlan_AC2_*` | same | pending |
| AC-3 | `TestPlan_AC3_*` | same | pending |
| AC-4 | `TestApprovals_AC4_*` | same | pending |
| AC-5 | `TestApprovals_AC5_*` | same | pending |
| AC-6 | whole suite | same | pending |

## Files
- `pkg/lib/approvals/` — engine, store, registry, plan assembly, kind effects, summaries (lock).
- `cmd/qa-api/handlers/approvals/` — HTTP layer (lock).
- `docs/technical/api/plan-api-approvals-inbox.md`, `tasks/A-011/` (lock).
- Shared append-only lines: `cmd/qa-api/routes.go` (one `routeDeps` field and one `Mount` line), `pkg/lib/auth/routes.go` (route rules).

## Steps
- [ ] 1. Engine: types, MemStore, registry, Service (Request, Decide, Await, Sweep).
- [ ] 2. Plan assembly and PlanService (approve, rework, resume).
- [ ] 3. Kind effects (steps, risk, costly skill, strategy, memory, route request).
- [ ] 4. HTTP handlers, route rules, mount line.
- [ ] 5. Tests per AC.
- [ ] 6. Docs page.
- [ ] 7. Verify (`make check` pieces), RESULT.json.

## Decisions
- see below, filled as work proceeds.

## Blockers
- none yet.

## Re-plans
<!-- none -->

## Verification
- pending

## Review
- pending
