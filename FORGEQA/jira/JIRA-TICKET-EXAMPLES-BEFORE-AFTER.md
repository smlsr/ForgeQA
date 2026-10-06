# Two tickets, before and after Expand · template v3

(A) follows `JIRA-TICKET-INPUT-TEMPLATE.md` (empty optional stubs omitted here for brevity — in Jira they stay in place); (B) follows `JIRA-TICKET-EXPANDED-TEMPLATE.md` v3.1 and was produced by `JIRA-EXPAND-PROMPT.md` v2.1.

Each example shows **(A) what the author typed** — the required core plus any optional call-outs they cared about — and **(B) the same ticket after the Expand prompt ran** (`JIRA-EXPAND-PROMPT.md` in Claude Code with the repo open). Author lines are unchanged in (B); every addition starts with an `(AI-expanded — sources: …)` line, and the prompt's question list follows. Both (B) tickets pass Forge QA's S01/S02 gates.

---

# Example 1 · HOS-42 — Real-time ES↔EN translation must survive agent barge-in

## (A) Author's ticket — before Expand

| Field | Value |
|---|---|
| Summary | Real-time ES↔EN translation must survive agent barge-in |
| Issue type | Story |
| Forge Repo | https://github.com/ttec/humanifyos-voice |

```markdown
## Why
Spanish-speaking customers on the ES trunk hear untranslated agent speech whenever the agent starts talking before the customer finishes. Support QA sampled 120 August calls: 31% had at least one untranslated agent turn and those calls scored 0.9 lower on CSAT. Customer-visible for the LATAM retail client; we should announce it.

## What
Detect barge-in on the agent leg and close the customer's STT segment at the overlap boundary instead of waiting for silence, then translate the agent turn immediately. Put it behind a flag so we can roll out per tenant. Degrade gracefully if DeepL is down. Not in scope: PT-BR, glossary handling (HOS-51), agent desktop UI.

## Acceptance Criteria
- [ ] AC-1: Given an EN agent and an ES customer on an active call on route 12345-deepl, when the agent begins speaking 3 s after the customer starts, then the ES translation of the agent utterance is present in TRANSCRIPT elements[].translated and STATS translation_latency_ms ≤ 1500 for that leg.
- [ ] AC-2: Given overlapping speech of ≥ 700 ms, when both parties are transcribed, then each TRANSCRIPT element is attributed to the correct participant and the caller's overlapped phrase appears contiguously with WER ≤ 15%.
- [ ] AC-3 (negative): Given DeepL returns HTTP 503 for a turn, when that turn ends, then the call continues untranslated for that turn, the next turn is translated, and a translation.degraded log event with the call's req_id is emitted within 2 s.
- [ ] AC-4 (nfr): p95 translation latency < 800 ms at 50 concurrent calls for 10 min on preview.

## Feature Flag & Rollout
- Specific instructions: LATAM retail tenant first, then 25% → 100% of ES-trunk tenants over two weeks. Never enable for tenant `t-gov-mx` until their DPA addendum is signed.
```

## (B) After Expand

| Field | Value |
|---|---|
| Summary | Real-time ES↔EN translation must survive agent barge-in |
| Issue type | Story |
| Forge Mode | feature *(AI-expanded — inferred from issue type)* |
| Forge Repo | https://github.com/ttec/humanifyos-voice |
| Components | translation, sip-media *(AI-expanded — sources: paths internal/translate/**, internal/media/**, internal/sip/** per .forge/qa/areas.yaml)* |
| Environment | staging; voice E2E on local no-DB ADDI; NFR on preview *(AI-expanded — sources: AC-1 route, AC-4, MEMORY environments)* |

```markdown
## Why
Spanish-speaking customers on the ES trunk hear untranslated agent speech whenever the agent starts talking before the customer finishes. Support QA sampled 120 August calls: 31% had at least one untranslated agent turn and those calls scored 0.9 lower on CSAT. Customer-visible for the LATAM retail client; we should announce it.

## What
Detect barge-in on the agent leg and close the customer's STT segment at the overlap boundary instead of waiting for silence, then translate the agent turn immediately. Put it behind a flag so we can roll out per tenant. Degrade gracefully if DeepL is down. Not in scope: PT-BR, glossary handling (HOS-51), agent desktop UI.

## Acceptance Criteria
- [ ] AC-1: Given an EN agent and an ES customer on an active call on route 12345-deepl, when the agent begins speaking 3 s after the customer starts, then the ES translation of the agent utterance is present in TRANSCRIPT elements[].translated and STATS translation_latency_ms ≤ 1500 for that leg.
- [ ] AC-2: Given overlapping speech of ≥ 700 ms, when both parties are transcribed, then each TRANSCRIPT element is attributed to the correct participant and the caller's overlapped phrase appears contiguously with WER ≤ 15%.
- [ ] AC-3 (negative): Given DeepL returns HTTP 503 for a turn, when that turn ends, then the call continues untranslated for that turn, the next turn is translated, and a translation.degraded log event with the call's req_id is emitted within 2 s.
- [ ] AC-4 (nfr): p95 translation latency < 800 ms at 50 concurrent calls for 10 min on preview.

(AI-expanded — proposed additional ACs, author to accept or decline; sources: internal/media/textemitter.go, configs/translate.yaml, template rule "one AC per flag state")
- [ ] AC-5 (flag off, proposed): Given TRANSLATE_BARGE_IN=off, when the agent speaks during customer speech, then no barge-in segmentation occurs, the customer segment closes on silence as before, and the POST /v1/translate response has overlapMs = 0.
- [ ] AC-6 (flag on, proposed): Given TRANSLATE_BARGE_IN=on, when the first agent turn is translated, then the response includes overlapMs > 0 and a log line event=translate.turn flag=barge_in is emitted.
- [ ] AC-7 (edge, proposed): Given overlap shorter than TRANSLATE_OVERLAP_MIN_MS (default 300 ms, e.g. 250 ms), when the agent speaks, then no barge-in segmentation occurs (overlapMs = 0).
- [ ] AC-8 (nfr, proposed): STATS asr_errors = 0 across the test call.

## Technical Details
(AI-expanded — sources: internal/translate/handler.go, internal/media/textemitter.go, internal/sip/media.go, openapi/translate.yaml, configs/translate.yaml)
- Services / modules: internal/translate/handler.go (TranslateTurn), internal/media/textemitter.go (segment close on overlap boundary — new branch), internal/sip/media.go (per-leg RTP → STT; unchanged contract).
- API contract: POST /v1/translate — additive: new response field `overlapMs` (integer, ms). oasdiff vs main: no breaking changes.
- Data / schema / migration: none. TRANSCRIPT element gains `overlap_ms` (optional) in the bucket JSON — additive for downstream readers.
- Idempotency / retries / timeouts: DeepL client already retries 2× with 400 ms backoff (internal/mt/deepl.go); on 503 after retries the turn is marked degraded — matches AC-3. Segmentation runs on the media goroutine; overlap detection must not block RTP (< 5 ms budget per packet, see media.go comments).
- Config keys / secrets (names only): TRANSLATE_BARGE_IN (new flag), TRANSLATE_OVERLAP_MIN_MS (new, default 300), DEEPL_API_KEY, DEEPGRAM_API_KEY (existing).
- Vendors / integrations: Deepgram ASR, DeepL MT, Google TTS (route 12345-deepl).
- Specific instructions for implementers or QA: (none from author)

## Feature Flag & Rollout
- Specific instructions: LATAM retail tenant first, then 25% → 100% of ES-trunk tenants over two weeks. Never enable for tenant `t-gov-mx` until their DPA addendum is signed.
(AI-expanded — sources: configs/translate.yaml, internal/config/flags.go, MEMORY environments)
- Flag name: TRANSLATE_BARGE_IN · Owner: voice platform team
- Default per environment: local-compose=on · preview=on · staging=off · prod=off
- Rollout plan: per author instructions above; tenant allowlist via `translate.bargeIn.tenants` in configs/translate.yaml; `t-gov-mx` excluded explicitly.
- Kill switch: set TRANSLATE_BARGE_IN=off (hot-reloaded by the config watcher, < 1 min).
- Behavior when OFF: pre-change path in textemitter.go (segment closes on silence); overlapMs = 0.
- Cleanup ticket: proposed HOS-60 "Remove TRANSLATE_BARGE_IN after 100% for 2 weeks".

## Release Notes
(AI-expanded — sources: Summary, Why)
- Title: Real-time translation now keeps up when agents talk over customers
- Description: Agent speech that starts while the customer is still talking is now translated within 1.5 s and attributed to the right speaker in transcripts.
- Impact 1: Spanish-trunk customers no longer hear untranslated agent turns during overlap.
- Impact 2: Transcripts and the translate API include a new overlapMs value (additive).
- Impact 3: If the translation vendor is unavailable, that turn continues untranslated and is logged as degraded.
- Audience: customer · Visibility: announce

## User Interface
(AI-expanded — sources: impact set has no UI routes) Not applicable — no UI change.

## Logging
(AI-expanded — sources: MEMORY logging defaults, internal/translate/handler.go existing events)
- Events: event=translate.turn · info · per translated turn · fields leg overlap_ms latency_ms vendor flag; event=translation.degraded · warn · on vendor failure after retries · fields vendor status req_id
- Required fields on every line: ts level service=translate event tenant_id req_id duration_ms
- Never log: transcript text or audio (redaction rule RR-7) · Retention / destination: Loki 30 d, tenant label

## Metrics, Monitoring & SLO
(AI-expanded — sources: internal/translate/metrics.go, MEMORY slo registry, MEMORY metric naming)
- Metrics: translation_turns_total{tenant,status="ok|degraded"} counter (existing) · translation_latency_seconds{tenant} histogram (existing) · translation_overlap_ms{tenant} histogram (new)
- Dashboard / panel: Grafana "Voice / Translation" — add Overlap panel · Alerts: TranslationLatencyHigh → p95 > 1200 ms for 5 min → Sev-3 voice on-call; TranslationDegradedRate → degraded turns > 2% for 10 min → Sev-2
- SLO / SLA touched: translation availability 99.9% monthly (no error-budget impact expected); latency SLO p99 < 1.5 s (AC-1/AC-4 enforce tighter)

## Analytics / Statistics Events
(AI-expanded — sources: internal/analytics/events.go) conversation.translation_quality · at call end · attributes overlap_turns degraded_turns avg_latency_ms · consumer: conversation analytics (CSAT correlation)

## Environment & Test Data
(AI-expanded — sources: AC-1, AC-4, MEMORY environments, .forge/qa/voice/scenarios/)
- Environment: staging for API/unit; voice E2E on local no-DB ADDI route 12345-deepl (features translation, deepl, deepgram_asr, google_tts); AC-4 on preview (staging has allowLoad:false)
- Test data: synthetic two-party scenario translation-refund-es-en (5 turns, ES caller / EN agent, one 700 ms overlap); no production recordings

## Dependencies, Risks & Links
(AI-expanded — sources: git log internal/media, MEMORY do_not, openapi/translate.yaml)
- Depends on: none open · Vendors / routes / secrets in test: route 12345-deepl; DEEPL_API_KEY, DEEPGRAM_API_KEY (store refs)
- Risks / rollback: TextEmitter is shared by all voice features (high blast radius) — flag off restores old path; overlap detection on the media goroutine is latency-sensitive
- Links: spec openapi/translate.yaml · scenario .forge/qa/voice/scenarios/translation-refund-es-en.json · design https://ttec.atlassian.net/wiki/x/abc (from ticket link)
```

**Questions for the author (from Expand)**
1. Feature Flag — confirm the flag name `TRANSLATE_BARGE_IN` (not yet in code) and that `t-gov-mx` exclusion belongs in the tenant allowlist rather than a hard-coded deny.
2. Acceptance Criteria — accept (remove the `proposed` tag) or decline (change it to `declined`) proposed AC-5…AC-8.
3. Release Notes — is "within 1.5 s" the number you want customers to see, or should the description avoid a figure?

---

# Example 2 · HOS-77 — Conversation logs expire after 30 days, configurable per tenant

## (A) Author's ticket — before Expand

| Field | Value |
|---|---|
| Summary | Conversation logs expire after 30 days, configurable per tenant |
| Issue type | Story |

```markdown
## Why
Logger keeps conversation logs forever: ~$4.1k/month in Loki storage and two client DPAs require deletion after 30 days. Retail tenants with legal holds need a longer window. Customer-visible: tenants must set their retention before we enable it for them; otherwise logs older than 30 days start disappearing nightly.

## What
cmd/logger consumes Redis stream hos.logs.raw and writes to Loki + Prometheus remote-write. Add default retention 30 days and a per-tenant override 1–3650 read from tenant config; nightly trim at 02:00 UTC. Must be flag-gated with a dry-run mode we run in prod for a week first. Emit an audit log per trim. Not in scope: backfill deletion (HOS-79), UI.

## Acceptance Criteria
- [ ] AC-1: Given a tenant with no override and entries aged 31 and 29 days in hos.logs.raw, when the trim runs, then the 31-day entry is removed, the 29-day entry remains, and an audit log logs.retention.trimmed with tenant_id, removed=1 and req_id is emitted.
- [ ] AC-2: Given tenant t-legal with retention_days=365, when the trim runs on 31-day-old entries, then none are removed and the audit log reports removed=0 policy_source=tenant.
- [ ] AC-3 (negative): Given retention_days=0 or 4000, when config is read, then the default 30 is kept and retention.invalid_override is logged with tenant_id and value.
- [ ] AC-4 (flag off): Given the flag is off or dry-run is on, when the schedule fires, then nothing is removed and the audit log reports dry_run=true with the candidate count.

## Technical Details
- Specific instructions for implementers or QA: use XTRIM MINID per tenant partition (not XDEL loops); trim must never run on the ingestion goroutine.
<!-- expand: check how Loki retention is configured today before proposing labels -->

## Logging
<!-- do-not-expand -->
- Events: logs.retention.trimmed (info; tenant_id removed candidates policy_source dry_run req_id duration_ms); retention.invalid_override (warn; tenant_id value)
- Never log payload contents.
```

## (B) After Expand

| Field | Value |
|---|---|
| Summary | Conversation logs expire after 30 days, configurable per tenant |
| Issue type | Story |
| Forge Mode | feature *(AI-expanded — inferred from issue type)* |
| Forge Repo | https://github.com/ttec/humanifyos-voice *(AI-expanded — project default, single repo)* |
| Components | data-platform *(AI-expanded — sources: cmd/logger/**, internal/logger/** per areas.yaml)* |
| Environment | local-compose *(AI-expanded — MEMORY default; docker-compose.test.yml has redis, loki-mock, prom-mock)* |

```markdown
## Why
Logger keeps conversation logs forever: ~$4.1k/month in Loki storage and two client DPAs require deletion after 30 days. Retail tenants with legal holds need a longer window. Customer-visible: tenants must set their retention before we enable it for them; otherwise logs older than 30 days start disappearing nightly.

## What
cmd/logger consumes Redis stream hos.logs.raw and writes to Loki + Prometheus remote-write. Add default retention 30 days and a per-tenant override 1–3650 read from tenant config; nightly trim at 02:00 UTC. Must be flag-gated with a dry-run mode we run in prod for a week first. Emit an audit log per trim. Not in scope: backfill deletion (HOS-79), UI.

## Acceptance Criteria
- [ ] AC-1: Given a tenant with no override and entries aged 31 and 29 days in hos.logs.raw, when the trim runs, then the 31-day entry is removed, the 29-day entry remains, and an audit log logs.retention.trimmed with tenant_id, removed=1 and req_id is emitted.
- [ ] AC-2: Given tenant t-legal with retention_days=365, when the trim runs on 31-day-old entries, then none are removed and the audit log reports removed=0 policy_source=tenant.
- [ ] AC-3 (negative): Given retention_days=0 or 4000, when config is read, then the default 30 is kept and retention.invalid_override is logged with tenant_id and value.
- [ ] AC-4 (flag off): Given the flag is off or dry-run is on, when the schedule fires, then nothing is removed and the audit log reports dry_run=true with the candidate count.

(AI-expanded — proposed additional ACs, author to accept or decline; sources: internal/logger/retention.go (new), internal/logger/metrics.go, template rule "one AC per flag state", MEMORY slo)
- [ ] AC-5 (flag on, proposed): Given LOGGER_RETENTION_ENABLED=true and dry-run off, when the trim completes, then logger_retention_removed_total{tenant} increases by the removed count and logger_retention_last_success_timestamp is updated.
- [ ] AC-6 (edge, proposed): Given 10,000 entries at the 30-day boundary ±1 s, when the trim runs, then only entries older by ≥ 1 s are removed (boundary exclusive).
- [ ] AC-7 (nfr, proposed): Trim of 1,000,000 entries across 50 tenants completes in < 120 s on local-compose (4 vCPU) and consumer lag on hos.logs.raw stays < 5 s throughout.

## Technical Details
- Specific instructions for implementers or QA: use XTRIM MINID per tenant partition (not XDEL loops); trim must never run on the ingestion goroutine.
<!-- expand: check how Loki retention is configured today before proposing labels -->
(AI-expanded — sources: cmd/logger/main.go, internal/logger/consumer.go, internal/tenant/config.go, deploy/loki/loki-config.yaml, configs/logger.local.yaml)
- Services / modules: cmd/logger (scheduler entry), internal/logger/consumer.go (consumer group `logger`, XREADGROUP), new internal/logger/retention.go (RetentionPolicy{tenantId, days, source}), internal/tenant/config.go (reads tenant:{id}:config hash).
- API contract: none (no HTTP surface changes).
- Data / schema / migration: none in Postgres. Redis: per-tenant stream partitions hos.logs.raw:{tenant}; XTRIM MINID with the retention cutoff id per author instruction. Loki: retention is currently a single global `retention_period: 0s` in deploy/loki/loki-config.yaml (compactor disabled) — per-tenant retention requires enabling the compactor with `retention_enabled: true` and `retention_stream` rules by tenant label (limits_config.per_tenant_override_config). Proposed as part of this ticket's What; author to confirm.
- Idempotency / retries / timeouts: trim is idempotent (MINID is monotonic); scheduler must skip if the previous run is still in progress (lock key logger:retention:lock, TTL 1 h); run in its own goroutine per author instruction.
- Config keys / secrets (names only): LOGGER_RETENTION_ENABLED (new flag), LOGGER_RETENTION_DRY_RUN (new), LOGGER_RETENTION_DAYS_DEFAULT (new, 30), tenant hash field retention_days (1–3650).
- Vendors / integrations: Redis 7, Loki, Prometheus remote-write.

## Feature Flag & Rollout
(AI-expanded — sources: What ("flag-gated with dry-run… prod for a week"), configs/logger.*.yaml, MEMORY environments)
- Flag name: LOGGER_RETENTION_ENABLED · Owner: data platform
- Default per environment: local-compose=on · preview=on · staging=on (LOGGER_RETENTION_DRY_RUN=true) · prod=off
- Rollout plan: prod dry-run for one week (audit only), then enable per tenant after DPA review confirms each tenant's retention_days.
- Kill switch: flag off, or LOGGER_RETENTION_DRY_RUN=true (both hot-reloaded).
- Behavior when OFF: no trimming; consumer unchanged.
- Cleanup ticket: proposed HOS-95 "Remove LOGGER_RETENTION_ENABLED after all tenants enabled".

## Release Notes
(AI-expanded — sources: Summary, Why)
- Title: Conversation logs now expire after 30 days (configurable per tenant)
- Description: Logs are retained 30 days by default; tenants with legal-hold needs can set 1–3650 days. A nightly job trims expired entries and records an audit event.
- Impact 1: Once enabled for a tenant, logs older than the retention window are removed nightly.
- Impact 2: Tenants needing longer retention must set retention_days before enablement.
- Impact 3: New audit event and metrics are available for compliance reporting.
- Audience: both · Visibility: announce

## User Interface
(AI-expanded — sources: What "Not in scope: UI") Not applicable.

## Logging
<!-- do-not-expand -->
- Events: logs.retention.trimmed (info; tenant_id removed candidates policy_source dry_run req_id duration_ms); retention.invalid_override (warn; tenant_id value)
- Never log payload contents.

## Metrics, Monitoring & SLO
(AI-expanded — sources: internal/logger/metrics.go, MEMORY metric naming, MEMORY slo registry)
- Metrics: logger_retention_removed_total{tenant} counter (new) · logger_retention_last_success_timestamp gauge (new) · logger_consumer_lag_seconds{group} gauge (existing)
- Dashboard / panel: Grafana "Data Platform / Logger" — new Retention row · Alerts: LoggerRetentionFailed → no last_success update in 26 h → Sev-3; LoggerConsumerLagHigh → lag > 30 s for 5 min → Sev-2 (existing alert; verify it still fires during trim)
- SLO / SLA touched: logger ingestion availability 99.95% monthly — trim runs off the ingestion path, no error-budget impact expected; RPO for deleted entries = retention window by design (dry-run week mitigates)

## Analytics / Statistics Events
(AI-expanded — sources: MEMORY qa_answers "compliance report consumes audit events") compliance.retention_run · nightly · attributes tenant_id removed policy_source · consumer: compliance report (DPA evidence)

## Environment & Test Data
(AI-expanded — sources: MEMORY build_run/test_commands, docker-compose.test.yml)
- Environment: local-compose (redis, loki-mock, prom-mock); run with `go run ./cmd/logger --config configs/logger.local.yaml`
- Test data: synthetic dataset logs-retention-baseline (seeded entries with controllable ts; 3 tenants incl. t-legal); never production logs

## Dependencies, Risks & Links
(AI-expanded — sources: git log cmd/logger, docs/logger/)
- Depends on: none · Vendors / routes / secrets in test: none beyond local containers
- Risks / rollback: trim is destructive — dry-run week first; rollback = flag off or dry-run on; Loki compactor enablement is a deployment change (see Technical Details) and should ship first
- Links: runbook docs/logger/retention.md (to be created) · dashboard grafana/logger
```

**Questions for the author (from Expand)**
1. Technical Details — Loki retention is currently global (`retention_period: 0s`, compactor off). Per-tenant retention needs the compactor and per-tenant limits. Is that in scope here, or should Loki keep its current behavior and only Redis be trimmed?
2. Acceptance Criteria — accept (remove the `proposed` tag) or decline (change it to `declined`) proposed AC-5…AC-7.
3. Feature Flag — confirm staging should run with dry-run on rather than fully on.
4. Environment & Test Data — is a 1M-entry dataset acceptable in local-compose, or should AC-7 target preview?

---

## What to notice

- Author text is byte-identical between (A) and (B), including the `<!-- do-not-expand -->` Logging section in HOS-77 and the author's "Specific instructions" lines, which Expand treated as constraints.
- Expand only added what it could cite (file paths, MEMORY sections); where the code disagreed with the ticket (Loki retention) it wrote what it found and asked, rather than assuming.
- Proposed ACs sit below the author's list and are tagged `(proposed)`; the author accepts by removing the tag or declines by changing it to `(declined)` on the same line (never by deleting — a deleted line cannot be recognized on re-expand). Forge QA ignores `(proposed)` and `(declined)` lines; AC numbers are never reused.
- The flag rule ("one AC per state") surfaced as proposed ACs in both tickets — in HOS-42 both states were missing; in HOS-77 only the ON state was.
