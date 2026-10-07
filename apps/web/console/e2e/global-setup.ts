import { chromium } from "@playwright/test";
import { CONSOLE_URL } from "./stack";
import { seedSession, stubDashboard } from "./stubs";

/**
 * Vite pre-bundles dependencies the first time a page imports them and reloads the page. Visiting the
 * login route and the shell once before any test means no test sees that reload as a console error.
 */
export default async function globalSetup(): Promise<void> {
  const browser = await chromium.launch();
  try {
    const context = await browser.newContext();
    await stubDashboard(context);
    await seedSession(context, "tok-t1-qa");
    const page = await context.newPage();
    for (const path of ["/qa/login", "/qa", "/qa/login", "/qa"]) {
      await page.goto(`${CONSOLE_URL}${path}`);
      await page.waitForLoadState("networkidle");
    }
    await page.getByRole("navigation", { name: "Main" }).waitFor({ timeout: 60_000 });
    await page.getByRole("button", { name: "Account" }).click();
    await page.waitForLoadState("networkidle");
  } finally {
    await browser.close();
  }
}
