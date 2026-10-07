# Warp status

Warp v1.4.15

effective: runner=cloud subagentVm=false memoryCheck=false maxLocalSubagents=10 launch=worktree

Updated 2026-10-07T18:36:23Z · runState=running

Done 55 · working 25 · left 65

Estimate · agent 1421.5h · human 1.0h · elapsed 116.0h

## Working now

- **A-001** review bugbot=pass ci=green fixed=0 agent=shuttle-A-001-r1 pr=https://github.com/smlsr/ForgeQA/pull/82 — Projects, members, tenants, archive and audit API with tenancy enforcement
- **A-002** fix bugbot=fail ci=pending fixed=0 agent=subagent:A-002 pr=https://github.com/smlsr/ForgeQA/pull/102 — Runs API: start (lock, pass, idempotency), list, detail, SSE, cancel, resume
- **A-003** bugbot_running bugbot=none ci=pending fixed=0 agent=None pr=https://github.com/smlsr/ForgeQA/pull/84 — Work queue API and dashboard counters
- **A-004** review bugbot=pass ci=pending fixed=1 agent=shuttle-A-004-r1 pr=https://github.com/smlsr/ForgeQA/pull/83 — Tickets API: one parser (Jira/paste/JSON/file), workbench GET/PUT, gate, link
- **A-011** fix bugbot=fail ci=pending fixed=0 agent=shuttle-A-011 pr=https://github.com/smlsr/ForgeQA/pull/87 — Plan API and approvals inbox: approve/rework plan, generic approval kinds
- **A-012** bugbot_running bugbot=none ci=pending fixed=0 agent=subagent:A-012 pr=https://github.com/smlsr/ForgeQA/pull/98 — Test steps API: revisions, comments, English rework, accept/reject, Jira write
- **A-013** review bugbot=pass ci=green fixed=0 agent=shuttle-A-013-r1 pr=https://github.com/smlsr/ForgeQA/pull/90 — Clarifications API: list, answer, resume run, memory qa_answers
- **A-015** review bugbot=pass ci=pending fixed=0 agent=shuttle-A-015-r2 pr=https://github.com/smlsr/ForgeQA/pull/72 — Memory and Scout API: entries, confirm/reject, render, import, scout run/apply
- **A-022** review bugbot=pass ci=green fixed=0 agent=shuttle-A-022-r1 pr=https://github.com/smlsr/ForgeQA/pull/78 — Datasets and custom verifiers API
- **A-024** bugbot_running bugbot=none ci=pending fixed=0 agent=subagent:A-024 pr=https://github.com/smlsr/ForgeQA/pull/99 — Merged /openapi.json, readiness aggregation, docs page, route coverage test
- **C-003** fix bugbot=fail ci=green fixed=0 agent=shuttle-C-003-r1 pr=https://github.com/smlsr/ForgeQA/pull/76 — Bitbucket Cloud and DC SCM connector: PRs, comments, build status, webhooks
- **K-001** bugbot_running bugbot=none ci=pending fixed=0 agent=subagent:K-001 pr=https://github.com/smlsr/ForgeQA/pull/100 — Skill registry and runtime: manifests, loader, project pins, selftest, Q8 guard
- **P-011** review bugbot=pass ci=green fixed=1 agent=shuttle-P-011 pr=https://github.com/smlsr/ForgeQA/pull/86 — Secret vault: AES-GCM store, secret_ref resolver, write-only API
- **P-012** fix bugbot=fail ci=pending fixed=0 agent=subagent:P-012 pr=https://github.com/smlsr/ForgeQA/pull/103 — Object store adapter (S3/GCS/fs), evidence keys, artifact index, signed URLs
- **P-015** bugbot_running bugbot=none ci=pending fixed=0 agent=subagent:P-015 pr=https://github.com/smlsr/ForgeQA/pull/96 — Config engine: schemas, DB revisions, precedence merge, rollback, repo sync
- **U-010** fix bugbot=none ci=red fixed=0 agent=repair-U-010-2 pr=https://github.com/smlsr/ForgeQA/pull/89 — Voice Scenario Studio: timeline, compile lint, run, replay, routes, artifacts
- **W-005** bugbot_running bugbot=none ci=pending fixed=0 agent=subagent:W-005 pr=https://github.com/smlsr/ForgeQA/pull/95 — S02 AC sufficiency judge: rubric scoring, rewrites, proposed ACs, auto-apply
- **W-006** fix bugbot=fail ci=pending fixed=0 agent=subagent:W-006 pr=https://github.com/smlsr/ForgeQA/pull/104 — S03 impact analysis and area tagging (symbols, diff, OpenAPI, schema)
- **W-008** bugbot_running bugbot=none ci=pending fixed=0 agent=None pr=https://github.com/smlsr/ForgeQA/pull/85 — S04 complexity scores and blast radius: deterministic factors, Jira fields
- **W-009** bugbot_running bugbot=none ci=pending fixed=0 agent=subagent:W-009 pr=https://github.com/smlsr/ForgeQA/pull/101 — S05 inventory indexer: frameworks, test parsing, incremental cache, flake scores
- **W-013** bugbot_running bugbot=none ci=pending fixed=0 agent=subagent:W-013 pr=https://github.com/smlsr/ForgeQA/pull/97 — S06 plan generator: cases, RTM, environments, data needs, gates, Jira attachment
- **W-015** bugbot_running bugbot=none ci=pending fixed=0 agent=subagent:W-015 pr=https://github.com/smlsr/ForgeQA/pull/93 — Clarification engine: questions, delivery, parking, answers, assume mode
- **W-016** bugbot_running bugbot=none ci=pending fixed=0 agent=subagent:W-016 pr=https://github.com/smlsr/ForgeQA/pull/94 — S07 authoring ticket: Forge-format render, split by kind, inline or sub-tasks
- **W-017** review bugbot=pass ci=green fixed=1 agent=shuttle-W-017 pr=https://github.com/smlsr/ForgeQA/pull/88 — S08 authoring worker: harness adapter, skill injection, RESULT.json, commit, PR
- **W-019** bugbot_running bugbot=none ci=green fixed=0 agent=shuttle-W-019 pr=https://github.com/smlsr/ForgeQA/pull/92 — S09 execute and capture: skill runners, evidence rules, probes, retries, budget

## Done

- **A-005** merged sha=1be3a7fb7cd4d6e1a8f0b76a044ac10a3e7c285c via=local jira=Done — Skills API: catalog, project pins, import, selftest, manifest, delete guard
- **A-006** merged sha=1c42e7d480272cdb13937b2e5cd8a1c704a9a877 via=local jira=Done — Library API: list, search by AC text, approve/retire, versions, provenance
- **A-018** merged sha=6505713b1fbcf20eab77ad3acfbfb1e4cb649430 via=local jira=Done — Voice API: scenarios, compile/run/replay/promote, routes, artifacts, gating
- **A-019** merged sha=231d869f8758210b2d02d2ff9fad17aa658018f2 via=local jira=Done — Repository API: tree, file, blame, PRs, search, propose test-path patch
- **C-001** merged sha=ce34956278e38ada53ef09bfffd698f3d9e62d65 via=connected jira=Done — Connector framework: tracker/SCM interfaces, registry, probe, recorded HTTP
- **C-004** merged sha=c37819096bc9eb7f0cfa680149b7ec34fbc12a35 via=local jira=Done — GitHub SCM connector: App/PAT auth, check runs, comments, webhooks, Action
- **C-005** merged sha=108c4a95a5528a500a3010d0fc7ec50780c0f492 via=local jira=Done — GitLab SCM connector: MR notes, commit statuses, webhooks, browse, CI template
- **C-006** merged sha=7d9d0e3ea271aca2e506f834762e2837e1aaccb1 via=local jira=Done — Git operations library and local_fs SCM: clone, branch, commit trailers, push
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
- **P-013** merged sha=5307ce432f0af6bf2697f772f060bb3f22226720 via=local jira=Done — Model router: logical models, providers, JSON-mode, pricing, ledger, budgets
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
- **V-005** merged sha=af0125f8193dce2e27d7e8ee324e595d08500cf0 via=local jira=Done — twoway driver: route catalog, invocation, ports, bucket artifacts, ingestion
- **V-006** merged sha=35c4e38232a3e1024f1fde407930220a782e24e8 via=connected jira=Done — Agent-side voice assertions: WER, chrF/judge, timing, trends; merged result
- **V-007** merged sha=38c4cab993fa7832a0c69a8b1a17a55e04b9d19d via=connected jira=Done — Voice replay: two-column transcript HTML, timeline, audio, twoway-native results
- … 15 more in status.json

## Left

- **A-007** queued M — Manual queue API: enqueue rule (FAIL never), list, accept/reject, SLA
- **A-008** queued M — Manual-only sessions and per-AC marks
- **A-009** queued S — Manual evidence files: upload, list, stream, delete with limits
- **A-010** queued M — Manual submit: overall pass/fail/accept_risk/request_test_fix with AC rule
- **A-014** queued S — Applicability override API and strategy selections read API
- **A-016** queued M — Strategies API: CRUD, versions, proposals list/decide, human propose
- **A-017** queued M — Inventory, Areas, Regression plans and Schedules API
- **A-020** queued M — Reports, outputs and bundle API: ledger, monthly, changelog, CSV, renders
- **A-021** queued L — Connectors, environments, models, setup wizard and notifications API
- **A-023** queued L — Intake webhooks (signed, audited) and the /forge-qa command endpoint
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
- **K-002** queued L — Unit framework skills: gotest-unit, vitest-unit, pytest-unit, junit-unit
- **K-003** queued S — playwright-ui skill: video/trace/HAR, axe and visual hooks, Playwright MCP
- **K-004** queued S — API request skills: playwright-api and python-api-pytest with schema validation
- **K-005** queued M — API contract skills: openapi-schemathesis, spectral-oasdiff, pact-contract
- **K-006** queued S — k6-perf skill: thresholds from NFR ACs, scripts, summary JSON, load guardrails
- **K-007** queued M — Security skills: zap-baseline scan and sast-pack (semgrep, gitleaks, trivy)
- **K-008** queued M — Accessibility and visual skills: axe-a11y and lostpixel-visual baselines
- **K-009** queued S — promptfoo-ai skill: eval suites for AI features with judge and dataset inputs
- **K-010** queued S — observability-logs-metrics skill: author observation assertions from steps
- … 25 more in status.json

## Open work

open: 90
alarms: 0
stalls: 6
A-001 state=reviewing step=reviewing age=51m last=2026-10-07T14:15:55Z pr=https://github.com/smlsr/ForgeQA/pull/82 bugbot=pass ci=green ac=unknown stalled=yes retries=2 alarm=none next=rebase onto main
A-004 state=reviewing step=reviewing age=51m last=2026-10-07T14:19:49Z pr=https://github.com/smlsr/ForgeQA/pull/83 bugbot=pass ci=pending ac=unknown stalled=yes retries=3 alarm=none next=rebase onto main
A-015 state=reviewing step=reviewing age=51m last=2026-10-07T17:48:48Z pr=https://github.com/smlsr/ForgeQA/pull/72 bugbot=pass ci=pending ac=unknown stalled=yes retries=1 alarm=none next=rebase onto main
A-022 state=reviewing step=reviewing age=51m last=2026-10-07T14:10:22Z pr=https://github.com/smlsr/ForgeQA/pull/78 bugbot=pass ci=green ac=unknown stalled=yes retries=1 alarm=none next=rebase onto main
P-011 state=reviewing step=reviewing age=51m last=2026-10-07T17:43:06Z pr=https://github.com/smlsr/ForgeQA/pull/86 bugbot=pass ci=green ac=unknown stalled=yes retries=3 alarm=none next=rebase onto main
W-019 state=reviewing step=reviewing age=51m last=2026-10-07T17:43:06Z pr=https://github.com/smlsr/ForgeQA/pull/92 bugbot=none ci=green ac=unknown stalled=yes retries=2 alarm=none next=ask Bugbot again
counts: fixing=6 queued=65 reviewing=19
open-work:
A-001 state=reviewing step=reviewing age=51m last=2026-10-07T14:15:55Z pr=https://github.com/smlsr/ForgeQA/pull/82 bugbot=pass ci=green ac=unknown stalled=yes retries=2 alarm=none next=rebase onto main
A-002 state=fixing step=fix age=2m last=2026-10-07T18:26:18Z pr=https://github.com/smlsr/ForgeQA/pull/102 bugbot=fail ci=pending ac=unknown stalled=no retries=1 alarm=none next=wait for the Shuttle
A-003 state=reviewing step=fix age=4m last=2026-10-07T17:48:49Z pr=https://github.com/smlsr/ForgeQA/pull/84 bugbot=none ci=pending ac=unknown stalled=no retries=4 alarm=none next=wait for Bugbot
A-004 state=reviewing step=reviewing age=51m last=2026-10-07T14:19:49Z pr=https://github.com/smlsr/ForgeQA/pull/83 bugbot=pass ci=pending ac=unknown stalled=yes retries=3 alarm=none next=rebase onto main
A-007 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
A-008 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
A-009 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
A-010 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
A-011 state=fixing step=fix age=19m last=2026-10-07T15:22:28Z pr=https://github.com/smlsr/ForgeQA/pull/87 bugbot=fail ci=pending ac=unknown stalled=no retries=2 alarm=none next=wait for the Shuttle
A-012 state=reviewing step=implement age=21m last=2026-10-07T18:14:45Z pr=https://github.com/smlsr/ForgeQA/pull/98 bugbot=none ci=pending ac=unknown stalled=no retries=0 alarm=none next=rebase onto main
A-013 state=reviewing step=reviewing age=51m last=2026-10-07T17:55:11Z pr=https://github.com/smlsr/ForgeQA/pull/90 bugbot=pass ci=green ac=unknown stalled=no retries=0 alarm=none next=continue reviewing
A-014 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
A-015 state=reviewing step=reviewing age=51m last=2026-10-07T17:48:48Z pr=https://github.com/smlsr/ForgeQA/pull/72 bugbot=pass ci=pending ac=unknown stalled=yes retries=1 alarm=none next=rebase onto main
A-016 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
A-017 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
A-020 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
A-021 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
A-022 state=reviewing step=reviewing age=51m last=2026-10-07T14:10:22Z pr=https://github.com/smlsr/ForgeQA/pull/78 bugbot=pass ci=green ac=unknown stalled=yes retries=1 alarm=none next=rebase onto main
A-023 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
A-024 state=reviewing step=fix age=2m last=2026-10-07T18:29:16Z pr=https://github.com/smlsr/ForgeQA/pull/99 bugbot=none ci=pending ac=unknown stalled=no retries=1 alarm=none next=wait for Bugbot
C-002 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
C-003 state=fixing step=fix age=19m last=2026-10-07T14:10:18Z pr=https://github.com/smlsr/ForgeQA/pull/76 bugbot=fail ci=green ac=unknown stalled=no retries=1 alarm=none next=wait for the Shuttle
C-007 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
C-009 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
C-010 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
C-012 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
E-001 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
E-002 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
E-003 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
E-004 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
E-005 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
E-006 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
F-001 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
F-002 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
F-003 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
I-001 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
I-002 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
I-003 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
I-004 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
I-005 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
I-006 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
I-007 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
K-001 state=reviewing step=fix age=2m last=2026-10-07T18:29:16Z pr=https://github.com/smlsr/ForgeQA/pull/100 bugbot=none ci=pending ac=unknown stalled=no retries=1 alarm=none next=wait for Bugbot
K-002 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
K-003 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
K-004 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
K-005 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
K-006 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
K-007 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
K-008 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
K-009 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
K-010 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
K-011 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
K-012 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
P-009 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
P-011 state=reviewing step=reviewing age=51m last=2026-10-07T17:43:06Z pr=https://github.com/smlsr/ForgeQA/pull/86 bugbot=pass ci=green ac=unknown stalled=yes retries=3 alarm=none next=rebase onto main
P-012 state=fixing step=fix age=2m last=2026-10-07T18:26:18Z pr=https://github.com/smlsr/ForgeQA/pull/103 bugbot=fail ci=pending ac=unknown stalled=no retries=1 alarm=none next=wait for the Shuttle
P-015 state=reviewing step=fix age=2m last=2026-10-07T18:29:16Z pr=https://github.com/smlsr/ForgeQA/pull/96 bugbot=none ci=pending ac=unknown stalled=no retries=1 alarm=none next=rebase onto main
U-002 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
U-003 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
U-004 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
U-005 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
U-006 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
U-007 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
U-008 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
U-009 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
U-010 state=fixing step=fix age=19m last=2026-10-07T17:52:48Z pr=https://github.com/smlsr/ForgeQA/pull/89 bugbot=none ci=red ac=unknown stalled=no retries=1 alarm=none next=wait for the Shuttle
U-011 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
U-012 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
U-013 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
U-014 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
V-008 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
V-009 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
W-002 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
W-003 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
W-004 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
W-005 state=reviewing step=fix age=2m last=2026-10-07T18:29:16Z pr=https://github.com/smlsr/ForgeQA/pull/95 bugbot=none ci=pending ac=unknown stalled=no retries=1 alarm=none next=wait for Bugbot
W-006 state=fixing step=fix age=2m last=2026-10-07T18:26:18Z pr=https://github.com/smlsr/ForgeQA/pull/104 bugbot=fail ci=pending ac=unknown stalled=no retries=1 alarm=none next=wait for the Shuttle
W-008 state=reviewing step=fix age=2m last=2026-10-07T18:29:16Z pr=https://github.com/smlsr/ForgeQA/pull/85 bugbot=none ci=pending ac=unknown stalled=no retries=4 alarm=none next=wait for Bugbot
W-009 state=reviewing step=fix age=2m last=2026-10-07T18:29:16Z pr=https://github.com/smlsr/ForgeQA/pull/101 bugbot=none ci=pending ac=unknown stalled=no retries=1 alarm=none next=wait for Bugbot
W-010 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
W-013 state=reviewing step=fix age=2m last=2026-10-07T18:29:16Z pr=https://github.com/smlsr/ForgeQA/pull/97 bugbot=none ci=pending ac=unknown stalled=no retries=1 alarm=none next=wait for Bugbot
W-014 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
W-015 state=reviewing step=fix age=2m last=2026-10-07T18:29:16Z pr=https://github.com/smlsr/ForgeQA/pull/93 bugbot=none ci=pending ac=unknown stalled=no retries=1 alarm=none next=wait for Bugbot
W-016 state=reviewing step=fix age=2m last=2026-10-07T18:29:16Z pr=https://github.com/smlsr/ForgeQA/pull/94 bugbot=none ci=pending ac=unknown stalled=no retries=1 alarm=none next=wait for Bugbot
W-017 state=reviewing step=fix age=25m last=2026-10-07T15:30:57Z pr=https://github.com/smlsr/ForgeQA/pull/88 bugbot=pass ci=green ac=unknown stalled=no retries=2 alarm=none next=continue reviewing
W-019 state=reviewing step=reviewing age=51m last=2026-10-07T17:43:06Z pr=https://github.com/smlsr/ForgeQA/pull/92 bugbot=none ci=green ac=unknown stalled=yes retries=2 alarm=none next=ask Bugbot again
W-022 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
W-023 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
W-032 state=queued step=queued age=51m last=2026-10-07T17:45:16Z pr=none bugbot=none ci=none ac=unknown stalled=no retries=0 alarm=none next=start when a slot is free
sweep: at=2026-10-07T18:32:16Z findings=25 actions=1 skipped=17 escalated=7

Report: warp-complete.html generated 2026-10-07T16:12:31Z
