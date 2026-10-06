---
ticket: P-019
prompt: Implement P-019
branch: warp/P-019-FQA-232
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T18:40
---
# P-019 — Living docs toolchain: technical and user MkDocs sites, Mermaid, docs check

## Goal
`make docs` builds the technical and user MkDocs sites in strict mode, and `make docs-check` (part of `make check`) fails on a page without its frontmatter, a merged ticket without its pages, a missing image, or a broken Mermaid block.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestDocs_AC1_buildsBothSitesStrictWithRenderedMermaid` (needs docker; skips without it) + `TestDocsConfig_AC1_strictNoHandMaintainedNav` | `make docs` | todo |
| AC-2 | `TestFrontmatter_AC2_missingTicketNamesFileAndField` (+ CLI exit code test) | `go test ./cmd/docs-check/... -run AC2` | todo |
| AC-3 | `TestOwnership_AC3_trailerWithoutPageNamesTicketAndPath` | `go test ./cmd/docs-check/... -run AC3` | todo |
| AC-4 | `TestImages_AC4_missingImageNamesPageAndImage`, `TestMermaid_AC4_emptyBlockNamesFileAndLine` | `go test ./cmd/docs-check/... -run AC4` | todo |
| AC-5 | `TestMake_AC5_checkIncludesDocsCheck` + frontmatter, ownership, image, Mermaid unit tests | `go test ./cmd/docs-check/...` and `make check` | todo |

## Files (all inside my lock units)
- `docs/mkdocs.technical.yml`, `docs/mkdocs.user.yml` — Material sites, strict, Mermaid, nav from the folder tree
- `docs/technical/index.md`, `docs/user/index.md` — overview pages
- `cmd/docs-check/` — frontmatter, ownership, image and Mermaid checks with unit tests
- `mk/docs.mk` — `docs`, `docs-serve`, `docs-check`; appends `docs-check` to `CHECK_TARGETS`
- `docs/technical/platform/living-docs-toolchain.md`, `tasks/P-019/`

## Steps
- [x] 1. Plan committed
- [ ] 2. `cmd/docs-check`: frontmatter, Mermaid, image, ownership checks, CLI — proves: `go test ./cmd/docs-check/...`
- [ ] 3. `mk/docs.mk`, two mkdocs configs, two index pages — proves: `make docs`
- [ ] 4. Technical page `docs/technical/platform/living-docs-toolchain.md`
- [ ] 5. Verify: every AC command, `make check`, self-review of the full diff
- [ ] 6. RESULT.json filled, PR opened

## Decisions
- Navigation: MkDocs builds the nav itself from the folder tree and page titles when `nav:` is absent, so no nav file exists. Source: ticket What.
- `contracts/` pages (live contracts, seeded without frontmatter) are exempt from the frontmatter and ownership checks; their images and Mermaid blocks are still checked. Source: `docs/technical/contracts/` is owned by the contracts rule, not by a ticket.
- Frontmatter: `title`, `ticket`, `audience`, `updated`, `related` on every page; `screens` additionally on user pages (rule 45 and DOCS.md). `audience` must match the source folder.
- Ownership: pages come from the ticket `docs.technical` and `docs.user` lists; `docs.screenshots` are covered by the image-reference check and by the rule that a user page of a ticket with screenshots embeds each one.
- `docker run` uses `--user $(id -u):$(id -g)` so `bin/docs` is not root-owned; `DOCKER` is overridable (`make docs DOCKER="sudo docker"`).
- Pins: `versions.yaml` is outside this ticket's lock units, so the image versions are pinned in `mk/docs.mk` and `scripts/versions-env.sh --get mkdocs-material|lychee` overrides them once a later ticket adds the entries. See Blockers.
- Branch work runs in a separate git worktree (`/tmp/wt-P-019`) because the shared `/workspace` checkout is switched between branches by other agents.

## Blockers
- `versions.yaml` entries for `mkdocs-material` and `lychee` (ticket What says pin there) are not added: the file is outside the lock units. Follow-up: a ticket that owns `versions.yaml` adds `images: mkdocs-material` and `images: lychee`; `mk/docs.mk` already reads them.

## Re-plans
<!-- none -->

## Verification
<!-- filled before the PR -->

## Review
<!-- filled before the PR -->
