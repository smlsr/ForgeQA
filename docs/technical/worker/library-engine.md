---
title: Library engine
ticket: W-027
audience: technical
related: [P-007, P-018, W-012]
updated: 2026-10-07
---
# Library engine

`pkg/lib/library` is the approved test library. Every test, template, WAV, k6 script, dataset, verifier and voice scenario a run authors is registered here with a fingerprint and its provenance, so S05 can reuse it instead of authoring it again. The engine also keeps the statistics that make reuse measurable: it approves an asset that keeps passing, retires one that keeps failing, and ranks assets against an acceptance criterion with the `qa-embed` model.

Stages S08 and S11 call `Register`, S10 and S11 call `RecordResult` for reused assets, S05 calls `ForReuse`, and the library API (A-006) calls `Approve`, `Retire`, `Reinstate`, `Search` and `Versions`. Other code reaches it through `ports.Library` (`Library.Port()`).

Inventory is not the library. `qa_inventory_files` lists every test file on disk; the library is the curated, fingerprinted subset with provenance (STRATEGIES.md, approved test library).

## How it works

```mermaid
flowchart TD
  S08["S08 / S11 author an asset"] -->|Register| fp["fingerprint = sha256(normalized content)"]
  fp --> find{"asset with this project, path, name?"}
  find -->|no| v1["insert candidate, version 1, origin run"]
  find -->|"yes, same fingerprint"| same["return stored asset, nothing written"]
  find -->|"yes, new fingerprint"| vn["version n+1 supersedes n, back to candidate, stats cleared"]
  v1 --> ev1["publish asset.registered"]
  vn --> ev1
  S10["S10 / S11 run a reused asset"] -->|RecordResult| stats["uses, passes, fails, flakes, lastUsedAt"]
  stats --> up{"clean passes in a row ≥ autoApproveAfterPasses?"}
  up -->|yes, candidate| appr["approved + asset.approved, actor system"]
  stats --> down{"failures in a row ≥ retireAfterFails?"}
  down -->|yes| ret["retired, reusable false + asset.approved, actor system"]
  ret --> flaky{"any failure of the run flaky?"}
  flaky -->|yes| mem["Memory.Propose known_flakes"]
  S05["S05"] -->|ForReuse| rank["filter, embed, rank: approved first, then candidates flagged"]
```

### Register

`Register(ctx, run, asset)` validates the asset (project, a declared kind, skill key, path, name, and content or an object key), fingerprints it, and upserts by `(project, path, name)`, the unique key of `qa_test_assets`.

| Case | Result |
|---|---|
| New identity | Row with `approval=candidate`, `origin=run`, `reusable=true`, provenance `{runId, ticketRef, stepsRev, acIds}`, zeroed stats; version 1 in `qa_test_asset_versions`; `asset.registered` |
| Same fingerprint | The stored asset is returned. No version, no event, provenance untouched |
| New fingerprint | Version n+1 whose `supersedes` is the id of version n; the asset returns to `candidate` and its stats and streaks are cleared, because the new content has passed nothing yet; `asset.registered` |

The fingerprint (`library.Fingerprint`, shared with verifiers and datasets) is the sha256, in hex, of the normalized content. Text is normalized: byte order mark dropped, CRLF and CR to LF, trailing whitespace cut from each line, leading and trailing blank lines removed. Indentation and inner blank lines are meaningful and are kept. Binary content (a NUL byte, invalid UTF-8, or kind `wav`) is hashed raw (`library.FingerprintRaw`). An asset given only an `objectKey` is read from the object store (`Deps.Objects`) and fingerprinted the same way.

The search document of an asset (name, the texts of the criteria it proves, the first 2 KB of normalized text) is stored with it, so `Search` never reads the repository or the object store.

### RecordResult

`RecordResult(ctx, assetID, status, flaky)` takes a `common.TestStatus`. `pass` adds a use and a pass; `fail` and `error` add a use and a fail; `skipped` changes nothing. `flaky` adds a flake to any of them and stamps `lastUsedAt`.

- **Auto-approve.** A candidate becomes `approved` once `library.autoApproveAfterPasses` (default 2) passes in a row were not flaky. A flaky pass or a failure restarts the count, so a test that needed a retry never approves itself.
- **Retire.** An asset that is not retired becomes `retired` (`reusable=false`, `retired=true`) once `library.retireAfterFails` (default 3) results in a row failed. A pass breaks the run. When any failure of that run was classified flaky, the engine also calls `Memory.Propose` with a `known_flakes` entry (status `proposed`, confidence 0.6, source `run_learning`), which a person confirms.
- Both transitions publish `asset.approved` with actor `system` and a `reason`.

Thresholds come from `ports.ConfigReader` (`library.*`); a missing or zero value takes the default.

### Human decisions

`Approve`, `Retire` and `Reinstate` are the console actions of A-006.

| Call | From | To | Notes |
|---|---|---|---|
| `Approve` | candidate | approved | Approved: unchanged and silent. Retired: `ports.ErrInvalidState`, reinstate first |
| `Retire` | candidate, approved | retired | Needs a reason. Retired: unchanged and silent |
| `Reinstate` | retired | candidate | Needs a reason. Streaks cleared, so the asset earns approval again. Any other state: `ErrInvalidState` |

Each change writes an audit row first (`library.asset.approve`, `.retire`, `.reinstate` with `{assetId, from, to, reason}`), then saves the asset, then publishes `asset.approved` with the person as actor. An audit failure stops the call before anything is stored. An actor is required. The bus masks e-mail addresses, so callers pass the user id as actor.

### Search and ForReuse

```mermaid
flowchart LR
  q["acText"] --> emb{"qa-embed answers with equal-size vectors?"}
  emb -->|yes| cos["score = cosine(query, document)"]
  emb -->|"no: error, none configured, mismatch"| tri["score = share of query trigrams the document holds"]
  cos --> order["order by score, then asset id"]
  tri --> order
```

`Search(ctx, project, Query{ACText, Areas, SkillKey, Kinds, Status, Limit})` filters first. `Areas` match an asset whose path starts with the slug or holds it as a path segment. With no `Status` retired assets are hidden. It then ranks by similarity of `ACText` to the search document. Each `Match` carries `Score` (0 to 1), `MatchedOn`, `Method` and `Candidate`.

- `MatchedOn` lists `name`, `path`, `provenance.acText` and `content` when that part shares a significant word (stop words dropped, plural and past-tense endings stemmed) with the query. When the score comes only from the embedding it is `["semantic"]`.
- Document vectors are cached in the process by asset id and content hash, so a repeated search embeds only the query.
- Without `ACText` nothing is ranked: approved first, then by path and name, `Method` is `none`.

`ForReuse(ctx, project, areas, skillKey, acText)` is Search for S05. It never returns retired or non-reusable assets, returns approved assets first and then candidates (`Candidate=true`), each group ranked by score, at most 10.

## Interfaces

| Item | Purpose |
|---|---|
| `library.New(Deps, Options)` | Engine. Required: `Store`, `Bus`, `Memory`, `Audit`. Optional: `Models` (without it, trigram only), `Config` (defaults 2 and 3), `Objects` |
| `Register`, `RecordResult` | Write path for S08, S10, S11 |
| `Approve`, `Retire`, `Reinstate`, `Versions` | A-006 |
| `Search`, `ForReuse` | Read path |
| `Port()` | `ports.Library`: `Register` takes a precomputed fingerprint, `RecordResult` a pass flag, `ForReuse` returns approved assets only, `Search` matches name, path and provenance text |
| `Store` | `Find`, `Get`, `List`, `Save(record, version)`, `Versions`. `MemStore` is the in-memory implementation |
| `Auditor` | One `qa_audit` row per human decision |
| `Fingerprint`, `FingerprintRaw` | Shared hashing helpers |

Errors wrap the shared sentinels: `ports.ErrInvalid` (bad input), `ErrNotFound` (unknown asset), `ErrInvalidState` (approve a retired asset, reinstate a live one). When the state is stored but `asset.registered`, `asset.approved` or the memory proposal fails, the call returns its result together with the error.

## Data

Writes `qa_test_assets` and `qa_test_asset_versions` (migrations 001 and 004; no new migration) and `qa_audit`. The row holds what the schema defines: `fingerprint`, `origin`, `approval`, `provenance`, `stats`, `kind`, `object_key`, `reusable`, `retired`. `Record` adds the state the engine needs and the schema has no column for: the streaks (`CleanPasses`, `Fails`, `FlakyFail`) and the search document (`ACTexts`, `Excerpt`). A database `Store` keeps them in the `stats` and `provenance` JSONB columns under their own keys, which `common.AssetStats` and `common.AssetProvenance` ignore, so no API schema changes.

Events (catalog in `docs/technical/contracts/BUS_EVENTS.md`, no change): `asset.registered {assetId, projectId, skillKey, approval, kind, version, fingerprint, runId}` and `asset.approved {assetId, projectId, approval, actor, reason}`.

## Config keys

`library.autoApproveAfterPasses` (2) and `library.retireAfterFails` (3), both existing. No new keys.

## Failure modes

| Failure | Result |
|---|---|
| Missing project, kind, skill, path, name or body | `ports.ErrInvalid`, nothing stored or published |
| Object key not in the store | The store's error (`ErrNotFound`), nothing stored |
| `qa-embed` fails or returns vectors of unequal size | Trigram ranking, `Method` says so; a cancelled context is returned |
| Config cannot be read | Returned; no result is recorded |
| Audit write fails | Returned before the asset is saved |
| Bus or memory fails after the save | State kept; result and error returned together, so the caller can retry the publish |

The engine serializes its own read-modify-write cycles. A `Store` shared by several processes must make `Save` atomic and should lock the row on `Get` inside the caller's transaction.

## Observability

The engine logs nothing itself and never puts content in an event or an audit row. The audit trail is `qa_audit`, the version history is `qa_test_asset_versions`, and every automatic decision is an `asset.approved` event with its reason.

## How to run the tests

```bash
go test ./pkg/lib/library/...
```

Tests are named `TestLibrary_AC<n>_*` for the five acceptance criteria; `TestLibrary_Decisions_*` cover Approve, Retire and Reinstate. The tests use a bag-of-words embedder (`helpers_test.go`) because the shared `fakes.Models` derives vectors from a hash, which carries no meaning to rank by. `TestLibrary_AC5_portConformance` runs `portstest.LibrarySuite` against `Library.Port()`.
