---
title: Datasets and custom verifiers API
ticket: A-022
audience: technical
related: [W-028, W-031, P-008, P-018, A-023, A-024]
updated: 2026-10-07
---
# Datasets and custom verifiers API

Synthetic datasets and project-authored verifier tools are test assets a person has to see, download, version and approve. This page covers the nine `/v1` routes that expose them: `GET/POST /v1/datasets`, `GET /v1/datasets/{id}`, `GET /v1/datasets/{id}/download`, `POST /v1/datasets/{id}/regenerate`, `GET/POST /v1/verifiers`, `POST /v1/verifiers/{id}/approve` and `DELETE /v1/verifiers/{id}`. The routes are thin: generation is `pkg/lib/datasets` ([synthetic datasets engine](../worker/synthetic-datasets-engine.md)), verifier rules are `pkg/lib/verifiers` ([custom verifier tools](../worker/custom-verifier-tools.md)), and authentication is the chain described in [Chi middleware](../platform/chi-middleware.md).

Code: `cmd/qa-api/handlers/datasets` (handlers, manifest reader, stores), one rule per route in `pkg/lib/auth/routes.go`, one mount line in `cmd/qa-api/routes.go`.

## How it works

```mermaid
sequenceDiagram
  participant C as client
  participant A as qa-api handler
  participant E as datasets.Engine
  participant O as object store
  participant Q as qa_datasets
  C->>A: POST /v1/datasets {name, schema, seed, rows}
  A->>A: apply rows, check datasets.maxRows
  A->>E: Generate(schema, seed)
  E->>Q: versions of name: same schema+seed?
  alt already stored
    Q-->>E: that version
  else new
    E->>Q: claim next version
    E->>O: qa/{tenant}/{project}/datasets/{name}/v{N}/ files + manifest
  end
  E-->>A: record
  A-->>C: 201 {id, version, fingerprint, ...}
  C->>A: GET /v1/datasets/{id}/download
  A->>O: Head + SignedURL(ttl)
  A-->>C: 302 Location: signed URL
```

### Datasets

`POST /v1/datasets` takes `{name, schema, seed?, rows?}`.

- `schema` is the engine's schema document (tables, columns, generators). `name` replaces `schema.name`. `seed` defaults to 0.
- `rows` maps a table name to its row count and replaces the count in the schema; a name that is not a table is a 422.
- A table above `datasets.maxRows` (default 100000) is `422 {"code":"too_many_rows"}`; a count equal to the limit passes.
- A schema the engine refuses (for example generator `unicorn`) is `422 {"code":"invalid_schema","message":"... (orders.status)","issues":[{code,path,message}]}`; the message and the issues name every offending table or column.
- The same schema and seed return the version already stored, so calling twice is safe and both answers carry version 1 and the same fingerprint. A different seed or schema under the same name stores the next version.
- Files go under `qa/{tenant}/{project}/datasets/{name}/v{N}/`: `data.json`, one CSV per table, `schema.sql`, `data.sql`, `manifest.json`. The tenant comes from the token and the project from `X-Forge-Project`; `tenant_id` and `project_id` in a body are ignored.

`POST /v1/datasets/{id}/regenerate` takes an optional `{seed}` and stores the schema of version `{id}` again under that seed as the next version. Without a seed it uses the next seed after the latest version's. Earlier versions stay in the store and stay downloadable.

`GET /v1/datasets` lists every version of the project, ordered by name then version, as `{items, nextCursor}` (`limit` up to 500). An item is `{id, name, version, seed, rowCounts, fingerprint, objectKey, createdAt}`; `GET /v1/datasets/{id}` adds `schema`. `GET /v1/datasets/{id}/download` answers `302` to a signed URL of `data.json`, valid 15 minutes; `?file=data.sql` (or `schema.sql`, `<table>.csv`, `manifest.json`) picks another stored file, and a name with a slash is a 400.

### Verifiers

```mermaid
flowchart TD
  P[POST /v1/verifiers path] --> V{path is tests/tools/name/verifier.json?}
  V -->|no| E1[422 invalid_manifest]
  V -->|yes| R[connector: list and read the folder at ref]
  R -->|no manifest| N[404]
  R --> S[fingerprint of the folder]
  S --> M{manifest shape}
  M -->|language + entry| A[verifiers.Parse, Common]
  M -->|runtime, command list| K[map to registered form]
  A --> J[validate schemas/verifier-manifest.json]
  K --> J
  J -->|invalid| E1
  J --> U[upsert by project + name]
  U -->|new or folder changed| X[approved = false]
  U -->|same fingerprint| Y[keep id and approval]
  X --> C[201]
  Y --> C
  C --> AP[POST approve: approver role, audit row]
```

`POST /v1/verifiers {path}` reads the folder through the project's repository connector (`ports.Scm`, at the configured ref), skipping `out/` and `.git`. The fingerprint is `verifiers.Fingerprint` over every file, so it equals what `verifiers.Load` computes on a checkout. Two manifest shapes are accepted: the authoring shape of the worker (`language`, `entry`, structured `inputs` and `outputs`) is validated by `verifiers.Parse`; the shape of the pack example `examples/tests/tools/sip-header-diff/verifier.json` (`runtime`, `command` list, `inputs[].name`, `outputPath`, `timeoutMs`) is mapped to the registered form (command joined with spaces, inputs by name, outputs = `outputPath`, timeout rounded up to minutes). The name must equal the folder name, and the registered form must satisfy `schemas/verifier-manifest.json`. The row is stored with `approved=false`.

Registering the same path again keeps the id; the approval stays only when the fingerprint is unchanged, because a person approved that code and not the edit. `POST /v1/verifiers/{id}/approve` (role `approver` or above) sets `approved=true` and writes a `qa_audit` row `verifier.approved` with the verifier id, name and fingerprint. The body may carry `{"fingerprint"}` of the folder the approver reviewed; a different fingerprint is `409 conflict`. `DELETE /v1/verifiers/{id}` (role `project_admin` or above) is `204`, or `409 conflict` while a run case references the verifier, and writes `verifier.deleted`.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | `GET /v1/datasets`, `GET /v1/datasets/{id}` | role `viewer` and above |
| HTTP | `POST /v1/datasets`, `POST /v1/datasets/{id}/regenerate` | role `qa` and above; creating POSTs honour `Idempotency-Key` |
| HTTP | `GET /v1/datasets/{id}/download` | `302`; role `viewer` and above |
| HTTP | `GET /v1/verifiers` | role `viewer` and above; ordered by name; cursor is the last name |
| HTTP | `POST /v1/verifiers` | role `qa` and above |
| HTTP | `POST /v1/verifiers/{id}/approve` | role `approver` and above |
| HTTP | `DELETE /v1/verifiers/{id}` | role `project_admin` and above |
| Go | `datasets.Mount(r, Config) error` | needs `ObjectStore`, `Catalog`, `Verifiers`, `Usage`; `Repo`, `Auditor`, `MaxRows`, `DefaultRows`, `DownloadTTL` are optional |
| Go | `datasets.NewConfig(deps, db, ref) Config` | Postgres stores with a `*db.DB`, in-memory stores with nil |
| Go | `routeDeps.Datasets` in `cmd/qa-api/routes.go` | nil leaves all nine routes unmounted |

A `verifier` view is `{id, name, path, manifest, fingerprint, approved}` where `manifest` is `common.VerifierManifest` carrying the same `fingerprint` and `approved`. Errors are `{"code","message"}`; the codes this API adds are `too_many_rows`, `invalid_schema`, `invalid_manifest` and `repo_unavailable` (all 422).

## Data

| Table | Use |
|---|---|
| `qa_datasets` | one row per dataset version, written by the engine; listed by project |
| `qa_custom_verifiers` | one row per `(project, name)`; `approved` and `fingerprint` as in W-031 |
| `qa_run_cases` | read only: a row with `skill_key = 'custom-verifier'` and `asset_id` = the verifier id, in a run of the project, blocks the delete |
| `qa_audit` | `verifier.approved`, `verifier.deleted` |

No migration. Every query runs through `db.WithTenant` with the caller's claims, so row level security applies, and a row of another project or tenant is a `404 not_found`.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `datasets.maxRows` | 100000 | project | no |
| `datasets.defaultRows` | 200 | project | no |

`Config.MaxRows` and `Config.DefaultRows` carry the two values; `pkg/common.DatasetsConfig` has no `maxRows` field yet, so the composition root supplies it until the config type grows one.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Bad schema or rows above the limit | `422`, nothing is stored | `invalid_schema` with the field path, or `too_many_rows` with the table |
| Two writers race for one version | the engine retries; a lost race that keeps losing is `409 conflict` | retry the request |
| Object store down | `500 internal` | `handler_error` in the log |
| No repository connector for the project | `422 repo_unavailable` | configure a connector (`/v1/connectors`) |
| Manifest missing in the repo | `404 not_found` | check the path and the ref |
| Folder over 200 files or 5 MiB | `422 invalid_manifest` | trim the verifier folder |
| Audit write fails after an approval | the approval stands, `verifier_audit_failed` is logged | investigate `qa_audit` |

## Observability

Request logs carry `service`, `module`, `req_id`, `tenant_id` and `project_id`. Failures log `handler_error`; a failed audit write logs `verifier_audit_failed`. Rows, artifact bytes and tokens are never logged.

## Run and test locally

```bash
go test ./cmd/qa-api/... -run 'Datasets|Verifiers'
make compose-up && make schema
go test -tags integration ./cmd/qa-api/handlers/datasets/...
```

The integration tests run the stores and the whole dataset flow on the compose Postgres through `dbtest`.
