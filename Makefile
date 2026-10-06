# FORGE-QA monorepo Makefile. Run every target from the repo root.
# Later tickets add gates as mk/<name>.mk (no edits here): append the target to
# CHECK_TARGETS with `CHECK_TARGETS += <target>` and document it with `## text`.

SHELL := /usr/bin/env bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help

export PATH := $(shell go env GOPATH 2>/dev/null)/bin:$(PATH)

VERSION_STR := $(shell cat VERSION 2>/dev/null)
GO_PKGS = $(shell go list ./... | grep -v '/FORGEQA/')
GO_DIRS = $(shell go list -f '{{.Dir}}' ./... | grep -v '/FORGEQA')
COMPOSE_FILE := deploy/compose/docker-compose.yml
COMPOSE_ENV := deploy/compose/.env
COMPOSE = VERSION=$(VERSION_STR) docker compose --env-file $(COMPOSE_ENV) -f $(COMPOSE_FILE)

# Gates run by `make check`, in this order. mk/*.mk files append their own.
CHECK_TARGETS := fmt-check vet lint test forbidden

.PHONY: help build test lint fmt-check vet check ci forbidden tools compose-up compose-down schema seed e2e gen-api

help: ## List every target with a one-line description
	@grep -hE '^[a-zA-Z0-9_.-]+:.*## ' $(MAKEFILE_LIST) \
		| sort \
		| awk -F ':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

build: ## Build ./bin/qa-api stamped with the VERSION file
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION_STR)" -o bin/qa-api ./cmd/qa-api

test: ## Run go test over every package outside FORGEQA/
	go test $(GO_PKGS)

fmt-check: ## Fail when gofmt would change a file
	@out="$$(gofmt -l $(GO_DIRS))"; \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet: ## Run go vet over every package outside FORGEQA/
	go vet $(GO_PKGS)

lint: ## Run golangci-lint (govet, staticcheck, errcheck, gofmt, goimports, revive)
	@command -v golangci-lint >/dev/null || { echo "golangci-lint missing: run 'make tools'"; exit 1; }
	golangci-lint run ./...

tools: ## Install golangci-lint at the version pinned in versions.yaml
	GOTOOLCHAIN=go$$(scripts/versions-env.sh --get go) \
		go install github.com/golangci/golangci-lint/cmd/golangci-lint@$$(scripts/versions-env.sh --get golangci-lint)

forbidden: ## Fail when a forbidden library or call appears in Go sources
	scripts/forbidden.sh

.SECONDEXPANSION:
check: $$(CHECK_TARGETS) ## Run every gate in CHECK_TARGETS (fmt, vet, lint, test, forbidden, mk/*.mk)

ci: check ## CI entry point: the same gates as check

compose-up: ## Start the local stack (postgres, minio, redis, dapr placement, otel-collector, qa-api)
	scripts/versions-env.sh > $(COMPOSE_ENV)
	$(COMPOSE) up -d --build --wait

compose-down: ## Stop the local stack and remove its volumes
	@test -f $(COMPOSE_ENV) || scripts/versions-env.sh > $(COMPOSE_ENV)
	$(COMPOSE) down --volumes --remove-orphans

schema: ## Apply db/migrations to the local database (scripts/install-schema.sh, P-006)
	@if [ -x scripts/install-schema.sh ]; then scripts/install-schema.sh; else echo "schema: scripts/install-schema.sh not present yet (P-006)"; fi

seed: ## Seed the local database with synthetic tenants (scripts/seed-dev.sh)
	@if [ -x scripts/seed-dev.sh ]; then scripts/seed-dev.sh; else echo "seed: scripts/seed-dev.sh not present yet"; fi

e2e: ## Run the end-to-end suites under tests/e2e
	@if [ -d tests/e2e ]; then go test ./tests/e2e/...; else echo "e2e: tests/e2e not present yet"; fi

gen-api: ## Regenerate API clients and contracts from api/openapi
	@echo "gen-api: no generators wired yet (contracts package: U-020, contract test: A-024)"

-include mk/*.mk
