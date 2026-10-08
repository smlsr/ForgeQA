# Fixture system under test: voice-mock. Run from this directory.
SHELL := /usr/bin/env bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := test
.PHONY: build test run selftest-pass selftest-bug up down

build: ## Build the fixture
	go build -o bin/voice-mock .

test: ## Run the fixture's own tests
	go test ./...

run: build ## Run the fixture in the foreground
	bin/voice-mock -version

selftest-pass: build ## The binary must exit 0 on the passing template
	@d=$$(mktemp -d); bin/voice-mock -mkwav $$d/in.wav; \
	bin/voice-mock -dest sip:12345@127.0.0.1:5060 -wav $$d/in.wav -bucket disk -out $$d/output_t -template testdata/pass.json >/dev/null \
	&& ls $$d | grep -c json | grep -qx 4 && echo "selftest-pass: four artifacts written, exit 0"; rc=$$?; rm -rf $$d; exit $$rc

selftest-bug: build ## The binary must exit 1 with FIXTURE_BUG=1
	@d=$$(mktemp -d); bin/voice-mock -mkwav $$d/in.wav; \
	if FIXTURE_BUG=1 bin/voice-mock -dest sip:12345@127.0.0.1:5060 -wav $$d/in.wav -bucket disk -out $$d/o -template testdata/pass.json >/dev/null; \
	then echo "selftest-bug: exit 0 with FIXTURE_BUG=1, the bug is not wired"; rm -rf $$d; exit 1; \
	else echo "selftest-bug: exit 1 with FIXTURE_BUG=1 as designed"; rm -rf $$d; fi

up: ## docker compose up -d --wait
	docker compose up -d --build --wait

down: ## docker compose down
	docker compose down --volumes --remove-orphans
