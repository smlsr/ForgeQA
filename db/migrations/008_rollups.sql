-- FORGE-QA schema 008: daily ledger rollup and the indexes behind GET /v1/dashboard and GET /v1/queue/work.
-- Apply after 006_idempotency.sql via scripts/install-schema.sh (007 belongs to another ticket).
--
-- qa_ledger_daily holds one row per project and UTC day, so the dashboard cost counters read O(days)
-- rows instead of scanning qa_work_ledger. An AFTER INSERT trigger on qa_work_ledger upserts the row,
-- which makes every append count whichever writer produced it. A writer must not upsert the rollup itself.
-- Isolation follows 005_rls.sql: the row is visible when its project belongs to the session tenant.

CREATE TABLE qa_ledger_daily (
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  day DATE NOT NULL,
  cost_usd_micros BIGINT NOT NULL DEFAULT 0,
  tokens_in BIGINT NOT NULL DEFAULT 0,
  tokens_out BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (project_id, day)
);

INSERT INTO qa_ledger_daily (project_id, day, cost_usd_micros, tokens_in, tokens_out)
SELECT project_id, (created_at AT TIME ZONE 'UTC')::date,
       COALESCE(SUM(cost_usd_micros), 0), COALESCE(SUM(tokens_in), 0), COALESCE(SUM(tokens_out), 0)
FROM qa_work_ledger
GROUP BY project_id, (created_at AT TIME ZONE 'UTC')::date;

CREATE FUNCTION qa_ledger_daily_add() RETURNS trigger AS $$
BEGIN
  INSERT INTO qa_ledger_daily (project_id, day, cost_usd_micros, tokens_in, tokens_out)
  VALUES (NEW.project_id, (NEW.created_at AT TIME ZONE 'UTC')::date,
          COALESCE(NEW.cost_usd_micros, 0), COALESCE(NEW.tokens_in, 0), COALESCE(NEW.tokens_out, 0))
  ON CONFLICT (project_id, day) DO UPDATE SET
    cost_usd_micros = qa_ledger_daily.cost_usd_micros + EXCLUDED.cost_usd_micros,
    tokens_in = qa_ledger_daily.tokens_in + EXCLUDED.tokens_in,
    tokens_out = qa_ledger_daily.tokens_out + EXCLUDED.tokens_out;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER qa_work_ledger_daily AFTER INSERT ON qa_work_ledger
  FOR EACH ROW EXECUTE FUNCTION qa_ledger_daily_add();

CREATE INDEX qa_work_queue_updated ON qa_work_queue (project_id, updated_at DESC, id DESC);
CREATE INDEX qa_runs_ended ON qa_runs (project_id, ended_at DESC) WHERE ended_at IS NOT NULL;
CREATE INDEX qa_manual_queue_state ON qa_manual_queue (project_id, state);
CREATE INDEX qa_clarifications_status ON qa_clarifications (project_id, status);
CREATE INDEX qa_clarifications_run ON qa_clarifications (run_id, status);
CREATE INDEX qa_approvals_state ON qa_approvals (project_id, state);
CREATE INDEX qa_approvals_run ON qa_approvals (run_id, state);

DO $$
DECLARE
  pred text;
BEGIN
  pred := 'EXISTS (SELECT 1 FROM qa_projects p WHERE p.id = qa_ledger_daily.project_id'
    || ' AND p.tenant_id = NULLIF(current_setting(''app.tenant_id'', true), '''')'
    || ' AND (NULLIF(current_setting(''app.subtenant_id'', true), '''') IS NULL'
    || ' OR p.subtenant_id IS NULL'
    || ' OR p.subtenant_id = current_setting(''app.subtenant_id'', true)))';
  ALTER TABLE qa_ledger_daily ENABLE ROW LEVEL SECURITY;
  ALTER TABLE qa_ledger_daily FORCE ROW LEVEL SECURITY;
  DROP POLICY IF EXISTS qa_tenant_isolation ON qa_ledger_daily;
  EXECUTE format('CREATE POLICY qa_tenant_isolation ON qa_ledger_daily FOR ALL USING (%s) WITH CHECK (%s)', pred, pred);

  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'forgeqa_app') THEN
    EXECUTE 'GRANT SELECT, INSERT, UPDATE, DELETE ON qa_ledger_daily TO forgeqa_app';
  END IF;
END
$$;
