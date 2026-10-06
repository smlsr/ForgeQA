# ForgeQA

[![ci-status](https://img.shields.io/bitbucket/pipelines/ttec-digital-ip/hos-forgeqa/Main?label=ci-status)](https://bitbucket.org/ttec-digital-ip/hos-forgeqa/pipelines)

FORGE-QA is the QA pipeline service for FORGE. This repository holds the Go services, the console, the live contracts and the documentation.

## Quick start

Needs Go 1.23 and Docker. Run every command from the repo root.

```bash
make help          # 1. list every target
make check         # 2. gofmt, vet, golangci-lint, tests, forbidden-import gate
make build         # 3. build ./bin/qa-api (./bin/qa-api --version prints the VERSION file)
make compose-up    # 4. start postgres, minio, redis, dapr placement, otel-collector, qa-api
curl localhost:8080/healthz   # 5. {"status":"ok"}   (make compose-down stops the stack)
```

`make tools` installs the pinned `golangci-lint` if `make lint` cannot find it.

CI = `make ci`: Bitbucket Pipelines (`bitbucket-pipelines.yml`), the GitHub Actions mirror (`.github/workflows/ci.yml`) and `scripts/ci-local.sh` all run it, so a green local run means a green pipeline. See [`docs/technical/platform/ci-pipeline.md`](docs/technical/platform/ci-pipeline.md).

## Documentation

There are two sources and no others:

- [`docs/technical/`](docs/technical/) is how it works: architecture, components, contracts.
- [`docs/user/`](docs/user/) is how to use it: console, CLI, install, integrations.

Start with [`docs/technical/platform/monorepo-skeleton.md`](docs/technical/platform/monorepo-skeleton.md) for the layout, the Makefile contract and the readiness registry.

`FORGEQA/` is the read-only spec pack. Do not edit it in an implementation change.
