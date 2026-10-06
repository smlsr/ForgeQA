import { expect, test } from "@playwright/test";
import { openSection, seriousViolations, type Theme } from "./helpers";

const THEMES: Theme[] = ["light", "dark"];

/** How to open the popup of each component that renders into a portal. */
const OPEN: Record<string, { name: string | RegExp; role?: "button" | "combobox" }> = {
  select: { name: "Environment", role: "combobox" },
  dialog: { name: "Open dialog" },
  drawer: { name: "Open drawer" },
  popover: { name: "Open popover" },
  menu: { name: "Actions" },
  toast: { name: "Show toast" },
  "project-switcher": { name: /Project/ },
  "shadow-root": { name: "Open dialog in shadow root" },
};

const WAIT_FOR_READY: Record<string, string> = {
  "code-editor": ".monaco-editor",
  "diff-editor": ".monaco-diff-editor",
  chart: "svg.recharts-surface",
};

test.describe("AC-1 axe in Chromium, colour contrast included", () => {
  test("AC-1 the gallery lists every section", async ({ page }) => {
    await page.goto("/?section=all");
    const sections = await page.locator("[data-gallery-section]").evaluateAll((nodes) => nodes.map((node) => node.getAttribute("data-gallery-section")));
    expect(sections.length).toBeGreaterThanOrEqual(40);
    expect(sections).toEqual(expect.arrayContaining(["status-chip", "evidence-viewer", "dialog", "data-table", "code-editor"]));
  });

  for (const theme of THEMES) {
    test(`AC-1 the whole gallery has no serious or critical violations in the ${theme} theme`, async ({ page }) => {
      await openSection(page, "all", theme);
      await page.waitForSelector(".monaco-editor", { timeout: 30_000 });
      await page.waitForSelector("svg.recharts-surface");
      expect(await seriousViolations(page)).toEqual([]);
    });

    test(`AC-1 every section on its own, ${theme} theme, popups opened`, async ({ page }) => {
      await page.goto(`/?section=all&theme=${theme}`);
      const sections = await page.locator("[data-gallery-section]").evaluateAll((nodes) => nodes.map((node) => node.getAttribute("data-gallery-section") as string));
      const failures: Record<string, unknown> = {};
      for (const section of sections) {
        await openSection(page, section, theme);
        const ready = WAIT_FOR_READY[section];
        if (ready) await page.waitForSelector(ready, { timeout: 30_000 });
        const closed = await seriousViolations(page, `[data-gallery-fixture="${section}"]`);
        if (closed.length) failures[`${section} (closed)`] = closed;

        const open = OPEN[section];
        if (open) {
          const fixture = page.locator(`[data-gallery-fixture="${section}"]`);
          const target = open.role === "combobox" ? fixture.getByRole("combobox", { name: open.name }) : fixture.getByRole("button", { name: open.name }).first();
          await target.click();
          await page.waitForTimeout(250);
          const opened = await seriousViolations(page);
          if (opened.length) failures[`${section} (open)`] = opened;
        }
      }
      expect(failures).toEqual({});
    });
  }
});
