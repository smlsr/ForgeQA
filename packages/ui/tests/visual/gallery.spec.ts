import { expect, test } from "@playwright/test";
import { openSection } from "./helpers";

const SECTIONS = ["app-shell", "side-nav", "page-header", "stage-timeline", "ac-matrix", "data-table", "cost-bar", "empty-state", "error-state", "card", "button"];

test.describe("gallery visual baselines", () => {
  for (const section of SECTIONS) {
    for (const theme of ["light", "dark"] as const) {
      test(`${section} matches the ${theme} baseline`, async ({ page }) => {
        const fixture = await openSection(page, section, theme);
        await expect(fixture).toHaveScreenshot(`${section}-${theme}.png`);
      });
    }
  }
});
