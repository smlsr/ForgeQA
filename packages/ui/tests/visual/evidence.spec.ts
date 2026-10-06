import { expect, test } from "@playwright/test";
import { openSection } from "./helpers";

test.describe("AC-4 EvidenceViewer in Chromium", () => {
  test("AC-4 the failure expands and selecting a chapter seeks the real video", async ({ page }) => {
    const fixture = await openSection(page, "evidence-viewer");
    const failing = fixture.getByRole("button", { name: "TestRetention_AC3_invalid" });
    await expect(fixture.getByText("expected status 422, got 200")).toBeHidden();
    await failing.click();
    await expect(fixture.getByText("expected status 422, got 200")).toBeVisible();

    await fixture.getByRole("tab", { name: "Video" }).click();
    const video = fixture.locator("video");
    await expect.poll(() => video.evaluate((node: HTMLVideoElement) => node.readyState)).toBeGreaterThanOrEqual(1);
    await fixture.getByRole("button", { name: /Change retention to 31 days/ }).click();
    await expect.poll(() => video.evaluate((node: HTMLVideoElement) => Math.round(node.currentTime))).toBe(2);
    await fixture.getByRole("button", { name: /Saved banner/ }).click();
    await expect.poll(() => video.evaluate((node: HTMLVideoElement) => Math.round(node.currentTime))).toBe(4);
    await expect(fixture.getByRole("button", { name: /Saved banner/ })).toHaveAttribute("aria-current", "true");
  });
});
