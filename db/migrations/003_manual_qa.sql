-- Manual QA reviews, per-AC marks, evidence index
CREATE TABLE qa_manual_reviews (
  id TEXT PRIMARY KEY,
  queue_id TEXT NOT NULL REFERENCES qa_manual_queue(id),
  run_id TEXT NOT NULL REFERENCES qa_runs(id),
  project_id TEXT NOT NULL REFERENCES qa_projects(id),
  actor TEXT NOT NULL,
  overall TEXT,
  comment TEXT,
  submitted_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX qa_manual_reviews_queue ON qa_manual_reviews (queue_id);

CREATE TABLE qa_manual_ac_results (
  id TEXT PRIMARY KEY,
  review_id TEXT NOT NULL REFERENCES qa_manual_reviews(id),
  ac_id TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'untested',
  comment TEXT,
  UNIQUE (review_id, ac_id)
);

CREATE TABLE qa_manual_evidence (
  id TEXT PRIMARY KEY,
  review_id TEXT NOT NULL REFERENCES qa_manual_reviews(id),
  ac_id TEXT,
  kind TEXT NOT NULL,
  filename TEXT NOT NULL,
  content_type TEXT NOT NULL,
  bytes BIGINT NOT NULL,
  sha256 TEXT NOT NULL,
  object_key TEXT NOT NULL,
  caption TEXT,
  uploaded_by TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX qa_manual_evidence_review ON qa_manual_evidence (review_id);

ALTER TABLE qa_manual_queue
  ADD COLUMN IF NOT EXISTS origin TEXT NOT NULL DEFAULT 'agent';
-- origin: agent | manual_only
