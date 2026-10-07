# Fixture systems under test (ticket P-014): fixtures/qa/{web-app,api-service,go-service,
# logger-service,voice-mock,python-service}. Spec: docs/technical/platform/seed-dev-fixtures-fixtures-qa.md.
# Not part of `make check`: booting them needs docker and the network.

.PHONY: e2e-fixtures-up e2e-fixtures-down e2e-fixtures-test

e2e-fixtures-up: ## Boot the six fixture systems and wait for their healthchecks (90 s)
	fixtures/qa/fixtures.sh up

e2e-fixtures-down: ## Stop the fixture systems and remove their volumes
	fixtures/qa/fixtures.sh down

e2e-fixtures-test: ## Run every fixture's own make test
	fixtures/qa/fixtures.sh test
