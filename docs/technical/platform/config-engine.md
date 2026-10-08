---
title: Config engine
ticket: P-015
audience: technical
related: [P-007, P-008, P-010, P-018, C-006]
updated: 2026-10-07
---
# Config engine

`pkg/lib/config` is the one place a stage reads project configuration from. The run store is the primary source: every change is a row of `qa_config_revisions` with an actor and a diff, and can be rolled back. Files under `.forge/qa/` in the repository are optional. `Effective` returns one merged document per kind and, for every key, the layer it came from, so the console can show where a value is set.

A **kind** is one document: `qa` (project config, schema `schemas/project-config.json`), `thresholds` (`schemas/thresholds.json`), `environments`, `areas`, `template`, `voice`, `strategy` and `memory` (hand-written schemas in `schemas/config/`). In the repository each kind is `.forge/qa/<kind>.yaml`; `examples/.forge/qa/` ships one valid file per kind.

## How it works

```mermaid
flowchart TD
  put["PUT /v1/config/{kind}"] --> val{"defaults + body valid against the kind's schema?"}
  val -->|no| e422["422 with JSON pointers, nothing written"]
  val -->|yes| same{"body equals the latest revision?"}
  same -->|yes| cur["200 created=false, current revision"]
  same -->|no| ins[("INSERT qa_config_revisions<br/>+ qa_projects.settings snapshot (kind qa)")]
  ins --> ev["com.forgeqa.config.revised"]
  ev --> inv["Loader.Invalidate(project)"]
  get["Effective(project)"] --> d["1. built-in defaults"]
  d --> r["2. repo .forge/qa/*.yaml<br/>only when configSync = repo_file or both"]
  r --> s["3. latest revision per kind (store wins)"]
  s --> out["documents + source per key + warnings"]
```

**Merge.** Layers are applied from the lowest: defaults, repository file, latest revision. Objects merge key by key; scalars and arrays replace as a whole. The source of a key is the last layer that set it: `default`, `repo` or `revision:<id>`. Source keys are `<kind>.<dotted path>`, for example `thresholds.coverageChangedPct`. `configSync` itself is read from defaults plus the latest `qa` revision only, so the store decides whether the repository counts.

**A revision stores only the keys the caller set.** `PUT /v1/config/thresholds {"coverageChangedPct": 85}` validates `defaults ⊕ body` (thresholds requires every key, so the defaults fill the rest), then stores the body as sent. Keys the body did not set keep showing `source=default`. A later PUT replaces the previous revision's body, it does not add to it; to keep an earlier key, send it again. An identical body (same canonical JSON as the latest revision) writes nothing and returns that revision.

**Diff.** `Diff(a, b)` compares two effective documents key by key and lists `{path, op, from, to}` with `op` `add`, `remove` or `replace`; `path` is a JSON pointer. Arrays and scalars are replaced as a whole. A revision's diff is against the previous revision of the same kind, or against the defaults for the first one: the first `thresholds` revision above shows `/coverageChangedPct` replace `80` → `85`. There is no JSON-patch dependency; the 40 lines in `docs.go` are enough for this shape.

**Rollback.** `POST /v1/config/revisions/{id}/rollback` writes a new revision with the target's body. Nothing is deleted. The table has no column for the target, so `actor` is stored as `<subject>|rollback:<id>` and read back as `actor` and `rollbackOf`. Rolling back to the revision that is already current is a no-op.

**Drift.** With both a repository file and a revision, a key set in both to different values is *drift*: the store wins, and `Effective` adds a warning `config_drift` with the dotted keys (`thresholds.retries`). A key only the repository sets takes the repository value (`source=repo`). A repository file that does not pass its schema is ignored and named in a `repo_file_invalid` warning; an unreachable repository gives `repo_unavailable` and the store and defaults are used. Neither fails the read.

**Repository reads** go through `ports.Scm.GetFile` at the default branch. `ScmRepo` keeps the parsed snapshot per project and reuses it while the head commit (`Repo.Head`) is unchanged.

**Sync.** `POST /v1/config/sync {"direction":"pull"}` imports each file under `.forge/qa/` as a revision through `Put` (same validation, same idempotency); an invalid file is skipped and returned in `skipped`. `{"direction":"push"}` writes the latest revision of every kind to `.forge/qa/<kind>.yaml` (YAML from the stored body) on a new branch `forge-qa/config-<timestamp>` and opens a pull request through `ports.Scm.OpenPR`. `GitWriter` clones with `ports.Git`, stages only paths under `.forge/qa/` and refuses any other path with `ErrInvalid` before it touches the network. No change on the base branch means no pull request.

**Worker read path.** `Loader.Load(ctx, projectID)` returns `Effective` cached for 30 s. `Loader.Subscribe` registers a `com.forgeqa.config.revised` handler that drops the project named in the event, so a write is visible at once to every process that subscribes and within 30 s to those that do not. `config.Reader{From: …}` implements `ports.ConfigReader` (qa document, keys without the `qa.` prefix) over an `Engine` or, through `LoaderSource`, a `Loader`.

**qa_projects.settings.** Every `qa` revision also replaces `qa_projects.settings` with the merged `defaults ⊕ revision` document, in the same transaction, for readers that want one row. It excludes the repository layer, which changes without a revision.

## Interfaces

Go, `package config`:

| Symbol | Purpose |
|---|---|
| `New(Options{Store, Repo, Writer, Bus, Clock, Logger})` | `Store` is required; the rest are optional |
| `Engine.Effective(ctx, project) (Config, Sources, error)` | merged documents, per-key sources, warnings |
| `Engine.EffectiveKind`, `Put`, `Rollback`, `Revisions`, `Sync` | the operations behind the routes; the write routes call `PutWithView` and `RollbackWithView`, which read the effective view under the write lock so the response describes the revision that request wrote |
| `Config.QA()`, `Config.Thresholds()` | typed `common.ProjectConfig` and `common.Thresholds` |
| `Validate(kind, body)`, `Defaults(kind)`, `ParseKind`, `Kinds` | schemas and built-in defaults (`defaults/*.json`) |
| `Diff(a, b)`, `ParseYAML`, `ToYAML` | helpers |
| `Store` (`MemoryStore`, `DBStore`), `RepoSource` (`ScmRepo`), `RepoWriter` (`GitWriter`) | the three seams |
| `Loader`, `Reader`, `LoaderSource` | worker cache and `ports.ConfigReader` |
| `ErrInvalid`, `ErrNotFound`, `ErrNoRepo`, `*ValidationError` | errors; the last carries `Violations{Pointer, Message}` and never a value |

HTTP (`cmd/qa-api/handlers/config`, project from `X-Forge-Project`, actor from the token subject):

| Route | Roles | Behaviour |
|---|---|---|
| `GET /v1/config` | viewer and above | `{config:{<kind>:doc}, sources:{"<kind>.<key>":layer}, revisions:{<kind>:id}, warnings:[], repoCommit?}` |
| `GET /v1/config/{kind}` | viewer and above | `{kind, config, sources (keys without the kind), revisionId?, warnings}`; unknown kind 404 |
| `PUT /v1/config/{kind}` | project_admin and above | body is the document; 201 with `created:true` and the `revision` (with `diff`), 200 `created:false` for an identical body, 422 with `/json/pointer: reason` lines, 413 over 1 MiB |
| `GET /v1/config/revisions` | viewer and above | `?kind=&limit=&cursor=`; `{items:[{id, kind, body, actor, rollbackOf?, createdAt, diff}], nextCursor}` newest first |
| `POST /v1/config/revisions/{id}/rollback` | project_admin and above | new revision equal to `{id}`; 404 for an unknown id |
| `POST /v1/config/sync` | project_admin and above | `{direction: pull|push}`; 409 when the project has no repository |

The routes are mounted from `routeDeps.Config` (an `*config.Engine`) and answer 404 until the composition root builds it. The OpenAPI shapes are described here; `api/openapi/` is not changed by this ticket (see the plan's open questions).

## Data

Uses `qa_config_revisions` (migration 002; `kind`, `body`, `actor`, `created_at`) and `qa_projects.settings` (004), both under row level security through `WithSystem`. No migration of its own. Revisions are append-only.

## Config keys

No environment variables. The keys of the documents are listed in [`CONFIG-KEYS.md`](../contracts/CONFIG-KEYS.md); the defaults live in `pkg/lib/config/defaults/*.json`. The `template` default is the v3 template of `FORGEQA/jira/JIRA-TICKET-TEMPLATE.md` with `acIgnoreTags: [proposed, declined]`.

## Failure modes

| Situation | Result |
|---|---|
| body is not a JSON object, or unknown kind | `ErrInvalid` (PUT: 422; unknown kind in the path: 404) |
| body breaks the schema | `*ValidationError`, 422, no row, no event |
| unknown project or revision | `ErrNotFound`, 404 |
| repository unreachable or a file invalid | read succeeds without that layer, warning in the response |
| bus publish fails after the insert | logged `config_revised_not_published`; the revision stands, cached readers catch up within 30 s |
| two identical PUTs at once in one process | serialised by a mutex, one revision |
| sync without a repository | `ErrNoRepo`, 409 |

## Observability

Log lines carry `service=config`, `project_id` and `revision_id`; bodies are never logged. The event is `com.forgeqa.config.revised` with `projectId`, `revisionId`, `kind`, `actor`.

## How to run it

```sh
go test ./pkg/lib/config/... ./cmd/qa-api/...
# with the compose Postgres and db/migrations applied (make compose-up schema):
go test -tags integration ./pkg/lib/config/...
```
