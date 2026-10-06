// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { parseShotArgs } from "./docs-args";
import { shotRoutes } from "./shot-routes";

const screens = JSON.parse(
  readFileSync(new URL("../../../../FORGEQA/ui/screens/screens.json", import.meta.url), "utf8"),
) as { id: string; slug: string; route: string }[];

describe("docs shot routes", () => {
  it("has one concrete URL for every screen id of screens.json", () => {
    const routes = shotRoutes();
    expect(Object.keys(routes).sort()).toEqual(screens.map((screen) => screen.id).sort());
    for (const route of Object.values(routes)) {
      expect(route.url).toMatch(/^\/qa(\/|$)/);
      expect(route.url).not.toMatch(/[:{}]/);
    }
  });

  it("shoots the sign-in page signed out and every other screen signed in", () => {
    const routes = shotRoutes();
    expect(routes["00"]).toEqual({ url: "/qa/login", token: null });
    expect(Object.entries(routes).filter(([id]) => id !== "00").every(([, route]) => route.token !== null)).toBe(true);
  });

  it("uses fixture ids that exist in the seeded data", () => {
    const routes = shotRoutes();
    expect(routes["04"]?.url).toMatch(/^\/qa\/runs\/run-[\w-]+$/);
    expect(routes["02c"]?.url).toBe("/qa/queue/manual/mq-1");
  });
});

describe("parseShotArgs", () => {
  it("reads --only lists, --check, and ignores the bare -- pnpm forwards", () => {
    expect(parseShotArgs(["--", "--only", "00,01"])).toEqual({ only: ["00", "01"], check: false });
    expect(parseShotArgs(["--only=02b", "--check"])).toEqual({ only: ["02b"], check: true });
    expect(parseShotArgs([])).toEqual({ only: null, check: false });
  });

  it("rejects an empty --only and unknown words", () => {
    expect(() => parseShotArgs(["--only"])).toThrow("--only needs");
    expect(() => parseShotArgs(["--verbose"])).toThrow("unknown argument");
  });
});
