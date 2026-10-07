-- FORGE-QA schema 005: row level security for every tenant-scoped table.
-- Apply after 004_full_pipeline.sql via scripts/install-schema.sh.
--
-- Isolation is decided by two transaction-local settings that qa_set_tenant(tid, sid) writes
-- and pkg/lib/db.WithTenant calls first in every transaction:
--   app.tenant_id     the caller's tenant
--   app.subtenant_id  the caller's sub-tenant, empty for the whole tenant
-- An unset or empty setting yields no rows (NULLIF + current_setting(.., true)), never an error.
--
-- Master tables (qa_tenants, qa_projects, qa_audit, qa_api_keys) are matched on their own tenant_id.
-- Every other table is matched through qa_projects with the EXISTS pattern of SCHEMA.md, directly
-- on project_id or through the one parent row that carries it. Child tables never hold tenant_id.
-- qa_bus_dedupe (consumer idempotency, no tenant data) and qa_schema_migrations are not covered.
--
-- Rows with project_id NULL (platform catalog skills, platform model routes) are readable by every
-- tenant and writable only by the table owner. qa_webhook_deliveries rows that are not routed to a
-- project (project_id NULL) are visible to the owner only.
--
-- qa_projects has one extra door for worker and poller code: WithSystem sets app.project_id,
-- reads that one project row, derives tenant and sub-tenant from it, then clears the setting.
--
-- Tables are forced (FORCE ROW LEVEL SECURITY) so a non-superuser owner is filtered as well.
-- Superusers and BYPASSRLS roles are never filtered: the application must connect as the
-- unprivileged forgeqa_app role (created here when missing, NOLOGIN until the deployment gives it
-- a password), never as the migration owner.

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'forgeqa_app') THEN
    CREATE ROLE forgeqa_app NOLOGIN NOSUPERUSER NOBYPASSRLS;
  END IF;
EXCEPTION WHEN insufficient_privilege THEN
  RAISE NOTICE 'forgeqa_app does not exist and this role cannot create it: create it, then grant it the tables';
END
$$;

DO $$
DECLARE
  tenant_is  CONSTANT text := 'p.tenant_id = NULLIF(current_setting(''app.tenant_id'', true), '''')';
  sub_ok     CONSTANT text := '(NULLIF(current_setting(''app.subtenant_id'', true), '''') IS NULL'
                              || ' OR p.subtenant_id IS NULL'
                              || ' OR p.subtenant_id = current_setting(''app.subtenant_id'', true))';
  visible    CONSTANT text := tenant_is || ' AND ' || sub_ok;
  rec        record;
  pred       text;
BEGIN
  -- Tables with project_id: the project must be visible to the session.
  FOR rec IN SELECT unnest(ARRAY[
    'qa_project_members', 'qa_connectors', 'qa_project_skills', 'qa_memory_entries', 'qa_areas',
    'qa_test_assets', 'qa_tickets_local', 'qa_runs', 'qa_manual_queue', 'qa_regression_plans',
    'qa_work_ledger', 'qa_locks', 'qa_strategies', 'qa_inventory_files', 'qa_voice_scenarios',
    'qa_config_revisions', 'qa_secret_refs', 'qa_scout_runs', 'qa_work_queue', 'qa_manual_reviews',
    'qa_test_step_sets', 'qa_code_briefs', 'qa_clarifications', 'qa_approvals',
    'qa_strategy_proposals', 'qa_datasets', 'qa_custom_verifiers', 'qa_environments',
    'qa_schedules', 'qa_notifications', 'qa_changelog_entries', 'qa_voice_routes',
    'qa_voice_artifact_sources', 'qa_webhook_deliveries'
  ]) AS tbl LOOP
    pred := format('EXISTS (SELECT 1 FROM qa_projects p WHERE p.id = %I.project_id AND %s)', rec.tbl, visible);
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', rec.tbl);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', rec.tbl);
    EXECUTE format('DROP POLICY IF EXISTS qa_tenant_isolation ON %I', rec.tbl);
    EXECUTE format('CREATE POLICY qa_tenant_isolation ON %I FOR ALL USING (%s) WITH CHECK (%s)', rec.tbl, pred, pred);
  END LOOP;

  -- Child tables: (table, foreign key, parent). The parent carries project_id.
  FOR rec IN
    SELECT * FROM (VALUES
      ('qa_test_asset_versions', 'asset_id',    'qa_test_assets'),
      ('qa_regression_runs',     'plan_id',     'qa_regression_plans'),
      ('qa_stage_results',       'run_id',      'qa_runs'),
      ('qa_run_cases',           'run_id',      'qa_runs'),
      ('qa_verdicts',            'run_id',      'qa_runs'),
      ('qa_artifacts',           'run_id',      'qa_runs'),
      ('qa_output_renders',      'run_id',      'qa_runs'),
      ('qa_plan_approvals',      'run_id',      'qa_runs'),
      ('qa_applicability',       'run_id',      'qa_runs'),
      ('qa_strategy_selections', 'run_id',      'qa_runs'),
      ('qa_recordings',          'run_id',      'qa_runs'),
      ('qa_observations',        'run_id',      'qa_runs'),
      ('qa_inventory_ac_map',    'file_id',     'qa_inventory_files'),
      ('qa_manual_ac_results',   'review_id',   'qa_manual_reviews'),
      ('qa_manual_evidence',     'review_id',   'qa_manual_reviews'),
      ('qa_step_comments',       'step_set_id', 'qa_test_step_sets')
    ) AS v(tbl, fk, parent)
  LOOP
    pred := format(
      'EXISTS (SELECT 1 FROM %I c JOIN qa_projects p ON p.id = c.project_id WHERE c.id = %I.%I AND %s)',
      rec.parent, rec.tbl, rec.fk, visible);
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', rec.tbl);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', rec.tbl);
    EXECUTE format('DROP POLICY IF EXISTS qa_tenant_isolation ON %I', rec.tbl);
    EXECUTE format('CREATE POLICY qa_tenant_isolation ON %I FOR ALL USING (%s) WITH CHECK (%s)', rec.tbl, pred, pred);
  END LOOP;

  -- Catalog tables: project_id NULL is the platform row. Everyone reads it; only the owner writes it.
  FOR rec IN SELECT unnest(ARRAY['qa_skills', 'qa_model_routes']) AS tbl LOOP
    pred := format('EXISTS (SELECT 1 FROM qa_projects p WHERE p.id = %I.project_id AND %s)', rec.tbl, visible);
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', rec.tbl);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', rec.tbl);
    EXECUTE format('DROP POLICY IF EXISTS qa_catalog_read ON %I', rec.tbl);
    EXECUTE format('DROP POLICY IF EXISTS qa_tenant_write ON %I', rec.tbl);
    EXECUTE format('CREATE POLICY qa_catalog_read ON %I FOR SELECT USING (%I.project_id IS NULL OR %s)', rec.tbl, rec.tbl, pred);
    EXECUTE format('CREATE POLICY qa_tenant_write ON %I FOR ALL USING (%s) WITH CHECK (%s)', rec.tbl, pred, pred);
  END LOOP;
END
$$;

-- Master tables.
ALTER TABLE qa_tenants ENABLE ROW LEVEL SECURITY;
ALTER TABLE qa_tenants FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS qa_tenant_isolation ON qa_tenants;
CREATE POLICY qa_tenant_isolation ON qa_tenants FOR ALL
  USING (id = NULLIF(current_setting('app.tenant_id', true), ''))
  WITH CHECK (id = NULLIF(current_setting('app.tenant_id', true), ''));

ALTER TABLE qa_projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE qa_projects FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS qa_tenant_isolation ON qa_projects;
DROP POLICY IF EXISTS qa_system_lookup ON qa_projects;
CREATE POLICY qa_tenant_isolation ON qa_projects FOR ALL
  USING (
    tenant_id = NULLIF(current_setting('app.tenant_id', true), '')
    AND (NULLIF(current_setting('app.subtenant_id', true), '') IS NULL
         OR subtenant_id IS NULL
         OR subtenant_id = current_setting('app.subtenant_id', true))
  )
  WITH CHECK (
    tenant_id = NULLIF(current_setting('app.tenant_id', true), '')
    AND (NULLIF(current_setting('app.subtenant_id', true), '') IS NULL
         OR subtenant_id IS NULL
         OR subtenant_id = current_setting('app.subtenant_id', true))
  );
CREATE POLICY qa_system_lookup ON qa_projects FOR SELECT
  USING (id = NULLIF(current_setting('app.project_id', true), ''));

ALTER TABLE qa_audit ENABLE ROW LEVEL SECURITY;
ALTER TABLE qa_audit FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS qa_tenant_isolation ON qa_audit;
CREATE POLICY qa_tenant_isolation ON qa_audit FOR ALL
  USING (
    tenant_id = NULLIF(current_setting('app.tenant_id', true), '')
    AND (project_id IS NULL OR EXISTS (SELECT 1 FROM qa_projects p WHERE p.id = qa_audit.project_id
         AND p.tenant_id = NULLIF(current_setting('app.tenant_id', true), '')
         AND (NULLIF(current_setting('app.subtenant_id', true), '') IS NULL
              OR p.subtenant_id IS NULL
              OR p.subtenant_id = current_setting('app.subtenant_id', true))))
  )
  WITH CHECK (
    tenant_id = NULLIF(current_setting('app.tenant_id', true), '')
    AND (project_id IS NULL OR EXISTS (SELECT 1 FROM qa_projects p WHERE p.id = qa_audit.project_id
         AND p.tenant_id = NULLIF(current_setting('app.tenant_id', true), '')
         AND (NULLIF(current_setting('app.subtenant_id', true), '') IS NULL
              OR p.subtenant_id IS NULL
              OR p.subtenant_id = current_setting('app.subtenant_id', true))))
  );

ALTER TABLE qa_api_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE qa_api_keys FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS qa_tenant_isolation ON qa_api_keys;
CREATE POLICY qa_tenant_isolation ON qa_api_keys FOR ALL
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), ''))
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), ''));

-- Privileges for the application role. Row visibility above is what isolates tenants.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'forgeqa_app') THEN
    EXECUTE format('GRANT USAGE ON SCHEMA %I TO forgeqa_app', current_schema());
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA %I TO forgeqa_app', current_schema());
    EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA %I GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO forgeqa_app', current_schema());
  END IF;
END
$$;
