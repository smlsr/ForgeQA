-- FORGE-QA schema 004: full pipeline, steps, memory, strategies, voice, ledger, config, tenancy extras.
-- Apply after 003_manual_qa.sql via scripts/install-schema.sh. Idempotent (IF NOT EXISTS).
-- Child tables carry project_id or a parent FK only. Never tenant_id.

-- runs: link passes, budget, ref
ALTER TABLE qa_runs ADD COLUMN IF NOT EXISTS previous_run_id TEXT REFERENCES qa_runs(id);
ALTER TABLE qa_runs ADD COLUMN IF NOT EXISTS ref JSONB NOT NULL DEFAULT '{}';            -- {branch, commit, prUrl, prId}
ALTER TABLE qa_runs ADD COLUMN IF NOT EXISTS phase TEXT;                                  -- A | B | C
ALTER TABLE qa_runs ADD COLUMN IF NOT EXISTS budget_usd_micros BIGINT;
ALTER TABLE qa_runs ADD COLUMN IF NOT EXISTS caller TEXT NOT NULL DEFAULT 'server';       -- forge | cli | server | ci
ALTER TABLE qa_runs ADD COLUMN IF NOT EXISTS idempotency_key TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS qa_runs_idem ON qa_runs (project_id, idempotency_key) WHERE idempotency_key IS NOT NULL;

-- normalized tickets (local + jira-linked) : one parser output per source
ALTER TABLE qa_tickets_local ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'pasted';   -- jira | pasted | api | file | pr
ALTER TABLE qa_tickets_local ADD COLUMN IF NOT EXISTS jira_key TEXT;
ALTER TABLE qa_tickets_local ADD COLUMN IF NOT EXISTS raw_text TEXT;
ALTER TABLE qa_tickets_local ADD COLUMN IF NOT EXISTS gate_status TEXT;                        -- pass | fail | unknown
ALTER TABLE qa_tickets_local ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();
CREATE UNIQUE INDEX IF NOT EXISTS qa_tickets_local_ref ON qa_tickets_local (project_id, temp_or_key);

-- reviewable English test steps, revisioned
CREATE TABLE IF NOT EXISTS qa_test_step_sets (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  run_id TEXT NOT NULL REFERENCES qa_runs(id),
  ticket_ref TEXT NOT NULL,
  revision INT NOT NULL,
  status TEXT NOT NULL,                     -- in_review | accepted | superseded | rejected
  source TEXT NOT NULL,                     -- ai | ai_rework | human
  body JSONB NOT NULL,                      -- spec/schemas/test-step-set.json
  diff JSONB,                               -- vs previous revision
  instruction TEXT,                         -- rework instruction that produced it
  accepted_by TEXT,
  accepted_at TIMESTAMPTZ,
  jira_written_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (ticket_ref, project_id, revision)
);
CREATE TABLE IF NOT EXISTS qa_step_comments (
  id TEXT PRIMARY KEY,
  step_set_id TEXT NOT NULL REFERENCES qa_test_step_sets(id),
  step_id TEXT,                             -- null = whole set
  author TEXT NOT NULL,
  body TEXT NOT NULL,
  resolved_by_revision INT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- code brief, clarifications, approvals (generic)
CREATE TABLE IF NOT EXISTS qa_code_briefs (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL REFERENCES qa_runs(id),
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  body JSONB NOT NULL,                      -- spec/schemas/code-brief.json
  tokens_in INT, tokens_out INT, wall_ms INT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS qa_clarifications (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  run_id TEXT NOT NULL REFERENCES qa_runs(id),
  stage TEXT NOT NULL,
  questions JSONB NOT NULL,                 -- [{n,text,why,blocks[]}]
  answers JSONB NOT NULL DEFAULT '[]',      -- [{n,text,actor,at}]
  status TEXT NOT NULL,                     -- open | answered | assumed | expired
  channel JSONB NOT NULL DEFAULT '[]',
  expires_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS qa_approvals (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  run_id TEXT REFERENCES qa_runs(id),
  kind TEXT NOT NULL,                       -- plan | steps | risk | costly_skill | strategy_proposal | memory | route_request
  subject TEXT,                             -- e.g. AC-2, skill key, proposal id
  state TEXT NOT NULL,                      -- pending | approved | rejected | expired
  requested_by TEXT NOT NULL,
  decided_by TEXT,
  reason TEXT,
  decided_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- applicability + strategy selection + proposals
CREATE TABLE IF NOT EXISTS qa_applicability (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL REFERENCES qa_runs(id),
  kind TEXT NOT NULL,                       -- unit|integration|api|contract|ui|visual|a11y|perf|security|ai|observability|voice|data|cli|custom
  applicable BOOLEAN NOT NULL,
  reason TEXT NOT NULL,
  source TEXT NOT NULL,                     -- rule | model | human
  actor TEXT,
  UNIQUE (run_id, kind)
);
CREATE TABLE IF NOT EXISTS qa_strategy_selections (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL REFERENCES qa_runs(id),
  case_id TEXT NOT NULL,
  skill_key TEXT,
  strategy_key TEXT,
  score REAL,
  reasons JSONB NOT NULL DEFAULT '[]',
  alternatives JSONB NOT NULL DEFAULT '[]',
  gap BOOLEAN NOT NULL DEFAULT false
);
CREATE TABLE IF NOT EXISTS qa_strategy_proposals (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  kind TEXT NOT NULL,                       -- gap | repeated_verifier | pattern | failure_pattern | human
  evidence JSONB NOT NULL DEFAULT '[]',
  draft JSONB NOT NULL,                     -- {skillZipKey | strategyBody | templatePatch}
  status TEXT NOT NULL,                     -- proposed | in_review | approved | rejected | changes_requested
  reviewer TEXT,
  review_comment TEXT,
  decided_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE qa_test_assets ADD COLUMN IF NOT EXISTS approval TEXT NOT NULL DEFAULT 'candidate';  -- candidate | approved | retired
ALTER TABLE qa_test_assets ADD COLUMN IF NOT EXISTS provenance JSONB NOT NULL DEFAULT '{}';       -- {runId, ticketRef, stepsRev, acIds[]}
ALTER TABLE qa_test_assets ADD COLUMN IF NOT EXISTS stats JSONB NOT NULL DEFAULT '{}';            -- {uses, passes, fails, flakes, lastUsedAt}
ALTER TABLE qa_test_assets ADD COLUMN IF NOT EXISTS kind TEXT;                                    -- test | template | wav | k6 | dataset | verifier | scenario
ALTER TABLE qa_test_assets ADD COLUMN IF NOT EXISTS object_key TEXT;                              -- for binary assets
ALTER TABLE qa_skills ADD COLUMN IF NOT EXISTS source_digest TEXT;
ALTER TABLE qa_skills ADD COLUMN IF NOT EXISTS origin TEXT NOT NULL DEFAULT 'bundled';            -- bundled | imported | learned
ALTER TABLE qa_skills ADD COLUMN IF NOT EXISTS project_id TEXT REFERENCES qa_projects(id);        -- null = platform catalog

-- datasets, recordings, observations, custom verifiers
CREATE TABLE IF NOT EXISTS qa_datasets (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  name TEXT NOT NULL,
  version INT NOT NULL DEFAULT 1,
  schema JSONB NOT NULL,
  seed BIGINT NOT NULL,
  row_counts JSONB NOT NULL DEFAULT '{}',
  object_key TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (project_id, name, version)
);
CREATE TABLE IF NOT EXISTS qa_recordings (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL REFERENCES qa_runs(id),
  kind TEXT NOT NULL,                       -- browser | desktop | voice
  object_key TEXT NOT NULL,
  chapters_key TEXT,                        -- WebVTT
  duration_ms INT,
  bytes BIGINT
);
CREATE TABLE IF NOT EXISTS qa_observations (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL REFERENCES qa_runs(id),
  case_id TEXT,
  kind TEXT NOT NULL,                       -- log | metric | stat | trace
  source TEXT NOT NULL,                     -- loki | datadog | prometheus | stdout | file | twoway
  query TEXT,
  matched BOOLEAN NOT NULL,
  excerpt_key TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS qa_custom_verifiers (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  name TEXT NOT NULL,
  path TEXT NOT NULL,                       -- tests/tools/<name>/verifier.json
  manifest JSONB NOT NULL,
  fingerprint TEXT NOT NULL,
  approved BOOLEAN NOT NULL DEFAULT false,
  UNIQUE (project_id, name)
);

-- ledger detail
ALTER TABLE qa_work_ledger ADD COLUMN IF NOT EXISTS stage TEXT;
ALTER TABLE qa_work_ledger ADD COLUMN IF NOT EXISTS model TEXT;                                   -- logical model name
ALTER TABLE qa_work_ledger ADD COLUMN IF NOT EXISTS skill_key TEXT;
ALTER TABLE qa_work_ledger ADD COLUMN IF NOT EXISTS ticket_ref TEXT;
ALTER TABLE qa_work_ledger ADD COLUMN IF NOT EXISTS pr_ref TEXT;
CREATE INDEX IF NOT EXISTS qa_work_ledger_pr ON qa_work_ledger (project_id, pr_ref);
CREATE INDEX IF NOT EXISTS qa_work_ledger_ticket ON qa_work_ledger (project_id, ticket_ref);

-- environments, model routes, budgets, schedules, webhooks
CREATE TABLE IF NOT EXISTS qa_environments (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  name TEXT NOT NULL,                       -- local-compose | preview | staging | <named>
  base_url TEXT,
  capabilities JSONB NOT NULL DEFAULT '[]', -- docker redis kafka sip browser db …
  healthcheck TEXT,
  seed_command TEXT,
  secret_refs JSONB NOT NULL DEFAULT '[]',
  allow_load BOOLEAN NOT NULL DEFAULT false,
  UNIQUE (project_id, name)
);
CREATE TABLE IF NOT EXISTS qa_model_routes (
  id TEXT PRIMARY KEY,
  project_id TEXT REFERENCES qa_projects(id),   -- null = platform default
  logical TEXT NOT NULL,                        -- qa-planner | qa-judge | qa-author | qa-analyst | qa-voice-writer | qa-researcher | qa-explorer | qa-embed
  provider TEXT NOT NULL,                       -- bifrost | openai | anthropic | vertex | azure | ollama | mock
  model TEXT NOT NULL,
  max_tokens INT,
  temperature REAL,
  price_in_micros_per_1k BIGINT,
  price_out_micros_per_1k BIGINT,
  UNIQUE (project_id, logical)
);
CREATE TABLE IF NOT EXISTS qa_schedules (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  kind TEXT NOT NULL,                       -- regression | scout | inventory | changelog | sla_sweep
  cron TEXT NOT NULL,
  target_id TEXT,                           -- regression plan id etc.
  enabled BOOLEAN NOT NULL DEFAULT true,
  last_run_at TIMESTAMPTZ,
  next_run_at TIMESTAMPTZ
);
CREATE TABLE IF NOT EXISTS qa_webhook_deliveries (
  id TEXT PRIMARY KEY,
  project_id TEXT REFERENCES qa_projects(id),
  source TEXT NOT NULL,                     -- jira | bitbucket | github | gitlab
  event TEXT NOT NULL,
  delivery_id TEXT,
  signature_ok BOOLEAN NOT NULL,
  status TEXT NOT NULL,                     -- accepted | ignored | rejected | processed | failed
  payload_key TEXT,                         -- object key (never body in DB)
  received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (source, delivery_id)
);
CREATE TABLE IF NOT EXISTS qa_bus_dedupe (
  event_id TEXT PRIMARY KEY,
  consumer TEXT NOT NULL,
  seen_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS qa_notifications (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  channel TEXT NOT NULL,                    -- slack | teams | email | webhook
  event TEXT NOT NULL,
  target_ref TEXT NOT NULL,                 -- secret_ref name of the webhook url
  enabled BOOLEAN NOT NULL DEFAULT true
);
CREATE TABLE IF NOT EXISTS qa_changelog_entries (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  ticket_ref TEXT NOT NULL,
  week TEXT NOT NULL,                       -- YYYY-Www
  title TEXT NOT NULL,
  description TEXT NOT NULL,
  impacts JSONB NOT NULL DEFAULT '[]',
  audience TEXT NOT NULL,
  visibility TEXT NOT NULL,
  merged_at TIMESTAMPTZ,
  UNIQUE (project_id, ticket_ref, week)
);
ALTER TABLE qa_manual_queue ADD COLUMN IF NOT EXISTS overall TEXT;                                -- pass | risk (agent verdict at enqueue)
ALTER TABLE qa_manual_queue ADD COLUMN IF NOT EXISTS ticket_ref TEXT;
ALTER TABLE qa_manual_queue ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE qa_work_queue ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now();
ALTER TABLE qa_work_queue ADD COLUMN IF NOT EXISTS phase TEXT;
ALTER TABLE qa_work_queue ADD COLUMN IF NOT EXISTS stage TEXT;
CREATE INDEX IF NOT EXISTS qa_work_queue_state ON qa_work_queue (project_id, state);
ALTER TABLE qa_connectors ADD COLUMN IF NOT EXISTS enabled BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE qa_connectors ADD COLUMN IF NOT EXISTS mode TEXT NOT NULL DEFAULT 'webhook';         -- webhook | poll | both
ALTER TABLE qa_areas ADD COLUMN IF NOT EXISTS voice BOOLEAN NOT NULL DEFAULT false;              -- voice-flagged area
ALTER TABLE qa_regression_plans ADD COLUMN IF NOT EXISTS enabled BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE qa_regression_plans ADD COLUMN IF NOT EXISTS last_run_id TEXT;
ALTER TABLE qa_voice_scenarios ADD COLUMN IF NOT EXISTS route TEXT;
ALTER TABLE qa_voice_scenarios ADD COLUMN IF NOT EXISTS wav_key TEXT;
ALTER TABLE qa_voice_scenarios ADD COLUMN IF NOT EXISTS template_key TEXT;
ALTER TABLE qa_voice_scenarios ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'draft';    -- draft | compiled | run | promoted
CREATE TABLE IF NOT EXISTS qa_voice_routes (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  dest TEXT NOT NULL,
  features JSONB NOT NULL DEFAULT '[]',
  languages JSONB NOT NULL DEFAULT '[]',
  vendors JSONB NOT NULL DEFAULT '[]',
  required_secrets JSONB NOT NULL DEFAULT '[]',
  enabled_in JSONB NOT NULL DEFAULT '[]',
  cost_class TEXT NOT NULL DEFAULT 'medium',
  greeting_lead_in_ms INT,
  notes TEXT,
  UNIQUE (project_id, dest)
);
CREATE TABLE IF NOT EXISTS qa_voice_artifact_sources (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  source TEXT NOT NULL,                     -- TRANSCRIPT | STATS | QA | SCORE | <new>
  object_suffix TEXT NOT NULL,
  required BOOLEAN NOT NULL DEFAULT true,
  field_map JSONB NOT NULL DEFAULT '{}',
  well_known_paths JSONB NOT NULL DEFAULT '[]',
  sample_key TEXT,
  UNIQUE (project_id, source)
);
-- tenancy extras
ALTER TABLE qa_tenants ADD COLUMN IF NOT EXISTS settings JSONB NOT NULL DEFAULT '{}';
ALTER TABLE qa_projects ADD COLUMN IF NOT EXISTS settings JSONB NOT NULL DEFAULT '{}';           -- merged qa.yaml (spec/schemas/project-config.json)
ALTER TABLE qa_projects ADD COLUMN IF NOT EXISTS scm_kind TEXT;                                  -- bitbucket | bitbucket_dc | github | gitlab | local_fs
ALTER TABLE qa_projects ADD COLUMN IF NOT EXISTS tracker_kind TEXT;                              -- jira_cloud | jira_dc | none
CREATE TABLE IF NOT EXISTS qa_api_keys (
  id TEXT PRIMARY KEY,
  tenant_id TEXT NOT NULL REFERENCES qa_tenants(id),
  project_id TEXT REFERENCES qa_projects(id),
  name TEXT NOT NULL,
  hash TEXT NOT NULL,                       -- sha256 of the key; key shown once
  roles JSONB NOT NULL DEFAULT '["qa"]',
  expires_at TIMESTAMPTZ,
  last_used_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
