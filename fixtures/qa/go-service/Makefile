# Fixture system under test: go-service. Run from this directory.
SHELL := /usr/bin/env bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := test
.PHONY: build test run selftest-pass selftest-bug up down

build: ## Build the fixture
	go build -o bin/go-service .

test: ## Run the fixture's own tests
	go test ./...

run: ## Run the fixture in the foreground
	go run .

selftest-pass: ## Tests without the bug must pass
	@$(MAKE) --no-print-directory test

selftest-bug: ## Exactly the test tagged @ac AC-2 must fail with FIXTURE_BUG=1
	@FIXTURE_BUG=1 go test ./... >/tmp/go-service-selftest-bug.log 2>&1 || true; \
	fails=$$(grep -c '^--- FAIL' /tmp/go-service-selftest-bug.log); \
	if [ "$$fails" = 1 ] && grep -q '^--- FAIL: TestService_AC2' /tmp/go-service-selftest-bug.log; \
	then echo "selftest-bug: only AC-2 failed as designed"; else cat /tmp/go-service-selftest-bug.log; exit 1; fi

up: ## docker compose up -d --wait
	docker compose up -d --build --wait

down: ## docker compose down
	docker compose down --volumes --remove-orphans
