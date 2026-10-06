# DOCS.md — living documentation (technical + user), written as features land

FORGE-QA has exactly **two documentation sources**, both at the repo root, both built and checked on every PR:

| Source | Folder | Answers | Built by | Read by |
|---|---|---|---|---|
| Technical | `docs/technical/` | How it works: architecture, components, contracts, operations, decisions | `make docs` → `bin/docs/technical` | engineers, operators, agents |
| User | `docs/user/` | How to use it: console, CLI, install, integrations, skills, guides | `make docs` → `bin/docs/user`, served in the console at `/qa/help` | QA leads, developers, admins |

There is no third place. Package READMEs, code comments and PR descriptions point into these two sources; they never
replace them. Godoc and TSDoc on exported symbols stay required (`DOCS-IN-CODE.md`) — they document the API surface,
the pages document behaviour.

## Why it is shaped this way (18 agents in parallel)

- **One page per ticket, owned by that ticket.** Every ticket's `docs` field (in `FORGEQA/tickets/forge-qa-tickets.json`)
  names its pages; they are also in the ticket's lock units, so no two agents ever write the same page.
- **No shared index.** Navigation is generated from the folder tree and page titles. Nobody edits a nav file, so
  parallel PRs never conflict on docs.
- **Cross-links in frontmatter.** A page never edits another ticket's page; it lists related tickets in `related:` and
  the site links them.
- **Docs ship with the code.** The page is written in the same PR, `make docs-check` (P-019) fails a merged ticket
  without its pages, and E-003 adds only the cross-cutting material no single ticket owns.

## Layout

```
docs/
  README.md                       how docs work (seeded by FORGEQA/bootstrap.sh)
  _templates/                     technical-page.md, user-page.md (seeded)
  mkdocs.technical.yml            P-019
  mkdocs.user.yml                 P-019
  technical/
    index.md                      P-019 — architecture overview + container diagram
    contracts/                    LIVE contracts (seeded): BUS_EVENTS, CONFIG-KEYS, SCHEMA*, PORTS, OTEL
    platform/ api/ worker/ skills/ voice/ connectors/ console/ install/ forge/ quality/
      <slug>.md                   one page per ticket (owner = the ticket)
    architecture/ reference/ operations/ adr/      E-003
    security/                     E-002
  user/
    index.md                      P-019
    console/ cli/ install/ integrations/ skills/ voice/
      <slug>.md                   one page per user-facing ticket
    img/<screen-id>-<slug>.png    console screenshots (owner = the console ticket that builds the screen)
    getting-started/ concepts/ guides/ release-notes.md   E-003
tasks/                            agent working state (not documentation; see tasks/README.md)
```

## Page rules

Frontmatter on every page (checked by `cmd/docs-check`):

```yaml
---
title: Run detail                 # page title, shown in navigation
ticket: U-005                     # owning ticket
audience: user                    # technical | user
related: [A-020, W-021]           # other tickets' pages to link
screens: ["04", "12", "13", "14"] # user pages for console tickets: screen ids shown
updated: 2026-10-14               # date of the last change
---
```

**Technical page** (`docs/_templates/technical-page.md`): purpose · how it works (with a diagram when it is a flow) ·
interfaces (ports, HTTP routes, bus events, CLI) · data (tables, JSONB schemas) · configuration keys · failure modes and
what the operator sees · observability (logs, spans, metrics) · how to test it locally.

**User page** (`docs/_templates/user-page.md`): what it is for · before you start · step-by-step tasks with screenshots ·
what each state or result means · common problems.

**Screenshots** come only from the running console against `services/mock-api` with fixture data:
`pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` (harness built by U-001). Never hand-cropped, never
the design PNG from `FORGEQA/ui/screens/`, never real customer data.

**Diagrams** are Mermaid in the page (`flowchart`, `sequenceDiagram`, `stateDiagram-v2`, `erDiagram`). Required for any
flow that crosses a process, a queue, a state machine or more than three steps. No binary diagram files.

## When a page changes

- A ticket creates or updates **its own** pages in its PR.
- A later ticket that changes behaviour documented on another ticket's page writes the change on **its own** page and
  links the older page in `related:`.
- Contracts (`docs/technical/contracts/`) follow the append-only rule in `.cursor/rules/forge-qa/40-forge-qa-contracts.mdc`.
