---
ticket: P-019
prompt: Implement P-019
branch: warp/P-019-FQA-232
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T19:05
---
# P-019 — Living docs toolchain: technical and user MkDocs sites, Mermaid, docs check

## Goal
`make docs` builds the technical and user MkDocs sites in strict mode, and `make docs-check` (part of `make check`) fails on a page without its frontmatter, a merged ticket without its pages, a missing image, or a broken Mermaid block.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestDocs_AC1_buildsBothSitesStrictWithRenderedMermaid` (needs docker; skips without it) + `TestDocsConfig_AC1_strictNoHandMaintainedNav` | `make docs` | pass |
| AC-2 | `TestFrontmatter_AC2_missingTicketNamesFileAndField` (+ CLI exit code test) | `go test ./cmd/docs-check/... -run AC2` | pass |
| AC-3 | `TestOwnership_AC3_trailerWithoutPageNamesTicketAndPath` | `go test ./cmd/docs-check/... -run AC3` | pass |
| AC-4 | `TestImages_AC4_missingImageNamesPageAndImage`, `TestMermaid_AC4_emptyBlockNamesFileAndLine` | `go test ./cmd/docs-check/... -run AC4` | pass |
| AC-5 | `TestMake_AC5_checkIncludesDocsCheck` + frontmatter, ownership, image, Mermaid unit tests | `go test ./cmd/docs-check/...` and `make check` | pass |

## Files (all inside my lock units)
- `docs/mkdocs.technical.yml`, `docs/mkdocs.user.yml` — Material sites, strict, Mermaid, nav from the folder tree
- `docs/technical/index.md`, `docs/user/index.md` — overview pages
- `cmd/docs-check/` — frontmatter, ownership, image and Mermaid checks with unit tests
- `mk/docs.mk` — `docs`, `docs-serve`, `docs-check`; appends `docs-check` to `CHECK_TARGETS`
- `docs/technical/platform/living-docs-toolchain.md`, `tasks/P-019/`

## Steps
- [x] 1. Plan committed
- [x] 2. `cmd/docs-check`: frontmatter, Mermaid, image, ownership checks, CLI — proves: `go test ./cmd/docs-check/...`
- [x] 3. `mk/docs.mk`, two mkdocs configs, two index pages — proves: `make docs`
- [x] 4. Technical page `docs/technical/platform/living-docs-toolchain.md`
- [x] 5. Verify: every AC command, `make check`, self-review of the full diff
- [x] 6. RESULT.json filled, PR opened

## Decisions
- Navigation: MkDocs builds the nav itself from the folder tree and page titles when `nav:` is absent, so no nav file exists. Source: ticket What.
- `contracts/` pages (live contracts, seeded without frontmatter) are exempt from the frontmatter and ownership checks; their images and Mermaid blocks are still checked. Source: `docs/technical/contracts/` is owned by the contracts rule, not by a ticket.
- Frontmatter: `title`, `ticket`, `audience`, `updated`, `related` on every page; `screens` additionally on user pages (rule 45 and DOCS.md). `audience` must match the source folder.
- Ownership: pages come from the ticket `docs.technical` and `docs.user` lists; `docs.screenshots` are covered by the image-reference check and by the rule that a user page of a ticket with screenshots embeds each one.
- `docker run` uses `--user $(id -u):$(id -g)` so `bin/docs` is not root-owned; `DOCKER` is overridable (`make docs DOCKER="sudo docker"`).
- Pins: `versions.yaml` is outside this ticket's lock units, so the image versions are pinned in `mk/docs.mk` and `scripts/versions-env.sh --get mkdocs-material|lychee` overrides them once a later ticket adds the entries. See Blockers.
- The technical index names the contract files in a table instead of linking to them. `docs/technical/contracts/` is not tracked on `main` yet (it is seeded locally and untracked), and a strict build fails on a link to a missing page. Once the contracts are committed the table can become links without touching the toolchain. Source: simplest behaviour that keeps `make check` green on a clean checkout.
- Branch work runs in a separate git worktree (`/tmp/wt-P-019`) because the shared `/workspace` checkout is switched between branches by other agents.

## Blockers
- `docs/technical/contracts/`, `docs/_templates/`, `docs/README.md` and `tasks/_TEMPLATE/` are untracked on `main` (seeded by `FORGEQA/bootstrap.sh` into the shared workspace only). Nothing in this ticket depends on them being tracked, but the contracts must be committed by whoever owns the seed for the Contracts navigation section to exist on `main`.
- `versions.yaml` entries for `mkdocs-material` and `lychee` (ticket What says pin there) are not added: the file is outside the lock units. Follow-up: a ticket that owns `versions.yaml` adds `images: mkdocs-material` and `images: lychee`; `mk/docs.mk` already reads them.

## Re-plans
<!-- none -->

## Verification
All commands run from the repo root of the branch worktree with `DOCKER="sudo docker"` (the VM user is not in the docker group).

- `go test ./cmd/docs-check/... -v`: 42 tests pass (frontmatter, ownership, images, Mermaid, make wiring, config, live build).
- `make docs`: both sites build in strict mode with no warnings; `bin/docs/technical/index.html` contains `<pre class="mermaid"><code>flowchart` (AC-1).
- `make docs-check` on the branch: `docs-check: ok`, strict build of both sites, lychee 0 errors over `bin/docs/technical` and `bin/docs/user`.
- Negative runs of `make docs-check` in a scratch clone (log: `p019-negative-checks.log`): page without `ticket` -> `docs/technical/platform/no-ticket.md: frontmatter: missing field "ticket"` (AC-2); commit with `Forge-Ticket: P-010` -> `docs/technical/platform/dapr-qa-bus-pub-sub.md: ticket P-010 has Forge-Ticket commits ... does not exist` (AC-3); user page with a missing image -> `docs/user/review.md:11: image "../img/04-run-detail.png" does not exist`; empty mermaid block -> `docs/user/review.md:11: mermaid block is empty` (AC-4). Each exits non-zero.
- lychee finds a dead link in built HTML (`<a href="gone/">` added by hand, `make docs-check` exits 1), and `mkdocs build --strict` aborts on a broken Markdown link, so strictness is real.
- `make check`: fmt-check, vet, golangci-lint v1.62.2, go test, forbidden and docs-check all pass.
- Clean clone of the branch (no seeded, untracked contracts): `make docs` succeeds.

## Review
Changed only lock units. `cmd/docs-check` depends on `gopkg.in/yaml.v3` only (already in `go.mod`). Risks: `make check` now needs Docker and network on first run to pull two images; the ownership check reads git history, so squash merges drop trailers (the ticket's own commits still carry them while the PR is open). Follow-ups: pin `mkdocs-material` and `lychee` in `versions.yaml` (not in this ticket's locks), commit the seeded contracts. No lessons: no corrections received.
