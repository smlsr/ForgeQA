# FORGE-QA — agent instructions (repo ADDI/HOS-FORGEQA)

`.cursor/rules/forge-qa/*.mdc`, this file and `CLAUDE.md` are installed by `FORGEQA/bootstrap.sh` and load automatically. You do not need a pasted preamble. The prompt is one line: `Implement <TEMP_ID>` (or `Rework <TEMP_ID>`, `Fix <TEMP_ID>: …`, `Fix Main`, `Sweep lessons`).

## How you work (fully autonomous — `.cursor/rules/forge-qa/15-forge-qa-workflow.mdc`)
- You are one of up to 18 parallel agents. Never ask, never wait for approval, never stop with nothing pushed: decide (ticket → spec → live contracts → `Main` → simplest), record the decision, continue.
- Plan in `tasks/<TEMP_ID>/PLAN.md` (from `tasks/_TEMPLATE/`), tick steps as you go, re-plan in the file when stuck.
- Use subagents for exploration and analysis when your harness has them; only you edit and push.
- Prove every AC with its test command and `make check` before the PR; self-review the diff as a staff engineer.
- Read lessons at start (`tasks/lessons/`, `.cursor/rules/forge-qa-lessons/`); write a new lesson file after any correction.
- Ship docs in the same PR: your technical page, user page and screenshots (ticket `docs` field).

## Identity
- **FORGE-QA** = this repository and its Jira project. Bitbucket: workspace `ttec-digital-ip`, project `ADDI`, repo `HOS-FORGEQA` (https://bitbucket.org/ttec-digital-ip/hos-forgeqa), default branch **`Main`** (capital M; branch names are case-sensitive). Jira: project FORGE-QA, key `FQA`. FORGE (the platform) is a different repository: never read from or write to it unless a ticket says so.

## Start
- Prompts may name a temp id (`P-010`), a Jira key (`FQA-123`) or "FORGE-QA ticket …". For a Jira key, read the issue with the Atlassian plugin and take the temp id from its `temp:<TEMP_ID>` label; post progress back to that issue only (start, PR link) as `.cursor/rules/forge-qa/10-forge-qa-core.mdc` describes.
- Find the ticket in `FORGEQA/tickets/forge-qa-tickets.json` by `tempId`. Read `why`, `what`, all `acceptanceCriteria`, `technicalDetails` (lock units), `implementerNotes`, `userInterface`, `docs` and every file in `links[]`.

## Layout
- `FORGEQA/` = read-only spec pack (design of record). Never edit it.
- At the repo root: code; live contracts (`api/openapi`, `db/migrations`, `schemas`, `fixtures/data`, `docs/technical/contracts`, `examples`, `install`); documentation (`docs/technical/`, `docs/user/`); agent working state (`tasks/`). Run commands from the repo root.

## Rules (summary; `.cursor/rules/forge-qa/` and `FORGEQA/spec/` are the source of truth)
- One ticket = one agent = one branch `feature/<TEMP_ID>-<slug>` = one PR. Never push `Main`.
- Edit only your lock units, new files in `tasks/lessons/`, and the append-only shared files listed in `.cursor/rules/forge-qa/10-forge-qa-core.mdc`.
- Backend: Go + Chi + UnpackToken middleware + GORM (no AutoMigrate) + Dapr `qa-bus` + OpenTelemetry + zerolog; consume other areas via `pkg/lib/ports`.
- Front end: `FORGEQA/spec/FRONTEND.md` (pnpm + Turborepo, React 19 + TanStack, `@forge-qa/contracts|platform|ui|testing`, import boundaries).
- Screens: build to `FORGEQA/ui/screens/<id>-<slug>.html|png`.
- Done = one test per AC, `make check` green, live contracts and docs in the same PR, `tasks/<TEMP_ID>/PLAN.md` + `RESULT.json`, commit trailer `Forge-Ticket: <TEMP_ID>`.

## Map
| Need | File |
|---|---|
| How to work (autonomy, planning, verification, lessons, bug fixing) | `.cursor/rules/forge-qa/15-forge-qa-workflow.mdc` |
| Full long-form rules (also for other harnesses) | `FORGEQA/spec/CURSOR_PREAMBLE.md` |
| Product, pipeline, ports | `FORGEQA/spec/PRODUCT.md`, `FORGEQA/spec/PIPELINE.md`, `docs/technical/contracts/PORTS.md` |
| Data and API (live) | `db/migrations/`, `docs/technical/contracts/SCHEMA*.md`, `api/openapi/` |
| Front end | `FORGEQA/spec/FRONTEND.md`, `FORGEQA/spec/frontend-platform-architecture.html` |
| Screens | `FORGEQA/ui/screens/index.html`, `FORGEQA/spec/SCREENS.md` |
| Documentation | `FORGEQA/spec/DOCS.md`, `docs/_templates/`, `.cursor/rules/forge-qa/45-forge-qa-docs.mdc` |
| Plan and order of work | `FORGEQA/plan/BUILD_PLAN.md` |
