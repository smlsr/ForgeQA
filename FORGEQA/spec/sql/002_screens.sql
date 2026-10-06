CREATE TABLE qa_strategies (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  key TEXT NOT NULL,
  body JSONB NOT NULL,
  status TEXT NOT NULL,
  UNIQUE (project_id, key)
);
CREATE TABLE qa_inventory_files (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  path TEXT NOT NULL,
  kind TEXT,
  flake_score REAL,
  last_seen_at TIMESTAMPTZ,
  UNIQUE (project_id, path)
);
CREATE TABLE qa_inventory_ac_map (
  file_id TEXT NOT NULL REFERENCES qa_inventory_files(id),
  ac_id TEXT NOT NULL,
  ticket_ref TEXT NOT NULL,
  PRIMARY KEY (file_id, ac_id, ticket_ref)
);
CREATE TABLE qa_voice_scenarios (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  name TEXT NOT NULL,
  timeline JSONB NOT NULL,
  compiled_ref TEXT,
  last_run_id TEXT
);
CREATE TABLE qa_config_revisions (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  kind TEXT NOT NULL,
  body JSONB NOT NULL,
  actor TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE qa_secret_refs (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  name TEXT NOT NULL,
  vault_key TEXT NOT NULL,
  UNIQUE (project_id, name)
);
CREATE TABLE qa_scout_runs (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  scm TEXT NOT NULL,
  report JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE qa_work_queue (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  run_id TEXT,
  ticket_ref TEXT NOT NULL,
  state TEXT NOT NULL,
  reason TEXT
);
CREATE TABLE qa_output_renders (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL REFERENCES qa_runs(id),
  kind TEXT NOT NULL,
  body TEXT NOT NULL
);
CREATE TABLE qa_plan_approvals (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL UNIQUE REFERENCES qa_runs(id),
  state TEXT NOT NULL,
  actor TEXT,
  decided_at TIMESTAMPTZ
);
