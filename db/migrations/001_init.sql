-- FORGE-QA schema v1. Apply via scripts/install-schema.sh
CREATE TABLE qa_tenants (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE qa_projects (
  id TEXT PRIMARY KEY,
  tenant_id TEXT NOT NULL REFERENCES qa_tenants(id),
  subtenant_id TEXT,
  key TEXT NOT NULL,
  name TEXT NOT NULL,
  archived BOOLEAN NOT NULL DEFAULT false,
  quotas JSONB NOT NULL DEFAULT '{}',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, key)
);
CREATE INDEX qa_projects_tenant ON qa_projects (tenant_id);
CREATE TABLE qa_project_members (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  subject TEXT NOT NULL,
  role TEXT NOT NULL,
  UNIQUE (project_id, subject)
);
CREATE TABLE qa_connectors (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  kind TEXT NOT NULL,
  name TEXT NOT NULL,
  secret_ref TEXT NOT NULL,
  config JSONB NOT NULL DEFAULT '{}',
  last_probe_ok BOOLEAN,
  last_probe_at TIMESTAMPTZ
);
CREATE TABLE qa_skills (
  id TEXT PRIMARY KEY,
  skill_key TEXT NOT NULL UNIQUE,
  version TEXT NOT NULL,
  maturity TEXT NOT NULL,
  manifest JSONB NOT NULL
);
CREATE TABLE qa_project_skills (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  skill_key TEXT NOT NULL,
  version TEXT NOT NULL,
  enabled BOOLEAN NOT NULL,
  origin TEXT NOT NULL,
  source_digest TEXT,
  UNIQUE (project_id, skill_key)
);
CREATE TABLE qa_memory_entries (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  section TEXT NOT NULL,
  body TEXT NOT NULL,
  status TEXT NOT NULL,
  confidence REAL,
  use_count INT NOT NULL DEFAULT 0,
  source JSONB,
  version INT NOT NULL DEFAULT 1,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE qa_areas (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  slug TEXT NOT NULL,
  title TEXT NOT NULL,
  parent_slug TEXT,
  rules JSONB NOT NULL DEFAULT '[]',
  include_in_full BOOLEAN NOT NULL DEFAULT true,
  nightly BOOLEAN NOT NULL DEFAULT false,
  UNIQUE (project_id, slug)
);
CREATE TABLE qa_test_assets (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  skill_key TEXT NOT NULL,
  path TEXT NOT NULL,
  name TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  origin TEXT NOT NULL,
  reusable BOOLEAN NOT NULL DEFAULT true,
  retired BOOLEAN NOT NULL DEFAULT false,
  UNIQUE (project_id, path, name)
);
CREATE TABLE qa_test_asset_versions (
  id TEXT PRIMARY KEY,
  asset_id TEXT NOT NULL REFERENCES qa_test_assets(id),
  version INT NOT NULL,
  fingerprint TEXT NOT NULL,
  supersedes TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (asset_id, version)
);
CREATE TABLE qa_tickets_local (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  temp_or_key TEXT NOT NULL,
  payload JSONB NOT NULL
);
CREATE TABLE qa_runs (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  ticket_ref TEXT NOT NULL,
  pass INT NOT NULL,
  mode TEXT NOT NULL,
  status TEXT NOT NULL,
  trigger TEXT NOT NULL,
  from_stage TEXT,
  cost_usd_micros BIGINT NOT NULL DEFAULT 0,
  started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  ended_at TIMESTAMPTZ
);
CREATE INDEX qa_runs_ticket ON qa_runs (project_id, ticket_ref);
CREATE TABLE qa_stage_results (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL REFERENCES qa_runs(id),
  stage TEXT NOT NULL,
  status TEXT NOT NULL,
  output JSONB NOT NULL,
  cost_usd_micros BIGINT NOT NULL DEFAULT 0,
  started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  ended_at TIMESTAMPTZ
);
CREATE TABLE qa_run_cases (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL REFERENCES qa_runs(id),
  ac_id TEXT NOT NULL,
  skill_key TEXT,
  asset_id TEXT,
  decision TEXT,
  status TEXT
);
CREATE TABLE qa_verdicts (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL UNIQUE REFERENCES qa_runs(id),
  overall TEXT NOT NULL,
  payload JSONB NOT NULL
);
CREATE TABLE qa_manual_queue (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  run_id TEXT NOT NULL UNIQUE REFERENCES qa_runs(id),
  state TEXT NOT NULL,
  sla_due_at TIMESTAMPTZ,
  assignee TEXT
);
CREATE TABLE qa_regression_plans (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  name TEXT NOT NULL,
  kind TEXT NOT NULL,
  area_slugs JSONB,
  asset_pins JSONB,
  schedule TEXT,
  env_name TEXT
);
CREATE TABLE qa_regression_runs (
  id TEXT PRIMARY KEY,
  plan_id TEXT NOT NULL REFERENCES qa_regression_plans(id),
  run_id TEXT NOT NULL REFERENCES qa_runs(id)
);
CREATE TABLE qa_work_ledger (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  run_id TEXT,
  kind TEXT NOT NULL,
  tokens_in INT,
  tokens_out INT,
  cost_usd_micros BIGINT,
  wall_ms INT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE qa_audit (
  id TEXT PRIMARY KEY,
  tenant_id TEXT NOT NULL,
  project_id TEXT,
  actor TEXT NOT NULL,
  action TEXT NOT NULL,
  payload JSONB,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE qa_locks (
  project_id TEXT NOT NULL,
  ticket_ref TEXT NOT NULL,
  holder TEXT NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (project_id, ticket_ref)
);
CREATE TABLE qa_artifacts (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL REFERENCES qa_runs(id),
  kind TEXT NOT NULL,
  object_key TEXT NOT NULL,
  sha256 TEXT,
  bytes BIGINT
);
CREATE OR REPLACE FUNCTION qa_set_tenant(tid TEXT, sid TEXT) RETURNS void AS $$
BEGIN
  PERFORM set_config('app.tenant_id', tid, true);
  PERFORM set_config('app.subtenant_id', COALESCE(sid, ''), true);
END;
$$ LANGUAGE plpgsql;
