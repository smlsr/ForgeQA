# JSON Schemas under schemas/ are generated from pkg/common by tools/schemagen (ticket P-003).
# `make check` runs schemas-check, so a renamed struct field without regeneration fails the gate
# and names the stale schema file.

CHECK_TARGETS += schemas-check

.PHONY: gen-schemas schemas-check

gen-schemas: ## Regenerate schemas/*.json from pkg/common and add any missing fixtures
	go run ./tools/schemagen -fixtures fixtures/data/schemas

schemas-check: ## Fail when schemas/ drifted from pkg/common, naming each stale file
	go run ./tools/schemagen -check
