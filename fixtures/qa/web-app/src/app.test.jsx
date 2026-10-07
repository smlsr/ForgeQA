import { renderToString } from "react-dom/server";
import { StaticRouter } from "react-router-dom/server";
import { existsSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { App } from "./App.jsx";

const render = (path, props = {}) =>
  renderToString(
    <StaticRouter location={path}>
      <App {...props} />
    </StaticRouter>,
  );

const imagesWithoutAlt = (html) => (html.match(/<img(?![^>]*\balt=)[^>]*>/g) ?? []).length;

describe("web-app routes", () => {
  it("@ac AC-1 / renders the Home panel", () => {
    expect(render("/")).toContain("<h1");
    expect(render("/")).toContain("Welcome to the fixture web-app.");
  });

  it("@ac AC-2 /settings renders the retry field with default 30", () => {
    const html = render("/settings");
    expect(html).toContain("Retry count");
    expect(html).toContain('value="30"');
  });

  it("@ac AC-3 /orders renders both orders in a table with a caption", () => {
    const html = render("/orders");
    expect(html).toContain("<caption>Recent orders</caption>");
    expect(html).toContain("1.50");
    expect(html).toContain("4.00");
  });

  it("@ac AC-4 every route uses the shared Panel component", () => {
    for (const path of ["/", "/settings", "/orders"]) {
      expect(render(path)).toContain('class="panel"');
    }
  });

  it("@ac AC-5 no route has an image without alt text unless FIXTURE_BUG is on", () => {
    for (const path of ["/", "/settings", "/orders"]) {
      expect(imagesWithoutAlt(render(path, { bug: false }))).toBe(0);
    }
    expect(imagesWithoutAlt(render("/settings", { bug: true }))).toBe(1);
  });

  it("@ac AC-6 the default render follows FIXTURE_BUG", () => {
    expect(imagesWithoutAlt(render("/settings"))).toBe(process.env.FIXTURE_BUG === "1" ? 1 : 0);
  });

  it("flaky: fails on the first attempt and passes on the retry when FIXTURE_FLAKY=1", () => {
    if (process.env.FIXTURE_FLAKY !== "1") return;
    const marker = join(tmpdir(), "web-app-flaky.marker");
    if (!existsSync(marker)) {
      writeFileSync(marker, "");
      throw new Error("first attempt fails by design; the retry passes");
    }
    rmSync(marker);
  });
});
