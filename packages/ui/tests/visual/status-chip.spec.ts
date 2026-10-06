import { expect, test } from "@playwright/test";
import { openSection } from "./helpers";

test.describe("StatusChip visual baseline", () => {
  for (const theme of ["light", "dark"] as const) {
    test(`status chips match the ${theme} baseline`, async ({ page }) => {
      const fixture = await openSection(page, "status-chip", theme);
      await expect(fixture).toHaveScreenshot(`status-chips-${theme}.png`);
    });
  }

  test("AC-3 changing a StatusChip colour fails the screenshot comparison until the baseline is updated", async ({ page }) => {
    const fixture = await openSection(page, "status-chip");
    await page.addStyleTag({ content: ":root { --fqa-pass: #B45309; --fqa-fail: #1D4ED8; }" });
    await expect(fixture).not.toHaveScreenshot("status-chips-light.png");
  });

  test("AC-3 the changed colour really reaches the chip (the negative test is not vacuous)", async ({ page }) => {
    const fixture = await openSection(page, "status-chip");
    const before = await fixture.locator('[data-status="pass"][data-variant="outline"]').evaluate((node) => getComputedStyle(node).color);
    await page.addStyleTag({ content: ":root { --fqa-pass: #B45309; }" });
    const chip = fixture.locator('[data-status="pass"][data-variant="outline"]');
    await expect.poll(() => chip.evaluate((node) => getComputedStyle(node).color)).not.toBe(before);
  });
});
