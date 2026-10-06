# CLAUDE.md — FORGE-QA (repo ADDI/HOS-FORGEQA)

Installed by `FORGEQA/bootstrap.sh`; refreshed by `./FORGEQA/bootstrap.sh --rules`. Claude Code loads this file; Cursor loads
`.cursor/rules/forge-qa/` and `AGENTS.md`. Both read the same rule files below, so there is one copy of every rule.

You run as one of many autonomous, parallel agents. **Never pause, ask, or wait for approval. Never enter plan mode or
call ExitPlanMode** — plan in `tasks/<TEMP_ID>/PLAN.md` and keep going until the PR is open.

@AGENTS.md
@.cursor/rules/forge-qa/10-forge-qa-core.mdc
@.cursor/rules/forge-qa/15-forge-qa-workflow.mdc

## Read these when you touch matching files (Cursor attaches them automatically; Claude Code: open them yourself)
| Files you touch | Rule file |
|---|---|
| `cmd/**,pkg/**,deploy/**,policies/**,go.mod,go.sum,Makefile` | `.cursor/rules/forge-qa/20-forge-qa-go-services.mdc` |
| `pkg/lib/**,skills/**,templates/**,policies/**,tests/**` | `.cursor/rules/forge-qa/25-forge-qa-product-locks.mdc` |
| `apps/**,packages/**,services/**,tooling/**,package.json,pnpm-workspace.yaml,turbo.json` | `.cursor/rules/forge-qa/30-forge-qa-frontend.mdc` |
| `apps/web/console/src/modules/**,apps/web/console/src/routes/**,packages/ui/**` | `.cursor/rules/forge-qa/35-forge-qa-screens.mdc` |
| `api/**,db/**,schemas/**,docs/technical/contracts/**,pkg/common/**,packages/contracts/**,cmd/qa-api/**` | `.cursor/rules/forge-qa/40-forge-qa-contracts.mdc` |
| `**/*_test.go,**/*.test.ts,**/*.test.tsx,tests/**,fixtures/**,packages/testing/**` | `.cursor/rules/forge-qa/50-forge-qa-tests.mdc` |
| `FORGEQA/**` | `.cursor/rules/forge-qa/90-forge-qa-spec-pack.mdc` |
| `docs/**,tasks/**` | `.cursor/rules/forge-qa/45-forge-qa-docs.mdc` |
| anything, after the 17:00 sweep | `.cursor/rules/forge-qa-lessons/*.mdc` (promoted lessons) |

## Claude Code specifics
- Subagents: use the Task tool for exploration, spec reading, log analysis and diff review; one question each, answers with `file:line`. Subagents never edit files.
- TodoWrite is fine for your own session, but `tasks/<TEMP_ID>/PLAN.md` is the record — keep it in sync and pushed.
- Run commands from the repo root; `make check` is the gate.
