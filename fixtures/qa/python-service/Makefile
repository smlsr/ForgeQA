# Fixture system under test: python-service. Run from this directory.
SHELL := /usr/bin/env bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := test
.PHONY: build test run selftest-pass selftest-bug up down

build: ## Build the fixture
	python3 -m pip install --target .deps -r requirements.txt

test: ## Run the fixture's own tests
	python3 -m pip install -q --target .deps -r requirements.txt && PYTHONPATH=.deps python3 -m pytest -q

run: ## Run the fixture in the foreground
	PYTHONPATH=.deps python3 -m uvicorn app.main:app --host 0.0.0.0 --port 8000

selftest-pass: ## Tests without the bug must pass
	@$(MAKE) --no-print-directory test

selftest-bug: ## Tests with FIXTURE_BUG=1 must fail
	@if FIXTURE_BUG=1 $(MAKE) --no-print-directory test >/tmp/python-service-selftest-bug.log 2>&1; then \
		echo "selftest-bug: tests passed with FIXTURE_BUG=1, the bug is not wired"; exit 1; \
	else echo "selftest-bug: tests failed with FIXTURE_BUG=1 as designed"; fi

up: ## docker compose up -d --wait
	docker compose up -d --build --wait

down: ## docker compose down
	docker compose down --volumes --remove-orphans
