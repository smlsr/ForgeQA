import { chromium, type FullConfig } from "@playwright/test";

/**
 * Vite's dev server pre-bundles dependencies the first time a page imports them, then reloads the page.
 * Loading every section once up front (editors and charts included) means no test sees that reload.
 */
export default async function globalSetup(config: FullConfig): Promise<void> {
  const baseURL = config.projects[0]?.use.baseURL;
  if (!baseURL) throw new Error("playwright: baseURL is not set");
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    await page.goto(`${baseURL}/?section=all`);
    await page.waitForSelector(".monaco-diff-editor", { timeout: 120_000 });
    await page.waitForSelector("svg.recharts-surface");
    await page.waitForLoadState("networkidle");
  } finally {
    await browser.close();
  }
}
