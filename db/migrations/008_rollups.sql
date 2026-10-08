-- FORGE-QA schema 008: indexes behind the work queue and dashboard reads (A-003).
-- Every dashboard counter is one bounded query over one of these indexes: a project
-- prefix plus a state or a time range. Nothing scans qa_work_ledger: the cost of today
-- and of the month are two sums over the (project_id, created_at) range of the month,
-- and the per-day view qa_ledger_daily groups the same range by UTC day for reports.

CREATE INDEX IF NOT EXISTS qa_work_ledger_project_day ON qa_work_ledger (project_id, created_at);

CREATE OR REPLACE VIEW qa_ledger_daily WITH (security_invoker = true) AS
SELECT project_id,
       (created_at AT TIME ZONE 'UTC')::date AS day,
       COALESCE(SUM(cost_usd_micros), 0)::bigint AS cost_usd_micros,
       COALESCE(SUM(tokens_in), 0)::bigint AS tokens_in,
       COALESCE(SUM(tokens_out), 0)::bigint AS tokens_out
FROM qa_work_ledger
GROUP BY project_id, (created_at AT TIME ZONE 'UTC')::date;

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'forgeqa_app') THEN
    EXECUTE 'GRANT SELECT ON qa_ledger_daily TO forgeqa_app';
  END IF;
END
$$;

CREATE INDEX IF NOT EXISTS qa_work_queue_updated ON qa_work_queue (project_id, updated_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS qa_work_queue_state_updated ON qa_work_queue (project_id, state, updated_at DESC);
CREATE INDEX IF NOT EXISTS qa_work_queue_run ON qa_work_queue (run_id);
CREATE INDEX IF NOT EXISTS qa_runs_project_started ON qa_runs (project_id, started_at DESC);
CREATE INDEX IF NOT EXISTS qa_clarifications_run ON qa_clarifications (run_id, status);
CREATE INDEX IF NOT EXISTS qa_clarifications_project_status ON qa_clarifications (project_id, status);
CREATE INDEX IF NOT EXISTS qa_approvals_run ON qa_approvals (run_id, state);
CREATE INDEX IF NOT EXISTS qa_approvals_project_state ON qa_approvals (project_id, state);
CREATE INDEX IF NOT EXISTS qa_manual_queue_project_state ON qa_manual_queue (project_id, state);
