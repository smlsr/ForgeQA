# Backend processes

| Process | Path | Port | Writes |
|---|---|---|---|
| qa-api | cmd/qa-api | 8080 | qa_runs (create), qa_manual_queue (decide), qa_projects, connectors, skills pins, SSE from DB |
| qa-worker | cmd/qa-worker | (no public HTTP; health 8081) | stage_results, run_cases, verdicts, queue enqueue, ledger, memory proposals, artifacts index; publishes bus |
| qa-poller | cmd/qa-poller | health 8082 | publishes `com.forgeqa.run.started`; writes Jira/Bitbucket projections on `run.finished` / `queue.decided` |
| qa-cli | cmd/qa-cli | n/a | `forge-qa` binary: calls API; `serve --all` runs api+worker+poller in one process with embedded console; `run --local` uses embedded Postgres; `integrity`, `doctor`, `skills`, `steps`, `memory`, `export`, `jira setup` |
| unpack-stub | cmd/unpack-stub | n/a | test double only |

Compose first. All-in-one container for single-box installs. GCP: Cloud Run/GKE + Pub/Sub + Cloud SQL + GCS + Memorystore via deploy/terraform/gcp (I-tickets). Forge mount: stages as Temporal activities (FORGEQA/spec/FORGE-MOUNT.md).
