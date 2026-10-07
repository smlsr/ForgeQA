---
title: Datasets and custom verifiers API
ticket: A-022
audience: technical
related: [W-028, W-031, P-008, P-018]
updated: 2026-10-07
---
# Datasets and custom verifiers API

Synthetic datasets and project-authored verifier tools are test assets that people manage by hand: they generate, version, download and inspect datasets, and they register and approve verifier manifests so the agent can reuse them. This is the HTTP layer for both, in `cmd/qa-api/handlers/datasets`. It sits over the dataset engine ([synthetic datasets engine](../worker/synthetic-datasets-engine.md)) and the verifier runner ([custom verifier tools](../worker/custom-verifier-tools.md)); the engines generate, hash and run, the API only validates requests, stores rows and applies human decisions.

## How it works

```mermaid
flowchart LR
  c["console / CLI"] -->|"Bearer + X-Forge-Project"| mw["Bearer, Project, Require, Idempotency"]
  mw --> h["handlers/datasets"]
  h -->|"Generate, Regenerate, Versions"| eng["pkg/lib/datasets engine"]
  eng -->|"qa/{tenant}/{project}/datasets/{name}/v{N}/"| os[("object store")]
  eng -->|"rows"| cat[("qa_datasets")]
  h -->|"GetFile, ListFiles"| scm["Scm port (repository)"]
  h -->|"Upsert, Approve, Delete"| ver[("qa_custom_verifiers")]
  h -->|"verifier.approved, verifier.deleted"| aud[("qa_audit")]
```

Every route is project scoped (`Project: true` in `auth.Routes`). The middleware resolves `X-Forge-Project`, answers 404 `not_found` for a project of another tenant and 403 `forbidden` for a project the token does not grant, then checks the role. Handlers look every id up with the project, so a dataset or verifier of another project is the same 404 as an unknown id. Tenant and project in a body are ignored.

### Generating a dataset

```mermaid
sequenceDiagram
  participant C as caller
  participant H as POST /v1/datasets
  participant E as engine
  C->>H: name, schema, seed, rows
  H->>H: apply rows override and default rows
  alt a table is above datasets.maxRows
    H-->>C: 422 too_many_rows
  end
  H->>E: Validate(schema)
  alt schema refused
    E-->>H: issues with field paths
    H-->>C: 422 invalid_schema
  end
  H->>E: Generate(schema, seed)
  Note over E: same schema and seed as a stored version: return that version
  E-->>H: version, fingerprint, object key
  H-->>C: 201 DatasetVersion
```

### Registering a verifier

`POST /v1/verifiers {path}` reads `tests/tools/<name>/verifier.json` from the repository through the Scm port at `ref` (default `main`). The path must have exactly that shape and the manifest name must equal the folder name. The manifest is converted to the registered form of `schemas/verifier-manifest.json` and validated against that schema. Two shapes are read:

- the shape `pkg/lib/verifiers` runs: `language` and `entry` (the command is derived), `inputs` and `outputs` as objects;
- the authoring shape of the examples: `command` as a list or a string, `inputs` as names or objects, `outputPath`, and `timeoutMs`, `timeoutSeconds` or `timeoutMinutes` (rounded up to whole minutes).

The fingerprint is `verifiers.Fingerprint` over the folder read through the port. It leaves out `out/`, the declared outputs, `.git`, `__pycache__` and `.pyc`, and it hashes `verifier.json` without `approved` and `fingerprint`, so it equals the value the runner computes from the sandbox workspace. A new verifier, or one whose fingerprint changed, is stored unapproved; registering an unchanged folder again keeps its approval and its id.

## Interfaces

| Method and path | Roles | Purpose |
|---|---|---|
| `GET /v1/datasets` | viewer and above | Every stored version of the project, ordered by name and version |
| `POST /v1/datasets` | qa and above | Generate, 201 |
| `GET /v1/datasets/{id}` | viewer and above | One version with its schema |
| `GET /v1/datasets/{id}/download` | viewer and above | 302 to a signed link of `data.json` |
| `POST /v1/datasets/{id}/regenerate` | qa and above | Next version with a new seed |
| `GET /v1/verifiers` | viewer and above | Registered verifiers, ordered by name |
| `POST /v1/verifiers` | qa and above | Register from the repository, 201 |
| `POST /v1/verifiers/{id}/approve` | approver and above | Approve, audit row |
| `DELETE /v1/verifiers/{id}` | project_admin and above | Delete, 204 |

Lists take `limit` (default 50, at most 500) and `cursor` and answer `{items, nextCursor}`.

### Datasets

`POST /v1/datasets` takes `{name?, schema, seed?, rows?}`.

- `schema` is the `pkg/lib/datasets` schema: `tables[]` with `columns[]` and optional `relations[]`. The `entities` descriptor of the example dataset files needs the OpenAPI components it points at and is not read here.
- `name` wins over the name inside the schema. `seed` defaults to 0.
- `rows` maps a table name to its row count and overrides the schema. An unknown table or a count below 1 is 422 `invalid_schema`. A table without a count gets `datasets.defaultRows` of the project (default 200).
- The same name, schema and seed return the stored version with the same id and fingerprint, again with 201.

A version has `id, name, version, seed, rowCounts, fingerprint, objectKey, createdAt`; the detail and the write responses add `schema`. `objectKey` is `qa/{tenant}/{project}/datasets/{name}/v{N}/data.json`. The same directory holds the CSV and SQL renderings and `manifest.json`.

`POST /v1/datasets/{id}/regenerate` takes an optional `{seed}`. It stores the schema of the latest version of that name with the seed as the next version and answers 201; without a seed it uses the latest seed plus one. A seed that was generated before returns that version with 200. Earlier versions stay downloadable.

`GET /v1/datasets/{id}/download` answers 404 when the object is gone and otherwise 302 with `Location` set to a link that lives 15 minutes.

### Verifiers

A verifier has `id, name, path, manifest, fingerprint, approved`. `manifest` is the registered form: `name, description, command, timeoutMinutes, inputs[], outputs[], assertions[], fingerprint, approved`.

`POST /v1/verifiers/{id}/approve` marks the verifier approved. The first approval writes one `qa_audit` row (`verifier.approved`, actor, project, and `verifierId`, `name`, `fingerprint` in the payload); approving an approved verifier answers 200 and writes nothing. `DELETE` answers 409 `conflict` while a run case of the project references the verifier, and writes a `verifier.deleted` audit row otherwise.

## Data

| Table | Use |
|---|---|
| `qa_datasets` | One row per dataset version; unique on project, name and version |
| `qa_custom_verifiers` | One row per verifier name per project; `manifest` is validated against `verifier-manifest` on write |
| `qa_audit` | Approvals and deletes |
| `qa_run_cases` | Read for the delete guard: `skill_key = custom-verifier` and `asset_id` equal to the verifier id or name |

Dataset files live in the object store; see [synthetic datasets engine](../worker/synthetic-datasets-engine.md).

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `datasets.defaultRows` | 200 | project | no |
| `datasets.maxRows` | 100000 | process, the most rows of one table | no |

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Schema refused by the generator | 422 `invalid_schema`; the message lists `field: reason (code)` for every issue | `orders.status: ... (unknown_generator)` |
| A table above `datasets.maxRows` | 422 `too_many_rows` before anything is generated | the table and both numbers |
| Path not `tests/tools/<name>/verifier.json` | 422 `invalid_path` | |
| No file at the path and ref | 422 `manifest_not_found` | |
| Manifest invalid, or name not the folder name | 422 `invalid_manifest` | the reason |
| Repository or object store unreachable | 500 `internal`; the cause is logged, never returned; nothing is stored | `handler_error` in the log |
| Two writers take the same version number | the catalog row claims the version first; the loser retries up to three times, then 409 | |
| Audit write fails after an approval | the approval stands; `audit_record_failed` is logged at error level | |

## Observability

Request logs carry `req_id`, `tenant_id` and `project_id`. This area adds `verifier_registered` (info, with `verifier` and `approved`) and `audit_record_failed`. Dataset and verifier bytes, manifests and tokens are never logged.

## Run and test locally

```bash
go test ./cmd/qa-api/... -run 'Datasets|Verifiers'
```

The handlers are mounted by `registerRoutes` in `cmd/qa-api/routes.go` from `routeDeps.Datasets`. A route group whose dependencies are nil is not mounted, so a process without an object store or a repository connector answers 404 for it. The tests with the `integration` tag run the Postgres stores against the compose database:

```bash
go test -tags integration ./cmd/qa-api/handlers/datasets/...
```
