# CI pipeline (ticket P-002). `make ci` is the one command the Bitbucket and
# GitHub pipelines and scripts/ci-local.sh run. The Makefile declares
# `ci: check`; this file adds the steps that run after the gates, so the
# Makefile stays untouched. Spec: docs/technical/platform/ci-pipeline.md.

SHELL := /usr/bin/env bash
.SHELLFLAGS := -eu -o pipefail -c

export PATH := $(shell go env GOPATH 2>/dev/null)/bin:$(PATH)

GOTESTSUM_VERSION ?= $(shell scripts/versions-env.sh --get gotestsum 2>/dev/null || echo v1.12.0)
GITLEAKS_VERSION ?= $(shell scripts/versions-env.sh --get gitleaks 2>/dev/null || echo v8.21.2)

CI_REPORTS_DIR ?= reports
CI_COVERAGE_DIR ?= coverage
CI_GO_PKGS ?= $(GO_PKGS)
CI_COVER_MODE ?= count
CI_FRONTEND ?= 1
CI_GITLEAKS_SOURCE ?= .
CI_GITLEAKS_RANGE ?=

# Ordered steps after `check` (ci-test and ci-gitleaks pull in ci-tools). ci/testdata/steps.golden pins the list.
CI_STEPS := ci-mod-verify ci-test ci-gitleaks ci-frontend

.PHONY: ci ci-steps ci-tools ci-mod-verify ci-test ci-gitleaks ci-frontend

# GNU make runs the prerequisites of the rule that carries the recipe ahead of
# those of other rules, so listing the steps as prerequisites would run them
# before the Makefile's `check`. The recipe runs them through a sub-make instead.
ci:
	@$(MAKE) --no-print-directory $(CI_STEPS)
	@echo "ci: check $(CI_STEPS) passed"

ci-steps: ## Print the ordered steps make ci runs after check
	@printf '%s\n' check $(CI_STEPS)

ci-tools: ## Install gotestsum and gitleaks into GOPATH/bin when missing
	@command -v gotestsum >/dev/null || go install gotest.tools/gotestsum@$(GOTESTSUM_VERSION)
	@command -v gitleaks >/dev/null || go install github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)

ci-mod-verify: ## Fail when a downloaded module no longer matches go.sum (go mod verify)
	go mod verify

ci-test: ci-tools ## Run go test -json through gotestsum: reports/junit.xml, reports/go-test.json, coverage/coverage.out
	@mkdir -p $(CI_REPORTS_DIR) $(CI_COVERAGE_DIR)
	gotestsum --format standard-quiet --junitfile $(CI_REPORTS_DIR)/junit.xml --jsonfile $(CI_REPORTS_DIR)/go-test.json \
		--raw-command -- go test -json -covermode=$(CI_COVER_MODE) -coverprofile=$(CI_COVERAGE_DIR)/coverage.out $(CI_GO_PKGS)

ci-gitleaks: ci-tools ## Scan the commits of this change for credentials (gitleaks); a hit names file and line
	@cd '$(CI_GITLEAKS_SOURCE)' && range='$(CI_GITLEAKS_RANGE)'; \
	if [ -z "$$range" ]; then \
		base=""; \
		for ref in origin/Main origin/main; do \
			if git rev-parse --verify -q "$$ref^{commit}" >/dev/null; then base="$$ref"; break; fi; \
		done; \
		if [ -n "$$base" ] && [ "$$(git rev-parse "$$base")" != "$$(git rev-parse HEAD)" ]; then \
			range="$$base..HEAD"; \
		elif git rev-parse --verify -q HEAD~1 >/dev/null; then \
			range="HEAD~1..HEAD"; \
		fi; \
	fi; \
	args=(--no-banner --redact --verbose); \
	if [ -n "$$range" ]; then args+=(--log-opts="$$range"); fi; \
	echo "ci-gitleaks: scanning $${range:-all history}"; \
	gitleaks git "$${args[@]}" .

ci-frontend: ## Front end: pnpm install --frozen-lockfile, turbo lint typecheck test build, Vitest JUnit into reports/vitest
	@if [ "$(CI_FRONTEND)" != "1" ]; then \
		echo "ci-frontend: skipped (CI_FRONTEND=$(CI_FRONTEND))"; \
	elif [ ! -f package.json ]; then \
		echo "ci-frontend: notice: no package.json, front-end steps skipped until U-020 lands"; \
	else \
		command -v pnpm >/dev/null || { echo "pnpm missing: run 'corepack enable'"; exit 1; }; \
		pnpm install --frozen-lockfile --prefer-offline; \
		pnpm turbo run lint typecheck test build; \
		pnpm --filter @forge-qa/console run --if-present gen; \
		mkdir -p $(CI_REPORTS_DIR)/vitest; \
		rc=0; \
		for manifest in $$(grep -l '"vitest"' apps/*/*/package.json packages/*/package.json services/*/package.json tooling/*/package.json 2>/dev/null); do \
			pkg="$$(dirname "$$manifest")"; \
			out="$$PWD/$(CI_REPORTS_DIR)/vitest/$$(echo "$$pkg" | tr / _).xml"; \
			(cd "$$pkg" && pnpm exec vitest run --passWithNoTests --reporter=default --reporter=junit --outputFile.junit="$$out") || rc=1; \
		done; \
		exit $$rc; \
	fi
