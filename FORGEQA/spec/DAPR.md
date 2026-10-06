# Dapr

Compose: sidecar next to qa-api, qa-worker, qa-poller.

Components:

- `qa-bus` pubsub (redis in local, gcp-pubsub in GCP)
- `qa-statestore` (redis) for locks if SQL lock misses; SQL `qa_locks` is source of truth
- Service invoke: `qa-api` ← `qa-poller` for `POST /internal/runs` is **not** used. Poller publishes `com.forgeqa.run.started` instead.

Invoke allowed only:

- `qa-worker` does not HTTP-call qa-api for pipeline. It writes Postgres and publishes events.
- qa-api reads Postgres. SSE subscribes via in-process after event or poll `qa_stage_results`.

Default: **bus, not invoke**, unless a ticket explicitly names `dapr invoke --app-id qa-api --method ...`.
