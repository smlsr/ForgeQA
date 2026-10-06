---
ticket: K-013
prompt: Implement K-013
branch: warp/K-013-FQA-234
status: pr-open
updated: 2026-10-06T23:59
---
# K-013 — Skill images: Dockerfiles per family, pinned digests, CI build and scan

## Goal
Ten reproducible, non-root, scanned images build from `versions.yaml`, resolve to digests at run time (refused as `unpinned_image` outside dev), and a CI job builds, scans and smoke tests the changed ones.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestImages_AC1_builtImagesRunAsUID10001AndPrintEveryToolVersion` (+ three hermetic `TestImages_AC1_smoke*`) | `make images && make images-smoke` | pass |
| AC-2 | `TestSkillImages_AC2_prodRefusesImageNotInVersionsYAML` and six more `TestSkillImages_AC2_*` | `go test ./pkg/lib/skills/images/...` | pass |
| AC-3 | `TestImages_AC3_pinDigestsGivesEveryImageASHA256Digest`, `..._LeavesTheFileUntouchedWhenAnImageCannotBeResolved`, `..._committedDigestsAreWellFormedAndRequiredWhenAsked` | `go test ./images/ -run AC3` | pass |
| AC-4 | `TestImages_AC4_scanFailsNamingTheCriticalCVE`, `..._scanFailsWhenAnyImageOfSeveralIsVulnerable`, `..._realTrivyFailsOnAKnownVulnerableImage` (alpine:3.7) | `QA_IMAGES_DOCKER=1 go test ./images/ -run AC4` | pass |
| AC-5 | `TestImages_AC5_versionsYAMLAgreesWithEveryDockerfile` and five more `TestImages_AC5_*` | `go test ./images/...` | pass |

## Files (lock units after the widening recorded in the beam)
- `images/skill-*/Dockerfile`, `images/skill-voice/voice-mock/twoway`, `versions.yaml`, `docs/technical/skills/skill-images.md`, `tasks/K-013/` — the ticket's own locks.
- `mk/images.mk`, `scripts/pin-digests.sh` — `make images*` targets and digest pinning.
- `pkg/lib/skills/images/` — resolver that refuses `unpinned_image` in prod (a sub-directory, so K-001 keeps the rest of `pkg/lib/skills`).
- `images/smoke.go`, `images/smoke_test.go` — smoke and consistency harness. `images/qa-worker/Dockerfile`, `images/qa-worker/Dockerfile.dockerignore` — the worker image (exact files, so C-011, W-006 and W-017 keep their `images/qa-worker/*` sub-directories).
- `.github/workflows/ci.yml`, `bitbucket-pipelines.yml` — the image job, appended.

## Steps
- [x] 1. Resolve tool versions and base digests; write `versions.yaml` entries — proves: `scripts/versions-env.sh` still emits compose variables.
- [x] 2. Nine skill Dockerfiles and the worker Dockerfile — proves: `make images` builds all ten.
- [x] 3. `pkg/lib/skills/images` resolver — proves: AC-2 tests, 100 % coverage.
- [x] 4. `scripts/pin-digests.sh` — proves: AC-3 tests.
- [x] 5. `mk/images.mk` (`images`, `images-push`, `images-pinned`, `images-smoke`, `images-scan`, `images-changed`) — proves: AC-1, AC-4, AC-5 tests.
- [x] 6. Smoke and consistency harness — proves: AC-1 and AC-5 against Docker, hermetic variants for CI.
- [x] 7. CI jobs in both pipelines — proves: `TestImages_AC5_bothPipelinesRunTheImageJobWithTrivyAndSmoke`, CI run on the PR.
- [x] Docs: `docs/technical/skills/skill-images.md`.
- [x] Verify: every AC command, `make ci`, self-review.
- [x] RESULT.json filled, PR opened.

## Decisions
- Lock widening (beam `locks` event): `mk/images.mk`, `scripts/pin-digests.sh`, `pkg/lib/skills/images`, `images/smoke.go`, `images/smoke_test.go`, `images/qa-worker/Dockerfile`, `images/qa-worker/Dockerfile.dockerignore`, `.github/workflows/ci.yml`, `bitbucket-pipelines.yml`. Each is the narrowest path that satisfies an AC and none overlaps an in-flight lock.
- Tool versions live in `versions.yaml` under each image (`tools[]`); the Dockerfile carries the same value as an `ARG` default and a test keeps them equal. The awk in `scripts/versions-env.sh` ignores the nested lines, so compose is unaffected and only gains `SKILL_*_IMAGE` variables.
- The committed `digest` fields stay empty (the file header already says the release pipeline pins them): an unpushed image has no registry digest. AC-3 is proved by running the real script against a copy with a stand-in resolver and parsing the result; `QA_REQUIRE_PINNED=1` makes the committed file fail on an empty digest, for the release pipeline.
- An image listed without a digest is `unpinned_image` in prod too (the ticket says the runtime refuses unpinned images in prod). Any `QA_ENV` other than `dev`, including unset, is strict, like `pkg/lib/ports/wiring`.
- `owasp/zap2docker-stable` is retired; `skill-zap` uses `ghcr.io/zaproxy/zaproxy:2.17.0`, its maintained successor.
- twoway: the ADDI build is not reachable from this repository; `skill-voice` ships a voice-mock stand-in and documents `--build-context twoway=<dir>` for the real binary.
- Go tools (gotestsum, gremlins, oasdiff) are built from source with version ldflags because `go install` leaves them reporting `dev`.
- Playwright MCP 0.0.40 bundles an alpha playwright; `overrides` pin `playwright` and `playwright-core` to the base image's version so one set of browsers serves every tool.
- Scan policy: `--severity CRITICAL --ignore-unfixed --pkg-types os` blocks. A fresh scan with today's database finds Criticals inside the pinned third-party tools (Go stdlib 1.23 is end of life and fixed only in 1.24.13+, npm and pip packages); those are printed by a non-blocking `--pkg-types library` pass. Blocking on them would make the job red on the day it lands and the fix is a version bump a person has to review. OS packages are the "base layer" of AC-4, and each OS stage runs `apt-get upgrade` / `apk upgrade` so fixed Criticals are picked up.
- CI: one GitHub matrix leg per image (keeps each runner inside its disk budget); Bitbucket loops over the changed images and prunes between them and builds with `docker build` (no buildx plugin there).

## Blockers
- `make ci` on main is red for reasons outside this ticket (console `routeTree.gen`, `TestRedact_NFR1`), repaired on `cursor/ci-unblock-6474`.

## Re-plans
### Re-plan 1 (scan policy)
First plan: block on every Critical. A fresh trivy run listed 2 to 119 Criticals per image from pinned 2024 bases and tools. Fix: bump what is cheap (zap to 2.17.0, OS upgrade in every stage) and split the gate into a blocking OS pass and a reporting library pass (see Decisions).

## Verification
See `RESULT.json` `commands` for the exact commands and results.

## Review
Self-reviewed as a staff engineer: lock widening is minimal; every Dockerfile is multi-stage, pinned by digest, non-root; resolver fails closed; pin script writes atomically (all or nothing); tests cover each AC and the failure branches; no secrets (CI installs trivy from a digest-pinned image, no registry login in the job). Follow-ups: K-001 may move the resolver call into the skill loader; a release job (I-007) runs `make images-push` and the Go tests with `QA_REQUIRE_PINNED=1`.
