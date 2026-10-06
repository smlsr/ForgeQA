# MEMORY.md — project memory, scout, clarification (vFINAL-3)

Each project has a MEMORY: typed entries in `qa_memory_entries` rendered to a `MEMORY.md` in
fixed section order. Planning and authoring stages inject the highest-value entries within a
token budget (`memory.injectTokens`, default 6000); sections `build_run`, `test_commands`, `do_not`
are always injected. The system learns; humans confirm.

## Sections (fixed order)

| section | holds | injected into |
|---|---|---|
| purpose | what the product/service is for (1–3 lines) | S03b S06 |
| services | service names, ports, repos, owners, kind (api|worker|ui|logger|voice…) | S03 S03b S05a |
| build_run | how to build and run locally (exact commands, compose files, env) | S03b S08 S09 (always) |
| test_commands | exact test commands per package/framework, how to run one test | S05 S08 S09 (always) |
| environments | env names, URLs, capabilities (docker, redis, sip, browser…), healthchecks, seed commands | S06 S09 |
| seed / data_and_fixtures | fixtures, datasets, seed scripts, synthetic data conventions | S06 S08 |
| observe | where logs/metrics/traces are, query examples, dashboards | S06 S09 S10 |
| areas | area taxonomy notes, ownership | S03 |
| conventions | naming, test layout, assertion style, PR rules | S08 |
| known_flakes | tests/paths with flake history and mitigation | S05 S10 |
| glossary | domain terms | S02 S06 |
| decisions | durable QA decisions ("we don't load-test staging") | S06 |
| qa_answers | answered clarifications (confidence 1.0) | S03b S06 |
| voice | routes, channel mapping, greeting lead-in, DTMF mode (only if twoway enabled) | S06 voice |
| strategies | strategy/skill decisions and learning outcomes | S06 |
| do_not | hard vetoes ("never run k6 against staging", "never edit XServer/**") | all (always) |

Entry `{id, project_id, section, body, status active|proposed|stale|retired, confidence 0–1,
use_count, source {kind human|scout|clarification|run_learning|import|onboarding, runId, actor,
file}, version, updated_at}`.

## Learning rules
- A test command that worked, a flaky test, an environment quirk, a route discovered → `proposed` entry.
- A `proposed` entry used successfully twice → confidence +0.2 (max 0.9); humans confirm to 1.0.
- An entry whose fact fails twice → `stale`; stale entries are not injected; humans retire or fix.
- Clarification answers land as `qa_answers` with confidence 1.0 so the question is never asked twice.
- The agent may not invent `build_run`/`test_commands` after one refused clarification: it marks the step blocked.

## Scout (`pkg/lib/scout`, `POST /v1/scout` → `qa_scout_runs`)
Reads the repo(s) via the SCM connector or local_fs: languages, frameworks, CI files, Makefile
targets, README/AGENTS.md/CONTRIBUTING run commands, Dockerfiles, compose, OpenAPI files,
migrations, env examples, test roots, voice paths. Produces `ScoutReport` (schema
`schemas/scout-report.json`) and MEMORY proposals (one per fact, section-typed) plus
proposals for areas, environments, test commands, connectors and skills. The console `/qa/scout`
shows a diff vs current MEMORY; humans apply per line. Scout runs on setup, on demand, and
nightly when `scout.nightly: true`; nightly runs only propose.

## Sync
`memory.sync: store_only | repo_file | both`. With `repo_file|both`, `.forge/qa/MEMORY.md` in the
repo is imported as proposals on change (webhook/poll) and confirmed entries are written back by
PR limited to that file. Store is always the source of truth for injection.

## Clarification loop (`qa_clarifications`)
`ClarificationRequest {id, run_id, stage, questions[{n, text, why, blocks[stepIds]}], status open|answered|assumed|expired, channel[console|jira|slack]}`.
Emitted by S03b/S06 when a step or a later run depends on an unknown (how to run, test command,
env reach/seed, service boundary). Delivered to the workbench, as a numbered Jira comment
(answer with `/forge-qa answer <n> "…"`), Slack. Run state `awaiting_clarification`. Steps not
depending on the answer are still produced. `clarification.mode assume_and_flag` lets unattended
runs continue with recorded assumptions and a RISK note. Expiry `clarification.ttlHours` (72) →
`expired`, run `kicked_back` with the open questions in the comment.
