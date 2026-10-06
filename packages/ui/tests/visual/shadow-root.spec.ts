import { expect, test } from "@playwright/test";
import { openSection } from "./helpers";

test.describe("AC-2 Dialog in a shadow root, real browser", () => {
  test("AC-2 the dialog mounts inside the shadow root and Tab never leaves it", async ({ page }) => {
    await openSection(page, "shadow-root");
    const host = page.getByTestId("shadow-host");
    await host.getByRole("button", { name: "Open dialog in shadow root" }).click();
    const dialog = host.getByRole("dialog", { name: "Settings" });
    await expect(dialog).toBeVisible();

    const where = await page.evaluate(() => {
      const hostElement = document.querySelector('[data-testid="shadow-host"]') as HTMLElement;
      const shadow = hostElement.shadowRoot as ShadowRoot;
      return {
        inShadow: shadow.querySelector('[role="dialog"]') !== null,
        inPortalRoot: (shadow.querySelector("[data-shadow-portal]") as HTMLElement).querySelector('[role="dialog"]') !== null,
        inBody: document.body.querySelector('[role="dialog"]') !== null,
        bodyPortals: document.body.querySelectorAll("[data-base-ui-portal]").length,
      };
    });
    expect(where).toEqual({ inShadow: true, inPortalRoot: true, inBody: false, bodyPortals: 0 });

    const settle = () => page.evaluate(() => new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
    const focusInside = async () => {
      await settle();
      return page.evaluate(() => {
        const hostElement = document.querySelector('[data-testid="shadow-host"]') as HTMLElement;
        const shadow = hostElement.shadowRoot as ShadowRoot;
        const active = shadow.activeElement;
        const popup = shadow.querySelector('[role="dialog"]');
        return { hostFocused: document.activeElement === hostElement, inside: !!active && !!popup && popup.contains(active), label: active?.getAttribute("aria-label") ?? active?.textContent ?? active?.outerHTML.slice(0, 80) ?? "" };
      });
    };

    const labels = new Set<string>();
    for (let step = 0; step < 10; step += 1) {
      const state = await focusInside();
      expect(state.hostFocused, `step ${step}`).toBe(true);
      expect(state.inside, `step ${step}: focus is inside the dialog (${state.label})`).toBe(true);
      labels.add(state.label);
      await page.keyboard.press("Tab");
    }
    for (let step = 0; step < 4; step += 1) {
      await page.keyboard.press("Shift+Tab");
      expect((await focusInside()).inside, `shift step ${step}`).toBe(true);
    }
    expect(labels.size).toBeGreaterThan(2);
  });

  test("AC-2 Escape closes the dialog and focus returns to the trigger inside the shadow root", async ({ page }) => {
    await openSection(page, "shadow-root");
    const host = page.getByTestId("shadow-host");
    const trigger = host.getByRole("button", { name: "Open dialog in shadow root" });
    await trigger.click();
    await expect(host.getByRole("dialog")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(host.getByRole("dialog")).toHaveCount(0);
    await expect(trigger).toBeFocused();
  });
});
