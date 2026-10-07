-- FORGE-QA schema 009: skill self-test runs.
-- Apply after 006_idempotency.sql via scripts/install-schema.sh.
--
-- POST /v1/skills/{skillKey}/selftest inserts a row with status 'running' and answers 202; the
-- runtime's result replaces it: status ok | failed | error, output = the SuiteResult JSON, or
-- {"error": "<reason>"} when the run could not complete. The row is updated once, when the run ends.
-- Isolation follows 005_rls.sql: the row is visible when its project belongs to the session tenant.

CREATE TABLE qa_skill_selftests (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  skill_key TEXT NOT NULL,
  version TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('running', 'ok', 'failed', 'error')),
  output JSONB NOT NULL DEFAULT '{}',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX qa_skill_selftests_latest ON qa_skill_selftests (project_id, skill_key, created_at DESC);

DO $$
DECLARE
  pred text;
BEGIN
  pred := 'EXISTS (SELECT 1 FROM qa_projects p WHERE p.id = qa_skill_selftests.project_id'
    || ' AND p.tenant_id = NULLIF(current_setting(''app.tenant_id'', true), '''')'
    || ' AND (NULLIF(current_setting(''app.subtenant_id'', true), '''') IS NULL'
    || ' OR p.subtenant_id IS NULL'
    || ' OR p.subtenant_id = current_setting(''app.subtenant_id'', true)))';
  ALTER TABLE qa_skill_selftests ENABLE ROW LEVEL SECURITY;
  ALTER TABLE qa_skill_selftests FORCE ROW LEVEL SECURITY;
  DROP POLICY IF EXISTS qa_tenant_isolation ON qa_skill_selftests;
  EXECUTE format('CREATE POLICY qa_tenant_isolation ON qa_skill_selftests FOR ALL USING (%s) WITH CHECK (%s)', pred, pred);

  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'forgeqa_app') THEN
    EXECUTE 'GRANT SELECT, INSERT, UPDATE, DELETE ON qa_skill_selftests TO forgeqa_app';
  END IF;
END
$$;
