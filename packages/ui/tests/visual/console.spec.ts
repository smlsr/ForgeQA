import { expect, test } from "@playwright/test";
import { openSection } from "./helpers";

test.describe("the gallery runs without console noise", () => {
  for (const theme of ["light", "dark"] as const) {
    test(`zero console errors or warnings across every section, ${theme} theme`, async ({ page }) => {
      const problems: string[] = [];
      page.on("console", (message) => {
        if (message.type() === "error" || message.type() === "warning") problems.push(`${message.type()}: ${message.text()}`);
      });
      page.on("pageerror", (error) => problems.push(`pageerror: ${error.message}`));

      await openSection(page, "all", theme);
      await page.waitForSelector(".monaco-diff-editor", { timeout: 30_000 });
      await page.getByRole("tab", { name: "Video" }).click();
      await page.getByRole("button", { name: /Change retention to 31 days/ }).click();
      await page.getByRole("button", { name: "Open dialog", exact: true }).click();
      await page.keyboard.press("Escape");
      expect(problems).toEqual([]);
    });
  }
});
