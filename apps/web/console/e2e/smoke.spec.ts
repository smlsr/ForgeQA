import type { Page } from "@playwright/test";
import { expect, shellReady, test } from "./fixtures";
import { API_URL } from "./stack";

async function navHrefs(page: Page): Promise<string[]> {
  const nav = page.getByRole("navigation", { name: "Main" });
  return nav.getByRole("link").evaluateAll((links) => links.map((link) => link.getAttribute("href") ?? ""));
}

test.describe("shell", () => {
  test("AC-5 every route in the nav renders inside the shell with zero console errors", async ({ page }) => {
    await page.goto("/qa");
    await shellReady(page);
    const hrefs = await navHrefs(page);
    expect(hrefs.length).toBeGreaterThanOrEqual(20);
    expect(hrefs).not.toContain("/qa/voice");

    for (const href of hrefs) {
      await page.getByRole("navigation", { name: "Main" }).locator(`a[href="${href}"]`).click();
      await expect(page).toHaveURL(new RegExp(`${href.replace(/\//g, "\\/")}$`));
      await shellReady(page);
      await expect(page.getByRole("main")).not.toBeEmpty();
      await expect(page.locator(`nav a[href="${href}"][aria-current="page"]`)).toHaveCount(1);
    }

    for (const href of hrefs) {
      await page.goto(href);
      await shellReady(page);
      await expect(page.getByRole("main")).not.toBeEmpty();
    }
  });

  test("AC-4 a route no ticket has built shows 'Coming soon' inside the shell", async ({ page }) => {
    await page.goto("/qa/queue");
    await shellReady(page);
    await expect(page.getByText("Coming soon · /qa/queue")).toBeVisible();
    await expect(page.getByRole("main")).toContainText("Coming soon");
  });

  test("a path outside /qa shows 'Coming soon' without the shell", async ({ page }) => {
    await page.goto("/somewhere/else");
    await expect(page.getByText("Coming soon · /somewhere/else")).toBeVisible();
    await expect(page.getByRole("navigation", { name: "Main" })).toHaveCount(0);
  });

  test("the header and the nav show the pending counters", async ({ page }) => {
    await page.goto("/qa");
    await shellReady(page);
    await expect(page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: /Approvals/ })).toContainText("3 pending");
    await expect(page.getByRole("banner").getByRole("link", { name: /Approvals/ })).toBeVisible();
  });
});

test.describe("project switcher", () => {
  test.use({ token: "tok-t1-admin" });

  test("AC-1 switching to LOOM scopes later requests to p-loom and survives a reload", async ({ page }) => {
    await page.goto("/qa");
    await expect(page.getByRole("button", { name: /Project\s+HOS/ })).toBeVisible();

    const skills = page.waitForRequest(
      (request) => request.url().startsWith(`${API_URL}/v1/skills`) && request.headers()["x-forge-project"] === "p-loom",
    );
    await page.getByRole("button", { name: /Project\s+HOS/ }).click();
    await page.getByRole("menuitemradio", { name: /Loom/ }).click();
    await expect(page.getByRole("button", { name: /Project\s+LOOM/ })).toBeVisible();
    expect((await skills).headers()["authorization"]).toMatch(/^Bearer /);

    const afterReload = page.waitForRequest(
      (request) => request.url().startsWith(`${API_URL}/v1/skills`) && request.headers()["x-forge-project"] === "p-loom",
    );
    await page.reload();
    await expect(page.getByRole("button", { name: /Project\s+LOOM/ })).toBeVisible();
    await afterReload;
  });
});

test.describe("nav gating", () => {
  test("AC-3 Voice is absent while twoway-voice-e2e is off and present once it is enabled", async ({ page, request }) => {
    await page.goto("/qa");
    await shellReady(page);
    await expect(page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Library" })).toBeVisible();
    await expect(page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Voice" })).toHaveCount(0);

    const enabled = await request.patch(`${API_URL}/v1/skills/twoway-voice-e2e`, {
      headers: { Authorization: "Bearer tok-t1-qa", "X-Forge-Project": "p-hos" },
      data: { enabled: true },
    });
    expect(enabled.ok()).toBe(true);

    await page.goto("/qa");
    await shellReady(page);
    await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Voice" }).click();
    await expect(page).toHaveURL(/\/qa\/voice$/);
    await expect(page.getByRole("heading", { name: "Voice Scenario Studio" })).toBeVisible();
    await expect(page.getByText("Coming soon · /qa/voice")).toHaveCount(0);
    await expect(page.getByRole("navigation", { name: "Main" })).toBeVisible();
  });
});

test.describe("auth states", () => {
  test.describe("signed out", () => {
    test.use({ token: null });

    test("a signed-out visit to /qa renders the login route, and a fixture token signs in", async ({ page }) => {
      await page.goto("/qa/queue");
      await expect(page).toHaveURL(/\/qa\/login\?redirect=%2Fqa%2Fqueue$/);
      await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();

      await page.getByLabel("Fixture token").selectOption("tok-t1-qa");
      await page.getByRole("button", { name: "Sign in with fixture token" }).click();
      await expect(page).toHaveURL(/\/qa\/queue$/);
      await shellReady(page);
      await expect(page.getByText("Coming soon · /qa/queue")).toBeVisible();
    });

    test("a pasted bearer token that the API refuses shows a message and stays on the login route", async ({ page, problems }) => {
      problems.expectStatus(401);
      await page.goto("/qa/login");
      await page.getByRole("tabpanel", { name: "Bearer token" }).locator("input").fill("tok-nope");
      await page.getByRole("button", { name: "Sign in", exact: true }).click();
      await expect(page.getByRole("alert")).toContainText("not accepted");
      await expect(page).toHaveURL(/\/qa\/login$/);
    });
  });

  test.describe("expired token", () => {
    test.use({ token: "tok-expired" });

    test("AC-2 a 401 from the API sends the user to the login route", async ({ page, problems }) => {
      problems.expectStatus(401);
      await page.goto("/qa");
      await expect(page).toHaveURL(/\/qa\/login/);
      await expect(page.getByRole("heading", { name: "Sign in" })).toBeVisible();
    });
  });

  test("AC-2 a 403 shows the Forbidden state", async ({ page, problems, context }) => {
    problems.expectStatus(403);
    await context.route("**/v1/projects", (route) =>
      route.request().method() === "OPTIONS"
        ? route.fulfill({
            status: 204,
            headers: { "access-control-allow-origin": "*", "access-control-allow-headers": "*", "access-control-allow-methods": "GET" },
          })
        : route.fulfill({
            status: 403,
            headers: { "access-control-allow-origin": "*" },
            contentType: "application/json",
            body: JSON.stringify({ code: "forbidden", message: "viewers cannot open this" }),
          }),
    );
    await page.goto("/qa");
    await expect(page.getByText("Forbidden", { exact: true })).toBeVisible();
    await expect(page.getByText("Your role cannot do this.")).toBeVisible();
  });

  test("AC-2 a cross-project 404 shows the not-found-in-project state", async ({ page, problems, context }) => {
    problems.expectStatus(404);
    await context.route("**/v1/projects", (route) =>
      route.request().method() === "OPTIONS"
        ? route.fulfill({
            status: 204,
            headers: { "access-control-allow-origin": "*", "access-control-allow-headers": "*", "access-control-allow-methods": "GET" },
          })
        : route.fulfill({
            status: 404,
            headers: { "access-control-allow-origin": "*" },
            contentType: "application/json",
            body: JSON.stringify({ code: "not_found", message: "project not found" }),
          }),
    );
    await page.goto("/qa");
    await expect(page.getByText("Not found in this project")).toBeVisible();
  });
});
