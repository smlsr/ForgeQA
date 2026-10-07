import { createRequire } from "node:module";
import type { Locator, Page } from "@playwright/test";

const require = createRequire(import.meta.url);
export const AXE_SOURCE = require.resolve("axe-core/axe.min.js");

export type Theme = "light" | "dark";

export async function openSection(page: Page, section: string, theme: Theme = "light"): Promise<Locator> {
  await page.goto(`/?section=${section}&theme=${theme}`);
  const fixture = page.locator(section === "all" ? "[data-gallery-section]" : `[data-gallery-fixture="${section}"]`).first();
  await fixture.waitFor();
  await page.evaluate(() => document.fonts.ready);
  return fixture;
}

export interface AxeViolation {
  id: string;
  impact: string | null | undefined;
  help: string;
  nodes: string[];
}

/** Base UI's unnamed focus sentinels are the one documented exclusion (see tests/axe.ts). */
const EXCLUDE = ["[data-base-ui-focus-guard]"];

export async function seriousViolations(page: Page, scope?: string): Promise<AxeViolation[]> {
  if (!(await page.evaluate(() => "axe" in window))) await page.addScriptTag({ path: AXE_SOURCE });
  return page.evaluate(
    async ({ scope, exclude }) => {
      const axe = (window as unknown as { axe: { run: (context: unknown, options: unknown) => Promise<{ violations: { id: string; impact: string | null; help: string; nodes: { target: unknown[] }[] }[] }> } }).axe;
      const context = { include: [scope ? [scope] : ["html"]], exclude: exclude.map((selector) => [selector]) };
      const results = await axe.run(context, { resultTypes: ["violations"] });
      return results.violations
        .filter((violation) => violation.impact === "serious" || violation.impact === "critical")
        .map((violation) => ({
          id: violation.id,
          impact: violation.impact,
          help: violation.help,
          nodes: violation.nodes.map((node) => node.target.join(" ")),
        }));
    },
    { scope, exclude: EXCLUDE },
  );
}
