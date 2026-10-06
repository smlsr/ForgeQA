# Schema addendum (vFINAL screens)

Apply after 001_init.sql as `002_screens.sql`.

### qa_strategies
id TEXT PK, project_id TEXT NOT NULL, key TEXT NOT NULL, body JSONB NOT NULL, status TEXT NOT NULL, UNIQUE(project_id,key)

### qa_inventory_files
id TEXT PK, project_id TEXT NOT NULL, path TEXT NOT NULL, kind TEXT, flake_score REAL, last_seen_at TIMESTAMPTZ, UNIQUE(project_id,path)

### qa_inventory_ac_map
file_id TEXT NOT NULL, ac_id TEXT NOT NULL, ticket_ref TEXT, PRIMARY KEY(file_id, ac_id, ticket_ref)

### qa_voice_scenarios
id TEXT PK, project_id TEXT NOT NULL, name TEXT NOT NULL, timeline JSONB NOT NULL, compiled_ref TEXT, last_run_id TEXT

### qa_config_revisions
id TEXT PK, project_id TEXT NOT NULL, kind TEXT NOT NULL, body JSONB NOT NULL, actor TEXT, created_at TIMESTAMPTZ

### qa_secret_refs
id TEXT PK, project_id TEXT NOT NULL, name TEXT NOT NULL, vault_key TEXT NOT NULL, UNIQUE(project_id,name)
— never store secret values

### qa_scout_runs
id TEXT PK, project_id TEXT NOT NULL, scm TEXT NOT NULL, report JSONB NOT NULL, created_at TIMESTAMPTZ

### qa_work_queue
id TEXT PK, project_id TEXT NOT NULL, run_id TEXT, ticket_ref TEXT NOT NULL, state TEXT NOT NULL, reason TEXT
— agent queue (screen 02), distinct from qa_manual_queue

### qa_output_renders
id TEXT PK, run_id TEXT NOT NULL, kind TEXT NOT NULL, body TEXT NOT NULL
— kind: jira_comment | pr_comment | verdict_json | monthly_report

### qa_plan_approvals
id TEXT PK, run_id TEXT NOT NULL UNIQUE, state TEXT NOT NULL, actor TEXT, decided_at TIMESTAMPTZ
