import { test, expect } from "@playwright/test";

test.describe("orders", () => {
  test("orders list [AC-2]", async ({ page }) => {
    await page.goto("/orders");
    await expect(page.locator("table")).toBeVisible();
  });
});

test.skip("orders export", async () => {});
