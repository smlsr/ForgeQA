# FORGEQA — FORGE-QA spec pack (vFINAL-3)

FORGE-QA is the QA agent of the FORGE platform, built in **its own repository, `ADDI/HOS-FORGEQA`** —
Bitbucket workspace `ttec-digital-ip`, project `ADDI`, repo `HOS-FORGEQA`, default branch **`Main`**
(https://bitbucket.org/ttec-digital-ip/hos-forgeqa/src/Main/). In Jira, in prompts and in Cursor's Atlassian plugin it is called **FORGE-QA** (Jira key `FQA`).
It is separate from the FORGE repo. This folder is the **spec pack**: specs, screens, 145 tickets, the agent
runbook, the swimlane, the Jira import and the agent rules (Cursor + Claude Code). It holds no product code.

## The two zones of the repo

```
HOS-FORGEQA/                       ← repo root (Bitbucket project ADDI)
  FORGEQA/                         ← THIS FOLDER: spec pack, design of record. Read-only for implementation.
  .cursor/rules/forge-qa/  AGENTS.md  CLAUDE.md   installed by FORGEQA/bootstrap.sh
  tasks/  docs/                      agent working state + the two documentation sources (templates seeded by bootstrap.sh)
  api/openapi/  db/migrations/  fixtures/data/  docs/technical/contracts/  examples/  install/
                                   ← live contracts, seeded once from the pack, then owned by the code
  go.mod  cmd/  pkg/  apps/  packages/  services/  tooling/  skills/  deploy/  images/ …
                                   ← product source, created by the tickets
```

- Nothing the tickets build goes inside `FORGEQA/`. A rule (`90-forge-qa-spec-pack.mdc`) and a validation
  check (no ticket locks a path inside `FORGEQA/`) enforce it.
- Contracts that evolve with the code (OpenAPI, SQL migrations, fixtures, bus/config/schema/ports docs) are
  copied out of the pack once by `bootstrap.sh`. From then on the copies at the repo root are the live ones;
  `FORGEQA/spec/` keeps the frozen design baseline. `./FORGEQA/bootstrap.sh --check` shows what has changed since.
- Every path in every ticket is repo-root-relative: `FORGEQA/spec/PIPELINE.md` (pack), `api/openapi/forge-qa.yaml`
  (live contract), `pkg/lib/stages/s06plan` (code). Jira descriptions link to
  `https://bitbucket.org/ttec-digital-ip/hos-forgeqa/src/Main/…`, which resolve once Day 0 is committed. Imports cannot carry
  attachments, so console tickets name their screen files (`FORGEQA/ui/screens/<id>-<slug>.png`).

## Day 0 (people, before any agent)

1. Create the empty Bitbucket repo `HOS-FORGEQA` in project `ADDI` (workspace `ttec-digital-ip`, slug `hos-forgeqa`, default branch `Main`) and clone it.
   If the URL differs (another workspace, or Bitbucket Data Center), change the repo block at the top of
   `tools/ticket-gen/layout.py` and rerun `make_all.py` so every ticket link points at it.
2. Unzip `FORGEQA.zip` at the repo root. It contains one folder, `FORGEQA/`.
3. From the repo root run `./FORGEQA/bootstrap.sh`. It installs `.cursor/rules/forge-qa/`, `AGENTS.md` and `CLAUDE.md`, and seeds
   `api/openapi/`, `db/migrations/`, `fixtures/data/`, `docs/technical/contracts/`, `examples/`, `install/`, plus the `tasks/` and
   `docs/` templates. It never overwrites a file that already exists, so it is safe to re-run.
4. Commit and push `Main`. Connect Cursor's Atlassian plugin to the Jira site so agents can read FORGE-QA issues and post progress.
5. Import `FORGEQA/JIRA_IMPORT.json` into Jira (project key FQA). Assign by the `owner:` labels.
6. Each of the three people opens 6 Cursor Cloud Agent windows on `ADDI/HOS-FORGEQA`; put the merge windows (08:30, 13:00, 17:00) on the calendar.
7. Start **P-001** with the prompt `Implement P-001` (or its Jira key, e.g. `Implement FQA-1`). Then follow `FORGEQA/plan/BUILD_PLAN.md`, or run
   `python3 FORGEQA/tools/ticket-gen/next.py --merged P-001,...` to see what to start.

## Read in this order

| # | File (inside FORGEQA/) | What it is for |
|---|---|---|
| 1 | `plan/BUILD_PLAN.md` | **The runbook.** One step per merge window: merge these PRs, run this gate, start these tickets on these agent windows. Gates G0–G8 with checks. Per-person view and a trigger table for every ticket. |
| 2 | `plan/CURSOR_SWIMLANE.pdf` | The picture of the runbook. Page 1: 18 agent windows × days with merge windows. Page 2: serial spine, gates, batches. Page 3: step table. Page 4: per person. |
| 3 | `plan/BUILD_MAP.html` | Open in a browser. Tracker (what to start next), agent timeline, gates, searchable tickets with screen previews. |
| 4 | `repo-root/` → `.cursor/rules/forge-qa/*.mdc` + `AGENTS.md` + `CLAUDE.md` | Agent rules, installed at the repo root by `bootstrap.sh`; Cursor and Claude Code load them automatically, so an agent only needs `Implement <TEMP_ID>`. `15-forge-qa-workflow.mdc` makes agents fully autonomous (no check-ins), plan in `tasks/<TEMP_ID>/PLAN.md`, prove every AC, learn from corrections in `tasks/lessons/` and ship docs in the same PR. `spec/CURSOR_PREAMBLE.md` is the long form for other harnesses. |
| 5 | `JIRA_IMPORT.json` | All tickets for Jira project FQA. How-to: `tickets/JIRA_IMPORT_README.md`; CSV fallback with epics: `tickets/JIRA_IMPORT.csv`. |
| 6 | `tickets/forge-qa-tickets.json` | Source of truth for the 145 tickets (each with its `docs` field: task folder, technical page, user page, screenshots). Human-readable: `tickets/TICKETS.md`. |
| 7 | `ui/screens/index.html` | The 32 console screens (HTML + PNG). Console tickets build to these. |
| 8 | `spec/FRONTEND.md` · `spec/DOCS.md` | Front-end platform rules (from `spec/frontend-platform-architecture.html`) · living documentation (technical + user, one page per ticket). |
| 9 | `spec/` | Design: PRODUCT, PIPELINE, PORTS, SCHEMA + sql, openapi, SKILLS, STRATEGIES, MEMORY, VOICE, OUTPUTS, JIRA, SCREENS, INSTALL, MONOREPO (repo layout), … |

## How fast

- **Team:** 3 people × 6 Cursor Cloud Agent windows = 18 agents at once.
- **Merge windows:** 08:30, 13:00 and 17:00. PRs merge and new agents start only at these times.
- **Work:** 145 tickets, about 1,420 agent-hours (S 4 h · M 7 h · L 11 h · XL 16 h per ticket, plus 0.5 h per docs page).
- **Forecast:** last merge on **Day 13 at 13:00**. More agents per person do not finish sooner; the full grid is in `plan/ESTIMATE.md`.
- **Prompts:** `Implement <TEMP_ID>` · `Rework <TEMP_ID>` · `Fix <TEMP_ID>: …` · `Fix Main` · `Sweep lessons` (daily after 17:00). Agents never ask or wait for approval.

## Folder map (this folder)

```
FORGEQA/
  README.md             this file
  bootstrap.sh          Day 0: install rules + seed live contracts at the repo root (--rules, --check)
  JIRA_IMPORT.json      Jira JSON importer file (all tickets + Blocks links)
  repo-root/            templates bootstrap.sh installs: .cursor/rules/forge-qa/*.mdc, AGENTS.md, CLAUDE.md, tasks/, docs/
  plan/                 BUILD_PLAN · CURSOR_PLAN · CURSOR_SWIMLANE.pdf/.png · BUILD_MAP.html · schedule · ESTIMATE · AGENT_AUDIT · PACK-VALIDATION
  tickets/              forge-qa-tickets.json · batch-<lane>.json · TICKETS.md · JIRA_IMPORT.csv · JIRA_IMPORT_README.md
  spec/                 design of record (+ frozen openapi/, sql/, fixtures/ that seed the live copies)
  ui/screens/           32 screen designs (html + png), index.html, screens.json
  ui/board/             earlier screens board and console mock
  jira/                 ticket templates, schema, example, pre-work 2-pager
  e2e-spec/             twoway voice E2E reference
  examples/  install/   reference drafts (seeded to the repo root by bootstrap.sh)
  decks/                product deck, walkthrough, screen design PDF
  tools/ticket-gen/     generators: make_all.py rebuilds tickets, plan, swimlane, map, Jira files and rules
  tools/build-pack/     the reusable prompts that produced this pack
```

## Changing the plan

Edit ticket content in `tools/ticket-gen/t_*.py` and dependencies/lock folders in `tools/ticket-gen/deps.py`, then
run `python3 FORGEQA/tools/ticket-gen/make_all.py` from the repo root. It rebuilds every generated file, runs
`bootstrap.sh` in a scratch copy of the repo, and writes `plan/PACK-VALIDATION.md` (links resolve after bootstrap,
nothing writes into the pack, no lock clashes, Jira file valid, rules valid). If the rules changed, run
`./FORGEQA/bootstrap.sh --rules` to refresh them at the repo root. Change people, agents per person, merge windows or
ticket sizes at the top of `tools/ticket-gen/gen_plan.py`. Path layout lives in `tools/ticket-gen/layout.py`.
