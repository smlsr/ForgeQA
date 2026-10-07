# Schema addendum 2 (vFINAL-3) — `db/migrations/004_full_pipeline.sql`

Applied after 003 by `scripts/install-schema.sh`. All statements idempotent. Rules from SCHEMA.md
hold: masters carry `tenant_id`; child tables carry `project_id` / parent FK only; money in
`cost_usd_micros`; no AutoMigrate; only function `qa_set_tenant`.

## Altered
| table | added |
|---|---|
| qa_runs | previous_run_id, ref JSONB {branch,commit,prUrl,prId}, phase A/B/C, budget_usd_micros, caller forge/cli/server/ci, idempotency_key (unique per project) |
| qa_tickets_local | source FORGEQA/jira/pasted/api/file/pr, jira_key, raw_text, gate_status, updated_at; UNIQUE(project_id,temp_or_key) |
| qa_test_assets | approval candidate/approved/retired, provenance JSONB, stats JSONB, kind, object_key |
| qa_skills | source_digest, origin bundled/imported/learned, project_id (null = platform) |
| qa_work_ledger | stage, model, skill_key, ticket_ref, pr_ref (+ indexes) |
| qa_manual_queue | overall, ticket_ref, created_at |
| qa_work_queue | updated_at, phase, stage (+ state index) |
| qa_connectors | enabled, mode webhook/poll/both |
| qa_areas | voice BOOLEAN (voice-flagged area) |
| qa_regression_plans | enabled, last_run_id |
| qa_voice_scenarios | route, wav_key, template_key, status |
| qa_tenants / qa_projects | settings JSONB; projects: scm_kind, tracker_kind |

## New tables
| table | purpose | key columns |
|---|---|---|
| qa_test_step_sets | English test steps, revisioned | run_id, ticket_ref, revision, status in_review/accepted/superseded/rejected, source ai/ai_rework/human, body JSONB, diff, instruction, accepted_by/at, jira_written_at |
| qa_step_comments | per-step / whole-set review comments | step_set_id, step_id, author, body, resolved_by_revision |
| qa_code_briefs | S03b output | run_id, body JSONB, tokens, wall_ms |
| qa_clarifications | agent questions + answers | run_id, stage, questions[], answers[], status open/answered/assumed/expired, channel[], expires_at |
| qa_approvals | generic approvals inbox | kind FORGEQA/plan/steps/risk/costly_skill/strategy_proposal/memory/route_request, subject, state, requested_by, decided_by, reason |
| qa_applicability | per-run test-kind decisions | run_id, kind, applicable, reason, source rule/model/human, actor |
| qa_strategy_selections | per-case selection record | run_id, case_id, skill_key, strategy_key, score, reasons[], alternatives[], gap |
| qa_strategy_proposals | learning proposals | kind gap/repeated_verifier/pattern/failure_pattern/human, evidence[], draft, status, reviewer |
| qa_datasets | synthetic datasets, versioned | name, version, schema, seed, row_counts, object_key, fingerprint |
| qa_recordings | screen/voice recordings + WebVTT chapters | run_id, kind, object_key, chapters_key, duration_ms |
| qa_observations | log/metric/stat/trace assertions | run_id, case_id, kind, source, query, matched, excerpt_key |
| qa_custom_verifiers | project verifier tools | name, path, manifest, fingerprint, approved |
| qa_environments | named environments with capabilities | name, base_url, capabilities[], healthcheck, seed_command, secret_refs[], allow_load |
| qa_model_routes | logical → provider/model + prices | project_id (null=platform), logical, provider, model, prices in micros/1k |
| qa_schedules | cron jobs | kind regression/scout/inventory/changelog/sla_sweep, cron, target_id, enabled, last/next_run_at |
| qa_webhook_deliveries | inbound webhook audit | source, event, delivery_id (unique per source), signature_ok, status, payload_key |
| qa_bus_dedupe | consumer idempotency | event_id, consumer, seen_at (TTL sweep 7 d) |
| qa_notifications | outbound channels | channel slack/teams/email/webhook, event, target_ref (secret_ref), enabled |
| qa_changelog_entries | weekly changelog from releaseNotes | ticket_ref, week, title, description, impacts[], audience, visibility, merged_at |
| qa_voice_routes | twoway route catalog | dest, features[], languages[], vendors[], required_secrets[], enabled_in[], cost_class, greeting_lead_in_ms |
| qa_voice_artifact_sources | extensible twoway artifact registry | source, object_suffix, required, field_map, well_known_paths[], sample_key |
| qa_api_keys | machine keys for CLI/CI | tenant_id, project_id, name, hash, roles[], expires_at |
| qa_idempotency_keys | replayable first responses of creating POSTs (006, TTL 24 h) | project_id, key, body_sha, status, response, created_at |
| qa_skill_selftests | skill self-test runs started by POST /v1/skills/{skillKey}/selftest (009) | id, project_id, skill_key, version, status running/ok/failed/error, output, created_at |

## JSON Schemas (`schemas/`)
ticket.json · project-config.json · skill.json · strategy.json · test-step-set.json · code-brief.json ·
scout-report.json · voice-scenario.json · twoway-template.json · verifier-manifest.json ·
stage-S00.json … stage-S11.json · verdict.json · bundle.json · ledger.json · applicability.json ·
strategy-selection.json · clarification.json · dataset.json · run-request.json.
Every JSONB column names its schema in this file or SCHEMA-ADDENDUM.md; `pkg/util/jsonschema`
validates on write. Ticket Q-P-003 ships the schemas.

## Row level security (005)

`db/migrations/005_rls.sql` enables and forces row level security on every table except `qa_bus_dedupe` and `qa_schema_migrations`. A session sees a row only when `qa_set_tenant(tid, sid)` named its tenant, using `NULLIF(current_setting('app.tenant_id', true), '')` so an unset setting matches nothing and never raises.

- Tables with `project_id`: the project exists, `p.tenant_id` equals `app.tenant_id`, and when `app.subtenant_id` is non-empty `p.subtenant_id` is NULL or equal to it.
- Child tables without `project_id` (`qa_test_asset_versions`, `qa_regression_runs`, `qa_stage_results`, `qa_run_cases`, `qa_verdicts`, `qa_artifacts`, `qa_output_renders`, `qa_plan_approvals`, `qa_applicability`, `qa_strategy_selections`, `qa_recordings`, `qa_observations`, `qa_inventory_ac_map`, `qa_manual_ac_results`, `qa_manual_evidence`, `qa_step_comments`): the same test through the parent row (`asset_id`, `plan_id`, `run_id`, `file_id`, `review_id`, `step_set_id`).
- Masters: `qa_tenants` on `id`; `qa_projects`, `qa_audit`, `qa_api_keys` on `tenant_id` (`qa_projects` and `qa_audit` also apply the sub-tenant rule).
- Catalog: `qa_skills` and `qa_model_routes` rows with `project_id` NULL are readable by every tenant and writable by the table owner only. `qa_webhook_deliveries` rows with `project_id` NULL are visible to the owner only.
- `qa_projects` has one extra read policy, `qa_system_lookup` (`id = app.project_id`), used by `db.WithSystem` to find the project it acts for. The setting is cleared before the caller's function runs.
- The migration creates `forgeqa_app` (`NOLOGIN`, no superuser, no `BYPASSRLS`) when it is missing and grants it the table privileges. Services connect as that role; superusers and `BYPASSRLS` roles are not filtered.
- New project-scoped tables need their own policy in the migration that creates them; `TestRLS_AC5_EveryTenantTableHasAForcedPolicy` in `pkg/lib/db` fails otherwise.

Go side: `pkg/lib/db` (`WithTenant`, `WithSystem`), `pkg/lib/db/models` (one model per table, `tenant_id` only on the masters). How it works: `docs/technical/platform/gorm-models-all-qa-tables.md`.

## Idempotency keys (006)

`db/migrations/006_idempotency.sql` adds `qa_idempotency_keys (project_id, key, body_sha, status, response JSONB, created_at)` with primary key `(project_id, key)` and an index on `created_at` for the sweep `DELETE FROM qa_idempotency_keys WHERE created_at < now() - interval '24 hours'`. `pkg/lib/auth.Idempotency` stores the first 2xx response of a POST that carried an `Idempotency-Key`; `body_sha` is the SHA-256 of method, path and body. `response` is `{"headers":{"Content-Type":..,"Location":..},"body":"<base64>"}`. The table carries no `tenant_id`; the 005 pattern (the project belongs to the session tenant) is applied to it in the same migration, and `forgeqa_app` is granted the table.

## Work queue and dashboard rollups (008)

`db/migrations/008_rollups.sql` serves `GET /v1/queue/work` and `GET /v1/dashboard` (ticket A-003). It adds no table, so no model and no policy are needed; every read goes through the existing row level security.

- `qa_work_ledger_project_day (project_id, created_at)`: today's and the month's cost are one range scan of the current UTC month.
- View `qa_ledger_daily (project_id, day, cost_usd_micros, tokens_in, tokens_out)`: the ledger grouped by UTC day, created `WITH (security_invoker = true)` so the caller's row level security applies; `forgeqa_app` is granted `SELECT`. It is the per-day rollup that reports read; the dashboard itself sums the range directly. Query it with a `project_id` and a `day` range.
- `qa_work_queue_updated (project_id, updated_at DESC, id DESC)` and `qa_work_queue_state_updated (project_id, state, updated_at DESC)`: the keyset order of the work queue list with and without a `state` filter, and the 7 day kicked-back count. `qa_work_queue_run (run_id)` joins an item to its run.
- `qa_runs_project_started (project_id, started_at DESC)`: last verdicts, 7 day integrity failures and the 30 day pass rate.
- `qa_clarifications_run (run_id, status)`, `qa_clarifications_project_status (project_id, status)`, `qa_approvals_run (run_id, state)`, `qa_approvals_project_state (project_id, state)`, `qa_manual_queue_project_state (project_id, state)`: the awaited clarification or approval of a parked run and the open counters.

## Skill self-tests (009)

`db/migrations/009_skills.sql` adds `qa_skill_selftests (id, project_id, skill_key, version, status, output JSONB, created_at)` with an index on `(project_id, skill_key, created_at DESC)` for the newest-run lookup. `status` is `running` until the runtime answers, then `ok`, `failed` or `error`. `output` is the `SuiteResult` JSON, or `{"error": "<reason>"}` when the run could not complete. The table carries no `tenant_id`; the 005 pattern (the project belongs to the session tenant) is applied in the same migration, and `forgeqa_app` is granted the table.
