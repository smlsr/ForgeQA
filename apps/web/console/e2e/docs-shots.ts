// Deterministic screenshots of the running console for the docs (FORGEQA/spec/DOCS.md).
//
//   pnpm --filter @forge-qa/console docs:shots -- --only 00,01      write docs/user/img/<id>-<slug>.png
//   pnpm --filter @forge-qa/console docs:shots -- --check           re-capture to a temp dir, exit 1 on drift
//
// Every shot is 1440x900 at device scale 1, light theme, fonts loaded, animations and caret off, the clock
// fixed at 2026-01-15T10:00:00Z, and no [aria-busy=true] element on screen. mock-api is reset before each.
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium, type Browser } from "@playwright/test";
import { parseShotArgs } from "./docs-args";
import { shotRoutes, type ShotRoute } from "./shot-routes";
import { API_URL, CONSOLE_URL, resetMockApi, startStack } from "./stack";
import { seedSession, stubDashboard } from "./stubs";

export const FIXED_TIME = new Date("2026-01-15T10:00:00Z");
const IMG_DIR = new URL("../../../../docs/user/img/", import.meta.url).pathname;
const SCREENS = new URL("../../../../FORGEQA/ui/screens/screens.json", import.meta.url).pathname;

const QUIET_CSS = `*, *::before, *::after { animation: none !important; transition: none !important; caret-color: transparent !important; scroll-behavior: auto !important; }`;

interface Screen {
  id: string;
  slug: string;
}

async function enableSkills(route: ShotRoute): Promise<void> {
  for (const skillKey of route.enableSkills ?? []) {
    const response = await fetch(`${API_URL}/v1/skills/${skillKey}`, {
      method: "PATCH",
      headers: { Authorization: `Bearer ${route.token ?? "tok-t1-admin"}`, "X-Forge-Project": "p-hos", "Content-Type": "application/json" },
      body: JSON.stringify({ enabled: true }),
    });
    if (!response.ok) throw new Error(`could not enable ${skillKey}: HTTP ${response.status}`);
  }
}

/** The PNG bytes, or the reason the screen cannot be shot yet. */
async function capture(browser: Browser, route: ShotRoute): Promise<{ png: Buffer } | { skipped: string }> {
  await resetMockApi();
  await enableSkills(route);
  const context = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 1,
    reducedMotion: "reduce",
    colorScheme: "light",
    locale: "en-US",
    timezoneId: "UTC",
  });
  try {
    await context.clock.setFixedTime(FIXED_TIME);
    await stubDashboard(context);
    if (route.token !== null) await seedSession(context, route.token);
    const page = await context.newPage();
    await page.goto(`${CONSOLE_URL}${route.url}`);
    await page.waitForLoadState("networkidle");
    await page.evaluate(() => document.fonts.ready);
    await page.addStyleTag({ content: QUIET_CSS });
    await page.locator('[aria-busy="true"]').first().waitFor({ state: "detached", timeout: 15_000 }).catch(() => undefined);
    if ((await page.locator('[data-state="coming-soon"]').count()) > 0) {
      return { skipped: `${route.url} still shows "Coming soon"` };
    }
    return { png: await page.screenshot({ type: "png", animations: "disabled", caret: "hide" }) };
  } finally {
    await context.close();
  }
}

async function main(): Promise<number> {
  const args = parseShotArgs(process.argv.slice(2));
  const screens = JSON.parse(await readFile(SCREENS, "utf8")) as Screen[];
  const routes = shotRoutes();
  const known = new Set(screens.map((screen) => screen.id));
  const unknown = (args.only ?? []).filter((id) => !known.has(id));
  if (unknown.length > 0) {
    console.error(`unknown screen id: ${unknown.join(", ")}. Known ids: ${[...known].join(", ")}`);
    return 2;
  }
  const wanted = screens.filter((screen) => args.only === null || args.only.includes(screen.id));
  const outDir = args.check ? await mkdtemp(join(tmpdir(), "docs-shots-")) : IMG_DIR;
  await mkdir(outDir, { recursive: true });

  const stack = await startStack();
  const browser = await chromium.launch();
  let drift = 0;
  try {
    for (const screen of wanted) {
      const route = routes[screen.id];
      if (route === undefined) {
        console.error(`no shot route for screen ${screen.id}; add one to e2e/shot-routes.ts`);
        return 2;
      }
      const file = `${screen.id}-${screen.slug}.png`;
      const shot = await capture(browser, route);
      if ("skipped" in shot) {
        console.log(`skip ${screen.id}: ${shot.skipped}`);
        continue;
      }
      await writeFile(join(outDir, file), shot.png);
      if (!args.check) {
        console.log(`wrote docs/user/img/${file}`);
        continue;
      }
      const committed = await readFile(join(IMG_DIR, file)).catch(() => null);
      if (committed === null || !committed.equals(shot.png)) {
        drift += 1;
        console.error(`drift ${screen.id}: docs/user/img/${file} ${committed === null ? "is missing" : "differs from a fresh capture"}`);
      } else {
        console.log(`ok ${screen.id}`);
      }
    }
  } finally {
    await browser.close();
    stack.stop();
    if (args.check) await rm(outDir, { recursive: true, force: true });
  }
  if (drift > 0) {
    console.error(`${drift} screenshot(s) drifted. Run: pnpm --filter @forge-qa/console docs:shots -- --only <id>`);
    return 1;
  }
  return 0;
}

process.exit(await main());
