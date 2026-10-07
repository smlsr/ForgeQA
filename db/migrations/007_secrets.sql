-- FORGE-QA schema 007: encrypted secret values of the vault.
-- Apply after 006_idempotency.sql via scripts/install-schema.sh.
--
-- pkg/lib/vault stores each value AES-256-GCM encrypted: ciphertext holds the sealed bytes
-- (value plus the 16 byte tag), nonce the 12 byte random nonce, key_version the version of the
-- master key that sealed them. The additional data is project_id|name, so a row copied under
-- another name or project no longer opens. The table never holds a plaintext value.
-- qa_secret_refs (002) keeps the name of every stored secret as vault_key = 'store:<name>'.
-- Isolation follows 005_rls.sql: the row is visible when its project belongs to the session tenant.

CREATE TABLE qa_secret_values (
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  name TEXT NOT NULL,
  ciphertext BYTEA NOT NULL,
  nonce BYTEA NOT NULL,
  key_version INT NOT NULL DEFAULT 1,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (project_id, name)
);

DO $$
DECLARE
  pred text;
BEGIN
  pred := 'EXISTS (SELECT 1 FROM qa_projects p WHERE p.id = qa_secret_values.project_id'
    || ' AND p.tenant_id = NULLIF(current_setting(''app.tenant_id'', true), '''')'
    || ' AND (NULLIF(current_setting(''app.subtenant_id'', true), '''') IS NULL'
    || ' OR p.subtenant_id IS NULL'
    || ' OR p.subtenant_id = current_setting(''app.subtenant_id'', true)))';
  ALTER TABLE qa_secret_values ENABLE ROW LEVEL SECURITY;
  ALTER TABLE qa_secret_values FORCE ROW LEVEL SECURITY;
  DROP POLICY IF EXISTS qa_tenant_isolation ON qa_secret_values;
  EXECUTE format('CREATE POLICY qa_tenant_isolation ON qa_secret_values FOR ALL USING (%s) WITH CHECK (%s)', pred, pred);

  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'forgeqa_app') THEN
    EXECUTE 'GRANT SELECT, INSERT, UPDATE, DELETE ON qa_secret_values TO forgeqa_app';
  END IF;
END
$$;
