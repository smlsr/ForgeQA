import { expect, test } from "@playwright/test";
import { openSection } from "./helpers";

const SECTIONS = ["app-shell", "side-nav", "page-header", "stage-timeline", "ac-matrix", "data-table", "cost-bar", "empty-state", "error-state", "card", "button"];

test.describe("gallery visual baselines", () => {
  for (const section of SECTIONS) {
    for (const theme of ["light", "dark"] as const) {
      test(`${section} matches the ${theme} baseline`, async ({ page }) => {
        const fixture = await openSection(page, section, theme);
        // DataTable text rasterises about 1% differently on GitHub-hosted
        // Ubuntu than on the machine that recorded the baselines (ratio 0.01
        // versus the global 0.002). The status-chip colour test keeps the
        // tight threshold, so a real colour change still fails.
        await expect(fixture).toHaveScreenshot(
          `${section}-${theme}.png`,
          section === "data-table" ? { maxDiffPixelRatio: 0.02 } : {},
        );
      });
    }
  }
});
