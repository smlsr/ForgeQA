---
title: Library API
ticket: A-006
audience: technical
related: [W-027, P-008, P-018]
updated: 2026-10-07
---
# Library API

The library API is how people and the console read the approved test library, ask whether an existing asset already proves an acceptance criterion (question Q4), decide whether an asset may be reused, and inspect where it came from. It is a thin HTTP layer in `cmd/qa-api/handlers/library` over the engine in `pkg/lib/library` ([library engine](../worker/library-engine.md)). The engine registers, versions, counts and ranks; the API only reads and applies human decisions.

The library is not the inventory. These routes never scan `qa_inventory_files`; that is `/v1/inventory`.

## How it works

```mermaid
flowchart LR
  c["console / CLI"] -->|"Bearer + X-Forge-Project"| mw["Bearer, Project, Require"]
  mw --> h["handlers/library"]
  h -->|"Get, List, Versions"| st[("library.Store: qa_test_assets, qa_test_asset_versions")]
  h -->|"Search, Approve, Retire, Reinstate"| eng["pkg/lib/library engine"]
  eng -->|"embed qa-embed, else trigram"| rank["ranked matches"]
  eng -->|"audit row, save"| st
  eng -->|"asset.approved"| bus{{"qa-bus"}}
```

Every route is project scoped (`Project: true` in `auth.Routes`): the middleware resolves `X-Forge-Project`, answers 404 `not_found` for a project of another tenant and 403 `forbidden` for a project the token does not grant, then checks the role. A handler additionally compares the asset's project with the request's project and answers the same 404 for an asset of another project, so an id never reveals that an asset exists elsewhere. A project or tenant in a request body is ignored.

## Interfaces

| Method and path | Roles | Purpose |
|---|---|---|
| `GET /v1/library` | viewer and above | List assets, filtered and paginated |
| `GET /v1/library/{id}` | viewer and above | One asset with full provenance and its versions |
| `POST /v1/library/search` | viewer and above | Rank assets against an acceptance criterion |
| `POST /v1/library/{id}/approve` | approver, project_admin, tenant_admin, platform_admin | Approve, retire or reinstate an asset |
| `GET /v1/library/{id}/versions` | viewer and above | Version history, oldest first |

### Item

Returned by the list, the search and the decision.

| Field | Meaning |
|---|---|
| `id`, `skillKey`, `kind`, `path`, `name`, `origin` | Identity of the asset |
| `approval` | `candidate`, `approved` or `retired` |
| `reusable` | `true` when S05 may reuse it (false once retired) |
| `stats` | `{uses, passes, fails, flakes, lastUsedAt}` |
| `provenance` | `{runId, ticketRef, stepsRev, acIds}`; always an object, `acIds` always an array |
| `latestVersion` | Number of the current version |

`GET /v1/library/{id}` adds `provenance.fingerprint` (sha256 of the normalized content) and `versions[]` (`{id, version, fingerprint, supersedes, createdAt}`).

### List

`GET /v1/library` takes `skill`, `area`, `kind`, `status` and `ac`, plus `limit` (default 50, at most 500) and `cursor`.

- `area` matches an asset whose path starts with the slug or holds it as a path segment (assets have no area column).
- `status` is `candidate`, `approved` or `retired`. Without it, retired assets are hidden.
- `ac` keeps the assets whose `provenance.acIds` contain the value. A filter that matches nothing is not an error: `200 {"items":[],"nextCursor":null}`.
- Order: approved first, then by path and name. The cursor is opaque; a cursor or filter value the API does not recognize is 400 `bad_request`.

### Search

`POST /v1/library/search` with `{"acText": "...", "areas": ["services/orders"], "skillKey": "gotest-unit", "limit": 20}`. `acText` is required (422 otherwise); `limit` is 1 to 100.

The engine embeds the text with the `qa-embed` logical model and ranks by cosine similarity. When the model is missing, fails or answers vectors of unequal size, it ranks by trigram similarity instead. Each result is an item plus:

| Field | Meaning |
|---|---|
| `score` | Similarity from 0 to 1; items are ordered by it, highest first |
| `matchedOn` | The request inputs the asset satisfied: `acText` (the text overlapped the asset, score above 0), `area` and `skill` (a filter was given, and every returned asset passed it) |
| `method` | `embedding` or `trigram`, so a caller can tell how the score was computed |

### Decide

`POST /v1/library/{id}/approve` with `{"approval": "approved" | "retired" | "candidate", "reason": "..."}`.

| `approval` | Engine call | Allowed from | Reason |
|---|---|---|---|
| `approved` | `Approve` | candidate (approved is a no-op) | optional |
| `retired` | `Retire` | candidate, approved | required |
| `candidate` | `Reinstate` | retired | required |

The actor is the token's `subject`. The engine writes the audit row first (`library.asset.approve`, `.retire`, `.reinstate`), saves, then publishes `com.forgeqa.asset.approved`. Answers: 200 with the updated item; 404 unknown asset or other project; 409 `conflict` for a transition the state forbids (approving a retired asset, reinstating a live one); 422 `unprocessable` for an unknown `approval` or a missing reason. A refused decision writes no audit row and no event. If the event cannot be published after the decision was stored and audited, the API still answers 200 with the stored state and logs `library_asset_event_publish_failed`.

## Data

Reads and writes `qa_test_assets` and `qa_test_asset_versions` through `library.Store`, and writes `qa_audit` through the engine's `Auditor`. No migration, no new config key. The seed (P-014) provides one approved `gotest-unit` asset for `p-hos` (`ta-p-hos-gotest-unit-1`), so the list works before the worker registers anything.

## Failure modes

| Failure | Response |
|---|---|
| No token, bad token | 401 `unauthorized` |
| Token of another tenant, unknown project, asset of another project, unknown asset | 404 `not_found`, message names nothing |
| Role too low (a viewer or qa user deciding) | 403 `forbidden`, audited by the middleware |
| No `X-Forge-Project` | 400 `bad_request` |
| Bad cursor, `limit`, `status`, `kind`, malformed or unknown-field body | 400 `bad_request` |
| Missing `acText`, bad `limit`, bad `approval`, missing reason | 422 `unprocessable` |
| Forbidden state transition | 409 `conflict` |
| Store or engine failure | 500 `internal`, logged, body generic |

## Observability

Requests are logged by the shared request logger with `req_id`, `tenant_id` and `project_id`. Denials are `auth.denied` lines. Decisions are in `qa_audit` and on the bus as `asset.approved`. No asset content, prompt or token is logged.

## Wiring

`routeDeps.Library` in `cmd/qa-api/routes.go` takes the `Store` and the `Engine`; with either missing the routes are not mounted. The process that builds the router supplies a database-backed `library.Store` (not part of this ticket) and a `library.Library` engine whose `Bus` is the `qa-api` publisher. Route rules live in `pkg/lib/auth/routes.go`.

## How to run the tests

```bash
go test ./cmd/qa-api/... -run Library
```

Tests are named `TestLibrary_AC<n>_*`. They mount the real handlers behind the real auth chain and the live route table, over the engine on an in-memory store, with the stub tokens of `fixtures/data/tokens.json` and a mock embedder that answers fixed vectors.
