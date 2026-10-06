# FUNCTION-CATALOG.md — everything FORGE-QA does (vFINAL-3, merged)

Every function is year-one unless marked LATER. Each row names the ticket prefix that delivers it.
Standalone full QA; also mounts in Forge (same API, same stages).

## A. Install, tenancy, surfaces
- A1 One install, N tenants, N projects. Project create/archive, quotas, members, switcher. (P, T)
- A2 Tenant required (Claims), subtenant optional; body tenant_id ignored; project by header/path. (P-004, P-009)
- A3 Surfaces: Console, CLI `forge-qa`, REST + SSE, webhooks, zero-inbound pollers, Bitbucket Pipelines
  include, GitHub Action, GitLab CI template, all-in-one (`forge-qa serve --all` with embedded console),
  Forge mount (Symphony/Temporal activity per stage). Parity asserted by the e2e suite. (D, I, F)
- A4 Installers: `install.sh` (all-in-one | compose | k8s), systemd unit, upgrade/backup/uninstall,
  cloud-init, GCP Terraform (Cloud Run/GKE + Cloud SQL + GCS + Pub/Sub + Memorystore), Helm values,
  CI-tested against a clean VM. (I)
- A5 API keys for CI/CLI; RBAC roles; audit log of every write. (T)

## B. Connectors, secrets, config
- B1 Kinds: jira_cloud, jira_dc, jira_rovo_mcp (Forge), bitbucket, bitbucket_dc, github, gitlab,
  local_fs, object_store, model_router, otel, slack, teams. Probe. Webhook or poll mode. (C)
- B2 Secret vault: names in `qa_secret_refs`, values encrypted AES-GCM, write-only API, never exported
  or logged. Refs `store:|env:|gcpsm:|vault:`. (P-011)
- B3 Config as revisions (`qa_config_revisions`) with diff, actor, rollback; kinds qa | thresholds |
  environments | areas | template | voice | strategy | memory. Optional repo sync `.forge/qa/*` by PR. (C)
- B4 Setup wizard: tracker → SCM → repos (scan) → models → evidence → template → voice(off) → verify.
  Target: green verify without editing a file by hand. (C, U)
- B5 Environments with capabilities, healthcheck, seed, allow_load. (C)
- B6 Model routes per logical name; per-run and per-day USD budgets; prices in micros; ledger. (M)

## C. Understand the system
- C1 Scout Bitbucket/GitHub/GitLab/local_fs → ScoutReport + proposals (memory, areas, environments,
  test commands, connectors, skills). Nightly propose-only. (W-scout)
- C2 MEMORY sections (FORGEQA/spec/MEMORY.md); injection budget; learning; confirm/reject/edit; repo sync. (W-mem)
- C3 Code brief S03b: whole-repo, read-only, budgeted; feeds S05/S06; shown beside steps. (W-brief)
- C4 Clarification loop: typed questions, console/Jira/Slack delivery, answers → memory, assume_and_flag. (W-clar)
- C5 Repository browser: tree, file, blame, PRs, search; propose test-path patch → PR. (C-repo, U)

## D. Intake
- D1 Jira fetch by key; D2 paste markdown/JSON; D3 PR/push (key from branch/title); D4 local file;
  D5 schedule; D6 `/forge-qa` comment commands; D7 ticketless mode (LoggingNoopTracker, "would write"). (W-S00, C)
- D8 One parser for every source (template v3; `(proposed)/(declined)` ignored; expanded blocks read). (W-S00)
- D9 Idempotent starts (`Idempotency-Key`), per-ticket lock, pass numbering, previous-run link. (P-010)

## E. Make the ticket testable (Phase A)
- E1 Gate S01 structural + semantic; OPTIONAL empty ≠ kick-back; NFR conditional. (W-S01)
- E2 AC sufficiency S02 rubric, rewrites in paste-ready syntax, proposed new ACs, optional auto-apply. (W-S02)
- E3 Workbench exchange author ↔ agent; do not start B until gate green or override. (U-work)
- E4 Write back to Jira when asked; kick-back transition, exclusive label. (C-jira)

## F. Plan (Phase B)
- F1 Impact analysis + area tagging (rules then model; proposals < 0.6). (W-S03)
- F2 Complexity + blast radius, deterministic factors, Jira fields. (W-S04)
- F3 Inventory (incremental) + library-first reuse + regression selection (TIA). (W-S05)
- F4 Applicability engine: nothing mandatory; voice strictly opt-in; human override recorded. (W-app)
- F5 Skill + strategy selection with reasons, alternatives, gaps → proposals. (W-sel)
- F6 English test steps, revisions, comments, AI rework in English, human edits, accept → Jira. (W-steps)
- F7 Plan approval (optional) and approvals inbox (FORGEQA/plan/steps/risk/costly/proposal/memory/route). (W-appr)
- F8 Authoring ticket S07 (inline in Forge, Jira sub-tasks standalone). (W-S07)

## G. Author and execute (Phase C)
- G1 Sandboxes docker | k8s-job | forge | host; egress allow-list; write scope. (X-sbx)
- G2 Skill runtime: registry, per-project pins, import, selftest, delete-guard; base pack clone. (K)
- G3 Built-in skills (FORGEQA/spec/SKILLS.md table). (K-*)
- G4 Integrity three ways; never weaken; mutation smoke; density; snapshots. (W-S08)
- G5 Execution matrix, evidence capture (junit, coverage, video/trace/HAR, k6, zap, observations,
  datasets, recording + WebVTT chapters, voice artifacts), env probes, retries, budget stop. (W-S09)
- G6 Synthetic datasets (schema, seed, versions, fingerprint). (K-data)
- G7 Observability verifiers: logs (Loki/Datadog/stdout/file), metrics (Prometheus/Datadog), stats,
  traces; excerpts as evidence. (K-obs)
- G8 Custom verifier tools authored under `tests/tools/<name>/verifier.json`; repeated ones become skills. (K-cv)
- G9 Classification product | environment | flaky | infra | test_defect; per-AC PASS/FAIL/RISK; gates;
  pass diff; accepted risks. (W-S10)

## H. Disposition and manual QA
- H1 FAIL → engineering (kicked-back), Jira/PR facts, no manual queue row. (W-S11)
- H2 PASS/RISK → manual queue with SLA unless skipWhen. (W-S11)
- H3 Approver: accept | accept-risk | reject-to-dev | request-test-fix; per-AC marks; evidence files
  (50 MiB, 20 files); manual-only sessions; pass cannot hide failed ACs. (P-022..024)
- H4 Re-entry: retest, test_fix, replan, steps_rework, resume, regression. (W-reentry)
- H5 SLA sweep + notifications. (C-notify)

## I. Library, inventory, regression, learning
- I1 Inventory = files; library = approved TestAssets with versions, fingerprint, provenance, stats. (L)
- I2 Reuse engine prefers library › inventory › new. (W-S05)
- I3 Areas (tree, rules, voice flag) + regression plans (area/full/pins, schedule, env, run-now). (R)
- I4 Strategy learning: gap / repeated verifier / pattern / failure pattern / human → review → install. (L-learn)
- I5 Flake governance: nightly runs, flake scores, quarantine proposals, known_flakes memory. (R)

## J. Voice (skill, opt-in)
- J1 Scenario writer (multi-language turns), TTS adapters (Google/Deepgram/Azure/mock), stereo WAV
  authoring (channels, μ-law, 20 ms alignment, inband DTMF, lead-in), twoway compiler + linter,
  driver (ports, out prefixes, bucket), artifact ingestion (extensible registry), dual assertions
  (native + agent WER/chrF/judge/timing), replay HTML, route catalog + route requests, suite promotion PR. (V)
- J2 Voice Scenario Studio hidden unless twoway enabled. (U-voice)

## K. Outputs (always)
- K1 RunBundle (FORGEQA/spec/OUTPUTS.md) — single source; renders persisted. (W-bundle)
- K2 Jira living comment + fields + exclusive label + transitions + commands ack. (C-jira)
- K3 PR check + comment (Bitbucket build status / GitHub check / GitLab status). (C-scm)
- K4 Work ledger per PR/ticket/run/stage/model/skill; reports; CSV; monthly printable; weekly changelog
  from releaseNotes. (M, RPT)
- K5 Notifications Slack/Teams/email/webhook. (C-notify)

## L. Isolation and quality gates (acceptance Q1–Q8 + golden record)
- Q1 verdict + artifacts by run id · Q2 project/tenant from token · Q3 skills per case · Q4 library reuse
  query · Q5 manual inbox per project · Q6 FAIL never queued · Q7 cross-project 404 · Q8 logger ticket
  loads no browser/SIP · Q9 same code both executors (parity) · Q10 write outside test paths fails
  closed · Q11 weakened test → RISK/FAIL · Q12 exclusive qa: label.
