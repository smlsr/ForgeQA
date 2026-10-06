import { expect, test as base, type ConsoleMessage, type Page } from "@playwright/test";
import { resetMockApi } from "./stack";
import { seedSession, stubDashboard } from "./stubs";

export interface ConsoleProblems {
  messages: string[];
  /** HTTP statuses a test provokes on purpose; the browser reports each as a console error. */
  expectStatus(...statuses: number[]): void;
}

const HTTP_ERROR = /Failed to load resource: the server responded with a status of (\d{3})/;

interface Options {
  token: string | null;
}

/**
 * Every test starts from the seeded API, signed in as `token` (default tok-t1-qa) with the dashboard counters
 * answered, and fails when the page logs a console error or throws.
 */
export const test = base.extend<{ problems: ConsoleProblems } & Options>({
  token: ["tok-t1-qa", { option: true }],
  problems: [
    async ({ page, context, token }, use) => {
      await resetMockApi();
      await stubDashboard(context);
      if (token !== null) await seedSession(context, token);
      const messages: string[] = [];
      const allowed = new Set<number>();
      const onConsole = (message: ConsoleMessage) => {
        if (message.type() !== "error") return;
        const status = HTTP_ERROR.exec(message.text())?.[1];
        if (status !== undefined && allowed.has(Number(status))) return;
        messages.push(message.text());
      };
      page.on("console", onConsole);
      page.on("pageerror", (error) => messages.push(`uncaught: ${error.message}`));
      await use({
        messages,
        expectStatus: (...statuses) => statuses.forEach((status) => allowed.add(status)),
      });
      expect(messages, "console errors and uncaught exceptions").toEqual([]);
    },
    { auto: true },
  ],
});

export { expect };

export async function shellReady(page: Page): Promise<void> {
  await expect(page.getByRole("navigation", { name: "Main" })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Project\s+\S+/ })).toBeVisible();
}
