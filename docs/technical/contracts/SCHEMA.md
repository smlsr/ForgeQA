# SCHEMA.md — FORGE-QA SoR

Postgres 16. GORM models match these names. Apply with `scripts/install-schema.sh`. **No AutoMigrate in prod.**

Tenancy: master tables hold `tenant_id`. Child tables hold `*_id` FK only. RLS: `EXISTS (SELECT 1 FROM qa_projects p WHERE p.id = child.project_id AND p.tenant_id = current_setting('app.tenant_id'))`. Optional subtenant: if `app.subtenant_id` is set, also `p.subtenant_id IS NULL OR p.subtenant_id = current_setting('app.subtenant_id')`.

GORM session hook sets `app.tenant_id` / `app.subtenant_id` from Claims.

Money: `cost_usd_micros BIGINT` (integer micros). Never float.

## Masters

### qa_tenants
id TEXT PK, name TEXT NOT NULL, created_at TIMESTAMPTZ

### qa_projects
id TEXT PK, tenant_id TEXT NOT NULL REFERENCES qa_tenants(id), subtenant_id TEXT NULL, key TEXT NOT NULL, name TEXT NOT NULL, archived BOOLEAN NOT NULL DEFAULT false, quotas JSONB NOT NULL DEFAULT '{}', created_at TIMESTAMPTZ  
UNIQUE (tenant_id, key)

### qa_project_members
id TEXT PK, project_id TEXT NOT NULL REFERENCES qa_projects(id), subject TEXT NOT NULL, role TEXT NOT NULL  
UNIQUE (project_id, subject)

### qa_connectors
id TEXT PK, project_id TEXT NOT NULL, kind TEXT NOT NULL, name TEXT NOT NULL, secret_ref TEXT NOT NULL, config JSONB NOT NULL DEFAULT '{}', last_probe_ok BOOLEAN, last_probe_at TIMESTAMPTZ

### qa_skills
id TEXT PK — platform catalog (bundled). skill_key TEXT UNIQUE, version TEXT, maturity TEXT, manifest JSONB NOT NULL

### qa_project_skills
id TEXT PK, project_id TEXT NOT NULL, skill_key TEXT NOT NULL, version TEXT NOT NULL, enabled BOOLEAN NOT NULL, origin TEXT NOT NULL, source_digest TEXT  
UNIQUE (project_id, skill_key)

### qa_memory_entries
id TEXT PK, project_id TEXT NOT NULL, section TEXT NOT NULL, body TEXT NOT NULL, status TEXT NOT NULL, confidence REAL, use_count INT NOT NULL DEFAULT 0, source JSONB, version INT NOT NULL DEFAULT 1, updated_at TIMESTAMPTZ

### qa_areas
id TEXT PK, project_id TEXT NOT NULL, slug TEXT NOT NULL, title TEXT NOT NULL, parent_slug TEXT, rules JSONB NOT NULL, include_in_full BOOLEAN NOT NULL DEFAULT true, nightly BOOLEAN NOT NULL DEFAULT false  
UNIQUE (project_id, slug)

### qa_test_assets
id TEXT PK, project_id TEXT NOT NULL, skill_key TEXT NOT NULL, path TEXT NOT NULL, name TEXT NOT NULL, fingerprint TEXT NOT NULL, origin TEXT NOT NULL, reusable BOOLEAN NOT NULL DEFAULT true, retired BOOLEAN NOT NULL DEFAULT false  
UNIQUE (project_id, path, name)

### qa_test_asset_versions
id TEXT PK, asset_id TEXT NOT NULL REFERENCES qa_test_assets(id), version INT NOT NULL, fingerprint TEXT NOT NULL, supersedes TEXT, created_at TIMESTAMPTZ  
UNIQUE (asset_id, version)

### qa_tickets_local
id TEXT PK, project_id TEXT NOT NULL, temp_or_key TEXT NOT NULL, payload JSONB NOT NULL

## Runs

### qa_runs
id TEXT PK, project_id TEXT NOT NULL, ticket_ref TEXT NOT NULL, pass INT NOT NULL, mode TEXT NOT NULL, status TEXT NOT NULL, trigger TEXT NOT NULL, from_stage TEXT, cost_usd_micros BIGINT NOT NULL DEFAULT 0, started_at TIMESTAMPTZ, ended_at TIMESTAMPTZ  
INDEX (project_id, ticket_ref)

### qa_stage_results
id TEXT PK, run_id TEXT NOT NULL REFERENCES qa_runs(id), stage TEXT NOT NULL, status TEXT NOT NULL, output JSONB NOT NULL, cost_usd_micros BIGINT NOT NULL DEFAULT 0, started_at TIMESTAMPTZ, ended_at TIMESTAMPTZ

### qa_run_cases
id TEXT PK, run_id TEXT NOT NULL, ac_id TEXT NOT NULL, skill_key TEXT, asset_id TEXT, decision TEXT, status TEXT

### qa_verdicts
id TEXT PK, run_id TEXT NOT NULL UNIQUE, overall TEXT NOT NULL, payload JSONB NOT NULL

### qa_manual_queue
id TEXT PK, project_id TEXT NOT NULL, run_id TEXT NOT NULL UNIQUE, state TEXT NOT NULL, sla_due_at TIMESTAMPTZ, assignee TEXT

### qa_regression_plans
id TEXT PK, project_id TEXT NOT NULL, name TEXT NOT NULL, kind TEXT NOT NULL, area_slugs JSONB, asset_pins JSONB, schedule TEXT, env_name TEXT

### qa_regression_runs
id TEXT PK, plan_id TEXT NOT NULL, run_id TEXT NOT NULL

### qa_work_ledger
id TEXT PK, project_id TEXT NOT NULL, run_id TEXT, kind TEXT NOT NULL, tokens_in INT, tokens_out INT, cost_usd_micros BIGINT, wall_ms INT, created_at TIMESTAMPTZ

### qa_audit
id TEXT PK, tenant_id TEXT NOT NULL, project_id TEXT, actor TEXT NOT NULL, action TEXT NOT NULL, payload JSONB, created_at TIMESTAMPTZ

### qa_locks
project_id TEXT, ticket_ref TEXT, holder TEXT NOT NULL, expires_at TIMESTAMPTZ, PRIMARY KEY (project_id, ticket_ref)

## Allowed functions (SQL)

- `qa_set_tenant(tid TEXT, sid TEXT)` — SET LOCAL app.tenant_id / app.subtenant_id
- `qa_ledger_daily_add()` — trigger function of `qa_work_ledger_daily` (008): adds each ledger row to `qa_ledger_daily`
- No other stored procedures in v1.

## Evidence

Not in Postgres. Object key: `qa/{tenant_id}/{project_id}/{ticket_ref}/pass{N}/{name}`. Table `qa_artifacts` optional index: id, run_id, kind, object_key, sha256, bytes.

## Manual QA (003)
See db/migrations/003_manual_qa.sql and FORGEQA/spec/MANUAL-QA.md: qa_manual_reviews, qa_manual_ac_results, qa_manual_evidence, qa_manual_queue.origin.
