import { fileURLToPath } from "node:url";
import { defineConfig } from "@playwright/test";
import base from "../../../../e2e/playwright.config";

const shared = (file: string): string => fileURLToPath(new URL(`../../../../e2e/${file}`, import.meta.url));

/**
 * The Voice Studio smoke reuses the console's Playwright setup (mock-api, Vite, session fixtures) from its own
 * folder: `pnpm --filter @forge-qa/console exec playwright test --config src/modules/voice-studio/e2e/playwright.config.ts`.
 * It joins `e2e/` once that folder is inside this ticket's locks.
 */
export default defineConfig({
  ...base,
  testDir: ".",
  testMatch: "**/*.spec.ts",
  globalSetup: shared("global-setup.ts"),
  outputDir: shared(".results"),
});
