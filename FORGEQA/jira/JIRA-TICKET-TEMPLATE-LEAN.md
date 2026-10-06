# Author's minimum (what a ticket looks like BEFORE Expand) — companion to JIRA-TICKET-TEMPLATE.md v3

> Status: this file shows the minimum an author must write (Why · What · Acceptance Criteria) and, as an example, HOS-77 in that form. Everything below about *the agent extracting inside the pipeline* is superseded: expansion is a separate PRE-Forge QA step (`JIRA-EXPAND-PROMPT.md`), and Forge QA expects the expanded ticket. Kept for the worked example and the extraction table, which now describes what **Expand** produces.

**Principle:** authors write what only they know — *why*, *what*, and *how we'll know it works*. Everything structured that v1.1 asked for (release notes, flags, logging, metrics, SLA, UI details, environment, test data) is **extracted by the agent** from the prose plus project defaults, posted back as a "Here's what I understood" block, and confirmed with one click (or edited). Kick-backs happen only when *why*, *what* or the ACs are missing or untestable.

## Fields — two you set, the rest inferred

| Field | You set | Inferred by the agent (overridable) |
|---|---|---|
| Summary | yes — it *is* the release-note title (imperative, customer-readable, ≤ 80 chars) | — |
| Issue type | yes (Story · Bug · Task · Spike) | Forge Mode: Story→feature, Bug→bug, Task→refactor/docs/upgrade by keywords, Spike→plan |
| Forge Repo | only if the project has several repos | project default repo |
| Components | optional | from impact analysis (proposed as `area:*` labels) |
| Environment | optional | project default (`staging`), overridden by text ("test on preview") |
| Forge Budget, Priority, Labels | optional | project defaults; `agent:qa` added by the Jira Automation rule on `Ready for QA` |

## Description — three sections, plain prose allowed

```markdown
## Why
<!-- required · 40–150 words. Who benefits, what changes for them, why now, any number you have.
     Mention here, in plain words, if it is customer-visible or internal, and anything a customer must be told.
     → the agent extracts Release Notes (title from Summary, description, up to 3 impacts, audience, visibility). -->

## What
<!-- required · prose or bullets. Say what changes and where: services/modules, endpoints, screens, data, config,
     vendors, and — if it applies — the feature flag, the rollout idea, what should be logged/measured/alerted,
     SLOs that must hold, browsers/accessibility for UI, what is NOT in scope.
     You do not need headings for these; the agent finds them. Missing operability details are filled from project
     defaults (MEMORY: logging fields, metric conventions, SLOs) and shown to you for confirmation. -->

## Acceptance Criteria
<!-- required · the only strict syntax in the ticket: "- [ ] AC-n: Given …, when …, then <observable result with concrete data>".
     Add "(negative)", "(edge)", "(flag off)/(flag on)" where relevant. Measurable non-functionals are just ACs with a
     number and unit: "- [ ] AC-5: p95 latency of POST /v1/translate < 800 ms at 50 rps for 10 min." -->
- [ ] AC-1: …
- [ ] AC-2 (negative): …

## Notes (optional)
<!-- test data you already have, environment quirks, links (design, spec, runbook), risks, rollback. -->
```

## What the agent extracts and posts back ("Here's what I understood")

| Extracted block | From | If it can't find it |
|---|---|---|
| Release Notes (title, description ≤ 40 words, ≤ 3 impacts, audience, visibility) | Summary + Why | drafts from Why + ACs; you confirm or edit |
| Scope / Out of scope | What | asks one question only if ACs reference something not in What |
| Technical details (services, API contract additive/breaking, data/migration, config, vendors) | What + code brief (S03b) + `oasdiff` | uses the code brief; flags mismatches as RISK notes |
| User Interface (screens, states, a11y, browsers, visual baseline) | What + UI routes in the impact set + project UI defaults | applies project defaults (WCAG 2.2 AA, browser matrix) and plans state cases automatically |
| Feature flag (name, defaults per env, kill switch, behavior OFF, cleanup) | What (keywords: flag, rollout, kill switch) + config diff | asks one clarification: "Flag `X` — defaults per env and behavior when off?" and requires one AC per state |
| Logging / Metrics / Alerts | What + project **Operability defaults** (MEMORY sections `logging`, `metrics`, `slo`) + Logging spec in code brief | proposes the default contract (required log fields, metric naming, standard alerts) — confirm once per ticket or set "auto-accept" per project |
| SLA / SLO | project SLO registry (`.forge/qa/slo.yaml` or MEMORY) matched by service | none → no SLO assertions; noted |
| Analytics events | What | none → skipped |
| Environment / test data | Notes + project defaults + dataset library | proposes synthetic dataset from schemas |

The block is posted as one comment (and shown in the ticket workbench) with **Confirm** / **Edit** buttons; confirming writes the structured fields to the ticket properties (not the description) so the description stays short. Projects can set `extraction.autoConfirm: [releaseNotes, operability]` once trust is established.

## Gate rules under the lean template

| Gate | Kick-back only when |
|---|---|
| S01 | Why missing/placeholder (< 40 words) · What missing · no AC line matching the syntax |
| S02 | any AC not unambiguous/observable/bounded · set lacks negative or edge · numeric AC without unit · flagged ticket without an AC per state |
| S01-extract (new) | never kicks back; posts the understood block; at most **one** clarification question when an extraction is required but impossible (flag defaults, unknown service) |

## Example (lean) — HOS-77 · Conversation logs expire after 30 days, configurable per tenant

```markdown
## Why
Logger keeps conversation logs forever: ~$4.1k/month in Loki storage and two client DPAs require deletion after 30 days. Retail tenants with legal holds need a longer window. Customer-visible: tenants must set their retention before we enable it for them; otherwise logs older than 30 days start disappearing nightly.

## What
cmd/logger (consumer of Redis stream hos.logs.raw → Loki + Prometheus remote-write). Add default retention 30 days (LOGGER_RETENTION_DAYS_DEFAULT) and a per-tenant override 1–3650 read from tenant:{id}:config.retention_days; nightly trim at 02:00 UTC via XTRIM MINID per tenant partition plus Loki retention labels. Behind flag LOGGER_RETENTION_ENABLED (off in prod; staging runs dry-run first, kill switch = flag off or LOGGER_RETENTION_DRY_RUN=true). Emit an audit log per trim (tenant, removed, policy source, dry_run) and metrics for removed count and last success; alert if no success in 26 h. Consumer lag must stay under 5 s during trim. Not in scope: backfill deletion (HOS-79), UI.

## Acceptance Criteria
- [ ] AC-1: Given a tenant with no override and entries aged 31 and 29 days in hos.logs.raw, when the trim runs, then the 31-day entry is removed, the 29-day entry remains, and an audit log `logs.retention.trimmed` with tenant_id, removed=1 and req_id is emitted.
- [ ] AC-2: Given tenant t-legal with retention_days=365, when the trim runs on 31-day-old entries, then none are removed and the audit log reports removed=0 policy_source=tenant.
- [ ] AC-3 (negative): Given retention_days=0 or 4000, when config is read, then the default 30 is kept and `retention.invalid_override` is logged with tenant_id and value.
- [ ] AC-4 (edge): Given 10,000 entries at the 30-day boundary ±1 s, when the trim runs, then only entries older by ≥ 1 s are removed.
- [ ] AC-5 (flag off): Given LOGGER_RETENTION_ENABLED=false or dry-run, when the schedule fires, then nothing is removed and the audit log reports dry_run=true with the candidate count.
- [ ] AC-6: Given the trim completes, then logger_retention_removed_total{tenant} increases by the removed count and logger_retention_last_success_timestamp updates.
- [ ] AC-7: Trim of 1,000,000 entries across 50 tenants completes in < 120 s on local-compose and consumer lag stays < 5 s.

## Notes
Synthetic dataset with controllable timestamps, 3 tenants incl. t-legal. Runbook docs/logger/retention.md.
```

**What the agent posts back for this ticket (abridged):** Release Notes → title = Summary; description "Logs are retained 30 days by default; tenants can set 1–3650 days; a nightly job trims and audits."; impacts: logs older than the window are removed nightly once enabled · tenants set retention before enablement · new compliance metrics; audience both, announce. Flag `LOGGER_RETENTION_ENABLED` defaults prod=off, staging=on(dry-run), local=on; kill switch as stated; ACs per state present (AC-5 vs AC-1/2). Logging contract: project defaults (`ts level service event tenant_id req_id duration_ms`) + the two events named. Metrics: two named + `logger_consumer_lag_seconds` (existing). Alert: `LoggerRetentionFailed` (no success in 26 h → Sev-3, project default routing). SLO: logger ingestion 99.95% from the SLO registry — trim is off-path, no error-budget impact. Test types: unit/integration, observability, perf; strategies: gotest-unit, redis-inject, observability-logs-metrics, k6-perf. Environment: local-compose (project default). **Confirm / Edit.**
