---
title: seed-dev and the fixtures
ticket: P-014
audience: technical
related: [P-006, P-007, P-016, P-017, W-018]
updated: 2026-10-07
---
# seed-dev and the fixtures

Acceptance queries Q1 to Q12 and every stage test need projects, tokens, model routes that point at the mock, and real small systems to run tests against. This ticket provides them in two parts: `scripts/seed-dev.sh` (with the Go library `pkg/lib/seed`) fills a schema with synthetic data, and `fixtures/qa/` holds six tiny systems under test that `make e2e-fixtures-up` boots. The static fixture files live in `fixtures/data/`. Everything is synthetic; there are no secrets and no production data.

## How it works

```mermaid
flowchart LR
  F[fixtures/data JSON] --> S[pkg/lib/seed.Run]
  Y[qa.yaml skills.basePack] -. optional .-> S
  S -->|one transaction, INSERT ... ON CONFLICT id DO UPDATE| DB[(schema from db/migrations)]
  SH[scripts/seed-dev.sh] --> C[cmd/seed-dev] --> S
  MK[make seed] --> SH
```

`make schema && make seed` applies the migrations and then the seed. `Run` loads `seed-projects.json`, `tokens.json`, `run-pass.json` and `run-fail-not-queued.json`, and writes in one transaction:

| Table | Rows | Id |
|---|---|---|
| `qa_tenants`, `qa_projects` | t1 and t2; `p-hos` (HOS), `p-loom` (LOOM), `p-other` (OTH) | from the fixture |
| `qa_project_members` | one row per non-expired token and project; a tenant admin (no project ids) is a member of every project of its tenant | `pm-<project>-<subject>` |
| `qa_model_routes` | platform defaults (`project_id` NULL) for the eight logical models, provider `mock`, model `mock-<logical>` | `mr-<logical>` |
| `qa_project_skills` | the base pack for every project (13 skills by default, never `twoway-voice-e2e`) | `ps-<project>-<skill>` |
| `qa_environments` | `local-compose` with capabilities docker, redis, db, browser | `env-<project>-local-compose` |
| `qa_test_assets` | one reusable `gotest-unit` asset on `p-hos` | `ta-p-hos-gotest-unit-1` |
| `qa_runs`, `qa_stage_results`, `qa_run_cases`, `qa_verdicts` | `run-1` (pass, cases AC-1 and AC-3) and `run-fail-1` (fail, no queue row) with stages S00, S01, S02, S10 | `sr-`, `rc-`, `vd-` prefixes |

Every id is deterministic and every write is `ON CONFLICT (id) DO UPDATE`, so a second run raises no unique-key error and leaves every row count unchanged. Stage outputs and verdict payloads go through the model hooks, so they are validated against `schemas/stage-*.json` and `schemas/verdict.json` before they are written. Run times are fixed so the rows do not change between runs.

`--minimal` is for installers: the first tenant, its first project and the tenant admins as members. Nothing else is written. `--qa-yaml FILE` replaces the base pack with `skills.basePack` from that file (a file without the key gives the default pack).

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| CLI | `scripts/seed-dev.sh [--minimal] [--fixtures DIR] [--qa-yaml FILE]` | wraps `go run ./pkg/lib/seed/cmd/seed-dev`; exit 0 ok, 1 failed, 2 usage |
| Go | `seed.Run(ctx, *gorm.DB, seed.Options) (seed.Report, error)` | one transaction; `Report` counts upserts per table |
| Go | `seed.RowCounts(ctx, *gorm.DB)` | row counts of the tables `Run` writes |
| Go | `seed.BasePackFromQAYAML(path)`, `seed.FindFixturesDir(dir)` | |
| Make | `make seed`, `make e2e-fixtures-up`, `e2e-fixtures-down`, `e2e-fixtures-test` | the last three live in `mk/fixtures.mk` |

The `forge-qa seed` command of the CLI calls `seed.Run`; the CLI binary itself is another ticket.

## The fixtures

`fixtures/data/` (the seed reads the first four):

| Path | Use |
|---|---|
| `tokens.json`, `seed-projects.json`, `run-pass.json`, `run-fail-not-queued.json` | tokens, tenants and projects, the seeded runs |
| `idor-run.json`, `manual-evidence-meta.json` | Q7 and manual evidence bodies |
| `tickets/gate/` | 12 gate tickets: `pass-01..06` and six `fail-*` files that each miss exactly one item (why too short, no what, one AC, AC not Given/When/Then, unknown environment, placeholder text) |
| `tickets/ac-samples.json` | 30 AC sufficiency samples, 15 good and 15 bad with a reason |
| `failures/<class>-NN-<slug>.log` | 20 failure logs for S10; the class (`product`, `environment`, `flaky`, `infra`, `test_defect`) is the file name prefix and is not repeated in the log |
| `events/<source>-<event>.valid.json` and `.invalid.json` | Jira, Bitbucket, GitHub and GitLab webhook payloads with a valid and an invalid signature; the secret is the fixed test value in the file, the HMAC-SHA256 covers the payload as compact JSON with sorted keys (GitLab compares the token) |
| `twoway/` | sample TRANSCRIPT, STATS, QA and SCORE artifacts and the template DSL examples from `FORGEQA/e2e-spec/examples` |

`fixtures/qa/` holds the systems under test. Each has a README, a `Makefile` (`build`, `test`, `run`, `selftest-pass`, `selftest-bug`), a `docker-compose.yml`, a Dockerfile (voice-mock needs none outside compose) and `.forge/qa/{qa.yaml, areas.yaml, thresholds.yaml, environments.yaml, MEMORY.md}`.

| Fixture | Stack | Health | Intentional bug (`FIXTURE_BUG=1`) |
|---|---|---|---|
| `web-app` | React 18, Vite 5, routes `/`, `/settings`, `/orders`, one shared `Panel` | `:5173` | image without alt on `/settings` |
| `api-service` | Node, Hono, `openapi.yaml` | `:3001/openapi.json` | `total` renamed to `amount` in responses and spec |
| `go-service` | Go, chi, Redis stream consumer, Postgres table | `:8085/healthz` | tax dropped; exactly the test tagged `// @ac AC-2` fails |
| `logger-service` | Go, stdin to stdout JSON, heartbeat; no HTTP, no UI, no voice | stdout heartbeat | error entries dropped; `AC-2` fails |
| `voice-mock` | Go fake of `twoway` | `--version` | SCORE csat score out of range, exit 1 |
| `python-service` | FastAPI, pytest | `:8000/docs` | gold discount removed |

`FIXTURE_FLAKY=1` turns on one flaky test per fixture: it fails its first attempt and passes the retry (a marker file in the temp directory), for classification tests.

`voice-mock` accepts the flags of the real tool (`-gotest -listen -out -dest -wav -bucket -template`, plus `-version`). With `-bucket disk` it writes `<tid>.json`, `<tid>_stats.json`, `<tid>_qa.json` and `<tid>_score.json` into the directory of `-out`, prints `TransactionID`, `ServerCID` and `ClientCID`, evaluates the template (the DSL of `FORGEQA/spec/VOICE-TWOWAY.md`: sources, dot paths, `[i]`, `[]`, map keys, `{APP.*}`, all operations) and exits 0 when every test passes and 1 otherwise. Ids derive from the WAV, destination and template name, so identical inputs give identical output. Any other bucket is refused with exit 2. `-mkwav PATH` writes a silent WAV for self-tests.

`go-service` and `logger-service` are separate Go modules (their dependencies stay out of the root `go.mod`); `web-app` and `api-service` use npm with a lock file; `python-service` installs into `.deps` with pip. `voice-mock` is part of the root module so `go test ./fixtures/qa/voice-mock/...` runs it.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `DATABASE_URL` | the compose database | `seed-dev.sh`; the role must not be filtered by row level security (owner or superuser) | yes in production |
| `QA_FIXTURES_DIR` | found from the repository | `pkg/lib/seed` | |
| `FIXTURE_BUG`, `FIXTURE_FLAKY` | unset | every fixture | |
| `HEALTH_TIMEOUT` | 90 | `fixtures/qa/fixtures.sh` | |
| `HEARTBEAT_MS`, `HEARTBEAT_FILE` | 1000, unset | `logger-service` | |

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| `DATABASE_URL` unset or unreachable | nothing is written | exit 2 or 1 and the error on stderr |
| The role is `forgeqa_app` | row level security rejects the master tables | `seed-dev: ... violates row-level security policy`, nothing written (one transaction) |
| The database already holds a project with the key HOS under another id | the unique key raises | the seed fails and rolls back; seed an empty schema or delete that row |
| Docker is missing or a port is taken | `fixtures.sh up` reports the fixture and its log (`/tmp/qa-fixture-<name>.up.log`) | exit 1 |
| A fixture does not answer within 90 s | `fixtures.sh health` names it | exit 1 |

## Observability

`seed-dev` prints one line per table with the rows upserted. `fixtures.sh` prints `health: <fixture> ok`. The logger fixture prints one JSON line per entry and a heartbeat, which is also its healthcheck.

## Run and test locally

```bash
export DATABASE_URL=postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable
make schema && make seed
scripts/seed-dev.sh --minimal

go test ./pkg/lib/seed/... ./fixtures/qa/...                # unit tests and the inventory
go test -tags integration ./pkg/lib/seed/...                # seed against a scratch schema
make e2e-fixtures-test                                       # every fixture's own make test
make e2e-fixtures-up && make e2e-fixtures-down               # boot and stop the six systems
go test -tags e2e ./fixtures/qa -run AC3_E2E -timeout 15m    # boot and poll within 90 s
```
