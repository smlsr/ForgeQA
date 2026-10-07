# The merged OpenAPI document (A-024). api/openapi/*.yaml are merged into
# cmd/qa-api/openapi/openapi_gen.json, which qa-api embeds and serves at
# /openapi.json. `make check` runs openapi-check: it fails when the embedded file
# is stale, and when the change removes or narrows a field compared with
# OPENAPI_BASE_REF (an older client must keep working).

CHECK_TARGETS += openapi-check

OPENAPI_BASE_REF ?= $(shell git rev-parse --verify -q origin/Main >/dev/null 2>&1 && echo origin/Main || echo origin/main)

.PHONY: openapi-gen openapi-check

openapi-gen: ## Merge api/openapi/*.yaml into cmd/qa-api/openapi/openapi_gen.json
	go generate ./cmd/qa-api/openapi

openapi-check: ## Fail when openapi_gen.json is stale or a change removes or narrows a field
	go run ./api/openapi/merge/cmd/openapi-merge -check -base $(OPENAPI_BASE_REF)
