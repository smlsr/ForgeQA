from common import *

TICKETS = []
A = TICKETS.append

A(T("F-001", "Forge adapters: sandbox-agent, evidence service, OPA, Bifrost, Rovo tracker", "backend", ["forge"],
  why="Mounted in Forge, the QA agent must use the platform's own sandboxes, evidence service, policy engine, model router and Jira path so that permissions, audit and cost accounting stay in one place — while every stage keeps running the same code as standalone. The adapters are the only Forge-specific code.",
  what="Create Forge implementations behind the existing interfaces (build tag `forge` and runtime selection by QA_FORGE_MODE=true): `pkg/lib/sandbox/forge` (sandbox-agent HTTP API: create session with tier from the ticket policy (gVisor/Firecracker/VM), exec, file put/get, diff, artifact collection, close; policy hooks call Forge OPA (F-181) with qa.rego appended as a bundle; egress per Forge policy), `pkg/lib/evidence/forge` (F-165 evidence service: put/get objects under the same key scheme, marker-upserted comments parity, signed URLs), `pkg/lib/policy/forge` (remote OPA endpoint QA_FORGE_OPA_URL with local fallback deny), `pkg/lib/models/bifrost` (already a provider in P-013; add Forge logical-name passthrough and cost attribution headers), `pkg/lib/connectors/jira_rovo` (C-009) selected by default in Forge, `pkg/lib/harness/forge` (OpenCode harness through sandbox-agent). Configuration from `QA_FORGE_*` keys; `forge-qa doctor` gains Forge checks. Contract docs in spec/FORGE-MOUNT.md updated with exact endpoints used. Fakes for every Forge service ship in `pkg/lib/forgetest` for CI.",
  acs=[
    ac(1, "happy", "Given QA_FORGE_MODE=true and the forgetest fakes, when the pipeline runs the go-service fixture through S08/S09, then sessions are created via the sandbox-agent fake with the tier from the policy, writes outside scope are denied by the OPA fake with qa.rego loaded, artifacts land in the evidence fake under qa/{tenant}/… and the run completes with the same verdict as standalone."),
    ac(2, "negative", "Given the Forge OPA endpoint is unreachable, when a write is evaluated, then the decision is deny (fail closed) with reason policy_unreachable and the stage records it."),
    ac(3, "edge", "Given a model call in Forge mode, when routed, then the Bifrost provider receives the logical name (qa-planner) and cost attribution headers (tenant, project, run) and the ledger row has provider bifrost."),
    ac(4, "happy", "Given the evidence fake, when S11 upserts the Jira comment via Rovo and the evidence service stores 10-verdict.json, then the marker parity test (same marker string as F-165) passes."),
    ac(5, "happy", "Given `go test -tags forge ./pkg/lib/sandbox/forge/... ./pkg/lib/evidence/forge/... ./pkg/lib/policy/forge/... ./pkg/lib/harness/forge/... ./pkg/lib/forgetest/...`, when run, then adapter conformance suites (same as docker/s3/embedded) pass against the fakes."),
  ],
  services=["pkg/lib/sandbox/forge", "pkg/lib/evidence/forge", "pkg/lib/policy/forge", "pkg/lib/harness/forge", "pkg/lib/forgetest"],
  apiContract="none", configKeys=["QA_FORGE_MODE", "QA_FORGE_EVIDENCE_URL", "QA_FORGE_SANDBOX_AGENT_URL", "QA_FORGE_OPA_URL"],
  vendors=["Forge sandbox-agent", "Forge evidence service (F-165)", "Forge OPA (F-181)", "Bifrost"],
  blockedBy=["W-021", "C-009", "P-017", "P-016"], labels=["wave:3"],
  links=[FORGE],
))

A(T("F-002", "Forge executor: Temporal activity per stage, console mount, F-160 supersession", "backend", ["forge"],
  why="Forge dispatches work through Symphony/Temporal; the QA role must expose each stage as an idempotent activity with heartbeats and retries, keep run state in FORGE-QA's own store, mount the same console pages inside the Forge Console, and replace the old F-160 verdict with the new bundle so nothing in Forge reads two truths.",
  what="Create `cmd/qa-forge-worker` (Temporal worker registering `ForgeQaStageActivity(runId, stage)` and `ForgeQaRunWorkflow` (optional, for standalone-in-Forge tests) using the same pkg/lib/pipeline Runner with an `ActivityExecutor` that runs exactly one stage per activity, idempotent on (runId, stage) (existing ok row → return stored output), heartbeat every 30 s, retry policy from Forge, cancellation → run cancelled, awaiting → activity completes with `awaiting` and Forge's workflow waits on a signal (`forgeqa.resume`) that A-002 resume publishes); contract package `pkg/forge` with the activity input/output types and the RunRequest mapping (`caller=forge`, forge{runId, sandboxAgentUrl, policy, contextPack}); F-160 supersession: `10-verdict.json` published as the Forge QA verdict artifact, F-165 comment marker parity, `forge-qa` check name; Console mount: `apps/web/console` exports a `mountForgeQa(container, {apiBase, token, project})` bundle (Vite library build) that renders the same pages under `/forge/qa/*` inside the Forge Console using packages/ui; docs for Forge integration (`spec/FORGE-MOUNT.md` finalized with sequence diagrams).",
  acs=[
    ac(1, "happy", "Given a Temporal test server (temporalite) and the forgetest fakes, when ForgeQaRunWorkflow executes for the go-service fixture, then 13 activities run in order, each writes exactly one qa_stage_results row, heartbeats are recorded, and the verdict equals the standalone verdict for the same fixture."),
    ac(2, "edge", "Given the S06 activity returns awaiting (plan approval), when the workflow waits and the `forgeqa.resume` signal arrives after approval, then execution continues at S07 without re-running S06 (idempotent output reuse)."),
    ac(3, "negative", "Given an activity retried by Temporal after a simulated crash mid-stage, when it re-executes, then the stage runs to completion once (the partial row is replaced, not duplicated) and the bundle has one file for that stage."),
    ac(4, "happy", "Given the console library build, when mounted into a test host page with a token and project, then the Dashboard and Run detail render against the API fake with the same components and zero console errors."),
    ac(5, "happy", "Given `go test -tags forge ./cmd/qa-forge-worker/... ./pkg/forge/...` and `pnpm --filter @forge-qa/console test -- mount`, when run, then workflow/activity idempotency, heartbeat, retry, cancel, signal resume and the mount smoke pass."),
  ],
  services=["cmd/qa-forge-worker", "pkg/forge", "apps/web/console"],
  apiContract="Temporal activity contract in pkg/forge; console mount export",
  vendors=["Temporal", "Symphony (Forge dispatcher)"],
  blockedBy=["F-001", "U-005"], labels=["wave:3"],
  links=[FORGE],
))

A(T("F-003", "Parity suite: identical outputs across standalone worker and Forge activities", "backend", ["forge"],
  why="Same code, every caller is a promise that must be tested: the fixture tickets run through the standalone worker and through the Forge activities with fake platform services must produce byte-identical stage outputs after normalization, identical verdicts and identical bundle file lists. This is acceptance query Q9.",
  what="Create `tests/parity` (Go, build tag e2e): harness that runs each fixture ticket (hos-77 logger, hos-42 voice with voice-mock, web-app ui ticket, api-service contract ticket, python-service ticket, a kicked-back ticket, a FAIL ticket, a RISK ticket) twice — executor standalone (docker sandbox, s3 evidence, embedded OPA, mock models with fixed fixtures) and executor forge (forgetest fakes, Temporal test server) — then normalizes ids, timestamps, durations, costs and signed URLs in every bundle file and asserts: stage output JSON equality per stage, verdict equality (perAc, gates, classification, overall), bundle file list equality, Jira render equality (after marker/time normalization), qa_run_cases equality; differences produce a readable diff report artifact. Runs in CI nightly and on changes under pkg/lib/pipeline, pkg/lib/stages, pkg/forge, pkg/lib/sandbox, pkg/lib/evidence. Add to system-works.sh as the parity row.",
  acs=[
    ac(1, "happy", "Given the eight fixture tickets, when the parity suite runs both executors, then all normalized comparisons pass and the report lists 8/8 identical."),
    ac(2, "negative", "Given a scratch change that makes S04 include the executor name in its output, when the suite runs, then it fails naming S04 and showing the diff (proves the harness detects divergence)."),
    ac(3, "edge", "Given the voice fixture, when both executors run, then twoway artifacts, replay.json and voice gates are identical after normalization (voice path is covered by parity, not only Go unit paths)."),
    ac(4, "edge", "Given a stage that parks (awaiting) in both executors, when resumed via the respective mechanism, then the resulting outputs remain identical."),
    ac(5, "happy", "Given `go test -tags e2e ./tests/parity/...`, when run in the nightly job, then it passes and uploads the normalized bundles as CI artifacts."),
  ],
  services=["tests/parity", "ci"],
  apiContract="none",
  blockedBy=["F-002", "E-001", "V-008"], labels=["wave:4"],
  links=[FORGE, FIXTURES],
))

A(T("E-001", "End-to-end suite: system-works gate, Q1–Q12, all fixtures, all verdict paths", "backend", ["quality"],
  why="Unit tests prove parts; only an end-to-end suite proves the product: a ticket goes in, tests get written and executed, evidence appears, Jira and the PR are updated, FAIL never reaches the human inbox, projects cannot see each other, a logger ticket never loads a browser. The suite is the executable definition of done for every wave.",
  what="Create `tests/e2e` (Go, build tag e2e; `make e2e`): boots the full compose stack + fixtures (P-014), seeds, and runs scenario tests using the CLI and API: (1) gate kick-back on a failing fixture ticket → comment/label/no queue; (2) hos-77 logger ticket → Phase A/B produce steps → accept → Phase C on the fixture branch → PASS with junit + observations evidence, Jira mock comment with one qa:pass label, PR status success, manual queue row, ledger rows, bundle complete (Q1, Q3, Q4, Q5, Q8); (3) same ticket on the bug branch → FAIL: product classification, kicked-back, no manual row (Q6), PR status failure; (4) flaky fixture → RISK with flaky classification; (5) web-app ui ticket → playwright video + a11y + recording chapters; (6) api-service contract ticket → schemathesis + oasdiff breaking → blocked; (7) voice fixture → twoway mock path end to end; (8) tok-t1-loom reads a p-hos run → 404 (Q7); (9) steps rework loop (English instruction → revision 2 with diff) and clarification answer resume; (10) test_fix from manual submit; (11) regression plan scheduled run; (12) write outside test paths → fail closed (Q10) and weakened test → not PASS (Q11); (13) exclusive label after each disposition (Q12); (14) webhook intake for Bitbucket/GitHub/GitLab fixtures; (15) all-in-one mode smoke. Each scenario asserts via API, DB and mock recorders; artifacts uploaded on failure. Nightly schedule + on PRs touching pkg/lib/stages or cmd/*. Flake budget: any scenario failing twice in a week opens an issue via the CI bot.",
  acs=[
    ac(1, "happy", "Given `make e2e` on CI, when the suite runs, then all 15 scenarios pass within 45 minutes and the system-works gate rows are all PASS."),
    ac(2, "negative", "Given scenario 3, when the bug branch runs, then the verdict is FAIL with AC-2 product classification, qa_manual_queue has no row, the Jira mock has exactly the label qa:fail and the PR status is failure."),
    ac(3, "edge", "Given scenario 9, when `forge-qa steps rework <id> \"split AC-2 into positive and negative\"` runs, then revision 2 differs only in AC-2 steps and the accepted revision is what S07/S08 use (asserted from 07-authoring-ticket.json)."),
    ac(4, "negative", "Given scenario 12 with the fake harness editing src/, when Phase C runs, then OPA denial + post-hoc diff violation are recorded, the change is absent from the branch and the AC is not PASS."),
    ac(5, "edge", "Given scenario 8, when tok-t1-loom GETs the p-hos run and its artifacts, then both return 404 with bodies free of HOS fields (idor fixture)."),
    ac(6, "happy", "Given `go test -tags e2e ./tests/e2e/...` locally with the stack up, when run, then it passes and produces the same report as CI (report JSON golden structure)."),
  ],
  services=["tests/e2e", "Makefile", "ci"],
  apiContract="none",
  blockedBy=["W-022", "C-007", "I-001", "K-012", "V-008", "A-023", "U-004"], labels=["wave:4"], priority="Highest",
  links=[FIXTURES, {"title": "system-works gate", "url": "spec/CURSOR_PLAN.md"}],
  nfrs=[nfr(1, "Full e2e suite ≤ 45 minutes on CI; each scenario independently runnable.")],
))

A(T("E-002", "Security hardening: redaction proofs, secret scans, upload limits, IDOR fuzz", "backend", ["quality"],
  why="The product handles credentials, source code, evidence and model prompts across tenants; a single leak or IDOR is disqualifying. Before release, redaction must be proven across every sink, secrets scanned everywhere, uploads and paths fuzzed, cross-project access fuzzed, and every policy failure shown to fail closed.",
  what="Create `tests/security` (build tag security) and fixes it uncovers: (1) redaction proofs — inject sentinel secrets/tokens/PAN/prompt text into a run (vault value, model prompt, connector token, ticket text) and assert none appear in: zerolog output of all three processes, OTel spans (in-memory exporter), bus events (FakeBus), renders, bundle files except where the ticket text legitimately belongs, notifications, CSV exports, error bodies; (2) IDOR fuzz — for every /v1 route in the OpenAPI, call with tok-t2-qa, tok-t1-loom and tok-t1-viewer against p-hos resources and assert 404/403 per rules with no resource fields in bodies; (3) upload/path fuzz — evidence upload types/sizes, bundle file names, repo paths, skill import zips (zip-slip), config YAML (billion laughs), JSON depth; (4) policy fail-closed — break rego, unreachable OPA, sandbox egress, symlink escapes; (5) secret scanning — gitleaks + trufflehog on repo and images, `docker inspect` env of every image has no secrets, compose .env not committed; (6) dependency audit — govulncheck, pnpm audit, trivy image (fail on High for app images); (7) headers — CSP on console/replay, HSTS behind TLS, no stack traces in 500s; (8) rate limits and request size caps; findings tracked in `docs/technical/security/threat-model.md` with STRIDE table and mitigations. CI job `security` on PRs to main and nightly.",
  acs=[
    ac(1, "negative", "Given sentinel values planted in vault, prompt, connector token and PAN in ticket text, when a full fixture run executes, then the sentinel search over logs, spans, bus events, renders, notifications, exports and error bodies finds zero occurrences (PAN masked, prompt absent everywhere)."),
    ac(2, "negative", "Given the IDOR fuzz over every route with three foreign tokens, when run, then every response is 401/403/404 as specified and no body contains any field value of the p-hos resource (diff against the owner response)."),
    ac(3, "negative", "Given a zip with `../../etc/passwd` entries uploaded to /v1/skills/import, when processed, then it is rejected (zip_slip) and nothing is written outside the temp dir; a 200-level nested JSON body returns 413/422 without OOM."),
    ac(4, "edge", "Given the rego file corrupted at runtime, when any sandbox write is attempted, then it is denied and the run marked RISK with policy_error; the security suite asserts no write occurred."),
    ac(5, "happy", "Given `make security` (govulncheck, pnpm audit, trivy, gitleaks, header checks, `go test -tags security ./tests/security/...`), when run on the release branch, then it passes with zero High findings and the threat-model doc lists every mitigation with the test that proves it."),
  ],
  services=["tests/security", "docs/technical/security", "ci", "Makefile"],
  apiContract="none", vendors=["govulncheck", "trufflehog", "gitleaks", "Trivy"],
  blockedBy=["E-001"], labels=["wave:4"], priority="Highest",
  links=[FIXTURES],
))

A(T("E-003", "Docs and runbooks: getting started, concepts, guides, reference, ADRs, help", "backend", ["quality"],
  why="Feature pages are written by each ticket as it lands, but a product built by agents and operated by humans also needs the documentation no single ticket owns: how to get started and onboard a project in ten minutes, the concepts behind a verdict, task guides, the operator runbook, the reference and why the architecture is what it is. The console Help must show the same user documentation.",
  what="Write the cross-cutting documentation inside the two sources P-019 set up (spec/DOCS.md). Every ticket already wrote its own technical page under docs/technical/<area>/ and, when user-facing, its user page under docs/user/<area>/ — link to them, never edit them. User source (`docs/user/`): `getting-started/` (what FORGE-QA is, 5-command quick start, 10-minute project onboarding: wizard → scan → Jira setup → first ticket → first verdict, with screenshots already captured by the console tickets; Jira pre-work 2-pager and template docs from jira/), `concepts/` (phases, stages, skills vs strategies, memory, applicability, integrity, verdict rules, manual QA, outputs — a Mermaid diagram for every flow), `guides/` (writing testable tickets, reviewing steps and AI rework, reading a run, handling RISK, approving proposals, voice scenarios and twoway, custom verifiers, regression plans, CI zero-inbound mode, Forge mount), `release-notes.md` generated from merged tickets' releaseNotes by `scripts/docs-release-notes.sh`. Technical source (`docs/technical/`): `architecture/` (system context, containers, pipeline sequence and run state machine in Mermaid; data model overview linking docs/technical/contracts/), `reference/` (CLI commands generated from cobra, API from api/openapi rendered with Redoc, metrics), `operations/` runbook (alerts → actions, dead letters, budget stops, SLA breaches, evidence TTL, key rotation, scaling workers, common errors table), `adr/` (≥ 12 ADRs: Go+Chi, UnpackToken, bus-not-invoke, skills as data, RunBundle as source, FAIL-never-queued, test-path-only writes, Postgres RLS, OTel span budget, strategies vs skills, expansion pre-Forge-QA, voice as opt-in skill); `security/` is owned and written by E-002 — link to it, never edit it. In-console help: `/qa/help` renders the built user site inside the shell with search, and each screen's help icon deep-links to its user page. Drift tests in `tests/docs` (Go): CLI reference matches `forge-qa --help`, every CONFIG-KEYS entry is documented, every screen in SCREENS.md has a user page with a current screenshot.",
  acs=[
    ac(1, "happy", "Given `make docs`, when run, then both sites build with zero broken links (lychee) and the CLI reference matches `forge-qa --help` output for every command (drift test)."),
    ac(2, "happy", "Given the getting-started onboarding guide, when a new engineer follows it against a fresh all-in-one install (CI job replays the commands), then they reach a first verdict on the fixture ticket within the documented steps."),
    ac(3, "edge", "Given a config key added to CONFIG-KEYS.md without a docs entry, when the docs test runs, then it fails naming the key; likewise for a screen without a user page or screenshot."),
    ac(4, "happy", "Given the console at /qa/help, when opened, then the user docs render inside the shell with search and deep links from screens (each screen's help icon opens its user page)."),
    ac(5, "happy", "Given `go test ./tests/docs/...` (drift tests) and `make docs-check` in CI, when run, then they pass."),
  ],
  services=["docs/user/getting-started", "docs/user/concepts", "docs/user/guides", "docs/user/release-notes.md", "scripts/docs-release-notes.sh",
            "docs/technical/architecture", "docs/technical/reference", "docs/technical/operations", "docs/technical/adr", "tests/docs",
            "apps/web/console/src/modules/help", "apps/web/console/src/routes/qa.help.tsx"],
  apiContract="console serves /qa/help",
  vendors=["mkdocs-material", "lychee", "redoc"],
  blockedBy=["I-003", "U-013", "I-001"], labels=["wave:4"], priority="Medium",
  links=[SCREENS, CONFIG, INSTALL, {"title": "Jira docs", "url": "jira/JIRA-TICKET-TEMPLATE.md"}, {"title": "DOCS (living documentation)", "url": "spec/DOCS.md"}],
))

A(T("E-004", "Performance and limits: API load test, worker concurrency, indexes, sweepers", "backend", ["quality"],
  why="The product must stay responsive with many projects and long histories: list endpoints paginated and indexed, dashboards O(days), evidence and dedupe tables swept, workers scaled by concurrency without starving projects, and the bus kept within lag budgets. Numbers must be measured, not assumed, before the first real tenant.",
  what="Create `tests/perf` (k6 scripts against the API: list endpoints with 100k runs seeded, dashboard, SSE fan-out with 200 clients, upload of 50 MiB evidence, webhook bursts of 500 deliveries; thresholds p95 < 300 ms for lists, < 100 ms dashboard, SSE first event < 1 s) and `tests/load-worker` (50 concurrent fixture runs across 5 projects with QA_WORKER_CONCURRENCY 8: fairness — no project waits > 2× median; sandbox cleanup leaves zero containers; memory stable), fixes: missing indexes found by `EXPLAIN` in tests (added as 011_perf.sql), query plans asserted for the ten hottest queries, `qa_bus_dedupe`/`qa_idempotency_keys`/webhook payload sweeps, evidence TTL sweeper throughput, pagination enforced everywhere (a test fails any list endpoint returning > limit), connection pool sizing, SSE backpressure (slow client dropped without affecting others), bus lag metric alert thresholds documented, Go pprof endpoints on health ports (auth-protected), a capacity note in docs (runs/day per worker size). CI: perf smoke (10 % of load) on PRs to Main; full nightly with trend charts stored as artifacts.",
  acs=[
    ac(1, "happy", "Given 100k seeded runs, when the k6 list scenario runs, then p95 for GET /v1/runs?limit=50 with cursor is < 300 ms and every page returns exactly ≤ limit items with a working nextCursor."),
    ac(2, "happy", "Given 200 SSE clients on one run, when 13 stage events are published, then every client receives all 13 in order within 1 s and a deliberately slow client is dropped after the backpressure limit without delaying others."),
    ac(3, "edge", "Given 50 concurrent runs across 5 projects and concurrency 8, when the load test completes, then per-project median wait times are within 2× of each other, zero sandbox containers remain, and RSS of the worker returns within 10 % of baseline."),
    ac(4, "negative", "Given a query in the hot list whose plan shows a sequential scan on qa_runs, when the plan test runs, then it fails naming the query (all ten must use indexes)."),
    ac(5, "happy", "Given `make perf-smoke` on CI and `go test -tags perf ./tests/...`, when run, then thresholds pass and the sweepers reduce the dedupe/idempotency/webhook tables to within retention windows."),
  ],
  services=["tests/perf", "tests/load-worker", "spec/sql", "ci"],
  apiContract="none; adds pprof on health ports (auth-protected)",
  dataMigration="011_perf.sql: indexes discovered by plan tests",
  vendors=["k6", "pprof"],
  blockedBy=["E-001"], labels=["wave:4"], priority="Medium",
  links=[OTEL],
  nfrs=[nfr(1, "p95 list < 300 ms at 100k runs; dashboard < 100 ms; SSE first event < 1 s; worker fairness ≤ 2× median.")],
))
