import type { BrowserContext } from "@playwright/test";
import { expect, shellReady, test } from "../../../../e2e/fixtures";
import { API_URL } from "../../../../e2e/stack";

const VOICE_SKILL = "twoway-voice-e2e";

const CORS = {
  "access-control-allow-headers": "Authorization, Content-Type, X-Forge-Project, Idempotency-Key, traceparent",
  "access-control-allow-methods": "GET, OPTIONS",
  vary: "Origin",
};

/** mock-api has no artifact registry yet (the shared handlers stop at scenarios and routes), so the smoke answers it. */
async function stubRegistry(context: BrowserContext): Promise<void> {
  await context.route("**/v1/voice/artifact-sources", async (route) => {
    const origin = (await route.request().headerValue("origin")) ?? "*";
    const headers = { ...CORS, "access-control-allow-origin": origin };
    if (route.request().method() === "OPTIONS") {
      await route.fulfill({ status: 204, headers });
      return;
    }
    await route.fulfill({
      status: 200,
      headers,
      contentType: "application/json",
      body: JSON.stringify({ items: [{ source: "STATS", objectSuffix: "_stats", required: true, wellKnownPaths: [{ path: "legs", valueType: "int" }] }], nextCursor: null }),
    });
  });
}

test.describe("Voice Scenario Studio", () => {
  test("AC-6 with the skill disabled /qa/voice shows the disabled page and sends no voice request", async ({ page }) => {
    const voiceRequests: string[] = [];
    page.on("request", (request) => {
      if (new URL(request.url()).pathname.startsWith("/v1/voice")) voiceRequests.push(request.url());
    });
    await page.goto("/qa/voice");
    await shellReady(page);
    await expect(page.getByText("Voice testing is off for this project")).toBeVisible();
    await expect(page.getByRole("link", { name: "Enable the Voice skill" })).toBeVisible();
    await expect(page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Voice" })).toHaveCount(0);
    await expect(page.getByRole("toolbar", { name: "Scenario actions" })).toHaveCount(0);
    expect(voiceRequests).toEqual([]);
  });

  test("AC-6 with the skill enabled the studio lists scenarios, opens the editor and validates a draft", async ({ page, context, request }) => {
    const enabled = await request.patch(`${API_URL}/v1/skills/${VOICE_SKILL}`, {
      headers: { Authorization: "Bearer tok-t1-qa", "X-Forge-Project": "p-hos" },
      data: { enabled: true },
    });
    expect(enabled.ok()).toBe(true);
    await stubRegistry(context);

    await page.goto("/qa");
    await shellReady(page);
    await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Voice" }).click();
    await expect(page).toHaveURL(/\/qa\/voice$/);
    await expect(page.getByRole("heading", { name: "Voice Scenario Studio" })).toBeVisible();
    const table = page.getByRole("table", { name: "Voice scenarios" });
    await expect(table.getByRole("link", { name: "Caller asks for opening hours" })).toBeVisible();

    await table.getByRole("link", { name: "Caller asks for opening hours" }).click();
    await expect(page.getByRole("heading", { name: "Voice Scenario Studio · Caller asks for opening hours" })).toBeVisible();
    await expect(page.getByRole("list", { name: "Turns" }).getByRole("button")).toHaveCount(2);

    await page.getByRole("button", { name: "Validate" }).click();
    await expect(page.getByRole("region", { name: "Lint results" })).toBeVisible();

    const sections = page.getByRole("navigation", { name: "Voice studio sections" });
    await sections.getByRole("link", { name: "Routes" }).click();
    await expect(page.getByRole("table", { name: "Voice route catalog" })).toBeVisible();
    await sections.getByRole("link", { name: "Artifact sources" }).click();
    await expect(page.getByRole("table", { name: "Artifact registry" })).toBeVisible();
  });
});
