# Fixture system under test: logger-service. Run from this directory.
SHELL := /usr/bin/env bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := test
.PHONY: build test run selftest-pass selftest-bug up down

build: ## Build the fixture
	go build -o bin/logger-service .

test: ## Run the fixture's own tests
	go test ./...

run: ## Run the fixture in the foreground
	go run .

selftest-pass: ## Tests without the bug must pass
	@$(MAKE) --no-print-directory test

selftest-bug: ## Tests with FIXTURE_BUG=1 must fail
	@if FIXTURE_BUG=1 $(MAKE) --no-print-directory test >/tmp/logger-service-selftest-bug.log 2>&1; then \
		echo "selftest-bug: tests passed with FIXTURE_BUG=1, the bug is not wired"; exit 1; \
	else echo "selftest-bug: tests failed with FIXTURE_BUG=1 as designed"; fi

up: ## docker compose up -d --wait
	docker compose up -d --build --wait

down: ## docker compose down
	docker compose down --volumes --remove-orphans
