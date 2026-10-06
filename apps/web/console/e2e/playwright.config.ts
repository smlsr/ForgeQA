import { defineConfig, devices } from "@playwright/test";
import { API_URL, CONSOLE_COMMAND, CONSOLE_ENV, CONSOLE_URL, MOCK_API_COMMAND } from "./stack";

const root = new URL("../", import.meta.url).pathname;
const repoRoot = new URL("../../../../", import.meta.url).pathname;

export default defineConfig({
  testDir: ".",
  testMatch: "**/*.spec.ts",
  globalSetup: "./global-setup.ts",
  outputDir: "../test-results",
  fullyParallel: false,
  workers: 1,
  reporter: [["list"]],
  timeout: 60_000,
  use: {
    baseURL: CONSOLE_URL,
    ...devices["Desktop Chrome"],
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 1,
    reducedMotion: "reduce",
    colorScheme: "light",
  },
  webServer: [
    {
      command: MOCK_API_COMMAND.join(" "),
      cwd: repoRoot,
      url: `${API_URL}/healthz`,
      reuseExistingServer: !process.env["CI"],
      timeout: 120_000,
    },
    {
      command: CONSOLE_COMMAND.join(" "),
      cwd: root,
      env: { ...CONSOLE_ENV },
      url: CONSOLE_URL,
      reuseExistingServer: !process.env["CI"],
      timeout: 120_000,
    },
  ],
});
