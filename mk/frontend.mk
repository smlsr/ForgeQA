# Front-end gate (U-020). Runs the pnpm + Turborepo workspace tasks when the
# repo root has a package.json, so a checkout without the front end still passes.

CHECK_TARGETS += frontend

.PHONY: frontend
frontend: ## Front-end gates: pnpm install --frozen-lockfile, turbo lint typecheck test, boundary check
	@if [ -f package.json ]; then \
		command -v pnpm >/dev/null || { echo "pnpm missing: run 'corepack enable' (version pinned by package.json packageManager)"; exit 1; }; \
		pnpm install --frozen-lockfile --prefer-offline; \
		pnpm turbo run lint typecheck test; \
		node scripts/check-boundaries.mjs; \
	else \
		echo "frontend: no package.json, skipping"; \
	fi
