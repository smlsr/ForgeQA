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

## JSON Schemas (`schemas/`)
ticket.json · project-config.json · skill.json · strategy.json · test-step-set.json · code-brief.json ·
scout-report.json · voice-scenario.json · twoway-template.json · verifier-manifest.json ·
stage-S00.json … stage-S11.json · verdict.json · bundle.json · ledger.json · applicability.json ·
strategy-selection.json · clarification.json · dataset.json · run-request.json.
Every JSONB column names its schema in this file or SCHEMA-ADDENDUM.md; `pkg/util/jsonschema`
validates on write. Ticket Q-P-003 ships the schemas.
