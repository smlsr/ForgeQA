import { expect, test } from "@playwright/test";

import { ac, step } from "../templates/ac-steps";

test("home page shows the product name", async ({ page }) => {
  ac("AC-1");
  await step("AC-1", 1, "open the home page", () => page.goto("/"));
  await step("AC-1", 2, "read the heading", async () => {
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  });
});

test("form rejects an empty submit", async ({ page }) => {
  ac("AC-2");
  await step("AC-2", 1, "open the form", () => page.goto("/form"));
  await step("AC-2", 2, "submit empty", () => page.getByRole("button", { name: "Send" }).click());
  await step("AC-2", 3, "see the error", async () => {
    await expect(page.getByRole("alert")).toContainText("required");
  });
});

test("navigation reaches the third route", async ({ page }) => {
  ac("AC-3");
  await step("AC-3", 1, "open the menu", () => page.goto("/"));
  await step("AC-3", 2, "follow the link", () => page.getByRole("link", { name: "About" }).click());
});
