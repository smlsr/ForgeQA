# SCREENS.md — console, normative (vFINAL-3)

Visual contract: `FORGEQA/ui/screens-and-outputs.html` (17 frames) + `FORGEQA/ui/console-mock.html` (brand). Brand
tokens ink/paper/teal/ground/mint/line (`packages/ui` tokens; FORGEQA/spec/FRONTEND.md). Every page: loading / empty / error+retry /
401 states; zero console exceptions; WCAG 2.2 AA; project switcher in the header on every page.

Shell nav:
```
[Project ▾]                                              [Approvals ●3] [user ▾]
Work:    Dashboard · Work queue · Manual QA · Tickets · Runs · Approvals
Proof:   Steps · Inventory · Library · Strategies · Skills · Datasets · Voice*
System:  Repo · Memory · Scout · Areas & Regression · Reports · Config · Setup · Audit
```
`*` hidden unless project skill `twoway-voice-e2e` enabled.

| # | Screen | Route | Job | Binds |
|---|---|---|---|---|
| 01 | Dashboard | /qa | in-flight runs, work/manual queue depth, last verdicts, cost today/month vs budget, integrity failures, open clarifications/approvals, SLA at risk | GET /v1/dashboard, SSE |
| 02 | Work queue | /qa/queue | agent queue: running / awaiting_* / waiting-author / kicked-back; live stage chips | GET /v1/queue/work, SSE |
| 02b | Manual QA inbox | /qa/queue/manual | ONLY pass/risk; SLA; accept / accept-risk / reject-to-dev / request-test-fix; start manual-only session | GET /v1/queue/manual, POST start/accept/reject |
| 02c | Manual review | /qa/queue/manual/:id | per-AC marks, evidence upload (thumbs, video), notes, submit pass/fail/accept_risk/request_test_fix (Pass disabled while any AC untested/fail) | forge-qa-manual.yaml |
| 03 | Ticket workbench | /qa/tickets/new, /qa/tickets/:ref | paste/JSON/file or load Jira; template form; gate panel (missing items, apply rewrites, post to Jira); code brief panel; STEPS editor (per-AC grouping, inline edit, per-step/whole-set comments, **Ask AI to rework** free text + scope, revision selector with side-by-side diff, accept); clarification panel (answer); Jira panel (link/create/write-back history); phase controls (run A · B · C); bundle download; SSE | tickets, gate, steps, clarifications, phases |
| 04 | Run detail | /qa/runs/:id | stages S00–S11 with outputs, per-AC matrix (status · steps rev · skills · evidence), authored tests diff, integrity gates, classification, pass diff vs previous, ledger, bundle files, resume/cancel | runs, stages, verdict, diff, bundle, ledger |
| 05 | Plan review | /qa/runs/:id/plan | cases, RTM AC↔step↔skill↔asset decision, applicability decisions with override, strategy selections + alternatives, gates, approve / request-rework | plan, applicability, selections |
| 06 | Test inventory | /qa/inventory | files on disk/repo, search, flake heatmap, file→AC map editor, rebuild | inventory |
| 07 | Voice Scenario Studio | /qa/voice | scenario list/editor (turns timeline, languages, voices, DTMF, overlap), route picker, compile (lint results), run, replay (two-column transcript + audio), promote PR, routes catalog editor, artifact-source registry, route requests | voice/* |
| 08 | Repository browser | /qa/repo | tree, file viewer, blame, PRs, search; "propose test-path patch" → PR | repo/* |
| 09 | Reports | /qa/reports | ledger per PR/ticket/run/stage/model/skill, cost by stage, trends, CSV export | reports/ledger, export |
| 09b | Monthly report | /qa/reports/monthly | printable HTML/PDF | reports/monthly |
| 09c | Changelog | /qa/reports/changelog | weekly release notes from tickets, audience filter, copy markdown | reports/changelog |
| 10 | Setup wizard | /qa/setup | tracker → SCM → repos (scan) → models → evidence → template → voice (off) → verify | setup/*, scout, connectors, probe |
| 11 | Configuration | /qa/config | integrations (connectors + probe), secret vault (names only, write-only add), environments, model routes + budgets, yaml editors (qa/thresholds/areas/template/voice) with revision history + diff + rollback, repo sync, notifications, API keys | config/*, secrets, connectors, environments, models, api-keys |
| 12 | Output · Jira comment | /qa/runs/:id/outputs/jira | rendered living comment preview | outputs |
| 13 | Output · PR check + comment | /qa/runs/:id/outputs/pr | check status + comment body | outputs |
| 14 | Output · bundle + verdict | /qa/runs/:id/outputs/bundle | file list, verdict.json viewer, zip | bundle |
| 15 | Output · monthly report | (09b) | | |
| 16 | Strategies | /qa/strategies | list (status, uses), editor (form + YAML), versions/diff, enable/retire, **Proposals** tab (evidence, draft diff, approve/reject/request changes), selections explorer | strategies/* |
| 17 | Approved test library | /qa/library | assets with approval, stats, provenance drawer, AC-text search, approve/retire, versions | library/* |
| 18 | Skills | /qa/skills | catalog vs project (enable/disable/pin), import (zip/git), manifest viewer, SKILL.md viewer, selftest run + result, delete guard | skills/* |
| 19 | Memory | /qa/memory | sections, entries (status/confidence/provenance), confirm/reject proposals, edit/add/retire, render MEMORY.md, import, sync | memory/* |
| 20 | Scout review | /qa/scout | run scout, report, proposal diff vs memory/areas/envs, apply selected | scout/* |
| 21 | Areas & regression | /qa/areas | area tree (rules, voice flag, include_in_full, nightly), regression plans CRUD (kind, areas, pins, schedule, env), run-now, history | areas, regression/*, schedules |
| 22 | Approvals inbox | /qa/approvals | plan / steps / risk / costly skill / strategy proposal / memory / route request; approve/reject with reason | approvals |
| 23 | Steps browser | /qa/steps | all step sets by ticket with revision/status | steps |
| 24 | Datasets | /qa/datasets | synthetic datasets, schema, seed, versions, download, generate | datasets |
| 25 | Audit | /qa/audit | who did what, filters, CSV | audit |
| 26 | Clarifications | /qa/clarifications | open questions across tickets, answer inline | clarifications |
| 27 | Tenants (platform_admin) | /qa/admin/tenants | tenants, projects, quotas | tenants |
| — | Forge Console mount | /forge/qa/* | same modules embedded via `apps/web/console/src/mount` + `packages/ui` | same API |

UX rules: never a blank page; every long operation shows SSE progress; destructive actions confirm
with the object's name; "proved by" skill chips link to Skills; evidence opens inline (video, junit
tree, log excerpt, transcript); every table exports CSV; keyboard reachable.
