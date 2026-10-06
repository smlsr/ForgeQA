import { defineConfig } from "vitest/config";

// Single Vitest config for the package: `node e2e/tasks.mjs test`, `pnpm exec vitest run` from this
// folder and CI (mk/ci.mk) all resolve it from here. `*.spec.ts` is left to Playwright.
export default defineConfig({
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.{ts,tsx}", "e2e/**/*.test.ts"],
    setupFiles: ["src/lib/test-setup.ts"],
    testTimeout: 30_000,
    css: false,
  },
});
