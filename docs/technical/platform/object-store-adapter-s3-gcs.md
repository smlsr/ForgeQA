---
title: Object store adapter (S3, GCS, fs) and evidence
ticket: P-012
audience: technical
related: [P-018, P-008, P-007, C-007, W-017]
updated: 2026-10-07
---
# Object store adapter (S3, GCS, fs) and evidence

Evidence is the proof of a run: junit, coverage, traces, videos, WAVs, transcripts, datasets and bundles. None of it goes into Postgres. `pkg/lib/objstore` is the one adapter to the bytes, `pkg/lib/evidence` is the one path that writes them (key scheme, SHA-256, index row, expiry), and `cmd/qa-api/handlers/artifacts` is the one way a browser downloads them. The same code runs on MinIO locally, on GCS in production and on a plain folder in the all-in-one install.

## How it works

```mermaid
flowchart LR
  stage[S09, manual upload, bundle writer] -->|Save / SaveManual| svc[evidence.Service]
  svc -->|stream through SHA-256 and byte counter| store{{objstore.Store}}
  store -->|s3| minio[(MinIO or S3)]
  store -->|gcs| gcs[(GCS bucket)]
  store -->|fs| disk[(QA_OBJSTORE_FS_ROOT)]
  svc -->|insert or update row| idx[(qa_artifacts)]
  browser[console] -->|GET /v1/artifacts/id| api[qa-api handler]
  api -->|project check, then SignedURL| store
  api -->|302| browser
  browser -->|signed URL| minio
  sweep[evidence.Sweeper] -->|Expired, Delete| idx
  sweep -->|Delete| store
```

**Keys.** `evidence.Key(tenant, project, ticket, pass, name)` is `qa/{tenant}/{project}/{ticket}/pass{N}/{name}`; `evidence.ManualKey` appends `manual/{reviewId}/{evidenceId}/{filename}` to the same run prefix. The tenant comes from the project row, never from the caller. `name` may name sub-folders (`traces/run.zip`); tenant, project, ticket, review, evidence and file names of manual uploads are single segments. Every adapter rejects a key with an empty, `.` or `..` segment, a leading slash, a backslash or a control character before it touches the store (`objstore.ValidKey`).

**Save.** `Service.Save` reads the stream once. A SHA-256 and a byte counter sit in front of `Store.Put`, so memory stays flat: `s3` uploads in 5 MiB parts with one in flight, `gcs` uses a 4 MiB chunk, `fs` copies 32 KiB at a time. It then inserts the `qa_artifacts` row and returns `ArtifactRef{ID, Kind, Key, SHA256, Bytes}`. If the store reports a digest that differs from the streamed one, or the row cannot be written, the object is deleted again, so a failed save leaves no orphan. Saving the same name for the same run replaces the object and updates the one row (unique index `qa_artifacts_run_key`). Content types come from an extension allow-list (xml, json, mp4, webm, png, jpeg, wav, txt, log, zip, vtt, html); anything else is `application/octet-stream`.

**Stores.**

| Kind | Library | Notes |
|---|---|---|
| `s3` | aws-sdk-go-v2 | Path-style addressing (MinIO). `QA_OBJSTORE_ENDPOINT` empty means AWS. Keys come from vault refs; no refs falls back to the default AWS credential chain. Signed URL is a presigned GET. |
| `gcs` | cloud.google.com/go/storage | Application default credentials. Signed URL is a V4 URL, signed through the IAM `signBlob` API when ADC has no private key. |
| `fs` | standard library | Objects under `<root>/data`, content type and digest under `<root>/meta`, in-flight writes under `<root>/tmp`. A write goes to a temporary file in the same file system, is flushed and renamed, so a reader never sees a partial object. |

**Signed URLs.** The TTL is 15 minutes (`objstore.SignedURLTTL`). On `fs` the URL is `/v1/objects/<token>`, where the token is `base64url({"k": key, "e": expiry})` + `.` + `base64url(HMAC-SHA256(key, payload))`. The HMAC key is the secret behind `QA_OBJSTORE_SECRET_KEY_REF`; without it a random per-process key is used, so URLs die with the process. A malformed, forged, expired or dangling token is a plain 404.

**Expiry.** `evidence.Sweeper.Run` deletes, per project, every artifact older than `evidence.ttlDays` (`qa_projects.settings`, else `QA_EVIDENCE_TTL_DAYS`, default 90): object first, row second, so a failed object delete leaves the row for the next run. An artifact is kept when an approved, not retired `qa_test_assets` row has its `object_key`, or a `qa_manual_evidence` row of a review whose queue item is `accepted` has it. C-007 schedules the run as the `evidence_ttl` poller job; this ticket provides the function.

## Interfaces

| Surface | Contract |
|---|---|
| `objstore.Store` | `ports.ObjectStore`: `Put(ctx, key, r, size, contentType)`, `Get`, `Head`, `Delete`, `List(prefix, cursor)`, `SignedURL(ctx, key, ttl)`. `size` is -1 when unknown. A missing key is `ports.ErrNotFound` for `Get` and `Head` and a no-op for `Delete`. `Put` returns the SHA-256 and size it streamed; `Get` and `Head` leave the digest empty (the index keeps it). |
| `objstore.New(ctx, cfg, secrets)` | Builds the store of `Config` (`ConfigFromEnv` reads the keys below). |
| `objstore.Check(ctx, store)` | Put, get, compare and delete of a canary under `qa/_ready/`. `cmd/qa-api` registers it as the readiness check `objstore` through `registerObjectStore`. |
| `evidence.Service` | `ports.Evidence`: `Save`, `SaveManual`, `Open`. |
| `evidence.Index` | `DBIndex` (Postgres; claims on the context select `db.WithTenant`, no claims select `db.WithSystem` for the project) and `MemoryIndex` (dev and tests). |
| `GET /v1/artifacts/{id}` | 302 to a signed URL, or 200 with the bytes on `fs`. 404 for an unknown artifact and for one of a project the caller may not use. No URL is signed in the 404 case. |
| `GET /v1/runs/{id}/artifacts` | `{items, nextCursor}` in id order; `?kind=`, `?limit=`, `?cursor=`. |
| `GET /v1/objects/{token}` | `fs` only, no bearer token. Mounted by the composition root with `artifacts.MountPublic` outside the bearer group. |

A download served by qa-api itself carries `Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, `Content-Security-Policy: sandbox` and `Cache-Control: private, no-store`; a seekable object honours `Range`.

## Data

`qa_artifacts` (001) gains `created_at` (the age the sweeper uses), `qa_artifacts_run_kind (run_id, kind)` and the unique `qa_artifacts_run_key (run_id, object_key)` in `db/migrations/010_artifacts.sql`; see `docs/technical/contracts/SCHEMA-ADDENDUM-2.md`. Row level security is the existing 005 policy (the run's project belongs to the session tenant).

## Config keys

| Key | Default | Meaning |
|---|---|---|
| `QA_OBJSTORE_KIND` | `s3` | `s3`, `gcs` or `fs`. |
| `QA_OBJSTORE_ENDPOINT` | `http://minio:9000` | S3 endpoint; empty for AWS. |
| `QA_OBJSTORE_BUCKET` / `QA_EVIDENCE_BUCKET` | `forge-qa-evidence` | Bucket; the first wins. |
| `QA_OBJSTORE_ACCESS_KEY_REF` / `QA_OBJSTORE_SECRET_KEY_REF` | `store:minio` | Secret references, resolved at startup; never values. |
| `QA_OBJSTORE_FS_ROOT` | `/var/lib/forge-qa/evidence` | Folder of the `fs` store. |
| `QA_EVIDENCE_TTL_DAYS` | `90` | Default evidence lifetime; a project overrides it with `evidence.ttlDays`. |

## Failure modes

| What fails | What happens |
|---|---|
| Object store down or bucket missing | `Save` returns the store error and writes no row; `/readyz` is 503 with `objstore` failed. |
| Index insert fails after the upload | The object is deleted; `Save` returns the error. |
| Object delete fails in the sweeper | The row stays, `SweepResult.Failed` counts it, the next run retries. |
| Caller has no access to the artifact's project | 404 `not_found`, identical to an unknown id; nothing is signed. |
| fs token expired or forged | 404. |
| Two saves of one name race | One row (unique index); the later write wins the object. |

## Observability

`Save` logs `evidence_saved` with `kind`, `artifact_id`, `object_key` and `bytes` plus the request fields of the context (`tenant_id`, `project_id`, `run_id`); the sweeper logs `evidence_sweep_delete_failed` and `evidence_sweep_index_failed`; the handler logs `artifact_url_signed`. Artifact bytes, bearer tokens and secret values are never logged. The counter `forgeqa_evidence_bytes_total{kind}` adds the bytes of every save (dashboard `forge-qa / evidence`).

## How to run it

```bash
make compose-up                 # MinIO plus the minio-init container that creates forge-qa-evidence
export DATABASE_URL='postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable'
make schema                     # applies 010_artifacts.sql
go test ./pkg/lib/objstore/... ./pkg/lib/evidence/... ./cmd/qa-api/...
go test -tags integration ./pkg/lib/objstore/... ./pkg/lib/evidence/... ./cmd/qa-api/handlers/artifacts/...
```

The unit tests need nothing running: the `s3` store is exercised against an in-process S3 API, the `gcs` store against an in-memory bucket, and `fs` on a temporary folder. The `integration` tag adds the compose MinIO (`QA_OBJSTORE_ENDPOINT`, default `http://localhost:9000`) and Postgres.
