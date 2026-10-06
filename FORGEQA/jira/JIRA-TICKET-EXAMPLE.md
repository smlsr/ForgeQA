# Forge QA — example tickets (two) · template v3 (expanded form, v1.1 layout)

> For the before/after pair (author input → Expand output) see `JIRA-TICKET-EXAMPLES-BEFORE-AFTER.md` — that file is the primary example set.

Both examples are shown **after Expand**: an author wrote Why / What / ACs (and, in HOS-42, a specific feature-flag instruction); the Expand step filled the OPTIONAL sections. In a real ticket, AI-filled sections carry an `(AI-expanded — sources: …)` first line; omitted here for readability. See `JIRA-TICKET-TEMPLATE-LEAN.md` for the same HOS-77 ticket *before* Expand.

Both examples pass S01 and S02 as written. Example A is a voice-path feature (the agent will select `twoway-voice-e2e` among its strategies); Example B is a plain backend service (no voice, no UI — the agent will select `redis-inject`, `observability-logs-metrics` and Go unit strategies). Same template, different applicable test types.

---

## Example A · HOS-42 — Real-time ES↔EN translation must survive agent barge-in

| Field | Value |
|---|---|
| Issue type | Story |
| Forge Mode | feature |
| Forge Repo | https://github.com/ttec/humanifyos-voice |
| Components | translation, sip-media |
| Environment | staging (voice E2E on local no-DB ADDI, route `12345-deepl`) |
| Forge Budget | 25 |
| Priority | High |
| Labels | agent:qa |
| Links | blocks HOS-44 · design: https://ttec.atlassian.net/wiki/x/abc |

```markdown
## Business Case
Spanish-speaking customers on the ES trunk currently hear untranslated agent speech whenever the agent starts talking before the customer has finished (barge-in). Support QA sampled 120 calls in August: 31% contained at least one untranslated agent turn, and those calls scored 0.9 points lower on CSAT. Delivering translation within 1.5 s even under overlap removes the largest single cause of translation complaints for the LATAM retail client.

## Release Notes
- Title: Real-time translation now keeps up when agents talk over customers
- Description: Agent speech that starts while the customer is still talking is now translated within 1.5 s and attributed to the right speaker in transcripts.
- Impact 1: Spanish-trunk customers no longer hear untranslated agent turns during overlap.
- Impact 2: Transcripts show a new `overlapMs` value per turn (additive API field).
- Impact 3: If the translation vendor is unavailable, the call continues untranslated for that turn and a degraded event is logged.
- Audience: customer · Visibility: announce

## Scope
- Translation of agent speech that begins while the customer is still speaking (overlap ≥ 300 ms).
- Correct per-channel attribution of overlapping speech in the transcript.
- Graceful degradation when the MT vendor is unavailable.

## Out of Scope
- PT-BR routing; changes to the agent desktop UI; glossary handling (HOS-51).

## Technical Details / Requirements
- Modules: `internal/translate/handler.go` (TranslateTurn), `internal/media/textemitter.go` (segmentation), `internal/sip/media.go` (per-leg RTP → STT).
- Barge-in detection: a new turn on the agent leg while the customer leg has an open STT segment; the emitter must close the customer segment at the overlap boundary instead of waiting for silence.
- API: `POST /v1/translate` unchanged in contract; new response field `overlapMs` (additive, non-breaking). Spec: `openapi/translate.yaml`.
- Config: `TRANSLATE_OVERLAP_MIN_MS` (default 300). No schema changes.
- Vendors: Deepgram ASR, DeepL MT (route `12345-deepl`).

## Feature Flag & Rollout
- Flag name: `TRANSLATE_BARGE_IN` · Owner: voice platform team
- Default state per environment: local-compose=on · preview=on · staging=off · prod=off
- Rollout plan: LATAM retail tenant first (week 1), then 25% → 100% of ES-trunk tenants over two weeks · Kill switch: set flag off (hot-reloaded, < 1 min)
- Behavior when OFF: pre-change segmentation (customer segment closes on silence); `overlapMs` = 0
- Cleanup: HOS-60 removes the flag after 100% for 2 weeks
- ACs include AC-4 (flag off) and AC-1/AC-2 (flag on).

## Dependencies & Integrations
- SIP route `12345-deepl` on the no-DB local server (features: translation, deepl, deepgram_asr, google_tts).
- Secrets in test: `DEEPL_API_KEY`, `DEEPGRAM_API_KEY` (store refs).

## Acceptance Criteria
- [ ] AC-1: Given an EN agent and an ES customer on an active call on route 12345-deepl, when the agent begins speaking 3 s after the customer starts, then the ES translation of the agent utterance is present in TRANSCRIPT `elements[].translated` and STATS `translation_latency_ms` ≤ 1500 for that leg.
- [ ] AC-2: Given overlapping speech of ≥ 700 ms, when both parties are transcribed, then each TRANSCRIPT element is attributed to the correct `participant` and the caller's overlapped phrase appears contiguously with WER ≤ 15%.
- [ ] AC-3 (negative): Given the MT vendor returns HTTP 503 for a turn, when that turn ends, then the call continues untranslated for that turn, the next turn is translated, and a `translation.degraded` log event with the call's `req_id` is emitted within 2 s.
- [ ] AC-4 (edge, flag off): Given `TRANSLATE_BARGE_IN=off` or overlap shorter than `TRANSLATE_OVERLAP_MIN_MS` (250 ms), when the agent speaks, then no barge-in segmentation occurs and the customer segment closes on silence as before (`overlapMs` = 0 in the response).
- [ ] AC-5 (flag on): Given `TRANSLATE_BARGE_IN=on`, when a call starts, then the response of the first translated turn includes `overlapMs` and the log line `event=translate.turn flag=barge_in` is emitted.

## Non-Functional Requirements
- [ ] NFR-1: p95 translation latency < 800 ms at 50 concurrent calls for 10 min (preview environment only; staging has allowLoad: false).
- [ ] NFR-2: STT error count (`asr_errors`) = 0 across the test call.

## SLA / SLO
- Availability SLO: translation service 99.9% monthly · Error budget impact: none expected (change is in segmentation, not availability)
- Latency SLO: p99 translation delivery < 1.5 s (this ticket enforces p95 < 800 ms at 50 calls)
- Alert thresholds after release: `TranslationLatencyHigh` → p95 > 1200 ms for 5 min → Sev-3 voice on-call; `TranslationDegradedRate` → degraded turns > 2% for 10 min → Sev-2

## Logging
- Events: `event=translate.turn level=info` (per turn, fields `leg overlap_ms latency_ms vendor`), `event=translation.degraded level=warn` (fields `vendor status req_id`)
- Required fields on every line: `ts level service=translate event tenant_id req_id duration_ms`
- Never log: transcript text or audio; redaction rule RR-7
- Retention / destination: Loki 30 d (tenant label)

## Metrics & Monitoring
- `translation_turns_total{tenant,status="ok|degraded"}` counter · `translation_latency_seconds{tenant}` histogram · `translation_overlap_ms` histogram (new)
- Dashboard: Grafana "Voice / Translation" — add Overlap panel · Alerts as in SLA/SLO
- Readiness: unchanged

## Analytics / Statistics Events
- `conversation.translation_quality` · at call end · attributes `overlap_turns degraded_turns avg_latency_ms` · consumer: conversation analytics (empathy/CSAT correlation report)

## Environment
staging for API/unit; voice E2E against the local no-DB ADDI (route 12345-deepl); NFR-1 on preview.

## Test Data
Synthetic two-party scenario `translation-refund-es-en` (5 turns, ES caller / EN agent, one 700 ms overlap) synthesized from the scenario library; no production recordings.

## Risks & Rollback
Segmentation change touches the shared TextEmitter (blast radius high). Rollback = set `TRANSLATE_OVERLAP_MIN_MS=0`.

## Links
Design https://ttec.atlassian.net/wiki/x/abc · spec openapi/translate.yaml · scenario .forge/qa/voice/scenarios/translation-refund-es-en.json
```

---

## Example B · HOS-77 — Logger service: 30-day retention with per-tenant override

| Field | Value |
|---|---|
| Issue type | Story |
| Forge Mode | feature |
| Forge Repo | https://github.com/ttec/humanifyos-voice |
| Components | data-platform |
| Environment | local-compose |
| Priority | Medium |
| Labels | agent:qa |

```markdown
## Business Case
Conversation logs are retained indefinitely in the logger service, which costs ~$4,100/month in Loki storage and violates two client DPAs that require deletion after 30 days. Retail tenants with legal-hold needs must be able to override the default per tenant. Implementing configurable retention with a tenant override brings us into contract compliance and cuts storage cost by an estimated 60%.

## Release Notes
- Title: Conversation logs now expire after 30 days (configurable per tenant)
- Description: Logs are retained for 30 days by default; tenants with legal-hold needs can set 1–3650 days. A nightly job trims expired entries and records an audit event.
- Impact 1: Historic logs older than the retention window will be removed nightly once the flag is enabled for a tenant.
- Impact 2: Tenants needing longer retention must set `retention_days` before enablement.
- Impact 3: Two new metrics and an audit event are available for compliance reporting.
- Audience: both · Visibility: announce

## Scope
- Default 30-day retention for `hos.logs.raw` entries processed by `cmd/logger`.
- Per-tenant override (1–3650 days) read from the tenant config stream.
- Nightly trim job and an audit event per trim.

## Out of Scope
- Backfilling deletion of historic data (HOS-79); UI for editing retention.

## Technical Details / Requirements
- Service: `cmd/logger` consuming Redis stream `hos.logs.raw` (consumer group `logger`), writing to Loki and Prometheus remote-write.
- New config key `LOGGER_RETENTION_DAYS_DEFAULT` (30) and tenant override read from Redis hash `tenant:{id}:config` field `retention_days`.
- Trim: `XTRIM MINID` per tenant stream partition at 02:00 UTC, plus Loki retention header per tenant label.
- Data structures: `RetentionPolicy{tenantId, days, source}` in `internal/logger/retention.go`; no DB schema change.

## Feature Flag & Rollout
- Flag name: `LOGGER_RETENTION_ENABLED` · Owner: data platform
- Default state per environment: local-compose=on · preview=on · staging=on (dry-run) · prod=off
- Rollout plan: prod dry-run for one week (audit only), then enable per tenant after DPA review · Kill switch: flag off or `LOGGER_RETENTION_DRY_RUN=true`
- Behavior when OFF: no trimming; consumer unchanged
- Cleanup: HOS-95 after all tenants enabled
- ACs: AC-6 covers flag off / dry-run.

## Dependencies & Integrations
- Redis 7 (Testcontainers in test), Loki (mock or docker-compose.test.yml), Prometheus remote-write endpoint (mock).

## Acceptance Criteria
- [ ] AC-1: Given a tenant with no override and entries aged 31 and 29 days injected into `hos.logs.raw`, when the nightly trim runs, then the 31-day entry is removed from the tenant partition and the 29-day entry remains, and a `logs.retention.trimmed` audit log with `tenant_id`, `removed=1` and the run's `req_id` is emitted.
- [ ] AC-2: Given tenant `t-legal` with `retention_days=365` in `tenant:t-legal:config`, when the trim runs against entries aged 31 days, then none are removed for `t-legal` and the audit log reports `removed=0 policy_source=tenant`.
- [ ] AC-3 (negative): Given a tenant override of `retention_days=0` or `4000`, when the config is read, then the service rejects it, keeps the default 30, and emits `level=warn event=retention.invalid_override tenant_id=<id> value=<v>`.
- [ ] AC-4 (edge): Given 10,000 entries exactly at the 30-day boundary (age = 30d ± 1 s), when the trim runs, then entries older than 30d by ≥ 1 s are removed and entries younger are kept (boundary is exclusive).
- [ ] AC-5: Given the trim job runs, when it completes, then metric `logger_retention_removed_total{tenant}` increases by the number removed and `logger_retention_last_success_timestamp` is updated.
- [ ] AC-6 (flag off): Given `LOGGER_RETENTION_ENABLED=false` or `LOGGER_RETENTION_DRY_RUN=true`, when the trim schedule fires, then no entries are removed and the audit log reports `dry_run=true removed=0` with the would-be count in `candidates`.

## Non-Functional Requirements
- [ ] NFR-1: trim of 1,000,000 entries across 50 tenants completes in < 120 s on local-compose (4 vCPU).
- [ ] NFR-2: consumer lag on `hos.logs.raw` stays < 5 s during the trim.

## SLA / SLO
- Availability SLO: logger ingestion 99.95% monthly · Error budget impact: none (trim runs off the ingestion path)
- Latency SLO: consumer lag < 5 s p99 (NFR-2 enforces during trim)
- RTO / RPO: trim is irreversible — RPO for deleted entries = retention window by design; dry-run week mitigates
- Alert thresholds after release: `LoggerRetentionFailed` → no `logger_retention_last_success_timestamp` update in 26 h → Sev-3; `LoggerConsumerLagHigh` → lag > 30 s for 5 min → Sev-2

## Logging
- Events: `event=logs.retention.trimmed level=info` (fields `tenant_id removed candidates policy_source dry_run req_id duration_ms`), `event=retention.invalid_override level=warn` (fields `tenant_id value`)
- Required fields on every line: `ts level service=logger event tenant_id req_id duration_ms`
- Never log: log payload contents; only counts and ids
- Retention / destination: Loki 30 d (this service's own logs follow the same policy)

## Metrics & Monitoring
- `logger_retention_removed_total{tenant}` counter · `logger_retention_last_success_timestamp` gauge · `logger_consumer_lag_seconds{group}` gauge (existing)
- Dashboard: Grafana "Data Platform / Logger" — new Retention row · Alerts as in SLA/SLO
- Readiness: unchanged

## Analytics / Statistics Events
- `compliance.retention_run` · nightly · attributes `tenant_id removed policy_source` · consumer: compliance report (DPA evidence)

## Environment
local-compose (docker-compose.test.yml: redis, loki-mock, prom-mock). Run the service with `go run ./cmd/logger --config configs/logger.local.yaml`.

## Test Data
Synthetic dataset `logs-retention-baseline` (seeded faker entries with controllable `ts`, 3 tenants incl. `t-legal`), generated by the QA agent; no production logs.

## Risks & Rollback
Trim is destructive; run in dry-run mode first (`LOGGER_RETENTION_DRY_RUN=true`) — the audit log must show `dry_run=true`. Rollback = dry-run on.

## Links
Runbook docs/logger/retention.md · dashboard grafana/logger
```

---

### What the agent does with each (for orientation)

| | Example A (voice) | Example B (logger) |
|---|---|---|
| Applicable types | unit/integration, api, perf, **voice** | unit/integration, **observability**, perf |
| Strategies selected | gotest-unit, python-api-pytest / playwright-api, k6-perf, twoway-voice-e2e | gotest-unit, redis-inject, observability-logs-metrics, k6-perf |
| Not used | UI e2e, a11y, visual | UI e2e, a11y, visual, voice, OpenAPI fuzz |
| Steps written to Jira | yes, rev 1 in Phase B | yes, rev 1 in Phase B |

### What Friday's changelog would print from these two tickets

**Customer-facing — announce**
- **Real-time translation now keeps up when agents talk over customers** (HOS-42 · PR #418 · QA RISK→PASS) — Agent speech that starts while the customer is still talking is now translated within 1.5 s and attributed to the right speaker. Impacts: ES-trunk customers no longer hear untranslated agent turns · transcripts include `overlapMs` · degraded-vendor turns continue untranslated and are logged. Flag `TRANSLATE_BARGE_IN`: prod off (rollout starts week of Sep 21).
- **Conversation logs now expire after 30 days (configurable per tenant)** (HOS-77 · PR #409 · QA PASS) — … Impacts: … Flag `LOGGER_RETENTION_ENABLED`: prod off (dry-run first).
