-- FORGE-QA schema 006: idempotency keys of creating POSTs.
-- Apply after 005_rls.sql via scripts/install-schema.sh.
--
-- pkg/lib/auth.Idempotency stores the first 2xx response of a POST that carried an
-- Idempotency-Key header, keyed by (project_id, key), and replays it for 24 hours.
-- body_sha fingerprints the request (method, path, body); a different fingerprint under
-- the same key is a 409. The created_at index serves the TTL sweep:
--   DELETE FROM qa_idempotency_keys WHERE created_at < now() - interval '24 hours'
-- Isolation follows 005_rls.sql: the row is visible when its project belongs to the session tenant.

CREATE TABLE qa_idempotency_keys (
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  key TEXT NOT NULL,
  body_sha TEXT NOT NULL,
  status INT NOT NULL,
  response JSONB NOT NULL DEFAULT '{}',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (project_id, key)
);
CREATE INDEX qa_idempotency_keys_created ON qa_idempotency_keys (created_at);

DO $$
DECLARE
  pred text;
BEGIN
  pred := 'EXISTS (SELECT 1 FROM qa_projects p WHERE p.id = qa_idempotency_keys.project_id'
    || ' AND p.tenant_id = NULLIF(current_setting(''app.tenant_id'', true), '''')'
    || ' AND (NULLIF(current_setting(''app.subtenant_id'', true), '''') IS NULL'
    || ' OR p.subtenant_id IS NULL'
    || ' OR p.subtenant_id = current_setting(''app.subtenant_id'', true)))';
  ALTER TABLE qa_idempotency_keys ENABLE ROW LEVEL SECURITY;
  ALTER TABLE qa_idempotency_keys FORCE ROW LEVEL SECURITY;
  DROP POLICY IF EXISTS qa_tenant_isolation ON qa_idempotency_keys;
  EXECUTE format('CREATE POLICY qa_tenant_isolation ON qa_idempotency_keys FOR ALL USING (%s) WITH CHECK (%s)', pred, pred);

  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'forgeqa_app') THEN
    EXECUTE 'GRANT SELECT, INSERT, UPDATE, DELETE ON qa_idempotency_keys TO forgeqa_app';
  END IF;
END
$$;
