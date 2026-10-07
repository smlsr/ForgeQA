# Policy gate (ticket P-016): `make check` runs the rego rules in policies/ through
# `opa check --strict` and `opa test policies/ -v`. The opa binary on PATH is used
# when present; otherwise the pinned version runs through `go run`, which needs
# network access the first time. Spec: docs/technical/platform/policy-engine.md.

OPA_VERSION ?= v1.0.1

CHECK_TARGETS += rego-test

.PHONY: rego-test

rego-test: ## Check and test policies/*.rego with opa (opa on PATH, else go run at OPA_VERSION)
	@if command -v opa >/dev/null 2>&1; then \
		opa check --strict policies/ && opa test policies/ -v; \
	else \
		go run github.com/open-policy-agent/opa@$(OPA_VERSION) check --strict policies/ && \
		go run github.com/open-policy-agent/opa@$(OPA_VERSION) test policies/ -v; \
	fi
