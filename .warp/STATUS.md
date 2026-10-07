# Warp status

Warp v1.4.14

effective: runner=cloud subagentVm=false memoryCheck=false maxLocalSubagents=18 launch=worktree

Updated 2026-10-07T14:47:49Z · runState=running

Done 42 · working 18 · left 85

Estimate · agent 1421.5h · human 1.0h · elapsed 116.0h

## Working now

- **A-001** review bugbot=none ci=none fixed=0 agent=shuttle-A-001-r1 pr=https://github.com/smlsr/ForgeQA/pull/82 — Projects, members, tenants, archive and audit API with tenancy enforcement
- **A-003** review bugbot=none ci=none fixed=0 agent=shuttle-A-003-r1 pr=https://github.com/smlsr/ForgeQA/pull/84 — Work queue API and dashboard counters
- **A-004** review bugbot=none ci=none fixed=0 agent=shuttle-A-004-r1 pr=https://github.com/smlsr/ForgeQA/pull/83 — Tickets API: one parser (Jira/paste/JSON/file), workbench GET/PUT, gate, link
- **A-005** review bugbot=none ci=none fixed=0 agent=shuttle-A-005-r1 pr=https://github.com/smlsr/ForgeQA/pull/77 — Skills API: catalog, project pins, import, selftest, manifest, delete guard
- **A-006** review bugbot=none ci=none fixed=0 agent=shuttle-A-006-r1 pr=https://github.com/smlsr/ForgeQA/pull/67 — Library API: list, search by AC text, approve/retire, versions, provenance
- **A-015** review bugbot=none ci=none fixed=0 agent=shuttle-A-015-r1 pr=https://github.com/smlsr/ForgeQA/pull/72 — Memory and Scout API: entries, confirm/reject, render, import, scout run/apply
- **A-018** review bugbot=none ci=none fixed=0 agent=shuttle-A-018-r1 pr=https://github.com/smlsr/ForgeQA/pull/75 — Voice API: scenarios, compile/run/replay/promote, routes, artifacts, gating
- **A-019** review bugbot=none ci=none fixed=0 agent=shuttle-A-019-r1 pr=https://github.com/smlsr/ForgeQA/pull/68 — Repository API: tree, file, blame, PRs, search, propose test-path patch
- **A-022** review bugbot=none ci=none fixed=0 agent=shuttle-A-022-r1 pr=https://github.com/smlsr/ForgeQA/pull/78 — Datasets and custom verifiers API
- **C-003** review bugbot=none ci=none fixed=0 agent=shuttle-C-003-r1 pr=https://github.com/smlsr/ForgeQA/pull/76 — Bitbucket Cloud and DC SCM connector: PRs, comments, build status, webhooks
- **C-004** review bugbot=none ci=none fixed=0 agent=shuttle-C-004-r1 pr=https://github.com/smlsr/ForgeQA/pull/71 — GitHub SCM connector: App/PAT auth, check runs, comments, webhooks, Action
- **C-005** review bugbot=none ci=none fixed=0 agent=shuttle-C-005-r1 pr=https://github.com/smlsr/ForgeQA/pull/74 — GitLab SCM connector: MR notes, commit statuses, webhooks, browse, CI template
- **C-006** review bugbot=none ci=none fixed=0 agent=shuttle-C-006-r1 pr=https://github.com/smlsr/ForgeQA/pull/70 — Git operations library and local_fs SCM: clone, branch, commit trailers, push
- **P-013** review bugbot=none ci=none fixed=0 agent=shuttle-P-013-r1 pr=https://github.com/smlsr/ForgeQA/pull/80 — Model router: logical models, providers, JSON-mode, pricing, ledger, budgets
- **V-005** review bugbot=none ci=none fixed=0 agent=shuttle-V-005-r1 pr=https://github.com/smlsr/ForgeQA/pull/69 — twoway driver: route catalog, invocation, ports, bucket artifacts, ingestion
- **W-020** review bugbot=none ci=none fixed=0 agent=shuttle-W-020-r1 pr=https://github.com/smlsr/ForgeQA/pull/81 — S10 analyze: classification, per-AC verdict, gates, pass diff, analyst notes
- **W-021** review bugbot=none ci=none fixed=0 agent=shuttle-W-021-r1 pr=https://github.com/smlsr/ForgeQA/pull/73 — S11 dispose: render engine, Jira/PR write plan, queue XOR kick-back, assets
- **W-026** review bugbot=none ci=none fixed=0 agent=shuttle-W-026-r1 pr=https://github.com/smlsr/ForgeQA/pull/79 — Learning engine: proposals from gaps, verifiers, patterns, failures, humans

## Done

- **C-001** merged sha=ce34956278e38ada53ef09bfffd698f3d9e62d65 via=connected jira=Done — Connector framework: tracker/SCM interfaces, registry, probe, recorded HTTP
- **C-008** merged sha=c99bd5724020c7babe9b7e81a17af37a1406c14e via=connected jira=Done — Notifications: Slack, Teams, email, generic webhook with templates and redaction
- **C-011** merged sha=03e07a8234a6d9e1cf73f1be4f389d99aa228d5d via=connected jira=Done — Reports engine: ledger aggregations, monthly report, weekly changelog, CSV
- **K-013** merged sha=2c4827a12907a3641925f9d65951cf7827c268af via=connected jira=Done — Skill images: Dockerfiles per family, pinned digests, CI build and scan
- **P-001** merged sha=07f5cf95fd9ce7326ed43eb6672fa5d8fc255929 via=connected jira=Done — Monorepo skeleton: Makefile, qa-api healthz/readyz, compose, lint gates
- **P-002** merged sha=8d8abd5d6662afdc272f69d2cac0a8c8f58f8c59 via=connected jira=Done — CI pipeline: make ci on Bitbucket Pipelines with GitHub Actions mirror
- **P-003** merged sha=76cc585d2523ad5a8d63f52ca554ebd701996bb0 via=connected jira=Done — pkg/common shared types, enums, IDs and spec/schemas JSON Schemas
- **P-004** merged sha=00fef466a9b6b5cb814aadb1c6870583bb869a13 via=connected jira=Done — pkg/util: zerolog helper, redaction, ULIDs, clock, retry, fs helpers
- **P-005** merged sha=5e771cd4f9da82ba203e76d6888fc5bb968eea86 via=connected jira=Done — OpenTelemetry helper, collector compose, span budget, metric catalog
- **P-006** merged sha=6686fbbb40d622c7983ff29bfbe781dde805e153 via=connected jira=Done — Schema install script applying sql/001–004, qa_set_tenant, idempotency
- **P-007** merged sha=669c8bf41c195bd3b2d3873c45c6ee8fc0f84049 via=connected jira=Done — GORM models for all qa_* tables, tenant session hook, isolation tests
- **P-008** merged sha=85e3af4c7145b568879b24d4df0ba437ceb0e3f7 via=connected jira=Done — Chi middleware: UnpackToken auth, membership, roles, errors, pagination
- **P-010** merged sha=950422e87905c2f2e9b9a0b29032afac3afb56f9 via=connected jira=Done — Dapr qa-bus pub/sub, CloudEvents publisher/subscriber, type catalog, dedupe
- **P-014** merged sha=791377fa0701b564d2dae207e81f5304255b9b4c via=connected jira=Done — seed-dev fixtures and fixtures/qa systems under test (6 tiny projects)
- **P-016** merged sha=5d034978e2832d1ca8ab1770c37ad02cfa952dfb via=connected jira=Done — Policy engine: embedded OPA, qa.rego write-scope and tool rules, fail-closed
- **P-017** merged sha=f530768b051df3bb8bee2471cac436c78155b00b via=connected jira=Done — Sandbox adapter: interface, docker impl, host dev mode, egress and write scope
- **P-018** merged sha=a389083ec546aa0e5999366b8dc3861196da1797 via=connected jira=Done — Ports: every engine/adapter interface + in-memory fakes + conformance suites
- **P-019** merged sha=daefa1c7ab46590a7b0e766d570beed82afa2fdc via=connected jira=Done — Living docs toolchain: technical and user MkDocs sites, Mermaid, docs check
- **U-001** merged sha=b681087 via=connected jira=Done — Console app shell: TanStack Router SPA, providers, auth, switcher, nav
- **U-015** merged sha=c7fcf2f4788c2cd1f2ff5b763f8dc6d5f5f8ad85 via=connected jira=Done — packages/ui: tokens, vendored shadcn on Base UI, Tailwind v4 preset, patterns
- **U-016** merged sha=35c3250525a98fe13cb0282ca355b8ab0b329185 via=connected jira=Done — packages/contracts: Zod schemas generated from spec/openapi, drift check
- **U-017** merged sha=3db73feec1ec53ae688bb3ffbcb52828b99aa275 via=connected jira=Done — Console api layer: TanStack Query queries, mutations, keys per resource
- **U-018** merged sha=20c606f5320d4436acb40b18ff8cd16e764c76b8 via=connected jira=Done — packages/platform: HTTP client, auth core + adapters, SSE, telemetry, result
- **U-019** merged sha=e45ac98029ddfc48e6f6bf148b58e908d6eeb02e via=connected jira=Done — packages/testing + services/mock-api: MSW handlers, fixtures, local API
- **U-020** merged sha=ba86ae9997da6a26cb724b0bcf0d26b20fd5c9ed via=connected jira=Done — Front-end workspace: pnpm catalogs, Turborepo, tooling presets, boundary lint
- **V-001** merged sha=6b90e4e08756a1e4d93a13d55d276a2dd835625f via=connected jira=Done — Voice scenario schema and writer: multi-language turns, expectations, routes
- **V-002** merged sha=4d8838676548cb4d5ae4f9fba261f0e35204753a via=connected jira=Done — TTS adapters: Google, Deepgram, Azure and mock with caching and voice selection
- **V-003** merged sha=9bfd509815dbc128d107506bae274500ae23a8aa via=connected jira=Done — WAV authoring for twoway: stereo 8 kHz, channel mapping, μ-law, DTMF, lead-in
- **V-004** merged sha=00098e871a44635e5dd141f091f8c80accc82321 via=connected jira=Done — twoway template compiler and linter with the extensible artifact registry
- **V-006** merged sha=35c4e38232a3e1024f1fde407930220a782e24e8 via=connected jira=Done — Agent-side voice assertions: WER, chrF/judge, timing, trends; merged result
- **V-007** merged sha=38c4cab993fa7832a0c69a8b1a17a55e04b9d19d via=connected jira=Done — Voice replay: two-column transcript HTML, timeline, audio, twoway-native results
- **W-001** merged sha=8240a8e80dc67fc1a7704884646d73d7e71583b3 via=connected jira=Done — Worker skeleton: bus subscriber, pipeline runner, awaiting/resume, stub stages
- **W-011** merged sha=a37173ccc5d8c0f4b316bba4570686b73f4f9a8b via=connected jira=Done — S05a applicability engine: nothing mandatory, voice strictly opt-in, overrides
- **W-012** merged sha=1f2e3a60f09a1781b620a9189324733163fb94f6 via=connected jira=Done — Strategy selection engine: signals, maturity, history, vetoes, gaps → proposals
- **W-018** merged sha=82a5a716bb4ab361b4463a819119dd1017629dfc via=connected jira=Done — Integrity: forge-qa integrity checks, post-hoc diff, mutation smoke, OPA wiring
- **W-024** merged sha=410ae01c73f8249a62a41a16b0b12b8014cf6e67 via=connected jira=Done — Memory engine: entries, injection budget, learning, render, import, repo sync
- **W-025** merged sha=dca2e55363b1dd6bd8719103fbf362f538001f24 via=connected jira=Done — Scout engine: repository scan to ScoutReport and proposals; nightly propose-only
- **W-027** merged sha=77234010555db9f27f83dca41be1064dcf3d0f28 via=connected jira=Done — Library engine: registration, fingerprints, approval, stats, retire, search
- **W-028** merged sha=fa6a87d0d3cfe99aaa27a7a3b69369ba780f3aa3 via=connected jira=Done — Synthetic datasets engine: schema-driven generation, seeds, versions
- **W-029** merged sha=01db4d0daf9643778838022d50d31130620802b4 via=connected jira=Done — Recording service: Playwright video, desktop ffmpeg capture, WebVTT chapters
- … 2 more in status.json

## Left

- **A-002** queued XL — Runs API: start (lock, pass, idempotency), list, detail, SSE, cancel, resume
- **A-007** queued M — Manual queue API: enqueue rule (FAIL never), list, accept/reject, SLA
- **A-008** queued M — Manual-only sessions and per-AC marks
- **A-009** queued S — Manual evidence files: upload, list, stream, delete with limits
- **A-010** queued M — Manual submit: overall pass/fail/accept_risk/request_test_fix with AC rule
- **A-011** queued L — Plan API and approvals inbox: approve/rework plan, generic approval kinds
- **A-012** queued M — Test steps API: revisions, comments, English rework, accept/reject, Jira write
- **A-013** queued S — Clarifications API: list, answer, resume run, memory qa_answers
- **A-014** queued S — Applicability override API and strategy selections read API
- **A-016** queued M — Strategies API: CRUD, versions, proposals list/decide, human propose
- **A-017** queued M — Inventory, Areas, Regression plans and Schedules API
- **A-020** queued M — Reports, outputs and bundle API: ledger, monthly, changelog, CSV, renders
- **A-021** queued L — Connectors, environments, models, setup wizard and notifications API
- **A-023** queued L — Intake webhooks (signed, audited) and the /forge-qa command endpoint
- **A-024** queued M — Merged /openapi.json, readiness aggregation, docs page, route coverage test
- **C-002** queued L — Jira Cloud and DC connector: issues, comments, labels, fields, transitions, poll
- **C-007** queued L — qa-poller: Jira/PR writes, comment commands, polling loops, schedules, SLA sweep
- **C-009** queued S — Jira Rovo MCP tracker connector for Forge deployments with REST fallback
- **C-010** queued S — Repository service: tree, file, blame, PRs, code search, test-path proposals
- **C-012** queued M — Jira setup: custom fields, transitions bootstrap and template conformance check
- **E-001** queued XL — E2E harness + Phase A/B: gate, judge, plan, steps rework, clarifications
- **E-002** queued L — Security hardening: redaction proofs, secret scans, upload limits, IDOR fuzz
- **E-003** queued XL — Docs and runbooks: getting started, concepts, guides, reference, ADRs, help
- **E-004** queued L — Performance and limits: API load test, worker concurrency, indexes, sweepers
- **E-005** queued XL — E2E Phase C: PASS/FAIL/RISK, Q6/Q8/Q10–Q12, re-entry, manual QA, webhooks
- **E-006** queued XL — E2E surfaces: web UI, API contract, voice, console smoke, all-in-one mode
- **F-001** queued M — Forge adapters: sandbox-agent, evidence service, OPA, Bifrost, Rovo tracker
- **F-002** queued M — Forge executor: Temporal activity per stage, console mount, F-160 supersession
- **F-003** queued S — Parity suite: identical outputs across standalone worker and Forge activities
- **I-001** queued L — CLI forge-qa: run/phase/steps/memory/skills/library/integrity/doctor/jira/export
- **I-002** queued L — All-in-one: serve --all with embedded console, images, compose, release
- **I-003** queued L — install.sh, upgrade/backup/uninstall, systemd unit, cloud-init (Go re-target)
- **I-004** queued M — Helm chart, k8s-job sandbox implementation, ExternalSecrets, HPA
- **I-005** queued M — GCP Terraform: Cloud Run/GKE, Cloud SQL, GCS, Pub/Sub, Memorystore, secrets
- **I-006** queued M — CI includes: Bitbucket pipe, GitHub Action, GitLab template and forge-qa ci mode
- **I-007** queued M — Installer CI on clean VM, system-works gate script, forge-qa doctor checks
- **K-001** queued L — Skill registry and runtime: manifests, loader, project pins, selftest, Q8 guard
- **K-002** queued L — Unit framework skills: gotest-unit, vitest-unit, pytest-unit, junit-unit
- **K-003** queued S — playwright-ui skill: video/trace/HAR, axe and visual hooks, Playwright MCP
- **K-004** queued S — API request skills: playwright-api and python-api-pytest with schema validation
- … 45 more in status.json

Report: warp-complete.html generated 2026-10-07T12:29:17Z
