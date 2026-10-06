---
title: FORGE-QA technical documentation
ticket: P-019
audience: technical
related: [P-001, P-002]
updated: 2026-10-06
---
# FORGE-QA technical documentation

How FORGE-QA works: the processes, the data they share, the contracts between them and how to run them. Written for an engineer on call and for the agents that build the product.

## Architecture overview

FORGE-QA is a small set of Go processes around one Postgres database. They talk through the Dapr `qa-bus` pub/sub component and share artifacts through an S3-API object store. People use the web console and the `forge-qa` command line; both call `qa-api`.

```mermaid
flowchart LR
  subgraph clients [Clients]
    console[Web console]
    cli[forge-qa CLI]
    ci[CI and PR checks]
  end
  subgraph processes [FORGE-QA processes]
    api[qa-api :8080]
    worker[qa-worker]
    poller[qa-poller]
  end
  subgraph stores [Shared services]
    pg[(Postgres)]
    bus{{Dapr qa-bus}}
    obj[(Object store)]
  end
  subgraph vendors [External systems]
    jira[Jira]
    git[Bitbucket, GitHub, GitLab]
  end
  console --> api
  cli --> api
  ci --> api
  api --> pg
  api --> bus
  worker --> pg
  worker --> obj
  bus --> worker
  poller --> bus
  poller --> jira
  poller --> git
```

| Process | Role |
|---|---|
| `qa-api` | Public and console HTTP API; creates runs, records manual decisions, streams run state. |
| `qa-worker` | Runs the pipeline stages for a run, writes results and evidence, publishes events. |
| `qa-poller` | Watches Jira and Bitbucket for new work and writes results back. |

Pages for each process, port and table are written by the ticket that builds it and appear in the navigation on the left.

## How this source is organised

The technical source is the folder `docs/technical/` in the repository. One page belongs to one ticket, named in that ticket's `docs` field, and is written in the same pull request as the code.

| Folder | Holds |
|---|---|
| `platform/`, `api/`, `worker/`, `skills/`, `voice/`, `connectors/`, `console/`, `install/`, `forge/`, `quality/` | One page per ticket, grouped by area. |
| `contracts/` | The live contracts: bus events, config keys, schema, ports and telemetry. |
| `architecture/`, `reference/`, `operations/`, `adr/`, `security/` | Cross-cutting material no single ticket owns. |

The navigation is built from the folder tree and the page titles. Nobody edits a navigation file, so parallel pull requests never conflict on documentation.

Every page starts with frontmatter that `make docs-check` verifies. See [Living docs toolchain](platform/living-docs-toolchain.md) for the fields, the checks and the build.

## Contracts

The contracts are owned by the code and change in the same pull request as the behaviour they describe:

- [Ports](contracts/PORTS.md) — interfaces between areas, with their fakes.
- [Bus events](contracts/BUS_EVENTS.md) — event types on `qa-bus`.
- [Config keys](contracts/CONFIG-KEYS.md) — every configuration key and its scope.
- [Schema](contracts/SCHEMA.md) — tables, with [addendum 1](contracts/SCHEMA-ADDENDUM.md) and [addendum 2](contracts/SCHEMA-ADDENDUM-2.md).
- [Telemetry](contracts/OTEL.md) — spans, attributes and log fields.

The files live in `docs/technical/contracts/`.

## Build and check

```bash
make docs        # build both sites into bin/docs/technical and bin/docs/user
make docs-serve  # technical on :8000, user on :8001, with live reload
make docs-check  # page checks, strict build, offline link check
```
