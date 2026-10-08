-- FORGE-QA schema 010: evidence index ages and lookups.
-- Apply after 009_skills.sql via scripts/install-schema.sh.
--
-- qa_artifacts (001) indexes one evidence object per row. pkg/lib/evidence needs three things from it:
--   created_at          the age the evidence TTL sweeper compares with evidence.ttlDays;
--   (run_id, kind)      GET /v1/runs/{id}/artifacts?kind=...;
--   (run_id, object_key) unique: saving the same name twice for one run updates the row instead of adding a second.
-- The table keeps the 005 row level security pattern (the run's project belongs to the session tenant) and the
-- forgeqa_app grant it already has.

ALTER TABLE qa_artifacts ADD COLUMN created_at TIMESTAMPTZ NOT NULL DEFAULT now();
CREATE INDEX qa_artifacts_run_kind ON qa_artifacts (run_id, kind);
CREATE UNIQUE INDEX qa_artifacts_run_key ON qa_artifacts (run_id, object_key);
