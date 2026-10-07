---
ticket: <TEMP_ID>
prompt: Implement <TEMP_ID>
branch: feature/<TEMP_ID>-<slug>
status: planning            # planning | building | verifying | pr-open | partial (see Blockers)
updated: <YYYY-MM-DDTHH:MM>
---
# <TEMP_ID> — <ticket summary>

## Goal
<one sentence: what is true when this ticket is done>

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `Test<Area>_AC1_<slug>` | `go test ./pkg/lib/... -run AC1` | todo |

## Files (all inside my lock units or the append-only list)
- `path/` — why

## Steps
- [ ] 1. <smallest useful step> — proves: <test or command>
- [ ] 2. …
- [ ] Docs: technical page `<path>`, user page `<path>`, screenshots `<paths>`
- [ ] Verify: every AC command, `make check`, self-review of the full diff
- [ ] RESULT.json filled, PR opened

## Decisions
<!-- ambiguity resolved without asking: what, why, source used (ticket > spec > live contracts > main > simplest) -->

## Blockers
<!-- only what could not be done inside this ticket; what was built instead (port + fake); what is left -->

## Re-plans
<!-- Re-plan 1 (time): what failed, why, new approach -->

## Verification
<!-- commands run and their results; main-vs-branch behaviour diff when behaviour changed; screenshot ids captured -->

## Review
<!-- filled before the PR: what changed, why, risks, follow-ups (ticket ids), lessons written -->
