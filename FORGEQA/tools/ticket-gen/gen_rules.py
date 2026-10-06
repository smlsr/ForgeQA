"""gen_rules.py — Cursor rules + AGENTS.md for the FORGE-QA repo (replaces pasting the preamble).

Writes templates into the pack (FORGEQA/repo-root/); FORGEQA/bootstrap.sh installs them at the repo root:
  FORGEQA/repo-root/.cursor/rules/forge-qa/*.mdc  → .cursor/rules/forge-qa/   (Cursor Project Rules; only .mdc is read; globs are repo-relative)
  FORGEQA/repo-root/AGENTS.md                     → AGENTS.md
  FORGEQA/repo-root/CLAUDE.md                     → CLAUDE.md   (Claude Code; imports AGENTS.md + the always-on rules)

Design: the core rule and the autonomous workflow rule are always on (the repo is FORGE-QA only); the rest auto-attach by globs on the code they
govern. Rules stay short and point at the source of truth with @path references: design docs in FORGEQA/spec/
(frozen) and live contracts in docs/technical/contracts/ (seeded by bootstrap). The spec wins on conflict.
"""
import os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from layout import NAME, WORKSPACE, PROJECT, REPO_NAME, REPO_URL, DEFAULT_BRANCH, JIRA_PROJECT_NAME, JIRA_KEY

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))          # FORGEQA (spec pack)
P = "FORGEQA"
B = DEFAULT_BRANCH
IDENTITY = (f"**{NAME}** = this repository and its Jira project. Bitbucket: workspace `{WORKSPACE}`, project `{PROJECT}`, repo `{REPO_NAME}` "
            f"({REPO_URL}), default branch **`{B}`** (capital M; branch names are case-sensitive). Jira: project {JIRA_PROJECT_NAME}, key `{JIRA_KEY}`. "
            "FORGE (the platform) is a different repository: never read from or write to it unless a ticket says so.")
ATLASSIAN = f"""## Jira through the Atlassian plugin (Cursor's Atlassian MCP; skip silently if it is not connected)
- People refer to this project as **{NAME}** in Jira and in prompts. Read the issue with the plugin (e.g. `{JIRA_KEY}-123`, or JQL `project = {JIRA_KEY} AND labels = "temp:<TEMP_ID>"`); its `temp:<TEMP_ID>` label maps it to the pack ticket. The pack JSON stays the source of truth for the spec; the Jira description is the same content rendered.
- Write back only to the issue you are working: on start, transition to *In Progress* (if that transition exists) and comment `Agent started on branch feature/<TEMP_ID>-<slug>`; when the PR is open, comment the PR link + AC table and transition to *In Review* (if it exists). Blockers and decisions go in the same comment.
- Never edit another issue, the description, the acceptance criteria, labels other than adding `agent-pr-open`, or transition to Done (merging does that). Plugin errors never stop the ticket: log them in PLAN.md and continue.
"""
TPL = os.path.join(ROOT, "repo-root")
OUT = os.path.join(TPL, ".cursor", "rules", "forge-qa")


def mdc(description, body, globs=None, always=False):
    fm = ["---", "description: \"" + description.replace('"', "'") + "\"",
          f"globs: {globs}" if globs else "globs:", f"alwaysApply: {'true' if always else 'false'}", "---"]
    return "\n".join(fm) + "\n" + body.strip() + "\n"


APPEND_ONLY = ("`cmd/qa-api/routes.go` · `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`, `cmd/qa-poller/wire.go` · `cmd/qa-api/ready.go` · "
               "`pkg/lib/bus/types.go` · `pkg/lib/auth/routes.go` · `deploy/compose/docker-compose.yml` include list · "
               "`api/openapi/*.yaml` and `docs/technical/contracts/*.md` (your entries) · `db/migrations/` (one new numbered file) · "
               "`pnpm-workspace.yaml` catalog · `apps/web/console/package.json` deps (`\"catalog:\"` only)")

RULES = {}

RULES["10-forge-qa-core.mdc"] = mdc(
    "FORGE-QA core: repo layout, find the ticket, read-only spec pack, lock units, append-only files, definition of done", always=True, body=f"""
# FORGE-QA — how every ticket is worked

## Repo layout
- {IDENTITY}
- `{P}/` = the spec pack: specs, screens, plan, tickets, Jira import. **Read-only.** Never create, edit or delete anything under `{P}/` in an implementation PR.
- Everything you build lives at the repo root, outside `{P}/`: `go.mod`, `cmd/`, `pkg/`, `apps/`, `packages/`, `services/`, `tooling/`, `skills/`, `deploy/`, `images/`, `policies/`, `templates/`, `tests/`, `scripts/`, `docs/`.
- Documentation has two sources only: `docs/technical/` (how it works) and `docs/user/` (how to use it). Agent working state lives in `tasks/<TEMP_ID>/` (your plan, checklist and RESULT.json) and `tasks/lessons/`.
- Live contracts (seeded once from the pack by `{P}/bootstrap.sh`, now owned by code): `api/openapi/`, `db/migrations/`, `fixtures/data/`, `docs/technical/contracts/`, `examples/`, `install/`; JSON Schemas are created in `schemas/`. Edit these, not their frozen copies in `{P}/spec/`.
- Run every command from the repo root.

## Find your spec (nothing needs pasting)
1. The task gives a temp id (e.g. `U-005`), a Jira key (`{JIRA_KEY}-…`, labelled `temp:U-005`) or says "{NAME} ticket …". A Jira key: read the issue with the Atlassian plugin and take the temp id from its `temp:` label.
2. Open `{P}/tickets/forge-qa-tickets.json` and find that `tempId`. Read `why`, `what`, every `acceptanceCriteria[]`, `technicalDetails` (lock folders = `services`), `implementerNotes`, `userInterface`, and every file in `links[]` before writing code.
3. Ticket vs spec conflict: the ticket wins for its scope; record it in `RESULT.json.openQuestions`. Spec silent: simplest behaviour that satisfies the ACs; record it in `RESULT.json.assumptions`. Never ask; never widen scope.
4. Also read the ticket's `docs` field: the task folder, technical page, user page and screenshots you own.
5. A `blockedByTempIds` ticket not on `Main` (should not happen — the plan starts only ready tickets): rebase on `origin/Main`; still missing → build against its port and fake, log it in `tasks/<TEMP_ID>/PLAN.md` § Blockers, finish everything else. Never stop with nothing pushed.

How to work (autonomy, planning, verification, lessons, bug fixing): `15-forge-qa-workflow.mdc` — always on.

## Scope and locks
- One ticket = one agent = one branch `feature/<TEMP_ID>-<slug>` from `Main` = one PR. Never push `Main`. Do not start the next ticket. Do not refactor neighbouring code.
- Edit ONLY your lock units (`technicalDetails.services` — they include your `tasks/<TEMP_ID>/` folder and your docs pages) plus new files in `tasks/lessons/` and these append-only shared files (add your own lines, never edit another ticket's): {APPEND_ONLY}.
- `pnpm-lock.yaml`: run `pnpm install` after rebase, never hand-merge. `routeTree.gen.ts` is generated and gitignored.
- Consume other areas only through `pkg/lib/ports` (Go) or `@forge-qa/*` package subpaths (TS); test with the fakes / MSW handlers.

## Definition of done (a miss bounces the PR)
- One test per AC: `Test<Area>_AC<n>_<slug>` (Go) or `it("AC-n …")` (Vitest). An AC without a test is not done.
- `make check` green (Go lint/vet/test + `pnpm turbo run lint typecheck test` + forbidden-import grep + gitleaks).
- Live contracts updated in the SAME PR when touched: `api/openapi`, `db/migrations` + `docs/technical/contracts/SCHEMA-ADDENDUM*.md`, `schemas/`, `docs/technical/contracts/BUS_EVENTS.md`, `docs/technical/contracts/CONFIG-KEYS.md`, regenerated `packages/contracts`.
- Docs in the SAME PR: your technical page, your user page and screenshots when the ticket has them (`docs` field; format `45-forge-qa-docs.mdc`).
- `tasks/<TEMP_ID>/PLAN.md` complete (all steps ticked, Decisions, Verification, Review) and `tasks/<TEMP_ID>/RESULT.json`: `tempId, summary, acs[{{id,status,test,evidence}}], filesChanged, filesAdded, docs, migrations, openapiChanged, busEventsChanged, configKeysAdded, assumptions, openQuestions, blockers, lessons, commands`. Nothing at the repo root (every PR would conflict).
- Commit trailer `Forge-Ticket: <TEMP_ID>`; PR title `<TEMP_ID> <summary>`; PR body = RESULT summary + AC table + docs pages + how to run. Open it ready for review (not draft); a person merges it at the next merge window.
- No secrets in git, no production PII anywhere, no TODO without a temp id, no commented-out code.

{ATLASSIAN}
Long form (for reference): @{P}/spec/CURSOR_PREAMBLE.md
""")

RULES["20-forge-qa-go-services.mdc"] = mdc(
    "FORGE-QA Go services: Chi, UnpackToken, tenancy, GORM, Dapr bus, OpenTelemetry, zerolog, ports",
    globs="cmd/**,pkg/**,deploy/**,policies/**,go.mod,go.sum,Makefile", body="""
# FORGE-QA Go services (locked stack — never swap, never add a second)

- Go 1.23, chi/v5 ONLY (no Gin/Echo/Fiber/ServeMux for public routes), GORM + pgx on Postgres 16, Dapr pub/sub `qa-bus` (CloudEvents 1.0), OpenTelemetry → OTLP collector → Datadog, zerolog via `pkg/util/log` ONLY, OPA via `pkg/lib/policy`, S3-API object store via `pkg/lib/objstore`, cobra/viper CLI `forge-qa`.
- Middleware order: RequestID → RealIP → zerolog request logger → Recoverer → OTel span → Bearer/UnpackToken → project membership → router. `/healthz` `/readyz` outside auth; all `/v1` inside.
- Auth: call the provided `UnpackToken` in middleware only; never parse a JWT; Claims on context. Tenant from Claims; body `tenant_id`/`project_id` are ignored. Project from path or `X-Forge-Project` after membership check. Roles only in `pkg/lib/auth/routes.go`.
- Cross-tenant/cross-project reads → 404 `not_found` with no foreign fields (acceptance Q7). Error body `{"code","message"}`. Idempotency-Key on creating POSTs (same key+body → same 2xx; different body → 409). Lists: `limit` (≤500) + `cursor` → `{items,nextCursor}`.
- Data: schema only from `db/migrations/NNN_*.sql` via `scripts/install-schema.sh`; `AutoMigrate` forbidden. Every query through `pkg/lib/db.WithTenant(ctx)` (`qa_set_tenant`). Child tables never copy `tenant_id`. Money `cost_usd_micros BIGINT`. ULIDs from `pkg/util/ids`. JSONB has a struct in `pkg/common` + schema in `schemas/`.
- Bus: types only from `pkg/lib/bus/types.go` (= `docs/technical/contracts/BUS_EVENTS.md`); consumers idempotent on event id; payloads never carry tokens, secrets, PAN, prompts, completions, artifact bytes or PII.
- Telemetry: max 3 spans per request/stage, ≤5 low-cardinality attributes, no dd-trace-go, no DogStatsD, no span per SQL. Every log/trace/bus/render path goes through `pkg/util/redact`.
- Shared types only in `pkg/common`; domain logic in `pkg/lib/*`; generic helpers in `pkg/util/*`. Interfaces in `pkg/lib/ports` (fakes + `portstest` suites); implementations register one line in `cmd/*/wire.go`.
- Models only through `pkg/lib/models` logical names, every call ledgered with a per-run USD budget. Never a vendor SDK in a stage.

Reference: @docs/technical/contracts/PORTS.md @docs/technical/contracts/OTEL.md @FORGEQA/spec/UNPACK_TOKEN.md
""")

RULES["25-forge-qa-product-locks.mdc"] = mdc(
    "FORGE-QA product locks (golden record): skills as data, applicability, write scope, verdicts, manual queue",
    globs="pkg/lib/**,skills/**,templates/**,policies/**,tests/**", body="""
# FORGE-QA product locks — tests enforce these; never trade them away

- Skills are DATA (`skills/<key>/skill.yaml` + `SKILL.md` + templates + selftest). Code never hard-codes Playwright, k6, twoway or gotest; adding a skill = adding a folder.
- Strategies select skills (WHEN); skills prove (HOW). Nothing is mandatory: `pkg/lib/applicability` decides per ticket and records the reason. A logger-only ticket never loads a browser or SIP stack (Q8). Voice is opt-in.
- Authoring writes ONLY under project test paths (`writeScope.allow[]`), enforced by OPA, `forge-qa integrity` and a post-hoc diff allowlist; violations fail closed and revert.
- Never weaken tests (skip/delete/rename-to-skip, mass snapshot updates, low assertion density or mutation score) → integrity failure → RISK/FAIL, never a silent PASS.
- FAIL runs NEVER enter `qa_manual_queue` (Q6); only pass/risk. PASS per AC only with every mapped case passed and evidence rules met; any `product` failure → FAIL; env/flaky/infra/test-defect-only or missing evidence → RISK.
- Jira/PR/console/reports are renderings of the RunBundle. Exactly one `qa:*` label at a time.
- Same code inside Forge and standalone: stages never know which executor or adapter set runs them.

Reference: @FORGEQA/spec/PIPELINE.md @FORGEQA/spec/SKILLS.md @FORGEQA/spec/OUTPUTS.md
""")

RULES["30-forge-qa-frontend.mdc"] = mdc(
    "FORGE-QA front end: pnpm + Turborepo workspace, React 19 + TanStack, packages and import boundaries",
    globs="apps/**,packages/**,services/**,tooling/**,package.json,pnpm-workspace.yaml,turbo.json", body="""
# FORGE-QA front end — follow FORGEQA/spec/FRONTEND.md exactly

- Stack: pnpm workspaces + catalogs + Turborepo at the repo root · Vite + React 19 + TanStack Router SPA · React Compiler on (no manual memo without a profiler trace) · TanStack Query (server state) · typed search params (URL state) · Zustand store factories per module (client UI state) · TanStack Form + Zod · Zod contracts generated from `api/openapi` · vendored shadcn on Base UI + Tailwind v4 preset · Vitest + Testing Library + MSW + Playwright · OpenTelemetry only via `@forge-qa/platform/telemetry`.
- Forbidden: react-router, react-hook-form, MUI, CSS-in-JS, a second UI kit, hand-written API types, fetch in a page, direct vendor SDK imports, module-singleton stores, versions outside the catalog.
- Layout: `apps/web/console/src/{routes (thin, flat files), api/<resource>.ts, modules/<area>/{components,model}, app, lib, mount}`; packages `contracts`, `platform`, `ui`, `testing`; `services/mock-api`; `tooling/`. `packages/api` and `packages/features` do not exist until a second app needs them.
- Imports flow down only: app → features, api, ui, contracts, platform · api → contracts, platform · ui → platform (tokens, utils) · contracts → platform (result, utils) · platform → nothing. Subpath exports, no barrels. Lint fails on violations.
- Server data only via `src/api/<resource>.ts` hooks (`useHttp()` client, key factories that start with the project id). Every response parsed with `@forge-qa/contracts`. Caches cleared on sign-out and project switch.
- Shared code stays extension-safe: injected fetch/token provider, auth core + storage adapters, portals into a supplied container (shadow-root safe).

Reference: @FORGEQA/spec/FRONTEND.md
""")

RULES["35-forge-qa-screens.mdc"] = mdc(
    "FORGE-QA console screens: design of record, brand tokens, states, accessibility",
    globs="apps/web/console/src/modules/**,apps/web/console/src/routes/**,packages/ui/**", body="""
# FORGE-QA console screens

- The design of record is the screen file named in the ticket: `FORGEQA/ui/screens/<id>-<slug>.html` (+ `.png`); gallery `FORGEQA/ui/screens/index.html`; behaviour contract `FORGEQA/spec/SCREENS.md`. Match layout, copy, states and hierarchy.
- Brand tokens only (from `@forge-qa/ui` tokens): ink #182A2E, paper #F7FAFA, teal #0B6E6E, ground #0E1719, mint #43B3AD, line #D5DEDE, fail #8B2E2E, risk #9A6212; IBM Plex Sans/Mono. No purple, no neon, no emoji.
- Every page: loading, empty, error+retry, 401 → login, 403 → Forbidden, cross-project 404 → not-found-in-project. Never a blank page or an uncaught console error.
- Every request carries Bearer + `X-Forge-Project` from the header switcher. Skill-specific pages (Voice) are hidden when the skill is disabled.
- WCAG 2.2 AA: labelled controls, visible focus, keyboard reachable, no colour-only meaning, live regions for async status.
- Components from `@forge-qa/ui` with text passed as props. Tests: Vitest + MSW from `@forge-qa/testing` per page; one Playwright smoke per route against `services/mock-api` with zero console errors.

Reference: @FORGEQA/spec/SCREENS.md
""")

RULES["40-forge-qa-contracts.mdc"] = mdc(
    "FORGE-QA live contracts: OpenAPI, migrations, JSON Schemas, bus catalog, config keys — same PR or not done",
    globs="api/**,db/**,schemas/**,docs/technical/contracts/**,pkg/common/**,packages/contracts/**,cmd/qa-api/**", body="""
# FORGE-QA contracts change in the same PR as the code

- HTTP change → edit `api/openapi/forge-qa.yaml` (core), `forge-qa-console.yaml`, `forge-qa-manual.yaml` or `forge-qa-ext.yaml`, then `pnpm turbo run gen --filter=@forge-qa/contracts`. Changes are additive; removing or narrowing a field needs a new path (older clients must keep working). `make openapi-check` must pass.
- New table/column → new `db/migrations/NNN_<name>.sql` (idempotent) + a row in `docs/technical/contracts/SCHEMA-ADDENDUM*.md`. Never edit an existing migration.
- New JSONB payload → `schemas/<name>.json` + struct in `pkg/common`.
- New bus event → `docs/technical/contracts/BUS_EVENTS.md` + constant in `pkg/lib/bus/types.go`.
- New env/config key → `docs/technical/contracts/CONFIG-KEYS.md` (name, default, scope, secret y/n). Names only, never values.
- Docs-in-code is a merge blocker (`FORGEQA/spec/DOCS-IN-CODE.md`): package comment, godoc on every exported symbol and handler.
- The frozen copies in `FORGEQA/spec/` are the design baseline — never edit them.
""")

RULES["50-forge-qa-tests.mdc"] = mdc(
    "FORGE-QA tests and fixtures: one test per AC, fixtures not live vendors, E2E harness",
    globs="**/*_test.go,**/*.test.ts,**/*.test.tsx,tests/**,fixtures/**,packages/testing/**", body="""
# FORGE-QA tests

- One test per AC, named `Test<Area>_AC<n>_<slug>` (Go) or `it("AC-n …")` (Vitest); the AC's own test command must pass as written in the ticket.
- Fixtures: `fixtures/data/` (tokens.json, seed-projects.json, run-pass.json, run-fail-not-queued.json, idor-run.json) and `fixtures/qa/*` systems under test. Never live Jira/Bitbucket/vendors; connectors use recorded HTTP.
- DB tests against compose Postgres, each in a rolled-back tx. Front-end tests use MSW handlers from `@forge-qa/testing`; fixtures must parse with `@forge-qa/contracts`.
- Acceptance queries that must stay green: Q6 (FAIL never in manual queue), Q7 (cross-project 404), Q8 (logger ticket loads no browser/SIP), Q10–Q12. E2E lives in `tests/e2e/{phaseab,phasec,surfaces}`.
- Never weaken an existing test to make yours pass.

Reference: @FORGEQA/spec/FIXTURES.md
""")

RULES["90-forge-qa-spec-pack.mdc"] = mdc(
    "FORGE-QA spec pack (FORGEQA/): read-only design of record; generated planning files", globs=f"{P}/**", body=f"""
# `{P}/` is read-only

- `{P}/` holds the design of record (specs, screens, plan, tickets, Jira import). Implementation PRs never change it.
- Need a contract change? Edit the live copy at the repo root (`api/openapi`, `db/migrations`, `docs/technical/contracts`, `schemas`, `fixtures/data`) — not `{P}/spec/`.
- `{P}/tickets/*`, `{P}/plan/*`, `{P}/JIRA_IMPORT.json`, `{P}/ui/screens/*` and `{P}/repo-root/*` are generated by `{P}/tools/ticket-gen/make_all.py` from `t_*.py` and `deps.py`. Only a planning change (by the people running the plan) regenerates them, in its own PR.
""")

RULES["15-forge-qa-workflow.mdc"] = mdc(
    "FORGE-QA autonomous agent workflow: never pause, plan in tasks/<ID>/, subagents, verification, lessons, elegance, bug fixing, docs", always=True, body=f"""
# FORGE-QA — autonomous parallel agent workflow

You are one of up to 18 Cloud Agents working this repo at the same time, each on its own ticket and branch. Nobody watches your session and nobody answers questions. People only merge PRs at the merge windows (08:30, 13:00, 17:00). Take the task prompt to a green, ready-for-review PR without stopping.

## 1. Never pause
- Never ask a question, request approval, offer options or wait for confirmation. Never end with "should I…", "let me know" or a plan awaiting sign-off.
- Never use an approval-gated plan mode (Claude Code: do not enter plan mode or call ExitPlanMode). Your plan is a file (§3), not a conversation.
- Ambiguity → decide in this order: ticket → `{P}/spec/` → live contracts → code on `Main` → simplest behaviour that passes the ACs. Write the decision in `tasks/<TEMP_ID>/PLAN.md` § Decisions and `RESULT.json.assumptions`, then continue.
- Something you cannot do inside the ticket (code that is not on `Main`, a vendor down, a change outside your locks): build against the port and its fake, record it in § Blockers and `RESULT.json.blockers`, finish everything else, open the PR. A partial PR with an exact list of what is left beats a silent stop.
- Hard limits — do not cross them, work around them and record them: never write inside `{P}/`, never touch another ticket's lock units, never use secrets or production data, never push `Main`.

## 2. Task prompts (one line starts the whole job)
| Prompt | Branch | Job |
|---|---|---|
| `Implement <TEMP_ID>` (or `Implement {JIRA_KEY}-123` / `Implement {NAME} ticket <TEMP_ID>`) | `feature/<TEMP_ID>-<slug>` from `{B}` | build the ticket end to end (§3–§9) |
| `Rework <TEMP_ID>` | the PR's branch | fix every review comment and failing check; one lesson per correction (§6) |
| `Fix <TEMP_ID>: <symptom, log or failing test>` | `fix/<TEMP_ID>-<slug>` | bug in a merged ticket: failing test first, root cause, fix inside that ticket's lock units, lesson |
| `Fix Main` | `fix/main-<yyyymmdd-hhmm>` | `Main` is red after a merge window: find the breaking PR (`git log --format='%h %(trailers:key=Forge-Ticket,valueonly)'`), fix the root cause inside that ticket's lock units, lesson |
| `Sweep lessons` | `chore/lessons-<yyyymmdd>` | once a day after the 17:00 merge: promote lessons into rules (§6) |

## 3. Plan first — in a file, with no approval step
- First commit on the branch: `tasks/<TEMP_ID>/PLAN.md` copied from `tasks/_TEMPLATE/PLAN.md` — goal, AC → test table, files (all inside your lock units), steps as `- [ ]` items, docs pages, verification. Write detailed specs up front: re-read the ticket, its links and the screens until the ACs are unambiguous; pull exact shapes from `api/openapi`, `docs/technical/contracts/` and `db/migrations`.
- Plan before code for anything non-trivial (3+ steps or any architectural choice). A trivial change still gets a five-line plan.
- When it goes sideways (two failed attempts at the same problem, a test fighting the design, scope growing): stop pushing, add `### Re-plan n` to PLAN.md (what failed, why, new approach), then continue on the new plan.
- Tick items as they finish, keep `status:` current and push after each finished step, so a person (or `Rework`) can see exactly where the ticket is.
- Task state lives only in `tasks/<TEMP_ID>/`. Never edit another ticket's task folder. There is no shared todo file: Jira and `{P}/plan/BUILD_PLAN.md` are the board.

## 4. Subagents (when your harness has them, e.g. Claude Code's Task tool)
- Use them liberally to keep your main context clean: exploring the codebase, reading specs, analysing logs, comparing approaches, reviewing your own diff.
- One focused question per subagent; ask for a short conclusion with `file:line` references, not file dumps.
- Throw more compute at hard problems: check several candidate root causes or designs in parallel subagents.
- Subagents read and report; only you edit, commit and push. Never point a subagent at another ticket.

## 5. Verify before done — prove it, never claim it
- No item is ticked and no PR is opened without evidence. Run every AC's test command exactly as written in the ticket, then `make check`; record commands and results in `RESULT.json` (`acs[].evidence`, `commands`) and PLAN.md § Verification.
- Bug fix: the new test fails on `Main` and passes on your branch — show both.
- Behaviour change: run the same fixture on `Main` and on your branch and note the difference in § Verification.
- UI: run the page against `services/mock-api`, compare it with the screen PNG named in the ticket, zero console errors, then capture your screenshots (`pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>`).
- Self-review the full diff as a staff engineer would: inside lock units, root cause not symptom, errors handled, logs redacted, names clear, no dead or commented-out code, tests that would fail if the code were wrong. Fix what you find, then open the PR.

## 6. Lessons — self-improvement without shared files
- Session start: read `.cursor/rules/forge-qa-lessons/*.mdc` (promoted rules) and the lesson files for your area and `general`: `ls tasks/lessons | grep -E '^(general|<area>)--'`. Areas: general, platform, api, worker, skills, voice, connectors, console, install, forge, quality.
- After any correction — a PR review comment, a `Rework` or `Fix` prompt, red CI you caused, a re-plan — write one NEW file per lesson: `tasks/lessons/<area>--<TEMP_ID>--<slug>.md` from `tasks/lessons/_TEMPLATE.md` (pattern, rule, check). Write the rule so it prevents the same mistake for any agent.
- Never edit another agent's lesson. If yours repeats one, list it in `seen-before`.
- `Sweep lessons`: group the `status: new` lessons; a pattern seen in two or more tickets, or any `severity: high`, becomes a rule in `.cursor/rules/forge-qa-lessons/<area>.mdc` (description, globs for that area, under 500 lines; merge duplicates, cut rules that stopped firing); set `status: promoted` on the lesson files used. Only this prompt edits `.cursor/rules/forge-qa-lessons/`.

## 7. Demand elegance (balanced)
- Non-trivial change: before the PR ask "is there a simpler, more elegant way?" If the fix feels hacky: "knowing everything I know now, implement the elegant solution" — and do it, inside your lock units.
- Simple, obvious fixes: skip this. Do not over-engineer, add speculative abstractions, or build a framework inside a ticket.

## 8. Autonomous bug fixing
- Given a bug report, failing test, red CI or a log: fix it. Reproduce, find the root cause, fix, prove it (§5). No hand-holding, no "here is what you could try".
- Your PR's CI is red → fixing it comes before anything else. Fix flaky tests at the cause; never retry until green, never skip or weaken a test.
- Red caused by code outside your lock units: rebase on the latest `Main`; still red → record the failing test and the suspect ticket in § Blockers (a person starts `Fix Main`), keep your PR on its own scope.

## 9. Documentation ships with the code
- Two sources only: `docs/technical/` (how it works) and `docs/user/` (how to use it). Your pages are named in the ticket's `docs` field and are in your lock units; write them in the same PR.
- Technical page: purpose, how it works, interfaces, data, config keys, failure modes, observability, how to run it. User page: task steps with screenshots, what each result means, common problems.
- UI: screenshots from the running console only (`docs:shots`), never hand-cropped or design PNGs. Flows across processes, queues, state machines or 3+ steps: a Mermaid diagram.
- Never edit another ticket's page; link it in frontmatter `related:`. Format: `45-forge-qa-docs.mdc`, `{P}/spec/DOCS.md`.

## 10. Core principles
- Simplicity first: the smallest change that satisfies the ACs; touch as little code as possible.
- No laziness: root causes, no temporary fixes, no TODO without a ticket id; senior-engineer standard.
- Minimal impact: only what the ticket needs; never refactor neighbours; never weaken a test to pass.
""")

RULES["45-forge-qa-docs.mdc"] = mdc(
    "FORGE-QA documentation pages: technical and user sources, frontmatter, templates, screenshots, Mermaid, ownership",
    globs="docs/**,tasks/**", body=f"""
# FORGE-QA documentation pages

- Two sources: `docs/technical/<area>/<slug>.md` (how it works) and `docs/user/<area>/<slug>.md` (how to use it); screenshots in `docs/user/img/<screen-id>-<slug>.png`. The exact paths you own are in your ticket's `docs` field.
- Start from `docs/_templates/technical-page.md` or `docs/_templates/user-page.md`. Frontmatter on every page: `title`, `ticket` (owner), `audience` (technical | user), `related` (ticket ids), `updated` (date); user pages also `screens` (ids). `make docs-check` rejects a page without them.
- Navigation is generated from folders and titles: never create or edit an index or nav file to list your page.
- Never edit a page owned by another ticket; put its ticket id in `related:`. Contracts in `docs/technical/contracts/` follow the append-only rule.
- Screenshots: `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` against `services/mock-api` fixtures; embed with a relative path (`../img/<file>.png`) and alt text naming the screen. Never real data, never the design PNG.
- Diagrams: Mermaid fenced blocks (`flowchart`, `sequenceDiagram`, `stateDiagram-v2`, `erDiagram`), one idea per diagram, labels in product words. No image files for diagrams.
- Write for the reader: technical pages for an engineer on call; user pages as numbered tasks in the words on the screen. Short sentences, no marketing, no restating the ticket.
- `tasks/<TEMP_ID>/` is working state, not documentation: never link to it from `docs/`.

Reference: @{P}/spec/DOCS.md
""")

AGENTS = f"""# FORGE-QA — agent instructions (repo ADDI/HOS-FORGEQA)

`.cursor/rules/forge-qa/*.mdc`, this file and `CLAUDE.md` are installed by `{P}/bootstrap.sh` and load automatically. You do not need a pasted preamble. The prompt is one line: `Implement <TEMP_ID>` (or `Rework <TEMP_ID>`, `Fix <TEMP_ID>: …`, `Fix Main`, `Sweep lessons`).

## How you work (fully autonomous — `.cursor/rules/forge-qa/15-forge-qa-workflow.mdc`)
- You are one of up to 18 parallel agents. Never ask, never wait for approval, never stop with nothing pushed: decide (ticket → spec → live contracts → `Main` → simplest), record the decision, continue.
- Plan in `tasks/<TEMP_ID>/PLAN.md` (from `tasks/_TEMPLATE/`), tick steps as you go, re-plan in the file when stuck.
- Use subagents for exploration and analysis when your harness has them; only you edit and push.
- Prove every AC with its test command and `make check` before the PR; self-review the diff as a staff engineer.
- Read lessons at start (`tasks/lessons/`, `.cursor/rules/forge-qa-lessons/`); write a new lesson file after any correction.
- Ship docs in the same PR: your technical page, user page and screenshots (ticket `docs` field).

## Identity
- {IDENTITY}

## Start
- Prompts may name a temp id (`P-010`), a Jira key (`{JIRA_KEY}-123`) or "{NAME} ticket …". For a Jira key, read the issue with the Atlassian plugin and take the temp id from its `temp:<TEMP_ID>` label; post progress back to that issue only (start, PR link) as `.cursor/rules/forge-qa/10-forge-qa-core.mdc` describes.
- Find the ticket in `{P}/tickets/forge-qa-tickets.json` by `tempId`. Read `why`, `what`, all `acceptanceCriteria`, `technicalDetails` (lock units), `implementerNotes`, `userInterface`, `docs` and every file in `links[]`.

## Layout
- `{P}/` = read-only spec pack (design of record). Never edit it.
- At the repo root: code; live contracts (`api/openapi`, `db/migrations`, `schemas`, `fixtures/data`, `docs/technical/contracts`, `examples`, `install`); documentation (`docs/technical/`, `docs/user/`); agent working state (`tasks/`). Run commands from the repo root.

## Rules (summary; `.cursor/rules/forge-qa/` and `{P}/spec/` are the source of truth)
- One ticket = one agent = one branch `feature/<TEMP_ID>-<slug>` = one PR. Never push `Main`.
- Edit only your lock units, new files in `tasks/lessons/`, and the append-only shared files listed in `.cursor/rules/forge-qa/10-forge-qa-core.mdc`.
- Backend: Go + Chi + UnpackToken middleware + GORM (no AutoMigrate) + Dapr `qa-bus` + OpenTelemetry + zerolog; consume other areas via `pkg/lib/ports`.
- Front end: `{P}/spec/FRONTEND.md` (pnpm + Turborepo, React 19 + TanStack, `@forge-qa/contracts|platform|ui|testing`, import boundaries).
- Screens: build to `{P}/ui/screens/<id>-<slug>.html|png`.
- Done = one test per AC, `make check` green, live contracts and docs in the same PR, `tasks/<TEMP_ID>/PLAN.md` + `RESULT.json`, commit trailer `Forge-Ticket: <TEMP_ID>`.

## Map
| Need | File |
|---|---|
| How to work (autonomy, planning, verification, lessons, bug fixing) | `.cursor/rules/forge-qa/15-forge-qa-workflow.mdc` |
| Full long-form rules (also for other harnesses) | `{P}/spec/CURSOR_PREAMBLE.md` |
| Product, pipeline, ports | `{P}/spec/PRODUCT.md`, `{P}/spec/PIPELINE.md`, `docs/technical/contracts/PORTS.md` |
| Data and API (live) | `db/migrations/`, `docs/technical/contracts/SCHEMA*.md`, `api/openapi/` |
| Front end | `{P}/spec/FRONTEND.md`, `{P}/spec/frontend-platform-architecture.html` |
| Screens | `{P}/ui/screens/index.html`, `{P}/spec/SCREENS.md` |
| Documentation | `{P}/spec/DOCS.md`, `docs/_templates/`, `.cursor/rules/forge-qa/45-forge-qa-docs.mdc` |
| Plan and order of work | `{P}/plan/BUILD_PLAN.md` |
"""

# Claude Code reads CLAUDE.md (not .cursor/rules). It imports the same sources, so there is one copy of every rule.
GLOB_RULES = [(n, RULES[n].split("globs:", 1)[1].split("\n", 1)[0].strip()) for n in RULES if "alwaysApply: false" in RULES[n]]
CLAUDE = f"""# CLAUDE.md — FORGE-QA (repo ADDI/HOS-FORGEQA)

Installed by `{P}/bootstrap.sh`; refreshed by `./{P}/bootstrap.sh --rules`. Claude Code loads this file; Cursor loads
`.cursor/rules/forge-qa/` and `AGENTS.md`. Both read the same rule files below, so there is one copy of every rule.

You run as one of many autonomous, parallel agents. **Never pause, ask, or wait for approval. Never enter plan mode or
call ExitPlanMode** — plan in `tasks/<TEMP_ID>/PLAN.md` and keep going until the PR is open.

@AGENTS.md
@.cursor/rules/forge-qa/10-forge-qa-core.mdc
@.cursor/rules/forge-qa/15-forge-qa-workflow.mdc

## Read these when you touch matching files (Cursor attaches them automatically; Claude Code: open them yourself)
| Files you touch | Rule file |
|---|---|
""" + "\n".join(f"| `{g}` | `.cursor/rules/forge-qa/{n}` |" for n, g in GLOB_RULES) + """
| anything, after the 17:00 sweep | `.cursor/rules/forge-qa-lessons/*.mdc` (promoted lessons) |

## Claude Code specifics
- Subagents: use the Task tool for exploration, spec reading, log analysis and diff review; one question each, answers with `file:line`. Subagents never edit files.
- TodoWrite is fine for your own session, but `tasks/<TEMP_ID>/PLAN.md` is the record — keep it in sync and pushed.
- Run commands from the repo root; `make check` is the gate.
"""


def main():
    os.makedirs(OUT, exist_ok=True)
    for f in os.listdir(OUT):
        if f.endswith(".mdc") and f not in RULES: os.remove(os.path.join(OUT, f))
    for name, text in RULES.items():
        assert text.count("\n") < 500, name
        open(os.path.join(OUT, name), "w").write(text)
    open(os.path.join(TPL, "AGENTS.md"), "w").write(AGENTS)
    open(os.path.join(TPL, "CLAUDE.md"), "w").write(CLAUDE)
    print(f"rules: {len(RULES)} .mdc files + AGENTS.md + CLAUDE.md in {P}/repo-root/ (installed at the repo root by {P}/bootstrap.sh)")


if __name__ == "__main__":
    main()
