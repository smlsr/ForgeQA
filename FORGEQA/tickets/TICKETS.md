# FORGE-QA vFINAL-3 — all 145 tickets
Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa · spec pack **FORGEQA/** · generated 2026-10-01 from `FORGEQA/tickets/forge-qa-tickets.json` · execution order: `FORGEQA/plan/BUILD_PLAN.md`

| tempId | summary | layer | wave | blocked by |
|---|---|---|---|---|
| P-001 | Monorepo skeleton: Makefile, qa-api healthz/readyz, compose, lint gates | backend | 0 | — |
| P-002 | CI pipeline: make ci on Bitbucket Pipelines with GitHub Actions mirror | backend | 1 | P-001 |
| P-003 | pkg/common shared types, enums, IDs and spec/schemas JSON Schemas | backend | 1 | P-001 |
| P-004 | pkg/util: zerolog helper, redaction, ULIDs, clock, retry, fs helpers | backend | 1 | P-001 |
| P-005 | OpenTelemetry helper, collector compose, span budget, metric catalog | backend | 2 | P-004 |
| P-006 | Schema install script applying sql/001–004, qa_set_tenant, idempotency | backend | 1 | P-001 |
| P-007 | GORM models for all qa_* tables, tenant session hook, isolation tests | backend | 2 | P-003, P-006 |
| P-008 | Chi middleware: UnpackToken auth, membership, roles, errors, pagination | backend | 3 | P-004, P-007 |
| P-009 | API keys for CLI/CI: create-once keys, hashing, roles, expiry, revocation | backend | 4 | P-008 |
| P-010 | Dapr qa-bus pub/sub, CloudEvents publisher/subscriber, type catalog, dedupe | backend | 2 | P-003, P-004 |
| P-011 | Secret vault: AES-GCM store, secret_ref resolver, write-only API | backend | 4 | P-008 |
| P-012 | Object store adapter (S3/GCS/fs), evidence keys, artifact index, signed URLs | backend | 4 | P-008, P-018 |
| P-013 | Model router: logical models, providers, JSON-mode, pricing, ledger, budgets | backend | 3 | P-007, P-010, P-018 |
| P-014 | seed-dev fixtures and fixtures/qa systems under test (6 tiny projects) | backend | 3 | P-007 |
| P-015 | Config engine: schemas, DB revisions, precedence merge, rollback, repo sync | backend | 4 | P-008, P-010 |
| P-016 | Policy engine: embedded OPA, qa.rego write-scope and tool rules, fail-closed | backend | 3 | P-004, P-018 |
| P-017 | Sandbox adapter: interface, docker impl, host dev mode, egress and write scope | backend | 3 | P-004, P-018 |
| P-019 | Living docs toolchain: technical and user MkDocs sites, Mermaid, docs check | backend | 1 | P-001 |
| P-018 | Ports: every engine/adapter interface + in-memory fakes + conformance suites | backend | 2 | P-003 |
| A-001 | Projects, members, tenants, archive and audit API with tenancy enforcement | backend | 4 | P-008, P-018 |
| A-002 | Runs API: start (lock, pass, idempotency), list, detail, SSE, cancel, resume | backend | 4 | P-008, P-010, P-018 |
| A-003 | Work queue API and dashboard counters | backend | 4 | P-008 |
| A-004 | Tickets API: one parser (Jira/paste/JSON/file), workbench GET/PUT, gate, link | backend | 4 | P-008, P-018, P-014 |
| A-005 | Skills API: catalog, project pins, import, selftest, manifest, delete guard | backend | 4 | P-008, P-018 |
| A-006 | Library API: list, search by AC text, approve/retire, versions, provenance | backend | 4 | P-008, P-018 |
| A-007 | Manual queue API: enqueue rule (FAIL never), list, accept/reject, SLA | backend | 4 | P-008, P-010, P-018 |
| A-008 | Manual-only sessions and per-AC marks | backend | 5 | A-007 |
| A-009 | Manual evidence files: upload, list, stream, delete with limits | backend | 6 | A-008, P-012 |
| A-010 | Manual submit: overall pass/fail/accept_risk/request_test_fix with AC rule | backend | 6 | A-008 |
| A-011 | Plan API and approvals inbox: approve/rework plan, generic approval kinds | backend | 4 | P-008, P-018 |
| A-012 | Test steps API: revisions, comments, English rework, accept/reject, Jira write | backend | 4 | P-008, P-018 |
| A-013 | Clarifications API: list, answer, resume run, memory qa_answers | backend | 4 | P-008, P-018 |
| A-014 | Applicability override API and strategy selections read API | backend | 5 | P-008, P-015 |
| A-015 | Memory and Scout API: entries, confirm/reject, render, import, scout run/apply | backend | 4 | P-008, P-018 |
| A-016 | Strategies API: CRUD, versions, proposals list/decide, human propose | backend | 5 | P-008, P-015, P-018 |
| A-017 | Inventory, Areas, Regression plans and Schedules API | backend | 5 | P-008, P-015 |
| A-018 | Voice API: scenarios, compile/run/replay/promote, routes, artifacts, gating | backend | 4 | P-008, P-018 |
| A-019 | Repository API: tree, file, blame, PRs, search, propose test-path patch | backend | 4 | P-008, P-018 |
| A-020 | Reports, outputs and bundle API: ledger, monthly, changelog, CSV, renders | backend | 5 | P-008, P-012, P-018 |
| A-021 | Connectors, environments, models, setup wizard and notifications API | backend | 5 | P-011, C-001, P-014 |
| A-022 | Datasets and custom verifiers API | backend | 4 | P-008, P-018 |
| A-023 | Intake webhooks (signed, audited) and the /forge-qa command endpoint | backend | 4 | P-008, P-010, P-018, P-014 |
| A-024 | Merged /openapi.json, readiness aggregation, docs page, route coverage test | backend | 4 | P-008 |
| W-001 | Worker skeleton: bus subscriber, pipeline runner, awaiting/resume, stub stages | backend | 3 | P-007, P-010, P-018 |
| W-002 | RunBundle writer, ledger recorder, events.jsonl, artifacts index, export | backend | 5 | P-012 |
| W-003 | S00 intake: ticket sources, config, pass numbering, lock, marker, noop tracker | backend | 5 | W-001, A-004 |
| W-004 | S01 completeness gate: structural rules, semantic rubric, kick-back rendering | backend | 5 | W-001, A-004 |
| W-005 | S02 AC sufficiency judge: rubric scoring, rewrites, proposed ACs, auto-apply | backend | 4 | W-001 |
| W-006 | S03 impact analysis and area tagging (symbols, diff, OpenAPI, schema) | backend | 4 | W-001 |
| W-007 | S03b code brief: read-only whole-repo research worker with budget | backend | 4 | W-001 |
| W-008 | S04 complexity scores and blast radius: deterministic factors, Jira fields | backend | 4 | W-001 |
| W-009 | S05 inventory indexer: frameworks, test parsing, incremental cache, flake scores | backend | 4 | W-001 |
| W-010 | S05 reuse engine (library-first) and regression selection (TIA) | backend | 5 | W-009, W-011 |
| W-011 | S05a applicability engine: nothing mandatory, voice strictly opt-in, overrides | backend | 3 | P-018 |
| W-012 | Strategy selection engine: signals, maturity, history, vetoes, gaps → proposals | backend | 3 | P-018 |
| W-013 | S06 plan generator: cases, RTM, environments, data needs, gates, Jira attachment | backend | 4 | W-001 |
| W-014 | S06 English test steps: revisions, diff, rework mode, comments, accept | backend | 5 | W-013 |
| W-015 | Clarification engine: questions, delivery, parking, answers, assume mode | backend | 4 | W-001 |
| W-016 | S07 authoring ticket: Forge-format render, split by kind, inline or sub-tasks | backend | 4 | W-001 |
| W-017 | S08 authoring worker: harness adapter, skill injection, RESULT.json, commit, PR | backend | 4 | W-001, W-018 |
| W-018 | Integrity: forge-qa integrity checks, post-hoc diff, mutation smoke, OPA wiring | backend | 3 | P-018 |
| W-019 | S09 execute and capture: skill runners, evidence rules, probes, retries, budget | backend | 4 | W-001 |
| W-020 | S10 analyze: classification, per-AC verdict, gates, pass diff, analyst notes | backend | 4 | W-001 |
| W-021 | S11 dispose: render engine, Jira/PR write plan, queue XOR kick-back, assets | backend | 4 | W-001 |
| W-022 | Re-entry modes: retest, test_fix, replan, steps_rework, regression, resume | backend | 5 | W-001, A-002 |
| W-023 | Approvals engine handlers: plan, steps, risk, costly skill, proposal, memory | backend | 5 | A-011, W-001 |
| W-024 | Memory engine: entries, injection budget, learning, render, import, repo sync | backend | 3 | P-007, P-018 |
| W-025 | Scout engine: repository scan to ScoutReport and proposals; nightly propose-only | backend | 4 | P-017 |
| W-026 | Learning engine: proposals from gaps, verifiers, patterns, failures, humans | backend | 3 | P-018, P-007 |
| W-027 | Library engine: registration, fingerprints, approval, stats, retire, search | backend | 3 | P-007, P-018 |
| W-028 | Synthetic datasets engine: schema-driven generation, seeds, versions | backend | 3 | P-007, P-018 |
| W-029 | Recording service: Playwright video, desktop ffmpeg capture, WebVTT chapters | backend | 4 | P-017 |
| W-030 | Observability verifiers: logs, metrics, statistics, traces as evidence | backend | 4 | P-017 |
| W-031 | Custom verifier tools: manifest, sandboxed run, evidence, registration | backend | 4 | P-017 |
| W-032 | Golden-eval framework for stage prompts: fixtures, rubric, determinism, cost | backend | 5 | P-013, W-005 |
| K-001 | Skill registry and runtime: manifests, loader, project pins, selftest, Q8 guard | backend | 4 | P-017 |
| K-002 | Unit framework skills: gotest-unit, vitest-unit, pytest-unit, junit-unit | backend | 5 | K-001, K-013, P-014 |
| K-003 | playwright-ui skill: video/trace/HAR, axe and visual hooks, Playwright MCP | backend | 5 | K-001, K-013, W-029 |
| K-004 | API request skills: playwright-api and python-api-pytest with schema validation | backend | 5 | K-001, K-013 |
| K-005 | API contract skills: openapi-schemathesis, spectral-oasdiff, pact-contract | backend | 5 | K-001, K-013 |
| K-006 | k6-perf skill: thresholds from NFR ACs, scripts, summary JSON, load guardrails | backend | 5 | K-001, K-013 |
| K-007 | Security skills: zap-baseline scan and sast-pack (semgrep, gitleaks, trivy) | backend | 5 | K-001, K-013 |
| K-008 | Accessibility and visual skills: axe-a11y and lostpixel-visual baselines | backend | 5 | K-001, K-013 |
| K-009 | promptfoo-ai skill: eval suites for AI features with judge and dataset inputs | backend | 5 | K-001, K-013 |
| K-010 | observability-logs-metrics skill: author observation assertions from steps | backend | 5 | K-001, W-030 |
| K-011 | Injector skills: redis, kafka, http-webhook inject and db-seed-and-query | backend | 5 | K-001, K-013, W-028 |
| K-012 | Utility skills: cli-golden, synthetic-data, recording, manual, custom-verifier | backend | 5 | K-001, W-028, W-029, W-031 |
| K-013 | Skill images: Dockerfiles per family, pinned digests, CI build and scan | backend | 2 | P-002 |
| V-001 | Voice scenario schema and writer: multi-language turns, expectations, routes | backend | 3 | P-018 |
| V-002 | TTS adapters: Google, Deepgram, Azure and mock with caching and voice selection | backend | 3 | P-018 |
| V-003 | WAV authoring for twoway: stereo 8 kHz, channel mapping, μ-law, DTMF, lead-in | backend | 3 | P-018 |
| V-004 | twoway template compiler and linter with the extensible artifact registry | backend | 3 | P-018 |
| V-005 | twoway driver: route catalog, invocation, ports, bucket artifacts, ingestion | backend | 3 | P-018, K-013 |
| V-006 | Agent-side voice assertions: WER, chrF/judge, timing, trends; merged result | backend | 3 | P-018 |
| V-007 | Voice replay: two-column transcript HTML, timeline, audio, twoway-native results | backend | 3 | P-018 |
| V-008 | twoway-voice-e2e skill and S06/S08/S09/S10 stage integration | backend | 6 | P-014, P-017, V-001, V-002, V-003, V-004, V-005, V-006, V-007, W-014, W-017, W-019, K-001 |
| V-009 | Suite promotion PR into the ADDI repo and route requests for missing routes | backend | 5 | V-004, C-006 |
| C-001 | Connector framework: tracker/SCM interfaces, registry, probe, recorded HTTP | backend | 3 | P-005, P-007, P-018 |
| C-002 | Jira Cloud and DC connector: issues, comments, labels, fields, transitions, poll | backend | 5 | C-001, A-004 |
| C-003 | Bitbucket Cloud and DC SCM connector: PRs, comments, build status, webhooks | backend | 4 | C-001 |
| C-004 | GitHub SCM connector: App/PAT auth, check runs, comments, webhooks, Action | backend | 4 | C-001 |
| C-005 | GitLab SCM connector: MR notes, commit statuses, webhooks, browse, CI template | backend | 4 | C-001 |
| C-006 | Git operations library and local_fs SCM: clone, branch, commit trailers, push | backend | 4 | C-001 |
| C-007 | qa-poller: Jira/PR writes, comment commands, polling loops, schedules, SLA sweep | backend | 5 | C-001, C-008, A-023 |
| C-008 | Notifications: Slack, Teams, email, generic webhook with templates and redaction | backend | 3 | P-010, P-018 |
| C-009 | Jira Rovo MCP tracker connector for Forge deployments with REST fallback | backend | 6 | C-002 |
| C-010 | Repository service: tree, file, blame, PRs, code search, test-path proposals | backend | 5 | C-006, P-016 |
| C-011 | Reports engine: ledger aggregations, monthly report, weekly changelog, CSV | backend | 3 | P-007, P-018 |
| C-012 | Jira setup: custom fields, transitions bootstrap and template conformance check | backend | 6 | C-002, P-015 |
| U-020 | Front-end workspace: pnpm catalogs, Turborepo, tooling presets, boundary lint | ui | 1 | P-001 |
| U-016 | packages/contracts: Zod schemas generated from spec/openapi, drift check | ui | 3 | U-020, U-018 |
| U-018 | packages/platform: HTTP client, auth core + adapters, SSE, telemetry, result | ui | 2 | U-020 |
| U-015 | packages/ui: tokens, vendored shadcn on Base UI, Tailwind v4 preset, patterns | ui | 2 | U-020 |
| U-019 | packages/testing + services/mock-api: MSW handlers, fixtures, local API | ui | 4 | U-016 |
| U-001 | Console app shell: TanStack Router SPA, providers, auth, switcher, nav | ui | 5 | U-015, U-016, U-018, U-019 |
| U-017 | Console api layer: TanStack Query queries, mutations, keys per resource | ui | 5 | U-016, U-018, U-019 |
| U-002 | Dashboard and Work queue screens with live stage chips | ui | 6 | U-017, U-001, A-003 |
| U-003 | Manual QA inbox and Manual review page: marks, evidence upload, submit rules | ui | 7 | U-017, U-001, A-010, A-009 |
| U-004 | Ticket workbench: paste/load, gate, code brief, steps editor, AI rework, Jira | ui | 6 | U-017, U-001, A-004, A-012, A-013 |
| U-005 | Run detail and output previews: stages, AC matrix, evidence, integrity, diff | ui | 6 | U-017, U-001, A-020, A-014 |
| U-006 | Plan review: cases, RTM, applicability overrides, selections, approve/rework | ui | 6 | U-017, U-001, A-011, A-014 |
| U-007 | Inventory, Library and Datasets screens | ui | 6 | U-017, U-001, A-017, A-006, A-022 |
| U-008 | Strategies (editor, versions, proposals review) and Skills screens | ui | 6 | U-017, U-001, A-016, A-005 |
| U-009 | Memory, Scout review, Areas & regression and Schedules screens | ui | 6 | U-017, U-001, A-015, A-017 |
| U-010 | Voice Scenario Studio: timeline, compile lint, run, replay, routes, artifacts | ui | 6 | U-017, U-001, A-018 |
| U-011 | Repository browser: tree, file viewer, blame, PRs, search, propose patch | ui | 6 | U-017, U-001, A-019 |
| U-012 | Reports (ledger, trends, monthly, changelog, export) and Audit screens | ui | 6 | U-017, U-001, A-020 |
| U-013 | Setup wizard and Configuration: integrations, vault, environments, models, YAML | ui | 6 | U-017, U-001, A-021, P-015, P-009 |
| U-014 | Approvals inbox, Clarifications, Steps browser and Tenants admin screens | ui | 6 | U-017, U-001, A-011, A-013, A-012 |
| I-001 | CLI forge-qa: run/phase/steps/memory/skills/library/integrity/doctor/jira/export | backend | 5 | A-024, P-009, W-018 |
| I-002 | All-in-one: serve --all with embedded console, images, compose, release | backend | 6 | I-001, C-007, K-013, U-001, W-001 |
| I-003 | install.sh, upgrade/backup/uninstall, systemd unit, cloud-init (Go re-target) | backend | 7 | I-002 |
| I-004 | Helm chart, k8s-job sandbox implementation, ExternalSecrets, HPA | backend | 7 | I-002, P-017 |
| I-005 | GCP Terraform: Cloud Run/GKE, Cloud SQL, GCS, Pub/Sub, Memorystore, secrets | backend | 7 | I-002 |
| I-006 | CI includes: Bitbucket pipe, GitHub Action, GitLab template and forge-qa ci mode | backend | 6 | I-001, C-003, C-004, C-005 |
| I-007 | Installer CI on clean VM, system-works gate script, forge-qa doctor checks | backend | 8 | I-003, E-005 |
| F-001 | Forge adapters: sandbox-agent, evidence service, OPA, Bifrost, Rovo tracker | backend | 7 | P-017, C-009, P-012, W-017, P-016 |
| F-002 | Forge executor: Temporal activity per stage, console mount, F-160 supersession | backend | 8 | F-001, U-001, W-001 |
| F-003 | Parity suite: identical outputs across standalone worker and Forge activities | backend | 9 | F-002, E-005, V-008 |
| E-002 | Security hardening: redaction proofs, secret scans, upload limits, IDOR fuzz | backend | 8 | E-005 |
| E-003 | Docs and runbooks: getting started, concepts, guides, reference, ADRs, help | backend | 8 | I-003, U-013, I-001 |
| E-004 | Performance and limits: API load test, worker concurrency, indexes, sweepers | backend | 8 | E-005 |
| E-001 | E2E harness + Phase A/B: gate, judge, plan, steps rework, clarifications | backend | 6 | P-012, P-016, P-017, W-003, W-004, W-005, W-006, W-007, W-008, W-010, W-012, W-014, W-015, W-016, W-024, W-025, W-027, A-002, A-004, A-012, A-013, C-002, P-014, K-001 |
| E-005 | E2E Phase C: PASS/FAIL/RISK, Q6/Q8/Q10–Q12, re-entry, manual QA, webhooks | backend | 7 | E-001, W-017, W-019, W-020, W-021, W-022, W-023, W-026, W-030, W-031, K-002, K-010, K-011, K-012, C-003, C-004, C-005, C-007, A-007, A-009, A-010, A-017, A-023, W-002, C-011, A-020 |
| E-006 | E2E surfaces: web UI, API contract, voice, console smoke, all-in-one mode | backend | 8 | E-001, K-003, K-004, K-005, K-006, K-007, K-008, K-009, V-008, U-002, U-003, U-004, U-005, U-006, U-007, U-008, U-009, U-010, U-011, U-012, U-013, U-014, U-015, I-002, A-001, A-005, A-006, A-008, A-015, A-016, A-018, A-019, A-021, A-022, C-010, C-012 |

---

# platform — Platform core + ports


## P-001 — Monorepo skeleton: Makefile, qa-api healthz/readyz, compose, lint gates

**Layer** backend · **Priority** Highest · **Wave** 0 · **Blocked by** —  
**Lock units** `cmd/qa-api`, `Makefile`, `deploy/compose`, `images/qa-api`, `scripts/forbidden.sh`, `VERSION`, `versions.yaml`, `README.md`, `.gitignore`, `tasks/P-001`, `docs/technical/platform/monorepo-skeleton.md`

**Why.** Every later ticket assumes a tree that compiles, a Makefile with fixed target names, a compose file that boots the sidecars, and a health endpoint that proves the install. Cloud Agents start with zero context; if the skeleton is loose (no lint config, no forbidden-import check, no VERSION), each agent invents its own conventions and the 130 tickets that follow diverge. This ticket freezes the mechanics once.

**What.** Create the repo skeleton at the root of ADDI/HOS-FORGEQA exactly as FORGEQA/spec/MONOREPO.md (FORGEQA/ — the read-only spec pack — and the bootstrap-seeded api/openapi, db/migrations, fixtures/data, docs/technical/contracts, examples and install already exist: do not move or edit them; add FORGEQA/** to the lint/test ignore lists): go.mod (module bitbucket.org/ttec-digital-ip/hos-forgeqa, Go 1.23), `cmd/qa-api/main.go` starting a Chi router on QA_HTTP_ADDR (:8080) with GET /healthz → 200 {status:ok} and GET /readyz → 200 {status:ok, checks:{db:'skipped'}} (checks filled by later tickets; readyz returns 503 when any registered check fails). Add `VERSION` (0.1.0), `versions.yaml` (image/tool digest table, initially postgres:16, minio, redis:7, daprio/daprd, otel/opentelemetry-collector-contrib pinned), `.golangci.yml` (govet, staticcheck, errcheck, gofmt, goimports, revive with exported-comment rule), `.editorconfig`, `Makefile` with targets build · test · lint · check · ci · compose-up · compose-down · schema · seed · e2e · gen-api · forbidden (grep gate) — each target documented in a `help` target. `deploy/compose/docker-compose.yml` with postgres:16 (db forgeqa/forgeqa), minio + console, redis, dapr placement, otel-collector (config placeholder from deploy/otel/collector.yaml), unpack-stub placeholder service, and qa-api built from `images/qa-api/Dockerfile` (multi-stage, distroless, non-root). `scripts/forbidden.sh` fails when any of these appear outside allowed paths: gin-gonic, labstack/echo, gofiber, gorilla/mux, dd-trace-go, AutoMigrate, `fmt.Print` in cmd/ or pkg/, nats.Connect, `redis.NewClient` outside pkg/lib/bus. `make check` = gofmt + vet + golangci-lint + go test ./... + forbidden + every target listed in `CHECK_TARGETS` (the Makefile ends with `-include mk/*.mk`; later tickets add gates as their own `mk/<name>.mk` files without editing the Makefile). Add `api/openapi/forge-qa.yaml` /readyz path in this PR. Add root README.md (5-command quick start and links to `docs/technical/` and `docs/user/`, the only two documentation sources) and `.gitignore` (bin/, node_modules/, .turbo/, coverage/, reports/). No domain routes, no auth, no schema in this ticket.

**Out of scope.** auth middleware; schema apply; Dapr components (P-010); console

**Acceptance criteria**

- **AC-1** [happy] Given a clean checkout with docker available, when `make compose-up` then `curl localhost:8080/healthz`, then HTTP 200 with JSON body exactly {"status":"ok"} and the compose stack shows postgres, minio, redis, dapr placement, otel-collector and qa-api healthy.
- **AC-2** [happy] Given the stack is up, when GET /readyz, then 200 with {status:ok, checks:{}} and, when a registered readiness check returns an error in a unit test, then /readyz returns 503 with the failing check name in `checks`.
- **AC-3** [negative] Given a file under cmd/ that imports github.com/gin-gonic/gin or calls db.AutoMigrate, when `make forbidden` runs, then it exits non-zero naming the file and the forbidden token.
- **AC-4** [negative] Given no Authorization header, when GET /v1/anything, then 404 or 401 (no /v1 routes exist yet) while /healthz stays 200 — proving health is outside any future auth group.
- **AC-5** [happy] Given `make check` on this PR, when run, then gofmt, go vet, golangci-lint, `go test ./...` (including cmd/qa-api healthz and readyz unit tests) and the forbidden grep all pass with exit 0.
- **AC-6** [edge] Given `make help`, when run, then every Makefile target is listed with a one-line description, and `make build` produces ./bin/qa-api that prints the VERSION file content with `--version`.

**Technical.** API: additive: GET /healthz 200; GET /readyz 200/503 · Migration: none · Idempotency: n/a · Config keys: QA_HTTP_ADDR, LOG_LEVEL · Vendors: —

**Implementer notes.** Chi only. Use chi/v5 `middleware.Heartbeat` is NOT acceptable for readyz — implement a `readiness.Registry` in cmd/qa-api/ready.go that later tickets register into (db, bus, objstore, vault). Dockerfile: `golang:1.23` build → `gcr.io/distroless/static`. Compose network name forge-qa. Keep versions.yaml the single source of image tags; compose reads them via `${VAR}` from a generated .env (script `scripts/versions-env.sh`).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-001/` · technical `docs/technical/platform/monorepo-skeleton.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-001/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/monorepo-skeleton.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [MONOREPO](FORGEQA/spec/MONOREPO.md), [OpenAPI core](api/openapi/forge-qa.yaml), [PROCESSES](FORGEQA/spec/PROCESSES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-002 — CI pipeline: make ci on Bitbucket Pipelines with GitHub Actions mirror

**Layer** backend · **Priority** High · **Wave** 1 · **Blocked by** P-001  
**Lock units** `ci`, `bitbucket-pipelines.yml`, `.github/workflows`, `scripts/ci-local.sh`, `tasks/P-002`, `docs/technical/platform/ci-pipeline.md`

**Why.** Cloud Agents open PRs continuously; without a pipeline that runs the same `make check` the reviewer runs locally, red PRs get merged and the next agent inherits a broken tree. The pipeline must not need Docker-in-Docker tricks beyond compose service containers and must never contain plaintext secrets, because the repo is shared with agents.

**What.** Add `bitbucket-pipelines.yml` (default branch + pull-requests pipelines) that runs `make ci` in a golang:1.23 image with postgres:16 and redis:7 service containers, caches Go modules and pnpm store, publishes JUnit (`go test -json | gotestsum --junitfile`) and front-end Vitest results as pipeline test reports, and uploads `coverage/` as an artifact. Add `.github/workflows/ci.yml` mirroring the same steps for GitHub-hosted forks (matrix not needed). `make ci` = `make check` + `pnpm install --frozen-lockfile && pnpm turbo run lint typecheck test build` for the front-end workspace (FORGEQA/spec/FRONTEND.md; Turborepo local cache persisted between pipeline runs; front-end steps skip gracefully with a notice until U-020 lands) + `scripts/forbidden.sh` + gitleaks (`zricethezav/gitleaks` docker or binary) on the diff + `go mod verify`. Pipeline fails on any step failure. Document in Makefile `help` and in README a “CI = make ci” sentence. Add a `ci-status` badge line to README. Provide `scripts/ci-local.sh` that runs the same steps in a local container for parity.

**Out of scope.** deploy pipelines; release tagging (I-002)

**Acceptance criteria**

- **AC-1** [happy] Given all unit tests pass locally, when `make ci` runs, then it exits 0 and writes reports/junit.xml and coverage/coverage.out.
- **AC-2** [negative] Given a deliberately failing Go unit test is added in a scratch branch, when the Bitbucket pipeline runs, then the pipeline step fails, the failing test name appears in the pipeline test report, and the PR shows a failed build status.
- **AC-3** [negative] Given a file containing a string matching a Bitbucket app-password or AWS key pattern is committed, when `make ci` runs, then gitleaks fails the build naming the file and line.
- **AC-4** [happy] Given the pipeline file, when inspected by `grep -iE 'token|password|secret'`, then no plaintext credential values exist; only `$VARIABLE` references to Bitbucket repository variables.
- **AC-5** [happy] Given `go test ./scripts/...` or a shell test for scripts/ci-local.sh, when run, then the local script executes the same ordered steps as the pipeline (asserted by comparing the step list it prints to a golden file).

**NFRs**

- **NFR-1** Pipeline wall time on the P-001 tree ≤ 10 minutes.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Bitbucket Pipelines, GitHub Actions, gitleaks, gotestsum

**Implementer notes.** SOURCE_CONTROL is Bitbucket; the GitHub workflow exists for mirrors and for the GitHub Action ticket (I-006) later. Use `definitions: services: postgres` in bitbucket-pipelines.yml. Cache keys: go-mod (go.sum), pnpm (pnpm-lock.yaml). Keep pipeline under 10 minutes on the empty tree.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-002/` · technical `docs/technical/platform/ci-pipeline.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-002/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/ci-pipeline.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-003 — pkg/common shared types, enums, IDs and spec/schemas JSON Schemas

**Layer** backend · **Priority** Highest · **Wave** 1 · **Blocked by** P-001  
**Lock units** `pkg/common`, `pkg/util/jsonschema`, `schemas`, `tools/schemagen`, `tasks/P-003`, `docs/technical/platform/pkg-common-shared-types-enums.md`

**Why.** qa-api, qa-worker, qa-poller and the CLI must agree on every enum and struct: Claims, run status, stage ids, verdict outcomes, queue states, skill decisions, bundle shapes. If each cmd declares its own, the JSON on the bus and in JSONB columns drifts and the console client (generated from OpenAPI) breaks. One package, one set of JSON Schemas, validated on write.

**What.** Create `pkg/common` with Go types and JSON tags matching the OpenAPI names: `Claims` (TenantID, SubTenantID, Subject, Roles, ProjectIDs, Exp), enums as typed strings with `Valid()` and `Values()`: `Role`, `StageID` (S00,S01,S02,S03,S03b,S04,S05,S06,S07,S08,S09,S10,S11), `StageStatus` (ok,fail,skipped,kicked_back,awaiting), `RunMode` (fresh,retest,test_fix,replan,steps_rework,regression,manual_only), `RunStatus` (queued,running,awaiting,pass,fail,risk,kicked_back,cancelled,failed), `Phase` (A,B,C), `Overall` (pass,fail,risk,kicked_back,running), `Classification` (product,environment,flaky,infra,test_defect), `AcStatus` (pass,fail,risk,untested,blocked,na), `QueueState` (pending,in_review,accepted,rejected,test_fix), `WorkState`, `SkillDecision` (reuse,amend,new,skip), `TestKind` (unit,integration,api,contract,ui,visual,a11y,perf,security,ai,observability,voice,data,cli,custom,manual), `Maturity`, `ApprovalKind`, `ApprovalState`, `TicketSource`, `Trigger`, `Caller`, `SandboxKind`, `ScmKind`, `TrackerKind`, `ConnectorKind`. Structs: `Ticket` (normalized, all template v3 sections incl. expanded blocks and AC tags), `RunRequest`, `Run`, `StageResult`, `CompletenessReport`, `AcAssessment`, `ImpactSet`, `AreaTags`, `CodeBrief`, `ComplexityScore`, `CoverageMap`, `ApplicabilityDecision`, `StrategySelection`, `TestPlan`/`TestCase`, `TestStepSet`/`Step`, `ClarificationRequest`, `TestAuthoringTicket`, `AuthoringResult`, `ExecutionResult`/`SuiteResult`/`TestResult`, `Verdict`, `ReportResult`, `Bundle`, `LedgerEntry`, `SkillManifest`, `StrategyBody`, `TestAsset`, `MemoryEntry`, `ScoutReport`, `VoiceScenario`, `TwowayTemplate`, `Dataset`, `Recording`, `Observation`, `VerifierManifest`, `Approval`, `ProjectConfig`, `Thresholds`, `Environment`, `ErrorBody`. Write matching JSON Schemas (draft 2020-12) under `schemas/*.json` (list in SCHEMA-ADDENDUM-2) generated from the Go types by a `go run ./tools/schemagen` command and checked in; `make gen-schemas` regenerates and CI fails on drift. Add `pkg/util/jsonschema` wrapper (santhosh-tekuri/jsonschema) with `Validate(schemaName, bytes)` and a compiled-schema cache. Every JSONB write path in later tickets calls it. No HTTP, no DB in this package.

**Acceptance criteria**

- **AC-1** [happy] Given the Claims JSON example in FORGEQA/spec/UNPACK_TOKEN.md, when unmarshalled into common.Claims and marshalled back, then the round trip is byte-equal after key sorting and TenantID is non-empty.
- **AC-2** [happy] Given every enum type, when `Values()` is called, then it returns the exact list in this ticket, `Valid()` rejects an unknown value, and JSON unmarshal of an unknown enum value returns an error naming the field.
- **AC-3** [negative] Given a Ticket JSON with acceptanceCriteria[0].kind = 'sometimes', when validated against schemas/ticket.json via pkg/util/jsonschema, then validation fails with the JSON pointer /acceptanceCriteria/0/kind.
- **AC-4** [edge] Given an AC line `AC-7 (declined): Given x, when y, then z`, when parsed into common.AcceptanceCriterion, then Tags contains 'declined', Number is 7 and the text is preserved verbatim.
- **AC-5** [happy] Given `make gen-schemas` was run, when CI diffs schemas/ against a fresh generation, then there is no drift; and when a struct field is renamed without regenerating, then `make check` fails with the schema file name.
- **AC-6** [happy] Given `go test ./pkg/common/... ./pkg/util/jsonschema/...`, when run, then all cases pass including one test per enum and one validation test per schema file (fixtures under fixtures/data/schemas/valid|invalid).

**Technical.** API: none (types mirror OpenAPI component names) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Use `invopop/jsonschema` or hand-written reflection for schemagen; keep `description` on every property (DOCS-IN-CODE). Enums: `type StageID string` + consts; add `func ParseStageID(string) (StageID, error)`. Money fields are `int64` with `_usd_micros` suffix. Time fields `time.Time` marshalled RFC3339 UTC. IDs are strings (ULID). Do not import gorm or chi here.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-003/` · technical `docs/technical/platform/pkg-common-shared-types-enums.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-003/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/pkg-common-shared-types-enums.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [UNPACK_TOKEN](FORGEQA/spec/UNPACK_TOKEN.md), [SCHEMA + addenda](docs/technical/contracts/SCHEMA.md), [SCHEMA-ADDENDUM-2 + sql/004](docs/technical/contracts/SCHEMA-ADDENDUM-2.md), [DOCS-IN-CODE](FORGEQA/spec/DOCS-IN-CODE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-004 — pkg/util: zerolog helper, redaction, ULIDs, clock, retry, fs helpers

**Layer** backend · **Priority** Highest · **Wave** 1 · **Blocked by** P-001  
**Lock units** `pkg/util/log`, `pkg/util/redact`, `pkg/util/ids`, `pkg/util/clock`, `pkg/util/retry`, `pkg/util/fsx`, `tasks/P-004`, `docs/technical/platform/pkg-util.md`

**Why.** The preamble forbids fmt.Print and raw zerolog use; it requires service/module/req_id on every line and redaction of Bearer, secrets, PAN and prompt bodies across logs, traces, bus and renders. These primitives must exist before any handler or stage is written, or thirty agents will each reinvent logging and one of them will leak a token.

**What.** Create `pkg/util/log`: `New(service, module string) zerolog.Logger` reading LOG_LEVEL, `FromCtx(ctx)` / `WithCtx(ctx, l)`, `WithReq(ctx, reqID, tenantID, projectID, runID, stage)` that adds fields, a Chi-friendly request logger hook, and a `Hook` that runs every field value through redaction. `pkg/util/redact`: `String(s) string` masking Bearer tokens (`Bearer \S+`), JWT-like strings, PAN (Luhn-valid 13–19 digits), emails when REDACT_PII=true, known secret env values registered via `RegisterSecret(value)`, and any key named `authorization|password|secret|token|api_key|value` in maps; `Map(map[string]any)` and `JSON([]byte)` deep variants; used by log hook, bus publisher (P-010), render engine and OTel attribute setter. `pkg/util/ids`: `New() string` ULID (oklog/ulid, monotonic), `NewPrefixed(prefix)` (e.g. `run_01H…`), `Validate`. `pkg/util/clock`: `Clock` interface with `Real` and `Fake` (advance, set) for tests. `pkg/util/retry`: exponential backoff with jitter, max attempts, `RetryIf(func(error) bool)`, honours `Retry-After`. `pkg/util/fsx`: `RealPath`, `WithinAny(path, allowlist)` (symlink-safe), `CopyTree`, `Sha256File`, `AtomicWrite`. Every package has a doc.go per DOCS-IN-CODE and ≥ 90 % coverage.

**Acceptance criteria**

- **AC-1** [happy] Given a logger from log.New('qa-api','http') with WithReq(ctx,'r1','t1','p1','',''), when Info().Msg('x') is written, then the JSON line contains service=qa-api module=http req_id=r1 tenant_id=t1 project_id=p1 and no empty stage/run_id keys.
- **AC-2** [negative] Given a log call with field authorization='Bearer eyJabc.def.ghi' and a message containing card number 4111111111111111, when written, then the output contains 'Bearer ***' and '************1111' and never the original values (asserted with a regex over the captured buffer).
- **AC-3** [edge] Given a symlink inside tests/ pointing to src/main.go, when fsx.WithinAny('tests/link.go', ['tests/**']) is evaluated, then it returns false because the real path is outside the allowlist.
- **AC-4** [happy] Given retry.Do with 5 attempts and a function failing twice with a retryable error, when run with a Fake clock, then it succeeds on attempt 3 and the recorded sleeps grow exponentially with jitter bounded by the configured max.
- **AC-5** [happy] Given `go test ./pkg/util/...`, when run with -cover, then all packages pass and each reports ≥ 90 % statement coverage.

**NFRs**

- **NFR-1** redact.String on a 4 KiB line ≤ 50 µs p95 on the CI runner.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: LOG_LEVEL, REDACT_PII · Vendors: —

**Implementer notes.** rs/zerolog only. Redaction must be allocation-light (regexp compiled once). `RegisterSecret` is called by the vault (P-011) for every decrypted value so accidental logging is masked. Provide `redact.Test_NoLeak(t, buf, secrets...)` helper other tickets reuse in their leak tests.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-004/` · technical `docs/technical/platform/pkg-util.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-004/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/pkg-util.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-005 — OpenTelemetry helper, collector compose, span budget, metric catalog

**Layer** backend · **Priority** High · **Wave** 2 · **Blocked by** P-004  
**Lock units** `pkg/util/otel`, `deploy/otel`, `tasks/P-005`, `docs/technical/platform/opentelemetry-helper-collector-compose-span.md`

**Why.** Traces and metrics must flow OTLP → collector → Datadog with no Datadog SDK in app code, a hard cap of three spans per request or stage, five low-cardinality attributes, module gating and 100 % recording of failed business operations. A shared helper is the only way the cap and attribute rules survive across thirty agents.

**What.** Create `pkg/util/otel`: `Init(ctx, serviceName) (shutdown func)` configuring OTLP gRPC exporter to OTEL_EXPORTER_OTLP_ENDPOINT, resource attributes service.name/version/deployment.environment, sampler from OTEL_TRACES_SAMPLER(_ARG), module gating via OTEL_TRACES_ENABLED and OTEL_TRACE_MODULES (module not listed → no-op tracer). `StartSpan(ctx, module, name, attrs...)` enforcing the per-request budget: a `spanBudget` stored on ctx counts spans (max 3); the 4th call returns the parent span unchanged and logs at debug `span_budget_exceeded` with the name; attribute setter allows only the keys service.name, module, tenant_id, project_id, http.route, stage, skill_key, overall, error_code (others dropped with a debug log) and passes values through redact. `RecordFailure(span, err, code)` sets status Error and logs error. `Meter()` with pre-registered instruments from the OTEL.md metric catalog (`forgeqa_*`), helper `Counter(name).Add(ctx, n, labels)` rejecting unknown metric names and unknown label keys at init (panic in tests, error log in prod). Chi middleware `otel.HTTPMiddleware(module)` creating the `http.server` span with `http.route` from chi.RouteContext (template, never raw path). `deploy/otel/collector.yaml` with otlp receiver, batch + memory_limiter processors, datadog exporter (API key from env `DD_API_KEY` on the collector only) and a logging exporter for compose; `deploy/otel/monitors.md` listing the alerts from OTEL.md. Wire Init into cmd/qa-api. Add a forbidden-import check for `gopkg.in/DataDog/dd-trace-go` and `DataDog/datadog-go`.

**Acceptance criteria**

- **AC-1** [happy] Given OTEL_EXPORTER_OTLP_ENDPOINT points at the compose collector and OTEL_TRACE_MODULES includes api, when GET /healthz is called through the middleware, then the collector's logging exporter shows one http.server span with http.route=/healthz and service.name=qa-api.
- **AC-2** [negative] Given a unit test that calls StartSpan four times under one request context, when the fourth call is made, then no new span is created (same SpanContext as the third), and a debug log `span_budget_exceeded` is emitted.
- **AC-3** [negative] Given OTEL_TRACE_MODULES=worker and the api module starts a span, when inspected with an in-memory exporter, then zero spans are exported; and when an attribute `body` or `authorization` is set, then it is dropped and never exported.
- **AC-4** [edge] Given a Counter call with an unknown metric name or an unknown label key, when running under `go test`, then it panics with the offending name; and when running with QA_ENV=prod, then it logs error and drops the sample.
- **AC-5** [happy] Given `go test ./pkg/util/otel/...` and `make forbidden`, when run, then tests pass (budget, gating, attribute allow-list, redaction, metric registry) and the forbidden check fails a scratch file importing dd-trace-go.

**NFRs**

- **NFR-1** Max 3 spans per request/stage, ≤ 5 attributes per span, enforced in code.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: OTEL_SERVICE_NAME, OTEL_EXPORTER_OTLP_ENDPOINT, OTEL_TRACES_ENABLED, OTEL_TRACE_MODULES, OTEL_TRACES_SAMPLER, OTEL_TRACES_SAMPLER_ARG · Vendors: OpenTelemetry Collector, Datadog (exporter on collector only)

**Implementer notes.** go.opentelemetry.io/otel + otlptracegrpc + otelhttp only for the server span helper (do not enable client auto-instrumentation). Never instrument pgx/redis. Keep the instrument registry as a map built from a Go slice that mirrors OTEL.md; add a test that the slice and the markdown table agree (parse the table).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-005/` · technical `docs/technical/platform/opentelemetry-helper-collector-compose-span.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-005/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/opentelemetry-helper-collector-compose-span.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OTEL](docs/technical/contracts/OTEL.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-006 — Schema install script applying sql/001–004, qa_set_tenant, idempotency

**Layer** backend · **Priority** Highest · **Wave** 1 · **Blocked by** P-001  
**Lock units** `scripts/install-schema.sh`, `db/migrations/README.md`, `tasks/P-006`, `docs/technical/platform/schema-install-script-applying-sql.md`

**Why.** GORM AutoMigrate is banned; the only schema path is the versioned SQL in spec/sql applied by one script so every environment — laptop, CI, all-in-one, GCP — has byte-identical tables. The script must be idempotent and safe to run on every upgrade, and CI must prove every table in the four schema documents exists.

**What.** Add `scripts/install-schema.sh` (bash, set -euo pipefail) that reads DATABASE_URL, creates table `qa_schema_migrations(version TEXT PK, applied_at)`, and applies `db/migrations/001_init.sql`, `002_screens.sql`, `003_manual_qa.sql`, `004_full_pipeline.sql` in order inside one transaction each, skipping versions already recorded; supports `--dry-run` (prints plan), `--to 003`, and `--verify` (checks every table/column named in SCHEMA.md, SCHEMA-ADDENDUM.md and SCHEMA-ADDENDUM-2.md exists using information_schema and exits non-zero listing the missing ones). Because 001–003 were written without IF NOT EXISTS, wrap them so re-runs are no-ops (use the migrations table, not editing the SQL). Add `make schema` target and a Go test `pkg/lib/db/schema_test.go` (build tag `integration`, runs against compose postgres) that applies the script twice, asserts the unique constraint (tenant_id,key) on qa_projects, asserts `qa_set_tenant` exists and sets `app.tenant_id` within a transaction, and asserts no table other than qa_schema_migrations exists outside the spec. Document the flow in scripts/README.md. Add a CI step that runs `install-schema.sh --verify`.

**Acceptance criteria**

- **AC-1** [happy] Given an empty compose postgres, when `./scripts/install-schema.sh`, then every table and column listed in docs/technical/contracts/SCHEMA.md, SCHEMA-ADDENDUM.md and SCHEMA-ADDENDUM-2.md exists and `--verify` exits 0.
- **AC-2** [negative] Given the script has been applied once, when run a second time, then it prints 'nothing to apply' for 001–004, exits 0, and row counts in qa_projects are unchanged (no drop, no truncate).
- **AC-3** [edge] Given `--to 002`, when run on an empty database, then only 001 and 002 are applied and qa_manual_reviews does not exist; a subsequent plain run applies 003 and 004.
- **AC-4** [negative] Given `grep -rn AutoMigrate cmd/ pkg/ --include=*.go | grep -v _test.go | grep -v '//'`, when run, then zero matches (also enforced by scripts/forbidden.sh).
- **AC-5** [happy] Given `go test -tags integration ./pkg/lib/db -run Schema`, when run against compose postgres, then it passes: double apply, unique constraint present, qa_set_tenant sets app.tenant_id and app.subtenant_id inside a transaction and they are empty after commit.

**Technical.** API: none · Migration: 001_init + 002_screens + 003_manual_qa + 004_full_pipeline via install-schema.sh; adds qa_schema_migrations · Idempotency: script idempotent via qa_schema_migrations; each file in its own transaction · Config keys: DATABASE_URL · Vendors: Postgres 16, psql

**Implementer notes.** Use psql from the postgres image in compose (`docker compose exec -T postgres psql`) when psql is absent locally; detect and print which path was used. Never edit 001–003 content except to append `-- applied via migrations table` comment. Exit codes: 0 ok, 2 missing DATABASE_URL, 3 verify failed, 4 apply failed.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-006/` · technical `docs/technical/platform/schema-install-script-applying-sql.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-006/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/schema-install-script-applying-sql.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCHEMA + addenda](docs/technical/contracts/SCHEMA.md), [SCHEMA-ADDENDUM](docs/technical/contracts/SCHEMA-ADDENDUM.md), [SCHEMA-ADDENDUM-2 + sql/004](docs/technical/contracts/SCHEMA-ADDENDUM-2.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-007 — GORM models for all qa_* tables, tenant session hook, isolation tests

**Layer** backend · **Priority** Highest · **Wave** 2 · **Blocked by** P-003, P-006  
**Lock units** `pkg/lib/db`, `db/migrations/005_rls.sql`, `tasks/P-007`, `docs/technical/platform/gorm-models-all-qa-tables.md`

**Why.** Every handler and stage reads and writes through GORM; models must match the SQL exactly, child tables must not carry tenant_id, and every query must run inside a transaction where qa_set_tenant has been called so the RLS EXISTS pattern isolates projects. Isolation is acceptance query Q7; it is proven here at the data layer before any HTTP exists.

**What.** Create `pkg/lib/db`: `Open(ctx, url) (*DB, error)` with pgx driver, pool limits from QA_DB_MAX_CONNS, zerolog GORM logger at debug, `Ping` registered into the readiness registry. `WithTenant(ctx, claims, fn func(tx *gorm.DB) error) error` opening a transaction, calling `SELECT qa_set_tenant($1,$2)`, running fn, committing; `WithSystem(ctx, fn)` for worker/poller code paths that act on behalf of a project (sets tenant from the project row). GORM models under `pkg/lib/db/models` for EVERY table in SCHEMA.md + addenda (qa_tenants, qa_projects, qa_project_members, qa_connectors, qa_skills, qa_project_skills, qa_memory_entries, qa_areas, qa_test_assets, qa_test_asset_versions, qa_tickets_local, qa_runs, qa_stage_results, qa_run_cases, qa_verdicts, qa_manual_queue, qa_regression_plans, qa_regression_runs, qa_work_ledger, qa_audit, qa_locks, qa_artifacts, qa_strategies, qa_inventory_files, qa_inventory_ac_map, qa_voice_scenarios, qa_config_revisions, qa_secret_refs, qa_scout_runs, qa_work_queue, qa_output_renders, qa_plan_approvals, qa_manual_reviews, qa_manual_ac_results, qa_manual_evidence, and all 004 tables) with `TableName()`, column tags, JSONB fields typed as `datatypes.JSON` wrappers that validate against schemas on BeforeSave, and NO TenantID field on any child table (a reflection test enforces the list of master tables allowed to have it: qa_tenants, qa_projects, qa_audit, qa_api_keys). A repository layer is NOT required; handlers use tx directly with small query helpers in `pkg/lib/db/q` (Paginate(cursor, limit), ByProject). Provide `dbtest.New(t)` that opens compose postgres, runs each test in a rolled-back transaction, and seeds fixtures/data/seed-projects.json. RLS: add `db/migrations/005_rls.sql` enabling row level security and policies on every project-scoped table using the EXISTS pattern with `current_setting('app.tenant_id', true)`; document in SCHEMA-ADDENDUM-2.

**Acceptance criteria**

- **AC-1** [happy] Given seed t1 p-hos and t2 p-other, when WithTenant(claims t1) queries qa_projects, then p-hos is visible and p-other is not; and when WithTenant(claims t2) queries, then only p-other.
- **AC-2** [negative] Given a run row on p-hos, when a session for tenant t1 with subtenant 'sub-x' set queries it and the project has subtenant_id NULL, then the row is visible; when the project has subtenant_id 'sub-y', then count=0.
- **AC-3** [negative] Given a reflection test over every model struct, when run, then no struct outside the master allow-list has a field or column named tenant_id, and every model's TableName is in the union of the three schema documents (parsed from markdown).
- **AC-4** [edge] Given a JSONB field (qa_stage_results.output) set to a document violating schemas/stage-S01.json, when Save is called, then BeforeSave returns a validation error naming the JSON pointer and nothing is written.
- **AC-5** [happy] Given `go test -tags integration ./pkg/lib/db/...`, when run against compose postgres with 005_rls applied, then isolation, RLS, WithSystem, pagination helper and JSON validation tests pass.

**Technical.** API: none · Migration: 005_rls.sql (RLS policies) appended to install-schema order · Idempotency: n/a · Config keys: DATABASE_URL, QA_DB_MAX_CONNS · Vendors: —

**Implementer notes.** gorm.io/gorm + gorm.io/driver/postgres (pgx). Disable GORM default transaction per write (we manage tx). `PrepareStmt: true`. Never call AutoMigrate — not even in tests; tests rely on install-schema.sh (make schema). RLS policies must use `current_setting('app.tenant_id', true)` so an unset setting yields no rows rather than an error. The application DB user must not be superuser or BYPASSRLS; compose creates `forgeqa_app` role.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-007/` · technical `docs/technical/platform/gorm-models-all-qa-tables.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-007/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/gorm-models-all-qa-tables.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCHEMA + addenda](docs/technical/contracts/SCHEMA.md), [SCHEMA-ADDENDUM-2 + sql/004](docs/technical/contracts/SCHEMA-ADDENDUM-2.md), [FIXTURES](FORGEQA/spec/FIXTURES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-008 — Chi middleware: UnpackToken auth, membership, roles, errors, pagination

**Layer** backend · **Priority** Highest · **Wave** 3 · **Blocked by** P-004, P-007  
**Lock units** `pkg/lib/auth`, `pkg/lib/httpx`, `cmd/qa-api/router`, `cmd/unpack-stub`, `db/migrations/006_idempotency.sql`, `tasks/P-008`, `docs/technical/platform/chi-middleware.md`

**Why.** Every /v1 route depends on one middleware chain that decodes the Bearer with the provided UnpackToken, ignores body tenant fields, checks project membership from the header or path, applies a role allow-list per route, shapes every error as {code,message}, and offers pagination and idempotency helpers. Getting this wrong once leaks a tenant; building it once keeps every later handler five lines long.

**What.** Create `pkg/lib/auth`: `Unpacker` interface `UnpackToken(token string) (common.Claims, error)` with typed errors (ErrMalformed, ErrExpired, ErrNoTenant); implementations `StubUnpacker` (loads fixtures/data/tokens.json, honours `expired:true`), `ModuleUnpacker` (wraps the provided company module behind a build tag / import path from QA_UNPACK_TOKEN_MODE=module), `JWKSUnpacker` (mode jwks-url, for future). Middleware `Bearer(unpacker)`: strips `Bearer `, calls UnpackToken, maps errors per UNPACK_TOKEN.md (401 unauthorized for missing/malformed/expired/no tenant), stores Claims on ctx (`auth.ClaimsFrom(ctx)`); `Project()`: resolves project from chi URL param `{projectId}` or header `X-Forge-Project`, verifies membership (`qa_project_members` or roles tenant_admin/platform_admin with project in same tenant), 403 `forbidden` when the token lacks the project, 404 `not_found` when the project belongs to another tenant (never reveal); `Require(roles...)` per-route from a single table `routes.go` mapping method+route → allowed roles (viewer read-only; qa run/steps; approver approvals/queue decisions; project_admin config; tenant_admin projects/members; platform_admin tenants); `Idempotency()` storing (project, key, body sha, response) in table `qa_idempotency_keys` (new, 006_idempotency.sql, TTL 24 h) → same key+body replays the stored 2xx, different body 409 `idempotency_conflict`; `RateLimit(QA_RATE_LIMIT_RPS)` token bucket per subject; `CORS(QA_CORS_ORIGINS)`; `RequestID` + zerolog request logger + Recoverer (500 `internal` with req_id, never a stack trace in body). `httpx` helpers: `WriteJSON`, `WriteError(w, status, code, msg)`, `ParsePage(r) (limit, cursor)`, `PageResponse(items, nextCursor)`, `DecodeJSON(r, &v, maxBytes)` that strips `tenant_id`/`tenantId`/`project_id` from bodies (ignored, not rejected) and rejects unknown fields when the handler asks. Wire the stack in cmd/qa-api `router.go`: /healthz, /readyz, /openapi.json, /intake/* outside Bearer; everything under /v1 inside Bearer→Project (where applicable)→Require. Add `cmd/unpack-stub` binary serving the same fixtures over HTTP for the console dev login (GET /whoami with Bearer → claims) — the middleware itself never calls it over the network in stub mode (in-process).

**Acceptance criteria**

- **AC-1** [happy] Given Authorization: Bearer tok-t1-qa on a protected test route, when the chain runs, then ClaimsFrom(ctx) has TenantID=t1, Roles=[qa], ProjectIDs=[p-hos] and the response is 200.
- **AC-2** [negative] Given no Authorization header, a malformed header `Bearer`, and Bearer tok-expired, when calling any /v1 route, then each returns 401 with body {code:unauthorized, message:<reason>} and /healthz still returns 200.
- **AC-3** [negative] Given Bearer tok-t1-loom and X-Forge-Project: p-hos, when calling a project-scoped route, then 403 forbidden; and given Bearer tok-t2-qa with X-Forge-Project: p-hos, then 404 not_found with a body that contains no project name.
- **AC-4** [edge] Given a POST body {"key":"X","name":"Y","tenant_id":"t2","projectId":"p-other"}, when DecodeJSON runs, then the decoded struct has no tenant/project values from the body and a debug log `ignored_body_tenant_fields` lists the stripped keys.
- **AC-5** [edge] Given two POSTs with the same Idempotency-Key and identical bodies, when both are processed, then the second returns the stored first response (same status and body, header `Idempotent-Replayed: true`); with a different body, then 409 idempotency_conflict.
- **AC-6** [negative] Given Bearer tok-t1-viewer, when POST to a route whose allow-list is [qa, approver], then 403 with code forbidden and the audit log records the denied action.
- **AC-7** [happy] Given `go test ./pkg/lib/auth/... ./cmd/qa-api/...`, when run, then all cases above pass and a table-driven test asserts every route registered in the router has an entry in routes.go (no unlisted /v1 route).

**Technical.** API: cross-cutting: 401/403/404 semantics and Error body for every /v1 route; Idempotency-Key header; ?limit&cursor pagination; documented in forge-qa.yaml components · Migration: 006_idempotency.sql: qa_idempotency_keys(project_id, key, body_sha, status, response JSONB, created_at) + TTL index · Idempotency: Idempotency-Key middleware replays identical requests for 24 h · Config keys: QA_UNPACK_TOKEN_MODE, QA_UNPACK_STUB_FILE, QA_RATE_LIMIT_RPS, QA_CORS_ORIGINS · Vendors: —

**Implementer notes.** Never parse a JWT in a handler; the ModuleUnpacker is the only place the company module is imported. Roles table is data: `var Routes = []RouteRule{{"POST", "/v1/runs", []Role{qa, project_admin, tenant_admin, platform_admin}}, …}`; the router test walks chi routes and requires a rule. Errors: use `httpx.E(code, msg)` sentinel errors so handlers `return httpx.NotFound("run not found")`. Recoverer logs the panic with stack at error level; body is generic.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-008/` · technical `docs/technical/platform/chi-middleware.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-008/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/chi-middleware.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [UNPACK_TOKEN](FORGEQA/spec/UNPACK_TOKEN.md), [OpenAPI core](api/openapi/forge-qa.yaml), [FIXTURES](FORGEQA/spec/FIXTURES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-009 — API keys for CLI/CI: create-once keys, hashing, roles, expiry, revocation

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008  
**Lock units** `pkg/lib/auth`, `cmd/qa-api/handlers/apikeys`, `tasks/P-009`, `docs/technical/platform/api-keys-cli-ci.md`, `docs/user/cli/api-keys-cli-ci.md`

**Why.** The CLI, CI includes and webhooks-less pollers run without a human's Bearer. They need machine keys scoped to a tenant or project with roles and expiry, stored hashed, shown once, revocable, and auditable — otherwise teams will paste long-lived human tokens into pipelines.

**What.** Add `qa_api_keys` handling in `pkg/lib/auth/apikeys.go`: keys are `fqa_<ulid>_<32 random bytes base62>`; only sha256 stored (`hash`), plaintext returned once on create. Middleware extension: a Bearer whose value starts with `fqa_` is resolved via the api-keys table (constant-time compare on hash, expiry check, `last_used_at` update ≤ once per minute) into Claims {TenantID, ProjectIDs [project or all], Roles from row, Subject `apikey:<name>`}; otherwise UnpackToken path. Routes: GET /v1/api-keys (names, roles, expiry, last used; never hash), POST /v1/api-keys {name, projectId?, roles[], expiresInDays} 201 {id, key} (tenant_admin for tenant-wide, project_admin for project-scoped; roles ⊆ caller roles), DELETE /v1/api-keys/{id} 204 (revoked immediately; cached resolutions ≤ 60 s). Audit every create/delete. CLI ticket I-001 consumes this. Add OpenAPI paths to forge-qa-ext.yaml with full schemas.

**Acceptance criteria**

- **AC-1** [happy] Given tok-t1-admin, when POST /v1/api-keys {name:ci, roles:[qa], expiresInDays:90}, then 201 with a key starting fqa_ and the row stores only its sha256; and when that key is used as Bearer on GET /v1/projects, then 200 with tenant t1 scope.
- **AC-2** [negative] Given a revoked key (DELETE returned 204), when used within 60 s, then 401 unauthorized (revocation is effective immediately, not just after cache expiry), and the audit log has action api_key.revoked.
- **AC-3** [negative] Given tok-t1-qa (role qa), when POST /v1/api-keys with roles:[approver], then 403 because roles must be a subset of the caller's roles.
- **AC-4** [edge] Given an expired key (expires_at in the past), when used, then 401 with message 'api key expired' and last_used_at is not updated.
- **AC-5** [happy] Given `go test ./pkg/lib/auth -run ApiKey`, when run, then create/use/revoke/expire/role-subset/hash-only cases pass and a leak test asserts the plaintext key never appears in logs.

**Technical.** API: additive: GET/POST /v1/api-keys, DELETE /v1/api-keys/{id} (forge-qa-ext.yaml) · Migration: none · Idempotency: n/a · Config keys: QA_API_KEYS_ENABLED · Vendors: —

**Implementer notes.** Constant-time compare with subtle.ConstantTimeCompare on the hash. Rate-limit key creation to 10/min per subject. `Subject` for audit = apikey:<name>. Do not allow platform_admin role on API keys.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-009/` · technical `docs/technical/platform/api-keys-cli-ci.md` · user `docs/user/cli/api-keys-cli-ci.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-009/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/api-keys-cli-ci.md` (how it works) and the user page `docs/user/cli/api-keys-cli-ci.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-010 — Dapr qa-bus pub/sub, CloudEvents publisher/subscriber, type catalog, dedupe

**Layer** backend · **Priority** Highest · **Wave** 2 · **Blocked by** P-003, P-004  
**Lock units** `pkg/lib/bus`, `deploy/dapr`, `deploy/compose/dapr`, `cmd/qa-api/handlers/debug`, `tasks/P-010`, `docs/technical/platform/dapr-qa-bus-pub-sub.md`

**Why.** qa-api, qa-worker and qa-poller only talk through Dapr pub/sub on qa-bus with CloudEvents whose types come from one catalog. Publishing must strip secrets and refuse unknown types; consuming must be idempotent because delivery is at-least-once. Without this package every process would invent its own envelope and the SSE fan-out, Jira writes and learner would race.

**What.** Add `deploy/dapr/components/qa-bus.yaml` (pubsub.redis, Redis Streams, consumerID per app, `enableTLS false` locally) and `qa-bus.gcp.yaml` (pubsub.gcp.pubsub) selected by compose profile; `qa-statestore.yaml` (state.redis). Update compose to run a daprd sidecar for qa-api (app-id qa-api, app-port 8080) and placeholders for qa-worker/qa-poller (app-ids qa-worker/qa-poller). Create `pkg/lib/bus`: `types.go` with one const per type in docs/technical/contracts/BUS_EVENTS.md and a `Catalog` map (publisher, subscribers, required data keys); `Publisher` interface `Publish(ctx, evt Event) error` where `Event{Type, Subject, Data map[string]any}`; `DaprPublisher` (dapr Go SDK, component QA_BUS_COMPONENT) building the CloudEvents 1.0 envelope (id ULID, source forge-qa/<cmd>, time UTC, datacontenttype application/json), validating type ∈ catalog and required data keys present, running Data through redact.Map and refusing (error `bus: forbidden key`) if any key matches authorization|secret|token|prompt|completion|bytes; `Subscriber` registering handlers per type via Dapr programmatic subscriptions on an internal HTTP/gRPC port, with `qa_bus_dedupe` insert-or-skip on event id per consumer (TTL sweep 7 d) so a redelivered event is acknowledged without re-running the handler; retry policy (handler error → RETRY up to 5 with backoff, then DROP + error log + metric); `FakeBus` for tests (in-memory, synchronous, records published events, can inject redelivery). Add `docs/bus.md` sequence (api → worker → api/poller). Publish nothing yet from qa-api beyond a `/v1/_debug/publish` route available only when QA_ENV=dev (used by the AC below).

**Acceptance criteria**

- **AC-1** [happy] Given compose with dapr + redis up, when the dev-only debug route publishes com.forgeqa.run.started {runId, projectId, ticketRef, pass, mode, phase}, then a test subscriber process receives one CloudEvent with specversion 1.0, source forge-qa/qa-api, that type and those keys.
- **AC-2** [negative] Given Data containing key `authorization` or a value matching a Bearer token, when Publish is called, then it returns error `bus: forbidden key` (or the value is redacted for non-key matches) and nothing is published (FakeBus records zero events).
- **AC-3** [negative] Given type `com.forgeqa.made.up`, when Publish is called, then error `bus: unknown type` and a unit test asserts every const in types.go appears in docs/technical/contracts/BUS_EVENTS.md (parse the table) and vice versa.
- **AC-4** [edge] Given the same event id delivered twice to a subscriber, when both deliveries are processed, then the handler runs once, the second is acknowledged, qa_bus_dedupe has one row, and metric forgeqa_bus_dedupe_hits_total increments by 1.
- **AC-5** [happy] Given `go test ./pkg/lib/bus/...`, when run, then FakeBus publish/subscribe, envelope validation, catalog sync, redaction guard, dedupe and retry-then-drop cases pass.

**Technical.** API: none public (dev-only /v1/_debug/publish when QA_ENV=dev) · Migration: uses qa_bus_dedupe from 004 · Idempotency: consumer dedupe on CloudEvents id per consumer · Config keys: QA_BUS_COMPONENT, DAPR_HTTP_PORT, DAPR_GRPC_PORT, QA_ENV · Vendors: Dapr, Redis Streams (local), GCP Pub/Sub (prod)

**Implementer notes.** Use github.com/dapr/go-sdk. Programmatic subscriptions so topics equal type names (`type = topic`). Sidecar app-port for the worker's subscription server is the health port (8081). Bus over invoke always (DAPR.md). Keep the debug publish route behind QA_ENV=dev and platform_admin.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-010/` · technical `docs/technical/platform/dapr-qa-bus-pub-sub.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-010/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/dapr-qa-bus-pub-sub.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [BUS_EVENTS](docs/technical/contracts/BUS_EVENTS.md), [DAPR](FORGEQA/spec/DAPR.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-011 — Secret vault: AES-GCM store, secret_ref resolver, write-only API

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** P-008  
**Lock units** `pkg/lib/vault`, `cmd/qa-api/handlers/secrets`, `db/migrations/007_secrets.sql`, `tasks/P-011`, `docs/technical/platform/secret-vault.md`

**Why.** Connectors, model providers, TTS vendors and webhooks need credentials, but the repo, logs, bus, renders and exports must never contain a value. A vault that stores only encrypted values, resolves `secret_ref` names at use time, registers every decrypted value with the redactor and exposes a write-only API is the single mechanism every later ticket relies on.

**What.** Create `pkg/lib/vault`: `Resolver.Resolve(ctx, ref string) (string, error)` for refs `store:<name>` (table qa_secret_refs + new table `qa_secret_values(project_id, name, ciphertext, nonce, key_version, created_at)` in 007_secrets.sql, AES-256-GCM with master key from QA_VAULT_KEY_REF which itself may be env: or gcpsm:), `env:<VAR>`, `gcpsm:<projects/x/secrets/y/versions/latest>` (Google Secret Manager client), `vault:<path#key>` (HashiCorp KV v2); every resolved value is passed to redact.RegisterSecret; results cached 5 min with explicit invalidate on write/delete. `Store(ctx, project, name, value)`, `Delete` (409 when any qa_connectors.secret_ref or qa_notifications.target_ref references the name), `List` (names + created_at only), `Rotate(newMasterKey)` re-encrypting all rows with key_version+1. Master key generation helper `forge-qa vault keygen` (I-001 wires the CLI; here provide the Go function). Routes in cmd/qa-api: GET /v1/secrets (names only), POST /v1/secrets {name, value} 201 (value never echoed; response {name, createdAt}), DELETE /v1/secrets/{name} 204/409; roles project_admin+. Audit create/delete with name only. Readiness check `vault` = decrypt a canary row.

**Acceptance criteria**

- **AC-1** [happy] Given project_admin token, when POST /v1/secrets {name:jira, value:s3cr3t}, then 201 {name, createdAt} without the value, the DB row holds ciphertext ≠ plaintext, and Resolve('store:jira') returns s3cr3t.
- **AC-2** [negative] Given any GET on /v1/secrets or /v1/connectors and any log line produced during Resolve, when inspected, then the plaintext value never appears (leak test using redact.Test_NoLeak over captured logs and response bodies).
- **AC-3** [negative] Given a connector references store:jira, when DELETE /v1/secrets/jira, then 409 with message naming the connector; after the connector is deleted, then 204.
- **AC-4** [edge] Given Rotate(newKey) on a store with 3 secrets, when Resolve is called for each afterwards, then all decrypt correctly with key_version 2 and the old key can no longer decrypt (unit test).
- **AC-5** [happy] Given `go test ./pkg/lib/vault/...`, when run, then store/resolve/env/cache-invalidate/rotate/delete-guard tests pass and gcpsm/vault resolvers are tested against fakes.

**Technical.** API: additive: GET /v1/secrets, POST /v1/secrets (write-only), DELETE /v1/secrets/{name} (forge-qa-ext.yaml) · Migration: 007_secrets.sql: qa_secret_values (ciphertext only) · Idempotency: POST same name overwrites (new version); DELETE idempotent 204/404 · Config keys: QA_VAULT_KEY_REF · Vendors: Google Secret Manager (optional), HashiCorp Vault (optional)

**Implementer notes.** crypto/aes + cipher.NewGCM, 12-byte nonce per value, AAD = project_id|name. Never log ref values. Cache keyed by ref with 5 min TTL. Provide `vault.Fake` for tests with in-memory map.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-011/` · technical `docs/technical/platform/secret-vault.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-011/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/secret-vault.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [CONFIG-KEYS](docs/technical/contracts/CONFIG-KEYS.md), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-012 — Object store adapter (S3/GCS/fs), evidence keys, artifact index, signed URLs

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008, P-018  
**Lock units** `pkg/lib/objstore`, `pkg/lib/evidence`, `cmd/qa-api/handlers/artifacts`, `deploy/compose/minio`, `tasks/P-012`, `docs/technical/platform/object-store-adapter-s3-gcs.md`

**Why.** Evidence — junit, videos, traces, WAVs, transcripts, datasets, bundles — is the product's proof and is never stored in Postgres. One adapter with the fixed key scheme, sha256 indexing, signed download URLs and a TTL sweeper lets S09, manual QA uploads, bundles and the console share a single path on MinIO locally, GCS in production and plain disk in the all-in-one.

**What.** Create `pkg/lib/objstore`: interface `Store{Put(ctx, key, r io.Reader, size, contentType) (Object, error); Get(ctx, key) (io.ReadCloser, Object, error); Head; Delete; List(prefix, cursor); SignedURL(key, ttl) (string, error)}`; impls `s3` (aws-sdk-go-v2, path-style for MinIO, endpoint QA_OBJSTORE_ENDPOINT, creds via vault refs), `gcs` (cloud.google.com/go/storage, ADC), `fs` (root QA_OBJSTORE_FS_ROOT, atomic writes, signed URL = HMAC token served by GET /v1/objects/{token} in qa-api). `pkg/lib/evidence`: `Key(tenant, project, ticket, pass, name)` → `qa/{tenant}/{project}/{ticket}/pass{N}/{name}` and `ManualKey(...)/manual/{reviewId}/{evidenceId}/{filename}`; `Save(ctx, run, kind, name, r)` streams to the store computing sha256 and bytes while streaming (no full buffering above 8 MiB), inserts `qa_artifacts` row, returns ArtifactRef {key, sha256, bytes, contentType, kind}; `Open(ref)`; `Sweeper` job deleting objects past `evidence.ttlDays` (default QA_EVIDENCE_TTL_DAYS 90, project override) and their index rows, skipping artifacts referenced by accepted manual reviews or approved library assets; readiness check `objstore` = put/get/delete canary. Routes: GET /v1/artifacts/{id} → 302 signed URL (or stream for fs), GET /v1/runs/{id}/artifacts list. Compose already has MinIO; add bucket bootstrap (`mc mb`) to compose init container.

**Acceptance criteria**

- **AC-1** [happy] Given the compose MinIO, when evidence.Save(run on t1/p-hos/HOS-1 pass 1, kind junit, name junit.xml, 2 MiB reader) is called, then object key qa/t1/p-hos/HOS-1/pass1/junit.xml exists, qa_artifacts has a row with matching sha256 and bytes, and GET /v1/artifacts/{id} returns 302 to a URL that downloads identical bytes.
- **AC-2** [negative] Given Bearer tok-t1-loom, when GET /v1/artifacts/{id} for an artifact of a p-hos run, then 404 not_found and no signed URL is generated (verified with a fake store recording SignedURL calls).
- **AC-3** [edge] Given a 60 MiB reader, when Save runs, then peak process allocation attributable to the upload stays below 16 MiB (streaming) and sha256 matches an independently computed digest.
- **AC-4** [edge] Given an artifact older than ttlDays that is referenced by an approved qa_test_assets row, when the Sweeper runs, then it is retained; an unreferenced artifact of the same age is deleted from the store and the index.
- **AC-5** [happy] Given `go test ./pkg/lib/objstore/... ./pkg/lib/evidence/...`, when run, then s3 (against MinIO in compose, integration tag), fs and a gcs fake pass key-scheme, streaming digest, signed URL, list pagination and sweeper tests.

**Technical.** API: additive: GET /v1/artifacts/{id} 302/200, GET /v1/runs/{id}/artifacts, GET /v1/objects/{token} (fs mode) · Migration: uses qa_artifacts (001); adds index qa_artifacts_run_kind · Idempotency: n/a · Config keys: QA_OBJSTORE_KIND, QA_OBJSTORE_ENDPOINT, QA_OBJSTORE_BUCKET, QA_OBJSTORE_ACCESS_KEY_REF, QA_OBJSTORE_SECRET_KEY_REF, QA_OBJSTORE_FS_ROOT, QA_EVIDENCE_TTL_DAYS · Vendors: MinIO (local), GCS (prod), AWS S3 API

**Implementer notes.** Content types from a small allow-list map (xml, json, mp4, webm, png, jpeg, wav, txt, log, zip, vtt, html). Signed URL TTL 15 min. Sweeper runs in qa-poller schedule kind `evidence_ttl` (add to qa_schedules kinds) — here provide the function; C-007 schedules it.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-012/` · technical `docs/technical/platform/object-store-adapter-s3-gcs.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-012/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/object-store-adapter-s3-gcs.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [CONFIG-KEYS](docs/technical/contracts/CONFIG-KEYS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-013 — Model router: logical models, providers, JSON-mode, pricing, ledger, budgets

**Layer** backend · **Priority** Highest · **Wave** 3 · **Blocked by** P-007, P-010, P-018  
**Lock units** `pkg/lib/models`, `cmd/qa-api/handlers/models`, `tasks/P-013`, `docs/technical/platform/model-router.md`

**Why.** Stages call models by logical name (qa-planner, qa-judge, qa-author, qa-analyst, qa-voice-writer, qa-researcher, qa-explorer, qa-embed) and never touch a vendor SDK, so Forge can route through Bifrost while standalone uses OpenAI/Anthropic/Vertex/Azure/Ollama. Every call must be ledgered with tokens and cost in micros and stopped by a per-run budget — the work ledger and the $25/run cap depend on it.

**What.** Create `pkg/lib/models`: `Router.Complete(ctx, req)` with `req{Logical, System, Messages, JSONSchema *string, MaxTokens, Temperature, Tools?}` → `resp{Text, JSON json.RawMessage, TokensIn, TokensOut, CostUsdMicros, Model, Provider, LatencyMs}`; `Embed(ctx, logical, texts)`. Resolution: qa_model_routes for project → platform default rows → env defaults (QA_MODEL_PROVIDER/ENDPOINT/API_KEY_REF). Providers behind one interface: `bifrost` (OpenAI-compatible endpoint with logical names passed through), `openai`, `anthropic`, `vertex`, `azure`, `ollama`, `mock` (fixture responses keyed by prompt hash for tests). JSON mode: when JSONSchema is set, request structured output where supported, else append schema instructions; validate the result with pkg/util/jsonschema; on failure retry once with the validation error appended; then return ErrInvalidJSON. Pricing from route rows (price_in/out micros per 1k) → CostUsdMicros. Ledger: every call appends `qa_work_ledger` {project, run, ticket_ref, pr_ref, stage, model, kind=model_call, tokens_in/out, cost, wall_ms} and publishes com.forgeqa.ledger.appended. Budget: `Budget.Check(ctx, runID)` before each call; exceeding `budget.perRunUsd` (default QA_RUN_BUDGET_USD_MICROS_DEFAULT) returns ErrBudgetExceeded; caller stages mark the run RISK with reason budget. Prompt/completion bodies are never logged or put on the bus; a debug flag QA_MODEL_DEBUG_DUMP=dir writes them to local disk only in dev. Retries with backoff on 429/5xx honouring Retry-After. Routes: GET/PUT /v1/models/routes, POST /v1/models/probe (one-token completion per logical, reports latency). Register readiness check `models` (probe of qa-planner, non-fatal → readyz reports degraded).

**Acceptance criteria**

- **AC-1** [happy] Given a project route mapping qa-judge → mock, when Complete is called with a JSON schema, then the mock's fixture reply is validated, resp.JSON is populated, and a qa_work_ledger row exists with kind model_call, tokens and cost computed from the route prices.
- **AC-2** [negative] Given the mock returns invalid JSON twice for a schema request, when Complete runs, then it retries exactly once with the validation error appended and then returns ErrInvalidJSON; both attempts are ledgered.
- **AC-3** [negative] Given a run whose ledger already totals 24.99 USD and a call priced at 0.02 USD, when Budget.Check runs before the call, then ErrBudgetExceeded is returned, no provider request is made, and metric forgeqa_budget_stops_total increments.
- **AC-4** [edge] Given a provider returning 429 with Retry-After: 2, when Complete is called, then the router waits ≈2 s (fake clock) and retries; after 3 consecutive 429s it fails with ErrRateLimited.
- **AC-5** [negative] Given any log output during a Complete call with a prompt containing the sentinel 'PROMPT-SECRET-XYZ', when inspected, then the sentinel does not appear in logs, spans or bus events.
- **AC-6** [happy] Given `go test ./pkg/lib/models/...`, when run, then resolution order, every provider adapter against an httptest fake, JSON mode, pricing, ledger, budget and retry cases pass.

**Technical.** API: additive: GET/PUT /v1/models/routes, POST /v1/models/probe (forge-qa-ext.yaml) · Migration: uses qa_model_routes, qa_work_ledger (004) · Idempotency: ledger append per call; probes side-effect free · Config keys: QA_MODEL_PROVIDER, QA_MODEL_ENDPOINT, QA_MODEL_API_KEY_REF, QA_RUN_BUDGET_USD_MICROS_DEFAULT, QA_MODEL_DEBUG_DUMP · Vendors: Bifrost (Forge), OpenAI, Anthropic, Google Vertex, Azure OpenAI, Ollama

**Implementer notes.** Logical model names and default token windows: qa-planner 200k, qa-judge 64k, qa-author 200k (1m optional), qa-analyst 200k, qa-voice-writer 200k, qa-researcher 200k, qa-explorer 200k, qa-embed (embedding). Seed platform default rows in seed-dev (P-014) pointing at mock. Use temperature 0 for judge/planner by default. The ledger write in this ticket goes through a small `models.LedgerSink` interface (defined here, default implementation appends to qa_work_ledger directly); W-002's `pkg/lib/ledger.Recorder` implements the same interface for stages and skills.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-013/` · technical `docs/technical/platform/model-router.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-013/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/model-router.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [CONFIG-KEYS](docs/technical/contracts/CONFIG-KEYS.md), [FORGE-MOUNT](FORGEQA/spec/FORGE-MOUNT.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-014 — seed-dev fixtures and fixtures/qa systems under test (6 tiny projects)

**Layer** backend · **Priority** Highest · **Wave** 3 · **Blocked by** P-007  
**Lock units** `scripts/seed-dev.sh`, `pkg/lib/seed`, `fixtures/qa`, `fixtures/data`, `tasks/P-014`, `docs/technical/platform/seed-dev-fixtures-fixtures-qa.md`

**Why.** Acceptance queries Q1–Q12 and every stage test need t1/t2 projects, stub tokens, model routes pointing at the mock, and real tiny systems to run tests against: a web app, an API service with OpenAPI, a Go service with Redis and Postgres, a logger-only service (Q8), a voice mock and a Python service. Without them the pipeline can only be tested with fakes.

**What.** Add `scripts/seed-dev.sh` (and Go `pkg/lib/seed` used by it and by `forge-qa seed`) that upserts fixtures/data/seed-projects.json (tenants t1/t2, projects p-hos/p-loom/p-other), members for each fixture token, platform default qa_model_routes → mock, base-pack qa_project_skills for each project (from qa.yaml skills.basePack), sample environments (local-compose with capabilities [docker, redis, db, browser]), one reusable gotest-unit qa_test_assets row for p-hos, seeded run rows from fixtures/data/run-pass.json and run-fail-not-queued.json (with stage results and verdicts), and `--minimal` mode for installers (tenant + admin only). Create `fixtures/qa/` with six runnable systems each having README, docker-compose.yml, Makefile (build/test/run/selftest-*), `.forge/qa/{qa.yaml, areas.yaml, thresholds.yaml, environments.yaml, MEMORY.md}` and an intentional `bug/*` branch simulated by env `FIXTURE_BUG=1`: `web-app` (React+Vite, routes /, /settings, /orders, shared component, one a11y violation behind FIXTURE_BUG), `api-service` (Node Hono REST + openapi.yaml, breaking change behind FIXTURE_BUG), `go-service` (Chi + Redis stream consumer + Postgres table, go tests tagged `// @ac AC-1`), `logger-service` (Go consumer to stdout JSON; no HTTP UI; no voice paths), `voice-mock` (fake `twoway` Go binary that reads a WAV + template, writes the four artifacts from FORGEQA/e2e-spec/examples/artifacts into a `disk` bucket and prints TransactionID/ServerCID/ClientCID, exits per template evaluation), `python-service` (FastAPI + pytest). Add 12 gate fixture tickets, 30 AC sufficiency samples, 20 failure logs and webhook payload samples under fixtures/data as listed in FIXTURES.md. `make e2e-fixtures-up` boots them.

**Acceptance criteria**

- **AC-1** [happy] Given `make schema && make seed`, when `SELECT key FROM qa_projects`, then HOS, LOOM, OTH exist, qa_project_members has rows for u-qa/u-appr/u-view on p-hos and u-loom on p-loom, and qa_model_routes has platform rows for all eight logical models pointing at provider mock.
- **AC-2** [negative] Given seed run twice, when the second run completes, then no unique-key errors occur and row counts are unchanged (pure upsert).
- **AC-3** [happy] Given `make e2e-fixtures-up`, when each fixture's healthcheck is polled, then web-app :5173, api-service :3001/openapi.json, go-service :8085/healthz, logger-service (stdout heartbeat), python-service :8000/docs and voice-mock binary `--version` all respond within 90 s.
- **AC-4** [edge] Given FIXTURE_BUG=1 for go-service, when `make test` in fixtures/qa/go-service, then exactly the test tagged @ac AC-2 fails (deterministic failure for classification fixtures); without the flag all tests pass.
- **AC-5** [happy] Given `go test ./pkg/lib/seed/... ./fixtures/qa/voice-mock/...` and each fixture's own `make test`, when run in CI, then they pass, and a fixtures inventory test asserts every file listed in FORGEQA/spec/FIXTURES.md exists.

**Technical.** API: none · Migration: data only (upserts) · Idempotency: seed is upsert-only · Config keys: — · Vendors: Node 20 (fixtures), Python 3.12 (fixtures)

**Implementer notes.** Keep fixtures tiny (< 300 LOC each). The voice-mock twoway binary must accept the exact flags of the real tool (-gotest -listen -out -dest -wav -bucket -template) and honour `-bucket disk` by writing `<tid>.json`, `<tid>_stats.json`, `<tid>_qa.json`, `<tid>_score.json` next to `-out`. Gate fixture tickets: 6 pass / 6 fail each missing exactly one distinct item (why too short, no what, one AC, AC not GWT, unknown environment, placeholder text).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-014/` · technical `docs/technical/platform/seed-dev-fixtures-fixtures-qa.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-014/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/seed-dev-fixtures-fixtures-qa.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FIXTURES](FORGEQA/spec/FIXTURES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-015 — Config engine: schemas, DB revisions, precedence merge, rollback, repo sync

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008, P-010  
**Lock units** `pkg/lib/config`, `cmd/qa-api/handlers/config`, `schemas/config`, `examples/.forge/qa`, `tasks/P-015`, `docs/technical/platform/config-engine.md`

**Why.** Everything is web-configurable: the run store is the primary configuration source, repo `.forge/qa/*` files are optional, every change is a revision with diff and rollback, and stages read one merged effective config. Without a single engine each stage would read YAML from different places and the console could not show where a value came from.

**What.** Create `pkg/lib/config`: schemas for kinds `qa` (project-config.json: configSync, writeScope, openapi[], voice{paths, areaLabels}, pipeline{planApproval, requireAcceptedSteps}, phases.autoContinue, clarification{mode, ttlHours}, authoring{target, maxCasesPerTicket}, manualQueue{skipWhen, slaHours}, report{commentPerPass}, jira{stepsTarget, planTarget, componentsFromAreas, transitions, fields}, skills{basePack, costCeiling}, memory{injectTokens, sync}, scout{nightly}, library{autoApproveAfterPasses, retireAfterFails}, learning, brief{maxTokens, maxMinutes}, budget{perRunUsd, perDayUsd}, evidence{ttlDays}, recording, datasets, notifications), `thresholds`, `environments`, `areas`, `template` (v3 sections/required/regex/acIgnoreTags), `voice` (routes, artifacts, audio defaults), `strategy`, `memory` (sync options). `Effective(ctx, projectID) (Config, Sources)` merging built-in defaults ⊕ latest DB revision per kind ⊕ repo file (when configSync ∈ repo_file|both, fetched via SCM at default branch, cached by commit) with per-key source attribution. `Put(ctx, project, kind, body, actor)` validates against the schema, computes a JSON diff vs previous, inserts `qa_config_revisions`, publishes com.forgeqa.config.revised; `Rollback(revisionID)` creates a new revision equal to the target. `Sync(direction push|pull)`: pull imports repo files as a revision; push opens a PR limited to `.forge/qa/*` via the SCM adapter (C-006) writing YAML from the store. Routes: GET /v1/config (effective + sources), GET/PUT /v1/config/{kind}, GET /v1/config/revisions (list, diff), POST /v1/config/revisions/{id}/rollback, POST /v1/config/sync. Provide `config.Load` for the worker with a 30 s cache invalidated by config.revised events. Ship `examples/.forge/qa/*` (already in repo) validated by tests.

**Acceptance criteria**

- **AC-1** [happy] Given a project with no revisions, when GET /v1/config, then every key shows source=default and the values equal the documented defaults (e.g. manualQueue.slaHours 24, budget.perRunUsd 25, evidence.ttlDays 90).
- **AC-2** [happy] Given PUT /v1/config/thresholds {coverageChangedPct: 85}, when GET /v1/config/revisions, then one revision of kind thresholds exists with a diff showing 80→85 and actor = caller subject; GET /v1/config shows coverageChangedPct 85 source=revision:<id>.
- **AC-3** [negative] Given PUT /v1/config/qa with pipeline.planApproval = 'maybe', when validated, then 422 with the JSON pointer /pipeline/planApproval and no revision row is created.
- **AC-4** [edge] Given configSync=both and a repo `.forge/qa/thresholds.yaml` with retries 3 while a newer DB revision sets retries 2, when Effective is computed, then retries=2 with source=revision (store wins) and a warning `config_drift` lists the differing keys.
- **AC-5** [happy] Given POST /v1/config/revisions/{id}/rollback to the first thresholds revision, when GET /v1/config/thresholds, then values equal that revision and a new revision row (not a delete) records the rollback.
- **AC-6** [happy] Given `go test ./pkg/lib/config/...`, when run, then schema validation for every kind (using examples/.forge/qa/* as valid fixtures and mutated copies as invalid), merge precedence, diff, rollback and cache-invalidation tests pass.

**Technical.** API: additive: GET /v1/config, GET/PUT /v1/config/{kind}, GET /v1/config/revisions, POST /v1/config/revisions/{id}/rollback, POST /v1/config/sync (forge-qa-ext.yaml) · Migration: uses qa_config_revisions (002), qa_projects.settings (004) · Idempotency: PUT with identical body creates no new revision (returns current) · Config keys: — · Vendors: —

**Implementer notes.** Diff with a JSON-patch style library (evanphx/json-patch or wI2L/jsondiff). Store the merged snapshot in qa_projects.settings on every revision for fast worker reads. Template kind ships the v3 defaults from FORGEQA/jira/JIRA-TICKET-TEMPLATE.md (required core + optional sections + acIgnoreTags [proposed, declined]).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-015/` · technical `docs/technical/platform/config-engine.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-015/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/config-engine.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [CONFIG-KEYS](docs/technical/contracts/CONFIG-KEYS.md), [JIRA](FORGEQA/spec/JIRA.md), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-016 — Policy engine: embedded OPA, qa.rego write-scope and tool rules, fail-closed

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-004, P-018  
**Lock units** `pkg/lib/policy`, `policies`, `tasks/P-016`, `docs/technical/platform/policy-engine.md`

**Why.** Authoring writes only under test paths and never weakens tests; the first of the three enforcement layers is an OPA policy evaluated at the sandbox tool boundary on every write and exec. It must fail closed — a policy error denies — and be the same rego inside Forge (appended to F-181) and standalone.

**What.** Create `pkg/lib/policy`: embedded OPA (open-policy-agent/opa rego package) loading `policies/qa.rego` + project overlay from config (writeScope.allow/deny, skills' outputPaths merged at run time), `Evaluate(ctx, input) Decision{Allow bool, Reasons []string}` for inputs `{kind: write|exec|network|delete, path, realpath, command, argv[], host, run{projectId, ticketRef, stage, skillKeys[]}}`; deny by default; any evaluation error → deny with reason `policy_error` and error log. Rules in qa.rego (data-driven, tested with `opa test`): write allowed iff realpath matches an allow glob and no deny glob; deny writes to `.git/**`, CI config outside allowlist, lockfiles unless skill declares; exec allowed for commands in the union of skills' declared commands and a base list (go, node, pnpm, python, pytest, make, git read-only subcommands); deny `git push` except by the harness commit step, deny `rm -rf` outside sandbox tmp; network allowed only to hosts in `qa.yaml sandbox.egressAllow` ∪ skills' `requires.network`; delete of a test file always denied (integrity handles amend). Provide `policy.Middleware` hooks used by the sandbox adapter (P-017) and by `forge-qa integrity`. Ship `policies/qa_test.rego` with ≥ 25 cases and wire `opa test policies/` into `make check`. Document overlay format in policies/README.md.

**Acceptance criteria**

- **AC-1** [happy] Given writeScope.allow ['tests/**','**/*_test.go'] and a write to tests/api/orders_test.go, when Evaluate runs, then Allow=true with reason matching the glob.
- **AC-2** [negative] Given a write to src/handlers/orders.go, or to tests/link.go whose realpath is src/x.go, when Evaluate runs, then Allow=false with reason `outside_write_scope` and the realpath in Reasons.
- **AC-3** [negative] Given the rego file is syntactically broken in a unit test, when Evaluate runs, then Allow=false with reason policy_error (fail closed) and an error log is emitted.
- **AC-4** [edge] Given exec `git push origin main` from a skill sandbox and `git status`, when evaluated, then push is denied (`git_push_forbidden`) and status is allowed; `rm -rf /workspace/tests` is denied while `rm -rf /tmp/qa-*` is allowed.
- **AC-5** [happy] Given `opa test policies/ -v` and `go test ./pkg/lib/policy/...`, when run in make check, then all ≥ 25 rego cases and the Go wrapper tests pass.

**NFRs**

- **NFR-1** Evaluate ≤ 1 ms p95 per decision.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Use github.com/open-policy-agent/opa/rego with a prepared query for speed (< 1 ms per eval). Input.realpath is computed by the caller with fsx.RealPath. Keep the base exec allow-list in policies/data.json so projects can extend it via config overlay without editing rego.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-016/` · technical `docs/technical/platform/policy-engine.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-016/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/policy-engine.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [example qa.rego](examples/qa.rego), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-017 — Sandbox adapter: interface, docker impl, host dev mode, egress and write scope

**Layer** backend · **Priority** Highest · **Wave** 3 · **Blocked by** P-004, P-018  
**Lock units** `pkg/lib/sandbox`, `cmd/qa-egress`, `images/qa-egress`, `tasks/P-017`, `docs/technical/platform/sandbox-adapter.md`

**Why.** Authoring (S08), execution (S09), code brief (S03b) and skill self-tests run untrusted, model-written code against target repos. They need an isolated workspace with the repo at a ref, mounted skills, resource limits, an egress allow-list, a tool boundary that consults the policy engine, and artifact collection. Forge supplies its own sandbox; standalone needs docker today and k8s-job later, behind the same interface.

**What.** Create `pkg/lib/sandbox`: interface `Sandbox{Start(ctx, Spec) (Session, error)}`; `Spec{Image, RepoURL, Ref, Mounts[] (skills ro, workspace rw), Env (no secrets in env — inject via files with 0600 and unset after), CPU, MemMiB, TimeoutMin, EgressAllow []host, WriteScope, ReadOnly bool}`; `Session{Exec(ctx, argv, opts) (Result{ExitCode, Stdout, Stderr, DurationMs})`, `WriteFile`, `ReadFile`, `Diff() (patch, changedPaths)`, `Collect(globs) []Artifact`, `Close()}`. Every Exec/WriteFile/delete passes through `policy.Evaluate` first (kind exec/write/delete) — denial returns ErrPolicyDenied and is logged with reasons; every network request is constrained by an egress proxy sidecar (tiny Go HTTP CONNECT proxy `cmd/qa-egress` allowing only EgressAllow hosts; container has no direct network). Implementations: `docker` (docker SDK: create container from Image with `--network qa-sandbox` attached only to the egress proxy, non-root uid, read-only rootfs except /workspace and /tmp, ulimits, pids limit, seccomp default, memory/cpu from Spec; clone via `git` inside container using a short-lived read token from the SCM connector), `host` (dev-only, QA_SANDBOX_KIND=host, refuses when QA_ENV=prod, runs in a temp dir with the same policy checks). k8s-job and forge implementations are separate tickets (I-004, F-001) but the interface and a `Fake` sandbox live here. Ledger: every session records wall_ms as kind sandbox. `Diff()` uses `git diff --name-status -M` inside the workspace and returns rename-aware changed paths with realpaths.

**Acceptance criteria**

- **AC-1** [happy] Given docker available and Spec{Image: ghcr.io/forge-qa/skill-go:1, RepoURL: fixtures/qa/go-service (file://), Ref: main}, when Start then Exec(['go','test','./...']), then ExitCode 0, stdout contains 'ok', and Close removes the container.
- **AC-2** [negative] Given WriteScope allow ['tests/**'], when Exec(['sh','-c','echo x > src/main.go']) runs, then the write is denied by policy (ErrPolicyDenied with reason outside_write_scope) and Diff() reports no change to src/main.go.
- **AC-3** [negative] Given EgressAllow ['proxy.golang.org'], when Exec(['curl','-s','https://example.com']) runs, then it fails (proxy 403) while `go mod download` to proxy.golang.org succeeds; the egress proxy logs the denied host.
- **AC-4** [edge] Given a command that runs longer than TimeoutMin, when Exec is called, then it is killed, Result.ExitCode = -1 with error ErrTimeout, and the container is removed (no leak: `docker ps -a` filtered by label qa-run has zero entries after Close).
- **AC-5** [edge] Given a rename tests/a_test.go → tests/b_test.go inside the workspace, when Diff() is called, then changedPaths contains both with status R and the realpath of each.
- **AC-6** [happy] Given `go test -tags integration ./pkg/lib/sandbox/... ./cmd/qa-egress/...`, when run with docker, then start/exec/policy-deny/egress/timeout/diff/collect and host-mode-refused-in-prod tests pass; the Fake sandbox is covered by unit tests.

**NFRs**

- **NFR-1** Container start to first Exec ≤ 5 s with a cached image.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: QA_SANDBOX_KIND, QA_SANDBOX_IMAGE_PULL_POLICY, QA_SANDBOX_EGRESS_ALLOW, QA_ENV · Vendors: Docker Engine API

**Implementer notes.** github.com/docker/docker/client. Label containers `forge-qa.run=<runId>` for cleanup. Secrets (git token, model key) are written to /run/secrets/* files 0600 owned by the sandbox uid and removed after use; never in `docker inspect` env. Egress proxy: allow-list by exact host or `*.suffix`; log denied hosts at warn with run id. Provide `sandbox.Fake` that records Exec calls and returns scripted results for stage unit tests.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-017/` · technical `docs/technical/platform/sandbox-adapter.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-017/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/sandbox-adapter.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [FORGE-MOUNT](FORGEQA/spec/FORGE-MOUNT.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-019 — Living docs toolchain: technical and user MkDocs sites, Mermaid, docs check

**Layer** backend · **Priority** High · **Wave** 1 · **Blocked by** P-001  
**Lock units** `docs/mkdocs.technical.yml`, `docs/mkdocs.user.yml`, `docs/technical/index.md`, `docs/user/index.md`, `cmd/docs-check`, `mk/docs.mk`, `tasks/P-019`, `docs/technical/platform/living-docs-toolchain.md`

**Why.** Documentation is written by up to eighteen agents in parallel, one page per ticket, as each feature lands. Without one build for each source, a page check inside `make check` and diagrams that render, the docs drift from the code within days and nobody notices a missing page until the end. The toolchain must exist early so that every later ticket's documentation is verified in the same PR as its code.

**What.** Create the two documentation sources and their checks exactly as FORGEQA/spec/DOCS.md (page templates are already seeded by FORGEQA/bootstrap.sh in `docs/_templates/`). `docs/mkdocs.technical.yml` (docs_dir `technical`) and `docs/mkdocs.user.yml` (docs_dir `user`): mkdocs-material pinned in `versions.yaml` and run in the `squidfunk/mkdocs-material` image (no host Python), navigation generated from the folder tree and page titles (no hand-maintained nav, so parallel tickets never edit a shared file), search, Mermaid through pymdownx.superfences, admonitions, strict mode, output to `bin/docs/technical` and `bin/docs/user`. `docs/technical/index.md` (architecture overview with a Mermaid container diagram, how the technical source is organised, link to `docs/technical/contracts/`) and `docs/user/index.md` (what FORGE-QA does for a QA lead and for a developer, how the user source is organised). `cmd/docs-check` (Go): validates every page's frontmatter (title, ticket, audience, updated, related, screens); that `ticket` and `related` ids exist in FORGEQA/tickets/forge-qa-tickets.json; that every ticket merged on the branch (Forge-Ticket trailers in git log) has every page listed in its ticket `docs` field; that every image reference resolves and console user pages embed their screenshots; that every mermaid block is non-empty and starts with a diagram type. `mk/docs.mk`: targets `docs` (build both sites), `docs-serve`, `docs-check` (cmd/docs-check plus lychee offline link check over both built sites), and it appends docs-check to `CHECK_TARGETS` so `make check` runs it.

**Acceptance criteria**

- **AC-1** [happy] Given the seeded templates and the two index pages, when `make docs` runs, then both sites build in strict mode with zero warnings and the Mermaid diagram in docs/technical/index.md is present as a rendered diagram in bin/docs/technical.
- **AC-2** [negative] Given a page under docs/technical/platform/ without `ticket` in its frontmatter, when `make docs-check` runs, then it exits non-zero naming the file and the missing field.
- **AC-3** [negative] Given a branch whose git log has a commit with trailer `Forge-Ticket: P-010` and no page listed in P-010's `docs` field, when `make docs-check` runs, then it fails naming P-010 and the missing page path.
- **AC-4** [edge] Given a user page that references an image which does not exist, when `make docs-check` runs, then it fails naming the page and the image; given an empty mermaid block, it fails naming the file and line.
- **AC-5** [happy] Given `go test ./cmd/docs-check/...` and `make check`, when run, then the frontmatter, ownership, image and Mermaid unit tests pass and `make check` includes docs-check.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: mkdocs-material, lychee

**Implementer notes.** The `docs` field of each ticket in FORGEQA/tickets/forge-qa-tickets.json is the ownership map; read it, never copy it. A page whose `ticket` is not yet merged is allowed (work in flight). Keep cmd/docs-check dependency-free apart from a YAML parser.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-019/` · technical `docs/technical/platform/living-docs-toolchain.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-019/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/living-docs-toolchain.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [DOCS (living documentation)](FORGEQA/spec/DOCS.md), [MONOREPO](FORGEQA/spec/MONOREPO.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## P-018 — Ports: every engine/adapter interface + in-memory fakes + conformance suites

**Layer** backend · **Priority** Highest · **Wave** 2 · **Blocked by** P-003  
**Lock units** `pkg/lib/ports`, `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`, `cmd/qa-poller/wire.go`, `docs/technical/contracts/PORTS.md`, `tasks/P-018`, `docs/technical/platform/ports.md`

**Why.** Without frozen interfaces every stage, handler and engine ticket must wait for the concrete implementation it calls, which turns the build into one long chain and keeps most Cloud Agents idle. Freezing the ports once — with fakes and conformance suites — lets ~90 tickets start the moment the platform core lands, and E2E tickets prove the real wiring later.

**What.** Create `pkg/lib/ports` (interfaces only, no implementations) exactly as listed in docs/technical/contracts/PORTS.md, one file per port with godoc: Tracker, Scm, Git, Sandbox+Session, Policy, ObjectStore, Evidence, SecretResolver, Models (Complete/Embed), Budget, LedgerSink, ConfigReader, TicketParser, Gate, Memory, Library, Skills (ForProject/Enabled/Author/Execute/SelfTest), Selector, Applicability, Steps, Clarify, Approvals, ManualQueue, Runs (Start/Resume/History), Notifier, Harness, Integrity, Observe, Recording, Datasets, Verifiers, Renderer, BundleWriter, CodeIndex, Reentry, and the voice ports Synthesizer, Mixer, TwowayCompiler, TwowayDriver, VoiceAsserter, Replay. Types come from pkg/common (P-003); add any missing request/result structs to pkg/common in this PR. Create `pkg/lib/ports/fakes` with one in-memory fake per port (deterministic, scriptable, records calls; e.g. `fakes.NewTracker().OnGetIssue(key, raw)`, `fakes.NewModels().Reply(promptHash, json)`), and `pkg/lib/ports/portstest` with a conformance suite per port (`portstest.TrackerSuite(t, func() ports.Tracker)`) that every implementation ticket must run against its real implementation. Create the three composition roots `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`, `cmd/qa-poller/wire.go` that build a `ports.Deps` struct from registered constructors (`ports.Register("tracker", "jira_cloud", ctor)`), defaulting to fakes when QA_ENV=dev and no implementation is registered; implementation tickets add exactly one registration line (append-only shared file). Document every port, its owner ticket and its conformance suite in docs/technical/contracts/PORTS.md.

**Acceptance criteria**

- **AC-1** [happy] Given the ports package, when `go vet ./pkg/lib/ports/...` and `go doc ./pkg/lib/ports` run, then every port listed in docs/technical/contracts/PORTS.md exists with godoc on the interface and every method, and a test parses docs/technical/contracts/PORTS.md and fails if a listed port is missing or an extra one is undocumented.
- **AC-2** [happy] Given each fake, when its own conformance suite from portstest runs against it, then it passes (fakes are the reference behaviour implementation tickets must match).
- **AC-3** [negative] Given a scratch implementation of ports.Tracker whose UpsertComment creates a second comment for the same marker, when portstest.TrackerSuite runs against it, then the suite fails naming the idempotency case.
- **AC-4** [edge] Given QA_ENV=dev and no registered Tracker implementation, when cmd/qa-worker wire.go builds Deps, then Deps.Tracker is the fake and a warn log `port_using_fake` names it; with QA_ENV=prod the same situation is a startup error.
- **AC-5** [happy] Given `go test ./pkg/lib/ports/...` (fakes + suites) and `make check`, when run, then all pass and the forbidden check confirms pkg/lib/ports imports nothing from pkg/lib/* implementations (ports depend only on pkg/common and stdlib).

**Technical.** API: none (internal Go interfaces) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Keep interfaces small and context-first (`ctx context.Context` as first arg). No generics gymnastics. Fakes must be safe for concurrent use. When an implementation ticket needs a method the port lacks, it adds it additively in its own PR and updates the fake + suite + PORTS.md in the same PR (shared append-only rule). This ticket unblocks most of the graph — keep it to interfaces, fakes, suites and wiring; no business logic.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/P-018/` · technical `docs/technical/platform/ports.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/P-018/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/platform/ports.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PORTS (interfaces + fakes)](docs/technical/contracts/PORTS.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [FORGE-MOUNT](FORGEQA/spec/FORGE-MOUNT.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

---

# api — API (cmd/qa-api handlers per area)


## A-001 — Projects, members, tenants, archive and audit API with tenancy enforcement

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** P-008, P-018  
**Lock units** `cmd/qa-api/handlers/projects`, `pkg/lib/projects`, `pkg/lib/audit`, `tasks/A-001`, `docs/technical/api/projects-members-tenants-archive-audit.md`

**Why.** Console and CLI need a project record before any run, and the tenancy rules — tenant from token, body tenant ignored, cross-tenant reads 404, membership from a table — must be proven on the first real resource so every later handler copies a correct pattern. Audit rows for every write are required by the platform locks.

**What.** Implement in cmd/qa-api (handlers in `cmd/qa-api/handlers/projects/`, logic in `pkg/lib/projects`): POST /v1/projects {key, name, scmKind?, trackerKind?, settings?} 201 Project (tenant from Claims; key unique per tenant; 409 on duplicate; 422 on invalid key `^[A-Z][A-Z0-9]{1,9}$`), GET /v1/projects (paginated, only projects the caller is a member of; tenant_admin/platform_admin see all in tenant), GET /v1/projects/{id} 200/404, PUT /v1/projects/{id} (name, settings via config engine kind qa), POST /v1/projects/{id}/archive 200 (archived projects reject new runs with 409 `archived`), GET/POST /v1/projects/{id}/members, DELETE /v1/projects/{id}/members/{subject} (roles project_admin|qa|approver|viewer; last project_admin cannot be removed → 409), GET/POST /v1/tenants (platform_admin only), GET /v1/audit (?actor&action&from&to, paginated, project-scoped or tenant-wide for tenant_admin). On project create: clone the base skill pack into qa_project_skills (calls skills.Registry from K-001; until K-001 lands, insert from `qa.yaml skills.basePack` names), create the default environment `local-compose`, and write an initial config revision kind qa from defaults. `pkg/lib/audit.Record(ctx, action, payload)` helper used by every write handler in the codebase; payload passes through redact. Full OpenAPI schemas for every path in forge-qa.yaml / forge-qa-ext.yaml.

**Acceptance criteria**

- **AC-1** [happy] Given tok-t1-admin and body {key:DEMO, name:Demo}, when POST /v1/projects, then 201 with id, tenantId=t1, key=DEMO, archived=false; qa_project_skills has the base-pack rows for the new project; qa_config_revisions has one kind=qa row; qa_audit has action project.created.
- **AC-2** [negative] Given body {key:DEMO2, name:x, tenant_id:t2, tenantId:t2} with tok-t1-admin, when POST, then the stored tenant is t1 and the response tenantId is t1 (body tenant ignored, not an error).
- **AC-3** [negative] Given tok-t2-qa, when GET /v1/projects/p-hos, then 404 {code:not_found} and the body contains no name or key; GET /v1/projects for tok-t2-qa lists only p-other.
- **AC-4** [edge] Given project p-hos archived by POST /archive, when POST /v1/runs for p-hos (once A-002 exists; here a unit test on projects.AssertActive), then 409 {code:archived}; and when DELETE the only project_admin member, then 409 {code:last_admin}.
- **AC-5** [negative] Given tok-t1-qa (not admin), when POST /v1/projects or POST /v1/tenants, then 403 forbidden; and when tok-t1-viewer GET /v1/audit, then 200 with only entries for projects they belong to.
- **AC-6** [happy] Given `go test ./cmd/qa-api/... ./pkg/lib/projects/... ./pkg/lib/audit/...`, when run, then 201/401/403/404/409/422 cases, membership list filtering, archive, base-pack clone and audit recording all pass using dbtest and the fixture tokens.

**Technical.** API: additive: POST/GET /v1/projects, GET/PUT /v1/projects/{id}, POST /v1/projects/{id}/archive, GET/POST /v1/projects/{id}/members, DELETE /v1/projects/{id}/members/{subject}, GET/POST /v1/tenants, GET /v1/audit · Migration: none · Idempotency: POST /v1/projects honours Idempotency-Key; archive is idempotent · Config keys: — · Vendors: —

**Implementer notes.** Handlers are thin: decode → auth checks already done by middleware → pkg/lib call inside db.WithTenant → WriteJSON. Membership check for GET by id must return 404 (not 403) when the project is in another tenant and 403 when same tenant but not a member.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-001/` · technical `docs/technical/api/projects-members-tenants-archive-audit.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-001/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/projects-members-tenants-archive-audit.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OpenAPI core](api/openapi/forge-qa.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-002 — Runs API: start (lock, pass, idempotency), list, detail, SSE, cancel, resume

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** P-008, P-010, P-018  
**Lock units** `cmd/qa-api/handlers/runs`, `pkg/lib/runs`, `tasks/A-002`, `docs/technical/api/runs-api.md`

**Why.** Starting a run is the entry to everything: it must create qa_runs with the right pass number and mode, take the per-ticket lock, publish run.started so the worker wakes over the bus (never HTTP), and expose detail plus a live SSE stream so the console and Jira readers see progress. Q1 and Q7 are answered by this API.

**What.** Implement `pkg/lib/runs` + handlers: POST /v1/runs {ticketRef, trigger manual|webhook|poll|schedule|console|ci, mode fresh|retest|test_fix|replan|regression, fromStage?, ref{branch, commit, prUrl}?, options{dryRun, stages[], planApproval, budgetUsdMicros}} header X-Forge-Project → 202 Run: validates ticket exists (qa_tickets_local or tracker fetch via C-001 when present; 422 `ticket_not_found`), project active, lock free (`qa_locks` insert with TTL 2 h else 409 `locked` with holder and expires_at), computes pass = max(pass)+1 for (project, ticket_ref) and previous_run_id, budget from options or config, inserts qa_runs status queued + qa_work_queue state queued, publishes com.forgeqa.run.started (FakeBus in tests), audits. POST /v1/phases/run {ticketRef, phase A|B|C, ref?} maps to stage ranges (A: S00–S02, B: S03–S07, C: S08–S11) and enforces `pipeline.requireAcceptedSteps` for C (409 `steps_not_accepted`) — the worker (W-001) honours `options.stages`. GET /v1/runs (filters ticketRef, status, mode, from, to; paginated), GET /v1/runs/{id} RunDetail (run + overall + cases from qa_run_cases + stage summary + verdict summary + links to bundle/steps/plan), GET /v1/runs/{id}/stages (full outputs, redacted), GET /v1/runs/{id}/events SSE (replays qa_stage_results since Last-Event-ID, then live from bus stage.completed/run.awaiting/run.finished via an in-process fan-out; heartbeat 15 s; closes on finished), POST /v1/runs/{id}/cancel (status cancelled, lock released, publishes run.finished overall=cancelled, worker honours cancellation at stage boundaries), POST /v1/runs/{id}/resume {fromStage?} (only when status awaiting; publishes run.resumed). Cross-project run ids → 404 with generic body (Q7 fixture idor-run.json). Seed-run fixtures from P-014 make Q1 pass without the worker.

**Acceptance criteria**

- **AC-1** [happy] Given tok-t1-qa, X-Forge-Project p-hos, body {ticketRef:HOS-1, trigger:manual, mode:fresh}, when POST /v1/runs, then 202 with id, pass=1 (or previous+1), status queued; qa_locks holds (p-hos,HOS-1); qa_work_queue has state queued; FakeBus recorded com.forgeqa.run.started with runId, projectId, ticketRef, pass, mode, phase, fromStage.
- **AC-2** [negative] Given a lock held for (p-hos,HOS-1), when POST /v1/runs again, then 409 {code:locked} with holder and expiresAt; and given missing X-Forge-Project, then 422 {code:project_required}.
- **AC-3** [negative] Given Bearer tok-t1-loom, when GET /v1/runs/run-1 (a p-hos run), then 404 {code:not_found, message:'run not found'} and the body contains neither HOS-1 nor hos.logs.raw (fixtures/data/idor-run.json).
- **AC-4** [happy] Given seeded run-1, when GET /v1/runs/run-1 with tok-t1-qa, then 200 with overall=pass and cases [{acId:AC-1, skillKey:gotest-unit, status:pass},{acId:AC-3,…}] matching fixtures/data/run-pass.json.
- **AC-5** [edge] Given an SSE client connected with Last-Event-ID = 2 while 4 stage results exist, when connected, then it receives stage results 3 and 4 as `event: com.forgeqa.stage.completed` then heartbeats every 15 s, and receives a live event when FakeBus publishes stage.completed for that run; the stream ends after run.finished.
- **AC-6** [edge] Given POST /v1/phases/run {ticketRef:HOS-1, phase:C} while the ticket's latest TestStepSet is in_review and pipeline.requireAcceptedSteps=true, when called, then 409 {code:steps_not_accepted}; with phase A, then 202 and options.stages = [S00,S01,S02].
- **AC-7** [happy] Given `go test ./pkg/lib/runs/... ./cmd/qa-api/... -run Runs`, when run, then start/lock/pass-numbering/idempotency-key/404-idor/list-filters/SSE-replay/cancel/resume cases pass with FakeBus and dbtest.

**Technical.** API: POST /v1/runs 202/401/403/409/422; GET /v1/runs; GET /v1/runs/{id} 200/404; GET /v1/runs/{id}/stages; GET /v1/runs/{id}/events SSE; POST /v1/runs/{id}/cancel; POST /v1/runs/{id}/resume; POST /v1/phases/run 202/409/422 · Migration: none · Idempotency: Idempotency-Key on POST /v1/runs; lock prevents duplicate concurrent runs; cancel/resume idempotent · Config keys: — · Vendors: —

**Implementer notes.** Pass numbering must be computed inside the same transaction as the lock insert to avoid races (SELECT … FOR UPDATE on qa_runs rows of the ticket or rely on the lock row). SSE: use http.Flusher; set `X-Accel-Buffering: no`. In-process fan-out is a per-run channel registry fed by the bus subscriber in qa-api (P-010). Redact stage outputs before returning (they may contain excerpts).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-002/` · technical `docs/technical/api/runs-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-002/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/runs-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OpenAPI core](api/openapi/forge-qa.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [FIXTURES](FORGEQA/spec/FIXTURES.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-003 — Work queue API and dashboard counters

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008  
**Lock units** `cmd/qa-api/handlers/queue`, `cmd/qa-api/handlers/dashboard`, `tasks/A-003`, `docs/technical/api/work-queue-api-dashboard-counters.md`

**Why.** Screen 02 is the agent's work queue — running, awaiting, waiting-author, kicked-back — and must never be confused with the human manual inbox. The dashboard needs one cheap endpoint with the counters every user looks at first: in-flight, queue depths, last verdicts, cost today, integrity failures, open clarifications and approvals.

**What.** Implement GET /v1/queue/work (X-Forge-Project; filters state, phase; paginated) from qa_work_queue joined with qa_runs (ticket_ref, run id, pass, mode, phase, stage, state, reason, updated_at, awaiting reason and the id of the clarification/approval when state starts with awaiting_) and GET /v1/dashboard returning {inFlight, workQueue{byState}, manualQueue{pending, inReview, slaAtRisk}, lastVerdicts[10]{ticketRef, pass, overall, at}, costTodayUsdMicros, costMonthUsdMicros, budgetMonthUsdMicros, integrityFailures7d, openClarifications, openApprovals, kickedBack7d, passRate30d}. Both are read-only aggregations with indexes from 004; each query must be bounded (no full scans over qa_work_ledger — use daily rollup view or indexed date range). Validate the `state` filter against `common.WorkState.Values()` (P-003); the handlers never transition states (the worker owns transitions in `pkg/lib/workqueue`). OpenAPI in forge-qa-console.yaml with full schemas.

**Acceptance criteria**

- **AC-1** [happy] Given a running run on p-hos, when GET /v1/queue/work, then one item with ticketRef, state running, stage and pass; and given a run parked with a clarification, then state awaiting_clarification and clarificationId set.
- **AC-2** [negative] Given tok-t2-qa with X-Forge-Project p-hos, when GET /v1/queue/work or /v1/dashboard, then 404 not_found (cross-tenant) and no counters leak.
- **AC-3** [edge] Given qa_work_ledger rows for today totalling 1,250,000 micros and yesterday 5,000,000, when GET /v1/dashboard, then costTodayUsdMicros=1250000 and costMonthUsdMicros includes both (assuming same month) — computed with an indexed range query (EXPLAIN in test shows index usage).
- **AC-4** [negative] Given a request with ?state=teleporting, when GET /v1/queue/work, then 422 {code:invalid_state} listing the valid states from the shared state machine.
- **AC-5** [happy] Given `go test ./pkg/lib/queue/... ./cmd/qa-api/... -run Work|Dashboard`, when run, then list, filters, empty project → {items:[]}, dashboard counters and state-machine tests pass.

**Technical.** API: GET /v1/queue/work 200/401/404/422; GET /v1/dashboard 200 · Migration: 008_rollups.sql: qa_ledger_daily · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Add a daily materialization table `qa_ledger_daily(project_id, day, cost_usd_micros, tokens_in, tokens_out)` in 008_rollups.sql maintained by the ledger recorder (upsert on append) so dashboard cost is O(days).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-003/` · technical `docs/technical/api/work-queue-api-dashboard-counters.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-003/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/work-queue-api-dashboard-counters.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OpenAPI console](api/openapi/forge-qa-console.yaml), [SCREENS](FORGEQA/spec/SCREENS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-004 — Tickets API: one parser (Jira/paste/JSON/file), workbench GET/PUT, gate, link

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** P-008, P-018, P-014  
**Lock units** `cmd/qa-api/handlers/tickets`, `pkg/lib/tickets`, `tasks/A-004`, `docs/technical/api/tickets-api.md`

**Why.** Every ticket source — Jira description, pasted markdown, expanded JSON, a local file, a PR — must go through the same template-v3 parser so the gate is identical and ticketless projects work. The workbench needs to load, edit and save Why/What/ACs without waiting for Jira, and a local ticket must be linkable to Jira later with replay of what Phase A/B already produced.

**What.** Create `pkg/lib/tickets`: `Parse(source, raw) (common.Ticket, []Warning, error)` handling markdown (template v3 headings, `AC-n[ (proposed|declined)]: Given…when…then…` lines, `[negative]`-style kind hints, NFR lines, optional sections incl. Feature Flag, Release Notes (≤280/≤3 impacts), UI, Logging, Metrics, Analytics, Environment & Test Data, Dependencies/Risks/Links, `(AI-expanded — sources: …)` markers), JSON (ForgeQaJiraBatchExpanded ticket object → same struct), Jira issue JSON (fields.description in ADF or wiki → markdown → parser; customfields via project config), and file (.md/.json). `Render(ticket) markdown` (canonical v3) for write-back. Store in qa_tickets_local (source, jira_key, raw_text, payload validated by schemas/ticket.json, gate_status). Routes: POST /v1/tickets {source, markdown|json|file, jiraKey?, repos[]} 201 (ref = jiraKey or `LOCAL-<n>` per project), GET /v1/tickets (paginated, filters gateStatus, source), GET /v1/tickets/{ref} (payload + raw + gate summary + latest steps revision + runs), PUT /v1/tickets/{ref} {why, what, acceptanceCriteria[], optional sections…; strict?: bool} → re-parse/validate; when strict=true and the structural gate would fail → 422 with the missing list (same engine as S01 structural part, exposed by W-004 as `gate.Structural`; until then implement structural rules here and W-004 reuses them), GET /v1/tickets/{ref}/gate (latest CompletenessReport + AcAssessment from stage results), POST /v1/tickets/{ref}/link-jira {jiraKey | create:true, writeBack} (requires tracker connector; create uses Render; writeBack replays gate comment/labels/steps from stored stage outputs via the tracker adapter; records in qa_audit). AC numbering: never renumber; `(declined)` ACs kept; new ACs from PUT get max(n)+1.

**Acceptance criteria**

- **AC-1** [happy] Given examples/pasted-ticket.md, when POST /v1/tickets {source:pasted, markdown}, then 201 with ref LOCAL-1, payload.why/what/acceptanceCriteria populated, AC kinds inferred from `[negative]` hints, optional sections present where the markdown has them and null elsewhere.
- **AC-2** [happy] Given FORGEQA/jira/forge-qa-jira-tickets.example.json ticket PRD-01, when POST /v1/tickets {source:api, json}, then the stored payload equals the JSON (after normalization) and Render produces markdown that re-parses to an equal payload (round-trip test).
- **AC-3** [negative] Given PUT /v1/tickets/{ref} with why of 3 words and strict=true, when called, then 422 {code:gate_failed, missing:[{field:why, kind:malformed, expected:'40–150 words', found:'3 words'}]} and the stored payload is unchanged; with strict=false, then 200 and gate_status=fail.
- **AC-4** [edge] Given a markdown with `AC-3 (declined): …` and `AC-5 (proposed): …`, when parsed, then both are retained with tags, `acceptanceCriteria` for gating counts only untagged ACs, and a PUT adding a new AC assigns AC-6 (never reuses 3 or 5).
- **AC-5** [edge] Given a Jira issue JSON whose description is ADF, when parsed, then headings and AC lines are recovered identically to the markdown fixture (fixture pair fixtures/data/tickets/hos-42.adf.json ↔ hos-42.md).
- **AC-6** [happy] Given `go test ./pkg/lib/tickets/... ./cmd/qa-api/... -run Tickets`, when run, then parser fixtures (12 gate tickets, JSON example, ADF pair), render round-trip, PUT strict/lenient, numbering and link-jira (with mock tracker) tests pass.

**Technical.** API: POST/GET /v1/tickets; GET/PUT /v1/tickets/{ref} 200/404/422; GET /v1/tickets/{ref}/gate; POST /v1/tickets/{ref}/link-jira 200/404/409 · Migration: none · Idempotency: POST honours Idempotency-Key; PUT is last-write-wins with updated_at check (409 on stale If-Match) · Config keys: — · Vendors: —

**Implementer notes.** Markdown parsing with goldmark AST (headings → sections). ADF → markdown via a small converter (paragraph, heading, bulletList, orderedList, codeBlock, table minimal). Template rules come from config kind `template` (P-015) — required sections, AC regex, acIgnoreTags. Keep parse pure (no DB) so the worker reuses it.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-004/` · technical `docs/technical/api/tickets-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-004/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/tickets-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [JIRA](FORGEQA/spec/JIRA.md), [Template v3](FORGEQA/jira/JIRA-TICKET-TEMPLATE.md), [Expanded JSON schema](FORGEQA/jira/forge-qa-jira-tickets.schema.json), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-005 — Skills API: catalog, project pins, import, selftest, manifest, delete guard

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008, P-018  
**Lock units** `cmd/qa-api/handlers/skills`, `tasks/A-005`, `docs/technical/api/skills-api.md`

**Why.** Skills are the product's unit of capability and are data; the console and CLI must list the platform catalog, enable/disable/pin per project, import new skill folders, run their self-tests and read manifests, and be prevented from deleting a skill that runs or assets still reference. Disabling twoway must hide voice everywhere.

**What.** Handlers over `pkg/lib/skills` (K-001): GET /v1/skills/catalog (all qa_skills rows: key, version, maturity, title, proves, origin, source_digest), GET /v1/skills (project view: catalog ∩ pins with enabled/version/origin; paginated), PATCH /v1/skills/{skillKey} {enabled?, version?} 200/404/409 (version must exist in catalog; disabling publishes com.forgeqa.skill.changed; enabling a costClass high skill records an approval when skills.costCeiling < high), POST /v1/skills/import (multipart zip or {gitUrl, ref}) → registry.Validate → qa_skills row origin imported maturity proposed (422 with manifest errors otherwise; 409 duplicate key+version), POST /v1/skills/{skillKey}/selftest 202 (runs Runtime.SelfTest in the sandbox; result stored as a qa_stage_results-like row in new table qa_skill_selftests (009_skills.sql) and streamed via SSE /v1/skills/{skillKey}/selftest/events), GET /v1/skills/{skillKey}/manifest (skill.yaml + SKILL.md text), DELETE /v1/skills/{skillKey} 204 for imported/learned skills with no references, 409 `referenced` listing counts of qa_run_cases/qa_test_assets/qa_project_skills; bundled skills cannot be deleted (409 `bundled`) only deprecated via PATCH maturity (platform_admin). Voice gating helper `skills.Enabled(ctx, project, 'twoway-voice-e2e')` used by A-018 and the console.

**Acceptance criteria**

- **AC-1** [happy] Given a freshly created project, when GET /v1/skills, then the base pack (FORGEQA/spec/SKILLS.md) is listed enabled with pinned versions and twoway-voice-e2e is absent or enabled=false.
- **AC-2** [negative] Given PATCH /v1/skills/twoway-voice-e2e {enabled:false}, when GET /v1/voice/scenarios (A-018) or skills.Enabled is evaluated, then 403 {code:skill_disabled} / false; and FakeBus recorded com.forgeqa.skill.changed.
- **AC-3** [negative] Given a zip whose skill.yaml lacks `execution.runner`, when POST /v1/skills/import, then 422 with the JSON pointer /execution/runner and no qa_skills row.
- **AC-4** [edge] Given an imported skill referenced by one qa_run_cases row, when DELETE, then 409 {code:referenced, counts:{runCases:1}}; after the reference is removed, then 204.
- **AC-5** [happy] Given POST /v1/skills/redis-inject/selftest with the Fake sandbox scripted to pass, when polled, then the selftest row shows status ok and the SSE stream emitted a completion event.
- **AC-6** [happy] Given `go test ./cmd/qa-api/... -run Skills`, when run, then catalog/project list/patch/import-validate/selftest/delete-guard/bundled-guard cases pass.

**Technical.** API: GET /v1/skills/catalog; GET /v1/skills; PATCH /v1/skills/{skillKey}; POST /v1/skills/import 201/409/422; POST /v1/skills/{skillKey}/selftest 202; GET …/manifest; DELETE /v1/skills/{skillKey} 204/409 · Migration: 009_skills.sql: qa_skill_selftests(id, project_id, skill_key, version, status, output JSONB, created_at) · Idempotency: PATCH idempotent; import of identical digest 409 · Config keys: — · Vendors: —

**Implementer notes.** All skill logic is in pkg/lib/skills (K-001); this ticket is HTTP only. Import size limit 20 MiB. Git import clones with depth 1 into a temp dir inside the sandbox (never on the API host).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-005/` · technical `docs/technical/api/skills-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-005/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/skills-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [OpenAPI core](api/openapi/forge-qa.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-006 — Library API: list, search by AC text, approve/retire, versions, provenance

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008, P-018  
**Lock units** `cmd/qa-api/handlers/library`, `tasks/A-006`, `docs/technical/api/library-api.md`

**Why.** Reuse must query the approved library, not grep the inventory, and humans must be able to approve, retire and inspect the provenance of every asset the agent authored. Q4 (can we reuse a prior asset for this AC?) is answered here.

**What.** Handlers over `pkg/lib/library` (W-027): GET /v1/library (X-Forge-Project; filters area, skill, ac, status candidate|approved|retired, kind; paginated; each item: id, skillKey, kind, path, name, approval, reusable, stats, provenance summary, latest version), GET /v1/library/{id} (full provenance: runId, ticketRef, stepsRev, acIds, fingerprint, versions), POST /v1/library/search {acText, areas[], skillKey?} → ranked items with similarity scores (embeddings via models.Embed qa-embed, falls back to trigram when embeddings unavailable), POST /v1/library/{id}/approve {approval approved|retired|candidate, reason} (approver/project_admin; audits; publishes com.forgeqa.asset.approved), GET /v1/library/{id}/versions. Cross-project → 404. Seed one reusable gotest-unit asset for p-hos exists from P-014 so the API works before the worker registers assets.

**Acceptance criteria**

- **AC-1** [happy] Given the seeded p-hos asset, when GET /v1/library?skill=gotest-unit with tok-t1-qa, then one item with path, name, approval and provenance.runId.
- **AC-2** [negative] Given tok-t2-qa with X-Forge-Project p-hos, when GET /v1/library, then 404 not_found; and given tok-t1-viewer POST /approve, then 403.
- **AC-3** [edge] Given ac=AC-1 filter and no qa_inventory_ac_map/provenance acIds match, when GET /v1/library?ac=AC-1, then 200 {items:[], nextCursor:null} (empty, not an error).
- **AC-4** [happy] Given POST /v1/library/search {acText:'retention trims entries older than 30 days'} with the mock embedder returning fixed vectors, when called, then items are ordered by score descending and each carries `score` and `matchedOn` (acText|area|skill).
- **AC-5** [happy] Given `go test ./cmd/qa-api/... -run Library`, when run, then list/filter/404/approve/versions/search (with mock embed and trigram fallback) cases pass.

**Technical.** API: GET /v1/library; GET /v1/library/{id}; POST /v1/library/search; POST /v1/library/{id}/approve; GET /v1/library/{id}/versions · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Trigram fallback via Postgres pg_trgm on name+provenance text (enable extension in 009 if allowed; else Go-side similarity). Never scan qa_inventory_files here (that is /v1/inventory).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-006/` · technical `docs/technical/api/library-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-006/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/library-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [STRATEGIES](FORGEQA/spec/STRATEGIES.md), [OpenAPI core](api/openapi/forge-qa.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-007 — Manual queue API: enqueue rule (FAIL never), list, accept/reject, SLA

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** P-008, P-010, P-018  
**Lock units** `cmd/qa-api/handlers/manualqueue`, `pkg/lib/queue`, `tasks/A-007`, `docs/technical/api/manual-queue-api.md`

**Why.** Humans only see pass and risk runs; a FAIL in the manual inbox violates the golden record and Q6. The API must expose the queue per project with SLA, and accept/reject must update state, publish queue.decided so Jira and the PR are updated, and remain as aliases of the richer submit flow.

**What.** `pkg/lib/queue.Manual`: `Enqueue(ctx, run, verdict)` inserts qa_manual_queue only when verdict.overall ∈ {pass, risk} and `manualQueue.skipWhen` does not match (`pass_and_no_risk` skips pure pass); FAIL/kicked_back/cancelled → no row, returns ErrNotEligible (worker S11 treats as normal); sets state pending, overall, ticket_ref, sla_due_at = now + manualQueue.slaHours; publishes com.forgeqa.queue.enqueued. Routes: GET /v1/queue/manual (X-Forge-Project; filters state, overdue; paginated; item: id, runId, ticketRef, pass, overall, state, slaDueAt, assignee, origin), POST /v1/queue/manual/{id}/assign {assignee}, POST /v1/queue/manual/{id}/accept {reason?} → state accepted (alias of submit overall=pass, see A-010), POST /v1/queue/manual/{id}/reject {reason} → state rejected (alias of submit overall=fail; 422 when reason empty), both approver role, 409 when already decided, publish com.forgeqa.queue.decided {queueId, runId, state, overall, actor}; audit. SLA sweep function `queue.SweepSLA(ctx)` marking overdue (publishes queue.sla_breached once per item; C-007 schedules it). Fixture fixtures/data/run-fail-not-queued.json drives the Q6 test.

**Acceptance criteria**

- **AC-1** [happy] Given a verdict overall=pass for run-2 on p-hos, when Enqueue runs, then a qa_manual_queue row state=pending overall=pass slaDueAt ≈ now+24h exists and GET /v1/queue/manual includes runId run-2.
- **AC-2** [negative] Given a verdict overall=fail for run-fail-1, when Enqueue runs, then no qa_manual_queue row exists for run-fail-1 and GET /v1/queue/manual does not include it (fixtures/data/run-fail-not-queued.json).
- **AC-3** [negative] Given tok-t1-qa (role qa, not approver), when POST /v1/queue/manual/{id}/accept, then 403; given tok-t1-approver POST /reject with empty reason, then 422.
- **AC-4** [happy] Given tok-t1-approver, when POST /v1/queue/manual/{id}/reject {reason:'AC-2 evidence missing'}, then 200 state=rejected, FakeBus recorded com.forgeqa.queue.decided with state rejected and actor u-appr, and a second reject returns 409.
- **AC-5** [edge] Given manualQueue.skipWhen=pass_and_no_risk and a verdict with overall=pass and zero RISK ACs, when Enqueue runs, then ErrNotEligible (no row); with one RISK AC, then a row is created.
- **AC-6** [happy] Given `go test ./pkg/lib/queue/... ./cmd/qa-api/... -run Manual`, when run, then enqueue eligibility (all overall values), list/filter/overdue, assign, accept/reject/409/422/403 and SLA sweep cases pass.

**Technical.** API: GET /v1/queue/manual; POST /v1/queue/manual/{id}/assign; POST /v1/queue/manual/{id}/accept 200/401/403/404/409; POST /v1/queue/manual/{id}/reject 200/422 · Migration: none · Idempotency: accept/reject: second call 409 already_decided · Config keys: — · Vendors: —

**Implementer notes.** Enqueue is the ONLY code path that inserts qa_manual_queue (grep test asserts a single insert site). Keep accept/reject as thin aliases that call manualqa.Submit (A-010) once it exists; until then implement state change here and A-010 refactors.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-007/` · technical `docs/technical/api/manual-queue-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-007/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/manual-queue-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [MANUAL-QA](FORGEQA/spec/MANUAL-QA.md), [OpenAPI core](api/openapi/forge-qa.yaml), [FIXTURES](FORGEQA/spec/FIXTURES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-008 — Manual-only sessions and per-AC marks

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** A-007  
**Lock units** `cmd/qa-api/handlers/manualqa`, `pkg/lib/manualqa`, `tasks/A-008`, `docs/technical/api/manual-only-sessions-ac-marks.md`

**Why.** Approvers must be able to run a human QA session when no skill applies or extra proof is required, and record which AC a person checked with what outcome; accept/reject alone cannot capture that. Manual-only runs still go through the same run and queue tables so reports and Jira stay consistent.

**What.** `pkg/lib/manualqa`: `Start(ctx, project, ticketRef, comment)` creates qa_runs {mode manual_only, phase C, status awaiting, pass incremented}, qa_manual_queue {origin manual_only, state in_review, overall null}, qa_manual_reviews {actor}, one qa_manual_ac_results per untagged AC of the ticket status untested (ACs from the normalized ticket; 422 `no_acs` when none; 409 `open_review` when a review for the ticket is not submitted; 404 ticket unknown). Routes: POST /v1/queue/manual/start {ticketRef, comment?} 201 {queueId, reviewId, runId, acResults[]}, GET /v1/queue/manual/{id} (item + review + acResults + evidence list + ticket ACs text), PUT /v1/queue/manual/{id}/acs {results:[{acId, status untested|pass|fail|risk|blocked|na, comment}]} 200 (422 unknown acId; 409 when review submitted), POST /v1/queue/manual/{id}/claim (assignee = caller). Roles: qa|approver write; viewer 403. Also allow marks on agent-origin items (state pending → in_review on first mark). Publish com.forgeqa.queue.enqueued for manual-only starts so Jira gets label qa:queued-manual.

**Acceptance criteria**

- **AC-1** [happy] Given tok-t1-approver, X-Forge-Project p-hos and ticket HOS-1 with 3 untagged ACs (+1 declined), when POST /v1/queue/manual/start {ticketRef:HOS-1}, then 201 and GET item shows exactly 3 acResults status untested, run mode manual_only, queue origin manual_only state in_review.
- **AC-2** [negative] Given tok-t1-viewer, when POST /v1/queue/manual/start, then 403; given a ticket with zero ACs, then 422 {code:no_acs}; given an open review already exists, then 409 {code:open_review}.
- **AC-3** [negative] Given PUT /v1/queue/manual/{id}/acs with acId AC-99, when called, then 422 {code:unknown_ac, acId:'AC-99'} and no partial write (transaction).
- **AC-4** [edge] Given an agent-origin item state pending, when PUT acs marks AC-1 pass, then the item state becomes in_review and assignee is the caller if unset.
- **AC-5** [happy] Given `go test ./pkg/lib/manualqa/... ./cmd/qa-api/... -run ManualStart|ManualAcs`, when run, then start/mark/403/409/422/transaction cases pass with dbtest.

**Technical.** API: POST /v1/queue/manual/start 201/401/403/404/409/422; GET /v1/queue/manual/{id}; PUT /v1/queue/manual/{id}/acs 200/409/422; POST /v1/queue/manual/{id}/claim · Migration: uses 003_manual_qa.sql tables · Idempotency: second start 409; PUT acs is a full replace of listed acIds · Config keys: — · Vendors: —

**Implementer notes.** GORM models for qa_manual_reviews / qa_manual_ac_results / qa_manual_evidence exist from P-007. Never copy tenant_id. Manual-only runs have no stage results; RunDetail shows mode manual_only.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-008/` · technical `docs/technical/api/manual-only-sessions-ac-marks.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-008/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/manual-only-sessions-ac-marks.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [MANUAL-QA](FORGEQA/spec/MANUAL-QA.md), [OpenAPI manual QA](api/openapi/forge-qa-manual.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-009 — Manual evidence files: upload, list, stream, delete with limits

**Layer** backend · **Priority** High · **Wave** 6 · **Blocked by** A-008, P-012  
**Lock units** `cmd/qa-api/handlers/manualevidence`, `tasks/A-009`, `docs/technical/api/manual-evidence-files.md`

**Why.** A pass/fail mark without a screenshot, video or log is not evidence. Reviewers must attach files to a review and optionally to one AC, stored in the object store under the manual key scheme, indexed with sha256, size-limited, and never buffered whole in memory or logged.

**What.** Routes: POST /v1/queue/manual/{id}/evidence multipart (file required, kind screenshot|video|log|note|other, acId?, caption ≤ 500) 201 {id, kind, acId, filename, contentType, bytes, sha256, objectKey, caption, uploadedBy, createdAt}: streams via evidence.SaveManual (P-012) to `qa/{tenant}/{project}/{ticket}/manual/{reviewId}/{evidenceId}/{filename}`; limits QA_UPLOAD_MAX_MIB (50) → 413, QA_UPLOAD_MAX_FILES (20) per review → 422 `too_many_files`, content-type allow-list png jpeg webp mp4 webm txt log json zip (sniffed, not trusted from header) → 422 `type_not_allowed`, 409 when review submitted; filename sanitized. GET /v1/queue/manual/{id}/evidence list; GET /v1/queue/manual/{id}/evidence/{evidenceId} → 302 signed URL (or stream in fs mode) with Content-Disposition; DELETE 204 by uploader or approver, 409 if the review is accepted. Optional thumbnail generation for images (≤ 256 px, stored beside as `thumb.webp`) behind config recording.thumbnails (default true). Audit uploads/deletes with metadata only.

**Acceptance criteria**

- **AC-1** [happy] Given an open review and a 10 KiB PNG, when POST evidence kind=screenshot acId=AC-1 caption='settings row', then 201 with sha256 equal to an independent digest, objectKey under …/manual/{reviewId}/{evidenceId}/ac1.png, and GET list returns one item with a thumbnail key.
- **AC-2** [negative] Given a 51 MiB payload, when POST evidence, then 413 {code:too_large} and no object or row is written (store recorded zero Put completions).
- **AC-3** [negative] Given a file named `x.png` whose bytes are an executable, when POST, then 422 {code:type_not_allowed} (sniffed type wins over header); given a submitted review, then 409.
- **AC-4** [edge] Given 20 files already attached, when a 21st is posted, then 422 {code:too_many_files}; and DELETE of one file by a different qa user (not uploader, not approver) returns 403.
- **AC-5** [happy] Given `go test ./cmd/qa-api/... -run Evidence` with the fs object store, when run, then upload/list/stream/delete/limits/type-sniff/409 cases pass and a leak test asserts no file bytes appear in logs.

**NFRs**

- **NFR-1** 50 MiB per file, 20 files per review; upload memory ≤ 16 MiB peak.

**Technical.** API: POST /v1/queue/manual/{id}/evidence 201/409/413/422; GET list; GET file 302/200; DELETE 204/403/409 · Migration: uses qa_manual_evidence (003) · Idempotency: each POST creates a new evidence id · Config keys: QA_UPLOAD_MAX_MIB, QA_UPLOAD_MAX_FILES · Vendors: MinIO/GCS via objstore

**Implementer notes.** Use http.MaxBytesReader + multipart streaming (r.MultipartReader) — never ParseMultipartForm with a large memory cap. Sniff with net/http DetectContentType + magic for webm/mp4. Thumbnails via golang.org/x/image or disintegration/imaging.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-009/` · technical `docs/technical/api/manual-evidence-files.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-009/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/manual-evidence-files.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [MANUAL-QA](FORGEQA/spec/MANUAL-QA.md), [OpenAPI manual QA](api/openapi/forge-qa-manual.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-010 — Manual submit: overall pass/fail/accept_risk/request_test_fix with AC rule

**Layer** backend · **Priority** High · **Wave** 6 · **Blocked by** A-008  
**Lock units** `cmd/qa-api/handlers/manualqa`, `pkg/lib/manualqa`, `tasks/A-010`, `docs/technical/api/manual-submit.md`

**Why.** The reviewer must give an overall human verdict with a rule that pass cannot hide untested or failed ACs, and the outcome must drive the queue state, Jira label and — for request_test_fix — a new worker run in test_fix mode. Accept/Reject become aliases so the console has one flow.

**What.** `manualqa.Submit(ctx, queueID, overall, comment, actor)`: validates review open (409 `already_submitted`), rule: overall=pass requires every required AC (untagged) in {pass, na}; any untested/fail/blocked → 422 `acs_not_passing` listing acIds; overall=accept_risk requires no fail (risk/untested allowed with comment mandatory); overall=fail always allowed (human fail); overall=request_test_fix requires comment and creates a run via runs.Start {mode test_fix, fromStage S07, options.instruction = comment} (A-002) and sets queue state test_fix. Writes qa_manual_reviews.overall/comment/submitted_at, qa_manual_queue.state (accepted | rejected | accepted(with overall accept_risk) | test_fix), publishes com.forgeqa.queue.decided {queueId, runId, state, overall, actor}; audit. Route POST /v1/queue/manual/{id}/submit {overall, comment?} 200 {state, overall}. Refactor A-007 accept/reject to call Submit(pass|fail). Empty evidence is allowed only when overall=request_test_fix or when config manualQueue.requireEvidence=false (default true → 422 `evidence_required` for pass/accept_risk without any evidence on the review, unless the item origin is agent and the agent run has evidence).

**Acceptance criteria**

- **AC-1** [happy] Given all 3 ACs marked pass and one evidence file, when POST submit {overall:pass}, then 200 state=accepted, review.overall=pass, FakeBus recorded queue.decided overall pass.
- **AC-2** [negative] Given AC-1 status=fail, when POST submit {overall:pass}, then 422 {code:acs_not_passing, acIds:['AC-1']} and the queue state is unchanged.
- **AC-3** [happy] Given marks pass/risk/pass, when POST submit {overall:accept_risk, comment:'AC-2 env flake accepted'}, then 200 state=accepted overall=accept_risk; without comment, then 422 {code:comment_required}.
- **AC-4** [edge] Given POST submit {overall:request_test_fix, comment:'AC-2 test asserts wrong currency'}, when called, then state=test_fix and a new qa_runs row exists with mode test_fix, from_stage S07, previous_run_id = the reviewed run, and FakeBus recorded run.started.
- **AC-5** [negative] Given a manual-only review with zero evidence and requireEvidence=true, when POST submit {overall:pass}, then 422 {code:evidence_required}; a second submit after success returns 409.
- **AC-6** [happy] Given `go test ./pkg/lib/manualqa/... -run Submit` and `./cmd/qa-api/... -run Submit|Accept|Reject`, when run, then every rule above and the accept/reject alias behaviour pass.

**Technical.** API: POST /v1/queue/manual/{id}/submit 200/401/403/409/422; accept/reject aliases unchanged · Migration: none · Idempotency: second submit 409 · Config keys: — · Vendors: —

**Implementer notes.** Event type com.forgeqa.queue.decided from BUS_EVENTS. The test_fix run start reuses runs.Start so lock/pass rules apply; if the ticket is locked (agent still running) return 409 `locked`.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-010/` · technical `docs/technical/api/manual-submit.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-010/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/manual-submit.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [MANUAL-QA](FORGEQA/spec/MANUAL-QA.md), [OpenAPI manual QA](api/openapi/forge-qa-manual.yaml), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-011 — Plan API and approvals inbox: approve/rework plan, generic approval kinds

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008, P-018  
**Lock units** `cmd/qa-api/handlers/approvals`, `pkg/lib/approvals`, `tasks/A-011`, `docs/technical/api/plan-api-approvals-inbox.md`

**Why.** Screen 05 cannot approve air: the plan must list cases with AC ↔ step ↔ skill ↔ asset decisions, and approvals of many kinds — plan, steps, accepted risk, costly skill, strategy proposal, memory, route request — need one inbox with one decision endpoint that resumes the waiting run.

**What.** Routes: GET /v1/runs/{id}/plan 200 {cases[{id, acIds, kind, target, steps, expected, skillKey, strategyKey, assetId, decision, priority}], rtm[], applicability[], selections[], gates[], estimates, approval{state, actor, decidedAt}} assembled from stage outputs 05/06 (empty arrays before S06); POST /v1/runs/{id}/plan {decision approve|rework, reason} → qa_plan_approvals (422 rework without reason; 409 already decided; approver role) and, on approve, runs.Resume when the run is awaiting plan approval; on rework, starts a steps_rework/replan per config `pipeline.reworkMode` (default steps_rework with reason as instruction). Generic approvals (`pkg/lib/approvals`): `Request(ctx, kind, runId?, subject, requestedBy, payload)` → qa_approvals pending + com.forgeqa.approval.requested; GET /v1/approvals (?kind&state; paginated; each with a human summary and deep link), GET /v1/approvals/{id}, POST /v1/approvals/{id} {decision approve|reject, reason} → state, publishes approval.decided; kind-specific effects dispatched to registered handlers: plan → resume; steps → steps.Accept; risk → verdict.acceptedRisks append + Jira comment; costly_skill → allow selection and resume; strategy_proposal → strategies.Decide; memory → memory.Confirm; route_request → mark sent. Expiry sweep sets expired after config approvals.ttlHours (72). Roles: approver for FORGEQA/plan/steps/risk/costly; project_admin for strategy/memory/route.

**Acceptance criteria**

- **AC-1** [happy] Given a run with stage 06 output, when GET /v1/runs/{id}/plan, then cases[] with skillKey and decision per case and rtm[] mapping every AC to ≥ 1 case; before S06 exists, then 200 with empty arrays and approval.state null.
- **AC-2** [negative] Given POST plan {decision:rework} without reason, when called, then 422 {code:reason_required}; given a second decision after approve, then 409 already_decided.
- **AC-3** [happy] Given a run in status awaiting (plan approval), when tok-t1-approver POST plan {decision:approve}, then qa_plan_approvals.state=approved, FakeBus recorded com.forgeqa.run.resumed and approval.decided, and the run status becomes running.
- **AC-4** [edge] Given an approval of kind costly_skill pending for skill twoway-voice-e2e, when POST /v1/approvals/{id} {decision:approve}, then the run resumes with the skill allowed for that run only (qa_applicability/selection note) and the handler for that kind was invoked exactly once.
- **AC-5** [negative] Given tok-t1-qa (not approver), when POST /v1/approvals/{id} of kind risk, then 403; given tok-t1-approver on kind strategy_proposal, then 403 (project_admin required).
- **AC-6** [happy] Given `go test ./pkg/lib/approvals/... ./cmd/qa-api/... -run Plan|Approvals`, when run, then plan assembly, decision rules, kind handlers (with fakes), expiry sweep and role checks pass.

**Technical.** API: GET/POST /v1/runs/{id}/plan 200/401/403/404/409/422; GET /v1/approvals; GET/POST /v1/approvals/{id} · Migration: none · Idempotency: one decision per approval · Config keys: — · Vendors: —

**Implementer notes.** Approval handlers are registered by other packages via `approvals.Register(kind, fn)` to avoid import cycles. Summary text rendered from templates/approvals/*.md. Deep links: /qa/runs/{id}/plan, /qa/strategies/proposals/{id}, etc.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-011/` · technical `docs/technical/api/plan-api-approvals-inbox.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-011/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/plan-api-approvals-inbox.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OpenAPI console](api/openapi/forge-qa-console.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-012 — Test steps API: revisions, comments, English rework, accept/reject, Jira write

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** P-008, P-018  
**Lock units** `cmd/qa-api/handlers/steps`, `tasks/A-012`, `docs/technical/api/test-steps-api.md`

**Why.** The English test steps are what humans read, edit and approve before any test is written; they need list/get with diff, human edits as new revisions, per-step comments, an AI rework request in plain English that re-runs S06, and an accept that writes the accepted revision to Jira and unlocks Phase C. Everything must be stored and auditable.

**What.** Handlers over `pkg/lib/steps` (W-014): GET /v1/steps?ticketRef= (all revisions, status, source, author, createdAt), GET /v1/steps/{id} (body + diff vs previous + comments + resolvedByRevision), PUT /v1/steps/{id} {steps[], notes} → validates body against schemas/test-step-set.json, creates revision N+1 source=human status in_review (409 when the set is accepted — accepted revisions are immutable; a new set starts from a replan), GET/POST /v1/steps/{id}/comments {stepId?, body} 201, POST /v1/steps/{id}/rework {instruction ≤ 4000, scope{acIds[], stepIds[]}} 202 → runs.Start {mode steps_rework, fromStage S06, options.instruction, options.scope, previousStepSetId} (409 when a run is locked), POST /v1/steps/{id}/accept (approver; status accepted; earlier revisions superseded; publishes com.forgeqa.steps.accepted → poller writes Jira per jira.stepsTarget and records jira_written_at; when `pipeline.planApproval` is false this also unlocks phase C), POST /v1/steps/{id}/reject {reason} (status rejected; comment stored; ticket workbench shows reason). Ticketless tickets: accept records a 'would write' entry in the bundle instead of Jira. Roles: qa may edit/comment/rework; approver accept/reject.

**Acceptance criteria**

- **AC-1** [happy] Given a ticket with revision 1 in_review, when PUT /v1/steps/{id} with one step's expected text changed, then 201 revision 2 source=human, diff lists exactly that step as modified, revision 1 status superseded.
- **AC-2** [negative] Given revision 2 accepted, when PUT /v1/steps/{rev2}, then 409 {code:immutable}; when POST rework on it, then 409 as well with message directing to replan.
- **AC-3** [happy] Given POST /v1/steps/{id}/rework {instruction:'split AC-2 into positive and negative steps and add the ES locale', scope:{acIds:['AC-2']}}, when called, then 202 with a runId whose mode is steps_rework, from_stage S06 and options carrying the instruction and previousStepSetId.
- **AC-4** [happy] Given tok-t1-approver, when POST /v1/steps/{id}/accept, then status accepted, FakeBus recorded com.forgeqa.steps.accepted {stepSetId, runId, ticketRef, revision, actor}, and POST /v1/phases/run phase C for the ticket now returns 202.
- **AC-5** [edge] Given a whole-set comment and a step comment, when GET /v1/steps/{id}, then both appear with stepId null vs set, and after the next AI revision marks them resolved, resolvedByRevision equals that revision.
- **AC-6** [happy] Given `go test ./cmd/qa-api/... -run Steps`, when run, then list/get/diff/put/immutable/comments/rework/accept/reject/ticketless cases pass with a fake steps engine where needed.

**Technical.** API: GET /v1/steps; GET/PUT /v1/steps/{id}; GET/POST /v1/steps/{id}/comments; POST /v1/steps/{id}/rework 202; POST /v1/steps/{id}/accept; POST /v1/steps/{id}/reject · Migration: none · Idempotency: accept idempotent (200 on already accepted same revision); rework honours Idempotency-Key · Config keys: — · Vendors: —

**Implementer notes.** Diff computed by pkg/lib/steps (W-014) — the API only stores/serves. Step ids are stable across revisions (`st_<ulid>`) so comments and diffs track steps, not positions.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-012/` · technical `docs/technical/api/test-steps-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-012/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/test-steps-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [JIRA](FORGEQA/spec/JIRA.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-013 — Clarifications API: list, answer, resume run, memory qa_answers

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008, P-018  
**Lock units** `cmd/qa-api/handlers/clarifications`, `tasks/A-013`, `docs/technical/api/clarifications-api.md`

**Why.** When the agent cannot infer how to run, seed or reach something, it asks; a human must be able to see open questions across tickets and answer them from the console, Jira or the CLI. Each answer must land in project memory so the question is never asked twice, and the parked run must resume automatically.

**What.** Handlers over `pkg/lib/clarify` (W-015): GET /v1/clarifications (?status open|answered|assumed|expired, ticketRef; paginated; each with questions[], answers[], run link, blocks[]), GET /v1/clarifications/{id}, POST /v1/clarifications/{id}/answers {n, text} 200 → stores answer {n, text, actor, at}, creates a MEMORY entry section qa_answers confidence 1.0 status active with source {kind clarification, runId}, publishes com.forgeqa.clarification.answered; when all questions that block steps are answered (or any question when the run is parked on the whole request), the run is resumed at the awaiting stage (runs.Resume). 404 unknown n; 409 when status ≠ open. POST /v1/clarifications/{id}/assume (project_admin) → status assumed with recorded assumptions and RISK note flag. Roles: qa|approver|project_admin answer.

**Acceptance criteria**

- **AC-1** [happy] Given an open clarification with questions 1–2 blocking steps and a run status awaiting, when POST answers {n:1, text:'make run'} then {n:2, text:'docker compose -f test.yml up'}, then two qa_memory_entries section qa_answers confidence 1.0 exist, status=answered, FakeBus recorded clarification.answered twice and run.resumed once (after the second).
- **AC-2** [negative] Given n=7 (unknown), when POST answers, then 404 {code:unknown_question}; given status answered, when POST again, then 409.
- **AC-3** [edge] Given clarification.mode=assume_and_flag in config, when a clarification is created by the fake engine, then it is stored status=assumed with assumptions[] and the run is not parked (status stays running) — asserted through the API listing.
- **AC-4** [negative] Given tok-t1-viewer, when POST answers, then 403; given tok-t2-qa with p-hos header, then 404.
- **AC-5** [happy] Given `go test ./cmd/qa-api/... -run Clarif`, when run, then list/filter/answer/memory-write/resume/404/409/assume cases pass.

**Technical.** API: GET /v1/clarifications; GET /v1/clarifications/{id}; POST /v1/clarifications/{id}/answers 200/404/409; POST /v1/clarifications/{id}/assume · Migration: none · Idempotency: same n answered twice → 409 · Config keys: — · Vendors: —

**Implementer notes.** Jira comment answers (`/forge-qa answer 1 "…"`) arrive via C-007 which calls the same pkg/lib/clarify.Answer. Memory write goes through pkg/lib/memory (W-024) interface with a fake here.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-013/` · technical `docs/technical/api/clarifications-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-013/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/clarifications-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [MEMORY](FORGEQA/spec/MEMORY.md), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-014 — Applicability override API and strategy selections read API

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** P-008, P-015  
**Lock units** `cmd/qa-api/handlers/applicability`, `tasks/A-014`, `docs/technical/api/applicability-override-api-strategy-selections.md`

**Why.** Nothing is mandatory, but humans must be able to see why a test kind was judged applicable or not and override it — for example enabling voice E2E for a ticket the rules missed or disabling load tests against a shared environment — with the decision and actor recorded. Selections with alternatives explain why a skill was chosen.

**What.** Routes: GET /v1/runs/{id}/applicability 200 {decisions[{kind, applicable, reason, source rule|model|human, actor}]} from qa_applicability (empty before S05a), PUT /v1/runs/{id}/applicability {kind, applicable, reason} (qa|approver) → upsert source=human actor=caller; if the run is awaiting or before S06 the change applies to this run; otherwise 409 `stage_passed` with hint to replan; publishes nothing (stage reads table). Also project-level defaults: GET/PUT /v1/config/applicability (kind overrides per project, e.g. voice always off) via config engine kind `applicability` (add schema). GET /v1/strategies/selections?runId= → qa_strategy_selections rows with reasons and alternatives; GET /v1/runs/{id}/selections alias. `/forge-qa enable|disable <kind>` (C-007) calls the same PUT logic.

**Acceptance criteria**

- **AC-1** [happy] Given a run after S05a with voice applicable=false reason 'no voice surfaces', when PUT applicability {kind:voice, applicable:true, reason:'customer asked for E2E'}, then GET shows voice applicable=true source=human actor=u-qa and the rule reason preserved in `previousReason`.
- **AC-2** [negative] Given a run already past S06, when PUT applicability, then 409 {code:stage_passed}; given kind 'teleportation', then 422 {code:unknown_kind}.
- **AC-3** [edge] Given project config applicability {voice: 'never'}, when GET /v1/config/applicability, then it is returned with source revision, and the engine test (W-011) fixture confirms voice stays false even with voice surfaces.
- **AC-4** [happy] Given selections for a run, when GET /v1/strategies/selections?runId=, then each item has caseId, skillKey, strategyKey, score, reasons[] and alternatives[] with why_not.
- **AC-5** [happy] Given `go test ./cmd/qa-api/... -run Applicability|Selections`, when run, then get/put/409/422/project-default and selections listing pass.

**Technical.** API: GET/PUT /v1/runs/{id}/applicability; GET/PUT /v1/config/applicability; GET /v1/strategies/selections; GET /v1/runs/{id}/selections · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Config kind `applicability` schema: map kind → auto|always|never. Engine (W-011) reads project default first, then rules, then human overrides.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-014/` · technical `docs/technical/api/applicability-override-api-strategy-selections.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-014/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/applicability-override-api-strategy-selections.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [STRATEGIES](FORGEQA/spec/STRATEGIES.md), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-015 — Memory and Scout API: entries, confirm/reject, render, import, scout run/apply

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008, P-018  
**Lock units** `cmd/qa-api/handlers/memory`, `tasks/A-015`, `docs/technical/api/memory-scout-api.md`

**Why.** Project memory is how the agent knows how to build, run, seed and observe a project, and how it learns; humans must confirm or reject proposals, edit entries, read the rendered MEMORY.md, import one, and run the scout that proposes entries from the repository. The console Memory and Scout screens bind here.

**What.** Handlers over `pkg/lib/memory` (W-024) and `pkg/lib/scout` (W-025): GET /v1/memory/entries (?section&status; paginated), POST /v1/memory/entries {section, body} 201 (human, active, confidence 1.0), PUT /v1/memory/entries/{id} (body/section; bumps version), DELETE (retire), POST /v1/memory/entries/{id}/confirm {decision confirm|reject} (proposed → active 1.0 | retired; publishes com.forgeqa.memory.confirmed), GET /v1/memory/render (text/markdown in fixed section order), POST /v1/memory/import (text/markdown → proposals per section), POST /v1/memory/sync {direction} (repo_file mode). Scout: POST /v1/scout {repos[]?, full?} 202 {scoutRunId} → publishes a worker job (bus type com.forgeqa.scout.requested — add to catalog) and creates qa_scout_runs pending; GET /v1/scout (history), GET /v1/scout/{id} {report, proposals[{id, kind memory|area|environment|test_command|connector|skill, section?, body, diffVsCurrent}]}, POST /v1/scout/{id}/apply {proposalIds[]} → creates memory proposals (status proposed) / area rows / environments etc. as `proposed` where the table supports status, else directly with audit. Roles: qa read+confirm own section? no — qa read; approver|project_admin confirm/apply; qa may add entries (active) in sections build_run/test_commands/known_flakes only (config memory.qaEditableSections).

**Acceptance criteria**

- **AC-1** [happy] Given proposals from a scout run, when POST /v1/memory/entries/{id}/confirm {decision:confirm}, then status active confidence 1.0, FakeBus recorded memory.confirmed, and GET /v1/memory/render includes the body under its section heading in the fixed order.
- **AC-2** [negative] Given tok-t1-viewer, when POST /v1/memory/entries, then 403; given tok-t1-qa posting into section do_not (not in qaEditableSections), then 403 {code:section_restricted}.
- **AC-3** [happy] Given POST /v1/scout, when called, then 202 with scoutRunId, a qa_scout_runs row status pending and FakeBus recorded com.forgeqa.scout.requested; when the fake worker stores a report with 5 proposals, then GET /v1/scout/{id} lists them with diffVsCurrent.
- **AC-4** [edge] Given POST /v1/scout/{id}/apply with two memory proposals and one environment proposal, when called, then two qa_memory_entries status proposed exist, one qa_environments row exists, and applying the same ids again is a no-op (idempotent, 200 with applied:[]).
- **AC-5** [happy] Given POST /v1/memory/import with examples/.forge/qa/MEMORY.md, when called, then one proposal per bullet in each recognised section is created and unknown headings are reported in warnings[].
- **AC-6** [happy] Given `go test ./cmd/qa-api/... -run Memory|Scout`, when run, then all cases pass with fake memory/scout engines.

**Technical.** API: GET/POST /v1/memory/entries; PUT/DELETE /v1/memory/entries/{id}; POST …/confirm; GET /v1/memory/render; POST /v1/memory/import; POST /v1/memory/sync; POST/GET /v1/scout; GET /v1/scout/{id}; POST /v1/scout/{id}/apply · Migration: none · Idempotency: apply is idempotent per proposal id · Config keys: — · Vendors: —

**Implementer notes.** Add bus type com.forgeqa.scout.requested (qa-api → qa-worker) to BUS_EVENTS.md and types.go in this PR.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-015/` · technical `docs/technical/api/memory-scout-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-015/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/memory-scout-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [MEMORY](FORGEQA/spec/MEMORY.md), [OpenAPI console](api/openapi/forge-qa-console.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-016 — Strategies API: CRUD, versions, proposals list/decide, human propose

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** P-008, P-015, P-018  
**Lock units** `cmd/qa-api/handlers/strategies`, `tasks/A-016`, `docs/technical/api/strategies-api.md`

**Why.** Strategies are the selection policies humans tune and the learning system proposes; the console needs full CRUD with versioning, a proposals inbox with evidence and draft, and a way to hand a plain-English proposal to the learner. Selections explain past choices.

**What.** Handlers over `pkg/lib/strategies` (W-012/W-026): GET /v1/strategies (project; status filter), POST /v1/strategies (body validated against schemas/strategy.json; key unique; creates a config revision kind strategy) 201, GET/PUT/DELETE /v1/strategies/{key} (PUT → new revision; DELETE 204 unless referenced by selections in the last 30 days → 409 `referenced`, suggest retire), GET /v1/strategies/{key}/versions (revisions with diff), POST /v1/strategies/{key}/retire. Proposals: GET /v1/strategies/proposals (?kind&status), GET /v1/strategies/proposals/{id} (evidence with run/case links, draft: skill folder tree preview from zip key or strategy body diff), POST /v1/strategies/proposals/{id} {decision approve|reject|request_changes, comment} → strategies.Decide (approve installs skill as experimental project-scoped via skills registry or applies strategy body as revision; publishes com.forgeqa.strategy.decided; requires project_admin), POST /v1/strategies/proposals {text} → proposal kind human (learner drafts asynchronously; 201 with id, status proposed).

**Acceptance criteria**

- **AC-1** [happy] Given POST /v1/strategies with FORGEQA/spec/STRATEGIES.md example body, when called, then 201, GET /v1/strategies lists it active, and qa_config_revisions has kind strategy with the body.
- **AC-2** [negative] Given a body with weights {'playwright-ui': 'high'} (non-number), when POST, then 422 with pointer /weights/playwright-ui; given a duplicate key, then 409.
- **AC-3** [happy] Given a proposal kind gap with a strategy body draft, when project_admin POST {decision:approve}, then status approved, a new strategy revision exists, and FakeBus recorded com.forgeqa.strategy.decided; given kind repeated_verifier with a skill zip draft, then the fake skills registry Install was called with maturity experimental.
- **AC-4** [edge] Given DELETE of a strategy referenced by a selection 3 days ago, when called, then 409 {code:referenced}; POST retire then succeeds and the strategy stops matching in the selector (W-012 fixture).
- **AC-5** [negative] Given tok-t1-approver, when POST proposals/{id} decision approve, then 403 (project_admin required); given tok-t1-qa POST proposals {text}, then 201.
- **AC-6** [happy] Given `go test ./cmd/qa-api/... -run Strateg`, when run, then CRUD/versions/409/422/proposals/decide/human-propose cases pass.

**Technical.** API: GET/POST /v1/strategies; GET/PUT/DELETE /v1/strategies/{key}; GET …/versions; POST …/retire; GET/POST /v1/strategies/proposals; GET/POST /v1/strategies/proposals/{id} · Migration: none · Idempotency: PUT with identical body no new revision; decide once · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-016/` · technical `docs/technical/api/strategies-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-016/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/strategies-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [STRATEGIES](FORGEQA/spec/STRATEGIES.md), [OpenAPI console](api/openapi/forge-qa-console.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-017 — Inventory, Areas, Regression plans and Schedules API

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** P-008, P-015  
**Lock units** `cmd/qa-api/handlers/catalog`, `tasks/A-017`, `docs/technical/api/inventory-areas-regression-plans-schedules.md`

**Why.** The inventory browser, area taxonomy editor, regression plans and cron schedules are the operational side of the product: humans map files to ACs, define areas whose rules drive tagging and regression selection, and schedule nightly runs, scouts and sweeps. Without these APIs the screens are static mocks.

**What.** Routes: GET /v1/inventory (?path&kind&minFlake; paginated from qa_inventory_files with acMap counts), POST /v1/inventory/rebuild 202 (publishes com.forgeqa.inventory.requested — add to catalog — for the worker indexer W-009), PUT /v1/inventory/{fileId}/acmap {acId, ticketRef} 200 / DELETE; GET/POST /v1/areas, PUT/DELETE /v1/areas/{slug} (slug pattern `^[a-z0-9-]{2,40}$`; parent must exist; rules validated: pathGlobs[], symbolPrefixes[], openapiTags[], keywords[]; voice flag; include_in_full; nightly; DELETE 409 when a regression plan references the slug) with a config revision kind areas mirrored; GET/POST /v1/regression/plans, GET/PUT/DELETE /v1/regression/plans/{id} (kind area|full|pins; areaSlugs[]; assetPins[] must be approved library assets; schedule cron validated; envName must exist), POST /v1/regression/plans/{id}/run 202 → runs.Start {ticketRef: `REG-<planId>`, mode regression, trigger manual} and qa_regression_runs row; GET /v1/regression/plans/{id}/history; GET/POST /v1/schedules, PUT/DELETE /v1/schedules/{id} (kinds regression|scout|inventory|changelog|sla_sweep|evidence_ttl; cron 5-field validated; next_run_at computed; poller C-007 executes). Roles: qa read/acmap; project_admin write areas/plans/schedules; qa may run a plan.

**Acceptance criteria**

- **AC-1** [happy] Given POST /v1/areas {slug:billing, title:Billing, rules:{pathGlobs:['cmd/billing/**'], keywords:['invoice']}}, when called, then 201, GET /v1/areas lists it, and a config revision kind areas contains it.
- **AC-2** [negative] Given slug 'Billing Stuff' or an unknown parent, when POST /v1/areas, then 422; given DELETE of an area referenced by a plan, then 409 {code:referenced}.
- **AC-3** [happy] Given a plan kind area with areaSlugs [billing] and envName local-compose, when POST /v1/regression/plans/{id}/run, then 202 with a runId whose ticket_ref is REG-<planId>, mode regression, and a qa_regression_runs row links plan and run.
- **AC-4** [edge] Given POST /v1/schedules {kind:regression, cron:'0 2 * * *', targetId:<planId>}, when called, then 201 with next_run_at = next 02:00 UTC (fake clock); cron '61 2 * * *' → 422.
- **AC-5** [edge] Given PUT /v1/inventory/{fileId}/acmap {acId:AC-2, ticketRef:HOS-1}, when GET /v1/inventory, then the file shows acMap containing HOS-1/AC-2 and the same PUT again is idempotent.
- **AC-6** [happy] Given `go test ./cmd/qa-api/... -run Inventory|Areas|Regression|Schedules`, when run, then all cases pass (empty lists return {items:[]} 200).

**Technical.** API: GET /v1/inventory; POST /v1/inventory/rebuild 202; PUT/DELETE /v1/inventory/{fileId}/acmap; GET/POST /v1/areas; PUT/DELETE /v1/areas/{slug}; GET/POST /v1/regression/plans; GET/PUT/DELETE /v1/regression/plans/{id}; POST …/run 202; GET …/history; GET/POST /v1/schedules; PUT/DELETE /v1/schedules/{id} · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Cron parsing with robfig/cron/v3 parser (standard 5-field, UTC). Add bus type com.forgeqa.inventory.requested to catalog in this PR.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-017/` · technical `docs/technical/api/inventory-areas-regression-plans-schedules.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-017/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/inventory-areas-regression-plans-schedules.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OpenAPI console](api/openapi/forge-qa-console.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [STRATEGIES](FORGEQA/spec/STRATEGIES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-018 — Voice API: scenarios, compile/run/replay/promote, routes, artifacts, gating

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008, P-018  
**Lock units** `cmd/qa-api/handlers/voice`, `tasks/A-018`, `docs/technical/api/voice-api.md`

**Why.** The Voice Scenario Studio and the CLI need to create scenarios, compile them into WAV + twoway templates, run them, view replays, promote suites, manage the route catalog and extend the artifact registry — but only when the twoway skill is enabled for the project; otherwise every voice route must be 403 and hidden.

**What.** Handlers over `pkg/lib/voice/*` (V-tickets; until they land, handlers return 501 `not_implemented` for compile/run/replay/promote but CRUD works): middleware `RequireSkill('twoway-voice-e2e')` → 403 {code:skill_disabled} on every /v1/voice/* route when disabled. GET/POST /v1/voice/scenarios (body validated against schemas/voice-scenario.json; route must exist in qa_voice_routes), GET/PUT/DELETE /v1/voice/scenarios/{id}, POST …/compile 200 {wavKey, templateKey, lint[{level, rule, message}], audioLength, audioPackets} (422 when lint has errors, e.g. numeric != or missing valueType), POST …/run 202 (runs.Start mode fresh with options.voiceScenarioId; or attach to an existing run), GET …/replay (HTML), POST …/promote 201 {prUrl}, GET/POST /v1/voice/routes, PUT /v1/voice/routes/{dest} (features, languages, vendors, requiredSecrets, enabledIn, costClass, greetingLeadInMs), GET/POST /v1/voice/artifact-sources (source, objectSuffix, required, fieldMap, wellKnownPaths, sampleKey), POST /v1/voice/route-requests {dest, features, flags, languages, reason} → approvals kind route_request + markdown rendering for the dev team. Seed routes and artifact sources from examples/.forge/qa/voice.yaml on first enable.

**Acceptance criteria**

- **AC-1** [negative] Given twoway-voice-e2e disabled for p-hos, when GET /v1/voice/scenarios (or any /v1/voice/* route), then 403 {code:skill_disabled}; after PATCH enabling it, then 200 {items:[]} and routes/artifact-sources are seeded from voice.yaml.
- **AC-2** [happy] Given the skill enabled and examples/.forge/qa/voice/scenarios/translation-refund-es-en.json, when POST /v1/voice/scenarios, then 201 and GET lists it status draft with route 12345-deepl.
- **AC-3** [negative] Given a scenario with an expectation using operation '!=' on a numeric STATS location, when POST compile (with the V-004 compiler or its fake), then 422 with lint rule no_numeric_not_equal; given a route not in the catalog, then 422 unknown_route.
- **AC-4** [edge] Given POST /v1/voice/route-requests {dest:'12345-empathy', features:['empathy_scoring'], languages:['es']}, when called, then a qa_approvals row kind route_request pending exists and GET /v1/approvals lists it with a rendered markdown summary.
- **AC-5** [happy] Given `go test ./cmd/qa-api/... -run Voice`, when run, then gating/CRUD/validation/compile-422/route-request cases pass using fake voice engines.

**Technical.** API: all /v1/voice/* paths in forge-qa-console.yaml + forge-qa-ext.yaml; 403 skill_disabled when twoway disabled · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** RequireSkill middleware reads qa_project_skills with a 30 s cache invalidated by com.forgeqa.skill.changed. Replay HTML is served with a strict CSP (no inline scripts except nonce).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-018/` · technical `docs/technical/api/voice-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-018/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/voice-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [VOICE-TWOWAY](FORGEQA/spec/VOICE-TWOWAY.md), [OpenAPI console](api/openapi/forge-qa-console.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-019 — Repository API: tree, file, blame, PRs, search, propose test-path patch

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008, P-018  
**Lock units** `cmd/qa-api/handlers/repo`, `tasks/A-019`, `docs/technical/api/repository-api.md`

**Why.** Testers and reviewers need to see the code the agent tested without leaving the console — tree, file, blame, PRs, search — across Bitbucket, GitHub, GitLab and local repos, and to propose a small test-path patch as a PR. Any path outside the write scope must be refused.

**What.** Handlers over `pkg/lib/repo` (C-010): GET /v1/repo/tree?ref=&path= (entries with type/size; default branch when ref omitted), GET /v1/repo/file?ref=&path= (content ≤ 1 MiB, binary flagged, language guess), GET /v1/repo/blame?ref=&path=, GET /v1/repo/prs (open PRs with forge-qa check status), GET /v1/repo/pr/{id} (files, comments by forge-qa), GET /v1/repo/search?q= (code search via connector or ripgrep on a cached shallow clone; ≤ 200 hits), POST /v1/repo/propose {paths[{path, content}], message, base?} 201 {prUrl} — every path must satisfy policy write scope (422 `outside_write_scope` naming the path) and total size ≤ 2 MiB; branch `qa/propose/<ulid>`; commit trailer Forge-Ticket when ticketRef given. All reads cached 60 s per (project, ref, path). Multi-repo projects: `?repo=` selects; default the first repo in project settings.

**Acceptance criteria**

- **AC-1** [happy] Given project p-hos bound to fixtures/qa/go-service via the local_fs connector, when GET /v1/repo/tree?path=cmd, then entries include the fixture's cmd subfolders with type dir; GET /v1/repo/file?path=go.mod returns its content with language 'go'.
- **AC-2** [negative] Given POST /v1/repo/propose with path cmd/qa-api/main.go, when called, then 422 {code:outside_write_scope, path:'cmd/qa-api/main.go'} and no branch is created (fake SCM records no push).
- **AC-3** [happy] Given POST /v1/repo/propose {paths:[{path:'tests/api/orders_test.go', content}], message:'add negative case'}, when called, then 201 with prUrl and the fake SCM shows a branch qa/propose/* with one commit carrying trailer Forge-Ticket when ticketRef was passed.
- **AC-4** [edge] Given GET /v1/repo/file on a 3 MiB file, when called, then 200 with truncated=true and the first 1 MiB; on a PNG, then binary=true and no content.
- **AC-5** [happy] Given `go test ./cmd/qa-api/... -run Repo`, when run, then tree/file/blame/prs/search/propose/scope cases pass against the local_fs connector and an SCM fake.

**Technical.** API: GET /v1/repo/tree|file|blame|prs|pr/{id}|search; POST /v1/repo/propose 201/403/422 · Migration: none · Idempotency: n/a · Config keys: QA_REPO_CACHE_DIR · Vendors: —

**Implementer notes.** Reads go through pkg/lib/repo which wraps ScmAdapter (C-001) and a local shallow clone cache under QA_REPO_CACHE_DIR (default /var/lib/forge-qa/repos) refreshed by webhooks/polls. Never return secrets files (.env, *.pem) — mask with `[redacted by policy]` when path matches config repo.maskGlobs.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-019/` · technical `docs/technical/api/repository-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-019/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/repository-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OpenAPI console](api/openapi/forge-qa-console.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-020 — Reports, outputs and bundle API: ledger, monthly, changelog, CSV, renders

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** P-008, P-012, P-018  
**Lock units** `cmd/qa-api/handlers/reports`, `tasks/A-020`, `docs/technical/api/reports-outputs-bundle-api.md`

**Why.** Screens 09/12/13/14/15 are renderings of the bundle and ledger: cost per PR and stage, printable monthly quality report, weekly changelog from release notes, CSV exports, the persisted Jira/PR renders and the verdict JSON. Everything must come from stored data, never recomputed differently from what Jira received.

**What.** Routes: GET /v1/reports/ledger?from&to&groupBy=pr|ticket|run|stage|model|skill|day (aggregations over qa_work_ledger + qa_ledger_daily; totals in micros and USD string; paginated groups), GET /v1/reports/monthly?month=YYYY-MM (HTML by default, `Accept: application/pdf` → PDF via headless Chromium in the worker image or wkhtmltopdf; content from C-011 generator; cached in qa_output_renders kind monthly_report), GET /v1/reports/changelog?week=YYYY-Www&audience= (markdown + HTML from qa_changelog_entries, C-011), GET /v1/reports/export?table=runs|ledger|queue|library|inventory|audit&from&to → text/csv streamed with the same filters as the list endpoints, GET /v1/outputs/{runId}/{kind jira_comment|pr_comment|verdict_json|monthly_report} from qa_output_renders (404 until rendered), GET /v1/runs/{id}/bundle (bundle.json), GET /v1/runs/{id}/bundle/{file} (302 signed URL / stream), GET /v1/runs/{id}/export (zip streamed from the store, ≤ 2 GiB, includes bundle files only), GET /v1/runs/{id}/verdict, GET /v1/runs/{id}/diff (vs previous pass, from 10-verdict.json deltas), GET /v1/runs/{id}/ledger, GET /v1/runs/{id}/recordings, GET /v1/runs/{id}/observations. All project-scoped; cross-project 404.

**Acceptance criteria**

- **AC-1** [happy] Given ledger rows for two PRs, when GET /v1/reports/ledger?groupBy=pr, then groups with prRef, tokensIn/Out, costUsdMicros and costUsd formatted '12.34', ordered by cost desc, totals row present.
- **AC-2** [happy] Given a rendered run, when GET /v1/outputs/{runId}/jira_comment, then the exact stored body (containing the marker and one qa: label) is returned; for an unrendered run, then 404 {code:not_rendered}.
- **AC-3** [edge] Given GET /v1/runs/{id}/export, when streamed, then the zip contains every file listed in bundle.json with matching sha256 and nothing else; GET /v1/runs/{id}/bundle/../etc/passwd → 400 invalid_path.
- **AC-4** [happy] Given GET /v1/reports/export?table=runs&from=2026-09-01, when called, then text/csv with a header row and one row per run in range, streamed (no full buffering), and tok-t2-qa on p-hos gets 404.
- **AC-5** [edge] Given GET /v1/reports/monthly?month=2026-09 with Accept application/pdf and the renderer fake, when called, then application/pdf bytes are returned and cached in qa_output_renders; a second call hits the cache (renderer not invoked again).
- **AC-6** [happy] Given `go test ./cmd/qa-api/... -run Reports|Outputs|Bundle`, when run, then aggregation, render lookup, zip integrity, path traversal rejection, CSV streaming and caching cases pass.

**Technical.** API: GET /v1/reports/ledger|monthly|changelog|export; GET /v1/outputs/{runId}/{kind}; GET /v1/runs/{id}/bundle[/{file}]|export|verdict|diff|ledger|recordings|observations · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Zip via archive/zip streaming directly to the response with objects read sequentially from the store. Path parameter `{file}` must match `^[A-Za-z0-9._/-]+$` and must not contain `..`. Monthly/changelog generation logic lives in pkg/lib/reports (C-011); the API only invokes and caches.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-020/` · technical `docs/technical/api/reports-outputs-bundle-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-020/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/reports-outputs-bundle-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [OpenAPI console](api/openapi/forge-qa-console.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-021 — Connectors, environments, models, setup wizard and notifications API

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** P-011, C-001, P-014  
**Lock units** `cmd/qa-api/handlers/connectors`, `cmd/qa-api/handlers/setup`, `cmd/qa-api/handlers/notifications`, `cmd/qa-api/handlers/environments`, `tasks/A-021`, `docs/technical/api/connectors-environments-models-setup-wizard.md`

**Why.** Everything must be configurable from the web and easy to set up: connectors with probe, named environments with capabilities and health, model routes and budgets, a setup wizard state with verify, and notification channels. These endpoints are what the Configuration and Setup screens bind to.

**What.** Routes: GET/POST /v1/connectors (kinds per FUNCTION-CATALOG B1; config JSON validated per kind schema; secret_ref names only; 422 on unknown kind or missing secret ref), PUT/DELETE /v1/connectors/{id} (DELETE 409 when it is the project's active tracker/scm), POST /v1/connectors/{id}/probe 200 {ok, details, latencyMs} via connector framework (C-001) storing last_probe_ok/at; GET/POST /v1/environments, PUT/DELETE /v1/environments/{name}, POST /v1/environments/{name}/probe (healthcheck GET or command in sandbox; stores result); GET/PUT /v1/models/routes and POST /v1/models/probe (P-013 exposes; here wire roles + OpenAPI); GET /v1/setup/state {steps:[{id tracker|scm|repos|models|evidence|template|voice|verify, status todo|done|skipped, details}]} computed from data, POST /v1/setup/scan {repoUrl|connectorId} 200 → runs scout synchronously with a 60 s cap for the wizard (proposals for connectors/memory/skills/environments/test commands), POST /v1/setup/verify 200 {checks:[{name, ok, message}]} running all probes + a dry-run gate (S01 structural) on fixtures/data/tickets/pass-01.md; GET/POST /v1/notifications, PUT/DELETE /v1/notifications/{id} (channel slack|teams|email|webhook, event list, target_ref secret name), POST /v1/notifications/{id}/test (sends a test message via C-008). Roles: project_admin for writes; qa read (secret refs shown as names).

**Acceptance criteria**

- **AC-1** [happy] Given project_admin, when POST /v1/connectors {kind:jira_cloud, name:Jira, secretRef:'store:jira', config:{baseUrl:'https://x.atlassian.net', projectKey:'HOS'}}, then 201 and POST /probe with the connector fake returns {ok:true} and stores last_probe_ok=true.
- **AC-2** [negative] Given a connector with kind 'trello' or a secretRef that does not exist in the vault, when POST /v1/connectors, then 422 with the failing field; given DELETE of the active tracker connector, then 409 {code:in_use}.
- **AC-3** [happy] Given a new project with only a scm connector, when GET /v1/setup/state, then tracker=todo, scm=done, repos=todo…; after POST /v1/setup/scan against fixtures/qa/go-service (local_fs), then proposals include test_command 'make test', environment local-compose with capabilities [docker, redis, db] and skill gotest-unit.
- **AC-4** [edge] Given POST /v1/setup/verify with one connector probe failing, when called, then 200 with checks[] where that check ok=false and message names the connector, and the dry-run gate check ok=true for the passing fixture ticket.
- **AC-5** [happy] Given POST /v1/notifications {channel:slack, events:['run.finished'], targetRef:'store:slack'} then POST /test, when the notifier fake receives it, then 200 and the fake recorded one message without any secret value.
- **AC-6** [happy] Given `go test ./cmd/qa-api/... -run Connectors|Environments|Setup|Notifications|Models`, when run, then all cases pass.

**Technical.** API: GET/POST /v1/connectors; PUT/DELETE /v1/connectors/{id}; POST …/probe; GET/POST /v1/environments; PUT/DELETE /v1/environments/{name}; POST …/probe; GET/PUT /v1/models/routes; POST /v1/models/probe; GET /v1/setup/state; POST /v1/setup/scan; POST /v1/setup/verify; GET/POST /v1/notifications; PUT/DELETE /v1/notifications/{id}; POST …/test · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Per-kind connector config schemas live in pkg/lib/connectors/<kind>/schema.json (C-001). Setup scan reuses pkg/lib/scout with a bounded synchronous mode.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-021/` · technical `docs/technical/api/connectors-environments-models-setup-wizard.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-021/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/connectors-environments-models-setup-wizard.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [FUNCTION-CATALOG](FORGEQA/spec/FUNCTION-CATALOG.md), [CONFIG-KEYS](docs/technical/contracts/CONFIG-KEYS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-022 — Datasets and custom verifiers API

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008, P-018  
**Lock units** `cmd/qa-api/handlers/datasets`, `tasks/A-022`, `docs/technical/api/datasets-custom-verifiers-api.md`

**Why.** Synthetic datasets and project-authored verifier tools are first-class test assets: humans need to generate, version, download and inspect datasets, and to register and approve verifier manifests so the agent can reuse them and the learner can turn repeated ones into skills.

**What.** Routes over `pkg/lib/datasets` (W-028) and verifiers (W-031): GET /v1/datasets (name, version, rowCounts, fingerprint, createdAt), POST /v1/datasets {name, schema, seed?, rows?} 201 (generates deterministically from seed, stores under evidence key `qa/{tenant}/{project}/datasets/{name}/v{N}/`, fingerprint sha256; same schema+seed → same fingerprint; 422 invalid schema), GET /v1/datasets/{id}, GET /v1/datasets/{id}/download 302, POST /v1/datasets/{id}/regenerate (new version); GET /v1/verifiers, POST /v1/verifiers {path} 201 (reads tests/tools/<name>/verifier.json from the repo via connector, validates against schemas/verifier-manifest.json, stores manifest + fingerprint), POST /v1/verifiers/{id}/approve (approver), DELETE (409 when referenced by run cases). Examples/tests/tools/sip-header-diff/verifier.json is the fixture.

**Acceptance criteria**

- **AC-1** [happy] Given POST /v1/datasets {name:orders-baseline, schema:<examples/.forge/qa/datasets/orders-baseline.json schema>, seed:42, rows:{orders:200}}, when called twice with the same body, then both return version 1 with identical fingerprint (idempotent) and the object exists under the datasets key prefix.
- **AC-2** [negative] Given a schema with an unknown generator type 'unicorn', when POST /v1/datasets, then 422 naming the field; given rows exceeding config datasets.maxRows (default 100000), then 422 {code:too_many_rows}.
- **AC-3** [happy] Given POST /v1/verifiers {path:'tests/tools/sip-header-diff/verifier.json'} against the fixture repo, when called, then 201 with manifest.name sip-header-diff, inputs/outputs parsed, approved=false; POST approve → approved=true and audit row.
- **AC-4** [edge] Given POST /v1/datasets/{id}/regenerate with a new seed, when called, then version 2 exists with a different fingerprint and version 1 is still downloadable.
- **AC-5** [happy] Given `go test ./cmd/qa-api/... -run Datasets|Verifiers`, when run, then generate/idempotent/422/download/regenerate/register/approve/delete-guard cases pass.

**Technical.** API: GET/POST /v1/datasets; GET /v1/datasets/{id}; GET …/download; POST …/regenerate; GET/POST /v1/verifiers; POST /v1/verifiers/{id}/approve; DELETE /v1/verifiers/{id} · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-022/` · technical `docs/technical/api/datasets-custom-verifiers-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-022/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/datasets-custom-verifiers-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [verifier example](examples/tests/tools/sip-header-diff/verifier.json), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-023 — Intake webhooks (signed, audited) and the /forge-qa command endpoint

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008, P-010, P-018, P-014  
**Lock units** `cmd/qa-api/handlers/intake`, `pkg/lib/commands`, `pkg/lib/intake`, `tasks/A-023`, `docs/technical/api/intake-webhooks-signed-audited-forge.md`

**Why.** Jira transitions and comments, Bitbucket/GitHub/GitLab PR events and pushes must start or re-enter runs automatically; every inbound event must be signature-verified, audited without storing its body in Postgres, mapped to a project, and turned into a run request or a comment command. Zero-inbound projects use polling instead (C-007).

**What.** Routes outside Bearer auth: POST /intake/jira (Jira Cloud webhook JWT/`X-Hub-Signature` HMAC with QA_WEBHOOK_SECRET_REF_JIRA; events jira:issue_updated with status change to the project's readyForQa transition → runs.Start phase A/B per phases.autoContinue; comment_created with `/forge-qa …` → command parser), POST /intake/bitbucket (`X-Hub-Signature` HMAC-SHA256; pullrequest:created|updated|fulfilled, repo:push → ticket key from branch/title → phase C run or retest with ref), POST /intake/github (`X-Hub-Signature-256`; pull_request, push, issue_comment), POST /intake/gitlab (`X-Gitlab-Token`; merge_request, push, note). Each handler: verify → 401 on bad signature; map repo/project via qa_connectors config (unknown → 200 ignored); dedupe on delivery id (`qa_webhook_deliveries` unique (source, delivery_id)); store payload in the object store (`qa/{tenant}/{project}/intake/{source}/{deliveryId}.json`) and only the key in the row; publish com.forgeqa.intake.received; act (run start / command) asynchronously via bus; respond 202. `pkg/lib/commands`: parser for the /forge-qa grammar in FORGEQA/spec/JIRA.md with quoted strings, validation, author membership check, and dispatch table (gate, plan, run [--from], retest, fix, replan, approve-plan, accept-risk, steps comment|rework|accept, answer, enable|disable, strategy propose, status) each calling the existing pkg/lib functions; every command acknowledged with a reply comment via the tracker adapter and audited. POST /v1/intake/command {ticketRef, command} (Bearer) runs the same parser for console/CLI. GET /v1/intake/deliveries lists audit rows.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/data/events/bitbucket-pr-created.json signed with the fixture secret, when POST /intake/bitbucket, then 202, a qa_webhook_deliveries row status accepted with payload_key set and no body column, FakeBus recorded intake.received then run.started with phase C and ref.prUrl.
- **AC-2** [negative] Given the same payload with a wrong signature, when POST /intake/bitbucket, then 401 {code:bad_signature} and a deliveries row status rejected; given a repeated delivery id, then 200 {status:duplicate} and no second run.
- **AC-3** [happy] Given a Jira comment_created event whose body is `/forge-qa fix "AC-2 test uses wrong currency"` from a project member, when processed, then runs.Start is called with mode test_fix, from_stage S07 and options.instruction equal to the quoted text, and the tracker fake recorded an acknowledgement comment.
- **AC-4** [negative] Given `/forge-qa accept-risk AC-9 "x"` from a non-member, or `/forge-qa teleport`, when parsed, then the command is rejected (403 not_member / 422 unknown_command) and an explanatory reply comment is posted.
- **AC-5** [edge] Given a GitLab push to branch feature/HOS-7-x with the Gitlab token valid, when processed, then the ticket key HOS-7 is extracted and a retest run (fromStage S09) starts only if a previous run exists for HOS-7; otherwise phase C fresh.
- **AC-6** [happy] Given `go test ./cmd/qa-api/... -run Intake` and `./pkg/lib/commands/...`, when run, then signature verification for all four sources, dedupe, key extraction, command grammar (≥ 15 cases) and dispatch pass.

**Technical.** API: POST /intake/jira|bitbucket|github|gitlab 202/200/401; GET /v1/intake/deliveries; POST /v1/intake/command 202/422 · Migration: none · Idempotency: dedupe on (source, delivery_id) · Config keys: QA_WEBHOOK_SECRET_REF_JIRA, QA_WEBHOOK_SECRET_REF_BITBUCKET, QA_WEBHOOK_SECRET_REF_GITHUB, QA_WEBHOOK_SECRET_REF_GITLAB · Vendors: —

**Implementer notes.** Signature verification must read the raw body (io.ReadAll with 2 MiB cap) before JSON decoding; use hmac.Equal. Key extraction regex `([A-Z][A-Z0-9]+-\d+)` over branch, title and body, restricted to the project's Jira key. Command grammar implemented with a small hand-written tokenizer (no shell parsing).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-023/` · technical `docs/technical/api/intake-webhooks-signed-audited-forge.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-023/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/intake-webhooks-signed-audited-forge.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [JIRA](FORGEQA/spec/JIRA.md), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## A-024 — Merged /openapi.json, readiness aggregation, docs page, route coverage test

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-008  
**Lock units** `cmd/qa-api/openapi`, `api/openapi/merge`, `tasks/A-024`, `docs/technical/api/merged-openapi-json-readiness-aggregation.md`

**Why.** The console client, the CLI and partners consume one merged OpenAPI document that must match the running router exactly; readiness must aggregate every subsystem so installers and Kubernetes can gate traffic; and a coverage test must guarantee no route ships without an OpenAPI entry, a role rule and a test.

**What.** Land this EARLY — it is the CI guard every later API ticket must satisfy. GET /openapi.json merges api/openapi/forge-qa.yaml, forge-qa-console.yaml, forge-qa-manual.yaml and forge-qa-ext.yaml at build time (`go:embed` + kin-openapi merge, conflicts fail the build) and serves JSON with server URL from the request; GET /docs serves a static Redoc/Swagger UI page. Router introspection test: every chi route (method+pattern) must exist in the merged OpenAPI and in auth/routes.go, and every OpenAPI path must be registered — failures list the offenders. The merged spec files are the same ones `packages/contracts` generates its Zod schemas from (U-016); `make openapi-check` fails when the served /openapi.json and the merged api/openapi/*.yaml differ, or when a change removes or narrows a field (the API must tolerate older clients, FORGEQA/spec/FRONTEND.md §5). /readyz aggregates registered checks (db, bus, objstore, vault, models(degraded-only), unpack mode) with per-check latency and status ok|degraded|fail; 503 when any `fail`. Add `GET /v1/version` {version, commit, buildTime, schemaVersion}. Add request/response examples to the OpenAPI components for the ten most used endpoints.

**Acceptance criteria**

- **AC-1** [happy] Given the server, when GET /openapi.json, then valid OpenAPI 3.1 (validated with kin-openapi) containing every path from the four yaml files and no duplicate operationIds.
- **AC-2** [negative] Given a scratch handler registered on /v1/unlisted without an OpenAPI entry, when the coverage test runs, then it fails naming GET /v1/unlisted; likewise for a route missing from auth/routes.go.
- **AC-3** [edge] Given the bus check returns fail while db is ok, when GET /readyz, then 503 with checks.bus.status=fail and checks.db.status=ok; given only models degraded, then 200 with status degraded.
- **AC-4** [negative] Given `make openapi-check` after a change that removes a response field used by the console, when run, then it fails naming the path and field; an additive field passes.
- **AC-5** [happy] Given `go test ./cmd/qa-api/... -run OpenAPI|Ready|Version`, when run, then merge, coverage, readiness aggregation and version cases pass.

**Technical.** API: GET /openapi.json; GET /docs; GET /v1/version; /readyz aggregation semantics · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** kin-openapi (getkin/kin-openapi) for loading/merging/validation. Build-time merge via `go generate` producing cmd/qa-api/openapi_gen.json embedded; a test compares it to a fresh merge.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/A-024/` · technical `docs/technical/api/merged-openapi-json-readiness-aggregation.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/A-024/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/api/merged-openapi-json-readiness-aggregation.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OpenAPI core](api/openapi/forge-qa.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

---

# worker — Worker: runner, stages S00–S11, engines


## W-001 — Worker skeleton: bus subscriber, pipeline runner, awaiting/resume, stub stages

**Layer** backend · **Priority** Highest · **Wave** 3 · **Blocked by** P-007, P-010, P-018  
**Lock units** `cmd/qa-worker`, `pkg/lib/pipeline`, `pkg/lib/workqueue`, `tasks/W-001`, `docs/technical/worker/worker-skeleton.md`

**Why.** The worker owns every S00–S11 write. Before any real stage exists the runner must subscribe to run.started over the bus, execute a stage graph honouring fromStage, phase ranges and option stage lists, persist one qa_stage_results row per stage, publish stage.completed, park and resume on awaiting states, respect cancellation and budget, and run stub stages so the API can show progress end to end.

**What.** Create `cmd/qa-worker` (health :8081 with /healthz and /readyz; Dapr subscription server on the same port) and `pkg/lib/pipeline`: `Runner.Handle(ctx, runStarted)` loads the run + project config + memory view + adapters into a RunContext (PIPELINE.md), determines the stage list (default all; phase A/B/C ranges; `options.stages`; `fromStage`), and for each stage: transition qa_work_queue via the `pkg/lib/workqueue` state machine defined here (`queued → running → awaiting_* → running → done | kicked-back | waiting-author | failed`; illegal transitions rejected), start OTel span `pipeline.stage`, call Stage.Run with a per-stage timeout from config, persist qa_stage_results (status, output validated by the stage schema, cost, timings), write the bundle file via bundle.Writer (W-002), publish com.forgeqa.stage.completed, stop on fail/kicked_back/awaiting, handle `ErrAwaiting{reason, approvalId|clarificationId}` by setting run status awaiting + publishing run.awaiting, and on completion publish run.finished (S11 owns disposition; the runner only guarantees the event fires once). Resume: subscribe run.resumed → continue from the awaiting stage (idempotent: a stage with an existing `ok` row for this run and pass is skipped unless mode requires re-run). Cancellation: check `qa_runs.status=cancelled` between stages. Concurrency QA_WORKER_CONCURRENCY with per-project fairness; graceful shutdown finishes the current stage. Provide `pipeline.KickBack(ctx, rc, reason, commentBody)` (render + exclusive label qa:needs-clarification + transition + work-queue waiting-author + run.kicked_back, via ports.Tracker) used by S01/S02 and any stage that must stop for the author. Register 13 stub stages (S00–S11 + S03b) that write `{stub:true}` and status ok except S01 which writes status skipped until W-004; overall placeholder `risk`. Provide `pipeline.Test harness` (`pipelinetest.Run(t, ticketFixture, stages...)`) used by every stage ticket. Budget: before each stage `models.Budget.Check`; exceeded → stage skipped with reason budget and run RISK.

**Acceptance criteria**

- **AC-1** [happy] Given FakeBus delivers com.forgeqa.run.started for a seeded run with all stub stages, when the worker processes it, then 13 qa_stage_results rows exist in order S00,S01,S02,S03,S03b,S04,…,S11 with status ok (S01 skipped), 13 stage.completed events and exactly one run.finished event were published, and qa_work_queue state is done.
- **AC-2** [edge] Given run.started with fromStage S09 and existing ok rows for S00–S08 from pass 1, when processed, then only S09–S11 rows are written for pass 2 and previous rows are untouched.
- **AC-3** [edge] Given a stub stage that returns ErrAwaiting{reason:plan_approval}, when processed, then the run status is awaiting, qa_work_queue state awaiting_plan_approval, run.awaiting published, no later stage runs; when run.resumed arrives, then execution continues from that stage and the stage row is written once.
- **AC-4** [negative] Given qa_runs.status set to cancelled after S03 completes, when the runner checks before S03b, then it stops, writes no further rows, releases the lock and publishes run.finished overall=cancelled.
- **AC-5** [negative] Given the worker is down, when POST /v1/runs (A-002) is called, then the API still returns 202 and the run stays queued; when the worker starts, then the buffered bus event is processed (Redis Streams consumer group) and the run runs.
- **AC-6** [edge] Given a stage output that violates its JSON schema, when persisted, then the stage is recorded status fail with reason schema_invalid and the run stops (no silent acceptance).
- **AC-7** [happy] Given `go test ./pkg/lib/pipeline/... ./cmd/qa-worker/...`, when run, then ordering, phase ranges, fromStage, awaiting/resume, cancel, budget stop, schema failure, concurrency limit and graceful shutdown cases pass with FakeBus and Fake stages.

**Technical.** API: none public; health :8081 · Migration: none · Idempotency: n/a · Config keys: QA_HEALTH_ADDR, QA_WORKER_CONCURRENCY, QA_BUS_COMPONENT · Vendors: —

**Implementer notes.** Stage registry: `pipeline.Register(stage)`; each stage ticket adds its type and replaces the stub. Timeouts per stage default 20 min (S08/S09 60 min) from config pipeline.stageTimeouts. Use errgroup with a semaphore for concurrency. Health /readyz includes db and bus checks.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-001/` · technical `docs/technical/worker/worker-skeleton.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-001/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/worker-skeleton.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUS_EVENTS](docs/technical/contracts/BUS_EVENTS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-002 — RunBundle writer, ledger recorder, events.jsonl, artifacts index, export

**Layer** backend · **Priority** Highest · **Wave** 5 · **Blocked by** P-012  
**Lock units** `pkg/lib/bundle`, `pkg/lib/ledger`, `tasks/W-002`, `docs/technical/worker/runbundle-writer-ledger-recorder-events.md`

**Why.** Every Jira comment, PR comment, console page and report is a rendering of the RunBundle; if stages write ad-hoc files there is no single source and exports cannot reproduce a run. The ledger must capture tokens, cost and wall time per stage, model and skill so the work ledger per PR is exact.

**What.** Create `pkg/lib/bundle`: `Writer` bound to a run that writes files under the evidence prefix `qa/{tenant}/{project}/{ticket}/pass{N}/` via pkg/lib/evidence: `PutStage(stageID, output)` → `NN-<name>.json` (names per OUTPUTS.md; S06 steps as `06-test-steps.rev{N}.json`), `PutFile(name, reader)`, `AppendEvent(evt)` → `events.jsonl` (append via local buffer flushed per stage), `Index()` → `bundle.json` {run, ticket, pass, overall, files[{name, key, sha256, bytes, kind}], writtenAt} regenerated after every write, and `Finalize()`; `Reader` for the API/CLI (`List`, `Open(name)`, `Export(zipWriter)`), with `schemas/bundle.json` validation. `pkg/lib/ledger`: `Recorder.Append(ctx, Entry{kind stage|model_call|skill_run|sandbox, stage, model, skillKey, tokensIn, tokensOut, costUsdMicros, wallMs, ticketRef, prRef})` → qa_work_ledger + qa_ledger_daily upsert + com.forgeqa.ledger.appended; `Summary(runID)` → per stage/model/skill totals written as `ledger.json` by the runner at the end of each stage; `ByPR(projectID, prRef)`. Runner (W-001) integration: every stage result also lands in the bundle; `run.json` and `ticket.json` at S00. Idempotent: rewriting the same file with the same content is a no-op (sha compare).

**Acceptance criteria**

- **AC-1** [happy] Given a run whose stages S00–S02 completed, when the bundle is listed, then bundle.json lists run.json, ticket.json, 01-completeness.json, 02-ac-assessment.json, ledger.json, events.jsonl with sha256 and bytes matching the stored objects, and each stage file validates against its schema.
- **AC-2** [edge] Given PutStage is called twice with identical output, when the index is inspected, then one file entry exists and the store recorded one Put (idempotent).
- **AC-3** [happy] Given three ledger entries (model_call 1200/300 tokens $0.02, skill_run 40 s, stage), when Summary(runID) runs, then ledger.json totals match and qa_ledger_daily for today equals the sum in micros.
- **AC-4** [negative] Given a bundle file name containing '..' or an absolute path, when PutFile is called, then it returns ErrInvalidName and nothing is written.
- **AC-5** [happy] Given `go test ./pkg/lib/bundle/... ./pkg/lib/ledger/...`, when run with the fs object store, then write/index/idempotency/export-zip/reader and ledger append/summary/daily-rollup cases pass.

**Technical.** API: none (consumed by A-020 endpoints) · Migration: uses qa_work_ledger, qa_ledger_daily, qa_artifacts · Idempotency: content-hash idempotent writes · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-002/` · technical `docs/technical/worker/runbundle-writer-ledger-recorder-events.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-002/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/runbundle-writer-ledger-recorder-events.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-003 — S00 intake: ticket sources, config, pass numbering, lock, marker, noop tracker

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** W-001, A-004  
**Lock units** `pkg/lib/stages/s00intake`, `tasks/W-003`, `docs/technical/worker/s00-intake.md`

**Why.** S00 turns any trigger into a normalized run context: it resolves the ticket from Jira, a pasted/API/file ticket or a PR, loads the effective project config and memory, links the previous pass, refreshes the living-comment marker and records the work-queue entry. Ticketless runs must behave identically with a tracker that only logs what it would write.

**What.** Implement `pkg/lib/stages/s00intake` replacing the stub: resolve `TicketRef` by source — `jira` (tracker.GetIssue via C-001; parse with pkg/lib/tickets; cache raw in qa_tickets_local source=jira with jira_key), `pasted|api|file` (qa_tickets_local), `pr` (ticketless: synthesize a local ticket from PR title/body/diff summary when no key found, labelled `synthesized`, gate will likely kick back with a helpful comment); load config (P-015 Effective) and memory view (W-024 fake until then) into RunContext; verify `ref` (branch/commit) exists via SCM adapter when phase C; compute/confirm pass and previous_run_id (already set by API; S00 validates and fills for bus-originated runs from pollers); ensure lock is held by this run; create/refresh the Jira living comment marker `<!-- forge:qa:{ticketRef} -->` (upsert an initial 'Run N started' body) through the tracker adapter; when the project has no tracker or the ticket is local, use `LoggingNoopTracker` whose every call appends a 'would write' record to the bundle (`11-report.json` accumulates); write `run.json` and `ticket.json` to the bundle; output `{ticketRef, source, pass, previousRunId, mode, phase, ref, configRevision, memoryEntriesInjected, wouldWrite:bool}`.

**Acceptance criteria**

- **AC-1** [happy] Given a run for HOS-1 with tracker mock returning the hos-42 fixture issue, when S00 runs, then the stage output has source jira, pass 1, ticket.json in the bundle equals the parsed fixture, and the tracker mock recorded one comment upsert with the marker.
- **AC-2** [happy] Given a local ticket LOCAL-3 and no tracker connector, when S00 runs, then wouldWrite=true, the noop tracker recorded 'would write comment' in 11-report.json, and no network call occurred.
- **AC-3** [edge] Given a PR-triggered run whose branch feature/no-key has no ticket key, when S00 runs, then a synthesized local ticket is created with source pr, labelled synthesized, and the run continues to S01 (which will gate it).
- **AC-4** [negative] Given phase C and ref.commit that does not exist in the fake SCM, when S00 runs, then status fail reason ref_not_found and the lock is released.
- **AC-5** [happy] Given `go test ./pkg/lib/stages/s00intake/...`, when run with pipelinetest, then all source kinds, pass linking, marker upsert, noop tracker and ref validation cases pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Tracker/SCM come from RunContext.Adapters built by the runner from project connectors (C-001 registry) — use the fakes in tests. Marker upsert uses tracker.UpsertComment(marker, body).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-003/` · technical `docs/technical/worker/s00-intake.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-003/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s00-intake.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [JIRA](FORGEQA/spec/JIRA.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-004 — S01 completeness gate: structural rules, semantic rubric, kick-back rendering

**Layer** backend · **Priority** Highest · **Wave** 5 · **Blocked by** W-001, A-004  
**Lock units** `pkg/lib/stages/s01gate`, `pkg/lib/gate`, `templates/comments/completeness`, `skills/roles/qa/s01`, `tasks/W-004`, `docs/technical/worker/s01-completeness-gate.md`

**Why.** Untestable tickets must stop before any planning: Why 40–150 words, What present, ≥ 2 Given/When/Then ACs, known layer/systems/environment, and no placeholder prose. Optional sections must never cause a kick-back. When it fails, the author gets one comment naming every missing item with a fix, the exclusive label and the transition — and the run must never reach the manual queue.

**What.** Implement `pkg/lib/gate` (shared with A-004 strict PUT) and `pkg/lib/stages/s01gate`: structural checks from PIPELINE.md S01 using the project's template config (required sections, AC regex, acIgnoreTags, environments, nfrRequiredWhenAreas); each miss → `missing[{field, kind absent|empty|malformed|placeholder, expected, found, fix}]`; then, only when structural passes, semantic check via models.Complete(qa-planner, rubric prompt `skills/roles/qa/S01-completeness.md`, JSON schema CompletenessReport) flagging placeholders ('TBD', summary copied into Why, < 15 words per section, contradictions between environment and test data); score 0–100. On fail: render `templates/comments/completeness.md` (one bullet per missing item with the exact heading and a pasteable example), then call `pipeline.KickBack` (W-001) which applies the comment, exclusive label qa:needs-clarification, transition, QA Status field, run status kicked_back, work-queue waiting-author and run.kicked_back; assert no qa_manual_queue row. On pass: output report, continue. Zero model cost when structural fails. Ship the 12 gate fixture tickets' expected `missing[]` as golden JSON.

**Acceptance criteria**

- **AC-1** [happy] Given the six passing fixture tickets, when S01 runs (mock planner returns passed), then status ok, report.passed=true and no comment is posted by the tracker fake.
- **AC-2** [negative] Given the six failing fixtures, when S01 runs, then each produces exactly the golden missing[].field set (why_too_short, what_missing, ac_count, ac_not_gwt, unknown_environment, placeholder), the run is kicked_back, the comment contains each field name, exactly one exclusive label qa:needs-clarification is set, and GET /v1/queue/manual (A-007) does not include the run.
- **AC-3** [edge] Given a ticket with empty Technical Details, Release Notes and Feature Flag sections but valid core, when S01 runs, then it passes (optional sections never kick back) and warnings[] lists the empty optional sections.
- **AC-4** [edge] Given ACs `AC-1`, `AC-2 (declined)`, `AC-3 (proposed)`, `AC-4`, when counted, then 2 countable ACs satisfy the ≥ 2 rule and tagged ones are ignored without error.
- **AC-5** [negative] Given a structurally failing ticket, when S01 runs, then the models fake recorded zero calls and the stage cost is 0 micros.
- **AC-6** [happy] Given `go test ./pkg/lib/gate/... ./pkg/lib/stages/s01gate/...`, when run, then fixtures, golden comparison, comment rendering, label exclusivity and no-queue assertions pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Word counting: unicode-aware split on whitespace. AC regex is configurable (template kind) but defaults to `(?i)^AC-\d+\s*(\((proposed|declined)\))?\s*[:.]?\s*given .+ when .+ then .+`. Semantic prompt files live under skills/roles/qa/*.md and are loaded via go:embed; the golden-eval framework (W-033) tests them.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-004/` · technical `docs/technical/worker/s01-completeness-gate.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-004/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s01-completeness-gate.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [JIRA](FORGEQA/spec/JIRA.md), [FIXTURES](FORGEQA/spec/FIXTURES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-005 — S02 AC sufficiency judge: rubric scoring, rewrites, proposed ACs, auto-apply

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** W-001  
**Lock units** `pkg/lib/stages/s02judge`, `templates/comments/ac-rewrites`, `skills/roles/qa/s02`, `tasks/W-005`, `docs/technical/worker/s02-ac-sufficiency-judge.md`

**Why.** A ticket can be complete yet untestable: ACs that are ambiguous, unobservable, unbounded or unmeasurable produce tests that prove nothing. The judge scores each AC on five dimensions, proposes concrete Given/When/Then rewrites and missing negative/edge/NFR ACs in paste-ready syntax, and either kicks back or — when trusted — applies the rewrites itself.

**What.** Implement `pkg/lib/stages/s02judge`: for each countable AC call models.Complete(qa-judge, temperature 0, schema AcAssessmentItem) with the rubric prompt `skills/roles/qa/S02-ac-sufficiency.md` scoring unambiguous · observable · bounded · negativeEdgeCoverage(set-level) · measurable (NFR number+unit+percentile) 0–5; pass rule every dimension ≥ thresholds.acSufficiency.min (3) and mean ≥ .mean (3.8); per failing AC a `rewrite` (single observable assertion, concrete data) and `reasons[]`; set-level: happy + negative + edge present for user-visible behaviour, every NFR measurable, no 'works correctly'; `proposedNewAcs[{text, kind negative|edge|nfr|security|a11y}]`. On fail: comment from `templates/comments/ac-rewrites.md` with a table AC · problem · proposed rewrite and proposed ACs rendered as `AC-<next>: (proposed) Given …` continuing numbering from the highest existing number, then `pipeline.KickBack` (W-001) exactly as S01 does. When config acSufficiency.autoApplyRewrites=true and the project trust level ≥ L3: tracker.UpdateDescription replacing the AC lines in place (never renumbering), label qa:ac-rewritten, continue. Determinism: two runs on the golden set must agree on ≥ 28/30 verdicts (W-033 eval). Cost cap: skip semantic scoring for ACs unchanged since the previous pass with a stored assessment (reuse).

**Acceptance criteria**

- **AC-1** [happy] Given the 30-AC golden set with the mock judge fixtures, when S02 runs, then ≥ 27 verdicts match the labels, every rewrite matches the AC regex, and proposed ACs are numbered from max(existing)+1 and tagged (proposed).
- **AC-2** [negative] Given an AC set with only happy-path ACs for a user-visible feature, when S02 runs, then setIssues contains missing_negative and a proposed negative AC exists; the run is kicked back with the table comment and exactly one qa: label.
- **AC-3** [edge] Given autoApplyRewrites=true and trust L3, when two ACs fail, then the tracker fake shows the description updated with rewritten text for those AC numbers only, label qa:ac-rewritten, and the run continues to S03.
- **AC-4** [edge] Given pass 2 of a ticket whose ACs are unchanged, when S02 runs, then no model calls are made (assessment reused from pass 1) and the output notes reusedFromPass:1.
- **AC-5** [happy] Given `go test ./pkg/lib/stages/s02judge/...`, when run, then scoring rule, threshold config, rewrite regex, numbering, comment rendering, auto-apply and reuse cases pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Batch ACs into one model call when ≤ 12 to save cost (schema is an array); otherwise chunk. Store per-AC assessment keyed by sha256(acText) in the stage output so pass N+1 can reuse.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-005/` · technical `docs/technical/worker/s02-ac-sufficiency-judge.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-005/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s02-ac-sufficiency-judge.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [JIRA](FORGEQA/spec/JIRA.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-006 — S03 impact analysis and area tagging (symbols, diff, OpenAPI, schema)

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** W-001  
**Lock units** `pkg/lib/stages/s03impact`, `pkg/lib/code`, `images/qa-worker/code-tools`, `tasks/W-006`, `docs/technical/worker/s03-impact-analysis-area-tagging.md`

**Why.** Planning must know what the change touches: files, symbols and their callers, API operations (and whether a change is breaking), schema entities, config keys, integrations, UI routes and voice surfaces. Area tags from rules drive regression selection and Jira labels. Without a real impact set the applicability engine and the planner guess.

**What.** Create `pkg/lib/code` (tree-sitter bindings for Go/TS/JS/Python/Java via smacker/go-tree-sitter; symbol index per commit cached in the object store; ripgrep wrapper; import/call graph depth 2; optional Serena/CodeGraph MCP clients behind an interface) and `pkg/lib/stages/s03impact`: seeds from ticket text (identifiers, paths, endpoints, table names via regex + model extraction qa-planner when text is prose) and from the diff (PR diff via SCM adapter or `git diff base...ref` in the sandbox; empty for Phase B without PR); impact = changed files + symbols + reverse dependencies depth 2 + shared modules (pkg/common|lib|util or config `sharedModuleGlobs`); OpenAPI discovery (`openapi.{yaml,json}`, `swagger.json`, `**/api/**/*.yaml`, config openapi[], live `/openapi.json` on the env URL) → `oasdiff` (binary in the worker image) base vs head → apiOperations with change added|modified|removed|breaking; schema diffs (*.sql, migrations/, ORM models, .proto, .graphql) → schemaEntities; config keys from *.env.example/Helm/Terraform/flag files; integrations from outbound client patterns (http clients, grpc, kafka/redis/sip/tts libs); uiRoutes from router files; voiceSurfaces from config voice.paths. Area tagging: qa_areas rules (pathGlobs, symbolPrefixes, openapiTags, keywords) deterministic → then qa-planner for remaining with confidence; < 0.6 → proposed. Side effects: labels `area:{slug}` (added, never removed) and components when configured. Output ImpactSet + AreaTags; bundle 03-impact.json, 03-areas.json.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/go-service with a changed handler and an edited openapi.yaml on branch bug/api-change, when S03 runs, then apiOperations contains the modified operation with change=modified (or breaking when the response field was removed), symbols include the handler and its 2 callers, sharedModules lists the touched pkg/common package.
- **AC-2** [happy] Given fixtures/qa/web-app with a changed shared component, when S03 runs, then uiRoutes lists every route importing it and voiceSurfaces is empty; given fixtures/qa/logger-service, then uiRoutes and voiceSurfaces are both empty.
- **AC-3** [edge] Given area rules {billing: pathGlobs cmd/billing/**} and a change under cmd/billing, when S03 runs, then AreaTags.applied contains billing with source rule confidence 1.0, the tracker fake shows label area:billing added, and a model-suggested tag with confidence 0.4 lands in proposed only.
- **AC-4** [negative] Given Phase B with no PR and no diff, when S03 runs, then the impact set is derived from ticket seeds only, `diffAvailable=false` is recorded, and no error occurs.
- **AC-5** [edge] Given an OpenAPI change removing a required response property, when oasdiff runs, then the operation is marked breaking and the output flags `apiBreaking=true` for S10's gate.
- **AC-6** [happy] Given `go test ./pkg/lib/code/... ./pkg/lib/stages/s03impact/...`, when run (integration tag for tree-sitter/oasdiff), then parsing for the five languages, graph depth, OpenAPI discovery/diff, schema/config/integration detection, area rules and label side effects pass.

**NFRs**

- **NFR-1** Impact analysis on a 50k-LOC fixture ≤ 90 s warm cache, ≤ 5 min cold.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: tree-sitter, ripgrep, oasdiff

**Implementer notes.** Add oasdiff and rg binaries to images/qa-worker (pinned in versions.yaml). Symbol index cache key: sha256(commit + language grammar version). Keep the model extraction step optional (skip when seeds ≥ 5 from regex).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-006/` · technical `docs/technical/worker/s03-impact-analysis-area-tagging.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-006/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s03-impact-analysis-area-tagging.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-007 — S03b code brief: read-only whole-repo research worker with budget

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** W-001  
**Lock units** `pkg/lib/stages/s03bbrief`, `pkg/lib/brief`, `skills/roles/qa/s03b`, `tasks/W-007`, `docs/technical/worker/s03b-code-brief.md`

**Why.** Test steps that name real endpoints, fields, states and commands come from understanding the whole repository, not the diff. A budgeted, read-only research worker produces a CodeBrief the planner, the reuse engine and the console rely on, and raises clarifications for what it cannot infer instead of guessing.

**What.** Implement `pkg/lib/brief` and `pkg/lib/stages/s03bbrief`: start a read-only sandbox (P-017 ReadOnly=true) with the repo at ref and tools (ripgrep, tree-sitter index from W-006, OpenAPI/schema readers, docs reader); drive `qa-researcher` in an agentic loop (models.Complete with tool calls: search, open file, list symbols, read openapi op, read schema, read memory) bounded by brief.maxTokens (60k) and brief.maxMinutes (10); the loop answers 'what must a tester understand to validate these ACs' and must return `CodeBrief` (schema code-brief.json): entryPoints[], dataStructures[{name, fields[], users[]}], workflows[{name, steps[{symbol, file, line}], mermaidSequence}], configAndFlags[], integrations[], existingTests[{file, relatesToAc[]}], testingRisks[], howTo{build, run, seed, test} with source memory|discovered|unknown, unknowns[] (each becomes a ClarificationRequest question via W-015 when it blocks a step). Writes are denied by policy and logged; any denied write attempt marks the brief `integrityNote`. Persist qa_code_briefs; bundle 03b-code-brief.json; ledger tokens/wall. Skipped (status skipped, reason) when config brief.enabled=false or the ticket is a synthesized PR ticket that S01 kicked back.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/go-service and the hos-77 logger ticket, when S03b runs with the mock researcher scripted to call search/open/openapi tools, then the CodeBrief lists the consumer entry point, the stream data structure with fields, one workflow with ≥ 3 symbol steps and a mermaid sequence, howTo.test='make test' sourced from memory, and qa_code_briefs has the row.
- **AC-2** [negative] Given the researcher attempts to write a file, when the sandbox policy denies it, then the brief still completes, integrityNote records the denied path, and an error log with reason outside_write_scope exists.
- **AC-3** [edge] Given brief.maxTokens=2000, when the loop exceeds it, then it stops, returns a partial brief with `truncated=true`, and the ledger shows tokens ≤ 2000 + one final call.
- **AC-4** [edge] Given the brief cannot determine how to run the service (howTo.run unknown) and an AC depends on running it, when S03b completes, then unknowns[] contains a question with why and blocks[] and the clarification engine fake was asked to create a request.
- **AC-5** [happy] Given `go test ./pkg/lib/brief/... ./pkg/lib/stages/s03bbrief/...`, when run, then tool loop, budget stop, read-only enforcement, schema validation, skip conditions and clarification hand-off pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Tool-call loop: the model router (P-013) supports `Tools`; define tools with JSON schemas; cap 40 tool calls. Mermaid sequence is text only (rendered by the console).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-007/` · technical `docs/technical/worker/s03b-code-brief.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-007/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s03b-code-brief.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [MEMORY](FORGEQA/spec/MEMORY.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-008 — S04 complexity scores and blast radius: deterministic factors, Jira fields

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** W-001  
**Lock units** `pkg/lib/stages/s04scores`, `tasks/W-008`, `docs/technical/worker/s04-complexity-scores-blast-radius.md`

**Why.** Reviewers, planners and reports need comparable numbers for task complexity, testing complexity and blast radius. The numbers must be reproducible from the impact set with published weights; the model may only explain them, never change them. The three Jira fields are how engineering leaders read the pipeline at a glance.

**What.** Implement `pkg/lib/stages/s04scores`: three scores per PIPELINE.md S04 with factor tables (name, weight, normalized value 0–1, evidence string) — weights from config thresholds.scoreWeights with the documented defaults; normalization rules per factor (e.g. filesTouched: min(1, n/25); fanIn: min(1, callers/40); schemaChanges: 0|0.5|1; apiBreaking: 0|1; novelty: 1 − similarity to previous tickets in the same areas via qa-embed or 0.5 default); clamp 0–100; then one qa-planner call producing a ≤ 120-word rationale that must reference ≥ 3 factor names (validated; otherwise regenerated once, then a template rationale is used). Output ComplexityScore×3; Jira fields QA Task Complexity / QA Testing Complexity / QA Blast Radius via tracker (noop for ticketless); bundle 04-scores.json. Deterministic: same ImpactSet → identical numbers (no model involvement in numbers).

**Acceptance criteria**

- **AC-1** [happy] Given a leaf-change ImpactSet fixture (1 file, 0 callers, no schema/API/config), when S04 runs, then blastRadius ≤ 15 and the factor table shows every weight from the defaults.
- **AC-2** [happy] Given a shared-module + schema + breaking-API ImpactSet fixture, when S04 runs, then blastRadius ≥ 70, testingComplexity ≥ 50, and the tracker fake recorded the three field writes with integer values.
- **AC-3** [negative] Given the mock planner returns a rationale mentioning only one factor, when S04 runs, then it retries once and, on a second miss, uses the template rationale listing the top three factors by contribution; the numbers are unchanged.
- **AC-4** [edge] Given the same ImpactSet run twice, when scores are compared, then all three are identical to the integer.
- **AC-5** [happy] Given `go test ./pkg/lib/stages/s04scores/...`, when run, then factor normalization (table-driven per factor), weights config, clamping, rationale validation and field writes pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-008/` · technical `docs/technical/worker/s04-complexity-scores-blast-radius.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-008/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s04-complexity-scores-blast-radius.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [JIRA](FORGEQA/spec/JIRA.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-009 — S05 inventory indexer: frameworks, test parsing, incremental cache, flake scores

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** W-001  
**Lock units** `pkg/lib/stages/s05inventory`, `pkg/lib/inventory`, `tasks/W-009`, `docs/technical/worker/s05-inventory-indexer.md`

**Why.** Reuse, regression selection and the inventory screen depend on knowing every test that exists, its framework, kind, areas, AC references, symbols and history. The index must be incremental per commit so a 50k-LOC repo does not re-parse on every run, and it must feed flake scores from past results.

**What.** Create `pkg/lib/inventory` and the indexing part of `pkg/lib/stages/s05inventory`: detect frameworks per package (go test, Vitest/Jest, Playwright, pytest, JUnit, Cypress, k6, promptfoo) from config files and imports; parse test files with tree-sitter → entries {file, name, framework, kind (unit|integration|e2e|api|contract|perf|security|a11y|visual|voice|ai from path/framework/annotations), tags[], areas[] (path rules + `@area` annotations), acRefs[] (`@ac AC-3`, `[AC-3]`, `AC-3:` in names/comments), symbolsReferenced[] (imports + call sites via the code index), durationP50 and lastResults from stored junit history (qa_artifacts kind junit of previous runs), flakeScore (fraction of runs where the test both failed and passed on retry over the last 20 runs)}; persist qa_inventory_files (upsert by path, kind, flake_score, last_seen_at) and qa_inventory_ac_map from acRefs (ticket_ref inferred from `@ticket` or the run's ticket when the file changed in this ref); cache the per-commit index in the object store (`qa/{tenant}/{project}/inventory/{commit}.json`) and rebuild incrementally from the diff against the last indexed commit; expose `Build(ctx, project, ref, changedFiles)`; handle the bus request com.forgeqa.inventory.requested (A-017 rebuild) in the worker.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/go-service, when the indexer runs, then entries exist for every *_test.go function with framework gotest, the test annotated `// @ac AC-1` has acRefs [AC-1], kind integration for files under test/redis/, and qa_inventory_files rows are upserted.
- **AC-2** [happy] Given fixtures/qa/web-app with Vitest and Playwright specs, when indexed, then Playwright specs are kind e2e/ui and Vitest files kind unit, and a spec named 'orders list [AC-2]' has acRefs [AC-2].
- **AC-3** [edge] Given an index cached for commit C1 and a ref C2 changing two test files, when Build runs, then only those two files are re-parsed (parser call count asserted) and the cache for C2 is written.
- **AC-4** [edge] Given junit history where test X failed then passed on retry in 6 of the last 20 runs, when flake scores are computed, then X.flakeScore = 0.3 and it is flagged in the output above thresholds.flakeScoreRisk.
- **AC-5** [happy] Given `go test -tags integration ./pkg/lib/inventory/...`, when run, then detection for all frameworks, parsing for five languages, annotations, incremental rebuild, cache and flake computation pass; a full index of the six fixtures completes in < 30 s.

**NFRs**

- **NFR-1** Full index of the fixture set < 30 s; incremental rebuild < 5 s.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-009/` · technical `docs/technical/worker/s05-inventory-indexer.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-009/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s05-inventory-indexer.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [STRATEGIES](FORGEQA/spec/STRATEGIES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-010 — S05 reuse engine (library-first) and regression selection (TIA)

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** W-009, W-011  
**Lock units** `pkg/lib/stages/s05inventory`, `tasks/W-010`, `docs/technical/worker/s05-reuse-engine-library-first.md`

**Why.** The agent should reuse an approved asset before amending an inventory test and before writing anything new; every decision needs a reason. Regression selection must pick the tests that touch the impact set plus area tests, bounded by strategy limits, so Phase C runs what matters and nothing pointless.

**What.** Implement the decision part of `pkg/lib/stages/s05inventory`: candidates per AC = (approved library assets by areas ∩ AreaTags, skill compatibility and AC-text similarity ≥ 0.75 via models.Embed qa-embed — library FIRST) ∪ (inventory entries whose areas intersect, whose symbolsReferenced intersect ImpactSet.symbols, or whose acRefs match) ∪ (similarity ≥ 0.75 on test names/docstrings); then one qa-planner call per AC (batched) deciding reuse | amend{testId, change} | new | skip{reason} with a reason string, preferring reuse › amend › new; write qa_run_cases rows (ac_id, asset_id or inventory file, decision, status planned); CoverageMap {perAc[{acId, reuse[], amend[], gap}], stats}; Also wire `pkg/lib/applicability` (W-011) at the end of S05 so ApplicabilityDecision[] is persisted before S06; RegressionSelection = tests referencing impacted symbols ∪ tests in impacted areas ∪ strategy pins, capped by strategy.regression.maxTests with priority (recently failing first, then flake-free), excluding quarantined flakes unless the plan asks; bundle 05-coverage-map.json; output stats (reuse/amend/new/gap counts). Embedding fallback: trigram similarity when qa-embed is unavailable (recorded in output).

**Acceptance criteria**

- **AC-1** [happy] Given an approved library asset with provenance acIds [AC-1] and an inventory test tagged @ac AC-1, when S05 decides for AC-1, then decision reuse points at the library asset (library-first) and the inventory test is listed as an alternative.
- **AC-2** [happy] Given AC-3 with an inventory test referencing the changed symbol but with different expectations, when decided (mock planner returns amend), then qa_run_cases has decision amend with the change text and the reason.
- **AC-3** [edge] Given AC-4 with no candidates above threshold, when decided, then gap=true, decision new, and stats.gap=1.
- **AC-4** [edge] Given ImpactSet symbols {OrdersHandler} and areas {billing}, when regression selection runs with maxTests 5, then the selection contains tests referencing OrdersHandler and billing-area tests, capped at 5 with recently failing first, and quarantined flake Q is excluded.
- **AC-5** [negative] Given qa-embed returns an error, when candidates are computed, then trigram fallback is used, output.similarityMode='trigram' and the stage still succeeds.
- **AC-6** [happy] Given `go test ./pkg/lib/stages/s05inventory/... -run Reuse|Regression`, when run, then library-first ordering, decision persistence, gap detection, selection cap/priorities and fallback pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-010/` · technical `docs/technical/worker/s05-reuse-engine-library-first.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-010/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s05-reuse-engine-library-first.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [STRATEGIES](FORGEQA/spec/STRATEGIES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-011 — S05a applicability engine: nothing mandatory, voice strictly opt-in, overrides

**Layer** backend · **Priority** Highest · **Wave** 3 · **Blocked by** P-018  
**Lock units** `pkg/lib/applicability`, `tasks/W-011`, `docs/technical/worker/s05a-applicability-engine.md`

**Why.** A logger-service PR must not load a browser or a SIP stack; a UI change should not fuzz an API it does not touch. Deciding which test kinds apply — with a recorded reason and a human override — is what keeps runs cheap, fast and credible, and it is acceptance query Q8.

**What.** Create `pkg/lib/applicability` (pure library; W-010 wires it into the end of S05, before S06): for each TestKind compute `{applicable, reason, source}`: rules — unit and integration always considered (applicable=true unless project default never); api ⇐ ImpactSet.apiOperations>0 ∨ openapi present ∨ layer backend with HTTP integrations; contract ⇐ openapi present ∧ (apiBreaking ∨ consumer tests exist); ui ⇐ uiRoutes>0 ∨ layer ui|full_stack; visual ⇐ ui ∧ visual baseline configured; a11y ⇐ ui; perf ⇐ any NFR with number+unit (latency/RPS/throughput) ∨ AC mentions load/latency; security ⇐ integrations include auth/payment ∨ AC mentions security ∨ project security.always; ai ⇐ evals/ present ∨ AC mentions model/prompt; observability ⇐ AC mentions log|metric|alert|dashboard ∨ service kind logger|collector|pipeline ∨ ticket logging/metrics blocks non-empty; data ⇐ schemaEntities>0 ∨ dataMigration ≠ none; cli ⇐ impact includes cmd/* main packages with flags; voice ⇐ voiceSurfaces>0 ∨ AreaTags ∩ config voice.areaLabels ∨ area.voice flag ∨ ticket text explicitly requests voice/E2E call validation ∨ human override — and ONLY then; custom ⇐ verifier manifests exist; manual ⇐ steps kind manual. Precedence: project default (config applicability kind: auto|always|never) → rules → model tie-break (qa-planner, only for kinds marked `maybe`) → human overrides (qa_applicability source human, from A-014 or `/forge-qa enable|disable`). Persist qa_applicability; bundle 05-applicability.json; plan text 'Voice E2E: not applicable — no voice surfaces' style reasons for every false.

**Acceptance criteria**

- **AC-1** [negative] Given the logger-service fixture ticket (hos-77) and its ImpactSet, when applicability runs, then ui=false, voice=false (reason 'no voice surfaces, no voice area, not requested'), perf=false, observability=true, unit=true, integration=true; and S06/S08 (downstream fixture) produce zero cases with playwright-ui or twoway-voice-e2e (Q8).
- **AC-2** [happy] Given the hos-42 voice ticket with voiceSurfaces from voice.paths, when applicability runs, then voice=true source rule with the matched path in reason.
- **AC-3** [edge] Given project default voice=never and a ticket with voice surfaces, when applicability runs, then voice=false source project_default; given a human override applicable=true recorded before S06, then voice=true source human actor recorded.
- **AC-4** [edge] Given a ticket whose text says 'validate end-to-end with a real call', when applicability runs (mock planner confirms), then voice=true source model with the quoted phrase in reason.
- **AC-5** [happy] Given `go test ./pkg/lib/applicability/...`, when run, then a table-driven suite of ≥ 25 fixtures covers every kind's rules, precedence order, and the Q8 guarantee.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-011/` · technical `docs/technical/worker/s05a-applicability-engine.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-011/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s05a-applicability-engine.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-012 — Strategy selection engine: signals, maturity, history, vetoes, gaps → proposals

**Layer** backend · **Priority** Highest · **Wave** 3 · **Blocked by** P-018  
**Lock units** `pkg/lib/strategies`, `tasks/W-012`, `docs/technical/worker/strategy-selection-engine.md`

**Why.** For every planned case the system must choose the skill that proves it, explain why, list alternatives, honour project strategies and MEMORY vetoes, and turn a missing fit into a learning proposal instead of a silent gap. Deterministic scoring is what makes the choice reviewable.

**What.** Create `pkg/lib/strategies` (`select.go`, `score.go`, `strategies.go`): load project strategies (qa_strategies status active, ordered by specificity) and enabled skills (K-001 registry); `Select(ctx, case, facts) StrategySelection` per STRATEGIES.md algorithm: candidates by proves ∩ needed kinds and requires (env capabilities from the chosen environment, secrets resolvable, tools present in image); base score = signals (+1, ac.mentions +2, exact area +2) + maturity (approved +2, experimental +1) + history (pass rate×2 − flake×3 − cost class penalty 0/1/3) from ledger/asset stats; apply first matching strategy (weights multiply, pins force-include, forbidKinds drop, requireKinds gap-check); MEMORY do_not vetoes; cost class vs skills.costCeiling → if over, mark `needsApproval` (W-023 costly_skill); result {caseId, skillKey, strategyKey, score, reasons[], alternatives[{skillKey, score, whyNot}]}; score ≤ 0 or none → gap → `learn.ProposeGap` (W-026) + RISK note on the AC; persist qa_strategy_selections and bundle 06-strategy-selection.json. Deterministic for equal inputs (stable sort by score, then key).

**Acceptance criteria**

- **AC-1** [happy] Given a case kind integration mentioning 'redis stream' on a project with redis-inject, gotest-unit and db-seed-and-query enabled and environment capabilities [docker, redis, db], when Select runs, then skillKey=redis-inject with reasons including 'ac.mentions: redis' and alternatives listing gotest-unit with whyNot 'lower signal match'.
- **AC-2** [edge] Given strategy backend-default with weights {playwright-ui: 0} and a ui case, when Select runs, then playwright-ui is excluded with whyNot 'strategy weight 0' and the case becomes a gap if no other ui skill exists.
- **AC-3** [negative] Given MEMORY do_not contains 'k6-perf' and a perf case, when Select runs, then k6-perf is vetoed (reason memory.do_not) and a gap proposal is created via the learner fake.
- **AC-4** [edge] Given twoway-voice-e2e (costClass high) is the top candidate and skills.costCeiling=medium, when Select runs, then the selection is marked needsApproval and the approvals fake received kind costly_skill with subject twoway-voice-e2e.
- **AC-5** [happy] Given the 12-case fixture, when Select runs twice, then outputs are identical; and `go test ./pkg/lib/strategies/... -run Select`, when run, then all cases above pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-012/` · technical `docs/technical/worker/strategy-selection-engine.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-012/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/strategy-selection-engine.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [STRATEGIES](FORGEQA/spec/STRATEGIES.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-013 — S06 plan generator: cases, RTM, environments, data needs, gates, Jira attachment

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** W-001  
**Lock units** `pkg/lib/stages/s06plan`, `skills/roles/qa/s06-plan`, `tasks/W-013`, `docs/technical/worker/s06-plan-generator.md`

**Why.** The plan is the machine view every later stage executes from: one or more cases per AC with skill, target, data, environment and priority; regression selection; exit criteria; and a traceability matrix. It must be complete for AIO validation, explain non-applicable kinds, and be written to Jira for humans who never open the console.

**What.** Implement `pkg/lib/stages/s06plan` (plan half; steps half in W-014): assemble planner input (ACs, CoverageMap, ImpactSet, AreaTags, CodeBrief, MEMORY view, ApplicabilityDecision[], NFRs, environment + test data blocks, thresholds); call models.Complete(qa-planner, schema test-plan.json) with the prompt `skills/roles/qa/S06-plan.md` requiring ≥ 1 case per countable AC, negative/edge cases for user-visible behaviour, NFR cases (thresholds parsed from AC text: p95, error rate, RPS), applicable kinds only (non-applicable kinds get an explicit 'not applicable — <reason>' line), data needs (synthetic datasets W-028, never production PII), environment matrix, exit criteria from thresholds; then run W-012 selection per case to set skillKey/strategyKey; decisions from S05 (reuse/amend/new) copied onto cases; RTM {acId → caseIds[]} validated complete; estimates (authoring/execution minutes, cost) from history. Side effects: attachment `qa-test-plan-pass{N}.md` (idempotent by name) or description section per jira.planTarget; label qa:plan-ready; QA Status=Plan Ready; when pipeline.planApproval → approvals.Request(kind plan) and ErrAwaiting. Bundle 06-plan.json; qa_run_cases updated with case ids and skill keys.

**Acceptance criteria**

- **AC-1** [happy] Given the hos-77 logger ticket (3 ACs + 1 NFR) after S05a, when S06 runs with the mock planner fixture, then the plan has ≥ 5 cases, every AC appears in rtm, the NFR case has skillKey k6-perf only if perf was applicable (here false → an explicit 'perf: not applicable' line and the NFR mapped to an observability case), and every case carries a skillKey from the selection.
- **AC-2** [negative] Given a planner response missing a case for AC-2, when validated, then S06 regenerates once with the gap named; if still missing, the stage records rtmIncomplete=[AC-2] and a RISK note (never a silent pass).
- **AC-3** [happy] Given jira.planTarget=attachment, when S06 completes twice for the same pass, then the tracker fake shows exactly one attachment named qa-test-plan-pass1.md (idempotent) and the label qa:plan-ready set once.
- **AC-4** [edge] Given pipeline.planApproval=true, when S06 completes, then an approval kind plan is requested and the stage returns ErrAwaiting; after approval (W-001 resume), S07 runs without regenerating the plan.
- **AC-5** [happy] Given `go test ./pkg/lib/stages/s06plan/... -run Plan`, when run, then assembly, schema validation, RTM completeness, selection integration, Jira side effects idempotency and approval parking pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-013/` · technical `docs/technical/worker/s06-plan-generator.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-013/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s06-plan-generator.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [JIRA](FORGEQA/spec/JIRA.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-014 — S06 English test steps: revisions, diff, rework mode, comments, accept

**Layer** backend · **Priority** Highest · **Wave** 5 · **Blocked by** W-013  
**Lock units** `pkg/lib/steps`, `pkg/lib/stages/s06plan`, `skills/roles/qa/s06-steps`, `tasks/W-014`, `docs/technical/worker/s06-english-test-steps.md`

**Why.** Humans review and approve English test steps, not JSON plans. The steps must be generated per AC with preconditions, actions, expected results and data; every AI rework, human edit or comment produces a new revision with a diff; unchanged steps must be preserved verbatim during rework; and acceptance must write the revision to Jira and unlock Phase C.

**What.** Create `pkg/lib/steps` and the steps half of `s06plan`: from the TestPlan and CodeBrief generate `TestStepSet` (schema test-step-set.json; step ids `st_<ulid>` stable across revisions; fields acId, order, preconditions[], action, expected, data, environment, kind manual|automated|either, provedBy[skillKey], automationRef) via qa-planner prompt `skills/roles/qa/S06-steps.md`; persist qa_test_step_sets revision 1 status in_review source ai; bundle 06-test-steps.rev1.json; publish com.forgeqa.steps.revised. Rework (run mode steps_rework from A-012): load previous revision + open comments + instruction + scope; prompt constrains the model to change only steps in scope and to address each open comment; post-check: every out-of-scope step must be byte-identical to the previous revision (else the model output is rejected and regenerated once, then the stage fails with reason scope_violation); compute `diff` (added/removed/modified per step id, text diff per field); mark addressed comments resolved_by_revision; new revision source ai_rework. Human edits (A-012 PUT) reuse `steps.Diff` and `steps.Validate`. Accept (A-012): `steps.Accept` sets accepted/superseded, then the poller (C-007) writes to Jira per jira.stepsTarget (description section `## QA Test Steps (rev N)` replaced in place / attachment / comment / xray|zephyr behind a flag) and records jira_written_at; for ticketless, a 'would write' bundle entry. Render helpers: `steps.Markdown(set)` and `steps.Jira(set)`. Phase C unlock check `steps.AcceptedFor(ticket)` used by A-002.

**Acceptance criteria**

- **AC-1** [happy] Given a plan with 5 cases over 3 ACs, when the steps stage runs with the mock planner, then revision 1 has steps grouped per AC in order, each with action/expected/kind/provedBy, ids st_*, status in_review, and steps.revised was published.
- **AC-2** [happy] Given revision 1 and a rework instruction 'split AC-2 into positive and negative steps and add the ES locale' scoped to AC-2, when the rework run executes with the mock returning changed AC-2 steps and identical others, then revision 2 exists source ai_rework, diff lists only AC-2 steps (added/modified), all other steps are byte-identical, and the two open comments on AC-2 steps have resolved_by_revision=2.
- **AC-3** [negative] Given the mock returns a rework that also alters an AC-1 step, when post-checked, then the output is rejected, regenerated once, and on a second violation the stage fails with reason scope_violation (no revision written).
- **AC-4** [happy] Given revision 2 accepted, when steps.Markdown renders, then it contains '## QA Test Steps (rev 2)' with per-AC sections and 'proved by: <skills>' lines, and steps.AcceptedFor(ticket) returns rev 2.
- **AC-5** [happy] Given `go test ./pkg/lib/steps/... ./pkg/lib/stages/s06plan/... -run Steps`, when run, then generation, id stability, diff, rework scope enforcement, comment resolution, render and accept helpers pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-014/` · technical `docs/technical/worker/s06-english-test-steps.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-014/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s06-english-test-steps.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [JIRA](FORGEQA/spec/JIRA.md), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-015 — Clarification engine: questions, delivery, parking, answers, assume mode

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** W-001  
**Lock units** `pkg/lib/clarify`, `templates/comments/clarification`, `tasks/W-015`, `docs/technical/worker/clarification-engine.md`

**Why.** When the agent cannot infer how to run, seed or reach something it must ask instead of guess, and it must not ask twice. Questions need delivery to the workbench, Jira and Slack, a parked run that resumes when answered, answers stored as memory, and an unattended mode that records assumptions with a RISK note.

**What.** Create `pkg/lib/clarify`: `Request(ctx, run, stage, questions[{text, why, blocks[stepIds]}])` → qa_clarifications status open (or assumed when config clarification.mode=assume_and_flag: each question gets a recorded assumption from the model's best guess and the run continues with `riskNotes[]`), expires_at = now + clarification.ttlHours; publishes com.forgeqa.clarification.requested; renders the numbered Jira comment (`templates/comments/clarification.md`: 'Answer with /forge-qa answer <n> "…"') via tracker; notifier (C-008) Slack message; returns ErrAwaiting{reason clarification} so the runner parks the run (state awaiting_clarification) — unless mode assume. `Answer(ctx, id, n, text, actor)` (used by A-013 and C-007): stores, writes MEMORY qa_answers entry confidence 1.0 with source {clarification, runId}, publishes clarification.answered; when all blocking questions are answered → runs.Resume at the awaiting stage. `Expire(ctx)` sweep (C-007 schedule) → status expired → run kicked_back with the open questions in the comment. Dedupe: before asking, search MEMORY qa_answers and other sections for an existing answer (embedding similarity ≥ 0.85) and use it instead of asking (recorded as memoryHit). Integration points: S03b unknowns, S06 missing facts, S09 environment unreachable (ask for URL/credentials ref).

**Acceptance criteria**

- **AC-1** [happy] Given S06 emits two questions, when Request runs in mode ask, then a qa_clarifications row status open with expires_at ≈ now+72h exists, the tracker fake has a numbered comment with both questions and the answer syntax, the notifier fake got one message, and the runner parked the run (awaiting_clarification).
- **AC-2** [happy] Given answers for n=1 and n=2, when Answer is called twice, then two qa_answers memory entries exist with confidence 1.0, status=answered, and run.resumed was published exactly once after the second answer.
- **AC-3** [edge] Given MEMORY qa_answers already contains 'How do I run the service? → make run' and S06 asks the same question, when Request runs, then no clarification row is created, the fact is used, and the stage output records memoryHit for that question.
- **AC-4** [edge] Given clarification.mode=assume_and_flag, when Request runs, then status assumed with assumptions[] filled, the run is not parked, and the eventual verdict carries a RISK note listing the assumptions.
- **AC-5** [negative] Given a request older than ttlHours with status open, when Expire runs, then status expired, the run is kicked_back, and the comment lists the unanswered questions.
- **AC-6** [happy] Given `go test ./pkg/lib/clarify/...`, when run, then request/deliver/park/answer/resume/memory-dedupe/assume/expire cases pass with fakes.

**Technical.** API: none (A-013 exposes) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-015/` · technical `docs/technical/worker/clarification-engine.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-015/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/clarification-engine.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [MEMORY](FORGEQA/spec/MEMORY.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [JIRA](FORGEQA/spec/JIRA.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-016 — S07 authoring ticket: Forge-format render, split by kind, inline or sub-tasks

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** W-001  
**Lock units** `pkg/lib/stages/s07authoring`, `templates/authoring`, `tasks/W-016`, `docs/technical/worker/s07-authoring-ticket.md`

**Why.** Before tests are written the work must be described the way any Forge coding agent expects — inputs, exact output paths under the write scope, acceptance criteria and how the authoring is verified — and large plans must be split so each authoring run stays inside one skill family. Standalone projects may want these as Jira sub-tasks; Forge hands them straight to S08.

**What.** Implement `pkg/lib/stages/s07authoring`: from the plan + selection + step set + write scope render `TestAuthoringTicket[]` (schema authoring-ticket.json; id `Q-{ticketRef}-{n}`; sections Inputs (plan id, case ids, steps revision, skills with SKILL.md refs), Outputs (exact file paths computed from skills' outputPaths ∩ writeScope and the repo layout from MEMORY conventions, fixtures/data files, CI config changes when allowed), AC (each case has a test named after its AC; `forge-qa integrity` passes; subset green locally; evidence rules satisfied), Tests (how the authoring itself is verified)); split when cases > authoring.maxCasesPerTicket (12) grouped by kind (unit/api/ui/perf/voice/…); markdown render `templates/authoring/ticket.md`. Targets: `inline` (default in Forge) → hand tickets to S08 in-process; `jira_subtasks` → tracker.CreateSubtask idempotent by `Forge Task Id` with fields Forge Mode=test-coverage, Forge Repo, Forge Budget, labels agent:test-coverage qa:authoring, link 'is tested by'. Bundle 07-authoring-ticket.json. Every output path must be inside the allowlist (validated with fsx.WithinAny; violations fail the stage).

**Acceptance criteria**

- **AC-1** [happy] Given a plan with 14 cases (9 unit/integration, 5 ui), when S07 runs with maxCasesPerTicket 12, then two authoring tickets Q-HOS-1-1 (unit/integration) and Q-HOS-1-2 (ui) are rendered, each output path is under tests/** or **/*_test.go per the skills, and the golden markdown matches.
- **AC-2** [edge] Given authoring.target=jira_subtasks, when S07 runs twice, then the tracker fake shows two sub-tasks created once (idempotent by Forge Task Id) with the required fields and labels.
- **AC-3** [negative] Given a skill outputPath glob that resolves outside writeScope (e.g. src/**), when S07 renders outputs, then the stage fails with reason output_outside_scope naming the path.
- **AC-4** [happy] Given target inline, when S07 completes, then no Jira calls occur and the stage output carries the tickets for S08.
- **AC-5** [happy] Given `go test ./pkg/lib/stages/s07authoring/...`, when run, then render golden, split, path validation, targets and idempotency cases pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-016/` · technical `docs/technical/worker/s07-authoring-ticket.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-016/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s07-authoring-ticket.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [FORGE-MOUNT](FORGEQA/spec/FORGE-MOUNT.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-017 — S08 authoring worker: harness adapter, skill injection, RESULT.json, commit, PR

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** W-001, W-018  
**Lock units** `pkg/lib/stages/s08author`, `pkg/lib/harness`, `images/qa-worker/harness`, `tasks/W-017`, `docs/technical/worker/s08-authoring-worker.md`

**Why.** This is where tests get written: a coding harness runs inside the sandbox with the authoring ticket, the selected skills' SKILL.md and templates, MEMORY conventions and MCP tools, writes only under the allowed paths, runs the subset, and commits on the QA branch so a PR exists for humans and for S09. The harness must be swappable — OpenCode in Forge, Cursor CLI or Claude Code CLI standalone.

**What.** Create `pkg/lib/harness` with interface `Harness.Run(ctx, session sandbox.Session, task HarnessTask) (HarnessResult, error)` and implementations `opencode-local` (runs the OpenCode CLI in the sandbox with a task file and MCP config), `cursor-cli`, `claude-code-cli`, `forge` (via sandbox-agent, F-001) and `fake` (writes scripted files); task = authoring ticket markdown + plan cases + steps + skills' SKILL.md/templates/examples mounted read-only + MEMORY excerpts (sections from each skill's memorySections) + conventions + explicit rules (write only under allowed paths; name tests after ACs `Test<Area>_AC<n>`; add `@ac`/`@area` annotations; no skips; emit RESULT.json {summary, filesChanged[], testsAdded[], testsAmended[], openQuestions[]}); MCP servers per skill manifest (playwright-mcp, openapi tool, serena optional) started inside the sandbox. `pkg/lib/stages/s08author`: for each authoring ticket run the harness with model qa-author (ledgered), read RESULT.json (missing → fail reason no_result), run the subset command from the skills, then integrity (W-018), then register candidate assets (W-027), commit on branch `qa/{ticketRef}/pass{N}` (Forge: the run branch) with trailers `Forge-Ticket: {ref}` and `Forge-QA-Pass: N` via the git lib (C-006), push, open/update PR titled `QA: {ticketRef} pass N` with the plan summary (standalone) or push to the run PR (Forge); output AuthoringResult {diffKey, filesChanged, testsAdded, testsAmended, integrity[], cost}; bundle 08-authoring.json + diff.patch. Test-fix mode: only tests named in the instruction/scope may change (integrity check `scope`).

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/go-service, the hos-77 authoring ticket and the fake harness scripted to add tests/redis/retention_ac1_test.go and write RESULT.json, when S08 runs, then the subset `go test ./tests/redis/...` passes in the sandbox, integrity passes, the fake SCM shows branch qa/HOS-77/pass1 with one commit carrying both trailers and a PR, and AuthoringResult.testsAdded lists the file.
- **AC-2** [negative] Given the fake harness writes src/consumer.go, when S08 runs, then the policy denies the write at the tool boundary AND the post-hoc diff (W-018) reports a violation; the stage result is fail reason write_scope_violation and the authored changes are reverted (branch not pushed).
- **AC-3** [negative] Given the harness exits without RESULT.json, when S08 runs, then status fail reason no_result and the ledger still records the model cost.
- **AC-4** [edge] Given mode test_fix with instruction naming AC-2 and scope tests/api/orders_ac2_test.go, when the fake harness also edits orders_ac1_test.go, then integrity check scope fails naming the extra file and the run is RISK with the amended-out-of-scope file reverted.
- **AC-5** [edge] Given the playwright-ui skill selected, when the harness task is built, then the MCP config mounts playwright-mcp and the SKILL.md of playwright-ui is present in the task bundle, while twoway's is not.
- **AC-6** [happy] Given `go test ./pkg/lib/harness/... ./pkg/lib/stages/s08author/...`, when run, then task assembly, each harness adapter (with fakes/recorded CLIs), RESULT.json parsing, subset run, commit/PR, revert-on-violation and test_fix scope cases pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: OpenCode CLI, Cursor CLI, Claude Code CLI, Playwright MCP

**Implementer notes.** Harness CLIs are installed in images/skill-* as pinned versions (versions.yaml). Never pass provider API keys as env to the harness process; use the model router proxy endpoint inside the sandbox (bifrost-compatible local proxy `cmd/qa-modelproxy` that injects credentials and ledgers calls).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-017/` · technical `docs/technical/worker/s08-authoring-worker.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-017/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s08-authoring-worker.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [FORGE-MOUNT](FORGEQA/spec/FORGE-MOUNT.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-018 — Integrity: forge-qa integrity checks, post-hoc diff, mutation smoke, OPA wiring

**Layer** backend · **Priority** Highest · **Wave** 3 · **Blocked by** P-018  
**Lock units** `pkg/lib/integrity`, `scripts/hooks`, `tasks/W-018`, `docs/technical/worker/integrity.md`

**Why.** Never weaken tests to go green: deleted or skipped tests, renamed-to-skip, assertion-free tests, mass snapshot updates, sleeps instead of waits and low mutation scores must be caught deterministically. Together with the OPA hook and the post-hoc diff this is the second and third enforcement layer of the write scope, and it must fail closed.

**What.** Create `pkg/lib/integrity` with `Check(ctx, workspace, diff, opts) Report{checks[{name, passed, details[]}]}` used by S08, the CLI `forge-qa integrity` (I-001) and a pre-commit hook script: (1) `allowlist` — every changed path (realpath, rename-aware: both old and new) within writeScope ∪ selected skills' outputPaths; (2) `test_removed` — parse before/after with tree-sitter for Go/TS/JS/Python/Java: any test function/describe/it removed, renamed, or turned into skip (`t.Skip`, `.skip`, `.only`, `xit`, `xdescribe`, `@pytest.mark.skip`, `@Disabled`) is a failure unless listed in the ticket as amend with a reason; (3) `assertion_density` — assertions per test body lines ≥ 1/thresholds.assertionDensityLines and ≥ 1 per test (assertion vocab per language: `assert.`, `require.`, `expect(`, `t.Error`, `t.Fatal`, `assert `, `self.assert`, `Assertions.`); (4) `snapshots` — no `-u`/`--update-snapshots`/`toMatchSnapshot` baseline changes unless case kind visual and approval recorded; (5) `anti_patterns` — `waitForTimeout>2000`, `time.Sleep>2s`, `sleep(` in tests flagged (warning unless > 5 s → fail); (6) `scope` (test_fix mode) — only files in scope changed; (7) `mutation` — smoke run of a mutation tool on the production files the new tests target (gremlins for Go, Stryker for TS/JS, mutmut for Python; 10-min cap thresholds.mutationMinutesCap, sampled ≤ 20 mutants) with score ≥ thresholds.mutationScore else RISK-level failure; (8) `post_hoc_diff` — recompute the diff from git and re-run (1) independently of the sandbox's own accounting. OPA wiring: the sandbox already denies at the tool boundary; integrity records any denied attempts from the session log as `denied_writes[]`. Output feeds Verdict.integrity[] (S10). Provide the git pre-commit hook `scripts/hooks/pre-commit` calling `forge-qa integrity --staged`.

**Acceptance criteria**

- **AC-1** [negative] Given a diff that deletes TestOrders_AC1_happy and adds `t.Skip()` to TestOrders_AC2_negative, when Check runs, then test_removed fails listing both names with kinds deleted and skipped.
- **AC-2** [negative] Given a new test file with 40 body lines and 2 assertions (threshold 1/12) and another test with zero assertions, when Check runs, then assertion_density fails naming the zero-assertion test and reports density 0.05 < 0.083.
- **AC-3** [negative] Given a rename tests/a_test.go → src/a_test.go, when Check runs, then allowlist fails naming src/a_test.go with its realpath; given a symlink trick, then the realpath is what is judged.
- **AC-4** [edge] Given the mutation tool (fake) reports 12/20 mutants killed (60 %) with threshold 60, when Check runs, then mutation passes; at 11/20 it fails with severity risk.
- **AC-5** [edge] Given 10 density fixtures (Go, TS, Python) with known counts, when the assertion counter runs, then every count matches the golden values.
- **AC-6** [happy] Given `go test -tags integration ./pkg/lib/integrity/...`, when run, then all eight checks, the pre-commit hook script (shell test) and the post-hoc independence (diff from git, not from the session) pass.

**Technical.** API: none (CLI subcommand in I-001) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: gremlins (Go mutation), Stryker (JS/TS), mutmut (Python)

**Implementer notes.** Mutation tools live in images/skill-* not the worker image. Density counting uses tree-sitter queries per language stored under pkg/lib/integrity/queries/*.scm.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-018/` · technical `docs/technical/worker/integrity.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-018/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/integrity.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-019 — S09 execute and capture: skill runners, evidence rules, probes, retries, budget

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** W-001  
**Lock units** `pkg/lib/stages/s09execute`, `pkg/lib/runners`, `tasks/W-019`, `docs/technical/worker/s09-execute-capture.md`

**Why.** Proof is evidence: junit, coverage on changed lines, video and traces, HAR, k6 JSON, ZAP reports, observations, datasets used, recordings and voice artifacts. S09 must run every planned case with the skill's runner in the sandbox, capture what the skill's evidenceRules require, probe the environment before and after, retry in isolation within limits, and stop on budget — never counting a result as proof without its evidence.

**What.** Implement `pkg/lib/stages/s09execute`: build the execution matrix from the plan cases + regression selection grouped by skillKey and environment; for each group: resolve environment (qa_environments: base_url, capabilities, secret refs, healthcheck, seed_command; allow_load gate for perf skills), run env probe (healthcheck GET/command) before and after, start the sandbox with the skill image (`execution.image`), mount workspace at ref (post-S08 commit), run `execution.command` with per-skill parameters (targets, env URL, credentials via files), timeout `execution.timeoutMinutes`, parallelism; capture artifacts per `evidenceRules.required/optional` from the sandbox (junit.xml mandatory for test-producing runners; coverage lcov/cobertura/go coverprofile mapped to changed lines from the S03 diff; Playwright video/trace/HAR; k6 summary JSON; zap html/json; schemathesis/spectral/oasdiff reports; observations.json from observability skill; datasets manifest; recordings with chapters (W-029); twoway artifacts (V-005)); missing required evidence → suite status `error` reason evidence_missing (never pass); parse junit into TestResult[] mapped to plan cases by `@ac`/name; failing tests re-run in isolation up to thresholds.retries (2) with attempts[] recorded; env probe failure → suite `error` (environment) not `failed`; ledger skill_run entries; budget check per suite; upload everything via evidence.Save; output ExecutionResult; bundle 09-execution.json + artifacts.json. Regression mode (plan-driven) uses the same path with cases from the plan pins.

**Acceptance criteria**

- **AC-1** [happy] Given the hos-77 plan (gotest-unit + observability-logs-metrics cases) on fixtures/qa/go-service with the docker sandbox, when S09 runs, then suites[] has two entries with status passed, junit.xml and coverage artifacts exist for gotest-unit, observations.json exists for observability, coverage on changed lines is computed, and the ledger has skill_run rows with wall_ms.
- **AC-2** [negative] Given a suite whose runner produced no junit.xml (required by evidenceRules), when S09 finishes, then that suite is status error reason evidence_missing and no TestResult is marked passed for its cases.
- **AC-3** [edge] Given a test that fails on attempt 1 and passes on attempt 2 (fixture flaky flag), when S09 runs with retries 2, then TestResult.attempts has 2 entries, final status passed with `retried=true` for S10 classification.
- **AC-4** [negative] Given the environment healthcheck returns 503 before the suite, when S09 runs, then the suite is status error classification hint environment, no tests run, and the after-probe is skipped.
- **AC-5** [edge] Given a perf case (k6-perf) targeting an environment with allow_load=false, when S09 builds the matrix, then the suite is skipped with reason load_not_allowed and a RISK note is recorded for its AC.
- **AC-6** [edge] Given the run budget is exhausted after the first suite, when S09 continues, then remaining suites are skipped reason budget and the stage status is ok with `budgetStopped=true` (S10 turns their ACs to RISK).
- **AC-7** [happy] Given `go test -tags integration ./pkg/lib/stages/s09execute/...`, when run, then matrix building, per-runner parameterization (table for every runner in SKILLS.md), evidence enforcement, junit mapping, retries, probes, allow_load, budget and upload cases pass.

**NFRs**

- **NFR-1** Fixture matrix (six fixtures, all applicable skills) completes in < 12 minutes on CI.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-019/` · technical `docs/technical/worker/s09-execute-capture.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-019/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s09-execute-capture.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-020 — S10 analyze: classification, per-AC verdict, gates, pass diff, analyst notes

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** W-001  
**Lock units** `pkg/lib/stages/s10analyze`, `pkg/lib/verdict`, `skills/roles/qa/s10`, `tasks/W-020`, `docs/technical/worker/s10-analyze.md`

**Why.** A red test is not automatically a product bug and a green suite is not automatically proof. Failures must be classified product, environment, flaky, infra or test_defect; each AC gets PASS only with satisfied evidence, FAIL on product failures, RISK otherwise; gates from thresholds decide the overall; and the diff against the previous pass tells reviewers what actually changed.

**What.** Implement `pkg/lib/stages/s10analyze` and `pkg/lib/verdict`: classify each failed TestResult with deterministic rules first (env probe failed / connection refused / timeout to env URL / missing seed → environment; passed on retry ∨ flakeScore > thresholds.flakeScoreRisk with non-deterministic signature → flaky; sandbox/tool crash, OOM, exit 137, runner missing → infra) then qa-analyst (prompt `skills/roles/qa/S10-analyze.md`, schema) for the rest deciding product vs test_defect with explicit reasoning citing the AC and the assertion (test_defect is always RISK, never PASS); per-AC status per PIPELINE.md; gates: coverageChangedPct, mutationScore, assertionDensity (from S08 integrity), a11ySerious, spectralErrors, apiBreaking (block unless label api:breaking-approved), zapHigh, securityHigh, k6 thresholds (from NFR-derived), voice werMax/judgeMin (V-006), each {name, value, threshold, passed, severity block|risk}; overall = FAIL if any AC FAIL or any block gate failed; RISK if any AC RISK or risk gate failed or budgetStopped or assumptions recorded; PASS otherwise; acceptedRisks[] from approvals kind risk downgrade specific AC RISK → accepted (recorded, not hidden); pass diff vs previous verdict (newly failing/passing/still failing tests, flakes, coverage Δ, cost Δ, cases added/removed); analyst notes ≤ 60 words per AC citing evidence labels (validated: must reference an artifact name); persist qa_verdicts (payload = verdict.json) and qa_run_cases.status; bundle 10-verdict.json (= verdict.json); classification counts metric.

**Acceptance criteria**

- **AC-1** [happy] Given the 20 failure-log fixtures with expected classes, when the classifier runs (mock analyst for the ambiguous ones), then ≥ 18 match the golden classification and the deterministic rules cover every environment/infra/flaky fixture without model calls.
- **AC-2** [edge] Given AC-2 whose only mapped case failed with classification flaky (passed on retry), when the verdict is computed, then AC-2 = RISK with note citing the junit artifact, and overall = RISK; given a product classification instead, then AC-2 = FAIL and overall = FAIL.
- **AC-3** [negative] Given coverage on changed lines 72 % with threshold 80 severity block, when gates run, then gate coverageChangedPct {value 72, threshold 80, passed false} and overall FAIL even though every AC passed.
- **AC-4** [edge] Given pass 2 where test X newly fails and test Y newly passes vs pass 1, when the diff is computed, then deltas.newlyFailing=[X], newlyPassing=[Y], and cost/coverage deltas are numeric.
- **AC-5** [edge] Given an approval kind risk for AC-3 exists, when the verdict is computed, then AC-3 status stays RISK in perAc but acceptedRisks contains AC-3 with the reason and overall treats it as accepted (RISK→PASS only if nothing else is RISK; the acceptance is visible in the render).
- **AC-6** [negative] Given an AC with zero executed tests (suite skipped for budget), when the verdict is computed, then that AC = RISK reason no_executed_tests and the overall is at most RISK.
- **AC-7** [happy] Given `go test ./pkg/lib/verdict/... ./pkg/lib/stages/s10analyze/...`, when run, then classification rules, per-AC rules, every gate, accepted risks, diff, note validation and schema persistence pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-020/` · technical `docs/technical/worker/s10-analyze.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-020/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s10-analyze.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-021 — S11 dispose: render engine, Jira/PR write plan, queue XOR kick-back, assets

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** W-001  
**Lock units** `pkg/lib/stages/s11dispose`, `pkg/lib/render`, `templates/render`, `tasks/W-021`, `docs/technical/worker/s11-dispose.md`

**Why.** The run must end with one consistent story everywhere: a living Jira comment, fields, the exclusive label and transition, a PR check and comment, notifications, the ledger closed, the lock released — and the disposition rule that FAIL goes to engineering while pass/risk enter the manual queue. Everything rendered must come from the bundle so the console and Jira never disagree.

**What.** Create `pkg/lib/render` (Go templates + tests: `jira_comment.md.tmpl`, `pr_comment.md.tmpl`, `check_summary.tmpl`, `slack.tmpl`; inputs = bundle files only; sections per OUTPUTS.md incl. pass history table from previous verdicts, evidence links via signed URL or console deep links, clarifications open, 'would write' notice) and `pkg/lib/stages/s11dispose`: render all outputs → qa_output_renders (jira_comment, pr_comment, verdict_json); build a `WritePlan` {comment upsert by marker, fields, exclusive label (compute set/remove), transition name, PR check status + comment, notifications} stored in 11-report.json — the actual tracker/SCM writes are performed by qa-poller (C-007) on run.finished so the worker never blocks on vendor latency (ticketless → 'would write' entries); disposition: verdict FAIL/kicked_back → qa_work_queue kicked-back + publish run.kicked_back (engineering notification) and NO qa_manual_queue row; PASS/RISK → queue.Manual.Enqueue (A-007; honours skipWhen) and work queue done; register authored assets as library candidates (W-027) with provenance {runId, ticketRef, stepsRev, acIds}; update inventory ac map for new tests; ledger summary finalize; release lock; publish com.forgeqa.run.finished {runId, overall, projectId, ticketRef, pass, prRef}; learner hook (W-026) called with the run. Exactly one exclusive `qa:*` label in the plan (unit test enumerates all overall values).

**Acceptance criteria**

- **AC-1** [happy] Given a verdict overall=pass, when S11 runs, then qa_output_renders has jira_comment (with marker, AC matrix, gates, pass history, exactly one label qa:pass), pr_comment and verdict_json; 11-report.json has the write plan; qa_manual_queue has a pending row; run.finished and queue.enqueued were published; the lock is gone.
- **AC-2** [negative] Given a verdict overall=fail, when S11 runs, then no qa_manual_queue row exists (Q6), qa_work_queue state kicked-back, the write plan label is qa:fail with remove [qa:pass, qa:risk, qa:queued-manual, qa:needs-clarification], PR check status failure, and run.kicked_back was published.
- **AC-3** [edge] Given a verdict overall=risk and manualQueue.skipWhen=pass_and_no_risk, when S11 runs, then a manual queue row exists with overall risk and the label plan is qa:risk; with overall pass and no RISK ACs, then no row and label qa:pass.
- **AC-4** [edge] Given a ticketless run, when S11 runs, then the write plan is marked wouldWrite=true, no tracker/SCM calls are planned, and the PR comment is planned only if ref.prUrl exists.
- **AC-5** [happy] Given S08 added two test files, when S11 registers assets, then qa_test_assets has two candidate rows with provenance and fingerprint and com.forgeqa.asset.registered was published twice.
- **AC-6** [happy] Given `go test ./pkg/lib/render/... ./pkg/lib/stages/s11dispose/...`, when run, then template goldens for pass/fail/risk/kicked_back/ticketless, label exclusivity for every overall, disposition XOR, asset registration, lock release and event publication pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-021/` · technical `docs/technical/worker/s11-dispose.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-021/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/s11-dispose.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [JIRA](FORGEQA/spec/JIRA.md), [BUS_EVENTS](docs/technical/contracts/BUS_EVENTS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-022 — Re-entry modes: retest, test_fix, replan, steps_rework, regression, resume

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** W-001, A-002  
**Lock units** `pkg/lib/reentry`, `pkg/lib/pipeline`, `tasks/W-022`, `docs/technical/worker/re-entry-modes.md`

**Why.** A QA run is rarely one pass: developers push fixes, humans ask for test fixes in English, plans get redone, steps get reworked, nightly regressions run from plans. Each re-entry must start at the right stage, reuse what is still valid, link to the previous pass and show a pass history — without re-running expensive stages needlessly.

**What.** Implement mode handling in `pkg/lib/pipeline` and a `pkg/lib/reentry` resolver used by A-002/A-023/C-007: `retest` (trigger PR push/poll): default fromStage S09; re-run S03/S05 first when the new diff touches files outside the previous ImpactSet (diff check via SCM adapter), reuse S06 FORGEQA/plan/steps of the accepted revision; `test_fix`: fromStage S07 with options.instruction and scope; only the named tests may change (W-018 scope); the steps revision is unchanged; `replan`: fromStage S03, new steps revision expected, previous plan superseded; `steps_rework`: only S06 steps half (skip plan regeneration; plan cases unchanged unless instruction affects them → marked); `regression`: ticket_ref REG-<plan>, cases from plan pins/areas via S05 selection, S09–S11 with a regression render template (no Jira ticket; PR check optional; results into qa_regression_runs and library stats); `resume`: continue from awaiting stage after approval/answer/steps accept; `manual_only` never enters the worker. Pass history: S11 render uses `runs.History(ticket)`. PR push wiring: intake (A-023) → reentry.Resolve(project, ticket, ref) → retest when a previous run exists for the ticket, else phase C fresh; guard: ignore pushes made by forge-qa itself (commit trailer Forge-QA-Pass) to avoid loops. Idempotency: a push with the same head commit as the last run → no new run (409 logged).

**Acceptance criteria**

- **AC-1** [happy] Given pass 1 finished and a PR push whose diff stays within the previous ImpactSet, when the retest run executes, then stages S00 and S09–S11 run for pass 2, S03–S08 rows are absent for pass 2, the FORGEQA/plan/steps used are the accepted revision from pass 1, and the Jira comment render shows a two-row pass history.
- **AC-2** [edge] Given a PR push whose diff touches a file outside the previous ImpactSet, when the retest resolves, then S03 and S05 are re-run before S09 and the output notes impactExpanded=true.
- **AC-3** [happy] Given `/forge-qa fix "AC-2 test uses wrong currency"`, when the test_fix run executes with the fake harness, then only the AC-2 test file changes (scope check), the steps revision is unchanged, and the verdict is recomputed for pass N+1 with previous_run_id linked.
- **AC-4** [negative] Given a push whose commits carry trailer Forge-QA-Pass (the agent's own commit), when intake resolves, then no run is created and an audit entry `ignored_self_push` exists; given the same head commit as the last run, then no run and log `duplicate_head`.
- **AC-5** [edge] Given a regression plan run, when S09–S11 complete, then qa_regression_runs links plan and run, no Jira comment is planned, library asset stats (uses/passes) are updated, and the render uses the regression template.
- **AC-6** [happy] Given `go test ./pkg/lib/reentry/... ./pkg/lib/pipeline/... -run Mode`, when run, then every mode's stage range, reuse rules, self-push guard, duplicate head guard and history rendering pass.

**Technical.** API: none (used by A-002, A-023, C-007) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-022/` · technical `docs/technical/worker/re-entry-modes.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-022/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/re-entry-modes.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-023 — Approvals engine handlers: plan, steps, risk, costly skill, proposal, memory

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** A-011, W-001  
**Lock units** `pkg/lib/approvals`, `tasks/W-023`, `docs/technical/worker/approvals-engine-handlers.md`

**Why.** Several stages must pause for a human — plan approval, steps acceptance, accepting a RISK, allowing a costly skill, installing a proposed strategy, confirming a memory fact, sending a route request — and resume exactly where they stopped once decided. One engine with kind-specific handlers keeps the parking/resume logic identical everywhere.

**What.** Extend `pkg/lib/approvals` (A-011 owns the HTTP surface) with worker-side handlers registered via `approvals.Register(kind, fn)`: `plan` → runs.Resume(S07); `steps` → steps.Accept + resume phase C if a C run is waiting (state awaiting_steps_accept); `risk` → verdict.AcceptRisk(runId, acId, reason) then re-render S11 outputs and republish run.finished with `rerender=true` (poller updates Jira/PR); `costly_skill` → mark selection allowed for the run (qa_strategy_selections.needsApproval=false) and resume S06/S08; `strategy_proposal` → strategies.Decide; `memory` → memory.Confirm; `route_request` → mark sent (render markdown to the dev team via notifier) and record in verdict as RISK note until fulfilled. Requesting side helpers used by stages: `approvals.Await(ctx, kind, subject, payload)` returns ErrAwaiting and publishes approval.requested with a rendered summary and deep link. Expiry: approvals.ttlHours (72) → expired → run kicked_back with reason approval_expired (except memory/proposal which just expire). Notifications (C-008) on request and decision. Console inbox count in dashboard (A-003) reads qa_approvals pending.

**Acceptance criteria**

- **AC-1** [happy] Given S06 called approvals.Await(kind plan), when the approval is decided approve (via A-011), then the plan handler resumes the run at S07 and the stage row for S07 is written once.
- **AC-2** [edge] Given a decided approval kind risk for AC-3 on a finished run, when the handler runs, then the verdict payload has acceptedRisks [AC-3], qa_output_renders are regenerated with an 'accepted risk' line, and run.finished was republished with rerender=true (poller fake updated the comment).
- **AC-3** [edge] Given a costly_skill approval for twoway-voice-e2e approved, when the handler runs, then the selection is marked allowed for that run only and the run resumes; a later run for another ticket still requires its own approval.
- **AC-4** [negative] Given a pending plan approval older than ttlHours, when the expiry sweep runs, then state expired, the run is kicked_back with reason approval_expired and the Jira comment plan notes it.
- **AC-5** [happy] Given `go test ./pkg/lib/approvals/... -run Handlers|Await|Expire`, when run, then every kind's handler, Await parking, notification, deep links and expiry pass with fakes.

**Technical.** API: none (A-011 exposes) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-023/` · technical `docs/technical/worker/approvals-engine-handlers.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-023/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/approvals-engine-handlers.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUS_EVENTS](docs/technical/contracts/BUS_EVENTS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-024 — Memory engine: entries, injection budget, learning, render, import, repo sync

**Layer** backend · **Priority** Highest · **Wave** 3 · **Blocked by** P-007, P-018  
**Lock units** `pkg/lib/memory`, `tasks/W-024`, `docs/technical/worker/memory-engine.md`

**Why.** The agent must know how a project is built, run, seeded and observed, and it must learn from every run without a human typing it in. Memory is injected into every planning and authoring prompt within a token budget, proposals are confirmed in one click, stale facts stop being used, and the file in the repo can stay in sync for teams who prefer editing there.

**What.** Create `pkg/lib/memory`: `View(ctx, project, sections[], tokenBudget) []Entry` selecting active entries by section priority (always build_run, test_commands, do_not; then requested sections) ordered by confidence × use_count recency within the budget (tiktoken-style estimate), incrementing use_count; `Propose(ctx, project, section, body, source)` (dedupe by normalized body similarity ≥ 0.9 → bump confidence instead of duplicate), `Confirm/Reject`, `Add` (human), `Retire`, `MarkStale` (called by stages when a fact fails: e.g. test_command failed twice → stale); learning hooks: S09 successful test command → propose test_commands; flaky test detected → known_flakes; environment quirk (probe flapping) → environments; route discovered → voice; strategy decisions → strategies; `Render(ctx, project) markdown` in the fixed section order with provenance footnotes; `Import(markdown) proposals` (parse headings → sections; unknown headings → warnings); repo sync: `memory.sync repo_file|both` → on SCM webhook/poll for `.forge/qa/MEMORY.md` import changed bullets as proposals; on confirm, `PushToRepo` opens a PR limited to that file (C-006) when mode both; onboarding import of README/AGENTS.md/CONTRIBUTING/Makefile targets as proposals (called by scout). Handle bus com.forgeqa.memory.confirmed for cache invalidation; per-project cache 30 s.

**Acceptance criteria**

- **AC-1** [happy] Given 40 active entries across sections and a budget of 800 tokens, when View(sections [environments, conventions]) runs, then build_run/test_commands/do_not entries are included first, the total estimated tokens ≤ 800, and use_count incremented only for included entries.
- **AC-2** [edge] Given Propose('test_commands', 'make test', source run_learning) called twice and a similar 'make  test' once, when inspected, then one proposed entry exists with confidence raised (0.5 → 0.7) and no duplicates.
- **AC-3** [edge] Given an active test_commands entry whose command fails in two consecutive runs, when MarkStale is invoked twice, then status stale and View no longer returns it; a human Confirm restores active with confidence 1.0.
- **AC-4** [happy] Given examples/.forge/qa/MEMORY.md, when Import runs, then proposals exist per bullet under recognised sections, and Render of the confirmed set reproduces the sections in the fixed order with a provenance footnote per entry.
- **AC-5** [edge] Given memory.sync=both and a confirmed entry, when PushToRepo runs with the fake SCM, then a PR is opened touching only .forge/qa/MEMORY.md with the rendered content.
- **AC-6** [happy] Given `go test ./pkg/lib/memory/...`, when run, then view budget/priority, propose dedupe, stale rules, learning hooks, render/import round trip and repo sync cases pass.

**Technical.** API: none (A-015 exposes) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-024/` · technical `docs/technical/worker/memory-engine.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-024/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/memory-engine.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [MEMORY](FORGEQA/spec/MEMORY.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-025 — Scout engine: repository scan to ScoutReport and proposals; nightly propose-only

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-017  
**Lock units** `pkg/lib/scout`, `tasks/W-025`, `docs/technical/worker/scout-engine.md`

**Why.** Onboarding a project should not require hand-writing memory, areas, environments and test commands: the scout reads the repository — README, Makefile, CI, Dockerfiles, compose, OpenAPI, migrations, env examples, test roots, voice paths — and proposes them. Nightly scouts keep memory current as the codebase changes.

**What.** Create `pkg/lib/scout`: `Scan(ctx, project, repos[], opts{full, timeBudget}) ScoutReport` (schema scout-report.json) run in a read-only sandbox or on the local cache: languages and frameworks (from manifests: go.mod, package.json, pyproject, pom), CI files and their test steps, Makefile targets with heuristics (test/build/run/seed/lint), README/AGENTS.md/CONTRIBUTING run commands (fenced code blocks under headings matching run|test|setup), Dockerfiles and compose services with ports and images (→ environment capabilities: db, redis, kafka, browser, sip…), OpenAPI files, migrations dirs, env examples (→ config keys names only), test roots and frameworks (reuse inventory detection), voice paths (SIP/RTP/twoway hints), service kinds (api|worker|ui|logger|voice) → proposals[]: memory (sections purpose, services, build_run, test_commands, environments, seed, observe), areas (from top-level dirs and OpenAPI tags), environments (local-compose from compose), connectors (jira key from ticket refs in commits, SCM from remotes), skills (recommend enabling e.g. playwright-ui when a web app is found; never twoway unless voice paths), test_command entries; diff vs current memory/areas/environments; persist qa_scout_runs {report}; publish scout.finished. Modes: setup (synchronous ≤ 60 s, A-021), on demand (bus scout.requested → worker), nightly (schedule kind scout; propose-only, never applies). Onboarding import via memory.Import for docs.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/go-service, when Scan runs, then the report lists language go, framework chi, Makefile targets test/run/seed, compose services postgres and redis (capabilities db, redis), one OpenAPI file, test root test/ with framework gotest, service kind api+consumer, and proposals include memory build_run 'make run', test_commands 'make test', environment local-compose, skill gotest-unit and redis-inject.
- **AC-2** [negative] Given fixtures/qa/logger-service, when Scan runs, then no skill proposal for playwright-ui or twoway-voice-e2e exists and voicePaths is empty.
- **AC-3** [edge] Given a project whose memory already has build_run 'make run', when Scan runs, then the corresponding proposal is marked `unchanged` and not re-proposed; a differing value is marked `conflict` with both texts.
- **AC-4** [edge] Given timeBudget 60 s and a large fixture, when Scan runs in setup mode, then it returns a partial report with truncated=true within the budget.
- **AC-5** [happy] Given `go test -tags integration ./pkg/lib/scout/...`, when run against all six fixtures, then detection tables, proposals, diff states, nightly propose-only and time budget cases pass.

**Technical.** API: none (A-015/A-021 expose) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-025/` · technical `docs/technical/worker/scout-engine.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-025/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/scout-engine.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [MEMORY](FORGEQA/spec/MEMORY.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-026 — Learning engine: proposals from gaps, verifiers, patterns, failures, humans

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-018, P-007  
**Lock units** `pkg/lib/learn`, `tasks/W-026`, `docs/technical/worker/learning-engine.md`

**Why.** A QA system that only executes what it was given never improves. The learner watches selection gaps, repeated custom verifiers, recurring authoring patterns and failure signatures, drafts a skill folder or a strategy change with evidence, hands it to human review, and promotes or demotes experimental skills on results. This is how the QA library grows with the software it tests.

**What.** Create `pkg/lib/learn` (all learning code lives here; call `ports.Selector`/`ports.Skills`/`ports.ConfigReader` for effects — do not edit pkg/lib/strategies): hooks `OnRunFinished(run)` (from S11) and nightly job; detectors: `gap` (selection with gap=true → proposal with the case, needed kinds and impact facts), `repeated_verifier` (≥ 3 custom verifiers across runs with manifest embedding similarity ≥ 0.85 → draft a skill folder: skill.yaml from the manifests' common inputs/outputs, SKILL.md generated by qa-planner from the verifiers' README/usage, templates from the verifier code, selftest referencing the fixture that used them; zipped to the object store), `pattern` (authoring diffs with similar template structure in ≥ 5 runs → template patch proposal for the existing skill), `failure_pattern` (same classification + normalized message signature ≥ 5 times → strategy veto/weight proposal or known_flakes memory proposal), `human` (text → qa-planner drafts a strategy body or skill outline); each proposal {kind, evidence[{runId, caseId, excerpt}], draft, status proposed} → qa_strategy_proposals + com.forgeqa.strategy.proposed + notifier; `Decide` (from A-016): approve → skills.Registry.InstallExperimental(projectId, zipKey) or config revision kind strategy or template patch PR under skills/ (project-scoped copy), reject/request_changes with comment; promotion: experimental skill with ≥ learning.promoteAfterGreenRuns green runs and flake < demoteOnFlakeRate → approved (project scope); demotion on flake; decisions recorded in MEMORY section strategies.

**Acceptance criteria**

- **AC-1** [happy] Given three runs each with a custom verifier whose manifests are near-identical (fixture sip-header-diff variants), when the nightly learner runs with the mock embedder, then one proposal kind repeated_verifier exists with 3 evidence entries and a draft zip containing skill.yaml, SKILL.md, templates/ and selftest/ that validates against schemas/skill.json.
- **AC-2** [happy] Given a selection gap for kind perf on a project without k6-perf enabled, when OnRunFinished runs, then a proposal kind gap exists with the case and a draft strategy pin/skill-enable suggestion, and strategy.proposed was published.
- **AC-3** [edge] Given 5 runs with failure signature 'connection refused 127.0.0.1:6379' classified environment, when the learner runs, then a proposal kind failure_pattern suggests a memory environments entry and a strategy note, deduplicated to one open proposal per signature.
- **AC-4** [edge] Given an experimental skill with 5 green runs and flake 0.0, when promotion runs, then qa_project_skills version maturity is approved for the project and MEMORY strategies records the promotion; with flake 0.3, then demoted to proposed and disabled.
- **AC-5** [happy] Given `go test ./pkg/lib/learn/... ./pkg/lib/strategies/... -run Learn`, when run, then every detector, draft generation with mocks, dedupe, decide effects and promotion/demotion pass.

**Technical.** API: none (A-016 exposes) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-026/` · technical `docs/technical/worker/learning-engine.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-026/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/learning-engine.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [STRATEGIES](FORGEQA/spec/STRATEGIES.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-027 — Library engine: registration, fingerprints, approval, stats, retire, search

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-007, P-018  
**Lock units** `pkg/lib/library`, `tasks/W-027`, `docs/technical/worker/library-engine.md`

**Why.** Every test, template, WAV, k6 script, dataset, verifier and scenario the agent authors should become reusable with provenance, not lost in a branch. Registration, fingerprinting, automatic approval after repeated passes, usage statistics, retirement on repeated failure and semantic search are what make reuse real and measurable.

**What.** Create `pkg/lib/library`: `Register(ctx, run, asset{kind, skillKey, path, name, content|objectKey, provenance})` computing fingerprint sha256 of normalized content (whitespace/EOL normalized for text; raw for binary), upserting qa_test_assets (approval candidate, origin run) and qa_test_asset_versions (version++ when fingerprint changes, supersedes previous), publishing asset.registered; `RecordResult(assetId, status, flaky)` updating stats {uses, passes, fails, flakes, lastUsedAt} (called by S10/S11 for reused assets); rules: auto-approve when an asset passed in `library.autoApproveAfterPasses` (2) later runs and is not flaky; retire after `library.retireAfterFails` (3) consecutive fails (approval retired, reusable false) with a memory known_flakes proposal when flaky; `Approve/Retire/Reinstate` (A-006) with audit; `Search(ctx, project, q{acText, areas[], skillKey, kinds[], status})` → candidates ranked by embedding similarity (qa-embed over name + provenance AC texts + first 2 KB of content) with trigram fallback; `Fingerprint` helper shared with verifiers/datasets; `ForReuse(project, areas, skill, acText)` used by S05 returning approved first then candidates flagged.

**Acceptance criteria**

- **AC-1** [happy] Given S08 authored tests/redis/retention_ac1_test.go, when Register runs, then a qa_test_assets row exists (candidate, kind test, skill redis-inject, provenance runId/ticketRef/stepsRev/acIds [AC-1]) with version 1 and a fingerprint; registering identical content again creates no new version, changed content creates version 2 with supersedes.
- **AC-2** [edge] Given a candidate asset reused and passing in two subsequent runs, when RecordResult is applied, then approval becomes approved automatically and asset.approved was published with actor system.
- **AC-3** [negative] Given an approved asset failing in three consecutive runs, when RecordResult is applied, then approval=retired, reusable=false, and a known_flakes memory proposal exists when any failure was classified flaky.
- **AC-4** [happy] Given Search with acText 'entries older than 30 days are trimmed' and the mock embedder, when run, then the retention asset ranks first with score and matchedOn, and ForReuse returns approved assets before candidates.
- **AC-5** [happy] Given `go test ./pkg/lib/library/...`, when run, then register/version/fingerprint normalization, auto-approve, retire, search ranking and fallback cases pass.

**Technical.** API: none (A-006 exposes) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-027/` · technical `docs/technical/worker/library-engine.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-027/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/library-engine.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [STRATEGIES](FORGEQA/spec/STRATEGIES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-028 — Synthetic datasets engine: schema-driven generation, seeds, versions

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-007, P-018  
**Lock units** `pkg/lib/datasets`, `skills/synthetic-data`, `tasks/W-028`, `docs/technical/worker/synthetic-datasets-engine.md`

**Why.** Tests must never use production PII; they need realistic, deterministic, versioned synthetic data that the plan can name, the authoring worker can load, and reviewers can inspect. Same schema and seed must always produce the same dataset so results are reproducible across passes.

**What.** Create `pkg/lib/datasets`: schema (schemas/dataset.json) with tables[{name, rows, columns[{name, type, generator (uuid|name|email|phone|address|date|datetime|int|float|bool|enum|text|money|lorem|ref:<table.col>|template:'…'|weighted:[…]}], unique?, nullable?, pattern?}], relations (ref generators produce valid FKs), locales; deterministic generation from seed (PCG RNG; faker-like tables embedded), output formats json, csv, sql (INSERT), and fixtures for the skills (db-seed-and-query loads sql; playwright fixtures json); manifest {name, version, schemaHash, seed, rowCounts, fingerprint}; store under evidence prefix `datasets/{name}/v{N}/`; qa_datasets row; `Generate`, `Regenerate(newSeed)`, `Load(ctx, id) reader`; PII guard: generators never read real data; validation refuses column names matching card/ssn/pan unless generator is explicitly a masked test pattern. S06 names datasets in TestPlan.data; S09 records datasets used in artifacts.json. Ship examples/.forge/qa/datasets/orders-baseline.json as the reference schema.

**Acceptance criteria**

- **AC-1** [happy] Given orders-baseline.json schema and seed 42, when Generate runs twice, then both outputs are byte-identical with the same fingerprint, row counts match the schema, every orders.customer_id references an existing customers.id, and the manifest is stored with the object.
- **AC-2** [edge] Given seed 43, when Regenerate runs, then version 2 exists with a different fingerprint and version 1 remains loadable.
- **AC-3** [negative] Given a schema with a column named card_number generator text, when validated, then error pii_column_requires_masked_generator; with generator template 'tok_{{uuid}}' it passes.
- **AC-4** [edge] Given format sql, when Generate runs, then the output is valid Postgres INSERT statements (loaded into compose postgres in an integration test) in FK-safe order.
- **AC-5** [happy] Given `go test ./pkg/lib/datasets/...`, when run, then determinism, generators (table-driven per generator), relations, formats, PII guard and versioning pass.

**Technical.** API: none (A-022 exposes) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-028/` · technical `docs/technical/worker/synthetic-datasets-engine.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-028/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/synthetic-datasets-engine.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [dataset example](examples/.forge/qa/datasets/orders-baseline.json), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-029 — Recording service: Playwright video, desktop ffmpeg capture, WebVTT chapters

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-017  
**Lock units** `pkg/lib/recording`, `skills/screen-recording`, `tasks/W-029`, `docs/technical/worker/recording-service.md`

**Why.** Reviewers in the manual queue want to watch what happened, not read logs: a run-level recording with chapters that jump to each test step and AC. Browser runs record via Playwright; desktop tooling and voice studio runs record the sandbox display; both need chapter markers aligned to step timestamps.

**What.** Create `pkg/lib/recording`: `Session.Start(kind browser|desktop|voice)` — browser: instruct the playwright-ui skill runner to enable `video:on, trace:on` and collect per-test videos, then concatenate into `run.webm` (ffmpeg in the skill image) preserving order; desktop: start `ffmpeg -f x11grab` (or `-f avfoundation`/`gdigrab` when host mode) in the sandbox with a virtual display (Xvfb) at 1280×800 15 fps; voice: mix in/out WAVs into an audio track with a waveform video (ffmpeg showwaves) for replay; `Mark(label, acId, stepId)` records timestamps; `Finish()` writes `chapters.vtt` (WebVTT with cue text 'AC-2 · step 3 · <action>'), uploads run.webm + chapters via evidence.Save, inserts qa_recordings, and links recordings in the bundle; per-test clips referenced from TestResult.evidence. Config recording.enabled (default true for FORGEQA/ui/voice kinds, false otherwise), recording.chapters, max duration 60 min (auto-stop with note). S09 integrates marks at suite/test boundaries and from step ids via `@ac` annotations.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/web-app run with playwright-ui and three tests annotated AC-1..AC-3, when S09 completes, then run.webm exists, chapters.vtt has ≥ 3 cues whose text contains the AC ids and whose timestamps are increasing and within the video duration, and qa_recordings has kind browser with duration_ms > 0.
- **AC-2** [edge] Given kind desktop in the docker sandbox with Xvfb, when a 10 s session runs a window-drawing script, then run.webm is produced (ffprobe shows video stream, duration ≈ 10 s) and the session stops cleanly on Finish.
- **AC-3** [negative] Given recording.enabled=false for the project, when S09 runs a ui suite, then no ffmpeg/video artifacts are produced and the plan notes recording disabled.
- **AC-4** [edge] Given a session exceeding the 60 min cap, when the cap is reached, then recording stops, the artifact is still uploaded, and a note `recording_truncated` is attached.
- **AC-5** [happy] Given `go test -tags integration ./pkg/lib/recording/...`, when run, then browser concat, desktop capture, WebVTT generation (golden), upload/linking and cap cases pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: ffmpeg, Xvfb, Playwright

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-029/` · technical `docs/technical/worker/recording-service.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-029/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/recording-service.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-030 — Observability verifiers: logs, metrics, statistics, traces as evidence

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-017  
**Lock units** `pkg/lib/observe`, `skills/observability-logs-metrics`, `tasks/W-030`, `docs/technical/worker/observability-verifiers.md`

**Why.** Many backend ACs are only observable through logs, metrics or statistics — a retention job logs `removed=1`, a counter increments, a p95 stays under a threshold. The pipeline must query those sources after a test action, store the matched excerpt as evidence and classify a missing observation correctly, so that a logger-service change can be verified without a UI or a SIP call.

**What.** Create `pkg/lib/observe`: `ObservationAdapter` interface with sources `loki` (LogQL over HTTP), `datadog` (logs search + metrics query API), `prometheus` (PromQL instant/range), `stdout` (sandbox process output captured by S09), `file` (log files collected from the sandbox), `otlp-capture` (an in-sandbox OTLP receiver that records spans/metrics emitted by the system under test during the test), `twoway` (STATS/QA/SCORE artifacts, V-005); assertion types `ObservabilityAssertion {kind log|metric|stat|trace, source, query, window{fromMark, toMark}, expect{present|absent|count{op, n}|value{op, v}|percentile{p, op, v}|fields{k: v|regex}}, acId, caseId}`; `Verify(ctx, assertions[]) Observation[]` with correlation by `req_id`/run marker injected into the test action (the observability skill passes `X-Forge-QA-Run: <runId>` header / env), retries within the window (poll up to 30 s), excerpt (≤ 200 lines / 100 samples) stored via evidence and referenced from TestResult.evidence; qa_observations rows; results mapped into junit-style TestResult for S10 (missing observation → failed with hint `observation_missing`; source unreachable → environment classification hint). The `observability-logs-metrics` skill (K-010) authors these assertions from steps; MEMORY `observe` section provides queries and endpoints.

**Acceptance criteria**

- **AC-1** [happy] Given the go-service fixture emitting `logs.retention.trimmed tenant_id=t-default removed=1 req_id=<marker>` to stdout during the test action, when Verify runs a stdout log assertion expecting fields {removed:'1'} within the marks, then matched=true, the excerpt artifact contains that line, and qa_observations has the row.
- **AC-2** [happy] Given a Prometheus fake serving `logger_retention_removed_total` increasing by 1 between marks, when a metric assertion expects count delta ≥ 1, then matched=true; when the delta is 0, then matched=false with observed 0.
- **AC-3** [negative] Given a Loki endpoint returning connection refused, when Verify runs, then the observation is unmatched with hint environment_unreachable (S10 classifies environment, not product).
- **AC-4** [edge] Given the otlp-capture source and the fixture emitting one span per request, when a trace assertion expects a span named `ingest.envelope` with status ok, then it matches; expecting attribute `authorization` present → the assertion is rejected at validation (forbidden attribute).
- **AC-5** [happy] Given `go test -tags integration ./pkg/lib/observe/...`, when run, then every source adapter (with fakes), assertion kinds, windows/polling, excerpt storage and classification hints pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Loki, Datadog, Prometheus, OTLP

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-030/` · technical `docs/technical/worker/observability-verifiers.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-030/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/observability-verifiers.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-031 — Custom verifier tools: manifest, sandboxed run, evidence, registration

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** P-017  
**Lock units** `pkg/lib/verifiers`, `skills/custom-verifier`, `tasks/W-031`, `docs/technical/worker/custom-verifier-tools.md`

**Why.** Some acceptance criteria need a bespoke check — diffing SIP headers, comparing exports, replaying a queue — that no skill covers. The agent may write a small verifier tool under the test tool path with a manifest; the runner executes it in the sandbox with declared inputs and outputs, treats its result as evidence, and the learner turns repeated verifiers into skills.

**What.** Create `pkg/lib/verifiers`: manifest `tests/tools/<name>/verifier.json` (schema verifier-manifest.json: name, version, description, language go|python|node|bash, entry, inputs[{name, kind file|url|env|artifact, required}], outputs[{name, kind junit|json|text, path}], assertions vocabulary, timeoutSeconds, needs{tools[], network[]}); `Load` (validate + fingerprint), `Run(ctx, session, manifest, inputs)` executing entry inside the sandbox with policy checks (network per needs), collecting outputs as evidence (junit preferred; json outputs converted to TestResult via `assert` block in the manifest: [{path, op, expected}] evaluated in Go), timeouts; registration into qa_custom_verifiers (A-022) with approved=false → runs mark results RISK until approved (config verifiers.requireApproval default true); the `custom-verifier` skill (K-012) authors manifests + code with SKILL.md guidance; learner signal: emit `learn.VerifierUsed(manifest, run)` for W-026. Fixture examples/tests/tools/sip-header-diff.

**Acceptance criteria**

- **AC-1** [happy] Given examples/tests/tools/sip-header-diff/verifier.json and its script, when Run executes in the sandbox with the two fixture SIP traces as inputs, then the junit output is collected, TestResult status passed, and the evidence bundle contains the tool's json diff.
- **AC-2** [negative] Given a manifest with needs.network ['example.com'] and the project egress allow-list lacking it, when Run starts, then the sandbox denies the connection and the verifier result is error with reason network_denied (not product fail).
- **AC-3** [edge] Given an unapproved verifier used for AC-2, when S10 computes the verdict, then AC-2 is RISK with reason unapproved_verifier even though the tool passed; after approval (A-022) the next pass yields PASS.
- **AC-4** [edge] Given outputs kind json and an assert block [{path:'$.mismatches', op:'=', expected:0}], when the tool writes {mismatches:2}, then the TestResult is failed with message showing expected 0 got 2.
- **AC-5** [happy] Given `go test -tags integration ./pkg/lib/verifiers/...`, when run, then manifest validation, sandbox execution, output conversion, approval gating, network policy and learner signal cases pass.

**Technical.** API: none (A-022 exposes) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-031/` · technical `docs/technical/worker/custom-verifier-tools.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-031/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/custom-verifier-tools.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [verifier example](examples/tests/tools/sip-header-diff/verifier.json), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## W-032 — Golden-eval framework for stage prompts: fixtures, rubric, determinism, cost

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** P-013, W-005  
**Lock units** `tools/qa-eval`, `evals`, `tasks/W-032`, `docs/technical/worker/golden-eval-framework-stage-prompts.md`

**Why.** The gate, judge, planner, steps writer, analyst and voice writer are prompts; without a repeatable evaluation their quality drifts silently with every edit or model change. A golden-eval harness with fixtures, expected outputs, rubric scoring, determinism checks and cost tracking is how prompt changes get reviewed like code.

**What.** Create `tools/qa-eval` (Go) and `skills/roles/qa/*.md` prompt files with front-matter (name, model logical, schema, version): eval suites under `evals/<stage>/cases/*.json` {input fixture refs, expected (exact fields, sets, or rubric), tolerance}; runner `go run ./tools/qa-eval --stage S02 --provider mock|live` executing the stage's prompt through the model router (mock fixtures by prompt hash for CI; live provider for manual runs with cost cap), scoring: exact-match fields, set overlap (≥ threshold), rubric via qa-judge (for free text) with ≥ score, schema validity, determinism (two runs identical ≥ N/M at temperature 0), latency and cost per case; report JSON + markdown table; thresholds per suite in `evals/thresholds.yaml` (S01 missing-field exact 12/12; S02 ≥ 27/30 verdict agreement and 28/30 determinism; S04 rationale factor citation 100 %; S06 rtm completeness 100 %, steps have action+expected 100 %; S10 classification ≥ 18/20; voice writer template lint 100 %); `make eval` runs with mock provider in CI and fails below thresholds; `make eval-live` optional. Prompt files must embed examples and forbidden behaviours (no production PII, no invented commands, cite evidence).

**Acceptance criteria**

- **AC-1** [happy] Given the S02 suite with 30 cases and the mock provider fixtures, when `make eval` runs, then the report shows verdict agreement ≥ 27/30, determinism ≥ 28/30, schema validity 30/30 and exits 0.
- **AC-2** [negative] Given a prompt edit that lowers S01 exact-match to 10/12 (fixture mutation in a scratch test), when `make eval` runs, then it exits non-zero naming the failing cases and the threshold.
- **AC-3** [edge] Given `--provider live` with a cost cap of $1.00, when the suite would exceed it, then the runner stops, reports partial results and the spent amount, and exits 2.
- **AC-4** [happy] Given every prompt file under skills/roles/qa, when the runner loads them, then front-matter is valid, each names an existing schema, and a test asserts each stage references its prompt by name (no inline prompts in stage code).
- **AC-5** [happy] Given `go test ./tools/qa-eval/...`, when run, then scoring functions (exact, set, rubric, determinism), threshold loading, report rendering and cost cap pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/W-032/` · technical `docs/technical/worker/golden-eval-framework-stage-prompts.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/W-032/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/worker/golden-eval-framework-stage-prompts.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

---

# skills — Skill registry/runtime, built-in skills, images


## K-001 — Skill registry and runtime: manifests, loader, project pins, selftest, Q8 guard

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** P-017  
**Lock units** `pkg/lib/skills`, `skills/README.md`, `schemas/skill`, `tasks/K-001`, `docs/technical/skills/skill-registry-runtime.md`

**Why.** Skills are data: a folder with a manifest, a SKILL.md and templates. The runtime must load and validate every folder, expose the platform catalog and per-project enabled set, render templates for authoring, execute with the declared runner and image, verify evidence rules, run self-tests, clone a base pack on project create and guarantee that disabled or non-applicable skills are never pulled into a run.

**What.** Create `pkg/lib/skills`: `Registry.Load(dirs...)` parsing `skills/*/skill.yaml` (schema schemas/skill.json — every field in FORGEQA/spec/SKILLS.md), refusing duplicate keys, unknown runners, missing SKILL.md sections (When to use · Setup · Pattern · What to assert · Anti-patterns · Example), and computing `source_digest`; sync to qa_skills (bundled origin) at worker/api boot; `ForProject(ctx, projectID)` = catalog ∩ qa_project_skills enabled at pinned version (cache 30 s, invalidated by skill.changed); `CloneBasePack(projectID, keys)` used by A-001; `Runtime.Author(ctx, skill, case, target lang) AuthoringMaterial{skillMd, templatesRendered[], examples[], outputPaths[], mcpTools[], memorySections[]}` rendering `templates/*.tmpl` with Go text/template and case data; `Runtime.Execute(ctx, session, skill, params) SuiteResult` running `execution.command` (with `{{targets}}`, `{{envUrl}}`, `{{outDir}}` substitutions) in the sandbox image, enforcing timeout/parallelism, collecting `evidenceRules.required` (missing → ErrEvidenceMissing) and optional artifacts; `Runtime.SelfTest(ctx, skill)` running `selfTest.command` against `selfTest.fixture` in the sandbox; `InstallImported(zip|git) / InstallExperimental(projectID, zipKey)` (validate, write to `skills-imported/<project>/<key>/` volume, qa_skills row origin imported|learned, project-scoped); `Deprecate`. Q8 guard: `Runtime.Execute` refuses a skill not in ForProject or whose `proves` do not intersect the run's applicable kinds (ErrNotApplicable) and logs it as an integrity note. Template helpers: acName, snake, pascal, goPackageFor(path). Ship skills/README.md authoring guide.

**Acceptance criteria**

- **AC-1** [happy] Given the skills/ directory with the built-in folders (K-002…K-012) and FORGEQA/spec/skills/redis-inject, when Registry.Load runs, then every manifest validates, qa_skills is synced with keys/versions/digests, and a duplicate key in a scratch folder makes Load fail naming both paths.
- **AC-2** [negative] Given a skill.yaml with runner 'magic' or a SKILL.md missing the 'Anti-patterns' section, when Load runs, then it fails with the JSON pointer / section name and the skill is not registered.
- **AC-3** [happy] Given redis-inject templates and a case for AC-1 in Go, when Runtime.Author runs, then redis_inject_test.go.tmpl is rendered with the AC name (`TestRedis_AC1_…`), outputPaths are the go globs, and SKILL.md text is returned.
- **AC-4** [negative] Given a run whose applicable kinds are {unit, integration, observability} (logger fixture), when Runtime.Execute is asked to run playwright-ui or twoway-voice-e2e, then ErrNotApplicable is returned before any sandbox starts (Fake sandbox records zero Start calls) — Q8.
- **AC-5** [edge] Given Runtime.Execute for gotest-unit whose command produced no junit.xml, when it finishes, then ErrEvidenceMissing with the missing rule name; with junit present and optional coverage missing, then success with a warning.
- **AC-6** [happy] Given `go test -tags integration ./pkg/lib/skills/...`, when run, then load/validate/sync/ForProject/clone/author/execute/selftest/install/deprecate/Q8 cases pass; `forge-qa skills selftest redis-inject` (via the runtime) passes against fixtures/qa/go-service.

**Technical.** API: none (A-005 exposes) · Migration: uses qa_skills/qa_project_skills; imported skills volume path QA_SKILLS_IMPORTED_DIR · Idempotency: n/a · Config keys: QA_SKILLS_DIR, QA_SKILLS_IMPORTED_DIR · Vendors: —

**Implementer notes.** Bundled skills are embedded in the images (COPY skills/ /opt/forge-qa/skills) and also readable from the repo in dev. Imported/learned skills live on a persistent volume and in the object store (zip) for redundancy. Never execute a skill whose digest differs from the catalog row (tamper check).

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-001/` · technical `docs/technical/skills/skill-registry-runtime.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-001/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/skill-registry-runtime.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [example skill](FORGEQA/spec/skills/redis-inject/skill.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## K-002 — Unit framework skills: gotest-unit, vitest-unit, pytest-unit, junit-unit

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** K-001, K-013, P-014  
**Lock units** `skills/gotest-unit`, `skills/vitest-unit`, `skills/pytest-unit`, `skills/junit-unit`, `fixtures/qa/java-service`, `tasks/K-002`, `docs/technical/skills/unit-framework-skills.md`, `docs/user/skills/unit-framework-skills.md`

**Why.** Unit and integration tests in the project's own framework are always considered and are the cheapest proof. Each framework needs a skill that teaches naming after ACs, annotation, coverage on changed lines and junit output, and a runner configuration that the execution stage can drive identically across Go, TypeScript, Python and Java.

**What.** Create four skill folders per FORGEQA/spec/SKILLS.md: `gotest-unit` (runner gotest; command `go test ./... -run '{{targets}}' -json -coverprofile=cover.out` piped through gotestsum to junit; templates `*_test.go.tmpl` with table-driven pattern and `// @ac AC-n` comments; coverage mapped from coverprofile), `vitest-unit` (runner vitest; `vitest run --reporter=junit --coverage`; templates `*.test.ts.tmpl`; supports jest fallback when jest.config exists), `pytest-unit` (runner pytest; `pytest -q --junitxml … --cov --cov-report=xml`; templates `test_*.py.tmpl`; conftest fixture pattern), `junit-unit` (runner junit; Maven surefire or Gradle test with junit XML; templates `*Test.java.tmpl`). Each SKILL.md: when to use, setup (how to find the test command from MEMORY test_commands), pattern (one test per AC named `Test<Area>_AC<n>_<slug>` / `it('AC-n …')` / `def test_ac<n>_…`), what to assert (observable output, not internals), anti-patterns (sleep, network, shared state, skips), example per language; `evidenceRules.required: [junit]`, optional [coverage]; `selftest` against the matching fixture (go-service, web-app, python-service, and a tiny Java fixture added under fixtures/qa/java-service). Images `images/skill-go`, `skill-node`, `skill-python`, `skill-java` (K-013) are referenced.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/go-service and a case for AC-1, when Runtime.Author(gotest-unit) then Execute runs, then a file matching `**/*_test.go` is rendered with `// @ac AC-1`, junit.xml and cover.out are collected, and coverage on changed lines is computed.
- **AC-2** [happy] Given fixtures/qa/web-app and fixtures/qa/python-service, when Execute runs vitest-unit and pytest-unit respectively, then junit reports are produced and parsed into TestResult with the AC ids recovered from test names.
- **AC-3** [negative] Given a rendered template where the model left `it.skip(`, when integrity (W-018) runs, then test_removed(kind skipped) fails — and SKILL.md's Anti-patterns section explicitly forbids it (asserted by a doc test).
- **AC-4** [edge] Given a Java fixture with Gradle, when junit-unit Execute runs, then `gradle test` output XML under build/test-results is collected; with Maven, surefire reports are collected (detection by build file).
- **AC-5** [happy] Given `forge-qa skills selftest gotest-unit|vitest-unit|pytest-unit|junit-unit`, when run in CI, then all four self-tests pass and `go test ./skills/...` (manifest + SKILL.md section tests) passes.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: gotestsum, Vitest, pytest, JUnit/Gradle/Maven

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-002/` · technical `docs/technical/skills/unit-framework-skills.md` · user `docs/user/skills/unit-framework-skills.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-002/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/unit-framework-skills.md` (how it works) and the user page `docs/user/skills/unit-framework-skills.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## K-003 — playwright-ui skill: video/trace/HAR, axe and visual hooks, Playwright MCP

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** K-001, K-013, W-029  
**Lock units** `skills/playwright-ui`, `tasks/K-003`, `docs/technical/skills/playwright-ui-skill.md`, `docs/user/skills/playwright-ui-skill.md`

**Why.** UI changes are proven by driving the real browser with video and traces as evidence. The skill must teach robust selectors and per-AC specs, capture video/trace/HAR by default, hook accessibility and visual checks, and give the authoring worker the Playwright MCP so it can explore the running app instead of guessing selectors.

**What.** Create `skills/playwright-ui`: manifest proves [ui, a11y, visual], runner playwright, image skill-ui (Playwright browsers pinned), command `npx playwright test --reporter=junit,html --project={{browser}}` with a generated `playwright.qa.config.ts` enabling `video:'on', trace:'on', screenshot:'only-on-failure'`, HAR when config ui.har, baseURL from the environment, storageState from a login fixture named in MEMORY; templates `spec.ts.tmpl` (one test per AC titled `AC-n: …`, page-object light pattern, `test.step` per English step so recordings get chapters), `a11y.fixture.ts.tmpl` (axe-core scan per page under test; serious/critical count exported to `a11y.json`), `visual.fixture.ts.tmpl` (Lost Pixel snapshot hook when lostpixel-visual enabled); SKILL.md: selector strategy (roles/test-ids, never nth-child), waiting (auto-wait, no waitForTimeout), data (synthetic-data fixtures), evidence (video/trace/HAR names), anti-patterns; `mcpTools: [playwright-mcp]`; evidenceRules required [junit, video, trace], optional [har, a11y, screenshots]; selftest on fixtures/qa/web-app (3 routes) including one deliberately failing test when FIXTURE_BUG=1 to prove failure evidence.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/web-app and cases for AC-1..AC-3, when Author then Execute run, then three specs titled 'AC-n: …' exist, junit.xml, per-test video (.webm) and trace.zip artifacts are collected, and test.step names appear in the trace.
- **AC-2** [negative] Given FIXTURE_BUG=1 (a11y violation on /settings), when the a11y hook runs, then a11y.json reports ≥ 1 serious violation and the S10 gate a11ySerious fails; without the flag, zero.
- **AC-3** [edge] Given ui.har=true, when Execute runs, then a .har file per test is collected and referenced in the suite artifacts; with false, none.
- **AC-4** [negative] Given a rendered spec containing `page.waitForTimeout(5000)`, when integrity anti_patterns runs, then it fails (> 2 s), matching the SKILL.md rule.
- **AC-5** [happy] Given `forge-qa skills selftest playwright-ui` and `go test ./skills/playwright-ui/...`, when run, then the self-test passes on web-app (headless chromium) and the manifest/SKILL.md tests pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Playwright, axe-core, Playwright MCP

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-003/` · technical `docs/technical/skills/playwright-ui-skill.md` · user `docs/user/skills/playwright-ui-skill.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-003/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/playwright-ui-skill.md` (how it works) and the user page `docs/user/skills/playwright-ui-skill.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## K-004 — API request skills: playwright-api and python-api-pytest with schema validation

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** K-001, K-013  
**Lock units** `skills/playwright-api`, `skills/python-api-pytest`, `tasks/K-004`, `docs/technical/skills/api-request-skills.md`, `docs/user/skills/api-request-skills.md`

**Why.** Most backend ACs are observable through HTTP: a request with concrete data returns a status and body that must match the contract. These skills author request tests validated against the OpenAPI schema so a passing test proves both behaviour and contract, in TypeScript or Python depending on the project.

**What.** Create `skills/playwright-api` (runner playwright, `@playwright/test` request context; templates `api.spec.ts.tmpl` with per-AC tests, auth from environment secret refs injected as files, response schema validation via ajv against the discovered OpenAPI operation, negative cases with 4xx bodies, idempotency replays) and `skills/python-api-pytest` (runner pytest; httpx + `openapi-core`/`jsonschema` validation; templates `test_api_ac.py.tmpl`, conftest with base_url and auth fixtures). SKILL.md for both: how to find the operation in the ImpactSet/CodeBrief, concrete data (synthetic datasets), asserting on status + body fields + headers + side effects (pair with observability skill), error envelope checks, anti-patterns (asserting only status 200, hard-coded ids). evidenceRules required [junit], optional [http-log (redacted request/response log)]. Redaction: the http-log artifact must mask Authorization and secret fields. Selftest on fixtures/qa/api-service (TS) and fixtures/qa/python-service (Python).

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/api-service with openapi.yaml and a case for AC-2 (GET /v1/orders/{id} 200 shape), when Author then Execute run playwright-api, then the spec validates the response against the operation schema, junit shows the AC test passed, and the http-log artifact contains the request with Authorization masked.
- **AC-2** [negative] Given FIXTURE_BUG=1 (api-service removes a required field), when the same test runs, then the schema validation assertion fails with the missing property path in the message (classified product by S10).
- **AC-3** [happy] Given fixtures/qa/python-service, when python-api-pytest Author then Execute run for a negative AC (POST invalid body → 422), then the test asserts status 422 and the error envelope and passes.
- **AC-4** [edge] Given an operation absent from the OpenAPI document, when Author runs, then SKILL.md guidance leads to a test without schema validation plus a `contract_gap` note recorded in the authoring result (asserted in the template output).
- **AC-5** [happy] Given `forge-qa skills selftest playwright-api|python-api-pytest` and `go test ./skills/...`, when run, then both self-tests pass and manifest tests pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Playwright, ajv, httpx, openapi-core

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-004/` · technical `docs/technical/skills/api-request-skills.md` · user `docs/user/skills/api-request-skills.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-004/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/api-request-skills.md` (how it works) and the user page `docs/user/skills/api-request-skills.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## K-005 — API contract skills: openapi-schemathesis, spectral-oasdiff, pact-contract

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** K-001, K-013  
**Lock units** `skills/openapi-schemathesis`, `skills/spectral-oasdiff`, `skills/pact-contract`, `tasks/K-005`, `docs/technical/skills/api-contract-skills.md`, `docs/user/skills/api-contract-skills.md`

**Why.** Contracts break silently: a removed field, a changed enum, a lint error in the spec, a provider drifting from consumer expectations. These skills fuzz the live API against its OpenAPI document, lint and diff the spec for breaking changes, and verify Pact contracts so S10 can block breaking changes without an approval label.

**What.** Create `skills/openapi-schemathesis` (runner schemathesis; command `schemathesis run {{specUrl}} --base-url {{envUrl}} --checks all --stateful=links --max-response-time … --junit-xml … --report` time-boxed by thresholds.apiFuzzMinutes (10); auth header from secret ref; SKILL.md on scoping to impacted operations via `--include-path`, seeding, flakiness of stateful links; evidenceRules [junit, report]), `skills/spectral-oasdiff` (runner spectral+oasdiff; `spectral lint` with the project ruleset (default `spectral:oas` + custom rules for error envelope and pagination) → json report with errors count; `oasdiff breaking base.yaml head.yaml -f json` → breaking list; both converted into TestResult entries `spectral: <rule>` and `oasdiff: <change>`; SKILL.md on what counts as breaking and the `api:breaking-approved` label; evidenceRules [spectral-report, oasdiff-report]), `skills/pact-contract` (runner pact; consumer tests via pact-js/pact-go templates, provider verification against the env with `pact-provider-verifier` or pact-go; broker optional via connector; SKILL.md on when contract tests apply (consumer tests exist or integration named); evidenceRules [junit, pact-json]). Gates feed: spectralErrors, apiBreaking. Selftest on fixtures/qa/api-service (with bug branch producing a breaking change and a lint error).

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/api-service running and its openapi.yaml, when openapi-schemathesis Execute runs scoped to /v1/orders*, then junit and the report artifact exist, the run finishes within the time box, and no 5xx checks fail on the good branch.
- **AC-2** [negative] Given FIXTURE_BUG=1 removing a required response property, when spectral-oasdiff Execute runs against base and head specs, then the oasdiff report lists the breaking change, a TestResult 'oasdiff: response property removed' is failed, and S10's apiBreaking gate would block.
- **AC-3** [edge] Given the spec violates the custom error-envelope rule, when spectral runs, then the report has 1 error and the TestResult 'spectral: qa-error-envelope' is failed; fixing the spec yields 0.
- **AC-4** [happy] Given the api-service consumer pact fixture, when pact-contract Execute runs provider verification against the fixture, then junit shows the interactions verified and pact-json is collected.
- **AC-5** [happy] Given `forge-qa skills selftest openapi-schemathesis|spectral-oasdiff|pact-contract` and `go test ./skills/...`, when run, then all pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Schemathesis, Spectral, oasdiff, Pact

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-005/` · technical `docs/technical/skills/api-contract-skills.md` · user `docs/user/skills/api-contract-skills.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-005/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/api-contract-skills.md` (how it works) and the user page `docs/user/skills/api-contract-skills.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## K-006 — k6-perf skill: thresholds from NFR ACs, scripts, summary JSON, load guardrails

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** K-001, K-013  
**Lock units** `skills/k6-perf`, `tasks/K-006`, `docs/technical/skills/k6-perf-skill.md`, `docs/user/skills/k6-perf-skill.md`

**Why.** Non-functional ACs with numbers — p95 latency, error rate, RPS — need a load tool whose thresholds are derived from the AC text so the pass/fail is objective, and guardrails so that load is never generated against an environment that does not allow it.

**What.** Create `skills/k6-perf`: manifest proves [perf], runner k6, image skill-k6, costClass medium, requires env capability `load` and environment allow_load=true; templates `scenario.k6.js.tmpl` (scenarios from steps: VUs/duration/ramp from the NFR or defaults 10 VU × 60 s; `thresholds` object generated from parsed NFR ACs: `http_req_duration: ['p(95)<300']`, `http_req_failed: ['rate<0.01']`, `http_reqs: ['rate>50']`; tags per AC; auth from secret refs; data from synthetic datasets); command `k6 run --summary-export summary.json --out json=metrics.json {{script}}`; converter summary.json → TestResult per threshold (`k6: <metric> <expr>`) with observed values; SKILL.md: parsing NFR text (units, percentiles), warm-up, think time, never load against shared staging without allow_load, cap VUs by config perf.maxVus (default 50), anti-patterns (asserting only avg); evidenceRules required [summary-json], optional [metrics-json]. Selftest on fixtures/qa/api-service with allow_load=true in its environment.

**Acceptance criteria**

- **AC-1** [happy] Given NFR-1 'p95 latency of GET /v1/orders under 300 ms at 50 RPS' and an environment with allow_load=true, when Author then Execute run, then the generated script has thresholds p(95)<300 and rate>50, summary.json is collected, and TestResults per threshold carry observed values.
- **AC-2** [negative] Given the same case on an environment with allow_load=false, when the matrix is built (W-019), then the suite is skipped reason load_not_allowed and no k6 process starts (sandbox fake asserts).
- **AC-3** [edge] Given an NFR without a percentile ('latency under 200 ms'), when parsed, then the threshold defaults to p(95) with a note `percentile_assumed` recorded on the case.
- **AC-4** [negative] Given a script requesting 500 VUs and perf.maxVus 50, when Author renders, then VUs are capped at 50 and a warning is recorded.
- **AC-5** [happy] Given `forge-qa skills selftest k6-perf` and `go test ./skills/k6-perf/...`, when run, then the self-test (short 10 s run) and the NFR parser tests (table of 15 phrasings) pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: k6

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-006/` · technical `docs/technical/skills/k6-perf-skill.md` · user `docs/user/skills/k6-perf-skill.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-006/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/k6-perf-skill.md` (how it works) and the user page `docs/user/skills/k6-perf-skill.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## K-007 — Security skills: zap-baseline scan and sast-pack (semgrep, gitleaks, trivy)

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** K-001, K-013  
**Lock units** `skills/zap-baseline`, `skills/sast-pack`, `tasks/K-007`, `docs/technical/skills/security-skills.md`, `docs/user/skills/security-skills.md`

**Why.** Security ACs and the securityHigh gate need evidence: a passive scan of the running environment for common web weaknesses and static analysis of the changed code for vulnerable patterns, leaked secrets and vulnerable dependencies. Findings are evidence and gates, not tests to game.

**What.** Create `skills/zap-baseline` (runner zap; image skill-zap (owasp/zap2docker-stable pinned); command `zap-baseline.py -t {{envUrl}} -J zap.json -r zap.html -m {{minutes}}` with context/auth script from templates when the environment has credentials; converter → TestResult per alert (`zap: <alert>` failed when risk High, warning for Medium) and gate zapHigh; SKILL.md scoping, false-positive handling via `zap-rules.tsv` in the project test path; evidenceRules [zap-json, zap-html]) and `skills/sast-pack` (runner custom; `semgrep --config p/default --json` on changed paths, `gitleaks detect --no-git -s <workspace> --report-format json`, `trivy fs --scanners vuln,secret --format json <workspace>`; converter → TestResults grouped by tool and severity; gate securityHigh counts High/Critical from all three; SKILL.md on triage notes in the plan and never suppressing findings in tests; evidenceRules [semgrep-json, gitleaks-json, trivy-json]). Both costClass low/medium; applicability from W-011 security rules. Selftest on fixtures/qa/api-service with a planted low-severity semgrep finding on the bug branch.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/api-service running, when zap-baseline Execute runs for 2 minutes, then zap.json and zap.html are collected and TestResults exist per alert with risk levels; no High on the good branch.
- **AC-2** [negative] Given FIXTURE_BUG=1 plants `eval(req.body.x)` in api-service, when sast-pack Execute runs, then semgrep reports the finding, the TestResult is failed with severity High and S10's securityHigh gate fails.
- **AC-3** [edge] Given a planted fake AWS key in a fixture file, when gitleaks runs inside sast-pack, then the finding is reported with the file and line but the secret value is redacted in the artifact and logs.
- **AC-4** [edge] Given a zap-rules.tsv marking alert 10021 as IGNORE, when the converter runs, then that alert is excluded and noted as suppressed_by_rules in the suite summary.
- **AC-5** [happy] Given `forge-qa skills selftest zap-baseline|sast-pack` and `go test ./skills/...`, when run, then both pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: OWASP ZAP, Semgrep, gitleaks, Trivy

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-007/` · technical `docs/technical/skills/security-skills.md` · user `docs/user/skills/security-skills.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-007/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/security-skills.md` (how it works) and the user page `docs/user/skills/security-skills.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## K-008 — Accessibility and visual skills: axe-a11y and lostpixel-visual baselines

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** K-001, K-013  
**Lock units** `skills/axe-a11y`, `skills/lostpixel-visual`, `tasks/K-008`, `docs/technical/skills/accessibility-visual-skills.md`, `docs/user/skills/accessibility-visual-skills.md`

**Why.** UI tickets carry accessibility requirements (WCAG 2.2 AA) and visual baselines; the gate a11ySerious=0 and visual regression need dedicated skills that can run without a full Playwright authoring pass — scanning routes from the plan and comparing screenshots against a per-project baseline bucket.

**What.** Create `skills/axe-a11y` (runner axe; image skill-ui; command runs a small Playwright script `axe-sweep.ts` over routes from the plan with axe-core, optional auth storageState; output `a11y.json` (violations with impact, selector, help URL) and junit (one TestResult per route: failed when serious/critical > 0); SKILL.md: route selection from ImpactSet.uiRoutes, dynamic states, known false positives via `axe-config.json` in the test path; evidenceRules [a11y-json, junit]) and `skills/lostpixel-visual` (runner lostpixel; Lost Pixel in `--mode update|check` with baselines stored in the object store under `qa/{tenant}/{project}/visual/baseline/`; screenshots per route/state; diff images as evidence; first run creates baseline (RISK note baseline_created); SKILL.md thresholds (`threshold: 0.01`), masking dynamic regions via `lostpixel.config.ts` template, baseline approval via library approve; evidenceRules [visual-report, diffs]). Gates: a11ySerious; visual diffs > threshold → RISK unless approved (`visual_baseline_change` approval kind → add to approvals kinds). Selftest on fixtures/qa/web-app.

**Acceptance criteria**

- **AC-1** [happy] Given web-app routes /, /settings, /orders, when axe-a11y Execute runs, then a11y.json has one entry per route and junit has three TestResults; on the good branch all pass.
- **AC-2** [negative] Given FIXTURE_BUG=1 (missing form label on /settings), when axe-a11y runs, then the /settings TestResult fails with a serious violation and the gate a11ySerious fails.
- **AC-3** [edge] Given no baseline exists, when lostpixel-visual runs, then screenshots become the baseline in the object store, the suite passes with note baseline_created, and the AC is RISK until a human approves the baseline.
- **AC-4** [edge] Given a baseline and a CSS change shifting a button by 20 px, when lostpixel-visual runs in check mode, then a diff image is produced, the TestResult fails, and an approval kind visual_baseline_change is requested.
- **AC-5** [happy] Given `forge-qa skills selftest axe-a11y|lostpixel-visual` and `go test ./skills/...`, when run, then both pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: axe-core, Lost Pixel, Playwright

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-008/` · technical `docs/technical/skills/accessibility-visual-skills.md` · user `docs/user/skills/accessibility-visual-skills.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-008/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/accessibility-visual-skills.md` (how it works) and the user page `docs/user/skills/accessibility-visual-skills.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## K-009 — promptfoo-ai skill: eval suites for AI features with judge and dataset inputs

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** K-001, K-013  
**Lock units** `skills/promptfoo-ai`, `tasks/K-009`, `docs/technical/skills/promptfoo-ai-skill.md`, `docs/user/skills/promptfoo-ai-skill.md`

**Why.** Products with model-driven features need behavioural evals, not unit tests: given prompts and inputs, outputs must satisfy assertions or a judge rubric within cost and latency bounds. The skill lets the pipeline author and run promptfoo suites as evidence when a ticket touches prompts, models or evals.

**What.** Create `skills/promptfoo-ai`: manifest proves [ai], runner promptfoo, image skill-node; templates `promptfooconfig.yaml.tmpl` (providers pointed at the project's model endpoint through the qa model proxy so calls are ledgered and keys never leak; prompts from the repo's prompt files named in the CodeBrief; tests from steps with `assert` types contains/icontains/regex/json-schema/llm-rubric/cost/latency; datasets from synthetic-data), command `promptfoo eval -c … -o results.json --no-cache`; converter results.json → TestResult per test with score and rubric reasoning as evidence; SKILL.md: when applicable (evals/ dir, prompt files, AC mentions model/prompt/answer quality), writing rubrics with concrete pass criteria, guarding PII in test inputs, cost caps (perf.maxEvalCostUsd default 2), determinism notes; evidenceRules [results-json]. Selftest with a tiny prompt fixture under fixtures/qa/api-service/evals using the mock provider.

**Acceptance criteria**

- **AC-1** [happy] Given a ticket touching prompts/summarize.md with an AC 'summary mentions the order id and stays under 40 words', when Author then Execute run with the mock provider, then a promptfoo config with contains and javascript-length assertions is rendered, results.json is collected and TestResults per test exist.
- **AC-2** [negative] Given a rubric assertion the mock judge scores 2/5 with threshold 4, when converted, then the TestResult is failed with the rubric reasoning attached as evidence.
- **AC-3** [edge] Given the eval would exceed perf.maxEvalCostUsd, when Execute starts, then it is refused with reason eval_cost_cap and the AC is RISK.
- **AC-4** [negative] Given a test input containing an email address pattern, when Author validates the config, then it fails with pii_in_eval_input unless the value comes from a synthetic dataset.
- **AC-5** [happy] Given `forge-qa skills selftest promptfoo-ai` and `go test ./skills/promptfoo-ai/...`, when run, then both pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: promptfoo

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-009/` · technical `docs/technical/skills/promptfoo-ai-skill.md` · user `docs/user/skills/promptfoo-ai-skill.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-009/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/promptfoo-ai-skill.md` (how it works) and the user page `docs/user/skills/promptfoo-ai-skill.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## K-010 — observability-logs-metrics skill: author observation assertions from steps

**Layer** backend · **Priority** Highest · **Wave** 5 · **Blocked by** K-001, W-030  
**Lock units** `skills/observability-logs-metrics`, `tasks/K-010`, `docs/technical/skills/observability-logs-metrics-skill.md`, `docs/user/skills/observability-logs-metrics-skill.md`

**Why.** Backend behaviour that is only visible in logs, metrics or statistics — the logger service is the canonical case — needs a skill that turns English expected results into observation assertions, correlates them with the test action through a run marker, and produces evidence excerpts. It is the skill that makes Q8 possible without a browser.

**What.** Create `skills/observability-logs-metrics`: manifest proves [observability], runner custom (executes `pkg/lib/observe.Verify` via the worker, not a container), requires env capability one of [logs, metrics, stdout]; templates `observations.yaml.tmpl` producing ObservabilityAssertion[] (W-030) from steps: log presence with fields, metric deltas, percentiles, absence checks (never logs PII), plus the action to trigger (an HTTP call, a bus publish via http-webhook-inject, a CLI command) with marker injection (`X-Forge-QA-Run` header or env `FORGE_QA_RUN`); SKILL.md: finding log names/fields from the ticket's Logging and Metrics blocks and CodeBrief, choosing the source from MEMORY observe (Loki/Datadog/Prometheus/stdout), windowing with marks, asserting absence of forbidden fields (neverLog list from the ticket), anti-patterns (asserting on free text without fields, unbounded windows); evidenceRules [observations-json, excerpts]. Pairs with gotest-unit/redis-inject for the action. Selftest on fixtures/qa/logger-service (stdout source) asserting the retention event fields.

**Acceptance criteria**

- **AC-1** [happy] Given the hos-77 ticket Logging block (event logs.retention.trimmed fields tenant_id, removed, policy_source, req_id) and a step 'run the trim', when Author renders observations.yaml, then it contains a log assertion for that event with those fields and an absence assertion for raw utterance text, and the action carries the run marker.
- **AC-2** [happy] Given fixtures/qa/logger-service running with stdout capture, when Execute runs, then observations.json shows matched=true for the event and the excerpt artifact holds the matching line.
- **AC-3** [negative] Given the fixture's bug branch emits removed=0 policy_source missing, when Execute runs, then the fields assertion is unmatched and S10 classifies product (source reachable, observation contradicts AC).
- **AC-4** [edge] Given the Metrics block names logger_retention_removed_total and MEMORY observe has a Prometheus URL, when Author renders, then a metric delta assertion targets that name with source prometheus.
- **AC-5** [happy] Given `forge-qa skills selftest observability-logs-metrics` and `go test ./skills/...`, when run, then both pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-010/` · technical `docs/technical/skills/observability-logs-metrics-skill.md` · user `docs/user/skills/observability-logs-metrics-skill.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-010/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/observability-logs-metrics-skill.md` (how it works) and the user page `docs/user/skills/observability-logs-metrics-skill.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## K-011 — Injector skills: redis, kafka, http-webhook inject and db-seed-and-query

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** K-001, K-013, W-028  
**Lock units** `skills/redis-inject`, `skills/kafka-inject`, `skills/http-webhook-inject`, `skills/db-seed-and-query`, `tasks/K-011`, `docs/technical/skills/injector-skills.md`, `docs/user/skills/injector-skills.md`

**Why.** Backend services react to inputs that are not HTTP requests: stream entries, Kafka messages, inbound webhooks, database state. Proving such ACs requires skills that inject synthetic inputs with correlation ids, run the code path and assert on the observable effect — pairing with observability and unit skills.

**What.** Create four skills: `redis-inject` (canonical example already in FORGEQA/spec/skills; port into skills/ with Go/Python/TS templates: Testcontainers or compose Redis, XADD/publish/SET with `req_id`, poll ≤ 10 s for effect, malformed-entry negative case, retention/TTL case), `kafka-inject` (Testcontainers Kafka/Redpanda; produce with headers incl. run marker; consumer-group offsets and DLQ assertions; schema registry optional), `http-webhook-inject` (runner http: fire signed inbound webhooks at the service under test from `webhooks.yaml.tmpl` with HMAC helpers, replay/dedupe cases, assert side effects via observability or DB), `db-seed-and-query` (runner custom: load synthetic dataset SQL (W-028) into the test database in a transaction/schema per test, run the action, assert rows via parameterized queries defined in `queries.yaml.tmpl`; never against production connection strings — refuses URLs not in environments). Each SKILL.md has when/setup/pattern/assert/anti-patterns/example; evidenceRules [junit] (+ logs); requires env capabilities [docker, redis|kafka|db]; selftests on fixtures/qa/go-service (redis + db), a tiny kafka fixture added to go-service compose (redpanda), and api-service for webhooks.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/go-service and an AC about stream retention, when redis-inject Author then Execute run, then the rendered test injects entries with req_id, polls for the consumer effect, and junit passes; the negative malformed-entry case emits the degraded signal.
- **AC-2** [happy] Given the redpanda fixture and an AC 'messages with invalid schema go to the DLQ', when kafka-inject runs, then the test produces one valid and one invalid message and asserts one DLQ record with the marker header.
- **AC-3** [edge] Given api-service's webhook endpoint, when http-webhook-inject fires a correctly signed and a badly signed payload, then the tests assert 202 and 401 respectively and the replayed delivery id yields 200 duplicate.
- **AC-4** [negative] Given db-seed-and-query configured with a connection string not present in qa_environments, when Execute starts, then it refuses with reason unknown_database (never touches it).
- **AC-5** [happy] Given `forge-qa skills selftest redis-inject|kafka-inject|http-webhook-inject|db-seed-and-query` and `go test ./skills/...`, when run, then all pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Testcontainers, Redis, Redpanda/Kafka

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-011/` · technical `docs/technical/skills/injector-skills.md` · user `docs/user/skills/injector-skills.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-011/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/injector-skills.md` (how it works) and the user page `docs/user/skills/injector-skills.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [redis-inject example](FORGEQA/spec/skills/redis-inject/skill.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## K-012 — Utility skills: cli-golden, synthetic-data, recording, manual, custom-verifier

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** K-001, W-028, W-029, W-031  
**Lock units** `skills/cli-golden`, `skills/manual`, `skills/custom-verifier/authoring`, `skills/synthetic-data/authoring`, `skills/screen-recording/authoring`, `tasks/K-012`, `docs/technical/skills/utility-skills.md`, `docs/user/skills/utility-skills.md`

**Why.** Several capabilities are exposed to the planner as skills so selection stays uniform: golden tests for CLIs, dataset generation as a plan step, run recording, human-executed steps, and project-specific verifier tools. Without skill wrappers these would be special cases in stage code, which the platform locks forbid.

**What.** Create `skills/cli-golden` (runner cli: run the binary with args from steps, compare stdout/stderr/exit code to golden files under the test path with normalization rules (timestamps, ids), `--update-golden` forbidden in runs; templates `cli_golden_test.go.tmpl`/`test_cli.py.tmpl`), `skills/synthetic-data` (runner custom: invokes pkg/lib/datasets to generate/refresh datasets named in the plan; outputs manifest as evidence; never runs against production), `skills/screen-recording` (runner custom: starts/stops pkg/lib/recording sessions around FORGEQA/ui/voice suites and emits chapters; selected automatically when ui or voice kinds apply and recording.enabled), `skills/manual` (runner none: emits steps for humans; execution marks the case `manual_pending`; evidence arrives through Manual QA uploads; S10 treats pending manual cases as RISK until reviewed), `skills/custom-verifier` (runner custom: authoring guidance to write `tests/tools/<name>/verifier.json` + code per W-031; execution via pkg/lib/verifiers; unapproved → RISK). Each with SKILL.md, manifest, examples and selftests (cli-golden on fixtures/qa/go-service `cmd/tool`; custom-verifier on examples/tests/tools/sip-header-diff).

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/go-service's CLI and an AC on `tool --version` output, when cli-golden Author then Execute run, then a golden file exists under the test path, the test normalizes the timestamp and passes; changing the output makes it fail with a unified diff in the message.
- **AC-2** [happy] Given a plan naming dataset orders-baseline, when synthetic-data Execute runs, then the dataset manifest is in artifacts.json and TestPlan.data references the object key.
- **AC-3** [edge] Given a plan with two manual steps for AC-4, when S09 runs, then the manual skill marks AC-4 cases manual_pending, S10 sets AC-4 RISK with reason manual_pending, and after the manual review marks AC-4 pass the re-render shows it accepted.
- **AC-4** [negative] Given a rendered cli-golden test that passes `--update-golden`, when integrity snapshots check runs, then it fails (golden update forbidden in runs).
- **AC-5** [happy] Given `forge-qa skills selftest cli-golden|synthetic-data|screen-recording|custom-verifier` and `go test ./skills/...`, when run, then all pass (manual has a manifest-only test).

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-012/` · technical `docs/technical/skills/utility-skills.md` · user `docs/user/skills/utility-skills.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-012/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/utility-skills.md` (how it works) and the user page `docs/user/skills/utility-skills.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## K-013 — Skill images: Dockerfiles per family, pinned digests, CI build and scan

**Layer** backend · **Priority** High · **Wave** 2 · **Blocked by** P-002  
**Lock units** `images/skill-go`, `images/skill-node`, `images/skill-ui`, `images/skill-python`, `images/skill-java`, `images/skill-k6`, `images/skill-zap`, `images/skill-sast`, `images/skill-voice`, `versions.yaml`, `tasks/K-013`, `docs/technical/skills/skill-images.md`

**Why.** Skills execute in sandbox images that must contain exactly the pinned tools — Go, Node/Playwright browsers, Python, Java, k6, ZAP, ffmpeg/Xvfb, twoway, mutation tools — be reproducible, non-root, scanned for vulnerabilities and referenced by digest so a run today and a run in six months behave the same.

**What.** Create `images/skill-go` (golang 1.23, gotestsum, gremlins, oasdiff, rg, git), `images/skill-node` (node 20, pnpm, vitest, promptfoo, Stryker, spectral, ajv), `images/skill-ui` (Playwright with chromium+firefox+webkit, axe-core, Lost Pixel, ffmpeg, Xvfb, Playwright MCP), `images/skill-python` (python 3.12, pytest, httpx, mutmut, schemathesis), `images/skill-java` (temurin 21, gradle, maven), `images/skill-k6`, `images/skill-zap` (based on owasp/zap2docker-stable), `images/skill-sast` (semgrep, gitleaks, trivy), `images/skill-voice` (twoway binary from the ADDI build or the voice-mock, sox/ffmpeg for WAV, gotestsum), plus `images/qa-worker` additions (oasdiff, rg, tree-sitter grammars) — all multi-stage, non-root uid 10001, read-only rootfs compatible, `/workspace` and `/tmp` writable, labels org.opencontainers.*; `versions.yaml` holds every image tag AND digest and every tool version; `make images` builds with buildx, `make images-push` pushes to the registry (Bitbucket/GHCR), `scripts/pin-digests.sh` rewrites versions.yaml with resolved digests; CI job builds changed images on PR, runs `trivy image` (fail on Critical), and a smoke test per image (`tool --version` for each tool listed). Skill manifests reference images by name; the runtime resolves name → digest from versions.yaml at run time and refuses unpinned images in prod.

**Acceptance criteria**

- **AC-1** [happy] Given `make images`, when run, then all ten images build, each runs as uid 10001, and the smoke test prints every tool version listed for that image in versions.yaml.
- **AC-2** [negative] Given a manifest referencing an image not present in versions.yaml, when the runtime resolves it with QA_ENV=prod, then it refuses with reason unpinned_image; in dev it warns.
- **AC-3** [edge] Given `scripts/pin-digests.sh` after a push, when run, then versions.yaml contains sha256 digests for every image and a test asserts no image entry lacks a digest.
- **AC-4** [negative] Given trivy finds a Critical CVE in a base layer (simulated with a known-vulnerable test image), when the CI image job runs, then it fails naming the CVE.
- **AC-5** [happy] Given `go test ./images/...` (Go smoke harness) and the CI job, when run, then per-image smoke tests and the versions.yaml consistency test pass.

**NFRs**

- **NFR-1** Each skill image ≤ 2.5 GiB compressed (skill-ui ≤ 3.5 GiB).

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Docker buildx, Trivy

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/K-013/` · technical `docs/technical/skills/skill-images.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/K-013/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/skills/skill-images.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SKILLS](FORGEQA/spec/SKILLS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

---

# voice — Voice: scenario, TTS, WAV, twoway, replay, promotion


## V-001 — Voice scenario schema and writer: multi-language turns, expectations, routes

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-018  
**Lock units** `pkg/lib/voice/scenario`, `skills/roles/qa/voice-scenario`, `tasks/V-001`, `docs/technical/voice/voice-scenario-schema-writer.md`, `docs/user/voice/voice-scenario-schema-writer.md`

**Why.** Voice-to-voice validation starts from a scenario: who says what, in which language, with which pauses, DTMF and overlaps, and what must be true afterwards in the transcript, stats, QA and score artifacts. The writer must produce scenarios from ACs and steps that compile cleanly and pick a route whose features match, or say why it cannot.

**What.** Create `pkg/lib/voice/scenario`: Go types + `schemas/voice-scenario.json` per VOICE-TWOWAY.md (turns[{party caller|agent, lang, text, ssml?, voice?, startMs?, gapMs, dtmf?, overlap?}], expectations[{source, location, op, expected, acId, tolerance?}], agentAssertions[{kind wer|chrf|judge|timing|trend, target, threshold}], audio{sampleRate 8000, channels{caller L, agent R}, codec pcmu|pcm16, leadInMs, hangupOffsetMs}); `Validate` (party alternation warnings, language codes BCP-47, DTMF digits, overlap requires startMs, expectation ops per source vocabulary); `Writer.Write(ctx, ticket, steps for voice cases, brief, memory voice section, routes) []VoiceScenario` using qa-voice-writer (prompt `skills/roles/qa/S06-voice-scenario.md`, schema) — one scenario per voice case, turns derived from the English steps, languages from the ticket (e.g. ES caller ↔ EN agent), expectations from expected results mapped to artifact sources (TRANSCRIPT text contains alternates for ASR robustness, STATS counts, QA features, SCORE thresholds), route selected by required features/languages from the catalog (V-005) with `routeReason`; when no route fits → scenario status `needs_route` with a generated route request payload; persist qa_voice_scenarios (status draft). Golden-eval suite (W-032) for the writer.

**Acceptance criteria**

- **AC-1** [happy] Given the hos-42 voice ticket (ES caller refund, EN agent, translation) and its steps, when Writer runs with the mock model, then one scenario per voice case exists with alternating caller/agent turns in es/en, expectations referencing TRANSCRIPT/STATS/SCORE with acIds, route 12345-deepl with routeReason mentioning translation+es, and it validates against the schema.
- **AC-2** [negative] Given a scenario with an overlap turn lacking startMs or a DTMF string containing 'X', when Validate runs, then errors name the turn index and field.
- **AC-3** [edge] Given a ticket requiring feature empathy_scoring that no route offers, when Writer runs, then the scenario is status needs_route with routeRequest {features, languages} and no compile is attempted.
- **AC-4** [edge] Given an expected result 'agent says the refund amount 49.99', when the writer maps it, then the TRANSCRIPT expectation uses ContainsAnyI with alternates ('49.99|forty-nine ninety-nine|49,99') rather than equality (asserted by the lint in V-004 and the writer test).
- **AC-5** [happy] Given `go test ./pkg/lib/voice/scenario/...` and the voice-writer eval suite, when run, then schema/validate/writer/route selection/needs_route cases pass and the eval meets its threshold.

**Technical.** API: none (A-018 exposes) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/qa/voice-mock (fake twoway binary + disk bucket) and FORGEQA/e2e-spec/examples artifacts/templates. Synthetic TTS text only; no recorded customer audio, no production transcripts.

**Docs.** tasks `tasks/V-001/` · technical `docs/technical/voice/voice-scenario-schema-writer.md` · user `docs/user/voice/voice-scenario-schema-writer.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/V-001/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/voice/voice-scenario-schema-writer.md` (how it works) and the user page `docs/user/voice/voice-scenario-schema-writer.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [VOICE-TWOWAY](FORGEQA/spec/VOICE-TWOWAY.md), [scenario example](examples/.forge/qa/voice/scenarios/translation-refund-es-en.json), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## V-002 — TTS adapters: Google, Deepgram, Azure and mock with caching and voice selection

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-018  
**Lock units** `pkg/lib/voice/tts`, `pkg/lib/voice/audio`, `tasks/V-002`, `docs/technical/voice/tts-adapters.md`

**Why.** Scenario turns become speech through a TTS vendor chosen per project and per language; the adapters must share one interface, select voices per language and party, cache synthesized clips by content hash to control cost, and never leak vendor keys — with a mock that generates deterministic tones so the pipeline runs in CI without vendor spend.

**What.** Create `pkg/lib/voice/tts`: interface `Synthesizer.Synthesize(ctx, req{Text, SSML?, Lang, Voice?, Party}) (Clip{PCM16 mono 16 kHz or vendor rate, SampleRate, DurationMs, Vendor, Voice}, error)`; adapters `google` (Text-to-Speech v1, LINEAR16, voice by lang with defaults per party e.g. es-ES-Neural2-A caller / en-US-Neural2-D agent), `deepgram` (Aura), `azure` (Speech SDK REST, SSML), `mock` (deterministic DTMF-free tone sequence + optional espeak-ng when present, duration ∝ text length) — credentials via vault refs (QA_TTS_*_REF); voice catalog `voices.yaml` (lang → {caller, agent} defaults, overridable in voice config); cache in the object store keyed by sha256(vendor|voice|lang|text|ssml) under `qa/{tenant}/{project}/voice/tts-cache/`; resampling to 8 kHz via `pkg/lib/voice/audio.Resample` (soxr-quality windowed sinc in Go or ffmpeg fallback); retries on 429/5xx; ledger entries kind tts with characters and cost from `voices.yaml` pricing; prohibited: logging text at info (debug only, redacted).

**Acceptance criteria**

- **AC-1** [happy] Given the mock synthesizer, when Synthesize({Text:'hola, quiero un reembolso', Lang:'es-ES', Party:caller}) runs twice, then the second call is a cache hit (store recorded one Put) and both clips have identical bytes and DurationMs > 0.
- **AC-2** [happy] Given the google adapter against an httptest fake returning LINEAR16 at 24 kHz, when Synthesize runs, then the clip is resampled to 8 kHz mono with duration preserved within 1 % and the ledger has a tts entry with character count.
- **AC-3** [negative] Given the vendor returns 429 twice then 200, when Synthesize runs with a fake clock, then it retries with backoff and succeeds; after 4 consecutive 429 it fails ErrRateLimited.
- **AC-4** [edge] Given lang 'fr-CA' with no entry in voices.yaml, when a voice is selected, then it falls back to the 'fr' default and records `voice_fallback` in the clip metadata.
- **AC-5** [happy] Given `go test ./pkg/lib/voice/tts/...`, when run, then adapters (with fakes), cache, resample accuracy, voice selection, retries and leak test (no text or key in logs) pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: QA_TTS_GOOGLE_CREDS_REF, QA_TTS_DEEPGRAM_KEY_REF, QA_TTS_AZURE_KEY_REF · Vendors: Google Cloud Text-to-Speech, Deepgram Aura, Azure Speech

**Environment.** local-compose — fixtures/qa/voice-mock (fake twoway binary + disk bucket) and FORGEQA/e2e-spec/examples artifacts/templates. Synthetic TTS text only; no recorded customer audio, no production transcripts.

**Docs.** tasks `tasks/V-002/` · technical `docs/technical/voice/tts-adapters.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/V-002/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/voice/tts-adapters.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [VOICE-TWOWAY](FORGEQA/spec/VOICE-TWOWAY.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## V-003 — WAV authoring for twoway: stereo 8 kHz, channel mapping, μ-law, DTMF, lead-in

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-018  
**Lock units** `pkg/lib/voice/mixer`, `tasks/V-003`, `docs/technical/voice/wav-authoring-twoway.md`

**Why.** twoway plays one WAV where each channel is a party; timing, packet alignment, codec round-trip, DTMF tones and the lead-in for call setup and the route greeting decide whether the call behaves like a real conversation. Getting the WAV wrong makes every downstream assertion meaningless.

**What.** Create `pkg/lib/voice/mixer`: `Build(ctx, scenario, clips map[turnIdx]Clip) (WAV{Bytes, DurationMs, Packets, ChannelMap}, Timeline[]{turnIdx, party, startMs, endMs, dtmf})`: stereo 16-bit PCM 8 kHz; party→channel from scenario.audio.channels (default caller=L, agent=R — the mapping is a project setting recorded in MEMORY voice once confirmed); turns placed sequentially with gapMs (default 600 ms), explicit startMs, and overlaps when `overlap:true` (mixed additively with clipping guard); turn starts aligned to 20 ms packet boundaries (160 samples); lead-in silence of `leadInMs` (default from route greetingLeadInMs or 3000) before the first caller turn; μ-law encode→decode round trip when codec pcmu to match telephony quality; inband DTMF per turn `dtmf` digits generated as dual-tone 100 ms on / 100 ms off at −6 dBFS on that party's channel (RFC 2833 mode configurable later — flag only); optional hangupOffsetMs trailing silence; loudness normalization to −20 dBFS RMS per channel; computes `audioLength` (seconds) and `audioPackets` (ceil(samples/160)) for the template; writes `test_files/<name>.wav` naming and stores via evidence. Also `Analyze(wav)` (channel RMS, silence map, detected DTMF via Goertzel) used by tests and the studio.

**Acceptance criteria**

- **AC-1** [happy] Given a 4-turn ES/EN scenario with clips from the mock TTS, when Build runs, then the WAV is 2-channel 16-bit 8000 Hz, caller turns have energy only on L and agent turns only on R (Analyze RMS), each turn start is a multiple of 20 ms, and audioPackets = ceil(totalSamples/160).
- **AC-2** [happy] Given a turn with dtmf '12#', when Build runs, then Analyze detects the digits 1,2,# in order on the caller channel within that turn's window and nowhere else.
- **AC-3** [edge] Given codec pcmu, when Build runs, then samples pass through μ-law encode/decode (verified by quantization signature) and the timeline is unchanged; with pcm16, no quantization.
- **AC-4** [edge] Given leadInMs 3000 and an overlap turn at startMs 12000, when Build runs, then the first caller sample occurs at ≥ 3000 ms and the overlap region contains energy on both channels without clipping (peak < 0 dBFS).
- **AC-5** [happy] Given `go test ./pkg/lib/voice/mixer/...`, when run, then channel mapping, alignment, DTMF generation/detection, μ-law, lead-in, overlap, normalization and golden WAV header tests pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/qa/voice-mock (fake twoway binary + disk bucket) and FORGEQA/e2e-spec/examples artifacts/templates. Synthetic TTS text only; no recorded customer audio, no production transcripts.

**Docs.** tasks `tasks/V-003/` · technical `docs/technical/voice/wav-authoring-twoway.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/V-003/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/voice/wav-authoring-twoway.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [VOICE-TWOWAY](FORGEQA/spec/VOICE-TWOWAY.md), [twoway SCRIPTING](FORGEQA/e2e-spec/SCRIPTING.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## V-004 — twoway template compiler and linter with the extensible artifact registry

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-018  
**Lock units** `pkg/lib/voice/twoway/compile`, `tasks/V-004`, `docs/technical/voice/twoway-template-compiler-linter-extensible.md`

**Why.** twoway evaluates a JSON template with a fixed DSL over the TRANSCRIPT, STATS, QA and SCORE artifacts; expectations written by the agent must compile into valid tests, obey the DSL's limits (no numeric !=, valueType rules, iteration semantics) and be robust to ASR variance. New ADDI outputs must be addable as registry entries without code changes.

**What.** Create `pkg/lib/voice/twoway/compile`: `Compile(scenario, wav meta, registry) (Template, LintReport)` producing `{name, description, audioFilename, audioLength, audioPackets, tests[{name, source, location, valueType, operation, expected}], forge{scenarioId, runId, acMap}}` mirroring `FORGEQA/e2e-spec/template.go`; location syntax support (dot paths, `[i]`, `[]` iterate any-match/none-may-match, map keys `sessions[<call-id>]`, `{APP.TransactionID|ServerCID|ClientCID}` substitution); operation vocabulary per valueType (ISNULL/NOTNULL; numeric = < > <= >= Range("min,max"); string = != Contains NotContains ContainsI NotContainsI ContainsAnyI("a|b|c") RegexMatch; bool =); linter rules (errors): unique test names, valueType required except ISNULL/NOTNULL, **no numeric !=** (rewrite hint to Range or two tests), STATS/QA/SCORE required objects → route must enable qa_scoring/translation_scoring (warn when unknown), locations must exist in the registry's `wellKnownPaths` or match a sample artifact (warn otherwise), ASR-sensitive TRANSCRIPT text with `=` → error suggesting ContainsAnyI with alternates, numbers with punctuation asserted as contiguous strings; registry (`qa_voice_artifact_sources`, seeded TRANSCRIPT/STATS/QA/SCORE from VOICE-TWOWAY.md with field maps and well-known paths; adding a row e.g. `<tid>_empathy.json` makes source EMPATHY compilable immediately); `unexpressible` expectations (no source can carry them) produce a report entry and an 'add output to E2E' request text. `Decompile(template)` for importing existing templates from FORGEQA/e2e-spec/examples.

**Acceptance criteria**

- **AC-1** [happy] Given the translation-refund scenario, when Compile runs, then the template matches examples/twoway/translation-refund-es-en.compiled.json (golden, ignoring run ids), audioLength/audioPackets equal the mixer's values, and every test has a unique name and a valueType where required.
- **AC-2** [negative] Given an expectation {source STATS, location 'legs', valueType int, operation '!=', expected '3'}, when linted, then error no_numeric_not_equal with the hint; given a TRANSCRIPT text expectation with operation '=', then error asr_equality.
- **AC-3** [edge] Given a new registry row {source EMPATHY, objectSuffix _empathy.json, wellKnownPaths ['analysis.empathy.score']}, when a scenario expects analysis.empathy.score ≥ 4, then Compile emits a test with source EMPATHY without any code change (table-driven test adds the row at runtime).
- **AC-4** [edge] Given an expectation 'agent whispers' that maps to no registered source, when Compile runs, then the report lists it as unexpressible with a generated 'add output to E2E' request and the template excludes it.
- **AC-5** [happy] Given every template under FORGEQA/e2e-spec/examples/templates, when Decompile then Compile round-trips, then the output is semantically equal (tests set equality) and passes lint; `go test ./pkg/lib/voice/twoway/compile/...` passes.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/qa/voice-mock (fake twoway binary + disk bucket) and FORGEQA/e2e-spec/examples artifacts/templates. Synthetic TTS text only; no recorded customer audio, no production transcripts.

**Docs.** tasks `tasks/V-004/` · technical `docs/technical/voice/twoway-template-compiler-linter-extensible.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/V-004/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/voice/twoway-template-compiler-linter-extensible.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [VOICE-TWOWAY](FORGEQA/spec/VOICE-TWOWAY.md), [template.go](FORGEQA/e2e-spec/template.go), [compiled example](examples/twoway/translation-refund-es-en.compiled.json), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## V-005 — twoway driver: route catalog, invocation, ports, bucket artifacts, ingestion

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-018, K-013  
**Lock units** `pkg/lib/voice/twoway/driver`, `images/skill-voice`, `tasks/V-005`, `docs/technical/voice/twoway-driver.md`

**Why.** Running a voice case means invoking the ADDI twoway CLI with the right route, WAV and template, on a free port with a unique output prefix, waiting for the bucket artifacts, and reading back JUnit, stdout ids and the four (or more) artifact objects. The route catalog decides which behaviour is under test and whether a call costs vendor money.

**What.** Create `pkg/lib/voice/twoway/driver` and route catalog (`qa_voice_routes`, seeded from examples/.forge/qa/voice.yaml routes[] with features, languages, vendors, requiredSecrets, enabledIn, costClass, greetingLeadInMs): `Select(features, languages, env)` → route or ErrNoRoute (→ route request); `Run(ctx, session, RunSpec{route, wavKey, templateKey, bucket, listenBind, portRange, outPrefix, timeout 480 s})`: copies WAV + template into the sandbox (image skill-voice with the twoway binary at QA_TWOWAY_BIN or the fixture voice-mock), picks a free port from voice.portRange, executes `gotestsum --junitfile <dir>/e2e-report-<name>.xml --raw-command -- ./twoway -gotest -listen <bind>:<port> -out output_<name> -dest <route.dest> -wav <path> -bucket <bucket> -template <name>.json` with cwd AutomatedSIP/twoway (or the mock), captures stdout (parses TransactionID, ServerCID, ClientCID), waits for completion, downloads the artifacts from the bucket (`-bucket disk` → local dir; GCS name → ADC/objstore) for every registered source (`<tid><objectSuffix>`), stores everything as evidence (in.wav, out recording, junit, artifacts, stdout), parses JUnit into native results (`Have:`/`Expected:` extracted), returns TwowayRunResult {ids, nativeResults[], artifacts{source→key}, missing[], classificationHint}; missing required artifact / no callback / SIP failure → hint environment; parallel calls use distinct ports and prefixes; cost class high requires `--allow-costly` or approval (W-023 costly_skill). Staging vs local: `route.enabledIn` and environment decide; X-ADDI-Tenant header passthrough when the route says so.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/voice-mock as QA_TWOWAY_BIN with bucket disk and the compiled translation-refund template + WAV, when Run executes, then junit exists with native results parsed, stdout ids are captured, TRANSCRIPT/STATS/QA/SCORE artifacts are stored as evidence, and the result has no missing sources.
- **AC-2** [negative] Given the mock configured to omit `_score.json`, when Run finishes, then missing=[SCORE], classificationHint=environment with the hint 'route must enable qa_scoring/translation_scoring', and no native result is marked passed for SCORE tests.
- **AC-3** [edge] Given two runs started concurrently, when both execute, then they use different -listen ports and -out prefixes (asserted from the recorded argv) and their artifacts do not collide.
- **AC-4** [edge] Given a route with costClass high and QA_ALLOW_COSTLY_SKILLS=false without an approval, when Run is requested, then it returns ErrApprovalRequired and the approvals fake received kind costly_skill; with approval recorded, it proceeds.
- **AC-5** [negative] Given the required features {translation, es} and a catalog lacking any es-capable route, when Select runs, then ErrNoRoute with a rendered route request (dest suggestion, features, languages).
- **AC-6** [happy] Given `go test -tags integration ./pkg/lib/voice/twoway/driver/...`, when run, then catalog seeding/select, invocation argv golden, port allocation, artifact download, junit parsing, missing-source hints and costly gating pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: QA_TWOWAY_BIN, QA_TWOWAY_BUCKET, QA_ALLOW_COSTLY_SKILLS · Vendors: ADDI twoway, gotestsum, GCS (bucket mode)

**Environment.** local-compose — fixtures/qa/voice-mock (fake twoway binary + disk bucket) and FORGEQA/e2e-spec/examples artifacts/templates. Synthetic TTS text only; no recorded customer audio, no production transcripts.

**Docs.** tasks `tasks/V-005/` · technical `docs/technical/voice/twoway-driver.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/V-005/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/voice/twoway-driver.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [VOICE-TWOWAY](FORGEQA/spec/VOICE-TWOWAY.md), [RUNNING](FORGEQA/e2e-spec/RUNNING.md), [SUITE](FORGEQA/e2e-spec/SUITE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## V-006 — Agent-side voice assertions: WER, chrF/judge, timing, trends; merged result

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-018  
**Lock units** `pkg/lib/voice/assert`, `tasks/V-006`, `docs/technical/voice/agent-side-voice-assertions.md`

**Why.** twoway's native tests prove structure; quality needs agent-side measures on the same artifacts — word error rate against the scripted text, translation adequacy via chrF or a judge, turn timing, and trends across passes — merged into one result with per-AC mapping so S10 can gate on werMax and judgeMin and classify correctly.

**What.** Create `pkg/lib/voice/assert`: normalize artifacts (party from `participant`/`is_agent`, relMs from timestamps vs answer time) into Observations; assertions from scenario.agentAssertions: `wer` (Levenshtein over normalized tokens between scripted caller/agent text and TRANSCRIPT text per turn and overall; threshold voice.werMax 0.15), `chrf` (character n-gram F-score for translated text vs expected translation), `judge` (qa-judge rubric 1–5 on translation adequacy/intent preservation with the transcript pairs; threshold voice.judgeMin 4; cost-capped), `timing` (tts_ttfa_ms, e2e_latency_ms, dead_air_time from STATS/QA against thresholds), `trend` (compare to the last N passes of the same scenario: WER drift > 0.05 or latency p95 drift > 20 % → RISK note); merge with native results into `VoiceRunResult {scenarioId, route, ids, native[], agent[], perAc[{acId, status, evidence[]}], gates[], classification}`; classification: artifacts present + assertion failed → product; missing artifacts/no callback → environment; feeds S10 gates voice.werMax/judgeMin and the verdict's voiceReport.

**Acceptance criteria**

- **AC-1** [happy] Given the sample TRANSCRIPT (FORGEQA/e2e-spec/examples/artifacts/sample_transcript.json) and a scenario whose scripted text matches it, when wer runs, then WER ≤ 0.05 per turn and overall; introducing two substituted words in the script raises the turn WER accordingly (exact expected value asserted).
- **AC-2** [happy] Given the mock judge returning 5 for adequate pairs and 2 for a mistranslation fixture, when judge runs with judgeMin 4, then the first passes and the second fails with the rubric reasoning attached.
- **AC-3** [edge] Given STATS with tts_ttfa_ms 900 and a timing assertion ≤ 700 ms, when evaluated, then it fails with observed 900; given e2e_latency_ms within threshold, it passes.
- **AC-4** [edge] Given three prior passes with WER 0.04/0.05/0.04 and a current 0.12, when trend runs, then a RISK note `wer_drift` is produced with the values; within drift limits, no note.
- **AC-5** [happy] Given `go test ./pkg/lib/voice/assert/...`, when run, then normalization, WER/chrF exactness, judge (mock), timing, trend, merge and classification cases pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/qa/voice-mock (fake twoway binary + disk bucket) and FORGEQA/e2e-spec/examples artifacts/templates. Synthetic TTS text only; no recorded customer audio, no production transcripts.

**Docs.** tasks `tasks/V-006/` · technical `docs/technical/voice/agent-side-voice-assertions.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/V-006/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/voice/agent-side-voice-assertions.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [VOICE-TWOWAY](FORGEQA/spec/VOICE-TWOWAY.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## V-007 — Voice replay: two-column transcript HTML, timeline, audio, twoway-native results

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-018  
**Lock units** `pkg/lib/voice/replay`, `templates/voice/replay.html.tmpl`, `templates/voice/summary.md.tmpl`, `tasks/V-007`, `docs/technical/voice/voice-replay.md`, `docs/user/voice/voice-replay.md`

**Why.** Reviewers must be able to listen to the call and read what each side said, what was translated, what twoway asserted natively and what the agent measured — in one page attached as evidence and embedded in the console. Without replay a voice RISK is unexplainable to a human.

**What.** Create `pkg/lib/voice/replay`: `Render(result VoiceRunResult, artifacts, wavIn, wavOut) HTML` (Go template `templates/voice/replay.html.tmpl`, self-contained CSS, strict CSP, no external assets): header (scenario, route, ids, verdict per AC), audio player for input WAV and the twoway `-out` recording with channel toggles, a timeline (turns with party, language, start/end, DTMF markers, overlaps) synced to the player, a two-column transcript (caller | agent) showing scripted text, ASR text, translated text with per-turn WER and quality flags, a 'twoway native' column with each template test (name, location, op, expected, Have:) and status, an agent assertions table, STATS/QA/SCORE summaries (latencies, dead air, scores with rationale), and links to the raw artifacts; JSON `replay.json` alongside for the console's React viewer; stored via evidence `voice/replay.html`; GET /v1/voice/scenarios/{id}/replay (A-018) serves the latest. Also a compact markdown summary for the Jira comment (`templates/voice/summary.md.tmpl`).

**Acceptance criteria**

- **AC-1** [happy] Given a VoiceRunResult from the voice-mock run, when Render runs, then the HTML contains the two-column transcript with every turn, per-turn WER, the native results table with Have/Expected, the agent assertions table, and both audio elements referencing signed artifact URLs; it passes an HTML validator and has no inline script without nonce.
- **AC-2** [edge] Given a scenario with an overlap and a DTMF turn, when rendered, then the timeline shows the overlap region and DTMF markers with correct timestamps (golden JSON of replay.json).
- **AC-3** [negative] Given missing SCORE artifact, when rendered, then the SCORE panel shows 'not produced — enable qa_scoring on route <dest>' rather than an empty table, and the classification banner says environment.
- **AC-4** [happy] Given the markdown summary template, when rendered for a passing and a failing run, then the goldens match and the failing one lists the failed assertions with acIds.
- **AC-5** [happy] Given `go test ./pkg/lib/voice/replay/...`, when run, then HTML golden (normalized), replay.json golden, CSP header, missing-artifact rendering and markdown summary tests pass.

**Technical.** API: none (A-018 serves) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/qa/voice-mock (fake twoway binary + disk bucket) and FORGEQA/e2e-spec/examples artifacts/templates. Synthetic TTS text only; no recorded customer audio, no production transcripts.

**Docs.** tasks `tasks/V-007/` · technical `docs/technical/voice/voice-replay.md` · user `docs/user/voice/voice-replay.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/V-007/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/voice/voice-replay.md` (how it works) and the user page `docs/user/voice/voice-replay.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [VOICE-TWOWAY](FORGEQA/spec/VOICE-TWOWAY.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## V-008 — twoway-voice-e2e skill and S06/S08/S09/S10 stage integration

**Layer** backend · **Priority** Highest · **Wave** 6 · **Blocked by** P-014, P-017, V-001, V-002, V-003, V-004, V-005, V-006, V-007, W-014, W-017, W-019, K-001  
**Lock units** `skills/twoway-voice-e2e`, `pkg/lib/stages/s06plan`, `pkg/lib/stages/s08author`, `pkg/lib/stages/s09execute`, `fixtures/qa/voice-mock`, `tasks/V-008`, `docs/technical/voice/twoway-voice-e2e-skill-s06.md`

**Why.** Voice becomes a skill like any other: applicable only when the engine says so, selected by strategy, authored by compiling scenarios into WAV and template, executed through the driver, judged by the assertion engine and gated by S10. The fixture voice-mock must let the whole path run in CI without SIP, TTS spend or a real ADDI server.

**What.** Create `skills/twoway-voice-e2e` (manifest: proves [voice], runner twoway, image skill-voice, costClass high, requires env capability sip (or `voice-mock` for fixtures), requires.secrets from route, outputPaths for promotion (`AutomatedSIP/twoway/**.json`, `test_files/**.wav`, `CICD_Testing/**`, `e2e/SUITE.md`), evidenceRules required [junit, transcript, stats], optional [qa, score, recording, replay], mcpTools none, memorySections [voice, environments]; SKILL.md: when voice applies, writing scenarios from steps, ASR-robust expectations, route selection, DTMF/overlap usage, cost awareness, never editing XServer/**, anti-patterns) and wire the stages: S06 — for voice cases call V-001 Writer and attach scenarios to cases (`voiceScenarioId`); S08 — 'authoring' for voice = TTS (V-002) + mixer (V-003) + compile (V-004) with lint errors failing integrity; assets registered (template + WAV) as library candidates; S09 — driver Run (V-005) per scenario then assert (V-006) and replay (V-007), suite results mapped to TestResults per AC; S10 — gates voice.werMax/judgeMin, classification from the driver hint; fixture: fixtures/qa/voice-mock exposes env capability voice-mock and a `voice.yaml` with a mock route `12345-deepl` enabled locally; the hos-42 fixture ticket runs end to end. Applicability guard: with the skill disabled or voice not applicable nothing here executes (Q8).

**Acceptance criteria**

- **AC-1** [happy] Given the hos-42 fixture ticket, twoway-voice-e2e enabled, voice applicable and the voice-mock environment, when the pipeline runs S06–S11, then a scenario is written, TTS(mock)+WAV+template are produced and registered as candidate assets, the driver runs the mock, native and agent results are merged, replay.html exists, per-AC statuses are set, and the Jira render includes the voice summary.
- **AC-2** [negative] Given the hos-77 logger ticket on the same project, when the pipeline runs, then no voice scenario, WAV, template or driver invocation exists (Q8) and the plan states 'voice: not applicable — no voice surfaces'.
- **AC-3** [negative] Given a scenario whose compile lint has an error (numeric !=), when S08 runs, then integrity fails with the lint rule, no driver run happens, and the AC is RISK with the lint message.
- **AC-4** [edge] Given the mock omits STATS, when S09/S10 run, then the voice suite is error classified environment, the AC is RISK (not FAIL) and the hint about qa_scoring appears in the verdict notes.
- **AC-5** [happy] Given `forge-qa skills selftest twoway-voice-e2e` and `go test -tags integration ./skills/twoway-voice-e2e/... ./pkg/lib/stages/... -run Voice`, when run, then the self-test and the stage integration tests pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/qa/voice-mock (fake twoway binary + disk bucket) and FORGEQA/e2e-spec/examples artifacts/templates. Synthetic TTS text only; no recorded customer audio, no production transcripts.

**Docs.** tasks `tasks/V-008/` · technical `docs/technical/voice/twoway-voice-e2e-skill-s06.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/V-008/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/voice/twoway-voice-e2e-skill-s06.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [VOICE-TWOWAY](FORGEQA/spec/VOICE-TWOWAY.md), [SKILLS](FORGEQA/spec/SKILLS.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## V-009 — Suite promotion PR into the ADDI repo and route requests for missing routes

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** V-004, C-006  
**Lock units** `pkg/lib/voice/promote`, `templates/voice/route-request.md.tmpl`, `templates/voice/suite-row.md.tmpl`, `tasks/V-009`, `docs/technical/voice/suite-promotion-pr-into-addi.md`

**Why.** Accepted voice scenarios should join the product's own E2E suite so they run on every ADDI change, and scenarios that need a route or flag the server lacks must produce a precise request for the dev team instead of a vague failure. Promotion must touch only the allowed test paths of the ADDI repository.

**What.** Create `pkg/lib/voice/promote`: `Promote(ctx, scenarioId)` (A-018 route; approver) → in the ADDI repo (SCM connector named in voice config `promotion.repo`) open a PR on branch `qa/voice/<scenario>` adding the template under `AutomatedSIP/twoway/<name>.json`, the WAV under `test_files/<name>.wav`, a backgrounded gotestsum block with a free port and `wait $PIDn || FAIL=1` appended to `CICD_Testing/run_e2e_tests.sh` (mirrored into `runtest_parallel.sh`), catalog rows appended to `e2e/SUITE.md` and `CICD_Testing/E2E_TESTS.md` (template `templates/voice/suite-row.md.tmpl`); every path validated against the ADDI write allowlist (exactly those paths; `XServer/**` never); commit trailers; PR body with scenario summary and replay link; qa_voice_scenarios.status promoted with prUrl; library asset marked approved on merge (webhook). `RouteRequest(ctx, scenario)`: render `templates/voice/route-request.md.tmpl` {dest user suggestion, features, flags (qa_scoring, translation_scoring, vendor flags), languages, reason, example template} → approvals kind route_request (W-023) + notifier; verdict RISK note until a route with those features appears in the catalog (then a memory voice entry records it).

**Acceptance criteria**

- **AC-1** [happy] Given an accepted scenario, when Promote runs with the fake SCM, then the PR contains exactly five file changes (template, WAV, run_e2e_tests.sh, runtest_parallel.sh, SUITE.md + E2E_TESTS.md rows) with the gotestsum block using an unused port, and the scenario status is promoted with prUrl.
- **AC-2** [negative] Given a promotion that would write under XServer/, when path validation runs, then ErrOutsideAllowlist naming the path and no branch is created.
- **AC-3** [edge] Given run_e2e_tests.sh already contains a block for the same template name, when Promote runs, then the block is replaced in place (idempotent) rather than duplicated.
- **AC-4** [happy] Given a scenario status needs_route, when RouteRequest runs, then an approval kind route_request exists with the rendered markdown listing dest, features, flags and languages, the notifier fake got the message, and the verdict note references the request id.
- **AC-5** [happy] Given `go test ./pkg/lib/voice/promote/...`, when run, then file set golden, allowlist, idempotent block replacement, status update and route request rendering pass.

**Technical.** API: none (A-018 exposes) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/qa/voice-mock (fake twoway binary + disk bucket) and FORGEQA/e2e-spec/examples artifacts/templates. Synthetic TTS text only; no recorded customer audio, no production transcripts.

**Docs.** tasks `tasks/V-009/` · technical `docs/technical/voice/suite-promotion-pr-into-addi.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/V-009/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/voice/suite-promotion-pr-into-addi.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [VOICE-TWOWAY](FORGEQA/spec/VOICE-TWOWAY.md), [run_e2e_tests.sh](FORGEQA/e2e-spec/run_e2e_tests.sh), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

---

# connectors — Connectors, poller, notifications, repo, reports


## C-001 — Connector framework: tracker/SCM interfaces, registry, probe, recorded HTTP

**Layer** backend · **Priority** Highest · **Wave** 3 · **Blocked by** P-005, P-007, P-018  
**Lock units** `pkg/lib/connectors`, `pkg/lib/connectors/testutil`, `tasks/C-001`, `docs/technical/connectors/connector-framework.md`

**Why.** Jira, Bitbucket, GitHub, GitLab and local repositories must look identical to the pipeline: the same TrackerAdapter and ScmAdapter methods, resolved per project from qa_connectors with secret refs, probeable from the console, testable with recorded HTTP and replaceable by a logging no-op for ticketless runs. Forge later supplies its own implementations behind the same interfaces.

**What.** Create `pkg/lib/connectors`: interfaces `TrackerAdapter{GetIssue(key) (RawIssue); UpsertComment(key, marker, body) (commentId); UpdateDescription(key, md); SetLabels(key, add[], remove[]); SetFields(key, map); Transition(key, name); AddAttachment(key, name, r) idempotent by name; CreateSubtask(parent, fields) idempotent by ForgeTaskId; CreateIssue(fields); ListComments(key, since); Search(jql|query); Probe()}` and `ScmAdapter{GetRepo(); ListFiles(ref, path); GetFile(ref, path); Blame(ref, path); Diff(base, head); ListPRs(); GetPR(id); UpsertPRComment(pr, marker, body); SetStatus(sha, name, state, url, desc) (check/build status); CreateBranch; PushCommit (via git lib); OpenPR(head, base, title, body); Search(q); WebhookVerify(r) (Event, error); Probe()}`; per-kind config schemas `<kind>/schema.json`; `Registry.ForProject(ctx, projectId) (tracker, scm, others)` reading qa_connectors (enabled, kind, config, secret_ref → vault.Resolve at call time, never cached in plaintext beyond the request), `Probe(id)` (auth + minimal read) storing last_probe_ok/at; `LoggingNoopTracker` (records every call as 'would write' into a sink the bundle collects) and `MockTracker/MockScm` for tests; recorded-HTTP harness (`connectors/testutil` using go-vcr cassettes under `pkg/lib/connectors/<kind>/testdata/`, secrets scrubbed) so every connector ticket ships replayable tests; shared HTTP client with timeouts, retries (429/5xx with Retry-After), rate limiter per host, OTel egress span (budget-aware), redacted logging. Connector kinds also include object_store, model_router, otel, slack, teams (config-only, probed by their owners).

**Acceptance criteria**

- **AC-1** [happy] Given qa_connectors rows for a mock tracker and mock scm on p-hos, when Registry.ForProject runs, then both adapters are returned and their secret refs are resolved through the vault fake exactly once per call (no plaintext cache across calls).
- **AC-2** [happy] Given a project without a tracker connector, when Registry.ForProject runs, then the tracker is a LoggingNoopTracker and a call UpsertComment(...) is recorded as {method, key, marker, bodySha} in the sink.
- **AC-3** [negative] Given a connector config that fails its kind schema (missing baseUrl), when Registry loads it, then it is skipped with an error log and Probe returns ok=false with the validation message.
- **AC-4** [edge] Given the shared HTTP client and a fake server returning 429 with Retry-After 1 then 200, when a call is made with a fake clock, then it retries once and succeeds; the OTel egress span carries only allowed attributes and the log has no Authorization header.
- **AC-5** [happy] Given `go test ./pkg/lib/connectors/...`, when run, then interface conformance suites (run against Mock and Noop), registry resolution, schema validation, probe storage, HTTP client retries/rate-limit and the go-vcr harness (cassette record/replay with scrubbed secrets) pass.

**Technical.** API: none (A-021 exposes CRUD/probe) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: go-vcr

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/C-001/` · technical `docs/technical/connectors/connector-framework.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/C-001/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/connectors/connector-framework.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FUNCTION-CATALOG](FORGEQA/spec/FUNCTION-CATALOG.md), [FORGE-MOUNT](FORGEQA/spec/FORGE-MOUNT.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## C-002 — Jira Cloud and DC connector: issues, comments, labels, fields, transitions, poll

**Layer** backend · **Priority** Highest · **Wave** 5 · **Blocked by** C-001, A-004  
**Lock units** `pkg/lib/connectors/jira`, `tasks/C-002`, `docs/technical/connectors/jira-cloud-dc-connector.md`, `docs/user/integrations/jira-cloud-dc-connector.md`

**Why.** Jira is the control plane for most projects: the pipeline reads expanded tickets from it and writes gate feedback, test steps, verdicts, fields, the exclusive label and transitions back, idempotently. Cloud and Data Center differ in auth and API version; both must work, including a polling mode for tenants that allow no inbound webhooks.

**What.** Create `pkg/lib/connectors/jira`: `jira_cloud` (REST v3, basic auth email+API token or OAuth 2.0 3LO bearer via secret ref; ADF descriptions and comments) and `jira_dc` (REST v2, PAT bearer; wiki markup) implementing TrackerAdapter: GetIssue (fields, description ADF/wiki → markdown via pkg/lib/tickets converters, customfields mapped from project config jira.fields incl. Forge Repo/Mode/Task Id/Budget and QA fields), UpsertComment by marker (search existing comments for the marker; update in place; create otherwise; body markdown → ADF/wiki), UpdateDescription (replace the `## QA Test Steps (rev N)` section or full description preserving other sections), SetLabels with exclusive-set semantics (compute remove list for qa:* labels), SetFields (custom field ids from config; unknown → warning), Transition by name (lookup available transitions; missing → warning not error), AddAttachment idempotent by filename (delete+re-add or skip when sha equal), CreateSubtask idempotent by Forge Task Id (JQL search first), CreateIssue from the template render, ListComments(since) and Search(JQL) for polling; webhook verification helper (Cloud: JWT `qsh`/HMAC per app config; DC: shared secret header); polling loops used by C-007: `status changed to <readyForQa> after -N minutes`, comments updated since watermark; `forge-qa jira setup` support functions (C-012). Rate limits: honour 429, max 5 concurrent per host. Cassettes recorded against a Jira Cloud sandbox with secrets scrubbed.

**Acceptance criteria**

- **AC-1** [happy] Given the cassette for issue HOS-42 (ADF description with template v3 headings), when GetIssue runs, then the RawIssue yields markdown that parses (A-004) into why/what/ACs identical to the fixture hos-42.md and the custom fields Forge Repo and Forge Mode are mapped.
- **AC-2** [happy] Given a comment containing the marker exists, when UpsertComment(marker, newBody) runs, then the cassette shows a PUT to that comment id and no POST; when none exists, a POST creates it.
- **AC-3** [edge] Given labels [area:billing, qa:risk, other] on the issue, when SetLabels(add [qa:pass], exclusiveGroup qa:) runs, then the resulting label set is [area:billing, other, qa:pass] (one PUT) and qa:risk is gone.
- **AC-4** [negative] Given Transition('QA Plan Review') when the workflow has no such transition, when called, then a warning is logged, no error is returned, and the write plan records transition_unavailable.
- **AC-5** [edge] Given AddAttachment('qa-test-plan-pass1.md') when an attachment with that name and identical sha exists, when called, then no upload occurs (idempotent); with a different sha, the old one is deleted and the new uploaded.
- **AC-6** [happy] Given `go test ./pkg/lib/connectors/jira/...`, when run with cassettes, then Cloud and DC paths for every TrackerAdapter method, ADF/wiki conversions, exclusive labels, idempotency, webhook verification and the JQL poll queries pass, with no network access.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Jira Cloud REST v3, Jira Data Center REST v2

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/C-002/` · technical `docs/technical/connectors/jira-cloud-dc-connector.md` · user `docs/user/integrations/jira-cloud-dc-connector.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/C-002/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/connectors/jira-cloud-dc-connector.md` (how it works) and the user page `docs/user/integrations/jira-cloud-dc-connector.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [JIRA](FORGEQA/spec/JIRA.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## C-003 — Bitbucket Cloud and DC SCM connector: PRs, comments, build status, webhooks

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** C-001  
**Lock units** `pkg/lib/connectors/bitbucket`, `deploy/ci/bitbucket`, `tasks/C-003`, `docs/technical/connectors/bitbucket-cloud-dc-scm-connector.md`, `docs/user/integrations/bitbucket-cloud-dc-scm-connector.md`

**Why.** Bitbucket is the default SCM for this product's users: PR events trigger Phase C, the verdict must appear as a build status and an upserted PR comment, the repository browser reads trees and blame, and pipelines can include the QA step. Cloud (2.0 API, workspace) and Data Center (1.0 API, project key) differ and both are required.

**What.** Create `pkg/lib/connectors/bitbucket` with `bitbucket` (Cloud REST 2.0, app password or access token/OAuth via secret ref, workspace/repo slug) and `bitbucket_dc` (REST 1.0, PAT, project key) implementing ScmAdapter: ListFiles/GetFile/Blame (src endpoints; DC browse/raw/blame), Diff(base, head) (diffstat + patch), ListPRs/GetPR (with files and forge-qa comments), UpsertPRComment by marker (inline marker search; update in place), SetStatus(sha, key 'forge-qa', state SUCCESSFUL|FAILED|INPROGRESS|STOPPED (RISK → STOPPED with description), url to console run), CreateBranch/OpenPR (title, description, reviewers optional), Search (Cloud code search API; DC falls back to local clone ripgrep), WebhookVerify (`X-Hub-Signature` HMAC-SHA256 with the connector's webhook secret ref; events pullrequest:created|updated|fulfilled|rejected, repo:push, pullrequest:comment_created for `/forge-qa` commands on PRs), ticket-key extraction from branch/title/description restricted to the project's Jira key; polling for projects without webhooks (list PRs updated since watermark; list commits on open PR branches). Add `deploy/ci/bitbucket-pipelines-include.yml` (pipe definition running `forge-qa ci --pr $BITBUCKET_PR_ID` with API key variable) documented in INSTALL.md. Cassettes for Cloud and DC.

**Acceptance criteria**

- **AC-1** [happy] Given the cassette for PR #12 on the fixture repo, when GetPR runs, then title, source branch, head sha, files and an existing forge-qa comment are returned; UpsertPRComment(marker, body) updates that comment (PUT) rather than creating a second.
- **AC-2** [happy] Given a verdict pass, fail and risk, when SetStatus is called, then the build statuses are SUCCESSFUL, FAILED and STOPPED respectively with key forge-qa and the console URL, one request each.
- **AC-3** [negative] Given a webhook payload with an invalid X-Hub-Signature, when WebhookVerify runs, then it returns ErrBadSignature and the event is not parsed; with a valid signature, then Event{kind pr_updated, prId, headSha, branch, ticketKey HOS-7}.
- **AC-4** [edge] Given Data Center config, when ListFiles/GetFile/Blame run, then the 1.0 endpoints are used (cassette) and results have the same shape as Cloud (conformance suite from C-001 passes for both).
- **AC-5** [happy] Given `go test ./pkg/lib/connectors/bitbucket/...` and a shell test for the pipelines include, when run, then all methods for Cloud and DC, signature verification, key extraction (table of 12 branch/title forms) and polling watermarks pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Bitbucket Cloud API 2.0, Bitbucket Data Center API 1.0, Bitbucket Pipelines

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/C-003/` · technical `docs/technical/connectors/bitbucket-cloud-dc-scm-connector.md` · user `docs/user/integrations/bitbucket-cloud-dc-scm-connector.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/C-003/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/connectors/bitbucket-cloud-dc-scm-connector.md` (how it works) and the user page `docs/user/integrations/bitbucket-cloud-dc-scm-connector.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [INSTALL](FORGEQA/spec/INSTALL.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## C-004 — GitHub SCM connector: App/PAT auth, check runs, comments, webhooks, Action

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** C-001  
**Lock units** `pkg/lib/connectors/github`, `deploy/ci/github-action`, `tasks/C-004`, `docs/technical/connectors/github-scm-connector.md`, `docs/user/integrations/github-scm-connector.md`

**Why.** Teams on GitHub must get the same experience as Bitbucket users: PR-triggered runs, a check run named forge-qa, an upserted PR comment, repository browsing and a reusable Action for CI. GitHub App authentication keeps permissions scoped and avoids personal tokens in production.

**What.** Create `pkg/lib/connectors/github` implementing ScmAdapter for GitHub.com and GHES (base URL configurable): auth via GitHub App (app id + installation id + private key secret ref → installation token cached until expiry) or PAT; ListFiles/GetFile (contents API, raw for > 1 MiB), Blame (GraphQL), Diff (compare API + patch), ListPRs/GetPR (files, reviews, comments), UpsertPRComment by marker (issue comments; update in place), SetStatus → Check Run `forge-qa` (create/update with conclusion success|failure|neutral (RISK) and a summary markdown; falls back to commit status when checks permission is missing), CreateBranch/OpenPR, Search (code search API with rate-limit awareness), WebhookVerify (`X-Hub-Signature-256` HMAC; events pull_request opened|synchronize|reopened|closed, push, issue_comment for `/forge-qa` on PRs), ticket-key extraction, polling fallback. Add `deploy/ci/github-action/action.yml` (composite action running the forge-qa CLI in CI mode with inputs api-url, api-key, project, pr) with a usage example (examples/github-action-usage.yml). Cassettes recorded against a test repository.

**Acceptance criteria**

- **AC-1** [happy] Given App credentials (fixture private key) and the installation-token cassette, when the first API call is made, then an installation token is minted once and reused until 5 minutes before expiry (fake clock).
- **AC-2** [happy] Given a PR head sha and verdict risk, when SetStatus runs, then a check run named forge-qa is created with conclusion neutral and the summary markdown; a second call for the same sha updates the same check run id.
- **AC-3** [negative] Given an invalid X-Hub-Signature-256, when WebhookVerify runs, then ErrBadSignature; given a valid `issue_comment` with body `/forge-qa retest` on a PR, then Event{kind command, command 'retest', prId}.
- **AC-4** [edge] Given the checks permission is missing (403 on check-runs), when SetStatus runs, then it falls back to the commit status API with context forge-qa and logs `checks_permission_missing` once.
- **AC-5** [happy] Given `go test ./pkg/lib/connectors/github/...` and the action's shell test, when run, then all ScmAdapter methods, App auth, check runs, webhook verification, key extraction and the composite action inputs pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: GitHub REST/GraphQL API, GitHub Actions

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/C-004/` · technical `docs/technical/connectors/github-scm-connector.md` · user `docs/user/integrations/github-scm-connector.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/C-004/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/connectors/github-scm-connector.md` (how it works) and the user page `docs/user/integrations/github-scm-connector.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [action usage](examples/github-action-usage.yml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## C-005 — GitLab SCM connector: MR notes, commit statuses, webhooks, browse, CI template

**Layer** backend · **Priority** High · **Wave** 4 · **Blocked by** C-001  
**Lock units** `pkg/lib/connectors/gitlab`, `deploy/ci/gitlab`, `tasks/C-005`, `docs/technical/connectors/gitlab-scm-connector.md`, `docs/user/integrations/gitlab-scm-connector.md`

**Why.** GitLab users need parity too: merge-request events trigger runs, the verdict is a commit status plus an upserted MR note, the browser reads trees and blame, and a CI template lets pipelines include the QA step. Self-managed instances must work with a configurable base URL.

**What.** Create `pkg/lib/connectors/gitlab` implementing ScmAdapter for gitlab.com and self-managed: PAT or project/group access token via secret ref; ListFiles/GetFile (repository tree/files API), Blame (files/blame), Diff (compare), ListPRs/GetPR (merge requests with changes and notes), UpsertPRComment by marker (MR notes; update in place), SetStatus (commit statuses name forge-qa state success|failed|canceled (RISK) with target_url), CreateBranch/OpenPR (MR), Search (advanced search when enabled, else local clone ripgrep), WebhookVerify (`X-Gitlab-Token` constant-time compare; events merge_request open|update|merge, push, note for `/forge-qa` commands), ticket-key extraction, polling fallback. Add `deploy/ci/gitlab-ci-template.yml` (include-able job `forge-qa` running the CLI in CI mode with variables FORGE_QA_URL, FORGE_QA_API_KEY, FORGE_QA_PROJECT). Cassettes recorded against a test project.

**Acceptance criteria**

- **AC-1** [happy] Given the cassette for MR !5, when GetPR runs, then iid, source branch, head sha, changes and existing notes are returned; UpsertPRComment updates the note holding the marker.
- **AC-2** [happy] Given verdict pass/fail/risk, when SetStatus runs, then commit statuses success/failed/canceled are set with name forge-qa and target_url to the console.
- **AC-3** [negative] Given a wrong X-Gitlab-Token, when WebhookVerify runs, then ErrBadSignature; given a valid merge_request update event, then Event{kind pr_updated, prId, headSha, branch, ticketKey}.
- **AC-4** [edge] Given a self-managed base URL with a path prefix, when any call is made, then URLs are built correctly (golden) and API version v4 is used.
- **AC-5** [happy] Given `go test ./pkg/lib/connectors/gitlab/...` and a lint of the CI template, when run, then all methods, verification, key extraction and template validity pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: GitLab REST API v4, GitLab CI

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/C-005/` · technical `docs/technical/connectors/gitlab-scm-connector.md` · user `docs/user/integrations/gitlab-scm-connector.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/C-005/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/connectors/gitlab-scm-connector.md` (how it works) and the user page `docs/user/integrations/gitlab-scm-connector.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## C-006 — Git operations library and local_fs SCM: clone, branch, commit trailers, push

**Layer** backend · **Priority** Highest · **Wave** 4 · **Blocked by** C-001  
**Lock units** `pkg/lib/git`, `pkg/lib/connectors/localfs`, `tasks/C-006`, `docs/technical/connectors/git-operations-library-local-fs.md`

**Why.** Authoring commits, promotion PRs, config sync PRs and the repository cache all need git operations that are safe inside the sandbox and on the worker: shallow clones with short-lived tokens, branch creation, commits with Forge trailers, pushes limited to qa/* branches, and diffs. A local_fs SCM lets fixtures and air-gapped projects work without any hosting service.

**What.** Create `pkg/lib/git`: wrapper over the git CLI (and go-git for read paths) with `Clone(url, ref, dir, opts{depth, token via credential helper file 0600 removed after})`, `Fetch`, `Checkout`, `CreateBranch`, `Add(paths)`, `Commit(msg, trailers map)` (author 'Forge QA <forge-qa@…>', trailers `Forge-Ticket`, `Forge-QA-Pass`, `Forge-Skill`), `Push(remote, branch)` refusing branches not matching `^qa/` or `^feature/` unless opts.allowAny (never main/master), `Diff(base, head) (patch, changedPaths with rename detection)`, `HeadSha`, `Log`, `IsSelfCommit(sha)` (trailer check for the self-push guard); repository cache manager (`QA_REPO_CACHE_DIR`, per project+repo, fetch on webhook/poll, LRU by size). `pkg/lib/connectors/localfs` implementing ScmAdapter over a local path or file:// URL: ListFiles/GetFile/Blame/Diff via git; ListPRs/GetPR/UpsertPRComment/SetStatus recorded into a `.forge-qa/` folder in the repo (JSON files) so fixtures can assert them; OpenPR creates a branch + a JSON 'pr' record; WebhookVerify unsupported (poll only). Used by fixtures/qa/*, the Forge sandbox clone step and the promotion flow.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/go-service as file:// URL, when Clone(depth 1) then CreateBranch('qa/HOS-77/pass1'), Add, Commit with trailers and Push run against a bare fixture remote, then the remote has the branch with one commit whose message ends with 'Forge-Ticket: HOS-77' and 'Forge-QA-Pass: 1'.
- **AC-2** [negative] Given Push to branch 'main', when called without allowAny, then ErrProtectedBranch and no network/git push occurs.
- **AC-3** [edge] Given a rename tests/a_test.go → tests/b_test.go plus a modification, when Diff runs, then changedPaths lists {old, new, status R} and the modification, and the patch applies cleanly with `git apply --check`.
- **AC-4** [edge] Given a clone with a token credential, when the operation completes, then the credential file is removed and `git config --list` inside the clone contains no token (leak test).
- **AC-5** [happy] Given `go test -tags integration ./pkg/lib/git/... ./pkg/lib/connectors/localfs/...`, when run, then clone/branch/commit/push/diff/self-commit detection, protected branches, cache LRU and the local_fs ScmAdapter conformance suite pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: QA_REPO_CACHE_DIR · Vendors: git CLI, go-git

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/C-006/` · technical `docs/technical/connectors/git-operations-library-local-fs.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/C-006/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/connectors/git-operations-library-local-fs.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## C-007 — qa-poller: Jira/PR writes, comment commands, polling loops, schedules, SLA sweep

**Layer** backend · **Priority** Highest · **Wave** 5 · **Blocked by** C-001, C-008, A-023  
**Lock units** `cmd/qa-poller`, `pkg/lib/poller`, `db/migrations/010_poller.sql`, `tasks/C-007`, `docs/technical/connectors/qa-poller.md`, `docs/user/integrations/qa-poller.md`

**Why.** Vendor writes and time-based work belong in one process that never blocks the pipeline: it applies the S11 write plan to Jira and the PR when a run finishes or a queue decision lands, writes accepted steps and clarification comments, processes /forge-qa commands, polls trackers and repositories for tenants without webhooks, fires schedules and sweeps SLAs and expiries.

**What.** Create `cmd/qa-poller` (health :8082; Dapr subscriptions; no public HTTP): consumers — run.finished → load 11-report.json write plan → tracker.UpsertComment/SetFields/SetLabels(exclusive)/Transition + scm.SetStatus/UpsertPRComment + notifications, recording each result (ids, errors) into `qa_output_renders` metadata and an `11-report.applied.json` bundle file; retries with backoff and a dead-letter log after 5 attempts (never blocks other runs); queue.decided → label/comment update; steps.accepted → Jira write per jira.stepsTarget and jira_written_at; clarification.requested → numbered Jira comment; run.awaiting/approval.requested → comment + notification; run.kicked_back → comment already planned by S01/S02 (apply). Comment commands: on tracker webhook or poll of comments since watermark, parse `/forge-qa …` via pkg/lib/commands (A-023) and dispatch; acknowledge with a reply comment. Polling loops (per project with connector mode poll|both; interval QA_POLL_INTERVAL_SECONDS): JQL for readyForQa transitions and updated comments; SCM open PRs and head shas → reentry.Resolve; watermarks persisted in a new table `qa_poll_watermarks` (010_poller.sql). Scheduler: qa_schedules kinds regression (runs.Start regression), scout (scout.requested), inventory (inventory.requested), changelog (reports generate), sla_sweep (queue.SweepSLA), evidence_ttl (evidence.Sweeper), approvals/clarifications expiry; cron via robfig/cron with per-schedule next_run_at persistence and leader election (Postgres advisory lock) so multiple pollers do not double-fire. Metrics for lag and failures.

**Acceptance criteria**

- **AC-1** [happy] Given run.finished for a pass run with a write plan, when the poller consumes it, then the tracker fake shows one comment upsert with the marker, fields set, labels resulting in exactly one qa:pass, the transition attempted, the SCM fake shows status SUCCESSFUL and one PR comment, and 11-report.applied.json lists the ids.
- **AC-2** [negative] Given the tracker fake fails 5 times with 500, when the poller retries, then the event is dead-lettered (log + metric), other events continue to process, and a later manual `forge-qa outputs reapply <runId>` (I-001) succeeds.
- **AC-3** [happy] Given a poll-mode project and the tracker fake returning a comment `/forge-qa approve-plan` newer than the watermark, when the poll loop runs, then the command is dispatched (approvals fake decided) and an acknowledgement comment is posted; the watermark advances so it is not processed twice.
- **AC-4** [edge] Given two poller instances and a schedule due now, when both tick, then exactly one fires the regression run (advisory lock) and next_run_at is advanced once.
- **AC-5** [edge] Given a manual queue item past sla_due_at, when the sla_sweep schedule runs, then queue.sla_breached is published once and the notifier fake receives one message; a second sweep does not re-notify.
- **AC-6** [happy] Given `go test ./cmd/qa-poller/... ./pkg/lib/poller/...`, when run, then consumers for every event type, retry/dead-letter, comment command dispatch, polling watermarks, scheduler leader election and sweeps pass with fakes.

**Technical.** API: none public; health :8082 · Migration: 010_poller.sql: qa_poll_watermarks(project_id, source, watermark, updated_at); qa_dead_letters(id, event_id, type, error, payload_key, created_at) · Idempotency: event dedupe (P-010) + write-plan idempotent upserts by marker/name · Config keys: QA_POLL_INTERVAL_SECONDS, QA_POLL_ENABLED, QA_HEALTH_ADDR · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/C-007/` · technical `docs/technical/connectors/qa-poller.md` · user `docs/user/integrations/qa-poller.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/C-007/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/connectors/qa-poller.md` (how it works) and the user page `docs/user/integrations/qa-poller.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [BUS_EVENTS](docs/technical/contracts/BUS_EVENTS.md), [JIRA](FORGEQA/spec/JIRA.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## C-008 — Notifications: Slack, Teams, email, generic webhook with templates and redaction

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-010, P-018  
**Lock units** `pkg/lib/notify`, `templates/notify`, `tasks/C-008`, `docs/technical/connectors/notifications.md`, `docs/user/integrations/notifications.md`

**Why.** People must learn about verdicts, queue items, questions, approvals and SLA breaches where they work, without secrets or ticket bodies leaking into chat. One notifier with channel adapters, per-project event subscriptions and templates keeps every process from inventing its own messages.

**What.** Create `pkg/lib/notify`: `Notifier.Send(ctx, project, event, payload)` resolving qa_notifications rows (channel, events, target_ref → vault) and rendering `templates/notify/<event>.<channel>.tmpl` (slack Block Kit JSON, Teams Adaptive Card, email HTML+text, generic JSON webhook) with deep links to the console; events run.finished, run.kicked_back, queue.enqueued, queue.decided, queue.sla_breached, clarification.requested, approval.requested, approval.decided, strategy.proposed, scout.finished, budget_stop; adapters `slack` (incoming webhook), `teams` (incoming webhook), `email` (SMTP via secret refs; QA_SMTP_*), `webhook` (POST JSON with HMAC signature header `X-Forge-QA-Signature`); redaction of every field via pkg/util/redact and an allow-list of payload keys per template (no ticket bodies, no prompts); retries 3 with backoff; per-project rate limit (≤ 60/min); `Test(id)` sends a sample message (A-021); `Fake` for tests. Bus subscriber in qa-poller (C-007) calls Send for the listed events.

**Acceptance criteria**

- **AC-1** [happy] Given a Slack notification row subscribed to run.finished, when Send runs for a risk verdict, then the fake webhook receives Block Kit JSON containing ticketRef, overall RISK, pass N and a console link, and nothing else from the payload (allow-list asserted).
- **AC-2** [negative] Given a payload containing a Bearer token and an email address with REDACT_PII=true, when rendered for Teams, then the card contains 'Bearer ***' and no email (leak test).
- **AC-3** [edge] Given the webhook channel, when Send runs, then the request carries X-Forge-QA-Signature = HMAC-SHA256(body, secret) verifiable by the test receiver; a 500 response is retried 3 times then logged as failed (metric increments).
- **AC-4** [edge] Given 61 events within a minute for one project, when Send runs, then the 61st is dropped with a warn log `notify_rate_limited` and a single summary message is sent at the next window.
- **AC-5** [happy] Given `go test ./pkg/lib/notify/...`, when run, then every channel adapter (httptest/SMTP fake), every event template golden, redaction, signature, retries and rate limit pass.

**Technical.** API: none (A-021 exposes CRUD/test) · Migration: none · Idempotency: n/a · Config keys: QA_SLACK_WEBHOOK_REF, QA_TEAMS_WEBHOOK_REF, QA_SMTP_HOST, QA_SMTP_PORT, QA_SMTP_USER_REF, QA_SMTP_PASS_REF · Vendors: Slack incoming webhooks, Microsoft Teams webhooks, SMTP

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/C-008/` · technical `docs/technical/connectors/notifications.md` · user `docs/user/integrations/notifications.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/C-008/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/connectors/notifications.md` (how it works) and the user page `docs/user/integrations/notifications.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## C-009 — Jira Rovo MCP tracker connector for Forge deployments with REST fallback

**Layer** backend · **Priority** Medium · **Wave** 6 · **Blocked by** C-002  
**Lock units** `pkg/lib/connectors/jira_rovo`, `pkg/lib/mcp`, `tasks/C-009`, `docs/technical/connectors/jira-rovo-mcp-tracker-connector.md`, `docs/user/integrations/jira-rovo-mcp-tracker-connector.md`

**Why.** Inside Forge the platform already speaks to Jira through Rovo MCP with its own permissions and audit; the QA agent should use that path when mounted and fall back to REST when a capability is missing, so behaviour stays identical to standalone and F-165 comment parity holds.

**What.** Create `pkg/lib/connectors/jira_rovo`: TrackerAdapter implementation over an MCP client (`pkg/lib/mcp` minimal JSON-RPC client over stdio/HTTP with tool discovery) calling Rovo tools (get issue, add/update comment, edit issue fields/labels, transition, attachments, search) mapped one-to-one to the adapter methods; capability detection at Probe (which tools exist); for any missing tool the connector delegates to the `jira_cloud` REST connector (C-002) using the same secret ref, logging `rovo_fallback` once per method; marker-based comment upsert parity with F-165 (same marker string, update in place); config schema {mcpEndpoint, toolPrefix, fallbackConnectorId}; conformance suite from C-001 must pass against a Rovo MCP fake server shipped in testutil.

**Acceptance criteria**

- **AC-1** [happy] Given the Rovo MCP fake exposing all tools, when GetIssue/UpsertComment/SetLabels/Transition run, then the fake records the corresponding tool calls with correct arguments and no REST call happens.
- **AC-2** [edge] Given the fake lacks the attachments tool, when AddAttachment runs, then the REST fallback is used (cassette) and `rovo_fallback` is logged once even across 3 calls.
- **AC-3** [negative] Given the MCP endpoint is unreachable, when Probe runs, then ok=false with the connection error and the registry still returns a working adapter that uses REST for everything (degraded mode noted).
- **AC-4** [happy] Given the C-001 conformance suite, when run against jira_rovo with the fake, then every TrackerAdapter method passes with the same assertions as jira_cloud.
- **AC-5** [happy] Given `go test ./pkg/lib/connectors/jira_rovo/... ./pkg/lib/mcp/...`, when run, then tool mapping, capability detection, fallback and degraded mode cases pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Atlassian Rovo MCP

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/C-009/` · technical `docs/technical/connectors/jira-rovo-mcp-tracker-connector.md` · user `docs/user/integrations/jira-rovo-mcp-tracker-connector.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/C-009/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/connectors/jira-rovo-mcp-tracker-connector.md` (how it works) and the user page `docs/user/integrations/jira-rovo-mcp-tracker-connector.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FORGE-MOUNT](FORGEQA/spec/FORGE-MOUNT.md), [JIRA](FORGEQA/spec/JIRA.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## C-010 — Repository service: tree, file, blame, PRs, code search, test-path proposals

**Layer** backend · **Priority** High · **Wave** 5 · **Blocked by** C-006, P-016  
**Lock units** `pkg/lib/repo`, `tasks/C-010`, `docs/technical/connectors/repository-service.md`

**Why.** The console's repository browser and the code brief need one service that answers tree/file/blame/PR/search across every SCM kind with caching, masks secret-looking files, and can turn a small test-path change into a PR — the same rules as authoring: never outside the write scope.

**What.** Create `pkg/lib/repo`: `Service` over ScmAdapter + the git cache (C-006): `Tree(ref, path)`, `File(ref, path)` (≤ 1 MiB returned, truncated flag, binary detection, language guess by extension/shebang, masking for paths matching config repo.maskGlobs default [`**/.env*`, `**/*.pem`, `**/*.key`, `**/secrets/**`] → content replaced by '[redacted by policy]'), `Blame`, `PRs`, `PR(id)` (files + forge-qa comments + check status), `Search(q, opts)` (connector search when available else ripgrep over the cache; ≤ 200 hits with line context), `Propose(paths[{path, content}], message, ticketRef?)`: policy.Evaluate write for each path (realpath), total ≤ 2 MiB, branch `qa/propose/<ulid>`, commit with trailers, OpenPR; all reads cached 60 s per (project, repo, ref, path) with invalidation on push webhooks; multi-repo projects (`repo` param). Metrics for cache hit ratio.

**Acceptance criteria**

- **AC-1** [happy] Given fixtures/qa/go-service via local_fs, when Tree('main','cmd') and File('main','go.mod') run, then entries and content are returned with language go; a second call within 60 s is a cache hit (adapter call count unchanged).
- **AC-2** [negative] Given File on '.env.example' with maskGlobs default, when called, then content is '[redacted by policy]' and masked=true; Blame on it is refused with 403 masked.
- **AC-3** [happy] Given Propose with tests/api/new_test.go, when called, then the fake SCM shows branch qa/propose/* with a commit carrying Forge-Ticket when ticketRef is set and a PR with the message; with path src/x.go, then ErrOutsideWriteScope and no branch.
- **AC-4** [edge] Given Search('XTRIM') on the fixture without connector search, when called, then ripgrep results with file, line, context are returned, capped at 200 with truncated=true when more exist.
- **AC-5** [happy] Given `go test -tags integration ./pkg/lib/repo/...`, when run, then tree/file/blame/prs/search/propose/mask/cache cases pass against local_fs and an SCM fake.

**Technical.** API: none (A-019 exposes) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/C-010/` · technical `docs/technical/connectors/repository-service.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/C-010/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/connectors/repository-service.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## C-011 — Reports engine: ledger aggregations, monthly report, weekly changelog, CSV

**Layer** backend · **Priority** High · **Wave** 3 · **Blocked by** P-007, P-018  
**Lock units** `pkg/lib/reports`, `templates/reports`, `images/qa-worker/pdf`, `tasks/C-011`, `docs/technical/connectors/reports-engine.md`

**Why.** Leaders need to see what QA costs and delivers: tokens and dollars per PR and stage, pass/fail/risk trends, time to verdict, flaky tests, and the release notes of what shipped. These reports must be generated from stored data, cached as renders and exportable, so numbers in a meeting match numbers in Jira.

**What.** Create `pkg/lib/reports`: `Ledger(project, from, to, groupBy)` aggregations over qa_work_ledger/qa_ledger_daily with totals and USD formatting; `Monthly(project, month)` → data model {runs, byOverall, kickedBackRate, meanTimeToVerdict, cost by stage/model/skill, top flaky tests (inventory flake scores), coverage trend, integrity failures, manual queue SLA stats, strategy learning outcomes, top areas by runs} rendered by `templates/reports/monthly.html.tmpl` (print CSS, no external assets, no PII) and PDF via headless Chromium in the worker image (`chromium --headless --print-to-pdf`) with cache in qa_output_renders (kind monthly_report, key project+month); `Changelog(project, week, audience)` → collect tickets that reached qa:pass (or accepted) and whose PR merged in the ISO week from qa_runs/qa_manual_queue + tracker/SCM metadata, take releaseNotes {title, description ≤ 280, impacts ≤ 3, audience, visibility} from the normalized ticket, filter audience/visibility, persist qa_changelog_entries, render markdown + HTML (`templates/reports/changelog.md.tmpl`) grouped by area; `CSV(table, filters)` streaming writer for runs/ledger/queue/library/inventory/audit using the list endpoints' filters. Schedules: changelog weekly (Monday 06:00 project tz) via C-007; monthly on the 1st.

**Acceptance criteria**

- **AC-1** [happy] Given ledger rows across three stages and two models for September, when Monthly runs, then the data model totals match the sums to the micro, the HTML golden (normalized dates) matches, and the PDF fake is invoked once and cached.
- **AC-2** [happy] Given three tickets passed and merged in ISO week 2026-W39 with releaseNotes, one visibility silent, when Changelog(week, audience customer) runs, then two entries exist in qa_changelog_entries, the markdown lists title/description/≤3 impacts per entry grouped by area, and the silent one is excluded.
- **AC-3** [edge] Given a ticket without a Release Notes block, when Changelog runs, then it is listed under 'Missing release notes' with its key so authors can fix it, not silently dropped.
- **AC-4** [edge] Given CSV(table runs) for 10,000 rows, when streamed, then memory stays bounded (no full materialization; test with a counting writer) and the header matches the API list fields.
- **AC-5** [happy] Given `go test ./pkg/lib/reports/...`, when run, then aggregation math, monthly model/golden, changelog selection/filters/persistence, CSV streaming and caching pass.

**Technical.** API: none (A-020 exposes) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Chromium headless (PDF)

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/C-011/` · technical `docs/technical/connectors/reports-engine.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/C-011/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/connectors/reports-engine.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## C-012 — Jira setup: custom fields, transitions bootstrap and template conformance check

**Layer** backend · **Priority** Medium · **Wave** 6 · **Blocked by** C-002, P-015  
**Lock units** `pkg/lib/connectors/jira`, `tasks/C-012`, `docs/technical/connectors/jira-setup.md`, `docs/user/integrations/jira-setup.md`

**Why.** A new Jira project needs the Forge/QA custom fields, the exclusive label conventions, workflow transition names and a template check before the pipeline can write anything; doing this by hand is error-prone and undocumented. A setup command and verifier make onboarding a Jira project a ten-minute task.

**What.** Create `pkg/lib/connectors/jira/setup.go` and CLI `forge-qa jira setup --project HOS [--apply]` (I-001 wires): discover existing custom fields by name (Forge Repo, Forge Mode, Forge Task Id, Forge Budget, QA Status, QA Pass, QA Run Id, QA Evidence, QA Task Complexity, QA Testing Complexity, QA Blast Radius) and create missing ones (Cloud: field creation API where permitted; DC: instructions when admin rights are missing), write their ids into the project config `jira.fields` revision; verify screens include the fields (report); list workflow transitions and map to config `jira.transitions` by fuzzy name match with a confirmation table; ensure labels convention documented; validate the issue description template by fetching N recent issues and running the parser + structural gate, producing a conformance report (which sections missing across issues) rendered as markdown; `--dry-run` default. Also `Verify()` used by the setup wizard (A-021) to show Jira readiness.

**Acceptance criteria**

- **AC-1** [happy] Given a Jira Cloud cassette lacking the QA fields, when `jira setup --apply` runs, then the missing fields are created (recorded POSTs), the config revision jira.fields maps every name to an id, and the report lists created vs existing.
- **AC-2** [negative] Given DC without admin permission (403 on field creation), when setup runs, then it does not fail: the report lists the exact fields to create manually with types and the config keeps placeholders flagged `unset`.
- **AC-3** [edge] Given workflow transitions 'Ready For QA', 'Needs Clarification', 'In Review', when mapping runs, then readyForQa and needsClarification are matched with confidence and qaPlanReview is reported unmatched with the candidate list.
- **AC-4** [happy] Given 10 recent issues in the cassette (6 conformant, 4 missing ACs), when the conformance check runs, then the report shows 60 % conformant and lists the missing sections per key.
- **AC-5** [happy] Given `go test ./pkg/lib/connectors/jira/... -run Setup`, when run, then discovery/creation/permission fallback/transition mapping/conformance cases pass with cassettes.

**Technical.** API: none (CLI + wizard use) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/C-012/` · technical `docs/technical/connectors/jira-setup.md` · user `docs/user/integrations/jira-setup.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/C-012/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/connectors/jira-setup.md` (how it works) and the user page `docs/user/integrations/jira-setup.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [JIRA](FORGEQA/spec/JIRA.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

---

# console — Front end (apps/web/console, packages/*, services/mock-api, tooling)


## U-020 — Front-end workspace: pnpm catalogs, Turborepo, tooling presets, boundary lint

**Layer** ui · **Priority** Highest · **Wave** 1 · **Blocked by** P-001  
**Lock units** `package.json`, `pnpm-workspace.yaml`, `turbo.json`, `tooling`, `scripts/check-boundaries.mjs`, `apps/web/console/package.json`, `apps/web/console/vite.config.ts`, `apps/web/console/index.html`, `apps/web/console/tsconfig.json`, `tasks/U-020`, `docs/technical/console/front-end-workspace.md`

**Why.** Every front-end ticket after this one installs packages, builds, lints and tests through the same workspace. If the workspace, version catalog, task pipeline and import-boundary rules are not fixed first, six agents working on console packages in parallel will each pick their own versions and configs, phantom dependencies will creep in, and the dependency rules in the architecture will be unenforced from day one.

**What.** Create the front-end workspace at the repo root (outside FORGEQA/) exactly as FORGEQA/spec/FRONTEND.md §2: `package.json` (private, `packageManager` pinned pnpm, scripts `build lint typecheck test e2e gen` → `turbo run …`), `pnpm-workspace.yaml` with packages `apps/web/*`, `packages/*`, `services/*`, `tooling/*` and a `catalog:` declaring every third-party version once (React 19, react-dom, @tanstack/react-router + router-plugin, @tanstack/react-query, @tanstack/react-form, @tanstack/react-table, zod, zustand, @base-ui-components/react, tailwindcss v4, recharts, monaco-editor, vite, @vitejs/plugin-react, babel-plugin-react-compiler, typescript, vitest, @testing-library/react, msw, @playwright/test, eslint, eslint-plugin-boundaries, @opentelemetry/api + sdk-trace-web + exporter-trace-otlp-http), `.npmrc` equivalent settings inside `pnpm-workspace.yaml` (strict peer deps, no hoisting of undeclared deps), `turbo.json` (tasks build/lint/typecheck/test/e2e/gen with correct `dependsOn` and outputs, local cache; remote cache opt-in via env). `tooling/`: `tsconfig` (base strict, `react-library`, `vite-app` presets), `eslint` (flat config; eslint-plugin-boundaries encoding the rules in FRONTEND.md §4 for element types app, api, features, ui, contracts, platform, testing; no default-export barrels; React hooks rules), `tailwind` preset package (consumes tokens from `@forge-qa/ui/tokens`), `vite` preset (React plugin with React Compiler on, TanStack Router plugin option, env handling, OTLP proxy for dev). Add `scripts/check-boundaries.mjs` that verifies package.json dependency graphs obey the same rules (the second check). Scaffold the console package so later tickets can work in parallel: `apps/web/console/package.json` (@forge-qa/console, dependencies as `"catalog:"`), `vite.config.ts` on the vite preset, `index.html`, `tsconfig.json`, and a placeholder `src/main.tsx` that U-001 replaces. Wire `make check` to run `pnpm turbo run lint typecheck test` when `package.json` exists.

**Acceptance criteria**

- **AC-1** [happy] Given a clean checkout, when `pnpm install --frozen-lockfile && pnpm turbo run build lint typecheck test` runs at the repo root, then it succeeds on the empty workspace (tooling packages build, zero lint errors) and a second run is fully cached (turbo reports all tasks as cache hits).
- **AC-2** [negative] Given a fixture package of type `ui` that imports from `@forge-qa/contracts`, when `pnpm turbo run lint` runs, then eslint-plugin-boundaries fails naming the file and the rule `ui → platform only`; given the same edge declared in package.json, then `node scripts/check-boundaries.mjs` fails.
- **AC-3** [edge] Given a package that declares `"zod": "^3.22.0"` directly instead of `"catalog:"`, when the catalog check runs in lint, then it fails with 'declare third-party versions in pnpm-workspace.yaml catalog'.
- **AC-4** [happy] Given `pnpm turbo run test` (pnpm test) and `make check`, when run, then the boundary fixtures, catalog check and preset smoke tests pass and make check includes the front-end tasks.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: pnpm, Turborepo, Vite, React 19, TanStack Router, TanStack Query, TanStack Form, Zod, Zustand, Base UI, shadcn, Tailwind v4, Vitest, MSW, Playwright

**Implementer notes.** Keep the React Compiler babel plugin in the vite preset so every app and a future WXT extension share it. Remote Turborepo cache is optional (TURBO_TOKEN/TURBO_TEAM env); CI must pass without it. Do not create packages/api or packages/features (FRONTEND.md §2).

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-020/` · technical `docs/technical/console/front-end-workspace.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-020/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/front-end-workspace.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [Front-end platform architecture (source of record)](FORGEQA/spec/frontend-platform-architecture.html), [SCREENS](FORGEQA/spec/SCREENS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-016 — packages/contracts: Zod schemas generated from spec/openapi, drift check

**Layer** ui · **Priority** Highest · **Wave** 3 · **Blocked by** U-020, U-018  
**Lock units** `packages/contracts`, `tasks/U-016`, `docs/technical/console/packages-contracts.md`

**Why.** The console must parse every API response at the HTTP boundary so a server change fails loudly in one place instead of as a blank screen deep in a page. FORGE-QA already has an OpenAPI specification, so the architecture's rule applies: generate the Zod contracts from it, keep them in one package, and fail CI when the spec and the schemas drift.

**What.** Create `packages/contracts` (`@forge-qa/contracts`): a `gen` task that reads api/openapi/forge-qa.yaml, forge-qa-console.yaml, forge-qa-manual.yaml and forge-qa-ext.yaml (merged in the same order A-024 merges them) and generates Zod schemas + inferred TypeScript types per resource with a pinned generator (orval in zod mode; record the choice in RESULT.json), output checked in under `src/generated/<resource>.ts`; hand-written `src/refine/` for the few refinements the spec cannot express (e.g. cursor format, micros as bigint-safe numbers), applied on top of generated schemas without editing them; subpath exports per resource (`@forge-qa/contracts/runs`, `/tickets`, `/manual`, `/voice` …) plus `@forge-qa/contracts/errors` (the error body) and `/pagination`; `parse(schema, data)` returning `Result<T, ContractError>` from `@forge-qa/platform/result`; a drift test that regenerates into a temp dir and diffs against `src/generated` (CI fails on drift); a coverage test asserting every console-facing OpenAPI path has a request/response schema export. Depends only on `@forge-qa/platform` (result, utils).

**Acceptance criteria**

- **AC-1** [happy] Given the run-pass fixture JSON from fixtures/data, when parsed with `RunDetailSchema` from `@forge-qa/contracts/runs`, then it returns ok with typed fields (overall 'pass', stages length 13).
- **AC-2** [negative] Given a response missing `overall`, when parsed, then `parse` returns an error listing the path `overall` and never throws.
- **AC-3** [edge] Given a new field added to forge-qa-console.yaml without running `pnpm turbo run gen`, when the drift test runs, then it fails naming the changed file; after regeneration it passes.
- **AC-4** [happy] Given `pnpm --filter @forge-qa/contracts test` (pnpm test), when run, then parse, drift and path-coverage tests pass and lint confirms the package imports only @forge-qa/platform.

**Technical.** API: consumes api/openapi/*.yaml (no runtime API) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: orval, zod

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-016/` · technical `docs/technical/console/packages-contracts.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-016/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/packages-contracts.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [Front-end platform architecture (source of record)](FORGEQA/spec/frontend-platform-architecture.html), [SCREENS](FORGEQA/spec/SCREENS.md), [OpenAPI core](api/openapi/forge-qa.yaml), [OpenAPI console](api/openapi/forge-qa-console.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-018 — packages/platform: HTTP client, auth core + adapters, SSE, telemetry, result

**Layer** ui · **Priority** Highest · **Wave** 2 · **Blocked by** U-020  
**Lock units** `packages/platform`, `tasks/U-018`, `docs/technical/console/packages-platform.md`

**Why.** Every screen talks to the API, streams run events and reports errors. Putting transport, auth, SSE and telemetry behind one small platform package keeps pages simple, keeps vendor SDKs out of app code, and makes the same code usable later from a Chrome extension worker, which the architecture requires.

**What.** Create `packages/platform` (`@forge-qa/platform`, depends on nothing internal) with subpath exports: `result` (`Result<T,E>`, `ok`, `err`, helpers); `utils` (formatters for USD micros, durations, dates; `assertNever`); `http` (createHttpClient({fetch, baseUrl, getToken, getProject, telemetry}) — injected fetch and token provider; adds `Authorization: Bearer`, `X-Forge-Project`, `Idempotency-Key` helper for POST, `traceparent` from telemetry; cursor pagination helper; parses the JSON body with a caller-supplied schema and returns `Result<T, ApiError>` mapping 401/403/404/409/422/429/5xx to typed errors; retries only idempotent GETs on 502/503/504 with backoff); `auth` (core: token lifecycle, 401 → `onUnauthorized`, API-key login exchange, sign-out clearing caches via a hook; adapters: `webSessionAdapter` (memory + sessionStorage) and an `extensionStorageAdapter` interface stub for later); `sse` (EventSource wrapper with Last-Event-ID resume, heartbeat timeout 45 s → stale, reconnect backoff, typed event parsing via schema); `telemetry` (OpenTelemetry web wrapper: `init({serviceName:'forge-qa-console', otlpUrl})`, `span`, `event`, `error`, page-view helper; the ONLY place @opentelemetry/* is imported); `flags` (read flags from `/v1/config` payload or env; typed getters). No React imports in platform except the `react` subpath: `HttpClientProvider` + `useHttp()` (so API hooks get the client from context, not from an app file), `useSSE`, and `AuthProvider` + `useSession()`.

**Acceptance criteria**

- **AC-1** [happy] Given a mocked fetch and token provider, when `client.get('/v1/runs/r1', RunSchema)` is called with project p-hos, then the request carries Bearer, X-Forge-Project=p-hos and a traceparent header, and the parsed body is returned as ok.
- **AC-2** [negative] Given the server returns 401, when any request runs, then `onUnauthorized` fires once, the result is err(Unauthorized) and no exception escapes; a 404 maps to err(NotFound) with the request path.
- **AC-3** [edge] Given an SSE stream that drops after event id 41, when it reconnects, then it sends Last-Event-ID: 41 and emits status 'reconnecting' then 'open'; with no heartbeat for 45 s it emits 'stale'.
- **AC-4** [negative] Given a source file outside packages/platform/telemetry that imports @opentelemetry/api, when lint runs, then it fails with 'import telemetry through @forge-qa/platform/telemetry'.
- **AC-5** [happy] Given `pnpm --filter @forge-qa/platform test` (pnpm test), when run, then http, auth, sse, telemetry, flags and result tests pass with zero internal imports.

**Technical.** API: client for every /v1/* path; no server change · Migration: none · Idempotency: n/a · Config keys: — · Vendors: @opentelemetry/api, @opentelemetry/sdk-trace-web

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-018/` · technical `docs/technical/console/packages-platform.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-018/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/packages-platform.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [Front-end platform architecture (source of record)](FORGEQA/spec/frontend-platform-architecture.html), [SCREENS](FORGEQA/spec/SCREENS.md), [UNPACK_TOKEN](FORGEQA/spec/UNPACK_TOKEN.md), [OTEL](docs/technical/contracts/OTEL.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-015 — packages/ui: tokens, vendored shadcn on Base UI, Tailwind v4 preset, patterns

**Layer** ui · **Priority** Highest · **Wave** 2 · **Blocked by** U-020  
**Lock units** `packages/ui`, `tasks/U-015`, `docs/technical/console/packages-ui.md`

**Why.** All 32 screens share one visual language: brand tokens, accessible primitives and a small set of patterns (tables, evidence viewers, editors, status chips). Owning them once in packages/ui lets fifteen page tickets build in parallel without copying components, keeps accessibility and theming consistent, and lets the Forge Console mount and any later extension render the same components.

**What.** Create `packages/ui` (`@forge-qa/ui`, depends only on `@forge-qa/platform` for tokens/utils): `tokens` (CSS variables + TS export for brand ink #182A2E, paper #F7FAFA, teal #0B6E6E, ground #0E1719, mint #43B3AD, line #D5DEDE, fail #8B2E2E, risk #9A6212, light + dark, IBM Plex Sans/Mono), consumed by the Tailwind v4 preset in tooling; `primitives`: shadcn components vendored on Base UI (button, input, select, checkbox, radio, switch, dialog, drawer, popover, tooltip, menu, tabs, toast, badge, card, table, skeleton, separator, scroll-area) with a `PortalContainerProvider` so dialogs/menus/tooltips mount into a supplied container (shadow-root safe); `patterns`: AppShell, SideNav, ProjectSwitcher (props only), PageHeader, DataTable (TanStack Table + CSV export callback prop), StatusChip (pass/fail/risk/kicked_back/awaiting/untested), StageTimeline, AcMatrix, EvidenceViewer (junit tree, video with WebVTT chapters, log excerpt, transcript two-column), JsonView, Markdown (sanitized), CodeEditor/DiffEditor (Monaco, lazy), Chart (Recharts), CostBar, Countdown, EmptyState/ErrorState/Forbidden/Loading; `forms`: TanStack Form field bindings with Zod validators (text, select, multi, yaml, secret-write-only). All user-facing text is passed as props (i18n-ready). A gallery (`pnpm --filter @forge-qa/ui gallery`, Vite dev page) renders every component with fixtures; Playwright screenshot baselines of the gallery under `packages/ui/tests/visual`; axe checks per component. Vendored components carry a header comment with the upstream shadcn version; updates are reviewed PRs. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/00-shell-and-states.html (+ .png) = screen 00 Shell, project switcher and page states at /qa/login + shell. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given every exported primitive and pattern, when the axe test renders its fixture in light and dark themes, then zero serious or critical violations are reported.
- **AC-2** [edge] Given a Dialog rendered inside a shadow root with PortalContainerProvider pointing at that root, when opened, then its content mounts inside the shadow root and focus is trapped there, not in document.body.
- **AC-3** [negative] Given a change to StatusChip colours, when the Playwright visual test runs against the gallery, then it fails with a diff until the baseline is updated with the documented command.
- **AC-4** [edge] Given the EvidenceViewer with a junit fixture with nested suites and one failure and a WebVTT chapters fixture, when rendered, then the tree shows statuses with the failure expandable and selecting a chapter seeks the video.
- **AC-5** [happy] Given `pnpm --filter @forge-qa/ui test lint typecheck` (pnpm test), when run, then component, a11y, portal and visual tests pass and lint confirms ui imports nothing but @forge-qa/platform.

**Technical.** API: none (props only; no transport, contracts or auth) · Migration: none · Idempotency: n/a · Config keys: — · Vendors: shadcn, Base UI, Tailwind v4, TanStack Table, Recharts, Monaco, axe-core

**UI.** Design: `FORGEQA/ui/screens/00-shell-and-states.png` · Screens: Shell, project switcher and page states (/qa/login + shell) — FORGEQA/ui/screens/00-shell-and-states.html / .png · Routes: gallery (packages/ui dev page) · States: all component states via fixtures, light, dark

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-015/` · technical `docs/technical/console/packages-ui.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-015/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/packages-ui.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [Front-end platform architecture (source of record)](FORGEQA/spec/frontend-platform-architecture.html), [SCREENS](FORGEQA/spec/SCREENS.md), [Screen 00 · Shell, project switcher and page states (PNG)](FORGEQA/ui/screens/00-shell-and-states.png), [Screen 00 · Shell, project switcher and page states (HTML)](FORGEQA/ui/screens/00-shell-and-states.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-019 — packages/testing + services/mock-api: MSW handlers, fixtures, local API

**Layer** ui · **Priority** Highest · **Wave** 4 · **Blocked by** U-016  
**Lock units** `packages/testing`, `services/mock-api`, `tasks/U-019`, `docs/technical/console/packages-testing-services-mock-api.md`

**Why.** Page tickets start before the real API endpoints they call are merged. They need realistic, contract-valid responses in unit tests and a local API for development and Playwright, and both must fail when they drift from the contracts, or the console will pass its tests against data the server never sends.

**What.** Create `packages/testing` (`@forge-qa/testing`): fixture builders per resource (runs, stages, verdicts, tickets, steps, queue items, manual reviews, evidence, approvals, clarifications, skills, strategies, memory, inventory, library, datasets, voice scenarios, repo tree, reports, audit, config, tenants) seeded from fixtures/data (run-pass.json, run-fail-not-queued.json, tokens.json, seed-projects.json) and validated at build time with `@forge-qa/contracts`; MSW handlers per resource (`handlers/runs.ts` …) including auth/project headers checks (401 without Bearer, 404 cross-project for tok-t1-loom), cursor pagination, SSE stream helper for run events, error-scenario switches (`?scenario=403|500|empty|slow`); `setupMsw()` for Vitest. Create `services/mock-api` (`@forge-qa/mock-api`): a small Node server (Hono) on :8787 that serves the same handlers over HTTP (via @mswjs/http-middleware or equivalent), CORS for :3100, seeded state resettable with `POST /__reset`, used by `pnpm --filter @forge-qa/console dev` and Playwright e2e. Every fixture and every mock response passes its contract schema; a test fails listing any that do not.

**Acceptance criteria**

- **AC-1** [happy] Given the MSW runs handler, when the console HTTP client requests GET /v1/runs/run-1 with tok-t1-qa and project p-hos, then the run-pass fixture is returned and parses with RunDetailSchema.
- **AC-2** [negative] Given a request with tok-t1-loom for a p-hos run, when served by mock-api, then it responds 404 with the contract error body (IDOR shape from idor-run.json).
- **AC-3** [edge] Given a fixture edited to set `overall: 'maybe'`, when `pnpm --filter @forge-qa/testing test` runs, then the contract validation test fails naming the fixture and path.
- **AC-4** [happy] Given `pnpm --filter @forge-qa/testing --filter @forge-qa/mock-api test` (pnpm test), when run, then fixture validation, handler, scenario-switch, SSE helper and mock-api reset tests pass.

**Technical.** API: mirrors /v1/* from api/openapi for tests and local dev · Migration: none · Idempotency: n/a · Config keys: — · Vendors: msw, hono

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-019/` · technical `docs/technical/console/packages-testing-services-mock-api.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-019/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/packages-testing-services-mock-api.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [Front-end platform architecture (source of record)](FORGEQA/spec/frontend-platform-architecture.html), [SCREENS](FORGEQA/spec/SCREENS.md), [FIXTURES](FORGEQA/spec/FIXTURES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-001 — Console app shell: TanStack Router SPA, providers, auth, switcher, nav

**Layer** ui · **Priority** Highest · **Wave** 5 · **Blocked by** U-015, U-016, U-018, U-019  
**Lock units** `apps/web/console/src/main.tsx`, `apps/web/console/src/app`, `apps/web/console/src/lib`, `apps/web/console/src/routes/__root.tsx`, `apps/web/console/src/routes/qa.tsx`, `apps/web/console/src/routes/qa_.login.tsx`, `apps/web/console/src/api/projects.ts`, `apps/web/console/src/api/skills.ts`, `apps/web/console/e2e`, `tasks/U-001`, `docs/technical/console/console-app-shell.md`, `docs/user/console/console-app-shell.md`, `docs/user/img/00-shell-and-states.png`

**Why.** Every screen shares one application shell: the router, providers, sign-in, the project switcher, navigation, error boundaries and the rule that server data, URL state and UI state each have one owner. Without it, each page ticket would reinvent them and the product would be single-tenant in practice, with blank pages on errors.

**What.** Build the console app in the package U-020 scaffolded (`apps/web/console`, `@forge-qa/console`) per FORGEQA/spec/FRONTEND.md §3 on the tooling vite preset; replace the placeholder `src/main.tsx` (React 19, React Compiler on, TanStack Router file-based with `routeTree.gen.ts` generated and gitignored). `src/app/`: providers (QueryClient with per-user cache cleared on sign-out and on project switch, auth, telemetry init, theme, PortalContainerProvider), router with root error boundary and root `notFoundComponent` rendering 'Coming soon · <route>' so the nav can list every screen before its page ticket lands. `src/lib/`: the app's HTTP client instance from `@forge-qa/platform/http` (base URL from env; mock-api :8787 in dev) handed to `HttpClientProvider`, and the session (web auth adapter + `AuthProvider`). Routes owned here: `__root.tsx`, `qa.tsx` (authenticated layout: AppShell header with logo, **project switcher** from GET /v1/projects persisted per user, approvals badge, user menu; SideNav grouped Work / Proof / System per SCREENS.md with skill-gated items — Voice hidden unless twoway enabled from GET /v1/skills), `qa_.login.tsx` (bearer paste + API-key login; dev fixture token picker). `src/api/projects.ts` and `src/api/skills.ts` (queries + key factories); everything else in `src/api/` belongs to U-017. States: 401 → login, 403 → Forbidden, cross-project 404 → 'not found in this project', loading skeletons. Playwright harness (`e2e/`) booting mock-api and visiting every route in the nav with zero console errors. Docs screenshots on the same harness (FORGEQA/spec/DOCS.md): `e2e/docs-shots.ts` + `e2e/shot-routes.ts` (one concrete URL per screen id in FORGEQA/ui/screens/screens.json, fixture ids from @forge-qa/testing) and a `docs:shots` script in the console package.json — `pnpm --filter @forge-qa/console docs:shots -- --only <id>[,<id>]` writes `docs/user/img/<id>-<slug>.png` deterministically (1440×900, DPR 1, fonts loaded, animations and caret off, fixed clock 2026-01-15T10:00:00Z, no `[aria-busy=true]` visible); a route still showing 'Coming soon' is skipped with a notice; `--check` re-captures to a temp dir and exits 1 on drift. Every console ticket uses it for its own screens; capture screen 00 for your user page. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/00-shell-and-states.html (+ .png) = screen 00 Shell, project switcher and page states at /qa/login + shell. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given projects HOS and LOOM for tok-t1-admin, when the switcher changes to LOOM, then subsequent requests carry X-Forge-Project=p-loom, every query is invalidated, and the selection survives a reload.
- **AC-2** [negative] Given the API returns 401, when any page loads, then the login route renders with no uncaught exception; given 403 the Forbidden state; given a cross-project 404 the not-found-in-project state.
- **AC-3** [edge] Given twoway-voice-e2e disabled for the project, when the nav renders, then the Voice item is absent; after enabling (MSW GET /v1/skills), it appears without reload via query invalidation.
- **AC-4** [edge] Given a nav link to /qa/voice before U-010 merges, when clicked, then the root notFoundComponent shows 'Coming soon · /qa/voice' inside the shell, not a blank page.
- **AC-5** [happy] Given `pnpm --filter @forge-qa/console test lint typecheck` (pnpm test) and the Playwright smoke against mock-api, when run, then shell, switcher, auth states, nav gating and not-found tests pass with zero console errors.

**Technical.** API: consumes GET /v1/projects, /v1/dashboard (badge), /v1/skills · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/00-shell-and-states.png` · Screens: Shell, project switcher and page states (/qa/login + shell) — FORGEQA/ui/screens/00-shell-and-states.html / .png · Routes: /qa (layout), /qa/login, not-found · States: no project, 401 login, 403 forbidden, 404 not in project, loading, coming soon

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-001/` · technical `docs/technical/console/console-app-shell.md` · user `docs/user/console/console-app-shell.md` · screenshots `docs/user/img/00-shell-and-states.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-001/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/console-app-shell.md` (how it works) and the user page `docs/user/console/console-app-shell.md` (how to use it); capture `docs/user/img/00-shell-and-states.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [Front-end platform architecture (source of record)](FORGEQA/spec/frontend-platform-architecture.html), [SCREENS](FORGEQA/spec/SCREENS.md), [Screen 00 · Shell, project switcher and page states (PNG)](FORGEQA/ui/screens/00-shell-and-states.png), [Screen 00 · Shell, project switcher and page states (HTML)](FORGEQA/ui/screens/00-shell-and-states.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-017 — Console api layer: TanStack Query queries, mutations, keys per resource

**Layer** ui · **Priority** Highest · **Wave** 5 · **Blocked by** U-016, U-018, U-019  
**Lock units** `apps/web/console/src/api/dashboard.ts`, `apps/web/console/src/api/queue.ts`, `apps/web/console/src/api/manual.ts`, `apps/web/console/src/api/tickets.ts`, `apps/web/console/src/api/steps.ts`, `apps/web/console/src/api/clarifications.ts`, `apps/web/console/src/api/approvals.ts`, `apps/web/console/src/api/runs.ts`, `apps/web/console/src/api/outputs.ts`, `apps/web/console/src/api/artifacts.ts`, `apps/web/console/src/api/inventory.ts`, `apps/web/console/src/api/library.ts`, `apps/web/console/src/api/datasets.ts`, `apps/web/console/src/api/strategies.ts`, `apps/web/console/src/api/memory.ts`, `apps/web/console/src/api/scout.ts`, `apps/web/console/src/api/areas.ts`, `apps/web/console/src/api/regression.ts`, `apps/web/console/src/api/schedules.ts`, `apps/web/console/src/api/voice.ts`, `apps/web/console/src/api/repo.ts`, `apps/web/console/src/api/reports.ts`, `apps/web/console/src/api/audit.ts`, `apps/web/console/src/api/setup.ts`, `apps/web/console/src/api/connectors.ts`, `apps/web/console/src/api/secrets.ts`, `apps/web/console/src/api/environments.ts`, `apps/web/console/src/api/models.ts`, `apps/web/console/src/api/config.ts`, `apps/web/console/src/api/notifications.ts`, `apps/web/console/src/api/api-keys.ts`, `apps/web/console/src/api/tenants.ts`, `tasks/U-017`, `docs/technical/console/console-api-layer.md`

**Why.** Pages must never build URLs, keys or invalidation rules themselves: when two pages cache the same resource under different keys, the console shows stale data after every action. One api file per resource, mirroring the contracts, gives every page the same queries, keys and invalidation, and lets thirteen page tickets run in parallel without touching shared files.

**What.** Create `apps/web/console/src/api/<resource>.ts` for every console-facing resource in api/openapi except projects and skills (U-001): dashboard, queue (work), manual (inbox, review, marks, evidence, submit), tickets, steps (revisions, comments, rework, accept), clarifications, approvals, runs (detail, stages, verdict, diff, ledger, bundle, applicability, selections, plan, events SSE), outputs, artifacts, inventory, library, datasets, strategies (+ versions, proposals), memory, scout, areas, regression, schedules, voice (scenarios, compile, run, routes, artifact sources), repo (tree, file, blame, PRs, search, propose), reports (ledger, trends, monthly, changelog, export), audit, setup, connectors, secrets, environments, models, config (+ revisions, rollback, sync), notifications, api-keys, tenants. Each file exports a key factory (`runsKeys.detail(id)` …), `queryOptions` builders, mutation hooks with explicit invalidation lists, and an SSE hook where the resource streams (`useRunEvents(id)` built on `@forge-qa/platform/sse`). Every response is parsed with `@forge-qa/contracts`; every mutation sends Idempotency-Key where the spec requires it. Hooks obtain the HTTP client with `useHttp()` from `@forge-qa/platform/react`, so this ticket runs in parallel with the shell (U-001) and never imports app files. A test per file runs its queries against MSW handlers from `@forge-qa/testing` with a test `HttpClientProvider`.

**Acceptance criteria**

- **AC-1** [happy] Given `useRunEvents('run-1')` with the MSW SSE helper emitting stage.completed S04, when subscribed, then the cached `runsKeys.stages('run-1')` data is updated in place without a refetch.
- **AC-2** [happy] Given the submit-review mutation succeeds, when it settles, then `manualKeys.inbox()`, `manualKeys.review(id)` and `dashboardKeys.summary()` are invalidated (asserted with a spy on the QueryClient).
- **AC-3** [negative] Given a response that fails its contract schema, when a query runs, then the query ends in error with a ContractError naming the path and telemetry.error is called once; no page receives unparsed data.
- **AC-4** [edge] Given a project switch, when the key factories are inspected, then every key includes the project id so caches for p-hos and p-loom never mix.
- **AC-5** [happy] Given `pnpm --filter @forge-qa/console test -- api` (pnpm test), when run, then every api file's query, mutation, invalidation and SSE tests pass against @forge-qa/testing handlers.

**Technical.** API: consumes every console-facing /v1/* path in api/openapi · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Do not edit src/api/projects.ts or src/api/skills.ts (U-001 owns them). Keys are arrays starting with the project id, then the resource name.

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-017/` · technical `docs/technical/console/console-api-layer.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-017/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/console-api-layer.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [Front-end platform architecture (source of record)](FORGEQA/spec/frontend-platform-architecture.html), [SCREENS](FORGEQA/spec/SCREENS.md), [OpenAPI console](api/openapi/forge-qa-console.yaml), [OpenAPI manual QA](api/openapi/forge-qa-manual.yaml), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-002 — Dashboard and Work queue screens with live stage chips

**Layer** ui · **Priority** High · **Wave** 6 · **Blocked by** U-017, U-001, A-003  
**Lock units** `apps/web/console/src/modules/dashboard-queue`, `apps/web/console/src/routes/qa.index.tsx`, `apps/web/console/src/routes/qa.queue.index.tsx`, `tasks/U-002`, `docs/technical/console/dashboard-work-queue-screens-live.md`, `docs/user/console/dashboard-work-queue-screens-live.md`, `docs/user/img/01-dashboard.png`, `docs/user/img/02-work-queue.png`

**Why.** The first two screens people open must answer 'what is happening and what needs me': in-flight runs, queue depths, last verdicts, cost against budget, integrity failures, open questions and approvals, and the agent's work queue with live stage progress — clearly separated from the human manual inbox.

**What.** Dashboard `/qa` bound to GET /v1/dashboard (auto-refresh 30 s + SSE nudges): tiles inFlight, workQueue by state, manualQueue pending/inReview/slaAtRisk (link to inbox), costToday/costMonth vs budget bar, integrityFailures7d, openClarifications, openApprovals, kickedBack7d, passRate30d, lastVerdicts list (ticket, pass, overall chip, time, link to run). Work queue `/qa/queue` bound to GET /v1/queue/work with filters state/phase, table columns ticket, pass, mode, phase, current stage chip (S00…S11 with live update via run SSE for visible rows), state, awaiting reason with deep link (clarification/approval), updated, actions (open run, cancel with confirm, resume when awaiting). Empty state copy 'No agent work — start a run from Tickets'. Both pages: loading/empty/error states; CSV export on the queue table; e2e Playwright smoke; component tests with dashboard and queue fixtures. FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/dashboard-queue/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.index.tsx`, `qa.queue.index.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/01-dashboard.html (+ .png) = screen 01 Dashboard at /qa; FORGEQA/ui/screens/02-work-queue.html (+ .png) = screen 02 Work queue (agent) at /qa/queue. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given the dashboard fixture, when /qa renders, then every tile shows the fixture value formatted (cost as USD from micros), the budget bar reflects costMonth/budget, and lastVerdicts rows link to /qa/runs/{id}.
- **AC-2** [happy] Given a running run in the work queue fixture, when the SSE mock emits stage.completed S04, then the row's stage chip updates to S04 without reload.
- **AC-3** [negative] Given a fail run in the work queue and an empty manual inbox, when /qa/queue renders, then the fail run is listed as kicked-back here and the Manual QA badge shows 0 (the two inboxes never mix).
- **AC-4** [edge] Given a run awaiting_clarification, when its row renders, then the awaiting reason links to /qa/clarifications?id=…, and the Cancel action opens a confirm dialog naming the ticket before POST /cancel.
- **AC-5** [happy] Given `pnpm --filter @forge-qa/console test -- Dashboard Queue`, when run, then component tests for tiles, formatting, filters, live chip update, empty/error states pass; Playwright smoke covers both routes.

**Technical.** API: consumes GET /v1/dashboard, GET /v1/queue/work, POST /v1/runs/{id}/cancel|resume, SSE · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/01-dashboard.png` · Screens: Dashboard (/qa) — FORGEQA/ui/screens/01-dashboard.html / .png; Work queue (agent) (/qa/queue) — FORGEQA/ui/screens/02-work-queue.html / .png · Routes: /qa, /qa/queue · States: loading, empty, error, live updating, awaiting deep links

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-002/` · technical `docs/technical/console/dashboard-work-queue-screens-live.md` · user `docs/user/console/dashboard-work-queue-screens-live.md` · screenshots `docs/user/img/01-dashboard.png`, `docs/user/img/02-work-queue.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-002/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/dashboard-work-queue-screens-live.md` (how it works) and the user page `docs/user/console/dashboard-work-queue-screens-live.md` (how to use it); capture `docs/user/img/01-dashboard.png`, `docs/user/img/02-work-queue.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [Screen 01 · Dashboard (PNG)](FORGEQA/ui/screens/01-dashboard.png), [Screen 01 · Dashboard (HTML)](FORGEQA/ui/screens/01-dashboard.html), [Screen 02 · Work queue (agent) (PNG)](FORGEQA/ui/screens/02-work-queue.png), [Screen 02 · Work queue (agent) (HTML)](FORGEQA/ui/screens/02-work-queue.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-003 — Manual QA inbox and Manual review page: marks, evidence upload, submit rules

**Layer** ui · **Priority** Highest · **Wave** 7 · **Blocked by** U-017, U-001, A-010, A-009  
**Lock units** `apps/web/console/src/modules/manual-qa`, `apps/web/console/src/routes/qa.queue.manual.index.tsx`, `apps/web/console/src/routes/qa.queue.manual.$id.tsx`, `tasks/U-003`, `docs/technical/console/manual-qa-inbox-manual-review.md`, `docs/user/console/manual-qa-inbox-manual-review.md`, `docs/user/img/02b-manual-qa-inbox.png`, `docs/user/img/02c-manual-review.png`

**Why.** Humans finish the loop here: only pass/risk runs appear, each opens a review where every AC is marked, evidence is attached and watched inline, and the overall verdict is submitted under the rule that pass cannot hide failed or untested ACs. Manual-only sessions start from the same inbox.

**What.** Inbox `/qa/queue/manual` bound to GET /v1/queue/manual: table ticket, pass, agent overall chip, origin, state, SLA countdown (red when overdue), assignee, actions Review / Claim / Start manual-only (dialog: ticket ref + comment → POST /v1/queue/manual/start). Review `/qa/queue/manual/:id` bound to GET /v1/queue/manual/{id}: header (ticket, pass, agent overall, links to run detail and evidence bundle), AC list with the AC text and the agent's per-AC status/evidence beside a human status control (untested/pass/fail/risk/blocked/na) and comment → PUT /acs (debounced, optimistic), evidence panel: drag-drop/upload (multipart to POST /evidence with kind + optional AC + caption; progress; client-side size/type checks mirroring the API limits), thumbnails for screenshots, inline video player, log viewer, delete (own or approver), per-AC filter; submit bar: Pass / Fail / Accept risk / Request test fix with comment field; Pass disabled while any required AC is untested/fail (tooltip lists them), Accept risk requires comment, Request test fix requires comment, empty evidence blocks Pass/Accept risk when the project requires evidence (message); after submit → toast + row leaves pending; 409/422 from the API rendered inline. Roles: viewer sees read-only. FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/manual-qa/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.queue.manual.index.tsx`, `qa.queue.manual.$id.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/02b-manual-qa-inbox.html (+ .png) = screen 02b Manual QA inbox at /qa/queue/manual; FORGEQA/ui/screens/02c-manual-review.html (+ .png) = screen 02c Manual review (one item) at /qa/queue/manual/:id. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given a review with 2 ACs, when the user marks both pass and uploads one PNG (mocked 201), then the Pass button enables, submit POSTs overall=pass, and the inbox row leaves pending.
- **AC-2** [negative] Given one AC untested, when the user hovers Pass, then it is disabled with a tooltip naming AC-2 and no POST /submit is made on click; Fail remains enabled.
- **AC-3** [negative] Given only a fail run exists in the work queue fixture, when /qa/queue/manual renders, then the list is empty with the copy 'Only pass and risk runs reach manual QA'.
- **AC-4** [edge] Given a 60 MiB file dropped, when validated client-side, then it is rejected with the limit message before any request; a 20 MiB mp4 uploads with progress and appears as a playable video.
- **AC-5** [edge] Given tok-t1-viewer, when the review renders, then status controls, upload and submit are disabled with a 'view only' notice.
- **AC-6** [happy] Given `pnpm --filter @forge-qa/console test -- ManualInbox ManualReview`, when run, then inbox table/SLA/actions, review marks, upload validation, submit rules and role gating tests pass; Playwright smoke covers both routes.

**Technical.** API: consumes forge-qa-manual.yaml + GET /v1/queue/manual, POST start/claim/accept/reject · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/02b-manual-qa-inbox.png` · Screens: Manual QA inbox (/qa/queue/manual) — FORGEQA/ui/screens/02b-manual-qa-inbox.html / .png; Manual review (one item) (/qa/queue/manual/:id) — FORGEQA/ui/screens/02c-manual-review.html / .png · Routes: /qa/queue/manual, /qa/queue/manual/:id · States: empty, pending, in review, overdue SLA, pass blocked, uploading, submitted, view only

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-003/` · technical `docs/technical/console/manual-qa-inbox-manual-review.md` · user `docs/user/console/manual-qa-inbox-manual-review.md` · screenshots `docs/user/img/02b-manual-qa-inbox.png`, `docs/user/img/02c-manual-review.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-003/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/manual-qa-inbox-manual-review.md` (how it works) and the user page `docs/user/console/manual-qa-inbox-manual-review.md` (how to use it); capture `docs/user/img/02b-manual-qa-inbox.png`, `docs/user/img/02c-manual-review.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [MANUAL-QA](FORGEQA/spec/MANUAL-QA.md), [Screen 02b · Manual QA inbox (PNG)](FORGEQA/ui/screens/02b-manual-qa-inbox.png), [Screen 02b · Manual QA inbox (HTML)](FORGEQA/ui/screens/02b-manual-qa-inbox.html), [Screen 02c · Manual review (one item) (PNG)](FORGEQA/ui/screens/02c-manual-review.png), [Screen 02c · Manual review (one item) (HTML)](FORGEQA/ui/screens/02c-manual-review.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-004 — Ticket workbench: paste/load, gate, code brief, steps editor, AI rework, Jira

**Layer** ui · **Priority** Highest · **Wave** 6 · **Blocked by** U-017, U-001, A-004, A-012, A-013  
**Lock units** `apps/web/console/src/modules/workbench`, `apps/web/console/src/routes/qa.tickets.new.tsx`, `apps/web/console/src/routes/qa.tickets.$ref.tsx`, `tasks/U-004`, `docs/technical/console/ticket-workbench.md`, `docs/user/console/ticket-workbench.md`, `docs/user/img/03-ticket-workbench.png`, `docs/user/img/03a-ticket-new.png`

**Why.** This is the daily screen for authors and QA: bring a ticket in (paste, JSON, file or Jira), see the gate result with one-click fixes, read the code brief, review the English test steps grouped by AC, comment, ask the AI to rework in plain English, compare revisions, accept, answer clarifications, push to Jira and run phases — all live.

**What.** `/qa/tickets/new`: tabs Paste markdown / Paste JSON (expanded schema) / Upload file / Load from Jira (key); template form fallback (Why, What, ACs with kind, optional sections collapsed) → POST /v1/tickets; `/qa/tickets/:ref`: header (ref, source, Jira link, gate status chip, latest steps revision/status, phase controls Run A / Run B / Run C (C disabled with reason when steps not accepted or no ref; ref/branch/PR input)); panels: **Gate** (CompletenessReport missing list with copy-to-clipboard fixes; AcAssessment table AC · problem · rewrite with 'apply rewrite' into the editor and 'post to Jira'), **Ticket editor** (form bound to PUT /v1/tickets/{ref} with strict toggle; AC numbering preserved; declined/proposed tags shown), **Code brief** (entry points, data structures, workflows with mermaid render, how-to, unknowns), **Steps** (revision selector; per-AC groups; step rows with preconditions/action/expected/data/kind/provedBy chips; inline edit → PUT new revision; per-step and whole-set comments; **Ask AI to rework** dialog with free-text instruction and scope pickers (ACs/steps) → POST /rework then live progress via SSE; side-by-side diff between any two revisions; Accept (approver) / Reject with reason), **Clarifications** (open questions with inline answer → POST answers), **Jira** (link/create/write-back history, 'would write' log for ticketless), **Runs** (list for the ticket with pass numbers), bundle download; everything updates via useSSE on the active run. FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/workbench/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.tickets.new.tsx`, `qa.tickets.$ref.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/03a-ticket-new.html (+ .png) = screen 03a New ticket at /qa/tickets/new; FORGEQA/ui/screens/03-ticket-workbench.html (+ .png) = screen 03 Ticket workbench at /qa/tickets/:ref. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given examples/pasted-ticket.md pasted, when Create is clicked, then POST /v1/tickets is called with source pasted, the workbench opens at /qa/tickets/LOCAL-1 and the editor shows Why/What/ACs parsed.
- **AC-2** [happy] Given a gate fixture with two missing items and one AC rewrite, when the Gate panel renders, then both items list heading + fix with copy buttons, and 'apply rewrite' replaces AC-2's text in the editor (number unchanged) and marks the form dirty.
- **AC-3** [happy] Given revision 1 in review, when the user opens Ask AI to rework, types 'split AC-2 into positive and negative steps', selects AC-2 and confirms, then POST /v1/steps/{id}/rework is called with instruction and scope, the panel shows 'reworking…' via SSE, and when revision 2 arrives the diff view highlights only AC-2 steps.
- **AC-4** [edge] Given the latest revision is in_review and pipeline.requireAcceptedSteps=true, when the Run C button renders, then it is disabled with tooltip 'accept test steps first'; after Accept (approver) it enables and asks for a branch/PR.
- **AC-5** [negative] Given tok-t1-qa (not approver), when the Steps panel renders, then Accept/Reject are hidden and edit/comment/rework remain; a 409 immutable from PUT is shown inline with the hint to replan.
- **AC-6** [edge] Given an open clarification with two questions, when the user answers question 1 inline, then POST answers is called with n=1 and the question shows the answer and actor; the run status chip changes when the resume event arrives.
- **AC-7** [happy] Given `pnpm --filter @forge-qa/console test -- Workbench`, when run, then create flows, gate panel, editor numbering, steps editor (edit/comment/rework/diff/accept), clarifications, Jira panel, phase controls and role gating tests pass; Playwright smoke covers both routes.

**Technical.** API: consumes /v1/tickets*, /v1/steps*, /v1/clarifications*, /v1/phases/run, /v1/runs/{id}/brief, SSE · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/03a-ticket-new.png` · Screens: New ticket (/qa/tickets/new) — FORGEQA/ui/screens/03a-ticket-new.html / .png; Ticket workbench (/qa/tickets/:ref) — FORGEQA/ui/screens/03-ticket-workbench.html / .png · Routes: /qa/tickets/new, /qa/tickets/:ref · States: no ticket, gate fail, gate pass, steps in review, reworking (live), accepted, rejected, clarification open, ticketless would-write, read-only role

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-004/` · technical `docs/technical/console/ticket-workbench.md` · user `docs/user/console/ticket-workbench.md` · screenshots `docs/user/img/03-ticket-workbench.png`, `docs/user/img/03a-ticket-new.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-004/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/ticket-workbench.md` (how it works) and the user page `docs/user/console/ticket-workbench.md` (how to use it); capture `docs/user/img/03-ticket-workbench.png`, `docs/user/img/03a-ticket-new.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [PIPELINE](FORGEQA/spec/PIPELINE.md), [Screen 03a · New ticket (PNG)](FORGEQA/ui/screens/03a-ticket-new.png), [Screen 03a · New ticket (HTML)](FORGEQA/ui/screens/03a-ticket-new.html), [Screen 03 · Ticket workbench (PNG)](FORGEQA/ui/screens/03-ticket-workbench.png), [Screen 03 · Ticket workbench (HTML)](FORGEQA/ui/screens/03-ticket-workbench.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-005 — Run detail and output previews: stages, AC matrix, evidence, integrity, diff

**Layer** ui · **Priority** Highest · **Wave** 6 · **Blocked by** U-017, U-001, A-020, A-014  
**Lock units** `apps/web/console/src/modules/run-detail`, `apps/web/console/src/routes/qa.runs.$id.index.tsx`, `apps/web/console/src/routes/qa.runs.$id.outputs.jira.tsx`, `apps/web/console/src/routes/qa.runs.$id.outputs.pr.tsx`, `apps/web/console/src/routes/qa.runs.$id.outputs.bundle.tsx`, `tasks/U-005`, `docs/technical/console/run-detail-output-previews.md`, `docs/user/console/run-detail-output-previews.md`, `docs/user/img/04-run-detail.png`, `docs/user/img/12-output-jira-comment.png`, `docs/user/img/13-output-pr-check.png`, `docs/user/img/14-output-bundle.png`

**Why.** A run must be explainable to anyone: which stage did what, how each AC was proven or not, which tests ran with which evidence, what integrity found, how this pass differs from the last, what it cost, and exactly what Jira and the PR received. The output previews prove that renders come from the bundle.

**What.** `/qa/runs/:id` bound to GET /v1/runs/{id}, /stages, /verdict, /diff, /ledger, /bundle, /applicability, /selections, SSE: header (ticket, pass, mode, overall chip, duration, cost, budget bar, actions cancel/resume/retest/replan/export zip); **Stages** timeline S00…S11 (+S03b) with status, duration, cost, expandable output JsonView (redacted), skipped reasons; **AC matrix** rows AC → status chip, steps revision, skills chips (link to Skills), cases with test names, evidence links (open inline: junit tree, video player with chapters from recordings, trace link, log excerpt, transcript replay for voice), analyst note; **Tests** table (all TestResults with classification, attempts, duration, evidence); **Integrity** list with check/pass/details and denied writes; **Gates** table value/threshold/pass; **Applicability** list with reasons and override control (PUT); **Selections** table with alternatives; **Pass diff** vs previous (newly failing/passing, coverage Δ, cost Δ); **Ledger** by stage/model/skill; **Bundle** file list with download; Output previews: `/qa/runs/:id/outputs/jira` (rendered Jira comment markdown from /v1/outputs/{id}/jira_comment), `/outputs/pr` (check status + comment), `/outputs/bundle` (file list + verdict.json viewer). Voice runs show the replay iframe (A-018). FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/run-detail/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.runs.$id.index.tsx`, `qa.runs.$id.outputs.jira.tsx`, `qa.runs.$id.outputs.pr.tsx`, `qa.runs.$id.outputs.bundle.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/04-run-detail.html (+ .png) = screen 04 Run detail at /qa/runs/:id; FORGEQA/ui/screens/12-output-jira-comment.html (+ .png) = screen 12 Output · Jira living comment at /qa/runs/:id/outputs/jira; FORGEQA/ui/screens/13-output-pr-check.html (+ .png) = screen 13 Output · PR check + comment at /qa/runs/:id/outputs/pr; FORGEQA/ui/screens/14-output-bundle.html (+ .png) = screen 14 Output · RunBundle at /qa/runs/:id/outputs/bundle. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given the run-pass fixture, when /qa/runs/run-1 renders, then the header shows overall PASS, the stage timeline lists 13 stages with statuses, and the AC matrix shows AC-1 and AC-3 with skill gotest-unit and evidence links.
- **AC-2** [happy] Given a run with a ui suite and recordings, when the user clicks a video evidence link, then an inline player opens with WebVTT chapters and clicking a chapter seeks the video (mocked media element).
- **AC-3** [edge] Given a run with integrity failures and a failed coverage gate, when the Integrity and Gates panels render, then the failing check and gate are highlighted with details and the overall chip is FAIL with the reason list.
- **AC-4** [edge] Given pass 2 with a diff fixture, when the Pass diff panel renders, then newly failing tests are listed in red with links, coverage Δ shows sign and percentage, and a 'compare with pass 1' link opens the previous run.
- **AC-5** [happy] Given /qa/runs/run-1/outputs/jira, when rendered, then the markdown body from /v1/outputs/{id}/jira_comment is displayed with the marker hidden and exactly one qa: label chip; the PR preview shows the check state.
- **AC-6** [negative] Given a cross-project run id, when the page loads, then the not-found-in-project state renders and no other requests are made.
- **AC-7** [happy] Given `pnpm --filter @forge-qa/console test -- RunDetail Outputs`, when run, then timeline, matrix, evidence viewers, integrity/gates, applicability override, diff, ledger, bundle and output previews tests pass; Playwright smoke covers the routes.

**Technical.** API: consumes /v1/runs/{id}*, /v1/outputs/{id}/{kind}, /v1/artifacts/{id}, SSE · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/04-run-detail.png` · Screens: Run detail (/qa/runs/:id) — FORGEQA/ui/screens/04-run-detail.html / .png; Output · Jira living comment (/qa/runs/:id/outputs/jira) — FORGEQA/ui/screens/12-output-jira-comment.html / .png; Output · PR check + comment (/qa/runs/:id/outputs/pr) — FORGEQA/ui/screens/13-output-pr-check.html / .png; Output · RunBundle (/qa/runs/:id/outputs/bundle) — FORGEQA/ui/screens/14-output-bundle.html / .png · Routes: /qa/runs/:id, /qa/runs/:id/outputs/jira, /qa/runs/:id/outputs/pr, /qa/runs/:id/outputs/bundle · States: running (live), awaiting, pass, fail, risk, kicked back, not rendered yet, cross-project 404

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-005/` · technical `docs/technical/console/run-detail-output-previews.md` · user `docs/user/console/run-detail-output-previews.md` · screenshots `docs/user/img/04-run-detail.png`, `docs/user/img/12-output-jira-comment.png`, `docs/user/img/13-output-pr-check.png`, `docs/user/img/14-output-bundle.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-005/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/run-detail-output-previews.md` (how it works) and the user page `docs/user/console/run-detail-output-previews.md` (how to use it); capture `docs/user/img/04-run-detail.png`, `docs/user/img/12-output-jira-comment.png`, `docs/user/img/13-output-pr-check.png`, `docs/user/img/14-output-bundle.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [Screen 04 · Run detail (PNG)](FORGEQA/ui/screens/04-run-detail.png), [Screen 04 · Run detail (HTML)](FORGEQA/ui/screens/04-run-detail.html), [Screen 12 · Output · Jira living comment (PNG)](FORGEQA/ui/screens/12-output-jira-comment.png), [Screen 12 · Output · Jira living comment (HTML)](FORGEQA/ui/screens/12-output-jira-comment.html), [Screen 13 · Output · PR check + comment (PNG)](FORGEQA/ui/screens/13-output-pr-check.png), [Screen 13 · Output · PR check + comment (HTML)](FORGEQA/ui/screens/13-output-pr-check.html), [Screen 14 · Output · RunBundle (PNG)](FORGEQA/ui/screens/14-output-bundle.png), [Screen 14 · Output · RunBundle (HTML)](FORGEQA/ui/screens/14-output-bundle.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-006 — Plan review: cases, RTM, applicability overrides, selections, approve/rework

**Layer** ui · **Priority** High · **Wave** 6 · **Blocked by** U-017, U-001, A-011, A-014  
**Lock units** `apps/web/console/src/modules/plan-review`, `apps/web/console/src/routes/qa.runs.$id.plan.tsx`, `tasks/U-006`, `docs/technical/console/plan-review.md`, `docs/user/console/plan-review.md`, `docs/user/img/05-plan-review.png`

**Why.** Before tests are written a reviewer must be able to see the plan as a matrix — AC to steps to skill to asset decision — understand why a test kind applies or not, see the alternatives for each skill choice, and approve or send it back with a reason. Approving air is not allowed.

**What.** `/qa/runs/:id/plan` bound to GET /v1/runs/{id}/plan, /applicability, /selections, POST plan: header with approval state and actions Approve / Request rework (reason required; scope hint); **RTM** grid AC × cases with skill chips, decision (reuse/amend/new/skip) and priority; **Cases** table (kind, target, steps preview, expected, data, environment, skill, strategy, asset link); **Applicability** panel: each kind with applicable/reason/source and an override toggle + reason (PUT; disabled with 'stage passed' after S06); **Selections** table with score, reasons and alternatives (why not); **Gates & estimates** (exit criteria, authoring/execution minutes, cost estimate vs budget); **Not applicable** list with reasons (e.g. 'voice: no voice surfaces'); links to the steps editor. Approver role gates the actions; others see read-only. FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/plan-review/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.runs.$id.plan.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/05-plan-review.html (+ .png) = screen 05 Plan review at /qa/runs/:id/plan. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given a plan fixture with 5 cases over 3 ACs, when the page renders, then the RTM shows every AC with ≥ 1 case and each case chip links to its skill; the not-applicable list shows 'voice: not applicable — no voice surfaces'.
- **AC-2** [happy] Given tok-t1-approver, when Approve is clicked, then POST plan {decision:approve} is called and the header shows approved with actor; Request rework without a reason keeps the button disabled.
- **AC-3** [edge] Given the run is before S06 and voice applicable=false, when the user toggles voice on with a reason, then PUT applicability is called and the row shows source human; after S06 the toggle is disabled with the stage-passed tooltip.
- **AC-4** [edge] Given selections with alternatives, when a row is expanded, then alternatives list skill, score and whyNot text.
- **AC-5** [happy] Given `pnpm --filter @forge-qa/console test -- PlanReview`, when run, then RTM rendering, actions/role gating, applicability override, selections and estimates tests pass; Playwright smoke covers the route.

**Technical.** API: consumes GET/POST /v1/runs/{id}/plan, GET/PUT /v1/runs/{id}/applicability, GET /v1/runs/{id}/selections · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/05-plan-review.png` · Screens: Plan review (/qa/runs/:id/plan) — FORGEQA/ui/screens/05-plan-review.html / .png · Routes: /qa/runs/:id/plan · States: no plan yet, pending approval, approved, rework requested, read-only

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-006/` · technical `docs/technical/console/plan-review.md` · user `docs/user/console/plan-review.md` · screenshots `docs/user/img/05-plan-review.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-006/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/plan-review.md` (how it works) and the user page `docs/user/console/plan-review.md` (how to use it); capture `docs/user/img/05-plan-review.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [Screen 05 · Plan review (PNG)](FORGEQA/ui/screens/05-plan-review.png), [Screen 05 · Plan review (HTML)](FORGEQA/ui/screens/05-plan-review.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-007 — Inventory, Library and Datasets screens

**Layer** ui · **Priority** High · **Wave** 6 · **Blocked by** U-017, U-001, A-017, A-006, A-022  
**Lock units** `apps/web/console/src/modules/inventory-library-datasets`, `apps/web/console/src/routes/qa.inventory.tsx`, `apps/web/console/src/routes/qa.library.tsx`, `apps/web/console/src/routes/qa.datasets.tsx`, `tasks/U-007`, `docs/technical/console/inventory-library-datasets-screens.md`, `docs/user/console/inventory-library-datasets-screens.md`, `docs/user/img/06-test-inventory.png`, `docs/user/img/17-library.png`, `docs/user/img/24-datasets.png`

**Why.** Reuse is only real when humans can see what exists: the raw test inventory with flake heat and AC mapping, the curated library of approved assets with provenance and statistics, and the synthetic datasets tests depend on. These screens turn the reuse engine's decisions into something a QA lead can curate.

**What.** Inventory `/qa/inventory` (GET /v1/inventory; filters path/kind/minFlake; columns file, framework, kind, areas, AC map (editable chips → PUT/DELETE acmap), flake score heat cell, last seen; Rebuild button → POST rebuild with progress). Library `/qa/library` (GET /v1/library + /search; filters status/kind/skill/area; semantic search box (AC text) showing scores; columns name, kind, skill, approval chip, stats uses/passes/fails/flakes, last used; row drawer: provenance (run, ticket, steps rev, ACs with links), versions with diff link, actions Approve / Retire / Reinstate with reason (approver)). Datasets `/qa/datasets` (GET /v1/datasets; columns name, version, rows, fingerprint, created; Generate dialog (name, schema editor with Monaco + validation, seed, rows) → POST; Regenerate; Download 302). All with loading/empty/error states and CSV export. FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/inventory-library-datasets/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.inventory.tsx`, `qa.library.tsx`, `qa.datasets.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/06-test-inventory.html (+ .png) = screen 06 Test inventory at /qa/inventory; FORGEQA/ui/screens/17-library.html (+ .png) = screen 17 Approved test library at /qa/library; FORGEQA/ui/screens/24-datasets.html (+ .png) = screen 24 Synthetic datasets at /qa/datasets. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given the inventory fixture, when /qa/inventory renders, then rows show flake heat cells coloured by score and adding an AC chip calls PUT acmap with acId and ticketRef.
- **AC-2** [happy] Given /qa/library and a search for 'retention trims entries', when submitted, then POST /v1/library/search is called and results render with scores; opening a row shows provenance links to the run and ticket.
- **AC-3** [negative] Given tok-t1-qa, when a library row drawer opens, then Approve/Retire are hidden; given tok-t1-approver, then Approve posts approval approved with the reason.
- **AC-4** [edge] Given the Generate dialog with an invalid schema (unknown generator), when submitted, then the API 422 message is shown next to the schema editor at the pointer; a valid submission adds the row.
- **AC-5** [happy] Given `pnpm --filter @forge-qa/console test -- Inventory Library Datasets`, when run, then all three screens' tables, filters, drawers, actions and dialogs pass; Playwright smoke covers the routes.

**Technical.** API: consumes /v1/inventory*, /v1/library*, /v1/datasets* · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/06-test-inventory.png` · Screens: Test inventory (/qa/inventory) — FORGEQA/ui/screens/06-test-inventory.html / .png; Approved test library (/qa/library) — FORGEQA/ui/screens/17-library.html / .png; Synthetic datasets (/qa/datasets) — FORGEQA/ui/screens/24-datasets.html / .png · Routes: /qa/inventory, /qa/library, /qa/datasets · States: empty, loaded, rebuilding, search results, drawer, generate dialog

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-007/` · technical `docs/technical/console/inventory-library-datasets-screens.md` · user `docs/user/console/inventory-library-datasets-screens.md` · screenshots `docs/user/img/06-test-inventory.png`, `docs/user/img/17-library.png`, `docs/user/img/24-datasets.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-007/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/inventory-library-datasets-screens.md` (how it works) and the user page `docs/user/console/inventory-library-datasets-screens.md` (how to use it); capture `docs/user/img/06-test-inventory.png`, `docs/user/img/17-library.png`, `docs/user/img/24-datasets.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [STRATEGIES](FORGEQA/spec/STRATEGIES.md), [Screen 06 · Test inventory (PNG)](FORGEQA/ui/screens/06-test-inventory.png), [Screen 06 · Test inventory (HTML)](FORGEQA/ui/screens/06-test-inventory.html), [Screen 17 · Approved test library (PNG)](FORGEQA/ui/screens/17-library.png), [Screen 17 · Approved test library (HTML)](FORGEQA/ui/screens/17-library.html), [Screen 24 · Synthetic datasets (PNG)](FORGEQA/ui/screens/24-datasets.png), [Screen 24 · Synthetic datasets (HTML)](FORGEQA/ui/screens/24-datasets.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-008 — Strategies (editor, versions, proposals review) and Skills screens

**Layer** ui · **Priority** High · **Wave** 6 · **Blocked by** U-017, U-001, A-016, A-005  
**Lock units** `apps/web/console/src/modules/strategies-skills`, `apps/web/console/src/routes/qa.strategies.index.tsx`, `apps/web/console/src/routes/qa.strategies.$key.tsx`, `apps/web/console/src/routes/qa.strategies.proposals.tsx`, `apps/web/console/src/routes/qa.skills.tsx`, `tasks/U-008`, `docs/technical/console/strategies-editor-versions-proposals-review.md`, `docs/user/console/strategies-editor-versions-proposals-review.md`, `docs/user/img/16-strategies.png`, `docs/user/img/18-skills.png`

**Why.** The learning QA system needs a human face: see and tune strategies as forms or YAML with history, review proposals with their evidence and drafted skill folders, enable, pin, import and self-test skills, read SKILL.md, and be stopped from deleting anything still in use.

**What.** Strategies `/qa/strategies` (GET /v1/strategies): list with status/uses; editor (form for appliesWhen/weights/pins/require/forbid/costCeiling with skill pickers + Monaco YAML tab kept in sync; zod validation mirroring strategy.json) → POST/PUT; versions tab (GET /versions with side-by-side diff, rollback via config revision); retire; **Proposals** tab (GET /v1/strategies/proposals; filters kind/status; detail: evidence list with run/case links and excerpts, draft view — strategy body diff or skill folder tree with SKILL.md/skill.yaml preview from the zip key — and actions Approve / Reject / Request changes with comment (project_admin)); 'Propose in English' box → POST proposals {text}; selections explorer (runId input → GET selections). Skills `/qa/skills` (GET /v1/skills/catalog + /v1/skills): two views catalog vs project; per skill enable toggle, version pin select, maturity chip, proves chips, cost class, origin; detail drawer: manifest JsonView, SKILL.md Markdown, examples, selftest button → POST selftest with SSE progress and result; Import dialog (zip upload or git URL) with validation errors; Delete with guard message (409 counts) and Deprecate for bundled (platform_admin). FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/strategies-skills/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.strategies.index.tsx`, `qa.strategies.$key.tsx`, `qa.strategies.proposals.tsx`, `qa.skills.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/16-strategies.html (+ .png) = screen 16 Test strategies at /qa/strategies; FORGEQA/ui/screens/18-skills.html (+ .png) = screen 18 Skills at /qa/skills. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given the strategies fixture, when a strategy is opened, then the form and YAML tabs show the same body and editing a weight in the form updates the YAML; saving calls PUT with the validated body.
- **AC-2** [happy] Given a proposal kind repeated_verifier with a draft zip, when opened, then the folder tree renders with skill.yaml and SKILL.md previews and the evidence list links to three runs; Approve (project_admin) posts the decision.
- **AC-3** [negative] Given tok-t1-approver, when a proposal is opened, then Approve/Reject are hidden with a note that project admins decide; Propose in English is available to qa.
- **AC-4** [edge] Given twoway-voice-e2e disabled, when the toggle is switched on and the API returns an approval-required response, then a banner explains the costly skill approval and links to Approvals.
- **AC-5** [edge] Given Delete on a referenced imported skill, when the API returns 409 with counts, then the dialog shows the counts and suggests Deprecate.
- **AC-6** [happy] Given `pnpm --filter @forge-qa/console test -- Strategies Skills`, when run, then editor sync, versions diff, proposals review, selections explorer, skills toggles/pins/import/selftest/delete-guard tests pass; Playwright smoke covers the routes.

**Technical.** API: consumes /v1/strategies*, /v1/skills* · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/16-strategies.png` · Screens: Test strategies (/qa/strategies) — FORGEQA/ui/screens/16-strategies.html / .png; Skills (/qa/skills) — FORGEQA/ui/screens/18-skills.html / .png · Routes: /qa/strategies, /qa/strategies/:key, /qa/strategies/proposals, /qa/skills · States: empty, editing, invalid, versions, proposal review, selftest running, delete guarded

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-008/` · technical `docs/technical/console/strategies-editor-versions-proposals-review.md` · user `docs/user/console/strategies-editor-versions-proposals-review.md` · screenshots `docs/user/img/16-strategies.png`, `docs/user/img/18-skills.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-008/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/strategies-editor-versions-proposals-review.md` (how it works) and the user page `docs/user/console/strategies-editor-versions-proposals-review.md` (how to use it); capture `docs/user/img/16-strategies.png`, `docs/user/img/18-skills.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [STRATEGIES](FORGEQA/spec/STRATEGIES.md), [SKILLS](FORGEQA/spec/SKILLS.md), [Screen 16 · Test strategies (PNG)](FORGEQA/ui/screens/16-strategies.png), [Screen 16 · Test strategies (HTML)](FORGEQA/ui/screens/16-strategies.html), [Screen 18 · Skills (PNG)](FORGEQA/ui/screens/18-skills.png), [Screen 18 · Skills (HTML)](FORGEQA/ui/screens/18-skills.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-009 — Memory, Scout review, Areas & regression and Schedules screens

**Layer** ui · **Priority** High · **Wave** 6 · **Blocked by** U-017, U-001, A-015, A-017  
**Lock units** `apps/web/console/src/modules/memory-scout-areas`, `apps/web/console/src/routes/qa.memory.tsx`, `apps/web/console/src/routes/qa.scout.tsx`, `apps/web/console/src/routes/qa.areas.tsx`, `apps/web/console/src/routes/qa.schedules.tsx`, `tasks/U-009`, `docs/technical/console/memory-scout-review-areas-regression.md`, `docs/user/console/memory-scout-review-areas-regression.md`, `docs/user/img/19-memory.png`, `docs/user/img/20-scout.png`, `docs/user/img/21-areas-regression.png`

**Why.** How the agent understands a project must be visible and editable: memory entries by section with confidence and provenance, scout proposals as a diff to apply, the area taxonomy whose rules drive tagging and regression, regression plans with schedules and history. These are the knobs a QA lead turns weekly.

**What.** Memory `/qa/memory` (GET /v1/memory/entries): section tabs in the fixed order, entries with status chip (active/proposed/stale/retired), confidence bar, use count, provenance popover (source kind, run link, actor), actions confirm/reject (proposed), edit/add (Markdown), retire; 'Render MEMORY.md' view with copy; Import dialog (paste/upload markdown → proposals); Sync (push/pull) when configured. Scout `/qa/scout` (POST /v1/scout, GET /v1/scout/{id}): run button with live progress (SSE on scout.finished), report summary (languages, frameworks, services, capabilities), proposals list grouped by kind with diff state (new/unchanged/conflict) and checkboxes → Apply selected (POST apply); history of scout runs. Areas `/qa/areas` (GET/POST/PUT/DELETE /v1/areas): tree editor (slug, title, parent, rules: path globs, symbol prefixes, OpenAPI tags, keywords; flags voice/include_in_full/nightly) with validation; Regression plans (GET/POST/PUT/DELETE /v1/regression/plans): editor (kind, areas multi-select, asset pins from library search, schedule cron with human preview, environment), Run now → POST run with link to the run, history table; Schedules `/qa/schedules` (GET/POST/PUT/DELETE): kinds, cron preview, enabled toggle, last/next run. FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/memory-scout-areas/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.memory.tsx`, `qa.scout.tsx`, `qa.areas.tsx`, `qa.schedules.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/19-memory.html (+ .png) = screen 19 Project memory at /qa/memory; FORGEQA/ui/screens/20-scout.html (+ .png) = screen 20 Scout review at /qa/scout; FORGEQA/ui/screens/21-areas-regression.html (+ .png) = screen 21 Areas & regression at /qa/areas. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given proposed memory entries in build_run, when the user clicks confirm on one, then POST confirm is called, the chip becomes active and the Render view includes it under '## build_run'.
- **AC-2** [happy] Given a completed scout run fixture, when /qa/scout renders it, then proposals are grouped by kind with new/unchanged/conflict badges and Apply selected posts the checked ids.
- **AC-3** [edge] Given a conflict proposal (memory has 'make run', scout proposes 'go run ./cmd/api'), when rendered, then both values are shown side by side and applying it creates a proposed entry (not an overwrite) per the API behaviour.
- **AC-4** [edge] Given the area editor with slug 'Billing Stuff', when saved, then client validation blocks with the slug rule; with 'billing' and a path glob it POSTs and appears in the tree under its parent.
- **AC-5** [happy] Given a regression plan with cron '0 2 * * *', when the editor renders, then the human preview reads 'daily at 02:00 UTC' and Run now posts and links to the created run.
- **AC-6** [happy] Given `pnpm --filter @forge-qa/console test -- Memory Scout Areas Schedules`, when run, then all screens' lists, actions, dialogs, validation and previews pass; Playwright smoke covers the routes.

**Technical.** API: consumes /v1/memory*, /v1/scout*, /v1/areas*, /v1/regression/*, /v1/schedules* · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/19-memory.png` · Screens: Project memory (/qa/memory) — FORGEQA/ui/screens/19-memory.html / .png; Scout review (/qa/scout) — FORGEQA/ui/screens/20-scout.html / .png; Areas & regression (/qa/areas) — FORGEQA/ui/screens/21-areas-regression.html / .png · Routes: /qa/memory, /qa/scout, /qa/areas, /qa/schedules · States: empty, proposed, conflict, editing, scout running, history

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-009/` · technical `docs/technical/console/memory-scout-review-areas-regression.md` · user `docs/user/console/memory-scout-review-areas-regression.md` · screenshots `docs/user/img/19-memory.png`, `docs/user/img/20-scout.png`, `docs/user/img/21-areas-regression.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-009/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/memory-scout-review-areas-regression.md` (how it works) and the user page `docs/user/console/memory-scout-review-areas-regression.md` (how to use it); capture `docs/user/img/19-memory.png`, `docs/user/img/20-scout.png`, `docs/user/img/21-areas-regression.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [MEMORY](FORGEQA/spec/MEMORY.md), [Screen 19 · Project memory (PNG)](FORGEQA/ui/screens/19-memory.png), [Screen 19 · Project memory (HTML)](FORGEQA/ui/screens/19-memory.html), [Screen 20 · Scout review (PNG)](FORGEQA/ui/screens/20-scout.png), [Screen 20 · Scout review (HTML)](FORGEQA/ui/screens/20-scout.html), [Screen 21 · Areas & regression (PNG)](FORGEQA/ui/screens/21-areas-regression.png), [Screen 21 · Areas & regression (HTML)](FORGEQA/ui/screens/21-areas-regression.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-010 — Voice Scenario Studio: timeline, compile lint, run, replay, routes, artifacts

**Layer** ui · **Priority** High · **Wave** 6 · **Blocked by** U-017, U-001, A-018  
**Lock units** `apps/web/console/src/modules/voice-studio`, `apps/web/console/src/routes/qa.voice.index.tsx`, `apps/web/console/src/routes/qa.voice.$id.tsx`, `apps/web/console/src/routes/qa.voice.routes.tsx`, `apps/web/console/src/routes/qa.voice.artifact-sources.tsx`, `tasks/U-010`, `docs/technical/console/voice-scenario-studio.md`, `docs/user/console/voice-scenario-studio.md`, `docs/user/img/07-voice-studio.png`

**Why.** Voice scenarios are authored and reviewed visually: turns on a timeline with languages, voices, DTMF and overlaps; compile shows lint errors before a call costs money; runs produce a replay with the transcript in two columns; the route catalog and artifact registry are edited here. The whole studio disappears when the twoway skill is off.

**What.** `/qa/voice` (hidden unless twoway enabled; renders a 'skill disabled' page with an enable link otherwise): scenario list (status draft/compiled/run/promoted, route, last run chip); editor: metadata (name, ACs, languages caller/agent, route picker from GET /v1/voice/routes with feature/language filters and cost class badge), turn timeline (drag to reorder, per-turn party/lang/text/SSML/voice/gap/startMs/DTMF/overlap; waveform preview after compile), expectations table (source/location autocomplete from artifact sources' wellKnownPaths; op/valueType/expected; AC link) and agent assertions (WER/chrF/judge/timing thresholds); actions Validate, Compile (POST compile → lint results panel with rule, level, fix hint; blocks Run on errors), Run (POST run → live progress via SSE, cost warning for high cost class), Replay (iframe of GET replay + JSON viewer), Promote (approver; shows PR link), Route request (dialog when needs_route). Routes tab: catalog table + editor (dest, features, languages, vendors, requiredSecrets names, enabledIn, cost class, greeting lead-in). Artifact sources tab: registry table + add dialog (source, suffix, required, well-known paths). FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/voice-studio/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.voice.index.tsx`, `qa.voice.$id.tsx`, `qa.voice.routes.tsx`, `qa.voice.artifact-sources.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/07-voice-studio.html (+ .png) = screen 07 Voice Scenario Studio at /qa/voice. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [negative] Given twoway disabled, when /qa/voice loads, then the disabled page renders with no editor and no voice API calls besides the skills check; the nav item is hidden.
- **AC-2** [happy] Given the translation-refund fixture scenario, when opened, then the timeline shows alternating caller/agent turns with languages and one DTMF marker, expectations list with sources, and the route badge shows 12345-deepl medium cost.
- **AC-3** [negative] Given an expectation with numeric != , when Compile is clicked, then the lint panel shows rule no_numeric_not_equal with the hint and the Run button stays disabled.
- **AC-4** [happy] Given a compiled scenario and a mocked run reaching finished, when Replay opens, then the iframe loads the replay HTML and the JSON viewer shows native and agent results per AC.
- **AC-5** [edge] Given a scenario needing a feature no route provides, when saved, then status needs_route and the Route request dialog pre-fills features/languages and posts to /v1/voice/route-requests.
- **AC-6** [happy] Given `pnpm --filter @forge-qa/console test -- VoiceStudio`, when run, then gating, list, editor timeline, expectations autocomplete, compile lint, run progress, replay, routes and artifact-source dialogs pass; Playwright smoke covers the route with the skill enabled and disabled.

**Technical.** API: consumes /v1/voice/*, GET /v1/skills · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/07-voice-studio.png` · Screens: Voice Scenario Studio (/qa/voice) — FORGEQA/ui/screens/07-voice-studio.html / .png · Routes: /qa/voice, /qa/voice/:id, /qa/voice/routes, /qa/voice/artifact-sources · States: skill disabled, empty, editing, lint errors, compiled, running (live), replay, needs route, promoted

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-010/` · technical `docs/technical/console/voice-scenario-studio.md` · user `docs/user/console/voice-scenario-studio.md` · screenshots `docs/user/img/07-voice-studio.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-010/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/voice-scenario-studio.md` (how it works) and the user page `docs/user/console/voice-scenario-studio.md` (how to use it); capture `docs/user/img/07-voice-studio.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [VOICE-TWOWAY](FORGEQA/spec/VOICE-TWOWAY.md), [Screen 07 · Voice Scenario Studio (PNG)](FORGEQA/ui/screens/07-voice-studio.png), [Screen 07 · Voice Scenario Studio (HTML)](FORGEQA/ui/screens/07-voice-studio.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-011 — Repository browser: tree, file viewer, blame, PRs, search, propose patch

**Layer** ui · **Priority** High · **Wave** 6 · **Blocked by** U-017, U-001, A-019  
**Lock units** `apps/web/console/src/modules/repo`, `apps/web/console/src/routes/qa.repo.index.tsx`, `apps/web/console/src/routes/qa.repo.prs.tsx`, `apps/web/console/src/routes/qa.repo.search.tsx`, `tasks/U-011`, `docs/technical/console/repository-browser.md`, `docs/user/console/repository-browser.md`, `docs/user/img/08-repository.png`

**Why.** Testers and reviewers should see the code the agent tested without leaving the console — navigate the tree, read files with syntax highlighting, see blame, open PRs with their forge-qa status and comments, search code — and propose a small test-path change as a PR when a fix is obvious.

**What.** `/qa/repo` bound to /v1/repo/*: repo/ref selectors (multi-repo projects), tree pane (lazy load; GET tree), file viewer (Monaco read-only with language; truncated/binary/masked notices; blame toggle rendering GET blame in the gutter), PRs tab (GET prs: title, branch, head sha, forge-qa status chip, link to the run; GET pr/{id} shows files and forge-qa comments), Search tab (GET search with query; results grouped by file with line context; cap notice), Propose patch: from the file viewer 'Edit as proposal' (only when the path is inside the write scope — else disabled with the policy reason), Monaco edit, commit message, optional ticket ref → POST propose; result shows PR link; 422 outside-scope shown inline. FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/repo/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.repo.index.tsx`, `qa.repo.prs.tsx`, `qa.repo.search.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/08-repository.html (+ .png) = screen 08 Repository browser at /qa/repo. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given the local_fs fixture project, when /qa/repo loads, then the root tree renders, clicking go.mod shows its content with Go highlighting, and Blame toggles gutter annotations from GET blame.
- **AC-2** [negative] Given .env.example (masked by policy), when opened, then the viewer shows the redaction notice and no content, and Blame is disabled.
- **AC-3** [happy] Given tests/api/orders_test.go, when 'Edit as proposal' is used and submitted with a message, then POST propose is called with the path and content and the PR link renders; for src/main.go the button is disabled with 'outside write scope'.
- **AC-4** [edge] Given a search for 'XTRIM' returning 200 truncated results, when rendered, then results are grouped by file with context lines and a 'more results exist — refine your query' notice.
- **AC-5** [happy] Given `pnpm --filter @forge-qa/console test -- Repo`, when run, then tree, viewer states, blame, PRs, search and propose flows pass; Playwright smoke covers the route.

**Technical.** API: consumes /v1/repo/* · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/08-repository.png` · Screens: Repository browser (/qa/repo) — FORGEQA/ui/screens/08-repository.html / .png · Routes: /qa/repo, /qa/repo/prs, /qa/repo/search · States: loading tree, file, binary, truncated, masked, blame, PR detail, proposal submitted, outside scope

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-011/` · technical `docs/technical/console/repository-browser.md` · user `docs/user/console/repository-browser.md` · screenshots `docs/user/img/08-repository.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-011/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/repository-browser.md` (how it works) and the user page `docs/user/console/repository-browser.md` (how to use it); capture `docs/user/img/08-repository.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [Screen 08 · Repository browser (PNG)](FORGEQA/ui/screens/08-repository.png), [Screen 08 · Repository browser (HTML)](FORGEQA/ui/screens/08-repository.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-012 — Reports (ledger, trends, monthly, changelog, export) and Audit screens

**Layer** ui · **Priority** High · **Wave** 6 · **Blocked by** U-017, U-001, A-020  
**Lock units** `apps/web/console/src/modules/reports-audit`, `apps/web/console/src/routes/qa.reports.index.tsx`, `apps/web/console/src/routes/qa.reports.monthly.tsx`, `apps/web/console/src/routes/qa.reports.changelog.tsx`, `apps/web/console/src/routes/qa.audit.tsx`, `tasks/U-012`, `docs/technical/console/reports-ledger-trends-monthly-changelog.md`, `docs/user/console/reports-ledger-trends-monthly-changelog.md`, `docs/user/img/09-reports.png`, `docs/user/img/09b-monthly-report.png`, `docs/user/img/09c-changelog.png`, `docs/user/img/25-audit.png`

**Why.** Cost and quality must be visible to people who never open a run: ledger per PR, ticket, stage, model and skill; trends over time; the printable monthly report; the weekly changelog ready to paste; CSV of any table; and an audit trail of who did what. These are the screens leaders and compliance ask for.

**What.** Reports `/qa/reports` (GET /v1/reports/ledger with groupBy selector and date range; totals row; recharts bar/line for cost by stage and by day, pass/fail/risk trend from runs list; drill-down links to runs/PRs; CSV export via /v1/reports/export), Monthly `/qa/reports/monthly` (month picker; GET HTML embedded in a print-styled frame; Download PDF button (Accept application/pdf); cached notice), Changelog `/qa/reports/changelog` (week picker, audience filter; GET markdown + HTML; 'Copy markdown' and 'Download'; 'Missing release notes' list with ticket links), Audit `/qa/audit` (GET /v1/audit with filters actor/action/date; table with payload JsonView (redacted); CSV export). All with empty/loading/error states. FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/reports-audit/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.reports.index.tsx`, `qa.reports.monthly.tsx`, `qa.reports.changelog.tsx`, `qa.audit.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/09-reports.html (+ .png) = screen 09 Reports and ledger at /qa/reports; FORGEQA/ui/screens/09b-monthly-report.html (+ .png) = screen 09b Monthly quality report at /qa/reports/monthly; FORGEQA/ui/screens/09c-changelog.html (+ .png) = screen 09c Weekly changelog at /qa/reports/changelog; FORGEQA/ui/screens/25-audit.html (+ .png) = screen 25 Audit log at /qa/audit. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given the ledger fixture grouped by pr, when /qa/reports renders, then the table shows groups with USD formatting and a totals row, the bar chart shows cost by stage, and switching groupBy re-queries with the parameter.
- **AC-2** [happy] Given month 2026-09, when /qa/reports/monthly renders, then the HTML report is embedded and Download PDF requests with Accept application/pdf and saves the blob.
- **AC-3** [edge] Given week 2026-W39 with one ticket missing release notes, when the changelog renders, then the entries list and a 'Missing release notes (1)' section with the ticket link appear; Copy markdown puts the markdown on the clipboard (mocked).
- **AC-4** [negative] Given tok-t1-viewer, when /qa/audit loads, then only entries for the viewer's projects render (API-filtered) and the CSV export button is present.
- **AC-5** [happy] Given `pnpm --filter @forge-qa/console test -- Reports Audit`, when run, then ledger table/charts, monthly frame/PDF, changelog copy, audit filters and exports pass; Playwright smoke covers the routes.

**Technical.** API: consumes /v1/reports/*, /v1/audit · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/09-reports.png` · Screens: Reports and ledger (/qa/reports) — FORGEQA/ui/screens/09-reports.html / .png; Monthly quality report (/qa/reports/monthly) — FORGEQA/ui/screens/09b-monthly-report.html / .png; Weekly changelog (/qa/reports/changelog) — FORGEQA/ui/screens/09c-changelog.html / .png; Audit log (/qa/audit) — FORGEQA/ui/screens/25-audit.html / .png · Routes: /qa/reports, /qa/reports/monthly, /qa/reports/changelog, /qa/audit · States: empty range, loaded, printing, copied, filtered

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-012/` · technical `docs/technical/console/reports-ledger-trends-monthly-changelog.md` · user `docs/user/console/reports-ledger-trends-monthly-changelog.md` · screenshots `docs/user/img/09-reports.png`, `docs/user/img/09b-monthly-report.png`, `docs/user/img/09c-changelog.png`, `docs/user/img/25-audit.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-012/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/reports-ledger-trends-monthly-changelog.md` (how it works) and the user page `docs/user/console/reports-ledger-trends-monthly-changelog.md` (how to use it); capture `docs/user/img/09-reports.png`, `docs/user/img/09b-monthly-report.png`, `docs/user/img/09c-changelog.png`, `docs/user/img/25-audit.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [OUTPUTS](FORGEQA/spec/OUTPUTS.md), [Screen 09 · Reports and ledger (PNG)](FORGEQA/ui/screens/09-reports.png), [Screen 09 · Reports and ledger (HTML)](FORGEQA/ui/screens/09-reports.html), [Screen 09b · Monthly quality report (PNG)](FORGEQA/ui/screens/09b-monthly-report.png), [Screen 09b · Monthly quality report (HTML)](FORGEQA/ui/screens/09b-monthly-report.html), [Screen 09c · Weekly changelog (PNG)](FORGEQA/ui/screens/09c-changelog.png), [Screen 09c · Weekly changelog (HTML)](FORGEQA/ui/screens/09c-changelog.html), [Screen 25 · Audit log (PNG)](FORGEQA/ui/screens/25-audit.png), [Screen 25 · Audit log (HTML)](FORGEQA/ui/screens/25-audit.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-013 — Setup wizard and Configuration: integrations, vault, environments, models, YAML

**Layer** ui · **Priority** Highest · **Wave** 6 · **Blocked by** U-017, U-001, A-021, P-015, P-009  
**Lock units** `apps/web/console/src/modules/setup-config`, `apps/web/console/src/routes/qa.setup.tsx`, `apps/web/console/src/routes/qa.config.index.tsx`, `apps/web/console/src/routes/qa.config.$tab.tsx`, `tasks/U-013`, `docs/technical/console/setup-wizard-configuration.md`, `docs/user/console/setup-wizard-configuration.md`, `docs/user/img/10-setup-wizard.png`, `docs/user/img/11-configuration.png`

**Why.** Easy setup and web-managed configuration are core requirements: a new project should reach a green verify without editing a file, and every knob — connectors, secrets, environments, model routes and budgets, YAML configs with history and rollback, repo sync, notifications, API keys — must be editable with validation and an audit trail.

**What.** Setup `/qa/setup` (GET /v1/setup/state): stepper tracker → SCM → repos (scan: POST /v1/setup/scan with proposals checklist to apply) → models (routes + probe) → evidence (object store probe) → template (v3 preview + acIgnoreTags) → voice (off by default; enable skill) → verify (POST /v1/setup/verify with per-check results and fixes); each step saves via the respective APIs and shows done/todo. Configuration `/qa/config`: tabs **Integrations** (connectors CRUD with per-kind forms from schema, secret ref pickers, Probe with result/latency, mode webhook/poll, webhook URL + secret ref display), **Secrets** (names only; add dialog write-only with confirmation; delete with 409 handling), **Environments** (CRUD, capabilities chips, healthcheck, seed command, allow_load toggle, Probe), **Models** (routes per logical name: provider/model/prices/max tokens; budgets per run/day; Probe all), **YAML** (kind tabs qa/thresholds/areas/template/voice/applicability: Monaco editor with schema validation, diff vs current, Save → PUT; Revisions list with diff viewer and Rollback), **Sync** (push/pull with configSync mode), **Notifications** (CRUD + Test), **API keys** (list, create shows the key once with copy, revoke). Role gating: project_admin edits; others read. FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/setup-config/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.setup.tsx`, `qa.config.index.tsx`, `qa.config.$tab.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/10-setup-wizard.html (+ .png) = screen 10 Setup wizard at /qa/setup; FORGEQA/ui/screens/11-configuration.html (+ .png) = screen 11 Configuration at /qa/config. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given a new project, when /qa/setup renders, then the stepper shows tracker todo, scm todo…; completing the SCM step (create connector + probe ok) marks it done and the repos step scan lists proposals with checkboxes whose Apply calls the API.
- **AC-2** [happy] Given the YAML tab thresholds, when coverageChangedPct is changed to 85 and saved, then PUT /v1/config/thresholds is called, the revisions list shows the new revision with a diff 80→85, and Rollback on the previous revision posts rollback and refreshes.
- **AC-3** [negative] Given an invalid YAML (planApproval: maybe), when Save is clicked, then the editor marks the line with the schema error and no PUT is sent; a 422 from the server is shown at the pointer.
- **AC-4** [edge] Given the Secrets tab, when a secret is added, then the value field is cleared after 201, the list shows only the name and created date, and Delete of a referenced secret shows the 409 message naming the connector.
- **AC-5** [edge] Given API keys, when Create is confirmed, then the plaintext key is shown exactly once with a copy button and never again after closing (the list shows name/roles/expiry only).
- **AC-6** [happy] Given `pnpm --filter @forge-qa/console test -- Setup Config`, when run, then stepper, connector forms/probe, secrets, environments, models, YAML editor/validation/revisions/rollback, sync, notifications and API key flows pass; Playwright smoke covers the routes.

**Technical.** API: consumes /v1/setup/*, /v1/connectors*, /v1/secrets*, /v1/environments*, /v1/models/*, /v1/config*, /v1/notifications*, /v1/api-keys* · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/10-setup-wizard.png` · Screens: Setup wizard (/qa/setup) — FORGEQA/ui/screens/10-setup-wizard.html / .png; Configuration (/qa/config) — FORGEQA/ui/screens/11-configuration.html / .png · Routes: /qa/setup, /qa/config, /qa/config/:tab · States: stepper todo/done, probe ok/fail, editing, invalid, revisions, rollback, key shown once, read-only

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-013/` · technical `docs/technical/console/setup-wizard-configuration.md` · user `docs/user/console/setup-wizard-configuration.md` · screenshots `docs/user/img/10-setup-wizard.png`, `docs/user/img/11-configuration.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-013/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/setup-wizard-configuration.md` (how it works) and the user page `docs/user/console/setup-wizard-configuration.md` (how to use it); capture `docs/user/img/10-setup-wizard.png`, `docs/user/img/11-configuration.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [CONFIG-KEYS](docs/technical/contracts/CONFIG-KEYS.md), [Screen 10 · Setup wizard (PNG)](FORGEQA/ui/screens/10-setup-wizard.png), [Screen 10 · Setup wizard (HTML)](FORGEQA/ui/screens/10-setup-wizard.html), [Screen 11 · Configuration (PNG)](FORGEQA/ui/screens/11-configuration.png), [Screen 11 · Configuration (HTML)](FORGEQA/ui/screens/11-configuration.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## U-014 — Approvals inbox, Clarifications, Steps browser and Tenants admin screens

**Layer** ui · **Priority** High · **Wave** 6 · **Blocked by** U-017, U-001, A-011, A-013, A-012  
**Lock units** `apps/web/console/src/modules/approvals-clarifications-admin`, `apps/web/console/src/routes/qa.approvals.tsx`, `apps/web/console/src/routes/qa.clarifications.tsx`, `apps/web/console/src/routes/qa.steps.tsx`, `apps/web/console/src/routes/qa.admin.tenants.tsx`, `tasks/U-014`, `docs/technical/console/approvals-inbox-clarifications-steps-browser.md`, `docs/user/console/approvals-inbox-clarifications-steps-browser.md`, `docs/user/img/22-approvals.png`, `docs/user/img/23-steps-browser.png`, `docs/user/img/26-clarifications.png`, `docs/user/img/27-tenants-admin.png`

**Why.** Several human decisions arrive from many places — plan approvals, steps acceptance, accepted risks, costly skills, proposals, memory confirmations, route requests — and unanswered questions block runs. One inbox and one clarifications page keep them from being missed; a steps browser and a tenants admin page complete the console.

**What.** Approvals `/qa/approvals` (GET /v1/approvals; filters kind/state; each row: kind chip, subject, requested by/at, summary markdown, deep link, actions Approve / Reject with reason → POST; role-gated per kind; badge count in the shell). Clarifications `/qa/clarifications` (GET /v1/clarifications; open first; each with ticket link, questions with why/blocks, inline answer box → POST answers, assumed badge, expiry countdown). Steps browser `/qa/steps` (GET /v1/steps; filter by ticket/status; revision list linking to the workbench). Tenants admin `/qa/admin/tenants` (platform_admin only: GET/POST /v1/tenants; projects per tenant with archive; quotas display). All with states and CSV export where tabular. FRONTEND (FORGEQA/spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/approvals-clarifications-admin/` (components/, model/ with a Zustand store factory for UI-only state) and the flat route files `qa.approvals.tsx`, `qa.clarifications.tsx`, `qa.steps.tsx`, `qa.admin.tenants.tsx` under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api. DESIGN REFERENCES (in the repo, open them before coding): FORGEQA/ui/screens/22-approvals.html (+ .png) = screen 22 Approvals inbox at /qa/approvals; FORGEQA/ui/screens/23-steps-browser.html (+ .png) = screen 23 Test steps at /qa/steps; FORGEQA/ui/screens/26-clarifications.html (+ .png) = screen 26 Clarifications at /qa/clarifications; FORGEQA/ui/screens/27-tenants-admin.html (+ .png) = screen 27 Tenants (platform admin) at /qa/admin/tenants. The screen files show layout, copy, states and fixture data; FORGEQA/spec/SCREENS.md is the behaviour contract.

**Acceptance criteria**

- **AC-1** [happy] Given pending approvals of kinds plan and costly_skill, when /qa/approvals renders, then both rows show kind chips, summaries and deep links; Approve on plan (approver) posts approve and the badge count decrements.
- **AC-2** [negative] Given tok-t1-approver, when a strategy_proposal approval renders, then actions are disabled with 'project admin decides'; given tok-t1-qa, all actions are hidden.
- **AC-3** [happy] Given an open clarification with two questions, when the user answers both inline, then two POST answers calls are made in order and the item moves to answered with actors.
- **AC-4** [edge] Given a clarification expiring in 2 hours, when rendered, then the countdown is highlighted; an expired one shows 'expired — run kicked back' and no answer box.
- **AC-5** [negative] Given a non-platform_admin user, when /qa/admin/tenants is visited, then the Forbidden state renders and no tenants request is made.
- **AC-6** [happy] Given `pnpm --filter @forge-qa/console test -- Approvals Clarifications Steps Tenants`, when run, then lists, actions, role gating, countdowns and admin gating pass; Playwright smoke covers the routes.

**Technical.** API: consumes /v1/approvals*, /v1/clarifications*, /v1/steps, /v1/tenants · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**UI.** Design: `FORGEQA/ui/screens/22-approvals.png` · Screens: Approvals inbox (/qa/approvals) — FORGEQA/ui/screens/22-approvals.html / .png; Test steps (/qa/steps) — FORGEQA/ui/screens/23-steps-browser.html / .png; Clarifications (/qa/clarifications) — FORGEQA/ui/screens/26-clarifications.html / .png; Tenants (platform admin) (/qa/admin/tenants) — FORGEQA/ui/screens/27-tenants-admin.html / .png · Routes: /qa/approvals, /qa/clarifications, /qa/steps, /qa/admin/tenants · States: empty, pending, decided, expired, forbidden

**Environment.** local-compose — Console runs against qa-api with fixtures/data/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data.

**Docs.** tasks `tasks/U-014/` · technical `docs/technical/console/approvals-inbox-clarifications-steps-browser.md` · user `docs/user/console/approvals-inbox-clarifications-steps-browser.md` · screenshots `docs/user/img/22-approvals.png`, `docs/user/img/23-steps-browser.png`, `docs/user/img/26-clarifications.png`, `docs/user/img/27-tenants-admin.png`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/U-014/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/console/approvals-inbox-clarifications-steps-browser.md` (how it works) and the user page `docs/user/console/approvals-inbox-clarifications-steps-browser.md` (how to use it); capture `docs/user/img/22-approvals.png`, `docs/user/img/23-steps-browser.png`, `docs/user/img/26-clarifications.png`, `docs/user/img/27-tenants-admin.png` with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page. Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [FRONTEND (front-end platform rules)](FORGEQA/spec/FRONTEND.md), [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [Screen 22 · Approvals inbox (PNG)](FORGEQA/ui/screens/22-approvals.png), [Screen 22 · Approvals inbox (HTML)](FORGEQA/ui/screens/22-approvals.html), [Screen 23 · Test steps (PNG)](FORGEQA/ui/screens/23-steps-browser.png), [Screen 23 · Test steps (HTML)](FORGEQA/ui/screens/23-steps-browser.html), [Screen 26 · Clarifications (PNG)](FORGEQA/ui/screens/26-clarifications.png), [Screen 26 · Clarifications (HTML)](FORGEQA/ui/screens/26-clarifications.html), [Screen 27 · Tenants (platform admin) (PNG)](FORGEQA/ui/screens/27-tenants-admin.png), [Screen 27 · Tenants (platform admin) (HTML)](FORGEQA/ui/screens/27-tenants-admin.html), [All screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

---

# install — CLI, all-in-one, installers, Helm, Terraform, CI includes


## I-001 — CLI forge-qa: run/phase/steps/memory/skills/library/integrity/doctor/jira/export

**Layer** backend · **Priority** Highest · **Wave** 5 · **Blocked by** A-024, P-009, W-018  
**Lock units** `cmd/qa-cli`, `pkg/client`, `tasks/I-001`, `docs/technical/install/cli-forge-qa.md`, `docs/user/cli/cli-forge-qa.md`

**Why.** Engineers and CI need the whole product from a terminal: start runs and phases, gate a pasted ticket, review and accept steps, answer questions, manage memory, skills, strategies and the library, run integrity locally as a pre-commit, export bundles, diagnose an install and bootstrap Jira — with JSON output for scripts and API-key auth for pipelines.

**What.** Create `cmd/qa-cli` (binary `forge-qa`, cobra + viper; config precedence flags > env (FORGE_QA_URL, FORGE_QA_API_KEY, FORGE_QA_PROJECT) > `~/.forge-qa/config.yaml` > `./forge-qa.yaml`; `--output json|table`; `--project`; exit codes 0 ok / 1 error / 2 verdict fail / 3 risk / 4 awaiting): commands `run <ticket> [--mode] [--from S09] [--ref] [--wait] [--allow-costly]`, `phase A|B|C <ticket>`, `gate <file|->` (local parse + structural gate without a server, and `--remote` to POST a ticket), `ticket new|link|show`, `steps show|comment|rework "…"|accept|reject|diff <rev1> <rev2>`, `answer <clarificationId> <n> "…"`, `approve <approvalId> [--reject --reason]`, `enable|disable <kind> <ticket>`, `runs list|show|watch (SSE)|cancel|resume|export --zip`, `outputs show <run> <kind>|reapply <run>`, `queue work|manual [list|accept|reject|submit]`, `memory list|add|confirm|reject|render|import`, `scout run|show|apply`, `skills list|catalog|enable|disable|pin|import|selftest <key>|manifest`, `strategies list|show|put|proposals [approve|reject]|propose "…"`, `library list|search|approve|retire`, `datasets list|generate|download`, `voice scenarios|compile|run|replay|promote|routes`, `areas`, `regression plans|run`, `schedules`, `config get|put|revisions|rollback|sync`, `secrets set|list|delete`, `connectors list|add|probe`, `api-keys create|revoke`, `integrity [--staged] [--scope]` (local, uses pkg/lib/integrity with the repo's qa.yaml), `doctor` (FORGEQA/spec/INSTALL.md checks), `jira setup --project <key> [--apply]`, `serve` (I-002), `version`, shell completion. Every remote command uses the generated Go client from OpenAPI (`pkg/client` generated with oapi-codegen, checked in with drift test). Man-page style help with examples on every command.

**Acceptance criteria**

- **AC-1** [happy] Given a running compose stack seeded with fixtures and FORGE_QA_API_KEY set, when `forge-qa run HOS-1 --wait --output json`, then it starts the run, streams stage events to stderr, waits for run.finished and prints the verdict JSON with exit code 0 for pass, 2 for fail, 3 for risk.
- **AC-2** [happy] Given examples/pasted-ticket.md, when `forge-qa gate examples/pasted-ticket.md`, then the structural gate runs locally without a server and prints the missing list (empty for the example) with exit 0; `forge-qa gate --remote` POSTs and prints the ref.
- **AC-3** [negative] Given a repo with a staged change deleting a test, when `forge-qa integrity --staged`, then it exits 1 listing test_removed with the test name (usable as a pre-commit hook).
- **AC-4** [edge] Given `forge-qa steps rework <id> "add the ES locale to AC-2" --scope AC-2 --wait`, when run, then it POSTs the rework, waits for the new revision event and prints the diff summary; without a server it fails fast with a connection error naming FORGE_QA_URL.
- **AC-5** [edge] Given `forge-qa doctor` against a stack with the bus down, when run, then the table shows bus FAIL with the error and exit 1; with all ok, exit 0.
- **AC-6** [happy] Given `go test ./cmd/qa-cli/... ./pkg/client/...`, when run, then every command has a unit test against an httptest server (golden output for table and json), config precedence, exit codes, completion and the client drift test pass.

**Technical.** API: consumes the full API; generated client from /openapi.json · Migration: none · Idempotency: n/a · Config keys: FORGE_QA_URL, FORGE_QA_API_KEY, FORGE_QA_PROJECT · Vendors: cobra, viper, oapi-codegen

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/I-001/` · technical `docs/technical/install/cli-forge-qa.md` · user `docs/user/cli/cli-forge-qa.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/I-001/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/install/cli-forge-qa.md` (how it works) and the user page `docs/user/cli/cli-forge-qa.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [INSTALL](FORGEQA/spec/INSTALL.md), [OpenAPI extensions](api/openapi/forge-qa-ext.yaml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## I-002 — All-in-one: serve --all with embedded console, images, compose, release

**Layer** backend · **Priority** Highest · **Wave** 6 · **Blocked by** I-001, C-007, K-013, U-001, W-001  
**Lock units** `cmd/qa-cli/serve`, `images/forge-qa`, `deploy/compose/all-in-one`, `Makefile.release`, `tasks/I-002`, `docs/technical/install/all-one.md`, `docs/user/install/all-one.md`

**Why.** A single Linux box or a laptop must run the whole product with one process or one compose command: API, worker and poller in-process, the console embedded in the binary, pinned images for everything else, and a release process that tags the repo-wide version and publishes images so installers have something to pull.

**What.** Add `forge-qa serve --all|--api|--worker|--poller` in cmd/qa-cli wiring the three processes' run loops in one Go process (shared DB pool, in-process bus fan-out still via Dapr sidecar; when `--bus inprocess` is set for dev/all-in-one, use an in-memory bus implementation of pkg/lib/bus with the same semantics incl. dedupe and redelivery), embedded console via `go:embed apps/web/console/dist` served at `/` with SPA fallback and correct caching headers, `/readyz` aggregated; `run --local` uses `fergusstrange/embedded-postgres` + fs object store + docker sandbox + inprocess bus for one-off CLI runs (writes to ~/.forge-qa/local). Images: `images/qa-api`, `qa-worker`, `qa-poller`, `qa-console` (nginx static), `forge-qa` (all-in-one, includes twoway mock, docker CLI for sandbox via socket mount) — multi-stage, non-root, SBOM (syft) attached, signed (cosign) in CI; compose files: `deploy/compose/docker-compose.yml` (full: separate processes + postgres, minio, redis, dapr placement + sidecars, otel-collector, unpack-stub) and `docker-compose.all-in-one.yml` (forge-qa + postgres + minio + redis + otel-collector); `make release VERSION=x.y.z` bumps VERSION, tags, builds and pushes images with the version and `latest`, generates CHANGELOG.md from merged tickets' release notes (C-011 changelog for the repo itself), and writes `versions.yaml` digests. Console served by the API in all-in-one shares the same origin (no CORS).

**Acceptance criteria**

- **AC-1** [happy] Given `docker compose -f deploy/compose/docker-compose.all-in-one.yml up`, when the stack is healthy, then GET http://localhost:8080/ serves the console (200 HTML with the app shell), /readyz is 200, and `forge-qa run HOS-1 --wait` completes a fixture run end to end (worker and poller in-process).
- **AC-2** [happy] Given `forge-qa run --local examples/pasted-ticket.md --phase A`, when run on a machine with docker, then embedded Postgres starts, the gate runs, the bundle is written under ~/.forge-qa/local and the process exits with the gate result code, leaving no containers behind.
- **AC-3** [edge] Given the in-process bus with a handler that fails once, when an event is published, then it is redelivered and deduped exactly like the Dapr path (shared test suite from P-010 runs against both implementations).
- **AC-4** [negative] Given `make release VERSION=0.2.0` on a dirty tree, when run, then it refuses; on a clean tree it tags v0.2.0, builds all five images, signs them, and versions.yaml gains their digests (dry-run mode asserts the command plan).
- **AC-5** [happy] Given `go test ./cmd/qa-cli/... -run Serve|Local` and the image smoke tests, when run, then serve modes, SPA fallback, readiness aggregation, local mode lifecycle and image non-root/SBOM checks pass.

**Technical.** API: serves console at / in all-in-one; no API change · Migration: none · Idempotency: n/a · Config keys: QA_MODE · Vendors: embedded-postgres, syft, cosign

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/I-002/` · technical `docs/technical/install/all-one.md` · user `docs/user/install/all-one.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/I-002/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/install/all-one.md` (how it works) and the user page `docs/user/install/all-one.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [INSTALL](FORGEQA/spec/INSTALL.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## I-003 — install.sh, upgrade/backup/uninstall, systemd unit, cloud-init (Go re-target)

**Layer** backend · **Priority** High · **Wave** 7 · **Blocked by** I-002  
**Lock units** `scripts/install`, `install`, `deploy/systemd`, `deploy/cloud-init`, `tasks/I-003`, `docs/technical/install/install-sh-upgrade-backup-uninstall.md`, `docs/user/install/install-sh-upgrade-backup-uninstall.md`

**Why.** Standing the product up on a fresh Linux server or a cloud VM must be one command with sensible prompts, idempotent re-runs, safe upgrades with backups and a clean uninstall. The previous scripts targeted a different runtime; they must be re-written for the Go binaries and images with a doctor check at the end.

**What.** Start from the reference drafts that FORGEQA/bootstrap.sh seeded into install/ from FORGEQA/install (they are yours to rewrite). Rewrite `scripts/install.sh` per FORGEQA/spec/INSTALL.md: flags `--mode all-in-one|compose|k8s`, `--domain`, `--admin-email`, `--non-interactive`, `--dry-run`, `--version`; OS detection (Ubuntu 22/24, Debian 12, RHEL 9), docker + compose plugin install if missing, `/opt/forge-qa/{compose,data,evidence,backups}` layout, `.env` generation (vault master key, minio creds, api secrets — printed never; stored 0600), image pulls by digest from versions.yaml, compose up, wait `/readyz`, `install-schema.sh`, `seed-dev.sh --minimal`, first tenant + admin API key printed once, optional Caddy/nginx TLS with the domain (Let's Encrypt), print console URL and next steps; exit codes documented; re-run = upgrade check. `upgrade.sh` (pull new digests, backup, migrate, restart, verify, rollback on failed readyz), `backup.sh` (`pg_dump` + evidence `mc mirror`/rsync to `--dest`, retention N, `--restore` mode), `uninstall.sh` (stop, `--purge` with typed confirmation), `systemd/forge-qa.service` (compose unit, Restart=always, `ExecStartPost=forge-qa doctor`), `cloud/cloud-init/forge-qa.yaml` (user-data running install.sh non-interactively with metadata-supplied flags), `install/README.md` with a 5-minute quick start and a troubleshooting table. Shell tests with bats for argument parsing and dry-run plans; a CI job runs the real installer in a clean Ubuntu container (I-007).

**Acceptance criteria**

- **AC-1** [happy] Given a clean Ubuntu 24.04 VM with sudo, when `curl … | sudo bash -s -- --mode all-in-one --non-interactive --admin-email a@b.c`, then within 10 minutes /readyz is 200, the console URL is printed, an admin API key is printed once, and `forge-qa doctor` exits 0.
- **AC-2** [edge] Given the installer is run a second time, when it detects the existing install, then it performs the upgrade path (no data loss: seeded project still present) and exits 0.
- **AC-3** [happy] Given `backup.sh --dest /mnt/b`, when run, then a timestamped folder with the pg_dump and the evidence mirror exists; `backup.sh --restore <folder>` on a fresh install restores the projects and artifacts (verified by GET /v1/projects and an artifact download).
- **AC-4** [negative] Given `uninstall.sh --purge` without the typed confirmation, when run, then nothing is deleted and exit 1; with the confirmation, the data directories are removed.
- **AC-5** [happy] Given `bats scripts/tests/*.bats` and `go test ./scripts/...` (wrapper), when run, then argument parsing, dry-run plans, .env generation (no secrets printed), exit codes and the systemd/cloud-init templates render correctly.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: docker compose, Caddy (optional TLS), bats

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/I-003/` · technical `docs/technical/install/install-sh-upgrade-backup-uninstall.md` · user `docs/user/install/install-sh-upgrade-backup-uninstall.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/I-003/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/install/install-sh-upgrade-backup-uninstall.md` (how it works) and the user page `docs/user/install/install-sh-upgrade-backup-uninstall.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [INSTALL](FORGEQA/spec/INSTALL.md), [previous scripts (reference)](install/install.sh), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## I-004 — Helm chart, k8s-job sandbox implementation, ExternalSecrets, HPA

**Layer** backend · **Priority** High · **Wave** 7 · **Blocked by** I-002, P-017  
**Lock units** `deploy/helm/forge-qa`, `pkg/lib/sandbox/k8sjob`, `tasks/I-004`, `docs/technical/install/helm-chart-k8s-job-sandbox.md`, `docs/user/install/helm-chart-k8s-job-sandbox.md`

**Why.** Teams running Kubernetes need a chart that deploys api, worker and poller with Dapr sidecars, scales workers, runs skill executions as Jobs instead of docker-in-docker, pulls secrets from their secret manager and exposes the console behind an ingress — using the same CONFIG-KEYS as every other mode.

**What.** Create `deploy/helm/forge-qa`: Deployments qa-api (HPA on CPU/RPS), qa-worker (HPA on queue depth via KEDA optional), qa-poller (1 replica, leader election), qa-console (or served by api), Dapr annotations and components (pubsub gcp.pubsub|redis, statestore), otel-collector DaemonSet/Deployment with Datadog exporter values, ExternalSecrets for every secret ref (names from CONFIG-KEYS), ConfigMap from values for env, Ingress (TLS), NetworkPolicies (worker egress only to allow-listed hosts + egress proxy), PodSecurity (non-root, read-only rootfs), PVC for imported skills, Jobs: `install-schema` hook (pre-upgrade), `seed` (optional). `pkg/lib/sandbox/k8sjob`: Sandbox implementation creating a Job per session in namespace `forge-qa-sandbox` with the skill image, workspace PVC (or emptyDir + git clone init container), egress proxy sidecar, resource limits, TTL, log/artifact collection via a shared volume and `kubectl cp`-equivalent API streaming; policy checks identical to docker mode. `helm test` hooks run the system-works gate. Values documented in values.yaml with every CONFIG-KEYS entry.

**Acceptance criteria**

- **AC-1** [happy] Given a kind cluster in CI, when `helm install forge-qa deploy/helm/forge-qa -f ci-values.yaml` runs, then all pods become Ready, `helm test` passes the system-works gate (POST /v1/projects 201, POST /v1/runs 202, Q7 404, Q6 absent).
- **AC-2** [happy] Given QA_SANDBOX_KIND=k8s-job, when S08 runs the fake harness on the go-service fixture, then a Job is created with the skill image, the write-scope policy denies out-of-scope writes, artifacts are collected, and the Job is deleted after TTL.
- **AC-3** [negative] Given a NetworkPolicy and a sandbox Job trying to reach example.com, when the request is made, then it is blocked (proxy 403 / policy drop) while proxy.golang.org is reachable.
- **AC-4** [edge] Given `helm upgrade` with a new image version, when run, then the pre-upgrade hook applies pending migrations idempotently before the rollout and the rollout is healthy.
- **AC-5** [happy] Given `helm lint`, `helm unittest` (values rendering goldens) and `go test -tags k8s ./pkg/lib/sandbox/k8sjob/...`, when run in CI, then all pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Helm, kind, KEDA (optional), ExternalSecrets, Dapr on Kubernetes

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/I-004/` · technical `docs/technical/install/helm-chart-k8s-job-sandbox.md` · user `docs/user/install/helm-chart-k8s-job-sandbox.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/I-004/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/install/helm-chart-k8s-job-sandbox.md` (how it works) and the user page `docs/user/install/helm-chart-k8s-job-sandbox.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [INSTALL](FORGEQA/spec/INSTALL.md), [CONFIG-KEYS](docs/technical/contracts/CONFIG-KEYS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## I-005 — GCP Terraform: Cloud Run/GKE, Cloud SQL, GCS, Pub/Sub, Memorystore, secrets

**Layer** backend · **Priority** Medium · **Wave** 7 · **Blocked by** I-002  
**Lock units** `deploy/terraform/gcp`, `tasks/I-005`, `docs/technical/install/gcp-terraform.md`, `docs/user/install/gcp-terraform.md`

**Why.** Production on GCP must be reproducible from code: managed Postgres, buckets with lifecycle for evidence TTL, Pub/Sub as the Dapr bus, Memorystore for locks/cache, Secret Manager for secret refs, Artifact Registry for images, a collector shipping to Datadog, and the services deployed with least-privilege service accounts.

**What.** Create `deploy/terraform/gcp` (modules: network, sql, storage, pubsub, redis, secrets, registry, runtime): Cloud SQL Postgres 16 (private IP, backups, PITR), GCS buckets (evidence with lifecycle rules matching evidence.ttlDays, tts-cache, bundles) with uniform access, Pub/Sub topics per bus type + subscriptions per consumer (Dapr gcp.pubsub component values emitted), Memorystore Redis (statestore), Secret Manager entries for every `store:` ref used by connectors (created empty; values set out-of-band), Artifact Registry, service accounts per process with IAM (api: sql client + storage object admin on buckets + pubsub publisher; worker: + jobs runner; poller: + pubsub subscriber), runtime option A Cloud Run (api, poller) + GKE Autopilot (worker + sandbox jobs) or option B all on GKE (variable `runtime`), OTel collector on GKE with Datadog exporter (API key from Secret Manager), Cloud Armor + HTTPS LB + managed cert for the console/API domain, Cloud Scheduler not needed (poller schedules). Variables documented (`terraform.tfvars.example`), remote state bucket bootstrap script, `make tf-plan|tf-apply`, outputs (URLs, connection names). Cost note per size (small/medium). CI runs `terraform fmt -check`, `validate`, `tflint` and a `plan` against a sandbox project when credentials exist.

**Acceptance criteria**

- **AC-1** [happy] Given valid variables, when `terraform plan` runs, then it plans Cloud SQL, three buckets with lifecycle rules, Pub/Sub topics for every type in BUS_EVENTS.md (a test parses the catalog and compares), Memorystore, Secret Manager secrets for every store: ref in CONFIG-KEYS.md, service accounts with the documented roles and the runtime resources for the selected option.
- **AC-2** [happy] Given `terraform apply` in the sandbox project (manual CI job), when complete, then the outputs include the API URL and `forge-qa doctor --url <api>` exits 0 after schema install via the Cloud Run job.
- **AC-3** [negative] Given a service account definition granting roles/owner, when the policy test (OPA/conftest on the plan JSON) runs, then it fails the build (least privilege enforced).
- **AC-4** [edge] Given evidence.ttlDays=30 in variables, when the plan renders the evidence bucket, then the lifecycle rule deletes objects at age 30 and the bundles bucket keeps 400 days.
- **AC-5** [happy] Given `make tf-lint` (fmt, validate, tflint, conftest) and `go test ./deploy/terraform/...` (plan-JSON unit tests for the bus/secret/lifecycle assertions), when run in CI, then they pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Terraform, Google Cloud (Cloud SQL, GCS, Pub/Sub, Memorystore, Secret Manager, Cloud Run, GKE Autopilot, Artifact Registry), conftest

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/I-005/` · technical `docs/technical/install/gcp-terraform.md` · user `docs/user/install/gcp-terraform.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/I-005/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/install/gcp-terraform.md` (how it works) and the user page `docs/user/install/gcp-terraform.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [INSTALL](FORGEQA/spec/INSTALL.md), [BUS_EVENTS](docs/technical/contracts/BUS_EVENTS.md), [CONFIG-KEYS](docs/technical/contracts/CONFIG-KEYS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## I-006 — CI includes: Bitbucket pipe, GitHub Action, GitLab template and forge-qa ci mode

**Layer** backend · **Priority** High · **Wave** 6 · **Blocked by** I-001, C-003, C-004, C-005  
**Lock units** `cmd/qa-cli/ci`, `deploy/ci`, `examples/ci`, `tasks/I-006`, `docs/technical/install/ci-includes.md`, `docs/user/integrations/ci-includes.md`

**Why.** Teams that cannot receive webhooks still want Phase C on every PR: their pipeline calls the QA agent, waits for the verdict and fails the build on FAIL. One CLI mode plus three thin CI wrappers make the product work in zero-inbound environments and give every SCM the same experience.

**What.** Add `forge-qa ci` to the CLI: detects the CI environment (Bitbucket/GitHub/GitLab env vars) to find repo, branch, head sha, PR id and ticket key (from branch/title; `--ticket` override), POSTs the run (phase C, ref from CI, trigger ci) with an Idempotency-Key derived from head sha, waits with SSE (timeout `--timeout 60m`), prints a markdown summary to stdout (and to `$GITHUB_STEP_SUMMARY` when present), writes `forge-qa-verdict.json` and downloads the bundle zip when `--artifacts`, exits 0 pass / 2 fail / 3 risk (configurable `--risk-exit 0`); optional `--comment` to upsert the PR comment itself when the server has no SCM connector. Wrappers: `deploy/ci/bitbucket-pipelines-include.yml` (pipe `ttec/forge-qa-pipe` definition + docs), `deploy/ci/github-action/action.yml` (composite; inputs url, api-key, project, ticket, timeout, artifacts; outputs overall, run-url), `deploy/ci/gitlab-ci-template.yml` (job template with artifacts: reports). Examples in examples/ for each. Docs section in INSTALL.md 'zero-inbound mode'.

**Acceptance criteria**

- **AC-1** [happy] Given GitHub Actions env vars for a PR on branch feature/HOS-9-x and a fixture server, when `forge-qa ci --artifacts` runs, then it POSTs /v1/runs with ticketRef HOS-9, ref.prUrl and Idempotency-Key, waits, writes forge-qa-verdict.json, appends a markdown summary to $GITHUB_STEP_SUMMARY and exits 0 for the pass fixture.
- **AC-2** [negative] Given the fixture verdict is fail, when `forge-qa ci` runs, then exit code 2 and the summary shows the failed ACs; with `--risk-exit 0` and a risk verdict, exit 0.
- **AC-3** [edge] Given the same head sha run twice (pipeline retry), when the second `forge-qa ci` runs, then the Idempotency-Key makes the server return the existing run and the CLI attaches to it instead of starting a new pass.
- **AC-4** [edge] Given no ticket key in branch or title and no --ticket, when run, then exit 1 with a clear message listing where it looked.
- **AC-5** [happy] Given `go test ./cmd/qa-cli/... -run CI` and the wrapper tests (action.yml schema, pipeline include lint, gitlab template lint), when run, then all pass.

**Technical.** API: consumes POST /v1/runs, SSE, bundle export · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/I-006/` · technical `docs/technical/install/ci-includes.md` · user `docs/user/integrations/ci-includes.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/I-006/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/install/ci-includes.md` (how it works) and the user page `docs/user/integrations/ci-includes.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [INSTALL](FORGEQA/spec/INSTALL.md), [action usage](examples/github-action-usage.yml), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## I-007 — Installer CI on clean VM, system-works gate script, forge-qa doctor checks

**Layer** backend · **Priority** High · **Wave** 8 · **Blocked by** I-003, E-005  
**Lock units** `scripts/system-works.sh`, `cmd/qa-cli/doctor`, `ci/install-e2e`, `tasks/I-007`, `docs/technical/install/installer-ci-clean-vm-system.md`, `docs/user/install/installer-ci-clean-vm-system.md`

**Why.** An installer that is not exercised in CI rots. A job must run the real install on a clean machine, execute the system-works gate from the plan, run the acceptance queries, upgrade, back up, restore and uninstall — and `forge-qa doctor` must be the single diagnostic everyone runs first.

**What.** Add `scripts/system-works.sh` (the gate checks from FORGEQA/plan/BUILD_PLAN.md (G2–G8) as executable assertions with an API key: /healthz 200, /readyz 200, POST /v1/projects 201, POST /v1/runs 202, GET /v1/runs/{id} 200 with tok-t1-qa and 404 with tok-t1-loom, fail run absent from /v1/queue/manual, logger fixture run has no playwright/twoway cases (Q8), one qa: label in the Jira mock, parity check placeholder for F-003) printing a table and exiting non-zero on any failure; implement `forge-qa doctor` fully (FORGEQA/spec/INSTALL.md list: DB reachable + schema version + RLS enabled, bus roundtrip, object store canary, vault decrypt, UnpackToken mode, model route probe, connectors probe, sandbox kind works (`hello-world`), console served, versions.yaml digests pinned, disk space for evidence, clock skew) with `--json` output; CI workflow `install-e2e`: Ubuntu container/VM → install.sh all-in-one non-interactive → system-works.sh → upgrade.sh (same version, no-op) → backup.sh → uninstall.sh --purge → install again → restore → system-works.sh; nightly schedule plus on changes under scripts/, images/, deploy/. Publish the run time and a badge.

**Acceptance criteria**

- **AC-1** [happy] Given the install-e2e workflow on a clean Ubuntu runner, when it runs, then every step passes: install, system-works gate (all rows PASS), upgrade no-op, backup, purge, reinstall, restore and gate again, within 30 minutes.
- **AC-2** [negative] Given a deliberately broken migration file in a scratch branch, when the workflow runs, then install fails at install-schema with the migration name and the job is red.
- **AC-3** [happy] Given `forge-qa doctor --json` on a healthy stack, when run, then every check has ok=true with latency; with the object store credentials wrong, then the objstore check is ok=false with the error and exit 1.
- **AC-4** [edge] Given system-works.sh against a stack where a fail run leaked into the manual queue (simulated by inserting a row), when run, then the Q6 row prints FAIL and the script exits 1.
- **AC-5** [happy] Given `bats scripts/tests/system-works.bats` and `go test ./cmd/qa-cli/... -run Doctor`, when run, then assertion parsing, exit codes and every doctor check (with fakes) pass.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/I-007/` · technical `docs/technical/install/installer-ci-clean-vm-system.md` · user `docs/user/install/installer-ci-clean-vm-system.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/I-007/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/install/installer-ci-clean-vm-system.md` (how it works) and the user page `docs/user/install/installer-ci-clean-vm-system.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [INSTALL](FORGEQA/spec/INSTALL.md), [BUILD_PLAN gates G0–G8](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

---

# quality — Forge mount, parity, E2E, security, docs, performance


## F-001 — Forge adapters: sandbox-agent, evidence service, OPA, Bifrost, Rovo tracker

**Layer** backend · **Priority** High · **Wave** 7 · **Blocked by** P-017, C-009, P-012, W-017, P-016  
**Lock units** `pkg/lib/sandbox/forge`, `pkg/lib/evidence/forge`, `pkg/lib/policy/forge`, `pkg/lib/harness/forge`, `pkg/lib/forgetest`, `tasks/F-001`, `docs/technical/forge/forge-adapters.md`

**Why.** Mounted in Forge, the QA agent must use the platform's own sandboxes, evidence service, policy engine, model router and Jira path so that permissions, audit and cost accounting stay in one place — while every stage keeps running the same code as standalone. The adapters are the only Forge-specific code.

**What.** Create Forge implementations behind the existing interfaces (build tag `forge` and runtime selection by QA_FORGE_MODE=true): `pkg/lib/sandbox/forge` (sandbox-agent HTTP API: create session with tier from the ticket policy (gVisor/Firecracker/VM), exec, file put/get, diff, artifact collection, close; policy hooks call Forge OPA (F-181) with qa.rego appended as a bundle; egress per Forge policy), `pkg/lib/evidence/forge` (F-165 evidence service: put/get objects under the same key scheme, marker-upserted comments parity, signed URLs), `pkg/lib/policy/forge` (remote OPA endpoint QA_FORGE_OPA_URL with local fallback deny), `pkg/lib/models/bifrost` (already a provider in P-013; add Forge logical-name passthrough and cost attribution headers), `pkg/lib/connectors/jira_rovo` (C-009) selected by default in Forge, `pkg/lib/harness/forge` (OpenCode harness through sandbox-agent). Configuration from `QA_FORGE_*` keys; `forge-qa doctor` gains Forge checks. Contract docs in FORGEQA/spec/FORGE-MOUNT.md updated with exact endpoints used. Fakes for every Forge service ship in `pkg/lib/forgetest` for CI.

**Acceptance criteria**

- **AC-1** [happy] Given QA_FORGE_MODE=true and the forgetest fakes, when the pipeline runs the go-service fixture through S08/S09, then sessions are created via the sandbox-agent fake with the tier from the policy, writes outside scope are denied by the OPA fake with qa.rego loaded, artifacts land in the evidence fake under qa/{tenant}/… and the run completes with the same verdict as standalone.
- **AC-2** [negative] Given the Forge OPA endpoint is unreachable, when a write is evaluated, then the decision is deny (fail closed) with reason policy_unreachable and the stage records it.
- **AC-3** [edge] Given a model call in Forge mode, when routed, then the Bifrost provider receives the logical name (qa-planner) and cost attribution headers (tenant, project, run) and the ledger row has provider bifrost.
- **AC-4** [happy] Given the evidence fake, when S11 upserts the Jira comment via Rovo and the evidence service stores 10-verdict.json, then the marker parity test (same marker string as F-165) passes.
- **AC-5** [happy] Given `go test -tags forge ./pkg/lib/sandbox/forge/... ./pkg/lib/evidence/forge/... ./pkg/lib/policy/forge/... ./pkg/lib/harness/forge/... ./pkg/lib/forgetest/...`, when run, then adapter conformance suites (same as docker/s3/embedded) pass against the fakes.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: QA_FORGE_MODE, QA_FORGE_EVIDENCE_URL, QA_FORGE_SANDBOX_AGENT_URL, QA_FORGE_OPA_URL · Vendors: Forge sandbox-agent, Forge evidence service (F-165), Forge OPA (F-181), Bifrost

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/F-001/` · technical `docs/technical/forge/forge-adapters.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/F-001/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/forge/forge-adapters.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FORGE-MOUNT](FORGEQA/spec/FORGE-MOUNT.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## F-002 — Forge executor: Temporal activity per stage, console mount, F-160 supersession

**Layer** backend · **Priority** High · **Wave** 8 · **Blocked by** F-001, U-001, W-001  
**Lock units** `cmd/qa-forge-worker`, `pkg/forge`, `apps/web/console/src/mount`, `tasks/F-002`, `docs/technical/forge/forge-executor.md`, `docs/user/integrations/forge-executor.md`

**Why.** Forge dispatches work through Symphony/Temporal; the QA role must expose each stage as an idempotent activity with heartbeats and retries, keep run state in FORGE-QA's own store, mount the same console pages inside the Forge Console, and replace the old F-160 verdict with the new bundle so nothing in Forge reads two truths.

**What.** Create `cmd/qa-forge-worker` (Temporal worker registering `ForgeQaStageActivity(runId, stage)` and `ForgeQaRunWorkflow` (optional, for standalone-in-Forge tests) using the same pkg/lib/pipeline Runner with an `ActivityExecutor` that runs exactly one stage per activity, idempotent on (runId, stage) (existing ok row → return stored output), heartbeat every 30 s, retry policy from Forge, cancellation → run cancelled, awaiting → activity completes with `awaiting` and Forge's workflow waits on a signal (`forgeqa.resume`) that A-002 resume publishes); contract package `pkg/forge` with the activity input/output types and the RunRequest mapping (`caller=forge`, forge{runId, sandboxAgentUrl, policy, contextPack}); F-160 supersession: `10-verdict.json` published as the Forge QA verdict artifact, F-165 comment marker parity, `forge-qa` check name; Console mount: `apps/web/console` exports a `mountForgeQa(container, {apiBase, token, project})` bundle (Vite library build) that renders the same pages under `/forge/qa/*` inside the Forge Console using packages/ui; docs for Forge integration (`FORGEQA/spec/FORGE-MOUNT.md` finalized with sequence diagrams).

**Acceptance criteria**

- **AC-1** [happy] Given a Temporal test server (temporalite) and the forgetest fakes, when ForgeQaRunWorkflow executes for the go-service fixture, then 13 activities run in order, each writes exactly one qa_stage_results row, heartbeats are recorded, and the verdict equals the standalone verdict for the same fixture.
- **AC-2** [edge] Given the S06 activity returns awaiting (plan approval), when the workflow waits and the `forgeqa.resume` signal arrives after approval, then execution continues at S07 without re-running S06 (idempotent output reuse).
- **AC-3** [negative] Given an activity retried by Temporal after a simulated crash mid-stage, when it re-executes, then the stage runs to completion once (the partial row is replaced, not duplicated) and the bundle has one file for that stage.
- **AC-4** [happy] Given the console library build, when mounted into a test host page with a token and project, then the Dashboard and Run detail render against the API fake with the same components and zero console errors.
- **AC-5** [happy] Given `go test -tags forge ./cmd/qa-forge-worker/... ./pkg/forge/...` and `pnpm --filter @forge-qa/console test -- mount`, when run, then workflow/activity idempotency, heartbeat, retry, cancel, signal resume and the mount smoke pass.

**Technical.** API: Temporal activity contract in pkg/forge; console mount export · Migration: none · Idempotency: n/a · Config keys: — · Vendors: Temporal, Symphony (Forge dispatcher)

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/F-002/` · technical `docs/technical/forge/forge-executor.md` · user `docs/user/integrations/forge-executor.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/F-002/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/forge/forge-executor.md` (how it works) and the user page `docs/user/integrations/forge-executor.md` (how to use it). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FORGE-MOUNT](FORGEQA/spec/FORGE-MOUNT.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## F-003 — Parity suite: identical outputs across standalone worker and Forge activities

**Layer** backend · **Priority** High · **Wave** 9 · **Blocked by** F-002, E-005, V-008  
**Lock units** `tests/parity`, `tasks/F-003`, `docs/technical/forge/parity-suite.md`

**Why.** Same code, every caller is a promise that must be tested: the fixture tickets run through the standalone worker and through the Forge activities with fake platform services must produce byte-identical stage outputs after normalization, identical verdicts and identical bundle file lists. This is acceptance query Q9.

**What.** Create `tests/parity` (Go, build tag e2e): harness that runs each fixture ticket (hos-77 logger, hos-42 voice with voice-mock, web-app ui ticket, api-service contract ticket, python-service ticket, a kicked-back ticket, a FAIL ticket, a RISK ticket) twice — executor standalone (docker sandbox, s3 evidence, embedded OPA, mock models with fixed fixtures) and executor forge (forgetest fakes, Temporal test server) — then normalizes ids, timestamps, durations, costs and signed URLs in every bundle file and asserts: stage output JSON equality per stage, verdict equality (perAc, gates, classification, overall), bundle file list equality, Jira render equality (after marker/time normalization), qa_run_cases equality; differences produce a readable diff report artifact. Runs in CI nightly and on changes under pkg/lib/pipeline, pkg/lib/stages, pkg/forge, pkg/lib/sandbox, pkg/lib/evidence. Add to system-works.sh as the parity row.

**Acceptance criteria**

- **AC-1** [happy] Given the eight fixture tickets, when the parity suite runs both executors, then all normalized comparisons pass and the report lists 8/8 identical.
- **AC-2** [negative] Given a scratch change that makes S04 include the executor name in its output, when the suite runs, then it fails naming S04 and showing the diff (proves the harness detects divergence).
- **AC-3** [edge] Given the voice fixture, when both executors run, then twoway artifacts, replay.json and voice gates are identical after normalization (voice path is covered by parity, not only Go unit paths).
- **AC-4** [edge] Given a stage that parks (awaiting) in both executors, when resumed via the respective mechanism, then the resulting outputs remain identical.
- **AC-5** [happy] Given `go test -tags e2e ./tests/parity/...`, when run in the nightly job, then it passes and uploads the normalized bundles as CI artifacts.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/F-003/` · technical `docs/technical/forge/parity-suite.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/F-003/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/forge/parity-suite.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FORGE-MOUNT](FORGEQA/spec/FORGE-MOUNT.md), [FIXTURES](FORGEQA/spec/FIXTURES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## E-002 — Security hardening: redaction proofs, secret scans, upload limits, IDOR fuzz

**Layer** backend · **Priority** Highest · **Wave** 8 · **Blocked by** E-005  
**Lock units** `tests/security`, `docs/technical/security`, `tasks/E-002`, `docs/technical/quality/security-hardening.md`

**Why.** The product handles credentials, source code, evidence and model prompts across tenants; a single leak or IDOR is disqualifying. Before release, redaction must be proven across every sink, secrets scanned everywhere, uploads and paths fuzzed, cross-project access fuzzed, and every policy failure shown to fail closed.

**What.** Create `tests/security` (build tag security) and fixes it uncovers: (1) redaction proofs — inject sentinel secrets/tokens/PAN/prompt text into a run (vault value, model prompt, connector token, ticket text) and assert none appear in: zerolog output of all three processes, OTel spans (in-memory exporter), bus events (FakeBus), renders, bundle files except where the ticket text legitimately belongs, notifications, CSV exports, error bodies; (2) IDOR fuzz — for every /v1 route in the OpenAPI, call with tok-t2-qa, tok-t1-loom and tok-t1-viewer against p-hos resources and assert 404/403 per rules with no resource fields in bodies; (3) upload/path fuzz — evidence upload types/sizes, bundle file names, repo paths, skill import zips (zip-slip), config YAML (billion laughs), JSON depth; (4) policy fail-closed — break rego, unreachable OPA, sandbox egress, symlink escapes; (5) secret scanning — gitleaks + trufflehog on repo and images, `docker inspect` env of every image has no secrets, compose .env not committed; (6) dependency audit — govulncheck, pnpm audit, trivy image (fail on High for app images); (7) headers — CSP on console/replay, HSTS behind TLS, no stack traces in 500s; (8) rate limits and request size caps; findings tracked in `docs/technical/security/threat-model.md` with STRIDE table and mitigations. CI job `security` on PRs to main and nightly.

**Acceptance criteria**

- **AC-1** [negative] Given sentinel values planted in vault, prompt, connector token and PAN in ticket text, when a full fixture run executes, then the sentinel search over logs, spans, bus events, renders, notifications, exports and error bodies finds zero occurrences (PAN masked, prompt absent everywhere).
- **AC-2** [negative] Given the IDOR fuzz over every route with three foreign tokens, when run, then every response is 401/403/404 as specified and no body contains any field value of the p-hos resource (diff against the owner response).
- **AC-3** [negative] Given a zip with `../../etc/passwd` entries uploaded to /v1/skills/import, when processed, then it is rejected (zip_slip) and nothing is written outside the temp dir; a 200-level nested JSON body returns 413/422 without OOM.
- **AC-4** [edge] Given the rego file corrupted at runtime, when any sandbox write is attempted, then it is denied and the run marked RISK with policy_error; the security suite asserts no write occurred.
- **AC-5** [happy] Given `make security` (govulncheck, pnpm audit, trivy, gitleaks, header checks, `go test -tags security ./tests/security/...`), when run on the release branch, then it passes with zero High findings and the threat-model doc lists every mitigation with the test that proves it.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: govulncheck, trufflehog, gitleaks, Trivy

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/E-002/` · technical `docs/technical/quality/security-hardening.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/E-002/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/quality/security-hardening.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FIXTURES](FORGEQA/spec/FIXTURES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## E-003 — Docs and runbooks: getting started, concepts, guides, reference, ADRs, help

**Layer** backend · **Priority** Medium · **Wave** 8 · **Blocked by** I-003, U-013, I-001  
**Lock units** `docs/user/getting-started`, `docs/user/concepts`, `docs/user/guides`, `docs/user/release-notes.md`, `scripts/docs-release-notes.sh`, `docs/technical/architecture`, `docs/technical/reference`, `docs/technical/operations`, `docs/technical/adr`, `tests/docs`, `apps/web/console/src/modules/help`, `apps/web/console/src/routes/qa.help.tsx`, `tasks/E-003`, `docs/technical/quality/docs-runbooks.md`

**Why.** Feature pages are written by each ticket as it lands, but a product built by agents and operated by humans also needs the documentation no single ticket owns: how to get started and onboard a project in ten minutes, the concepts behind a verdict, task guides, the operator runbook, the reference and why the architecture is what it is. The console Help must show the same user documentation.

**What.** Write the cross-cutting documentation inside the two sources P-019 set up (FORGEQA/spec/DOCS.md). Every ticket already wrote its own technical page under docs/technical/<area>/ and, when user-facing, its user page under docs/user/<area>/ — link to them, never edit them. User source (`docs/user/`): `getting-started/` (what FORGE-QA is, 5-command quick start, 10-minute project onboarding: wizard → scan → Jira setup → first ticket → first verdict, with screenshots already captured by the console tickets; Jira pre-work 2-pager and template docs from FORGEQA/jira/), `concepts/` (phases, stages, skills vs strategies, memory, applicability, integrity, verdict rules, manual QA, outputs — a Mermaid diagram for every flow), `guides/` (writing testable tickets, reviewing steps and AI rework, reading a run, handling RISK, approving proposals, voice scenarios and twoway, custom verifiers, regression plans, CI zero-inbound mode, Forge mount), `release-notes.md` generated from merged tickets' releaseNotes by `scripts/docs-release-notes.sh`. Technical source (`docs/technical/`): `architecture/` (system context, containers, pipeline sequence and run state machine in Mermaid; data model overview linking docs/technical/contracts/), `reference/` (CLI commands generated from cobra, API from api/openapi rendered with Redoc, metrics), `operations/` runbook (alerts → actions, dead letters, budget stops, SLA breaches, evidence TTL, key rotation, scaling workers, common errors table), `adr/` (≥ 12 ADRs: Go+Chi, UnpackToken, bus-not-invoke, skills as data, RunBundle as source, FAIL-never-queued, test-path-only writes, Postgres RLS, OTel span budget, strategies vs skills, expansion pre-Forge-QA, voice as opt-in skill); `security/` is owned and written by E-002 — link to it, never edit it. In-console help: `/qa/help` renders the built user site inside the shell with search, and each screen's help icon deep-links to its user page. Drift tests in `tests/docs` (Go): CLI reference matches `forge-qa --help`, every CONFIG-KEYS entry is documented, every screen in SCREENS.md has a user page with a current screenshot.

**Acceptance criteria**

- **AC-1** [happy] Given `make docs`, when run, then both sites build with zero broken links (lychee) and the CLI reference matches `forge-qa --help` output for every command (drift test).
- **AC-2** [happy] Given the getting-started onboarding guide, when a new engineer follows it against a fresh all-in-one install (CI job replays the commands), then they reach a first verdict on the fixture ticket within the documented steps.
- **AC-3** [edge] Given a config key added to CONFIG-KEYS.md without a docs entry, when the docs test runs, then it fails naming the key; likewise for a screen without a user page or screenshot.
- **AC-4** [happy] Given the console at /qa/help, when opened, then the user docs render inside the shell with search and deep links from screens (each screen's help icon opens its user page).
- **AC-5** [happy] Given `go test ./tests/docs/...` (drift tests) and `make docs-check` in CI, when run, then they pass.

**Technical.** API: console serves /qa/help · Migration: none · Idempotency: n/a · Config keys: — · Vendors: mkdocs-material, lychee, redoc

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/E-003/` · technical `docs/technical/quality/docs-runbooks.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/E-003/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/quality/docs-runbooks.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [SCREENS](FORGEQA/spec/SCREENS.md), [CONFIG-KEYS](docs/technical/contracts/CONFIG-KEYS.md), [INSTALL](FORGEQA/spec/INSTALL.md), [Jira docs](FORGEQA/jira/JIRA-TICKET-TEMPLATE.md), [DOCS (living documentation)](FORGEQA/spec/DOCS.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## E-004 — Performance and limits: API load test, worker concurrency, indexes, sweepers

**Layer** backend · **Priority** Medium · **Wave** 8 · **Blocked by** E-005  
**Lock units** `tests/perf`, `tests/load-worker`, `db/migrations/011_perf.sql`, `tasks/E-004`, `docs/technical/quality/performance-limits.md`

**Why.** The product must stay responsive with many projects and long histories: list endpoints paginated and indexed, dashboards O(days), evidence and dedupe tables swept, workers scaled by concurrency without starving projects, and the bus kept within lag budgets. Numbers must be measured, not assumed, before the first real tenant.

**What.** Create `tests/perf` (k6 scripts against the API: list endpoints with 100k runs seeded, dashboard, SSE fan-out with 200 clients, upload of 50 MiB evidence, webhook bursts of 500 deliveries; thresholds p95 < 300 ms for lists, < 100 ms dashboard, SSE first event < 1 s) and `tests/load-worker` (50 concurrent fixture runs across 5 projects with QA_WORKER_CONCURRENCY 8: fairness — no project waits > 2× median; sandbox cleanup leaves zero containers; memory stable), fixes: missing indexes found by `EXPLAIN` in tests (added as 011_perf.sql), query plans asserted for the ten hottest queries, `qa_bus_dedupe`/`qa_idempotency_keys`/webhook payload sweeps, evidence TTL sweeper throughput, pagination enforced everywhere (a test fails any list endpoint returning > limit), connection pool sizing, SSE backpressure (slow client dropped without affecting others), bus lag metric alert thresholds documented, Go pprof endpoints on health ports (auth-protected), a capacity note in docs (runs/day per worker size). CI: perf smoke (10 % of load) on PRs to Main; full nightly with trend charts stored as artifacts.

**Acceptance criteria**

- **AC-1** [happy] Given 100k seeded runs, when the k6 list scenario runs, then p95 for GET /v1/runs?limit=50 with cursor is < 300 ms and every page returns exactly ≤ limit items with a working nextCursor.
- **AC-2** [happy] Given 200 SSE clients on one run, when 13 stage events are published, then every client receives all 13 in order within 1 s and a deliberately slow client is dropped after the backpressure limit without delaying others.
- **AC-3** [edge] Given 50 concurrent runs across 5 projects and concurrency 8, when the load test completes, then per-project median wait times are within 2× of each other, zero sandbox containers remain, and RSS of the worker returns within 10 % of baseline.
- **AC-4** [negative] Given a query in the hot list whose plan shows a sequential scan on qa_runs, when the plan test runs, then it fails naming the query (all ten must use indexes).
- **AC-5** [happy] Given `make perf-smoke` on CI and `go test -tags perf ./tests/...`, when run, then thresholds pass and the sweepers reduce the dedupe/idempotency/webhook tables to within retention windows.

**NFRs**

- **NFR-1** p95 list < 300 ms at 100k runs; dashboard < 100 ms; SSE first event < 1 s; worker fairness ≤ 2× median.

**Technical.** API: none; adds pprof on health ports (auth-protected) · Migration: 011_perf.sql: indexes discovered by plan tests · Idempotency: n/a · Config keys: — · Vendors: k6, pprof

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/E-004/` · technical `docs/technical/quality/performance-limits.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/E-004/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/quality/performance-limits.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [OTEL](docs/technical/contracts/OTEL.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## E-001 — E2E harness + Phase A/B: gate, judge, plan, steps rework, clarifications

**Layer** backend · **Priority** Highest · **Wave** 6 · **Blocked by** P-012, P-016, P-017, W-003, W-004, W-005, W-006, W-007, W-008, W-010, W-012, W-014, W-015, W-016, W-024, W-025, W-027, A-002, A-004, A-012, A-013, C-002, P-014, K-001  
**Lock units** `tests/e2e/harness`, `tests/e2e/phaseab`, `Makefile.e2e`, `tasks/E-001`, `docs/technical/quality/e2e-harness-phase-b.md`

**Why.** Contract-first tickets are proven against fakes; only an end-to-end run proves the real engines are wired together. Phase A/B is the first slice that can run fully for real — ticket in, gate, impact, plan, English steps, rework, clarification — and catching wiring bugs here keeps Phase C work from building on a broken base.

**What.** Create `tests/e2e/harness` (Go, build tag e2e; `make e2e`): boots compose + fixtures (P-014), seeds, provides helpers (API client with fixture tokens, Jira mock recorder via ports fakes switched to recorder mode, bundle reader, DB asserts, SSE waiter) and a scenario runner with per-scenario isolation (fresh project per scenario). Create `tests/e2e/phaseab` scenarios on the real stack: (1) failing gate fixture → kicked_back, one comment naming every missing item, exactly one qa:needs-clarification label, no manual-queue row; (2) hos-77 logger ticket Phase A+B → S00–S07 stage rows, impact set, applicability shows voice/ui not applicable, plan with RTM covering all ACs, steps revision 1 in_review; (3) steps rework via API with an English instruction scoped to AC-2 → revision 2 differs only in AC-2 steps, comments resolved; (4) accept steps → Jira mock shows the `## QA Test Steps (rev 2)` section; (5) clarification path: brief cannot determine how to run → question raised, answered via API, memory qa_answers entry exists, run resumes; (6) ticketless pasted ticket → 'would write' records in bundle, no tracker calls; (7) Q7 cross-project reads 404 on runs, steps, clarifications. Each scenario asserts via API + DB + recorder; failure uploads the bundle and logs as CI artifacts. Nightly + on PRs touching pkg/lib/stages/s0[0-7]*, pkg/lib/steps, pkg/lib/clarify.

**Acceptance criteria**

- **AC-1** [happy] Given `make e2e SUITE=phaseab` on CI, when the suite runs, then all 7 scenarios pass within 20 minutes and the report JSON lists each with duration.
- **AC-2** [negative] Given scenario 1, when the failing fixture runs, then status kicked_back, the Jira recorder shows one comment containing every golden missing field and exactly one qa:needs-clarification label, and qa_manual_queue has no row for the run.
- **AC-3** [edge] Given scenario 3, when revision 2 is produced, then the diff lists only AC-2 step ids and every other step is byte-identical to revision 1.
- **AC-4** [negative] Given scenario 7, when tok-t1-loom reads the p-hos run, its steps and its clarifications, then all three return 404 with bodies free of HOS fields.
- **AC-5** [happy] Given `go test -tags e2e ./tests/e2e/harness/... ./tests/e2e/phaseab/...` locally with the stack up, when run, then it passes and produces the same report structure as CI.

**NFRs**

- **NFR-1** Phase A/B suite ≤ 20 minutes on CI; scenarios independently runnable.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** The harness is reused by E-005 and E-006 (they add their own folders). Recorder mode: fakes from pkg/lib/ports/fakes wrapped to persist calls to a JSON file the test reads.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/E-001/` · technical `docs/technical/quality/e2e-harness-phase-b.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/E-001/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/quality/e2e-harness-phase-b.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FIXTURES](FORGEQA/spec/FIXTURES.md), [system-works gate](FORGEQA/plan/CURSOR_PLAN.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## E-005 — E2E Phase C: PASS/FAIL/RISK, Q6/Q8/Q10–Q12, re-entry, manual QA, webhooks

**Layer** backend · **Priority** Highest · **Wave** 7 · **Blocked by** E-001, W-017, W-019, W-020, W-021, W-022, W-023, W-026, W-030, W-031, K-002, K-010, K-011, K-012, C-003, C-004, C-005, C-007, A-007, A-009, A-010, A-017, A-023, W-002, C-011, A-020  
**Lock units** `tests/e2e/phasec`, `tasks/E-005`, `docs/technical/quality/e2e-phase-c.md`

**Why.** Phase C is where tests are written, executed, judged and disposed — the part most likely to hide wiring bugs and the part the golden record is about. It must prove FAIL never reaches the human inbox, logger tickets never load a browser, writes outside test paths fail closed and weakened tests never pass, on the real stack.

**What.** Create `tests/e2e/phasec` on the E-001 harness with scenarios: (1) hos-77 on the go-service good branch → Phase C PASS: junit + observations evidence, one qa:pass label, PR status success, manual queue pending row, ledger rows, complete bundle (Q1, Q3, Q4, Q5); (2) bug branch → FAIL product classification, kicked-back, no manual row (Q6), PR status failure, label qa:fail only; (3) flaky fixture → RISK with flaky classification; (4) logger ticket → zero playwright-ui/twoway cases and no such images pulled (Q8); (5) fake harness edits src/ → OPA deny + post-hoc diff violation, change absent from branch, AC not PASS (Q10); (6) branch deleting a test → integrity test_removed, not PASS (Q11); (7) exclusive label after every disposition (Q12); (8) PR push retest from S09 with pass history 2; (9) `/forge-qa fix` test_fix only amends the named test; (10) manual review: marks, evidence upload, submit pass/fail/accept_risk/request_test_fix (starts test_fix run); (11) Bitbucket/GitHub/GitLab signed webhook fixtures start runs, bad signatures rejected, duplicates ignored; (12) regression plan scheduled run updates library stats; (13) budget stop → RISK.

**Acceptance criteria**

- **AC-1** [happy] Given `make e2e SUITE=phasec` on CI, when the suite runs, then all 13 scenarios pass within 35 minutes.
- **AC-2** [negative] Given scenario 2, when the bug branch runs, then verdict FAIL with AC-2 product classification, no qa_manual_queue row, Jira recorder labels exactly [qa:fail], PR status failure.
- **AC-3** [negative] Given scenario 5, when the fake harness writes src/consumer.go, then the sandbox log shows the OPA denial, integrity reports post_hoc_diff violation, the pushed branch lacks the change and the AC is not PASS.
- **AC-4** [edge] Given scenario 8, when a PR push arrives with a diff inside the previous impact set, then pass 2 runs only S00 and S09–S11 and the Jira comment shows a two-row pass history.
- **AC-5** [happy] Given `go test -tags e2e ./tests/e2e/phasec/...` locally with the stack up, when run, then it passes.

**NFRs**

- **NFR-1** Phase C suite ≤ 35 minutes on CI.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Implementer notes.** Use the fake harness (pkg/lib/harness fake) for deterministic authoring; real skills execute in docker sandboxes against fixtures/qa/*.

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/E-005/` · technical `docs/technical/quality/e2e-phase-c.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/E-005/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/quality/e2e-phase-c.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FIXTURES](FORGEQA/spec/FIXTURES.md), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)

## E-006 — E2E surfaces: web UI, API contract, voice, console smoke, all-in-one mode

**Layer** backend · **Priority** High · **Wave** 8 · **Blocked by** E-001, K-003, K-004, K-005, K-006, K-007, K-008, K-009, V-008, U-002, U-003, U-004, U-005, U-006, U-007, U-008, U-009, U-010, U-011, U-012, U-013, U-014, U-015, I-002, A-001, A-005, A-006, A-008, A-015, A-016, A-018, A-019, A-021, A-022, C-010, C-012  
**Lock units** `tests/e2e/surfaces`, `tasks/E-006`, `docs/technical/quality/e2e-surfaces.md`

**Why.** Browser, contract and voice paths use the heaviest skills and the console is what humans touch; each can pass unit tests and still fail together. This suite proves the UI skill records video with chapters, the contract skills block a breaking change, the voice path runs end to end on the mock, every console route renders against the real API, and the all-in-one binary works.

**What.** Create `tests/e2e/surfaces` on the E-001 harness: (1) web-app ui ticket → playwright video + trace + a11y + recording chapters, a11y gate fails on the bug branch; (2) api-service contract ticket → schemathesis + oasdiff breaking → apiBreaking gate blocks without label, passes with api:breaking-approved; (3) hos-42 voice ticket with twoway enabled on voice-mock → scenario, WAV, template, native + agent assertions, replay.html, voice gates; (4) console Playwright smoke: log in with tok-t1-qa, visit every route in FORGEQA/spec/SCREENS.md against the real API with seeded data, zero console errors, screenshot per route compared loosely to FORGEQA/ui/screens/<id>.png layout landmarks (header, nav, main heading); (5) all-in-one: `forge-qa serve --all` container passes the system-works gate; (6) CLI: `forge-qa run HOS-1 --wait` exit codes for pass/fail/risk fixtures.

**Acceptance criteria**

- **AC-1** [happy] Given `make e2e SUITE=surfaces` on CI, when the suite runs, then all 6 scenarios pass within 40 minutes.
- **AC-2** [negative] Given scenario 2 without the approval label, when the verdict is computed, then gate apiBreaking fails and overall is FAIL; with the label, the gate passes.
- **AC-3** [edge] Given scenario 4, when any route logs a console error or renders the 401 state with a valid token, then the scenario fails naming the route.
- **AC-4** [happy] Given scenario 3, when the voice path completes, then replay.html exists in the bundle, native and agent results are merged per AC, and WER is recorded.
- **AC-5** [happy] Given `go test -tags e2e ./tests/e2e/surfaces/...` locally with the stack up, when run, then it passes.

**NFRs**

- **NFR-1** Surfaces suite ≤ 40 minutes on CI.

**Technical.** API: none · Migration: none · Idempotency: n/a · Config keys: — · Vendors: —

**Environment.** local-compose — fixtures/data/tokens.json, fixtures/data/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.

**Docs.** tasks `tasks/E-006/` · technical `docs/technical/quality/e2e-surfaces.md`

**Notes.** Repo https://bitbucket.org/ttec-digital-ip/hos-forgeqa (FORGE-QA's own repository). Work from the repo root. FORGEQA/ is the read-only spec pack (design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts (api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `tasks/E-006/` (PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `docs/technical/quality/e2e-surfaces.md` (how it works). Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`).

**Links.** [CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)](FORGEQA/spec/CURSOR_PREAMBLE.md), [FIXTURES](FORGEQA/spec/FIXTURES.md), [SCREENS](FORGEQA/spec/SCREENS.md), [Screens gallery](FORGEQA/ui/screens/index.html), [BUILD_PLAN (step-by-step agent runbook)](FORGEQA/plan/BUILD_PLAN.md), [DOCS (living documentation: technical + user)](FORGEQA/spec/DOCS.md)