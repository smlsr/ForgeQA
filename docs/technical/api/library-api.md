---
title: Library API
ticket: A-006
audience: technical
related: [W-027, P-008, P-018, P-014, A-005]
updated: 2026-10-07
---
# Library API

`cmd/qa-api/handlers/library` serves the approved test library over HTTP: list and filter assets, read one asset with its provenance, search by acceptance-criterion text (Q4: can we reuse a prior asset for this AC?), approve, retire or reinstate an asset, and read its version history. It is a thin layer over the engine in `pkg/lib/library` (W-027); the engine owns ranking, approval rules, audit rows and the `com.forgeqa.asset.approved` event. The handlers never scan `qa_inventory_files`; that is `/v1/inventory`.

## How it works

Every route sits in the `/v1` auth group (`Bearer`, `Project`, `Require`, `Idempotency`). `Project` resolves `X-Forge-Project`; a project of another tenant is a 404 before any handler runs. An asset id of another project, or an unknown id, is the same 404 `not_found`.

```mermaid
sequenceDiagram
  participant C as caller
  participant M as auth middleware
  participant H as library handlers
  participant S as library.Store
  participant E as library engine
  C->>M: POST /v1/library/{id}/approve (X-Forge-Project)
  M->>M: project of caller's tenant? role approver or above?
  M->>H: request with project and claims
  H->>S: Get(id)
  S-->>H: record (404 when missing or other project)
  H->>E: Approve / Retire / Reinstate(id, subject, reason)
  E->>E: audit row, save, publish asset.approved
  E-->>H: asset
  H-->>C: 200 item
```

- **List.** `GET /v1/library` reads `Store.List(project)`, filters, orders by path then name and pages with an opaque cursor (the last path and name). Without `status`, retired assets are hidden; `status=retired` lists them. `ac` matches `provenance.acIds` (case-insensitive); an asset with no criteria never matches. `area` matches an asset whose path starts with the slug or holds it as a path segment. An empty result is `200 {"items":[],"nextCursor":null}`.
- **Detail.** `GET /v1/library/{id}` returns the item plus `origin`, `fingerprint`, `objectKey` and `versions` (oldest first). `GET /v1/library/{id}/versions` returns only the versions.
- **Search.** `POST /v1/library/search` takes `{acText, areas[], skillKey?}` and returns `{items, method}`. Items are ordered by `score` descending; `method` is `embedding` (the `qa-embed` model through `models.Embed`) or `trigram` when the embedder is missing or fails. `matchedOn` lists `acText` when the criterion text overlaps the asset or the score is above 0, plus `area` and `skill` for the filters given. Retired assets are not searched. At most 20 items return. Without `acText` nothing is ranked: the filtered assets return approved first, then by path, with score 0 and `method: "none"`.
- **Approve.** `POST /v1/library/{id}/approve {approval, reason}` maps `approved` to `Approve`, `retired` to `Retire` (a reason is required, else 422) and `candidate` to `Reinstate` (only from retired). The same state again is a quiet 200. Approving a retired asset, or returning an approved one to candidate, is 409. The actor is the token subject.

## Interfaces

| Kind | Name | Roles | Notes |
|---|---|---|---|
| HTTP | `GET /v1/library` | viewer and above | filters `area`, `skill`, `ac`, `status`, `kind`; `limit`, `cursor` |
| HTTP | `GET /v1/library/{id}` | viewer and above | provenance and versions |
| HTTP | `POST /v1/library/search` | viewer and above | read-only; `acText` optional |
| HTTP | `POST /v1/library/{id}/approve` | approver, project_admin and above | audited; publishes `com.forgeqa.asset.approved` |
| HTTP | `GET /v1/library/{id}/versions` | viewer and above | oldest first |
| Go | `library.Mount(r, library.Backend{Store, Engine})` | | mounts nothing without both; `Store` is a `library.Store`, `Engine` a `*library.Library` |

Item shape: `id`, `skillKey`, `kind`, `path`, `name`, `approval`, `reusable`, `stats`, `provenance{runId, ticketRef, stepsRev, acIds}`, `latestVersion`. Rules live in `pkg/lib/auth/routes.go`; paths and schemas in `api/openapi/forge-qa.yaml`.

## Data

Reads `qa_test_assets` and `qa_test_asset_versions` through `library.Store`; writes through the engine only (an approval changes `approval`, `reusable`, `retired`) and appends a `qa_audit` row per decision. No migration. The seeded `p-hos` asset of P-014 (`gotest-unit`, approved, empty provenance) lists with `provenance: {acIds: []}`.

## Configuration

None. The thresholds of automatic approval (`library.autoApproveAfterPasses`, `library.retireAfterFails`) belong to the engine; see `docs/technical/contracts/CONFIG-KEYS.md`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Unknown id, or asset of another project | 404 `not_found`, identical for both | `auth.denied` is not logged; the request log shows 404 |
| Body is not JSON, `approval` is not a declared value, bad `limit` or `cursor` | 400 `bad_request` | message names the field |
| Retire or reinstate without a reason | 422 `unprocessable` | message names the field |
| Approve a retired asset; approved to candidate | 409 `conflict` | message says reinstate first |
| Embedding model missing, errors or returns bad shapes | search ranks by trigram, `method: "trigram"` | no error |
| Audit write fails | nothing is saved, 500 | `handler_error` |
| `asset.approved` cannot be published | the decision is stored, 500 | `handler_error`; the caller retries and gets the quiet 200 |

## Observability

Request logs carry `service`, `module`, `req_id`, `tenant_id` and `project_id`. A decision logs `library_asset_decided` with `asset_id`, `from` and `to`. Reasons, prompts and asset bytes are never logged. Spans come from the router's OpenTelemetry middleware.

## Run and test locally

```bash
go test ./cmd/qa-api/... -run Library
```

The tests mount the routes behind the real `Bearer`, `Project` and `Require` middleware with the fixture tokens (`tok-t1-qa`, `tok-t1-viewer`, `tok-t1-approver`, `tok-t2-qa`) and a `library.MemStore` engine with a fixed-vector mock embedder. `qa-api` mounts the routes once `routeDeps.Library` is set; a Postgres `library.Store` and the `routerOptions` plumbing are follow-ups outside this ticket.
