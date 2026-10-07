---
ticket: W-016
prompt: IMPLEMENT W-016
branch: warp/W-016-FQA-290
status: verifying            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T18:05
---
# W-016 — S07 authoring ticket: Forge-format render, split by kind, inline or sub-tasks

## Goal
Stage S07 in `pkg/lib/stages/s07authoring`: render `TestAuthoringTicket[]` from the S06 plan, selections, steps revision and write scope; split by kind family above `authoring.maxCasesPerTicket`; render markdown from `templates/authoring/ticket.md`; hand tickets to S08 inline or create idempotent Jira sub-tasks; fail with `output_outside_scope` when a path leaves the write scope.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestS07_AC1_splitsByKindAndRendersGoldenMarkdown` | `go test ./pkg/lib/stages/s07authoring/... -run AC1` | pass |
| AC-2 | `TestS07_AC2_jiraSubtasksAreCreatedOnceAndCarryTheForgeFields`, `TestS07_AC2_aMappedFieldIdReplacesTheLogicalName` | `... -run AC2` | pass |
| AC-3 | `TestS07_AC3_aSkillPathOutsideTheWriteScopeFailsTheStage` (+ first-glob and deny cases) | `... -run AC3` | pass |
| AC-4 | `TestS07_AC4_inlineMakesNoJiraCallsAndCarriesTicketsForS08`, `TestS07_AC4_s08ReadsTheTicketsFromTheStageOutput` | `... -run AC4` | pass |
| AC-5 | every `TestS07_*` and scope, layout, split, path tests | `go test ./pkg/lib/stages/s07authoring/...` | pass |

## Files (all inside the lock units)
- `pkg/lib/stages/s07authoring/` — stage, `Build`, scope, layout, markdown, tests, golden files.
- `templates/authoring/` — `ticket.md`, `embed.go`.
- `docs/technical/worker/s07-authoring-ticket.md`.
- `tasks/W-016/`.

## Steps
- [x] 1. Read ticket, PIPELINE S07, ports (Skills, Tracker, BundleWriter), common types, fsx, s10analyze pattern.
- [x] 2. Template and embed package.
- [x] 3. Write-scope judge (fsx.WithinAny for directory entries, glob match for the rest).
- [x] 4. `Build`: case selection, language and path derivation, split, ticket sections.
- [x] 5. Stage: bundle write, inline target, jira_subtasks target.
- [x] 6. Tests per AC, golden markdown.
- [x] 7. Technical page.
- [x] 8. Verify and RESULT.json.

## Decisions
- `schemas/authoring-ticket.json` does not exist; the stage output is validated against `schemas/stage-S07.json` (`AuthoringTicketsOutput`), which the runner enforces.
- Ticket id is `Q-{run.TicketRef}-{n}`; the plan id in Inputs is the run id (the plan has no id of its own).
- Split groups: unit+integration, api+contract, ui+visual+a11y, then each other kind alone; fixed order so numbering is stable. Up to `maxCasesPerTicket` cases is one ticket whatever the kinds.
- Output = skill `outputPaths` intersected with `writeScope`: the candidate file is computed per case and must be inside the scope. A glob such as `src/**` yields `src/<slug>_test.go`; when the scope also allows `**/*_test.go` that file is inside the scope, so only a scope without it (for example `tests/**`) fails, as the AC-3 test uses.
- Cases with decision `reuse`, kind `manual` or no skill (selection gap) get no ticket; they are logged.
- Jira sub-tasks: field keys `forgeMode`, `forgeRepo`, `forgeBudget` are logical names mapped through `jira.fields.*`; the link is passed as `issueLinks: [{type: "is tested by", key: parent}]` because `ports.Tracker` has no link call. The connector adapter maps these keys.
- `forgeTaskId` is the ticket id; the description is refreshed with `UpdateDescription` after each `CreateSubtask`.
- `fakes.Tracker.OnGetIssue` does not advance the fake's key counter, so tests seed the parent with `CreateIssue` to avoid a key collision with the first sub-task.

## Blockers
- None. W-001 (pipeline, ports) is on `main`.

## Re-plans
<!-- none -->

## Verification
- `go test -race -count=1 -cover ./pkg/lib/stages/s07authoring/...` pass, 89.4% coverage; `go vet ./pkg/...` clean; `gofmt -l` clean; `go run ./cmd/docs-check` ok; `scripts/forbidden.sh` ok.
- golangci-lint is not installed in this VM; `make check` was not run in full.
