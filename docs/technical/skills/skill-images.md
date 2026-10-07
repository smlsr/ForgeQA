---
title: Skill images
ticket: K-013
audience: technical
related: [P-001, P-002, P-019]
updated: 2026-10-06
---
# Skill images

Skills run inside sandbox images that hold exactly the pinned tools a skill needs. K-013 owns nine of them plus the pipeline worker image: `skill-go`, `skill-node`, `skill-ui`, `skill-python`, `skill-java`, `skill-k6`, `skill-zap`, `skill-sast`, `skill-voice` and `qa-worker`. Every image is multi-stage, runs as uid 10001, works with a read-only root file system (`/workspace` and `/tmp` are the writable paths), carries `org.opencontainers.image.*` labels and is referenced by digest at run time, so a run today and a run in six months use the same bytes.

## How it works

`versions.yaml` is the single source. Each `images[]` entry names the image, its tag, its sha256 digest and the tools inside it. A tool is `{name, version, arg, command}`: `command` runs inside the image and must print `version`; `arg` is the Dockerfile `ARG` that carries the version. `TestImages_AC5_versionsYAMLAgreesWithEveryDockerfile` fails when a Dockerfile and `versions.yaml` disagree, when a base image is not pinned by digest, when the last `USER` is not `10001:10001`, or when an OCI label is missing.

```mermaid
flowchart LR
  V[versions.yaml<br/>tag, digest, tools] --> B[make images<br/>buildx per image]
  B --> S[make images-scan<br/>trivy gate]
  B --> M[make images-smoke<br/>uid, labels, tool versions]
  S --> P[make images-push]
  M --> P
  P --> D[scripts/pin-digests.sh<br/>writes sha256 into versions.yaml]
  D --> R[pkg/lib/skills/images<br/>name to image@sha256]
  R --> X[sandbox run]
```

### Images and their tools

| Image | Base | Tools |
|---|---|---|
| `skill-go` | `golang:1.23.2-bookworm` | go, gotestsum, gremlins, oasdiff, ripgrep, git |
| `skill-node` | `node:20.18.1-bookworm-slim` | node, pnpm, vitest, promptfoo, Stryker, spectral, ajv-cli |
| `skill-ui` | Playwright 1.56.1 on Ubuntu 22.04 | Playwright with chromium, firefox and webkit, axe-core, Lost Pixel, Playwright MCP, ffmpeg, Xvfb |
| `skill-python` | `python:3.12.7-slim-bookworm` | python, pytest, httpx, mutmut, schemathesis |
| `skill-java` | `eclipse-temurin:21.0.5_11-jdk-jammy` | Temurin 21, Gradle, Maven |
| `skill-k6` | `alpine:3.20.3` | k6 |
| `skill-zap` | `ghcr.io/zaproxy/zaproxy:2.17.0` | ZAP and its baseline, API and full scan scripts |
| `skill-sast` | `python:3.12.7-slim-bookworm` | semgrep, gitleaks, trivy |
| `skill-voice` | `debian:bookworm-slim` | twoway, sox, ffmpeg, gotestsum |
| `qa-worker` | `debian:bookworm-slim` | the `cmd/qa-worker` binary, oasdiff, ripgrep, tree-sitter grammars |

Every base is pinned as `name:tag@sha256:...`. The build stages install tools into a prefix (`/opt/tools`, `/opt/venv`) or build static Go binaries, and the last stage copies the result onto the runtime base, so compilers and package caches stay out of the final image.

### Build and run rules

- User: `groupadd`/`useradd` creates `skill` (uid and gid 10001) and the last `USER` is `10001:10001`.
- Writable paths: `/workspace` (owned by 10001, the working directory) and `/tmp` (mode 1777). `HOME` is `/tmp`; tool caches (`GOCACHE`, `npm_config_cache`, `PIP_CACHE_DIR`, `GRADLE_USER_HOME`, `TRIVY_CACHE_DIR`) point into `/tmp`, so `docker run --read-only --tmpfs /tmp --tmpfs /workspace` works.
- OS packages: each Debian, Ubuntu and Alpine stage runs `apt-get upgrade` (or `apk upgrade`) so the image picks up security fixes published after its base digest was cut.
- Labels: title, description, source, vendor, licenses, version and revision. `make images` passes `IMAGE_VERSION` (the tag) and `VCS_REF` (the commit).
- `skill-zap` is built on `ghcr.io/zaproxy/zaproxy`, the maintained successor of `owasp/zap2docker-stable`, which ships the same `zap-baseline.py`, `zap-api-scan.py` and `zap-full-scan.py`.
- `skill-voice` ships `images/skill-voice/voice-mock/twoway`, a stand-in that prints its version and refuses real calls. To ship the ADDI build, run `docker buildx build --build-context twoway=<dir holding the twoway binary> images/skill-voice` and set the twoway version in `versions.yaml`.
- `qa-worker` is built from the repository root (`docker buildx build -f images/qa-worker/Dockerfile .`) because it compiles `cmd/qa-worker`. Tree-sitter grammars (go, python, javascript, typescript, tsx, java) are compiled to `/opt/tree-sitter/lib/<name>.so`; `/opt/tree-sitter/GRAMMARS` lists each grammar and tag. Later tickets add their tools in their own stages under `images/qa-worker/`.

### Resolving an image at run time

`pkg/lib/skills/images` reads `versions.yaml` (path from `QA_VERSIONS_FILE`, default `./versions.yaml`). A skill manifest names its image as `ghcr.io/forge-qa/skill-go:1`; the resolver finds the entry by name, image, `image:tag` or `image@digest` and returns `image@sha256:...`.

| `QA_ENV` | Image listed with a digest | Image listed without a digest | Image not listed |
|---|---|---|---|
| `dev` | `image@sha256:...` | warns `unpinned_image`, returns `image:tag` | warns `unpinned_image`, returns the reference as given |
| anything else, including unset | `image@sha256:...` | refuses with `unpinned_image` | refuses with `unpinned_image` |

Only `dev` is lenient: a process that forgot to set `QA_ENV` fails closed. The error text starts with `unpinned_image:` and `errors.Is(err, images.ErrUnpinned)` matches it.

### Pinning digests

`make images-push` pushes every image and then runs `scripts/pin-digests.sh`. The script resolves each `images[]` entry (`docker buildx imagetools inspect image:tag`), validates `sha256:` plus 64 hex characters, and rewrites only the `digest:` lines. It writes nothing unless every entry resolved, and a second run changes nothing. `scripts/pin-digests.sh --check` (`make images-pinned`) lists entries without a digest and exits 1. Committed digests stay empty until the first push; the release pipeline runs the Go tests with `QA_REQUIRE_PINNED=1`, which turns an empty digest into a failure.

### CI

On every pull request the `skill images` job (GitHub: one matrix leg per image; Bitbucket: one step) runs `make -s images-changed` and, for each changed image: `make images`, `make images-scan`, `make images-smoke`. `images-changed` selects an image when a file under `images/<name>/` changed; `qa-worker` also follows `cmd/qa-worker/`, `go.mod` and `go.sum`; a change to `versions.yaml` or `mk/images.mk` selects all ten. A second job runs `go test ./images -run AC4` against `alpine:3.7`, which must fail the scan and name `CVE-2019-14697`.

`make images-scan` runs `trivy image --severity CRITICAL --ignore-unfixed --pkg-types os --exit-code 1` on each image. A Critical OS-package CVE with a published fix fails the job, and trivy prints the CVE id. A second pass (`--pkg-types library`, exit code 0) prints Critical findings inside the tools themselves (npm, pip, Go binaries). Those are reported, not blocking, because the fix is a tool version bump in `versions.yaml` that a person reviews.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Make | `images`, `images-push`, `images-pinned`, `images-smoke`, `images-scan`, `images-changed` | `mk/images.mk`. `IMAGES="skill-go skill-k6"` picks images; `SCAN_REFS` scans arbitrary references; `IMAGES_BUILD_CMD` swaps the build command. |
| Script | `scripts/pin-digests.sh [--check]` | Rewrites or checks digests in `versions.yaml`. |
| Go | `images.Resolver.Resolve(ref)` | `pkg/lib/skills/images`. Returns the reference the sandbox runs, or `*UnpinnedError`. |
| Go | `images.Smoke`, `images.CheckEntry` | `images/smoke.go`. The harness behind `go test ./images/...`. |

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `QA_ENV` | unset (strict) | resolver | no |
| `QA_VERSIONS_FILE` | `versions.yaml` | resolver | no |
| `QA_IMAGES_DOCKER` | unset | tests: `1` runs the tests that need Docker | no |
| `QA_IMAGES` | all ten | tests and `make images-smoke`: names to smoke test | no |
| `QA_REQUIRE_PINNED` | unset | tests: `1` fails on an entry without a digest | no |
| `TRIVY`, `TRIVY_ARGS`, `TRIVY_REPORT_ARGS` | `trivy`, see `mk/images.mk` | `make images-scan` | no |

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Manifest names an image that `versions.yaml` does not pin, `QA_ENV` is not `dev` | The run is refused before a container starts | `unpinned_image: <ref>: <detail>` |
| Same, `QA_ENV=dev` | The run continues on the tag | A `warn` line with `event=unpinned_image` and the image |
| A tool version drifts between a Dockerfile and `versions.yaml` | `go test ./images/...` fails | `tool go: Dockerfile has no ARG GO_VERSION=...` |
| A tool prints another version than listed | `make images-smoke` fails | `tool gotestsum: ... printed "...", want it to contain v1.12.0` |
| A registry cannot resolve one image | `scripts/pin-digests.sh` exits 1 and leaves `versions.yaml` untouched | `cannot resolve <image:tag> (<name>)` |
| trivy finds a fixable Critical OS CVE | `make images-scan` exits 1 | trivy's table with the CVE id, then `<ref> has a Critical vulnerability` |

## Observability

The resolver logs one `warn` line per unpinned image in dev (`event`, `image`, `detail`) through the zerolog logger the caller adapts with `images.ZerologWarn`. Nothing else logs: the build and scan steps are CI output.

## Run and test locally

```bash
go test ./images/... ./pkg/lib/skills/...      # hermetic: consistency, pin-digests, scan gate with a stand-in trivy
make images                                    # build all ten (needs Docker with buildx)
make images-smoke                              # uid 10001, labels, every tool version
make images-scan TRIVY=$(command -v trivy)     # needs trivy on PATH
make images IMAGES=skill-k6 && make images-smoke IMAGES=skill-k6
```

The image sizes measured for this change are below the limits (2.5 GiB compressed, 3.5 GiB for `skill-ui`): `skill-zap` 1.37 GiB, `skill-ui` 0.98 GiB, `skill-go` 0.46 GiB, the rest under 0.4 GiB.
