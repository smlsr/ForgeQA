---
title: Living docs toolchain
ticket: P-019
audience: technical
related: [P-001]
updated: 2026-10-06
---
# Living docs toolchain

The two documentation sources, `docs/technical/` and `docs/user/`, are built into two static sites and checked on every pull request. The build is MkDocs Material in a container. The checks are `cmd/docs-check`, a Go command, and an offline link check with lychee. All three run from `make docs-check`, which is part of `make check`.

## How it works

```mermaid
flowchart TD
  check[make check] --> dc[make docs-check]
  dc --> gc["go run ./cmd/docs-check"]
  gc -->|problems| fail[exit 1, one line per problem]
  gc -->|clean| build["mkdocs build --strict, both sites"]
  build --> lychee["lychee --offline over bin/docs"]
  lychee --> ok[exit 0]
  tickets[(FORGEQA/tickets/forge-qa-tickets.json)] --> gc
  trailers[(git log Forge-Ticket trailers)] --> gc
  pages[(docs/technical, docs/user)] --> gc
  pages --> build
```

`make docs` builds the sites only:

| Source | Config | Output |
|---|---|---|
| `docs/technical/` | `docs/mkdocs.technical.yml` | `bin/docs/technical` |
| `docs/user/` | `docs/mkdocs.user.yml` | `bin/docs/user` |

Both configs set `strict: true`, so any warning fails the build, and neither has a `nav:` key. MkDocs then builds the navigation from the folder tree and the page `title` in the frontmatter. A ticket adds a page by adding a file; nobody edits a shared navigation file.

Mermaid blocks are fenced code with the `mermaid` language. `pymdownx.superfences` turns them into `<pre class="mermaid">` elements that the Material theme renders in the browser. Admonitions, tables, search and code copy buttons are on.

Both tools run from images, so the host needs Docker and nothing else. `docker run` uses the caller's user and group, so `bin/docs` is never owned by root.

### What `docs-check` verifies

| Check | Rule | Fails with |
|---|---|---|
| Frontmatter | Every page under `docs/technical/` and `docs/user/` has `title`, `ticket`, `audience`, `updated` and `related`; user pages also `screens`. `audience` matches the source folder; `updated` is `YYYY-MM-DD`. | `<file>: frontmatter: missing field "ticket"` |
| Ticket ids | `ticket` and every `related` id exist in `FORGEQA/tickets/forge-qa-tickets.json`. | `<file>:<line>: frontmatter: ticket "X-1" is not in ...` |
| Ownership | Each ticket named by a `Forge-Ticket:` trailer in the git history of the branch has every page in its `docs.technical` and `docs.user` lists. A ticket with no commits yet is work in flight and is skipped. | `<page>: ticket P-010 has Forge-Ticket commits on this branch but its page <page> does not exist` |
| Images | Every `![](...)` and `<img src>` outside code resolves to a file. URLs, anchors and data URIs are skipped. | `<file>:<line>: image "../img/x.png" does not exist` |
| Console screenshots | A user page that lists `screens` embeds a `docs/user/img/<id>-*.png` for each id, and the user pages of a ticket embed every screenshot in the ticket's `docs.screenshots`. | `<file>: screens lists "04" but the page embeds no ...` |
| Mermaid | Each `mermaid` block is not empty and starts with a diagram type. A `---` config block and `%%` comments before it are skipped. | `<file>:<line>: mermaid block is empty` |
| Code fences | A fence that is never closed would swallow the rest of the page. | `<file>:<line>: code fence is never closed` |

`docs/technical/contracts/` holds the live contracts. No ticket owns those pages and they carry no frontmatter, so only the image, Mermaid and fence checks apply to them.

The ticket pack is the ownership map: `docs-check` reads it and never copies it.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Make target | `make docs` | Build both sites, strict. |
| Make target | `make docs-serve` | Technical on `:8000`, user on `:8001`, live reload. |
| Make target | `make docs-check` | Page checks, strict build, offline link check. Part of `make check`. |
| CLI | `go run ./cmd/docs-check [-root DIR] [-tickets FILE]` | Exit 0 clean, 1 problems (one `file[:line]: message` per line on stderr), 2 could not run. |

## Configuration

| Variable | Default | Effect |
|---|---|---|
| `DOCKER` | `docker` | Container CLI, for example `make docs DOCKER="sudo docker"`. |
| `MKDOCS_MATERIAL_VERSION` | `9.5.44` | Tag of `squidfunk/mkdocs-material`. |
| `LYCHEE_VERSION` | `0.24.2` | Tag of `lycheeverse/lychee`. |

`mk/docs.mk` reads `mkdocs-material` and `lychee` from `versions.yaml` through `scripts/versions-env.sh --get` when the file lists them, and falls back to the defaults above.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| A page lacks a frontmatter field | `docs-check` exits 1 before any build. | The file and the field name. |
| A ticket is merged without a page it owns | `docs-check` exits 1. | The ticket id and the missing page path. |
| A broken internal link or a MkDocs warning | `mkdocs build --strict` aborts. | The MkDocs warning, with the page. |
| A link in the built HTML points nowhere | lychee exits non-zero. | The file and the dead link. |
| Docker is not available | The build step fails. | The Docker error. |
| `git` is missing or the directory is not a repository | `docs-check` exits 2. | `git log for Forge-Ticket trailers: ...` |

## Observability

The tools print to the terminal only. `docs-check` writes one problem per line to stderr and a final count; it logs no page contents.

## Run and test locally

```bash
make docs-check                  # everything CI runs for docs
go test ./cmd/docs-check/...     # unit tests for the checker
make docs && open bin/docs/technical/index.html
```

To write a page: copy `docs/_templates/technical-page.md` or `docs/_templates/user-page.md` to the path in your ticket's `docs` field, fill in the frontmatter and run `make docs-check`.
