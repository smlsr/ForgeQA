---
title: <Component name>
ticket: <TEMP_ID>
audience: technical
related: []
updated: <YYYY-MM-DD>
---
# <Component name>

<One paragraph: what this component is for and where it sits (process, package, stage).>

## How it works

<Prose. Add a Mermaid diagram when the behaviour is a flow, a sequence across processes, or a state machine.>

```mermaid
sequenceDiagram
  participant A as caller
  participant B as this component
  A->>B: request
  B-->>A: result
```

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Port / HTTP / bus event / CLI | | |

## Data

<Tables, JSONB payloads (link `docs/technical/contracts/`), retention.>

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|

## Observability

<Log events, spans, metrics.>

## Run and test locally

```bash
make compose-up
go test ./pkg/lib/<package>/...
```
