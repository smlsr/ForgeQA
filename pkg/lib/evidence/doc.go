// Package evidence stores the proof of a run (junit, coverage, traces, videos,
// transcripts, manual-review attachments) in the object store under a fixed key
// scheme, indexes every object in qa_artifacts, and expires it.
//
// Keys are deterministic:
//
//	qa/{tenant}/{project}/{ticket}/pass{N}/{name}
//	qa/{tenant}/{project}/{ticket}/pass{N}/manual/{reviewId}/{evidenceId}/{filename}
//
// Service implements ports.Evidence. Save streams the reader through a SHA-256
// and a byte counter into the store, so memory stays flat whatever the size,
// then records the row. Saving the same name twice for one run replaces the
// object and updates its row instead of adding a second one.
//
// Sweeper deletes objects older than evidence.ttlDays (QA_EVIDENCE_TTL_DAYS,
// default 90, overridable per project in qa_projects.settings) together with
// their rows. An object an approved library asset or an accepted manual review
// still references is kept. C-007 schedules Sweeper.Run as the evidence_ttl job.
//
// Index is the seam to Postgres: DBIndex for qa-api and the worker, MemoryIndex
// for dev runs without a database and for tests.
package evidence
