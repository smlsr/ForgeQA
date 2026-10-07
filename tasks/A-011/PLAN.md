---
ticket: A-011
prompt: Implement A-011
branch: warp/A-011-FQA-292
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T15:40
---
# A-011 — Plan API and approvals inbox: approve/rework plan, generic approval kinds

## Goal
`GET/POST /v1/runs/{id}/plan` (plan assembled from stage outputs S05/S06, approve or rework, resume the run) and the generic approvals inbox `GET /v1/approvals`, `GET/POST /v1/approvals/{id}` over a new `pkg/lib/approvals` engine: one decision per approval, kind handlers registered with `approvals.Register(kind, fn)`, expiry sweep, role per kind.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestPlan_AC1_*` (handler: full plan, empty before S06, 404s; engine: assembly, RTM, decision shown) | `go test ./pkg/lib/approvals/... ./cmd/qa-api/... -run 'Plan\|Approvals'` | pass |
| AC-2 | `TestPlan_AC2_*` (422 reason_required, 409 already_decided) | same | pass |
| AC-3 | `TestPlan_AC3_*` (approve, rework, replan, roles, run state, failed resume, lost event) | same | pass |
| AC-4 | `TestApprovals_AC4_*` (costly skill once, race, handler failure, kind effects) | same | pass |
| AC-5 | `TestApprovals_AC5_*` (qa 403 on risk, approver 403 on strategy_proposal, role sets, route rules) | same | pass |
| AC-6 | `TestApprovals_AC6_*` (expiry sweep, TTL, list, summaries, registry) + whole suite | same | pass |

## Files
- `pkg/lib/approvals/` — engine, store, registry, plan assembly, kind effects, summaries (lock).
- `cmd/qa-api/handlers/approvals/` — HTTP layer (lock).
- `docs/technical/api/plan-api-approvals-inbox.md`, `tasks/A-011/` (lock).
- Shared append-only lines: `cmd/qa-api/routes.go` (one `routeDeps` field and one `Mount` line), `pkg/lib/auth/routes.go` (route rules).

## Steps
- [x] 1. Engine: types, MemStore, registry, Service (Request, Decide, Await, Sweep).
- [x] 2. Plan assembly and PlanService (approve, rework, resume).
- [x] 3. Kind effects (steps, risk, costly skill, strategy, memory, route request).
- [x] 4. HTTP handlers, route rules, mount line.
- [x] 5. Tests per AC.
- [x] 6. Docs page.
- [x] 7. Verify (`make check` pieces), RESULT.json.

## Decisions
- **Handlers register, the engine never imports their packages** (`approvals.Register(kind, fn)` on `approvals.Default`, or a `Registry` a process builds). The built-in effects (`Effects`) sit on narrow interfaces (`RiskRecorder`, `SkillAllower`, `StrategyDecider`, `RouteRequestMarker`) because verdict, selection and strategy stores are not on `main`; `ports.Steps`, `ports.Memory` and `ports.Tracker` are used as they are.
- **One path for the plan decision.** `POST /v1/runs/{id}/plan` creates (or finds) the pending `plan` approval of the run and decides it; the `plan` kind handler stores `qa_plan_approvals` and resumes the run. So the inbox and the plan route cannot disagree, and `approval.decided` is always published (AC-3).
- **Decision first, effect second, undo on failure.** `Store.Resolve` is a compare-and-set (one decision per approval); a failing handler calls `Store.Reopen` and publishes nothing, so effects must be idempotent. Plan rows are reset when `Runs.Resume` fails.
- **Rework resumes the awaiting run** (`Runs.Resume` from S06 for `steps_rework`, S03 for `replan`) with `mode` and `instruction` as extra keys on `run.resumed`: `ports.Runs.Start` refuses while the awaiting run holds the ticket lock, and there is no cancel on the port.
- **Reject of a `plan` approval from the inbox is a rework** and needs a reason (`reason_required`).
- **Awaiting plan approval** = run status `awaiting`, S06 stage row `ok`, no S07 row. `already_decided` is checked before that, so a second decision after approve is 409 `already_decided`, not `conflict`.
- **`gates[]`** are the S06 `exitCriteria` as `{name}` (S10 gates do not exist before the plan is approved).
- **Plan view decodes only S05 coverage/applicability and S06 plan/selections**, so the step set shape cannot break the page.
- **Kind roles**: approver for plan, steps, risk, costly_skill; project_admin for strategy_proposal, memory, route_request. The route rule is `RolesApprove`; the handler narrows by kind and answers 403.
- **Accepting a risk needs a reason** (the verdict's `AcceptedRisk.reason` is required).
- **Config keys** `approvals.ttlHours` and `pipeline.reworkMode` are read through `approvals.SettingsFunc` with defaults 72 h and `steps_rework`; `pkg/common` and `CONFIG-KEYS.md` are outside the locks.
- **Summary templates** live in `pkg/lib/approvals/templates/*.md` (embedded): `templates/approvals/` is outside the lock units.
- **OpenAPI not edited**: the frozen console spec already carries the paths and `packages/contracts` is generated from it (same decision as A-006).

## Blockers
- No database-backed `approvals.Store`/`PlanStore`, no sweeper timer in `qa-poller`, and no wiring of `routeDeps.Approvals` in `router.go` / `main` (outside the locks).
- `approvals.ttlHours` and `pipeline.reworkMode` are not declared in `pkg/common` ProjectConfig or `CONFIG-KEYS.md` (outside the locks).
- `Effects` collaborators for risk (verdict store), costly skill (selection note) and strategy proposals are interfaces until the tickets that own those stores land.

## Re-plans
<!-- none -->

## Verification
- `go test -race -count=1 ./pkg/lib/approvals/... ./cmd/qa-api/... -run 'Plan|Approvals'`: ok (pkg/lib/approvals 90.4 percent, handlers/approvals 91.4 percent).
- `go test -count=1 ./...` (outside FORGEQA): ok. `make fmt-check vet forbidden`, `golangci-lint run ./pkg/lib/approvals/... ./cmd/qa-api/... ./pkg/lib/auth/...`, `go run ./cmd/docs-check`, `gitleaks detect --no-git` on both lock dirs: clean.
- Behaviour diff vs `origin/main`: new routes only; `/v1/approvals` and `/v1/runs/{id}/plan` were not served before.

## Review
Self-review: inside the lock units plus the two permitted append-only route files; a project comes from the token and header only; another project gets the same 404 as an unknown id; errors mapped to shared codes plus `reason_required` and `already_decided`; no payloads, reasons or tokens logged; effects idempotent because a failed handler reopens the approval.
